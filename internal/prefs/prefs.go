// Package prefs reads and translates browser settings between Chromium and
// Firefox. Nothing is changed without explicit approval: Diff only reports,
// Apply writes the proposals the caller approved.
package prefs

import (
	"bufio"
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"regexp"
	"strconv"
	"strings"

	"github.com/BurntSushi/toml"

	"code.dev.nativeit.net/nativeit/ferry/internal/browser"
	"code.dev.nativeit.net/nativeit/ferry/internal/config"
)

// Mapping links one setting across engines.
type Mapping struct {
	Name     string `toml:"name"`
	Chromium string `toml:"chromium"` // dotted path in Preferences JSON
	Firefox  string `toml:"firefox"`  // pref name in prefs.js
	// Invert flips booleans when translating.
	Invert bool `toml:"invert"`
	// Values translates Chromium values (as strings) to Firefox values.
	Values map[string]string `toml:"values"`
}

// Builtin mappings. Users can add more with a browser-prefs.conf.
var Builtin = []Mapping{
	{Name: "homepage", Chromium: "homepage", Firefox: "browser.startup.homepage"},
	{Name: "download_dir", Chromium: "download.default_directory", Firefox: "browser.download.dir"},
	{Name: "ask_where_to_save", Chromium: "download.prompt_for_download", Firefox: "browser.download.useDownloadDir", Invert: true},
	{Name: "do_not_track", Chromium: "enable_do_not_track", Firefox: "privacy.donottrackheader.enabled"},
	{Name: "save_passwords", Chromium: "credentials_enable_service", Firefox: "signon.rememberSignons"},
	{Name: "autofill_addresses", Chromium: "autofill.profile_enabled", Firefox: "extensions.formautofill.addresses.enabled"},
	{Name: "autofill_cards", Chromium: "autofill.credit_card_enabled", Firefox: "extensions.formautofill.creditCards.enabled"},
	{Name: "restore_session", Chromium: "session.restore_on_startup", Firefox: "browser.startup.page",
		Values: map[string]string{"1": "3", "4": "1", "5": "1"}},
}

// LoadMappings returns the builtin mappings plus those in file (if any);
// entries in the file override builtins with the same name.
func LoadMappings(file string) ([]Mapping, error) {
	ms := append([]Mapping(nil), Builtin...)
	if file == "" {
		return ms, nil
	}
	var doc struct {
		Pref []Mapping `toml:"pref"`
	}
	if _, err := toml.DecodeFile(file, &doc); err != nil {
		return nil, fmt.Errorf("browser prefs %s: %w", file, err)
	}
	for _, m := range doc.Pref {
		replaced := false
		for i := range ms {
			if ms[i].Name == m.Name {
				ms[i], replaced = m, true
			}
		}
		if !replaced {
			ms = append(ms, m)
		}
	}
	return ms, nil
}

// Values maps pref names (engine-specific) to values.
type Values map[string]any

// Read loads a browser's settings.
func Read(b *browser.Browser) (Values, error) {
	switch b.Engine {
	case browser.Chromium:
		return readChromium(filepath.Join(b.Profile, "Preferences"))
	case browser.Gecko:
		v, err := readFirefox(filepath.Join(b.Profile, "prefs.js"))
		if err != nil {
			return nil, err
		}
		u, err := readFirefox(filepath.Join(b.Profile, "user.js"))
		if err == nil {
			for k, x := range u {
				v[k] = x
			}
		}
		return v, nil
	}
	return nil, fmt.Errorf("%s: settings not supported yet", b.Name)
}

func readChromium(path string) (Values, error) {
	data, err := os.ReadFile(path)
	if err != nil {
		return nil, err
	}
	var root map[string]any
	if err := json.Unmarshal(data, &root); err != nil {
		return nil, err
	}
	out := Values{}
	var flatten func(prefix string, m map[string]any)
	flatten = func(prefix string, m map[string]any) {
		for k, v := range m {
			key := k
			if prefix != "" {
				key = prefix + "." + k
			}
			if sub, ok := v.(map[string]any); ok {
				flatten(key, sub)
				continue
			}
			out[key] = v
		}
	}
	flatten("", root)
	return out, nil
}

var userPrefRe = regexp.MustCompile(`^\s*user_pref\(\s*"((?:[^"\\]|\\.)*)"\s*,\s*(.+?)\s*\)\s*;`)

func readFirefox(path string) (Values, error) {
	f, err := os.Open(path)
	if err != nil {
		return nil, err
	}
	defer f.Close()
	out := Values{}
	sc := bufio.NewScanner(f)
	sc.Buffer(make([]byte, 1024*1024), 16*1024*1024)
	for sc.Scan() {
		m := userPrefRe.FindStringSubmatch(sc.Text())
		if m == nil {
			continue
		}
		var v any
		if err := json.Unmarshal([]byte(m[2]), &v); err != nil {
			continue
		}
		out[m[1]] = v
	}
	return out, sc.Err()
}

// Proposal is one suggested change in a target browser.
type Proposal struct {
	Setting string `json:"setting"`
	Target  string `json:"target"`
	Key     string `json:"key"`
	From    any    `json:"from"`
	To      any    `json:"to"`
}

