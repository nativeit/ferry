package cli

import (
	"fmt"
	"os"
	"sort"
	"strconv"
	"strings"

	"github.com/BurntSushi/toml"
	"github.com/spf13/cobra"

	"code.dev.nativeit.net/nativeit/ferry/internal/browser"
	"code.dev.nativeit.net/nativeit/ferry/internal/config"
)

type field struct {
	get func(c *config.Config) string
	set func(c *config.Config, v string) error
}

func boolField(p func(c *config.Config) *bool) field {
	return field{
		get: func(c *config.Config) string { return strconv.FormatBool(*p(c)) },
		set: func(c *config.Config, v string) error {
			b, err := config.ParseBool(v)
			if err == nil {
				*p(c) = b
			}
			return err
		},
	}
}

func strField(p func(c *config.Config) *string) field {
	return field{
		get: func(c *config.Config) string { return *p(c) },
		set: func(c *config.Config, v string) error { *p(c) = v; return nil },
	}
}

var fields = map[string]field{
	"general.primary":             strField(func(c *config.Config) *string { return &c.General.Primary }),
	"general.log_level":           strField(func(c *config.Config) *string { return &c.General.LogLevel }),
	"general.state_dir":           strField(func(c *config.Config) *string { return &c.General.StateDir }),
	"schedule.maintenance_window": strField(func(c *config.Config) *string { return &c.Schedule.MaintenanceWindow }),
	"schedule.check_interval":     strField(func(c *config.Config) *string { return &c.Schedule.CheckInterval }),
	"bookmarks.enabled":           boolField(func(c *config.Config) *bool { return &c.Bookmarks.Enabled }),
	"bookmarks.mode":              strField(func(c *config.Config) *string { return &c.Bookmarks.Mode }),
	"bookmarks.import_folder":     strField(func(c *config.Config) *string { return &c.Bookmarks.ImportFolder }),
	"cookies.enabled":             boolField(func(c *config.Config) *bool { return &c.Cookies.Enabled }),
	"cookies.whitelist_file":      strField(func(c *config.Config) *string { return &c.Cookies.WhitelistFile }),
	"cookies.auto_common":         boolField(func(c *config.Config) *bool { return &c.Cookies.AutoCommon }),
	"cookies.domains": {
		get: func(c *config.Config) string { return strings.Join(c.Cookies.Domains, ",") },
		set: func(c *config.Config, v string) error {
			c.Cookies.Domains = nil
			for _, d := range strings.Split(v, ",") {
				if d = strings.TrimSpace(d); d != "" {
					c.Cookies.Domains = append(c.Cookies.Domains, d)
				}
			}
			return nil
		},
	},
	"prefs.enabled":      boolField(func(c *config.Config) *bool { return &c.Prefs.Enabled }),
	"prefs.mapping_file": strField(func(c *config.Config) *string { return &c.Prefs.MappingFile }),
	"extensions.enabled": boolField(func(c *config.Config) *bool { return &c.Extensions.Enabled }),
}

func fieldNames() string {
	var ks []string
	for k := range fields {
		ks = append(ks, k)
	}
	sort.Strings(ks)
	return strings.Join(ks, "\n  ")
}

func (a *app) configCmd() *cobra.Command {
	c := &cobra.Command{Use: "config", Short: "Show or change settings in the .conf file"}
	c.AddCommand(
		&cobra.Command{Use: "path", Short: "Print the config file path",
			RunE: func(cmd *cobra.Command, args []string) error { fmt.Fprintln(a.out, a.fileCfg.Path()); return nil }},
		&cobra.Command{Use: "show", Short: "Print the effective config (file + env + flags)",
			RunE: func(cmd *cobra.Command, args []string) error {
				data, err := a.cfg.Marshal()
				if err == nil {
					_, err = a.out.Write(data)
				}
				return err
			}},
		&cobra.Command{Use: "get KEY", Short: "Print one setting", Args: cobra.ExactArgs(1),
			Long: "Keys:\n  " + fieldNames(),
			RunE: func(cmd *cobra.Command, args []string) error {
				f, ok := fields[args[0]]
				if !ok {
					return fmt.Errorf("unknown key %q; keys:\n  %s", args[0], fieldNames())
				}
				fmt.Fprintln(a.out, f.get(a.cfg))
				return nil
			}},
		&cobra.Command{Use: "set KEY VALUE", Short: "Change one setting in the .conf file", Args: cobra.ExactArgs(2),
			Long: "Keys:\n  " + fieldNames(),
			RunE: func(cmd *cobra.Command, args []string) error {
				f, ok := fields[args[0]]
				if !ok {
					return fmt.Errorf("unknown key %q; keys:\n  %s", args[0], fieldNames())
				}
				if err := f.set(a.fileCfg, args[1]); err != nil {
					return err
				}
				return a.saveFileCfg()
			}},
		a.configExportCmd(), a.configImportCmd(), a.configBrowserCmd(),
	)
	return c
}

