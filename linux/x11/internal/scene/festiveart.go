package scene

// The festive artwork — port of festiveart.js (itself a port of
// SnowScene+Festive.swift's makeXxx). Everything is drawn through the paint
// helpers in scene coordinates (y up).

import (
	"math"

	"github.com/zeyu-snowtale/SnowTale/linux/x11/internal/paint"
	"github.com/zeyu-snowtale/SnowTale/linux/x11/internal/vec"
)

const operatorAdd = vec.Add

const skNight = 200

// The night band: a vertical gradient over the top max(120, 0.20 h) of the
// monitor, plus a faint aurora hint and the moon. Static for a given
// monitor size, so it is rasterized once into a bitmap and blitted.
func drawNight(cr *vec.Ctx, width, height float64) {
	key := spriteKey{skNight, int32(width), int32(height), 0}
	bandH := math.Max(120, 0.20*height)
	y0 := height - bandH
	// Only the band itself is non-transparent; capture it at device
	// resolution — the gradient and glows have no high-frequency detail.
	sp := sprites.getAt(key, 1, 0, y0-2, width, height, 1, func(cr *vec.Ctx) {
		drawNightArt(cr, width, height)
	})
	blit(cr, sp, 1)
}

func drawNightArt(cr *vec.Ctx, width, height float64) {
	bandH := math.Max(120, 0.20*height)
	y0 := height - bandH
	g := paint.LinearGradientA(0, y0, 0, height, [][]float64{
		{0, 0.03, 0.07, 0.20, 0},
		{0.55, 0.04, 0.09, 0.24, 0.10},
		{1, 0.05, 0.10, 0.28, 0.30},
	})
	cr.Save()
	cr.SetSource(g)
	cr.Rectangle(0, y0, width, bandH)
	cr.Fill()
	cr.Restore()
	cr.Save()
	cr.SetOperator(operatorAdd)
	paint.Glow(cr, width*0.30, height-bandH*0.28, bandH*0.85, paint.RGB(0.24, 0.84, 0.62), 0.028)
	paint.Glow(cr, width*0.52, height-bandH*0.18, bandH*0.7, paint.RGB(0.42, 0.55, 0.95), 0.022)
	cr.Restore()
	mx := width - width*0.10
	my := height - bandH*0.42
	mr := math.Min(26, bandH*0.22)
	paint.Glow(cr, mx, my, mr*2.6, paint.RGB(1.0, 0.96, 0.80), 0.10)
	paint.Circle(cr, mx, my, mr)
	paint.Fill(cr, paint.RGBA(1.0, 0.97, 0.86, 0.30), 0)
	paint.Circle(cr, mx-mr*0.34, my+mr*0.18, mr*0.78)
	paint.Fill(cr, paint.RGBA(0.05, 0.10, 0.28, 0.16), 0)
}

var (
	wireColor = paint.RGBA(0.09, 0.24, 0.14, 0.92)
	capColor  = paint.RGBA(0.78, 0.66, 0.34, 0.95)
)

// spriteColorKey packs a colour for the sprite cache key.
func spriteColorKey(c vec.Color) int32 {
	r := int32(c.R*255 + 0.5)
	g := int32(c.G*255 + 0.5)
	b := int32(c.B*255 + 0.5)
	return r<<16 | g<<8 | b
}

const (
	skBulbGlow = 1 + iota
	skBulbCore
	skBulbCap
)

// bulbGlowSprite: the additive halo of one colour at full intensity,
// blitted scaled by the twinkle — the blit alpha never has to exceed 1.
// Captured at radius 12 so ScaleK up to ~1.5 (touch boost) never clips
// the falloff.
func bulbGlowSprite(col vec.Color) *sprite {
	key := spriteKey{skBulbGlow, spriteColorKey(col), 0, 0}
	return sprites.get(key, -12, -12, 12, 12, 1, func(cr *vec.Ctx) {
		cr.Save()
		cr.SetOperator(operatorAdd)
		paint.Glow(cr, 0, 0, 11, col, 1)
		cr.Restore()
	})
}

// bulbCoreSprite: the glass drop of one colour — the mixed fill and its
// stroke at full alpha, modulated by CoreA at blit time.
func bulbCoreSprite(col vec.Color) *sprite {
	key := spriteKey{skBulbCore, spriteColorKey(col), 0, 0}
	return sprites.get(key, -3, -9.5, 3, -1.5, 1, func(cr *vec.Ctx) {
		white := paint.RGB(1, 1, 1)
		paint.Ellipse(cr, 0, -5.5, 4.8, 6.8)
		paint.Fill(cr, mixc(col, white, 0.28), 0)
		paint.Ellipse(cr, 0, -5.5, 4.8, 6.8)
		paint.Stroke(cr, paint.RGBA(col.R, col.G, col.B, 0.65), 0.5, 0)
	})
}

// bulbCapSprite: the gold cap and the white highlight — colour-independent
// and never alpha-modulated.
func bulbCapSprite() *sprite {
	key := spriteKey{skBulbCap, 0, 0, 0}
	return sprites.get(key, -2.5, -9.5, 2.5, 1.5, 1, func(cr *vec.Ctx) {
		paint.RoundRect(cr, 0, -1.5, 2.8, 2.4, 0.8)
		paint.Fill(cr, capColor, 0)
		paint.Circle(cr, -0.8, -4.2, 0.95)
		paint.Fill(cr, paint.RGBA(1, 1, 1, 0.88), 0)
	})
}

const skGarlandWire = 500

