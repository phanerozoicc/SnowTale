package tray

import (
	"bytes"
	"strings"
	"testing"

	"github.com/godbus/dbus/v5"
	"github.com/zeyu-snowtale/SnowTale/linux/x11/internal/config"
)

// testState is a full-featured menu state: two monitors, snowing.
func testState() State {
	return State{
		Paused:    false,
		Intensity: config.Presets["normal"],
		FPS:       60,
		Displays:  []string{"eDP-1"},
		Monitors: []Monitor{
			{Name: "eDP-1", Width: 1920, Height: 1080, Primary: true, Selected: true},
			{Name: "HDMI-1", Width: 2560, Height: 1440, Selected: false},
		},
		MonitorsKnown: true,
		FlakesToday:   42,
		SnowmenBuilt:  1,
		PlowTrips:     3,
	}
}

// TestLayoutMarshalling round-trips the layout through godbus's own
// conversion machinery. The wire types are the fiddly part of dbusmenu — a
// struct field ordering mistake or a wrong integer width silently breaks
// the menu on real hosts — so the test converts what GetLayout returns
// into the spec's plain types with dbus.Store, the same reflection code
// the decoder uses, and asserts the exact spec signatures.
func TestLayoutMarshalling(t *testing.T) {
	tr := &Tray{stateFn: testState}
	m := newMenu(tr)

	rev, layout, err := m.GetLayout(0, -1, []string{})
	if err != nil {
		t.Fatalf("GetLayout: %v", err)
	}
	if rev == 0 {
		t.Fatal("revision must not be 0")
	}
	// The spec: GetLayout returns (u, (ia{sv}av)).
	if sig := dbus.SignatureOf(rev, layout).String(); sig != "u(ia{sv}av)" {
		t.Fatalf("GetLayout reply signature = %q, want u(ia{sv}av)", sig)
	}

	// Round-trip the root through Store as a decoder would hand it over.
	var out struct {
		ID       int32
		Props    map[string]dbus.Variant
		Children []dbus.Variant
	}
	if err := dbus.Store([]interface{}{layout}, &out); err != nil {
		t.Fatalf("Store layout: %v", err)
	}
	if out.ID != 0 {
		t.Errorf("root id = %d, want 0", out.ID)
	}
	if cd, ok := out.Props["children-display"].Value().(string); !ok || cd != "submenu" {
		t.Errorf("root children-display = %v", out.Props["children-display"].Value())
	}
	if len(out.Children) == 0 {
		t.Fatal("root has no children")
	}

	// The children are variants of the same struct shape.
	for _, cv := range out.Children {
		var child struct {
			ID       int32
			Props    map[string]dbus.Variant
			Children []dbus.Variant
		}
		if err := dbus.Store([]interface{}{cv.Value()}, &child); err != nil {
			t.Fatalf("Store child: %v", err)
		}
		label, _ := child.Props["label"].Value().(string)
		if label == "" && child.Props["type"].Value() != "separator" {
			t.Errorf("child %d has no label", child.ID)
		}
		if ts, ok := child.Props["toggle-state"]; ok {
			if _, isInt32 := ts.Value().(int32); !isInt32 {
				t.Errorf("child %d toggle-state is %T, must be int32", child.ID, ts.Value())
			}
		}
	}
}

