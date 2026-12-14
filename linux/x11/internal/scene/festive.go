package scene

import (
	"fmt"
	"math"

	"github.com/zeyu-snowtale/SnowTale/linux/x11/internal/vec"
)

// The festive side of a scene — port of festive.js (SnowScene+Festive.swift
// plus the scheduler of MultiDisplay.swift:544-648). There is no Dock on
// Linux: what the macOS app hung on its Dock lives on the bottom edge of
// the monitor, which is the ground pile.

func easeOut(p float64) float64 { return math.Sin(math.Min(1, p) * math.Pi / 2) }
func easeIn(p float64) float64  { return 1 - math.Cos(math.Min(1, p)*math.Pi/2) }
func easeInOut(p float64) float64 {
	return 0.5 - 0.5*math.Cos(p*math.Pi)
}

// tri: linear triangle wave of period T: -1 at u=0, 0 at T/4, +1 at T/2.
func tri(u, T float64) float64 {
	k := math.Mod(math.Mod(u, T)+T, T) / T
	if k < 0.5 {
		return 4*k - 1
	}
	return 3 - 4*k
}

// triUp: positive-only linear triangle wave of period T.
func triUp(u, T float64) float64 {
	k := math.Mod(math.Mod(u, T)+T, T) / T
	if k < 0.5 {
		return 2 * k
	}
	return 2 - 2*k
}

func mixc(c, other vec.Color, f float64) vec.Color {
	return vec.Color{
		R: c.R + (other.R-c.R)*f,
		G: c.G + (other.G-c.G)*f,
		B: c.B + (other.B-c.B)*f,
		A: c.A + (other.A-c.A)*f,
	}
}

// ----- garlands (SnowScene+Festive.swift:7-329) -----

// GarlandPalettes: the four bulb colour presets (7-26).
var GarlandPalettes = [4][]vec.Color{
	{{R: 1, G: 0.24, B: 0.22, A: 1}, {R: 1, G: 0.78, B: 0.28, A: 1}, {R: 0.24, G: 0.84, B: 0.40, A: 1}, {R: 1, G: 0.90, B: 0.68, A: 1}}, // 0 经典
	{{R: 1, G: 0.86, B: 0.56, A: 1}, {R: 1, G: 0.72, B: 0.30, A: 1}, {R: 1, G: 0.93, B: 0.78, A: 1}},                                    // 1 暖光
	{{R: 0.62, G: 0.88, B: 1, A: 1}, {R: 0.34, G: 0.70, B: 1, A: 1}, {R: 0.94, G: 0.98, B: 1, A: 1}},                                    // 2 冰晶
	{{R: 1, G: 0.30, B: 0.52, A: 1}, {R: 0.32, G: 0.92, B: 0.72, A: 1}, {R: 1, G: 0.70, B: 0.85, A: 1}, {R: 0.98, G: 0.96, B: 1, A: 1}}, // 3 糖果
}

const bulbsPerSwag = 4

// GarlandWire: wire geometry (155-160): inset from each end, swags of
// stepW each sagging sag.
type GarlandWire struct {
	Inset float64
	Swags int
	StepW float64
	Sag   float64
}

func garlandWire(w, sag, swagTargetW float64) GarlandWire {
	inset := 14.0
	span := math.Max(40, w-inset*2)
	swags := int(math.Max(2, math.Round(span/swagTargetW)))
	return GarlandWire{Inset: inset, Swags: swags, StepW: span / float64(swags), Sag: sag}
}

// wirePoint: a point on one swag's parabola, u in [0, 1].
func wirePoint(wire *GarlandWire, swag int, u float64) (x, y float64) {
	return wire.Inset + (float64(swag)+u)*wire.StepW, -1 - 4*u*(1-u)*wire.Sag
}

// GarlandBulb: one bulb with its local position, palette index and twinkle
// phase.
type GarlandBulb struct {
	X, Y       float64
	Color      vec.Color
	ColorIdx   int
	Phase      float64
	TouchBoost float64
	LastTouchT float64
	SwingT0    float64
	SwingDir   float64
	Rot        float64
	GlowA      float64
	ScaleK     float64
	CoreA      float64
	Hidden     bool
}

// Garland: one garland string (makeWindowGarland, 163-244). Positions are
// local to the garland's attach point, y negative downwards.
type Garland struct {
	Width    float64
	Wire     GarlandWire
	Bulbs    []*GarlandBulb
	Segments [][][2]float64
	Hidden   bool
	X, Y     float64 // attach point in scene coordinates
	CoverKey string
	width    float64
}

// buildGarland creates one garland string.
func buildGarland(w, sag, swagTargetW float64, preset int) *Garland {
	wire := garlandWire(w, sag, swagTargetW)
	pi := int(clampf(float64(preset), 0, float64(len(GarlandPalettes)-1)))
	palette := GarlandPalettes[pi]
	g := &Garland{Width: w, Wire: wire, width: w}
	if w >= 110 {
		idx := 0
		for i := 0; i < wire.Swags; i++ {
			x0 := wire.Inset + float64(i)*wire.StepW
			for k := 0; k < bulbsPerSwag; k++ {
				u := (float64(k) + 0.5) / bulbsPerSwag
				by := -1 - 4*u*(1-u)*wire.Sag
				g.Bulbs = append(g.Bulbs, &GarlandBulb{
					X: x0 + u*wire.StepW, Y: by,
					Color: palette[idx%len(palette)], ColorIdx: idx % len(palette),
					Phase:      float64(idx) * 0.85,
					LastTouchT: -10, SwingT0: -10, SwingDir: 1,
					GlowA: 0.7, ScaleK: 1, CoreA: 0.8,
				})
				idx++
			}
		}
	}
	return g
}

