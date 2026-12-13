package service

import (
	"context"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"time"
)

// Unit names.
const (
	CheckService = "ferry-check.service"
	CheckTimer   = "ferry-check.timer"
	SyncService  = "ferry-sync.service"
	SyncTimer    = "ferry-sync.timer"
)

func unitDir() (string, error) {
	if x := os.Getenv("XDG_CONFIG_HOME"); x != "" {
		return filepath.Join(x, "systemd", "user"), nil
	}
	home, err := os.UserHomeDir()
	if err != nil {
		return "", err
	}
	return filepath.Join(home, ".config", "systemd", "user"), nil
}

// Render returns the unit files for spec, keyed by file name.
func Render(s Spec) (map[string]string, error) {
	if err := s.validate(); err != nil {
		return nil, err
	}
	exec := func(args ...string) string {
		parts := []string{quote(s.Exe), "--config", quote(s.ConfPath)}
		for _, a := range args {
			parts = append(parts, quote(a))
		}
		return strings.Join(parts, " ")
	}
	common := fmt.Sprintf(`[Service]
Type=oneshot
WorkingDirectory=%s
Nice=19
IOSchedulingClass=idle
CPUSchedulingPolicy=batch
`, quote(s.WorkDir))

	return map[string]string{
		CheckService: "[Unit]\nDescription=Ferry: quick check for browser data changes\n\n" + common +
			"ExecStart=" + exec("check", "--quiet") + "\n",
		CheckTimer: fmt.Sprintf(`[Unit]
Description=Ferry: change check at login and every %s

[Timer]
OnStartupSec=2min
OnUnitActiveSec=%s
AccuracySec=5min
RandomizedDelaySec=2min

[Install]
WantedBy=timers.target
`, s.CheckInterval, systemdDuration(s.CheckInterval)),
		SyncService: "[Unit]\nDescription=Ferry: sync browsers in the maintenance window (only if changes are pending)\n\n" + common +
			"ExecStart=" + exec("run", "--scheduled") + "\n",
		SyncTimer: fmt.Sprintf(`[Unit]
Description=Ferry: maintenance window

[Timer]
OnCalendar=%s
Persistent=true
AccuracySec=1min

[Install]
WantedBy=timers.target
`, s.OnCalendar),
	}, nil
}

func systemdDuration(d time.Duration) string {
	if d%time.Hour == 0 {
		return fmt.Sprintf("%dh", d/time.Hour)
	}
	if d%time.Minute == 0 {
		return fmt.Sprintf("%dmin", d/time.Minute)
	}
	return fmt.Sprintf("%ds", d/time.Second)
}

func systemctl(args ...string) (string, error) {
	ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
	defer cancel()
	out, err := exec.CommandContext(ctx, "systemctl", append([]string{"--user"}, args...)...).CombinedOutput()
	if err != nil {
		return string(out), fmt.Errorf("systemctl --user %s: %w: %s", strings.Join(args, " "), err, strings.TrimSpace(string(out)))
	}
	return string(out), nil
}

// ValidateCalendar checks an OnCalendar expression with systemd-analyze when available.
func ValidateCalendar(expr string) error {
	if _, err := exec.LookPath("systemd-analyze"); err != nil {
		return nil
	}
	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()
	out, err := exec.CommandContext(ctx, "systemd-analyze", "calendar", expr).CombinedOutput()
	if err != nil {
		return fmt.Errorf("invalid maintenance window %q: %s", expr, strings.TrimSpace(string(out)))
	}
	return nil
}

// Install writes the units and enables the timers.
func Install(s Spec) ([]string, error) {
	if err := ValidateCalendar(s.OnCalendar); err != nil {
		return nil, err
	}
	units, err := Render(s)
	if err != nil {
		return nil, err
	}
	dir, err := unitDir()
	if err != nil {
		return nil, err
	}
	if err := os.MkdirAll(dir, 0o755); err != nil {
		return nil, err
	}
	var written []string
	for name, body := range units {
		p := filepath.Join(dir, name)
		if err := os.WriteFile(p, []byte(body), 0o644); err != nil {
			return written, err
		}
		written = append(written, p)
	}
	if _, err := systemctl("daemon-reload"); err != nil {
		return written, err
	}
	if _, err := systemctl("enable", "--now", CheckTimer, SyncTimer); err != nil {
		return written, err
	}
	return written, nil
}

// Uninstall disables the timers and removes the units.
func Uninstall() error {
	_, _ = systemctl("disable", "--now", CheckTimer, SyncTimer)
	dir, err := unitDir()
	if err != nil {
		return err
	}
	for _, n := range []string{CheckService, CheckTimer, SyncService, SyncTimer} {
		if err := os.Remove(filepath.Join(dir, n)); err != nil && !os.IsNotExist(err) {
			return err
		}
	}
	_, err = systemctl("daemon-reload")
	return err
}

// Status returns the timers' state as reported by systemd.
func Status() (string, error) {
	return systemctl("list-timers", "--all", "--no-pager", CheckTimer, SyncTimer)
}

// Installed reports whether the unit files exist.
func Installed() bool {
	dir, err := unitDir()
	if err != nil {
		return false
	}
	_, err = os.Stat(filepath.Join(dir, SyncTimer))
	return err == nil
}
