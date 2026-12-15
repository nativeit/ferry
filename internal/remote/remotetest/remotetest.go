// Package remotetest provides in-memory fakes of the bookmark services that
// package remote talks to, for tests. They implement only the endpoints and
// fields Ferry uses, following each service's public API documentation.
package remotetest

import (
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"net/http/httptest"
	"strconv"
	"strings"
	"sync"
	"time"
)

// Bookmark is a stored bookmark in a fake service.
type Bookmark struct {
	ID     int
	URL    string
	Title  string
	Tags   []string
	Folder int // nextcloud folder / linkwarden collection / karakeep list (0 = none)
}

// Folder is a folder, collection or list.
type Folder struct {
	ID     int
	Title  string
	Parent int // -1/0 = root
}

// Server is a fake service.
type Server struct {
	*httptest.Server
	mu        sync.Mutex
	Bookmarks []*Bookmark
	Folders   []*Folder
	Requests  []string // "METHOD path" log
	nextID    int
	// XBEL file content (xbel fake only) and lock flag.
	File   []byte
	Locked bool
	etag   int
}

func (s *Server) id() int { s.nextID++; return s.nextID }

// AddBookmark seeds a bookmark.
func (s *Server) AddBookmark(url, title string, folder int, tags ...string) *Bookmark {
	s.mu.Lock()
	defer s.mu.Unlock()
	b := &Bookmark{ID: s.id(), URL: url, Title: title, Folder: folder, Tags: tags}
	s.Bookmarks = append(s.Bookmarks, b)
	return b
}

// AddFolder seeds a folder.
func (s *Server) AddFolder(title string, parent int) *Folder {
	s.mu.Lock()
	defer s.mu.Unlock()
	f := &Folder{ID: s.id(), Title: title, Parent: parent}
	s.Folders = append(s.Folders, f)
	return f
}

// Find returns the bookmark with url, or nil.
func (s *Server) Find(url string) *Bookmark {
	s.mu.Lock()
	defer s.mu.Unlock()
	for _, b := range s.Bookmarks {
		if b.URL == url {
			return b
		}
	}
	return nil
}

// FolderByID returns a folder.
func (s *Server) FolderByID(id int) *Folder {
	s.mu.Lock()
	defer s.mu.Unlock()
	for _, f := range s.Folders {
		if f.ID == id {
			return f
		}
	}
	return nil
}

func (s *Server) wrap(auth func(*http.Request) bool, h http.HandlerFunc) {
	s.Server = httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		s.mu.Lock()
		s.Requests = append(s.Requests, r.Method+" "+r.URL.Path)
		s.mu.Unlock()
		if !auth(r) {
			http.Error(w, `{"detail":"Invalid token."}`, http.StatusUnauthorized)
			return
		}
		s.mu.Lock()
		defer s.mu.Unlock()
		h(w, r)
	}))
}

func writeJSON(w http.ResponseWriter, code int, v any) {
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(code)
	_ = json.NewEncoder(w).Encode(v)
}

func decode(r *http.Request, v any) error {
	b, err := io.ReadAll(r.Body)
	if err != nil {
		return err
	}
	return json.Unmarshal(b, v)
}

func bearer(token string) func(*http.Request) bool {
	return func(r *http.Request) bool { return r.Header.Get("Authorization") == "Bearer "+token }
}

// ---------- linkding ----------

