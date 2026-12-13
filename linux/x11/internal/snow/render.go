package snow

import (
	"math"
	"sort"
)

// Rect is a pixel rectangle on the display, half-open: X0 <= x < X1.
type Rect struct{ X0, Y0, X1, Y1 int }

// W returns the width in pixels.
func (r Rect) W() int { return r.X1 - r.X0 }

// H returns the height in pixels.
func (r Rect) H() int { return r.Y1 - r.Y0 }

// Empty reports whether the rectangle has no pixels.
func (r Rect) Empty() bool { return r.X1 <= r.X0 || r.Y1 <= r.Y0 }

// PixelLayout says where the colour components live inside a 4-byte pixel.
type PixelLayout struct {
	OB, OG, OR int // byte offsets of blue, green and red
	OA         int // byte offset of alpha, or -1 when the pixel has none
}

// Frame is the result of one Layout call.
type Frame struct {
	// Rects are the regions to draw: the flakes' current positions.
	Rects []Rect
	// Old are the regions drawn in the previous frame. Once Rects are on
	// screen only the parts listed in Erase are left to clear (ARGB mode)
	// or restore from the background (shape mode).
	Old []Rect
	// Erase holds the parts of Old that Rects do not cover; it is nil
	// until Erase was called.
	Erase []Rect
	// ids[starts[i]:starts[i+1]] are the flakes that Rects[i] intersects,
	// ordered from the farthest layer to the nearest.
	starts []int32
	ids    []int32
}

// Erase lists the parts of the previous frame's regions that the current
// regions do not cover. The result is valid until the next Erase or Layout.
//
// A frame reaches the screen as many X requests and the server may serve
// other clients between any two of them, so the new regions are drawn first
// and only these parts are cleared afterwards: in between, every flake is
// visible in at least one of its two positions. Clearing the old regions
// first would show a display without snow whenever a compositor or a
// screenshot looks in between, which happens for a whole frame whenever
// the machine is busy.
func (r *Renderer) Erase() []Rect {
	fr := &r.frame
	old, cur := fr.Old, fr.Rects
	r.erase = r.erase[:0]
	if len(old) == 0 {
		fr.Erase = nil
		return nil
	}

	// The picture is constant between two horizontal edges: sweep the
	// bands they form with the set of regions crossing each.
	r.edges = r.edges[:0]
	for _, b := range old {
		r.edges = append(r.edges, b.Y0, b.Y1)
	}
	for _, b := range cur {
		r.edges = append(r.edges, b.Y0, b.Y1)
	}
	sort.Ints(r.edges)
	edges := r.edges[:uniqueInts(r.edges)]
	r.idxOld = byTop(r.idxOld[:0], old)
	r.idxCur = byTop(r.idxCur[:0], cur)
	actOld, actCur := r.actOld[:0], r.actCur[:0]
	oi, ci := 0, 0
	for e := 0; e+1 < len(edges); e++ {
		ya, yb := edges[e], edges[e+1]
		actOld, oi = sweep(actOld, old, r.idxOld, oi, ya)
		actCur, ci = sweep(actCur, cur, r.idxCur, ci, ya)
		if len(actOld) == 0 {
			continue
		}
		if len(actCur) == 0 {
			for _, s := range spans(r.spanOld, actOld) {
				r.erase = append(r.erase, Rect{s.x0, ya, s.x1, yb})
			}
			continue
		}
		spanOld, spanCur := spans(r.spanOld, actOld), spans(r.spanCur, actCur)
		j := 0
		for _, o := range spanOld {
			for j < len(spanCur) && spanCur[j].x1 <= o.x0 {
				j++
			}
			start := o.x0
			for k := j; k < len(spanCur) && spanCur[k].x0 < o.x1; k++ {
				if spanCur[k].x0 > start {
					r.erase = append(r.erase, Rect{start, ya, spanCur[k].x0, yb})
				}
				if spanCur[k].x1 > start {
					start = spanCur[k].x1
				}
			}
			if start < o.x1 {
				r.erase = append(r.erase, Rect{start, ya, o.x1, yb})
			}
		}
	}
	r.actOld, r.actCur = actOld, actCur
	fr.Erase = r.erase
	return r.erase
}

