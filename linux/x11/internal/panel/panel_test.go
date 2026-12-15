package panel

import (
	"fmt"
	"image"
	"reflect"
	"testing"

	"golang.org/x/image/font"
	"golang.org/x/image/math/fixed"

	"github.com/zeyu-snowtale/SnowTale/linux/x11/internal/config"
	"github.com/zeyu-snowtale/SnowTale/linux/x11/internal/tray"
)

// twoMons is the typical two-monitor list the layout tests use.
func twoMons() []tray.Monitor {
	return []tray.Monitor{
		{Name: "eDP-1", Width: 1920, Height: 1080, Primary: true, Selected: true},
		{Name: "HDMI-1", Width: 2560, Height: 1440, Selected: true},
	}
}

// TestLayoutFits checks the geometry against the fixed window: no hit
// rectangle may leave the window, none may overlap a neighbour, and the
// stats line must fit above the bottom edge. The display section is
// dynamic, so the check runs for zero, one, two, three and four monitors —
// the sizes the window is designed around.
func TestLayoutFits(t *testing.T) {
	lists := [][]tray.Monitor{
		nil,
		twoMons()[:1],
		twoMons(),
		append(append([]tray.Monitor{}, twoMons()...), tray.Monitor{Name: "DP-1", Width: 1920, Height: 1080}),
		append(append([]tray.Monitor{}, twoMons()...), tray.Monitor{Name: "DP-1"}, tray.Monitor{Name: "DP-2"}),
	}
	for _, mons := range lists {
		hits, geo := buildLayout(mons)
		if len(hits) == 0 {
			t.Fatal("no hits")
		}
		// The window height follows the content: the fit test measures
		// against the height the layout itself computed.
		win := image.Rect(0, 0, WinW, geo.height)
		for i, h := range hits {
			if !h.r.In(win) {
				t.Errorf("%d monitors: hit %d (%v) leaves the window: %v", len(mons), i, h.kind, h.r)
			}
			for j := i + 1; j < len(hits); j++ {
				if h.r.Intersect(hits[j].r) != image.ZR {
					// Sliders cover their whole row including the track;
					// overlap between different controls is a misclick waiting
					// to happen.
					t.Errorf("%d monitors: hits %d and %d overlap: %v / %v", len(mons), i, j, h.r, hits[j].r)
				}
			}
		}
		if geo.statsY+20 > geo.height {
			t.Errorf("%d monitors: stats line at y=%d does not fit the window height %d", len(mons), geo.statsY, geo.height)
		}
	}
}

// TestHitAtCoversEveryControl: every slider, toggle, radio option and
// button must be reachable through hit testing — a control that renders
// but cannot be clicked is the classic immediate-mode bug.
func TestHitAtCoversEveryControl(t *testing.T) {
	mons := twoMons()
	hits, _ := buildLayout(mons)
	center := func(r image.Rectangle) (int, int) {
		return (r.Min.X + r.Max.X) / 2, (r.Min.Y + r.Max.Y) / 2
	}
	seen := map[[2]int]bool{}
	sliders, buttons, displays := 0, 0, 0
	radioOpts := map[int]int{}
	for i, h := range hits {
		x, y := center(h.r)
		if hitAt(hits, x, y) != i {
			t.Errorf("hit %d not found at its own centre (%d, %d)", i, x, y)
		}
		switch h.kind {
		case hitSlider:
			sliders++
		case hitToggle:
			seen[[2]int{h.toggle, -1}] = true
		case hitDisplay:
			displays++
		case hitRadio:
			radioOpts[h.radio]++
		case hitButton:
			buttons++
		}
	}
	if sliders != len(sliderDefs) {
		t.Errorf("sliders: %d hits for %d defs", sliders, len(sliderDefs))
	}
	if len(seen) != len(toggleRows) {
		t.Errorf("toggles: %d hits for %d rows", len(seen), len(toggleRows))
	}
	if displays != len(mons) {
		t.Errorf("displays: %d hits for %d monitors", displays, len(mons))
	}
	for ri, rd := range radioDefs {
		if radioOpts[ri] != len(rd.opts) {
			t.Errorf("radio %q: %d hits for %d options", rd.label, radioOpts[ri], len(rd.opts))
		}
	}
	if buttons != len(buttonDefs) {
		t.Errorf("buttons: %d hits for %d defs", buttons, len(buttonDefs))
	}
	if hitAt(hits, -1, -1) != -1 {
		t.Error("a point outside the window hit something")
	}
}

