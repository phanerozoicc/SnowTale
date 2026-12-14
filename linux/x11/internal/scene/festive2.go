package scene

import (
	"math"

	"github.com/zeyu-snowtale/SnowTale/linux/x11/internal/vec"
)

var (
	sparkleGold     = vec.RGB(1, 0.86, 0.42)
	sparkleIceWhite = vec.RGB(0.88, 0.96, 1)
	meteorGold      = vec.RGB(1, 0.86, 0.52)
	meteorWhite     = vec.RGB(0.99, 0.99, 1)
)

// ----- the reindeer and Santa (1619-2030) -----

// Flight describes one sleigh flight, shared by every display so they fly
// together.
type Flight struct {
	LeftToRight       bool
	WithSanta         bool
	SantaDropsGifts   bool
	SantaFlightNumber int
	Quiet             bool
}

// Fly (startReindeer, 1619-1658). Without a flight the parameters are drawn
// here, with santa deciding per the setting.
func (f *FestiveSystem) Fly(santa bool, hasSantaOverride, forced bool, flight *Flight) bool {
	s := f.Scene
	if forced {
		f.removeReindeer()
	} else {
		if f.CleanupActive || f.Reindeer != nil {
			return false
		}
	}
	if flight == nil {
		withSanta := s.Settings.SantaWithReindeer
		if hasSantaOverride {
			withSanta = santa
		}
		drops := false
		number := 0
		if withSanta {
			f.waveCounter++
			number = f.waveCounter
			drops = s.Rand() < 0.98
		}
		flight = &Flight{
			LeftToRight:       s.Rand() < 0.5,
			WithSanta:         withSanta,
			SantaDropsGifts:   drops,
			SantaFlightNumber: number,
		}
	}
	margin := 140.0
	if flight.WithSanta {
		margin = 210
	}
	y := s.Rnd(s.Height*0.78, s.Height*0.90)
	if flight.LeftToRight {
		f.reindeerDir = 1
	} else {
		f.reindeerDir = -1
	}
	f.santaDropActiveThisFlight = flight.SantaDropsGifts
	f.santaDropAcc = 0.22
	x0 := s.Width + margin
	x1 := -margin
	if flight.LeftToRight {
		x0 = -margin
		x1 = s.Width + margin
	}
	f.Reindeer = &Reindeer{
		LeftToRight: flight.LeftToRight,
		WithSanta:   flight.WithSanta,
		WaveID:      flight.SantaFlightNumber,
		X0:          x0,
		X1:          x1,
		X:           x0,
		Y:           y,
		Born:        s.T,
		Dur:         s.Settings.ReindeerFlightDuration,
	}
	if !flight.Quiet {
		if flight.WithSanta {
			s.Sound("santa")
		} else {
			s.Sound("bells")
		}
	}
	return true
}

func (f *FestiveSystem) removeReindeer() {
	f.Reindeer = nil
	f.santaDropActiveThisFlight = false
}

// HasReindeer reports whether a flight is active.
func (f *FestiveSystem) HasReindeer() bool { return f.Reindeer != nil }

// stepReindeer: the sleigh's flight (1638-1656) — a straight horizontal
// line over 9 s with sine ease-in-out, the ±6 pt wobble, plus the gold
// sparkle trail every 0.09 s while Santa is aboard (1912-1935).
func (f *FestiveSystem) stepReindeer(dt float64) {
	r := f.Reindeer
	if r == nil {
		return
	}
	s := f.Scene
	t := s.T
	age := t - r.Born
	if age >= r.Dur {
		f.removeReindeer()
		return
	}
	p := easeInOut(age / r.Dur)
	r.X = r.X0 + (r.X1-r.X0)*p
	r.WobbleY = 6 * triUp(age, 1.5)
	if age >= r.Dur {
		r.WobbleY = 0
	}
	if r.WithSanta {
		r.SparkleAcc += dt
		for r.SparkleAcc >= 0.09 {
			r.SparkleAcc -= 0.09
			xScale := f.reindeerDir
			color := sparkleGold
			if s.Rand() >= 0.5 {
				color = sparkleIceWhite
			}
			f.Sparkles = append(f.Sparkles, &Sparkle{
				X: r.X - xScale*s.Rnd(68, 92), Y: r.Y + s.Rnd(-22, 16),
				Vx: -xScale * s.Rnd(24, 52), Vy: s.Rnd(-20, 12),
				R: s.Rnd(1.4, 3.0), Born: t, Dur: 0.55,
				Color: color,
			})
		}
	}
	for i := len(f.Sparkles) - 1; i >= 0; i-- {
		sp := f.Sparkles[i]
		if t-sp.Born >= sp.Dur {
			f.Sparkles = append(f.Sparkles[:i], f.Sparkles[i+1:]...)
			continue
		}
		sp.X += sp.Vx * dt
		sp.Y += sp.Vy * dt
	}
}

