package winlist

import (
	"encoding/binary"
	"testing"

	"github.com/zeyu-snowtale/SnowTale/linux/x11/internal/x11"
)

// prop32 builds a format-32 property out of uint32 elements.
func prop32(vals ...uint32) *x11.Property {
	p := &x11.Property{Format: 32, Data: make([]byte, 4*len(vals))}
	for i, v := range vals {
		binary.LittleEndian.PutUint32(p.Data[4*i:], v)
	}
	return p
}

// testAtoms are atoms with the values a small server would hand out.
func testAtoms() *atoms {
	a := &atoms{}
	for i, n := range atomNames {
		*n.dst(a) = uint32(100 + i)
	}
	return a
}

func TestAtomList(t *testing.T) {
	l := atomList(prop32(5, 6, 7))
	if len(l) != 3 || l[0] != 5 || l[1] != 6 || l[2] != 7 {
		t.Errorf("atomList = %v, want [5 6 7]", l)
	}
	if got := atomList(nil); got != nil {
		t.Errorf("atomList(nil) = %v, want nil", got)
	}
	// Wrong format (a string is format 8) yields nothing.
	if got := atomList(&x11.Property{Format: 8, Data: []byte("abcd")}); got != nil {
		t.Errorf("atomList(format 8) = %v, want nil", got)
	}
	// A trailing partial element is dropped.
	p := prop32(9)
	p.Data = append(p.Data, 1, 2)
	if got := atomList(p); len(got) != 1 || got[0] != 9 {
		t.Errorf("atomList(padded) = %v, want [9]", got)
	}
}

func TestWMVisible(t *testing.T) {
	a := testAtoms()
	cases := []struct {
		name         string
		state, types []uint32
		desktop      uint32
		hasDesktop   bool
		current      uint32
		class        string
		want         bool
	}{
		{"normal window", nil, []uint32{a.typeNormal}, 0, true, 0, "xterm", true},
		{"dialog", nil, []uint32{a.typeDialog}, 0, true, 0, "xterm", true},
		{"utility", nil, []uint32{a.typeUtility}, 0, true, 0, "xterm", true},
		{"no properties at all (bare server)", nil, nil, 0, false, 0, "", true},
		{"hidden (minimized)", []uint32{a.stateHidden}, []uint32{a.typeNormal}, 0, true, 0, "xterm", false},
		{"fullscreen stays visible", []uint32{a.stateFullscreen}, []uint32{a.typeNormal}, 0, true, 0, "xterm", true},
		{"fullscreen and hidden is out", []uint32{a.stateFullscreen, a.stateHidden}, []uint32{a.typeNormal}, 0, true, 0, "xterm", false},
		{"dock", nil, []uint32{999}, 0, true, 0, "plank", false},
		{"desktop window", nil, []uint32{998}, 0, true, 0, "nautilus", false},
		{"one of several types is normal", nil, []uint32{999, a.typeNormal}, 0, true, 0, "xterm", true},
		{"other workspace", nil, []uint32{a.typeNormal}, 1, true, 0, "xterm", false},
		{"current workspace 1", nil, []uint32{a.typeNormal}, 1, true, 1, "xterm", true},
		{"on all workspaces", nil, []uint32{a.typeNormal}, wmDesktopAll, true, 3, "xterm", true},
		{"no desktop property counts as current", nil, []uint32{a.typeNormal}, 0, false, 2, "xterm", true},
		{"own overlay by class", nil, nil, 0, false, 0, "snowtale\x00SnowTale\x00", false},
		{"own overlay capitalised", nil, nil, 0, false, 0, "SnowTale", false},
		{"class merely containing the letters", nil, nil, 0, false, 0, "snowtale2", false},
	}
	for _, tc := range cases {
		got := wmVisible(tc.state, tc.types, tc.desktop, tc.hasDesktop, tc.current, a, tc.class)
		if got != tc.want {
			t.Errorf("%s: wmVisible = %v, want %v", tc.name, got, tc.want)
		}
	}
}

func TestRectGeometry(t *testing.T) {
	mon := Rectangle{1920, 0, 1920, 1080}
	if !mon.Overlaps(Rectangle{2000, 100, 10, 10}) {
		t.Error("monitor must overlap a rectangle inside it")
	}
	if mon.Overlaps(Rectangle{0, 0, 1919, 1080}) {
		t.Error("rectangle ending at x=1919 must not overlap a monitor starting at 1920")
	}
	if !mon.Covers(Rectangle{1920, 0, 1920, 1080}) {
		t.Error("a monitor covers itself")
	}
	if mon.Covers(Rectangle{1919, 0, 1920, 1080}) {
		t.Error("a monitor does not cover a rectangle reaching one pixel outside")
	}
	w := Window{X: 5, Y: 6, W: 7, H: 8}
	if r := w.Rect(); r != (Rectangle{5, 6, 7, 8}) {
		t.Errorf("Window.Rect = %v", r)
	}
	// Touching edges do not overlap.
	if (Rectangle{0, 0, 10, 10}).Overlaps(Rectangle{10, 0, 10, 10}) {
		t.Error("rectangles sharing only an edge do not overlap")
	}
}

func TestU32Prop(t *testing.T) {
	v, ok := u32Prop(prop32(3))
	if !ok || v != 3 {
		t.Errorf("u32Prop = %d, %v; want 3, true", v, ok)
	}
	if _, ok := u32Prop(nil); ok {
		t.Error("u32Prop(nil) must be false")
	}
	if _, ok := u32Prop(&x11.Property{Format: 8, Data: []byte("abcd")}); ok {
		t.Error("u32Prop(format 8) must be false")
	}
	if _, ok := u32Prop(&x11.Property{Format: 32}); ok {
		t.Error("u32Prop(empty) must be false")
	}
}
