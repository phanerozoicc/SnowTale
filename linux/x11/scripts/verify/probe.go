package main

import (
	"bufio"
	"errors"
	"flag"
	"fmt"
	"io"
	"os"
	"os/signal"
	"sort"
	"strconv"
	"syscall"
	"time"

	"github.com/zeyu-snowtale/SnowTale/linux/x11/internal/x11"
)

// The probe mode samples the snow while the machine is busy and writes one
// CSV line per sample:
//
//	verify probe -display :99.0 -window 0x400001 -bg 2060a0 -seconds 30 [-every 300ms] [-out probe.csv]
//
//	t_ms,win_ms,win_px,win_px2,root_ms,root_px,root_px2,rt_ms
//
// Each sample reads the overlay window itself (win) and the root window,
// i.e. what the compositor put on screen (root), and counts the snow
// pixels in them; the order of the two captures alternates between
// samples. A count that comes out empty is measured again at once (*_px2,
// -1 otherwise): a blank that is still there a moment later is not just
// the X server being behind with its work. rt_ms is how long a trivial
// request took to be answered, which tells how far behind the server is.
// A failed capture is recorded as -1.
//
// The summary goes to standard output when -out is a file, and to standard
// error otherwise.
func probe(args []string) error {
	fs := flag.NewFlagSet("probe", flag.ContinueOnError)
	display := fs.String("display", "", "X display (default: $DISPLAY)")
	window := fs.String("window", "", "the overlay window, e.g. 0x400001")
	bgArg := fs.String("bg", "", "background colour behind the snow, RRGGBB")
	seconds := fs.Float64("seconds", 30, "how long to sample")
	every := fs.Duration("every", 300*time.Millisecond, "time between two samples")
	out := fs.String("out", "", "write the CSV lines to this file (default: standard output)")
	dump := fs.String("dump", "", "also write the first capture of the window to this file, raw")
	if err := fs.Parse(args); err != nil {
		return err
	}
	id, err := strconv.ParseUint(*window, 0, 32)
	if err != nil {
		return errors.New("-window must be a window id such as 0x400001")
	}
	var bgpx [3]uint8
	hasBG := false
	if *bgArg != "" {
		bg, ok := parseColour(*bgArg)
		if !ok {
			return errors.New("-bg must be RRGGBB")
		}
		bgpx, hasBG = [3]uint8{uint8(bg[0]), uint8(bg[1]), uint8(bg[2])}, true
	}

	c, err := x11.Connect(*display)
	if err != nil {
		return err
	}
	defer c.Close()
	scr := &c.Setup.Screens[c.DefaultScreen()]
	r, g, b := channelOffsets(scr)
	a := alphaOffset(scr)
	bpp := 4
	if f, ok := c.Setup.Format(scr.RootDepth); ok {
		bpp = int(f.BPP) / 8
	}
	stop := make(chan os.Signal, 1)
	signal.Notify(stop, syscall.SIGINT, syscall.SIGTERM)
	defer signal.Stop(stop)

	var csv io.Writer = os.Stdout
	summary := os.Stderr
	if *out != "" {
		file, err := os.Create(*out)
		if err != nil {
			return err
		}
		defer file.Close()
		csv, summary = file, os.Stdout
	}
	w := bufio.NewWriter(csv)
	fmt.Fprintln(w, "t_ms,win_ms,win_px,win_px2,root_ms,root_px,root_px2,rt_ms")

	win, root := uint32(id), scr.Root
	transparent := false // the overlay window has an alpha channel
	dumped := false
	capture := func(drawable uint32) (n int, ms float64, err error) {
		t := time.Now()
		img, err := c.GetImage(drawable, 0, 0, scr.Width, scr.Height, ^uint32(0))
		if err != nil {
			return -1, -1, err
		}
		kind := onRoot
		if drawable == win {
			transparent = img.Depth == 32
			if transparent {
				kind = insideAlphaWindow
			} else {
				kind = insideScreenWindow
			}
			if !dumped {
				dumped = true
				if err := dumpRaw(*dump, img); err != nil {
					return -1, -1, err
				}
			}
		}
		return countSnow(img, bpp, kind, r, g, b, a, bgpx, hasBG), float64(time.Since(t).Microseconds()) / 1000, nil
	}

	type sample struct {
		t                      time.Duration
		winMs, rootMs, rt      float64
		win, win2, root, root2 int
	}
	tick := time.NewTicker(*every)
	defer tick.Stop()
	deadline := time.NewTimer(time.Duration(*seconds * float64(time.Second)))
	defer deadline.Stop()
	start := time.Now()
	var rows []sample
	failed := 0
loop:
	for i := 0; ; i++ {
		select {
		case <-stop:
			break loop
		case <-deadline.C:
			break loop
		case <-tick.C:
		}
		s := sample{t: time.Since(start), win2: -1, root2: -1}
		t := time.Now()
		rtErr := c.GetInputFocus()
		s.rt = float64(time.Since(t).Microseconds()) / 1000
		first, second := win, root
		if i%2 == 1 {
			first, second = root, win
		}
		for _, d := range []uint32{first, second} {
			n, ms, err := capture(d)
			if err != nil || rtErr != nil {
				failed++
			}
			if d == win {
				s.win, s.winMs = n, ms
			} else {
				s.root, s.rootMs = n, ms
			}
		}
		if s.win >= 0 && s.win < minSnow {
			if n, _, err := capture(win); err == nil {
				s.win2 = n
			}
		}
		if s.root >= 0 && s.root < minSnow {
			if n, _, err := capture(root); err == nil {
				s.root2 = n
			}
		}
		fmt.Fprintf(w, "%.0f,%.1f,%d,%d,%.1f,%d,%d,%.1f\n",
			float64(s.t.Microseconds())/1000, s.winMs, s.win, s.win2, s.rootMs, s.root, s.root2, s.rt)
		rows = append(rows, s)
	}
	if err := w.Flush(); err != nil {
		return err
	}

	// Summary: the blanks a second capture confirmed, and when they were.
	var winAt, rootAt []float64
	var wins, roots []int
	winKept, rootKept, slowest := 0, 0, 0.0
	for _, s := range rows {
		if s.rt > slowest {
			slowest = s.rt
		}
		if s.win >= 0 {
			wins = append(wins, s.win)
		}
		if s.root >= 0 {
			roots = append(roots, s.root)
		}
		if s.win >= 0 && s.win < minSnow {
			winKept++
			if s.win2 < minSnow {
				winAt = append(winAt, s.t.Seconds())
			}
		}
		if s.root >= 0 && s.root < minSnow {
			rootKept++
			if s.root2 < minSnow {
				rootAt = append(rootAt, s.t.Seconds())
			}
		}
	}
	kind := ""
	if transparent {
		kind = "，32 位透明窗口"
	}
	fmt.Fprintf(summary, "采样 %d 次（%.0f 秒%s）：覆盖窗口空白 %d 次（补拍仍空白 %d 次），根窗口空白 %d 次（补拍仍空白 %d 次），读取失败 %d 次；服务器往返最慢 %.0f ms；雪花像素中位数 覆盖窗口 %d / 根窗口 %d\n",
		len(rows), time.Since(start).Seconds(), kind, winKept, len(winAt), rootKept, len(rootAt), failed, slowest, median(wins), median(roots))
	fmt.Fprintf(summary, "覆盖窗口空白时刻（秒）：%s\n", times(winAt))
	fmt.Fprintf(summary, "根窗口空白时刻（秒）：%s\n", times(rootAt))
	return nil
}

