package cli

import (
	"encoding/json"
	"fmt"
	"os"
	"os/exec"
	"strings"
	"text/tabwriter"
	"time"

	"github.com/spf13/cobra"

	"code.dev.nativeit.net/nativeit/ferry/internal/bookmarks"
	"code.dev.nativeit.net/nativeit/ferry/internal/browser"
	"code.dev.nativeit.net/nativeit/ferry/internal/config"
	"code.dev.nativeit.net/nativeit/ferry/internal/cookies"
	"code.dev.nativeit.net/nativeit/ferry/internal/extensions"
	"code.dev.nativeit.net/nativeit/ferry/internal/onboard"
	"code.dev.nativeit.net/nativeit/ferry/internal/prefs"
	"code.dev.nativeit.net/nativeit/ferry/internal/service"
	"code.dev.nativeit.net/nativeit/ferry/internal/syncer"
	"code.dev.nativeit.net/nativeit/ferry/internal/version"
)

func (a *app) versionCmd() *cobra.Command {
	return &cobra.Command{
		Use: "version", Short: "Print version information",
		Annotations: map[string]string{noConfig: "true"},
		Run:         func(cmd *cobra.Command, args []string) { fmt.Fprintln(a.out, version.String()) },
	}
}

func (a *app) initCmd() *cobra.Command {
	return &cobra.Command{
		Use:   "init",
		Short: "Run the interactive setup (again)",
		RunE: func(cmd *cobra.Command, args []string) error {
			if !a.interactive() {
				return fmt.Errorf("init needs an interactive terminal")
			}
			if _, err := os.Stat(a.fileCfg.Path()); err == nil {
				p := onboard.NewPrompter(a.in, a.out)
				if !p.YesNo(fmt.Sprintf("Overwrite %s?", a.fileCfg.Path()), false) {
					return nil
				}
			}
			_, err := a.onboard(a.fileCfg.Path())
			return err
		},
	}
}

func (a *app) printStatus() error {
	st, err := a.store.Load()
	if err != nil {
		return err
	}
	primary, targets, rerr := a.engine().Resolve()
	fmt.Fprintf(a.out, "%s\nconfig:  %s\nstate:   %s\n", version.String(), a.cfg.Path(), a.store.Dir)
	win, _ := config.ParseWindow(a.cfg.Schedule.MaintenanceWindow)
	fmt.Fprintf(a.out, "window:  %s (service installed: %v)\n", win, service.Installed())
	fmt.Fprintf(a.out, "bookmarks: %v (%s)  cookies: %v  settings: %v  extensions: %v\n\n",
		a.cfg.Bookmarks.Enabled, a.cfg.Bookmarks.Mode, a.cfg.Cookies.Enabled, a.cfg.Prefs.Enabled, a.cfg.Extensions.Enabled)
	if rerr != nil {
		fmt.Fprintln(a.out, "browsers:", rerr)
	} else {
		tw := tabwriter.NewWriter(a.out, 0, 2, 2, ' ', 0)
		fmt.Fprintln(tw, "BROWSER\tPRIORITY\tROLE\tRUNNING\tSTATUS\tLAST SYNC\tPROFILE")
		for _, t := range targets {
			role := ""
			if t == primary {
				role = "primary"
			}
			bs := st.Browser(t.ID)
			fmt.Fprintf(tw, "%s\t%d\t%s\t%v\t%s\t%s\t%s\n", t.ID, t.Priority, role, t.Running(), dash(bs.Status), when(bs.LastSync), t.Profile)
		}
		tw.Flush()
	}
	fmt.Fprintf(a.out, "\nlast check: %s   last sync: %s   pending: %v\n", when(st.LastCheck), when(st.LastSync), st.Pending)
	if st.LastResult != "" {
		fmt.Fprintf(a.out, "last result: %s\n", st.LastResult)
	}
	return nil
}

func dash(s string) string {
	if s == "" {
		return "-"
	}
	return s
}

func when(t time.Time) string {
	if t.IsZero() {
		return "never"
	}
	return t.Local().Format("2006-01-02 15:04")
}

func (a *app) statusCmd() *cobra.Command {
	return &cobra.Command{Use: "status", Short: "Show configuration and sync status",
		RunE: func(cmd *cobra.Command, args []string) error { return a.printStatus() }}
}

