package app

import (
	"encoding/binary"
	"log"
	"math/bits"
	"time"

	"github.com/zeyu-snowtale/SnowTale/linux/x11/internal/config"
	"github.com/zeyu-snowtale/SnowTale/linux/x11/internal/display"
	"github.com/zeyu-snowtale/SnowTale/linux/x11/internal/scene"
	"github.com/zeyu-snowtale/SnowTale/linux/x11/internal/winlist"
	"github.com/zeyu-snowtale/SnowTale/linux/x11/internal/x11"
)

// Visual classes (X protocol).
const (
	visualTrueColor   byte = 4
	visualDirectColor byte = 5
)

// pixelLayout describes how to write a pixel of a visual. Only visuals
// whose colour components are whole bytes are supported: every common
// 24-bit and 32-bit TrueColor visual qualifies.
func pixelLayout(v *x11.Visual) (lay PixelLayout, ok bool) {
	masks := [3]uint32{v.BlueMask, v.GreenMask, v.RedMask}
	offsets := [3]int{}
	used := uint32(0)
	for i, m := range masks {
		// The mask must be one full byte (eight adjacent bits aligned on a
		// byte boundary), e.g. 0xff00 for green.
		shift := uint(bits.TrailingZeros32(m))
		if m == 0 || m>>shift != 0xff || shift%8 != 0 {
			return lay, false
		}
		offsets[i] = int(shift / 8)
		used |= m
	}
	lay = PixelLayout{OB: offsets[0], OG: offsets[1], OR: offsets[2], OA: -1}
	rest := ^used & 0xFFFFFFFF
	switch {
	case rest == 0:
	case rest == 0xFF000000 || rest == 0xFF0000 || rest == 0xFF00 || rest == 0xFF:
		lay.OA = bits.TrailingZeros32(rest) / 8
	default:
		return lay, false
	}
	return lay, true
}

// findVisual returns the visual with the given id on a screen.
func findVisual(scr *x11.Screen, id uint32) *x11.Visual {
	for di := range scr.Depths {
		d := &scr.Depths[di]
		for vi := range d.Visuals {
			if d.Visuals[vi].ID == id {
				return &d.Visuals[vi]
			}
		}
	}
	return nil
}

// argbVisual returns a 32-bit visual with an alpha channel, if the server
// has one for the screen (the Composite extension adds one).
func argbVisual(scr *x11.Screen, setup *x11.Setup) (vis *x11.Visual, lay PixelLayout, ok bool) {
	f, ok := setup.Format(32)
	if !ok || f.BPP != 32 {
		return nil, lay, false
	}
	for di := range scr.Depths {
		d := &scr.Depths[di]
		if d.Depth != 32 {
			continue
		}
		for vi := range d.Visuals {
			v := &d.Visuals[vi]
			if v.Class != visualTrueColor && v.Class != visualDirectColor {
				continue
			}
			if l, ok := pixelLayout(v); ok && l.OA >= 0 {
				return v, l, true
			}
		}
	}
	return nil, lay, false
}

// rootVisual returns the root visual's pixel layout.
func rootLayout(scr *x11.Screen, setup *x11.Setup) (PixelLayout, error) {
	v := findVisual(scr, scr.RootVisual)
	if v == nil {
		return PixelLayout{}, errNoVisual
	}
	lay, ok := pixelLayout(v)
	if !ok {
		return lay, errNoVisual
	}
	// In a depth-24 visual the fourth byte of each pixel is padding, not an
	// alpha channel: paint opaque pixels over the snapshot.
	lay.OA = -1
	f, ok := setup.Format(scr.RootDepth)
	if !ok || f.BPP != 32 {
		return lay, errNoVisual
	}
	return lay, nil
}

var errNoVisual = errString("X server 的像素格式不受支持（需要 24 位或 32 位的真彩色视觉）")

type errString string

func (e errString) Error() string { return string(e) }