// bulbIntersects: the rect a bulb occupies around its pivot (bulbSpace, 261-263).
func bulbIntersects(bx, by float64, covers []OcclusionRect) bool {
	for _, r := range covers {
		if bx-5.5 < r.MaxX && bx+5.5 > r.MinX && by-11 < r.MaxY && by+1 > r.MinY {
			return true
		}
	}
	return false
}

// clipGarland clips one garland against the covering windows, already in
// garland-local coordinates (clip, 267-284).
func clipGarland(g *Garland, covers []OcclusionRect) {
	for _, b := range g.Bulbs {
		b.Hidden = bulbIntersects(b.X, b.Y, covers)
	}
	var segments [][][2]float64
	var current [][2]float64
	drawing := false
	drawn := 0
	for i := 0; i < g.Wire.Swags; i++ {
		for k := 0; k <= 12; k++ {
			px, py := wirePoint(&g.Wire, i, float64(k)/12)
			inside := false
			for _, r := range covers {
				if px > r.MinX-1 && px < r.MaxX+1 && py > r.MinY-1 && py < r.MaxY+1 {
					inside = true
					break
				}
			}
			if !inside {
				drawn++
				if !drawing {
					current = nil
					drawing = true
				}
				current = append(current, [2]float64{px, py})
				if len(current) >= 2 || k == 12 {
					// keep appending; flush at inside/edge below
				}
			} else {
				if drawing && len(current) > 0 {
					segments = append(segments, current)
				}
				drawing = false
				current = nil
			}
		}
		if drawing && len(current) > 0 {
			segments = append(segments, current)
			drawing = false
			current = nil
		}
	}
	// NOTE: segments are continuous sample runs; a single-point run still draws nothing visible.
	g.Segments = segments
	anyBulb := false
	for _, b := range g.Bulbs {
		if !b.Hidden {
			anyBulb = true
			break
		}
	}
	g.Hidden = drawn == 0 && !anyBulb
}

// ----- the scene system -----

// Tree slots in tree-local units (642-658), shared with festiveart.
var TreeSlots = [9][2]float64{
	{-14, 20}, {13, 23}, {0, 28}, {-11, 36}, {11, 40}, {-6, 48}, {7, 52}, {-3, 58}, {4, 63},
}

// GiftSizes: w x h per style (1949-1954).
var GiftSizes = [4][2]float64{{18, 16}, {21, 15}, {16, 19}, {20, 18}}

// Tree is one christmas tree; (x, y) is the base point (bottom of the trunk).
type Tree struct {
	X, Y             float64
	Vx, Vy, RotVel   float64
	Rot              float64
	CurrentScale     float64
	BaseScale        float64
	TargetScale      float64
	TargetX, TargetY float64
	AnchorFrac       float64
	Phase            float64
	Falling          bool
	Removing         bool
	RemoveT0         float64
	RemoveP          float64
	RemoveBurst      bool
	Hidden           bool
	TapRot           float64
	WindowPile       *Pile
	WindowOffsetX    float64
	GiftsHung        []HungGift
	LastWaveID       int
	HungInWave       int
	LastTapTime      float64
	TapCombo         int
	TapT0            float64
	RotEaseT0        float64
	RotFrom          float64
	DumpT0           float64
	Alpha            float64
}

// HungGift is one gift hung on a tree.
type HungGift struct {
	Style   int
	SlotIdx int
	HungT   float64
}

func makeTree(x, y, scale, phase, anchorFrac float64) *Tree {
	return &Tree{
		X: x, Y: y,
		CurrentScale: scale, BaseScale: scale, TargetScale: scale,
		TargetX: x, TargetY: y,
		AnchorFrac:  anchorFrac,
		Phase:       phase,
		RemoveT0:    -1,
		LastTapTime: -10,
		TapT0:       -10,
		RotEaseT0:   -1,
		DumpT0:      -1,
		Alpha:       1,
	}
}

// Gift is one dropped gift box.
type Gift struct {
	X, Y                 float64
	Vx, Vy               float64
	Rot                  float64
	RotVel               float64
	Style                int
	Scale                float64
	HalfH                float64
	WaveID               int
	State                string // 'fall' | 'rest' | 'dying' | 'toSnowman' | 'carried'
	Bounced              bool
	RestingPile          *Pile
	Resting              bool // derived: State == 'rest'
	Hidden               bool
	RestAge              float64
	AnimT0               float64
	AnimFromX, AnimFromY float64
	AnimToX, AnimToY     float64
	AnimDur              float64
	BaseScale            float64
	DieSlow              bool
	Claimed              bool
	RotEaseT0            float64
	RotFrom              float64
}

