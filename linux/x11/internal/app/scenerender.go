package app

// The scene renderer of one overlay: the persistent scene framebuffer,
// the incremental repaint of the scene art, the flake compositing and the
// conversion into the window's pixel layout.
//
// Two layers make the frame:
//
//  1. fb, a full-size premultiplied RGBA image, holds the scene art —
//     piles, buddies, snowballs, the festive decorations, the particles.
//     It is repainted only inside the damage the scene reports, so the
//     cost of rasterizing stays proportional to what actually changed.
//     In shape mode (no compositor) every repainted area starts from the
//     desktop background snapshot instead of transparent black.
//  2. a per-rectangle scratch in the window's pixel layout: the fb content
//     of every damaged rectangle, with the falling flakes blended on top.
//     That is what the transport pushes to the server.
//
// The scene is painted in its own coordinates (origin bottom-left, y up)
// through a scale+translate transform into the y-down framebuffer.

import (
	"encoding/binary"
	"time"

	"github.com/zeyu-snowtale/SnowTale/linux/x11/internal/scene"
	"github.com/zeyu-snowtale/SnowTale/linux/x11/internal/vec"
)

// sceneRender is the rendering state of one overlay.
type sceneRender struct {
	w, h   int
	lay    PixelLayout
	opaque bool // shape mode: fb starts from the background copy

	fb *vec.Image
	bg []byte // RGBA desktop snapshot, w*h*4 (shape mode only)

	cr  *vec.Ctx
	sub *vec.Image // reused sub-image wrapper is not possible (shares fb); see paintSceneRect

	atlas  *flakeAtlas
	drawer flakeDrawer

	scratch []byte

	// previous flake positions and sizes, for the movement damage
	px, py, pd []float32
	pn         int

	merger rectMerger
	boxes  []Rect // scratch: per-flake boxes
	union  []Rect // scratch: merged damage
}

func newSceneRender(w, h int, lay PixelLayout, opaque bool) *sceneRender {
	r := &sceneRender{w: w, h: h, lay: lay, opaque: opaque}
	r.fb = vec.NewImage(w, h)
	r.cr = vec.NewCtx(r.fb)
	r.atlas = newFlakeAtlas(lay)
	r.drawer = flakeDrawer{atlas: r.atlas, lay: lay}
	if opaque {
		r.bg = make([]byte, w*h*4)
	}
	return r
}

// setSize resizes the framebuffer; all content is repainted.
func (r *sceneRender) setSize(w, h int) {
	if w == r.w && h == r.h {
		return
	}
	r.w, r.h = w, h
	r.fb = vec.NewImage(w, h)
	if r.opaque {
		r.bg = make([]byte, w*h*4)
	}
	r.pn = 0
}

// forgetFlakes drops the flake position history (after a clear): nothing
// has to be erased.
func (r *sceneRender) forgetFlakes() { r.pn = 0 }