// overlay is one always-on-top window: one per display. Input reaches it
// only inside the hit regions of the interactive scene objects (buddies,
// snowballs, gifts); everything else clicks through.
type overlay struct {
	a     *App
	info  display.Info
	scr   *x11.Screen
	win   uint32
	x, y  int
	w, h  int
	depth byte
	argb  bool
	lay   PixelLayout

	copyGC, clearGC, tileGC uint32
	bgPix                   uint32
	cmap                    uint32 // colormap of the 32-bit visual (ARGB mode)

	sc         *scene.Scene
	sr         *sceneRender
	snap       *snapshot
	wins       []winlist.Window // the screen inventory's share of this monitor
	fullscreen bool             // a fullscreen window covers the monitor
	frame      []Rect           // the rectangles pushed last frame
	content    []Rect           // the bounding-shape rectangles on screen (shape mode)
	inRects    []Rect           // the input-shape rectangles on screen
	xrects     []x11.Rect       // scratch for protocol requests
	shown      bool             // snow is currently on screen
	shapeSet   bool             // ARGB: the static full bounding shape was set
	hidden     bool             // fullscreen window and the user hides the snow
	dragging   bool             // a scene object is being dragged
	snapBroken bool             // background refresh gave up
}

// newOverlay creates the window for a display and captures its background.
func (a *App) newOverlay(info display.Info, seed int64) (*overlay, error) {
	scr := &a.c.Setup.Screens[info.Screen]
	o := &overlay{
		a: a, info: info, scr: scr,
		x: info.X, y: info.Y, w: info.Width, h: info.Height,
		argb: a.useARGB(info.Screen),
	}
	var vis uint32
	var depth byte
	if o.argb {
		v, lay, ok := argbVisual(scr, a.c.Setup)
		if !ok {
			return nil, errString("X server 没有 32 位带透明通道的视觉（visual），无法使用 ARGB 模式")
		}
		vis, depth, o.lay = v.ID, 32, lay
		o.depth = 32
	} else {
		lay, err := rootLayout(scr, a.c.Setup)
		if err != nil {
			return nil, err
		}
		vis, depth, o.lay = 0, 0, lay // CopyFromParent
		o.depth = scr.RootDepth
	}

	win, err := a.c.NewID()
	if err != nil {
		return nil, err
	}
	o.win = win
	v := &x11.Values{}
	// No window background, on purpose. The server repaints a window's
	// background over whatever was just exposed, and with the shape dancing
	// of a snow overlay that is most of the screen once per frame: a flicker
	// at the best of times, an empty screen for seconds when the machine is
	// busy. Every pixel inside the shape is painted by the frames instead.
	v.Set(x11.CWBackPixmap, 0) // None
	v.Set(x11.CWBorderPixel, 0)
	v.Set(x11.CWOverrideRedirect, 1)
	// Exposure events are not selected either: they are not handled, and a
	// client that asks for them makes the server coalesce exposed regions
	// into their bounding box (see above). Button and motion events are for
	// dragging the scene's interactive objects.
	v.Set(x11.CWEventMask, x11.EventMaskVisibilityChange|x11.EventMaskStructureNotify|
		x11.EventMaskButtonPress|x11.EventMaskButtonRelease|x11.EventMaskButtonMotion)
	if o.argb {
		// A 32-bit visual needs its own colormap; the default one belongs
		// to the root visual and would make CreateWindow fail (BadMatch).
		cmap, err := a.c.NewID()
		if err != nil {
			return nil, err
		}
		if err := a.c.CreateColormap(cmap, scr.Root, vis, false); err != nil {
			return nil, err
		}
		o.cmap = cmap
		v.Set(x11.CWColormap, cmap)
	}
	if err := a.c.CreateWindow(win, scr.Root, depth, int16(o.x), int16(o.y), uint16(o.w), uint16(o.h), 0,
		x11.ClassInputOutput, vis, v); err != nil {
		return nil, err
	}
	// Click-through everywhere: the hit regions of the scene's interactive
	// objects are set frame by frame. The window starts with none.
	a.c.ShapeRectangles(win, x11.ShapeInput, x11.ShapeSet, 0, 0, nil, x11.ShapeUnsorted)
	if !o.argb {
		// Shape mode: nothing shows until the first frame. The content of a
		// new window is undefined and the shape alone decides what is visible.
		// (In ARGB mode the bounding shape stays the whole window, see push.)
		a.c.ShapeRectangles(win, x11.ShapeBounding, x11.ShapeSet, 0, 0, nil, x11.ShapeUnsorted)
	}
	a.setProperties(win)

	o.sr = newSceneRender(o.w, o.h, o.lay, !o.argb)
	o.sc = scene.NewScene(info.Screen, float64(o.w), float64(o.h), a.settings, uint32(seed))
	o.sc.SyncFlakes()
	o.applyFlakeStyle()

	gcv := &x11.Values{}
	gcv.Set(x11.GCFunction, x11.GXcopy)
	gcv.Set(x11.GCGraphicsExposures, 0)
	if o.copyGC, err = a.newGC(win, gcv); err != nil {
		return nil, err
	}
	gcv = &x11.Values{}
	gcv.Set(x11.GCFunction, x11.GXclear)
	if o.clearGC, err = a.newGC(win, gcv); err != nil {
		return nil, err
	}
	if !o.argb {
		if err := o.initShapeMode(); err != nil {
			return nil, err
		}
	}
	if err := a.c.MapWindow(win); err != nil {
		return nil, err
	}
	o.shown = false
	return o, nil
}