// garlandWireKey hashes the wire geometry: the swag parameters for a full
// garland, the surviving segment polylines for a clipped one. The wire
// changes only when the garland is rebuilt or re-clipped, so the hash
// almost always hits the cached bitmap.
func garlandWireKey(g *Garland) int32 {
	h := uint32(2166136261)
	mix := func(v uint32) {
		h ^= v
		h *= 16777619
	}
	mix(math.Float32bits(float32(g.Wire.Sag)))
	mix(math.Float32bits(float32(g.Wire.StepW)))
	mix(math.Float32bits(float32(g.Wire.Inset)))
	mix(uint32(g.Wire.Swags))
	if g.Segments == nil {
		mix(0)
	} else {
		for _, seg := range g.Segments {
			mix(uint32(len(seg)) + 0x9e37)
			for _, p := range seg {
				mix(math.Float32bits(float32(p[0])))
				mix(math.Float32bits(float32(p[1])))
			}
		}
	}
	return int32(h)
}

// garlandWireArt strokes the wire in garland-local units, exactly as the
// vector path did.
func garlandWireArt(cr *vec.Ctx, g *Garland) {
	cr.NewPath()
	if g.Segments != nil {
		for _, seg := range g.Segments {
			if len(seg) == 0 {
				continue
			}
			cr.MoveTo(seg[0][0], seg[0][1])
			for k := 1; k < len(seg); k++ {
				cr.LineTo(seg[k][0], seg[k][1])
			}
		}
	} else {
		wire := g.Wire
		p0x, p0y := garlandWirePoint(&wire, 0, 0)
		cr.MoveTo(p0x, p0y)
		for i := 0; i < wire.Swags; i++ {
			ex, ey := garlandWirePoint(&wire, i, 1)
			mx, my := garlandWirePoint(&wire, i, 0.5)
			cr.QuadTo(2*mx-(p0x+ex)/2, 2*my-(p0y+ey)/2, ex, ey)
			p0x, p0y = ex, ey
		}
	}
	cr.SetLineWidth(1.4)
	cr.SetSourceRGBA(wireColor.R, wireColor.G, wireColor.B, wireColor.A)
	cr.Stroke()
}

// garlandWireSprite renders the wire once into a bitmap in garland-local
// units and reuses it until the geometry changes (rebuilds, re-clipping).
func garlandWireSprite(g *Garland) *sprite {
	key := spriteKey{skGarlandWire, garlandWireKey(g), 0, 0}
	return sprites.get(key, -2, -g.Wire.Sag-3, g.Width+2, 2, 1, func(cr *vec.Ctx) {
		garlandWireArt(cr, g)
	})
}

// One garland string. The wire is a cached bitmap (static between reclips);
// the bulbs are sprites whose glow and core alpha twinkle per frame.
func drawGarlandArt(cr *vec.Ctx, g *Garland) {
	cr.Save()
	cr.Translate(g.X, g.Y)
	// The repaint's clip in garland-local coordinates: geometry outside
	// it cannot be visible, so neither built nor culled downstream.
	cx0, _, cx1, _ := cr.UserClipRect(4)
	blit(cr, garlandWireSprite(g), 1)
	// The bulbs: cached sprites — the additive glow halo (size and alpha
	// twinkling), the glass drop and the cap with its highlight.
	capSp := bulbCapSprite()
	for i := range g.Bulbs {
		b := g.Bulbs[i]
		if b.Hidden {
			continue
		}
		if b.X < cx0-14 || b.X > cx1+14 {
			continue
		}
		scaleK := b.ScaleK
		if scaleK == 0 {
			scaleK = 1
		}
		glowA := b.GlowA
		if glowA == 0 {
			glowA = 0.7
		}
		glowA *= 0.72
		coreA := b.CoreA
		if coreA == 0 {
			coreA = 0.8
		}
		cr.Save()
		cr.Translate(b.X, b.Y)
		if b.Rot != 0 {
			cr.Rotate(b.Rot)
		}
		if glowA > 0.02 {
			cr.Save()
			cr.SetOperator(operatorAdd)
			cr.Translate(0, -5.2)
			cr.Scale(scaleK, scaleK)
			blit(cr, bulbGlowSprite(b.Color), glowA)
			cr.Restore()
		}
		blit(cr, bulbCoreSprite(b.Color), coreA)
		blit(cr, capSp, 1)
		cr.Restore()
	}
	cr.Restore()
}

func garlandWirePoint(wire *GarlandWire, swag int, u float64) (x, y float64) {
	return wire.Inset + (float64(swag)+u)*wire.StepW, -1 - 4*u*(1-u)*wire.Sag
}

var (
	tierColors = [3]vec.Color{
		paint.RGB(0.08, 0.36, 0.20),
		paint.RGB(0.10, 0.44, 0.25),
		paint.RGB(0.13, 0.52, 0.29),
	}
	tierStroke = paint.RGBA(0.05, 0.22, 0.12, 0.55)
	tiers      = [3][3]float64{{11, 38, 28}, {28, 56, 22}, {46, 72, 15}}
	baubles    = [6]struct {
		x, y float64
		col  vec.Color
	}{
		{-12, 20, paint.RGB(1.0, 0.23, 0.19)},
		{6, 23, paint.RGB(1, 0.84, 0.24)},
		{16, 17, paint.RGB(1, 0.62, 0.20)},
		{-8, 37, paint.RGB(1, 0.84, 0.24)},
		{9, 41, paint.RGB(1.0, 0.23, 0.19)},
		{0, 56, paint.RGB(1, 0.92, 0.66)},
	}
)

const (
	skTreeBase = 400 + iota
	skTreeBauble
	skTreeStar
	skGift
)