// ----- the meteor (409-461) -----

// LaunchMeteor: the christmas meteor — 1.05 s of sine ease-out, trail dust
// every 0.06 s, fading after 0.45 s.
func (f *FestiveSystem) LaunchMeteor(leftToRight bool) {
	s := f.Scene
	var startX float64
	if leftToRight {
		startX = s.Rnd(s.Width*0.06, s.Width*0.48)
	} else {
		startX = s.Rnd(s.Width*0.52, s.Width*0.94)
	}
	startY := s.Rnd(s.Height*0.70, s.Height*0.95)
	dir := -1.0
	if leftToRight {
		dir = 1
	}
	f.Meteor = &Meteor{
		X0: startX, Y0: startY,
		X: startX, Y: startY,
		Dx:   dir * s.Rnd(320, 500),
		Dy:   -s.Rnd(115, 195),
		Born: s.T, Dur: 1.05,
		DustLeft: 14,
	}
}

func (f *FestiveSystem) stepMeteor(dt float64) {
	m := f.Meteor
	if m == nil {
		return
	}
	s := f.Scene
	t := s.T
	age := t - m.Born
	if age >= m.Dur {
		f.Meteor = nil
		return
	}
	p := easeOut(age / m.Dur)
	m.X = m.X0 + m.Dx*p
	m.Y = m.Y0 + m.Dy*p
	m.Alpha = 1
	if age >= 0.45 {
		m.Alpha = math.Max(0, 1-(age-0.45)/0.60)
	}
	m.DustAcc += dt
	for m.DustAcc >= 0.06 && m.DustLeft > 0 {
		m.DustAcc -= 0.06
		m.DustLeft--
		color := meteorGold
		if s.Rand() >= 0.5 {
			color = meteorWhite
		}
		f.Fx = append(f.Fx, &Fx{
			Kind: "mdust",
			X:    m.X + s.Rnd(-4, 4), Y: m.Y + s.Rnd(-4, 4),
			R:     s.Rnd(1.4, 2.8),
			Color: color,
			Born:  t, Dur: 0.5,
		})
	}
}

// ----- snowplows (940-1290) -----

// GroundFullness (940-949): the mean fill ratio of the visible ground
// columns with a cap over 1 — the automatic sweep's trigger metric.
func (f *FestiveSystem) GroundFullness() float64 {
	g := f.Scene.Ground
	sum := 0.0
	n := 0
	for c := 0; c < g.N; c++ {
		if g.Occ[c] != 0 || g.Caps[c] <= 1 {
			continue
		}
		sum += float64(g.H[c]) / float64(g.Caps[c])
		n++
	}
	if n > 0 {
		return sum / float64(n)
	}
	return 0
}

