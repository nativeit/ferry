package remote

import (
	"context"
	"fmt"
	"net/url"
	"time"

	"code.dev.nativeit.net/nativeit/ferry/internal/bookmarks"
	"code.dev.nativeit.net/nativeit/ferry/internal/config"
)

// karakeep: Karakeep (formerly Hoarder) REST API v1, bearer API key.
// Only "link" bookmarks are synced; notes and uploaded assets are skipped.
// Manual lists become folders.
type karakeep struct {
	c    *client
	base string // .../api/v1
	rc   config.Remote
}

type kkBookmark struct {
	ID        string    `json:"id"`
	Title     *string   `json:"title"`
	CreatedAt time.Time `json:"createdAt"`
	Content   struct {
		Type  string  `json:"type"`
		URL   string  `json:"url"`
		Title *string `json:"title"`
	} `json:"content"`
}

type kkPage struct {
	Bookmarks  []kkBookmark `json:"bookmarks"`
	NextCursor *string      `json:"nextCursor"`
}

type kkList struct {
	ID       string  `json:"id"`
	Name     string  `json:"name"`
	ParentID *string `json:"parentId"`
	Type     string  `json:"type"`
}

func (k *karakeep) Ping(ctx context.Context) error {
	_, err := k.c.json(ctx, "GET", k.base+"/bookmarks?limit=1&includeContent=false", nil, &kkPage{})
	return err
}

func (k *karakeep) pages(ctx context.Context, path string) ([]kkBookmark, error) {
	var all []kkBookmark
	cursor := ""
	for i := 0; i < 100_000; i++ {
		q := url.Values{"limit": {"100"}, "includeContent": {"false"}}
		if cursor != "" {
			q.Set("cursor", cursor)
		}
		var p kkPage
		if _, err := k.c.json(ctx, "GET", k.base+path+"?"+q.Encode(), nil, &p); err != nil {
			return nil, err
		}
		all = append(all, p.Bookmarks...)
		if p.NextCursor == nil || *p.NextCursor == "" || len(p.Bookmarks) == 0 {
			break
		}
		cursor = *p.NextCursor
	}
	return all, nil
}

func (b kkBookmark) node() *bookmarks.Node {
	title := ""
	if b.Title != nil {
		title = *b.Title
	}
	if title == "" && b.Content.Title != nil {
		title = *b.Content.Title
	}
	return &bookmarks.Node{Title: titleOr(title, b.Content.URL), URL: b.Content.URL, Added: b.CreatedAt}
}

func (k *karakeep) Pull(ctx context.Context) (*bookmarks.Node, error) {
	all, err := k.pages(ctx, "/bookmarks")
	if err != nil {
		return nil, err
	}
	var lr struct {
		Lists []kkList `json:"lists"`
	}
	if _, err := k.c.json(ctx, "GET", k.base+"/lists", nil, &lr); err != nil {
		return nil, err
	}
	root := &bookmarks.Node{Title: k.rc.ID}
	folders := map[string]*bookmarks.Node{}
	for _, l := range lr.Lists {
		if l.Type == "smart" {
			continue // saved searches; their bookmarks show up elsewhere
		}
		folders[l.ID] = &bookmarks.Node{Title: l.Name}
	}
	// Nest lists, then fill them.
	for _, l := range lr.Lists {
		f := folders[l.ID]
		if f == nil {
			continue
		}
		parent := root
		if l.ParentID != nil && folders[*l.ParentID] != nil {
			parent = folders[*l.ParentID]
		}
		parent.Children = append(parent.Children, f)
	}
	inList := map[string]bool{}
	for _, l := range lr.Lists {
		f := folders[l.ID]
		if f == nil {
			continue
		}
		bs, err := k.pages(ctx, "/lists/"+url.PathEscape(l.ID)+"/bookmarks")
		if err != nil {
			return nil, err
		}
		for _, b := range bs {
			if b.Content.Type == "link" && b.Content.URL != "" {
				f.Children = append(f.Children, b.node())
				inList[b.ID] = true
			}
		}
	}
	for _, b := range all {
		if b.Content.Type == "link" && b.Content.URL != "" && !inList[b.ID] {
			root.Children = append(root.Children, b.node())
		}
	}
	return root, nil
}

func (k *karakeep) Push(ctx context.Context, items []Item) (int, error) {
	all, err := k.pages(ctx, "/bookmarks")
	if err != nil {
		return 0, err
	}
	have := map[string]bool{}
	for _, b := range all {
		if b.Content.URL != "" {
			have[NormURL(b.Content.URL)] = true
		}
	}
	added := 0
	for _, it := range items {
		if have[NormURL(it.URL)] {
			continue
		}
		body := map[string]any{"type": "link", "url": it.URL}
		if it.Title != "" {
			body["title"] = it.Title
		}
		var created kkBookmark
		code, err := k.c.json(ctx, "POST", k.base+"/bookmarks", body, &created)
		if err != nil {
			return added, err
		}
		have[NormURL(it.URL)] = true
		if code == 200 { // already existed
			continue
		}
		added++
		if tags := tagsFor(k.rc, it, false); len(tags) > 0 && created.ID != "" {
			var ts []map[string]string
			for _, t := range tags {
				ts = append(ts, map[string]string{"tagName": t})
			}
			if _, err := k.c.json(ctx, "POST", fmt.Sprintf("%s/bookmarks/%s/tags", k.base, url.PathEscape(created.ID)), map[string]any{"tags": ts}, nil); err != nil {
				return added, err
			}
		}
	}
	return added, nil
}