// byTop returns the indices of rs ordered by top edge.
func byTop(dst []int32, rs []Rect) []int32 {
	for i := range rs {
		dst = append(dst, int32(i))
	}
	sort.Slice(dst, func(a, b int) bool { return rs[dst[a]].Y0 < rs[dst[b]].Y0 })
	return dst
}

// sweep keeps the regions of act that cross y, adds those from rs (ordered
// by top edge in by) that cross y too, and returns the position in by where
// the next call continues.
func sweep(act []Rect, rs []Rect, by []int32, at int, y int) ([]Rect, int) {
	k := 0
	for _, b := range act {
		if b.Y1 > y {
			act[k] = b
			k++
		}
	}
	act = act[:k]
	for at < len(by) && rs[by[at]].Y0 <= y {
		if b := rs[by[at]]; b.Y1 > y {
			act = append(act, b)
		}
		at++
	}
	return act, at
}

// span is a run of pixels on one row, half-open like Rect.
type span struct{ x0, x1 int }

// spans returns the union of the horizontal extents of act as sorted,
// disjoint spans. dst is reused; the result is valid until the next call
// with the same slice.
func spans(dst []span, act []Rect) []span {
	dst = dst[:0]
	for _, b := range act {
		dst = append(dst, span{b.X0, b.X1})
	}
	sort.Slice(dst, func(a, b int) bool { return dst[a].x0 < dst[b].x0 })
	k := 0
	for _, s := range dst {
		if k > 0 && s.x0 <= dst[k-1].x1 {
			if s.x1 > dst[k-1].x1 {
				dst[k-1].x1 = s.x1
			}
			continue
		}
		dst[k] = s
		k++
	}
	return dst[:k]
}

// uniqueInts removes duplicates from a sorted slice.
func uniqueInts(s []int) int {
	k := 0
	for _, v := range s {
		if k == 0 || s[k-1] != v {
			s[k] = v
			k++
		}
	}
	return k
}

// NumRects returns the number of regions in the frame.
func (f *Frame) NumRects() int { return len(f.Rects) }

const (
	// cellSize is the edge of a cell of the spatial grid that finds the
	// flakes intersecting a rectangle.
	cellSize = 64
)

// Renderer turns flakes into pixels for one display.
//
// In ARGB mode (opaque == false) every region is rendered from transparent
// and the result is premultiplied, ready for a 32-bit window. In shape mode
// (opaque == true) every region starts as a copy of the background
// snapshot (SetBackground), so the result is opaque and ready for a window
// in the root visual.
type Renderer struct {
	w, h   int
	lay    PixelLayout
	opaque bool
	bg     []byte // w*h*4 bytes, background snapshot (shape mode)

	cols, rows  int
	heads, next []int32
	mark        []int32
	stamp       int32
	box         []Rect

	cache spriteCache

	frame      Frame
	cur, prev  []Rect // alternating Rects buffers (see Layout)
	merged     []Rect
	mergeScr   []Rect
	order      []int32
	candidates []int32

	// scratch of Erase
	erase            []Rect
	edges            []int
	idxOld, idxCur   []int32
	actOld, actCur   []Rect
	spanOld, spanCur []span

	buf []byte
}

// NewRenderer creates a renderer for a w×h display.
func NewRenderer(w, h int, lay PixelLayout, opaque bool) *Renderer {
	if lay.OA < 0 {
		lay.OA = -1
	}
	r := &Renderer{w: w, h: h, lay: lay, opaque: opaque}
	r.grid()
	if opaque {
		r.bg = make([]byte, w*h*4)
	}
	return r
}

// grid (re)creates the spatial grid for the current size.
func (r *Renderer) grid() {
	r.cols = (r.w + cellSize - 1) / cellSize
	r.rows = (r.h + cellSize - 1) / cellSize
	if r.cols < 1 {
		r.cols = 1
	}
	if r.rows < 1 {
		r.rows = 1
	}
	r.heads = make([]int32, r.cols*r.rows)
}

// Size returns the display size.
func (r *Renderer) Size() (w, h int) { return r.w, r.h }

// SetSize resizes the display. The background snapshot is cleared; call
// SetBackground in shape mode.
func (r *Renderer) SetSize(w, h int) {
	if w == r.w && h == r.h {
		return
	}
	r.w, r.h = w, h
	r.grid()
	r.cur, r.prev = r.cur[:0], r.prev[:0]
	r.frame.Old = nil
	if r.opaque {
		r.bg = make([]byte, w*h*4)
	}
}