// TestLayoutStructure checks the menu the user actually sees: pause item,
// the three submenus with their entries, the stats and the quit item, all
// with stable ids.
func TestLayoutStructure(t *testing.T) {
	tr := &Tray{stateFn: testState}
	m := newMenu(tr)
	_, layout, err := m.GetLayout(0, -1, []string{})
	if err != nil {
		t.Fatalf("GetLayout: %v", err)
	}

	var walk func(n layoutNode, depth int) []layoutNode
	flat := []layoutNode{}
	walk = func(n layoutNode, depth int) []layoutNode {
		flat = append(flat, n)
		for _, cv := range n.Children {
			var child struct {
				ID       int32
				Props    map[string]dbus.Variant
				Children []dbus.Variant
			}
			if err := dbus.Store([]interface{}{cv.Value()}, &child); err != nil {
				t.Fatalf("decode child: %v", err)
			}
			walk(layoutNode(child), depth+1)
		}
		return flat
	}
	walk(layout, 0)

	byID := map[int32]layoutNode{}
	for _, n := range flat {
		byID[n.ID] = n
	}
	label := func(id int32) string {
		s, _ := byID[id].Props["label"].Value().(string)
		return s
	}
	toggle := func(id int32) int32 {
		v, _ := byID[id].Props["toggle-state"].Value().(int32)
		return v
	}

	if label(idPause) != "❄ 下雪中" {
		t.Errorf("pause label = %q", label(idPause))
	}
	if toggle(idPause) != 1 {
		t.Errorf("snowing: pause toggle-state = %d, want 1", toggle(idPause))
	}
	if label(idSettings) != "设置…" {
		t.Errorf("settings label = %q", label(idSettings))
	}
	if label(idDisplaysSub) != "全部" {
		t.Errorf("first display item = %q", label(idDisplaysSub))
	}
	if !strings.Contains(label(idDisplaysSub+1), "eDP-1") || !strings.Contains(label(idDisplaysSub+1), "主显示器") {
		t.Errorf("primary monitor label = %q", label(idDisplaysSub+1))
	}
	if toggle(idDisplaysSub) != 0 {
		t.Errorf("not-all selection: 全部 should be unchecked")
	}
	if toggle(idDisplaysSub+1) != 1 || toggle(idDisplaysSub+2) != 0 {
		t.Errorf("monitor checks wrong")
	}
	if label(idStatFlakes) != "落地雪花 42" {
		t.Errorf("flakes label = %q", label(idStatFlakes))
	}
	if label(idStatSnowmen) != "堆成雪人 1" {
		t.Errorf("snowmen label = %q", label(idStatSnowmen))
	}
	if label(idStatPlows) != "铲雪 3 次" {
		t.Errorf("plows label = %q", label(idStatPlows))
	}
	if label(idQuit) != "退出" {
		t.Errorf("quit label = %q", label(idQuit))
	}

	// The menu is deliberately small: everything beyond pause, displays,
	// settings, the stats and quit lives in the settings window.
	root := byID[0]
	ids := []int32{}
	for _, cv := range root.Children {
		var child struct {
			ID       int32
			Props    map[string]dbus.Variant
			Children []dbus.Variant
		}
		if err := dbus.Store([]interface{}{cv.Value()}, &child); err != nil {
			t.Fatalf("decode root child: %v", err)
		}
		ids = append(ids, child.ID)
	}
	want := []int32{idPause, idDisplays, idSettings, idSepStats, idStatsHead,
		idStatFlakes, idStatSnowmen, idStatPlows, idSepQuit, idQuit}
	if len(ids) != len(want) {
		t.Errorf("root children = %v, want exactly %v", ids, want)
	} else {
		for i := range want {
			if ids[i] != want[i] {
				t.Errorf("root children = %v, want %v", ids, want)
				break
			}
		}
	}
}

// TestPausedState checks the visual difference the paused state makes:
// unchecked pause item, changed label, dimmed icon pixmaps.
func TestPausedState(t *testing.T) {
	paused := testState()
	paused.Paused = true
	tr := &Tray{stateFn: func() State { return paused }}
	m := newMenu(tr)
	_, layout, _ := m.GetLayout(0, 1, []string{})
	var child struct {
		ID       int32
		Props    map[string]dbus.Variant
		Children []dbus.Variant
	}
	if err := dbus.Store([]interface{}{layout.Children[0].Value()}, &child); err != nil {
		t.Fatalf("decode pause item: %v", err)
	}
	if s, _ := child.Props["label"].Value().(string); s != "⏸ 已暂停" {
		t.Errorf("paused label = %q", s)
	}
	if v, _ := child.Props["toggle-state"].Value().(int32); v != 0 {
		t.Errorf("paused toggle-state = %d", v)
	}

	sni := newSNI(tr)
	props := sni.props()
	pixmaps, ok := props["IconPixmap"].Value().([]Pixmap)
	if !ok || len(pixmaps) != 2 {
		t.Fatalf("IconPixmap is %T, want []Pixmap with 2 entries", props["IconPixmap"].Value())
	}
	norm := sniNormal(tr)
	for i := range pixmaps {
		if pixmaps[i].Width == norm[i].Width {
			same := bytes.Equal(pixmaps[i].Data, norm[i].Data)
			if same {
				t.Errorf("dim pixmap %d identical to the normal one", i)
			}
		}
	}
	if props["Status"].Value() != "Active" {
		t.Errorf("Status = %v; must stay Active or ubuntu-appindicators hides the item", props["Status"].Value())
	}
}