// newGC creates a graphics context for the overlay's window.
func (a *App) newGC(drawable uint32, v *x11.Values) (uint32, error) {
	gc, err := a.c.NewID()
	if err != nil {
		return 0, err
	}
	return gc, a.c.CreateGC(gc, drawable, v)
}

// initShapeMode prepares the background snapshot of shape mode: it
// captures the display and uploads the snapshot into a pixmap that the
// erase step of every frame copies over the snow's old positions.
func (o *overlay) initShapeMode() error {
	if o.snap == nil {
		o.snap = newSnapshot(o.a.c, o.scr.Root, o.x, o.y, o.w, o.h, o.lay)
	} else {
		o.snap.resize(o.x, o.y, o.w, o.h)
	}
	if err := o.snap.captureAll(o.sr.bg); err != nil {
		return err
	}
	pix, err := o.a.c.NewID()
	if err != nil {
		return err
	}
	o.bgPix = pix
	if err := o.a.c.CreatePixmap(pix, o.scr.Root, uint16(o.w), uint16(o.h), o.scr.RootDepth); err != nil {
		return err
	}
	gc, err := o.a.newGC(pix, &x11.Values{})
	if err != nil {
		return err
	}
	img := &x11.Image{Width: o.w, Height: o.h, Depth: o.scr.RootDepth, Data: o.bgUpload(), Stride: o.w * 4}
	err = o.a.c.PutImage(pix, gc, 0, 0, img)
	if ferr := o.a.c.FreeGC(gc); err == nil {
		err = ferr
	}
	if err != nil {
		return err
	}
	v := &x11.Values{}
	v.Set(x11.GCFunction, x11.GXcopy)
	v.Set(x11.GCFillStyle, x11.FillTiled)
	v.Set(x11.GCTile, pix)
	v.Set(x11.GCGraphicsExposures, 0)
	o.tileGC, err = o.a.newGC(o.win, v)
	if err != nil {
		return err
	}
	return nil
}

// bgUpload converts the RGBA background snapshot into the window's pixel
// layout for the erase pixmap. Allocates once per shape-mode init.
func (o *overlay) bgUpload() []byte {
	out := make([]byte, o.w*o.h*4)
	convertLayout(out, o.sr.bg, o.w*o.h, &o.lay)
	return out
}

// setProperties marks the window as a dock so that compositors do not
// decorate it or draw shadows for it.
func (a *App) setProperties(win uint32) {
	t, err := a.c.InternAtom("_NET_WM_WINDOW_TYPE")
	if err != nil {
		return
	}
	dock, err := a.c.InternAtom("_NET_WM_WINDOW_TYPE_DOCK")
	if err != nil {
		return
	}
	var buf [4]byte
	binary.LittleEndian.PutUint32(buf[:], dock)
	a.c.ChangeProperty(win, t, x11.AtomAtom, 32, buf[:])
	if cc, err := a.c.InternAtom("WM_CLASS"); err == nil {
		a.c.ChangeProperty(win, cc, x11.AtomString, 8, []byte("snowtale\x00SnowTale\x00"))
	}
}

// applyFlakeStyle sets the flake kind mix of the --style setting: "soft"
// drops the sparkling crystals, "crystal" makes every flake one, "mixed"
// is the layered default of the macOS app.
func (o *overlay) applyFlakeStyle() {
	sim := o.sc.Flakes
	switch o.a.cfg.Style {
	case config.StyleSoft:
		sim.CrystalChance = [3]float64{0, 0, 0}
		sim.HasCrystalChance = true
	case config.StyleCrystal:
		sim.CrystalChance = [3]float64{0.75, 0.75, 0.75}
		sim.HasCrystalChance = true
	default:
		sim.HasCrystalChance = false
	}
	sim.Refresh()
}