// Sweep (startCleanup, 951-1065): one plow per snowy surface — the ground
// (scale 1.0) and every window-top pile (0.65). Returns false when a sweep
// is already running.
func (f *FestiveSystem) Sweep(force bool) bool {
	s := f.Scene
	if f.CleanupActive {
		return false
	}
	f.CleanupActive = true

	addSweeper := func(pile *Pile, scale float64, alwaysRun, isGround bool) {
		hasSnow := false
		for c := 0; c < pile.N; c++ {
			if pile.H[c] > 0.4 {
				hasSnow = true
				break
			}
		}
		if !alwaysRun && !hasSnow {
			return
		}
		margin := 78 * scale
		var startX, endX float64
		if isGround {
			startX = pile.MinX + pile.Width + margin
			endX = pile.MinX - margin
		} else {
			startX = pile.MinX + math.Max(20*scale, pile.Width-18*scale)
			endX = pile.MinX + 4*scale
		}
		baseDuration := math.Min(s.Settings.SweepDuration,
			math.Max(1.8, s.Settings.SweepDuration*pile.Width/math.Max(1, s.Width)))
		baseSpeed := (endX - startX) / baseDuration
		frontOffset := 42 * scale
		sw := &Sweeper{
			Pile: pile, IsGround: isGround, Scale: scale,
			Style: s.Settings.PlowStyle,
			X:     startX, Y: pile.TopY,
			PrevFrontX:  startX - frontOffset,
			FrontOffset: frontOffset,
			BaseSpeed:   baseSpeed,
			Speed:       baseSpeed * math.Max(0.45, s.Settings.PlowSpeedScale),
			EndX:        endX,
			Born:        s.T,
			TumbleT0:    -1,
			ExitT0:      -1,
		}
		f.Sweepers = append(f.Sweepers, sw)
		s.Particles.SpawnBurst(startX, pile.TopY+14, false)
	}

	addSweeper(s.Ground, 1.0, force, true)
	for i := range s.Windows {
		pile := s.Windows[i].Pile
		if pile != nil {
			addSweeper(pile, 0.65, false, false)
		}
	}
	if len(f.Sweepers) == 0 {
		f.finishCleanup()
	} else {
		s.AddPlowTrip()
	}
	return len(f.Sweepers) > 0 || f.CleanupActive
}

// IsCleaning reports whether a sweep is running.
func (f *FestiveSystem) IsCleaning() bool { return f.CleanupActive }

// PreviewPlowStyle (1068-1103): running plows repaint in place with a heart
// burst; with none running a forced preview sweep starts.
func (f *FestiveSystem) PreviewPlowStyle() {
	s := f.Scene
	if f.CleanupActive && len(f.Sweepers) > 0 {
		for _, sw := range f.Sweepers {
			sw.Style = s.Settings.PlowStyle
			s.Particles.SpawnBurst(sw.X, sw.Y+18, true)
		}
	} else {
		f.Sweep(true)
	}
}

// SyncPlowSpeed (1105-1114): retune the in-flight plows; with none running
// and the live preview on, start a forced preview sweep.
func (f *FestiveSystem) SyncPlowSpeed() {
	s := f.Scene
	mul := math.Max(0.45, s.Settings.PlowSpeedScale)
	if f.CleanupActive && len(f.Sweepers) > 0 {
		for _, sw := range f.Sweepers {
			sw.Speed = sw.BaseSpeed * mul
		}
	} else if s.Settings.PlowLivePreview {
		f.Sweep(true)
	}
}

// burstColumns (burstCleanupColumns, 1124-1152): every column with h > 0.4
// becomes hh/4.5 clumps of powder flying up-left; returns how much snow was
// gathered into the pushed wave.
func (f *FestiveSystem) burstColumns(pile *Pile, from, to float64, budget *int) float64 {
	s := f.Scene
	loX := math.Min(from, to)
	hiX := math.Max(from, to)
	gathered := 0.0
	for c := 0; c < pile.N; c++ {
		x := pile.ColX(c)
		if x < loX || x >= hiX || pile.Occ[c] != 0 || pile.H[c] <= 0.4 {
			continue
		}
		hh := float64(pile.H[c])
		gathered += hh
		pile.SetColumn(c, 0)
		amount := hh / 4.5
		for amount > 0 && *budget > 0 {
			if amount < 1 && s.Rand() > amount {
				break
			}
			s.Particles.SpawnClump(x+s.Rnd(-2, 2), pile.TopY+s.Rnd(0, math.Min(14, hh)),
				s.Rnd(-320, -140), s.Rnd(90, 220),
				&ClumpOpts{Size: s.Rnd(2.5, 5), HasSize: true, CanSettle: false, DiscardOnLanding: true, HasSource: true, SourceID: pile.OwnerID})
			amount -= 1
			*budget -= 1
		}
	}
	return gathered
}

// finishCleanup (1175-1198): the grace window in which landing flakes do
// not deposit, every pile on the scene cleared, the plows gone.
func (f *FestiveSystem) finishCleanup() {
	s := f.Scene
	f.CleanupActive = false
	f.CleanupGraceUntil = s.T + 1.2
	for _, p := range s.Piles() {
		p.Clear()
	}
	f.Sweepers = f.Sweepers[:0]
}