// What a capture shows decides how the snow pixels are told apart.
const (
	onRoot = iota
	insideAlphaWindow
	insideScreenWindow
)

// countSnow counts the snow pixels of img, a capture of kind.
//
// A 32-bit overlay window is transparent everywhere except for the snow:
// a pixel counts when any of its bytes is set. A window of the screen's
// depth shows the screen itself (XShape mode), where the snow is white: a
// pixel counts when all three channels are bright. A capture of the root
// window counts pixels that differ from the background colour by more than
// snowDiff; without a background colour nothing counts.
func countSnow(img *x11.Image, bpp, kind, r, g, b, a int, bgpx [3]uint8, hasBG bool) int {
	n := 0
	switch kind {
	case insideAlphaWindow:
		for i := 0; i+bpp <= len(img.Data); i += bpp {
			p := img.Data[i : i+bpp]
			if p[0]|p[1]|p[2] != 0 || a >= 0 && p[a] != 0 {
				n++
			}
		}
		return n
	case insideScreenWindow:
		for i := 0; i+bpp <= len(img.Data); i += bpp {
			p := img.Data[i : i+bpp]
			if p[r] >= 128 && p[g] >= 128 && p[b] >= 128 {
				n++
			}
		}
		return n
	}
	if !hasBG {
		return 0
	}
	for i := 0; i+bpp <= len(img.Data); i += bpp {
		p := img.Data[i : i+bpp]
		if diff([]uint8{p[r], p[g], p[b]}, bgpx[:]) > snowDiff {
			n++
		}
	}
	return n
}

