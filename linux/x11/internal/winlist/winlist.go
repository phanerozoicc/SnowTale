// Package winlist inventories the visible top-level windows of an X screen:
// where they are, in which order they are stacked and which of them are
// fullscreen. The snow scene uses the list to pile snow on the windows and
// to hide them when one of them takes the whole monitor.
//
// The data comes from the window manager's EWMH properties when they exist
// (_NET_CLIENT_LIST_STACKING, _NET_WM_STATE, _NET_WM_DESKTOP, …). On a bare
// X server without a window manager every atom is missing; the fallbacks
// then treat every window as a normal window on the current workspace and
// the children of the root window stand in for the client list.
package winlist

import (
	"encoding/binary"
	"errors"
	"strings"
	"sync"

	"github.com/zeyu-snowtale/SnowTale/linux/x11/internal/x11"
)

// Window is one visible top-level client window, global X11 coordinates
// (y down).
type Window struct {
	XID        uint32
	X, Y, W, H int
	// Onscreen reports that the window is on the current workspace, not
	// minimized and not the overlay itself. Windows that fail any of these
	// are filtered out of the list, so in the result every entry is true;
	// the field exists so callers never have to redo the check.
	Onscreen bool
	// Fullscreen reports that the window carries _NET_WM_STATE_FULLSCREEN.
	Fullscreen bool
}

// Rectangle is an axis-aligned area in global X11 coordinates, used for
// monitor arithmetic. The geometry of a Window converts directly.
type Rectangle struct {
	X, Y, W, H int
}

// Rect returns the window's area.
func (w Window) Rect() Rectangle {
	return Rectangle{w.X, w.Y, w.W, w.H}
}

// Overlaps reports whether the two areas share at least one pixel.
func (r Rectangle) Overlaps(o Rectangle) bool {
	return r.X < o.X+o.W && o.X < r.X+r.W && r.Y < o.Y+o.H && o.Y < r.Y+r.H
}

// Covers reports whether r contains o entirely.
func (r Rectangle) Covers(o Rectangle) bool {
	return r.X <= o.X && r.Y <= o.Y && r.X+r.W >= o.X+o.W && r.Y+r.H >= o.Y+o.H
}

// wmDesktopAll is the _NET_WM_DESKTOP value of windows shown on every
// workspace.
const wmDesktopAll = 0xFFFFFFFF

// atoms are the EWMH atoms of one connection, interned once.
type atoms struct {
	clientListStacking uint32
	currentDesktop     uint32
	wmState            uint32
	stateHidden        uint32
	stateFullscreen    uint32
	wmDesktop          uint32
	windowType         uint32
	typeNormal         uint32
	typeDialog         uint32
	typeUtility        uint32
	frameExtents       uint32
	wmClass            uint32
}

var atomNames = []struct {
	dst  func(a *atoms) *uint32
	name string
}{
	{func(a *atoms) *uint32 { return &a.clientListStacking }, "_NET_CLIENT_LIST_STACKING"},
	{func(a *atoms) *uint32 { return &a.currentDesktop }, "_NET_CURRENT_DESKTOP"},
	{func(a *atoms) *uint32 { return &a.wmState }, "_NET_WM_STATE"},
	{func(a *atoms) *uint32 { return &a.stateHidden }, "_NET_WM_STATE_HIDDEN"},
	{func(a *atoms) *uint32 { return &a.stateFullscreen }, "_NET_WM_STATE_FULLSCREEN"},
	{func(a *atoms) *uint32 { return &a.wmDesktop }, "_NET_WM_DESKTOP"},
	{func(a *atoms) *uint32 { return &a.windowType }, "_NET_WM_WINDOW_TYPE"},
	{func(a *atoms) *uint32 { return &a.typeNormal }, "_NET_WM_WINDOW_TYPE_NORMAL"},
	{func(a *atoms) *uint32 { return &a.typeDialog }, "_NET_WM_WINDOW_TYPE_DIALOG"},
	{func(a *atoms) *uint32 { return &a.typeUtility }, "_NET_WM_WINDOW_TYPE_UTILITY"},
	{func(a *atoms) *uint32 { return &a.frameExtents }, "_NET_FRAME_EXTENTS"},
	{func(a *atoms) *uint32 { return &a.wmClass }, "WM_CLASS"},
}

