package dashboard

import (
	"io"
	"log/slog"
	"net/http"
	"net/http/cookiejar"
	"net/http/httptest"
	"path/filepath"
	"regexp"
	"strings"
	"testing"

	"code.dev.nativeit.net/nativeit/ferry/internal/config"
	"code.dev.nativeit.net/nativeit/ferry/internal/state"
)

func TestAuthAndConfig(t *testing.T) {
	dir := t.TempDir()
	cfg := config.Default()
	cfg.SetPath(filepath.Join(dir, ".conf"))
	st, _ := state.Open(filepath.Join(dir, "state"))
	s := New(cfg, st, slog.New(slog.NewTextHandler(io.Discard, nil)))
	ts := httptest.NewServer(s.Handler())
	defer ts.Close()

	// No token: forbidden.
	if r, _ := http.Get(ts.URL + "/api/config"); r.StatusCode != 403 {
		t.Fatalf("unauthenticated status %d", r.StatusCode)
	}
	if r, _ := http.Get(ts.URL + "/?token=wrong"); r.StatusCode != 403 {
		t.Fatalf("bad token status %d", r.StatusCode)
	}

	jar, _ := cookiejar.New(nil)
	c := &http.Client{Jar: jar}
	r, err := c.Get(ts.URL + "/?token=" + s.Token())
	if err != nil || r.StatusCode != 200 {
		t.Fatalf("login: %v %v", err, r.StatusCode)
	}
	body, _ := io.ReadAll(r.Body)
	if !strings.Contains(string(body), s.Token()) {
		t.Fatal("token not injected into page")
	}
	if r, _ := c.Get(ts.URL + "/api/config"); r.StatusCode != 200 {
		t.Fatalf("config status %d", r.StatusCode)
	}

	// PUT without CSRF header is refused; with it, config is saved.
	put := func(withHeader bool, body string) int {
		req, _ := http.NewRequest("PUT", ts.URL+"/api/config", strings.NewReader(body))
		if withHeader {
			req.Header.Set("X-Ferry-Token", s.Token())
		}
		r, err := c.Do(req)
		if err != nil {
			t.Fatal(err)
		}
		return r.StatusCode
	}
	good := `{"General":{"Primary":"","LogLevel":"info"},"Schedule":{"MaintenanceWindow":"02:00","CheckInterval":"1h"},
	  "Bookmarks":{"Enabled":true,"Mode":"full","ImportFolder":"Imported {browser}"},"Browsers":[{"ID":"firefox","Priority":10,"Enabled":true}]}`
	if code := put(false, good); code != 403 {
		t.Fatalf("csrf: %d", code)
	}
	if code := put(true, `{"Bookmarks":{"Mode":"bogus"}}`); code != 400 {
		t.Fatalf("invalid config accepted: %d", code)
	}
	if code := put(true, good); code != 200 {
		t.Fatalf("save: %d", code)
	}
	l, err := config.Load(cfg.Path())
	if err != nil || l.Bookmarks.Mode != "full" || l.Browsers[0].Priority != 10 {
		t.Fatalf("saved config = %+v, %v", l, err)
	}
}

func TestListenLoopbackOnly(t *testing.T) {
	if _, err := Listen("0.0.0.0:0"); err == nil {
		t.Fatal("non-loopback address accepted")
	}
	ln, err := Listen("127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	ln.Close()
}

func TestStaticAssets(t *testing.T) {
	dir := t.TempDir()
	cfg := config.Default()
	cfg.SetPath(filepath.Join(dir, ".conf"))
	st, _ := state.Open(filepath.Join(dir, "state"))
	s := New(cfg, st, slog.New(slog.NewTextHandler(io.Discard, nil)))
	ts := httptest.NewServer(s.Handler())
	defer ts.Close()

	get := func(path string) (int, string, string) {
		r, err := http.Get(ts.URL + path)
		if err != nil {
			t.Fatal(err)
		}
		defer r.Body.Close()
		b, _ := io.ReadAll(r.Body)
		return r.StatusCode, r.Header.Get("Content-Type"), string(b)
	}
	for path, ctype := range map[string]string{
		"/static/app.js":              "text/javascript",
		"/static/app.css":             "text/css",
		"/static/icons.svg":           "image/svg+xml",
		"/static/ferry-logo-dark.svg": "image/svg+xml",
	} {
		code, ct, _ := get(path)
		if code != 200 || !strings.HasPrefix(ct, ctype) {
			t.Errorf("%s: %d %q", path, code, ct)
		}
	}
	// Every icon the page references must exist in the vendored sprite.
	_, _, sprite := get("/static/icons.svg")
	for _, page := range []string{"index.html", "app.js"} {
		data, _ := static.ReadFile("static/" + page)
		for _, m := range iconRef.FindAllStringSubmatch(string(data), -1) {
			if !strings.Contains(sprite, `id="`+m[1]+`"`) {
				t.Errorf("%s uses icon %q, which is not in icons.svg", page, m[1])
			}
		}
	}
	// The page template is only served with its token, through "/".
	for _, path := range []string{"/static/index.html", "/static/", "/static/../server.go"} {
		if code, _, body := get(path); code == 200 && strings.Contains(body, "{{TOKEN}}") {
			t.Errorf("%s served the page template", path)
		}
	}
}

// iconRef matches icons.svg#name in HTML and icon("name") calls in JS.
var iconRef = regexp.MustCompile(`(?:icons\.svg#|icon\(")([a-z0-9-]+)`)
