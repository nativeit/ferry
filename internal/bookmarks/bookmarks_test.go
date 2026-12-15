package bookmarks

import (
	"os"
	"path/filepath"
	"testing"

	"code.dev.nativeit.net/nativeit/ferry/internal/testutil"
)

func sample() *Tree {
	t := NewTree()
	t.Toolbar.Children = []*Node{
		{Title: "Go", URL: "https://go.dev/"},
		{Title: "Work", Children: []*Node{{Title: "Forgejo", URL: "https://forgejo.org/"}}},
	}
	t.Menu.Children = []*Node{{Title: "MDN", URL: "https://developer.mozilla.org/"}}
	t.Other.Children = []*Node{{Title: "Ünïcode ✓", URL: "https://example.com/?q=1&x=2"}}
	return t
}

func TestChromiumRoundTrip(t *testing.T) {
	p := filepath.Join(t.TempDir(), "Bookmarks")
	if err := WriteChromium(p, sample()); err != nil {
		t.Fatal(err)
	}
	got, err := ReadChromium(p)
	if err != nil {
		t.Fatal(err)
	}
	if u, f := got.Count(); u != 4 || f != 1 {
		t.Fatalf("count = %d urls, %d folders", u, f)
	}
	if len(got.Menu.Children) != 1 || got.Menu.Children[0].Title != "MDN" {
		t.Fatalf("menu not restored: %+v", got.Menu.Children)
	}
	if got.Other.Children[0].Title != "Ünïcode ✓" {
		t.Fatalf("title = %q", got.Other.Children[0].Title)
	}
}

func TestChromeChecksumKnown(t *testing.T) {
	// Checksum of a file with three empty roots, ids 1-3 and Chromium's
	// default root names, computed independently with Python:
	//   md5(b"1"+"Bookmarks bar".encode("utf-16-le")+b"folder"+
	//       b"2"+"Other bookmarks".encode("utf-16-le")+b"folder"+
	//       b"3"+"Mobile bookmarks".encode("utf-16-le")+b"folder")
	f := &chromeFile{Roots: map[string]*chromeNode{
		"bookmark_bar": {ID: "1", Name: "Bookmarks bar", Type: "folder"},
		"other":        {ID: "2", Name: "Other bookmarks", Type: "folder"},
		"synced":       {ID: "3", Name: "Mobile bookmarks", Type: "folder"},
	}}
	if got := chromeChecksum(f); got != emptyChecksum {
		t.Fatalf("checksum = %s, want %s", got, emptyChecksum)
	}
}

func TestFirefoxWriteRead(t *testing.T) {
	home := t.TempDir()
	prof, err := testutil.FirefoxProfile(home, "abc.default-release")
	if err != nil {
		t.Fatal(err)
	}
	p := FirefoxPath(prof)
	w, err := OpenFirefoxWriter(p)
	if err != nil {
		t.Fatal(err)
	}
	if err := w.ReplaceAll(sample()); err != nil {
		t.Fatal(err)
	}
	if err := w.Commit(); err != nil {
		t.Fatal(err)
	}
	got, err := ReadFirefox(p)
	if err != nil {
		t.Fatal(err)
	}
	if u, f := got.Count(); u != 4 || f != 1 {
		t.Fatalf("count = %d, %d", u, f)
	}
	if got.Toolbar.Children[1].Children[0].URL != "https://forgejo.org/" {
		t.Fatalf("toolbar = %+v", got.Toolbar.Children)
	}

	// Import folder twice: it is replaced, not duplicated.
	folder := sample().AsFolder("Imported Chrome")
	for i := 0; i < 2; i++ {
		w, err := OpenFirefoxWriter(p)
		if err != nil {
			t.Fatal(err)
		}
		if err := w.ReplaceImportFolder(folder); err != nil {
			t.Fatal(err)
		}
		if err := w.Commit(); err != nil {
			t.Fatal(err)
		}
	}
	got, _ = ReadFirefox(p)
	n := 0
	for _, c := range got.Other.Children {
		if c.Title == "Imported Chrome" {
			n++
		}
	}
	if n != 1 {
		t.Fatalf("import folder count = %d", n)
	}
	if u, _ := got.Count(); u != 8 {
		t.Fatalf("urls = %d, want 8", u)
	}
	if _, err := os.Stat(p + ".ferry-bak"); err != nil {
		t.Fatal("no backup written")
	}
}

func TestMerge(t *testing.T) {
	base := sample()
	a := sample() // primary: deletes Go, adds A-only
	a.Toolbar.Children = a.Toolbar.Children[1:]
	a.Toolbar.Children = append(a.Toolbar.Children, &Node{Title: "A only", URL: "https://a.example/"})
	b := sample() // secondary: renames MDN (loses to primary), adds B-only in Work
	b.Menu.Children[0].Title = "MDN docs"
	b.Toolbar.Children[1].Children = append(b.Toolbar.Children[1].Children, &Node{Title: "B only", URL: "https://b.example/"})

	m := Merge(base, []*Tree{a, b})
	urls := map[string]string{}
	var walk func(n *Node)
	walk = func(n *Node) {
		for _, c := range n.Children {
			if c.IsFolder() {
				walk(c)
			} else {
				urls[c.URL] = c.Title
			}
		}
	}
	for _, r := range m.Roots() {
		walk(r.Node)
	}
	if _, ok := urls["https://go.dev/"]; ok {
		t.Error("deleted bookmark came back")
	}
	for _, u := range []string{"https://a.example/", "https://b.example/", "https://forgejo.org/"} {
		if _, ok := urls[u]; !ok {
			t.Errorf("missing %s", u)
		}
	}
	if urls["https://developer.mozilla.org/"] != "MDN" {
		t.Errorf("title conflict: got %q, want primary's", urls["https://developer.mozilla.org/"])
	}

	// First run (no base): union.
	m = Merge(nil, []*Tree{a, b})
	if u, _ := m.Count(); u != 6 {
		t.Errorf("union count = %d, want 6", u)
	}
}

const emptyChecksum = "1e54fbb25d92a354f7aeaf576726429e"

func TestChromeTime(t *testing.T) {
	// 13_000_000_000_000_000 µs after 1601 = 2012-12-14 23:06:40 UTC
	got := ChromeTime(13_000_000_000_000_000).UTC()
	if got.Format("2006-01-02 15:04:05") != "2012-12-14 23:06:40" {
		t.Fatalf("ChromeTime = %v", got)
	}
	if ToChromeTime(got) != 13_000_000_000_000_000 {
		t.Fatal("round trip")
	}
}
