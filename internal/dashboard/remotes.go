package dashboard

import (
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"strings"
	"time"

	"code.dev.nativeit.net/nativeit/ferry/internal/config"
	"code.dev.nativeit.net/nativeit/ferry/internal/remote"
	"code.dev.nativeit.net/nativeit/ferry/internal/secrets"
	"code.dev.nativeit.net/nativeit/ferry/internal/state"
	"code.dev.nativeit.net/nativeit/ferry/internal/syncer"
)

type remoteView struct {
	config.Remote
	FolderName string              `json:"folderName"`
	Credential secrets.Source      `json:"credential"`
	EnvName    string              `json:"envName"`
	State      *state.RemoteStatus `json:"state,omitempty"`
}

// remotes lists the configured remote sources with where their credential
// comes from (never the credential itself) and their last status.
func (s *Server) remotes(w http.ResponseWriter, r *http.Request) {
	s.mu.Lock()
	defer s.mu.Unlock()
	st, err := s.store.Load()
	if err != nil {
		httpErr(w, err, 500)
		return
	}
	views := []remoteView{}
	for _, rc := range s.cfg.Remotes {
		views = append(views, remoteView{Remote: rc, FolderName: rc.FolderName(), Credential: secrets.Lookup(rc.ID),
			EnvName: secrets.EnvName(rc.ID), State: st.Remotes[rc.ID]})
	}
	writeJSON(w, map[string]any{"types": config.RemoteTypes, "remotes": views})
}

func (s *Server) remoteConfig(id string) (config.Remote, bool) {
	s.mu.Lock()
	defer s.mu.Unlock()
	if rc := s.cfg.Remote(id); rc != nil {
		return *rc, true
	}
	return config.Remote{}, false
}

// remoteSecret stores (PUT {"secret": "..."}) or deletes (DELETE) a remote's
// credential in the system keyring. The secret is never sent back.
func (s *Server) remoteSecret(w http.ResponseWriter, r *http.Request) {
	id := r.PathValue("id")
	if _, ok := s.remoteConfig(id); !ok && r.Method != http.MethodDelete {
		httpErr(w, fmt.Errorf("no remote %q; save it first", id), 404)
		return
	}
	if r.Method == http.MethodDelete {
		if err := secrets.Delete(id); err != nil {
			httpErr(w, err, 500)
			return
		}
		writeJSON(w, map[string]any{"credential": secrets.Lookup(id)})
		return
	}
	var in struct {
		Secret string `json:"secret"`
	}
	if err := json.NewDecoder(io.LimitReader(r.Body, 64<<10)).Decode(&in); err != nil {
		httpErr(w, err, 400)
		return
	}
	if err := secrets.Store(id, strings.TrimSpace(in.Secret)); err != nil {
		httpErr(w, fmt.Errorf("%w (or set %s in .env)", err, secrets.EnvName(id)), 400)
		return
	}
	s.log.Info("remote credential stored in keyring from dashboard", "remote", id)
	writeJSON(w, map[string]any{"credential": secrets.Lookup(id)})
}

func (s *Server) remoteTest(w http.ResponseWriter, r *http.Request) {
	rc, ok := s.remoteConfig(r.PathValue("id"))
	if !ok {
		httpErr(w, fmt.Errorf("no remote %q", r.PathValue("id")), 404)
		return
	}
	src, err := remote.Open(rc)
	if err == nil {
		ctx, cancel := context.WithTimeout(r.Context(), 30*time.Second)
		err = src.Ping(ctx)
		cancel()
	}
	if err != nil {
		writeJSON(w, map[string]any{"ok": false, "error": err.Error()})
		return
	}
	writeJSON(w, map[string]any{"ok": true})
}

// remoteSync runs only the remote part of a sync: ?id= limits it to one
// remote, ?dryRun=1 writes nothing.
func (s *Server) remoteSync(w http.ResponseWriter, r *http.Request) {
	if !s.busy.TryLock() {
		httpErr(w, fmt.Errorf("a sync is already running"), http.StatusConflict)
		return
	}
	defer s.busy.Unlock()
	s.mu.Lock()
	e := s.engine()
	s.mu.Unlock()
	opts := syncer.Options{Remotes: true, DryRun: r.URL.Query().Get("dryRun") == "1"}
	if id := r.URL.Query().Get("id"); id != "" {
		opts.RemoteIDs = []string{id}
	}
	rep, err := e.Sync(opts)
	resp := map[string]any{"report": rep}
	if err != nil {
		resp["error"] = err.Error()
	}
	writeJSON(w, resp)
}