// atomCache keeps the interned atoms per connection (interning an atom
// creates it in the server, so doing it once also covers window managers
// that start later).
var atomCache sync.Map // map[*x11.Conn]*atoms

func atomsFor(c *x11.Conn) (*atoms, error) {
	if v, ok := atomCache.Load(c); ok {
		return v.(*atoms), nil
	}
	a := &atoms{}
	for _, n := range atomNames {
		atom, err := c.InternAtom(n.name)
		if err != nil {
			return nil, err
		}
		*n.dst(a) = atom
	}
	actual, _ := atomCache.LoadOrStore(c, a)
	return actual.(*atoms), nil
}

// Atoms exposes the interned EWMH atoms of a connection, so that probes and
// tests can set the properties the poll looks at. Never mutate the result.
func Atoms(c *x11.Conn) (map[string]uint32, error) {
	a, err := atomsFor(c)
	if err != nil {
		return nil, err
	}
	out := make(map[string]uint32, len(atomNames))
	for _, n := range atomNames {
		out[n.name] = *n.dst(a)
	}
	return out, nil
}

// atomList parses a format-32 property as a list of atoms (or cardinals).
func atomList(p *x11.Property) []uint32 {
	if p == nil || p.Format != 32 {
		return nil
	}
	out := make([]uint32, len(p.Data)/4)
	for i := range out {
		out[i] = binary.LittleEndian.Uint32(p.Data[4*i:])
	}
	return out
}

func hasAtom(list []uint32, atom uint32) bool {
	for _, a := range list {
		if a == atom {
			return true
		}
	}
	return false
}

// wmVisible decides whether a window belongs on the screen, given the atoms
// the window manager put on it; every list may be nil when the property (or
// the window manager) does not exist, which means "no restriction".
func wmVisible(state, types []uint32, desktop uint32, hasDesktop bool, current uint32,
	a *atoms, class string) bool {
	// Our own overlay sets its type to DOCK and its class to snowtale, so
	// the type filter already excludes it wherever a window manager runs;
	// the class check is for the bare-server fallback, where the overlay is
	// a child of the root like every other window.
	if strings.Contains(strings.ToLower(class), "snowtale") {
		return false
	}
	if hasAtom(state, a.stateHidden) {
		return false
	}
	// A window may carry several types; a single snowable one suffices. No
	// type at all means a client (or a server) that predates EWMH types:
	// those count as normal windows.
	if types != nil {
		snowable := false
		for _, t := range types {
			if t == a.typeNormal || t == a.typeDialog || t == a.typeUtility {
				snowable = true
				break
			}
		}
		if !snowable {
			return false
		}
	}
	if hasDesktop && desktop != wmDesktopAll && desktop != current {
		return false
	}
	return true
}

// u32Prop reads one format-32 cardinal property, tolerating a missing or
// mistyped one.
func u32Prop(p *x11.Property) (uint32, bool) {
	if p == nil || p.Format != 32 || len(p.Data) < 4 {
		return 0, false
	}
	return binary.LittleEndian.Uint32(p.Data), true
}

// isBadWindow reports whether the request failed because the window is
// gone: the inventory is a snapshot of a moving target, and a window that
// was destroyed mid-poll is simply dropped from it.
func isBadWindow(err error) bool {
	var e *x11.Error
	return errors.As(err, &e) && e.HasCode(3) // BadWindow (core error 3)
}

