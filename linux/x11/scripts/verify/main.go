// Command verify checks screenshots of the SnowTale X11 overlay and, in
// its probe mode, samples the overlay while the machine is busy.
//
// Screenshot checks:
//
//	verify -a first.png [-b second.png [-c third.png]] [-bg RRGGBB] [-expect snow|none] -label "…"
//	verify -count shot.png [-bg RRGGBB]
//
// With -b the two screenshots of the same screen, taken a moment apart, are
// compared: how many pixels differ from the background (snow), how many
// changed between the shots (animation) and how much of a known background
// colour survived (no black rectangle, compositor translucency). Without -b
// the screenshot is judged on its own. With -c (a third shot taken after
// -b) snow that is in the same place in all three shots fails the check:
// nothing in the X11 edition rests on the screen, so such a pixel is left
// over from an earlier frame. With -ref and -max-pct the shots must hold
// well less snow than the reference screenshot (the intensity was lowered
// by a reload).
//
// Without -bg a pixel counts as snow when it is not near-black (Xvfb's
// default root background). The exit status is non-zero when the
// expectation is not met.
//
// Probe (probe.go) samples the overlay window and the root window while
// the machine is busy and counts the snow pixels in them:
//
//	verify probe -display :99.0 -window 0x400001 -bg 2060a0 -seconds 30 -out probe.csv
//
// Background window maps a plain full-screen window in a solid colour on the
// default screen and keeps it alive until SIGTERM or SIGINT. A compositor such
// as xcompmgr does not paint the root background, so the colour that has to
// show through the transparent overlay comes from a real window:
//
//	DISPLAY=:99 verify -bgwin 2060a0 &
package main

import (
	"errors"
	"flag"
	"fmt"
	"image/png"
	"os"
	"os/signal"
	"strconv"
	"syscall"
	"time"

	"github.com/zeyu-snowtale/SnowTale/linux/x11/internal/x11"
)

// Tolerances (sum over the three channels).
const (
	snowDiff   = 36 // difference from the background that counts as snow
	keptDiff   = 24 // difference still accepted as "background kept"
	changeDiff = 40 // difference between two shots that counts as change
	minSnow    = 60 // minimum number of snow pixels when snow is expected
	maxStray   = 8  // maximum number of stray pixels when none is expected
	stillDiff  = 6  // difference between shots below which a pixel counts as unchanged
)

type shot struct {
	w, h int
	px   []uint8 // RGB, 3 bytes per pixel
}

func load(path string) (shot, error) {
	f, err := os.Open(path)
	if err != nil {
		return shot{}, err
	}
	defer f.Close()
	m, err := png.Decode(f)
	if err != nil {
		return shot{}, err
	}
	b := m.Bounds()
	s := shot{w: b.Dx(), h: b.Dy(), px: make([]uint8, 0, b.Dx()*b.Dy()*3)}
	for y := b.Min.Y; y < b.Max.Y; y++ {
		for x := b.Min.X; x < b.Max.X; x++ {
			r, g, bl, _ := m.At(x, y).RGBA()
			s.px = append(s.px, uint8(r>>8), uint8(g>>8), uint8(bl>>8))
		}
	}
	return s, nil
}

func parseColour(s string) ([3]int, bool) {
	var c [3]int
	if len(s) != 6 {
		return c, false
	}
	for i := range c {
		v, err := strconv.ParseUint(s[i*2:i*2+2], 16, 8)
		if err != nil {
			return c, false
		}
		c[i] = int(v)
	}
	return c, true
}

// diff returns the sum of the absolute channel differences.
func diff(a, b []uint8) int {
	d := 0
	for i := 0; i < 3; i++ {
		if v := int(a[i]) - int(b[i]); v < 0 {
			d -= v
		} else {
			d += v
		}
	}
	return d
}

func nearBlack(p []uint8) bool { return p[0] < 50 && p[1] < 50 && p[2] < 50 }

// isSnow reports whether a pixel differs clearly from the background (or,
// without a background colour, is not near-black).
func isSnow(p []uint8, bgpx [3]uint8, hasBG bool) bool {
	if hasBG {
		return diff(p, bgpx[:]) > snowDiff
	}
	return !nearBlack(p)
}

// snowCount counts the snow pixels of a shot.
func snowCount(s shot, bgpx [3]uint8, hasBG bool) int {
	n := 0
	for i := 0; i+2 < len(s.px); i += 3 {
		if isSnow(s.px[i:i+3], bgpx, hasBG) {
			n++
		}
	}
	return n
}

