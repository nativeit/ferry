package dashboard

import (
	"encoding/json"
	"io"
	"log/slog"
	"net/http"
	"net/http/cookiejar"
	"net/http/httptest"
	"path/filepath"
	"strings"
	"testing"

	"code.dev.nativeit.net/nativeit/ferry/internal/config"
	"code.dev.nativeit.net/nativeit/ferry/internal/remote/remotetest"
	"code.dev.nativeit.net/nativeit/ferry/internal/secrets"
	"code.dev.nativeit.net/nativeit/ferry/internal/state"
)

func TestRemotesAPI(t *testing.T) {
	kr := secrets.Memory{}
	defer secrets.SetKeyring(kr)()
	ld := remotetest.Linkding("tok")
	defer ld.Close()
	dir := t.TempDir()
	cfg := config.Default()
	cfg.SetPath(filepath.Join(dir, ".conf"))
	cfg.Remotes = []config.Remote{{ID: "home", Type: "linkding", URL: ld.URL, Enabled: true, Direction: "pull"}}
	st, _ := state.Open(filepath.Join(dir, "state"))
	s := New(cfg, st, slog.New(slog.NewTextHandler(io.Discard, nil)))
	ts := httptest.NewServer(s.Handler())
	defer ts.Close()
	jar, _ := cookiejar.New(nil)
	c := &http.Client{Jar: jar}
	if _, err := c.Get(ts.URL + "/?token=" + s.Token()); err != nil {
		t.Fatal(err)
	}
	do := func(method, path, body string) (int, map[string]any) {
		req, _ := http.NewRequest(method, ts.URL+path, strings.NewReader(body))
		req.Header.Set("X-Ferry-Token", s.Token())
		r, err := c.Do(req)
		if err != nil {
			t.Fatal(err)
		}
		defer r.Body.Close()
		var out map[string]any
		json.NewDecoder(r.Body).Decode(&out)
		return r.StatusCode, out
	}
	view := func() map[string]any {
		_, out := do("GET", "/api/remotes", "")
		return out["remotes"].([]any)[0].(map[string]any)
	}
	if v := view(); v["credential"] != "missing" || v["envName"] != "FERRY_REMOTE_HOME_TOKEN" {
		t.Fatalf("view = %v", v)
	}
	if _, out := do("POST", "/api/remotes/home/test", ""); out["ok"] != false {
		t.Fatalf("test without secret = %v", out)
	}
	if code, _ := do("PUT", "/api/remotes/home/secret", `{"secret":"tok"}`); code != 200 || kr["home"] != "tok" {
		t.Fatalf("store secret: %d %v", code, kr)
	}
	if code, _ := do("PUT", "/api/remotes/nope/secret", `{"secret":"x"}`); code != 404 {
		t.Fatalf("secret for unknown remote: %d", code)
	}
	if _, out := do("POST", "/api/remotes/home/test", ""); out["ok"] != true {
		t.Fatalf("test = %v", out)
	}
	_, all := do("GET", "/api/remotes", "")
	raw, _ := json.Marshal(all)
	if strings.Contains(string(raw), `"tok"`) {
		t.Fatal("secret leaked in /api/remotes")
	}
	if code, _ := do("DELETE", "/api/remotes/home/secret", ""); code != 200 || kr["home"] != "" {
		t.Fatalf("delete secret: %d %v", code, kr)
	}
	// Without the CSRF header the secret endpoint is refused.
	req, _ := http.NewRequest("PUT", ts.URL+"/api/remotes/home/secret", strings.NewReader(`{"secret":"x"}`))
	if r, _ := c.Do(req); r.StatusCode != 403 {
		t.Fatalf("csrf: %d", r.StatusCode)
	}
}
