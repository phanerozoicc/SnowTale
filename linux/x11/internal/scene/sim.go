package scene

import "math"

// Flake simulation — port of the extension's simulation.js (itself a port
// of the macOS app's SnowPhysics.swift). Coordinates: logical pixels,
// origin top-left, y grows downward. Falling = y increases.
//
// Structure-of-arrays: count flakes live in x[0:count] etc.

// Layer tables: far = small / slow / faint, near = large / fast / bright.
var (
	layerSize  = [3][2]float64{{2.0, 3.3}, {3.4, 5.2}, {5.2, 8.2}}
	layerSpeed = [3][2]float64{{24, 40}, {44, 70}, {75, 115}}
	layerAlpha = [3][2]float64{{0.36, 0.56}, {0.65, 0.85}, {0.88, 1.00}}
	layerSway  = [3][2]float64{{5, 10}, {9, 16}, {14, 24}}
	layerWind  = [3]float64{0.50, 0.85, 1.15}
	layerShare = [3]float64{0.28, 0.34, 0.38}
	// Probability that a flake is a sparkling crystal instead of a soft dot.
	crystalChance = [3]float64{0.00, 0.35, 0.75}
)

const (
	CrystalShapes = 6
	visualBase    = 2.2 // visual diameter = layer size * visualBase * factor
	softFactor    = 1.25
	crystalFactor = 1.95
	FlakeMinCount = 40  // flake count at intensity 0
	FlakeMaxCount = 950 // ... and at intensity 100
	spawnPerFrame = 14  // new flakes appear at most this fast
	simMargin     = 40  // flakes may spawn / wrap this far outside the monitor
	topFade       = 0.75
	minFade       = 0.45
	simMaxDT      = 0.1
)

// mulberry32: small, fast, seedable PRNG (deterministic tests).
type mulberry32 struct{ a uint32 }

func newRand(seed uint32) *mulberry32 {
	return &mulberry32{a: seed}
}

func (m *mulberry32) next() float64 {
	m.a += 0x6D2B79F5
	t := m.a
	t = (t ^ (t >> 15)) * (t | 1)
	t ^= t + (t^(t>>7))*(t|61)
	return float64((t ^ (t >> 14))) / 4294967296
}

func clampf64(v, lo, hi float64) float64 {
	if v < lo {
		return lo
	}
	if v > hi {
		return hi
	}
	return v
}

func intensityFraction(intensity float64) float64 {
	return clampf64(intensity, 0, 100) / 100
}

// FlakeTarget: number of flakes for an intensity of 0..100 (at a 1920x1080
// monitor).
func FlakeTarget(intensity float64) int {
	t := intensityFraction(intensity)
	return int(math.Round(FlakeMinCount + (FlakeMaxCount-FlakeMinCount)*math.Pow(t, 1.2)))
}

// IntensityForCount inverts FlakeTarget: the intensity 0..100 whose target
// is closest to n flakes.
func IntensityForCount(n int) float64 {
	t := math.Pow(clampf64((float64(n)-FlakeMinCount)/(FlakeMaxCount-FlakeMinCount), 0, 1), 1/1.2)
	return t * 100
}

func fallSpeedFactor(intensity float64) float64 {
	return 1.15 + 1.95*intensityFraction(intensity)
}

func gustFactor(intensity float64) float64 {
	return 0.75 + 1.10*intensityFraction(intensity)
}

// ScaleForArea scales the flake count with the monitor area (logical
// pixels), in bounded steps.
func ScaleForArea(width, height float64) float64 {
	factor := (math.Max(1, width) * math.Max(1, height)) / (1920 * 1080)
	return clampf64(factor, 0.5, 2.0)
}