// Linkding fakes linkding's /api/bookmarks/.
func Linkding(token string) *Server {
	s := &Server{}
	s.wrap(func(r *http.Request) bool { return r.Header.Get("Authorization") == "Token "+token }, func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path != "/api/bookmarks/" {
			http.NotFound(w, r)
			return
		}
		switch r.Method {
		case "GET":
			limit, _ := strconv.Atoi(r.URL.Query().Get("limit"))
			if limit <= 0 {
				limit = 100
			}
			off, _ := strconv.Atoi(r.URL.Query().Get("offset"))
			var res []map[string]any
			for i := off; i < len(s.Bookmarks) && i < off+limit; i++ {
				b := s.Bookmarks[i]
				tags := b.Tags
				if tags == nil {
					tags = []string{}
				}
				res = append(res, map[string]any{"id": b.ID, "url": b.URL, "title": b.Title, "tag_names": tags, "date_added": time.Unix(1700000000, 0).UTC()})
			}
			var next any
			if off+limit < len(s.Bookmarks) {
				next = fmt.Sprintf("%s/api/bookmarks/?limit=%d&offset=%d", s.URL, limit, off+limit)
			}
			writeJSON(w, 200, map[string]any{"count": len(s.Bookmarks), "next": next, "previous": nil, "results": res})
		case "POST":
			var in struct {
				URL      string   `json:"url"`
				Title    string   `json:"title"`
				TagNames []string `json:"tag_names"`
			}
			if err := decode(r, &in); err != nil || in.URL == "" {
				writeJSON(w, 400, map[string]any{"url": []string{"This field is required."}})
				return
			}
			for _, t := range in.TagNames {
				if strings.ContainsAny(t, " \t") {
					writeJSON(w, 400, map[string]any{"tag_names": []string{"no spaces"}})
					return
				}
			}
			b := &Bookmark{ID: s.id(), URL: in.URL, Title: in.Title, Tags: in.TagNames}
			s.Bookmarks = append(s.Bookmarks, b)
			writeJSON(w, 201, map[string]any{"id": b.ID, "url": b.URL})
		}
	})
	return s
}

// ---------- Nextcloud Bookmarks ----------

// Nextcloud fakes the Bookmarks app API under
// /index.php/apps/bookmarks/public/rest/v2. Folder parent -1 is the root.
func Nextcloud(user, pass string) *Server {
	s := &Server{}
	const pre = "/index.php/apps/bookmarks/public/rest/v2"
	s.wrap(func(r *http.Request) bool {
		u, p, ok := r.BasicAuth()
		return ok && u == user && p == pass
	}, func(w http.ResponseWriter, r *http.Request) {
		path := strings.TrimPrefix(r.URL.Path, pre)
		var children func(parent int) []map[string]any
		children = func(parent int) []map[string]any {
			out := []map[string]any{}
			for _, f := range s.Folders {
				if f.Parent == parent {
					out = append(out, map[string]any{"type": "folder", "id": f.ID, "title": f.Title, "userId": user, "children": children(f.ID)})
				}
			}
			for _, b := range s.Bookmarks {
				if b.Folder == parent {
					out = append(out, map[string]any{"type": "bookmark", "id": b.ID, "url": b.URL, "title": b.Title, "added": 1700000000})
				}
			}
			return out
		}
		switch {
		case r.Method == "GET" && path == "/folder":
			writeJSON(w, 200, map[string]any{"status": "success", "data": []any{}})
		case r.Method == "GET" && path == "/folder/-1/children":
			writeJSON(w, 200, map[string]any{"status": "success", "data": children(-1)})
		case r.Method == "POST" && path == "/folder":
			var in struct {
				Title  string `json:"title"`
				Parent int    `json:"parent_folder"`
			}
			_ = decode(r, &in)
			f := &Folder{ID: s.id(), Title: in.Title, Parent: in.Parent}
			s.Folders = append(s.Folders, f)
			writeJSON(w, 200, map[string]any{"status": "success", "item": map[string]any{"id": f.ID, "title": f.Title, "parent_folder": f.Parent}})
		case r.Method == "POST" && path == "/bookmark":
			var in struct {
				URL     string `json:"url"`
				Title   string `json:"title"`
				Folders []int  `json:"folders"`
			}
			_ = decode(r, &in)
			b := &Bookmark{ID: s.id(), URL: in.URL, Title: in.Title, Folder: -1}
			if len(in.Folders) > 0 {
				b.Folder = in.Folders[0]
			}
			s.Bookmarks = append(s.Bookmarks, b)
			writeJSON(w, 200, map[string]any{"status": "success", "item": map[string]any{"id": b.ID}})
		default:
			http.NotFound(w, r)
		}
	})
	return s
}