// Sweeper is one active plow.
type Sweeper struct {
	Pile        *Pile
	IsGround    bool
	Scale       float64
	Style       int
	X, Y        float64
	PrevFrontX  float64
	FrontOffset float64
	BaseSpeed   float64
	Speed       float64
	EndX        float64
	WaveMass    float64
	WaveW       float64
	WaveH       float64
	Born        float64
	TumbleT0    float64
	TumbleX     float64
	TumbleY     float64
	ExitT0      float64
	Dead        bool
}

// Reindeer is the sleigh flight state.
type Reindeer struct {
	LeftToRight bool
	WithSanta   bool
	WaveID      int
	X0, X1      float64
	X, Y        float64
	Born        float64
	Dur         float64
	WobbleY     float64
	SparkleAcc  float64
}

// Meteor state.
type Meteor struct {
	X0, Y0, X, Y float64
	Dx, Dy       float64
	Born, Dur    float64
	Alpha        float64
	DustAcc      float64
	DustLeft     int
}

// Fx is one small effect (garland sparkle, tree-tap ring, meteor dust).
type Fx struct {
	Kind   string // 'sparkle' | 'ring' | 'mdust'
	X, Y   float64
	Dx, Dy float64
	R      float64
	Born   float64
	Dur    float64
	Color  vec.Color
}

// Sparkle is one of the sleigh's gold sparkle trail.
type Sparkle struct {
	X, Y   float64
	Vx, Vy float64
	R      float64
	Born   float64
	Dur    float64
	Color  vec.Color
}

// FestiveSystem: garlands, trees, gifts, plows, the sleigh, the meteor.
type FestiveSystem struct {
	Scene                     *Scene
	Gifts                     []*Gift
	Trees                     []*Tree
	Sweepers                  []*Sweeper
	CleanupActive             bool
	CleanupGraceUntil         float64
	Reindeer                  *Reindeer
	Meteor                    *Meteor
	Fx                        []*Fx
	Sparkles                  []*Sparkle
	TopGarland                *Garland
	WindowGarlands            map[int]*Garland
	DraggedTree               *Tree
	dragOffX, dragOffY        float64
	pressX, pressY            float64
	fullscreen                bool
	waveCounter               int
	reindeerDir               float64
	santaDropActiveThisFlight bool
	santaDropAcc              float64
	setGarlandsEnabled        bool
	setGarlandPreset          int
	setTreesEnabled           bool
	setTreePlacement          int
}

// NewFestive creates the festive system of a scene.
func NewFestive(scene *Scene) *FestiveSystem {
	f := &FestiveSystem{Scene: scene, WindowGarlands: map[int]*Garland{}}
	S := scene.Settings
	f.setGarlandsEnabled = S.GarlandsEnabled
	f.setGarlandPreset = S.GarlandPreset
	f.setTreesEnabled = S.ChristmasTreesEnabled
	f.setTreePlacement = S.ChristmasTreePlacement
	f.rebuildGarlands()
	f.rebuildTrees()
	return f
}

// ----- garlands -----

// rebuildGarlands: the top-edge garland (28-47). On Linux the monitor has
// no menu bar, so barBottomY is the monitor's top edge.
func (f *FestiveSystem) rebuildGarlands() {
	s := f.Scene
	f.WindowGarlands = map[int]*Garland{}
	if !s.Settings.GarlandsEnabled || s.Width <= 120 {
		f.TopGarland = nil
	} else {
		g := buildGarland(s.Width+20, 18.0, 148, s.Settings.GarlandPreset)
		g.X = -10
		g.Y = s.Height
		f.TopGarland = g
	}
	f.syncWindowGarlands()
}

// syncWindowGarlands (286-329): the first 8 windows in z-order, at least
// 140 pt wide, their top edge at most height - 16.
func (f *FestiveSystem) syncWindowGarlands() {
	s := f.Scene
	enabled := s.Settings.GarlandsEnabled && !f.fullscreen
	keep := map[int]*Garland{}
	if enabled {
		limit := int(math.Min(8, float64(len(s.Windows))))
		for i := 0; i < limit; i++ {
			win := s.Windows[i]
			r := win.Rect
			w := r.MaxX - r.MinX
			existing := f.WindowGarlands[win.ID]
			if w < 140 || r.MaxY > s.Height-16 {
				if existing != nil {
					keep[win.ID] = existing
					existing.Hidden = true
					existing.CoverKey = ""
				}
				continue
			}
			var entry *Garland
			if existing != nil && math.Abs(existing.width-w) < 4 {
				entry = existing
				entry.Hidden = false
			} else {
				entry = buildGarland(w, 11.0, 112, s.Settings.GarlandPreset)
				entry.width = w
			}
			entry.X = r.MinX
			entry.Y = r.MaxY
			var covers []OcclusionRect
			for j := 0; j < i; j++ {
				cr := s.Windows[j].Rect
				if cr.MaxX > r.MinX && cr.MinX < r.MaxX && cr.MaxY > r.MaxY-26 && cr.MinY < r.MaxY+1 {
					covers = append(covers, OcclusionRect{
						MinX: cr.MinX - r.MinX, MaxX: cr.MaxX - r.MinX,
						MinY: cr.MinY - r.MaxY, MaxY: cr.MaxY - r.MaxY,
					})
				}
			}
			key := ""
			for _, c := range covers {
				key += fmt.Sprintf("%d,%d,%d,%d|", int(math.Round(c.MinX)), int(math.Round(c.MinY)), int(math.Round(c.MaxX)), int(math.Round(c.MaxY)))
			}
			if entry.CoverKey != key {
				entry.CoverKey = key
				clipGarland(entry, covers)
			} else if entry.Hidden && len(covers) == 0 {
				entry.Hidden = false
			}
			keep[win.ID] = entry
		}
	}
	f.WindowGarlands = keep
}

