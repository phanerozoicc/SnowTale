package scene

import (
	"math"

	"github.com/zeyu-snowtale/SnowTale/linux/x11/internal/paint"
	"github.com/zeyu-snowtale/SnowTale/linux/x11/internal/vec"
)

// Particle physics constants (SnowScene.swift:1846-1945).
const (
	ParticleGravity  = 900.0 // pt/s² (Cfg.gravity)
	particleDrag     = 1.2   // horizontal drag per second
	clumpWind        = 55.0  // pt/s at windBias ±1
	ignoreTime       = 0.35  // s a clump ignores landing after spawning
	maxClumpsDefault = 900   // Cfg.maxClumps
)

var (
	clumpColor     = paint.RGBA(1.0, 0.985, 0.955, 0.95)
	starColor      = paint.RGB(1.0, 0.84, 0.26)
	heartColor     = paint.RGB(1.0, 0.44, 0.62)
	whiteColor     = paint.RGBA(0.99, 0.99, 0.99, 0.95)
	fireworkColors = []vec.Color{
		paint.RGB(1.0, 0.27, 0.23),
		paint.RGB(1.0, 0.84, 0.26),
		paint.RGB(0.26, 0.88, 0.54),
		paint.RGB(0.45, 0.84, 1.0),
	}
)

// Clump is a flying snow clump torn off a pile.
type Clump struct {
	X, Y             float64
	Vx, Vy           float64
	Size, Alpha      float64
	Born             float64
	IgnoreUntil      float64
	CanSettle        bool
	SettleBelowY     float64
	SourceID         int // -1 = none
	HasSource        bool
	DiscardOnLanding bool
}

// Burst is one heart/star/dot spark flying out of a point.
type Burst struct {
	X0, Y0, Dx, Dy float64
	Size           float64
	Color          vec.Color
	Glyph          rune // 0 = plain dot
	Born, Dur      float64
}

// ClumpOpts are the spawn options of a clump.
type ClumpOpts struct {
	Size             float64
	HasSize          bool
	CanSettle        bool
	SettleBelowY     float64
	HasSettleBelowY  bool
	SourceID         int
	HasSource        bool
	DiscardOnLanding bool
	Alpha            float64
	HasAlpha         bool
}

// Particles: snow clumps, splashes, poofs, bursts and fireworks.
type Particles struct {
	Scene     *Scene
	Clumps    []Clump
	Bursts    []Burst
	Fireworks []Burst
}

// NewParticles creates the particle system of a scene.
func NewParticles(scene *Scene) *Particles {
	return &Particles{Scene: scene}
}

// Count returns the number of live clumps.
func (p *Particles) Count() int { return len(p.Clumps) }

// SpawnClump adds a snow clump (spawnClump, SnowScene.swift:445-469).
func (p *Particles) SpawnClump(x, y, vx, vy float64, opts *ClumpOpts) {
	s := p.Scene
	maxClumps := s.Settings.MaxClumps
	if maxClumps <= 0 {
		maxClumps = maxClumpsDefault
	}
	if len(p.Clumps) >= maxClumps {
		return
	}
	c := Clump{
		X: x, Y: y,
		Vx: vx, Vy: vy,
		Size:         s.Rnd(2.5, 5),
		Alpha:        0.95,
		Born:         s.T,
		IgnoreUntil:  s.T + ignoreTime,
		SettleBelowY: 1e9,
		SourceID:     -1,
	}
	if opts != nil {
		if opts.HasSize {
			c.Size = opts.Size
		}
		if opts.HasAlpha {
			c.Alpha = opts.Alpha
		}
		c.CanSettle = opts.CanSettle
		if opts.HasSettleBelowY {
			c.SettleBelowY = opts.SettleBelowY
		}
		if opts.HasSource {
			c.SourceID = opts.SourceID
			c.HasSource = true
		}
		c.DiscardOnLanding = opts.DiscardOnLanding
	}
	p.Clumps = append(p.Clumps, c)
}

// Splash throws n clumps at once that vanish where they land.
func (p *Particles) Splash(x, y float64, n int, vxMin, vxMax, vyMin, vyMax float64) {
	s := p.Scene
	for i := 0; i < n; i++ {
		p.SpawnClump(x, y, s.Rnd(vxMin, vxMax), s.Rnd(vyMin, vyMax),
			&ClumpOpts{DiscardOnLanding: true})
	}
}

// PoofOpts are the poof options.
type PoofOpts struct {
	VxFactor, VyMin, VyMax float64
	CanSettle              bool
	SettleBelowY           float64
	HasSettleBelowY        bool
	SourceID               int
	HasSource              bool
}