// Sim is the falling-flake simulation of one monitor.
type Sim struct {
	rand       *mulberry32
	Width      int
	Height     int
	Count      int     // number of live flakes (indexes < Count)
	Target     int     // wanted number of flakes
	Time       float64 // simulated seconds
	WindNow    float64 // base wind of the last step (px/s), diagnostics / tests
	FlakeScale float64
	Wind       float64 // user wind bias -1..1
	Sway       float64 // user sway multiplier
	// CrystalChance, when HasCrystalChance is set, replaces the per-layer
	// crystal probability (the X11 app's soft/crystal flake styles).
	CrystalChance    [3]float64
	HasCrystalChance bool
	fallSpeed        float64
	gustScale        float64
	filled           bool
	prefill          bool

	X, Y     []float32
	V0       []float32
	Alpha0   []float32
	SwayAmp  []float32
	SwayFreq []float32
	Phase    []float32
	WindF    []float32
	Vis0     []float32
	// Per-frame output for the renderer:
	Fade  []float32 // vertical fade factor
	D     []float32 // current visual diameter (px, includes flakeScale)
	A     []float32 // current alpha 0..1 (includes twinkle)
	Tilt  []int8    // -1 = soft dot, 0.. = crystal variant
	Layer []uint8
	Dying []uint8 // 1 = falls out and is not replaced
}

// NewSim creates a flake simulation with the given random seed.
func NewSim(seed uint32) *Sim {
	s := &Sim{
		rand:       newRand(seed),
		FlakeScale: 1,
		Sway:       1,
		fallSpeed:  fallSpeedFactor(40),
		gustScale:  gustFactor(40),
	}
	return s
}

func (s *Sim) grow(n int) {
	cap0 := len(s.X)
	if cap0 == 0 {
		cap0 = 64
	}
	c := cap0
	for c < n {
		c *= 2
	}
	if c == len(s.X) {
		return
	}
	extend := func(arr []float32) []float32 {
		narr := make([]float32, c)
		copy(narr, arr)
		return narr
	}
	s.X = extend(s.X)
	s.Y = extend(s.Y)
	s.V0 = extend(s.V0)
	s.Alpha0 = extend(s.Alpha0)
	s.SwayAmp = extend(s.SwayAmp)
	s.SwayFreq = extend(s.SwayFreq)
	s.Phase = extend(s.Phase)
	s.WindF = extend(s.WindF)
	s.Vis0 = extend(s.Vis0)
	s.Fade = extend(s.Fade)
	s.D = extend(s.D)
	s.A = extend(s.A)
	tilt := make([]int8, c)
	copy(tilt, s.Tilt)
	s.Tilt = tilt
	layer := make([]uint8, c)
	copy(layer, s.Layer)
	s.Layer = layer
	dying := make([]uint8, c)
	copy(dying, s.Dying)
	s.Dying = dying
}

// newFlake gives the flake at index i new random properties.
func (s *Sim) newFlake(i int, fromTop bool) {
	r := s.rand.next
	pick := r()
	li := 0
	if pick >= layerShare[0]+layerShare[1] {
		li = 2
	} else if pick >= layerShare[0] {
		li = 1
	}
	size := layerSize[li][0] + r()*(layerSize[li][1]-layerSize[li][0])
	chances := crystalChance
	if s.HasCrystalChance {
		chances = s.CrystalChance
	}
	crystal := r() < chances[li]

	s.X[i] = float32(-simMargin + r()*(float64(s.Width)+2*simMargin))
	if fromTop {
		s.Y[i] = float32(-(2 + r()*28))
	} else {
		s.Y[i] = float32(r() * float64(s.Height))
	}
	s.V0[i] = float32(layerSpeed[li][0] + r()*(layerSpeed[li][1]-layerSpeed[li][0]))
	s.Alpha0[i] = float32(layerAlpha[li][0] + r()*(layerAlpha[li][1]-layerAlpha[li][0]))
	s.SwayAmp[i] = float32(layerSway[li][0] + r()*(layerSway[li][1]-layerSway[li][0]))
	s.SwayFreq[i] = float32(0.6 + r())
	s.Phase[i] = float32(r() * math.Pi * 2)
	s.WindF[i] = float32(layerWind[li])
	s.Vis0[i] = float32(size * visualBase * map[bool]float64{true: crystalFactor, false: softFactor}[crystal])
	if crystal {
		s.Tilt[i] = int8(int(r() * CrystalShapes))
	} else {
		s.Tilt[i] = -1
	}
	s.Layer[i] = uint8(li)
	s.Dying[i] = 0
	s.Fade[i] = 1
	s.D[i] = float32(float64(s.Vis0[i]) * s.FlakeScale)
	s.A[i] = s.Alpha0[i]
}

