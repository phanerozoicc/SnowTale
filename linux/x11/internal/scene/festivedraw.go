package scene

// The festive draw passes — port of festive.js's drawing section. All in
// scene coordinates (y up); the renderer flips.

import (
	"math"

	"github.com/zeyu-snowtale/SnowTale/linux/x11/internal/vec"
)

// DrawNight: the night-sky band (drawn first, z -5).
func (f *FestiveSystem) DrawNight(cr *vec.Ctx) {
	drawNight(cr, f.Scene.Width, f.Scene.Height)
}

// DrawWindowGarlands: window-top garlands (z 5.4), clipped against the
// windows in front.
func (f *FestiveSystem) DrawWindowGarlands(cr *vec.Ctx) {
	for _, g := range f.WindowGarlands {
		if !g.Hidden {
			drawGarlandArt(cr, g)
		}
	}
}

// DrawTrees: the christmas trees (z 7).
func (f *FestiveSystem) DrawTrees(cr *vec.Ctx) {
	t := f.Scene.T
	for _, tr := range f.Trees {
		if tr.Hidden {
			continue
		}
		drawTreeArt(cr, tr, t)
	}
}

// DrawGifts: the dropped gift boxes (z 7.2).
func (f *FestiveSystem) DrawGifts(cr *vec.Ctx) {
	t := f.Scene.T
	for _, g := range f.Gifts {
		if g.Hidden {
			continue
		}
		alpha := 1.0
		scale := g.Scale
		if g.State == "dying" {
			age := t - g.AnimT0
			if g.DieSlow {
				alpha = math.Max(0, 1-age/0.8) // the 36 s fade
			} else {
				// The unwrap pop: 1.5x over 0.14 s, fading over 0.22 s.
				scale = g.Scale * (1 + 0.5*math.Min(1, age/0.14))
				alpha = math.Max(0, 1-age/0.22)
			}
		} else if g.State == "carried" {
			alpha = math.Max(0, 1-(t-g.AnimT0)/0.85)
		}
		if alpha <= 0 {
			continue
		}
		drawGiftArt(cr, g.X, g.Y, g.Rot, scale, g.Style, alpha)
	}
}

// DrawTop: the top garland, the meteor and the small effects — also over
// fullscreen apps.
func (f *FestiveSystem) DrawTop(cr *vec.Ctx) {
	t := f.Scene.T
	if f.TopGarland != nil && !f.TopGarland.Hidden {
		drawGarlandArt(cr, f.TopGarland)
	}
	if f.Meteor != nil {
		drawMeteorArt(cr, f.Meteor)
	}
	for _, fx := range f.Fx {
		drawFxArt(cr, fx, t)
	}
}

// DrawPlows: the plows with their pushed waves, the sleigh's sparkle trail,
// the reindeer (z 500-600).
func (f *FestiveSystem) DrawPlows(cr *vec.Ctx) {
	s := f.Scene
	t := s.T
	for _, sw := range f.Sweepers {
		alpha := 1.0
		rot := 0.0
		scaleK := 1.0
		x := sw.X
		y := sw.Y
		if sw.Dead {
			age := t - sw.ExitT0
			if sw.IsGround {
				alpha = math.Max(0, 1-age/0.3)
			} else {
				p := easeIn(math.Min(1, age/0.72))
				tx := sw.TumbleX - 54*sw.Scale
				ty := math.Max(-40, sw.TumbleY-210)
				cx := sw.TumbleX - 24*sw.Scale
				cy := sw.TumbleY - 2
				q := p
				x = (1-q)*(1-q)*sw.TumbleX + 2*(1-q)*q*cx + q*q*tx
				y = (1-q)*(1-q)*sw.TumbleY + 2*(1-q)*q*cy + q*q*ty
				rot = 0.96 * p
				scaleK = 1 - 0.45*p
				if age < 0.32 {
					alpha = 1
				} else {
					alpha = math.Max(0, 1-(age-0.32)/0.40)
				}
			}
		} else {
			alpha = math.Min(1, (t-sw.Born)/0.16) // the entry fade-in
		}
		drawPlowArt(cr, plowPose{
			X: x, Y: y, Scale: sw.Scale * scaleK, Rot: rot, Alpha: alpha,
			Style: sw.Style, WaveW: sw.WaveW, WaveH: sw.WaveH, T: t,
			WheelPeriod: 0.45 / math.Max(0.5, s.Settings.PlowSpeedScale),
		})
	}
	for _, sp := range f.Sparkles {
		p := (t - sp.Born) / sp.Dur
		drawSparkleArt(cr, sp.X, sp.Y, sp.R*(1-0.8*p), math.Max(0, 1-p), sp.Color)
	}
	if f.Reindeer != nil {
		r := f.Reindeer
		age := t - r.Born
		flip := 1.0
		if !r.LeftToRight {
			flip = -1
		}
		rigScale := 0.62
		if r.WithSanta {
			rigScale = 0.76
		}
		drawReindeerArt(cr, reindeerPose{
			X: r.X, Y: r.Y + r.WobbleY,
			Flip:      flip,
			RigScale:  rigScale,
			RigBobY:   5 * triUp(age, 0.9),
			RigRot:    0.04 * tri(age, 0.9),
			WithSanta: r.WithSanta,
			T:         age,
		})
	}
}
