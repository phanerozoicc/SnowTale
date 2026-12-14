// Package paint is the Go port of the extension's paint.js: the tiny
// cairo-like helper layer the scene artwork is written against. Colours are
// [r,g,b] or [r,g,b,a] in 0..1 (the macOS app's NSColor numbers as-is).
package paint

import (
	"math"

	"github.com/zeyu-snowtale/SnowTale/linux/x11/internal/vec"
)

// RGB is an opaque colour.
func RGB(r, g, b float64) vec.Color { return vec.Color{R: r, G: g, B: b, A: 1} }

// RGBA is a colour with alpha.
func RGBA(r, g, b, a float64) vec.Color { return vec.Color{R: r, G: g, B: b, A: a} }

// Parse converts a JS-style colour array [r,g,b] or [r,g,b,a].
func Parse(c []float64) vec.Color {
	a := 1.0
	if len(c) > 3 {
		a = c[3]
	}
	return vec.Color{R: c[0], G: c[1], B: c[2], A: a}
}

// Source sets the paint colour, multiplied by alpha (0 or negative = unset).
func Source(cr *vec.Ctx, color vec.Color, alpha float64) {
	a := color.A
	if alpha != 0 {
		a *= alpha
	}
	cr.SetSourceRGBA(color.R, color.G, color.B, a)
}

// Fill paints the current path.
func Fill(cr *vec.Ctx, color vec.Color, alpha float64) {
	Source(cr, color, alpha)
	cr.Fill()
}

// Stroke strokes the current path with round caps and joins.
func Stroke(cr *vec.Ctx, color vec.Color, width, alpha float64) {
	Source(cr, color, alpha)
	cr.SetLineWidth(width)
	cr.Stroke()
}

// Ellipse adds a filled-ellipse path centred at (cx, cy), w wide and h tall.
func Ellipse(cr *vec.Ctx, cx, cy, w, h float64) {
	cr.Save()
	cr.NewPath()
	cr.Translate(cx, cy)
	cr.Scale(w/2, h/2)
	cr.Arc(0, 0, 1, 0, 2*math.Pi)
	cr.Restore()
}

// Circle adds a circular path.
func Circle(cr *vec.Ctx, cx, cy, r float64) {
	cr.NewPath()
	cr.Arc(cx, cy, r, 0, 2*math.Pi)
}

// RoundRect adds a rounded-rectangle path centred at (cx, cy).
func RoundRect(cr *vec.Ctx, cx, cy, w, h, radius float64) {
	x := cx - w/2
	y := cy - h/2
	r := math.Max(0, math.Min(radius, math.Min(w, h)/2))
	cr.NewPath()
	if r == 0 {
		cr.Rectangle(x, y, w, h)
		return
	}
	cr.MoveTo(x+r, y)
	cr.LineTo(x+w-r, y)
	cr.Arc(x+w-r, y+r, r, -math.Pi/2, 0)
	cr.LineTo(x+w, y+h-r)
	cr.Arc(x+w-r, y+h-r, r, 0, math.Pi/2)
	cr.LineTo(x+r, y+h)
	cr.Arc(x+r, y+h-r, r, math.Pi/2, math.Pi)
	cr.LineTo(x, y+r)
	cr.Arc(x+r, y+r, r, math.Pi, 1.5*math.Pi)
	cr.ClosePath()
}

// Rect adds an axis-aligned rectangle with its lower-left corner at (x, y).
func Rect(cr *vec.Ctx, x, y, w, h float64) {
	cr.NewPath()
	cr.Rectangle(x, y, w, h)
}

// Polygon adds a closed polygon through the points.
func Polygon(cr *vec.Ctx, points [][2]float64) {
	cr.NewPath()
	cr.MoveTo(points[0][0], points[0][1])
	for i := 1; i < len(points); i++ {
		cr.LineTo(points[i][0], points[i][1])
	}
	cr.ClosePath()
}

// Polyline adds an open polyline through the points.
func Polyline(cr *vec.Ctx, points [][2]float64) {
	cr.NewPath()
	cr.MoveTo(points[0][0], points[0][1])
	for i := 1; i < len(points); i++ {
		cr.LineTo(points[i][0], points[i][1])
	}
}

// QuadTo appends a quadratic bezier.
func QuadTo(cr *vec.Ctx, cx, cy, x, y float64) {
	cr.QuadTo(cx, cy, x, y)
}

// Seg is one path segment: M (start), L (line), Q (quadratic).
type Seg struct {
	Op     byte // 'm', 'l' or 'q'
	X, Y   float64
	Cx, Cy float64 // only for 'q'
}

// M, L, Q build path segments.
func M(x, y float64) Seg         { return Seg{Op: 'm', X: x, Y: y} }
func L(x, y float64) Seg         { return Seg{Op: 'l', X: x, Y: y} }
func Q(cx, cy, x, y float64) Seg { return Seg{Op: 'q', Cx: cx, Cy: cy, X: x, Y: y} }

