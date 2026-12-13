// Package cli implements the ferry command line.
package cli

import (
	"errors"
	"fmt"
	"io"
	"log/slog"
	"os"
	"path/filepath"

	"github.com/spf13/cobra"
	"golang.org/x/term"

	"code.dev.nativeit.net/nativeit/ferry/internal/config"
	"code.dev.nativeit.net/nativeit/ferry/internal/logx"
	"code.dev.nativeit.net/nativeit/ferry/internal/onboard"
	"code.dev.nativeit.net/nativeit/ferry/internal/state"
	"code.dev.nativeit.net/nativeit/ferry/internal/syncer"
	"code.dev.nativeit.net/nativeit/ferry/internal/version"
)

// app is shared state for commands.
type app struct {
	// flags
	confPath, envFile, primary, logLevel, whitelist, prefsFile string
	priority                                                   int
	fullSync, quiet, verbose                                   bool

	fileCfg  *config.Config // as on disk (what `config set` and the dashboard edit)
	cfg      *config.Config // effective: file + env + flags
	store    *state.Store
	log      *slog.Logger
	closeLog func()
	out      io.Writer
	in       io.Reader
}

// annotation: commands that do not need a config.
const noConfig = "ferry/noconfig"

// Execute runs the CLI and returns the exit code.
func Execute() int {
	a := &app{out: os.Stdout, in: os.Stdin}
	root := a.rootCmd()
	err := root.Execute()
	if a.closeLog != nil {
		a.closeLog()
	}
	if err != nil {
		fmt.Fprintln(os.Stderr, "ferry:", err)
		return 1
	}
	return 0
}

func (a *app) rootCmd() *cobra.Command {
	root := &cobra.Command{
		Use:   "ferry",
		Short: "Sync bookmarks, cookies and settings between your browsers",
		Long: `Ferry keeps your browsers on the same page: it copies bookmarks from your
primary browser to the others (or fully syncs them), optionally syncs session
cookies for chosen sites, and suggests matching settings.

Run without arguments the first time to set things up.`,
		Version:           version.Version,
		SilenceUsage:      true,
		SilenceErrors:     true,
		PersistentPreRunE: a.setup,
		RunE: func(cmd *cobra.Command, args []string) error {
			return a.printStatus()
		},
	}
	root.SetVersionTemplate(version.String() + "\n")
	pf := root.PersistentFlags()
	pf.StringVarP(&a.confPath, "config", "c", "", "config file (default $FERRY_CONF or $PWD/.conf)")
	pf.StringVar(&a.envFile, "env-file", "", ".env file to source first (default $PWD/.env)")
	pf.StringVarP(&a.primary, "primary", "p", "", "primary browser id (overrides config and FERRY_PRIMARY)")
	pf.IntVar(&a.priority, "priority", -1, "priority 0-100 for the primary browser (0 = automatic)")
	pf.BoolVar(&a.fullSync, "full-sync", false, "bookmarks full sync instead of import folders")
	pf.StringVar(&a.whitelist, "cookies-whitelist", "", "path to a cookies-whitelist.conf")
	pf.StringVar(&a.prefsFile, "browser-prefs", "", "path to a browser-prefs.conf with extra settings mappings")
	pf.StringVar(&a.logLevel, "log-level", "", "debug, info, warn or error")
	pf.BoolVarP(&a.verbose, "verbose", "v", false, "also print log lines to stderr")
	pf.BoolVarP(&a.quiet, "quiet", "q", false, "print only errors")

	root.AddCommand(
		a.initCmd(), a.statusCmd(), a.browsersCmd(), a.checkCmd(), a.syncCmd(), a.runCmd(),
		a.exportCmd(), a.cookiesCmd(), a.prefsCmd(), a.extensionsCmd(), a.configCmd(),
		a.remoteCmd(), a.serviceCmd(), a.dashboardCmd(), a.versionCmd(),
	)
	return root
}

