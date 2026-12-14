package app

import (
	"testing"

	"github.com/zeyu-snowtale/SnowTale/linux/x11/internal/winlist"
)

func TestDistributeWindows(t *testing.T) {
	mon := winlist.Rectangle{X: 1920, Y: 0, W: 1920, H: 1080}
	list := []winlist.Window{
		{XID: 1, X: 2000, Y: 100, W: 400, H: 300},                   // fully on the monitor
		{XID: 2, X: 100, Y: 100, W: 400, H: 300},                    // on the other monitor only
		{XID: 3, X: 1800, Y: 500, W: 400, H: 300},                   // straddling the border
		{XID: 4, X: 1920, Y: 0, W: 1920, H: 1080, Fullscreen: true}, // fullscreen, covers
		{XID: 5, X: 0, Y: 0, W: 10, H: 10, Fullscreen: true},        // fullscreen but elsewhere
	}
	out, fullscreen := distributeWindows(list, mon, nil)
	if len(out) != 3 || out[0].XID != 1 || out[1].XID != 3 || out[2].XID != 4 {
		t.Errorf("windows on the monitor = %v, want IDs [1 3 4]", out)
	}
	if !fullscreen {
		t.Error("window 4 covers the monitor while fullscreen: fullscreen must be true")
	}

	// Fullscreen flag without coverage does not count; neither does
	// coverage without the flag.
	plain := []winlist.Window{{XID: 6, X: 1920, Y: 0, W: 1920, H: 1080}}
	if _, fs := distributeWindows(plain, mon, nil); fs {
		t.Error("a non-fullscreen window covering the monitor must not hide the scene")
	}
	if _, fs := distributeWindows(list[4:], mon, nil); fs {
		t.Error("a fullscreen window on another monitor must not hide this one")
	}

	// The destination slice is reused, so nothing is allocated per second.
	dst := make([]winlist.Window, 0, 16)
	first, _ := distributeWindows(list, mon, dst)
	second, _ := distributeWindows(list, mon, first[:0])
	if &first[0] != &second[0] {
		t.Error("distributeWindows must reuse the destination slice")
	}
}
