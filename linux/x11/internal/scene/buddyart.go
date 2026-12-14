package scene

import (
	"math"

	"github.com/zeyu-snowtale/SnowTale/linux/x11/internal/paint"
	"github.com/zeyu-snowtale/SnowTale/linux/x11/internal/vec"
)

// The buddy artwork — port of buddyart.js (itself a port of makeBuddyNode /
// makeParachuteNode / the cannon of SnowScene+Buddies.swift). Everything is
// drawn in BODY units, facing +x; the caller scales by 1.24 and mirrors for
// dir −1. Feet are at y 0, the head around y 24-29.

var (
	artRed     = paint.RGB(0.88, 0.16, 0.22)
	artGreen   = paint.RGB(0.16, 0.62, 0.34)
	artGold    = paint.RGB(0.98, 0.80, 0.26)
	artDark    = paint.RGB(0.12, 0.12, 0.12)
	artCheek   = paint.RGBA(1.00, 0.62, 0.70, 0.74)
	artIcing   = paint.RGB(0.99, 0.99, 0.99)
	artWhite99 = paint.RGB(0.99, 0.99, 0.99)
)

type kindColors struct {
	fur, shade, earWarm    vec.Color
	navy, white, orange    vec.Color
	caramel, cream, antler vec.Color
	cookie, icing          vec.Color
	skin, boots            vec.Color
}

var buddyKindColors = [6]kindColors{
	{fur: paint.RGB(0.98, 0.98, 0.98), shade: paint.RGB(0.89, 0.92, 0.97), earWarm: paint.RGB(0.93, 0.81, 0.68)},    // puppy
	{navy: paint.RGB(0.14, 0.21, 0.36), white: paint.RGB(0.99, 0.99, 0.99), orange: paint.RGB(0.98, 0.58, 0.14)},    // penguin
	{caramel: paint.RGB(0.58, 0.34, 0.18), cream: paint.RGB(0.93, 0.82, 0.66), antler: paint.RGB(0.92, 0.78, 0.42)}, // reindeer
	{cookie: paint.RGB(0.72, 0.43, 0.21), icing: artIcing},                                                          // gingerbread
	{fur: paint.RGB(0.98, 0.99, 1.0), shade: paint.RGB(0.85, 0.91, 0.97)},                                           // polar bear
	{skin: paint.RGB(0.99, 0.85, 0.74), boots: paint.RGB(0.36, 0.20, 0.12)},                                         // elf
}

func ellipseFill(cr *vec.Ctx, x, y, w, h float64, color vec.Color) {
	paint.Ellipse(cr, x, y, w, h)
	paint.Fill(cr, color, 0)
}

func circleFill(cr *vec.Ctx, x, y, r float64, color vec.Color) {
	paint.Circle(cr, x, y, r)
	paint.Fill(cr, color, 0)
}

func rrFill(cr *vec.Ctx, x, y, w, h, r float64, color vec.Color) {
	paint.RoundRect(cr, x, y, w, h, r)
	paint.Fill(cr, color, 0)
}

func rotated(cr *vec.Ctx, x, y, angle float64, draw func()) {
	cr.Save()
	cr.Translate(x, y)
	if angle != 0 {
		cr.Rotate(angle)
	}
	draw()
	cr.Restore()
}

func cheeks(cr *vec.Ctx, x1, x2, y, r float64) {
	circleFill(cr, x1, y, r, artCheek)
	circleFill(cr, x2, y, r, artCheek)
}

func eyes(cr *vec.Ctx, x1, x2, y, r float64) {
	circleFill(cr, x1, y, r, artDark)
	circleFill(cr, x2, y, r, artDark)
}

// BuddyPose: the animated pose of one buddy, angles in radians, hop in body
// units.
type BuddyPose struct {
	Hop, Lean float64
	SquashX   float64
	SquashY   float64
	Paw, Tail float64
	Wing      float64
}

