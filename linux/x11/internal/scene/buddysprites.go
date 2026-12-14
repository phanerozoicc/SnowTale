package scene

// Buddy sprite decomposition: the pose-animated parts of every buddy kind
// are only a tail, a wing or a paw rotating around a pivot, plus rigid
// whole-body transforms (hop, lean, squash, mirror). Everything else is
// static. The static part is rasterized once per kind into a bitmap; the
// moving parts are small bitmaps blitted rotated around their pivots —
// exactly what the SpriteKit original does with node transforms.
//
// Pose-dependent kinds fall back to the vector drawing when the blit
// cannot reproduce the art exactly (the dying group fade); the fallback
// is rare enough never to matter to the frame cost.

import (
	"github.com/zeyu-snowtale/SnowTale/linux/x11/internal/paint"
	"github.com/zeyu-snowtale/SnowTale/linux/x11/internal/vec"
)

const (
	skBuddyBase = 300 + iota
	skBuddyTail
	skBuddyPaw
	skBuddyWing
	skParachute
	skCannonBase
	skCannonBarrel
	skPrize
)

// The capture boxes in body units: generous, AA fringes included. The
// reindeer's antlers and the hats reach up to y ≈ 46.
var buddyBaseBox = [4]float64{-16, -2, 16, 48}

// buddyBaseArt draws the static part of one kind at the origin: no tail,
// no paw, no wing — those are separate sprites blitted rotated.
func buddyBaseArt(cr *vec.Ctx, kind int) {
	C := buddyKindColors[kind]
	switch kind {
	case 0: // puppy
		ellipseFill(cr, -6, 3, 8, 5, C.shade)  // hind foot
		ellipseFill(cr, 6, 3, 8, 5, C.fur)     // front foot
		ellipseFill(cr, -1, 10, 22, 17, C.fur) // body
		rrFill(cr, 2, 17, 17, 5, 2.5, artRed)  // scarf bar
		rotated(cr, -4, 13, 0.22, func() { rrFill(cr, 0, 0, 4.5, 9, 2, artGreen) })
		rotated(cr, 3, 24, 0, func() {
			for _, sx := range [2]float64{-1, 1} {
				rotated(cr, sx*10.5, 0, sx*-0.24, func() { ellipseFill(cr, 0, 0, 7.5, 11, C.earWarm) })
			}
			ellipseFill(cr, 0, 0, 22, 19, C.fur)
			cheeks(cr, -3.5, 8.5, -2.2, 2.4)
			eyes(cr, 0.2, 6.8, 1.5, 1.5)
			ellipseFill(cr, 4.0, -0.6, 3.4, 2.4, artDark)
			paint.Path(cr, []paint.Seg{
				paint.M(-7, 8), paint.Q(-3, 19, -9, 20), paint.Q(3, 16, 7, 8),
			}, true)
			paint.Fill(cr, artRed, 0)
			rrFill(cr, 0, 8, 17, 4.5, 2.2, C.fur)
			circleFill(cr, -9.5, 20, 3.2, C.fur)
		})
	case 1: // penguin
		ellipseFill(cr, -4, 2, 8, 4, C.orange)
		ellipseFill(cr, 6, 2, 8, 4, C.orange)
		ellipseFill(cr, 0, 15, 24, 26, C.navy)
		ellipseFill(cr, 2, 13, 16, 18, C.white)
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
	case 2: // reindeer
		circleFill(cr, -11, 13, 4.2, C.cream)
		ellipseFill(cr, -6, 3, 6, 6.5, artDark)
		ellipseFill(cr, 6, 3, 6, 6.5, artDark)
		ellipseFill(cr, -1, 11, 23, 17, C.caramel)
		ellipseFill(cr, 1, 9, 13, 9, C.cream)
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
	case 3: // gingerbread
		ellipseFill(cr, -5, 4, 8, 7, C.cookie)
		ellipseFill(cr, 5, 4, 8, 7, C.cookie)
		ellipseFill(cr, 0, 12, 21, 19, C.cookie)
		circleFill(cr, 2, 14, 2.2, artRed)
		circleFill(cr, 2, 8.5, 2.2, artGreen)
		ellipseFill(cr, 2, 19, 10, 5, artGreen)
		circleFill(cr, 2, 19, 2.0, artRed)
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
	case 4: // polar bear
		circleFill(cr, -11, 12, 4.5, C.shade)
		ellipseFill(cr, -6, 3.5, 9, 6.5, C.shade)
		ellipseFill(cr, 6, 3.5, 9, 6.5, C.fur)
		ellipseFill(cr, 0, 11, 24, 19, C.fur)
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
			paint.Path(cr, []paint.Seg{
				paint.M(-7, 7), paint.Q(0, 19, 7, 7),
			}, true)
			paint.Fill(cr, artGreen, 0)
			rrFill(cr, 0, 7.2, 15, 3.8, 1.8, artGold)
			circleFill(cr, 0, 15.5, 3.2, C.fur)
		})
	case 5: // elf
		ellipseFill(cr, -4.5, 2.5, 8, 4.5, C.boots)
		ellipseFill(cr, 5.5, 2.5, 8, 4.5, C.boots)
		paint.Polygon(cr, [][2]float64{{-10, 5}, {-7, 20}, {7, 20}, {10, 5}})
		paint.Fill(cr, artGreen, 0)
		rrFill(cr, 0, 11, 17, 3.2, 1, artDark)
		rrFill(cr, 1.5, 11, 4.5, 4.2, 0.8, artGold)
		ellipseFill(cr, 0, 19, 18, 6, artRed)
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
			paint.Path(cr, []paint.Seg{
				paint.M(-8, 6), paint.Q(-2, 18, -10, 19), paint.Q(4, 15, 8, 6),
			}, true)
			paint.Fill(cr, artGreen, 0)
			rrFill(cr, 0, 6.5, 17, 4, 2, artRed)
			circleFill(cr, -10.5, 19, 2.7, artGold)
		})
	}
}