// stepCleanup (1200-1290): the plows drive right to left at constant speed.
func (f *FestiveSystem) stepCleanup(dt float64) {
	s := f.Scene
	t := s.T
	if len(f.Sweepers) == 0 {
		if f.CleanupActive {
			f.finishCleanup()
		}
		return
	}
	flakeCount := 0
	if s.Flakes != nil {
		flakeCount = s.Flakes.Count
	}
	budget := int(math.Max(0, float64(s.Settings.MaxClumps-flakeCount+s.Settings.EffectiveTargetFlakes)))
	for i := len(f.Sweepers) - 1; i >= 0; i-- {
		sw := f.Sweepers[i]
		if sw.Dead {
			if t-sw.ExitT0 >= 0.72 {
				f.Sweepers = append(f.Sweepers[:i], f.Sweepers[i+1:]...)
			}
			continue
		}
		pile := sw.Pile
		pileAlive := pile == s.Ground
		if !pileAlive {
			for w := range s.Windows {
				if s.Windows[w].Pile == pile {
					pileAlive = true
					break
				}
			}
		}
		if !pileAlive {
			sw.Dead = true
			sw.ExitT0 = t - 0.52
			continue
		}
		sw.X += sw.Speed * dt
		front := sw.X - sw.FrontOffset
		gathered := f.burstColumns(pile, sw.PrevFrontX, front, &budget)
		s.Balls.PoofOnPile(pile, sw.PrevFrontX, front, -340, -180)
		sw.PrevFrontX = front
		// The pushed wave (1220-1249).
		waveM := math.Max(0, math.Min(32, sw.WaveMass*(1-dt*1.4)+gathered*0.28))
		w := 18 + waveM*1.5
		h := 5 + waveM*0.72
		if !sw.IsGround {
			// Near the window's left edge the wave sheds snow (1226-1237).
			sc := math.Max(0.2, sw.Scale)
			maxLocalX := (sw.X - pile.MinX) / sc
			if maxLocalX < 37+w {
				shed := math.Min(waveM, math.Max(4.0, waveM*9.0)*dt)
				waveM = math.Max(0, waveM-shed)
				dropCount := int(math.Min(6, math.Max(1, math.Ceil(shed*0.9))))
				for d := 0; d < dropCount && budget > 0; d++ {
					s.Particles.SpawnClump(pile.MinX-s.Rnd(0, 6), pile.TopY+s.Rnd(0, 8),
						s.Rnd(-95, -22), s.Rnd(-35, 35),
						&ClumpOpts{HasSource: true, SourceID: -3, CanSettle: true, HasSettleBelowY: true, SettleBelowY: pile.TopY})
					budget--
				}
				w = math.Max(0, math.Min(w, maxLocalX-37))
			}
		}
		sw.WaveMass = waveM
		if waveM > 0.6 && w >= 3 {
			sw.WaveW = w
		} else {
			sw.WaveW = 0
		}
		sw.WaveH = h
		// Buddies jump out of the way (SnowScene+Buddies.swift:1207-1217).
		s.Buddies.Dodge(sw.X, sw.Y)
		if sw.X <= sw.EndX {
			sw.Dead = true
			sw.ExitT0 = t
			sw.TumbleT0 = t
			sw.TumbleX = sw.X
			sw.TumbleY = sw.Y
			if !sw.IsGround {
				// The remaining snow cascades off the edge in 12 settling clumps (1263-1266).
				for d := 0; d < 12; d++ {
					s.Particles.SpawnClump(pile.MinX+s.Rnd(-5, 4), pile.TopY+s.Rnd(2, 12),
						s.Rnd(-110, -25), s.Rnd(-20, 65),
						&ClumpOpts{HasSource: true, SourceID: -3, CanSettle: true, HasSettleBelowY: true, SettleBelowY: pile.TopY})
				}
				s.Particles.SpawnBurst(sw.X-10, sw.Y+12, false)
				sw.WaveW = 0
			}
		}
	}
	if len(f.Sweepers) == 0 && f.CleanupActive {
		f.finishCleanup()
	}
}

// ----- the frame -----

