// Package state keeps Ferry's small persistent state: change fingerprints,
// the pending flag, last results and the bookmark merge base.
package state

import (
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"time"

	"code.dev.nativeit.net/nativeit/ferry/internal/bookmarks"
	"code.dev.nativeit.net/nativeit/ferry/internal/config"
)

// Dir returns the state directory: override, $XDG_STATE_HOME/ferry or
// ~/.local/state/ferry.
func Dir(override string) (string, error) {
	if override != "" {
		return override, nil
	}
	if x := os.Getenv("XDG_STATE_HOME"); x != "" {
		return filepath.Join(x, "ferry"), nil
	}
	home, err := os.UserHomeDir()
	if err != nil {
		return "", err
	}
	return filepath.Join(home, ".local", "state", "ferry"), nil
}

// BrowserStatus is the last known sync status of one browser.
type BrowserStatus struct {
	LastSync time.Time `json:"lastSync,omitempty"`
	Status   string    `json:"status,omitempty"` // ok, deferred, error, skipped
	Message  string    `json:"message,omitempty"`
}

// State is persisted as state.json.
type State struct {
	Pending       bool                         `json:"pending"`
	PendingSince  time.Time                    `json:"pendingSince,omitempty"`
	LastCheck     time.Time                    `json:"lastCheck,omitempty"`
	LastSync      time.Time                    `json:"lastSync,omitempty"`
	LastResult    string                       `json:"lastResult,omitempty"`
	Fingerprints  map[string]map[string]string `json:"fingerprints,omitempty"`
	Browsers      map[string]*BrowserStatus    `json:"browsers,omitempty"`
	PrefProposals int                          `json:"prefProposals,omitempty"`
	Remotes       map[string]*RemoteStatus     `json:"remotes,omitempty"`
}

// RemoteStatus is the last known sync status of one remote source.
type RemoteStatus struct {
	LastSync time.Time `json:"lastSync,omitempty"`
	Status   string    `json:"status,omitempty"` // ok, error
	Message  string    `json:"message,omitempty"`
	// Hash of the last pulled content, to tell whether the service changed.
	Hash   string `json:"hash,omitempty"`
	Pulled int    `json:"pulled,omitempty"` // bookmarks in the last pull
	Pushed int    `json:"pushed,omitempty"` // bookmarks added in the last push
}

// Remote returns (creating) the status entry for a remote id.
func (st *State) Remote(id string) *RemoteStatus {
	if st.Remotes == nil {
		st.Remotes = map[string]*RemoteStatus{}
	}
	r := st.Remotes[id]
	if r == nil {
		r = &RemoteStatus{}
		st.Remotes[id] = r
	}
	return r
}

// Store reads and writes state files in a directory.
type Store struct {
	Dir string
}

// Open returns a store, creating the directory.
func Open(dir string) (*Store, error) {
	if err := os.MkdirAll(dir, 0o700); err != nil {
		return nil, err
	}
	return &Store{Dir: dir}, nil
}

func (s *Store) path(name string) string { return filepath.Join(s.Dir, name) }

// LogPath is where the log file lives.
func (s *Store) LogPath() string { return s.path("ferry.log") }

// Load reads state.json (empty state if missing).
func (s *Store) Load() (*State, error) {
	st := &State{Fingerprints: map[string]map[string]string{}, Browsers: map[string]*BrowserStatus{}}
	data, err := os.ReadFile(s.path("state.json"))
	if errors.Is(err, os.ErrNotExist) {
		return st, nil
	}
	if err != nil {
		return nil, err
	}
	if err := json.Unmarshal(data, st); err != nil {
		return nil, fmt.Errorf("state.json: %w", err)
	}
	if st.Fingerprints == nil {
		st.Fingerprints = map[string]map[string]string{}
	}
	if st.Browsers == nil {
		st.Browsers = map[string]*BrowserStatus{}
	}
	return st, nil
}

// Save writes state.json atomically.
func (s *Store) Save(st *State) error {
	data, err := json.MarshalIndent(st, "", "  ")
	if err != nil {
		return err
	}
	return config.WriteFileAtomic(s.path("state.json"), data, 0o600)
}

// Browser returns (creating) the status entry for id.
func (st *State) Browser(id string) *BrowserStatus {
	b := st.Browsers[id]
	if b == nil {
		b = &BrowserStatus{}
		st.Browsers[id] = b
	}
	return b
}

// LoadBase returns the last merged bookmark tree, or nil.
func (s *Store) LoadBase() (*bookmarks.Tree, error) {
	data, err := os.ReadFile(s.path("bookmarks-base.json"))
	if errors.Is(err, os.ErrNotExist) {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	t := bookmarks.NewTree()
	if err := json.Unmarshal(data, t); err != nil {
		return nil, err
	}
	return t, nil
}

// SaveBase stores the merged bookmark tree for the next three-way merge.
func (s *Store) SaveBase(t *bookmarks.Tree) error {
	data, err := json.Marshal(t)
	if err != nil {
		return err
	}
	return config.WriteFileAtomic(s.path("bookmarks-base.json"), data, 0o600)
}

// Fingerprint returns a cheap change marker (size + mtime) for files; missing
// files are recorded as "-".
func Fingerprint(files []string) map[string]string {
	out := map[string]string{}
	for _, f := range files {
		st, err := os.Stat(f)
		if err != nil {
			out[f] = "-"
			continue
		}
		out[f] = fmt.Sprintf("%d:%d", st.Size(), st.ModTime().UnixNano())
	}
	return out
}

// Equal compares two fingerprints.
func Equal(a, b map[string]string) bool {
	if len(a) != len(b) {
		return false
	}
	for k, v := range a {
		if b[k] != v {
			return false
		}
	}
	return true
}