// Clear forgets the previous frame: nothing has to be erased or restored
// and the next frame starts from an empty screen. Call it after the window
// was cleared.
func (r *Renderer) Clear() {
	r.cur = r.cur[:0]
	r.prev = r.prev[:0]
	r.frame.Old = nil
	r.frame.Rects = nil
}

// Background returns the background snapshot (w*h*4 bytes) for in-place
// updates. It is nil in ARGB mode.
func (r *Renderer) Background() []byte { return r.bg }

// crystalBox returns the pixels a crystal covers.
func (r *Renderer) crystalBox(f *Flake) Rect {
	sp := r.cache.get(f.Size, f.Rot)
	left := iround(f.X) - sp.W/2
	top := iround(f.Y) - sp.H/2
	return r.clip(Rect{left, top, left + sp.W, top + sp.H})
}

// clip limits a rectangle to the display.
func (r *Renderer) clip(b Rect) Rect {
	if b.X0 < 0 {
		b.X0 = 0
	}
	if b.Y0 < 0 {
		b.Y0 = 0
	}
	if b.X1 > r.w {
		b.X1 = r.w
	}
	if b.Y1 > r.h {
		b.Y1 = r.h
	}
	return b
}

// Layout computes the regions to redraw for the flakes' current positions.
// At most maxRects regions are produced: when there are more flakes, the
// neighbouring regions are merged into larger ones.
func (r *Renderer) Layout(flakes []Flake, maxRects int) *Frame {
	n := len(flakes)
	r.stamp++
	if cap(r.next) < n {
		r.next = make([]int32, n+256)
		r.mark = make([]int32, n+256)
		r.box = make([]Rect, n+256)
	}
	next, box := r.next[:n], r.box[:n]
	for i := range r.heads {
		r.heads[i] = -1
	}
	for i := range flakes {
		f := &flakes[i]
		var b Rect
		if f.Crystal {
			b = r.crystalBox(f)
		} else {
			// One pixel of margin around the anti-aliased edge.
			half := 0.5*float64(f.Size) + 1
			b = Rect{
				int(math.Floor(float64(f.X) - half)), int(math.Floor(float64(f.Y) - half)),
				int(math.Ceil(float64(f.X) + half)), int(math.Ceil(float64(f.Y) + half)),
			}
			b = r.clip(b)
		}
		box[i] = b
		if b.Empty() {
			continue
		}
		// Insert into every grid cell the box touches.
		cx0, cx1 := b.X0/cellSize, (b.X1-1)/cellSize
		for cy := b.Y0 / cellSize; cy <= (b.Y1-1)/cellSize; cy++ {
			row := cy * r.cols
			for cx := cx0; cx <= cx1; cx++ {
				cell := row + cx
				next[i] = r.heads[cell]
				r.heads[cell] = int32(i)
			}
		}
	}

	// Regions: one tight rectangle per flake, merged when there are too many.
	r.prev, r.cur = r.cur, r.prev
	fr := &r.frame
	fr.Old = r.prev
	rects := r.cur[:0]
	for i := range box {
		if !box[i].Empty() {
			rects = append(rects, box[i])
		}
	}
	if len(rects) > maxRects {
		m := r.mergeDown(rects, maxRects)
		rects = append(rects[:0], m...)
	}
	r.cur = rects
	fr.Rects = rects

	fr.starts = fr.starts[:0]
	fr.ids = fr.ids[:0]
	fr.starts = append(fr.starts, 0)
	for _, rc := range rects {
		r.find(rc, flakes)
		fr.starts = append(fr.starts, int32(len(fr.ids)))
	}
	return fr
}

