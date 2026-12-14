package vec

import "math"

// Trigonometry lookup: flattening paths (arcs, stroke caps) evaluates
// sine and cosine thousands of times per frame at coarse angular steps,
// so a 4096-entry table trades invisible error for a large constant
// factor. Angles wrap; the error stays under 1e-3 radians.
const trigN = 4096

var trigSin, trigCos [trigN]float64

func init() {
	for i := 0; i < trigN; i++ {
		a := 2 * math.Pi * float64(i) / trigN
		trigSin[i] = math.Sin(a)
		trigCos[i] = math.Cos(a)
	}
}

func fastSinCos(a float64) (sin, cos float64) {
	i := int(a*(trigN/(2*math.Pi))+0.5) & (trigN - 1)
	return trigSin[i], trigCos[i]
}

// pt is a flattened-path vertex in device pixels.
type pt struct{ x, y float64 }

// subpath is one flattened polygonal chain.
type subpath struct {
	pts    []pt
	closed bool
}

// path is the current path, flattened in DEVICE space: the transform of
// the moment each element was appended is baked into the points (cairo
// semantics — paint.Ellipse relies on it, scaling a unit arc inside a
// save/restore). The point slices are retained across NewPath so drawing
// the same scene over and over allocates nothing.
type path struct {
	subs []subpath // retained buffer; only the first n are live
	n    int       // live subpath count
	curX float64   // device-space current point
	curY float64
	ux   float64 // user-space current point (for CurrentPoint)
	uy   float64
	open bool
}

func (p *path) reset() {
	for i := 0; i < p.n; i++ {
		p.subs[i].pts = p.subs[i].pts[:0]
		p.subs[i].closed = false
	}
	p.n = 0
	p.open = false
}

// grow returns the subpath the next point appends to, starting a new one
// (reusing a retained slot) when the current point is not attached yet.
func (p *path) grow() *subpath {
	if p.n > 0 {
		last := &p.subs[p.n-1]
		if len(last.pts) > 0 && !last.closed {
			return last
		}
	}
	var s *subpath
	if p.n < len(p.subs) {
		s = &p.subs[p.n]
	} else {
		p.subs = append(p.subs, subpath{pts: make([]pt, 0, 32)})
		s = &p.subs[len(p.subs)-1]
	}
	s.pts = s.pts[:0]
	s.closed = false
	p.n++
	return s
}

func (p *path) moveTo(dx, dy, ux, uy float64) {
	p.curX, p.curY = dx, dy
	p.ux, p.uy = ux, uy
	p.open = true
}

func (p *path) lineTo(dx, dy, ux, uy float64) {
	if !p.open {
		p.moveTo(dx, dy, ux, uy)
		return
	}
	s := p.grow()
	if len(s.pts) == 0 {
		s.pts = append(s.pts, pt{p.curX, p.curY})
	}
	s.pts = append(s.pts, pt{dx, dy})
	p.curX, p.curY = dx, dy
	p.ux, p.uy = ux, uy
}

// quadTo appends a quadratic bezier, flattened by subdivision. All points
// are device space; the segment count follows the device-space control
// polygon so a scaled-up curve stays smooth.
func (p *path) quadTo(cx, cy, x, y, ux, uy float64) {
	if !p.open {
		p.moveTo(x, y, ux, uy)
		return
	}
	x0, y0 := p.curX, p.curY
	d := math.Hypot(cx-x0, cy-y0) + math.Hypot(x-cx, y-cy)
	n := int(d/6) + 2
	if n > 64 {
		n = 64
	}
	s := p.grow()
	if len(s.pts) == 0 {
		s.pts = append(s.pts, pt{x0, y0})
	}
	for i := 1; i <= n; i++ {
		t := float64(i) / float64(n)
		u := 1 - t
		s.pts = append(s.pts, pt{u*u*x0 + 2*u*t*cx + t*t*x, u*u*y0 + 2*u*t*cy + t*t*y})
	}
	p.curX, p.curY = x, y
	p.ux, p.uy = ux, uy
}