// diffCountRegion counts the pixels that differ between two shots,
// optionally inside x,y,w,h (empty = the whole image).
func diffCountRegion(a, b shot, region string) int {
	x0, y0, w, h := 0, 0, a.w, a.h
	if region != "" {
		if n, err := fmt.Sscanf(region, "%d,%d,%d,%d", &x0, &y0, &w, &h); err != nil || n != 4 {
			fmt.Fprintln(os.Stderr, "verify: -region must be x,y,w,h")
			os.Exit(2)
		}
	}
	if a.w != b.w || a.h != b.h {
		return -1
	}
	n := 0
	for y := y0; y < y0+h && y < a.h; y++ {
		for x := x0; x < x0+w && x < a.w; x++ {
			i := (y*a.w + x) * 3
			if diff(a.px[i:i+3], b.px[i:i+3]) > changeDiff {
				n++
			}
		}
	}
	return n
}

// snowCountRegion counts the snow pixels inside one rectangle of a shot.
func snowCountRegion(s shot, bgpx [3]uint8, hasBG bool, x0, y0, w, h int) int {
	n := 0
	for y := y0; y < y0+h && y < s.h; y++ {
		if y < 0 {
			continue
		}
		for x := x0; x < x0+w && x < s.w; x++ {
			if x < 0 {
				continue
			}
			i := (y*s.w + x) * 3
			if isSnow(s.px[i:i+3], bgpx, hasBG) {
				n++
			}
		}
	}
	return n
}