// treeBaseArt: the static tree — trunk, base gifts, foliage tiers with
// their snow edges, and the solid bauble cores. Everything but the pulsing
// glows and star.
func treeBaseArt(cr *vec.Ctx) {
	paint.RoundRect(cr, 0, 7, 11, 14, 2)
	paint.Fill(cr, paint.RGB(0.44, 0.25, 0.13), 0)
	miniGiftArt(cr, -15, 5, 11, paint.RGB(0.86, 0.20, 0.24), paint.RGB(0.98, 0.80, 0.28))
	miniGiftArt(cr, 14, 4.5, 10, paint.RGB(0.14, 0.50, 0.28), paint.RGB(0.98, 0.80, 0.28))
	for i := 0; i < 3; i++ {
		bottomY := tiers[i][0]
		topY := tiers[i][1]
		halfW := tiers[i][2]
		cr.NewPath()
		cr.MoveTo(0, topY)
		paint.QuadTo(cr, halfW*0.52, (bottomY+topY)*0.5-2, halfW, bottomY)
		paint.QuadTo(cr, halfW*0.45, bottomY-2, 0, bottomY+3.5)
		paint.QuadTo(cr, -halfW*0.45, bottomY-2, -halfW, bottomY)
		paint.QuadTo(cr, -halfW*0.52, (bottomY+topY)*0.5-2, 0, topY)
		cr.ClosePath()
		paint.Fill(cr, tierColors[i], 0)
		paint.Stroke(cr, tierStroke, 1.0, 0)
		cr.NewPath()
		cr.MoveTo(-0.82*halfW, bottomY+2.2)
		paint.QuadTo(cr, -0.45*halfW, bottomY+1.5, -0.18*halfW, bottomY+6.0)
		paint.Stroke(cr, paint.RGBA(0.96, 0.96, 0.96, 0.78), 2.0, 0)
		cr.NewPath()
		cr.MoveTo(0.20*halfW, bottomY+5.8)
		paint.QuadTo(cr, 0.50*halfW, bottomY+1.2, 0.80*halfW, bottomY+2.0)
		paint.Stroke(cr, paint.RGBA(0.96, 0.96, 0.96, 0.78), 2.0, 0)
	}
	for _, ba := range baubles {
		paint.Circle(cr, ba.x, ba.y, 2.3)
		paint.Fill(cr, ba.col, 0)
	}
}

// treeBaseSprite: the static tree body in tree-local units (origin at the
// trunk base). The star slot at the top is drawn separately.
func treeBaseSprite() *sprite {
	key := spriteKey{skTreeBase, 0, 0, 0}
	return sprites.get(key, -30, -1, 30, 70, 1, treeBaseArt)
}

// treeStarSprite: the top star at rest scale.
func treeStarSprite() *sprite {
	key := spriteKey{skTreeStar, 0, 0, 0}
	return sprites.get(key, -9, -9, 9, 9, 1, func(cr *vec.Ctx) {
		cr.NewPath()
		for v := 0; v < 10; v++ {
			angle := float64(v)*math.Pi/5 - math.Pi/2
			r := 7.2
			if v%2 != 0 {
				r = 3.2
			}
			px := math.Cos(angle) * r
			py := -math.Sin(angle) * r
			if v == 0 {
				cr.MoveTo(px, py)
			} else {
				cr.LineTo(px, py)
			}
		}
		cr.ClosePath()
		paint.Fill(cr, paint.RGB(1.0, 0.84, 0.22), 0)
		paint.Stroke(cr, paint.RGBA(1.0, 0.95, 0.65, 0.9), 0.8, 0)
	})
}

// baubleGlowSprite: the bauble halo of one colour at full intensity,
// blitted additive with the pulse as the alpha.
func baubleGlowSprite(col vec.Color) *sprite {
	key := spriteKey{skTreeBauble, spriteColorKey(col), 0, 0}
	return sprites.get(key, -6.5, -6.5, 6.5, 6.5, 1, func(cr *vec.Ctx) {
		cr.Save()
		cr.SetOperator(operatorAdd)
		paint.Glow(cr, 0, 0, 5.5, col, 1)
		cr.Restore()
	})
}

// One christmas tree (makeChristmasTree): the static body and solid bauble
// cores come from the cached sprite; the pulsing glows, the star and the
// hung gifts animate as small blits or vector art on top.
func drawTreeArt(cr *vec.Ctx, tree *Tree, t float64) {
	cr.Save()
	cr.Translate(tree.X, tree.Y)
	rot := tree.Rot + tree.TapRot
	sc := tree.CurrentScale
	fadeK := 1.0
	if tree.Removing {
		p := tree.RemoveP
		sc = tree.CurrentScale*(1-p) + 0.05*p
		rot += 0.55 * p
		fadeK = 1 - p
	}
	if rot != 0 {
		cr.Rotate(rot)
	}
	cr.Scale(sc, sc)
	// Whole-tree cull: outside the repaint clip nothing is constructed.
	cx0, cy0, cx1, cy1 := cr.UserClipRect(4)
	if cx1 < -34 || cx0 > 34 || cy1 < -4 || cy0 > 88 {
		cr.Restore()
		return
	}

	blit(cr, treeBaseSprite(), fadeK)

	for i, ba := range baubles {
		half := 0.55 + float64(i%3)*0.18
		local := t - (tree.Phase + float64(i)*0.22)
		k := tri(local, half*2)*0.5 + 0.5
		a := 0.25 + (0.95-0.25)*math.Max(0, k)
		cr.Save()
		cr.SetOperator(operatorAdd)
		cr.Translate(ba.x, ba.y)
		blit(cr, baubleGlowSprite(ba.col), a*fadeK)
		cr.Restore()
	}
	starK := tri(t-tree.Phase, 1.8)*0.5 + 0.5
	starScale := 0.94 + (1.14-0.94)*math.Max(0, starK)
	cr.Save()
	cr.Translate(0, 76)
	cr.Scale(starScale, starScale)
	blit(cr, treeStarSprite(), fadeK)
	cr.Restore()
	for i := range tree.GiftsHung {
		hung := &tree.GiftsHung[i]
		slot := TreeSlots[hung.SlotIdx%9]
		age := t - hung.HungT
		hs := 0.54
		if age < 0.12 {
			hs = 0.54 + (0.72-0.54)*(age/0.12)
		} else if age < 0.24 {
			hs = 0.72 + (0.54-0.72)*((age-0.12)/0.12)
		}
		drawGiftArt(cr, slot[0], slot[1], 0, hs, hung.Style, fadeK)
	}
	cr.Restore()
}

