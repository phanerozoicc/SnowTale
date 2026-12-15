// Package display enumerates the monitors of an X server and matches them
// against the user's selection.
package display

import (
	"fmt"
	"strconv"
	"strings"

	x11 "github.com/zeyu-snowtale/SnowTale/linux/x11/internal/x11"
)

// Info describes one monitor: a RandR output that is driven by a CRTC, or —
// without RandR 1.2 — a whole X screen.
type Info struct {
	// Name is what the user writes in --displays, e.g. "eDP-1".
	Name string
	// Screen is the index into Setup.Screens the monitor belongs to.
	Screen int
	// Root is that screen's root window.
	Root uint32
	// X, Y is the monitor's position inside its X screen; Width and Height
	// its size in pixels.
	X, Y          int
	Width, Height int
	// Physical size; zero when unknown.
	WidthMM, HeightMM float64
	// Primary marks RandR's primary output.
	Primary bool
}

// Pixels is the monitor's area.
func (d Info) Pixels() int { return d.Width * d.Height }

// DPI returns the horizontal pixel density, or 0 when the physical size is
// unknown.
func (d Info) DPI() float64 {
	if d.WidthMM <= 0 || d.Width <= 0 {
		return 0
	}
	return float64(d.Width) / d.WidthMM * 25.4
}

// String renders one line for --list-displays.
func (d Info) String() string {
	phys := ""
	if d.WidthMM > 0 && d.HeightMM > 0 {
		phys = fmt.Sprintf("  %.0f×%.0f mm", d.WidthMM, d.HeightMM)
	}
	tag := ""
	if d.Primary {
		tag = "  （主显示器）"
	}
	return fmt.Sprintf("%-16s 屏幕 %d  %d×%d+%d+%d%s%s", d.Name, d.Screen, d.Width, d.Height, d.X, d.Y, phys, tag)
}

// Enumerate lists every enabled monitor in the order RandR reports them.
// With RandR ≥ 1.2 that is one entry per active output; otherwise one entry
// per X screen, named "screen-N".
func Enumerate(c *x11.Conn) ([]Info, error) {
	// RandR 1.3 is asked for because of RRGetOutputPrimary (the primary monitor);
	// 1.2 is enough for the list of outputs.
	if major, minor, err := c.RandRQueryVersion(1, 3); err == nil && (major > 1 || (major == 1 && minor >= 2)) {
		out, err := enumerateRandR(c, major, minor)
		if err != nil {
			return nil, err
		}
		if len(out) > 0 {
			uniquify(out)
			return out, nil
		}
		// RandR is there but reports no outputs (headless server, odd
		// driver): fall back to one entry per screen.
	}
	var out []Info
	for i := range c.Setup.Screens {
		sc := &c.Setup.Screens[i]
		out = append(out, Info{
			Name:     fmt.Sprintf("screen-%d", i),
			Screen:   i,
			Root:     sc.Root,
			Width:    int(sc.Width),
			Height:   int(sc.Height),
			WidthMM:  float64(sc.WidthMM),
			HeightMM: float64(sc.HeightMM),
		})
	}
	return out, nil
}

func enumerateRandR(c *x11.Conn, major, minor uint32) ([]Info, error) {
	var out []Info
	for i := range c.Setup.Screens {
		sc := &c.Setup.Screens[i]
		res, err := c.RandRGetScreenResources(sc.Root)
		if err != nil {
			return nil, fmt.Errorf("读取屏幕 %d 的显示器信息失败：%w", i, err)
		}
		// Which output is the primary one (0 = none; needs RandR 1.3).
		var primary uint32
		if major > 1 || (major == 1 && minor >= 3) {
			primary, _ = c.RandRGetOutputPrimary(sc.Root)
		}
		seenCrtc := map[uint32]bool{}
		for _, o := range res.Outputs {
			info, err := c.RandRGetOutputInfo(o, res.ConfigTimestamp)
			if err != nil {
				continue // the output vanished between the two requests
			}
			if info.Connection != x11.RRConnected || info.Crtc == 0 {
				continue // cable unplugged, or output not enabled
			}
			// Outputs cloned onto one CRTC show the same picture: report the
			// monitor once, under the first output's name.
			if seenCrtc[info.Crtc] {
				continue
			}
			crtc, err := c.RandRGetCrtcInfo(info.Crtc, res.ConfigTimestamp)
			if err != nil || crtc.Width == 0 || crtc.Height == 0 {
				continue
			}
			d := Info{
				Name:     info.Name,
				Screen:   i,
				Root:     sc.Root,
				X:        int(crtc.X),
				Y:        int(crtc.Y),
				Width:    int(crtc.Width),
				Height:   int(crtc.Height),
				WidthMM:  float64(info.MmWidth),
				HeightMM: float64(info.MmHeight),
			}
			if d.Name == "" {
				d.Name = fmt.Sprintf("output-%d", o)
			}
			d.Primary = primary != 0 && o == primary
			seenCrtc[info.Crtc] = true
			out = append(out, d)
		}
	}
	return out, nil
}