// find appends the flakes whose box intersects rc to frame.ids, ordered
// from the farthest layer to the nearest.
func (r *Renderer) find(rc Rect, flakes []Flake) {
	cx0, cx1 := rc.X0/cellSize, (rc.X1-1)/cellSize
	cy0, cy1 := rc.Y0/cellSize, (rc.Y1-1)/cellSize
	out := r.candidates[:0]
	for cy := cy0; cy <= cy1; cy++ {
		row := cy * r.cols
		for cx := cx0; cx <= cx1; cx++ {
			for i := r.heads[row+cx]; i >= 0; i = r.next[i] {
				if r.mark[i] == r.stamp {
					continue
				}
				r.mark[i] = r.stamp
				b := r.box[i]
				if b.X0 < rc.X1 && b.X1 > rc.X0 && b.Y0 < rc.Y1 && b.Y1 > rc.Y0 {
					out = append(out, i)
				}
			}
		}
	}
	// Insertion sort by layer: the lists are short.
	for a := 1; a < len(out); a++ {
		v := out[a]
		kv := flakes[v].Layer
		b := a - 1
		for ; b >= 0 && flakes[out[b]].Layer > kv; b-- {
			out[b+1] = out[b]
		}
		out[b+1] = v
	}
	r.candidates = out
	r.frame.ids = append(r.frame.ids, out...)
}

// area returns a rectangle's area in pixels.
func area(b Rect) int { return b.W() * b.H() }

// union returns the smallest rectangle containing both.
func union(a, b Rect) Rect {
	if b.X0 < a.X0 {
		a.X0 = b.X0
	}
	if b.Y0 < a.Y0 {
		a.Y0 = b.Y0
	}
	if b.X1 > a.X1 {
		a.X1 = b.X1
	}
	if b.Y1 > a.Y1 {
		a.Y1 = b.Y1
	}
	return a
}

// mergeDown merges rectangles until at most maxRects remain. Neighbouring
// rectangles are glued while the union is not much larger than its parts,
// so the extra pixels that have to be redrawn stay limited.
func (r *Renderer) mergeDown(rects []Rect, maxRects int) []Rect {
	// Sort by top edge; merging keeps that order.
	r.order = r.order[:0]
	for i := range rects {
		r.order = append(r.order, int32(i))
	}
	sort.Slice(r.order, func(a, b int) bool { return rects[r.order[a]].Y0 < rects[r.order[b]].Y0 })
	in := r.mergeScr[:0]
	for _, i := range r.order {
		in = append(in, rects[i])
	}
	threshold := 1.3
	for iter := 0; iter < 10; iter++ {
		out := r.merged[:0]
		cur := in[0]
		for _, b := range in[1:] {
			if b.Y0 <= cur.Y1+4 {
				u := union(cur, b)
				if float64(area(u)) <= threshold*float64(area(cur)+area(b)) {
					cur = u
					continue
				}
			}
			out = append(out, cur)
			cur = b
		}
		out = append(out, cur)
		if len(out) <= maxRects {
			r.merged = out
			return out
		}
		// Not enough: start over from the result with a looser threshold.
		threshold *= 1.6
		in, r.merged = out, in
	}
	// Still too many (huge spread-out clouds): group them by force.
	out := r.merged[:0]
	per := (len(in) + maxRects - 1) / maxRects
	if per < 2 {
		per = 2
	}
	for i := 0; i < len(in); i += per {
		cur := in[i]
		for _, b := range in[i+1 : min(i+per, len(in))] {
			cur = union(cur, b)
		}
		out = append(out, cur)
	}
	r.merged = out
	return out
}

func min(a, b int) int {
	if a < b {
		return a
	}
	return b
}

func iround(x float32) int { return int(math.Round(float64(x))) }

// Draw renders Rects[i] of the last Layout into an internal buffer and
// returns it as a w×h image with 4 bytes per pixel and a row stride of w*4.
// The buffer is only valid until the next Draw.
func (r *Renderer) Draw(i int, flakes []Flake) (pix []byte, w, h int) {
	rc := r.frame.Rects[i]
	w, h = rc.W(), rc.H()
	need := w * h * 4
	if cap(r.buf) < need {
		r.buf = make([]byte, need)
	}
	buf := r.buf[:need]
	if r.opaque {
		for y := 0; y < h; y++ {
			src := ((rc.Y0+y)*r.w + rc.X0) * 4
			copy(buf[y*w*4:(y+1)*w*4], r.bg[src:src+w*4])
		}
	} else {
		for j := range buf {
			buf[j] = 0
		}
	}
	ids := r.frame.ids[r.frame.starts[i]:r.frame.starts[i+1]]
	for _, id := range ids {
		f := &flakes[id]
		if f.Alpha <= 0.004 {
			continue
		}
		k8 := uint32(f.Alpha*255 + 0.5)
		if f.Crystal {
			r.blit(buf, w*4, rc, f, k8)
		} else {
			r.soft(buf, w*4, rc, f, k8)
		}
	}
	return buf, w, h
}

