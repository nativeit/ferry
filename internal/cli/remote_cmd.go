package cli

import (
	"bufio"
	"context"
	"errors"
	"fmt"
	"io"
	"os"
	"strings"
	"text/tabwriter"
	"time"

	"github.com/spf13/cobra"
	"golang.org/x/term"

	"code.dev.nativeit.net/nativeit/ferry/internal/bookmarks"
	"code.dev.nativeit.net/nativeit/ferry/internal/config"
	"code.dev.nativeit.net/nativeit/ferry/internal/remote"
	"code.dev.nativeit.net/nativeit/ferry/internal/secrets"
	"code.dev.nativeit.net/nativeit/ferry/internal/syncer"
)

const remoteTypesHelp = `Supported types:
  linkding     linkding (token from Settings > Integrations)
  nextcloud    Nextcloud Bookmarks app; needs --username and an app password.
               Floccus' Nextcloud modes sync through this same app.
  karakeep     Karakeep, formerly Hoarder (API key from Settings > API Keys)
  linkwarden   Linkwarden (access token from Settings > Access Tokens)
  xbel         An XBEL file on WebDAV, as Floccus writes it; the URL is the
               file itself. --username for basic auth (password = secret).`

func (a *app) remoteCmd() *cobra.Command {
	cmd := &cobra.Command{
		Use:     "remote",
		Aliases: []string{"remotes"},
		Short:   "Connect online bookmark services (linkding, Nextcloud, Karakeep, Linkwarden, Floccus/WebDAV)",
		Long: `Remote sources are online, usually self-hosted, bookmark services.

"pull" brings a service's bookmarks into every browser, in a folder of its
own ("From <id>" by default). "push" adds the primary browser's bookmarks to
the service. Pushes only ever add bookmarks; Ferry never deletes or edits
anything on a service, and folders pulled from services are never pushed.

Credentials are never written to the .conf file. Ferry reads them from
FERRY_REMOTE_<ID>_TOKEN (for example in .env) or the system keyring, which
` + "`ferry remote login`" + ` fills.

` + remoteTypesHelp,
		RunE: func(cmd *cobra.Command, args []string) error { return a.listRemotes() },
	}
	cmd.AddCommand(a.remoteListCmd(), a.remoteAddCmd(), a.remoteSetCmd(), a.remoteRemoveCmd(), a.remoteLoginCmd(),
		a.remoteLogoutCmd(), a.remoteTestCmd(), a.remoteSyncCmd(), a.remoteExportCmd())
	return cmd
}

func (a *app) remoteListCmd() *cobra.Command {
	return &cobra.Command{Use: "list", Short: "List remote sources", Args: cobra.NoArgs,
		RunE: func(cmd *cobra.Command, args []string) error { return a.listRemotes() }}
}

func (a *app) listRemotes() error {
	if len(a.cfg.Remotes) == 0 {
		fmt.Fprintln(a.out, "No remote sources. Add one with `ferry remote add <id> --type linkding --url https://...`.")
		return nil
	}
	st, err := a.store.Load()
	if err != nil {
		return err
	}
	tw := tabwriter.NewWriter(a.out, 0, 2, 2, ' ', 0)
	fmt.Fprintln(tw, "ID\tTYPE\tDIRECTION\tENABLED\tCREDENTIAL\tSTATUS\tLAST SYNC\tURL")
	for _, r := range a.cfg.Remotes {
		status, last := "-", "never"
		if rs := st.Remotes[r.ID]; rs != nil {
			status, last = dash(rs.Status), when(rs.LastSync)
		}
		fmt.Fprintf(tw, "%s\t%s\t%s\t%v\t%s\t%s\t%s\t%s\n", r.ID, r.Type, r.Direction, r.Enabled, secrets.Lookup(r.ID), status, last, r.URL)
	}
	return tw.Flush()
}

type remoteFlags struct {
	typ, url, user, dir, folder, target string
	tags                                []string
	disabled, noLogin, stdin            bool
}

func (f *remoteFlags) bind(cmd *cobra.Command, add bool) {
	fl := cmd.Flags()
	fl.StringVarP(&f.typ, "type", "t", "", "service type (see `ferry remote --help`)")
	fl.StringVar(&f.url, "url", "", "service URL (for xbel: the file's URL)")
	fl.StringVarP(&f.user, "username", "u", "", "username for nextcloud / WebDAV")
	fl.StringVarP(&f.dir, "direction", "d", "", "pull, push or both (default pull)")
	fl.StringVar(&f.folder, "folder", "", `browser folder for pulled bookmarks (default "From {remote}")`)
	fl.StringVar(&f.target, "target", "", `folder or collection on the service for pushes (default "Ferry")`)
	fl.StringSliceVar(&f.tags, "tags", nil, "tags added to pushed bookmarks (tag-based services)")
	if add {
		fl.BoolVar(&f.disabled, "disabled", false, "add it disabled")
		fl.BoolVar(&f.noLogin, "no-login", false, "do not ask for the credential now")
		fl.BoolVar(&f.stdin, "secret-stdin", false, "read the credential from stdin and store it in the keyring")
	}
}

