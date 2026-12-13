//go:build !linux

package service

import "errors"

// ErrUnsupported is returned on operating systems without an implementation yet.
// TODO(darwin): launchd LaunchAgent with RunAtLoad + StartInterval and StartCalendarInterval.
// TODO(windows): Task Scheduler tasks with logon + hourly triggers and a daily trigger.
var ErrUnsupported = errors.New("service install is not supported on this OS yet")

// Render is not implemented on this OS yet.
func Render(s Spec) (map[string]string, error) { return nil, ErrUnsupported }

// ValidateCalendar accepts anything on this OS for now.
func ValidateCalendar(expr string) error { return nil }

// Install is not implemented on this OS yet.
func Install(s Spec) ([]string, error) { return nil, ErrUnsupported }

// Uninstall is not implemented on this OS yet.
func Uninstall() error { return ErrUnsupported }

// Status is not implemented on this OS yet.
func Status() (string, error) { return "", ErrUnsupported }

// Installed reports false on this OS.
func Installed() bool { return false }
