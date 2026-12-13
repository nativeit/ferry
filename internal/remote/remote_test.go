package remote

import (
	"context"
	"errors"
	"strings"
	"testing"

	"code.dev.nativeit.net/nativeit/ferry/internal/bookmarks"
	"code.dev.nativeit.net/nativeit/ferry/internal/config"
	"code.dev.nativeit.net/nativeit/ferry/internal/remote/remotetest"
	"code.dev.nativeit.net/nativeit/ferry/internal/secrets"
)

var ctx = context.Background()

// sampleTree is a small browser tree; "From work" stands for a folder that
// Ferry pulled from a remote and must never push back.
func sampleTree() *bookmarks.Tree {
	t := bookmarks.NewTree()
	t.Toolbar.Children = []*bookmarks.Node{
		{Title: "Go", URL: "https://go.dev/"},
		{Title: "Dev Tools", Children: []*bookmarks.Node{{Title: "Forgejo", URL: "https://forgejo.org"}}},
		{Title: "JS", URL: "javascript:alert(1)"},
	}
	t.Other.Children = []*bookmarks.Node{
		{Title: "From work", Children: []*bookmarks.Node{{Title: "Pulled", URL: "https://pulled.example"}}},
		{Title: "Dup", URL: "https://GO.dev"},
	}
	return t
}

func items() []Item {
	return Flatten(sampleTree(), func(s string) bool { return s == "From work" })
}

func TestFlatten(t *testing.T) {
	its := items()
	if len(its) != 2 {
		t.Fatalf("items = %+v", its)
	}
	if its[1].URL != "https://forgejo.org" || strings.Join(its[1].Path, "/") != "Bookmarks Toolbar/Dev Tools" {
		t.Fatalf("item = %+v", its[1])
	}
}

func open(t *testing.T, rc config.Remote, secret string) Source {
	t.Helper()
	s, err := New(rc, secret, nil)
	if err != nil {
		t.Fatal(err)
	}
	return s
}

func urls(n *bookmarks.Node) []string {
	var out []string
	var walk func(n *bookmarks.Node, p string)
	walk = func(n *bookmarks.Node, p string) {
		for _, c := range n.Children {
			if c.IsFolder() {
				walk(c, p+c.Title+"/")
			} else {
				out = append(out, p+c.URL)
			}
		}
	}
	walk(n, "")
	return out
}

func checkPushTwice(t *testing.T, s Source, want int) {
	t.Helper()
	n, err := s.Push(ctx, items())
	if err != nil {
		t.Fatal(err)
	}
	if n != want {
		t.Fatalf("pushed %d, want %d", n, want)
	}
	if n, err = s.Push(ctx, items()); err != nil || n != 0 {
		t.Fatalf("second push added %d (err %v), want 0", n, err)
	}
}

func TestLinkding(t *testing.T) {
	srv := remotetest.Linkding("tok")
	defer srv.Close()
	for i := 0; i < 120; i++ { // more than one page
		srv.AddBookmark("https://example.com/"+string(rune('a'+i%26))+strings.Repeat("x", i), "Ex", 0)
	}
	srv.AddBookmark("https://go.dev", "Go (already there)", 0)
	rc := config.Remote{ID: "ld", Type: "linkding", URL: srv.URL + "/", Tags: []string{"from ferry"}}
	if err := open(t, rc, "bad").Ping(ctx); err == nil || !strings.Contains(err.Error(), "401") {
		t.Fatalf("bad token: err = %v", err)
	}
	s := open(t, rc, "tok")
	if err := s.Ping(ctx); err != nil {
		t.Fatal(err)
	}
	n, err := s.Pull(ctx)
	if err != nil {
		t.Fatal(err)
	}
	if Count(n) != 121 {
		t.Fatalf("pulled %d", Count(n))
	}
	checkPushTwice(t, s, 1)
	b := srv.Find("https://forgejo.org")
	if b == nil || strings.Join(b.Tags, ",") != "from-ferry,dev-tools" {
		t.Fatalf("pushed = %+v", b)
	}
}

