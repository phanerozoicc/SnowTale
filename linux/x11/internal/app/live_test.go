package app

import (
	"os"
	"testing"

	"github.com/zeyu-snowtale/SnowTale/linux/x11/internal/x11"
)

// TestLiveRootLayout checks the pixel layout of every screen's root visual
// against a live server (set SNOWTALE_LIVE_X to run).
func TestLiveRootLayout(t *testing.T) {
	addr := os.Getenv("SNOWTALE_LIVE_X")
	if addr == "" {
		t.Skip("set SNOWTALE_LIVE_X to a display name to run")
	}
	c, err := x11.Connect(addr)
	if err != nil {
		t.Fatal(err)
	}
	defer c.Close()
	for i := range c.Setup.Screens {
		scr := &c.Setup.Screens[i]
		f, ok := c.Setup.Format(scr.RootDepth)
		t.Logf("screen %d: root=%#x depth=%d format=%+v ok=%v rootVisual=%#x formats=%v", i, scr.Root,
			scr.RootDepth, f, ok, scr.RootVisual, c.Setup.Formats)
		v := findVisual(scr, scr.RootVisual)
		if v == nil {
			for di := range scr.Depths {
				d := &scr.Depths[di]
				for vi := range d.Visuals {
					if vi < 3 || vi == len(d.Visuals)-1 {
						t.Logf("  depth %d visual %d: %+v", d.Depth, vi, d.Visuals[vi])
					}
				}
			}
			t.Fatalf("screen %d: root visual %#x not found", i, scr.RootVisual)
		}
		lay, ok := pixelLayout(v)
		t.Logf("  root visual: %+v layout=%+v ok=%v", *v, lay, ok)
		if _, err := rootLayout(scr, c.Setup); err != nil {
			t.Errorf("screen %d: rootLayout: %v", i, err)
		}
		av, alay, ok := argbVisual(scr, c.Setup)
		if ok {
			t.Logf("  argb visual: %#x layout=%+v", av.ID, alay)
		} else {
			t.Logf("  argb visual: none")
		}
	}
}

// TestLiveARGB exercises a 32-bit window on a live server: creation with its
// own colormap, clearing, socket PutImage and ShmPutImage at depth 32, and
// reads the pixels back (set SNOWTALE_LIVE_X to run).
func TestLiveARGB(t *testing.T) {
	addr := os.Getenv("SNOWTALE_LIVE_X")
	if addr == "" {
		t.Skip("set SNOWTALE_LIVE_X to a display name to run")
	}
	c, err := x11.Connect(addr)
	if err != nil {
		t.Fatal(err)
	}
	defer c.Close()
	c.OnError = func(e *x11.Error) {
		t.Logf("X error: %v (code=%d major=%d minor=%d value=%#x)", e, e.Code, e.Major, e.Minor, e.Value)
	}
	scr := &c.Setup.Screens[0]
	vis, _, ok := argbVisual(scr, c.Setup)
	if !ok {
		t.Skip("no 32-bit visual")
	}
	t.Logf("visual %#x masks r=%#x g=%#x b=%#x", vis.ID, vis.RedMask, vis.GreenMask, vis.BlueMask)
	cmap, _ := c.NewID()
	if err := c.CreateColormap(cmap, scr.Root, vis.ID, false); err != nil {
		t.Fatal(err)
	}
	win, _ := c.NewID()
	v := &x11.Values{}
	v.Set(x11.CWBackPixel, 0)
	v.Set(x11.CWBorderPixel, 0)
	v.Set(x11.CWOverrideRedirect, 1)
	v.Set(x11.CWColormap, cmap)
	if err := c.CreateWindow(win, scr.Root, 32, 0, 0, 64, 64, 0, x11.ClassInputOutput, vis.ID, v); err != nil {
		t.Fatal(err)
	}
	if err := c.MapWindow(win); err != nil {
		t.Fatal(err)
	}
	gc, _ := c.NewID()
	g := &x11.Values{}
	g.Set(x11.GCFunction, x11.GXcopy)
	if err := c.CreateGC(gc, win, g); err != nil {
		t.Fatal(err)
	}
	clear, _ := c.NewID()
	g = &x11.Values{}
	g.Set(x11.GCFunction, x11.GXclear)
	if err := c.CreateGC(clear, win, g); err != nil {
		t.Fatal(err)
	}
	c.PolyFillRectangle(win, clear, []x11.Rect{{X: 0, Y: 0, Width: 64, Height: 64}})
	c.GetInputFocus()
	img := make([]byte, 16*16*4)
	for i := range img {
		img[i] = 0xff // opaque white
	}
	if err := c.PutImage(win, gc, 8, 8, &x11.Image{Width: 16, Height: 16, Depth: 32, Data: img, Stride: 64}); err != nil {
		t.Fatal(err)
	}
	c.GetInputFocus()
	got, err := c.GetImage(win, 8, 8, 1, 1, ^uint32(0))
	if err != nil {
		t.Fatal(err)
	}
	t.Logf("after socket PutImage depth 32: % x", got.Data[:4])

	m, err := x11.NewSharedMem(64 * 1024)
	if err != nil {
		t.Fatal(err)
	}
	defer m.Destroy()
	seg, _ := c.NewID()
	if err := c.ShmAttach(seg, int32(m.ID), false); err != nil {
		t.Fatal(err)
	}
	copy(m.Data, img)
	c.ShmPutImage(win, gc, seg, 0, 16, 16, 0, 0, 16, 16, 32, 32, 32, true)
	c.GetInputFocus()
	got, err = c.GetImage(win, 32, 32, 1, 1, ^uint32(0))
	if err != nil {
		t.Fatal(err)
	}
	t.Logf("after ShmPutImage depth 32: % x", got.Data[:4])
	c.ShmPutImage(win, gc, seg, 0, 16, 16, 0, 0, 16, 16, 32, 32, 24, true)
	c.GetInputFocus()
	c.DestroyWindow(win)
	c.FreeGC(gc)
	c.FreeGC(clear)
	c.ShmDetach(seg)
	c.FreeColormap(cmap)
}
