package dashboard

import (
	"io"
	"log/slog"
	"net/http"
	"net/http/cookiejar"
	"net/http/httptest"
	"path/filepath"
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