// convertLayout rewrites n RGBA pixels into the window layout.
func convertLayout(dst, src []byte, n int, l *PixelLayout) {
	for i := 0; i < n; i++ {
		s := src[i*4:]
		d := dst[i*4:]
		d[l.OB] = s[2]
		d[l.OG] = s[1]
		d[l.OR] = s[0]
		if l.OA >= 0 {
			d[l.OA] = s[3]
		}
	}
}

// push draws the current frame: the damaged rectangles are repainted —
// the scene framebuffer inside them, the falling flakes on top — and
// uploaded. Nothing outside the damage is touched: the window keeps its
// pixels, which are still right.
//
// Shape mode (no compositor) updates the bounding shape to exactly what is
// visible, growing it before the upload and shrinking it after, so no
// intermediate state shows less snow than the frame before. In ARGB mode
// the bounding shape never moves: it is the whole window, set once —
// per-frame shape validation in the X server is expensive (NVIDIA drivers
// in particular), while the compositor composites alpha transparency for
// free. In both modes the INPUT shape covers only the interactive objects.
func (o *overlay) push() error {
	if o.hidden {
		return nil
	}
	var ft0 time.Time
	if phaseProfOn {
		ft0 = time.Now()
	}
	rects := o.sr.frame(o.sc, o.a.maxRects)

	if o.argb && !o.shapeSet {
		// The whole window, once. Shape validation is per-update cost, and
		// alpha already makes the empty parts invisible.
		o.a.c.ShapeRectangles(o.win, x11.ShapeBounding, x11.ShapeSet, 0, 0,
			[]x11.Rect{{X: 0, Y: 0, Width: uint16(o.w), Height: uint16(o.h)}}, x11.ShapeUnsorted)
		o.shapeSet = true
	}

	var content []Rect
	if !o.argb {
		content = o.sr.contentRects(o.sc, o.a.maxRects)
		if !rectsEqual(content, o.content) {
			// Grow the shape first: the new parts of it get their pixels
			// below, in this same frame.
			o.setShape(unionMerged(o, content, o.content))
		}
	}

	for _, rc := range rects {
		w, h := rc.X1-rc.X0, rc.Y1-rc.Y0
		if zone, off, ok := o.a.tr.reserve(w, h, rc.X0, rc.Y0); ok {
			o.sr.drawRectInto(o.sc, rc, zone)
			if err := o.a.tr.putReserved(o.win, o.copyGC, rc.X0, rc.Y0, o.depth, off, w, h); err != nil {
				return err
			}
			continue
		}
		pix, w, h := o.sr.drawRect(o.sc, rc)
		if err := o.a.tr.put(o.win, o.copyGC, rc.X0, rc.Y0, o.depth, pix, w, h); err != nil {
			return err
		}
	}
	if phaseProfOn {
		phases.frameT += time.Since(ft0)
	}

	if !o.argb && !rectsEqual(content, o.content) {
		o.setShape(content)
		o.content = copyRects(o.content, content)
	}
	if o.snap != nil {
		o.snap.update(o.frame, rects)
	}
	o.frame = copyRects(o.frame, rects)
	o.shown = len(rects) > 0 || len(content) > 0
	o.updateInputShape()
	return nil
}

// setShape sets the bounding shape in shape mode.
func (o *overlay) setShape(rects []Rect) {
	o.xrects = appendXRects(o.xrects[:0], rects)
	o.a.c.ShapeRectangles(o.win, x11.ShapeBounding, x11.ShapeSet, 0, 0, o.xrects, x11.ShapeUnsorted)
}

// unionMerged merges the union of two rect lists to the overlay's cap.
func unionMerged(o *overlay, a, b []Rect) []Rect {
	both := make([]Rect, 0, len(a)+len(b))
	both = append(both, a...)
	both = append(both, b...)
	if len(both) == 0 {
		return nil
	}
	m := o.sr.merger.mergeDown(both, o.a.maxRects)
	out := make([]Rect, len(m))
	copy(out, m)
	return out
}

// rectsEqual compares two rectangle lists exactly.
func rectsEqual(a, b []Rect) bool {
	if len(a) != len(b) {
		return false
	}
	for i := range a {
		if a[i] != b[i] {
			return false
		}
	}
	return true
}

// copyRects copies src into dst, growing dst when needed.
func copyRects(dst, src []Rect) []Rect {
	if cap(dst) < len(src) {
		dst = make([]Rect, len(src)+64)
	}
	dst = dst[:len(src)]
	copy(dst, src)
	return dst
}

