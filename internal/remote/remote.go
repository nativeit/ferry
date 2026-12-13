// Package remote connects Ferry to online, self-hostable bookmark services
// ("remote sources"): linkding, Nextcloud Bookmarks, Karakeep, Linkwarden and
// XBEL files on WebDAV (the format Floccus syncs).
//
// Every source can be pulled (its bookmarks become a folder in each browser)
// and pushed (the primary browser's bookmarks are added to it). Pushes only
// ever add: Ferry never deletes or edits anything on a service.
package remote

import (
	"bytes"
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"strings"
	"time"

	"code.dev.nativeit.net/nativeit/ferry/internal/bookmarks"
	"code.dev.nativeit.net/nativeit/ferry/internal/config"
	"code.dev.nativeit.net/nativeit/ferry/internal/secrets"
	"code.dev.nativeit.net/nativeit/ferry/internal/version"
)

// Item is one bookmark to push, with the folder path it lives in. Path[0]
// is the browser root ("Bookmarks Toolbar", "Other Bookmarks", ...).
type Item struct {
	Title string
	URL   string
	Path  []string
}

// Source is an online bookmark service.
type Source interface {
	// Ping checks the URL and credentials.
	Ping(ctx context.Context) error
	// Pull returns the service's bookmarks as a folder tree. The returned
	// node's title is not used.
	Pull(ctx context.Context) (*bookmarks.Node, error)
	// Push adds the items the service does not have yet and returns how
	// many it added. It never deletes or changes existing bookmarks.
	Push(ctx context.Context, items []Item) (int, error)
}

// ErrNoSecret means no credential was found for a remote.
var ErrNoSecret = errors.New("no credential found")

// Open builds the Source for a configured remote, looking up its secret.
func Open(rc config.Remote) (Source, error) {
	secret, _ := secrets.Get(rc.ID)
	if secret == "" {
		return nil, fmt.Errorf("%s: %w; run `ferry remote login %s` or set %s", rc.ID, ErrNoSecret, rc.ID, secrets.EnvName(rc.ID))
	}
	return New(rc, secret, nil)
}

// New builds a Source with an explicit secret and HTTP client (nil means a
// default client with a timeout).
func New(rc config.Remote, secret string, hc *http.Client) (Source, error) {
	if hc == nil {
		hc = &http.Client{Timeout: 60 * time.Second}
	}
	base := strings.TrimRight(rc.URL, "/")
	c := &client{hc: hc}
	switch config.NormalizeRemoteType(rc.Type) {
	case config.RemoteLinkding:
		c.auth = func(r *http.Request) { r.Header.Set("Authorization", "Token "+secret) }
		return &linkding{c: c, base: base, rc: rc}, nil
	case config.RemoteNextcloud:
		c.auth = func(r *http.Request) { r.SetBasicAuth(rc.Username, secret) }
		if !strings.Contains(base, "/apps/bookmarks") {
			base += "/index.php/apps/bookmarks"
		}
		base = strings.TrimSuffix(base, "/public/rest/v2")
		return &nextcloud{c: c, base: base + "/public/rest/v2", rc: rc}, nil
	case config.RemoteKarakeep:
		c.auth = func(r *http.Request) { r.Header.Set("Authorization", "Bearer "+secret) }
		return &karakeep{c: c, base: strings.TrimSuffix(base, "/api/v1") + "/api/v1", rc: rc}, nil
	case config.RemoteLinkwarden:
		c.auth = func(r *http.Request) { r.Header.Set("Authorization", "Bearer "+secret) }
		return &linkwarden{c: c, base: strings.TrimSuffix(base, "/api/v1") + "/api/v1", rc: rc}, nil
	case config.RemoteXBEL:
		c.auth = func(r *http.Request) {
			if rc.Username != "" {
				r.SetBasicAuth(rc.Username, secret)
			} else if secret != "" {
				r.Header.Set("Authorization", "Bearer "+secret)
			}
		}
		return &xbelDAV{c: c, url: rc.URL, rc: rc}, nil
	}
	return nil, fmt.Errorf("unknown remote type %q", rc.Type)
}

// Flatten lists the bookmarks of t with their folder paths, skipping
// top-level folders (directly under a root) whose title skip reports true.
// Ferry uses this to keep pulled folders from being pushed back.
func Flatten(t *bookmarks.Tree, skip func(title string) bool) []Item {
	var out []Item
	seen := map[string]bool{}
	var walk func(n *bookmarks.Node, path []string, top bool)
	walk = func(n *bookmarks.Node, path []string, top bool) {
		for _, c := range n.Children {
			if c.IsFolder() {
				if top && skip != nil && skip(c.Title) {
					continue
				}
				walk(c, append(append([]string(nil), path...), c.Title), false)
				continue
			}
			if !pushable(c.URL) || seen[NormURL(c.URL)] {
				continue
			}
			seen[NormURL(c.URL)] = true
			out = append(out, Item{Title: c.Title, URL: c.URL, Path: path})
		}
	}
	for _, r := range t.Roots() {
		if r.Node != nil {
			walk(r.Node, []string{r.Node.Title}, true)
		}
	}
	return out
}