// TestSliderMapping checks the value math the intensity slider test relies
// on: 75 % of the track must land inside the expected config range.
func TestSliderMapping(t *testing.T) {
	intensity := &sliderDefs[0]
	if intensity.label != "下雪强度" {
		t.Fatalf("first slider = %q, want 下雪强度", intensity.label)
	}
	v := intensity.sliderValue(0.75)
	if v < 672 || v > 762 {
		t.Errorf("75%% of the intensity track = %.2f, want roughly 717", v)
	}
	if intensity.sliderValue(-1) != float64(config.MinIntensity) {
		t.Error("track position before the start must clamp to the minimum")
	}
	if intensity.sliderValue(2) != float64(config.MaxIntensity) {
		t.Error("track position past the end must clamp to the maximum")
	}
	// Fraction round-trip: the thumb follows the value it displays.
	if f := intensity.sliderFrac(340); f < 0.32 || f > 0.34 {
		t.Errorf("frac(340) = %.3f, want ~0.33", f)
	}

	size := &sliderDefs[1]
	if v := size.sliderValue(0.5); v < 1.05 || v > 1.15 {
		t.Errorf("50%% of the size track = %.2f, want 1.10", v)
	}
	// Two decimals: the quantization must not produce float noise.
	if v := size.sliderValue(0.333); v*100 != float64(int(v*100+0.5)) && v != float64(int(v*100))/100 {
		t.Errorf("size value %.4f is not quantized to 2 decimals", v)
	}

	wind := &sliderDefs[2]
	if v := wind.sliderValue(0.5); v != 0 {
		t.Errorf("centre of the wind track = %.2f, want 0 (静风)", v)
	}
	if v := wind.sliderValue(0); v != -1 {
		t.Errorf("start of the wind track = %.2f, want -1", v)
	}
}

// TestTrackFracClick: clicking the intensity track at 75 % of its width
// must produce a config value within the tolerance the verification
// checks. Uses the real layout, the same arithmetic the pointer code runs.
func TestTrackFracClick(t *testing.T) {
	hits, _ := buildLayout(twoMons())
	var tr image.Rectangle
	for _, h := range hits {
		if h.kind == hitSlider && h.slider == 0 {
			tr = h.track
		}
	}
	if tr.Empty() {
		t.Fatal("intensity slider has no track")
	}
	x := tr.Min.X + tr.Dx()*3/4
	frac := trackFrac(tr, x)
	v := sliderDefs[0].sliderValue(frac)
	if v < 672 || v > 762 {
		t.Errorf("click at 75%% of the track sets intensity %.0f, want 712±40", v)
	}
}

// TestToggleFlip: every config toggle must actually flip its key — a
// copy-paste mistake here silently no-ops one switch.
func TestToggleFlip(t *testing.T) {
	for _, tr := range toggleRows {
		if tr.direct != nil {
			continue // autostart is file-backed, not config
		}
		before := config.Default()
		after := before
		after.Displays = nil
		before.Displays = nil
		tr.flip(&after)
		if reflect.DeepEqual(before, after) {
			t.Errorf("toggle %q does not change the config", tr.label)
		}
	}
}