// appendXRects converts rectangles into protocol rectangles.
func appendXRects(dst []x11.Rect, src []Rect) []x11.Rect {
	for _, r := range src {
		dst = append(dst, x11.Rect{X: int16(r.X0), Y: int16(r.Y0), Width: uint16(r.X1 - r.X0), Height: uint16(r.Y1 - r.Y0)})
	}
	return dst
}

// maxInputRects caps the input shape: every rectangle costs validation
// time in the server, and hit regions are small and few.
const maxInputRects = 64

// updateInputShape sets the input shape to exactly the hit regions of the
// interactive scene objects — buddies, snowballs, gifts — in window
// coordinates. Nowhere else may input land: a leak would eat the user's
// clicks. Called every frame; the shape is only rewritten when it changed.
func (o *overlay) updateInputShape() {
	var want []Rect
	if !o.hidden && !o.a.paused && !o.a.idle {
		hits := o.sc.HitRegions()
		if len(hits) > 0 {
			raw := make([]Rect, 0, len(hits))
			for _, hr := range hits {
				// scene coordinates (y up) → window pixels (y down)
				x0 := int(hr.X)
				y0 := int(o.sc.Height - (hr.Y + hr.H))
				rc := clipRect(Rect{X0: x0, Y0: y0, X1: x0 + int(hr.W+0.999), Y1: y0 + int(hr.H+0.999)}, o.w, o.h)
				if !rc.Empty() {
					raw = append(raw, rc)
				}
			}
			if len(raw) > 0 {
				m := o.sr.merger.mergeDown(raw, maxInputRects)
				want = make([]Rect, len(m))
				copy(want, m)
			}
		}
	}
	if rectsEqual(want, o.inRects) {
		return
	}
	o.xrects = appendXRects(o.xrects[:0], want)
	o.a.c.ShapeRectangles(o.win, x11.ShapeInput, x11.ShapeSet, 0, 0, o.xrects, x11.ShapeUnsorted)
	o.inRects = copyRects(o.inRects, want)
}

// endDrag releases a drag in progress (the overlay is cleared or going away).
func (o *overlay) endDrag() {
	if !o.dragging {
		return
	}
	o.sc.Release(o.sc.Mouse.X, o.sc.Mouse.Y)
	o.dragging = false
	o.a.c.UngrabPointer(x11.CurrentTime)
}

// clear removes all snow from the display.
func (o *overlay) clear() error {
	o.endDrag()
	if o.shown || len(o.frame) > 0 {
		// Restore everything the frames ever painted: repaint the whole
		// window once. It happens on pause and teardown only.
		r := []x11.Rect{{X: 0, Y: 0, Width: uint16(o.w), Height: uint16(o.h)}}
		if o.argb {
			o.a.c.PolyFillRectangle(o.win, o.clearGC, r)
		} else {
			o.a.c.PolyFillRectangle(o.win, o.tileGC, r)
		}
	}
	o.frame = o.frame[:0]
	if o.argb {
		o.content = o.content[:0]
	} else {
		o.content = o.content[:0]
		o.a.c.ShapeRectangles(o.win, x11.ShapeBounding, x11.ShapeSet, 0, 0, nil, x11.ShapeUnsorted)
	}
	// The input shape must never outlive the snow it belongs to.
	o.xrects = appendXRects(o.xrects[:0], nil)
	o.a.c.ShapeRectangles(o.win, x11.ShapeInput, x11.ShapeSet, 0, 0, nil, x11.ShapeUnsorted)
	o.inRects = o.inRects[:0]
	o.sr.forgetFlakes()
	// Whatever the framebuffer still holds has to reach the window again
	// when the snow resumes.
	o.sc.Invalidate()
	o.shown = false
	return o.a.c.Flush()
}

