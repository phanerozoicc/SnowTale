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

// pt is a flattened-path vertex in device space scaled by ss.
type pt struct{ x, y float64 }

// subpath is one flattened polygonal chain.
type subpath struct {
	pts    []pt
	closed bool
}

// path is the current path, in user-space construction order. Elements are
// stored flattened in user space; the CTM is applied at paint time.
type path struct {
	subs   []subpath
	curX   float64
	curY   float64
	startX float64
	startY float64
	open   bool
}

func (p *path) moveTo(x, y float64) {
	p.curX, p.curY = x, y
	p.startX, p.startY = x, y
	p.open = true
}

func (p *path) lineTo(x, y float64) {
	if !p.open {
		p.moveTo(x, y)
		return
	}
	n := len(p.subs)
	if n == 0 || len(p.subs[n-1].pts) == 0 || p.subs[n-1].closed {
		p.subs = append(p.subs, subpath{pts: make([]pt, 0, 16)})
		p.subs[len(p.subs)-1].pts = append(p.subs[len(p.subs)-1].pts, pt{p.curX, p.curY})
	}
	last := &p.subs[len(p.subs)-1]
	last.pts = append(last.pts, pt{x, y})
	p.curX, p.curY = x, y
}

// quadTo appends a quadratic bezier, flattened by subdivision.
func (p *path) quadTo(cx, cy, x, y float64) {
	x0, y0 := p.curX, p.curY
	if !p.open {
		x0, y0 = x, y
		p.moveTo(x, y)
		return
	}
	// Segment count from the control polygon length, roughly 8 per 100 px.
	d := math.Hypot(cx-x0, cy-y0) + math.Hypot(x-cx, y-cy)
	n := int(d/6) + 2
	if n > 64 {
		n = 64
	}
	for i := 1; i <= n; i++ {
		t := float64(i) / float64(n)
		u := 1 - t
		px := u*u*x0 + 2*u*t*cx + t*t*x
		py := u*u*y0 + 2*u*t*cy + t*t*y
		p.lineTo(px, py)
	}
}

// cubicTo appends a cubic bezier, flattened.
func (p *path) cubicTo(x1, y1, x2, y2, x, y float64) {
	x0, y0 := p.curX, p.curY
	if !p.open {
		p.moveTo(x, y)
		return
	}
	d := math.Hypot(x1-x0, y1-y0) + math.Hypot(x2-x1, y2-y1) + math.Hypot(x-x2, y-y2)
	n := int(d/6) + 2
	if n > 64 {
		n = 64
	}
	for i := 1; i <= n; i++ {
		t := float64(i) / float64(n)
		u := 1 - t
		px := u*u*u*x0 + 3*u*u*t*x1 + 3*u*t*t*x2 + t*t*t*x
		py := u*u*u*y0 + 3*u*u*t*y1 + 3*u*t*t*y2 + t*t*t*y
		p.lineTo(px, py)
	}
}

func (p *path) closePath() {
	if len(p.subs) > 0 {
		p.subs[len(p.subs)-1].closed = true
	}
	p.curX, p.curY = p.startX, p.startY
	p.open = false
}

// arc appends a circular arc (angles in radians, cairo direction: increasing
// angle is clockwise in cairo.s y-down space; here it simply interpolates).
func (p *path) arc(cx, cy, r, a0, a1 float64) {
	span := a1 - a0
	n := int(math.Abs(span)*r/3) + 2
	if n > 128 {
		n = 128
	}
	for i := 0; i <= n; i++ {
		a := a0 + span*float64(i)/float64(n)
		sn, cs := fastSinCos(a)
		x := cx + cs*r
		y := cy + sn*r
		if i == 0 && !p.open {
			p.moveTo(x, y)
		} else {
			p.lineTo(x, y)
		}
	}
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

	// scratch mask reused across paints
	mask []uint8
	mw   int
	mh   int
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
	c.p = path{}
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

// ----- path construction (user space) -----

// NewPath clears the current path.
func (c *Ctx) NewPath() { c.p = path{} }

// MoveTo starts a new subpath.
func (c *Ctx) MoveTo(x, y float64) { c.p.moveTo(x, y) }

// LineTo appends a line.
func (c *Ctx) LineTo(x, y float64) { c.p.lineTo(x, y) }

// QuadTo appends a quadratic bezier.
func (c *Ctx) QuadTo(cx, cy, x, y float64) { c.p.quadTo(cx, cy, x, y) }

// CurveTo appends a cubic bezier.
func (c *Ctx) CurveTo(x1, y1, x2, y2, x, y float64) { c.p.cubicTo(x1, y1, x2, y2, x, y) }

// ClosePath closes the current subpath.
func (c *Ctx) ClosePath() { c.p.closePath() }

// Arc appends a circular arc.
func (c *Ctx) Arc(cx, cy, r, a0, a1 float64) { c.p.arc(cx, cy, r, a0, a1) }

// Rectangle appends an axis-aligned rectangle.
func (c *Ctx) Rectangle(x, y, w, h float64) {
	c.p.moveTo(x, y)
	c.p.lineTo(x+w, y)
	c.p.lineTo(x+w, y+h)
	c.p.lineTo(x, y+h)
	c.p.closePath()
}

// CurrentPoint returns the path's current point.
func (c *Ctx) CurrentPoint() (float64, float64) { return c.p.curX, c.p.curY }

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