// stepGarlands: twinkle, hover swing and touch boost (49-105). Runs every
// frame, even over a fullscreen app.
func (f *FestiveSystem) stepGarlands(dt float64) {
	s := f.Scene
	if !s.Settings.GarlandsEnabled {
		return
	}
	freq := 1.2 + s.Settings.GarlandTwinkle*7.8
	amp := 0.22 + s.Settings.GarlandTwinkle*0.65
	musicBoost := 1.0
	if s.Settings.MusicPlaying {
		musicBoost = 1.45
	}
	m := &s.Mouse
	mMoved := math.Hypot(m.Dx, m.Dy) > 1.5
	t := s.T

	updateBulb := func(b *GarlandBulb, gx, gy float64) {
		if b.TouchBoost > 0 {
			b.TouchBoost = math.Max(0, b.TouchBoost-dt*1.65)
		}
		if mMoved && t-b.LastTouchT > 0.35 && !b.Hidden {
			wx := gx + b.X
			wy := gy + b.Y
			if math.Hypot(m.X-wx, m.Y-(wy-4.5)) < 20 {
				b.LastTouchT = t
				b.TouchBoost = 1.0
				if m.Dx >= 0 {
					b.SwingDir = 1
				} else {
					b.SwingDir = -1
				}
				b.SwingT0 = t
				for k := 0; k < 2; k++ {
					f.Fx = append(f.Fx, &Fx{
						Kind: "sparkle", X: wx, Y: wy - 5,
						Dx: s.Rnd(-18, 18), Dy: s.Rnd(-22, -6),
						R: s.Rnd(1.3, 2.2), Born: t, Dur: 0.55,
						Color: mixc(b.Color, vec.Color{R: 1, G: 1, B: 1, A: 1}, 0.45),
					})
				}
			}
		}
		sw := t - b.SwingT0
		d := b.SwingDir
		if sw >= 0 && sw < 0.50 {
			if sw < 0.08 {
				b.Rot = d * 0.44 * (sw / 0.08)
			} else if sw < 0.20 {
				b.Rot = d*0.44 + (-d*0.28-d*0.44)*((sw-0.08)/0.12)
			} else if sw < 0.31 {
				b.Rot = -d*0.28 + (d*0.14+d*0.28)*((sw-0.20)/0.11)
			} else if sw < 0.41 {
				b.Rot = d*0.14 + (-d*0.05-d*0.14)*((sw-0.31)/0.10)
			} else {
				b.Rot = -d * 0.05 * (1 - (sw-0.41)/0.09)
			}
		} else {
			b.Rot = 0
		}
		w := 0.5 + 0.5*math.Sin(t*freq*musicBoost+b.Phase)
		b.GlowA = math.Max(0.18, math.Min(1.0, (1.0-amp)+amp*w+b.TouchBoost*0.65))
		b.ScaleK = 0.85 + 0.28*w + b.TouchBoost*0.55
		b.CoreA = math.Min(1.0, 0.55+0.45*b.GlowA+b.TouchBoost*0.35)
	}

	if f.TopGarland != nil && !f.TopGarland.Hidden {
		for _, b := range f.TopGarland.Bulbs {
			updateBulb(b, f.TopGarland.X, f.TopGarland.Y)
		}
	}
	for _, g := range f.WindowGarlands {
		if g.Hidden {
			continue
		}
		for _, b := range g.Bulbs {
			updateBulb(b, g.X, g.Y)
		}
	}
}

// ----- christmas trees (463-935) -----

const (
	treeHitHW = 28.0
	treeHitH  = 76.0
)

// rebuildTrees: the default trees (471-500). No Dock on Linux.
func (f *FestiveSystem) rebuildTrees() {
	s := f.Scene
	f.Trees = nil
	if !s.Settings.ChristmasTreesEnabled || s.Width <= 200 {
		return
	}
	mode := s.Settings.ChristmasTreePlacement
	if mode == 0 || mode == 2 {
		fracs := [2][2]float64{{0.03, 0.0}, {0.97, 1.7}}
		for i := 0; i < 2; i++ {
			frac := fracs[i][0]
			x := math.Max(20, math.Min(s.Width-20, s.Width*frac))
			f.Trees = append(f.Trees, makeTree(x, 2, 0.84, fracs[i][1], frac))
		}
	}
	if mode == 1 || mode == 2 {
		leftMargin := math.Min(92, s.Width*0.12)
		pair := [2][2]float64{{leftMargin, 0.8}, {s.Width - leftMargin, 2.5}}
		for i := 0; i < 2; i++ {
			x := pair[i][0]
			f.Trees = append(f.Trees, makeTree(x, 2, 1.12, pair[i][1], x/math.Max(1, s.Width)))
		}
	}
}

