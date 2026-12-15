//go:build linux

package syncer

import (
	"io"
	"log/slog"
	"os"
	"path/filepath"
	"testing"
	"time"

	"code.dev.nativeit.net/nativeit/ferry/internal/bookmarks"
	"code.dev.nativeit.net/nativeit/ferry/internal/browser"
	"code.dev.nativeit.net/nativeit/ferry/internal/config"
	"code.dev.nativeit.net/nativeit/ferry/internal/state"
	"code.dev.nativeit.net/nativeit/ferry/internal/testutil"
)

func setup(t *testing.T) (*Engine, string, string) {
	t.Helper()
	home := t.TempDir()
	t.Setenv("HOME", home)
	t.Setenv("XDG_CONFIG_HOME", filepath.Join(home, ".config"))
	ff, err := testutil.FirefoxProfile(home, "x.default-release")
	if err != nil {
		t.Fatal(err)
	}
	ch, err := testutil.ChromeProfile(home)
	if err != nil {
		t.Fatal(err)
	}
	cfg := config.Default()
	cfg.SetPath(filepath.Join(home, "proj", ".conf"))
	cfg.General.Primary = "chrome"
	cfg.Browsers = []config.BrowserConfig{{ID: "chrome", Priority: 100, Enabled: true}, {ID: "firefox", Enabled: true}}
	st, err := state.Open(filepath.Join(home, "state"))
	if err != nil {
		t.Fatal(err)
	}
	return &Engine{Cfg: cfg, Store: st, Log: slog.New(slog.NewTextHandler(io.Discard, nil))}, ch, ff
}

func TestImportModeAndChangeCheck(t *testing.T) {
	e, ch, ff := setup(t)
	r, err := e.Sync(e.DefaultOptions())
	if err != nil {
		t.Fatal(err)
	}
	if len(r.Actions) != 1 {
		t.Fatalf("actions = %v", r.Actions)
	}
	tree, err := bookmarks.ReadFirefox(bookmarks.FirefoxPath(ff))
	if err != nil {
		t.Fatal(err)
	}
	if len(tree.Other.Children) != 1 || tree.Other.Children[0].Title != "Imported Google Chrome" {
		t.Fatalf("firefox other = %+v", tree.Other.Children)
	}
	if u, _ := tree.Count(); u != 2 {
		t.Fatalf("urls = %d", u)
	}

	// Nothing changed since the sync: check is clean and the window is skipped.
	if changed, err := e.Check(); err != nil || changed {
		t.Fatalf("check after sync: %v %v", changed, err)
	}
	if _, ran, err := e.Scheduled(); err != nil || ran {
		t.Fatalf("scheduled ran without changes: %v %v", ran, err)
	}

	// Touch Chrome's bookmarks: check flags pending, scheduled run syncs.
	time.Sleep(10 * time.Millisecond)
	now := time.Now()
	os.Chtimes(bookmarks.ChromiumPath(ch), now, now)
	if changed, err := e.Check(); err != nil || !changed {
		t.Fatalf("check did not see change: %v %v", changed, err)
	}
	if _, ran, err := e.Scheduled(); err != nil || !ran {
		t.Fatalf("scheduled did not run: %v %v", ran, err)
	}
	s, _ := e.Store.Load()
	if s.Pending {
		t.Fatal("still pending after sync")
	}
}

func TestFullSync(t *testing.T) {
	e, ch, ff := setup(t)
	e.Cfg.Bookmarks.Mode = config.ModeFull
	// Firefox has its own bookmark.
	w, err := bookmarks.OpenFirefoxWriter(bookmarks.FirefoxPath(ff))
	if err != nil {
		t.Fatal(err)
	}
	tr := bookmarks.NewTree()
	tr.Menu.Children = []*bookmarks.Node{{Title: "MDN", URL: "https://developer.mozilla.org/"}}
	if err := w.ReplaceAll(tr); err != nil {
		t.Fatal(err)
	}
	w.Commit()

	if _, err := e.Sync(e.DefaultOptions()); err != nil {
		t.Fatal(err)
	}
	for _, read := range []func() (*bookmarks.Tree, error){
		func() (*bookmarks.Tree, error) { return bookmarks.ReadChromium(bookmarks.ChromiumPath(ch)) },
		func() (*bookmarks.Tree, error) { return bookmarks.ReadFirefox(bookmarks.FirefoxPath(ff)) },
	} {
		got, err := read()
		if err != nil {
			t.Fatal(err)
		}
		if u, _ := got.Count(); u != 3 {
			t.Fatalf("urls = %d, want 3", u)
		}
		if len(got.Menu.Children) != 1 {
			t.Fatalf("menu = %+v", got.Menu.Children)
		}
	}

	// Delete Go in Firefox; next full sync removes it from Chrome too.
	ffTree, _ := bookmarks.ReadFirefox(bookmarks.FirefoxPath(ff))
	ffTree.Toolbar.Children = ffTree.Toolbar.Children[1:]
	b, _ := browser.Find("firefox", "")
	if err := bookmarks.WriteAll(b, ffTree); err != nil {
		t.Fatal(err)
	}
	if _, err := e.Sync(e.DefaultOptions()); err != nil {
		t.Fatal(err)
	}
	chTree, _ := bookmarks.ReadChromium(bookmarks.ChromiumPath(ch))
	for _, n := range chTree.Toolbar.Children {
		if n.URL == "https://go.dev/" {
			t.Fatal("deletion did not propagate")
		}
	}
}

func TestDryRunWritesNothing(t *testing.T) {
	e, _, ff := setup(t)
	before, _ := os.ReadFile(bookmarks.FirefoxPath(ff))
	opts := e.DefaultOptions()
	opts.DryRun = true
	r, err := e.Sync(opts)
	if err != nil || len(r.Actions) == 0 {
		t.Fatalf("%v %v", r, err)
	}
	after, _ := os.ReadFile(bookmarks.FirefoxPath(ff))
	if string(before) != string(after) {
		t.Fatal("dry run modified firefox")
	}
}

func TestPrefProposals(t *testing.T) {
	e, _, _ := setup(t)
	p, all, err := e.Resolve()
	if err != nil {
		t.Fatal(err)
	}
	ps, err := e.PrefProposals(p, all)
	if err != nil {
		t.Fatal(err)
	}
	got := map[string]any{}
	for _, x := range ps {
		got[x.Key] = x.To
	}
	if got["browser.startup.homepage"] != "https://www.google.com/" || got["browser.download.useDownloadDir"] != false ||
		got["privacy.donottrackheader.enabled"] != false {
		t.Fatalf("proposals = %v", got)
	}
}