func drawPuppy(cr *vec.Ctx, pose *BuddyPose) {
	C := buddyKindColors[0]
	rotated(cr, -11, 12, pose.Tail, func() {
		rotated(cr, -2, 5, 0.45, func() { ellipseFill(cr, 0, 0, 9, 12, C.shade) })
	})
	ellipseFill(cr, -6, 3, 8, 5, C.shade)  // hind foot
	ellipseFill(cr, 6, 3, 8, 5, C.fur)     // front foot
	ellipseFill(cr, -1, 10, 22, 17, C.fur) // body
	rotated(cr, 7, 11, pose.Paw, func() {
		ellipseFill(cr, 3, -2, 8, 5.5, C.fur)
	})
	rrFill(cr, 2, 17, 17, 5, 2.5, artRed) // scarf bar
	rotated(cr, -4, 13, 0.22, func() { rrFill(cr, 0, 0, 4.5, 9, 2, artGreen) })
	rotated(cr, 3, 24, 0, func() {
		for _, sx := range [2]float64{-1, 1} {
			rotated(cr, sx*10.5, 0, sx*-0.24, func() { ellipseFill(cr, 0, 0, 7.5, 11, C.earWarm) })
		}
		ellipseFill(cr, 0, 0, 22, 19, C.fur)
		cheeks(cr, -3.5, 8.5, -2.2, 2.4)
		eyes(cr, 0.2, 6.8, 1.5, 1.5)
		ellipseFill(cr, 4.0, -0.6, 3.4, 2.4, artDark)
		// hat
		paint.Path(cr, []paint.Seg{
			paint.M(-7, 8), paint.Q(-3, 19, -9, 20), paint.Q(3, 16, 7, 8),
		}, true)
		paint.Fill(cr, artRed, 0)
		rrFill(cr, 0, 8, 17, 4.5, 2.2, C.fur)
		circleFill(cr, -9.5, 20, 3.2, C.fur)
	})
}

func drawPenguin(cr *vec.Ctx, pose *BuddyPose) {
	C := buddyKindColors[1]
	ellipseFill(cr, -4, 2, 8, 4, C.orange)
	ellipseFill(cr, 6, 2, 8, 4, C.orange)
	ellipseFill(cr, 0, 15, 24, 26, C.navy)
	ellipseFill(cr, 2, 13, 16, 18, C.white)
	rotated(cr, 5, 15, pose.Wing-0.35, func() {
		ellipseFill(cr, 5, -2, 7, 13, C.navy)
	})
	rrFill(cr, 1, 22, 19, 4.5, 2.2, artRed)
	rrFill(cr, -4, 17, 4.5, 8, 1.8, artGold)
	rotated(cr, 1, 29, 0, func() {
		ellipseFill(cr, 0, 0, 20, 18, C.navy)
		ellipseFill(cr, 2.5, -1.5, 15, 12, C.white)
		cheeks(cr, -1.5, 7.5, -2.5, 2.1)
		eyes(cr, 0.5, 6.5, 1.0, 1.4)
		paint.Polygon(cr, [][2]float64{{5, -0.8}, {11.5, -2.2}, {5, -3.8}})
		paint.Fill(cr, C.orange, 0)
		circleFill(cr, -9, 1, 4.2, artRed)
	})
}

func drawReindeer(cr *vec.Ctx, pose *BuddyPose) {
	C := buddyKindColors[2]
	circleFill(cr, -11, 13, 4.2, C.cream)
	ellipseFill(cr, -6, 3, 6, 6.5, artDark)
	ellipseFill(cr, 6, 3, 6, 6.5, artDark)
	ellipseFill(cr, -1, 11, 23, 17, C.caramel)
	ellipseFill(cr, 1, 9, 13, 9, C.cream)
	rotated(cr, 7, 10, pose.Paw, func() {
		ellipseFill(cr, 3, -2, 6.5, 5.5, C.caramel)
	})
	rrFill(cr, 2, 18, 15, 4, 2, artGreen)
	circleFill(cr, 7, 15.5, 3.0, artGold)
	rotated(cr, 3, 25, 0, func() {
		for _, sx := range [2]float64{-1, 1} {
			rotated(cr, sx*5, 12, sx*-0.25, func() { rrFill(cr, 0, 0, 2.8, 12, 1.4, C.antler) })
			rotated(cr, sx*7.5, 14, sx*-0.8, func() { rrFill(cr, 0, 0, 2.2, 6, 1.1, C.antler) })
		}
		ellipseFill(cr, 0, 0, 20, 18, C.caramel)
		ellipseFill(cr, 5, -3, 12, 9, C.cream)
		eyes(cr, 0.5, 6.8, 2.0, 1.5)
		circleFill(cr, 9.5, -1.2, 3.0, artRed)
	})
}

