package bookmarks

import (
	"encoding/json"
	"fmt"
	"html"
	"io"
	"strings"
)

// ExportHTML writes t in the Netscape bookmark file format, which every
// major browser can import.
func ExportHTML(w io.Writer, t *Tree) error {
	var b strings.Builder
	b.WriteString("<!DOCTYPE NETSCAPE-Bookmark-file-1>\n")
	b.WriteString(`<META HTTP-EQUIV="Content-Type" CONTENT="text/html; charset=UTF-8">` + "\n")
	b.WriteString("<TITLE>Bookmarks</TITLE>\n<H1>Bookmarks</H1>\n<DL><p>\n")
	var walk func(n *Node, depth int)
	walk = func(n *Node, depth int) {
		ind := strings.Repeat("    ", depth)
		for _, c := range n.Children {
			added := ""
			if !c.Added.IsZero() {
				added = fmt.Sprintf(` ADD_DATE="%d"`, c.Added.Unix())
			}
			if c.IsFolder() {
				fmt.Fprintf(&b, "%s<DT><H3%s>%s</H3>\n%s<DL><p>\n", ind, added, html.EscapeString(c.Title), ind)
				walk(c, depth+1)
				fmt.Fprintf(&b, "%s</DL><p>\n", ind)
			} else {
				fmt.Fprintf(&b, "%s<DT><A HREF=\"%s\"%s>%s</A>\n", ind, html.EscapeString(c.URL), added, html.EscapeString(c.Title))
			}
		}
	}
	for _, r := range t.Roots() {
		if r.Node == nil || len(r.Node.Children) == 0 {
			continue
		}
		attr := ""
		if r.Name == RootToolbar {
			attr = ` PERSONAL_TOOLBAR_FOLDER="true"`
		}
		fmt.Fprintf(&b, "    <DT><H3%s>%s</H3>\n    <DL><p>\n", attr, html.EscapeString(r.Node.Title))
		walk(r.Node, 2)
		b.WriteString("    </DL><p>\n")
	}
	b.WriteString("</DL><p>\n")
	_, err := io.WriteString(w, b.String())
	return err
}

// ExportJSON writes t as indented JSON in Ferry's common model.
func ExportJSON(w io.Writer, t *Tree) error {
	enc := json.NewEncoder(w)
	enc.SetIndent("", "  ")
	return enc.Encode(t)
}