func (s *Sim) appendFlake(fromTop bool) {
	s.grow(s.Count + 1)
	s.newFlake(s.Count, fromTop)
	s.Count++
}

// removeAt removes the flake at i by moving the last flake into its slot.
func (s *Sim) removeAt(i int) {
	last := s.Count - 1
	s.Count = last
	if i == last {
		return
	}
	s.X[i] = s.X[last]
	s.Y[i] = s.Y[last]
	s.V0[i] = s.V0[last]
	s.Alpha0[i] = s.Alpha0[last]
	s.SwayAmp[i] = s.SwayAmp[last]
	s.SwayFreq[i] = s.SwayFreq[last]
	s.Phase[i] = s.Phase[last]
	s.WindF[i] = s.WindF[last]
	s.Vis0[i] = s.Vis0[last]
	s.Fade[i] = s.Fade[last]
	s.D[i] = s.D[last]
	s.A[i] = s.A[last]
	s.Tilt[i] = s.Tilt[last]
	s.Layer[i] = s.Layer[last]
	s.Dying[i] = s.Dying[last]
}

// Resize sets the monitor size in logical pixels.
func (s *Sim) Resize(width, height int) {
	if width < 1 {
		width = 1
	}
	if height < 1 {
		height = 1
	}
	if width == s.Width && height == s.Height {
		return
	}
	s.Width = width
	s.Height = height
	r := s.rand.next
	for i := 0; i < s.Count; i++ {
		s.X[i] = float32(-simMargin + r()*(float64(width)+2*simMargin))
		s.Y[i] = float32(r() * float64(height))
	}
	s.Refresh()
}

// SimConfig: optional simulation parameters (zero value = unchanged).
type SimConfig struct {
	Intensity    float64
	HasIntensity bool
	FlakeScale   float64
	HasScale     bool
	Wind         float64
	HasWind      bool
	Sway         float64
	HasSway      bool
	Prefill      bool
	HasPrefill   bool
	Count        int
	HasCount     bool
	// CrystalChance replaces the per-layer crystal probability; the flakes
	// keep whatever kind they already are, only new ones follow it.
	CrystalChance    [3]float64
	HasCrystalChance bool
}

// Configure changes the simulation parameters.
func (s *Sim) Configure(c SimConfig) {
	if c.HasIntensity {
		s.fallSpeed = fallSpeedFactor(c.Intensity)
		s.gustScale = gustFactor(c.Intensity)
	}
	if c.HasScale {
		s.FlakeScale = math.Max(0.05, c.FlakeScale)
	}
	if c.HasWind {
		s.Wind = clampf64(c.Wind, -1, 1)
	}
	if c.HasSway {
		s.Sway = clampf64(c.Sway, 0, 4)
	}
	if c.HasPrefill {
		s.prefill = c.Prefill
	}
	if c.HasCount {
		s.SetTarget(c.Count)
	}
	if c.HasCrystalChance {
		s.CrystalChance = c.CrystalChance
		s.HasCrystalChance = true
	}
	s.Refresh()
}

// Refresh recomputes size and alpha of every flake.
func (s *Sim) Refresh() {
	s.updateDerived(0, s.Count)
}

