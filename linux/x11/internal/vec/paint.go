package vec

import (
	"math"
)

// All rasterization happens in supersample space: device pixels scaled by
// ss on both axes. Masks are ss-resolution coverage bitmaps (0/1 per cell).

// flat returns the current path's subpaths (already flattened in device
// space at construction) with the bounding rect in device pixels,
// unclipped and padded for AA. Subpaths whose bounding box falls entirely
// outside the clip rectangle are dropped: the scene redraws everything
// inside small damaged rectangles, and this culling is what keeps a
// full-screen scene affordable.
//
// The returned slices are views into the path's retained memory — valid
// until the next path mutation, which is exactly the paint's lifetime.
func (c *Ctx) flat() ([]subpath, Rect) {
	clip := c.st.clipRect
	c.flatSubs = c.flatSubs[:0]
	var r Rect
	first := true
	grow := func(px, py int) {
		if first {
			r = Rect{px, py, px + 1, py + 1}
			first = false
			return
		}
		if px < r.X0 {
			r.X0 = px
		}
		if py < r.Y0 {
			r.Y0 = py
		}
		if px+1 > r.X1 {
			r.X1 = px + 1
		}
		if py+1 > r.Y1 {
			r.Y1 = py + 1
		}
	}
	for si := 0; si < c.p.n; si++ {
		s := &c.p.subs[si]
		if len(s.pts) < 2 {
			continue
		}
		// Device-space bounding box of the flattened points.
		x0, y0 := s.pts[0].x, s.pts[0].y
		x1, y1 := x0, y0
		for _, p := range s.pts[1:] {
			if p.x < x0 {
				x0 = p.x
			}
			if p.x > x1 {
				x1 = p.x
			}
			if p.y < y0 {
				y0 = p.y
			}
			if p.y > y1 {
				y1 = p.y
			}
		}
		// Strokes grow by half the line width; be conservative and pad
		// by it plus antialiasing for both fills and strokes.
		pad := c.lineW*c.st.m.scaleFactor()*0.5 + 2
		if x1+pad < float64(clip.X0) || x0-pad > float64(clip.X1) ||
			y1+pad < float64(clip.Y0) || y0-pad > float64(clip.Y1) {
			continue
		}
		c.flatSubs = append(c.flatSubs, *s)
		for _, p := range s.pts {
			grow(int(math.Floor(p.x)), int(math.Floor(p.y)))
		}
	}
	if !first {
		r.X0--
		r.Y0--
		r.X1++
		r.Y1++
	}
	return c.flatSubs, r
}

// strokeOutline turns flattened device-space subpaths into stroke-outline
// polygons in ss space: every segment becomes a capsule (rectangle plus
// semicircle fans), so joins and caps are round. w is the device-space
// width in pixels. Polygons reuse the context's retained buffers.
func (c *Ctx) strokeOutline(subs []subpath, w float64) []subpath {
	hw := w * ss / 2
	if hw < 0.4 {
		hw = 0.4
	}
	// Reuse the retained subpath slots.
	for i := 0; i < c.sn; i++ {
		c.strokeSub[i].pts = c.strokeSub[i].pts[:0]
	}
	c.sn = 0
	slot := func() *subpath {
		var s *subpath
		if c.sn < len(c.strokeSub) {
			s = &c.strokeSub[c.sn]
		} else {
			c.strokeSub = append(c.strokeSub, subpath{pts: make([]pt, 0, 8)})
			s = &c.strokeSub[len(c.strokeSub)-1]
		}
		s.pts = s.pts[:0]
		s.closed = true
		c.sn++
		return s
	}
	emitCap := func(cx, cy, a0 float64) {
		fan := slot()
		n := 6
		for i := 0; i <= n; i++ {
			a := a0 + math.Pi*float64(i)/float64(n)
			sn, cs := fastSinCos(a)
			fan.pts = append(fan.pts, pt{cx + cs*hw, cy + sn*hw})
		}
	}
	for si := range subs {
		s := &subs[si]
		pts := s.pts
		n := len(pts)
		if n < 2 {
			continue
		}
		lim := n - 1
		if s.closed {
			lim = n
		}
		for i := 0; i < lim; i++ {
			a := pts[i]
			b := pts[(i+1)%n]
			// Up to ss space once per endpoint.
			ax, ay := a.x*ss, a.y*ss
			bx, by := b.x*ss, b.y*ss
			dx, dy := bx-ax, by-ay
			l := math.Hypot(dx, dy)
			if l < 1e-6 {
				continue
			}
			nx, ny := -dy/l*hw, dx/l*hw
			rect := slot()
			rect.pts = append(rect.pts,
				pt{ax + nx, ay + ny},
				pt{bx + nx, by + ny},
				pt{bx - nx, by - ny},
				pt{ax - nx, ay - ny},
			)
			ang := math.Atan2(dy, dx)
			// Round joins: at an interior vertex the two adjacent capsules
			// already overlap; the fan is only needed when the direction
			// changes enough to open a notch — and always at the ends of
			// an open subpath, where the cap is the visible round end.
			interior := s.closed || (i > 0 && i < n-1)
			sharp := true
			if interior && lim > 1 {
				pa := pts[(i-1+n)%n]
				pdx, pdy := a.x-pa.x, a.y-pa.y
				pl := math.Hypot(pdx, pdy)
				if pl > 1e-6 {
					cosv := (pdx*dx + pdy*dy) / (pl * l)
					sharp = cosv < 0.94 // ~20 degrees
				}
			}
			if !interior || sharp {
				emitCap(bx, by, ang-math.Pi/2)
				emitCap(ax, ay, ang+math.Pi/2)
			} else {
				// Gentle interior joint: one fan at the shared vertex
				// covers the small notch.
				emitCap(ax, ay, ang+math.Pi/2)
			}
		}
	}
	return c.strokeSub[:c.sn]
}

