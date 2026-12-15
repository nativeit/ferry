// Package onboard runs the interactive first-run configuration.
package onboard

import (
	"bufio"
	"fmt"
	"io"
	"strconv"
	"strings"

	"code.dev.nativeit.net/nativeit/ferry/internal/browser"
	"code.dev.nativeit.net/nativeit/ferry/internal/config"
)

// Prompter asks questions on an input/output pair.
type Prompter struct {
	in  *bufio.Reader
	out io.Writer
}

// NewPrompter wraps in/out.
func NewPrompter(in io.Reader, out io.Writer) *Prompter {
	return &Prompter{in: bufio.NewReader(in), out: out}
}

// Ask prints a question with a default and returns the answer (or the default).
func (p *Prompter) Ask(q, def string) string {
	if def != "" {
		fmt.Fprintf(p.out, "%s [%s]: ", q, def)
	} else {
		fmt.Fprintf(p.out, "%s: ", q)
	}
	line, _ := p.in.ReadString('\n')
	line = strings.TrimSpace(line)
	if line == "" {
		return def
	}
	return line
}

// YesNo asks a yes/no question.
func (p *Prompter) YesNo(q string, def bool) bool {
	d := "y/N"
	if def {
		d = "Y/n"
	}
	for {
		a := p.Ask(q+" ("+d+")", "")
		if a == "" {
			return def
		}
		if b, err := config.ParseBool(a); err == nil {
			return b
		}
		fmt.Fprintln(p.out, "  Please answer y or n.")
	}
}

// Int asks for an integer within [lo, hi].
func (p *Prompter) Int(q string, def, lo, hi int) int {
	for {
		a := p.Ask(q, strconv.Itoa(def))
		n, err := strconv.Atoi(a)
		if err == nil && n >= lo && n <= hi {
			return n
		}
		fmt.Fprintf(p.out, "  Please enter a number from %d to %d.\n", lo, hi)
	}
}

// Run walks the user through the initial configuration and returns it. It
// does not save; the caller saves to cfg.Path().
func Run(p *Prompter, cfg *config.Config) (*config.Config, error) {
	fmt.Fprintln(p.out, "ferry: let's get your browsers on the same page.")
	fmt.Fprintln(p.out)

	detected := browser.Detect()
	if len(detected) == 0 {
		return nil, fmt.Errorf("no supported browsers found (looked for: %s)", strings.Join(browser.IDs(), ", "))
	}
	sysDef, hasDef := browser.SystemDefault()
	fmt.Fprintln(p.out, "Browsers found on this system:")
	for i, b := range detected {
		mark := ""
		if hasDef && b.ID == sysDef.ID {
			mark = "  (system default)"
		}
		fmt.Fprintf(p.out, "  %d) %-10s %s%s\n", i+1, b.ID, b.Profile, mark)
	}
	fmt.Fprintln(p.out)

	// Which browsers to include.
	all := make([]string, len(detected))
	for i := range detected {
		all[i] = strconv.Itoa(i + 1)
	}
	var chosen []*browser.Browser
	for len(chosen) == 0 {
		ans := p.Ask("Which browsers should Ferry manage? (numbers, comma separated)", strings.Join(all, ","))
		chosen = chosen[:0]
		for _, f := range strings.Split(ans, ",") {
			n, err := strconv.Atoi(strings.TrimSpace(f))
			if err != nil || n < 1 || n > len(detected) {
				fmt.Fprintf(p.out, "  Ignoring %q.\n", f)
				continue
			}
			chosen = append(chosen, detected[n-1])
		}
	}

	// Primary.
	defPrimary := chosen[0].ID
	if hasDef {
		for _, b := range chosen {
			if b.ID == sysDef.ID {
				defPrimary = b.ID
			}
		}
	}
	primary := ""
	for primary == "" {
		a := p.Ask("Primary browser (its data wins conflicts)", defPrimary)
		for _, b := range chosen {
			if b.ID == a {
				primary = a
			}
		}
		if primary == "" {
			fmt.Fprintln(p.out, "  Pick one of the browsers chosen above.")
		}
	}
	if hasDef && primary == sysDef.ID {
		cfg.General.Primary = "" // follow the system default automatically
	} else {
		cfg.General.Primary = primary
	}

	cfg.Browsers = nil
	fmt.Fprintln(p.out, "\nPriorities (0-100) decide ordering and conflicts. 0 = let Ferry decide.")
	for _, b := range chosen {
		def := 0
		if b.ID == primary && cfg.General.Primary != "" {
			def = 100
		}
		prio := p.Int(fmt.Sprintf("  Priority for %s", b.ID), def, 0, 100)
		cfg.Browsers = append(cfg.Browsers, config.BrowserConfig{ID: b.ID, Priority: prio, Enabled: true})
	}

	fmt.Fprintln(p.out)
	cfg.Bookmarks.Enabled = p.YesNo("Sync bookmarks?", true)
	if cfg.Bookmarks.Enabled {
		if p.YesNo("Use Full Sync (same bookmarks in the same places everywhere)? No = import into an \"Imported <browser>\" folder", false) {
			cfg.Bookmarks.Mode = config.ModeFull
		} else {
			cfg.Bookmarks.Mode = config.ModeImport
		}
	}
	cfg.Cookies.Enabled = p.YesNo("Sync session cookies? (opt-in; only for domains you choose)", false)
	if cfg.Cookies.Enabled {
		ds := p.Ask("  Domains to sync, comma separated (blank to set later)", "")
		for _, d := range strings.Split(ds, ",") {
			if d = strings.TrimSpace(d); d != "" {
				cfg.Cookies.Domains = append(cfg.Cookies.Domains, d)
			}
		}
		cfg.Cookies.AutoCommon = p.YesNo("  Also let Ferry pick commonly used session cookies?", false)
	}
	cfg.Prefs.Enabled = p.YesNo("Compare browser settings and suggest changes? (never applied without your approval)", true)
	cfg.Extensions.Enabled = p.YesNo("Match extensions between browsers?", false)

	fmt.Fprintln(p.out, "\nThe maintenance window is when syncs run (only if changes were detected).")
	fmt.Fprintln(p.out, "Use HH:MM[:SS] for daily, or a systemd calendar expression like \"Sun *-*-* 03:00\".")
	for {
		w := p.Ask("Maintenance window", "00:00:00")
		if _, err := config.ParseWindow(w); err != nil {
			fmt.Fprintln(p.out, " ", err)
			continue
		}
		cfg.Schedule.MaintenanceWindow = w
		break
	}
	return cfg, cfg.Validate()
}