// updateDerived computes size, alpha and fade factor of flakes in [from,to).
func (s *Sim) updateDerived(from, to int) {
	t := s.Time
	h := float64(s.Height)
	for i := from; i < to; i++ {
		hNorm := clampf64(1-float64(s.Y[i])/h, 0, 1)
		factor := minFade + (1-minFade)*math.Min(1, hNorm/topFade)
		a := float64(s.Alpha0[i]) * factor
		if s.Tilt[i] >= 0 {
			a *= 0.62 + 0.38*math.Sin(t*4.2+float64(s.Phase[i])*3.0) // twinkle
		}
		s.Fade[i] = float32(factor)
		s.D[i] = float32(float64(s.Vis0[i]) * s.FlakeScale * factor)
		s.A[i] = float32(a)
	}
}

// SetTarget sets the wanted number of flakes. New flakes enter from the
// top, surplus flakes fall out.
func (s *Sim) SetTarget(n int) {
	if n < 0 {
		n = 0
	}
	if n == s.Target {
		return
	}
	if n > s.Target {
		end := int(math.Min(float64(n), float64(s.Count)))
		for i := s.Target; i < end; i++ {
			s.Dying[i] = 0
		}
	} else {
		for j := n; j < s.Count; j++ {
			s.Dying[j] = 1
		}
	}
	s.Target = n

	if s.prefill && !s.filled && s.Count == 0 && n > 0 && s.Height > 0 {
		s.filled = true
		for k := 0; k < n; k++ {
			s.appendFlake(false)
		}
	}
}

// Burst: n flakes appear above the top edge and fall out faster than usual;
// they are not replaced when they are gone (SnowScene+Festive.swift:1562).
func (s *Sim) Burst(n int) {
	r := s.rand.next
	for k := 0; k < n; k++ {
		s.grow(s.Count + 1)
		i := s.Count
		s.newFlake(i, false)
		s.Y[i] = float32(-(4 + r()*236))
		s.V0[i] *= float32(1.15 + r()*0.40)
		s.Dying[i] = 1
		s.Count++
	}
	s.updateDerived(s.Count-n, s.Count)
}

// Step advances the simulation by dt seconds. landTest(x, y, prevY, i),
// when non-nil, is asked for every flake that moved down; when it returns
// true the flake has landed on something and is recycled at once.
func (s *Sim) Step(dt float64, landTest func(x, y, prevY float64, i int) bool) {
	if dt <= 0 {
		return
	}
	if dt > simMaxDT {
		dt = simMaxDT
	}
	s.Time += dt
	t := s.Time
	w := float64(s.Width)
	h := float64(s.Height)
	fall := s.fallSpeed

	// A few sines at different frequencies add up to gusty wind.
	gust := (14*math.Sin(t*0.11) + 9*math.Sin(t*0.37+1.3) + 6*math.Sin(t*0.9+0.4)) * s.gustScale
	wind := s.Wind*150 + gust
	s.WindNow = wind

	i := 0
	for i < s.Count {
		y := float64(s.Y[i]) + float64(s.V0[i])*fall*dt
		x := float64(s.X[i]) +
			(wind*float64(s.WindF[i])+math.Sin(t*float64(s.SwayFreq[i])+float64(s.Phase[i]))*float64(s.SwayAmp[i])*s.Sway)*dt
		if x < -simMargin {
			x += w + 2*simMargin
		} else if x > w+simMargin {
			x -= w + 2*simMargin
		}

		landed := false
		if y > h+simMargin/2 {
			landed = true
		} else if landTest != nil && y > float64(s.Y[i]) && landTest(x, y, float64(s.Y[i]), i) {
			landed = true
		}
		if landed {
			if s.Dying[i] != 0 {
				s.removeAt(i)
				continue
			}
			s.newFlake(i, true)
			i++
			continue
		}

		s.X[i] = float32(x)
		s.Y[i] = float32(y)
		s.updateDerived(i, i+1)
		i++
	}

	spawn := int(math.Min(float64(s.Target-s.Count), spawnPerFrame))
	for k := 0; k < spawn; k++ {
		s.appendFlake(true)
	}
	if spawn > 0 {
		s.updateDerived(s.Count-spawn, s.Count)
	}
}
