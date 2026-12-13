package cli

import (
	"fmt"
	"os"
	"path/filepath"
	"sort"
	"time"

	"github.com/spf13/cobra"

	"code.dev.nativeit.net/nativeit/ferry/internal/config"
	"code.dev.nativeit.net/nativeit/ferry/internal/service"
)

func (a *app) serviceSpec(window string) (service.Spec, error) {
	exe, err := os.Executable()
	if err != nil {
		return service.Spec{}, err
	}
	if exe, err = filepath.EvalSymlinks(exe); err != nil {
		return service.Spec{}, err
	}
	cal, err := config.ParseWindow(window)
	if err != nil {
		return service.Spec{}, err
	}
	interval, err := time.ParseDuration(a.cfg.Schedule.CheckInterval)
	if err != nil || interval < time.Minute {
		interval = time.Hour
	}
	conf := absPath(a.fileCfg.Path())
	return service.Spec{Exe: exe, ConfPath: conf, WorkDir: filepath.Dir(conf), OnCalendar: cal, CheckInterval: interval}, nil
}

func (a *app) installService(window string) error {
	spec, err := a.serviceSpec(window)
	if err != nil {
		return err
	}
	files, err := service.Install(spec)
	if err != nil {
		return err
	}
	for _, f := range files {
		a.printf("wrote %s\n", f)
	}
	a.printf("Service installed: change check at login and every %s, sync window %s.\n", spec.CheckInterval, spec.OnCalendar)
	a.printf("Note: user timers run while you are logged in; a missed window runs at your next login.\n")
	return nil
}

func (a *app) serviceCmd() *cobra.Command {
	c := &cobra.Command{Use: "service", Short: "Install or remove the background schedule"}
	var window string
	install := &cobra.Command{Use: "install", Short: "Install the per-user scheduled service",
		RunE: func(cmd *cobra.Command, args []string) error {
			if cmd.Flags().Changed("window") {
				if _, err := config.ParseWindow(window); err != nil {
					return err
				}
				a.fileCfg.Schedule.MaintenanceWindow = window
				a.cfg.Schedule.MaintenanceWindow = window
				if err := a.saveFileCfg(); err != nil {
					return err
				}
			}
			return a.installService(a.cfg.Schedule.MaintenanceWindow)
		}}
	install.Flags().StringVarP(&window, "window", "w", "", "maintenance window: HH:MM[:SS] daily or a systemd calendar expression")
	print := &cobra.Command{Use: "print", Short: "Print the unit files without installing",
		RunE: func(cmd *cobra.Command, args []string) error {
			spec, err := a.serviceSpec(a.cfg.Schedule.MaintenanceWindow)
			if err != nil {
				return err
			}
			units, err := service.Render(spec)
			if err != nil {
				return err
			}
			var names []string
			for n := range units {
				names = append(names, n)
			}
			sort.Strings(names)
			for _, n := range names {
				fmt.Fprintf(a.out, "# %s\n%s\n", n, units[n])
			}
			return nil
		}}
	c.AddCommand(install, print,
		&cobra.Command{Use: "uninstall", Short: "Remove the scheduled service",
			RunE: func(cmd *cobra.Command, args []string) error {
				if err := service.Uninstall(); err != nil {
					return err
				}
				a.printf("Service removed.\n")
				return nil
			}},
		&cobra.Command{Use: "status", Short: "Show the timers",
			RunE: func(cmd *cobra.Command, args []string) error {
				out, err := service.Status()
				fmt.Fprint(a.out, out)
				return err
			}},
	)
	return c
}
