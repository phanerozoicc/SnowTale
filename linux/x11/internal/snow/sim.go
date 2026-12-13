// Package snow simulates falling snow and turns the flakes into pixels.
//
// The look follows the macOS app: three depth layers (far / middle / near)
// that differ in size, speed, transparency and sway, a slowly varying gust
// made of three sines, a per-flake sideways sway, and a vertical fade that
// makes flakes smaller and fainter towards the bottom of the screen.
package snow

import (
	"math"
	"math/rand"
)

// Layer is one depth layer of snow.
type Layer struct {
	// Size is the flake size range in the app's own units; the drawn size
	// is Size × 2.2 × 1.25 (round flake) or × 1.95 (crystal).
	Size0, Size1 float32
	// Speed is the fall speed range in px/s before the intensity factor.
	Speed0, Speed1 float32
	// Alpha is the opacity range.
	Alpha0, Alpha1 float32
	// Sway is the amplitude of the sideways sway in px/s.
	Sway0, Sway1 float32
	// Wind is how strongly the wind pushes flakes of this layer.
	Wind float32
	// Crystal is the probability that a flake of this layer is a crystal.
	Crystal float32
}

// Layers lists the depth layers from far to near.
var Layers = [...]Layer{
	{Size0: 2.0, Size1: 3.3, Speed0: 24, Speed1: 40, Alpha0: 0.36, Alpha1: 0.56, Sway0: 5, Sway1: 10, Wind: 0.5, Crystal: 0},
	{Size0: 3.4, Size1: 5.2, Speed0: 44, Speed1: 70, Alpha0: 0.65, Alpha1: 0.85, Sway0: 9, Sway1: 16, Wind: 0.85, Crystal: 0.35},
	{Size0: 5.2, Size1: 8.2, Speed0: 75, Speed1: 115, Alpha0: 0.88, Alpha1: 1.0, Sway0: 14, Sway1: 24, Wind: 1.15, Crystal: 0.75},
}

// Size factors that turn a layer size into a drawn size, in pixels.
const (
	BaseScale  = 2.2
	SoftScale  = 1.25
	CrystScale = 1.95

	// Edge is how far beyond the screen flakes may drift (× scale) before
	// they wrap around to the other side.
	Edge = 40.0
)

// Flake is one falling snowflake.
type Flake struct {
	// X, Y is the flake centre in display pixels; Y grows downwards.
	X, Y float32
	// Size is the drawn diameter right now (already includes the fade).
	Size float32
	// Alpha is the opacity right now (0..1, already includes the fade).
	Alpha float32
	// Layer indexes Layers; smaller is farther away.
	Layer int
	// Crystal selects the six-armed sprite instead of the soft disc.
	Crystal bool
	// Rot is the crystal's fixed orientation in radians.
	Rot float32

	// Immutable per-flake properties.
	size      float32 // layer size
	baseAlpha float32
	baseSpeed float32
	swayAmp   float32
	swayFreq  float32
	phase     float32
	wind      float32
	// fade-in for flakes that are spawned in mid-air (0..1).
	fadeIn float32
}

// Params are the simulation settings for one display.
type Params struct {
	Width, Height int
	// Intensity is the target flake count for a 1920×1080 display (40..950).
	Intensity int
	// FlakeSize scales every flake (1 = as designed).
	FlakeSize float64
	// Wind biases the wind: -1 left … +1 right.
	Wind float64
	// Scale is the UI scale factor derived from the monitor's DPI.
	Scale float64
}

// Target returns how many flakes fall on a display of this size: the
// intensity is defined for a 1920×1080 display at scale 1 and scales with
// the area.
func (p Params) Target() int {
	area := float64(p.Width) * float64(p.Height)
	n := float64(p.Intensity) * area / (1920 * 1080) / (p.Scale * p.Scale)
	if p.Width <= 0 || p.Height <= 0 {
		return 0
	}
	return int(n + 0.5)
}