// copyConvert copies the rectangle rc of fb into scratch in the window's
// pixel layout. fb is premultiplied RGBA.
func (r *sceneRender) copyConvert(scratch []byte, rc Rect) {
	var pt time.Time
	if phaseProfOn {
		pt = time.Now()
		defer func() {
			phases.convertT += profSince(pt)
			phases.convertPx += int64((rc.X1 - rc.X0) * (rc.Y1 - rc.Y0))
		}()
	}
	w, h := rc.X1-rc.X0, rc.Y1-rc.Y0
	l := &r.lay
	fb := r.fb
	if l.OB == 2 && l.OG == 1 && l.OR == 0 && l.OA == 3 {
		// fb is already in the output layout: row copies.
		row := w * 4
		for y := 0; y < h; y++ {
			srcOff := (rc.Y0+y)*fb.Stride + rc.X0*4
			copy(scratch[y*row:y*row+row], fb.Pix[srcOff:srcOff+row])
		}
		return
	}
	if l.OB == 0 && l.OG == 1 && l.OR == 2 && l.OA == 3 {
		// BGRA output: swap the red/blue bytes of a word copy, two pixels
		// per 64-bit lane. The masks are lane-local: byte 2 of each pixel
		// moves to byte 0 and back, green and alpha stay put.
		row := w * 4
		for y := 0; y < h; y++ {
			srcOff := (rc.Y0+y)*fb.Stride + rc.X0*4
			s := fb.Pix[srcOff : srcOff+row]
			d := scratch[y*row : y*row+row]
			x := 0
			for ; x+8 <= row; x += 8 {
				v := binary.LittleEndian.Uint64(s[x:])
				v = v&0xFF00FF00FF00FF00 |
					(v>>16)&0x000000FF000000FF |
					(v<<16)&0x00FF000000FF0000
				binary.LittleEndian.PutUint64(d[x:], v)
			}
			for ; x < row; x += 4 {
				v := binary.LittleEndian.Uint32(s[x:])
				v = v&0xFF00FF00 | (v>>16)&0xFF | (v<<16)&0xFF0000
				binary.LittleEndian.PutUint32(d[x:], v)
			}
		}
		return
	}
	for y := 0; y < h; y++ {
		srcOff := (rc.Y0+y)*fb.Stride + rc.X0*4
		dstOff := y * w * 4
		for x := 0; x < w; x++ {
			s := fb.Pix[srcOff+x*4:]
			d := scratch[dstOff+x*4:]
			d[l.OB] = s[2]
			d[l.OG] = s[1]
			d[l.OR] = s[0]
			if l.OA >= 0 {
				d[l.OA] = s[3]
			}
		}
	}
}

// paintSceneRect repaints one rectangle of the framebuffer: it starts
// from transparent (ARGB) or the background copy (shape mode) and draws
// the whole scene clipped to the rectangle.
func (r *sceneRender) paintSceneRect(s *scene.Scene, rc Rect) {
	var pt time.Time
	if phaseProfOn {
		pt = time.Now()
		defer func() {
			phases.repaintT += profSince(pt)
			phases.repaintPx += int64((rc.X1 - rc.X0) * (rc.Y1 - rc.Y0))
			phases.repaintRects++
		}()
	}
	w, h := rc.X1-rc.X0, rc.Y1-rc.Y0
	if w <= 0 || h <= 0 {
		return
	}
	sub := r.fb.Sub(rc.X0, rc.Y0, rc.X1, rc.Y1)
	// Start from nothing, or from the desktop snapshot in shape mode.
	if r.opaque {
		for y := 0; y < h; y++ {
			srcOff := (rc.Y0+y)*r.w*4 + rc.X0*4
			dstOff := y * sub.Stride
			copy(sub.Pix[dstOff:dstOff+w*4], r.bg[srcOff:srcOff+w*4])
		}
	} else {
		sub.Clear()
	}

	cr := r.cr
	cr.Reset(sub)
	// scene coordinates (origin bottom-left, y up) → device pixels of the
	// sub-image: dy = (sceneH - sy) - rc.Y0, dx = sx - rc.X0.
	cr.Translate(-float64(rc.X0), float64(s.Height)-float64(rc.Y0))
	cr.Scale(1, -1)
	cr.ClipRect(Rect{X1: w, Y1: h})
	s.Draw(cr)
}

// repaintScene applies the scene's accumulated damage to the framebuffer
// and returns it in screen coordinates. Overlaps are merged lightly so
// the flattening cost of a draw pass is paid only a few times per frame.
func (r *sceneRender) repaintScene(s *scene.Scene) []Rect {
	damage := s.ConsumeDamage()
	if len(damage) == 0 {
		return nil
	}
	// Merge only neighbouring damage: the vec rasterizer culls paths
	// outside the paint clip, so every extra merged pixel is real
	// rasterization work — unlike a pass count, which costs little.
	// Neighbouring bulbs still glue together into clusters.
	rects := r.merger.mergeDown(damage, 48)
	out := make([]Rect, len(rects))
	for i, rc := range rects {
		rc = clipRect(rc, r.w, r.h)
		out[i] = rc
		r.paintSceneRect(s, rc)
	}
	return out
}

