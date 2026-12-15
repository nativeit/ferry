package config

import (
	"fmt"
	"net/url"
	"regexp"
	"strings"
)

// Remote source types.
const (
	RemoteLinkding   = "linkding"
	RemoteNextcloud  = "nextcloud"  // Nextcloud Bookmarks app (also what Floccus uses in its Nextcloud mode)
	RemoteKarakeep   = "karakeep"   // formerly Hoarder
	RemoteLinkwarden = "linkwarden" //
	RemoteXBEL       = "xbel"       // an XBEL file on WebDAV, as written by Floccus
)

// RemoteTypes lists the supported remote types.
var RemoteTypes = []string{RemoteLinkding, RemoteNextcloud, RemoteKarakeep, RemoteLinkwarden, RemoteXBEL}

// remoteAliases maps other common names to a type.
var remoteAliases = map[string]string{"hoarder": RemoteKarakeep, "floccus": RemoteXBEL, "webdav": RemoteXBEL}

// Remote directions.
const (
	DirPull = "pull" // bring the service's bookmarks into every browser
	DirPush = "push" // add the primary browser's bookmarks to the service
	DirBoth = "both"
)

// Remote is an online bookmark service (a "remote source").
//
// Credentials are never stored here: Ferry reads them from the environment
// (FERRY_REMOTE_<ID>_TOKEN, e.g. from .env) or the system keyring. See
// `ferry remote login`.
type Remote struct {
	ID      string `toml:"id"`
	Type    string `toml:"type"`
	URL     string `toml:"url"`
	Enabled bool   `toml:"enabled"`
	// Username is needed for services that use HTTP basic auth with an app
	// password (Nextcloud, WebDAV).
	Username string `toml:"username,omitempty"`
	// Direction is pull, push or both. Pushes only ever add bookmarks.
	Direction string `toml:"direction"`
	// Folder is the browser folder that pulled bookmarks go into. "{remote}"
	// is replaced with the remote id. Default "From {remote}".
	Folder string `toml:"folder,omitempty"`
	// Target is where pushed bookmarks go on the service: a folder
	// (Nextcloud), a collection (Linkwarden). Default "Ferry".
	Target string `toml:"target,omitempty"`
	// Tags are added to pushed bookmarks on tag-based services (linkding,
	// Karakeep, Linkwarden). Folder names are added as tags as well.
	Tags []string `toml:"tags,omitempty"`
}

var remoteIDRe = regexp.MustCompile(`^[a-z0-9][a-z0-9_-]{0,39}$`)

// NormalizeRemoteType resolves aliases; it returns "" for unknown types.
func NormalizeRemoteType(t string) string {
	t = strings.ToLower(strings.TrimSpace(t))
	if a, ok := remoteAliases[t]; ok {
		return a
	}
	for _, k := range RemoteTypes {
		if k == t {
			return t
		}
	}
	return ""
}

func (r *Remote) normalize() error {
	r.ID = strings.TrimSpace(r.ID)
	if !remoteIDRe.MatchString(r.ID) {
		return fmt.Errorf("remote id %q: use 1-40 lowercase letters, digits, '-' or '_'", r.ID)
	}
	t := NormalizeRemoteType(r.Type)
	if t == "" {
		return fmt.Errorf("remote %q: unknown type %q (use one of %s)", r.ID, r.Type, strings.Join(RemoteTypes, ", "))
	}
	r.Type = t
	r.URL = strings.TrimSpace(r.URL)
	u, err := url.Parse(r.URL)
	if err != nil || (u.Scheme != "https" && u.Scheme != "http") || u.Host == "" {
		return fmt.Errorf("remote %q: url %q must be an http(s) URL", r.ID, r.URL)
	}
	if u.User != nil {
		return fmt.Errorf("remote %q: do not put credentials in the url; use `ferry remote login %s`", r.ID, r.ID)
	}
	r.Direction = strings.ToLower(strings.TrimSpace(r.Direction))
	switch r.Direction {
	case "":
		r.Direction = DirPull
	case DirPull, DirPush, DirBoth:
	default:
		return fmt.Errorf("remote %q: direction must be pull, push or both, got %q", r.ID, r.Direction)
	}
	if (r.Type == RemoteNextcloud) && r.Username == "" {
		return fmt.Errorf("remote %q: %s needs a username", r.ID, r.Type)
	}
	return nil
}

// Pulls reports whether the remote's bookmarks are brought into browsers.
func (r Remote) Pulls() bool {
	return r.Direction == DirPull || r.Direction == DirBoth || r.Direction == ""
}

// Pushes reports whether the primary's bookmarks are added to the remote.
func (r Remote) Pushes() bool { return r.Direction == DirPush || r.Direction == DirBoth }

// FolderName is the browser folder that receives pulled bookmarks.
func (r Remote) FolderName() string {
	f := r.Folder
	if f == "" {
		f = "From {remote}"
	}
	return strings.ReplaceAll(f, "{remote}", r.ID)
}

// TargetName is where pushed bookmarks go on the service.
func (r Remote) TargetName() string {
	if r.Target == "" {
		return "Ferry"
	}
	return r.Target
}

// Remote returns the configured remote with id, or nil.
func (c *Config) Remote(id string) *Remote {
	for i := range c.Remotes {
		if c.Remotes[i].ID == id {
			return &c.Remotes[i]
		}
	}
	return nil
}

// RemoveRemote deletes a remote by id. It reports whether one was removed.
func (c *Config) RemoveRemote(id string) bool {
	for i := range c.Remotes {
		if c.Remotes[i].ID == id {
			c.Remotes = append(c.Remotes[:i], c.Remotes[i+1:]...)
			return true
		}
	}
	return false
}

// EnabledRemotes returns the enabled remotes in config order.
func (c *Config) EnabledRemotes() []Remote {
	var out []Remote
	for _, r := range c.Remotes {
		if r.Enabled {
			out = append(out, r)
		}
	}
	return out
}