// pushable filters out javascript:, place:, file: and similar URLs.
func pushable(u string) bool {
	p, err := url.Parse(u)
	return err == nil && (p.Scheme == "http" || p.Scheme == "https") && p.Host != ""
}

// NormURL is the key used to tell whether a service already has a URL:
// lower-case scheme and host, no fragment, no trailing slash.
func NormURL(u string) string {
	p, err := url.Parse(strings.TrimSpace(u))
	if err != nil {
		return strings.TrimRight(u, "/")
	}
	p.Scheme = strings.ToLower(p.Scheme)
	p.Host = strings.ToLower(p.Host)
	p.Fragment = ""
	return strings.TrimRight(p.String(), "/")
}

// Hash is a stable digest of a pulled tree (titles, URLs and structure, no
// dates), used to tell whether a service changed since the last sync.
func Hash(n *bookmarks.Node) string {
	h := sha256.New()
	var walk func(n *bookmarks.Node)
	walk = func(n *bookmarks.Node) {
		for _, c := range n.Children {
			if c.IsFolder() {
				fmt.Fprintf(h, "F%q{", c.Title)
				walk(c)
				io.WriteString(h, "}")
			} else {
				fmt.Fprintf(h, "B%q%q;", c.Title, c.URL)
			}
		}
	}
	if n != nil {
		walk(n)
	}
	return hex.EncodeToString(h.Sum(nil))
}

// Count returns the bookmarks below n.
func Count(n *bookmarks.Node) int {
	c := 0
	for _, ch := range n.Children {
		if ch.IsFolder() {
			c += Count(ch)
		} else {
			c++
		}
	}
	return c
}

// tagsFor builds the tags for a pushed item on tag-based services: the
// remote's configured tags plus the folder names below the root.
func tagsFor(rc config.Remote, it Item, slug bool) []string {
	var tags []string
	seen := map[string]bool{}
	add := func(t string) {
		t = strings.TrimSpace(t)
		if slug {
			t = strings.ToLower(strings.Join(strings.Fields(t), "-"))
		}
		if t == "" || seen[t] || len(t) > 50 {
			return
		}
		seen[t] = true
		tags = append(tags, t)
	}
	for _, t := range rc.Tags {
		add(t)
	}
	if len(it.Path) > 1 {
		for _, p := range it.Path[1:] {
			add(p)
		}
	}
	return tags
}

func titleOr(title, u string) string {
	if strings.TrimSpace(title) != "" {
		return title
	}
	return u
}

// ---------- HTTP ----------

type client struct {
	hc   *http.Client
	auth func(*http.Request)
}

// HTTPError is a non-2xx response.
type HTTPError struct {
	Method, URL string
	Status      int
	Body        string
}

func (e *HTTPError) Error() string {
	msg := fmt.Sprintf("%s %s: HTTP %d", e.Method, redact(e.URL), e.Status)
	switch e.Status {
	case 401, 403:
		msg += " (check the credential)"
	}
	if e.Body != "" {
		msg += ": " + e.Body
	}
	return msg
}

func redact(u string) string {
	p, err := url.Parse(u)
	if err != nil {
		return u
	}
	p.User = nil
	p.RawQuery = ""
	return p.String()
}

const maxBody = 64 << 20

func (c *client) do(ctx context.Context, method, u string, body io.Reader, hdr map[string]string) (*http.Response, []byte, error) {
	req, err := http.NewRequestWithContext(ctx, method, u, body)
	if err != nil {
		return nil, nil, err
	}
	req.Header.Set("User-Agent", "ferry/"+version.Version)
	for k, v := range hdr {
		req.Header.Set(k, v)
	}
	if c.auth != nil {
		c.auth(req)
	}
	resp, err := c.hc.Do(req)
	if err != nil {
		return nil, nil, err
	}
	defer resp.Body.Close()
	data, err := io.ReadAll(io.LimitReader(resp.Body, maxBody))
	if err != nil {
		return resp, nil, err
	}
	if resp.StatusCode < 200 || resp.StatusCode > 299 {
		snippet := strings.TrimSpace(string(data))
		if len(snippet) > 200 {
			snippet = snippet[:200] + "…"
		}
		return resp, data, &HTTPError{Method: method, URL: u, Status: resp.StatusCode, Body: snippet}
	}
	return resp, data, nil
}

// json sends v (if not nil) as JSON and decodes the response into out (if
// not nil). It returns the status code.
func (c *client) json(ctx context.Context, method, u string, v, out any) (int, error) {
	var body io.Reader
	hdr := map[string]string{"Accept": "application/json"}
	if v != nil {
		b, err := json.Marshal(v)
		if err != nil {
			return 0, err
		}
		body = bytes.NewReader(b)
		hdr["Content-Type"] = "application/json"
	}
	resp, data, err := c.do(ctx, method, u, body, hdr)
	code := 0
	if resp != nil {
		code = resp.StatusCode
	}
	if err != nil {
		return code, err
	}
	if out != nil && len(data) > 0 {
		if err := json.Unmarshal(data, out); err != nil {
			return code, fmt.Errorf("%s %s: unexpected response: %w", method, redact(u), err)
		}
	}
	return code, nil
}