// maskFor returns a scratch coverage bitmap of sw×sh ss cells, zeroed.
func (c *Ctx) maskFor(sw, sh int) []uint8 {
	n := sw * sh
	if cap(c.mask) < n {
		c.mask = make([]uint8, n)
	} else {
		c.mask = c.mask[:n]
		for i := range c.mask {
			c.mask[i] = 0
		}
	}
	return c.mask
}

type xing struct {
	x float64
	d int
}

// rastScratch is rasterize's retained workspace: the per-scanline edge
// buckets (themselves slices of retained edges) and the active set.
type rastScratch struct {
	buckets [][]rastEdge
	active  []rastEdge
	xings   []xing
}

type rastEdge struct {
	x     float64 // x at the current scanline
	dxdy  float64 // x advance per scanline
	until int     // first scanline the edge no longer covers
	d     int8
}

// rasterize fills the sw×sh mask (ss cells, origin x0,y0 in device pixels)
// with the coverage of subs, nonzero winding, subpaths unioned. subs for
// fills are device-space (scaled by ss inside); stroke outlines are
// already in ss space — ssScale says which.
//
// Edges are bucketed per scanline once, so a row costs its active edges
// instead of every edge of every subpath — the difference between a
// garland wire over a strip of the screen and the whole wire. Everything
// is reused scratch: no allocation after warmup.
func (c *Ctx) rasterize(mask []uint8, sw, sh, x0, y0 int, subs []subpath, ssScale bool) {
	sx0 := float64(x0 * ss)
	sy0 := float64(y0 * ss)
	sc := float64(ss)
	if ssScale {
		sc = 1
	}

	// Recycle the bucket rows, retaining their backing arrays.
	rs := &c.rast
	for len(rs.buckets) < sh {
		rs.buckets = append(rs.buckets, make([]rastEdge, 0, 16))
	}
	buckets := rs.buckets[:sh]
	for i := range buckets {
		buckets[i] = buckets[i][:0]
	}

	for si := range subs {
		s := &subs[si]
		pts := s.pts
		n := len(pts)
		for i := 0; i < n; i++ {
			if !s.closed && i == n-1 {
				break
			}
			a := pts[i]
			b := pts[(i+1)%n]
			ax, ay := a.x*sc, a.y*sc
			bx, by := b.x*sc, b.y*sc
			if ay == by {
				continue
			}
			// Scanline centers sy0+sy+0.5; the edge covers rows sy where
			// lo <= center < hi.
			lo, hi := ay, by
			dir := int8(1)
			if lo > hi {
				lo, hi = hi, lo
				dir = -1
			}
			first := int(math.Ceil(lo - sy0 - 0.5))
			last := int(math.Ceil(hi - sy0 - 0.5)) // exclusive
			if first < 0 {
				first = 0
			}
			if last > sh {
				last = sh
			}
			if first >= last {
				continue
			}
			inv := (bx - ax) / (by - ay)
			xstart := ax + (sy0+float64(first)+0.5-ay)*inv
			buckets[first] = append(buckets[first], rastEdge{x: xstart, dxdy: inv, until: last, d: dir})
		}
	}

	active := rs.active[:0]
	buf := rs.xings[:0]
	for sy := 0; sy < sh; sy++ {
		active = append(active, buckets[sy]...)
		buf = buf[:0]
		// Collect the crossings of this row and retire finished edges.
		kept := active[:0]
		for _, e := range active {
			if sy >= e.until {
				continue
			}
			buf = append(buf, xing{e.x, int(e.d)})
			kept = append(kept, e)
		}
		active = kept
		if len(buf) == 0 {
			continue
		}
		// The crossings arrive nearly in x order: edges keep their order
		// along most scanlines, so a linear insertion sort beats the
		// reflection-driven generic one many times over.
		for i := 1; i < len(buf); i++ {
			v := buf[i]
			j := i - 1
			for j >= 0 && buf[j].x > v.x {
				buf[j+1] = buf[j]
				j--
			}
			buf[j+1] = v
		}
		row := mask[sy*sw:]
		wind := 0
		for i := 0; i < len(buf); {
			x := buf[i].x
			for i < len(buf) && buf[i].x == x {
				wind += buf[i].d
				i++
			}
			if wind != 0 {
				next := sx0 + float64(sw)
				if i < len(buf) {
					next = buf[i].x
				}
				c0 := int(math.Ceil(x - sx0 - 0.5))
				c1 := int(math.Ceil(next - sx0 - 0.5))
				if c0 < 0 {
					c0 = 0
				}
				if c1 > sw {
					c1 = sw
				}
				for cx := c0; cx < c1; cx++ {
					row[cx] = 1
				}
			}
		}
		// Advance the live edges to the next scanline.
		for i := range active {
			active[i].x += active[i].dxdy
		}
	}
	rs.xings = buf[:0]
	rs.active = active[:0]
}