// One of the little presents under the tree.
func miniGiftArt(cr *vec.Ctx, x, y, size float64, boxCol, ribbonCol vec.Color) {
	h := size * 0.86
	paint.RoundRect(cr, x, y, size, h, 1.5)
	paint.Fill(cr, boxCol, 0)
	paint.RoundRect(cr, x, y, 2.2, h, 0.8)
	paint.Fill(cr, ribbonCol, 0)
}

var plowStyles = [4][7]vec.Color{
	{paint.RGB(0.98, 0.76, 0.14), paint.RGB(0.85, 0.60, 0.08), paint.RGB(0.16, 0.18, 0.22), paint.RGB(1.00, 0.45, 0.08), paint.RGB(0.66, 0.84, 0.98), paint.RGB(0.76, 0.80, 0.86), paint.RGB(0.52, 0.56, 0.62)},
	{paint.RGB(0.86, 0.16, 0.20), paint.RGB(0.96, 0.78, 0.24), paint.RGB(0.14, 0.54, 0.30), paint.RGB(1.00, 0.86, 0.28), paint.RGB(0.72, 0.90, 1.00), paint.RGB(0.94, 0.80, 0.36), paint.RGB(0.72, 0.52, 0.14)},
	{paint.RGB(0.74, 0.44, 0.22), paint.RGB(0.99, 0.97, 0.94), paint.RGB(0.90, 0.22, 0.28), paint.RGB(1.00, 0.46, 0.62), paint.RGB(0.76, 0.92, 0.98), paint.RGB(0.98, 0.95, 0.92), paint.RGB(0.88, 0.22, 0.28)},
	{paint.RGB(0.32, 0.72, 0.96), paint.RGB(0.86, 0.96, 1.00), paint.RGB(0.20, 0.48, 0.80), paint.RGB(0.68, 0.94, 1.00), paint.RGB(0.90, 0.98, 1.00), paint.RGB(0.82, 0.94, 1.00), paint.RGB(0.42, 0.72, 0.92)},
}

var (
	charcoal    = paint.RGB(0.16, 0.18, 0.22)
	tire        = paint.RGB(0.12, 0.13, 0.15)
	hub         = paint.RGB(0.62, 0.66, 0.72)
	systemGreen = paint.RGB(0.20, 0.78, 0.35)
)

// plowPose is what drawPlow needs of one plow.
type plowPose struct {
	X, Y, Scale, Rot, Alpha float64
	Style                   int
	WaveW, WaveH            float64
	T, WheelPeriod          float64
}