// StepEarly: garlands, the sleigh with its gifts, the meteor — also over
// fullscreen apps.
func (f *FestiveSystem) StepEarly(dt float64) {
	f.stepGarlands(dt)
	f.stepReindeer(dt)
	f.stepGifts(dt)
	f.stepMeteor(dt)
	t := f.Scene.T
	for i := len(f.Fx) - 1; i >= 0; i-- {
		if t-f.Fx[i].Born >= f.Fx[i].Dur {
			f.Fx = append(f.Fx[:i], f.Fx[i+1:]...)
		}
	}
}

// StepLate: the plows.
func (f *FestiveSystem) StepLate(dt float64) {
	f.stepCleanup(dt)
}

// ----- input -----

// HitRegions: one per resting/falling gift (r 22) and per tree.
func (f *FestiveSystem) HitRegions(out []HitRect) []HitRect {
	for _, g := range f.Gifts {
		if g.Hidden || g.State == "dying" || g.State == "toSnowman" || g.Claimed {
			continue
		}
		out = append(out, HitRect{X: g.X - 22, Y: g.Y - 22, W: 44, H: 44})
	}
	for _, tr := range f.Trees {
		if tr.Removing || tr.Falling || tr.Hidden {
			continue
		}
		hw := treeHitHW * tr.CurrentScale
		h := treeHitH * tr.CurrentScale
		out = append(out, HitRect{X: tr.X - hw, Y: tr.Y, W: 2 * hw, H: h})
	}
	return out
}

// giftAt: the gift under the pointer (SnowScene.swift:613-622) — within
// 22 pt, not claimed.
func (f *FestiveSystem) giftAt(x, y float64) *Gift {
	for i := len(f.Gifts) - 1; i >= 0; i-- {
		g := f.Gifts[i]
		if g.Hidden || g.Claimed || g.State == "dying" || g.State == "toSnowman" || g.State == "carried" {
			continue
		}
		if math.Hypot(x-g.X, y-g.Y) <= 22 {
			return g
		}
	}
	return nil
}

// Press: a click on a gift unwraps it; a press on a tree grabs it.
func (f *FestiveSystem) Press(x, y float64) bool {
	g := f.giftAt(x, y)
	if g != nil {
		f.giftUnwrap(g, x, y)
		return true
	}
	tr := f.TreeAt(x, y)
	if tr == nil {
		return false
	}
	f.DraggedTree = tr
	f.dragOffX = tr.X - x
	f.dragOffY = tr.Y - y
	f.pressX = x
	f.pressY = y
	tr.Falling = false
	tr.Vx = 0
	tr.Vy = 0
	tr.RotVel = 0
	return true
}

// Drag re-parks the tree.
func (f *FestiveSystem) Drag(x, y float64) {
	tr := f.DraggedTree
	if tr == nil {
		return
	}
	tr.X = x + f.dragOffX
	tr.Y = y + f.dragOffY
	tr.TargetX = tr.X
	tr.TargetY = tr.Y
}

// Release: a tap or a drop (SnowScene.swift:752-800).
func (f *FestiveSystem) Release(x, y float64) {
	tr := f.DraggedTree
	if tr == nil {
		return
	}
	f.DraggedTree = nil
	if math.Hypot(x-f.pressX, y-f.pressY) <= 8 {
		f.TapTree(tr)
		return
	}
	tr.WindowPile = nil
	tr.Hidden = false
	tr.Falling = true
	tr.Vx = 0
	tr.Vy = 0
	tr.RotVel = 0
}

// ----- actions (1478-1567) -----

// ShakeItOff (1543-1560): every pile is released as clumps and cleared,
// every resting ball drops and bursts.
func (f *FestiveSystem) ShakeItOff() {
	s := f.Scene
	for i := range s.Windows {
		pile := s.Windows[i].Pile
		if pile != nil {
			f.releasePileAsClumps(pile, s.Rnd(-260, 260), s.Rnd(260, 440))
		}
	}
	f.releasePileAsClumps(s.Ground, s.Rnd(-220, 220), s.Rnd(280, 460))
	s.Balls.DropAll()
}