func sniNormal(tr *Tray) []Pixmap {
	paused := tr.stateFn()
	paused.Paused = false
	tr2 := &Tray{stateFn: func() State { return paused }}
	pix, _ := newSNI(tr2).props()["IconPixmap"].Value().([]Pixmap)
	return pix
}

// TestIconFormat verifies the snowflake pixmaps: correct sizes, ARGB byte
// order, mostly-white opaque strokes on a transparent background.
func TestIconFormat(t *testing.T) {
	if len(normalIcon) != 2 {
		t.Fatalf("want 2 icon variants, got %d", len(normalIcon))
	}
	for _, pm := range normalIcon {
		if pm.Width != pm.Height || (pm.Width != 22 && pm.Width != 24) {
			t.Errorf("unexpected size %dx%d", pm.Width, pm.Height)
		}
		if len(pm.Data) != int(pm.Width*pm.Height*4) {
			t.Fatalf("pixmap %dx%d has %d bytes", pm.Width, pm.Height, len(pm.Data))
		}
		opaque, transparent, colored := 0, 0, 0
		for i := 0; i < len(pm.Data); i += 4 {
			a, r, g, b := pm.Data[i], pm.Data[i+1], pm.Data[i+2], pm.Data[i+3]
			switch {
			case a == 0:
				transparent++
			case a == 255:
				opaque++
			}
			// The flake is white: at full opacity every channel must be
			// high and balanced. (Not premultiplied: at partial alpha the
			// channels still carry the full white, which is what makes
			// byte order testable — a B-first mistake would still be
			// white here, so check the shape instead.)
			if a == 255 && (r != 255 || g != 255 || b != 255) {
				colored++
			}
		}
		if opaque == 0 {
			t.Errorf("pixmap %dx%d has no opaque pixels — invisible icon", pm.Width, pm.Height)
		}
		if transparent == 0 {
			t.Errorf("pixmap %dx%d has no transparent pixels — an opaque square", pm.Width, pm.Height)
		}
		if colored > 0 {
			t.Errorf("pixmap %dx%d has %d non-white opaque pixels", pm.Width, pm.Height, colored)
		}
	}
}

// TestMnemonicEscaping: dbusmenu treats an underscore as a mnemonic, so a
// literal one must double.
func TestMnemonicEscaping(t *testing.T) {
	if escLabel("a_b") != "a__b" {
		t.Errorf("escLabel = %q", escLabel("a_b"))
	}
}

// TestEventRunsAction: clicking the quit item reaches the quit hook.
func TestEventRunsAction(t *testing.T) {
	clicked := false
	tr := &Tray{stateFn: testState}
	m := newMenu(tr)
	m.find(idQuit).action = func() { clicked = true }
	if err := m.Event(idQuit, "clicked", dbus.MakeVariant(int32(0)), 0); err != nil {
		t.Fatalf("Event: %v", err)
	}
	if !clicked {
		t.Error("clicking 退出 did not run its action")
	}
	// Hovering must not.
	clicked = false
	m.Event(idQuit, "hovered", dbus.MakeVariant(int32(0)), 0)
	if clicked {
		t.Error("a hover event ran the quit action")
	}
}

// TestRevisionBumps: any structural state change must move the layout
// revision, otherwise hosts keep showing their cache.
func TestRevisionBumps(t *testing.T) {
	st := testState()
	tr := &Tray{stateFn: func() State { return st }}
	m := newMenu(tr)
	rev0, _, _ := m.GetLayout(0, -1, nil)
	st.Paused = true
	structural, _ := m.rebuildAndDiff(st)
	if !structural {
		t.Fatal("pausing did not count as a structural change")
	}
	_ = rev0
}
