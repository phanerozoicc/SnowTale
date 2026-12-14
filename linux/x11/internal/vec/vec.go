// Package vec is a small anti-aliased 2D vector rasterizer with a
// cairo-like API: paths, transforms, flat and gradient paints, source-over
// and additive blending, clipping and group compositing.
//
// It exists so the SnowTale artwork (ported shape for shape from the macOS
// app's SpriteKit drawing through the GNOME extension's cairo code) can be
// translated literally. Rendering is pure software, premultiplied RGBA,
// with 3x3 supersampling: cheap enough because drawing only ever happens
// inside dirty rectangles.
package vec

import "math"

// Image is a premultiplied RGBA pixel buffer, r byte first.
type Image struct {
	Pix    []uint8
	Stride int // bytes per row
	W, H   int
}

// NewImage allocates a w×h image.
func NewImage(w, h int) *Image {
	if w < 1 {
		w = 1
	}
	if h < 1 {
		h = 1
	}
	return &Image{Pix: make([]uint8, w*h*4), Stride: w * 4, W: w, H: h}
}

// Sub returns the image sharing the rectangle (x0,y0)-(x1,y1) of this one.
func (im *Image) Sub(x0, y0, x1, y1 int) *Image {
	if x0 < 0 {
		x0 = 0
	}
	if y0 < 0 {
		y0 = 0
	}
	if x1 > im.W {
		x1 = im.W
	}
	if y1 > im.H {
		y1 = im.H
	}
	if x0 >= x1 || y0 >= y1 {
		return NewImage(1, 1)
	}
	return &Image{Pix: im.Pix[y0*im.Stride+x0*4:], Stride: im.Stride, W: x1 - x0, H: y1 - y0}
}

// Clear zeroes the image (fully transparent). For a sub-image only the
// rows it actually owns are touched — Pix is the parent's backing array,
// so clearing it wholesale would erase unrelated pixels of the parent.
func (im *Image) Clear() {
	row := im.W * 4
	if row == im.Stride && len(im.Pix) <= im.H*im.Stride {
		for i := range im.Pix[:im.H*im.Stride] {
			im.Pix[i] = 0
		}
		return
	}
	for x := 0; x < row; x++ {
		im.Pix[x] = 0
	}
	for y := 1; y < im.H; y++ {
		copy(im.Pix[y*im.Stride:y*im.Stride+row], im.Pix[:row])
	}
}

// Rect is a half-open pixel rectangle.
type Rect struct{ X0, Y0, X1, Y1 int }

// Empty reports whether the rectangle has no pixels.
func (r Rect) Empty() bool { return r.X1 <= r.X0 || r.Y1 <= r.Y0 }

// Intersect returns the overlap of two rectangles.
func (r Rect) Intersect(o Rect) Rect {
	if o.X0 > r.X0 {
		r.X0 = o.X0
	}
	if o.Y0 > r.Y0 {
		r.Y0 = o.Y0
	}
	if o.X1 < r.X1 {
		r.X1 = o.X1
	}
	if o.Y1 < r.Y1 {
		r.Y1 = o.Y1
	}
	return r
}

// Color is r, g, b, a in 0..1, not premultiplied.
type Color struct{ R, G, B, A float64 }

// RGBA builds a colour, alpha 1.
func RGB(r, g, b float64) Color { return Color{r, g, b, 1} }

// Matrix is the affine transform x' = A x + C y + E, y' = B x + D y + F.
type Matrix struct{ A, B, C, D, E, F float64 }

// Identity is the unit transform.
func Identity() Matrix { return Matrix{1, 0, 0, 1, 0, 0} }

// Mul returns m·n: applying n first, then m.
func (m Matrix) Mul(n Matrix) Matrix {
	return Matrix{
		A: m.A*n.A + m.C*n.B,
		B: m.B*n.A + m.D*n.B,
		C: m.A*n.C + m.C*n.D,
		D: m.B*n.C + m.D*n.D,
		E: m.A*n.E + m.C*n.F + m.E,
		F: m.B*n.E + m.D*n.F + m.F,
	}
}

// Apply transforms a point.
func (m Matrix) Apply(x, y float64) (float64, float64) {
	return m.A*x + m.C*y + m.E, m.B*x + m.D*y + m.F
}

// Invert returns the inverse transform.
func (m Matrix) Invert() Matrix {
	det := m.A*m.D - m.B*m.C
	if det == 0 {
		return Identity()
	}
	id := 1 / det
	return Matrix{
		A: m.D * id,
		B: -m.B * id,
		C: -m.C * id,
		D: m.A * id,
		E: (m.C*m.F - m.D*m.E) * id,
		F: (m.B*m.E - m.A*m.F) * id,
	}
}

func translate(x, y float64) Matrix { return Matrix{1, 0, 0, 1, x, y} }