func main() {
	if len(os.Args) > 1 && os.Args[1] == "probe" {
		if err := probe(os.Args[2:]); err != nil {
			fmt.Fprintln(os.Stderr, "verify:", err)
			os.Exit(1)
		}
		return
	}
	if len(os.Args) > 1 && os.Args[1] == "winlist" {
		if err := winlistProbe(os.Args[2:]); err != nil {
			fmt.Fprintln(os.Stderr, "verify:", err)
			os.Exit(1)
		}
		return
	}
	if len(os.Args) > 1 && os.Args[1] == "trayclick" {
		if err := trayclick(os.Args[2:]); err != nil {
			fmt.Fprintln(os.Stderr, "verify:", err)
			os.Exit(1)
		}
		return
	}
	if len(os.Args) > 1 && os.Args[1] == "winclose" {
		if err := winclose(os.Args[2:]); err != nil {
			fmt.Fprintln(os.Stderr, "verify:", err)
			os.Exit(1)
		}
		return
	}
	if len(os.Args) > 1 && os.Args[1] == "menutree" {
		if err := menutree(os.Args[2:]); err != nil {
			fmt.Fprintln(os.Stderr, "verify:", err)
			os.Exit(1)
		}
		return
	}
	flagA := flag.String("a", "", "first screenshot (PNG)")
	flagB := flag.String("b", "", "second screenshot, taken a moment later (PNG)")
	flagC := flag.String("c", "", "third screenshot, taken after -b (PNG)")
	flagBG := flag.String("bg", "", "expected background colour, RRGGBB")
	flagExpect := flag.String("expect", "snow", "snow or none")
	flagLabel := flag.String("label", "", "label for the report")
	flagRef := flag.String("ref", "", "reference screenshot with more snow (PNG)")
	flagMaxPct := flag.Int("max-pct", 0, "with -ref: at most this percentage of the reference's snow")
	flagCount := flag.String("count", "", "print the number of snow pixels of this PNG and exit")
	flagDiff := flag.String("diff", "", "with -count: print pixels differing between this PNG and -count")
	flagRegion := flag.String("region", "", "with -count: only inside x,y,w,h")
	flagBGWin := flag.String("bgwin", "", "show a full-screen window in RRGGBB and keep running")
	flag.Parse()
	if *flagBGWin != "" {
		if err := backgroundWindow(*flagBGWin); err != nil {
			fmt.Fprintln(os.Stderr, "verify:", err)
			os.Exit(1)
		}
		return
	}
	var bg [3]int
	hasBG := false
	if *flagBG != "" {
		if bg, hasBG = parseColour(*flagBG); !hasBG {
			fmt.Fprintln(os.Stderr, "verify: -bg must be RRGGBB")
			os.Exit(2)
		}
	}
	var bgpx [3]uint8
	if hasBG {
		bgpx = [3]uint8{uint8(bg[0]), uint8(bg[1]), uint8(bg[2])}
	}
	if *flagCount != "" {
		s, err := load(*flagCount)
		if err != nil {
			fmt.Fprintln(os.Stderr, "verify:", err)
			os.Exit(2)
		}
		if *flagDiff != "" {
			o, err := load(*flagDiff)
			if err != nil {
				fmt.Fprintln(os.Stderr, "verify:", err)
				os.Exit(2)
			}
			fmt.Println(diffCountRegion(s, o, *flagRegion))
			return
		}
		if *flagRegion != "" {
			var x, y, w, h int
			if n, err := fmt.Sscanf(*flagRegion, "%d,%d,%d,%d", &x, &y, &w, &h); err != nil || n != 4 {
				fmt.Fprintln(os.Stderr, "verify: -region must be x,y,w,h")
				os.Exit(2)
			}
			fmt.Println(snowCountRegion(s, bgpx, hasBG, x, y, w, h))
			return
		}
		fmt.Println(snowCount(s, bgpx, hasBG))
		return
	}
	if *flagA == "" || (*flagB == "" && (*flagC != "" || *flagRef != "")) {
		fmt.Fprintln(os.Stderr, "verify: -a is required, and -c and -ref need -b")
		os.Exit(2)
	}
	a, err := load(*flagA)
	if err != nil {
		fmt.Fprintln(os.Stderr, "verify:", err)
		os.Exit(2)
	}
	// Without -b the screenshot is judged on its own: snow means at least
	// minSnow snow pixels, none means at most maxStray.
	b := a
	if *flagB != "" {
		if b, err = load(*flagB); err != nil {
			fmt.Fprintln(os.Stderr, "verify:", err)
			os.Exit(2)
		}
		if a.w != b.w || a.h != b.h {
			fmt.Fprintf(os.Stderr, "verify: %s is %dx%d but %s is %dx%d\n", *flagA, a.w, a.h, *flagB, b.w, b.h)
			os.Exit(2)
		}
	}
	var c shot
	hasC := *flagC != ""
	if hasC {
		if c, err = load(*flagC); err != nil {
			fmt.Fprintln(os.Stderr, "verify:", err)
			os.Exit(2)
		}
		if c.w != a.w || c.h != a.h {
			fmt.Fprintf(os.Stderr, "verify: %s is %dx%d but %s is %dx%d\n", *flagC, c.w, c.h, *flagA, a.w, a.h)
			os.Exit(2)
		}
	}
	refSnow := 0
	if *flagRef != "" {
		r, err := load(*flagRef)
		if err != nil {
			fmt.Fprintln(os.Stderr, "verify:", err)
			os.Exit(2)
		}
		if r.w != a.w || r.h != a.h {
			fmt.Fprintf(os.Stderr, "verify: %s is %dx%d but %s is %dx%d\n", *flagRef, r.w, r.h, *flagA, a.w, a.h)
			os.Exit(2)
		}
		refSnow = snowCount(r, bgpx, hasBG)
	}

	snowA, snowB, kept, changed, stuck := 0, 0, 0, 0, 0
	for i := 0; i+2 < len(a.px); i += 3 {
		pa, pb := a.px[i:i+3], b.px[i:i+3]
		if diff(pa, pb) > changeDiff {
			changed++
		}
		sa, sb := isSnow(pa, bgpx, hasBG), isSnow(pb, bgpx, hasBG)
		if sa {
			snowA++
		}
		if sb {
			snowB++
		}
		if hasBG {
			if d := diff(pa, bgpx[:]); d <= keptDiff {
				kept++
			}
		}
		if hasC && sa && sb {
			pc := c.px[i : i+3]
			if isSnow(pc, bgpx, hasBG) && diff(pa, pb) <= stillDiff && diff(pb, pc) <= stillDiff {
				stuck++
			}
		}
	}
	total := a.w * a.h
	keptPct := 100.0
	if hasBG && total > 0 {
		keptPct = 100 * float64(kept) / float64(total)
	}

	ok := true
	switch *flagExpect {
	case "snow":
		ok = snowA >= minSnow
		if hasBG {
			ok = ok && keptPct >= 97
		}
		if hasC {
			ok = ok && stuck <= maxStray
		}
		if *flagB != "" {
			ok = ok && snowB >= minSnow && changed >= minSnow
		}
	case "none":
		ok = snowA <= maxStray
		if *flagB != "" {
			ok = ok && snowB <= maxStray && changed <= maxStray
		}
	}
	refPct := 0.0
	if *flagRef != "" && refSnow > 0 {
		refPct = 100 * float64(snowA) / float64(refSnow)
		if snowB > snowA {
			refPct = 100 * float64(snowB) / float64(refSnow)
		}
		if *flagMaxPct > 0 && refPct > float64(*flagMaxPct) {
			ok = false
		}
	}
	status := "通过"
	if !ok {
		status = "失败"
	}
	fmt.Printf("[%s] %s（%dx%d）：雪花像素 %d", status, *flagLabel, a.w, a.h, snowA)
	if *flagB != "" {
		fmt.Printf(" → %d，期间变化 %d", snowB, changed)
	}
	if hasBG {
		fmt.Printf("，背景保持 %.2f%%", keptPct)
	}
	if hasC {
		fmt.Printf("，停在原处的雪花像素 %d", stuck)
	}
	if *flagRef != "" {
		fmt.Printf("，雪量是参考图的 %.0f%%", refPct)
		if *flagMaxPct > 0 {
			fmt.Printf("（上限 %d%%）", *flagMaxPct)
		}
	}
	fmt.Println()
	if !ok {
		os.Exit(1)
	}
}