// compositeMask paints through the w×h device-pixel coverage bitmap
// backing (ss resolution sw×sh) with the given pattern.
// compositeSolid is compositeMask specialized for a flat colour: no
// per-pixel pattern lookup, no floating point in the inner loop. The vast
// majority of the scene's fills are flat, so the generic path below is
// the exception.
func (c *Ctx) compositeSolid(mask []uint8, sw, sh, x0, y0 int, s solid) {
	op := c.st.op
	img := c.img
	clipM := c.st.clip
	w := sw / ss
	h := sh / ss
	// Premultiplied source channels at full coverage, in 8 bit.
	sr := uint32(s.r*255 + 0.5)
	sg := uint32(s.g*255 + 0.5)
	sb := uint32(s.b*255 + 0.5)
	sa := uint32(s.a*255 + 0.5)
	// Full-coverage constants: the interior of a flat fill is most of its
	// pixels, and there the per-pixel scale factors never change.
	fullR := sr * 9 * 255
	fullG := sg * 9 * 255
	fullB := sb * 9 * 255
	fullA := sa * 9 * 255
	fullIA := uint32(2295) - sa*9
	for py := 0; py < h; py++ {
		iy := y0 + py
		if iy < 0 || iy >= img.H {
			continue
		}
		row := img.Pix[iy*img.Stride:]
		var crow []uint8
		if clipM != nil {
			crow = clipM.Pix[iy*clipM.Stride:]
		}
		mr0 := mask[py*ss*sw:]
		mr1 := mask[(py*ss+1)*sw:]
		mr2 := mask[(py*ss+2)*sw:]
		for px := 0; px < w; px++ {
			ix := x0 + px
			if ix < 0 || ix >= img.W {
				continue
			}
			base := px * ss
			// The coverage cells are binary; count them without branches.
			cov := uint32(mr0[base]) + uint32(mr0[base+1]) + uint32(mr0[base+2]) +
				uint32(mr1[base]) + uint32(mr1[base+1]) + uint32(mr1[base+2]) +
				uint32(mr2[base]) + uint32(mr2[base+1]) + uint32(mr2[base+2])
			if cov == 0 {
				continue
			}
			off := ix * 4
			if cov == 9 && clipM == nil {
				if op != Add && sa == 255 {
					// Opaque at full coverage: the destination is replaced.
					row[off] = uint8(sr)
					row[off+1] = uint8(sg)
					row[off+2] = uint8(sb)
					row[off+3] = 255
					continue
				}
				if op != Add {
					row[off] = uint8((fullR + uint32(row[off])*fullIA + 1147) / 2295)
					row[off+1] = uint8((fullG + uint32(row[off+1])*fullIA + 1147) / 2295)
					row[off+2] = uint8((fullB + uint32(row[off+2])*fullIA + 1147) / 2295)
					row[off+3] = uint8((fullA + uint32(row[off+3])*fullIA + 1147) / 2295)
					continue
				}
			}
			// Coverage in ninths. Scale the source by it.
			kr := sr * cov
			kg := sg * cov
			kb := sb * cov
			ka := sa * cov
			// 9*255 = 2295. Effective alpha in 0..255 for the dst scale:
			ia := uint32(2295) - ka
			if clipM != nil {
				cv := uint32(crow[ix*4+3])
				if cv == 0 {
					continue
				}
				kr = kr * cv / 255
				kg = kg * cv / 255
				kb = kb * cv / 255
				ka = ka * cv / 255
				ia = 2295 - ka
			}
			if op == Add {
				add := func(d, s uint32) uint8 {
					v := uint32(d) + s/9
					if v > 255 {
						v = 255
					}
					return uint8(v)
				}
				row[off] = add(uint32(row[off]), kr)
				row[off+1] = add(uint32(row[off+1]), kg)
				row[off+2] = add(uint32(row[off+2]), kb)
				row[off+3] = add(uint32(row[off+3]), ka)
			} else {
				// out = src + dst*(1-a) with everything in units of
				// (1/9)·(1/255): (kr + row*ia/255) / 9, rounding.
				row[off] = uint8((kr*255 + uint32(row[off])*ia + 1147) / 2295)
				row[off+1] = uint8((kg*255 + uint32(row[off+1])*ia + 1147) / 2295)
				row[off+2] = uint8((kb*255 + uint32(row[off+2])*ia + 1147) / 2295)
				row[off+3] = uint8((ka*255 + uint32(row[off+3])*ia + 1147) / 2295)
			}
		}
	}
}

func (c *Ctx) compositeMask(mask []uint8, sw, sh, x0, y0 int, pat Pattern) {
	if s, ok := pat.(solid); ok {
		c.compositeSolid(mask, sw, sh, x0, y0, s)
		return
	}
	inv := c.st.m.Invert()
	op := c.st.op
	img := c.img
	clipM := c.st.clip
	w := sw / ss
	h := sh / ss
	for py := 0; py < h; py++ {
		iy := y0 + py
		if iy < 0 || iy >= img.H {
			continue
		}
		row := img.Pix[iy*img.Stride:]
		var crow []uint8
		if clipM != nil {
			crow = clipM.Pix[iy*clipM.Stride:]
		}
		for px := 0; px < w; px++ {
			ix := x0 + px
			if ix < 0 || ix >= img.W {
				continue
			}
			cov := 0
			for dy := 0; dy < ss; dy++ {
				rw := mask[(py*ss+dy)*sw:]
				base := px * ss
				for dx := 0; dx < ss; dx++ {
					if rw[base+dx] != 0 {
						cov++
					}
				}
			}
			if cov == 0 {
				continue
			}
			cv := float64(cov) / float64(ss*ss)
			if clipM != nil {
				cv *= float64(crow[ix*4+3]) / 255
				if cv <= 0 {
					continue
				}
			}
			ux, uy := inv.Apply(float64(ix)+0.5, float64(iy)+0.5)
			r, g, b, a := pat.at(ux, uy)
			r *= cv
			g *= cv
			b *= cv
			a *= cv
			off := ix * 4
			if op == Add {
				row[off] += uint8(math.Min(255-float64(row[off]), r*255))
				row[off+1] += uint8(math.Min(255-float64(row[off+1]), g*255))
				row[off+2] += uint8(math.Min(255-float64(row[off+2]), b*255))
				row[off+3] += uint8(math.Min(255-float64(row[off+3]), a*255))
			} else {
				ia := 1 - a
				row[off] = uint8(r*255 + float64(row[off])*ia)
				row[off+1] = uint8(g*255 + float64(row[off+1])*ia)
				row[off+2] = uint8(b*255 + float64(row[off+2])*ia)
				row[off+3] = uint8(a*255 + float64(row[off+3])*ia)
			}
		}
	}
}