func (f *FestiveSystem) releasePileAsClumps(pile *Pile, vx, vy float64) {
	s := f.Scene
	budget := math.Max(0, float64(s.Settings.MaxClumps-len(s.Particles.Clumps)))
	clumps := pile.Release(PileClump{X: vx, Y: vy}, budget, s.Rand)
	for _, c := range clumps {
		s.Particles.SpawnClump(c.X, c.Y, c.Vx, c.Vy,
			&ClumpOpts{CanSettle: true, HasSettleBelowY: true, SettleBelowY: pile.TopY, HasSource: true, SourceID: pile.OwnerID})
	}
	pile.Clear()
}

// SnowBurst (1562-1567): a burst of extra flakes above the top edge.
func (f *FestiveSystem) SnowBurst() {
	s := f.Scene
	if s.Flakes != nil {
		s.Flakes.Burst(180)
	}
}

// ClearAll: plows, the sleigh and the gifts go; piles are the scene's job.
func (f *FestiveSystem) ClearAll() {
	f.Sweepers = f.Sweepers[:0]
	f.CleanupActive = false
	f.CleanupGraceUntil = f.Scene.T
	f.removeReindeer()
	f.Gifts = nil
	f.Sparkles = nil
	f.Meteor = nil
}

// SyncSettings: the settings snapshot changed — rebuild what depends on
// them.
func (f *FestiveSystem) SyncSettings() {
	s := f.Scene.Settings
	if f.setGarlandsEnabled != s.GarlandsEnabled || f.setGarlandPreset != s.GarlandPreset {
		f.setGarlandsEnabled = s.GarlandsEnabled
		f.setGarlandPreset = s.GarlandPreset
		f.rebuildGarlands()
	}
	if f.setTreesEnabled != s.ChristmasTreesEnabled || f.setTreePlacement != s.ChristmasTreePlacement {
		f.setTreesEnabled = s.ChristmasTreesEnabled
		f.setTreePlacement = s.ChristmasTreePlacement
		f.rebuildTrees()
	}
}

// SetFullscreen: trees and garlands hide, the sleigh and the falling gifts
// are removed, resting gifts hide, the plows are cancelled.
func (f *FestiveSystem) SetFullscreen(fullscreen bool) {
	if fullscreen == f.fullscreen {
		return
	}
	f.fullscreen = fullscreen
	if fullscreen {
		for _, tr := range f.Trees {
			tr.Hidden = true
		}
		f.WindowGarlands = map[int]*Garland{}
		f.removeReindeer()
		for i := len(f.Gifts) - 1; i >= 0; i-- {
			g := f.Gifts[i]
			if g.State == "fall" {
				f.Gifts = append(f.Gifts[:i], f.Gifts[i+1:]...)
			} else {
				g.Hidden = true
			}
		}
		f.Sweepers = f.Sweepers[:0]
		f.CleanupActive = false
	} else {
		for _, tr := range f.Trees {
			tr.Hidden = false
		}
		for _, g := range f.Gifts {
			g.Hidden = false
		}
		f.syncWindowGarlands()
		f.syncTreeTargets()
	}
}

// SyncWindows: the window list changed — the garlands re-clip.
func (f *FestiveSystem) SyncWindows() {
	f.syncWindowGarlands()
}

// ----- the computer-wide scheduler (MultiDisplay.swift:544-648) -----

// Scheduler: one for the whole computer. ActiveTime only advances while at
// least one scene is animating.
type Scheduler struct {
	ActiveTime       float64
	lastCheckAt      float64
	lastSweepAt      float64
	lastFlightAt     float64
	MeteorCountdown  float64
	SantaFlightCount int
	scenes           func() []*Scene
	settings         func() *Settings
}

// NewScheduler creates the computer-wide scheduler.
func NewScheduler(scenes func() []*Scene, settings func() *Settings) *Scheduler {
	return &Scheduler{
		MeteorCountdown: 18.0,
		scenes:          scenes,
		settings:        settings,
	}
}

func (sch *Scheduler) rand(scenes []*Scene) float64 {
	if len(scenes) > 0 {
		return scenes[0].Rand()
	}
	return 0.5
}

