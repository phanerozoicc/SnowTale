package vec

import (
	"math"
)

// All rasterization happens in supersample space: device pixels scaled by
// ss on both axes. Masks are ss-resolution coverage bitmaps (0/1 per cell).

// flat transforms the current path into device space at supersample
// resolution and returns the flattened subpaths plus the bounding rect in
// device pixels (unclipped, padded for AA).
//
// Subpaths whose device-space bounding box falls entirely outside the
// clip rectangle are dropped before flattening: the scene redraws
// everything inside small damaged rectangles, and this culling is what
// keeps a full-screen scene affordable. The control-point hull is a
// conservative bound of bezier geometry, so nothing visible is lost.
func (c *Ctx) flat() ([]subpath, Rect) {
	m := c.st.m
	clip := c.st.clipRect
	out := make([]subpath, 0, len(c.p.subs))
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
	for si := range c.p.subs {
		s := &c.p.subs[si]
		if len(s.pts) < 2 {
			continue
		}
		// User-space bounding box of the control points.
		ux0, uy0 := s.pts[0].x, s.pts[0].y
		ux1, uy1 := ux0, uy0
		for _, p := range s.pts[1:] {
			if p.x < ux0 {
				ux0 = p.x
			}
			if p.x > ux1 {
				ux1 = p.x
			}
			if p.y < uy0 {
				uy0 = p.y
			}
			if p.y > uy1 {
				uy1 = p.y
			}
		}
		// An affine map takes a rectangle's extremes at its corners.
		cx0, cy0 := m.Apply(ux0, uy0)
		cx1, cy1 := cx0, cy0
		for _, q := range [3][2]float64{{ux1, uy0}, {ux0, uy1}, {ux1, uy1}} {
			x, y := m.Apply(q[0], q[1])
			if x < cx0 {
				cx0 = x
			}
			if x > cx1 {
				cx1 = x
			}
			if y < cy0 {
				cy0 = y
			}
			if y > cy1 {
				cy1 = y
			}
		}
		// Strokes grow by half the line width; be conservative and pad
		// by it plus antialiasing for both fills and strokes.
		pad := c.lineW*m.scaleFactor()*0.5 + 2
		if cx1+pad < float64(clip.X0) || cx0-pad > float64(clip.X1) ||
			cy1+pad < float64(clip.Y0) || cy0-pad > float64(clip.Y1) {
			continue
		}
		ns := subpath{pts: make([]pt, len(s.pts)), closed: s.closed}
		for i, p := range s.pts {
			x, y := m.Apply(p.x, p.y)
			ns.pts[i] = pt{x * ss, y * ss}
			grow(int(math.Floor(x)), int(math.Floor(y)))
		}
		out = append(out, ns)
	}
	if !first {
		r.X0--
		r.Y0--
		r.X1++
		r.Y1++
	}
	return out, r
}

// strokeOutline turns flattened supersample-space subpaths into
// stroke-outline polygons: every segment becomes a capsule (rectangle plus
// semicircle fans), so joins and caps are round. w is the device-space
// width in pixels.
func strokeOutline(subs []subpath, w float64) []subpath {
	hw := w * ss / 2
	if hw < 0.4 {
		hw = 0.4
	}
	out := make([]subpath, 0, len(subs)*2)
	emitCap := func(cx, cy, a0 float64) {
		fan := subpath{closed: true}
		n := 6
		for i := 0; i <= n; i++ {
			a := a0 + math.Pi*float64(i)/float64(n)
			sn, cs := fastSinCos(a)
			fan.pts = append(fan.pts, pt{cx + cs*hw, cy + sn*hw})
		}
		out = append(out, fan)
	}
	for _, s := range subs {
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
			dx, dy := b.x-a.x, b.y-a.y
			l := math.Hypot(dx, dy)
			if l < 1e-6 {
				continue
			}
			nx, ny := -dy/l*hw, dx/l*hw
			out = append(out, subpath{closed: true, pts: []pt{
				{a.x + nx, a.y + ny},
				{b.x + nx, b.y + ny},
				{b.x - nx, b.y - ny},
				{a.x - nx, a.y - ny},
			}})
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
				emitCap(b.x, b.y, ang-math.Pi/2)
				emitCap(a.x, a.y, ang+math.Pi/2)
			} else {
				// Gentle interior joint: one fan at the shared vertex
				// covers the small notch.
				emitCap(a.x, a.y, ang+math.Pi/2)
			}
		}
	}
	return out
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

// rasterize fills the sw×sh mask (ss cells, origin x0,y0 in device pixels)
// with the coverage of subs (ss coordinates), nonzero winding, subpaths
// unioned.
// rasterize fills the coverage bitmap with the non-zero winding rule.
// Edges are bucketed per scanline once, so a row costs its active edges
// instead of every edge of every subpath — the difference between a
// garland wire over a strip of the screen and the whole wire.
func rasterize(mask []uint8, sw, sh, x0, y0 int, subs []subpath) {
	sx0 := float64(x0 * ss)
	sy0 := float64(y0 * ss)

	// Bucket every non-horizontal edge by its first scanline. Edges are
	// kept as x-at-first-line, inverse slope and direction; a row advances
	// the bucket's edges by their inverse slope.
	type edge struct {
		x     float64 // x at the current scanline
		dxdy  float64 // x advance per scanline
		until int     // first scanline the edge no longer covers
		d     int8
	}
	buckets := make([][]edge, sh)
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
			if a.y == b.y {
				continue
			}
			// Scanline centers sy0+sy+0.5; the edge covers rows sy where
			// lo <= center < hi.
			lo, hi := a.y, b.y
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
			inv := (b.x - a.x) / (b.y - a.y)
			xstart := a.x + (sy0+float64(first)+0.5-a.y)*inv
			buckets[first] = append(buckets[first], edge{x: xstart, dxdy: inv, until: last, d: dir})
		}
	}

	buf := make([]xing, 0, 64)
	active := make([]edge, 0, 64)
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
			// Coverage in ninths. Scale the source by it.
			kr := sr * cov
			kg := sg * uint32(cov)
			kb := sb * uint32(cov)
			ka := sa * uint32(cov)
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
			off := ix * 4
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

// paintSubs fills flattened ss-space subpaths with the current source,
// clipped to the current clip rectangle. bounds is the device-pixel bbox.
func (c *Ctx) paintSubs(subs []subpath, bounds Rect) {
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
	rasterize(mask, sw, sh, r.X0, r.Y0, subs)
	c.compositeMask(mask, sw, sh, r.X0, r.Y0, c.src)
}

// Fill paints the current path and clears it.
func (c *Ctx) Fill() {
	subs, r := c.flat()
	c.paintSubs(subs, r)
	c.NewPath()
}

// FillPreserve paints the current path and keeps it.
func (c *Ctx) FillPreserve() {
	subs, r := c.flat()
	c.paintSubs(subs, r)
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
	subs, _ := c.flat()
	dev := strokeOutline(subs, w*c.st.m.scaleFactor())
	var r Rect
	first := true
	for _, s := range dev {
		for _, p := range s.pts {
			px := int(math.Floor(p.x / ss))
			py := int(math.Floor(p.y / ss))
			if first {
				r = Rect{px, py, px + 1, py + 1}
				first = false
			} else {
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
		}
	}
	if first {
		if !keep {
			c.NewPath()
		}
		return
	}
	r.X0--
	r.Y0--
	r.X1++
	r.Y1++
	c.paintSubs(dev, r)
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
	rasterize(mask, sw, sh, r.X0, r.Y0, subs)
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