// dumpRaw writes an image's pixels to a file, 4 bytes per pixel, and
// prints which of the four bytes carry data.
func dumpRaw(path string, img *x11.Image) error {
	if path == "" {
		return nil
	}
	var set [4]int
	colour, fourth, both := 0, 0, 0
	for i := 0; i+4 <= len(img.Data); i += 4 {
		p := img.Data[i : i+4]
		for k := range set {
			if p[k] != 0 {
				set[k]++
			}
		}
		switch c, f := p[0]|p[1]|p[2] != 0, p[3] != 0; {
		case c && f:
			both++
		case c:
			colour++
		case f:
			fourth++
		}
	}
	fmt.Printf("dump：%d 像素，四个字节位置上非 0 的像素数 %v；只有颜色非 0 的 %d，只有第 4 个字节非 0 的 %d，两者都非 0 的 %d\n",
		len(img.Data)/4, set, colour, fourth, both)
	return os.WriteFile(path, img.Data, 0o644)
}

// channelOffsets returns the byte index of the red, green and blue channel
// in a pixel of the screen's root visual.
func channelOffsets(scr *x11.Screen) (r, g, b int) {
	for d := range scr.Depths {
		for _, v := range scr.Depths[d].Visuals {
			if v.ID == scr.RootVisual {
				return byteOf(v.RedMask), byteOf(v.GreenMask), byteOf(v.BlueMask)
			}
		}
	}
	return 2, 1, 0 // the usual BGRX layout
}

// alphaOffset returns the byte index of the alpha channel in a pixel of
// the screen's 32-bit visual, or -1 when the screen has no such visual.
// With a visual that has no alpha it is the unused byte, which serves
// just as well to find the pixels an overlay drew.
func alphaOffset(scr *x11.Screen) int {
	for _, d := range scr.Depths {
		if d.Depth != 32 {
			continue
		}
		for _, v := range d.Visuals {
			if a := byteOf(^(v.RedMask | v.GreenMask | v.BlueMask)); a < 4 {
				return a
			}
		}
	}
	return -1
}

func byteOf(mask uint32) int {
	n := 0
	for mask != 0 && mask&0xff == 0 {
		mask >>= 8
		n++
	}
	return n
}

func median(v []int) int {
	if len(v) == 0 {
		return 0
	}
	sort.Ints(v)
	return v[len(v)/2]
}

// times lists the first few moments of a run of blanks.
func times(at []float64) string {
	const shown = 12
	s := ""
	for i, t := range at {
		if i == shown {
			s += " …"
			break
		}
		if i > 0 {
			s += " "
		}
		s += strconv.FormatFloat(t, 'f', 1, 64)
	}
	if s == "" {
		return "无"
	}
	return s
}
