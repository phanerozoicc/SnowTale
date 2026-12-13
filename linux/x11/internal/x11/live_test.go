package x11

import (
	"os"
	"testing"
)

// TestLiveSetup connects to the X server named by SNOWTALE_LIVE_X (if set)
// and dumps the parsed setup, so it can be compared with xdpyinfo.
func TestLiveSetup(t *testing.T) {
	addr := os.Getenv("SNOWTALE_LIVE_X")
	if addr == "" {
		t.Skip("set SNOWTALE_LIVE_X to a display name to run")
	}
	c, err := Connect(addr)
	if err != nil {
		t.Fatal(err)
	}
	defer c.Close()
	s := c.Setup
	t.Logf("vendor=%q release=%d idBase=%#x idMask=%#x maxReq=%d bytes byteOrder=%d bitmapBitOrder=%d scanlineUnit=%d pad=%d",
		s.Vendor, s.Release, s.IDBase, s.IDMask, s.MaxReqLen, s.ImageByteOrder, s.BitmapBitOrder, s.ScanlinePadUnit, s.ScanlinePad)
	for _, f := range s.Formats {
		t.Logf("format depth=%d bpp=%d pad=%d", f.Depth, f.BPP, f.ScanlinePad)
	}
	for i, sc := range s.Screens {
		t.Logf("screen %d root=%#x visual=%#x %dx%d mm=%dx%d white=%#x black=%#x rootDepth=%d",
			i, sc.Root, sc.RootVisual, sc.Width, sc.Height, sc.WidthMM, sc.HeightMM, sc.White, sc.Black, sc.RootDepth)
		for _, d := range sc.Depths {
			t.Logf("  depth %d: %d visuals", d.Depth, len(d.Visuals))
		}
	}
	raw, err := c.roundTrip(newReq(99, 0).bytes())
	if err != nil {
		t.Fatal(err)
	}
	t.Logf("ListExtensions raw (%d bytes): % x", len(raw), raw)
	for _, name := range []string{"SHAPE", "RANDR", "MIT-SHM", "XFree86-Misc"} {
		e, ok, err := c.Extension(name)
		if err != nil {
			t.Fatal(err)
		}
		t.Logf("extension %s: ok=%v %v", name, ok, e)
	}
	exts, err := c.ListExtensions()
	if err != nil {
		t.Fatal(err)
	}
	t.Logf("extensions: %q", exts)
	if err := c.GetInputFocus(); err != nil {
		t.Fatal(err)
	}
}

// TestLiveWindow exercises the requests the overlay needs on a live server.
func TestLiveWindow(t *testing.T) {
	addr := os.Getenv("SNOWTALE_LIVE_X")
	if addr == "" {
		t.Skip("set SNOWTALE_LIVE_X to a display name to run")
	}
	c, err := Connect(addr)
	if err != nil {
		t.Fatal(err)
	}
	defer c.Close()
	var errs []*Error
	c.OnError = func(e *Error) { errs = append(errs, e) }
	root := c.Setup.Screens[0].Root
	win, err := c.NewID()
	if err != nil {
		t.Fatal(err)
	}
	v := &Values{}
	v.Set(CWOverrideRedirect, 1)
	if err := c.CreateWindow(win, root, 0, 10, 20, 64, 32, 0, ClassInputOutput, 0, v); err != nil {
		t.Fatal(err)
	}
	if err := c.GetInputFocus(); err != nil {
		t.Fatal(err)
	}
	for _, e := range errs {
		t.Errorf("async error: %s", e)
	}
	if kids, err := c.QueryTree(root); err != nil || len(kids) != 1 || kids[0] != win {
		t.Errorf("root children after CreateWindow = % x, %v; want [%#x]", kids, err, win)
	}
	if wm, err := c.InternAtom("WM_NAME"); err != nil || wm != 0x27 {
		t.Errorf("InternAtom(WM_NAME) = %#x, %v; want 0x27", wm, err)
	}
	// Shared memory.
	sv, err := c.ShmQueryVersion()
	if err != nil {
		t.Fatal(err)
	}
	t.Logf("shm version %d.%d sharedPixmaps=%v pixmapFormat=%d", sv.Major, sv.Minor, sv.SharedPixmaps, sv.PixmapFormat)
	m, err := NewSharedMem(4096)
	if err != nil {
		t.Logf("NewSharedMem: %v (non-fatal here)", err)
		return
	}
	seg, _ := c.NewID()
	if err := c.ShmAttach(seg, int32(m.ID), false); err != nil {
		t.Fatal(err)
	}
	pid, _ := c.NewID()
	gc, _ := c.NewID()
	if err := c.CreatePixmap(pid, root, 8, 8, c.Setup.Screens[0].RootDepth); err != nil {
		t.Fatal(err)
	}
	gv := &Values{}
	gv.Set(GCForeground, 0xffffffff)
	if err := c.CreateGC(gc, pid, gv); err != nil {
		t.Fatal(err)
	}
	for i := range m.Data {
		m.Data[i] = 0x40
	}
	if err := c.ShmPutImage(pid, gc, seg, 0, 8, 8, 0, 0, 8, 8, 0, 0, c.Setup.Screens[0].RootDepth, true); err != nil {
		t.Fatal(err)
	}
	if err := c.GetInputFocus(); err != nil {
		t.Fatal(err)
	}
	img, err := c.GetImage(pid, 0, 0, 8, 8, ^uint32(0))
	if err != nil {
		t.Fatal(err)
	}
	if img.Depth != c.Setup.Screens[0].RootDepth || img.Stride != 8*4 {
		t.Errorf("GetImage: depth %d stride %d, want %d and %d", img.Depth, img.Stride, c.Setup.Screens[0].RootDepth, 8*4)
	}
	t.Logf("pixmap pixel after ShmPutImage: % x errs=%d", img.Data[:4], len(errs))
	for _, e := range errs {
		t.Logf("async error: %s", e)
	}
	c.FreeGC(gc)
	c.FreePixmap(pid)
	c.ShmDetach(seg)
	m.Destroy()
}