// ---------- Karakeep ----------

// Karakeep fakes /api/v1/bookmarks and /api/v1/lists. Pages hold 2 items to
// exercise cursors.
func Karakeep(token string) *Server {
	s := &Server{}
	s.wrap(bearer(token), func(w http.ResponseWriter, r *http.Request) {
		path := strings.TrimPrefix(r.URL.Path, "/api/v1")
		page := func(bs []*Bookmark) {
			start, _ := strconv.Atoi(r.URL.Query().Get("cursor"))
			end := start + 2
			if end > len(bs) {
				end = len(bs)
			}
			var out []map[string]any
			for _, b := range bs[start:end] {
				out = append(out, map[string]any{"id": "bk" + strconv.Itoa(b.ID), "title": nil, "createdAt": "2024-01-02T03:04:05Z",
					"content": map[string]any{"type": "link", "url": b.URL, "title": b.Title}})
			}
			var next any
			if end < len(bs) {
				next = strconv.Itoa(end)
			}
			writeJSON(w, 200, map[string]any{"bookmarks": out, "nextCursor": next})
		}
		switch {
		case r.Method == "GET" && path == "/bookmarks":
			page(s.Bookmarks)
		case r.Method == "GET" && path == "/lists":
			var ls []map[string]any
			for _, f := range s.Folders {
				var parent any
				if f.Parent > 0 {
					parent = "l" + strconv.Itoa(f.Parent)
				}
				ls = append(ls, map[string]any{"id": "l" + strconv.Itoa(f.ID), "name": f.Title, "parentId": parent, "type": "manual", "icon": "x"})
			}
			writeJSON(w, 200, map[string]any{"lists": ls})
		case r.Method == "GET" && strings.HasPrefix(path, "/lists/") && strings.HasSuffix(path, "/bookmarks"):
			id, _ := strconv.Atoi(strings.TrimPrefix(strings.TrimSuffix(strings.TrimPrefix(path, "/lists/"), "/bookmarks"), "l"))
			var bs []*Bookmark
			for _, b := range s.Bookmarks {
				if b.Folder == id {
					bs = append(bs, b)
				}
			}
			page(bs)
		case r.Method == "POST" && path == "/bookmarks":
			var in struct {
				Type, URL, Title string
			}
			_ = decode(r, &in)
			for _, b := range s.Bookmarks {
				if b.URL == in.URL {
					writeJSON(w, 200, map[string]any{"id": "bk" + strconv.Itoa(b.ID)})
					return
				}
			}
			b := &Bookmark{ID: s.id(), URL: in.URL, Title: in.Title}
			s.Bookmarks = append(s.Bookmarks, b)
			writeJSON(w, 201, map[string]any{"id": "bk" + strconv.Itoa(b.ID)})
		case r.Method == "POST" && strings.HasPrefix(path, "/bookmarks/") && strings.HasSuffix(path, "/tags"):
			id, _ := strconv.Atoi(strings.TrimPrefix(strings.TrimSuffix(strings.TrimPrefix(path, "/bookmarks/"), "/tags"), "bk"))
			var in struct {
				Tags []struct {
					TagName string `json:"tagName"`
				} `json:"tags"`
			}
			_ = decode(r, &in)
			for _, b := range s.Bookmarks {
				if b.ID == id {
					for _, t := range in.Tags {
						b.Tags = append(b.Tags, t.TagName)
					}
				}
			}
			writeJSON(w, 200, map[string]any{"attached": []string{}})
		default:
			http.NotFound(w, r)
		}
	})
	return s
}

// ---------- Linkwarden ----------