func (a *app) browsersCmd() *cobra.Command {
	return &cobra.Command{
		Use: "browsers", Short: "List browsers detected on this system",
		Annotations: map[string]string{noConfig: "true"},
		RunE: func(cmd *cobra.Command, args []string) error {
			def, hasDef := browser.SystemDefault()
			tw := tabwriter.NewWriter(a.out, 0, 2, 2, ' ', 0)
			fmt.Fprintln(tw, "ID\tNAME\tENGINE\tDEFAULT\tRUNNING\tPROFILE")
			for _, b := range browser.Detect() {
				fmt.Fprintf(tw, "%s\t%s\t%s\t%v\t%v\t%s\n", b.ID, b.Name, b.Engine, hasDef && def.ID == b.ID, b.Running(), b.Profile)
			}
			return tw.Flush()
		},
	}
}

func (a *app) checkCmd() *cobra.Command {
	return &cobra.Command{
		Use:   "check",
		Short: "Quickly check for changes and flag a sync for the next maintenance window",
		RunE: func(cmd *cobra.Command, args []string) error {
			changed, err := a.engine().Check()
			if err != nil {
				return err
			}
			if changed {
				a.log.Info("changes detected; sync scheduled for the maintenance window")
				a.printf("Changes detected: a sync will run in the next maintenance window.\n")
			} else {
				a.printf("No changes.\n")
			}
			return nil
		},
	}
}

func (a *app) printReport(r *syncer.Report, dry bool) {
	if r == nil {
		return
	}
	prefix := ""
	if dry {
		prefix = "[dry run] "
	}
	for _, act := range r.Actions {
		a.printf("%s%s\n", prefix, act)
	}
	if len(r.Deferred) > 0 {
		a.printf("Deferred (browser running, will retry next window): %s\n", strings.Join(r.Deferred, ", "))
	}
	if len(r.Prefs) > 0 {
		a.printf("%d settings differ; review with `ferry prefs diff`.\n", len(r.Prefs))
	}
	if len(r.Actions) == 0 && len(r.Deferred) == 0 {
		a.printf("Nothing to do.\n")
	}
}

func (a *app) syncCmd() *cobra.Command {
	var bm, ck, pr, rm, noRm, dry bool
	cmd := &cobra.Command{
		Use:   "sync",
		Short: "Sync now (everything enabled in the config, or only the parts you name)",
		RunE: func(cmd *cobra.Command, args []string) error {
			e := a.engine()
			opts := e.DefaultOptions()
			if bm || ck || pr || rm {
				opts = syncer.Options{Bookmarks: bm, Cookies: ck, Prefs: pr, Remotes: rm}
			}
			if noRm {
				opts.Remotes = false
			}
			opts.DryRun = dry
			r, err := e.Sync(opts)
			a.printReport(r, dry)
			return err
		},
	}
	cmd.Flags().BoolVar(&bm, "bookmarks", false, "sync bookmarks only (combine with others)")
	cmd.Flags().BoolVar(&ck, "cookies", false, "sync cookies (needs domains/whitelist)")
	cmd.Flags().BoolVar(&pr, "prefs", false, "compare settings")
	cmd.Flags().BoolVar(&rm, "remotes", false, "pull from / push to online bookmark services (see `ferry remote`)")
	cmd.Flags().BoolVar(&noRm, "no-remotes", false, "skip online bookmark services this time")
	cmd.Flags().BoolVarP(&dry, "dry-run", "n", false, "show what would change without writing")
	return cmd
}

func (a *app) runCmd() *cobra.Command {
	var scheduled bool
	cmd := &cobra.Command{
		Use:   "run",
		Short: "Maintenance-window job (used by the service): sync only if changes are pending",
		RunE: func(cmd *cobra.Command, args []string) error {
			if !scheduled {
				return fmt.Errorf("use `ferry sync` for a manual sync, or pass --scheduled")
			}
			r, ran, err := a.engine().Scheduled()
			if ran {
				a.printReport(r, false)
			} else if err == nil {
				a.printf("No changes; skipped.\n")
			}
			return err
		},
	}
	cmd.Flags().BoolVar(&scheduled, "scheduled", false, "run as the scheduled maintenance job")
	return cmd
}

func (a *app) findTarget(id string) (*syncer.Target, error) {
	primary, all, err := a.engine().Resolve()
	if err != nil {
		return nil, err
	}
	if id == "" {
		return primary, nil
	}
	for _, t := range all {
		if t.ID == id {
			return t, nil
		}
	}
	b, err := browser.Find(id, "")
	if err != nil {
		return nil, err
	}
	return &syncer.Target{Browser: b}, nil
}