// Poll returns the visible top-level windows of one X screen in stacking
// order, topmost first. Root must be the screen's root window.
//
// Windows are filtered down to what the scene can see: nothing minimized
// (_NET_WM_STATE_HIDDEN), nothing on another workspace (_NET_WM_DESKTOP
// against _NET_CURRENT_DESKTOP, unless the window is on all of them),
// nothing typed as desktop, dock, splash, menu, popup, tooltip or
// notification, and never SnowTale's own overlay. On a server without a
// window manager there is nothing to filter by and every child of the root
// counts as a normal window.
func Poll(c *x11.Conn, root uint32) ([]Window, error) {
	a, err := atomsFor(c)
	if err != nil {
		return nil, err
	}

	// The stacking list is bottom-to-top per EWMH; the result is topmost
	// first. A window manager rewrites the property whenever the stacking
	// changes, so it is always the full truth; without one, the children of
	// the root stand in (QueryTree lists them bottom-most first as well).
	var order []uint32
	p, err := c.GetProperty(root, a.clientListStacking, x11.AtomAny, 4096)
	if err != nil {
		return nil, err
	}
	if p.Type != x11.AtomNone {
		order = atomList(p)
	} else {
		order, err = c.QueryTree(root)
		if err != nil {
			return nil, err
		}
	}
	for i, j := 0, len(order)-1; i < j; i, j = i+1, j-1 {
		order[i], order[j] = order[j], order[i]
	}

	// The current desktop: anything else counts as workspace 0, which is
	// the only workspace a window without a desktop property can be on.
	current := uint32(0)
	p, err = c.GetProperty(root, a.currentDesktop, x11.AtomCardinal, 1)
	if err != nil {
		return nil, err
	}
	if v, ok := u32Prop(p); ok {
		current = v
	}

	out := make([]Window, 0, len(order))
	for _, xid := range order {
		if xid == 0 || xid == root {
			continue
		}
		w, ok, err := pollOne(c, root, a, xid, current)
		if err != nil {
			return nil, err
		}
		if ok {
			out = append(out, w)
		}
	}
	return out, nil
}

// pollOne reads one window; gone is false when it no longer exists or is
// filtered out.
func pollOne(c *x11.Conn, root uint32, a *atoms, xid, current uint32) (w Window, gone bool, err error) {
	props := [4]uint32{a.wmState, a.windowType, a.wmDesktop, a.wmClass}
	var vals [4]*x11.Property
	for i, prop := range props {
		vals[i], err = c.GetProperty(xid, prop, x11.AtomAny, 64)
		if err != nil {
			if isBadWindow(err) {
				return w, false, nil
			}
			return w, false, err
		}
	}
	state := atomList(vals[0])
	types := atomList(vals[1])
	desktop, hasDesktop := u32Prop(vals[2])
	class := ""
	if vals[3] != nil {
		class = string(vals[3].Data)
	}
	if !wmVisible(state, types, desktop, hasDesktop, current, a, class) {
		return w, false, nil
	}

	// The client list holds client windows, not their frames, so the
	// client geometry is the right starting point. Snow piles on the
	// window's visible top edge, though, and with reparenting decorations
	// that is the frame's top: _NET_FRAME_EXTENTS (left, right, top,
	// bottom thicknesses) grows the client rect into the frame rect, just
	// like get_frame_rect() does in the GNOME reference. A bare server has
	// no frames and no extents, so nothing changes there.
	g, err := c.GetGeometry(xid)
	if err != nil {
		if isBadWindow(err) {
			return w, false, nil
		}
		return w, false, err
	}
	x, y, same, err := c.TranslateCoordinates(xid, root, 0, 0)
	if err != nil {
		if isBadWindow(err) {
			return w, false, nil
		}
		return w, false, err
	}
	if !same {
		return w, false, nil
	}
	// TranslateCoordinates answers in inner coordinates while a window's
	// border ring is part of its visible area: grow the rect by the border
	// on every side. Practically every client window has border width 0;
	// the few that do not (xeyes) would otherwise look one pixel off.
	border := int(g.Border)
	x -= border
	y -= border
	width, height := int(g.Width)+2*border, int(g.Height)+2*border
	p, err := c.GetProperty(xid, a.frameExtents, x11.AtomCardinal, 4)
	if err != nil {
		if isBadWindow(err) {
			return w, false, nil
		}
		return w, false, err
	}
	if ext := atomList(p); len(ext) == 4 {
		x -= int(ext[0])
		y -= int(ext[2])
		width += int(ext[0] + ext[1])
		height += int(ext[2] + ext[3])
	}

	return Window{
		XID:        xid,
		X:          x,
		Y:          y,
		W:          width,
		H:          height,
		Onscreen:   true,
		Fullscreen: hasAtom(state, a.stateFullscreen),
	}, true, nil
}