func drawGingerbread(cr *vec.Ctx, pose *BuddyPose) {
	C := buddyKindColors[3]
	ellipseFill(cr, -5, 4, 8, 7, C.cookie)
	ellipseFill(cr, 5, 4, 8, 7, C.cookie)
	ellipseFill(cr, 0, 12, 21, 19, C.cookie)
	circleFill(cr, 2, 14, 2.2, artRed)
	circleFill(cr, 2, 8.5, 2.2, artGreen)
	ellipseFill(cr, 2, 19, 10, 5, artGreen)
	circleFill(cr, 2, 19, 2.0, artRed)
	rotated(cr, 8, 13, pose.Paw, func() {
		ellipseFill(cr, 3, 0, 8, 5.5, C.cookie)
		rrFill(cr, 4.5, 0, 2.2, 5, 1, artIcing)
	})
	rotated(cr, 1, 27, 0, func() {
		ellipseFill(cr, 0, 0, 20, 18, C.cookie)
		ellipseFill(cr, 0, 7.5, 14, 5, artIcing)
		cheeks(cr, -2.5, 7.5, -2, 2.1)
		circleFill(cr, 0, 1.5, 1.5, artIcing)
		circleFill(cr, 6, 1.5, 1.5, artIcing)
		circleFill(cr, 0.4, 1.5, 0.8, artDark)
		circleFill(cr, 6.4, 1.5, 0.8, artDark)
		cr.NewPath()
		cr.MoveTo(0, -3.2)
		cr.QuadTo(3.2, -6.2, 6.5, -3.2)
		paint.Stroke(cr, artIcing, 1.6, 0)
	})
}

func drawPolarBear(cr *vec.Ctx, pose *BuddyPose) {
	C := buddyKindColors[4]
	circleFill(cr, -11, 12, 4.5, C.shade)
	ellipseFill(cr, -6, 3.5, 9, 6.5, C.shade)
	ellipseFill(cr, 6, 3.5, 9, 6.5, C.fur)
	ellipseFill(cr, 0, 11, 24, 19, C.fur)
	rotated(cr, 8, 12, pose.Paw, func() {
		ellipseFill(cr, 3, -1, 8, 6, C.fur)
	})
	rrFill(cr, 1, 19, 19, 5, 2.5, artRed)
	rotated(cr, -4, 14, 0.18, func() { rrFill(cr, 0, 0, 4.5, 9, 2, artRed) })
	rotated(cr, 2, 26, 0, func() {
		for _, sx := range [2]float64{-1, 1} {
			circleFill(cr, sx*8.5, 7.5, 4.2, C.fur)
			circleFill(cr, sx*8.5, 7.5, 2.2, C.shade)
		}
		ellipseFill(cr, 0, 0, 22, 19, C.fur)
		ellipseFill(cr, 3.5, -2.2, 11, 8, C.shade)
		cheeks(cr, -3.2, 8.5, -2, 2.3)
		eyes(cr, 0.2, 6.8, 1.6, 1.5)
		ellipseFill(cr, 4.2, -0.8, 3.8, 2.8, artDark)
		// beanie
		paint.Path(cr, []paint.Seg{
			paint.M(-7, 7), paint.Q(0, 19, 7, 7),
		}, true)
		paint.Fill(cr, artGreen, 0)
		rrFill(cr, 0, 7.2, 15, 3.8, 1.8, artGold)
		circleFill(cr, 0, 15.5, 3.2, C.fur)
	})
}

