package remote

import (
	"bytes"
	"context"
	"encoding/xml"
	"errors"
	"fmt"
	"html"
	"io"
	"regexp"
	"strconv"
	"strings"

	"code.dev.nativeit.net/nativeit/ferry/internal/bookmarks"
	"code.dev.nativeit.net/nativeit/ferry/internal/config"
)

// xbelDAV is an XBEL bookmark file on a WebDAV server, as written by
// Floccus' "WebDAV / XBEL" sync. The URL points at the file itself.
//
// Floccus' passphrase-encrypted files are not supported. While Floccus
// syncs it holds "<file>.lock"; Ferry does not write while that exists.
type xbelDAV struct {
	c   *client
	url string
	rc  config.Remote
}

// ErrEncrypted means the file is not plain XBEL (likely Floccus encryption).
var ErrEncrypted = errors.New("the file is not plain XBEL; Floccus passphrase encryption is not supported")

// ErrLocked means Floccus holds the lock file.
var ErrLocked = errors.New("the file is locked by a running Floccus sync; Ferry will try again next time")

// xNode keeps XBEL ids so pushes do not renumber Floccus' items.
type xNode struct {
	ID       string
	Title    string
	URL      string
	Folder   bool
	Children []*xNode
	Highest  int // root only: Floccus' highestId marker
}

func (x *xbelDAV) get(ctx context.Context) (root *xNode, etag string, found bool, err error) {
	resp, data, err := x.c.do(ctx, "GET", x.url, nil, nil)
	var he *HTTPError
	if errors.As(err, &he) && he.Status == 404 {
		return &xNode{Folder: true}, "", false, nil
	}
	if err != nil {
		return nil, "", false, err
	}
	root, err = parseXBEL(data)
	if err != nil {
		return nil, "", true, err
	}
	return root, resp.Header.Get("ETag"), true, nil
}

func (x *xbelDAV) Ping(ctx context.Context) error {
	_, _, _, err := x.get(ctx)
	return err
}

func (x *xbelDAV) Pull(ctx context.Context) (*bookmarks.Node, error) {
	root, _, _, err := x.get(ctx)
	if err != nil {
		return nil, err
	}
	n := root.toNode()
	n.Title = x.rc.ID
	return n, nil
}

func (n *xNode) toNode() *bookmarks.Node {
	out := &bookmarks.Node{Title: n.Title, URL: n.URL}
	if !n.Folder {
		out.Title = titleOr(n.Title, n.URL)
		return out
	}
	out.URL = ""
	for _, c := range n.Children {
		out.Children = append(out.Children, c.toNode())
	}
	return out
}

// Push adds missing bookmarks at their folder paths (top-level folders are
// the browser roots, as Floccus lays them out) and writes the file back,
// with If-Match so a concurrent change makes it fail instead of losing data.
func (x *xbelDAV) Push(ctx context.Context, items []Item) (int, error) {
	if _, _, err := x.c.do(ctx, "HEAD", x.url+".lock", nil, nil); err == nil {
		return 0, ErrLocked
	}
	root, etag, found, err := x.get(ctx)
	if err != nil {
		return 0, err
	}
	have := map[string]bool{}
	next := root.Highest
	var walk func(n *xNode)
	walk = func(n *xNode) {
		if id, err := strconv.Atoi(n.ID); err == nil && id > next {
			next = id
		}
		if !n.Folder {
			have[NormURL(n.URL)] = true
		}
		for _, c := range n.Children {
			walk(c)
		}
	}
	walk(root)
	newID := func() string { next++; return strconv.Itoa(next) }
	folder := func(parent *xNode, title string) *xNode {
		for _, c := range parent.Children {
			if c.Folder && c.Title == title {
				return c
			}
		}
		f := &xNode{ID: newID(), Title: title, Folder: true}
		parent.Children = append(parent.Children, f)
		return f
	}
	added := 0
	for _, it := range items {
		if have[NormURL(it.URL)] {
			continue
		}
		f := root
		for _, p := range it.Path {
			f = folder(f, p)
		}
		f.Children = append(f.Children, &xNode{ID: newID(), Title: it.Title, URL: it.URL})
		have[NormURL(it.URL)] = true
		added++
	}
	if added == 0 {
		return 0, nil
	}
	hdr := map[string]string{"Content-Type": "application/xml; charset=utf-8"}
	if etag != "" {
		hdr["If-Match"] = etag
	} else if !found {
		hdr["If-None-Match"] = "*"
	}
	if _, _, err := x.c.do(ctx, "PUT", x.url, bytes.NewReader(writeXBEL(root, next)), hdr); err != nil {
		return 0, err
	}
	return added, nil
}

