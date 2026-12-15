// Package config loads, validates and saves Ferry's configuration.
//
// Precedence, highest first: CLI flags > environment variables (including
// values sourced from .env) > the .conf file > built-in defaults.
package config

import (
	"bytes"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"sort"
	"strconv"
	"strings"

	"github.com/BurntSushi/toml"
)

// DefaultConfName is the config file looked up in the working directory.
const DefaultConfName = ".conf"

// Bookmark sync modes.
const (
	ModeImport = "import" // copy the primary's bookmarks into an "Imported X" folder
	ModeFull   = "full"   // make every browser show the same tree
)

// Config is the on-disk configuration (TOML).
type Config struct {
	General    General         `toml:"general"`
	Schedule   Schedule        `toml:"schedule"`
	Bookmarks  Bookmarks       `toml:"bookmarks"`
	Cookies    Cookies         `toml:"cookies"`
	Prefs      Prefs           `toml:"prefs"`
	Extensions Extensions      `toml:"extensions"`
	Browsers   []BrowserConfig `toml:"browser"`
	Remotes    []Remote        `toml:"remote"`

	// path is where the config was loaded from (not serialized).
	path string
}

// General settings.
type General struct {
	// Primary is a browser id (e.g. "firefox", "chrome"). Empty means: use the
	// highest priority browser, or the system default browser when all
	// priorities are 0.
	Primary  string `toml:"primary"`
	LogLevel string `toml:"log_level"`
	// StateDir overrides where state/logs live (default $XDG_STATE_HOME/ferry).
	StateDir string `toml:"state_dir"`
}

// Schedule settings for the background service.
type Schedule struct {
	// MaintenanceWindow is either a daily time "HH:MM[:SS]" or a systemd
	// OnCalendar expression (e.g. "Mon..Fri *-*-* 02:30:00", "weekly").
	MaintenanceWindow string `toml:"maintenance_window"`
	// CheckInterval is how often the change check runs while logged in.
	CheckInterval string `toml:"check_interval"`
}

// Bookmarks settings.
type Bookmarks struct {
	Enabled bool   `toml:"enabled"`
	Mode    string `toml:"mode"`
	// ImportFolder is the folder name used in import mode. "{browser}" is
	// replaced with the source browser's display name.
	ImportFolder string `toml:"import_folder"`
}

// Cookies settings. Cookie sync is opt-in.
type Cookies struct {
	Enabled bool `toml:"enabled"`
	// Domains to sync (suffix match: "github.com" matches "api.github.com").
	Domains []string `toml:"domains"`
	// WhitelistFile points to a cookies-whitelist.conf (one domain per line).
	WhitelistFile string `toml:"whitelist_file"`
	// AutoCommon lets Ferry pick commonly used session cookies by name.
	AutoCommon bool `toml:"auto_common"`
}

// Prefs settings. Translation runs by default but never applies changes
// without approval.
type Prefs struct {
	Enabled bool `toml:"enabled"`
	// MappingFile points to a browser-prefs.conf with extra mappings.
	MappingFile string `toml:"mapping_file"`
}

// Extensions settings (disabled by default).
type Extensions struct {
	Enabled bool `toml:"enabled"`
}

// BrowserConfig is one configured browser.
type BrowserConfig struct {
	ID       string `toml:"id"`
	Profile  string `toml:"profile,omitempty"`
	Priority int    `toml:"priority"`
	Enabled  bool   `toml:"enabled"`
}

// Default returns the built-in defaults.
func Default() *Config {
	return &Config{
		General:    General{LogLevel: "info"},
		Schedule:   Schedule{MaintenanceWindow: "00:00:00", CheckInterval: "1h"},
		Bookmarks:  Bookmarks{Enabled: true, Mode: ModeImport, ImportFolder: "Imported {browser}"},
		Cookies:    Cookies{Enabled: false},
		Prefs:      Prefs{Enabled: true},
		Extensions: Extensions{Enabled: false},
	}
}

// ErrNotFound is returned by Load when the config file does not exist.
var ErrNotFound = errors.New("config file not found")

// Load reads the config at path on top of the defaults.
func Load(path string) (*Config, error) {
	abs, err := filepath.Abs(path)
	if err != nil {
		return nil, err
	}
	data, err := os.ReadFile(abs)
	if err != nil {
		if os.IsNotExist(err) {
			return nil, fmt.Errorf("%w: %s", ErrNotFound, abs)
		}
		return nil, err
	}
	c := Default()
	md, err := toml.Decode(string(data), c)
	if err != nil {
		return nil, fmt.Errorf("parse %s: %w", abs, err)
	}
	if und := md.Undecoded(); len(und) > 0 {
		keys := make([]string, len(und))
		for i, k := range und {
			keys[i] = k.String()
		}
		return nil, fmt.Errorf("parse %s: unknown keys: %s", abs, strings.Join(keys, ", "))
	}
	c.path = abs
	return c, nil
}

// Path returns where the config was loaded from or will be saved to.
func (c *Config) Path() string { return c.path }

