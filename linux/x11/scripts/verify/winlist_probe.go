package main

import (
	"encoding/binary"
	"flag"
	"fmt"
	"os"

	"github.com/zeyu-snowtale/SnowTale/linux/x11/internal/winlist"
	"github.com/zeyu-snowtale/SnowTale/linux/x11/internal/x11"
)

// The winlist mode exercises the window inventory against a live server:
//
//	verify winlist -display :99 [-screen 0] [-setup]
//
// Without -setup it prints the inventory of the chosen screen, one line per
// window in stacking order (topmost first). With -setup it first creates
// windows of its own — two normal ones at known positions, one marked
// hidden, one typed as a dock and one fullscreen one — and then checks the
// inventory against what it created: the inventory must list the normal and
// fullscreen windows at their exact geometry and in stacking order, and
// must not list the hidden window or the dock. The exit status is non-zero
// when any of that does not hold, which makes the mode a self-checking
// probe on servers without a window manager (bare Xvfb), where the
// inventory falls back to the root's children.
func winlistProbe(args []string) error {
	fs := flag.NewFlagSet("winlist", flag.ContinueOnError)
	display := fs.String("display", "", "X display (default: $DISPLAY)")
	screen := fs.Int("screen", -1, "screen number (default: all screens)")
	setup := fs.Bool("setup", false, "create test windows and check the inventory against them")
	if err := fs.Parse(args); err != nil {
		return err
	}

	c, err := x11.Connect(*display)
	if err != nil {
		return err
	}
	defer c.Close()

	screens := []int{}
	if *screen >= 0 {
		if *screen >= len(c.Setup.Screens) {
			return fmt.Errorf("server has %d screens, no screen %d", len(c.Setup.Screens), *screen)
		}
		screens = append(screens, *screen)
	} else {
		for i := range c.Setup.Screens {
			screens = append(screens, i)
		}
	}

	if *setup {
		return winlistSelfCheck(c, screens[0])
	}

	failed := false
	for _, i := range screens {
		scr := &c.Setup.Screens[i]
		list, err := winlist.Poll(c, scr.Root)
		if err != nil {
			fmt.Fprintf(os.Stderr, "screen %d: %v\n", i, err)
			failed = true
			continue
		}
		fmt.Printf("screen %d（%dx%d）：%d 个可见窗口，从顶到底：\n", i, scr.Width, scr.Height, len(list))
		for _, w := range list {
			fs := ""
			if w.Fullscreen {
				fs = "  全屏"
			}
			fmt.Printf("  %#x  %d,%d  %dx%d%s\n", w.XID, w.X, w.Y, w.W, w.H, fs)
		}
	}
	if failed {
		return fmt.Errorf("至少一个屏幕的窗口清单读取失败")
	}
	return nil
}

// probeWin is one window the self-check creates, with what it must look
// like in the inventory.
type probeWin struct {
	name       string
	x, y, w, h int
	state      []uint32 // extra _NET_WM_STATE atoms
	typ        uint32   // _NET_WM_WINDOW_TYPE value
	listed     bool     // the inventory must report it
	fullscreen bool     // the inventory must flag it as fullscreen
	xid        uint32
}