func TestNextcloud(t *testing.T) {
	srv := remotetest.Nextcloud("steve", "app-pass")
	defer srv.Close()
	f := srv.AddFolder("Reading", -1)
	srv.AddBookmark("https://blog.example", "Blog", f.ID)
	srv.AddBookmark("https://top.example", "Top", -1)
	rc := config.Remote{ID: "nc", Type: "nextcloud", URL: srv.URL, Username: "steve"}
	s := open(t, rc, "app-pass")
	if err := s.Ping(ctx); err != nil {
		t.Fatal(err)
	}
	n, err := s.Pull(ctx)
	if err != nil {
		t.Fatal(err)
	}
	if got := strings.Join(urls(n), " "); got != "Reading/https://blog.example https://top.example" {
		t.Fatalf("pulled %s", got)
	}
	checkPushTwice(t, s, 2)
	b := srv.Find("https://forgejo.org")
	dev := srv.FolderByID(b.Folder)
	tb := srv.FolderByID(dev.Parent)
	ferry := srv.FolderByID(tb.Parent)
	if dev.Title != "Dev Tools" || tb.Title != "Bookmarks Toolbar" || ferry.Title != "Ferry" || ferry.Parent != -1 {
		t.Fatalf("folders: %+v %+v %+v", dev, tb, ferry)
	}
	if err := open(t, rc, "nope").Ping(ctx); err == nil {
		t.Fatal("bad password accepted")
	}
}

func TestKarakeep(t *testing.T) {
	srv := remotetest.Karakeep("key")
	defer srv.Close()
	l := srv.AddFolder("Recipes", 0)
	sub := srv.AddFolder("Soups", l.ID)
	srv.AddBookmark("https://a.example", "A", 0)
	srv.AddBookmark("https://b.example", "B", l.ID)
	srv.AddBookmark("https://c.example", "C", sub.ID)
	srv.AddBookmark("https://d.example", "D", 0)
	s := open(t, config.Remote{ID: "kk", Type: "hoarder", URL: srv.URL + "/api/v1"}, "key")
	if err := s.Ping(ctx); err != nil {
		t.Fatal(err)
	}
	n, err := s.Pull(ctx)
	if err != nil {
		t.Fatal(err)
	}
	if got := strings.Join(urls(n), " "); got != "Recipes/Soups/https://c.example Recipes/https://b.example https://a.example https://d.example" {
		t.Fatalf("pulled %s", got)
	}
	checkPushTwice(t, s, 2)
	if b := srv.Find("https://forgejo.org"); b == nil || strings.Join(b.Tags, ",") != "Dev Tools" {
		t.Fatalf("pushed = %+v", b)
	}
}

func TestLinkwarden(t *testing.T) {
	srv := remotetest.Linkwarden("tok")
	defer srv.Close()
	c := srv.AddFolder("Work", 0)
	sub := srv.AddFolder("Docs", c.ID)
	srv.AddFolder("Empty", 0)
	for _, u := range []string{"https://1.example", "https://2.example", "https://3.example"} {
		srv.AddBookmark(u, "n", sub.ID)
	}
	srv.AddBookmark("https://go.dev/", "Go", c.ID)
	s := open(t, config.Remote{ID: "lw", Type: "linkwarden", URL: srv.URL}, "tok")
	n, err := s.Pull(ctx)
	if err != nil {
		t.Fatal(err)
	}
	if got := strings.Join(urls(n), " "); got != "Work/Docs/https://1.example Work/Docs/https://2.example Work/Docs/https://3.example Work/https://go.dev/" {
		t.Fatalf("pulled %s", got)
	}
	checkPushTwice(t, s, 1)
	b := srv.Find("https://forgejo.org")
	if b == nil || srv.FolderByID(b.Folder).Title != "Ferry" || strings.Join(b.Tags, ",") != "Dev Tools" {
		t.Fatalf("pushed = %+v", b)
	}
}

