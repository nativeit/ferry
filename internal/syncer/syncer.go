// Package syncer runs change checks and sync routines across configured
// browsers.
package syncer

import (
	"errors"
	"fmt"
	"log/slog"
	"path/filepath"
	"strings"
	"time"

	"code.dev.nativeit.net/nativeit/ferry/internal/bookmarks"
	"code.dev.nativeit.net/nativeit/ferry/internal/browser"
	"code.dev.nativeit.net/nativeit/ferry/internal/config"
	"code.dev.nativeit.net/nativeit/ferry/internal/cookies"
	"code.dev.nativeit.net/nativeit/ferry/internal/prefs"
	"code.dev.nativeit.net/nativeit/ferry/internal/state"
)

// Target is a configured browser that was found on this system.
type Target struct {
	*browser.Browser
	Priority int
}

// Engine runs checks and syncs.
type Engine struct {
	Cfg   *config.Config
	Store *state.Store
	Log   *slog.Logger
}

// Resolve returns the installed, enabled browsers ordered for sync: the
// primary first, then by priority (desc). Missing browsers are logged.
//
// Primary selection: general.primary if set; otherwise the browser with the
// highest priority above 0; otherwise the system default browser (if
// configured); otherwise the first configured browser.
func (e *Engine) Resolve() (primary *Target, all []*Target, err error) {
	for _, bc := range e.Cfg.SortedBrowsers() {
		b, err := browser.Find(bc.ID, bc.Profile)
		if err != nil {
			e.Log.Warn("browser unavailable", "browser", bc.ID, "err", err)
			continue
		}
		all = append(all, &Target{Browser: b, Priority: bc.Priority})
	}
	if len(all) == 0 {
		return nil, nil, errors.New("no configured browser was found; run `ferry init` or `ferry browsers`")
	}
	pick := func(id string) *Target {
		for _, t := range all {
			if t.ID == id {
				return t
			}
		}
		return nil
	}
	switch {
	case e.Cfg.General.Primary != "":
		primary = pick(e.Cfg.General.Primary)
		if primary == nil {
			return nil, nil, fmt.Errorf("primary browser %q is not configured or not installed", e.Cfg.General.Primary)
		}
	case all[0].Priority > 0:
		primary = all[0]
	default:
		if k, ok := browser.SystemDefault(); ok {
			primary = pick(k.ID)
		}
		if primary == nil {
			primary = all[0]
		}
	}
	ordered := []*Target{primary}
	for _, t := range all {
		if t != primary {
			ordered = append(ordered, t)
		}
	}
	return primary, ordered, nil
}

// watchedFiles lists the files whose change means a sync is needed.
func watchedFiles(b *browser.Browser) []string {
	var fs []string
	add := func(p string, sqlite bool) {
		fs = append(fs, p)
		if sqlite {
			fs = append(fs, p+"-wal")
		}
	}
	switch b.Engine {
	case browser.Chromium:
		add(bookmarks.ChromiumPath(b.Profile), false)
		add(cookies.ChromiumPath(b.Profile), true)
		add(filepath.Join(b.Profile, "Preferences"), false)
	case browser.Gecko:
		add(bookmarks.FirefoxPath(b.Profile), true)
		add(cookies.FirefoxPath(b.Profile), true)
		add(filepath.Join(b.Profile, "prefs.js"), false)
		add(filepath.Join(b.Profile, "extensions.json"), false)
	}
	return fs
}

// Check is the ultra-light change detector run at login and hourly. It only
// stats a handful of files and sets the pending flag when something changed.
func (e *Engine) Check() (changed bool, err error) {
	st, err := e.Store.Load()
	if err != nil {
		return false, err
	}
	_, targets, err := e.Resolve()
	if err != nil {
		return false, err
	}
	for _, t := range targets {
		fp := state.Fingerprint(watchedFiles(t.Browser))
		if !state.Equal(fp, st.Fingerprints[t.ID]) {
			changed = true
			e.Log.Debug("change detected", "browser", t.ID)
		}
	}
	st.LastCheck = time.Now()
	if changed && !st.Pending {
		st.Pending, st.PendingSince = true, time.Now()
	}
	return changed, e.Store.Save(st)
}

// Options select what a sync does.
type Options struct {
	Bookmarks bool
	Cookies   bool
	Prefs     bool
	// Remotes pulls from and pushes to the enabled remote sources.
	Remotes bool
	// RemoteIDs limits remote work to these ids (empty means all enabled).
	RemoteIDs []string
	DryRun    bool
}

// DefaultOptions follows the config.
func (e *Engine) DefaultOptions() Options {
	return Options{Bookmarks: e.Cfg.Bookmarks.Enabled, Cookies: e.Cfg.Cookies.Enabled, Prefs: e.Cfg.Prefs.Enabled,
		Remotes: len(e.Cfg.EnabledRemotes()) > 0}
}

// Report summarizes a sync.
type Report struct {
	Primary  string
	Actions  []string
	Deferred []string // browsers that were running
	Errors   []error
	Prefs    []prefs.Proposal
}

func (r *Report) add(format string, a ...any) {
	r.Actions = append(r.Actions, fmt.Sprintf(format, a...))
}