// SetPath sets the save location.
func (c *Config) SetPath(p string) error {
	abs, err := filepath.Abs(p)
	if err != nil {
		return err
	}
	c.path = abs
	return nil
}

// Marshal renders the config as TOML with a short header.
func (c *Config) Marshal() ([]byte, error) {
	var buf bytes.Buffer
	buf.WriteString("# Ferry configuration. Edit by hand, with `ferry config set`, or in the dashboard.\n")
	buf.WriteString("# Precedence: CLI flags > environment / .env > this file > defaults.\n\n")
	if err := toml.NewEncoder(&buf).Encode(c); err != nil {
		return nil, err
	}
	return buf.Bytes(), nil
}

// Save writes the config atomically to its path with mode 0600.
func (c *Config) Save() error {
	if c.path == "" {
		return errors.New("config has no path")
	}
	data, err := c.Marshal()
	if err != nil {
		return err
	}
	return WriteFileAtomic(c.path, data, 0o600)
}

// WriteFileAtomic writes data to a temp file and renames it over path.
func WriteFileAtomic(path string, data []byte, perm os.FileMode) error {
	dir := filepath.Dir(path)
	if err := os.MkdirAll(dir, 0o755); err != nil {
		return err
	}
	tmp, err := os.CreateTemp(dir, "."+filepath.Base(path)+".tmp-*")
	if err != nil {
		return err
	}
	defer os.Remove(tmp.Name())
	if _, err := tmp.Write(data); err != nil {
		tmp.Close()
		return err
	}
	if err := tmp.Chmod(perm); err != nil {
		tmp.Close()
		return err
	}
	if err := tmp.Close(); err != nil {
		return err
	}
	return os.Rename(tmp.Name(), path)
}

// Env variable names.
const (
	EnvConf              = "FERRY_CONF"
	EnvPrimary           = "FERRY_PRIMARY"
	EnvPriority          = "FERRY_PRIORITY"
	EnvFullSync          = "FERRY_FULL_SYNC"
	EnvBookmarksMode     = "FERRY_BOOKMARKS_MODE"
	EnvImportFolder      = "FERRY_IMPORT_FOLDER"
	EnvCookies           = "FERRY_COOKIES"
	EnvCookiesWhitelist  = "FERRY_COOKIES_WHITELIST"
	EnvCookiesAutoCommon = "FERRY_COOKIES_AUTO"
	EnvBrowserPrefs      = "FERRY_BROWSER_PREFS"
	EnvPrefs             = "FERRY_PREFS"
	EnvExtensions        = "FERRY_EXTENSIONS"
	EnvMaintenanceWindow = "FERRY_MAINTENANCE_WINDOW"
	EnvLogLevel          = "FERRY_LOG_LEVEL"
	EnvStateDir          = "FERRY_STATE_DIR"
	EnvRemotes           = "FERRY_REMOTES"
)

// ApplyEnv overlays FERRY_* environment variables onto the config.
func (c *Config) ApplyEnv() error {
	var errs []error
	str := func(name string, dst *string) {
		if v, ok := os.LookupEnv(name); ok && v != "" {
			*dst = v
		}
	}
	boolean := func(name string, dst *bool) {
		if v, ok := os.LookupEnv(name); ok && v != "" {
			b, err := ParseBool(v)
			if err != nil {
				errs = append(errs, fmt.Errorf("%s: %w", name, err))
				return
			}
			*dst = b
		}
	}
	str(EnvPrimary, &c.General.Primary)
	str(EnvLogLevel, &c.General.LogLevel)
	str(EnvStateDir, &c.General.StateDir)
	str(EnvMaintenanceWindow, &c.Schedule.MaintenanceWindow)
	str(EnvBookmarksMode, &c.Bookmarks.Mode)
	str(EnvImportFolder, &c.Bookmarks.ImportFolder)
	var full bool
	if v := os.Getenv(EnvFullSync); v != "" {
		boolean(EnvFullSync, &full)
		if full {
			c.Bookmarks.Mode = ModeFull
		} else if c.Bookmarks.Mode == ModeFull {
			c.Bookmarks.Mode = ModeImport
		}
	}
	boolean(EnvCookies, &c.Cookies.Enabled)
	str(EnvCookiesWhitelist, &c.Cookies.WhitelistFile)
	boolean(EnvCookiesAutoCommon, &c.Cookies.AutoCommon)
	str(EnvBrowserPrefs, &c.Prefs.MappingFile)
	boolean(EnvPrefs, &c.Prefs.Enabled)
	boolean(EnvExtensions, &c.Extensions.Enabled)
	if v := os.Getenv(EnvRemotes); v != "" {
		on, err := ParseBool(v)
		if err != nil {
			errs = append(errs, fmt.Errorf("%s: %w", EnvRemotes, err))
		} else if !on {
			for i := range c.Remotes {
				c.Remotes[i].Enabled = false
			}
		}
	}
	if v := os.Getenv(EnvPriority); v != "" {
		p, err := strconv.Atoi(v)
		if err != nil {
			errs = append(errs, fmt.Errorf("%s: %w", EnvPriority, err))
		} else if err := c.SetPrimaryPriority(p); err != nil {
			errs = append(errs, fmt.Errorf("%s: %w", EnvPriority, err))
		}
	}
	return errors.Join(errs...)
}