// paintSubs fills subpaths with the current source, clipped to the current
// clip rectangle. Fill subpaths are device space (ssScale false); stroke
// outlines are ss space (ssScale true). bounds is the device-pixel bbox.
func (c *Ctx) paintSubs(subs []subpath, bounds Rect, ssScale bool) {
	if len(subs) == 0 || !c.hasSrc {
		return
	}
	r := bounds.Intersect(c.st.clipRect)
	r = r.Intersect(Rect{0, 0, c.img.W, c.img.H})
	if r.Empty() {
		return
	}
	w, h := r.X1-r.X0, r.Y1-r.Y0
	sw, sh := w*ss, h*ss
	mask := c.maskFor(sw, sh)
	if profOn {
		profRast(sw * sh)
	}
	c.rasterize(mask, sw, sh, r.X0, r.Y0, subs, ssScale)
	c.compositeMask(mask, sw, sh, r.X0, r.Y0, c.src)
}

// Fill paints the current path and clears it.
func (c *Ctx) Fill() {
	subs, r := c.flat()
	c.paintSubs(subs, r, false)
	c.NewPath()
}

// FillPreserve paints the current path and keeps it.
func (c *Ctx) FillPreserve() {
	subs, r := c.flat()
	c.paintSubs(subs, r, false)
}

// Stroke strokes the current path (round caps and joins) and clears it.
func (c *Ctx) Stroke() {
	c.strokeKeep(false)
}

// StrokePreserve strokes the current path and keeps it.
func (c *Ctx) StrokePreserve() {
	c.strokeKeep(true)
}

func (c *Ctx) strokeKeep(keep bool) {
	w := c.lineW
	if w <= 0 {
		w = 1
	}
	subs, r := c.flat()
	dev := c.strokeOutline(subs, w*c.st.m.scaleFactor())
	if len(dev) == 0 {
		if !keep {
			c.NewPath()
		}
		return
	}
	// The fill bbox plus the stroke inflation bounds the outline.
	hw := w * c.st.m.scaleFactor() / 2
	ri := int(math.Ceil(hw)) + 1
	r.X0 -= ri
	r.Y0 -= ri
	r.X1 += ri
	r.Y1 += ri
	c.paintSubs(dev, r, true)
	if !keep {
		c.NewPath()
	}
}

// SetLineWidth sets the stroke width in user units.
func (c *Ctx) SetLineWidth(w float64) { c.lineW = w }

// LineWidth returns the current stroke width.
func (c *Ctx) LineWidth() float64 { return c.lineW }

// Paint fills the whole clip area with the current source.
func (c *Ctx) Paint() {
	if !c.hasSrc {
		return
	}
	r := c.st.clipRect.Intersect(Rect{0, 0, c.img.W, c.img.H})
	if r.Empty() {
		return
	}
	w, h := r.X1-r.X0, r.Y1-r.Y0
	sw, sh := w*ss, h*ss
	mask := c.maskFor(sw, sh)
	for i := range mask {
		mask[i] = 1
	}
	c.compositeMask(mask, sw, sh, r.X0, r.Y0, c.src)
}

// PaintWithAlpha paints the current source multiplied by alpha.
func (c *Ctx) PaintWithAlpha(alpha float64) {
	if !c.hasSrc {
		return
	}
	if im, ok := c.src.(imgPattern); ok {
		saved := c.src
		im.alphaMul = alpha
		c.src = im
		c.Paint()
		c.src = saved
		return
	}
	if s, ok := c.src.(solid); ok {
		k := alpha
		c.src = solid{s.r * k, s.g * k, s.b * k, s.a * k}
		c.Paint()
		c.src = s
		return
	}
	c.Paint()
}

// Clip intersects the clip with the current path (filled), then clears the path.
func (c *Ctx) Clip() {
	c.ClipPreserve()
	c.NewPath()
}

