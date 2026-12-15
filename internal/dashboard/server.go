// Package dashboard serves a small local web UI on 127.0.0.1.
package dashboard

import (
	"bufio"
	"bytes"
	"crypto/rand"
	"crypto/subtle"
	"embed"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"io"
	"io/fs"
	"log/slog"
	"net"
	"net/http"
	"os"
	"path"
	"sync"
	"time"

	"github.com/BurntSushi/toml"

	"code.dev.nativeit.net/nativeit/ferry/internal/browser"
	"code.dev.nativeit.net/nativeit/ferry/internal/config"
	"code.dev.nativeit.net/nativeit/ferry/internal/extensions"
	"code.dev.nativeit.net/nativeit/ferry/internal/service"
	"code.dev.nativeit.net/nativeit/ferry/internal/state"
	"code.dev.nativeit.net/nativeit/ferry/internal/syncer"
	"code.dev.nativeit.net/nativeit/ferry/internal/version"
)

//go:embed static
var static embed.FS

// Server is the dashboard HTTP server.
type Server struct {
	mu    sync.Mutex
	cfg   *config.Config
	store *state.Store
	log   *slog.Logger
	token string
	busy  sync.Mutex
}

// New creates a server with a random access token.
func New(cfg *config.Config, store *state.Store, log *slog.Logger) *Server {
	b := make([]byte, 16)
	_, _ = rand.Read(b)
	return &Server{cfg: cfg, store: store, log: log, token: hex.EncodeToString(b)}
}

// Token returns the access token (part of the URL printed to the user).
func (s *Server) Token() string { return s.token }

// Listen binds addr, which must be a loopback address.
func Listen(addr string) (net.Listener, error) {
	host, _, err := net.SplitHostPort(addr)
	if err != nil {
		return nil, err
	}
	if ip := net.ParseIP(host); host != "localhost" && (ip == nil || !ip.IsLoopback()) {
		return nil, fmt.Errorf("dashboard only listens on loopback addresses, not %q", host)
	}
	return net.Listen("tcp", addr)
}

// Handler returns the HTTP handler.
func (s *Server) Handler() http.Handler {
	mux := http.NewServeMux()
	mux.HandleFunc("GET /{$}", s.index)
	mux.HandleFunc("GET /static/", s.asset)
	mux.HandleFunc("GET /favicon.ico", func(w http.ResponseWriter, r *http.Request) {
		http.Redirect(w, r, "/static/ferry-favicon.svg", http.StatusMovedPermanently)
	})
	mux.HandleFunc("GET /api/status", s.auth(s.status))
	mux.HandleFunc("GET /api/config", s.auth(s.getConfig))
	mux.HandleFunc("PUT /api/config", s.auth(s.putConfig))
	mux.HandleFunc("GET /api/export", s.auth(s.export))
	mux.HandleFunc("POST /api/import", s.auth(s.importCfg))
	mux.HandleFunc("POST /api/check", s.auth(s.check))
	mux.HandleFunc("POST /api/sync", s.auth(s.sync))
	mux.HandleFunc("GET /api/prefs", s.auth(s.prefs))
	mux.HandleFunc("GET /api/logs", s.auth(s.logs))
	mux.HandleFunc("GET /api/extensions", s.auth(s.extensions))
	mux.HandleFunc("GET /api/remotes", s.auth(s.remotes))
	mux.HandleFunc("POST /api/remotes/sync", s.auth(s.remoteSync))
	mux.HandleFunc("POST /api/remotes/{id}/test", s.auth(s.remoteTest))
	mux.HandleFunc("PUT /api/remotes/{id}/secret", s.auth(s.remoteSecret))
	mux.HandleFunc("DELETE /api/remotes/{id}/secret", s.auth(s.remoteSecret))
	return securityHeaders(mux)
}

func securityHeaders(h http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("X-Content-Type-Options", "nosniff")
		w.Header().Set("X-Frame-Options", "DENY")
		w.Header().Set("Referrer-Policy", "no-referrer")
		w.Header().Set("Content-Security-Policy", "default-src 'self'; style-src 'self' 'unsafe-inline'; script-src 'self' 'unsafe-inline'")
		h.ServeHTTP(w, r)
	})
}