// TestDisplaySelection pins the rules of the display chips: unselecting one
// of several writes the remaining names; selecting back to everything
// writes the empty all-displays sentinel; and the last selected monitor
// refuses to turn off — an empty list would mean "all", the opposite of
// the click.
func TestDisplaySelection(t *testing.T) {
	// One of two off: the other name remains.
	list, ok := displaySelection(twoMons(), 1)
	if !ok || len(list) != 1 || list[0] != "eDP-1" {
		t.Errorf("unchecking HDMI-1 = %v, %v; want [eDP-1], true", list, ok)
	}
	// Checking the last unchecked monitor returns to the empty sentinel.
	partial := twoMons()
	partial[1].Selected = false
	list, ok = displaySelection(partial, 1)
	if !ok || len(list) != 0 {
		t.Errorf("re-checking HDMI-1 = %v, %v; want [], true", list, ok)
	}
	// Unchecking the only selected monitor is refused.
	list, ok = displaySelection(partial, 0)
	if ok {
		t.Errorf("unchecking the last selected monitor = %v, true; want refusal", list)
	}
	// Three monitors, two selected: unchecking one of them is fine.
	three := append(twoMons(), tray.Monitor{Name: "DP-1", Width: 1920, Height: 1080, Selected: false})
	list, ok = displaySelection(three, 1)
	if !ok || len(list) != 1 || list[0] != "eDP-1" {
		t.Errorf("three monitors, unchecking HDMI-1 = %v, %v; want [eDP-1], true", list, ok)
	}
	// Out of range is a refusal, not a panic.
	if _, ok := displaySelection(twoMons(), 5); ok {
		t.Error("out-of-range index must refuse")
	}
}

// TestMonitorLabel pins the chip text: name, resolution, primary mark.
func TestMonitorLabel(t *testing.T) {
	m := tray.Monitor{Name: "HDMI-0", Width: 1920, Height: 1080, Primary: true}
	if got := monitorLabel(m); got != "HDMI-0 1920×1080（主）" {
		t.Errorf("monitorLabel = %q", got)
	}
	m.Primary = false
	if got := monitorLabel(m); got != "HDMI-0 1920×1080" {
		t.Errorf("monitorLabel = %q", got)
	}
}

// TestSingleMonitorHidesSection: with only one display there is nothing to
// choose, so the section must not occupy layout space — same rule the tray
// menu had.
func TestSingleMonitorHidesSection(t *testing.T) {
	if rows := displayRows(twoMons()[:1]); rows != 0 {
		t.Errorf("one monitor: displayRows = %d, want 0", rows)
	}
	if rows := displayRows(twoMons()); rows != 2 {
		t.Errorf("two monitors: displayRows = %d, want 2 (one row per monitor, stacked vertically)", rows)
	}
	three := append(twoMons(), tray.Monitor{Name: "DP-1"})
	if rows := displayRows(three); rows != 3 {
		t.Errorf("three monitors: displayRows = %d, want 3", rows)
	}
}

// TestRadioApply: each radio option must change the config in its own way.
func TestRadioApply(t *testing.T) {
	for ri := range radioDefs {
		rd := &radioDefs[ri]
		configs := map[string]int{}
		for oi := range rd.opts {
			c := config.Default()
			rd.apply(oi)(&c)
			key := fmt.Sprintf("%v", c)
			if prev, dup := configs[key]; dup {
				t.Errorf("radio %q option %q collides with option %q", rd.label, rd.opts[oi], rd.opts[prev])
			}
			configs[key] = oi
		}
	}
}

// TestRadioCurConsistency: a config the radio just applied must come back
// as the same selected index — otherwise the UI never shows its own write.
func TestRadioCurConsistency(t *testing.T) {
	for ri := range radioDefs {
		rd := &radioDefs[ri]
		for oi := range rd.opts {
			c := config.Default()
			c.Normalize()
			rd.apply(oi)(&c)
			c.Normalize()
			st := tray.State{
				FPS:            c.FPS,
				Buddies:        c.Buddies,
				BuddyCount:     c.BuddyCount,
				BuddyVisiting:  c.BuddyVisiting,
				BuddyVisitPace: c.BuddyVisitPace,
				SantaInterval:  c.SantaInterval,
				SweepInterval:  c.SweepInterval,
				PlowStyle:      c.PlowStyle,
				PlowSpeed:      c.PlowSpeed,
				IdleSeconds:    c.IdleSeconds,
			}
			if got := rd.cur(st); got != oi {
				t.Errorf("radio %q option %q applied but cur() = %d", rd.label, rd.opts[oi], got)
			}
		}
	}
}