// ClipPreserve intersects the clip with the current path and keeps it.
func (c *Ctx) ClipPreserve() {
	subs, bounds := c.flat()
	if c.st.clip == nil {
		c.st.clip = NewImage(c.img.W, c.img.H)
		cr := c.st.clipRect
		for y := cr.Y0; y < cr.Y1 && y < c.img.H; y++ {
			if y < 0 {
				continue
			}
			row := c.st.clip.Pix[y*c.st.clip.Stride:]
			for x := cr.X0; x < cr.X1 && x < c.img.W; x++ {
				if x < 0 {
					continue
				}
				row[x*4+3] = 255
			}
		}
	}
	r := bounds.Intersect(Rect{0, 0, c.img.W, c.img.H})
	if r.Empty() {
		for i := range c.st.clip.Pix {
			c.st.clip.Pix[i] = 0
		}
		return
	}
	// Outside the path's bounds the coverage is zero: clear those pixels.
	for y := 0; y < c.img.H; y++ {
		row := c.st.clip.Pix[y*c.st.clip.Stride:]
		if y >= r.Y0 && y < r.Y1 {
			for x := 0; x < r.X0 && x < c.img.W; x++ {
				row[x*4+3] = 0
			}
			for x := r.X1; x < c.img.W; x++ {
				row[x*4+3] = 0
			}
			continue
		}
		for x := 0; x < c.img.W; x++ {
			row[x*4+3] = 0
		}
	}
	w, h := r.X1-r.X0, r.Y1-r.Y0
	sw, sh := w*ss, h*ss
	mask := c.maskFor(sw, sh)
	c.rasterize(mask, sw, sh, r.X0, r.Y0, subs, false)
	for py := 0; py < h; py++ {
		iy := r.Y0 + py
		row := c.st.clip.Pix[iy*c.st.clip.Stride:]
		for px := 0; px < w; px++ {
			ix := r.X0 + px
			cov := 0
			for dy := 0; dy < ss; dy++ {
				rw := mask[(py*ss+dy)*sw:]
				base := px * ss
				for dx := 0; dx < ss; dx++ {
					if rw[base+dx] != 0 {
						cov++
					}
				}
			}
			cv := cov * 255 / (ss * ss)
			off := ix * 4
			row[off+3] = uint8(int(row[off+3]) * cv / 255)
		}
	}
}

// ResetClip clears clipping back to the full image.
func (c *Ctx) ResetClip() {
	c.st.clip = nil
	c.st.clipRect = Rect{0, 0, c.img.W, c.img.H}
}

// ClipRect intersects the rectangular fast-path clip (used by the compositor).
func (c *Ctx) ClipRect(r Rect) {
	c.st.clipRect = c.st.clipRect.Intersect(r)
	if c.st.clip != nil {
		cr := c.st.clipRect
		for y := 0; y < c.img.H; y++ {
			row := c.st.clip.Pix[y*c.st.clip.Stride:]
			if y >= cr.Y0 && y < cr.Y1 {
				for x := 0; x < cr.X0 && x < c.img.W; x++ {
					row[x*4+3] = 0
				}
				for x := cr.X1; x < c.img.W; x++ {
					row[x*4+3] = 0
				}
				continue
			}
			for x := 0; x < c.img.W; x++ {
				row[x*4+3] = 0
			}
		}
	}
}

// imgPattern paints pixels of another image.
type imgPattern struct {
	im       *Image
	alphaMul float64
}

func (p imgPattern) at(x, y float64) (float64, float64, float64, float64) {
	ix, iy := int(x), int(y)
	if ix < 0 || iy < 0 || ix >= p.im.W || iy >= p.im.H {
		return 0, 0, 0, 0
	}
	off := iy*p.im.Stride + ix*4
	a := float64(p.im.Pix[off+3]) / 255 * p.alphaMul
	if a <= 0 {
		return 0, 0, 0, 0
	}
	k := p.alphaMul
	return float64(p.im.Pix[off]) / 255 * k,
		float64(p.im.Pix[off+1]) / 255 * k,
		float64(p.im.Pix[off+2]) / 255 * k,
		a
}

// PushGroup starts drawing into a fresh transparent layer.
func (c *Ctx) PushGroup() {
	g := groupCtx{saved: c.img, img: NewImage(c.img.W, c.img.H), pat: c.src}
	c.groups = append(c.groups, g)
	c.img = g.img
}

// PopGroupToSource ends the group and installs it as the paint source
// (aligned 1:1 with the target).
func (c *Ctx) PopGroupToSource() {
	n := len(c.groups)
	if n == 0 {
		return
	}
	g := c.groups[n-1]
	c.groups = c.groups[:n-1]
	c.img = g.saved
	c.src = imgPattern{im: g.img, alphaMul: 1}
	c.hasSrc = true
}