// Linkwarden fakes /api/v1/collections, /api/v1/search and POST
// /api/v1/links. Search pages hold 2 links; the cursor is the last link id.
func Linkwarden(token string) *Server {
	s := &Server{}
	s.wrap(bearer(token), func(w http.ResponseWriter, r *http.Request) {
		path := strings.TrimPrefix(r.URL.Path, "/api/v1")
		switch {
		case r.Method == "GET" && path == "/collections":
			var cs []map[string]any
			for _, f := range s.Folders {
				var parent any
				if f.Parent > 0 {
					parent = f.Parent
				}
				cs = append(cs, map[string]any{"id": f.ID, "name": f.Title, "parentId": parent})
			}
			writeJSON(w, 200, map[string]any{"response": cs})
		case r.Method == "GET" && path == "/search":
			after, _ := strconv.Atoi(r.URL.Query().Get("cursor"))
			var out []map[string]any
			last := 0
			for _, b := range s.Bookmarks {
				if after > 0 && b.ID <= after {
					continue
				}
				if len(out) == 2 {
					break
				}
				out = append(out, map[string]any{"id": b.ID, "name": b.Title, "url": b.URL, "collectionId": b.Folder, "createdAt": "2024-01-02T03:04:05Z"})
				last = b.ID
			}
			var next any
			if len(out) == 2 {
				next = last
			}
			writeJSON(w, 200, map[string]any{"data": map[string]any{"links": out, "nextCursor": next}, "success": true})
		case r.Method == "POST" && path == "/links":
			var in struct {
				URL        string `json:"url"`
				Name       string `json:"name"`
				Collection struct {
					ID   int    `json:"id"`
					Name string `json:"name"`
				} `json:"collection"`
				Tags []struct {
					Name string `json:"name"`
				} `json:"tags"`
			}
			_ = decode(r, &in)
			for _, b := range s.Bookmarks {
				if b.URL == in.URL {
					writeJSON(w, 409, map[string]any{"response": "Link already exists"})
					return
				}
			}
			col := in.Collection.ID
			if col == 0 {
				for _, f := range s.Folders {
					if f.Title == in.Collection.Name && f.Parent == 0 {
						col = f.ID
					}
				}
				if col == 0 {
					f := &Folder{ID: s.id(), Title: in.Collection.Name}
					s.Folders = append(s.Folders, f)
					col = f.ID
				}
			}
			b := &Bookmark{ID: s.id(), URL: in.URL, Title: in.Name, Folder: col}
			for _, t := range in.Tags {
				b.Tags = append(b.Tags, t.Name)
			}
			s.Bookmarks = append(s.Bookmarks, b)
			writeJSON(w, 200, map[string]any{"response": map[string]any{"id": b.ID, "collectionId": col}})
		default:
			http.NotFound(w, r)
		}
	})
	return s
}

// ---------- WebDAV XBEL ----------

// WebDAV fakes a WebDAV server holding one file at /bookmarks.xbel with
// basic auth, ETags and Floccus' lock file.
func WebDAV(user, pass string) *Server {
	s := &Server{}
	s.wrap(func(r *http.Request) bool {
		u, p, ok := r.BasicAuth()
		return ok && u == user && p == pass
	}, func(w http.ResponseWriter, r *http.Request) {
		tag := fmt.Sprintf(`"v%d"`, s.etag)
		switch {
		case r.URL.Path == "/bookmarks.xbel.lock":
			if s.Locked {
				w.WriteHeader(200)
			} else {
				http.NotFound(w, r)
			}
		case r.URL.Path != "/bookmarks.xbel":
			http.NotFound(w, r)
		case r.Method == "GET":
			if s.File == nil {
				http.NotFound(w, r)
				return
			}
			w.Header().Set("ETag", tag)
			w.Write(s.File)
		case r.Method == "PUT":
			if m := r.Header.Get("If-Match"); m != "" && m != tag {
				w.WriteHeader(http.StatusPreconditionFailed)
				return
			}
			if r.Header.Get("If-None-Match") == "*" && s.File != nil {
				w.WriteHeader(http.StatusPreconditionFailed)
				return
			}
			s.File, _ = io.ReadAll(r.Body)
			s.etag++
			w.WriteHeader(http.StatusCreated)
		default:
			w.WriteHeader(http.StatusMethodNotAllowed)
		}
	})
	return s
}
