// Package browser knows which browsers exist, where their profiles live,
// whether they are running and which one is the system default.
package browser

import (
	"bufio"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"sort"
	"strings"
)

// Engine is a browser engine family. Data formats are shared per engine.
type Engine string

// Engines.
const (
	Chromium Engine = "chromium"
	Gecko    Engine = "gecko"
	WebKit   Engine = "webkit"
)

// Kind describes a browser product.
type Kind struct {
	ID     string
	Name   string
	Engine Engine
	// Processes are process names (as in /proc/<pid>/comm) that mean the
	// browser is running.
	Processes []string
	// DesktopIDs are .desktop file ids (Linux) used to recognize the default browser.
	DesktopIDs []string
	// KeyringApps are Secret Service "application" attributes holding the
	// cookie encryption password (Chromium family on Linux).
	KeyringApps []string
	// dataDirs are candidate user-data directories, relative to $HOME.
	dataDirs []string
}

// Browser is a detected installation with a resolved profile directory.
type Browser struct {
	Kind
	// DataDir is the browser's user-data root (e.g. ~/.config/google-chrome).
	DataDir string
	// Profile is the absolute profile directory in use.
	Profile string
}

func (b *Browser) String() string { return fmt.Sprintf("%s (%s)", b.Name, b.Profile) }

// Kinds returns all known browser kinds for this OS, sorted by id.
func Kinds() []Kind {
	ks := append([]Kind(nil), kinds...)
	sort.Slice(ks, func(i, j int) bool { return ks[i].ID < ks[j].ID })
	return ks
}

// KindByID looks a browser kind up by id.
func KindByID(id string) (Kind, bool) {
	id = strings.ToLower(strings.TrimSpace(id))
	for _, k := range kinds {
		if k.ID == id {
			return k, true
		}
	}
	return Kind{}, false
}

// ErrNotInstalled means no data directory was found for a browser.
var ErrNotInstalled = errors.New("browser not found on this system")

// Detect returns every browser whose data directory exists.
func Detect() []*Browser {
	var out []*Browser
	for _, k := range Kinds() {
		if b, err := Find(k.ID, ""); err == nil {
			out = append(out, b)
		}
	}
	return out
}

// Find locates browser id. profile may be empty (use the browser's default
// profile), a profile name (e.g. "Profile 1" or "abcd.default-release") or an
// absolute path.
func Find(id, profile string) (*Browser, error) {
	k, ok := KindByID(id)
	if !ok {
		return nil, fmt.Errorf("unknown browser %q (known: %s)", id, strings.Join(IDs(), ", "))
	}
	home, err := os.UserHomeDir()
	if err != nil {
		return nil, err
	}
	for _, rel := range k.dataDirs {
		dir := filepath.Join(home, rel)
		if st, err := os.Stat(dir); err != nil || !st.IsDir() {
			continue
		}
		b := &Browser{Kind: k, DataDir: dir}
		if filepath.IsAbs(profile) {
			b.Profile = profile
		} else if b.Profile, err = defaultProfile(k.Engine, dir, profile); err != nil {
			continue
		}
		if st, err := os.Stat(b.Profile); err != nil || !st.IsDir() {
			continue
		}
		return b, nil
	}
	return nil, fmt.Errorf("%s: %w", k.Name, ErrNotInstalled)
}

// IDs lists known browser ids.
func IDs() []string {
	var ids []string
	for _, k := range Kinds() {
		ids = append(ids, k.ID)
	}
	return ids
}

func defaultProfile(e Engine, dataDir, name string) (string, error) {
	switch e {
	case Chromium:
		if name == "" {
			name = chromiumLastUsed(dataDir)
		}
		return filepath.Join(dataDir, name), nil
	case Gecko:
		return firefoxProfile(dataDir, name)
	case WebKit:
		return dataDir, nil
	}
	return "", fmt.Errorf("unsupported engine %s", e)
}

func chromiumLastUsed(dataDir string) string {
	data, err := os.ReadFile(filepath.Join(dataDir, "Local State"))
	if err == nil {
		var ls struct {
			Profile struct {
				LastUsed string `json:"last_used"`
			} `json:"profile"`
		}
		if json.Unmarshal(data, &ls) == nil && ls.Profile.LastUsed != "" {
			return ls.Profile.LastUsed
		}
	}
	return "Default"
}

// firefoxProfile resolves a Firefox profile from profiles.ini. With an empty
// name it prefers the [Install*] default, then the [Profile*] marked Default=1,
// then the first profile.
func firefoxProfile(dataDir, name string) (string, error) {
	f, err := os.Open(filepath.Join(dataDir, "profiles.ini"))
	if err != nil {
		return "", err
	}
	defer f.Close()

	type section struct {
		name string
		kv   map[string]string
	}
	var secs []*section
	sc := bufio.NewScanner(f)
	for sc.Scan() {
		line := strings.TrimSpace(sc.Text())
		switch {
		case line == "" || strings.HasPrefix(line, ";") || strings.HasPrefix(line, "#"):
		case strings.HasPrefix(line, "[") && strings.HasSuffix(line, "]"):
			secs = append(secs, &section{name: line[1 : len(line)-1], kv: map[string]string{}})
		case len(secs) > 0:
			if k, v, ok := strings.Cut(line, "="); ok {
				secs[len(secs)-1].kv[strings.TrimSpace(k)] = strings.TrimSpace(v)
			}
		}
	}
	if err := sc.Err(); err != nil {
		return "", err
	}
	resolve := func(p string, rel bool) string {
		if rel {
			return filepath.Join(dataDir, filepath.FromSlash(p))
		}
		return p
	}
	var profiles []*section
	for _, s := range secs {
		if strings.HasPrefix(s.name, "Profile") {
			profiles = append(profiles, s)
		}
	}
	if name != "" {
		for _, s := range profiles {
			if s.kv["Name"] == name || filepath.Base(s.kv["Path"]) == name {
				return resolve(s.kv["Path"], s.kv["IsRelative"] != "0"), nil
			}
		}
		return filepath.Join(dataDir, name), nil
	}
	for _, s := range secs {
		if strings.HasPrefix(s.name, "Install") && s.kv["Default"] != "" {
			// Install defaults are relative to the data dir.
			return resolve(s.kv["Default"], true), nil
		}
	}
	for _, s := range profiles {
		if s.kv["Default"] == "1" {
			return resolve(s.kv["Path"], s.kv["IsRelative"] != "0"), nil
		}
	}
	if len(profiles) > 0 {
		return resolve(profiles[0].kv["Path"], profiles[0].kv["IsRelative"] != "0"), nil
	}
	return "", errors.New("no profiles in profiles.ini")
}

// ByDesktopID maps a .desktop id (e.g. "firefox_firefox.desktop") to a kind.
func ByDesktopID(desktop string) (Kind, bool) {
	desktop = strings.TrimSpace(desktop)
	for _, k := range kinds {
		for _, d := range k.DesktopIDs {
			if strings.EqualFold(d, desktop) {
				return k, true
			}
		}
	}
	return Kind{}, false
}
