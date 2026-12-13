//go:build linux

package syncer

import (
	"strings"
	"testing"

	"code.dev.nativeit.net/nativeit/ferry/internal/bookmarks"
	"code.dev.nativeit.net/nativeit/ferry/internal/config"
	"code.dev.nativeit.net/nativeit/ferry/internal/remote/remotetest"
	"code.dev.nativeit.net/nativeit/ferry/internal/secrets"
)

func findFolder(t *bookmarks.Tree, title string) *bookmarks.Node {
	for _, c := range t.Other.Children {
		if c.IsFolder() && c.Title == title {
			return c
		}
	}
	return nil
}

func TestRemoteBothWays(t *testing.T) {
	defer secrets.SetKeyring(secrets.Memory{})()
	e, ch, ff := setup(t)
	srv := remotetest.Linkding("tok")
	defer srv.Close()
	srv.AddBookmark("https://remote.example/", "Remote one", 0)
	t.Setenv("FERRY_REMOTE_HOME_TOKEN", "tok")
	e.Cfg.Remotes = []config.Remote{{ID: "home", Type: "linkding", URL: srv.URL, Enabled: true, Direction: config.DirBoth, Tags: []string{"ferry"}}}
	if err := e.Cfg.Validate(); err != nil {
		t.Fatal(err)
	}

	// Dry run writes nothing.
	opts := e.DefaultOptions()
	opts.DryRun = true
	if _, err := e.Sync(opts); err != nil {
		t.Fatal(err)
	}
	if len(srv.Bookmarks) != 1 {
		t.Fatal("dry run pushed")
	}

	r, err := e.Sync(e.DefaultOptions())
	if err != nil {
		t.Fatal(err)
	}
	// Chrome (primary) had go.dev and forgejo.org: both pushed with tags.
	if len(srv.Bookmarks) != 3 {
		t.Fatalf("remote has %d bookmarks; actions %v", len(srv.Bookmarks), r.Actions)
	}
	if b := srv.Find("https://forgejo.org/"); b == nil || strings.Join(b.Tags, ",") != "ferry,work" {
		t.Fatalf("forgejo = %+v", b)
	}
	// Both browsers got the remote's bookmarks in "From home".
	chTree, _ := bookmarks.ReadChromium(bookmarks.ChromiumPath(ch))
	ffTree, _ := bookmarks.ReadFirefox(bookmarks.FirefoxPath(ff))
	for name, tr := range map[string]*bookmarks.Tree{"chrome": chTree, "firefox": ffTree} {
		f := findFolder(tr, "From home")
		if f == nil || len(f.Children) != 3 {
			t.Fatalf("%s: From home = %+v", name, f)
		}
	}
	st, _ := e.Store.Load()
	if rs := st.Remotes["home"]; rs == nil || rs.Status != "ok" || rs.Pushed != 2 || rs.Pulled != 3 || rs.Hash == "" {
		t.Fatalf("remote state = %+v", rs)
	}

	// A second sync pushes nothing new: the pulled folder is not sent back.
	before := len(srv.Bookmarks)
	if _, err := e.Sync(e.DefaultOptions()); err != nil {
		t.Fatal(err)
	}
	if len(srv.Bookmarks) != before {
		t.Fatalf("second sync pushed %d more", len(srv.Bookmarks)-before)
	}

	// The maintenance window skips while nothing changed, and runs once the
	// service has something new.
	if _, ran, err := e.Scheduled(); err != nil || ran {
		t.Fatalf("scheduled ran without changes: %v %v", ran, err)
	}
	srv.AddBookmark("https://new.example/", "New", 0)
	if _, ran, err := e.Scheduled(); err != nil || !ran {
		t.Fatalf("scheduled did not run after remote change: %v %v", ran, err)
	}
	ffTree, _ = bookmarks.ReadFirefox(bookmarks.FirefoxPath(ff))
	if f := findFolder(ffTree, "From home"); f == nil || len(f.Children) != 4 {
		t.Fatalf("firefox From home after change = %+v", f)
	}
}

func TestRemoteMissingSecret(t *testing.T) {
	defer secrets.SetKeyring(secrets.Memory{})()
	e, _, _ := setup(t)
	e.Cfg.Remotes = []config.Remote{{ID: "nokey", Type: "linkding", URL: "http://127.0.0.1:1", Enabled: true}}
	_, err := e.Sync(e.DefaultOptions())
	if err == nil || !strings.Contains(err.Error(), "ferry remote login nokey") {
		t.Fatalf("err = %v", err)
	}
	st, _ := e.Store.Load()
	if st.Remotes["nokey"].Status != "error" || !st.Pending {
		t.Fatalf("state = %+v pending=%v", st.Remotes["nokey"], st.Pending)
	}
}