// resize moves or resizes the window to the display's new geometry.
func (o *overlay) resize(info display.Info) error {
	if info.Width == o.w && info.Height == o.h && info.X == o.x && info.Y == o.y {
		o.info = info
		return nil
	}
	if err := o.clear(); err != nil {
		return err
	}
	o.info, o.x, o.y, o.w, o.h = info, info.X, info.Y, info.Width, info.Height
	o.sr.setSize(o.w, o.h)
	o.sc.Width, o.sc.Height = float64(o.w), float64(o.h)
	o.sc.SyncFlakes()
	o.sc.Invalidate()
	if o.argb {
		// The static full-window shape must follow the new size.
		o.a.c.ShapeRectangles(o.win, x11.ShapeBounding, x11.ShapeSet, 0, 0,
			[]x11.Rect{{X: 0, Y: 0, Width: uint16(o.w), Height: uint16(o.h)}}, x11.ShapeUnsorted)
	}
	if o.snap != nil {
		// A pixmap cannot be resized: make a new background one.
		o.a.c.FreeGC(o.tileGC)
		o.a.c.FreePixmap(o.bgPix)
		o.tileGC, o.bgPix = 0, 0
		if err := o.initShapeMode(); err != nil {
			return err
		}
	}
	if err := o.a.c.ConfigureWindow(o.win, x11.CWX|x11.CWY|x11.CWWidth|x11.CWHeight,
		[]uint32{uint32(int32(o.x)), uint32(int32(o.y)), uint32(o.w), uint32(o.h)}); err != nil {
		return err
	}
	return o.a.c.Flush()
}

// destroy removes the window and its resources.
func (o *overlay) destroy() {
	c := o.a.c
	o.endDrag()
	c.ShapeRectangles(o.win, x11.ShapeBounding, x11.ShapeSet, 0, 0, nil, x11.ShapeUnsorted)
	c.ShapeRectangles(o.win, x11.ShapeInput, x11.ShapeSet, 0, 0, nil, x11.ShapeUnsorted)
	c.DestroyWindow(o.win)
	for _, gc := range []uint32{o.copyGC, o.clearGC, o.tileGC} {
		if gc != 0 {
			c.FreeGC(gc)
		}
	}
	if o.bgPix != 0 {
		c.FreePixmap(o.bgPix)
	}
	if o.cmap != 0 {
		c.FreeColormap(o.cmap)
	}
	c.Flush()
}

// raise puts the window back on top of the stack.
func (o *overlay) raise() {
	o.a.c.RaiseWindow(o.win)
}

// step advances the simulation and refreshes a slice of the background.
// If the background can no longer be read the snow simply keeps using the
// last copy.
func (o *overlay) step(dt float64) {
	if o.hidden {
		return
	}
	if phaseProfOn {
		pt := time.Now()
		defer func() { phases.stepT += profSince(pt) }()
	}
	o.sc.Step(dt)
	if o.snap != nil && !o.snapBroken {
		if err := o.snap.refresh(o.sr.bg); err != nil {
			o.snapBroken = true
			log.Printf("显示器 %s：读取桌面背景失败，雪花下方将保持启动时的画面：%v", o.info.Name, err)
		}
	}
}

// report prints one line about this display (for --verbose at start-up).
func (o *overlay) report() {
	mode := "XShape 轮廓"
	if o.argb {
		mode = "ARGB 透明"
	}
	log.Printf("显示器 %s：%d×%d @ (%d, %d)，模式 %s，%d 片雪花",
		o.info.Name, o.w, o.h, o.x, o.y, mode, o.sc.Flakes.Count)
}

// press handles a button press at window coordinates (x, y).
func (o *overlay) press(x, y int) {
	sx := float64(x)
	sy := o.sc.Height - float64(y)
	if !o.sc.Press(sx, sy) {
		return
	}
	o.dragging = true
	// The implicit grab of the press ends with the release of the button;
	// an explicit grab keeps motion events coming even then, so a drag
	// survives the pointer leaving the hit rect or the monitor.
	st, err := o.a.c.GrabPointer(o.win, false,
		x11.EventMaskButtonPress|x11.EventMaskButtonRelease|x11.EventMaskButtonMotion,
		0, 0, x11.CurrentTime)
	if err == nil && st != x11.GrabSuccess {
		log.Printf("显示器 %s：无法抓住指针（状态 %d），拖拽可能中断", o.info.Name, st)
	}
}

// drag handles a motion event at window coordinates (x, y).
func (o *overlay) drag(x, y int) {
	if !o.dragging {
		return
	}
	o.sc.Drag(float64(x), o.sc.Height-float64(y))
}

// release handles a button release at window coordinates (x, y).
func (o *overlay) release(x, y int) {
	if !o.dragging {
		return
	}
	o.dragging = false
	o.sc.Release(float64(x), o.sc.Height-float64(y))
	o.a.c.UngrabPointer(x11.CurrentTime)
}
