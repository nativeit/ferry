// Package extensions lists installed extensions and matches them across
// browsers by name. Extension *data* cannot be synced generally (each
// browser stores it in its own internal format); matching and suggesting
// installs is what is supported.
package extensions

import (
	"encoding/json"
	"fmt"
	"net/url"
	"os"
	"path/filepath"
	"regexp"
	"sort"
	"strings"

	"code.dev.nativeit.net/nativeit/ferry/internal/browser"
)

// Extension is one installed extension.
type Extension struct {
	ID      string `json:"id"`
	Name    string `json:"name"`
	Version string `json:"version"`
	Enabled bool   `json:"enabled"`
}

// List returns a browser's user-installed extensions.
func List(b *browser.Browser) ([]Extension, error) {
	switch b.Engine {
	case browser.Chromium:
		return listChromium(b.Profile)
	case browser.Gecko:
		return listFirefox(b.Profile)
	}
	return nil, fmt.Errorf("%s: extensions not supported yet", b.Name)
}

func listChromium(profile string) ([]Extension, error) {
	root := filepath.Join(profile, "Extensions")
	ids, err := os.ReadDir(root)
	if err != nil {
		if os.IsNotExist(err) {
			return nil, nil
		}
		return nil, err
	}
	var out []Extension
	for _, id := range ids {
		if !id.IsDir() || id.Name() == "Temp" {
			continue
		}
		vers, _ := os.ReadDir(filepath.Join(root, id.Name()))
		if len(vers) == 0 {
			continue
		}
		dir := filepath.Join(root, id.Name(), vers[len(vers)-1].Name())
		var man struct {
			Name          string `json:"name"`
			Version       string `json:"version"`
			DefaultLocale string `json:"default_locale"`
		}
		data, err := os.ReadFile(filepath.Join(dir, "manifest.json"))
		if err != nil || json.Unmarshal(data, &man) != nil {
			continue
		}
		name := localize(dir, man.Name, man.DefaultLocale)
		out = append(out, Extension{ID: id.Name(), Name: name, Version: man.Version, Enabled: true})
	}
	sort.Slice(out, func(i, j int) bool { return strings.ToLower(out[i].Name) < strings.ToLower(out[j].Name) })
	return out, nil
}

// localize resolves "__MSG_key__" names via _locales/<locale>/messages.json.
func localize(dir, name, locale string) string {
	if !strings.HasPrefix(name, "__MSG_") {
		return name
	}
	key := strings.TrimSuffix(strings.TrimPrefix(name, "__MSG_"), "__")
	for _, loc := range []string{"en", "en_US", locale} {
		data, err := os.ReadFile(filepath.Join(dir, "_locales", loc, "messages.json"))
		if err != nil {
			continue
		}
		var msgs map[string]struct {
			Message string `json:"message"`
		}
		if json.Unmarshal(data, &msgs) != nil {
			continue
		}
		for k, m := range msgs {
			if strings.EqualFold(k, key) {
				return m.Message
			}
		}
	}
	return name
}

func listFirefox(profile string) ([]Extension, error) {
	data, err := os.ReadFile(filepath.Join(profile, "extensions.json"))
	if err != nil {
		if os.IsNotExist(err) {
			return nil, nil
		}
		return nil, err
	}
	var doc struct {
		Addons []struct {
			ID            string `json:"id"`
			Type          string `json:"type"`
			Location      string `json:"location"`
			Version       string `json:"version"`
			Active        bool   `json:"active"`
			DefaultLocale struct {
				Name string `json:"name"`
			} `json:"defaultLocale"`
		} `json:"addons"`
	}
	if err := json.Unmarshal(data, &doc); err != nil {
		return nil, err
	}
	var out []Extension
	for _, a := range doc.Addons {
		if a.Type != "extension" || a.Location != "app-profile" {
			continue
		}
		out = append(out, Extension{ID: a.ID, Name: a.DefaultLocale.Name, Version: a.Version, Enabled: a.Active})
	}
	sort.Slice(out, func(i, j int) bool { return strings.ToLower(out[i].Name) < strings.ToLower(out[j].Name) })
	return out, nil
}

var nonAlnum = regexp.MustCompile(`[^a-z0-9]+`)

// Normalize reduces a name for fuzzy matching ("uBlock Origin" ~ "ublock-origin").
func Normalize(name string) string {
	n := strings.ToLower(name)
	for _, sep := range []string{" - ", " – ", ": ", " | "} {
		if i := strings.Index(n, sep); i > 0 {
			n = n[:i]
		}
	}
	return nonAlnum.ReplaceAllString(n, "")
}

// Match pairs extensions in a with those in b. missing lists extensions in a
// that b does not have.
func Match(a, b []Extension) (pairs [][2]Extension, missing []Extension) {
	idx := map[string]Extension{}
	for _, e := range b {
		idx[Normalize(e.Name)] = e
	}
	for _, e := range a {
		if m, ok := idx[Normalize(e.Name)]; ok {
			pairs = append(pairs, [2]Extension{e, m})
		} else {
			missing = append(missing, e)
		}
	}
	return
}

// StoreSearchURL returns a web store search URL for name in the target engine.
func StoreSearchURL(target browser.Engine, name string) string {
	q := url.QueryEscape(name)
	switch target {
	case browser.Gecko:
		return "https://addons.mozilla.org/firefox/search/?q=" + q
	case browser.Chromium:
		return "https://chromewebstore.google.com/search/" + url.PathEscape(name)
	}
	return ""
}