// buddyTailArt: the puppy's tail in its own pivot space (the rotation
// origin at 0,0), pose angle 0. In pivot space the inner art keeps the
// offsets of the original rotated() composition.
func buddyTailArt(cr *vec.Ctx, kind int) {
	C := buddyKindColors[kind]
	if kind == 0 {
		rotated(cr, -2, 5, 0.45, func() { ellipseFill(cr, 0, 0, 9, 12, C.shade) })
	}
}

// buddyPawArt: the kind's foreleg in pivot space, pose angle 0.
func buddyPawArt(cr *vec.Ctx, kind int) {
	C := buddyKindColors[kind]
	switch kind {
	case 0:
		ellipseFill(cr, 3, -2, 8, 5.5, C.fur)
	case 2:
		ellipseFill(cr, 3, -2, 6.5, 5.5, C.caramel)
	case 3:
		ellipseFill(cr, 3, 0, 8, 5.5, C.cookie)
		rrFill(cr, 4.5, 0, 2.2, 5, 1, artIcing)
	case 4:
		ellipseFill(cr, 3, -1, 8, 6, C.fur)
	case 5:
		ellipseFill(cr, 2, -1, 7.5, 4.5, artGreen)
		circleFill(cr, 5.5, -1, 2.6, artRed)
	}
}

// buddyWingArt: the penguin's wing in pivot space, pose angle 0.
func buddyWingArt(cr *vec.Ctx, kind int) {
	if kind == 1 {
		C := buddyKindColors[kind]
		ellipseFill(cr, 5, -2, 7, 13, C.navy)
	}
}

// The pivots of the rotating parts in body units.
func buddyPawPivot(kind int) (x, y float64) {
	switch kind {
	case 0:
		return 7, 11
	case 2:
		return 7, 10
	case 3:
		return 8, 13
	case 4:
		return 8, 12
	default: // elf
		return 7, 15
	}
}

func buddyTailPivot(kind int) (x, y float64) { return -11, 12 } // puppy
func buddyWingPivot(kind int) (x, y float64) { return 5, 15 }   // penguin

func buddySprite(kind, part int) *sprite {
	key := spriteKey{skBuddyBase + int32(part), int32(kind), 0, 0}
	box := buddyBaseBox
	var draw func(cr *vec.Ctx)
	switch part {
	case 0:
		draw = func(cr *vec.Ctx) { buddyBaseArt(cr, kind) }
	case 1:
		box = [4]float64{-8, -2, 4, 13}
		draw = func(cr *vec.Ctx) { buddyTailArt(cr, kind) }
	case 2:
		box = [4]float64{-2, -5, 8, 4}
		draw = func(cr *vec.Ctx) { buddyPawArt(cr, kind) }
	case 3:
		box = [4]float64{0, -9, 9, 5}
		draw = func(cr *vec.Ctx) { buddyWingArt(cr, kind) }
	}
	return sprites.get(key, box[0], box[1], box[2], box[3], 1, draw)
}

// drawBuddySprites composites one buddy from its cached sprites at the
// current transform (feet at the origin, facing +x, pose transforms NOT
// yet applied — this function applies them like DrawBuddy does).
// alpha < 1 composes the parts each faded — visually indistinguishable
// from the group fade for these opaque overlapping parts.
func drawBuddySprites(cr *vec.Ctx, kind int, pose *BuddyPose, alpha float64) {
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

	// The tail first: it sits behind the body. Its sprite is in pivot
	// space — blitting after translating to the pivot and rotating
	// reproduces the rotated() composition exactly.
	if kind == 0 {
		px, py := buddyTailPivot(kind)
		cr.Save()
		cr.Translate(px, py)
		cr.Rotate(pose.Tail)
		blit(cr, buddySprite(kind, 1), alpha)
		cr.Restore()
	}
	blit(cr, buddySprite(kind, 0), alpha)
	// Wing (penguin) or paw over the body.
	if kind == 1 {
		px, py := buddyWingPivot(kind)
		cr.Save()
		cr.Translate(px, py)
		cr.Rotate(pose.Wing - 0.35)
		blit(cr, buddySprite(kind, 3), alpha)
		cr.Restore()
	} else {
		px, py := buddyPawPivot(kind)
		cr.Save()
		cr.Translate(px, py)
		cr.Rotate(pose.Paw)
		blit(cr, buddySprite(kind, 2), alpha)
		cr.Restore()
	}
	cr.Restore()
}