// cubicTo appends a cubic bezier, flattened.
func (p *path) cubicTo(x1, y1, x2, y2, x, y, ux, uy float64) {
	if !p.open {
		p.moveTo(x, y, ux, uy)
		return
	}
	x0, y0 := p.curX, p.curY
	d := math.Hypot(x1-x0, y1-y0) + math.Hypot(x2-x1, y2-y1) + math.Hypot(x-x2, y-y2)
	n := int(d/6) + 2
	if n > 64 {
		n = 64
	}
	s := p.grow()
	if len(s.pts) == 0 {
		s.pts = append(s.pts, pt{x0, y0})
	}
	for i := 1; i <= n; i++ {
		t := float64(i) / float64(n)
		u := 1 - t
		s.pts = append(s.pts, pt{
			u*u*u*x0 + 3*u*u*t*x1 + 3*u*t*t*x2 + t*t*t*x,
			u*u*u*y0 + 3*u*u*t*y1 + 3*u*t*t*y2 + t*t*t*y,
		})
	}
	p.curX, p.curY = x, y
	p.ux, p.uy = ux, uy
}

func (p *path) closePath() {
	if p.n > 0 {
		p.subs[p.n-1].closed = true
	}
	p.open = false
}

// arc appends a circular arc, flattened in device space: cx, cy are
// device coordinates, ux, uy the user-space end position, rdev the
// device-space radius estimate for the flattening granularity.
func (p *path) arc(cx, cy, rdev, a0, a1, ux, uy float64, m Matrix, ucx, ucy, ur float64) {
	span := a1 - a0
	n := int(math.Abs(span)*rdev/3) + 2
	if n > 128 {
		n = 128
	}
	for i := 0; i <= n; i++ {
		a := a0 + span*float64(i)/float64(n)
		sn, cs := fastSinCos(a)
		// Flatten in user space, then transform, so non-uniform scales
		// (the ellipse idiom) keep their exact shape.
		px, py := m.Apply(ucx+cs*ur, ucy+sn*ur)
		if i == 0 && !p.open {
			p.moveTo(px, py, ux, uy)
		} else {
			p.lineTo(px, py, ux, uy)
		}
	}
	// The arc's user-space end point for the next segment.
	p.ux, p.uy = ux, uy
}

// gstate is the cairo graphics state that Save/Restore covers.
type gstate struct {
	m        Matrix
	op       Operator
	clip     *Image // alpha mask aligned with the target image, or nil
	clipRect Rect   // intersection of rectangular clips (fast path)
}

// Ctx draws into one image.
type Ctx struct {
	img    *Image
	st     gstate
	stack  []gstate
	p      path
	src    Pattern
	hasSrc bool
	lineW  float64

	// group compositing
	groups []groupCtx

	// scratch reused across paints (single-threaded renderer)
	mask      []uint8
	mw        int
	mh        int
	flatSubs  []subpath // culled views into the path
	rast      rastScratch
	strokeSub []subpath // stroke outline polygons, retained
	sn        int       // live stroke subpath count
	blitCols  []colTap  // per-column taps of a DrawImage pass
}

type groupCtx struct {
	saved *Image // the target to return to
	img   *Image // the group's own surface
	pat   Pattern
}

// NewCtx creates a drawing context for img.
func NewCtx(img *Image) *Ctx {
	c := &Ctx{img: img}
	c.Reset(img)
	return c
}

// Reset rebinds the context to an image with a pristine graphics state.
// Reusing one context avoids allocating a new one for every repaint.
func (c *Ctx) Reset(img *Image) {
	c.img = img
	c.st = gstate{m: Identity(), op: Over, clipRect: Rect{0, 0, img.W, img.H}}
	c.stack = c.stack[:0]
	c.p.reset()
	c.src = nil
	c.hasSrc = false
	c.lineW = 0
	c.groups = c.groups[:0]
}

// Image returns the target image.
func (c *Ctx) Image() *Image { return c.img }

// Save pushes the graphics state.
func (c *Ctx) Save() {
	c.stack = append(c.stack, c.st)
}

// Restore pops the graphics state.
func (c *Ctx) Restore() {
	n := len(c.stack)
	if n == 0 {
		return
	}
	c.st = c.stack[n-1]
	c.stack = c.stack[:n-1]
}

// Transform composition: new transforms apply in user space, like cairo —
// cr.translate(x,y) then drawing at origin lands at (x,y) in the old space.
func (c *Ctx) Translate(x, y float64) { c.st.m = c.st.m.Mul(translate(x, y)) }
func (c *Ctx) Rotate(rad float64)     { c.st.m = c.st.m.Mul(rotate(rad)) }
func (c *Ctx) Scale(x, y float64)     { c.st.m = c.st.m.Mul(scale(x, y)) }

