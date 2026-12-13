package bookmarks

import (
	"crypto/md5"
	"encoding/binary"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"strconv"
	"time"
	"unicode/utf16"
)

// Chromium stores bookmarks as JSON in <profile>/Bookmarks.

// unixToWebkit is the number of microseconds between 1601-01-01 (the epoch
// of Chromium timestamps) and 1970-01-01. time.Duration overflows over that
// span, so plain integer math is used.
const unixToWebkit = 11644473600 * 1_000_000

// ChromeTime converts a Chromium microsecond timestamp.
func ChromeTime(us int64) time.Time {
	if us <= 0 {
		return time.Time{}
	}
	return time.UnixMicro(us - unixToWebkit)
}

// ToChromeTime converts a time to a Chromium microsecond timestamp.
func ToChromeTime(t time.Time) int64 {
	if t.IsZero() {
		return 0
	}
	return t.UnixMicro() + unixToWebkit
}

// MenuFolderTitle is the folder in Chromium's "Other bookmarks" that holds
// Firefox's "Bookmarks Menu" root.
const MenuFolderTitle = "Bookmarks Menu"

type chromeNode struct {
	Children     []*chromeNode   `json:"children,omitempty"`
	DateAdded    string          `json:"date_added"`
	DateLastUsed string          `json:"date_last_used,omitempty"`
	DateModified string          `json:"date_modified,omitempty"`
	GUID         string          `json:"guid"`
	ID           string          `json:"id"`
	MetaInfo     json.RawMessage `json:"meta_info,omitempty"`
	Name         string          `json:"name"`
	Type         string          `json:"type"`
	URL          string          `json:"url,omitempty"`
}

type chromeFile struct {
	Checksum     string                 `json:"checksum"`
	Roots        map[string]*chromeNode `json:"roots"`
	SyncMetadata string                 `json:"sync_metadata,omitempty"`
	Version      int                    `json:"version"`
}

// Fixed GUIDs Chromium uses for its permanent folders.
const (
	guidBar    = "0bc5d13f-2cba-5d74-951f-3f233fe6c908"
	guidOther  = "82b081ec-3dd3-529c-8475-ab6c344590dd"
	guidSynced = "4cf2e351-0e85-532b-bb37-df045d8f8d0f"
)

// ChromiumPath returns the bookmarks file of a Chromium profile.
func ChromiumPath(profile string) string { return filepath.Join(profile, "Bookmarks") }

// ReadChromium reads a Chromium Bookmarks file.
func ReadChromium(path string) (*Tree, error) {
	data, err := os.ReadFile(path)
	if err != nil {
		if os.IsNotExist(err) {
			return NewTree(), nil
		}
		return nil, err
	}
	var f chromeFile
	if err := json.Unmarshal(data, &f); err != nil {
		return nil, fmt.Errorf("parse %s: %w", path, err)
	}
	t := NewTree()
	conv := func(cn *chromeNode, dst *Node) {
		if cn == nil {
			return
		}
		dst.Children = fromChrome(cn).Children
	}
	conv(f.Roots["bookmark_bar"], t.Toolbar)
	conv(f.Roots["other"], t.Other)
	conv(f.Roots["synced"], t.Mobile)
	// Undo the Menu mapping done by WriteChromium so round trips are stable.
	kept := t.Other.Children[:0]
	for _, c := range t.Other.Children {
		if c.IsFolder() && c.Title == MenuFolderTitle {
			t.Menu.Children = append(t.Menu.Children, c.Children...)
			continue
		}
		kept = append(kept, c)
	}
	t.Other.Children = kept
	return t, nil
}

func fromChrome(cn *chromeNode) *Node {
	us, _ := strconv.ParseInt(cn.DateAdded, 10, 64)
	n := &Node{Title: cn.Name, Added: ChromeTime(us)}
	if cn.Type == "url" {
		n.URL = cn.URL
		return n
	}
	for _, c := range cn.Children {
		n.Children = append(n.Children, fromChrome(c))
	}
	return n
}

// WriteChromium writes t as a Chromium Bookmarks file, keeping a backup of
// the previous file as Bookmarks.ferry-bak. The browser must not be running.
func WriteChromium(path string, t *Tree) error {
	now := strconv.FormatInt(ToChromeTime(time.Now()), 10)
	id := 0
	next := func() string { id++; return strconv.Itoa(id) }

	var conv func(n *Node) *chromeNode
	conv = func(n *Node) *chromeNode {
		added := now
		if !n.Added.IsZero() {
			added = strconv.FormatInt(ToChromeTime(n.Added), 10)
		}
		cn := &chromeNode{ID: next(), GUID: uuid4(), Name: n.Title, DateAdded: added}
		if !n.IsFolder() {
			cn.Type, cn.URL = "url", n.URL
			return cn
		}
		cn.Type, cn.DateModified = "folder", now
		cn.Children = []*chromeNode{}
		for _, c := range n.Children {
			cn.Children = append(cn.Children, conv(c))
		}
		return cn
	}
	root := func(name, guid string, children []*Node) *chromeNode {
		cn := &chromeNode{ID: next(), GUID: guid, Name: name, Type: "folder", DateAdded: now, DateModified: now, Children: []*chromeNode{}}
		for _, c := range children {
			cn.Children = append(cn.Children, conv(c))
		}
		return cn
	}
	other := append([]*Node(nil), t.Other.Children...)
	if t.Menu != nil && len(t.Menu.Children) > 0 {
		other = append(other, &Node{Title: MenuFolderTitle, Children: t.Menu.Children})
	}
	f := chromeFile{Version: 1, Roots: map[string]*chromeNode{}}
	f.Roots["bookmark_bar"] = root("Bookmarks bar", guidBar, t.Toolbar.Children)
	f.Roots["other"] = root("Other bookmarks", guidOther, other)
	var mobile []*Node
	if t.Mobile != nil {
		mobile = t.Mobile.Children
	}
	f.Roots["synced"] = root("Mobile bookmarks", guidSynced, mobile)
	f.Checksum = chromeChecksum(&f)

	data, err := json.MarshalIndent(&f, "", "   ")
	if err != nil {
		return err
	}
	if old, err := os.ReadFile(path); err == nil {
		if err := os.WriteFile(path+".ferry-bak", old, 0o600); err != nil {
			return fmt.Errorf("backup: %w", err)
		}
	}
	tmp := path + ".ferry-tmp"
	if err := os.WriteFile(tmp, data, 0o600); err != nil {
		return err
	}
	return os.Rename(tmp, path)
}

// chromeChecksum reproduces Chromium's BookmarkCodec checksum: an MD5 over
// each node in pre-order (id, UTF-16LE title, then "url"+url or "folder"),
// across bookmark_bar, other and synced.
func chromeChecksum(f *chromeFile) string {
	h := md5.New()
	var walk func(n *chromeNode)
	walk = func(n *chromeNode) {
		h.Write([]byte(n.ID))
		for _, u := range utf16.Encode([]rune(n.Name)) {
			var b [2]byte
			binary.LittleEndian.PutUint16(b[:], u)
			h.Write(b[:])
		}
		if n.Type == "url" {
			h.Write([]byte("url"))
			h.Write([]byte(n.URL))
			return
		}
		h.Write([]byte("folder"))
		for _, c := range n.Children {
			walk(c)
		}
	}
	for _, k := range []string{"bookmark_bar", "other", "synced"} {
		if r := f.Roots[k]; r != nil {
			walk(r)
		}
	}
	return hex.EncodeToString(h.Sum(nil))
}