// uniquify makes names unique by appending "#2", "#3", …
func uniquify(all []Info) {
	seen := map[string]int{}
	for i := range all {
		k := strings.ToLower(all[i].Name)
		seen[k]++
		if n := seen[k]; n > 1 {
			all[i].Name = fmt.Sprintf("%s#%d", all[i].Name, n)
		}
	}
}

// Selector is a parsed --displays value.
type Selector struct {
	// All matches every monitor (empty selection or "all").
	All bool
	// Tokens holds the monitors as written: an index ("0") or a name
	// ("HDMI-1", matched as a prefix, case-insensitively).
	Tokens []string
}

// ParseSelector parses "HDMI-1,eDP-1", "0,1", "all" or "" (all displays);
// names and indices may be mixed.
func ParseSelector(s string) Selector {
	sel := Selector{All: true}
	split := func(r rune) bool { return r == ',' || r == ' ' || r == ';' || r == '，' }
	for _, tok := range strings.FieldsFunc(s, split) {
		if strings.EqualFold(tok, "all") || tok == "*" {
			continue
		}
		sel.All = false
		sel.Tokens = append(sel.Tokens, tok)
	}
	return sel
}

// Match reports which monitors are selected. Indices count the monitors in
// the order --list-displays shows them, so "0" is the first monitor; a
// name matches exactly or as a prefix ("edp" → "eDP-1"), and "primary"
// selects the primary output. unmatched lists the tokens that selected
// nothing.
func (s Selector) Match(all []Info) (selected []bool, unmatched []string) {
	selected = make([]bool, len(all))
	if s.All {
		for i := range selected {
			selected[i] = true
		}
		return selected, nil
	}
	for _, tok := range s.Tokens {
		idx, numErr := strconv.Atoi(tok)
		isNum := numErr == nil
		hit := false
		// An exact full name wins over the prefix rule: "screen" is the
		// exact name of the first duplicate and must select only it —
		// otherwise (as a prefix) it would match "screen#2" as well and
		// the bare first duplicate could never be selected alone. Both
		// the settings window and hand-written configs spell monitor
		// names exactly as --list-displays prints them.
		if !isNum && !strings.EqualFold(tok, "primary") {
			t := fold(tok)
			for i := range all {
				if fold(all[i].Name) == t {
					selected[i], hit = true, true
				}
			}
		}
		if hit {
			continue
		}
		for i := range all {
			if isNum {
				if idx == i {
					selected[i], hit = true, true
				}
				continue
			}
			if strings.EqualFold(tok, "primary") {
				if all[i].Primary {
					selected[i], hit = true, true
				}
				continue
			}
			if nameMatches(all[i].Name, tok) {
				selected[i], hit = true, true
			}
		}
		if !hit {
			unmatched = append(unmatched, tok)
		}
	}
	return selected, unmatched
}

// nameMatches compares an output name with a user token: equal or prefix,
// ignoring case and separators ("edp" matches "eDP-1", "hdmi1" matches
// "HDMI-1"). A token with the "#n" suffix that --list-displays gives a duplicate
// names exactly that monitor; without it, the token names every duplicate —
// unless it is exactly one monitor's full name, which Match resolves first.
func nameMatches(name, tok string) bool {
	n := fold(name)
	t := fold(tok)
	if strings.IndexByte(t, '#') >= 0 {
		return n == t
	}
	if i := strings.IndexByte(n, '#'); i >= 0 {
		n = n[:i]
	}
	return strings.HasPrefix(n, t)
}

func fold(s string) string {
	return strings.ToLower(strings.NewReplacer("-", "", "_", "", " ", "").Replace(s))
}

// Names returns the canonical names of the selected monitors, for saving.
func Names(all []Info, selected []bool) []string {
	var out []string
	for i, ok := range selected {
		if ok && i < len(all) {
			out = append(out, all[i].Name)
		}
	}
	return out
}

// Describe renders the monitor list for --list-displays and error messages;
// selected may be nil to mark everything.
func Describe(all []Info, selected []bool) string {
	var b strings.Builder
	for i, d := range all {
		mark := "  "
		if selected == nil || (i < len(selected) && selected[i]) {
			mark = "* "
		}
		fmt.Fprintf(&b, "  %s%d: %s\n", mark, i, d)
	}
	return b.String()
}