// setup sources .env, loads the config (running onboarding on first run),
// applies env and flag overrides, and opens state and logging.
func (a *app) setup(cmd *cobra.Command, args []string) error {
	if cmd.Annotations[noConfig] == "true" || cmd.Name() == "help" || cmd.Name() == "completion" {
		return nil
	}
	// 1. .env first, so it can set FERRY_CONF and everything else.
	envFile := a.envFile
	if envFile == "" {
		envFile = ".env"
	}
	if _, err := config.LoadDotEnv(envFile); err != nil {
		return fmt.Errorf("load %s: %w", envFile, err)
	}
	// 2. Config path: flag > FERRY_CONF > $PWD/.conf.
	path := a.confPath
	if path == "" {
		path = os.Getenv(config.EnvConf)
	}
	if path == "" {
		path = config.DefaultConfName
	}
	cfg, err := config.Load(path)
	switch {
	case errors.Is(err, config.ErrNotFound):
		if cmd.Name() == "init" {
			cfg = config.Default()
			if err := cfg.SetPath(path); err != nil {
				return err
			}
			break
		}
		if !a.interactive() {
			return fmt.Errorf("%w; run `ferry` interactively once to create it", err)
		}
		fmt.Fprintf(a.out, "No configuration found at %s, so this looks like a first run.\n\n", path)
		if cfg, err = a.onboard(path); err != nil {
			return err
		}
	case err != nil:
		return err
	}
	// Keep a pristine copy for editing.
	a.fileCfg = cfg
	if eff, err := config.Load(cfg.Path()); err == nil {
		a.cfg = eff
	} else {
		a.cfg = cfg
	}
	// 3. Environment, then flags.
	if err := a.cfg.ApplyEnv(); err != nil {
		return err
	}
	if err := a.applyFlags(cmd); err != nil {
		return err
	}
	if err := a.cfg.Validate(); err != nil {
		return fmt.Errorf("invalid configuration in %s: %w", a.cfg.Path(), err)
	}
	// 4. State and logging.
	dir, err := state.Dir(a.cfg.ResolvePath(a.cfg.General.StateDir))
	if err != nil {
		return err
	}
	if a.store, err = state.Open(dir); err != nil {
		return err
	}
	level := a.cfg.General.LogLevel
	if a.verbose && level != "debug" {
		level = "debug"
	}
	a.log, a.closeLog, err = logx.New(a.store.LogPath(), level, a.verbose)
	return err
}

func (a *app) applyFlags(cmd *cobra.Command) error {
	f := cmd.Flags()
	if f.Changed("primary") {
		a.cfg.General.Primary = a.primary
	}
	if f.Changed("priority") {
		if err := a.cfg.SetPrimaryPriority(a.priority); err != nil {
			return err
		}
	}
	if f.Changed("full-sync") {
		if a.fullSync {
			a.cfg.Bookmarks.Mode = config.ModeFull
		} else {
			a.cfg.Bookmarks.Mode = config.ModeImport
		}
	}
	if f.Changed("cookies-whitelist") {
		a.cfg.Cookies.WhitelistFile = a.whitelist
	}
	if f.Changed("browser-prefs") {
		a.cfg.Prefs.MappingFile = a.prefsFile
	}
	if f.Changed("log-level") {
		a.cfg.General.LogLevel = a.logLevel
	}
	return nil
}

func (a *app) interactive() bool {
	if f, ok := a.in.(*os.File); ok {
		return term.IsTerminal(int(f.Fd()))
	}
	return false
}

func (a *app) onboard(path string) (*config.Config, error) {
	cfg := config.Default()
	if err := cfg.SetPath(path); err != nil {
		return nil, err
	}
	p := onboard.NewPrompter(a.in, a.out)
	cfg, err := onboard.Run(p, cfg)
	if err != nil {
		return nil, err
	}
	if err := cfg.Save(); err != nil {
		return nil, err
	}
	fmt.Fprintf(a.out, "\nYour settings are saved in %s\n", cfg.Path())
	fmt.Fprintln(a.out, "Edit them any time with `ferry config`, by hand, or in `ferry dashboard`.")
	fmt.Fprintln(a.out)
	if p.YesNo("Install Ferry as a background service so it runs on schedule?", true) {
		a.cfg, a.fileCfg = cfg, cfg
		if err := a.installService(cfg.Schedule.MaintenanceWindow); err != nil {
			fmt.Fprintln(a.out, "Service install failed:", err)
			fmt.Fprintln(a.out, "You can retry later with `ferry service install`.")
		}
	} else {
		fmt.Fprintln(a.out, "Skipped. Install it later with `ferry service install`.")
	}
	fmt.Fprintln(a.out)
	return cfg, nil
}

func (a *app) engine() *syncer.Engine {
	return &syncer.Engine{Cfg: a.cfg, Store: a.store, Log: a.log}
}

func (a *app) printf(format string, args ...any) {
	if !a.quiet {
		fmt.Fprintf(a.out, format, args...)
	}
}

func absPath(p string) string {
	if abs, err := filepath.Abs(p); err == nil {
		return abs
	}
	return p
}