// IntensityFraction is 0 for the lightest and 1 for the heaviest snow.
func (p Params) IntensityFraction() float64 {
	f := float64(p.Intensity-40) / 910
	return math.Max(0, math.Min(1, f))
}

// FallSpeed is the multiplier applied to every flake's fall speed; heavier
// snow falls faster (1.15× … 3.10×).
func (p Params) FallSpeed() float32 {
	return float32(1.15 + p.IntensityFraction()*1.95)
}

// Sim is the snow of one display.
type Sim struct {
	p      Params
	flakes []Flake
	rnd    *rand.Rand
	t      float64
	// crystal overrides Layers' crystal probability: -1 = as designed,
	// 0 = never, 1 = always.
	crystal float32
}

// New creates a simulation and fills the display with snow at once.
func New(p Params, style string, seed int64) *Sim {
	s := &Sim{p: p, rnd: rand.New(rand.NewSource(seed)), crystal: -1}
	switch style {
	case "soft":
		s.crystal = 0
	case "crystal":
		s.crystal = 1
	}
	for i := 0; i < p.Target(); i++ {
		f := s.spawn(true)
		s.flakes = append(s.flakes, f)
	}
	s.derive()
	return s
}

// Params returns the current settings.
func (s *Sim) Params() Params { return s.p }

// Flakes returns the current flakes, far layer not necessarily first.
// The slice is valid until the next call to Step or SetParams.
func (s *Sim) Flakes() []Flake { return s.flakes }

// Count returns the number of flakes.
func (s *Sim) Count() int { return len(s.flakes) }

// crystalFor returns the crystal probability of a layer under the style.
func (s *Sim) crystalFor(layer int) float32 {
	if s.crystal >= 0 {
		return s.crystal
	}
	return Layers[layer].Crystal
}

// spawn creates one flake. With scatter set the flake starts at a random
// height and fades in; otherwise it starts just above the top edge.
func (s *Sim) spawn(scatter bool) Flake {
	p := s.p
	scale := float32(p.Scale)
	r := s.rnd.Float32()
	li := 2
	switch {
	case r < 0.28:
		li = 0
	case r < 0.62:
		li = 1
	}
	L := &Layers[li]
	f := Flake{
		Layer:     li,
		size:      L.Size0 + s.rnd.Float32()*(L.Size1-L.Size0),
		baseAlpha: L.Alpha0 + s.rnd.Float32()*(L.Alpha1-L.Alpha0),
		baseSpeed: L.Speed0 + s.rnd.Float32()*(L.Speed1-L.Speed0),
		swayAmp:   L.Sway0 + s.rnd.Float32()*(L.Sway1-L.Sway0),
		swayFreq:  0.6 + s.rnd.Float32()*1.0,
		phase:     s.rnd.Float32() * 6.28,
		wind:      L.Wind,
		Rot:       s.rnd.Float32() * 1.05,
	}
	f.size *= float32(p.FlakeSize) * scale
	if s.rnd.Float32() < s.crystalFor(li) {
		f.Crystal = true
	}
	f.X = (s.rnd.Float32()*(float32(p.Width)+2*Edge*scale) - Edge*scale)
	if scatter {
		f.Y = s.rnd.Float32() * float32(p.Height)
		f.fadeIn = 0
	} else {
		f.Y = -(2 + s.rnd.Float32()*28) * scale
		f.fadeIn = 1
	}
	return f
}

// visualSize converts a layer size into the drawn diameter.
func visualSize(size float32, crystal bool) float32 {
	k := float32(SoftScale)
	if crystal {
		k = CrystScale
	}
	return size * BaseScale * k
}

// derive recomputes Size and Alpha from position and time.
func (s *Sim) derive() {
	h := float32(s.p.Height)
	for i := range s.flakes {
		s.update(&s.flakes[i], h)
	}
}