// DrawImage composites src into the target with the current transform,
// bilinearly resampled: image pixel (0,0) lands at user (0,0), one image
// pixel spans one user unit before the transform. alpha scales every
// channel (the image is premultiplied, so this is a correct fade for both
// source-over and additive blending). Only the rectangular clip applies.
func (c *Ctx) DrawImage(src *Image, alpha float64) {
	if alpha <= 0 {
		return
	}
	// Project the image corners through the CTM for the device bbox.
	m := c.st.m
	fw, fh := float64(src.W), float64(src.H)
	x0, y0 := math.Inf(1), math.Inf(1)
	x1, y1 := math.Inf(-1), math.Inf(-1)
	for _, q := range [4][2]float64{{0, 0}, {fw, 0}, {0, fh}, {fw, fh}} {
		x, y := m.Apply(q[0], q[1])
		if x < x0 {
			x0 = x
		}
		if x > x1 {
			x1 = x
		}
		if y < y0 {
			y0 = y
		}
		if y > y1 {
			y1 = y
		}
	}
	r := Rect{
		int(math.Floor(x0)), int(math.Floor(y0)),
		int(math.Ceil(x1)), int(math.Ceil(y1)),
	}
	r = r.Intersect(c.st.clipRect)
	r = r.Intersect(Rect{0, 0, c.img.W, c.img.H})
	if r.Empty() {
		return
	}
	if profOn {
		profBlit((r.X1 - r.X0) * (r.Y1 - r.Y0))
	}
	inv := m.Invert()
	// Sample at pixel centers; the inverse maps device → image pixels.
	// x' = A x + C y + E; walking a scanline advances x' by A per pixel.
	a, cc := inv.A, inv.C
	e0, f0 := inv.E, inv.F
	b, d := inv.B, inv.D
	op := c.st.op
	dst := c.img
	k := alpha
	if alpha > 1 {
		k = 1
	}
	if b == 0 && cc == 0 {
		// Axis-aligned pass (mirrors included). When the steps are whole
		// image pixels per device pixel, snap the sample origin to exact
		// texel positions: interpolation collapses to point sampling
		// there, so the result is identical up to a sub-pixel shift of
		// at most half a device pixel — invisible for sprite art, and
		// it unlocks the copy path. Moving art renders at pixel
		// resolution either way; static art gains sharpness.
		sx0 := a*(float64(r.X0)+0.5) + e0
		sy0 := d*(float64(r.Y0)+0.5) + f0
		if a == math.Trunc(a) && d == math.Trunc(d) && a != 0 && d != 0 {
			dx := math.Round(sx0) - sx0
			dy := math.Round(sy0) - sy0
			sx0 += dx
			sy0 += dy
			e0 += dx
			f0 += dy
			if profOn {
				profBlitPath((r.X1-r.X0)*(r.Y1-r.Y0), 'c')
			}
			c.blitCopy(src, r, sx0, sy0, int(a), int(d), k, op)
			return
		}
	}
	if b == 0 && cc == 0 {
		// Axis-aligned pass (mirrors included): x depends only on the
		// column, so the horizontal taps are computed once for the whole
		// blit. Per row only the two vertical taps remain.
		w := r.X1 - r.X0
		if cap(c.blitCols) < w {
			c.blitCols = make([]colTap, w+64)
		}
		taps := c.blitCols[:w]
		fwm1 := float64(src.W - 1)
		for i := range taps {
			sx := a*(float64(r.X0+i)+0.5) + e0
			t := &taps[i]
			if sx < -0.5 || sx > float64(src.W)-0.5 {
				t.o0 = -1
				continue
			}
			if sx < 0 {
				sx = 0
			}
			if sx > fwm1 {
				sx = fwm1
			}
			fx := sx - math.Floor(sx)
			xa := int(sx)
			xb := xa + 1
			if xb >= src.W {
				xb = src.W - 1
			}
			t.o0 = xa * 4
			t.o1 = xb * 4
			t.w1 = uint32(fx*256 + 0.5)
			t.w0 = 256 - t.w1
		}
		if profOn {
			profBlitPath((r.X1-r.X0)*(r.Y1-r.Y0), 'a')
		}
		c.blitAxis(src, r, f0, b, d, k, op, taps)
		return
	}
	if profOn {
		profBlitPath((r.X1-r.X0)*(r.Y1-r.Y0), 'f')
	}
	for py := r.Y0; py < r.Y1; py++ {
		row := dst.Pix[py*dst.Stride:]
		// Origin of this scanline in image space (center of first pixel).
		sx := a*(float64(r.X0)+0.5) + cc*(float64(py)+0.5) + e0
		sy := b*(float64(r.X0)+0.5) + d*(float64(py)+0.5) + f0
		c.blitRowAffine(src, row, r.X0, r.X1, sx, sy, a, b, k, op)
	}
}

// colTap is one column's horizontal sampling of an axis-aligned blit:
// the two source column byte offsets and the horizontal weights w0/w1
// (1/256ths) premultiplied by the row's vertical weight into h0/h1
// (1/65536ths) by blitAxis. o0 = -1 marks a column outside the image.
type colTap struct {
	o0, o1 int
	w0, w1 uint32
	h0, h1 uint32
}

// blitAxis composites an axis-aligned image draw with the precomputed
// horizontal taps: per row only the vertical fraction is derived, per
// pixel four weighted byte fetches. All arithmetic is integer fixed
// point: weights are 1/256ths, the channel accumulation 1/65536ths.
func (c *Ctx) blitAxis(src *Image, r Rect, f0, b, d, k float64, op Operator, taps []colTap) {
	dst := c.img
	spix := src.Pix
	stride := src.Stride
	sh := src.H
	fhm1 := float64(sh - 1)
	ka := uint32(k*256 + 0.5)
	if ka > 256 {
		ka = 256
	}
	for py := r.Y0; py < r.Y1; py++ {
		sy := d*(float64(py)+0.5) + f0 + b*(float64(r.X0)+0.5)
		if sy < -0.5 || sy > float64(sh)-0.5 {
			continue
		}
		yc := sy
		if yc < 0 {
			yc = 0
		}
		if yc > fhm1 {
			yc = fhm1
		}
		fy := yc - math.Floor(yc)
		ya := int(yc)
		yb := ya + 1
		if yb >= sh {
			yb = sh - 1
		}
		rowA := spix[ya*stride:]
		rowB := spix[yb*stride:]
		drow := dst.Pix[py*dst.Stride:]
		vb := uint32(fy*256 + 0.5)
		va := 256 - vb
		// Hoist the vertical weight into the per-column horizontal taps:
		// per pixel only one multiply per fetch remains. The rounding of
		// the combined weight is within a 1/65536th of the exact bilinear
		// weight — invisible at 8-bit output.
		for i := range taps {
			taps[i].h0 = taps[i].w0 * va
			taps[i].h1 = taps[i].w1 * va
		}
		for i, t := range taps {
			if t.o0 < 0 {
				continue
			}
			w00 := t.h0 // 1/65536ths of full weight
			w10 := t.h1
			w01 := t.w0 * vb
			w11 := t.w1 * vb
			off := (r.X0 + i) * 4
			// Alpha first: the vast majority of a sprite's pixels is
			// transparent, and a zero alpha zeroes every channel of a
			// premultiplied pixel — skip the rest.
			accA := uint32(rowA[t.o0+3])*w00 + uint32(rowA[t.o1+3])*w10 +
				uint32(rowB[t.o0+3])*w01 + uint32(rowB[t.o1+3])*w11
			sa := accA * ka >> 24
			if sa == 0 {
				continue
			}
			sr := (uint32(rowA[t.o0])*w00 + uint32(rowA[t.o1])*w10 +
				uint32(rowB[t.o0])*w01 + uint32(rowB[t.o1])*w11) * ka >> 24
			sg := (uint32(rowA[t.o0+1])*w00 + uint32(rowA[t.o1+1])*w10 +
				uint32(rowB[t.o0+1])*w01 + uint32(rowB[t.o1+1])*w11) * ka >> 24
			sb := (uint32(rowA[t.o0+2])*w00 + uint32(rowA[t.o1+2])*w10 +
				uint32(rowB[t.o0+2])*w01 + uint32(rowB[t.o1+2])*w11) * ka >> 24
			putpx(drow, off, sr, sg, sb, sa, op)
		}
	}
}

