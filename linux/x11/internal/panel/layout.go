package panel

import (
	"image"

	"github.com/zeyu-snowtale/SnowTale/linux/x11/internal/tray"
)

// kind identifies what a hit rectangle operates.
type kind uint8

const (
	hitNone kind = iota
	hitSlider
	hitToggle
	hitDisplay
	hitRadio
	hitButton
)

// hit is one interactive rectangle of the current frame.
type hit struct {
	kind    kind
	r       image.Rectangle
	slider  int // index into sliderDefs
	toggle  int // index into toggleRows
	display int // index into the current monitor list
	radio   int // index into radioDefs
	opt     int // the radio option this hit selects
	button  int // index into buttonDefs
	// track is the slider's draggable span; r covers the whole row.
	track image.Rectangle
}

// Layout y-coordinates. The window has no in-page title: the title bar
// already says what the window is. Unlike the rest of the geometry the
// display section is dynamic — monitors hotplug — so the coordinates are
// recomputed from the monitor count on every refresh.
type layoutGeo struct {
	sliderY  [3]int
	togglesY int // first toggle row; two columns of six
	dispY    int // first display row; one full-width row per monitor
	dispRows int
	radioY   [8]int
	sep1Y    int
	sep2Y    int
	sep3Y    int // valid only with dispRows > 0
	buttonsY int
	statsY   int
	height   int // the content height the window must have
}

// toggleRowH and radioRowH are the row pitches of the toggle columns and
// the radio groups, compacted so the display section fits the fixed
// window. dispRowH is the display section's pitch.
const (
	toggleRowH = 26
	dispRowH   = 26
	radioRowH  = 28
	statsPad   = 32 // space reserved at the bottom edge for the stats line
)

// computeLayout derives every y coordinate from the number of display
// rows. The window height follows the content, so any monitor count
// fits: one row per monitor, stacked vertically.
func computeLayout(dispRows int) layoutGeo {
	var g layoutGeo
	g.dispRows = dispRows
	y := 14
	// Three sliders.
	for i := range g.sliderY {
		g.sliderY[i] = y
		y += sliderH
	}
	y += 8
	g.sep1Y = y
	y += 10
	// Toggles: two columns of six rows.
	g.togglesY = y
	y += 6 * toggleRowH
	y += 8
	g.sep2Y = y
	y += 10
	// Displays: two columns of dispRows rows. The section exists at all
	// only with more than one monitor (see buildLayout).
	g.dispY = y
	y += dispRows * dispRowH
	if dispRows > 0 {
		y += 8
		g.sep3Y = y
		y += 10
	}
	for i := range g.radioY {
		g.radioY[i] = y
		y += radioRowH
	}
	y += 10
	g.buttonsY = y
	y += buttonH
	// The window is exactly as tall as the content: the stats line sits
	// right under the buttons and the height derives from it. More
	// monitors simply mean a taller window.
	g.statsY = y + 6
	g.height = g.statsY + statsPad
	return g
}

// buttonDefs are the immediate-effect actions, same hooks the tray menu
// used to expose.
type buttonDef struct {
	label string
	run   func(h Hooks)
}

var buttonDefs = []buttonDef{
	{label: "立即铲雪", run: func(h Hooks) {
		if h.SweepNow != nil {
			h.SweepNow()
		}
	}},
	{label: "摇落积雪", run: func(h Hooks) {
		if h.ShakeItOff != nil {
			h.ShakeItOff()
		}
	}},
	{label: "暴雪爆发", run: func(h Hooks) {
		if h.SnowBurst != nil {
			h.SnowBurst()
		}
	}},
	{label: "堆个雪人", run: func(h Hooks) {
		if h.BuildSnowman != nil {
			h.BuildSnowman()
		}
	}},
}

// hitAt returns the index of the hit rectangle containing (x, y), or -1.
func hitAt(hits []hit, x, y int) int {
	for i := range hits {
		if image.Pt(x, y).In(hits[i].r) {
			return i
		}
	}
	return -1
}