// One snowplow (makeSnowplow). The artwork faces +x in local units, the
// origin on the surface line; festive drives right-to-left, so the x scale
// is negative.
func drawPlowArt(cr *vec.Ctx, pose plowPose) {
	style := int(clampf(float64(pose.Style), 0, 3))
	st := plowStyles[style]
	bodyMain, bodyTrim, bedAccent, beaconCol := st[0], st[1], st[2], st[3]
	glassCol, bladeCol, bladeEdgeCol := st[4], st[5], st[6]
	cr.Save()
	cr.Translate(pose.X, pose.Y)
	if pose.Rot != 0 {
		cr.Rotate(pose.Rot)
	}
	cr.Scale(-pose.Scale, pose.Scale)
	alpha := pose.Alpha
	if alpha == 0 {
		alpha = 1
	}
	cr.Translate(0, 0.8*tri(pose.T, 0.18))
	fade := alpha

	if style == 1 {
		paint.RoundRect(cr, -24, 27, 11, 10, 1.5)
		paint.Fill(cr, paint.RGB(0.14, 0.60, 0.34), fade)
		paint.RoundRect(cr, -24, 27, 2.5, 10, 0.9)
		paint.Fill(cr, bodyTrim, fade)
		paint.RoundRect(cr, -11, 28, 12, 12, 1.5)
		paint.Fill(cr, bodyTrim, fade)
		paint.RoundRect(cr, -11, 28, 2.5, 12, 0.9)
		paint.Fill(cr, bodyMain, fade)
	} else {
		cr.NewPath()
		cr.MoveTo(-32, 24)
		paint.QuadTo(cr, -18, 31, -4, 24)
		cr.ClosePath()
		paint.Fill(cr, paint.RGB(0.98, 0.98, 0.98), fade)
	}

	paint.RoundRect(cr, -18, 16, 32, 16, 3.5)
	paint.Fill(cr, bodyMain, fade)

	if style == 2 || style == 0 {
		for i := 0; i < 3; i++ {
			cr.Save()
			cr.Translate(-27+float64(i)*8, 13)
			cr.Rotate(-0.38)
			paint.RoundRect(cr, 0, 0, 3.5, 9, 1)
			paint.Fill(cr, bedAccent, fade)
			cr.Restore()
		}
		if style == 2 {
			paint.RoundRect(cr, -18, 23, 32, 3, 1.5)
			paint.Fill(cr, bodyTrim, fade)
			for i := 0; i < 3; i++ {
				paint.Circle(cr, -26+float64(i)*8, 20, 1.8)
				if i == 1 {
					paint.Fill(cr, systemGreen, fade)
				} else {
					paint.Fill(cr, bedAccent, fade)
				}
			}
		}
	} else if style == 1 {
		paint.RoundRect(cr, -18, 16, 32, 3, 1.2)
		paint.Fill(cr, bodyTrim, fade)
		paint.Circle(cr, -18, 16, 4.5)
		paint.Stroke(cr, bedAccent, 2.4, fade)
		paint.Circle(cr, -18, 20, 1.3)
		paint.Fill(cr, bodyMain, fade)
	} else if style == 3 {
		paint.RoundRect(cr, -18, 16, 32, 3.5, 1.5)
		paint.Fill(cr, bodyTrim, fade)
		for i := 0; i < 3; i++ {
			paint.Circle(cr, -25+float64(i)*7, 16, 1.6)
			paint.Fill(cr, paint.RGB(0.99, 0.99, 0.99), fade)
		}
	}

	paint.RoundRect(cr, 11, 19, 24, 22, 4.5)
	paint.Fill(cr, bodyMain, fade)
	paint.RoundRect(cr, 11, 29.2, 23, 3.5, 1.7)
	paint.Fill(cr, bodyTrim, fade)
	paint.RoundRect(cr, 15, 22, 12, 10, 2)
	paint.Fill(cr, glassCol, fade)

	blinkK := tri(pose.T, 0.52)*0.5 + 0.5
	beaconA := (0.16 + (0.95-0.16)*math.Max(0, blinkK)) * 0.38 * fade
	paint.Glow(cr, 12, 33.5, 6.5, beaconCol, beaconA)
	paint.RoundRect(cr, 12, 32.5, 5.5, 4.2, 1.5)
	paint.Fill(cr, beaconCol, fade)

	if style == 3 {
		cr.NewPath()
		cr.MoveTo(-35, 2)
		cr.LineTo(24, 2)
		paint.QuadTo(cr, 30, 2, 31, 8)
		paint.Stroke(cr, bodyTrim, 3.2, fade)
		paint.RoundRect(cr, -20, 5, 3, 6, 1)
		paint.Fill(cr, bodyTrim, fade)
		paint.RoundRect(cr, 14, 5, 3, 6, 1)
		paint.Fill(cr, bodyTrim, fade)
	} else {
		paint.RoundRect(cr, -4, 7, 60, 5, 2)
		paint.Fill(cr, charcoal, fade)
		wheelRot := -2 * math.Pi * (pose.T / math.Max(0.05, pose.WheelPeriod))
		for _, wx := range [2]float64{-20, 14} {
			paint.Circle(cr, wx, 5.5, 5.5)
			paint.Fill(cr, tire, fade)
			paint.Circle(cr, wx, 5.5, 2.3)
			paint.Fill(cr, hub, fade)
			cr.Save()
			cr.Translate(wx, 5.5)
			cr.Rotate(wheelRot)
			paint.RoundRect(cr, 0, 0, 3.5, 1, 0.5)
			paint.Fill(cr, tire, fade)
			cr.Restore()
		}
	}

	paint.RoundRect(cr, 28, 6, 14, 3.5, 1.5)
	paint.Fill(cr, bladeEdgeCol, fade)
	cr.NewPath()
	cr.MoveTo(32, 18)
	paint.QuadTo(cr, 34, 7, 39, 0.5)
	cr.LineTo(35, 0.5)
	paint.QuadTo(cr, 31, 7, 29, 17)
	cr.ClosePath()
	paint.Fill(cr, bladeCol, fade)
	paint.Stroke(cr, bladeEdgeCol, 0.8, fade)

	if pose.WaveW > 0 && pose.WaveW >= 3 {
		w := pose.WaveW
		h := pose.WaveH
		cr.NewPath()
		cr.MoveTo(37, 0)
		paint.QuadTo(cr, 37+w*0.15, h*0.9, 37+w*0.45, h)
		paint.QuadTo(cr, 37+w*0.78, h*0.65, 37+w, 0)
		cr.ClosePath()
		paint.Fill(cr, paint.RGBA(0.99, 0.99, 0.99, 0.97), fade)
		paint.Stroke(cr, paint.RGBA(0.78, 0.85, 0.96, 0.7), 0.6, fade)
	}
	cr.Restore()
}

var (
	deerBrown       = paint.RGB(0.48, 0.27, 0.13)
	deerDarkBrown   = paint.RGB(0.34, 0.18, 0.09)
	deerMidBrown    = paint.RGB(0.41, 0.22, 0.11)
	deerAntlerBrown = paint.RGB(0.24, 0.12, 0.06)
	deerBelly       = paint.RGB(0.76, 0.56, 0.35)
	deerCream       = paint.RGB(0.90, 0.76, 0.56)
	deerRed         = paint.RGB(0.88, 0.12, 0.14)
	deerDeepRed     = paint.RGB(0.66, 0.08, 0.10)
	deerGold        = paint.RGB(0.96, 0.74, 0.22)
	deerGreen       = paint.RGB(0.12, 0.48, 0.25)
	sackBrown       = paint.RGB(0.56, 0.36, 0.18)
	cream           = paint.RGB(0.90, 0.76, 0.56)
)

type deerSpec struct {
	x, y  float64
	scale float64
	col   vec.Color
	lead  bool
	phase float64
}

var deerSpecsSanta = [4]deerSpec{
	{12, -2, 0.82, deerDarkBrown, false, 0.10},
	{34, 9, 0.78, deerMidBrown, false, 0.04},
	{84, 4, 0.76, deerDarkBrown, false, 0.12},
	{128, 15, 0.74, deerBrown, true, 0.00},
}

var deerSpecsPlain = [2]deerSpec{
	{15, 0, 0.82, deerDarkBrown, false, 0.08},
	{78, 13, 0.72, deerBrown, true, 0.00},
}

// reindeerPose is what drawReindeer needs of the flight.
type reindeerPose struct {
	X, Y, Flip float64
	RigScale   float64
	RigBobY    float64
	RigRot     float64
	WithSanta  bool
	T          float64
}