// Tick advances the scheduler.
func (sch *Scheduler) Tick(dt float64) {
	scenes := sch.scenes()
	settings := sch.settings()
	if settings == nil {
		return
	}
	var animating []*Scene
	for _, sc := range scenes {
		if !sc.Paused {
			animating = append(animating, sc)
		}
	}
	if len(animating) == 0 {
		return
	}
	dt = math.Min(math.Max(dt, 0), 0.2)
	sch.ActiveTime += dt

	// Meteors (579-585).
	sch.MeteorCountdown -= dt
	if sch.MeteorCountdown <= 0 && !settings.SaveBattery {
		sch.MeteorCountdown = 20 + sch.rand(animating)*16
		l2r := sch.rand(animating) < 0.5
		for _, sc := range animating {
			sc.Festive.LaunchMeteor(l2r)
		}
	}

	if sch.ActiveTime-sch.lastCheckAt < 1.0 {
		return
	}
	sch.lastCheckAt = sch.ActiveTime

	var live []*Scene
	for _, sc := range animating {
		if !sc.Fullscreen {
			live = append(live, sc)
		}
	}
	if len(live) == 0 {
		return
	}
	for _, sc := range live {
		if sc.Festive.IsCleaning() {
			return
		}
	}

	// The automatic sweep (593-596).
	if settings.AutoClear {
		full := false
		for _, sc := range live {
			if sc.Festive.GroundFullness() >= settings.CleanupThreshold {
				full = true
				break
			}
		}
		if full || sch.ActiveTime-sch.lastSweepAt >= float64(settings.SweepInterval) {
			sch.lastSweepAt = sch.ActiveTime
			for _, sc := range live {
				sc.Festive.Sweep(false)
			}
			return
		}
	}

	// The scheduled flight (597-600, 615-628).
	if sch.ActiveTime-sch.lastFlightAt >= float64(settings.ReindeerInterval) {
		anyReindeer := false
		for _, sc := range live {
			if sc.Festive.HasReindeer() {
				anyReindeer = true
				break
			}
		}
		if !anyReindeer {
			withSanta := settings.SantaWithReindeer
			flight := &Flight{
				LeftToRight:       sch.rand(live) < 0.5,
				WithSanta:         withSanta,
				SantaFlightNumber: sch.SantaFlightCount,
			}
			if withSanta {
				sch.SantaFlightCount++
				dropChance := 0.50 + 0.48*math.Pow(0.74, float64(sch.SantaFlightCount-1))
				flight.SantaDropsGifts = sch.rand(live) < dropChance
				flight.SantaFlightNumber = sch.SantaFlightCount
			}
			launched := false
			for _, sc := range live {
				fl := *flight
				fl.Quiet = launched
				if sc.Festive.Fly(false, false, false, &fl) {
					launched = true
				}
			}
			if launched {
				sch.lastFlightAt = sch.ActiveTime
			}
		}
	}
}

// FlyNow: a forced flight (santa true = 圣诞老人驾临; null-equivalent
// false+override=false = 放飞 following the setting) on every non-paused
// scene.
func (sch *Scheduler) FlyNow(santa bool, forced bool) bool {
	scenes := sch.scenes()
	settings := sch.settings()
	if settings == nil {
		return false
	}
	withSanta := settings.SantaWithReindeer
	if forced {
		withSanta = true
	}
	if santa {
		withSanta = true
	}
	flight := &Flight{
		LeftToRight:       sch.rand(scenes) < 0.5,
		WithSanta:         withSanta,
		SantaFlightNumber: sch.SantaFlightCount,
	}
	if withSanta {
		sch.SantaFlightCount++
		dropChance := 0.50 + 0.48*math.Pow(0.74, float64(sch.SantaFlightCount-1))
		flight.SantaDropsGifts = sch.rand(scenes) < dropChance
		flight.SantaFlightNumber = sch.SantaFlightCount
	}
	launched := false
	for _, sc := range scenes {
		if sc.Paused {
			continue
		}
		fl := *flight
		fl.Quiet = launched
		if sc.Festive.Fly(false, false, forced, &fl) {
			launched = true
		}
	}
	return launched
}

// SweepNow: a forced sweep on every scene that is not paused and not
// cleaning.
func (sch *Scheduler) SweepNow() bool {
	scenes := sch.scenes()
	any := false
	for _, sc := range scenes {
		if sc.Paused {
			continue
		}
		if !sc.Festive.IsCleaning() {
			if sc.Festive.Sweep(true) {
				any = true
			}
		}
	}
	if any {
		sch.lastSweepAt = sch.ActiveTime
	}
	return any
}
