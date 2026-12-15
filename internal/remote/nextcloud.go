package remote

import (
	"context"
	"encoding/json"
	"fmt"
	"time"

	"code.dev.nativeit.net/nativeit/ferry/internal/bookmarks"
	"code.dev.nativeit.net/nativeit/ferry/internal/config"
)

// nextcloud: Nextcloud Bookmarks REST API v2
// (https://nextcloud-bookmarks.readthedocs.io/). Basic auth with an app
// password. This is also the backend Floccus uses in its Nextcloud modes.
type nextcloud struct {
	c    *client
	base string // .../index.php/apps/bookmarks/public/rest/v2
	rc   config.Remote
}

type ncItem struct {
	Type     string    `json:"type"`
	ID       int       `json:"id"`
	Title    string    `json:"title"`
	URL      string    `json:"url"`
	Added    int64     `json:"added"`
	Children []*ncItem `json:"children"`
}

type ncResp struct {
	Status string          `json:"status"`
	Data   json.RawMessage `json:"data"`
	Item   *ncItem         `json:"item"`
	Msg    string          `json:"data_msg"`
}

func (n *nextcloud) call(ctx context.Context, method, path string, body any) (*ncResp, error) {
	var r ncResp
	if _, err := n.c.json(ctx, method, n.base+path, body, &r); err != nil {
		return nil, err
	}
	if r.Status != "success" {
		return nil, fmt.Errorf("nextcloud %s %s: status %q", method, path, r.Status)
	}
	return &r, nil
}

func (n *nextcloud) Ping(ctx context.Context) error {
	_, err := n.call(ctx, "GET", "/folder?layers=1", nil)
	return err
}

// tree returns the full content of the root folder (id -1).
func (n *nextcloud) tree(ctx context.Context) ([]*ncItem, error) {
	r, err := n.call(ctx, "GET", "/folder/-1/children?layers=-1", nil)
	if err != nil {
		return nil, err
	}
	var items []*ncItem
	if err := json.Unmarshal(r.Data, &items); err != nil {
		return nil, fmt.Errorf("nextcloud: unexpected folder content: %w", err)
	}
	return items, nil
}

func toNodes(items []*ncItem) []*bookmarks.Node {
	var out []*bookmarks.Node
	for _, it := range items {
		switch it.Type {
		case "folder":
			out = append(out, &bookmarks.Node{Title: it.Title, Children: toNodes(it.Children)})
		case "bookmark":
			var added time.Time
			if it.Added > 0 {
				added = time.Unix(it.Added, 0)
			}
			out = append(out, &bookmarks.Node{Title: titleOr(it.Title, it.URL), URL: it.URL, Added: added})
		}
	}
	return out
}

func (n *nextcloud) Pull(ctx context.Context) (*bookmarks.Node, error) {
	items, err := n.tree(ctx)
	if err != nil {
		return nil, err
	}
	return &bookmarks.Node{Title: n.rc.ID, Children: toNodes(items)}, nil
}

// Push adds missing bookmarks under the target folder ("Ferry" by default),
// mirroring the browser's folder structure. A URL that already exists
// anywhere in the account is left alone.
func (n *nextcloud) Push(ctx context.Context, items []Item) (int, error) {
	tree, err := n.tree(ctx)
	if err != nil {
		return 0, err
	}
	have := map[string]bool{}
	var walk func([]*ncItem)
	walk = func(is []*ncItem) {
		for _, it := range is {
			if it.Type == "bookmark" {
				have[NormURL(it.URL)] = true
			}
			walk(it.Children)
		}
	}
	walk(tree)

	root := &ncItem{Type: "folder", ID: -1, Children: tree}
	folder := func(parent *ncItem, title string) (*ncItem, error) {
		for _, c := range parent.Children {
			if c.Type == "folder" && c.Title == title {
				return c, nil
			}
		}
		r, err := n.call(ctx, "POST", "/folder", map[string]any{"title": title, "parent_folder": parent.ID})
		if err != nil {
			return nil, err
		}
		if r.Item == nil {
			return nil, fmt.Errorf("nextcloud: folder %q was not returned after creation", title)
		}
		f := &ncItem{Type: "folder", ID: r.Item.ID, Title: title}
		parent.Children = append(parent.Children, f)
		return f, nil
	}
	added := 0
	for _, it := range items {
		if have[NormURL(it.URL)] {
			continue
		}
		f, err := folder(root, n.rc.TargetName())
		if err != nil {
			return added, err
		}
		for _, p := range it.Path {
			if f, err = folder(f, p); err != nil {
				return added, err
			}
		}
		if _, err := n.call(ctx, "POST", "/bookmark", map[string]any{"url": it.URL, "title": it.Title, "folders": []int{f.ID}}); err != nil {
			return added, err
		}
		have[NormURL(it.URL)] = true
		added++
	}
	return added, nil
}