func (a *app) exportCmd() *cobra.Command {
	exp := &cobra.Command{Use: "export", Short: "Export data from a browser"}
	var from, format, outPath string
	bm := &cobra.Command{
		Use:   "bookmarks",
		Short: "Export bookmarks (HTML importable by any browser, or JSON)",
		RunE: func(cmd *cobra.Command, args []string) error {
			t, err := a.findTarget(from)
			if err != nil {
				return err
			}
			tree, err := bookmarks.Read(t.Browser)
			if err != nil {
				return err
			}
			w := a.out
			if outPath != "" && outPath != "-" {
				f, err := os.Create(outPath)
				if err != nil {
					return err
				}
				defer f.Close()
				w = f
			}
			switch format {
			case "html":
				err = bookmarks.ExportHTML(w, tree)
			case "json":
				err = bookmarks.ExportJSON(w, tree)
			default:
				return fmt.Errorf("unknown format %q (html or json)", format)
			}
			if err == nil && outPath != "" && outPath != "-" {
				n, f := tree.Count()
				fmt.Fprintf(os.Stderr, "Exported %d bookmarks in %d folders from %s to %s\n", n, f, t.ID, outPath)
			}
			return err
		},
	}
	bm.Flags().StringVarP(&from, "browser", "b", "", "browser id (default: primary)")
	bm.Flags().StringVarP(&format, "format", "f", "html", "html or json")
	bm.Flags().StringVarP(&outPath, "output", "o", "", "output file (default stdout)")
	exp.AddCommand(bm)
	return exp
}

func (a *app) cookiesCmd() *cobra.Command {
	c := &cobra.Command{Use: "cookies", Short: "Inspect or sync session cookies (opt-in)"}
	var from string
	list := &cobra.Command{
		Use:   "list",
		Short: "List cookies that match the whitelist (values are not shown)",
		RunE: func(cmd *cobra.Command, args []string) error {
			t, err := a.findTarget(from)
			if err != nil {
				return err
			}
			f, err := syncer.CookieFilter(a.cfg)
			if err != nil {
				return err
			}
			if f.Empty() {
				return fmt.Errorf("no cookie domains configured (cookies.domains, --cookies-whitelist or cookies.auto_common)")
			}
			cs, skipped, err := cookies.Read(t.Browser, f)
			if err != nil {
				return err
			}
			tw := tabwriter.NewWriter(a.out, 0, 2, 2, ' ', 0)
			fmt.Fprintln(tw, "HOST\tNAME\tPATH\tEXPIRES\tSECURE\tHTTPONLY")
			for _, c := range cs {
				fmt.Fprintf(tw, "%s\t%s\t%s\t%s\t%v\t%v\n", c.Host, c.Name, c.Path, when(c.Expires), c.Secure, c.HTTPOnly)
			}
			tw.Flush()
			if skipped > 0 {
				fmt.Fprintf(a.out, "\n%d matching cookies could not be decrypted (keyring locked or unsupported).\n", skipped)
			}
			return nil
		},
	}
	list.Flags().StringVarP(&from, "browser", "b", "", "browser id (default: primary)")
	var dry bool
	sync := &cobra.Command{
		Use:   "sync",
		Short: "Sync whitelisted cookies now (even if cookie sync is disabled in the config)",
		RunE: func(cmd *cobra.Command, args []string) error {
			r, err := a.engine().Sync(syncer.Options{Cookies: true, DryRun: dry})
			a.printReport(r, dry)
			return err
		},
	}
	sync.Flags().BoolVarP(&dry, "dry-run", "n", false, "show what would change")
	c.AddCommand(list, sync)
	return c
}

func (a *app) prefsCmd() *cobra.Command {
	c := &cobra.Command{Use: "prefs", Short: "Compare and translate browser settings"}
	diff := &cobra.Command{
		Use:   "diff",
		Short: "Show settings that differ from the primary browser",
		RunE: func(cmd *cobra.Command, args []string) error {
			ps, err := a.proposals()
			if err != nil {
				return err
			}
			if len(ps) == 0 {
				fmt.Fprintln(a.out, "No differences.")
			}
			for _, p := range ps {
				fmt.Fprintln(a.out, p)
			}
			return nil
		},
	}
	var yes bool
	apply := &cobra.Command{
		Use:   "apply",
		Short: "Apply settings proposals (asks for approval per browser)",
		RunE: func(cmd *cobra.Command, args []string) error {
			ps, err := a.proposals()
			if err != nil {
				return err
			}
			byTarget := map[string][]prefs.Proposal{}
			var order []string
			for _, p := range ps {
				if _, ok := byTarget[p.Target]; !ok {
					order = append(order, p.Target)
				}
				byTarget[p.Target] = append(byTarget[p.Target], p)
			}
			if len(order) == 0 {
				fmt.Fprintln(a.out, "No differences.")
				return nil
			}
			pr := onboard.NewPrompter(a.in, a.out)
			for _, id := range order {
				fmt.Fprintf(a.out, "\n%s:\n", id)
				for _, p := range byTarget[id] {
					fmt.Fprintln(a.out, " ", p)
				}
				if !yes && !pr.YesNo(fmt.Sprintf("Apply %d changes to %s?", len(byTarget[id]), id), false) {
					continue
				}
				t, err := a.findTarget(id)
				if err != nil {
					return err
				}
				if t.Running() {
					fmt.Fprintf(a.out, "%s is running; close it first. Skipped.\n", id)
					continue
				}
				if err := prefs.Apply(t.Browser, byTarget[id]); err != nil {
					return err
				}
				a.log.Info("settings applied", "browser", id, "count", len(byTarget[id]))
				fmt.Fprintln(a.out, "Applied.")
			}
			return nil
		},
	}
	apply.Flags().BoolVarP(&yes, "yes", "y", false, "approve all without asking")
	c.AddCommand(diff, apply)
	return c
}

