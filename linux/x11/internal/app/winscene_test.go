package app

import (
	"testing"

	"github.com/zeyu-snowtale/SnowTale/linux/x11/internal/winlist"
)

// The window inventory arrives in global X11 coordinates (y down,
// topmost first); the scene wants monitor-relative y-up coordinates in
// the same front-to-back order, and only the windows that intersect the
// monitor at all.
func TestWindowsToSceneInfo(t *testing.T) {
	// Monitor at (1920, 0), 1920×1080.
	monX, monY, monW, monH := 1920.0, 0.0, 1920.0, 1080.0
	wins := []winlist.Window{
		{XID: 1, X: 2000, Y: 100, W: 800, H: 600, Onscreen: true},  // fully on the monitor
		{XID: 2, X: 3800, Y: 200, W: 400, H: 300, Onscreen: true},  // hanging off the right edge
		{XID: 3, X: 100, Y: 100, W: 800, H: 600, Onscreen: true},   // on the other monitor
		{XID: 4, X: 2000, Y: 2000, W: 400, H: 300, Onscreen: true}, // below the monitor
		{XID: 5, X: 2000, Y: 300, W: 400, H: 300, Onscreen: false}, // not on the workspace
	}
	infos := windowsToSceneInfo(wins, monX, monY, monW, monH)
	if len(infos) != 2 {
		t.Fatalf("kept %d windows, want 2", len(infos))
	}
	if infos[0].ID != 1 || infos[1].ID != 2 {
		t.Errorf("front-to-back order lost: %v, %v", infos[0].ID, infos[1].ID)
	}
	// Window 1: x 2000..2800 → 80..880 relative; y 100..700 down →
	// scene y (up from the bottom edge of a 1080-high monitor at y 0):
	// top edge at 1080-100=980, bottom edge at 1080-700=380.
	r := infos[0].Rect
	if r.MinX != 80 || r.MaxX != 880 {
		t.Errorf("x range: got %v..%v, want 80..880", r.MinX, r.MaxX)
	}
	if r.MinY != 380 || r.MaxY != 980 {
		t.Errorf("y range: got %v..%v, want 380..980", r.MinY, r.MaxY)
	}
	// Window 2 crosses the right edge but stays in the list.
	r = infos[1].Rect
	if r.MinX != 1880 || r.MaxX != 2280 {
		t.Errorf("overhanging x range: got %v..%v, want 1880..2280", r.MinX, r.MaxX)
	}
}

// A window on a vertically stacked monitor converts with the monitor's
// own y offset.
func TestWindowsToSceneInfoVertical(t *testing.T) {
	// Monitor at (0, 1080), 1920×1080 — directly below the primary.
	wins := []winlist.Window{
		{XID: 7, X: 100, Y: 1180, W: 600, H: 400, Onscreen: true},
	}
	infos := windowsToSceneInfo(wins, 0, 1080, 1920, 1080)
	if len(infos) != 1 {
		t.Fatalf("kept %d windows, want 1", len(infos))
	}
	r := infos[0].Rect
	// The window's top edge sits 100px below the monitor top → scene y 980.
	if r.MaxY != 980 || r.MinY != 580 {
		t.Errorf("y range: got %v..%v, want 580..980", r.MinY, r.MaxY)
	}
	if r.MinX != 100 || r.MaxX != 700 {
		t.Errorf("x range: got %v..%v, want 100..700", r.MinX, r.MaxX)
	}
}