// The reindeer team with the sleigh (makeReindeer). T is the flight's age
// in seconds, driving the leg gallop, the rig bob and Santa's wave.
func drawReindeerArt(cr *vec.Ctx, pose reindeerPose) {
	cr.Save()
	cr.Translate(pose.X, pose.Y)
	if pose.Flip < 0 {
		cr.Scale(-1, 1)
	}
	cr.Translate(0, pose.RigBobY)
	if pose.RigRot != 0 {
		cr.Rotate(pose.RigRot)
	}
	cr.Scale(pose.RigScale, pose.RigScale)
	var specs []deerSpec
	if pose.WithSanta {
		specs = deerSpecsSanta[:]
	} else {
		specs = deerSpecsPlain[:]
	}

	drawSleighArt(cr, pose.WithSanta, pose.T)

	for _, spec := range specs {
		cr.NewPath()
		cr.MoveTo(-46, 12)
		paint.QuadTo(cr, (spec.x-46)*0.5, spec.y-6, spec.x+28*spec.scale, spec.y+8*spec.scale)
		paint.Stroke(cr, deerGold, 1.6, 0)
	}

	for _, spec := range specs {
		drawDeerArt(cr, spec.x, spec.y, spec.scale, spec.col, spec.lead, spec.phase, pose.T)
	}

	if pose.WithSanta {
		drawSantaArt(cr, pose.T)
	}
	cr.Restore()
}

// One reindeer (makeDeer), x forward.
func drawDeerArt(cr *vec.Ctx, x, y, scale float64, colour vec.Color, lead bool, phase, t float64) {
	cr.Save()
	cr.Translate(x, y)
	cr.Scale(scale, scale)
	legXs := [4]float64{-24, -9, 9, 24}
	for i := 0; i < 4; i++ {
		a := -0.72
		if i == 0 || i == 2 {
			a = 0.72
		}
		rot := a * tri(t-(phase+float64(i)*0.025), 0.34)
		cr.Save()
		cr.Translate(legXs[i], -10)
		cr.Rotate(rot)
		paint.RoundRect(cr, 0, -11, 5, 26, 2)
		paint.Fill(cr, colour, 0)
		cr.Restore()
	}
	paint.Polygon(cr, [][2]float64{{-31, 5}, {-47, 13}, {-42, -2}})
	paint.Fill(cr, deerCream, 0)
	paint.Ellipse(cr, -2, 0, 67, 34)
	paint.Fill(cr, colour, 0)
	paint.Ellipse(cr, 1, -6, 43, 14)
	paint.Fill(cr, deerBelly, 0)
	cr.Save()
	cr.Translate(25, 4)
	cr.Rotate(-0.35)
	paint.RoundRect(cr, 0, 0, 11, 22, 4)
	paint.Fill(cr, deerRed, 0)
	cr.Restore()
	paint.Circle(cr, 31, -5, 3.4)
	paint.Fill(cr, deerGold, 0)
	paint.Ellipse(cr, 35, 11, 27, 31)
	paint.Fill(cr, colour, 0)
	paint.Ellipse(cr, 28, 24, 9, 14)
	paint.Fill(cr, deerCream, 0)
	paint.Ellipse(cr, 50, 5, 25, 14)
	paint.Fill(cr, deerCream, 0)
	paint.Circle(cr, 42, 15, 2.1)
	paint.Fill(cr, deerAntlerBrown, 0)
	for _, baseX := range [2]float64{29, 41} {
		cr.Save()
		cr.Translate(baseX, 23)
		cr.Save()
		cr.Translate(0, 10)
		cr.Rotate(0.12)
		paint.RoundRect(cr, 0, 0, 3, 24, 1.5)
		paint.Fill(cr, deerAntlerBrown, 0)
		cr.Restore()
		branches := [3][3]float64{{9, -0.85, -5}, {15, 0.8, 5}, {21, -0.75, -5}}
		for b := 0; b < 3; b++ {
			cr.Save()
			cr.Translate(branches[b][2], branches[b][0])
			cr.Rotate(branches[b][1])
			paint.RoundRect(cr, 0, 0, 2.5, 13, 1.2)
			paint.Fill(cr, deerAntlerBrown, 0)
			cr.Restore()
		}
		cr.Restore()
	}
	if lead {
		paint.Glow(cr, 63, 6, 8, deerRed, 0.28*2.2)
		paint.Circle(cr, 63, 6, 4.4)
		paint.Fill(cr, deerRed, 0)
	} else {
		paint.Circle(cr, 62, 6, 2.8)
		paint.Fill(cr, deerDarkBrown, 0)
	}
	cr.Restore()
}

// The sleigh with its gifts.
func drawSleighArt(cr *vec.Ctx, withSanta bool, t float64) {
	cr.NewPath()
	cr.MoveTo(-132, -31)
	cr.CurveTo(-112, -38, -64, -38, -42, -31)
	paint.QuadTo(cr, -22, -32, -24, -14)
	paint.Stroke(cr, deerGold, 5, 0)
	paint.RoundRect(cr, -108, -23, 4, 18, 2)
	paint.Fill(cr, deerGold, 0)
	paint.RoundRect(cr, -52, -23, 4, 18, 2)
	paint.Fill(cr, deerGold, 0)
	cr.NewPath()
	cr.MoveTo(-130, 12)
	paint.QuadTo(cr, -88, 4, -44, 10)
	paint.QuadTo(cr, -36, -8, -34, -19)
	cr.LineTo(-116, -19)
	paint.QuadTo(cr, -129, -4, -130, 12)
	cr.ClosePath()
	paint.Fill(cr, deerRed, 0)
	paint.RoundRect(cr, -86, 9, 86, 5.5, 2.8)
	paint.Fill(cr, deerGold, 0)
	cr.Save()
	cr.Translate(-124, 22)
	cr.Rotate(-0.14)
	paint.RoundRect(cr, 0, 0, 11, 56, 5.5)
	paint.Fill(cr, deerDeepRed, 0)
	cr.Restore()
	if withSanta {
		paint.Ellipse(cr, -102, 18, 34, 34)
		paint.Fill(cr, sackBrown, 0)
		sleighGiftArt(cr, -108, 31, 15, 14, deerGreen, deerGold)
		sleighGiftArt(cr, -94, 29, 14, 16, cream, deerRed)
	} else {
		sleighGiftArt(cr, -94, 18, 24, 25, deerGreen, cream)
		sleighGiftArt(cr, -68, 16, 27, 21, cream, deerRed)
	}
}