// Poof bursts a snowball apart: count clumps with a share of the impact's
// horizontal speed.
func (p *Particles) Poof(x, y, r, vx float64, opts *PoofOpts) {
	s := p.Scene
	vxFactor, vyMin, vyMax := 0.3, 40.0, 170.0
	canSettle := false
	var co ClumpOpts
	if opts != nil {
		if opts.VxFactor != 0 {
			vxFactor = opts.VxFactor
		}
		if opts.VyMin != 0 {
			vyMin = opts.VyMin
		}
		if opts.VyMax != 0 {
			vyMax = opts.VyMax
		}
		canSettle = opts.CanSettle
		co.HasSettleBelowY = opts.HasSettleBelowY
		co.SettleBelowY = opts.SettleBelowY
		co.HasSource = opts.HasSource
		co.SourceID = opts.SourceID
	}
	n := int(math.Min(40, math.Floor(r*1.6)))
	for i := 0; i < n; i++ {
		co.CanSettle = canSettle
		co.DiscardOnLanding = !canSettle
		p.SpawnClump(x+s.Rnd(-r*0.4, r*0.4), y+s.Rnd(-r*0.3, r*0.3),
			vx*vxFactor+s.Rnd(-90, 90),
			s.Rnd(vyMin, vyMax), &co)
	}
}

// SpawnBurst: hearts and stars (or white dots) flying out around a point,
// over 0.48 s (spawnBurstParticles, SnowScene+Buddies.swift:444-469).
func (p *Particles) SpawnBurst(x, y float64, hearts bool) {
	s := p.Scene
	count := 10
	if hearts {
		count = 8
	}
	for i := 0; i < count; i++ {
		angle := float64(i)/float64(count)*2*math.Pi + s.Rnd(-0.2, 0.2)
		dist := s.Rnd(24, 46)
		dx := math.Cos(angle) * dist
		dy := math.Abs(math.Sin(angle))*dist + 14
		var glyph rune
		color := whiteColor
		size := s.Rnd(2.2, 4.0)
		if hearts && i%2 == 0 {
			if i%4 == 0 {
				glyph = '★'
				color = starColor
			} else {
				glyph = '♥'
				color = heartColor
			}
			size = s.Rnd(11, 15)
		}
		p.Bursts = append(p.Bursts, Burst{
			X0: x, Y0: y, Dx: dx, Dy: dy, Size: size, Color: color, Glyph: glyph,
			Born: s.T, Dur: 0.48,
		})
	}
}

// SpawnFirework: the triple-tap firework — 18 sparks in 4 colours, 0.65 s
// (SnowScene+Buddies.swift:472-490).
func (p *Particles) SpawnFirework(x, y float64) {
	s := p.Scene
	for i := 0; i < 18; i++ {
		angle := float64(i)/18*2*math.Pi + s.Rnd(-0.15, 0.15)
		dist := s.Rnd(42, 76)
		p.Fireworks = append(p.Fireworks, Burst{
			X0: x, Y0: y,
			Dx:    math.Cos(angle) * dist,
			Dy:    math.Sin(angle) * dist,
			Size:  s.Rnd(2.2, 3.8),
			Color: fireworkColors[i%len(fireworkColors)],
			Born:  s.T, Dur: 0.65,
		})
	}
}

// Step: clumps fall with gravity and drag; the ones that reach a surface
// deposit or vanish. Bursts and fireworks only age.
func (p *Particles) Step(dt float64) {
	s := p.Scene
	wind := s.Settings.WindBias * clumpWind
	clumps := p.Clumps
	for i := len(clumps) - 1; i >= 0; i-- {
		c := &clumps[i]
		c.Vy -= ParticleGravity * dt
		c.Vx *= math.Max(0, 1-particleDrag*dt)
		prevY := c.Y
		c.X += (c.Vx + wind) * dt
		c.Y += c.Vy * dt
		if c.Y < -20 || c.X < -(s.Width+80) || c.X > s.Width+80 {
			clumps = append(clumps[:i], clumps[i+1:]...)
			continue
		}
		if c.Vy >= 0 || s.T < c.IgnoreUntil {
			continue
		}
		pile, _ := s.SnowSurface(c.X, prevY, c.Y)
		if pile == nil {
			continue
		}
		isOwn := c.HasSource && pile.OwnerID == c.SourceID
		belowLimit := pile.TopY < c.SettleBelowY-0.5
		if c.CanSettle && !isOwn && belowLimit && !c.DiscardOnLanding {
			col := pile.ColAt(c.X)
			if col >= 0 && pile.Occ[col] == 0 {
				pile.Add(col, 1.6)
			}
		}
		clumps = append(clumps[:i], clumps[i+1:]...)
	}
	p.Clumps = clumps

	bursts := p.Bursts
	for i := len(bursts) - 1; i >= 0; i-- {
		if s.T-bursts[i].Born >= bursts[i].Dur {
			bursts = append(bursts[:i], bursts[i+1:]...)
		}
	}
	p.Bursts = bursts
	fireworks := p.Fireworks
	for i := len(fireworks) - 1; i >= 0; i-- {
		if s.T-fireworks[i].Born >= fireworks[i].Dur {
			fireworks = append(fireworks[:i], fireworks[i+1:]...)
		}
	}
	p.Fireworks = fireworks
}