// Scheduled runs the maintenance-window job: it syncs only if the change
// check flagged pending changes.
func (e *Engine) Scheduled() (*Report, bool, error) {
	st, err := e.Store.Load()
	if err != nil {
		return nil, false, err
	}
	if !st.Pending {
		// Run a check now in case the hourly timer missed something.
		changed, err := e.Check()
		if err != nil {
			return nil, false, err
		}
		// Remote sources are only checked here, once per window, so the
		// hourly check never touches the network.
		if !changed && e.RemotesChanged() {
			changed = true
		}
		if !changed {
			e.Log.Info("no changes since last sync; skipping maintenance window")
			return nil, false, nil
		}
	}
	r, err := e.Sync(e.DefaultOptions())
	return r, true, err
}

// Sync runs the enabled routines now.
func (e *Engine) Sync(opts Options) (*Report, error) {
	unlock, err := e.Store.Lock()
	if err != nil {
		return nil, err
	}
	defer unlock()
	st, err := e.Store.Load()
	if err != nil {
		return nil, err
	}
	primary, targets, err := e.Resolve()
	if err != nil {
		return nil, err
	}
	r := &Report{Primary: primary.ID}
	running := map[string]bool{}
	for _, t := range targets {
		if t.Running() {
			running[t.ID] = true
		}
	}
	for _, t := range targets {
		st.Browser(t.ID).Status, st.Browser(t.ID).Message = "", ""
	}
	e.Log.Info("sync start", "primary", primary.ID, "browsers", len(targets), "dryRun", opts.DryRun)

	if opts.Bookmarks {
		if e.Cfg.Bookmarks.Mode == config.ModeFull {
			e.syncBookmarksFull(r, st, targets, running, opts.DryRun)
		} else {
			e.syncBookmarksImport(r, st, primary, targets, running, opts.DryRun)
		}
	}
	if opts.Remotes {
		e.syncRemotes(r, st, primary, targets, running, opts)
	}
	if opts.Cookies {
		e.syncCookies(r, st, targets, running, opts.DryRun)
	}
	if opts.Prefs {
		e.diffPrefs(r, primary, targets)
	}

	for _, id := range r.Deferred {
		st.Browser(id).Status, st.Browser(id).Message = "deferred", "browser was running"
	}
	if !opts.DryRun {
		now := time.Now()
		for _, t := range targets {
			bs := st.Browser(t.ID)
			if running[t.ID] {
				continue
			}
			if bs.Status != "error" {
				bs.Status, bs.Message = "ok", ""
			}
			bs.LastSync = now
			// Record fingerprints after our own writes so they are not seen as changes.
			st.Fingerprints[t.ID] = state.Fingerprint(watchedFiles(t.Browser))
		}
		st.LastSync = now
		st.PrefProposals = len(r.Prefs)
		st.Pending = len(r.Deferred) > 0 || len(r.Errors) > 0
		if !st.Pending {
			st.PendingSince = time.Time{}
		}
		st.LastResult = r.Summary()
		if err := e.Store.Save(st); err != nil {
			return r, err
		}
	}
	e.Log.Info("sync done", "summary", r.Summary())
	return r, errors.Join(r.Errors...)
}

// Summary is a one-line result.
func (r *Report) Summary() string {
	s := fmt.Sprintf("%d actions", len(r.Actions))
	if len(r.Deferred) > 0 {
		s += fmt.Sprintf(", deferred (running): %s", strings.Join(r.Deferred, ", "))
	}
	if len(r.Prefs) > 0 {
		s += fmt.Sprintf(", %d settings proposals awaiting approval", len(r.Prefs))
	}
	if len(r.Errors) > 0 {
		s += fmt.Sprintf(", %d errors", len(r.Errors))
	}
	return s
}

func (r *Report) defer_(id string) {
	for _, d := range r.Deferred {
		if d == id {
			return
		}
	}
	r.Deferred = append(r.Deferred, id)
}

func (e *Engine) fail(r *Report, st *state.State, id string, err error) {
	e.Log.Error("sync error", "browser", id, "err", err)
	r.Errors = append(r.Errors, fmt.Errorf("%s: %w", id, err))
	if st != nil {
		bs := st.Browser(id)
		bs.Status, bs.Message = "error", err.Error()
	}
}

func (e *Engine) syncBookmarksImport(r *Report, st *state.State, primary *Target, targets []*Target, running map[string]bool, dry bool) {
	src, err := bookmarks.Read(primary.Browser)
	if err != nil {
		e.fail(r, st, primary.ID, fmt.Errorf("read bookmarks: %w", err))
		return
	}
	folderName := bookmarks.FolderName(e.Cfg.Bookmarks.ImportFolder, primary.Name)
	folder := src.AsFolder(folderName)
	n, _ := src.Count()
	for _, t := range targets[1:] {
		if running[t.ID] {
			r.defer_(t.ID)
			continue
		}
		r.add("bookmarks: %s -> %s / %q (%d bookmarks)", primary.ID, t.ID, folderName, n)
		if dry {
			continue
		}
		if err := bookmarks.WriteImportFolder(t.Browser, folder); err != nil {
			e.fail(r, st, t.ID, fmt.Errorf("write bookmarks: %w", err))
		}
	}
}