// blitCopy composites an integer-sampled image draw: steps sxstep/systep
// image pixels per device pixel with the samples exactly on texel
// centres, so no interpolation happens - fully opaque pixels copy,
// everything else is one cheap merge. sx, sy is the sample of device
// (r.X0, r.Y0). k scales the alpha (and premultiplied channels) like the
// interpolating paths.
func (c *Ctx) blitCopy(src *Image, r Rect, sx, sy float64, sxstep, systep int, k float64, op Operator) {
	dst := c.img
	isx := int(sx)
	isy := int(sy)
	ka := uint32(k*256 + 0.5)
	if ka > 256 {
		ka = 256
	}
	for py := r.Y0; py < r.Y1; py++ {
		iy := isy + (py-r.Y0)*systep
		if iy < 0 || iy >= src.H {
			continue
		}
		srow := src.Pix[iy*src.Stride:]
		drow := dst.Pix[py*dst.Stride:]
		// Trim the loop to the in-range x run once per row instead of
		// testing every pixel.
		lo, hi := r.X0, r.X1
		if sxstep > 0 {
			for lo < hi && isx+(lo-r.X0)*sxstep < 0 {
				lo++
			}
			for hi > lo && isx+(hi-1-r.X0)*sxstep >= src.W {
				hi--
			}
		} else {
			for lo < hi && isx+(lo-r.X0)*sxstep >= src.W {
				lo++
			}
			for hi > lo && isx+(hi-1-r.X0)*sxstep < 0 {
				hi--
			}
		}
		sxp := isx + (lo-r.X0)*sxstep
		if ka == 256 {
			if op != Add && sxstep == 1 {
				// Step one: runs of fully opaque pixels are a plain memory
				// copy — the interiors of the snow piles and the buddy bodies
				// are most of what this blit moves.
				for ix := lo; ix < hi; {
					so := sxp * 4
					sa := uint32(srow[so+3])
					if sa == 255 {
						span := 1
						for ix+span < hi && srow[(sxp+span)*4+3] == 255 {
							span++
						}
						do := ix * 4
						copy(drow[do:do+span*4], srow[so:so+span*4])
						ix += span
						sxp += span
						continue
					}
					if sa != 0 {
						do := ix * 4
						putpx(drow, do, uint32(srow[so]), uint32(srow[so+1]), uint32(srow[so+2]), sa, op)
					}
					ix++
					sxp++
				}
				continue
			}
			for ix := lo; ix < hi; ix++ {
				so := sxp * 4
				sa := uint32(srow[so+3])
				sxp += sxstep
				if sa == 0 {
					continue
				}
				do := ix * 4
				if op != Add && sa == 255 {
					// Opaque source-over is a plain copy.
					drow[do] = srow[so]
					drow[do+1] = srow[so+1]
					drow[do+2] = srow[so+2]
					drow[do+3] = 255
					continue
				}
				putpx(drow, do, uint32(srow[so]), uint32(srow[so+1]), uint32(srow[so+2]), sa, op)
			}
			continue
		}
		// Alpha-modulated copy (the twinkle fades): scale the premultiplied
		// channels by ka/256 before blending.
		for ix := lo; ix < hi; ix++ {
			so := sxp * 4
			sa := uint32(srow[so+3]) * ka >> 8
			sxp += sxstep
			if sa == 0 {
				continue
			}
			do := ix * 4
			putpx(drow, do,
				uint32(srow[so])*ka>>8, uint32(srow[so+1])*ka>>8,
				uint32(srow[so+2])*ka>>8, sa, op)
		}
	}
}

// putpx blends one premultiplied source pixel (8 bit channels) into dst.
func putpx(d []byte, off int, sr, sg, sb, sa uint32, op Operator) {
	if op == Add {
		if v := uint32(d[off]) + sr; v > 255 {
			d[off] = 255
		} else {
			d[off] = uint8(v)
		}
		if v := uint32(d[off+1]) + sg; v > 255 {
			d[off+1] = 255
		} else {
			d[off+1] = uint8(v)
		}
		if v := uint32(d[off+2]) + sb; v > 255 {
			d[off+2] = 255
		} else {
			d[off+2] = uint8(v)
		}
		if v := uint32(d[off+3]) + sa; v > 255 {
			d[off+3] = 255
		} else {
			d[off+3] = uint8(v)
		}
		return
	}
	if sa == 255 {
		// Fully opaque: the destination contributes nothing.
		d[off] = uint8(sr)
		d[off+1] = uint8(sg)
		d[off+2] = uint8(sb)
		d[off+3] = 255
		return
	}
	ia := 255 - sa
	d[off] = uint8(sr + (uint32(d[off])*ia+127)/255)
	d[off+1] = uint8(sg + (uint32(d[off+1])*ia+127)/255)
	d[off+2] = uint8(sb + (uint32(d[off+2])*ia+127)/255)
	d[off+3] = uint8(sa + (uint32(d[off+3])*ia+127)/255)
}

