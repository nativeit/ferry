// Package service installs Ferry as a lightweight per-user scheduled job.
//
// There is no resident daemon: the OS scheduler starts a short "ferry check"
// at login and hourly, and "ferry run --scheduled" in the maintenance window.
package service

import (
	"fmt"
	"strings"
	"time"
)

// Spec describes what to install.
type Spec struct {
	Exe           string // absolute path of the ferry binary
	ConfPath      string // absolute path of the .conf file
	WorkDir       string // working directory (where .env is read from)
	OnCalendar    string // maintenance window as a systemd OnCalendar expression
	CheckInterval time.Duration
}

func (s Spec) validate() error {
	if s.Exe == "" || s.ConfPath == "" {
		return fmt.Errorf("service spec needs the binary and config paths")
	}
	if s.CheckInterval <= 0 {
		return fmt.Errorf("check interval must be positive")
	}
	return nil
}

// quote quotes an argument for a systemd ExecStart line.
func quote(s string) string {
	if !strings.ContainsAny(s, " \t\"'\\") {
		return s
	}
	return `"` + strings.NewReplacer(`\`, `\\`, `"`, `\"`).Replace(s) + `"`
}