// soft blends a round flake into buf (row stride stride bytes).
func (r *Renderer) soft(buf []byte, stride int, rc Rect, f *Flake, k8 uint32) {
	rad := 0.5 * float64(f.Size)
	if rad < 0.3 {
		return
	}
	cx, cy := float64(f.X), float64(f.Y)
	x0, x1, y0, y1 := rc.X0, rc.X1, rc.Y0, rc.Y1
	if v := int(math.Floor(cx-rad)) - 1; v > x0 {
		x0 = v
	}
	if v := int(math.Ceil(cx+rad)) + 1; v < x1 {
		x1 = v
	}
	if v := int(math.Floor(cy-rad)) - 1; v > y0 {
		y0 = v
	}
	if v := int(math.Ceil(cy+rad)) + 1; v < y1 {
		y1 = v
	}
	if x0 >= x1 || y0 >= y1 {
		return
	}
	inv := 255 / (rad * rad)
	l := &r.lay
	for py := y0; py < y1; py++ {
		dy := float64(py) + 0.5 - cy
		row := buf[(py-rc.Y0)*stride+(x0-rc.X0)*4:]
		for i, px := 0, x0; px < x1; i, px = i+1, px+1 {
			dx := float64(px) + 0.5 - cx
			q := int((dx*dx + dy*dy) * inv)
			if q >= 256 {
				continue
			}
			e := &softLUT[q]
			if e.a == 0 {
				continue
			}
			a8 := uint32(e.a) * k8 / 255
			ia := 255 - a8
			p := row[i*4:]
			p[l.OB] = uint8((uint32(e.b)*a8 + uint32(p[l.OB])*ia + 127) / 255)
			p[l.OG] = uint8((uint32(e.g)*a8 + uint32(p[l.OG])*ia + 127) / 255)
			p[l.OR] = uint8((uint32(e.r)*a8 + uint32(p[l.OR])*ia + 127) / 255)
			if l.OA >= 0 {
				p[l.OA] = uint8((a8<<8 - a8 + uint32(p[l.OA])*ia + 127) / 255)
			}
		}
	}
}

// blit blends a crystal into buf (row stride stride bytes). The sprite is
// premultiplied at full opacity; k8 scales it to the flake's opacity.
func (r *Renderer) blit(buf []byte, stride int, rc Rect, f *Flake, k8 uint32) {
	sp := r.cache.get(f.Size, f.Rot)
	b := r.crystalBox(f)
	x0, x1, y0, y1 := b.X0, b.X1, b.Y0, b.Y1
	if x0 < rc.X0 {
		x0 = rc.X0
	}
	if x1 > rc.X1 {
		x1 = rc.X1
	}
	if y0 < rc.Y0 {
		y0 = rc.Y0
	}
	if y1 > rc.Y1 {
		y1 = rc.Y1
	}
	if x0 >= x1 || y0 >= y1 {
		return
	}
	// b was clipped to the display; undo that to find the sprite's origin.
	left := iround(f.X) - sp.W/2
	top := iround(f.Y) - sp.H/2
	l := &r.lay
	for py := y0; py < y1; py++ {
		src := sp.Pix[((py-top)*sp.W+(x0-left))*4:]
		dst := buf[(py-rc.Y0)*stride+(x0-rc.X0)*4:]
		for i := 0; i < x1-x0; i++ {
			pa := uint32(src[i*4+3])
			if pa == 0 {
				continue
			}
			a8 := pa * k8 / 255
			ia := 255 - a8
			p := dst[i*4:]
			p[l.OB] = uint8((uint32(src[i*4+0])*k8 + uint32(p[l.OB])*ia + 127) / 255)
			p[l.OG] = uint8((uint32(src[i*4+1])*k8 + uint32(p[l.OG])*ia + 127) / 255)
			p[l.OR] = uint8((uint32(src[i*4+2])*k8 + uint32(p[l.OR])*ia + 127) / 255)
			if l.OA >= 0 {
				p[l.OA] = uint8((a8<<8 - a8 + uint32(p[l.OA])*ia + 127) / 255)
			}
		}
	}
}
