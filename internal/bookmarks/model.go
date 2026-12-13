// Package bookmarks reads and writes browser bookmarks through a common
// model, and merges trees across browsers.
package bookmarks

import (
	"crypto/rand"
	"encoding/hex"
	"strings"
	"time"
)

// Node is a bookmark (URL != "") or a folder (URL == "").
type Node struct {
	Title    string    `json:"title"`
	URL      string    `json:"url,omitempty"`
	Added    time.Time `json:"added,omitempty"`
	Children []*Node   `json:"children,omitempty"`
}

// IsFolder reports whether n is a folder.
func (n *Node) IsFolder() bool { return n.URL == "" }

// Tree is a browser's bookmark roots in the common model.
//
// Chromium has no "menu" root: when writing to Chromium, menu content goes
// into a "Bookmarks Menu" folder inside Other.
type Tree struct {
	Toolbar *Node `json:"toolbar"`
	Menu    *Node `json:"menu"`
	Other   *Node `json:"other"`
	Mobile  *Node `json:"mobile"`
}

// Root names, also used as the first path segment in merges.
const (
	RootToolbar = "toolbar"
	RootMenu    = "menu"
	RootOther   = "other"
	RootMobile  = "mobile"
)

// NewTree returns an empty tree.
func NewTree() *Tree {
	return &Tree{
		Toolbar: &Node{Title: "Bookmarks Toolbar"},
		Menu:    &Node{Title: "Bookmarks Menu"},
		Other:   &Node{Title: "Other Bookmarks"},
		Mobile:  &Node{Title: "Mobile Bookmarks"},
	}
}

// Roots returns root nodes keyed by root name, in a stable order.
func (t *Tree) Roots() []struct {
	Name string
	Node *Node
} {
	return []struct {
		Name string
		Node *Node
	}{
		{RootToolbar, t.Toolbar}, {RootMenu, t.Menu}, {RootOther, t.Other}, {RootMobile, t.Mobile},
	}
}

// Count returns the number of bookmarks and folders below the roots.
func (t *Tree) Count() (urls, folders int) {
	var walk func(n *Node)
	walk = func(n *Node) {
		for _, c := range n.Children {
			if c.IsFolder() {
				folders++
				walk(c)
			} else {
				urls++
			}
		}
	}
	for _, r := range t.Roots() {
		if r.Node != nil {
			walk(r.Node)
		}
	}
	return
}

// AsFolder wraps the whole tree into one folder (used by import mode).
func (t *Tree) AsFolder(title string) *Node {
	f := &Node{Title: title, Added: time.Now()}
	for _, r := range t.Roots() {
		if r.Node == nil || len(r.Node.Children) == 0 {
			continue
		}
		f.Children = append(f.Children, &Node{Title: r.Node.Title, Added: r.Node.Added, Children: r.Node.Children})
	}
	return f
}

// Clone deep-copies a node.
func (n *Node) Clone() *Node {
	if n == nil {
		return nil
	}
	c := *n
	c.Children = make([]*Node, len(n.Children))
	for i, ch := range n.Children {
		c.Children[i] = ch.Clone()
	}
	return &c
}

// Clone deep-copies a tree.
func (t *Tree) Clone() *Tree {
	return &Tree{Toolbar: t.Toolbar.Clone(), Menu: t.Menu.Clone(), Other: t.Other.Clone(), Mobile: t.Mobile.Clone()}
}

// FolderName expands "{browser}" in an import folder template.
func FolderName(tmpl, browserName string) string {
	if browserName == "" {
		browserName = "Default"
	}
	return strings.ReplaceAll(tmpl, "{browser}", browserName)
}

func randHex(n int) string {
	b := make([]byte, n)
	_, _ = rand.Read(b)
	return hex.EncodeToString(b)
}

// uuid4 returns a random RFC 4122 v4 UUID string.
func uuid4() string {
	b := make([]byte, 16)
	_, _ = rand.Read(b)
	b[6] = (b[6] & 0x0f) | 0x40
	b[8] = (b[8] & 0x3f) | 0x80
	h := hex.EncodeToString(b)
	return h[0:8] + "-" + h[8:12] + "-" + h[12:16] + "-" + h[16:20] + "-" + h[20:]
}