const cookieName = "ferry_token"

// index serves the page. The token arrives once in the query string and is
// stored in an HttpOnly, SameSite=Strict cookie.
func (s *Server) index(w http.ResponseWriter, r *http.Request) {
	if t := r.URL.Query().Get("token"); t != "" {
		if !s.validToken(t) {
			http.Error(w, "invalid token", http.StatusForbidden)
			return
		}
		http.SetCookie(w, &http.Cookie{Name: cookieName, Value: t, Path: "/", HttpOnly: true, SameSite: http.SameSiteStrictMode})
		http.Redirect(w, r, "/", http.StatusSeeOther)
		return
	}
	if c, err := r.Cookie(cookieName); err != nil || !s.validToken(c.Value) {
		http.Error(w, "open the dashboard with the URL printed by `ferry dashboard`", http.StatusForbidden)
		return
	}
	data, _ := static.ReadFile("static/index.html")
	w.Header().Set("Content-Type", "text/html; charset=utf-8")
	w.Header().Set("Cache-Control", "no-store")
	w.Write(bytes.Replace(data, []byte("{{TOKEN}}"), []byte(s.token), 1))
}

// asset serves the dashboard's static files (styles, script, icons, logo).
// They hold nothing secret, so they need no token; index.html is only served
// through index, which injects the token.
func (s *Server) asset(w http.ResponseWriter, r *http.Request) {
	name := path.Clean(r.URL.Path[len("/static/"):])
	if name == "index.html" || name == "." {
		http.NotFound(w, r)
		return
	}
	data, err := fs.ReadFile(static, "static/"+name)
	if err != nil {
		http.NotFound(w, r)
		return
	}
	switch path.Ext(name) {
	case ".css":
		w.Header().Set("Content-Type", "text/css; charset=utf-8")
	case ".js":
		w.Header().Set("Content-Type", "text/javascript; charset=utf-8")
	case ".svg":
		w.Header().Set("Content-Type", "image/svg+xml")
	case ".txt":
		w.Header().Set("Content-Type", "text/plain; charset=utf-8")
	}
	// The files are embedded in the binary, so they only change with it.
	w.Header().Set("Cache-Control", "no-cache")
	w.Header().Set("ETag", `"`+version.Version+`"`)
	if r.Header.Get("If-None-Match") == `"`+version.Version+`"` {
		w.WriteHeader(http.StatusNotModified)
		return
	}
	w.Write(data)
}

func (s *Server) validToken(t string) bool {
	return subtle.ConstantTimeCompare([]byte(t), []byte(s.token)) == 1
}

// auth requires the session cookie, and for state-changing requests also the
// X-Ferry-Token header (CSRF protection).
func (s *Server) auth(h http.HandlerFunc) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		c, err := r.Cookie(cookieName)
		if err != nil || !s.validToken(c.Value) {
			http.Error(w, "forbidden", http.StatusForbidden)
			return
		}
		if r.Method != http.MethodGet && !s.validToken(r.Header.Get("X-Ferry-Token")) {
			http.Error(w, "missing CSRF token", http.StatusForbidden)
			return
		}
		h(w, r)
	}
}

func writeJSON(w http.ResponseWriter, v any) {
	w.Header().Set("Content-Type", "application/json")
	_ = json.NewEncoder(w).Encode(v)
}

func httpErr(w http.ResponseWriter, err error, code int) {
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(code)
	_ = json.NewEncoder(w).Encode(map[string]string{"error": err.Error()})
}

func (s *Server) engine() *syncer.Engine {
	return &syncer.Engine{Cfg: s.cfg, Store: s.store, Log: s.log}
}

type browserView struct {
	ID        string    `json:"id"`
	Name      string    `json:"name"`
	Profile   string    `json:"profile"`
	Priority  int       `json:"priority"`
	Enabled   bool      `json:"enabled"`
	Installed bool      `json:"installed"`
	Running   bool      `json:"running"`
	Primary   bool      `json:"primary"`
	Status    string    `json:"status"`
	Message   string    `json:"message"`
	LastSync  time.Time `json:"lastSync"`
}