func (a *app) proposals() ([]prefs.Proposal, error) {
	e := a.engine()
	p, all, err := e.Resolve()
	if err != nil {
		return nil, err
	}
	return e.PrefProposals(p, all)
}

func (a *app) extensionsCmd() *cobra.Command {
	c := &cobra.Command{Use: "extensions", Aliases: []string{"ext"}, Short: "List and match extensions across browsers"}
	var from string
	var asJSON bool
	list := &cobra.Command{
		Use: "list", Short: "List a browser's extensions",
		RunE: func(cmd *cobra.Command, args []string) error {
			t, err := a.findTarget(from)
			if err != nil {
				return err
			}
			es, err := extensions.List(t.Browser)
			if err != nil {
				return err
			}
			if asJSON {
				enc := json.NewEncoder(a.out)
				enc.SetIndent("", "  ")
				return enc.Encode(es)
			}
			tw := tabwriter.NewWriter(a.out, 0, 2, 2, ' ', 0)
			fmt.Fprintln(tw, "NAME\tVERSION\tENABLED\tID")
			for _, e := range es {
				fmt.Fprintf(tw, "%s\t%s\t%v\t%s\n", e.Name, e.Version, e.Enabled, e.ID)
			}
			return tw.Flush()
		},
	}
	list.Flags().StringVarP(&from, "browser", "b", "", "browser id (default: primary)")
	list.Flags().BoolVar(&asJSON, "json", false, "JSON output")

	match := &cobra.Command{
		Use: "match", Short: "Show which of the primary's extensions each browser has or lacks",
		RunE: func(cmd *cobra.Command, args []string) error {
			primary, all, err := a.engine().Resolve()
			if err != nil {
				return err
			}
			src, err := extensions.List(primary.Browser)
			if err != nil {
				return err
			}
			for _, t := range all[1:] {
				dst, err := extensions.List(t.Browser)
				if err != nil {
					fmt.Fprintf(a.out, "%s: %v\n", t.ID, err)
					continue
				}
				pairs, missing := extensions.Match(src, dst)
				fmt.Fprintf(a.out, "%s: %d matched, %d missing\n", t.ID, len(pairs), len(missing))
				for _, m := range missing {
					fmt.Fprintf(a.out, "  missing: %s\n", m.Name)
				}
			}
			return nil
		},
	}

	var to string
	var open bool
	install := &cobra.Command{
		Use:   "install",
		Short: "Find the primary's missing extensions in another browser's store (manual install)",
		RunE: func(cmd *cobra.Command, args []string) error {
			if to == "" {
				return fmt.Errorf("--to is required")
			}
			src, err := a.findTarget(from)
			if err != nil {
				return err
			}
			dst, err := a.findTarget(to)
			if err != nil {
				return err
			}
			se, err := extensions.List(src.Browser)
			if err != nil {
				return err
			}
			de, err := extensions.List(dst.Browser)
			if err != nil {
				return err
			}
			_, missing := extensions.Match(se, de)
			if len(missing) == 0 {
				fmt.Fprintf(a.out, "%s already has all of %s's extensions.\n", dst.ID, src.ID)
				return nil
			}
			for _, m := range missing {
				u := extensions.StoreSearchURL(dst.Engine, m.Name)
				fmt.Fprintf(a.out, "%-40s %s\n", m.Name, u)
				if open {
					_ = exec.Command("xdg-open", u).Start()
				}
			}
			return nil
		},
	}
	install.Flags().StringVar(&from, "from", "", "source browser (default: primary)")
	install.Flags().StringVar(&to, "to", "", "target browser")
	install.Flags().BoolVar(&open, "open", false, "open each store search page in the default browser")
	c.AddCommand(list, match, install)
	return c
}