func (f *remoteFlags) apply(cmd *cobra.Command, r *config.Remote) {
	ch := cmd.Flags().Changed
	if ch("type") {
		r.Type = f.typ
	}
	if ch("url") {
		r.URL = f.url
	}
	if ch("username") {
		r.Username = f.user
	}
	if ch("direction") {
		r.Direction = f.dir
	}
	if ch("folder") {
		r.Folder = f.folder
	}
	if ch("target") {
		r.Target = f.target
	}
	if ch("tags") {
		r.Tags = f.tags
	}
}

func (a *app) remoteAddCmd() *cobra.Command {
	var f remoteFlags
	cmd := &cobra.Command{
		Use:   "add <id>",
		Short: "Add a remote source",
		Example: `  ferry remote add home --type linkding --url https://links.example.org
  ferry remote add nc --type nextcloud --url https://cloud.example.org --username steve --direction both
  ferry remote add floccus --type xbel --url https://dav.example.org/bookmarks.xbel --username steve`,
		Args: cobra.ExactArgs(1),
		RunE: func(cmd *cobra.Command, args []string) error {
			id := args[0]
			if a.fileCfg.Remote(id) != nil {
				return fmt.Errorf("remote %q already exists; change it with `ferry remote set %s`", id, id)
			}
			if f.typ == "" || f.url == "" {
				return errors.New("--type and --url are required")
			}
			r := config.Remote{ID: id, Enabled: !f.disabled}
			f.apply(cmd, &r)
			a.fileCfg.Remotes = append(a.fileCfg.Remotes, r)
			if err := a.saveFileCfg(); err != nil {
				a.fileCfg.RemoveRemote(id)
				return err
			}
			a.printf("Added remote %q.\n", id)
			switch {
			case f.stdin:
				return a.storeSecret(id, true)
			case secrets.Lookup(id) != secrets.Missing:
				a.printf("Credential found (%s).\n", secrets.Lookup(id))
			case !f.noLogin && a.interactive():
				return a.storeSecret(id, false)
			default:
				a.printf("Now store its credential with `ferry remote login %s`, or set %s in .env.\n", id, secrets.EnvName(id))
			}
			return nil
		},
	}
	f.bind(cmd, true)
	return cmd
}

func (a *app) remoteSetCmd() *cobra.Command {
	var f remoteFlags
	var enable, disable bool
	cmd := &cobra.Command{
		Use:   "set <id>",
		Short: "Change a remote source",
		Args:  cobra.ExactArgs(1),
		RunE: func(cmd *cobra.Command, args []string) error {
			r := a.fileCfg.Remote(args[0])
			if r == nil {
				return fmt.Errorf("no remote %q", args[0])
			}
			f.apply(cmd, r)
			if enable {
				r.Enabled = true
			}
			if disable {
				r.Enabled = false
			}
			if err := a.saveFileCfg(); err != nil {
				return err
			}
			a.printf("Updated remote %q.\n", r.ID)
			return nil
		},
	}
	f.bind(cmd, false)
	cmd.Flags().BoolVar(&enable, "enable", false, "enable it")
	cmd.Flags().BoolVar(&disable, "disable", false, "disable it")
	return cmd
}

func (a *app) remoteRemoveCmd() *cobra.Command {
	return &cobra.Command{
		Use: "remove <id>", Aliases: []string{"rm"}, Short: "Remove a remote source and its stored credential",
		Args: cobra.ExactArgs(1),
		RunE: func(cmd *cobra.Command, args []string) error {
			if !a.fileCfg.RemoveRemote(args[0]) {
				return fmt.Errorf("no remote %q", args[0])
			}
			if err := a.saveFileCfg(); err != nil {
				return err
			}
			_ = secrets.Delete(args[0])
			a.printf("Removed remote %q. Its folder in your browsers stays until you delete it.\n", args[0])
			return nil
		},
	}
}

func (a *app) remoteLoginCmd() *cobra.Command {
	var stdin bool
	cmd := &cobra.Command{
		Use:   "login <id>",
		Short: "Store a remote's token or app password in the system keyring",
		Args:  cobra.ExactArgs(1),
		RunE: func(cmd *cobra.Command, args []string) error {
			if a.cfg.Remote(args[0]) == nil {
				return fmt.Errorf("no remote %q", args[0])
			}
			return a.storeSecret(args[0], stdin)
		},
	}
	cmd.Flags().BoolVar(&stdin, "stdin", false, "read the secret from stdin instead of prompting")
	return cmd
}

