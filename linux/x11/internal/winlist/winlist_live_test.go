package winlist

import (
	"encoding/binary"
	"os"
	"testing"

	"github.com/zeyu-snowtale/SnowTale/linux/x11/internal/x11"
)

// TestLivePoll runs the inventory against the real X server named by
// SNOWTALE_LIVE_X. The harness has no window manager, which is exactly the
// fallback path: the windows this test creates (with EWMH properties of its
// own) must come back in stacking order, the hidden one and the dock must
// not, and the geometry must be what the window was created with.
func TestLivePoll(t *testing.T) {
	addr := os.Getenv("SNOWTALE_LIVE_X")
	if addr == "" {
		t.Skip("set SNOWTALE_LIVE_X to a display name to run")
	}
	c, err := x11.Connect(addr)
	if err != nil {
		t.Fatal(err)
	}
	defer c.Close()
	if len(c.Setup.Screens) == 0 {
		t.Fatal("the server has no screens")
	}
	scr := &c.Setup.Screens[0]

	at, err := Atoms(c)
	if err != nil {
		t.Fatal(err)
	}
	// The dock type is not among the atoms the poll itself uses; intern it
	// explicitly for the test window.
	if at["_NET_WM_WINDOW_TYPE_DOCK"], err = c.InternAtom("_NET_WM_WINDOW_TYPE_DOCK"); err != nil {
		t.Fatal(err)
	}
	setAtoms := func(win, prop uint32, vals ...uint32) {
		data := make([]byte, 4*len(vals))
		for i, v := range vals {
			binary.LittleEndian.PutUint32(data[4*i:], v)
		}
		if err := c.ChangeProperty(win, prop, x11.AtomAtom, 32, data); err != nil {
			t.Fatal(err)
		}
	}
	mk := func(x, y, w, h int) uint32 {
		win, err := c.NewID()
		if err != nil {
			t.Fatal(err)
		}
		v := &x11.Values{}
		v.Set(x11.CWBackPixel, 0)
		if err := c.CreateWindow(win, scr.Root, 0, int16(x), int16(y), uint16(w), uint16(h), 0,
			x11.ClassInputOutput, 0, v); err != nil {
			t.Fatal(err)
		}
		return win
	}

	// A: plain normal window at a known position. B: above A. Hidden: state
	// HIDDEN (what a minimized window carries). Dock: a window type the
	// inventory must drop. Full: covers the whole screen and is fullscreen.
	// They are created in the order they must stack (bottom first): window
	// creation order decides the initial stacking, mapping does not restack.
	a := mk(100, 120, 300, 200)
	setAtoms(a, at["_NET_WM_WINDOW_TYPE"], at["_NET_WM_WINDOW_TYPE_NORMAL"])
	hidden := mk(50, 50, 100, 80)
	setAtoms(hidden, at["_NET_WM_WINDOW_TYPE"], at["_NET_WM_WINDOW_TYPE_NORMAL"])
	setAtoms(hidden, at["_NET_WM_STATE"], at["_NET_WM_STATE_HIDDEN"])
	dock := mk(600, 10, 80, 40)
	setAtoms(dock, at["_NET_WM_WINDOW_TYPE"], at["_NET_WM_WINDOW_TYPE_DOCK"])
	full := mk(0, 0, int(scr.Width), int(scr.Height))
	setAtoms(full, at["_NET_WM_WINDOW_TYPE"], at["_NET_WM_WINDOW_TYPE_NORMAL"])
	setAtoms(full, at["_NET_WM_STATE"], at["_NET_WM_STATE_FULLSCREEN"])
	b := mk(450, 300, 150, 100)
	setAtoms(b, at["_NET_WM_WINDOW_TYPE"], at["_NET_WM_WINDOW_TYPE_NORMAL"])

	// Map in stacking order, bottom first, and raise every window as it is
	// mapped: the protocol leaves the initial stacking of a created window
	// to the server, so the explicit raise is what makes the order certain
	// on every server.
	for _, win := range []uint32{a, hidden, dock, full, b} {
		if err := c.MapWindow(win); err != nil {
			t.Fatal(err)
		}
		if err := c.RaiseWindow(win); err != nil {
			t.Fatal(err)
		}
	}
	if err := c.GetInputFocus(); err != nil { // barrier: everything reached the server
		t.Fatal(err)
	}
	defer func() {
		for _, win := range []uint32{a, b, hidden, dock, full} {
			c.DestroyWindow(win)
		}
		c.Flush()
	}()

	list, err := Poll(c, scr.Root)
	if err != nil {
		t.Fatal(err)
	}
	byID := map[uint32]Window{}
	order := []uint32{}
	for _, w := range list {
		byID[w.XID] = w
		order = append(order, w.XID)
	}
	for _, win := range []uint32{hidden, dock} {
		if _, found := byID[win]; found {
			t.Errorf("window %#x must not be in the inventory", win)
		}
	}
	wa, ok := byID[a]
	if !ok {
		t.Fatalf("window A is missing from the inventory: %+v", list)
	}
	if wa.X != 100 || wa.Y != 120 || wa.W != 300 || wa.H != 200 {
		t.Errorf("geometry of A = %+v, want {X:100 Y:120 W:300 H:200}", wa)
	}
	if !wa.Onscreen {
		t.Error("window A must be onscreen")
	}
	if wa.Fullscreen {
		t.Error("window A must not be fullscreen")
	}
	wf, ok := byID[full]
	if !ok {
		t.Fatal("the fullscreen window is missing from the inventory")
	}
	if !wf.Fullscreen {
		t.Error("the fullscreen window must carry the fullscreen flag")
	}
	// Stacking: of our visible windows b is above full, full above a. Other
	// clients may interleave, so only the relative order counts.
	idx := map[uint32]int{}
	for i, xid := range order {
		idx[xid] = i
	}
	if !(idx[b] < idx[full] && idx[full] < idx[a]) {
		t.Errorf("stacking order of visible windows = %v, want b(%#x) above full(%#x) above a(%#x); inventory: %+v",
			order, b, full, a, list)
	}
	// With no window manager the poll is allowed to use the QueryTree
	// fallback: whatever the path, the second call must answer the same.
	again, err := Poll(c, scr.Root)
	if err != nil {
		t.Fatal(err)
	}
	if len(again) != len(list) {
		t.Errorf("second poll returned %d windows, first %d", len(again), len(list))
	}
}