func (p Proposal) String() string {
	return fmt.Sprintf("%-20s %-10s %s: %v -> %v", p.Setting, p.Target, p.Key, fmtVal(p.From), fmtVal(p.To))
}

func fmtVal(v any) string {
	if v == nil {
		return "(unset)"
	}
	b, _ := json.Marshal(v)
	return string(b)
}

// Diff proposes changes that make target match source for every mapping.
func Diff(ms []Mapping, source *browser.Browser, src Values, target *browser.Browser, dst Values) []Proposal {
	var out []Proposal
	for _, m := range ms {
		sk, tk := m.key(source.Engine), m.key(target.Engine)
		if sk == "" || tk == "" {
			continue
		}
		sv, ok := src[sk]
		if !ok {
			continue
		}
		want, ok := m.translate(source.Engine, target.Engine, sv)
		if !ok {
			continue
		}
		if have, exists := dst[tk]; exists && equal(have, want) {
			continue
		}
		out = append(out, Proposal{Setting: m.Name, Target: target.ID, Key: tk, From: dst[tk], To: want})
	}
	return out
}

func (m Mapping) key(e browser.Engine) string {
	switch e {
	case browser.Chromium:
		return m.Chromium
	case browser.Gecko:
		return m.Firefox
	}
	return ""
}

func (m Mapping) translate(from, to browser.Engine, v any) (any, bool) {
	if from == to {
		return v, true
	}
	if b, ok := v.(bool); ok && m.Invert {
		return !b, true
	}
	if len(m.Values) > 0 {
		s := strings.Trim(fmtVal(v), `"`)
		if from == browser.Chromium {
			if out, ok := m.Values[s]; ok {
				return parseScalar(out), true
			}
			return nil, false
		}
		for c, f := range m.Values {
			if f == s {
				return parseScalar(c), true
			}
		}
		return nil, false
	}
	return v, true
}

func parseScalar(s string) any {
	if n, err := strconv.ParseFloat(s, 64); err == nil {
		return n
	}
	if b, err := strconv.ParseBool(s); err == nil {
		return b
	}
	return s
}

func equal(a, b any) bool { return fmtVal(a) == fmtVal(b) }

// Apply writes approved proposals to target. The browser must be closed.
func Apply(target *browser.Browser, ps []Proposal) error {
	if len(ps) == 0 {
		return nil
	}
	switch target.Engine {
	case browser.Chromium:
		return applyChromium(filepath.Join(target.Profile, "Preferences"), ps)
	case browser.Gecko:
		return applyFirefox(filepath.Join(target.Profile, "user.js"), ps)
	}
	return fmt.Errorf("%s: settings not supported yet", target.Name)
}

func applyChromium(path string, ps []Proposal) error {
	data, err := os.ReadFile(path)
	if err != nil {
		return err
	}
	var root map[string]any
	if err := json.Unmarshal(data, &root); err != nil {
		return err
	}
	for _, p := range ps {
		parts := strings.Split(p.Key, ".")
		m := root
		for _, part := range parts[:len(parts)-1] {
			sub, ok := m[part].(map[string]any)
			if !ok {
				sub = map[string]any{}
				m[part] = sub
			}
			m = sub
		}
		m[parts[len(parts)-1]] = p.To
	}
	out, err := json.Marshal(root)
	if err != nil {
		return err
	}
	if err := os.WriteFile(path+".ferry-bak", data, 0o600); err != nil {
		return err
	}
	return config.WriteFileAtomic(path, out, 0o600)
}

const (
	blockStart = "// >>> ferry managed prefs >>>"
	blockEnd   = "// <<< ferry managed prefs <<<"
)

// applyFirefox maintains a managed block in user.js, which Firefox applies at
// every start (it overrides prefs.js).
func applyFirefox(path string, ps []Proposal) error {
	existing, _ := os.ReadFile(path)
	managed := map[string]any{}
	var keep []string
	in := false
	for _, line := range strings.Split(string(existing), "\n") {
		switch {
		case strings.TrimSpace(line) == blockStart:
			in = true
		case strings.TrimSpace(line) == blockEnd:
			in = false
		case in:
			if m := userPrefRe.FindStringSubmatch(line); m != nil {
				var v any
				if json.Unmarshal([]byte(m[2]), &v) == nil {
					managed[m[1]] = v
				}
			}
		default:
			keep = append(keep, line)
		}
	}
	for _, p := range ps {
		managed[p.Key] = p.To
	}
	var b strings.Builder
	b.WriteString(strings.TrimRight(strings.Join(keep, "\n"), "\n"))
	if b.Len() > 0 {
		b.WriteString("\n\n")
	}
	b.WriteString(blockStart + "\n")
	for k, v := range managed {
		val, _ := json.Marshal(v)
		fmt.Fprintf(&b, "user_pref(%q, %s);\n", k, val)
	}
	b.WriteString(blockEnd + "\n")
	return config.WriteFileAtomic(path, []byte(b.String()), 0o644)
}
