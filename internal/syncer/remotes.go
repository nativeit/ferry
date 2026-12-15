package syncer

import (
	"context"
	"fmt"
	"slices"
	"time"

	"code.dev.nativeit.net/nativeit/ferry/internal/bookmarks"
	"code.dev.nativeit.net/nativeit/ferry/internal/config"
	"code.dev.nativeit.net/nativeit/ferry/internal/remote"
	"code.dev.nativeit.net/nativeit/ferry/internal/state"
)

// RemoteTimeout bounds the work on one remote source per sync.
var RemoteTimeout = 3 * time.Minute

// remotesFor returns the enabled remotes opts selects.
func (e *Engine) remotesFor(opts Options) []config.Remote {
	var out []config.Remote
	for _, rc := range e.Cfg.EnabledRemotes() {
		if len(opts.RemoteIDs) == 0 || slices.Contains(opts.RemoteIDs, rc.ID) {
			out = append(out, rc)
		}
	}
	return out
}

// pulledFolders is the set of browser folders that hold pulled remote
// content. They are never pushed, so nothing loops between services.
func (e *Engine) pulledFolders() map[string]bool {
	m := map[string]bool{}
	for _, rc := range e.Cfg.Remotes {
		m[rc.FolderName()] = true
	}
	return m
}

// syncRemotes pushes the primary's bookmarks to "push" remotes, then pulls
// "pull" remotes into a folder in every browser.
func (e *Engine) syncRemotes(r *Report, st *state.State, primary *Target, targets []*Target, running map[string]bool, opts Options) {
	rcs := e.remotesFor(opts)
	if len(rcs) == 0 {
		return
	}
	var items []remote.Item
	var itemsErr error
	itemsRead := false
	pushItems := func() ([]remote.Item, error) {
		if !itemsRead {
			itemsRead = true
			t, err := bookmarks.Read(primary.Browser)
			if err != nil {
				itemsErr = fmt.Errorf("read %s bookmarks: %w", primary.ID, err)
			} else {
				skip := e.pulledFolders()
				items = remote.Flatten(t, func(title string) bool { return skip[title] })
			}
		}
		return items, itemsErr
	}
	for _, rc := range rcs {
		rs := st.Remote(rc.ID)
		rs.Status, rs.Message = "", ""
		failed := false
		fail := func(err error) {
			failed = true
			e.Log.Error("remote sync error", "remote", rc.ID, "err", err)
			r.Errors = append(r.Errors, fmt.Errorf("remote %s: %w", rc.ID, err))
			rs.Status, rs.Message = "error", err.Error()
		}
		src, err := remote.Open(rc)
		if err != nil {
			fail(err)
			continue
		}
		ctx, cancel := context.WithTimeout(context.Background(), RemoteTimeout)
		if rc.Pushes() {
			its, err := pushItems()
			switch {
			case err != nil:
				fail(err)
			case opts.DryRun:
				r.add("remote %s: would add any of %d bookmarks from %s that it lacks", rc.ID, len(its), primary.ID)
			default:
				n, err := src.Push(ctx, its)
				rs.Pushed = n
				if err != nil {
					fail(fmt.Errorf("push: %w", err))
				} else {
					r.add("remote %s: added %d new bookmarks from %s", rc.ID, n, primary.ID)
				}
			}
		}
		if rc.Pulls() && !failed {
			node, err := src.Pull(ctx)
			if err != nil {
				fail(fmt.Errorf("pull: %w", err))
			} else {
				node.Title = rc.FolderName()
				node.Added = time.Now()
				n := remote.Count(node)
				rs.Pulled = n
				for _, t := range targets {
					if running[t.ID] {
						r.defer_(t.ID)
						continue
					}
					r.add("remote %s -> %s / %q (%d bookmarks)", rc.ID, t.ID, node.Title, n)
					if opts.DryRun {
						continue
					}
					if err := bookmarks.WriteImportFolder(t.Browser, node.Clone()); err != nil {
						e.fail(r, st, t.ID, fmt.Errorf("write bookmarks from remote %s: %w", rc.ID, err))
					}
				}
				if !opts.DryRun && len(r.Deferred) == 0 {
					rs.Hash = remote.Hash(node)
				}
			}
		}
		cancel()
		if !failed && !opts.DryRun {
			rs.Status, rs.LastSync = "ok", time.Now()
		}
	}
}

// RemotesChanged pulls each enabled "pull" remote and compares it with the
// content seen at the last sync. Errors count as "no change" (they are
// logged and surface in the next manual sync instead).
func (e *Engine) RemotesChanged() bool {
	st, err := e.Store.Load()
	if err != nil {
		return false
	}
	for _, rc := range e.Cfg.EnabledRemotes() {
		if rc.Pushes() && !rc.Pulls() {
			continue // push-only remotes follow local changes
		}
		src, err := remote.Open(rc)
		if err != nil {
			e.Log.Warn("remote check", "remote", rc.ID, "err", err)
			continue
		}
		ctx, cancel := context.WithTimeout(context.Background(), RemoteTimeout)
		node, err := src.Pull(ctx)
		cancel()
		if err != nil {
			e.Log.Warn("remote check", "remote", rc.ID, "err", err)
			continue
		}
		if prev := st.Remotes[rc.ID]; prev == nil || prev.Hash != remote.Hash(node) {
			e.Log.Info("remote changed", "remote", rc.ID)
			return true
		}
	}
	return false
}