// syncTreeTargets retargets the parked trees (502-517).
func (f *FestiveSystem) syncTreeTargets() {
	s := f.Scene
	if !s.Settings.ChristmasTreesEnabled {
		return
	}
	if len(f.Trees) == 0 {
		f.rebuildTrees()
		return
	}
	for _, tr := range f.Trees {
		if tr.Falling || tr.Removing || tr.WindowPile != nil {
			continue
		}
		tr.TargetY = 2
		tr.TargetX = clampf(s.Width*tr.AnchorFrac, 36, s.Width-36)
	}
}

// AddTree (519-552): extra trees always go to the bottom edge on Linux.
func (f *FestiveSystem) AddTree() bool {
	s := f.Scene
	if f.fullscreen {
		return false
	}
	x := s.Rnd(50, math.Max(70, s.Width-50))
	phase := s.Rnd(0, 2.5)
	tr := makeTree(x, 2, 0.92, phase, x/math.Max(1, s.Width))
	tr.CurrentScale = 0.1
	f.Trees = append(f.Trees, tr)
	s.Particles.SpawnBurst(tr.TargetX, tr.TargetY+36, true)
	return true
}

// ClearTrees (554-576): staggered 0.18 s, shrink/rotate/fade over 0.24 s.
func (f *FestiveSystem) ClearTrees() {
	t := f.Scene.T
	idx := 0
	for _, tr := range f.Trees {
		if tr.Removing {
			continue
		}
		tr.Removing = true
		tr.RemoveT0 = t + float64(idx)*0.18
		idx++
	}
}

// TreeAt hit test (578-589): |dx| <= 28*scale, 0 <= dy <= 76*scale, topmost
// last wins.
func (f *FestiveSystem) TreeAt(x, y float64) *Tree {
	if !f.Scene.Settings.ChristmasTreesEnabled {
		return nil
	}
	for i := len(f.Trees) - 1; i >= 0; i-- {
		tr := f.Trees[i]
		if tr.Removing || tr.Falling || tr.Hidden {
			continue
		}
		hw := treeHitHW * tr.CurrentScale
		h := treeHitH * tr.CurrentScale
		if math.Abs(x-tr.X) <= hw && y >= tr.Y && y <= tr.Y+h {
			return tr
		}
	}
	return nil
}

// TapTree (591-625): the wobble rotation, hearts at the top, 8 clumps off
// the branches, and the triple-tap combo.
func (f *FestiveSystem) TapTree(tr *Tree) {
	s := f.Scene
	t := s.T
	tr.TapT0 = t
	topX := tr.X
	topY := tr.Y + 46*tr.CurrentScale
	s.Particles.SpawnBurst(topX, topY, true)
	for i := 0; i < 8; i++ {
		s.Particles.SpawnClump(tr.X+s.Rnd(-16, 16), tr.Y+s.Rnd(18, 52)*tr.CurrentScale,
			s.Rnd(-85, 85), s.Rnd(45, 130), &ClumpOpts{HasSource: true, SourceID: -2, DiscardOnLanding: true})
	}
	if t-tr.LastTapTime < 2.4 {
		tr.TapCombo++
	} else {
		tr.TapCombo = 1
	}
	tr.LastTapTime = t
	if tr.TapCombo >= 3 {
		tr.TapCombo = 0
		f.Fx = append(f.Fx, &Fx{Kind: "ring", X: topX, Y: topY, Born: t, Dur: 0.85})
		for i := 0; i < 18; i++ {
			s.Particles.SpawnBurst(topX+s.Rnd(-26, 26), topY+s.Rnd(-10, 26), false)
		}
		if s.Settings.Jingle {
			s.Sound("santa")
		}
	}
}

// canTreeAcceptGift (627-631): max 3 gifts of the same wave, 9 total.
func (f *FestiveSystem) canTreeAcceptGift(tr *Tree, waveID int) bool {
	if tr == nil || tr.Falling || tr.Removing {
		return false
	}
	if waveID > 0 && tr.LastWaveID == waveID && tr.HungInWave >= 3 {
		return false
	}
	return len(tr.GiftsHung) < 9
}

// giftHangOnTree (633-699): the gift leaves the dropped list and is hung at
// the next slot.
func (f *FestiveSystem) giftHangOnTree(gift *Gift, tr *Tree) {
	s := f.Scene
	if tr == nil || tr.Removing {
		return
	}
	if idx := indexOfGift(f.Gifts, gift); idx >= 0 {
		f.Gifts = append(f.Gifts[:idx], f.Gifts[idx+1:]...)
	}
	waveID := gift.WaveID
	if waveID > 0 {
		if tr.LastWaveID != waveID {
			tr.LastWaveID = waveID
			tr.HungInWave = 1
		} else {
			tr.HungInWave++
		}
	}
	tr.GiftsHung = append(tr.GiftsHung, HungGift{Style: gift.Style, SlotIdx: len(tr.GiftsHung) % 9, HungT: s.T})
	tr.TargetScale = math.Min(tr.BaseScale*2.26, tr.BaseScale*(1.0+float64(len(tr.GiftsHung))*0.14))
	f.TapTree(tr)
	if len(tr.GiftsHung) >= 9 && tr.DumpT0 < 0 {
		tr.DumpT0 = s.T + 0.65
	}
}

