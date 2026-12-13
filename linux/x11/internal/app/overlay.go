package app

import (
	"encoding/binary"
	"log"
	"math/bits"

	"github.com/zeyu-snowtale/SnowTale/linux/x11/internal/display"
	"github.com/zeyu-snowtale/SnowTale/linux/x11/internal/snow"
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
func pixelLayout(v *x11.Visual) (lay snow.PixelLayout, ok bool) {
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
	lay = snow.PixelLayout{OB: offsets[0], OG: offsets[1], OR: offsets[2], OA: -1}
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
func argbVisual(scr *x11.Screen, setup *x11.Setup) (vis *x11.Visual, lay snow.PixelLayout, ok bool) {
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
func rootLayout(scr *x11.Screen, setup *x11.Setup) (snow.PixelLayout, error) {
	v := findVisual(scr, scr.RootVisual)
	if v == nil {
		return snow.PixelLayout{}, errNoVisual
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

// overlay is one always-on-top, click-through window: one per display.
type overlay struct {
	a     *App
	info  display.Info
	scr   *x11.Screen
	win   uint32
	x, y  int
	w, h  int
	depth byte
	argb  bool
	lay   snow.PixelLayout

	copyGC, clearGC, tileGC uint32
	bgPix                   uint32
	cmap                    uint32 // colormap of the 32-bit visual (ARGB mode)

	sim        *snow.Sim
	ren        *snow.Renderer
	snap       *snapshot
	frame      *snow.Frame
	rects      []x11.Rect // scratch for protocol requests
	shown      bool       // snow is currently on screen
	snapBroken bool       // background refresh gave up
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
	// No window background, on purpose. The bounding shape grows with every
	// frame, and the X server repaints a window's background over whatever
	// was just exposed; above 25 rectangles it takes their bounding box
	// (miWindowExposures), which is most of the screen. With a background,
	// every flake would be erased once per frame and reappear only once its
	// pixels arrived: a flicker at the best of times, an empty screen for
	// seconds when the machine is busy. Nothing needs the background, as
	// push repaints the whole area inside the shape in every frame.
	v.Set(x11.CWBackPixmap, 0) // None
	v.Set(x11.CWBorderPixel, 0)
	v.Set(x11.CWOverrideRedirect, 1)
	// Exposure events are not selected either: they are not handled, and a
	// client that asks for them makes the server coalesce exposed regions
	// into their bounding box (see above).
	v.Set(x11.CWEventMask, x11.EventMaskVisibilityChange|x11.EventMaskStructureNotify)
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
	// Click-through: the window has no input shape at all.
	a.c.ShapeRectangles(win, x11.ShapeInput, x11.ShapeSet, 0, 0, nil, x11.ShapeUnsorted)
	// Nothing shows until the first frame. The content of a new window is
	// undefined (a compositor gives an ARGB window a fresh pixmap when it
	// redirects it), and the shape alone decides what is visible.
	a.c.ShapeRectangles(win, x11.ShapeBounding, x11.ShapeSet, 0, 0, nil, x11.ShapeUnsorted)
	a.setProperties(win)

	o.ren = snow.NewRenderer(o.w, o.h, o.lay, !o.argb)
	o.sim = snow.New(o.params(), a.cfg.Style, seed)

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
// erase step of every frame copies over the flakes' old positions.
func (o *overlay) initShapeMode() error {
	if o.snap == nil {
		o.snap = newSnapshot(o.a.c, o.scr.Root, o.x, o.y, o.w, o.h, o.ren)
	} else {
		o.snap.resize(o.x, o.y, o.w, o.h, o.ren.Background())
	}
	if err := o.snap.captureAll(); err != nil {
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
	bg := o.ren.Background()
	gc, err := o.a.newGC(pix, &x11.Values{})
	if err != nil {
		return err
	}
	img := &x11.Image{Width: o.w, Height: o.h, Depth: o.scr.RootDepth, Data: bg, Stride: o.w * 4}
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

// params returns the simulation settings for this display.
func (o *overlay) params() snow.Params {
	return o.a.params(o.info)
}

// push draws the current frame. The X server may run other clients'
// requests between any two of ours, so the steps are ordered such that
// no intermediate state shows less snow than the frame before:
//
//  1. the bounding shape grows to the old and the new regions together;
//  2. the new regions are drawn, over the pixels of the old ones;
//  3. only the parts of the old regions the new ones do not cover are
//     cleared (ARGB mode) or restored from the background (shape mode);
//  4. the bounding shape shrinks to the new regions.
//
// Uploading the new regions before clearing keeps the pixels outside the
// flakes right as well: a region that becomes visible again never shows a
// flake from an earlier frame while its pixels are still on the way.
//
// The window has no background, so the parts the shape grows into show
// what was drawn there before (the desktop, in shape mode) until the new
// pixels arrive, instead of being repainted by the server.
func (o *overlay) push() error {
	fr := o.ren.Layout(o.sim.Flakes(), o.a.maxRects)
	o.frame = fr
	o.rects = o.appendXRects(o.rects[:0], fr.Old)
	o.rects = o.appendXRects(o.rects, fr.Rects)
	o.a.c.ShapeRectangles(o.win, x11.ShapeBounding, x11.ShapeSet, 0, 0, o.rects, x11.ShapeUnsorted)
	flakes := o.sim.Flakes()
	for i, rc := range fr.Rects {
		pix, w, h := o.ren.Draw(i, flakes)
		if err := o.a.tr.put(o.win, o.copyGC, rc.X0, rc.Y0, o.depth, pix, w, h); err != nil {
			return err
		}
	}
	if erase := o.ren.Erase(); len(erase) > 0 {
		o.rects = o.appendXRects(o.rects[:0], erase)
		if o.argb {
			o.a.c.PolyFillRectangle(o.win, o.clearGC, o.rects)
		} else {
			o.a.c.PolyFillRectangle(o.win, o.tileGC, o.rects)
		}
	}
	o.setXRects(fr.Rects)
	o.a.c.ShapeRectangles(o.win, x11.ShapeBounding, x11.ShapeSet, 0, 0, o.rects, x11.ShapeUnsorted)
	if o.snap != nil {
		o.snap.update(fr.Old, fr.Rects)
	}
	o.shown = len(fr.Rects) > 0
	return nil
}

// appendXRects converts snow rectangles into protocol rectangles.
func (o *overlay) appendXRects(dst []x11.Rect, src []snow.Rect) []x11.Rect {
	for _, r := range src {
		dst = append(dst, x11.Rect{X: int16(r.X0), Y: int16(r.Y0), Width: uint16(r.W()), Height: uint16(r.H())})
	}
	return dst
}

// setXRects converts snow rectangles into protocol rectangles.
func (o *overlay) setXRects(src []snow.Rect) {
	if cap(o.rects) < len(src) {
		o.rects = make([]x11.Rect, len(src)+64)
	}
	dst := o.rects[:len(src)]
	for i, r := range src {
		dst[i] = x11.Rect{X: int16(r.X0), Y: int16(r.Y0), Width: uint16(r.W()), Height: uint16(r.H())}
	}
	o.rects = dst
}

// clear removes all snow from the display.
func (o *overlay) clear() error {
	if o.frame != nil && len(o.frame.Rects) > 0 {
		// Restore the areas that are on screen right now.
		o.setXRects(o.frame.Rects)
		if o.argb {
			o.a.c.PolyFillRectangle(o.win, o.clearGC, o.rects)
		} else {
			o.a.c.PolyFillRectangle(o.win, o.tileGC, o.rects)
		}
	}
	o.ren.Clear()
	o.frame = nil
	o.shown = false
	o.a.c.ShapeRectangles(o.win, x11.ShapeBounding, x11.ShapeSet, 0, 0, nil, x11.ShapeUnsorted)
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
	o.ren.SetSize(o.w, o.h)
	// The next frame draws into an empty shape, so the undefined content
	// of the enlarged window never shows.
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
	o.sim.SetParams(o.params())
	return o.a.c.Flush()
}

// destroy removes the window and its resources.
func (o *overlay) destroy() {
	c := o.a.c
	c.ShapeRectangles(o.win, x11.ShapeBounding, x11.ShapeSet, 0, 0, nil, x11.ShapeUnsorted)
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
	o.sim.Step(dt)
	if o.snap != nil && !o.snapBroken {
		if err := o.snap.refresh(); err != nil {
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
		o.info.Name, o.w, o.h, o.x, o.y, mode, o.sim.Count())
}
