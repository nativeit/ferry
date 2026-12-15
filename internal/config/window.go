package config

import (
	"fmt"
	"regexp"
	"strconv"
	"strings"
)

var dailyRe = regexp.MustCompile(`^([01]?\d|2[0-3]):([0-5]\d)(?::([0-5]\d))?$`)

// ParseWindow turns a maintenance window into a systemd OnCalendar
// expression. A plain "HH:MM[:SS]" means daily at that time; anything else is
// passed through as an OnCalendar expression. Empty means daily at 00:00:00.
func ParseWindow(w string) (string, error) {
	w = strings.TrimSpace(w)
	if w == "" {
		return "*-*-* 00:00:00", nil
	}
	if m := dailyRe.FindStringSubmatch(w); m != nil {
		sec := m[3]
		if sec == "" {
			sec = "00"
		}
		h, _ := strconv.Atoi(m[1])
		return fmt.Sprintf("*-*-* %02d:%s:%s", h, m[2], sec), nil
	}
	if strings.ContainsAny(w, "\n;") {
		return "", fmt.Errorf("maintenance window %q contains invalid characters", w)
	}
	return w, nil
}