// giftToSnowman: a buddy tosses the gift to a snowman — it flies there over
// 0.42 s shrinking to 0.6 and fades out.
func (f *FestiveSystem) giftToSnowman(gift *Gift, sm *Snowman) {
	gift.State = "toSnowman"
	gift.AnimT0 = f.Scene.T
	gift.AnimFromX = gift.X
	gift.AnimFromY = gift.Y
	gift.AnimToX = sm.X
	gift.AnimToY = sm.Y
	gift.AnimDur = 0.42
	gift.BaseScale = gift.Scale
	if gift.BaseScale == 0 {
		gift.BaseScale = 1
	}
}

// giftCarried: a buddy balances the gift on its head.
func (f *FestiveSystem) giftCarried(gift *Gift) {
	gift.State = "carried"
	gift.AnimT0 = f.Scene.T
	gift.Scale = 0.75
}

// giftUnwrap: the unwrapping — the box pops to 1.5x over 0.14 s, fades over
// 0.22 s and is gone; an 8-heart burst at (x, y + 10). Returns the style
// for the caller, or -1 when nothing happened.
func (f *FestiveSystem) giftUnwrap(gift *Gift, x, y float64) int {
	if gift.State == "dying" {
		return gift.Style
	}
	idx := indexOfGift(f.Gifts, gift)
	if idx < 0 {
		return gift.Style
	}
	s := f.Scene
	gift.State = "dying"
	gift.AnimT0 = s.T
	gift.RestingPile = nil
	s.Particles.SpawnBurst(gift.X, gift.Y+10, true)
	return gift.Style
}

// stepTrees: tree physics and easing (711-810).
func (f *FestiveSystem) StepTrees(dt float64) {
	s := f.Scene
	posBlend := 1 - math.Pow(0.0004, dt)
	scaleBlend := 1 - math.Pow(0.003, dt)
	t := s.T
	for i := len(f.Trees) - 1; i >= 0; i-- {
		tr := f.Trees[i]
		if tr.Removing {
			k := t - tr.RemoveT0
			if k >= 0 && !tr.RemoveBurst {
				tr.RemoveBurst = true
				s.Particles.SpawnBurst(tr.X, tr.Y+34, true)
			}
			if k >= 0.24 {
				f.Trees = append(f.Trees[:i], f.Trees[i+1:]...)
				continue
			}
			if k >= 0 {
				tr.RemoveP = math.Min(1, k/0.24)
			}
			continue
		}
		if tr == f.DraggedTree {
			continue
		}
		if tr.Falling {
			prevY := tr.Y
			tr.Vy -= s.Settings.Gravity * 0.65 * dt
			tr.X += tr.Vx * dt
			tr.Y += tr.Vy * dt
			tr.Rot += tr.RotVel * dt
			landed := false
			if tr.Vy < 0 {
				for w := range s.Windows {
					wp := s.Windows[w].Pile
					if wp == nil || wp.Width <= 70 {
						continue
					}
					if tr.X < wp.MinX+16 || tr.X > wp.MinX+wp.Width-16 {
						continue
					}
					c := wp.ColAt(tr.X)
					if c < 0 || wp.Occ[c] != 0 {
						continue
					}
					if !(prevY >= wp.TopY-4 && tr.Y <= wp.TopY-1) {
						continue
					}
					tr.WindowPile = wp
					tr.WindowOffsetX = tr.X - wp.MinX
					tr.BaseScale = 0.80
					tr.TargetScale = tr.BaseScale * (1.0 + float64(len(tr.GiftsHung))*0.14)
					tr.TargetX = tr.X
					tr.TargetY = wp.TopY - 1
					tr.Y = tr.TargetY
					landed = true
					break
				}
			}
			if landed {
				tr.Falling = false
				tr.Vx = 0
				tr.Vy = 0
				tr.RotVel = 0
				tr.RotEaseT0 = t
				tr.RotFrom = tr.Rot
				for k := 0; k < 8; k++ {
					s.Particles.SpawnClump(tr.X+s.Rnd(-16, 16), tr.Y+6,
						s.Rnd(-90, 90), s.Rnd(50, 140), &ClumpOpts{HasSource: true, SourceID: -3, DiscardOnLanding: true})
				}
			} else if tr.Y <= 2 {
				// The ground (741-756), baseScale 1.12.
				tr.Y = 2
				tr.Falling = false
				tr.WindowPile = nil
				tr.BaseScale = 1.12
				tr.TargetScale = tr.BaseScale * (1.0 + float64(len(tr.GiftsHung))*0.14)
				tr.Vx = 0
				tr.Vy = 0
				tr.RotVel = 0
				tr.RotEaseT0 = t
				tr.RotFrom = tr.Rot
				tr.TargetX = clampf(tr.X, 36, s.Width-36)
				tr.TargetY = 2
				tr.AnchorFrac = tr.TargetX / math.Max(1, s.Width)
				for k := 0; k < 8; k++ {
					s.Particles.SpawnClump(tr.X+s.Rnd(-16, 16), 8,
						s.Rnd(-90, 90), s.Rnd(50, 140), &ClumpOpts{HasSource: true, SourceID: -3, DiscardOnLanding: true})
				}
			}
		} else {
			// A parked tree follows its window pile; a pile that vanished drops it (759-771).
			if tr.WindowPile != nil {
				wp := tr.WindowPile
				alive := false
				for w := range s.Windows {
					if s.Windows[w].Pile == wp {
						alive = true
						break
					}
				}
				if alive && tr.WindowOffsetX >= 12 && tr.WindowOffsetX <= wp.Width-12 {
					tr.TargetX = wp.MinX + tr.WindowOffsetX
					tr.TargetY = wp.TopY - 1
					c := wp.ColAt(tr.TargetX)
					tr.Hidden = c >= 0 && wp.Occ[c] != 0
				} else {
					tr.WindowPile = nil
					tr.Hidden = false
					tr.Falling = true
					tr.Vx = s.Rnd(-30, 30)
					tr.Vy = 25
					tr.RotVel = s.Rnd(-1.2, 1.2)
				}
			}
			tr.X += (tr.TargetX - tr.X) * posBlend
			tr.Y += (tr.TargetY - tr.Y) * posBlend
		}
		if math.Abs(tr.CurrentScale-tr.TargetScale) > 0.002 {
			tr.CurrentScale += (tr.TargetScale - tr.CurrentScale) * scaleBlend
		}
		if tr.RotEaseT0 >= 0 {
			p := math.Min(1, (t-tr.RotEaseT0)/0.22)
			tr.Rot = tr.RotFrom * (1 - p)
			if p >= 1 {
				tr.RotEaseT0 = -1
			}
		}
		// The tap wobble (591-596).
		tw := t - tr.TapT0
		if tw >= 0 && tw < 0.34 {
			if tw < 0.08 {
				tr.TapRot = 0.11 * (tw / 0.08)
			} else if tw < 0.18 {
				tr.TapRot = 0.11 + (-0.11-0.11)*((tw-0.08)/0.10)
			} else if tw < 0.26 {
				tr.TapRot = -0.11 + (0.06+0.11)*((tw-0.18)/0.08)
			} else {
				tr.TapRot = 0.06 * (1 - (tw-0.26)/0.08)
			}
		} else {
			tr.TapRot = 0
		}
		// The 9-gift dump (667-697).
		if tr.DumpT0 >= 0 && t >= tr.DumpT0 {
			tr.DumpT0 = -1
			sc := tr.CurrentScale
			s.Particles.SpawnBurst(tr.X, tr.Y+62*sc, true)
			hung := tr.GiftsHung
			tr.GiftsHung = nil
			tr.HungInWave = 0
			for g := 0; g < len(hung); g++ {
				slot := TreeSlots[hung[g].SlotIdx%9]
				f.spawnGift(giftOpts{
					X: tr.X + slot[0]*sc, Y: tr.Y + slot[1]*sc,
					Vx: s.Rnd(-95, 95), Vy: s.Rnd(90, 175),
					RotVel: s.Rnd(-4.5, 4.5),
					Style:  g % 4, WaveID: 0, Scale: 0.76,
				})
			}
			tr.TargetScale = tr.BaseScale
		}
	}
}