func drawElf(cr *vec.Ctx, pose *BuddyPose) {
	C := buddyKindColors[5]
	ellipseFill(cr, -4.5, 2.5, 8, 4.5, C.boots)
	ellipseFill(cr, 5.5, 2.5, 8, 4.5, C.boots)
	paint.Polygon(cr, [][2]float64{{-10, 5}, {-7, 20}, {7, 20}, {10, 5}})
	paint.Fill(cr, artGreen, 0)
	rrFill(cr, 0, 11, 17, 3.2, 1, artDark)
	rrFill(cr, 1.5, 11, 4.5, 4.2, 0.8, artGold)
	ellipseFill(cr, 0, 19, 18, 6, artRed)
	rotated(cr, 7, 15, pose.Paw, func() {
		ellipseFill(cr, 2, -1, 7.5, 4.5, artGreen)
		circleFill(cr, 5.5, -1, 2.6, artRed)
	})
	rotated(cr, 0.5, 27, 0, func() {
		for _, sx := range [2]float64{-1, 1} {
			paint.Polygon(cr, [][2]float64{{sx * 7, -1}, {sx * 13.5, 3}, {sx * 7, 3.5}})
			paint.Fill(cr, C.skin, 0)
		}
		ellipseFill(cr, 0, 0, 18, 16.5, C.skin)
		cheeks(cr, -2.8, 6.6, -2, 2.0)
		eyes(cr, -0.6, 5.0, 1.2, 1.4)
		cr.NewPath()
		cr.MoveTo(0, -2.8)
		cr.QuadTo(2.5, -5.2, 5, -2.8)
		paint.Stroke(cr, artDark, 1.3, 0)
		// hat
		paint.Path(cr, []paint.Seg{
			paint.M(-8, 6), paint.Q(-2, 18, -10, 19), paint.Q(4, 15, 8, 6),
		}, true)
		paint.Fill(cr, artGreen, 0)
		rrFill(cr, 0, 6.5, 17, 4, 2, artRed)
		circleFill(cr, -10.5, 19, 2.7, artGold)
	})
}

var buddyKindDraw = [6]func(*vec.Ctx, *BuddyPose){drawPuppy, drawPenguin, drawReindeer, drawGingerbread, drawPolarBear, drawElf}

// DrawBuddy draws one buddy at the origin of the current transform (its
// feet), in body units, facing +x.
func DrawBuddy(cr *vec.Ctx, kind int, pose *BuddyPose) {
	cr.Save()
	if pose.Lean != 0 {
		cr.Rotate(pose.Lean)
	}
	sx, sy := pose.SquashX, pose.SquashY
	if sx == 0 {
		sx = 1
	}
	if sy == 0 {
		sy = 1
	}
	if sx != 1 || sy != 1 {
		cr.Scale(sx, sy)
	}
	cr.Translate(0, pose.Hop)
	buddyKindDraw[kind](cr, pose)
	cr.Restore()
}

// DrawParachute (buddies.md §6.7): centred above the buddy's shoulders, in
// body units. openK: 0 -> 1 pop-in progress.
func DrawParachute(cr *vec.Ctx, openK float64) {
	scale := 1.0
	if openK < 0.583 {
		scale = 0.15 + (1.08-0.15)*(openK/0.583)
	} else {
		scale = 1.08 - 0.08*((openK-0.583)/0.417)
	}
	cr.Save()
	cr.Translate(0, 18)
	cr.Scale(scale, scale)
	redA := vec.Color{R: 0.88, G: 0.16, B: 0.22, A: 0.96}
	cream := vec.Color{R: 0.98, G: 0.96, B: 0.92, A: 0.96}
	gold := paint.RGB(0.98, 0.82, 0.30)
	// cords
	cr.SetSourceRGBA(0.96, 0.96, 0.96, 0.72)
	cr.SetLineWidth(1.0)
	cr.NewPath()
	for _, cx := range [4]float64{-19, -7.5, 7.5, 19} {
		cr.MoveTo(0, 0)
		cr.LineTo(cx, 20)
	}
	cr.Stroke()
	// canopy
	cr.NewPath()
	cr.MoveTo(-22, 20)
	cr.QuadTo(0, 48, 22, 20)
	cr.QuadTo(16.5, 23, 11, 20)
	cr.QuadTo(5.5, 23, 0, 20)
	cr.QuadTo(-5.5, 23, -11, 20)
	cr.QuadTo(-16.5, 23, -22, 20)
	cr.ClosePath()
	cr.SetSourceRGBA(redA.R, redA.G, redA.B, redA.A)
	cr.FillPreserve()
	cr.SetSourceRGB(gold.R, gold.G, gold.B)
	cr.SetLineWidth(1.2)
	cr.Stroke()
	// cream stripe
	cr.NewPath()
	cr.MoveTo(-8.5, 20.5)
	cr.QuadTo(0, 47, 8.5, 20.5)
	cr.ClosePath()
	paint.Fill(cr, cream, 0)
	// top gem
	circleFill(cr, 0, 35, 2.6, gold)
	cr.Restore()
}