func (s *Server) status(w http.ResponseWriter, r *http.Request) {
	s.mu.Lock()
	defer s.mu.Unlock()
	st, err := s.store.Load()
	if err != nil {
		httpErr(w, err, 500)
		return
	}
	primaryID := ""
	// The page polls this every few seconds: resolve quietly so missing
	// browsers are not logged on every poll.
	quiet := &syncer.Engine{Cfg: s.cfg, Store: s.store, Log: slog.New(slog.DiscardHandler)}
	if p, _, err := quiet.Resolve(); err == nil {
		primaryID = p.ID
	}
	views := []browserView{}
	for _, bc := range s.cfg.Browsers {
		v := browserView{ID: bc.ID, Priority: bc.Priority, Enabled: bc.Enabled, Primary: bc.ID == primaryID}
		if k, ok := browser.KindByID(bc.ID); ok {
			v.Name = k.Name
			v.Running = k.Running()
		}
		if b, err := browser.Find(bc.ID, bc.Profile); err == nil {
			v.Installed, v.Profile = true, b.Profile
		}
		if bs := st.Browsers[bc.ID]; bs != nil {
			v.Status, v.Message, v.LastSync = bs.Status, bs.Message, bs.LastSync
		}
		views = append(views, v)
	}
	detected := []string{}
	for _, b := range browser.Detect() {
		detected = append(detected, b.ID)
	}
	window, _ := config.ParseWindow(s.cfg.Schedule.MaintenanceWindow)
	writeJSON(w, map[string]any{
		"version":          version.Version,
		"configPath":       s.cfg.Path(),
		"primary":          primaryID,
		"browsers":         views,
		"detected":         detected,
		"known":            browser.IDs(),
		"state":            st,
		"window":           window,
		"serviceInstalled": service.Installed(),
	})
}

func (s *Server) getConfig(w http.ResponseWriter, r *http.Request) {
	s.mu.Lock()
	defer s.mu.Unlock()
	writeJSON(w, s.cfg)
}

func (s *Server) replaceConfig(next *config.Config) error {
	if err := next.Validate(); err != nil {
		return err
	}
	if err := next.SetPath(s.cfg.Path()); err != nil {
		return err
	}
	if err := next.Save(); err != nil {
		return err
	}
	s.cfg = next
	s.log.Info("configuration updated from dashboard", "path", next.Path())
	return nil
}

func (s *Server) putConfig(w http.ResponseWriter, r *http.Request) {
	s.mu.Lock()
	defer s.mu.Unlock()
	next := config.Default()
	dec := json.NewDecoder(io.LimitReader(r.Body, 1<<20))
	dec.DisallowUnknownFields()
	if err := dec.Decode(next); err != nil {
		httpErr(w, err, 400)
		return
	}
	if err := s.replaceConfig(next); err != nil {
		httpErr(w, err, 400)
		return
	}
	writeJSON(w, s.cfg)
}

func (s *Server) export(w http.ResponseWriter, r *http.Request) {
	s.mu.Lock()
	defer s.mu.Unlock()
	data, err := s.cfg.Marshal()
	if err != nil {
		httpErr(w, err, 500)
		return
	}
	w.Header().Set("Content-Type", "application/toml")
	w.Header().Set("Content-Disposition", `attachment; filename="ferry.conf"`)
	w.Write(data)
}

func (s *Server) importCfg(w http.ResponseWriter, r *http.Request) {
	s.mu.Lock()
	defer s.mu.Unlock()
	body, err := io.ReadAll(io.LimitReader(r.Body, 1<<20))
	if err != nil {
		httpErr(w, err, 400)
		return
	}
	next := config.Default()
	if _, err := toml.Decode(string(body), next); err != nil {
		httpErr(w, err, 400)
		return
	}
	if err := s.replaceConfig(next); err != nil {
		httpErr(w, err, 400)
		return
	}
	writeJSON(w, s.cfg)
}

func (s *Server) check(w http.ResponseWriter, r *http.Request) {
	s.mu.Lock()
	defer s.mu.Unlock()
	changed, err := s.engine().Check()
	if err != nil {
		httpErr(w, err, 500)
		return
	}
	writeJSON(w, map[string]any{"changed": changed})
}