// update applies the vertical fade and the crystal twinkle to one flake.
func (s *Sim) update(f *Flake, h float32) {
	fromBottom := h - f.Y
	hNorm := fromBottom / h
	if hNorm < 0 {
		hNorm = 0
	} else if hNorm > 1 {
		hNorm = 1
	}
	fadeT := hNorm / 0.75
	if fadeT > 1 {
		fadeT = 1
	}
	factor := 0.45 + 0.55*fadeT
	f.Size = visualSize(f.size, f.Crystal) * factor
	a := f.baseAlpha * factor
	if f.Crystal {
		a *= 0.62 + 0.38*float32(math.Sin(s.t*4.2+float64(f.phase)*3.0))
	}
	if f.fadeIn < 1 {
		a *= f.fadeIn
	}
	f.Alpha = a
}

// Step advances the simulation by dt seconds.
func (s *Sim) Step(dt float64) {
	if dt <= 0 {
		return
	}
	if dt > 0.25 {
		dt = 0.25 // after a pause or a stall: do not jump
	}
	s.t += dt
	p := s.p
	fall := p.FallSpeed()
	gustScale := 0.75 + p.IntensityFraction()*1.10
	t := s.t
	gust := (14*math.Sin(t*0.11) + 9*math.Sin(t*0.37+1.3) + 6*math.Sin(t*0.9+0.4)) * gustScale
	wind := float32(p.Wind*150 + gust)

	w := float32(p.Width)
	h := float32(p.Height)
	edge := float32(Edge * p.Scale)
	target := p.Target()

	live := s.flakes[:0]
	for i := range s.flakes {
		f := &s.flakes[i]
		if f.fadeIn < 1 {
			f.fadeIn += float32(dt) / 1.5
			if f.fadeIn > 1 {
				f.fadeIn = 1
			}
		}
		sway := float32(math.Sin(t*float64(f.swayFreq)+float64(f.phase))) * f.swayAmp
		f.X += (wind*f.wind + sway*float32(p.Scale)) * float32(dt)
		f.Y += f.baseSpeed * fall * float32(dt) * float32(p.Scale)
		if f.X < -edge {
			f.X += w + 2*edge
		} else if f.X > w+edge {
			f.X -= w + 2*edge
		}
		if f.Y-f.Size > h {
			// Left at the bottom: start over at the top, unless there are
			// more flakes than wanted (the intensity was lowered).
			if len(live)+countFrom(s.flakes, i) > target {
				continue
			}
			*f = s.spawn(false)
		}
		s.update(f, h)
		live = append(live, *f)
	}
	// Too few flakes (the intensity was raised): add new ones in mid-air.
	for len(live) < target {
		f := s.spawn(true)
		s.update(&f, h)
		live = append(live, f)
	}
	s.flakes = live
}

// countFrom returns how many flakes from index i on are still to be visited.
func countFrom(all []Flake, i int) int { return len(all) - i }

// SetParams changes the settings, keeping the flakes that already fall.
func (s *Sim) SetParams(p Params) {
	old := s.p
	s.p = p
	sizeK := 1.0
	if old.FlakeSize > 0 && old.Scale > 0 {
		sizeK = p.FlakeSize / old.FlakeSize
		sizeK *= p.Scale / old.Scale
	}
	w, h := float32(p.Width), float32(p.Height)
	edge := float32(Edge * p.Scale)
	for i := range s.flakes {
		f := &s.flakes[i]
		f.size *= float32(sizeK)
		// Keep the flake where it is on screen when the display was resized.
		if old.Width > 0 && old.Height > 0 && (old.Width != p.Width || old.Height != p.Height) {
			f.X = f.X / float32(old.Width) * w
			f.Y = f.Y / float32(old.Height) * h
		}
		if f.X < -edge {
			f.X = -edge
		} else if f.X > w+edge {
			f.X = w + edge
		}
	}
	s.derive()
}