// A rounded box with both ribbons.
func sleighGiftArt(cr *vec.Ctx, x, y, w, h float64, colour, ribbon vec.Color) {
	paint.RoundRect(cr, x, y, w, h, 2)
	paint.Fill(cr, colour, 0)
	paint.RoundRect(cr, x, y, 4, h, 1)
	paint.Fill(cr, ribbon, 0)
	paint.RoundRect(cr, x, y, w, 4, 1)
	paint.Fill(cr, ribbon, 0)
}

// Santa waving in the sleigh.
func drawSantaArt(cr *vec.Ctx, t float64) {
	white := paint.RGB(0.99, 0.99, 0.99)
	paint.Glow(cr, -10, 8, 120, paint.RGB(1.0, 0.84, 0.38), 0.14)
	paint.Ellipse(cr, -86, -12, 78, 18)
	paint.Fill(cr, paint.RGBA(0, 0, 0, 0.28), 0)
	paint.RoundRect(cr, -84, 10.5, 68, 2.5, 1.2)
	paint.Fill(cr, paint.RGBA(1.0, 0.94, 0.72, 0.85), 0)

	cr.Save()
	cr.Translate(-66, 20)
	paint.Ellipse(cr, -1, -2, 32, 30)
	paint.Fill(cr, deerRed, 0)
	paint.RoundRect(cr, 4, -2, 5.5, 24, 2.5)
	paint.Fill(cr, white, 0)
	paint.Ellipse(cr, 0, 10, 24, 8)
	paint.Fill(cr, white, 0)
	paint.RoundRect(cr, -1, -6, 28, 5.5, 2)
	paint.Fill(cr, paint.RGB(0.10, 0.10, 0.10), 0)
	paint.RoundRect(cr, 4, -6, 7.5, 6.5, 1.2)
	paint.Fill(cr, deerGold, 0)
	paint.Circle(cr, 1, 16, 10.5)
	paint.Fill(cr, paint.RGB(0.99, 0.82, 0.72), 0)
	paint.Circle(cr, 2.5, 14, 2.6)
	paint.Fill(cr, paint.RGBA(0.88, 0.12, 0.14, 0.45), 0)
	paint.Circle(cr, 8.5, 14, 2.6)
	paint.Fill(cr, paint.RGBA(0.88, 0.12, 0.14, 0.45), 0)
	paint.Ellipse(cr, 3, 7, 22, 18)
	paint.Fill(cr, white, 0)
	paint.Ellipse(cr, 5, 2, 14, 11)
	paint.Fill(cr, white, 0)
	paint.Ellipse(cr, 6, 12, 13, 5)
	paint.Fill(cr, white, 0)
	paint.Ellipse(cr, 2, 21, 4.5, 2)
	paint.Fill(cr, white, 0)
	paint.Ellipse(cr, 7.5, 21, 4.5, 2)
	paint.Fill(cr, white, 0)
	paint.Circle(cr, 2.8, 18.5, 1.4)
	paint.Fill(cr, paint.RGB(0.14, 0.14, 0.14), 0)
	paint.Circle(cr, 7.5, 18.5, 1.4)
	paint.Fill(cr, paint.RGB(0.14, 0.14, 0.14), 0)
	paint.Circle(cr, 7.8, 15.2, 2.4)
	paint.Fill(cr, deerRed, 0)
	cr.NewPath()
	cr.MoveTo(-9, 21)
	cr.LineTo(11, 21)
	paint.QuadTo(cr, -2, 38, -16, 31)
	cr.ClosePath()
	paint.Fill(cr, deerRed, 0)
	paint.RoundRect(cr, 1, 21, 22, 6, 3)
	paint.Fill(cr, white, 0)
	paint.Circle(cr, -16, 31, 4)
	paint.Fill(cr, white, 0)
	cr.Save()
	cr.Translate(8, 4)
	paint.RoundRect(cr, 7, 0, 17, 6.5, 3)
	paint.Fill(cr, deerRed, 0)
	paint.Circle(cr, 16, 0, 3.8)
	paint.Fill(cr, white, 0)
	cr.Restore()
	waveK := tri(t, 0.84)*0.5 + 0.5
	waveRot := -0.18 + (0.25+0.18)*math.Max(0, waveK)
	cr.Save()
	cr.Translate(-4, 8)
	cr.Rotate(waveRot)
	paint.RoundRect(cr, -6, 6, 15, 6, 3)
	paint.Fill(cr, deerRed, 0)
	paint.Circle(cr, -13, 11, 3.5)
	paint.Fill(cr, white, 0)
	cr.Restore()
	cr.Restore()
}

type giftStyle struct {
	w, h   float64
	box    vec.Color
	lid    vec.Color
	ribbon vec.Color
	dot    vec.Color
}