func (s *Server) sync(w http.ResponseWriter, r *http.Request) {
	if !s.busy.TryLock() {
		httpErr(w, fmt.Errorf("a sync is already running"), http.StatusConflict)
		return
	}
	defer s.busy.Unlock()
	s.mu.Lock()
	e := s.engine()
	s.mu.Unlock()
	opts := e.DefaultOptions()
	opts.DryRun = r.URL.Query().Get("dryRun") == "1"
	rep, err := e.Sync(opts)
	resp := map[string]any{"report": rep}
	if err != nil {
		resp["error"] = err.Error()
	}
	writeJSON(w, resp)
}

func (s *Server) prefs(w http.ResponseWriter, r *http.Request) {
	s.mu.Lock()
	defer s.mu.Unlock()
	e := s.engine()
	p, all, err := e.Resolve()
	if err != nil {
		httpErr(w, err, 500)
		return
	}
	ps, err := e.PrefProposals(p, all)
	if err != nil {
		httpErr(w, err, 500)
		return
	}
	writeJSON(w, ps)
}

type extView struct {
	ID         string                 `json:"id"`
	Name       string                 `json:"name"`
	Primary    bool                   `json:"primary"`
	Extensions []extensions.Extension `json:"extensions"`
	// Missing lists the primary browser's extensions this browser lacks,
	// with a store search link for each.
	Missing []extMissing `json:"missing,omitempty"`
	Error   string       `json:"error,omitempty"`
}

type extMissing struct {
	Name string `json:"name"`
	URL  string `json:"url"`
}

// extensions lists each found browser's extensions and what it is missing
// compared to the primary. It only reads; installs stay manual.
func (s *Server) extensions(w http.ResponseWriter, r *http.Request) {
	s.mu.Lock()
	defer s.mu.Unlock()
	p, all, err := s.engine().Resolve()
	if err != nil {
		httpErr(w, err, 500)
		return
	}
	src, srcErr := extensions.List(p.Browser)
	views := []extView{}
	for _, t := range all {
		v := extView{ID: t.ID, Name: t.Name, Primary: t.ID == p.ID}
		es, err := extensions.List(t.Browser)
		if err != nil {
			v.Error = err.Error()
		}
		v.Extensions = es
		if !v.Primary && err == nil && srcErr == nil {
			_, missing := extensions.Match(src, es)
			for _, m := range missing {
				v.Missing = append(v.Missing, extMissing{Name: m.Name, URL: extensions.StoreSearchURL(t.Engine, m.Name)})
			}
		}
		views = append(views, v)
	}
	writeJSON(w, views)
}

// logs streams the log file as server-sent events: the last 200 lines, then
// new lines as they are appended.
func (s *Server) logs(w http.ResponseWriter, r *http.Request) {
	fl, ok := w.(http.Flusher)
	if !ok {
		http.Error(w, "streaming unsupported", 500)
		return
	}
	w.Header().Set("Content-Type", "text/event-stream")
	w.Header().Set("Cache-Control", "no-cache")
	path := s.store.LogPath()
	f, err := os.Open(path)
	if err != nil {
		fmt.Fprintf(w, "data: (no log yet at %s)\n\n", path)
		fl.Flush()
		return
	}
	defer f.Close()
	var tail []string
	sc := bufio.NewScanner(f)
	for sc.Scan() {
		tail = append(tail, sc.Text())
		if len(tail) > 200 {
			tail = tail[1:]
		}
	}
	for _, l := range tail {
		fmt.Fprintf(w, "data: %s\n\n", l)
	}
	fl.Flush()
	rd := bufio.NewReader(f)
	tick := time.NewTicker(time.Second)
	defer tick.Stop()
	var partial string
	for {
		select {
		case <-r.Context().Done():
			return
		case <-tick.C:
			for {
				line, err := rd.ReadString('\n')
				partial += line
				if err != nil {
					break
				}
				fmt.Fprintf(w, "data: %s\n\n", trimNL(partial))
				partial = ""
			}
			fl.Flush()
		}
	}
}

func trimNL(s string) string {
	for len(s) > 0 && (s[len(s)-1] == '\n' || s[len(s)-1] == '\r') {
		s = s[:len(s)-1]
	}
	return s
}
