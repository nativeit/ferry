package bookmarks

import "strings"

// Merge performs a three-way merge for "full sync" mode.
//
// trees must be ordered by priority, highest first. base is the merged tree
// from the previous successful sync (nil on the first run). Items are
// identified by their folder path plus URL:
//
//   - present in base but missing from any tree: deleted there, so dropped
//   - missing from base but present in any tree: added there, so kept
//   - title conflicts (same path and URL) go to the highest priority browser
//
// Order follows the highest priority tree, with additions from lower
// priority trees appended to their folders.
func Merge(base *Tree, trees []*Tree) *Tree {
	baseKeys := map[string]bool{}
	if base != nil {
		collectKeys(base, baseKeys)
	}
	treeKeys := make([]map[string]bool, len(trees))
	for i, t := range trees {
		treeKeys[i] = map[string]bool{}
		collectKeys(t, treeKeys[i])
	}
	deleted := func(k string) bool {
		if !baseKeys[k] {
			return false
		}
		for _, tk := range treeKeys {
			if !tk[k] {
				return true
			}
		}
		return false
	}

	out := NewTree()
	outRoots := map[string]*Node{RootToolbar: out.Toolbar, RootMenu: out.Menu, RootOther: out.Other, RootMobile: out.Mobile}
	for _, t := range trees {
		for _, r := range t.Roots() {
			if r.Node == nil {
				continue
			}
			mergeInto(outRoots[r.Name], r.Node.Children, r.Name, deleted)
		}
	}
	for _, r := range out.Roots() {
		prune(r.Node, r.Name, deleted)
	}
	return out
}

func mergeInto(dst *Node, src []*Node, path string, deleted func(string) bool) {
	for _, n := range src {
		k := key(path, n)
		if n.IsFolder() {
			f := findFolder(dst, n.Title)
			if f == nil {
				f = &Node{Title: n.Title, Added: n.Added}
				dst.Children = append(dst.Children, f)
			}
			mergeInto(f, n.Children, k, deleted)
			continue
		}
		if deleted(k) || findURL(dst, n.URL) != nil {
			continue
		}
		dst.Children = append(dst.Children, &Node{Title: n.Title, URL: n.URL, Added: n.Added})
	}
}

// prune removes folders that were deleted somewhere and are now empty.
func prune(n *Node, path string, deleted func(string) bool) {
	kept := n.Children[:0]
	for _, c := range n.Children {
		if c.IsFolder() {
			k := key(path, c)
			prune(c, k, deleted)
			if deleted(k) && len(c.Children) == 0 {
				continue
			}
		}
		kept = append(kept, c)
	}
	n.Children = kept
}

func collectKeys(t *Tree, into map[string]bool) {
	var walk func(n *Node, path string)
	walk = func(n *Node, path string) {
		for _, c := range n.Children {
			k := key(path, c)
			into[k] = true
			if c.IsFolder() {
				walk(c, k)
			}
		}
	}
	for _, r := range t.Roots() {
		if r.Node != nil {
			walk(r.Node, r.Name)
		}
	}
}

func key(path string, n *Node) string {
	if n.IsFolder() {
		return path + "/" + strings.ReplaceAll(n.Title, "/", "\\/")
	}
	return path + "\x00" + n.URL
}

func findFolder(dst *Node, title string) *Node {
	for _, c := range dst.Children {
		if c.IsFolder() && c.Title == title {
			return c
		}
	}
	return nil
}

func findURL(dst *Node, u string) *Node {
	for _, c := range dst.Children {
		if !c.IsFolder() && c.URL == u {
			return c
		}
	}
	return nil
}