const floccusFile = `<?xml version="1.0" encoding="UTF-8"?>
<!DOCTYPE xbel PUBLIC "+//IDN python.org//DTD XML Bookmark Exchange Language 1.0//EN//XML" "http://pyxml.sourceforge.net/topics/dtds/xbel.dtd">
<xbel version="1.0">
<!--- highestId :40: for Floccus bookmark sync browser extension -->
<folder id="1"><title>Bookmarks Toolbar</title>
  <bookmark href="https://go.dev/" id="2"><title>Go &amp; more</title></bookmark>
</folder>
<bookmark href="https://loose.example" id="3"><title>Loose</title></bookmark>
</xbel>`

func TestXBEL(t *testing.T) {
	srv := remotetest.WebDAV("u", "p")
	defer srv.Close()
	rc := config.Remote{ID: "fl", Type: "floccus", URL: srv.URL + "/bookmarks.xbel", Username: "u"}
	s := open(t, rc, "p")
	// Missing file: ping is fine, push creates it.
	if err := s.Ping(ctx); err != nil {
		t.Fatal(err)
	}
	srv.File = []byte(floccusFile)
	n, err := s.Pull(ctx)
	if err != nil {
		t.Fatal(err)
	}
	if got := strings.Join(urls(n), " "); got != "Bookmarks Toolbar/https://go.dev/ https://loose.example" {
		t.Fatalf("pulled %s", got)
	}
	if n.Children[0].Children[0].Title != "Go & more" {
		t.Fatalf("title = %q", n.Children[0].Children[0].Title)
	}
	srv.Locked = true
	if _, err := s.Push(ctx, items()); !errors.Is(err, ErrLocked) {
		t.Fatalf("locked push: %v", err)
	}
	srv.Locked = false
	checkPushTwice(t, s, 1)
	file := string(srv.File)
	if !strings.Contains(file, "highestId :42:") || !strings.Contains(file, `<bookmark href="https://forgejo.org" id="42">`) {
		t.Fatalf("file:\n%s", file)
	}
	n, err = s.Pull(ctx)
	if err != nil {
		t.Fatal(err)
	}
	if got := strings.Join(urls(n), " "); got != "Bookmarks Toolbar/https://go.dev/ Bookmarks Toolbar/Dev Tools/https://forgejo.org https://loose.example" {
		t.Fatalf("after push %s", got)
	}
	srv.File = []byte("U2FsdGVkX1+encrypted")
	if _, err := s.Pull(ctx); !errors.Is(err, ErrEncrypted) {
		t.Fatalf("encrypted: %v", err)
	}
}

func TestOpenNeedsSecret(t *testing.T) {
	defer secrets.SetKeyring(secrets.Memory{})()
	rc := config.Remote{ID: "home-ld", Type: "linkding", URL: "https://ld.example"}
	if _, err := Open(rc); !errors.Is(err, ErrNoSecret) || !strings.Contains(err.Error(), "FERRY_REMOTE_HOME_LD_TOKEN") {
		t.Fatalf("err = %v", err)
	}
	t.Setenv("FERRY_REMOTE_HOME_LD_TOKEN", "x")
	if _, err := Open(rc); err != nil {
		t.Fatal(err)
	}
}

func TestHashStable(t *testing.T) {
	a := &bookmarks.Node{Children: []*bookmarks.Node{{Title: "x", URL: "https://x"}}}
	b := &bookmarks.Node{Children: []*bookmarks.Node{{Title: "x", URL: "https://x"}}}
	if Hash(a) != Hash(b) {
		t.Fatal("hash differs")
	}
	b.Children[0].Title = "y"
	if Hash(a) == Hash(b) {
		t.Fatal("hash same")
	}
}