var giftStyles = [4]giftStyle{
	{18, 16, paint.RGB(0.86, 0.14, 0.18), paint.RGB(0.94, 0.22, 0.24), paint.RGB(0.98, 0.80, 0.24), paint.RGB(1, 1, 1)},
	{21, 15, paint.RGB(0.11, 0.50, 0.28), paint.RGB(0.16, 0.58, 0.34), paint.RGB(0.90, 0.18, 0.22), paint.RGB(0.98, 0.86, 0.40)},
	{16, 19, paint.RGB(0.96, 0.76, 0.28), paint.RGB(1.00, 0.84, 0.38), paint.RGB(0.84, 0.12, 0.18), paint.RGB(1, 1, 1)},
	{20, 18, paint.RGB(0.96, 0.95, 0.92), paint.RGB(0.90, 0.16, 0.22), paint.RGB(0.14, 0.56, 0.32), paint.RGB(0.90, 0.16, 0.22)},
}

var giftStroke = paint.RGBA(0, 0, 0, 0.16)

// One christmas gift box (makeChristmasGiftBox) drawn centred at (x, y).
func drawGiftArt(cr *vec.Ctx, x, y, rot, scale float64, style int, alpha float64) {
	st := giftStyles[int(clampf(float64(style), 0, 3))]
	w, h, box, lid, ribbon, dot := st.w, st.h, st.box, st.lid, st.ribbon, st.dot
	cr.Save()
	cr.Translate(x, y)
	if rot != 0 {
		cr.Rotate(rot)
	}
	cr.Scale(scale, scale)
	a := alpha
	if a == 0 {
		a = 1
	}
	paint.RoundRect(cr, 0, 0, w, h, 2.5)
	paint.Fill(cr, box, a)
	paint.RoundRect(cr, 0, 0, w, h, 2.5)
	paint.Stroke(cr, giftStroke, 0.6, a)
	paint.RoundRect(cr, 0, h/2-1.8, w+2.4, 4.5, 1.5)
	paint.Fill(cr, lid, a)
	paint.RoundRect(cr, 0, h/2-1.8, w+2.4, 4.5, 1.5)
	paint.Stroke(cr, giftStroke, 0.6, a)
	for _, sx := range [2]float64{-1, 1} {
		paint.Circle(cr, sx*0.26*w, -0.14*h, 1.4)
		paint.Fill(cr, dot, a*0.75)
	}
	paint.RoundRect(cr, 0, 0, 3.6, h+2.4, 1)
	paint.Fill(cr, ribbon, a)
	paint.RoundRect(cr, 0, -1, w+1.8, 3.2, 1)
	paint.Fill(cr, ribbon, a)
	topY := h/2 + 1.4
	for _, sx := range [2]float64{-1, 1} {
		cr.Save()
		cr.Translate(sx*3.5, topY+1.2)
		cr.Rotate(-sx * 0.35)
		paint.Ellipse(cr, 0, 0, 6.5, 4.2)
		paint.Fill(cr, ribbon, a)
		paint.Ellipse(cr, 0, 0, 6.5, 4.2)
		paint.Stroke(cr, paint.RGBA(1, 1, 1, 0.35), 0.5, a)
		cr.Restore()
	}
	paint.Circle(cr, 0, topY+0.4, 2)
	paint.Fill(cr, ribbon, a)
	cr.Restore()
}

// The christmas meteor at its current position.
func drawMeteorArt(cr *vec.Ctx, m *Meteor) {
	alpha := m.Alpha
	cr.Save()
	cr.Translate(m.X, m.Y)
	tx := -m.Dx * 0.36
	ty := -m.Dy * 0.36
	cr.Save()
	cr.SetOperator(operatorAdd)
	paint.Glow(cr, 0, 0, 8.5, paint.RGB(1.0, 0.96, 0.72), 0.5*alpha)
	cr.Restore()
	paint.Line(cr, [][2]float64{{0, 0}, {tx, ty}}, 4.6, paint.RGB(0.58, 0.88, 1.0), 0.72*alpha)
	paint.Line(cr, [][2]float64{{0, 0}, {tx, ty}}, 2.0, paint.RGB(1.0, 0.98, 0.86), 0.92*alpha)
	paint.Circle(cr, 0, 0, 4.2)
	paint.Fill(cr, paint.RGB(1.0, 0.96, 0.72), alpha)
	cr.Restore()
}

// One sparkle of the sleigh's trail.
func drawSparkleArt(cr *vec.Ctx, x, y, r, alpha float64, color vec.Color) {
	paint.Glow(cr, x, y, math.Max(0.5, r)*2, color, 0.5*alpha)
	paint.Circle(cr, x, y, math.Max(0.3, r))
	paint.Fill(cr, color, alpha)
}

// One small effect: 'sparkle', 'ring' or 'mdust'.
func drawFxArt(cr *vec.Ctx, fx *Fx, t float64) {
	p := math.Min(1, math.Max(0, (t-fx.Born)/fx.Dur))
	switch fx.Kind {
	case "sparkle":
		x := fx.X + fx.Dx*p
		y := fx.Y + fx.Dy*p
		scale := 1 - 0.8*p
		paint.Glow(cr, x, y, fx.R*2.5*scale, fx.Color, (1-p)*0.6)
		paint.Circle(cr, x, y, math.Max(0.2, fx.R*scale))
		paint.Fill(cr, fx.Color, 1-p)
	case "ring":
		r := 16 * (1 + (5.5-1)*p)
		paint.Circle(cr, fx.X, fx.Y, r)
		paint.Stroke(cr, paint.RGB(0.36, 0.96, 0.78), 3.0, (1-p)*0.88)
	case "mdust":
		scale := 1 - 0.8*p
		paint.Glow(cr, fx.X, fx.Y, fx.R*2.2*scale, fx.Color, (1-p)*0.6)
		paint.Circle(cr, fx.X, fx.Y, math.Max(0.2, fx.R*scale))
		paint.Fill(cr, fx.Color, (1-p)*0.95)
	}
}