func (e *Engine) syncBookmarksFull(r *Report, st *state.State, targets []*Target, running map[string]bool, dry bool) {
	var trees []*bookmarks.Tree
	for _, t := range targets {
		tr, err := bookmarks.Read(t.Browser)
		if err != nil {
			e.fail(r, st, t.ID, fmt.Errorf("read bookmarks: %w", err))
			return // never merge with a tree missing: it would look like deletions
		}
		trees = append(trees, tr)
	}
	base, err := e.Store.LoadBase()
	if err != nil {
		e.fail(r, st, "state", err)
		return
	}
	merged := bookmarks.Merge(base, trees)
	n, f := merged.Count()
	allWritten := true
	for _, t := range targets {
		if running[t.ID] {
			r.defer_(t.ID)
			allWritten = false
			continue
		}
		r.add("bookmarks (full sync): write %d bookmarks / %d folders to %s", n, f, t.ID)
		if dry {
			continue
		}
		if err := bookmarks.WriteAll(t.Browser, merged); err != nil {
			e.fail(r, st, t.ID, fmt.Errorf("write bookmarks: %w", err))
			allWritten = false
		}
	}
	// Only advance the merge base once every browser holds the merged tree,
	// otherwise a lagging browser would look like it deleted things.
	if !dry && allWritten {
		if err := e.Store.SaveBase(merged); err != nil {
			e.fail(r, st, "state", err)
		}
	}
}

// CookieFilter builds the cookie filter from config (domains + whitelist file).
func CookieFilter(cfg *config.Config) (cookies.Filter, error) {
	f := cookies.Filter{Domains: append([]string(nil), cfg.Cookies.Domains...), AutoCommon: cfg.Cookies.AutoCommon}
	if cfg.Cookies.WhitelistFile != "" {
		ds, err := cookies.LoadWhitelist(cfg.ResolvePath(cfg.Cookies.WhitelistFile))
		if err != nil {
			return f, fmt.Errorf("cookie whitelist: %w", err)
		}
		f.Domains = append(f.Domains, ds...)
	}
	return f, nil
}

func (e *Engine) syncCookies(r *Report, st *state.State, targets []*Target, running map[string]bool, dry bool) {
	f, err := CookieFilter(e.Cfg)
	if err != nil {
		e.fail(r, st, "cookies", err)
		return
	}
	if f.Empty() {
		e.Log.Warn("cookie sync enabled but no domains/whitelist/auto mode set; nothing to do")
		return
	}
	sets := make([][]cookies.Cookie, len(targets))
	for i, t := range targets {
		cs, skipped, err := cookies.Read(t.Browser, f)
		if err != nil {
			e.fail(r, st, t.ID, fmt.Errorf("read cookies: %w", err))
			return
		}
		if skipped > 0 {
			e.Log.Warn("some cookies could not be decrypted", "browser", t.ID, "count", skipped)
		}
		sets[i] = cs
	}
	merged := cookies.MergeByPriority(sets...)
	for i, t := range targets {
		have := map[string]string{}
		for _, c := range sets[i] {
			have[c.Key()] = c.Value
		}
		var todo []cookies.Cookie
		for _, c := range merged {
			if v, ok := have[c.Key()]; !ok || v != c.Value {
				todo = append(todo, c)
			}
		}
		if len(todo) == 0 {
			continue
		}
		if running[t.ID] {
			r.defer_(t.ID)
			continue
		}
		r.add("cookies: %d cookies -> %s", len(todo), t.ID)
		if dry {
			continue
		}
		if err := cookies.Write(t.Browser, todo); err != nil {
			e.fail(r, st, t.ID, fmt.Errorf("write cookies: %w", err))
		}
	}
}

// PrefProposals computes settings proposals from primary to all others.
func (e *Engine) PrefProposals(primary *Target, targets []*Target) ([]prefs.Proposal, error) {
	ms, err := prefs.LoadMappings(e.Cfg.ResolvePath(e.Cfg.Prefs.MappingFile))
	if err != nil {
		return nil, err
	}
	src, err := prefs.Read(primary.Browser)
	if err != nil {
		return nil, fmt.Errorf("%s: %w", primary.ID, err)
	}
	var out []prefs.Proposal
	for _, t := range targets {
		if t == primary {
			continue
		}
		dst, err := prefs.Read(t.Browser)
		if err != nil {
			e.Log.Warn("read settings", "browser", t.ID, "err", err)
			continue
		}
		out = append(out, prefs.Diff(ms, primary.Browser, src, t.Browser, dst)...)
	}
	return out, nil
}

func (e *Engine) diffPrefs(r *Report, primary *Target, targets []*Target) {
	ps, err := e.PrefProposals(primary, targets)
	if err != nil {
		e.Log.Warn("settings translation", "err", err)
		return
	}
	r.Prefs = ps
	if len(ps) > 0 {
		e.Log.Info("settings differ; review with `ferry prefs diff` and apply with `ferry prefs apply`", "proposals", len(ps))
	}
}