// flakeDamage returns the union of the old and new box of every flake,
// updating the position history. Flakes that are gone since the last
// frame contribute only their old box.
func (r *sceneRender) flakeDamage(sim *scene.Sim) []Rect {
	n := sim.Count
	if cap(r.px) < n+64 {
		r.px = make([]float32, n+128)
		r.py = make([]float32, n+128)
		r.pd = make([]float32, n+128)
	}
	r.boxes = r.boxes[:0]
	for i := 0; i < n; i++ {
		cur := flakeBox(sim.X[i], sim.Y[i], sim.D[i], r.w, r.h)
		if i < r.pn {
			old := flakeBox(r.px[i], r.py[i], r.pd[i], r.w, r.h)
			cur = unionRects(cur, old)
		}
		if !cur.Empty() {
			r.boxes = append(r.boxes, cur)
		}
		r.px[i], r.py[i], r.pd[i] = sim.X[i], sim.Y[i], sim.D[i]
	}
	// Flakes that are gone since the last frame: erase where they were.
	for i := n; i < r.pn; i++ {
		if b := flakeBox(r.px[i], r.py[i], r.pd[i], r.w, r.h); !b.Empty() {
			r.boxes = append(r.boxes, b)
		}
	}
	r.pn = n
	return r.boxes
}

// frame computes what has to be pushed for this frame: the merged union
// of the scene damage and the flake movement.
func (r *sceneRender) frame(s *scene.Scene, maxRects int) []Rect {
	sceneRects := r.repaintScene(s)
	r.drawer.prepare(s.Flakes)
	flakeRects := r.flakeDamage(s.Flakes)
	total := len(sceneRects) + len(flakeRects)
	if total == 0 {
		return nil
	}
	if cap(r.union) < total {
		r.union = make([]Rect, total+64)
	}
	r.union = r.union[:0]
	r.union = append(r.union, sceneRects...)
	r.union = append(r.union, flakeRects...)
	merged := r.merger.mergeDown(r.union, maxRects)
	out := make([]Rect, len(merged))
	copy(out, merged)
	return out
}

// drawRect renders one rectangle of the frame into the scratch buffer in
// the window's pixel layout: the framebuffer content plus the flakes.
func (r *sceneRender) drawRect(s *scene.Scene, rc Rect) ([]byte, int, int) {
	w, h := rc.X1-rc.X0, rc.Y1-rc.Y0
	if cap(r.scratch) < w*h*4 {
		r.scratch = make([]byte, w*h*4)
	}
	buf := r.scratch[:w*h*4]
	r.drawRectInto(s, rc, buf)
	return buf, w, h
}

// drawRectInto renders one rectangle of the frame into buf (len w·h·4,
// tight stride) — the framebuffer content plus the flakes. Rendering
// directly into the shared memory zone saves a full copy of every pushed
// pixel per frame.
func (r *sceneRender) drawRectInto(s *scene.Scene, rc Rect, buf []byte) {
	w, h := rc.X1-rc.X0, rc.Y1-rc.Y0
	r.copyConvert(buf, rc)
	if phaseProfOn {
		pt := time.Now()
		r.drawer.drawFlakes(buf, w*4, rc)
		phases.flakesT += profSince(pt)
		phases.flakePx += int64(w * h)
	} else {
		r.drawer.drawFlakes(buf, w*4, rc)
	}
}

// contentRects computes what is visible right now (shape mode): the scene
// content boxes plus the current flake boxes, merged.
func (r *sceneRender) contentRects(s *scene.Scene, maxRects int) []Rect {
	boxes := s.VisibleScreenBoxes()
	out := make([]Rect, 0, len(boxes)+s.Flakes.Count)
	out = append(out, boxes...)
	sim := s.Flakes
	for i := 0; i < sim.Count; i++ {
		if b := flakeBox(sim.X[i], sim.Y[i], sim.D[i], r.w, r.h); !b.Empty() {
			out = append(out, b)
		}
	}
	if len(out) == 0 {
		return nil
	}
	merged := r.merger.mergeDown(out, maxRects)
	res := make([]Rect, len(merged))
	copy(res, merged)
	return res
}