// trackFrac converts a pointer x position into a fraction of a slider's
// track, clamped to 0..1.
func trackFrac(tr image.Rectangle, x int) float64 {
	w := tr.Dx()
	if w <= 0 {
		return 0
	}
	f := float64(x-tr.Min.X) / float64(w)
	if f < 0 {
		return 0
	}
	if f > 1 {
		return 1
	}
	return f
}

// monitorLabel is one display chip's text: name, resolution and the
// primary mark, e.g. "HDMI-0 1920×1080（主）".
func monitorLabel(m tray.Monitor) string {
	s := m.Name + " " + itoa(m.Width) + "×" + itoa(m.Height)
	if m.Primary {
		s += "（主）"
	}
	return s
}

// displayRows is the display section's row count for a monitor list: one
// row per monitor, stacked vertically — the labels are long enough that two
// columns overlap — and, like the tray menu before it, no section at all
// when a single monitor leaves nothing to choose.
func displayRows(mons []tray.Monitor) int {
	if len(mons) < 2 {
		return 0
	}
	return len(mons)
}

// buildLayout computes the geometry and every hit rectangle for a monitor
// list. It is a pure function so tests can click anywhere without a
// running window.
func buildLayout(mons []tray.Monitor) ([]hit, layoutGeo) {
	geo := computeLayout(displayRows(mons))
	var hits []hit

	// Sliders: the label occupies the left, the value the right; the track
	// fills the width underneath them.
	for i := range sliderDefs {
		y := geo.sliderY[i]
		tr := image.Rect(margin+2, y+27, WinW-margin-2, y+31)
		hits = append(hits, hit{
			kind:   hitSlider,
			slider: i,
			r:      image.Rect(margin, y, WinW-margin, y+sliderH-2),
			track:  tr,
		})
	}

	// Toggles: two columns of six rows.
	colW := contentW / 2
	for i := range toggleRows {
		col := i / 6
		row := i % 6
		x := margin + col*colW
		y := geo.togglesY + row*toggleRowH
		hits = append(hits, hit{
			kind:   hitToggle,
			toggle: i,
			r:      image.Rect(x, y, x+colW-12, y+toggleRowH-2),
		})
	}

	// Displays: one full-width chip per row, vertically stacked. Order
	// matches the monitor list.
	if len(mons) > 1 {
		for i := range mons {
			y := geo.dispY + i*dispRowH
			hits = append(hits, hit{
				kind:    hitDisplay,
				display: i,
				r:       image.Rect(margin, y, WinW-margin, y+dispRowH-2),
			})
		}
	}

	// Radios: label column on the left, one hit per option.
	for ri := range radioDefs {
		y := geo.radioY[ri]
		x := margin + labelCol
		for oi := range radioDefs[ri].opts {
			w := optionWidth(radioDefs[ri].opts[oi]) + 24
			hits = append(hits, hit{
				kind:  hitRadio,
				radio: ri,
				opt:   oi,
				r:     image.Rect(x, y+2, x+w, y+radioRowH-2),
			})
			x += w + 8
		}
	}

	// Buttons, evenly spread.
	n := len(buttonDefs)
	gap := 12
	bw := (contentW - gap*(n-1)) / n
	for i := range buttonDefs {
		x := margin + i*(bw+gap)
		hits = append(hits, hit{
			kind:   hitButton,
			button: i,
			r:      image.Rect(x, geo.buttonsY, x+bw, geo.buttonsY+buttonH),
		})
	}
	return hits, geo
}

// optionWidth approximates a label's pixel width at the panel's text size:
// ASCII glyphs are narrow, CJK glyphs are full-width. It is used for layout
// only, never for rendering, so the approximation is exact enough — the
// embedded font is fixed and its metrics don't surprise.
func optionWidth(s string) int {
	w := 0
	for _, r := range s {
		if r < 0x80 {
			w += 8
		} else {
			w += 15
		}
	}
	return w
}

// statsLine renders the counters at the bottom of the window.
func statsLine(st tray.State) string {
	return "今日统计　落地雪花 " + itoa(st.FlakesToday) +
		" · 堆成雪人 " + itoa(st.SnowmenBuilt) +
		" · 铲雪 " + itoa(st.PlowTrips) + " 次"
}
