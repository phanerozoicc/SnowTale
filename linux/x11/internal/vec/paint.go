package vec

import (
	"math"
	"sort"
)

// All rasterization happens in supersample space: device pixels scaled by
// ss on both axes. Masks are ss-resolution coverage bitmaps (0/1 per cell).

// flat transforms the current path into device space at supersample
// resolution and returns the flattened subpaths plus the bounding rect in
// device pixels (unclipped, padded for AA).
func (c *Ctx) flat() ([]subpath, Rect) {
	m := c.st.m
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
	for _, s := range c.p.subs {
		if len(s.pts) < 2 {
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
			fan.pts = append(fan.pts, pt{cx + math.Cos(a)*hw, cy + math.Sin(a)*hw})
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
			// caps at both ends of every segment; the union fill dedupes them
			emitCap(b.x, b.y, ang-math.Pi/2)
			emitCap(a.x, a.y, ang+math.Pi/2)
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
func rasterize(mask []uint8, sw, sh, x0, y0 int, subs []subpath) {
	sx0 := float64(x0 * ss)
	sy0 := float64(y0 * ss)
	buf := make([]xing, 0, 64)
	for sy := 0; sy < sh; sy++ {
		yline := sy0 + float64(sy) + 0.5
		buf = buf[:0]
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
				lo, hi := a.y, b.y
				if lo > hi {
					lo, hi = hi, lo
				}
				if yline < lo || yline >= hi {
					continue
				}
				t := (yline - a.y) / (b.y - a.y)
				x := a.x + t*(b.x-a.x)
				d := 1
				if b.y < a.y {
					d = -1
				}
				buf = append(buf, xing{x, d})
			}
		}
		if len(buf) == 0 {
			continue
		}
		sort.Slice(buf, func(i, j int) bool { return buf[i].x < buf[j].x })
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
	}
}

// compositeMask paints through the w×h device-pixel coverage bitmap
// backing (ss resolution sw×sh) with the given pattern.
func (c *Ctx) compositeMask(mask []uint8, sw, sh, x0, y0 int, pat Pattern) {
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