func winlistSelfCheck(c *x11.Conn, screen int) error {
	scr := &c.Setup.Screens[screen]
	at, err := winlist.Atoms(c)
	if err != nil {
		return err
	}
	dock, err := c.InternAtom("_NET_WM_WINDOW_TYPE_DOCK")
	if err != nil {
		return err
	}

	setAtoms := func(win, prop uint32, vals ...uint32) error {
		data := make([]byte, 4*len(vals))
		for i, v := range vals {
			binary.LittleEndian.PutUint32(data[4*i:], v)
		}
		return c.ChangeProperty(win, prop, x11.AtomAtom, 32, data)
	}

	wins := []*probeWin{
		{name: "alpha", x: 100, y: 120, w: 300, h: 200, typ: at["_NET_WM_WINDOW_TYPE_NORMAL"], listed: true},
		{name: "hidden", x: 50, y: 50, w: 100, h: 80, typ: at["_NET_WM_WINDOW_TYPE_NORMAL"],
			state: []uint32{at["_NET_WM_STATE_HIDDEN"]}},
		{name: "dock", x: 600, y: 10, w: 80, h: 40, typ: dock},
		{name: "fullscreen", x: 0, y: 0, w: int(scr.Width), h: int(scr.Height),
			typ: at["_NET_WM_WINDOW_TYPE_NORMAL"], state: []uint32{at["_NET_WM_STATE_FULLSCREEN"]},
			listed: true, fullscreen: true},
		{name: "beta", x: 450, y: 300, w: 150, h: 100, typ: at["_NET_WM_WINDOW_TYPE_NORMAL"], listed: true},
	}
	for _, pw := range wins {
		win, err := c.NewID()
		if err != nil {
			return err
		}
		pw.xid = win
		v := &x11.Values{}
		v.Set(x11.CWBackPixel, 0)
		if err := c.CreateWindow(win, scr.Root, 0, int16(pw.x), int16(pw.y), uint16(pw.w), uint16(pw.h), 0,
			x11.ClassInputOutput, 0, v); err != nil {
			return err
		}
		if err := setAtoms(win, at["_NET_WM_WINDOW_TYPE"], pw.typ); err != nil {
			return err
		}
		if len(pw.state) > 0 {
			if err := setAtoms(win, at["_NET_WM_STATE"], pw.state...); err != nil {
				return err
			}
		}
	}
	// Map in slice order and raise every window as it is mapped: the
	// protocol leaves the initial stacking of a created window to the
	// server, so the explicit raise is what makes beta end up topmost and
	// alpha bottommost on every server.
	for _, pw := range wins {
		if err := c.MapWindow(pw.xid); err != nil {
			return err
		}
		if err := c.RaiseWindow(pw.xid); err != nil {
			return err
		}
	}
	if err := c.GetInputFocus(); err != nil {
		return err
	}
	defer func() {
		for _, pw := range wins {
			c.DestroyWindow(pw.xid)
		}
		c.Flush()
	}()

	list, err := winlist.Poll(c, scr.Root)
	if err != nil {
		return err
	}
	fmt.Printf("screen %d（%dx%d）：%d 个可见窗口，从顶到底：\n", screen, scr.Width, scr.Height, len(list))
	names := map[uint32]string{}
	wantIdx := map[uint32]int{}
	for i, pw := range wins {
		names[pw.xid] = pw.name
		wantIdx[pw.xid] = i
	}
	byID := map[uint32]winlist.Window{}
	gotIdx := map[uint32]int{}
	for i, w := range list {
		byID[w.XID] = w
		gotIdx[w.XID] = i
		name := names[w.XID]
		if name == "" {
			name = "外部窗口"
		}
		fstr := ""
		if w.Fullscreen {
			fstr = "  全屏"
		}
		fmt.Printf("  %#x  %-10s %d,%d  %dx%d%s\n", w.XID, name, w.X, w.Y, w.W, w.H, fstr)
	}

	problems := []string{}
	for _, pw := range wins {
		w, found := byID[pw.xid]
		if !pw.listed {
			if found {
				problems = append(problems, fmt.Sprintf("%s：不该出现在清单里（hidden/dock 类型）", pw.name))
			}
			continue
		}
		if !found {
			problems = append(problems, fmt.Sprintf("%s：清单里找不到", pw.name))
			continue
		}
		if w.X != pw.x || w.Y != pw.y || w.W != pw.w || w.H != pw.h {
			problems = append(problems, fmt.Sprintf("%s：几何 %d,%d %dx%d，期望 %d,%d %dx%d",
				pw.name, w.X, w.Y, w.W, w.H, pw.x, pw.y, pw.w, pw.h))
		}
		if !w.Onscreen {
			problems = append(problems, fmt.Sprintf("%s：Onscreen 是 false", pw.name))
		}
		if w.Fullscreen != pw.fullscreen {
			problems = append(problems, fmt.Sprintf("%s：fullscreen = %v，期望 %v", pw.name, w.Fullscreen, pw.fullscreen))
		}
	}
	// Stacking: the later a probe window was mapped the higher it sits.
	var visible []*probeWin
	for _, pw := range wins {
		if pw.listed {
			visible = append(visible, pw)
		}
	}
	for i := 0; i+1 < len(visible); i++ {
		lower, higher := visible[i], visible[i+1]
		li, lok := gotIdx[lower.xid]
		hi, hok := gotIdx[higher.xid]
		if lok && hok && li <= hi {
			problems = append(problems, fmt.Sprintf("叠放顺序：%s（%d）应该在 %s（%d）之下",
				lower.name, li, higher.name, hi))
		}
	}

	if len(problems) > 0 {
		for _, p := range problems {
			fmt.Printf("  [失败] %s\n", p)
		}
		return fmt.Errorf("窗口清单自检未通过（%d 个问题）", len(problems))
	}
	fmt.Println("窗口清单自检通过：几何、类型过滤、hidden 过滤、全屏标记、叠放顺序全部正确")
	return nil
}
