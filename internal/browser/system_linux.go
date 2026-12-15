package browser

import (
	"bufio"
	"context"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"time"
)

// SystemDefault returns the desktop's default web browser kind.
func SystemDefault() (Kind, bool) {
	// 1. mimeapps.list (cheap, no subprocess).
	var dirs []string
	if x := os.Getenv("XDG_CONFIG_HOME"); x != "" {
		dirs = append(dirs, x)
	}
	if home, err := os.UserHomeDir(); err == nil {
		dirs = append(dirs, filepath.Join(home, ".config"), filepath.Join(home, ".local/share/applications"))
	}
	for _, d := range dirs {
		if id := mimeDefault(filepath.Join(d, "mimeapps.list")); id != "" {
			if k, ok := ByDesktopID(id); ok {
				return k, true
			}
		}
	}
	// 2. xdg-settings.
	ctx, cancel := context.WithTimeout(context.Background(), 3*time.Second)
	defer cancel()
	out, err := exec.CommandContext(ctx, "xdg-settings", "get", "default-web-browser").Output()
	if err == nil {
		if k, ok := ByDesktopID(strings.TrimSpace(string(out))); ok {
			return k, true
		}
	}
	return Kind{}, false
}

func mimeDefault(path string) string {
	f, err := os.Open(path)
	if err != nil {
		return ""
	}
	defer f.Close()
	inDefaults := false
	sc := bufio.NewScanner(f)
	for sc.Scan() {
		line := strings.TrimSpace(sc.Text())
		if strings.HasPrefix(line, "[") {
			inDefaults = line == "[Default Applications]"
			continue
		}
		if !inDefaults {
			continue
		}
		k, v, ok := strings.Cut(line, "=")
		if ok && (k == "x-scheme-handler/https" || k == "x-scheme-handler/http") {
			return strings.TrimSpace(strings.Split(v, ";")[0])
		}
	}
	return ""
}

// Running reports whether any process of this browser runs for the current user.
func (k Kind) Running() bool {
	ents, err := os.ReadDir("/proc")
	if err != nil {
		return false
	}
	uid := os.Getuid()
	for _, e := range ents {
		if !e.IsDir() || e.Name()[0] < '0' || e.Name()[0] > '9' {
			continue
		}
		dir := filepath.Join("/proc", e.Name())
		if info, err := os.Stat(dir); err != nil || !ownedBy(info, uid) {
			continue
		}
		comm, err := os.ReadFile(filepath.Join(dir, "comm"))
		if err != nil {
			continue
		}
		name := strings.TrimSpace(string(comm))
		for _, p := range k.Processes {
			if name == p || (len(p) > 15 && name == p[:15]) {
				return true
			}
		}
	}
	return false
}