// SetOperator selects the blending mode.
func (c *Ctx) SetOperator(op Operator) { c.st.op = op }

// Operator returns the current operator.
func (c *Ctx) GetOperator() Operator { return c.st.op }

// ----- path construction (user space in, device space stored) -----

// NewPath clears the current path. The point memory is retained.
func (c *Ctx) NewPath() { c.p.reset() }

// MoveTo starts a new subpath.
func (c *Ctx) MoveTo(x, y float64) {
	dx, dy := c.st.m.Apply(x, y)
	c.p.moveTo(dx, dy, x, y)
}

// LineTo appends a line.
func (c *Ctx) LineTo(x, y float64) {
	dx, dy := c.st.m.Apply(x, y)
	c.p.lineTo(dx, dy, x, y)
}

// QuadTo appends a quadratic bezier.
func (c *Ctx) QuadTo(cx, cy, x, y float64) {
	m := c.st.m
	dcx, dcy := m.Apply(cx, cy)
	dx, dy := m.Apply(x, y)
	c.p.quadTo(dcx, dcy, dx, dy, x, y)
}

// CurveTo appends a cubic bezier.
func (c *Ctx) CurveTo(x1, y1, x2, y2, x, y float64) {
	m := c.st.m
	d1x, d1y := m.Apply(x1, y1)
	d2x, d2y := m.Apply(x2, y2)
	dx, dy := m.Apply(x, y)
	c.p.cubicTo(d1x, d1y, d2x, d2y, dx, dy, x, y)
}

// ClosePath closes the current subpath.
func (c *Ctx) ClosePath() { c.p.closePath() }

// Arc appends a circular arc.
func (c *Ctx) Arc(cx, cy, r, a0, a1 float64) {
	m := c.st.m
	dcx, dcy := m.Apply(cx, cy)
	// The end point in user space, for the chain after the arc.
	ea := a1
	sn, cs := math.Sin(ea), math.Cos(ea)
	ux, uy := cx+cs*r, cy+sn*r
	c.p.arc(dcx, dcy, r*m.scaleFactor(), a0, a1, ux, uy, m, cx, cy, r)
}

// Rectangle appends an axis-aligned rectangle.
func (c *Ctx) Rectangle(x, y, w, h float64) {
	c.MoveTo(x, y)
	c.LineTo(x+w, y)
	c.LineTo(x+w, y+h)
	c.LineTo(x, y+h)
	c.ClosePath()
}

// CurrentPoint returns the path's current point in user space.
func (c *Ctx) CurrentPoint() (float64, float64) { return c.p.ux, c.p.uy }

// ----- paint sources -----

// SetSourceRGB sets a flat opaque paint.
func (c *Ctx) SetSourceRGB(r, g, b float64) {
	c.src = Solid(Color{r, g, b, 1}, 1)
	c.hasSrc = true
}

// SetSourceRGBA sets a flat paint with alpha.
func (c *Ctx) SetSourceRGBA(r, g, b, a float64) {
	c.src = Solid(Color{r, g, b, a}, 1)
	c.hasSrc = true
}

// SetSource installs a pattern.
func (c *Ctx) SetSource(p Pattern) {
	c.src = p
	c.hasSrc = true
}

// scaleFactor estimates the device scale of the CTM for stroke widths.
func (m Matrix) scaleFactor() float64 {
	sx := math.Hypot(m.A, m.B)
	sy := math.Hypot(m.C, m.D)
	if sx == 0 || sy == 0 {
		return sx + sy
	}
	return (sx + sy) / 2
}

// UserClipRect returns the current rectangular clip in user space,
// padded by pad user units. Drawing code uses it to skip construction of
// geometry that cannot be visible in this repaint.
func (c *Ctx) UserClipRect(pad float64) (x0, y0, x1, y1 float64) {
	r := c.st.clipRect
	inv := c.st.m.Invert()
	x0, y0 = math.Inf(1), math.Inf(1)
	x1, y1 = math.Inf(-1), math.Inf(-1)
	for _, q := range [4][2]float64{
		{float64(r.X0), float64(r.Y0)}, {float64(r.X1), float64(r.Y0)},
		{float64(r.X0), float64(r.Y1)}, {float64(r.X1), float64(r.Y1)},
	} {
		x, y := inv.Apply(q[0], q[1])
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
	return x0 - pad, y0 - pad, x1 + pad, y1 + pad
}