// ----- gifts (2032-2127) -----

type giftOpts struct {
	X, Y     float64
	Vx, Vy   float64
	RotVel   float64
	Style    int
	WaveID   int
	Scale    float64
	HasScale bool
}

func (f *FestiveSystem) spawnGift(opts giftOpts) *Gift {
	size := GiftSizes[opts.Style%4]
	scale := opts.Scale
	if scale == 0 {
		scale = 1
	}
	g := &Gift{
		X: opts.X, Y: opts.Y,
		Vx: opts.Vx, Vy: opts.Vy,
		RotVel:    opts.RotVel,
		Style:     opts.Style % 4,
		Scale:     scale,
		HalfH:     (size[1] / 2) * scale,
		WaveID:    opts.WaveID,
		State:     "fall",
		RotEaseT0: -1,
	}
	f.Gifts = append(f.Gifts, g)
	return g
}

// stepGifts (2032-2127): Santa drops batches of 2-3 gifts every 0.28 s;
// gifts fall with 0.34x gravity and the wind, bounce once when they hit
// hard, rest on whatever snow surface catches them, and fade after 36 s.
func (f *FestiveSystem) stepGifts(dt float64) {
	s := f.Scene
	t := s.T
	// 1) dropping (2034-2064)
	if f.Reindeer != nil && f.santaDropActiveThisFlight {
		rx := f.Reindeer.X
		ry := f.Reindeer.Y
		if rx > 10 && rx < s.Width-10 {
			f.santaDropAcc += dt
			if f.santaDropAcc >= 0.28 {
				f.santaDropAcc = 0
				batch := 3
				if s.Rand() < 0.5 {
					batch = 2
				}
				for b := 0; b < batch; b++ {
					if len(f.Gifts) >= 72 {
						break
					}
					style := int(s.Rand() * 4)
					dir := f.reindeerDir
					f.spawnGift(giftOpts{
						X:      rx - dir*s.Rnd(32, 58) + s.Rnd(-12, 12),
						Y:      ry - s.Rnd(4, 14),
						Vx:     dir*s.Rnd(-55, 75) + s.Rnd(-45, 45),
						Vy:     s.Rnd(20, 95),
						RotVel: s.Rnd(-3.4, 3.4),
						Style:  style,
						WaveID: f.Reindeer.WaveID,
					})
				}
				dirx := 1.0
				if f.reindeerDir < 0 {
					dirx = -1
				}
				s.Particles.SpawnBurst(rx-dirx*44, ry-2, true)
			}
		}
	}
	// 2) physics (2067-2126)
	for i := len(f.Gifts) - 1; i >= 0; i-- {
		g := f.Gifts[i]
		switch g.State {
		case "dying":
			dur := 0.24
			if g.DieSlow {
				dur = 0.8
			}
			if t-g.AnimT0 >= dur {
				f.Gifts = append(f.Gifts[:i], f.Gifts[i+1:]...)
			}
			continue
		case "toSnowman":
			p := math.Min(1, (t-g.AnimT0)/g.AnimDur)
			e := easeOut(p)
			g.X = g.AnimFromX + (g.AnimToX-g.AnimFromX)*e
			g.Y = g.AnimFromY + (g.AnimToY-g.AnimFromY)*e
			g.Scale = g.BaseScale + (0.6-g.BaseScale)*e
			if p >= 1 {
				f.Gifts = append(f.Gifts[:i], f.Gifts[i+1:]...)
			}
			continue
		case "carried":
			if t-g.AnimT0 >= 0.85 {
				s.Particles.SpawnBurst(g.X, g.Y, true)
				f.Gifts = append(f.Gifts[:i], f.Gifts[i+1:]...)
			}
			continue
		}
		if g.State == "fall" {
			prevY := g.Y
			g.Vy -= s.Settings.Gravity * 0.34 * dt
			g.Vx += s.Settings.WindBias * 28 * dt
			g.X += g.Vx * dt
			g.Y += g.Vy * dt
			g.Rot += g.RotVel * dt
			if g.Vy < 0 {
				pile := s.LandingSurface(g.X, prevY-g.HalfH+1, g.Y-g.HalfH)
				if pile != nil {
					c := pile.ColAt(g.X)
					surfaceY := pile.TopY
					if c >= 0 {
						surfaceY = pile.Surface(c)
					}
					sy := surfaceY + g.HalfH - 1
					g.Y = math.Max(g.Y, sy)
					if !g.Bounced && math.Abs(g.Vy) > 95 {
						g.Bounced = true
						g.Vy = math.Abs(g.Vy) * 0.28
						g.Vx *= 0.45
						g.RotVel *= 0.25
					} else {
						g.State = "rest"
						g.RestingPile = pile
						g.Resting = true
						g.Vx = 0
						g.Vy = 0
						g.RotVel = 0
						g.RotEaseT0 = t
						g.RotFrom = g.Rot
						for k := 0; k < 4; k++ {
							s.Particles.SpawnClump(g.X+s.Rnd(-6, 6), sy,
								s.Rnd(-50, 50), s.Rnd(30, 80), &ClumpOpts{HasSource: true, SourceID: -3, DiscardOnLanding: true})
						}
					}
				}
			}
			if g.Y < -45 || g.X < -60 || g.X > s.Width+60 {
				f.Gifts = append(f.Gifts[:i], f.Gifts[i+1:]...)
			}
		} else if g.State == "rest" {
			rp := g.RestingPile
			valid := rp == s.Ground
			if !valid {
				for w := range s.Windows {
					if s.Windows[w].Pile == rp {
						valid = true
						break
					}
				}
			}
			c := -1
			if valid {
				c = rp.ColAt(g.X)
			}
			if valid && c >= 0 {
				g.Hidden = rp.Occ[c] != 0
			} else {
				g.State = "fall"
				g.Resting = false
				g.Bounced = false
				g.RestingPile = nil
				g.Hidden = false
				g.Vx = s.Rnd(-25, 25)
				g.Vy = 10
			}
			g.RestAge += dt
			if g.RestAge > 36.0 {
				g.State = "dying"
				g.AnimT0 = t
				g.DieSlow = true
				g.RestingPile = nil
			}
		}
		// The rotate-to-0 settle ease (0.14 s, 2088).
		if g.RotEaseT0 >= 0 {
			p := math.Min(1, (t-g.RotEaseT0)/0.14)
			g.Rot = g.RotFrom * (1 - p)
			if p >= 1 {
				g.RotEaseT0 = -1
			}
		}
	}
}

// PileYanked: a dragged window shakes loose what rests on it
// (SnowScene.swift:1556-1566).
func (f *FestiveSystem) PileYanked(pile *Pile, minX, width, speed, vx, vy float64) {
	for _, g := range f.Gifts {
		if g.State != "rest" || g.RestingPile != pile {
			continue
		}
		nearEdge := g.X < pile.MinX+6 || g.X > pile.MinX+pile.Width-6
		if !nearEdge && speed <= 220 {
			continue
		}
		g.State = "fall"
		g.Bounced = false
		g.RestingPile = nil
		g.Hidden = false
		g.Vx = clampf(vx*0.2, -180, 180)
		g.Vy = 20
	}
	if speed > 320 {
		for _, tr := range f.Trees {
			if tr.Falling || tr.Removing || tr.WindowPile != pile {
				continue
			}
			tr.WindowPile = nil
			tr.Hidden = false
			tr.Falling = true
			tr.Vx = clampf(vx*0.2, -160, 160)
			tr.Vy = 40
		}
	}
}