func scale(x, y float64) Matrix { return Matrix{x, 0, 0, y, 0, 0} }

func rotate(rad float64) Matrix {
	s, c := math.Sin(rad), math.Cos(rad)
	return Matrix{c, s, -s, c, 0, 0}
}

// Operator selects the blending.
type Operator int

const (
	// Over is source-over compositing (premultiplied).
	Over Operator = iota
	// Add is additive compositing (premultiplied, like cairo's OPERATOR_ADD).
	Add
)

// Pattern is a paint source.
type Pattern interface {
	// at returns the premultiplied colour at user-space (x, y), alpha
	// multiplied in. r8, g8, b8, a8 are 0..255 premultiplied.
	at(x, y float64) (r, g, b, a float64)
}

// solid is a flat paint.
type solid struct{ r, g, b, a float64 } // premultiplied

func (s solid) at(x, y float64) (float64, float64, float64, float64) {
	return s.r, s.g, s.b, s.a
}

// Solid returns a flat pattern.
func Solid(c Color, alphaMul float64) Pattern {
	a := c.A * alphaMul
	if a > 1 {
		a = 1
	}
	return solid{c.R * a, c.G * a, c.B * a, a}
}

// Stop is one gradient stop.
type Stop struct {
	Off   float64
	Color Color
}

// LinearGradient is a linear gradient pattern in user space.
type LinearGradient struct {
	X0, Y0, X1, Y1 float64
	Stops          []Stop
}

// RadialGradient is a radial gradient between two circles in user space.
type RadialGradient struct {
	X0, Y0, R0 float64
	X1, Y1, R1 float64
	Stops      []Stop
}

func evalStops(stops []Stop, t float64) Color {
	if len(stops) == 0 {
		return Color{}
	}
	if t <= stops[0].Off {
		return stops[0].Color
	}
	last := stops[len(stops)-1]
	if t >= last.Off {
		return last.Color
	}
	for i := 0; i+1 < len(stops); i++ {
		a, b := stops[i], stops[i+1]
		if t >= a.Off && t <= b.Off {
			f := 0.0
			if b.Off > a.Off {
				f = (t - a.Off) / (b.Off - a.Off)
			}
			return Color{
				R: a.Color.R + (b.Color.R-a.Color.R)*f,
				G: a.Color.G + (b.Color.G-a.Color.G)*f,
				B: a.Color.B + (b.Color.B-a.Color.B)*f,
				A: a.Color.A + (b.Color.A-a.Color.A)*f,
			}
		}
	}
	return last.Color
}

func premul(c Color) (r, g, b, a float64) {
	return c.R * c.A, c.G * c.A, c.B * c.A, c.A
}

func (g *LinearGradient) at(x, y float64) (float64, float64, float64, float64) {
	dx, dy := g.X1-g.X0, g.Y1-g.Y0
	d := dx*dx + dy*dy
	t := 0.0
	if d > 0 {
		t = ((x-g.X0)*dx + (y-g.Y0)*dy) / d
	}
	return premul(evalStops(g.Stops, t))
}

func (g *RadialGradient) at(x, y float64) (float64, float64, float64, float64) {
	// Cairo's radial gradient: circle centre/radius lerp from (x0,y0,r0) to
	// (x1,y1,r1); the common case here has x0=x1,y0=y1.
	dx, dy := x-g.X1, y-g.Y1
	r1 := g.R1
	if r1 <= 0 {
		r1 = 1e-9
	}
	t := math.Hypot(dx, dy) / r1
	if g.X0 != g.X1 || g.Y0 != g.Y1 || g.R0 != 0 {
		// Approximate the two-circle case: treat as cone distance.
		ddx, ddy := g.X1-g.X0, g.Y1-g.Y0
		dr := g.R1 - g.R0
		a := ddx*ddx + ddy*ddy - dr*dr
		px, py := x-g.X0, y-g.Y0
		b := -2 * (px*ddx + py*ddy + g.R0*dr)
		cq := px*px + py*py - g.R0*g.R0
		if math.Abs(a) > 1e-12 {
			disc := b*b - 4*a*cq
			if disc >= 0 {
				t = (-b - math.Sqrt(disc)) / (2 * a)
			}
		}
	}
	return premul(evalStops(g.Stops, t))
}

// GradLinear creates a linear gradient pattern.
func GradLinear(x0, y0, x1, y1 float64, stops []Stop) *LinearGradient {
	return &LinearGradient{X0: x0, Y0: y0, X1: x1, Y1: y1, Stops: stops}
}

// GradRadial creates a radial gradient pattern.
func GradRadial(x0, y0, r0, x1, y1, r1 float64, stops []Stop) *RadialGradient {
	return &RadialGradient{X0: x0, Y0: y0, R0: r0, X1: x1, Y1: y1, R1: r1, Stops: stops}
}

const ss = 3 // supersampling factor per axis