// Path adds a path made of straight and quadratic segments and closes it
// (close=false keeps it open).
func Path(cr *vec.Ctx, segments []Seg, close bool) {
	cr.NewPath()
	for _, s := range segments {
		switch s.Op {
		case 'm':
			cr.MoveTo(s.X, s.Y)
		case 'l':
			cr.LineTo(s.X, s.Y)
		default:
			cr.QuadTo(s.Cx, s.Cy, s.X, s.Y)
		}
	}
	if close {
		cr.ClosePath()
	}
}

// Line strokes a polyline with round caps and joins.
func Line(cr *vec.Ctx, points [][2]float64, width float64, color vec.Color, alpha float64) {
	Polyline(cr, points)
	Stroke(cr, color, width, alpha)
}

// Text draws a short string centred at (x, y). Only '*' (a six-armed
// snowflake asterisk) and the heart glyph are implemented — the only two
// texts the macOS artwork uses. Everything else draws nothing.
func Text(cr *vec.Ctx, str string, x, y, size float64, color vec.Color, alpha float64) {
	for _, r := range str {
		switch r {
		case '★':
			// five-pointed star, upright
			cr.Save()
			cr.Translate(x, y)
			cr.NewPath()
			for i := 0; i < 5; i++ {
				a := float64(i)*4*math.Pi/5 + math.Pi/2
				px := math.Cos(a) * size * 0.5
				py := math.Sin(a) * size * 0.5
				if i == 0 {
					cr.MoveTo(px, py)
				} else {
					cr.LineTo(px, py)
				}
			}
			cr.ClosePath()
			Fill(cr, color, alpha)
			cr.Restore()
		case '*':
			cr.Save()
			cr.Translate(x, y)
			cr.NewPath()
			// six arms, staggered like the '*' glyph of a sans font
			for i := 0; i < 6; i++ {
				a := float64(i)*math.Pi/3 + math.Pi/2
				dx, dy := math.Cos(a)*size*0.5, math.Sin(a)*size*0.5
				cr.MoveTo(0, 0)
				cr.LineTo(dx, dy)
			}
			Stroke(cr, color, math.Max(1, size*0.14), alpha)
			cr.Restore()
		case 0x2665, 'h': // ♥
			cr.Save()
			cr.Translate(x, y)
			s := size / 16
			cr.Scale(s, s)
			cr.NewPath()
			cr.MoveTo(0, -5)
			cr.CurveTo(-8, -12, -8, 2, 0, 6)
			cr.CurveTo(8, 2, 8, -12, 0, -5)
			cr.ClosePath()
			Fill(cr, color, alpha)
			cr.Restore()
		}
	}
}

// Glow draws a soft radial glow: the colour at the centre, transparent at
// radius r.
func Glow(cr *vec.Ctx, x, y, r float64, color vec.Color, alpha float64) {
	if alpha <= 0 {
		return
	}
	a := color.A * alpha
	g := vec.GradRadial(x, y, 0, x, y, r, []vec.Stop{
		{Off: 0, Color: vec.Color{R: color.R, G: color.G, B: color.B, A: a}},
		{Off: 1, Color: vec.Color{R: color.R, G: color.G, B: color.B, A: 0}},
	})
	cr.Save()
	cr.SetSource(g)
	Circle(cr, x, y, r)
	cr.Fill()
	cr.Restore()
}

// LinearGradient builds a linear gradient pattern in user space.
func LinearGradient(x0, y0, x1, y1 float64, stops [][4]float64) *vec.LinearGradient {
	out := make([]vec.Stop, len(stops))
	for i, s := range stops {
		out[i] = vec.Stop{Off: s[0], Color: vec.Color{R: s[1], G: s[2], B: s[3], A: 1}}
	}
	return vec.GradLinear(x0, y0, x1, y1, out)
}

// LinearGradientA is LinearGradient with per-stop alpha: stops are
// [offset, r, g, b, a].
func LinearGradientA(x0, y0, x1, y1 float64, stops [][]float64) *vec.LinearGradient {
	out := make([]vec.Stop, len(stops))
	for i, s := range stops {
		a := 1.0
		if len(s) > 4 {
			a = s[4]
		}
		out[i] = vec.Stop{Off: s[0], Color: vec.Color{R: s[1], G: s[2], B: s[3], A: a}}
	}
	return vec.GradLinear(x0, y0, x1, y1, out)
}

// RadialGradientA builds a radial gradient pattern in user space.
func RadialGradientA(x0, y0, r0, x1, y1, r1 float64, stops [][]float64) *vec.RadialGradient {
	out := make([]vec.Stop, len(stops))
	for i, s := range stops {
		a := 1.0
		if len(s) > 4 {
			a = s[4]
		}
		out[i] = vec.Stop{Off: s[0], Color: vec.Color{R: s[1], G: s[2], B: s[3], A: a}}
	}
	return vec.GradRadial(x0, y0, r0, x1, y1, r1, out)
}
