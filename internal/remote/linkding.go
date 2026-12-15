package remote

import (
	"context"
	"fmt"
	"net/url"
	"time"

	"code.dev.nativeit.net/nativeit/ferry/internal/bookmarks"
	"code.dev.nativeit.net/nativeit/ferry/internal/config"
)

// linkding: https://linkding.link/api/ (token auth, flat bookmarks + tags).
type linkding struct {
	c    *client
	base string
	rc   config.Remote
}

type ldBookmark struct {
	ID        int       `json:"id,omitempty"`
	URL       string    `json:"url"`
	Title     string    `json:"title"`
	TagNames  []string  `json:"tag_names"`
	DateAdded time.Time `json:"date_added,omitempty"`
}

type ldPage struct {
	Count   int          `json:"count"`
	Next    *string      `json:"next"`
	Results []ldBookmark `json:"results"`
}

func (l *linkding) Ping(ctx context.Context) error {
	_, err := l.c.json(ctx, "GET", l.base+"/api/bookmarks/?limit=1", nil, &ldPage{})
	return err
}

func (l *linkding) list(ctx context.Context) ([]ldBookmark, error) {
	var all []ldBookmark
	for off := 0; ; {
		var p ldPage
		if _, err := l.c.json(ctx, "GET", fmt.Sprintf("%s/api/bookmarks/?limit=100&offset=%d", l.base, off), nil, &p); err != nil {
			return nil, err
		}
		all = append(all, p.Results...)
		off += len(p.Results)
		if p.Next == nil || len(p.Results) == 0 || off > 1_000_000 {
			return all, nil
		}
	}
}

func (l *linkding) Pull(ctx context.Context) (*bookmarks.Node, error) {
	bs, err := l.list(ctx)
	if err != nil {
		return nil, err
	}
	root := &bookmarks.Node{Title: l.rc.ID}
	for _, b := range bs {
		root.Children = append(root.Children, &bookmarks.Node{Title: titleOr(b.Title, b.URL), URL: b.URL, Added: b.DateAdded})
	}
	return root, nil
}

func (l *linkding) Push(ctx context.Context, items []Item) (int, error) {
	bs, err := l.list(ctx)
	if err != nil {
		return 0, err
	}
	have := map[string]bool{}
	for _, b := range bs {
		have[NormURL(b.URL)] = true
	}
	added := 0
	for _, it := range items {
		if have[NormURL(it.URL)] {
			continue
		}
		body := ldBookmark{URL: it.URL, Title: it.Title, TagNames: tagsFor(l.rc, it, true)}
		if body.TagNames == nil {
			body.TagNames = []string{}
		}
		u := l.base + "/api/bookmarks/"
		if it.Title != "" {
			u += "?" + url.Values{"disable_scraping": {"true"}}.Encode()
		}
		if _, err := l.c.json(ctx, "POST", u, body, nil); err != nil {
			return added, err
		}
		have[NormURL(it.URL)] = true
		added++
	}
	return added, nil
}