// blitRowAxis composites one scanline of an axis-aligned (translate,
// scale, mirror) image draw. sx, sy is the first pixel's sample point in
// image space; the sample advances by stepx per pixel. Bilinear, with a
// one-tap fast path for exact integer alignment.
func (c *Ctx) blitRowAxis(src *Image, row []byte, x0, x1 int, sx, sy, stepx float64, k float64, op Operator) {
	if sy < -0.5 || sy > float64(src.H)-0.5 {
		return
	}
	yc := sy
	if yc < 0 {
		yc = 0
	}
	if yc > float64(src.H-1) {
		yc = float64(src.H - 1)
	}
	sw, sh := src.W, src.H
	spix := src.Pix
	stride := src.Stride
	fwm1 := float64(sw - 1)
	for ix := x0; ix < x1; ix++ {
		if sx < -0.5 || sx > float64(sw)-0.5 {
			sx += stepx
			continue
		}
		xc := sx
		if xc < 0 {
			xc = 0
		}
		if xc > fwm1 {
			xc = fwm1
		}
		// Bilinear taps, clamped: edges fade instead of smearing inward.
		fx := xc - math.Floor(xc)
		fy := yc - math.Floor(yc)
		xa := int(xc)
		ya := int(yc)
		xb := xa + 1
		if xb >= sw {
			xb = sw - 1
		}
		yb := ya + 1
		if yb >= sh {
			yb = sh - 1
		}
		w00 := (1 - fx) * (1 - fy)
		w10 := fx * (1 - fy)
		w01 := (1 - fx) * fy
		w11 := fx * fy
		o00 := ya*stride + xa*4
		o10 := ya*stride + xb*4
		o01 := yb*stride + xa*4
		o11 := yb*stride + xb*4
		var acc [4]float64
		for ch := 0; ch < 4; ch++ {
			acc[ch] = float64(spix[o00+ch])*w00 + float64(spix[o10+ch])*w10 +
				float64(spix[o01+ch])*w01 + float64(spix[o11+ch])*w11
		}
		sr := uint32(acc[0] * k)
		sg := uint32(acc[1] * k)
		sb := uint32(acc[2] * k)
		sa := uint32(acc[3] * k)
		if sa != 0 {
			putpx(row, ix*4, sr, sg, sb, sa, op)
		}
		sx += stepx
	}
}

// blitRowAffine composites one scanline of a rotated/sheared image draw,
// advancing both sample coordinates per pixel. Fixed-point weights like
// blitAxis, with the alpha computed first so transparent pixels (most of
// a sprite's bounding box) skip the channel math.
func (c *Ctx) blitRowAffine(src *Image, row []byte, x0, x1 int, sx, sy, stepx, stepy float64, k float64, op Operator) {
	sw, sh := src.W, src.H
	spix := src.Pix
	stride := src.Stride
	fw := float64(sw - 1)
	fh := float64(sh - 1)
	ka := uint32(k*256 + 0.5)
	if ka > 256 {
		ka = 256
	}
	for ix := x0; ix < x1; ix++ {
		if sx >= 0 && sy >= 0 && sx <= fw && sy <= fh {
			fx := sx - math.Floor(sx)
			fy := sy - math.Floor(sy)
			xa := int(sx)
			ya := int(sy)
			xb := xa + 1
			if xb >= sw {
				xb = sw - 1
			}
			yb := ya + 1
			if yb >= sh {
				yb = sh - 1
			}
			// Weights in 1/65536ths.
			wx0 := uint32((1-fx)*256 + 0.5)
			wx1 := 256 - wx0
			wy0 := uint32((1-fy)*256 + 0.5)
			wy1 := 256 - wy0
			w00 := wx0 * wy0
			w10 := wx1 * wy0
			w01 := wx0 * wy1
			w11 := wx1 * wy1
			o00 := ya*stride + xa*4
			o10 := ya*stride + xb*4
			o01 := yb*stride + xa*4
			o11 := yb*stride + xb*4
			accA := uint32(spix[o00+3])*w00 + uint32(spix[o10+3])*w10 +
				uint32(spix[o01+3])*w01 + uint32(spix[o11+3])*w11
			sa := accA * ka >> 24
			if sa != 0 {
				sr := (uint32(spix[o00])*w00 + uint32(spix[o10])*w10 +
					uint32(spix[o01])*w01 + uint32(spix[o11])*w11) * ka >> 24
				sg := (uint32(spix[o00+1])*w00 + uint32(spix[o10+1])*w10 +
					uint32(spix[o01+1])*w01 + uint32(spix[o11+1])*w11) * ka >> 24
				sb := (uint32(spix[o00+2])*w00 + uint32(spix[o10+2])*w10 +
					uint32(spix[o01+2])*w01 + uint32(spix[o11+2])*w11) * ka >> 24
				putpx(row, ix*4, sr, sg, sb, sa, op)
			}
		}
		sx += stepx
		sy += stepy
	}
}