func (a *app) storeSecret(id string, fromStdin bool) error {
	var secret string
	if fromStdin || !a.interactive() {
		line, err := bufio.NewReader(a.in).ReadString('\n')
		if err != nil && !errors.Is(err, io.EOF) {
			return err
		}
		secret = strings.TrimSpace(line)
	} else {
		fmt.Fprintf(a.out, "Token or app password for %q (input hidden): ", id)
		b, err := term.ReadPassword(int(a.in.(*os.File).Fd()))
		fmt.Fprintln(a.out)
		if err != nil {
			return err
		}
		secret = strings.TrimSpace(string(b))
	}
	if secret == "" {
		return errors.New("no secret entered")
	}
	if err := secrets.Store(id, secret); err != nil {
		return fmt.Errorf("%w (or put %s=... in .env)", err, secrets.EnvName(id))
	}
	a.printf("Stored in the system keyring.\n")
	return nil
}

func (a *app) remoteLogoutCmd() *cobra.Command {
	return &cobra.Command{
		Use: "logout <id>", Short: "Delete a remote's credential from the keyring", Args: cobra.ExactArgs(1),
		RunE: func(cmd *cobra.Command, args []string) error {
			if err := secrets.Delete(args[0]); err != nil {
				return err
			}
			a.printf("Removed the keyring entry for %q.", args[0])
			if secrets.Lookup(args[0]) == secrets.FromEnv {
				a.printf(" %s is still set in the environment.", secrets.EnvName(args[0]))
			}
			a.printf("\n")
			return nil
		},
	}
}

func (a *app) remoteSource(id string) (config.Remote, remote.Source, error) {
	rc := a.cfg.Remote(id)
	if rc == nil {
		return config.Remote{}, nil, fmt.Errorf("no remote %q", id)
	}
	src, err := remote.Open(*rc)
	return *rc, src, err
}

func (a *app) remoteTestCmd() *cobra.Command {
	return &cobra.Command{
		Use: "test <id>", Short: "Check a remote's URL and credential", Args: cobra.ExactArgs(1),
		RunE: func(cmd *cobra.Command, args []string) error {
			rc, src, err := a.remoteSource(args[0])
			if err != nil {
				return err
			}
			ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
			defer cancel()
			if err := src.Ping(ctx); err != nil {
				return err
			}
			a.printf("%s (%s) is reachable and the credential works.\n", rc.ID, rc.Type)
			return nil
		},
	}
}

func (a *app) remoteSyncCmd() *cobra.Command {
	var dry bool
	cmd := &cobra.Command{
		Use:   "sync [id...]",
		Short: "Pull from / push to remote sources now (all enabled ones, or those named)",
		RunE: func(cmd *cobra.Command, args []string) error {
			for _, id := range args {
				rc := a.cfg.Remote(id)
				if rc == nil {
					return fmt.Errorf("no remote %q", id)
				}
				if !rc.Enabled {
					return fmt.Errorf("remote %q is disabled; enable it with `ferry remote set %s --enable`", id, id)
				}
			}
			r, err := a.engine().Sync(syncerRemoteOptions(args, dry))
			a.printReport(r, dry)
			return err
		},
	}
	cmd.Flags().BoolVarP(&dry, "dry-run", "n", false, "show what would change without writing")
	return cmd
}

func (a *app) remoteExportCmd() *cobra.Command {
	var format, out string
	cmd := &cobra.Command{
		Use:   "export <id>",
		Short: "Download a remote's bookmarks as an HTML bookmark file or JSON",
		Args:  cobra.ExactArgs(1),
		RunE: func(cmd *cobra.Command, args []string) error {
			rc, src, err := a.remoteSource(args[0])
			if err != nil {
				return err
			}
			ctx, cancel := context.WithTimeout(context.Background(), 3*time.Minute)
			defer cancel()
			n, err := src.Pull(ctx)
			if err != nil {
				return err
			}
			t := bookmarks.NewTree()
			n.Title = rc.FolderName()
			t.Other.Children = []*bookmarks.Node{n}
			w := a.out
			if out != "" && out != "-" {
				f, err := os.OpenFile(out, os.O_CREATE|os.O_WRONLY|os.O_TRUNC, 0o600)
				if err != nil {
					return err
				}
				defer f.Close()
				w = f
			}
			if format == "json" {
				return bookmarks.ExportJSON(w, t)
			}
			return bookmarks.ExportHTML(w, t)
		},
	}
	cmd.Flags().StringVarP(&format, "format", "f", "html", "html or json")
	cmd.Flags().StringVarP(&out, "output", "o", "-", "file to write (default stdout)")
	return cmd
}

func syncerRemoteOptions(ids []string, dry bool) syncer.Options {
	return syncer.Options{Remotes: true, RemoteIDs: ids, DryRun: dry}
}