func (a *app) saveFileCfg() error {
	if err := a.fileCfg.Validate(); err != nil {
		return err
	}
	if err := a.fileCfg.Save(); err != nil {
		return err
	}
	a.printf("Saved %s\n", a.fileCfg.Path())
	return nil
}

func (a *app) configExportCmd() *cobra.Command {
	var out string
	cmd := &cobra.Command{Use: "export", Short: "Export preferences (the .conf contents)",
		RunE: func(cmd *cobra.Command, args []string) error {
			data, err := a.fileCfg.Marshal()
			if err != nil {
				return err
			}
			if out == "" || out == "-" {
				_, err = a.out.Write(data)
				return err
			}
			return os.WriteFile(out, data, 0o600)
		}}
	cmd.Flags().StringVarP(&out, "output", "o", "", "file to write (default stdout)")
	return cmd
}

func (a *app) configImportCmd() *cobra.Command {
	return &cobra.Command{Use: "import FILE", Short: "Replace preferences with an exported file", Args: cobra.ExactArgs(1),
		RunE: func(cmd *cobra.Command, args []string) error {
			next := config.Default()
			if _, err := toml.DecodeFile(args[0], next); err != nil {
				return err
			}
			if err := next.SetPath(a.fileCfg.Path()); err != nil {
				return err
			}
			a.fileCfg = next
			return a.saveFileCfg()
		}}
}

func (a *app) configBrowserCmd() *cobra.Command {
	c := &cobra.Command{Use: "browser", Short: "Add, change or remove configured browsers"}
	var prio int
	var profile string
	var disabled bool
	add := &cobra.Command{Use: "add ID", Short: "Add or update a browser", Args: cobra.ExactArgs(1),
		RunE: func(cmd *cobra.Command, args []string) error {
			id := args[0]
			if _, ok := browser.KindByID(id); !ok {
				return fmt.Errorf("unknown browser %q (known: %s)", id, strings.Join(browser.IDs(), ", "))
			}
			if prio < 0 || prio > 100 {
				return fmt.Errorf("priority must be 0-100")
			}
			b := a.fileCfg.Browser(id)
			if b == nil {
				a.fileCfg.Browsers = append(a.fileCfg.Browsers, config.BrowserConfig{ID: id})
				b = &a.fileCfg.Browsers[len(a.fileCfg.Browsers)-1]
			}
			if cmd.Flags().Changed("priority") || b.Priority == 0 {
				b.Priority = prio
			}
			if cmd.Flags().Changed("profile") {
				b.Profile = profile
			}
			b.Enabled = !disabled
			return a.saveFileCfg()
		}}
	add.Flags().IntVar(&prio, "priority", 0, "priority 0-100 (0 = automatic)")
	add.Flags().StringVar(&profile, "profile", "", "profile name or path (default: browser's default profile)")
	add.Flags().BoolVar(&disabled, "disabled", false, "add but keep disabled")
	rm := &cobra.Command{Use: "remove ID", Aliases: []string{"rm"}, Short: "Remove a browser", Args: cobra.ExactArgs(1),
		RunE: func(cmd *cobra.Command, args []string) error {
			if !a.fileCfg.RemoveBrowser(args[0]) {
				return fmt.Errorf("%q is not configured", args[0])
			}
			if a.fileCfg.General.Primary == args[0] {
				a.fileCfg.General.Primary = ""
			}
			return a.saveFileCfg()
		}}
	c.AddCommand(add, rm)
	return c
}
