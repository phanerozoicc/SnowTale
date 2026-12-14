package x11

import (
	"fmt"
	"sync"
	"testing"
)

// TestRequestSizes encodes every request the client can send and checks that
// the declared length matches the fields written: a buffer that is too short
// panics while encoding, one that is too long would desynchronise the
// server's request stream (the server would eat the start of the next
// request). No X server is needed: replies are synthesised.
func TestRequestSizes(t *testing.T) {
	c, stop := fakeConn()
	defer stop()

	var mu sync.Mutex
	bad := []string{}
	reqAudit = func(b []byte, slack int) {
		if slack > 3 {
			mu.Lock()
			bad = append(bad, fmt.Sprintf("opcode %d.%d: %d unused bytes", b[0], b[1], slack))
			mu.Unlock()
		}
	}
	defer func() { reqAudit = nil }()

	v1 := &Values{}
	v1.Set(CWOverrideRedirect, 1)
	v2 := &Values{}
	v2.Set(CWBackPixmap, 1)
	v2.Set(CWEventMask, 7)
	g := &Values{}
	g.Set(GCForeground, 1)
	rects := []Rect{{X: 1, Y: 2, Width: 3, Height: 4}, {X: 5, Y: 6, Width: 7, Height: 8}}
	img := &Image{Width: 3, Height: 2, Depth: 24, Stride: 12, Data: make([]byte, 24)}

	calls := []struct {
		name string
		fn   func()
	}{
		{"CreateWindow", func() { c.CreateWindow(1, 2, 0, 0, 0, 1, 1, 0, ClassInputOutput, 0, v2) }},
		{"ChangeWindowAttributes", func() { c.ChangeWindowAttributes(1, v2) }},
		{"DestroyWindow", func() { c.DestroyWindow(1) }},
		{"MapWindow", func() { c.MapWindow(1) }},
		{"UnmapWindow", func() { c.UnmapWindow(1) }},
		{"ConfigureWindow", func() { c.ConfigureWindow(1, CWX|CWY|CWWidth|CWHeight|CWStackMode, []uint32{1, 2, 3, 4, 0}) }},
		{"RaiseWindow", func() { c.RaiseWindow(1) }},
		{"GetGeometry", func() { c.GetGeometry(1) }},
		{"QueryTree", func() { c.QueryTree(1) }},
		{"InternAtom", func() { c.InternAtom("SOME_ATOM_NAME") }},
		{"LookupAtom", func() { c.LookupAtom("SOME_ATOM_NAME") }},
		{"GetProperty", func() { c.GetProperty(1, 2, AtomAny, 1024) }},
		{"TranslateCoordinates", func() { c.TranslateCoordinates(1, 2, 3, 4) }},
		{"ChangeProperty", func() { c.ChangeProperty(1, 2, AtomString, 8, []byte("abc")) }},
		{"GetSelectionOwner", func() { c.GetSelectionOwner(1) }},
		{"GetInputFocus", func() { c.GetInputFocus() }},
		{"QueryExtension", func() { c.QueryExtension("SHAPE") }},
		{"ListExtensions", func() { c.ListExtensions() }},
		{"CreatePixmap", func() { c.CreatePixmap(1, 2, 8, 8, 24) }},
		{"FreePixmap", func() { c.FreePixmap(1) }},
		{"CreateGC", func() { c.CreateGC(1, 2, g) }},
		{"ChangeGC", func() { c.ChangeGC(1, g) }},
		{"FreeGC", func() { c.FreeGC(1) }},
		{"CopyArea", func() { c.CopyArea(1, 2, 3, 0, 0, 0, 0, 8, 8) }},
		{"PolyFillRectangle", func() { c.PolyFillRectangle(1, 2, rects) }},
		{"PutImage", func() { c.PutImage(1, 2, 0, 0, img) }},
		{"GetImage", func() { c.GetImage(1, 0, 0, 8, 8, 0) }},
		{"ShapeQueryVersion", func() { c.ShapeQueryVersion() }},
		{"ShapeRectangles", func() { c.ShapeRectangles(1, ShapeBounding, ShapeSet, 0, 0, rects, ShapeUnsorted) }},
		{"ShapeSelectInput", func() { c.ShapeSelectInput(1, true) }},
		{"ShapeQueryExtents", func() { c.ShapeQueryExtents(1) }},
		{"ShapeGetRectangles", func() { c.ShapeGetRectangles(1, ShapeBounding) }},
		{"RandRQueryVersion", func() { c.RandRQueryVersion(1, 2) }},
		{"RandRSelectInput", func() { c.RandRSelectInput(1, 1) }},
		{"RandRGetScreenResources", func() { c.RandRGetScreenResources(1) }},
		{"RandRGetScreenResourcesCurrent", func() { c.RandRGetScreenResourcesCurrent(1) }},
		{"RandRGetOutputInfo", func() { c.RandRGetOutputInfo(1, 2) }},
		{"RandRGetCrtcInfo", func() { c.RandRGetCrtcInfo(1, 2) }},
		{"RandRGetOutputPrimary", func() { c.RandRGetOutputPrimary(1) }},
		{"ShmQueryVersion", func() { c.ShmQueryVersion() }},
		{"ShmAttach", func() { c.ShmAttach(1, 2, false) }},
		{"ShmDetach", func() { c.ShmDetach(1) }},
		{"ShmPutImage", func() { c.ShmPutImage(1, 2, 3, 0, 8, 8, 0, 0, 8, 8, 0, 0, 24, true) }},
		{"SaverQueryVersion", func() { c.SaverQueryVersion() }},
		{"SaverQueryInfo", func() { c.SaverQueryInfo(1) }},
		{"CompositeQueryVersion", func() { c.CompositeQueryVersion() }},
	}
	for _, call := range calls {
		mu.Lock()
		before := len(bad)
		mu.Unlock()
		func() {
			defer func() {
				if p := recover(); p != nil {
					mu.Lock()
					bad = append(bad, fmt.Sprintf("%s: panic while encoding: %v", call.name, p))
					mu.Unlock()
				}
			}()
			call.fn()
		}()
		mu.Lock()
		n := len(bad)
		mu.Unlock()
		if n > before {
			mu.Lock()
			bad[before] = call.name + ": " + bad[before]
			mu.Unlock()
		}
	}
	for _, b := range bad {
		t.Errorf("%s", b)
	}
	_ = v1
}