// TestFormatFloat pins the value text format: integers for intensity, two
// decimals for size and wind, zero-padded.
func TestFormatFloat(t *testing.T) {
	cases := []struct {
		v    float64
		frac int
		want string
	}{
		{340, 0, "340"},
		{1.1, 2, "1.10"},
		{-0.5, 2, "-0.50"},
		{0, 2, "0.00"},
		{1.65, 2, "1.65"},
	}
	for _, tc := range cases {
		if got := formatFloat(tc.v, tc.frac); got != tc.want {
			t.Errorf("formatFloat(%v, %d) = %q, want %q", tc.v, tc.frac, got, tc.want)
		}
	}
}

// TestFontCoversVocabulary: every rune the panel draws must have a real
// glyph in the embedded font. The font is a subset; a label added later
// without regenerating it otherwise turns into tofu boxes nobody notices.
func TestFontCoversVocabulary(t *testing.T) {
	f, err := parseUIFont()
	if err != nil {
		t.Fatalf("embedded font does not parse: %v", err)
	}
	var vocab []rune
	add := func(s string) {
		for _, r := range s {
			vocab = append(vocab, r)
		}
	}
	for _, sd := range sliderDefs {
		add(sd.label)
		add(sd.centerLabel)
	}
	for _, tr := range toggleRows {
		add(tr.label)
	}
	for _, rd := range radioDefs {
		add(rd.label)
		for _, o := range rd.opts {
			add(o)
		}
	}
	for _, bd := range buttonDefs {
		add(bd.label)
	}
	add("今日统计落地雪花堆成雪人铲雪次·　fpsSnowTale 设置")
	// The display chips are dynamic: monitor names are arbitrary ASCII,
	// the label adds ×, the parentheses and 主, plus # for the duplicate
	// suffix --list-displays prints.
	add("0123456789.-×（）主显示器#")
	add("ABCDEFGHIJKLMNOPQRSTUVWXYZabcdefghijklmnopqrstuvwxyz")
	for _, r := range vocab {
		if r == ' ' || r == '　' {
			continue
		}
		idx, err := f.GlyphIndex(nil, r)
		if err != nil || idx == 0 {
			t.Errorf("no glyph for %q (U+%04X) in the embedded font — regenerate font/ui-subset.ttf", string(r), r)
		}
	}
}

// TestFontDistinctGlyphs: the two most important strings of the window
// must render to different, non-empty bitmaps. This is the headless half
// of the "Chinese actually renders" verification — a tofu-everything font
// passes coverage but not this.
func TestFontDistinctGlyphs(t *testing.T) {
	if err := loadFaces(); err != nil {
		t.Fatalf("loadFaces: %v", err)
	}
	render := func(s string) uint64 {
		d := newTextMeasure(s)
		return d
	}
	a := render("设置")
	b := render("雪风")
	c := render("设置")
	if a == 0 || b == 0 {
		t.Fatal("glyph bitmaps are empty — the font renders nothing")
	}
	if a != c {
		t.Error("same string, different bitmaps — the renderer is nondeterministic")
	}
	if a == b {
		t.Error("设置 and 雪风 render identically — the glyphs are placeholders (tofu)")
	}
}

// newTextMeasure renders one string with the text face and returns a cheap
// hash of the alpha bitmap.
func newTextMeasure(s string) uint64 {
	d := &font.Drawer{Src: image.Black, Face: faces.text}
	bnd, _ := d.BoundString(s)
	w := (bnd.Max.X - bnd.Min.X).Ceil() + 2
	if w < 2 {
		return 0
	}
	const h = 28
	m := image.NewAlpha(image.Rect(0, 0, w, h))
	d.Dst = m
	d.Dot = fixed.Point26_6{X: -bnd.Min.X + fixed.I(1), Y: fixed.I(20)}
	d.DrawString(s)
	// FNV over the bitmap.
	var hash uint64 = 1469598103934665603
	for _, p := range m.Pix {
		hash ^= uint64(p)
		hash *= 1099511628211
	}
	return hash
}