// DrawCannon draws the snowball cannon (Appendix B) at the origin, facing
// +x, barrel up by aimAngle. fuse: false once it has fired.
func DrawCannon(cr *vec.Ctx, aimAngle float64, fuse bool) {
	wood := paint.RGB(0.44, 0.25, 0.12)
	gold := paint.RGB(0.98, 0.80, 0.28)
	circleFill(cr, -1, 7.5, 7.5, wood)
	cr.NewPath()
	cr.Arc(-1, 7.5, 7.5, 0, 2*math.Pi)
	cr.SetSourceRGB(0.98, 0.80, 0.28)
	cr.SetLineWidth(1.8)
	cr.Stroke()
	circleFill(cr, -1, 7.5, 2.5, gold)
	rotated(cr, 0, 11, aimAngle, func() {
		circleFill(cr, -6.5, 0, 3.4, gold)
		rrFill(cr, 7, 0, 24, 11, 3.2, paint.RGB(0.84, 0.14, 0.18))
		paint.RoundRect(cr, 7, 0, 24, 11, 3.2)
		paint.Stroke(cr, gold, 1.4, 0)
		rrFill(cr, 19.5, 0, 5, 14, 2, gold)
		if fuse {
			circleFill(cr, -3, 7, 2.2, paint.RGB(1.0, 0.92, 0.42))
		}
	})
}

// DrawMiniPrize (makeMiniPrizeNode): 0 teddy, 1 candy cane, 2 star, 3 bell.
// In body units at the origin.
func DrawMiniPrize(cr *vec.Ctx, kind int) {
	paint.Glow(cr, 0, 0, 12, artGold, 0.34)
	switch kind {
	case 0:
		// teddy
		fur := paint.RGB(0.62, 0.42, 0.24)
		circleFill(cr, 0, -2, 5.2, fur)
		circleFill(cr, 0, 4.5, 3.6, fur)
		circleFill(cr, -2.8, 7.2, 1.4, fur)
		circleFill(cr, 2.8, 7.2, 1.4, fur)
		circleFill(cr, -4.6, -1, 1.5, fur)
		circleFill(cr, 4.6, -1, 1.5, fur)
		circleFill(cr, -2, -6.4, 1.6, fur)
		circleFill(cr, 2, -6.4, 1.6, fur)
		circleFill(cr, 0, 4, 1.5, paint.RGB(0.93, 0.82, 0.66))
	case 1:
		// candy cane
		cr.NewPath()
		cr.MoveTo(0, -7)
		cr.LineTo(0, 3)
		cr.Arc(2.6, 3, 2.6, math.Pi, 0.2*math.Pi)
		cr.SetSourceRGB(0.98, 0.98, 0.98)
		cr.SetLineWidth(3.4)
		cr.Stroke()
		cr.SetLineWidth(1.4)
		cr.SetSourceRGB(0.88, 0.16, 0.22)
		cr.NewPath()
		for _, y := range [3]float64{-5.5, -2.5, 0.5} {
			cr.MoveTo(-1.7, y-0.8)
			cr.LineTo(1.7, y+0.8)
		}
		cr.Stroke()
	case 2:
		// star
		cr.NewPath()
		for i := 0; i < 10; i++ {
			r := 3.4
			if i%2 == 0 {
				r = 8
			}
			a := -math.Pi/2 + float64(i)*math.Pi/5
			x := math.Cos(a) * r
			y := math.Sin(a) * r
			if i == 0 {
				cr.MoveTo(x, y)
			} else {
				cr.LineTo(x, y)
			}
		}
		cr.ClosePath()
		paint.Fill(cr, paint.RGB(0.98, 0.84, 0.32), 0)
		cr.SetSourceRGB(0.98, 0.95, 0.6)
		cr.SetLineWidth(1)
		cr.Stroke()
	default:
		// bell
		cr.NewPath()
		cr.MoveTo(-5, -4)
		cr.QuadTo(-5.5, 5, 0, 5.5)
		cr.QuadTo(5.5, 5, 5, -4)
		cr.ClosePath()
		paint.Fill(cr, artGold, 0)
		circleFill(cr, 0, -5.5, 2, artRed)
		cr.NewPath()
		cr.MoveTo(-5, -4)
		cr.LineTo(5, -4)
		paint.Stroke(cr, artRed, 1.4, 0)
	}
}