// DrawClumps renders the clumps: soft warm dots. The radial gradient is
// one cached sprite per size, tinted down by the clump's alpha at blit
// time — re-evaluating a gradient per clump per repaint was the most
// expensive rasterization of the whole scene.
func (p *Particles) DrawClumps(cr *vec.Ctx) {
	for i := range p.Clumps {
		c := &p.Clumps[i]
		r := c.Size * 1.1
		rq := math.Max(1, math.Round(r*2)/2) // half-unit sizes: the fractional part scales in the blit
		k := r / rq
		cr.Save()
		cr.Translate(c.X, c.Y)
		cr.Scale(k, k)
		blitAt(cr, clumpSprite(rq), -0, -0, c.Alpha)
		cr.Restore()
	}
}

const (
	skClump = 600 + iota
	skBurstDot
	skGlow
)

// clumpSprite: the soft warm dot of radius rq at alpha 1; DrawClumps
// scales the alpha per clump.
func clumpSprite(rq float64) *sprite {
	key := spriteKey{skClump, int32(rq * 2), 0, 0}
	return sprites.get(key, -rq, -rq, rq, rq, 1, func(cr *vec.Ctx) {
		g := vec.GradRadial(0, 0, 0, 0, 0, rq, []vec.Stop{
			{Off: 0, Color: vec.Color{R: clumpColor.R, G: clumpColor.G, B: clumpColor.B, A: 1}},
			{Off: 1, Color: vec.Color{R: clumpColor.R, G: clumpColor.G, B: clumpColor.B, A: 0}},
		})
		cr.SetSource(g)
		paint.Circle(cr, 0, 0, rq)
		cr.Fill()
	})
}

// burstDotSprite: the plain dot of one burst color at the reference size;
// the blit scales it to the spark's size and fades it.
func burstDotSprite(col vec.Color) *sprite {
	key := spriteKey{skBurstDot, spriteColorKey(col), 0, 0}
	const r = 8.0
	return sprites.get(key, -r, -r, r, r, 1, func(cr *vec.Ctx) {
		paint.Circle(cr, 0, 0, r)
		paint.Fill(cr, col, 1)
	})
}

// glowSprite: the radial glow of one color at radius 8, scaled and faded
// at blit time.
func glowSprite(col vec.Color) *sprite {
	key := spriteKey{skGlow, spriteColorKey(col), 0, 0}
	const r = 8.0
	return sprites.get(key, -r, -r, r, r, 1, func(cr *vec.Ctx) {
		paint.Glow(cr, 0, 0, r, col, 1)
	})
}

// DrawBursts renders bursts and fireworks: ease-out motion, fading out.
func (p *Particles) DrawBursts(cr *vec.Ctx) {
	t := p.Scene.T
	for i := range p.Bursts {
		b := &p.Bursts[i]
		k := math.Min(1, (t-b.Born)/b.Dur)
		ease := 1 - (1-k)*(1-k)
		alpha := 1 - k
		x := b.X0 + b.Dx*ease
		y := b.Y0 + b.Dy*ease
		if b.Glyph != 0 {
			paint.Text(cr, string(b.Glyph), x, y, b.Size, b.Color, alpha)
		} else {
			cr.Save()
			cr.Translate(x, y)
			cr.Scale(b.Size/8, b.Size/8)
			blit(cr, burstDotSprite(b.Color), alpha)
			cr.Restore()
		}
	}
	for i := range p.Fireworks {
		f := &p.Fireworks[i]
		k := math.Min(1, (t-f.Born)/f.Dur)
		ease := 1 - (1-k)*(1-k)
		alpha := 1 - k
		x := f.X0 + f.Dx*ease
		y := f.Y0 + f.Dy*ease
		cr.Save()
		cr.Translate(x, y)
		cr.Scale(f.Size*2/8, f.Size*2/8)
		blit(cr, glowSprite(f.Color), alpha)
		cr.Restore()
	}
}

// Clear empties everything.
func (p *Particles) Clear() {
	p.Clumps = p.Clumps[:0]
	p.Bursts = p.Bursts[:0]
	p.Fireworks = p.Fireworks[:0]
}