var highestIDRe = regexp.MustCompile(`highestId :(\d+):`)

// parseXBEL reads an XBEL document into a tree whose root holds the
// top-level items.
func parseXBEL(data []byte) (*xNode, error) {
	trim := bytes.TrimSpace(data)
	if len(trim) == 0 {
		return &xNode{Folder: true}, nil
	}
	if trim[0] != '<' {
		return nil, ErrEncrypted
	}
	dec := xml.NewDecoder(bytes.NewReader(data))
	dec.Strict = false
	dec.Entity = xml.HTMLEntity
	root := &xNode{Folder: true}
	stack := []*xNode{}
	var cur *xNode // element whose <title> we are reading
	inTitle, sawXBEL := false, false
	var title strings.Builder
	for {
		tok, err := dec.Token()
		if err == io.EOF {
			break
		}
		if err != nil {
			return nil, fmt.Errorf("xbel: %w", err)
		}
		switch t := tok.(type) {
		case xml.StartElement:
			switch t.Name.Local {
			case "xbel":
				sawXBEL = true
				stack = append(stack, root)
			case "folder", "bookmark":
				if len(stack) == 0 {
					return nil, errors.New("xbel: item outside <xbel>")
				}
				n := &xNode{Folder: t.Name.Local == "folder"}
				for _, a := range t.Attr {
					switch a.Name.Local {
					case "id":
						n.ID = a.Value
					case "href":
						n.URL = a.Value
					}
				}
				parent := stack[len(stack)-1]
				parent.Children = append(parent.Children, n)
				stack = append(stack, n)
				cur = n
			case "title":
				inTitle = true
				title.Reset()
			}
		case xml.Comment:
			if m := highestIDRe.FindSubmatch(t); m != nil {
				root.Highest, _ = strconv.Atoi(string(m[1]))
			}
		case xml.CharData:
			if inTitle {
				title.Write(t)
			}
		case xml.EndElement:
			switch t.Name.Local {
			case "title":
				inTitle = false
				if cur != nil && len(stack) > 0 && stack[len(stack)-1] == cur {
					cur.Title = strings.TrimSpace(title.String())
				}
			case "folder", "bookmark", "xbel":
				if len(stack) > 0 {
					stack = stack[:len(stack)-1]
				}
				if len(stack) > 0 {
					cur = stack[len(stack)-1]
				}
			}
		}
	}
	if !sawXBEL {
		return nil, ErrEncrypted
	}
	return root, nil
}

// writeXBEL renders the tree in the layout Floccus writes, including its
// highestId marker comment.
func writeXBEL(root *xNode, highest int) []byte {
	var b bytes.Buffer
	b.WriteString(`<?xml version="1.0" encoding="UTF-8"?>` + "\n")
	b.WriteString(`<!DOCTYPE xbel PUBLIC "+//IDN python.org//DTD XML Bookmark Exchange Language 1.0//EN//XML" "http://pyxml.sourceforge.net/topics/dtds/xbel.dtd">` + "\n")
	b.WriteString(`<xbel version="1.0">` + "\n")
	fmt.Fprintf(&b, "<!--- highestId :%d: for Floccus bookmark sync browser extension -->\n", highest)
	var walk func(n *xNode, depth int)
	walk = func(n *xNode, depth int) {
		ind := strings.Repeat("  ", depth)
		for _, c := range n.Children {
			if c.Folder {
				fmt.Fprintf(&b, "%s<folder id=\"%s\">\n%s  <title>%s</title>\n", ind, html.EscapeString(c.ID), ind, html.EscapeString(c.Title))
				walk(c, depth+1)
				fmt.Fprintf(&b, "%s</folder>\n", ind)
			} else {
				fmt.Fprintf(&b, "%s<bookmark href=\"%s\" id=\"%s\">\n%s  <title>%s</title>\n%s</bookmark>\n",
					ind, html.EscapeString(c.URL), html.EscapeString(c.ID), ind, html.EscapeString(c.Title), ind)
			}
		}
	}
	walk(root, 1)
	b.WriteString("</xbel>\n")
	return b.Bytes()
}
