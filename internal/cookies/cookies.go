// Package cookies reads and writes browser cookies (opt-in feature).
//
// Only cookies for whitelisted domains (or, with auto mode, commonly used
// session cookie names) are ever touched.
package cookies

import (
	"bufio"
	"os"
	"regexp"
	"strings"
	"time"
)

// SameSite values (Chromium numbering).
const (
	SameSiteUnspecified = -1
	SameSiteNone        = 0
	SameSiteLax         = 1
	SameSiteStrict      = 2
)

// Cookie is a browser-neutral cookie.
type Cookie struct {
	Host       string    `json:"host"` // leading "." for domain cookies
	Name       string    `json:"name"`
	Value      string    `json:"-"`
	Path       string    `json:"path"`
	Expires    time.Time `json:"expires"` // zero = session cookie
	Secure     bool      `json:"secure"`
	HTTPOnly   bool      `json:"httpOnly"`
	SameSite   int       `json:"sameSite"`
	Created    time.Time `json:"created"`
	LastAccess time.Time `json:"lastAccess"`
}

// Key identifies a cookie across browsers.
func (c Cookie) Key() string { return c.Host + "\x00" + c.Name + "\x00" + c.Path }

// Filter selects which cookies take part in a sync.
type Filter struct {
	Domains    []string
	AutoCommon bool
}

// commonSession matches widely used session/auth cookie names.
var commonSession = regexp.MustCompile(`(?i)^(` + strings.Join([]string{
	`.*sess(ion)?(id)?`, `sid`, `ssid`, `hsid`, `apisid`, `sapisid`, `__secure-.*`, `__host-.*`,
	`.*auth.*`, `.*token.*`, `user_session`, `logged_in`, `remember_.*`, `connect\.sid`,
	`jsessionid`, `phpsessid`, `asp\.net_sessionid`, `laravel_session`, `_gh_sess`,
}, "|") + `)$`)

// Match reports whether c should be synced.
func (f Filter) Match(c Cookie) bool {
	host := strings.TrimPrefix(strings.ToLower(c.Host), ".")
	for _, d := range f.Domains {
		d = strings.TrimPrefix(strings.ToLower(strings.TrimSpace(d)), ".")
		if d != "" && (host == d || strings.HasSuffix(host, "."+d)) {
			return true
		}
	}
	return f.AutoCommon && commonSession.MatchString(c.Name)
}

// Empty reports whether the filter can never match.
func (f Filter) Empty() bool { return len(f.Domains) == 0 && !f.AutoCommon }

// LoadWhitelist reads a cookies-whitelist.conf: one domain per line, # comments.
func LoadWhitelist(path string) ([]string, error) {
	fh, err := os.Open(path)
	if err != nil {
		return nil, err
	}
	defer fh.Close()
	var out []string
	sc := bufio.NewScanner(fh)
	for sc.Scan() {
		line := strings.TrimSpace(sc.Text())
		if i := strings.IndexByte(line, '#'); i >= 0 {
			line = strings.TrimSpace(line[:i])
		}
		if line != "" {
			out = append(out, line)
		}
	}
	return out, sc.Err()
}

// MergeByPriority returns the union of cookie sets, where for conflicting
// keys the set listed first (highest priority) wins. Expired cookies are dropped.
func MergeByPriority(sets ...[]Cookie) []Cookie {
	now := time.Now()
	seen := map[string]bool{}
	var out []Cookie
	for _, s := range sets {
		for _, c := range s {
			if !c.Expires.IsZero() && c.Expires.Before(now) {
				continue
			}
			if seen[c.Key()] {
				continue
			}
			seen[c.Key()] = true
			out = append(out, c)
		}
	}
	return out
}