// SetPrimaryPriority assigns a priority to the chosen primary browser. If no
// primary is set explicitly, it is an error.
func (c *Config) SetPrimaryPriority(p int) error {
	if p < 0 || p > 100 {
		return fmt.Errorf("priority %d out of range 0-100", p)
	}
	if c.General.Primary == "" {
		if p == 0 {
			return nil
		}
		return errors.New("priority needs a primary browser (--primary or FERRY_PRIMARY)")
	}
	b := c.Browser(c.General.Primary)
	if b == nil {
		c.Browsers = append(c.Browsers, BrowserConfig{ID: c.General.Primary, Enabled: true})
		b = &c.Browsers[len(c.Browsers)-1]
	}
	b.Priority = p
	return nil
}

// Browser returns the configured browser with id, or nil.
func (c *Config) Browser(id string) *BrowserConfig {
	for i := range c.Browsers {
		if c.Browsers[i].ID == id {
			return &c.Browsers[i]
		}
	}
	return nil
}

// RemoveBrowser deletes a browser by id. It reports whether one was removed.
func (c *Config) RemoveBrowser(id string) bool {
	for i := range c.Browsers {
		if c.Browsers[i].ID == id {
			c.Browsers = append(c.Browsers[:i], c.Browsers[i+1:]...)
			return true
		}
	}
	return false
}

// Validate checks values and normalizes a few fields.
func (c *Config) Validate() error {
	var errs []error
	c.Bookmarks.Mode = strings.ToLower(strings.TrimSpace(c.Bookmarks.Mode))
	if c.Bookmarks.Mode == "" {
		c.Bookmarks.Mode = ModeImport
	}
	if c.Bookmarks.Mode != ModeImport && c.Bookmarks.Mode != ModeFull {
		errs = append(errs, fmt.Errorf("bookmarks.mode must be %q or %q, got %q", ModeImport, ModeFull, c.Bookmarks.Mode))
	}
	if c.Bookmarks.ImportFolder == "" {
		c.Bookmarks.ImportFolder = "Imported {browser}"
	}
	seen := map[string]bool{}
	for _, b := range c.Browsers {
		if b.ID == "" {
			errs = append(errs, errors.New("browser entry with empty id"))
		}
		if seen[b.ID] {
			errs = append(errs, fmt.Errorf("browser %q configured twice", b.ID))
		}
		seen[b.ID] = true
		if b.Priority < 0 || b.Priority > 100 {
			errs = append(errs, fmt.Errorf("browser %q: priority %d out of range 0-100", b.ID, b.Priority))
		}
	}
	rseen := map[string]bool{}
	for i := range c.Remotes {
		r := &c.Remotes[i]
		if err := r.normalize(); err != nil {
			errs = append(errs, err)
		}
		if rseen[r.ID] {
			errs = append(errs, fmt.Errorf("remote %q configured twice", r.ID))
		}
		rseen[r.ID] = true
	}
	if _, err := ParseWindow(c.Schedule.MaintenanceWindow); err != nil {
		errs = append(errs, err)
	}
	switch strings.ToLower(c.General.LogLevel) {
	case "", "debug", "info", "warn", "error":
	default:
		errs = append(errs, fmt.Errorf("general.log_level %q: use debug, info, warn or error", c.General.LogLevel))
	}
	return errors.Join(errs...)
}

// SortedBrowsers returns enabled browsers ordered by priority (desc), then id.
func (c *Config) SortedBrowsers() []BrowserConfig {
	var out []BrowserConfig
	for _, b := range c.Browsers {
		if b.Enabled {
			out = append(out, b)
		}
	}
	sort.SliceStable(out, func(i, j int) bool {
		if out[i].Priority != out[j].Priority {
			return out[i].Priority > out[j].Priority
		}
		return out[i].ID < out[j].ID
	})
	return out
}

// ParseBool accepts 1/0, true/false, yes/no, on/off.
func ParseBool(s string) (bool, error) {
	switch strings.ToLower(strings.TrimSpace(s)) {
	case "1", "true", "yes", "y", "on":
		return true, nil
	case "0", "false", "no", "n", "off":
		return false, nil
	}
	return false, fmt.Errorf("not a boolean: %q", s)
}

// ResolvePath expands ~ and makes p relative to the config's directory.
func (c *Config) ResolvePath(p string) string {
	if p == "" {
		return ""
	}
	if strings.HasPrefix(p, "~/") {
		if home, err := os.UserHomeDir(); err == nil {
			p = filepath.Join(home, p[2:])
		}
	}
	if !filepath.IsAbs(p) && c.path != "" {
		p = filepath.Join(filepath.Dir(c.path), p)
	}
	return p
}