// backgroundWindow maps a plain, full-screen window in a solid colour on the
// default screen and keeps it (and its connection) alive until SIGTERM or
// SIGINT. A compositor such as xcompmgr does not paint the root background,
// so the colour seen "through" the snow overlay has to come from a real
// window underneath it.
func backgroundWindow(colour string) error {
	rgb, ok := parseColour(colour)
	if !ok {
		return errors.New("-bgwin must be RRGGBB")
	}
	c, err := x11.Connect("")
	if err != nil {
		return err
	}
	defer c.Close()
	c.OnError = func(e *x11.Error) {
		fmt.Fprintf(os.Stderr, "verify: X error: %v\n", e)
	}
	scr := &c.Setup.Screens[c.DefaultScreen()]
	// Translate the colour with the masks of the root visual.
	var rmask, gmask, bmask uint32
	for d := range scr.Depths {
		for _, v := range scr.Depths[d].Visuals {
			if v.ID == scr.RootVisual {
				rmask, gmask, bmask = v.RedMask, v.GreenMask, v.BlueMask
			}
		}
	}
	pixel := fillMask(rmask, rgb[0]) | fillMask(gmask, rgb[1]) | fillMask(bmask, rgb[2])
	win, err := c.NewID()
	if err != nil {
		return err
	}
	v := &x11.Values{}
	v.Set(x11.CWBackPixel, pixel)
	v.Set(x11.CWBorderPixel, pixel)
	v.Set(x11.CWEventMask, x11.EventMaskExposure|x11.EventMaskStructureNotify)
	if err := c.CreateWindow(win, scr.Root, 0, 0, 0, scr.Width, scr.Height, 0, x11.ClassInputOutput, 0, v); err != nil {
		return err
	}
	gc, err := c.NewID()
	if err != nil {
		return err
	}
	g := &x11.Values{}
	g.Set(x11.GCFunction, x11.GXcopy)
	g.Set(x11.GCForeground, pixel)
	g.Set(x11.GCGraphicsExposures, 0)
	if err := c.CreateGC(gc, win, g); err != nil {
		return err
	}
	full := []x11.Rect{{X: 0, Y: 0, Width: scr.Width, Height: scr.Height}}
	paint := func() error {
		// A redirected window is not cleared to its background by the
		// server: the colour has to be drawn explicitly.
		if err := c.PolyFillRectangle(win, gc, full); err != nil {
			return err
		}
		return c.Flush()
	}
	if err := paint(); err != nil {
		return err
	}
	if err := c.MapWindow(win); err != nil {
		return err
	}
	if err := c.Flush(); err != nil {
		return err
	}
	// A compositor only paints a window after it reported damage, and it
	// starts watching for damage when it sees the window mapped. So repaint
	// once more a moment later, and again whenever the window is exposed or
	// reconfigured.
	late := time.NewTimer(time.Second)
	defer late.Stop()
	sig := make(chan os.Signal, 1)
	signal.Notify(sig, syscall.SIGTERM, syscall.SIGINT)
	for {
		select {
		case <-sig:
			return nil
		case <-late.C:
			if err := paint(); err != nil {
				return err
			}
		case ev, ok := <-c.Events:
			if !ok {
				return errors.New("X 连接已关闭")
			}
			if ev.Type != x11.Expose && ev.Type != x11.ConfigureNotify {
				continue
			}
			if err := paint(); err != nil {
				return err
			}
		}
	}
}

// fillMask scales an 8-bit channel into the bits selected by mask, e.g.
// fillMask(0x00ff0000, 0x20) = 0x00200000.
func fillMask(mask uint32, value int) uint32 {
	all := mask
	shift := uint(0)
	for mask != 0 && mask&1 == 0 {
		mask >>= 1
		shift++
	}
	bits := uint(0)
	for mask&1 != 0 {
		mask >>= 1
		bits++
	}
	if bits == 0 || bits > 32 {
		return 0
	}
	scaled := uint32(value) * ((uint32(1) << bits) - 1) / 255
	return scaled << shift & all
}
