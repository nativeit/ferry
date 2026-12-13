package remote

import (
	"context"
	"errors"
	"net/url"
	"strconv"
	"time"

	"code.dev.nativeit.net/nativeit/ferry/internal/bookmarks"
	"code.dev.nativeit.net/nativeit/ferry/internal/config"
)

// linkwarden: Linkwarden REST API v1, bearer access token. Collections
// (which nest) become folders.
type linkwarden struct {
	c    *client
	base string // .../api/v1
	rc   config.Remote
}

type lwCollection struct {
	ID       int    `json:"id"`
	Name     string `json:"name"`
	ParentID *int   `json:"parentId"`
}

type lwLink struct {
	ID           int       `json:"id"`
	Name         string    `json:"name"`
	URL          *string   `json:"url"`
	CollectionID int       `json:"collectionId"`
	CreatedAt    time.Time `json:"createdAt"`
}

func (l *linkwarden) collections(ctx context.Context) ([]lwCollection, error) {
	var r struct {
		Response []lwCollection `json:"response"`
	}
	_, err := l.c.json(ctx, "GET", l.base+"/collections", nil, &r)
	return r.Response, err
}

func (l *linkwarden) Ping(ctx context.Context) error {
	_, err := l.collections(ctx)
	return err
}

// links pages through /search (the replacement for the deprecated /links
// listing) with no query, which returns every accessible link.
func (l *linkwarden) links(ctx context.Context) ([]lwLink, error) {
	var all []lwLink
	cursor := ""
	for i := 0; i < 100_000; i++ {
		u := l.base + "/search"
		if cursor != "" {
			u += "?" + url.Values{"cursor": {cursor}}.Encode()
		}
		var r struct {
			Data struct {
				Links      []lwLink `json:"links"`
				NextCursor *int     `json:"nextCursor"`
			} `json:"data"`
		}
		if _, err := l.c.json(ctx, "GET", u, nil, &r); err != nil {
			return nil, err
		}
		all = append(all, r.Data.Links...)
		if r.Data.NextCursor == nil || len(r.Data.Links) == 0 {
			break
		}
		cursor = strconv.Itoa(*r.Data.NextCursor)
	}
	return all, nil
}

func (l *linkwarden) Pull(ctx context.Context) (*bookmarks.Node, error) {
	cols, err := l.collections(ctx)
	if err != nil {
		return nil, err
	}
	links, err := l.links(ctx)
	if err != nil {
		return nil, err
	}
	root := &bookmarks.Node{Title: l.rc.ID}
	folders := map[int]*bookmarks.Node{}
	for _, c := range cols {
		folders[c.ID] = &bookmarks.Node{Title: c.Name}
	}
	for _, c := range cols {
		parent := root
		if c.ParentID != nil && folders[*c.ParentID] != nil {
			parent = folders[*c.ParentID]
		}
		parent.Children = append(parent.Children, folders[c.ID])
	}
	for _, k := range links {
		if k.URL == nil || *k.URL == "" {
			continue // uploaded files have no URL
		}
		n := &bookmarks.Node{Title: titleOr(k.Name, *k.URL), URL: *k.URL, Added: k.CreatedAt}
		if f := folders[k.CollectionID]; f != nil {
			f.Children = append(f.Children, n)
		} else {
			root.Children = append(root.Children, n)
		}
	}
	pruneEmpty(root)
	return root, nil
}

// pruneEmpty drops empty folders.
func pruneEmpty(n *bookmarks.Node) {
	kept := n.Children[:0]
	for _, c := range n.Children {
		if c.IsFolder() {
			pruneEmpty(c)
			if len(c.Children) == 0 {
				continue
			}
		}
		kept = append(kept, c)
	}
	n.Children = kept
}

// Push adds missing links to the target collection ("Ferry" by default,
// created if needed); folder names become tags.
func (l *linkwarden) Push(ctx context.Context, items []Item) (int, error) {
	links, err := l.links(ctx)
	if err != nil {
		return 0, err
	}
	have := map[string]bool{}
	for _, k := range links {
		if k.URL != nil {
			have[NormURL(*k.URL)] = true
		}
	}
	cols, err := l.collections(ctx)
	if err != nil {
		return 0, err
	}
	col := map[string]any{"name": l.rc.TargetName()}
	for _, c := range cols {
		if c.Name == l.rc.TargetName() && c.ParentID == nil {
			col = map[string]any{"id": c.ID}
			break
		}
	}
	added := 0
	for _, it := range items {
		if have[NormURL(it.URL)] {
			continue
		}
		var tags []map[string]string
		for _, t := range tagsFor(l.rc, it, false) {
			tags = append(tags, map[string]string{"name": t})
		}
		body := map[string]any{"url": it.URL, "name": it.Title, "collection": col}
		if tags != nil {
			body["tags"] = tags
		}
		var r struct {
			Response struct {
				CollectionID int `json:"collectionId"`
			} `json:"response"`
		}
		_, err := l.c.json(ctx, "POST", l.base+"/links", body, &r)
		var he *HTTPError
		if errors.As(err, &he) && he.Status == 409 { // "Link already exists"
			have[NormURL(it.URL)] = true
			continue
		}
		if err != nil {
			return added, err
		}
		// Reuse the collection the server picked or created.
		if r.Response.CollectionID != 0 {
			col = map[string]any{"id": r.Response.CollectionID}
		}
		have[NormURL(it.URL)] = true
		added++
	}
	return added, nil
}
