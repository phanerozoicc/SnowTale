package scene

// One monitor's scene: what is where on that monitor, and what happens next.
// Port of scene.js. Coordinates: logical pixels, origin at the monitor's
// bottom-left corner, x to the right, y upwards — the macOS app's scene
// coordinates, so its numbers port unchanged. Time is the scene's own: T
// only advances while the scene runs.
//
// There is no Dock on Linux: the macOS app's "Dock" features are either
// absent (snow on the Dock, the ladder) or live on the bottom edge of the
// monitor, which is the ground pile.

import (
	"math"

	"github.com/zeyu-snowtale/SnowTale/linux/x11/internal/vec"
)

const (
	// MaxDt caps one frame: a hiccup or a resume never advances more.
	MaxDt = 1.0 / 20
	// WindowMinWidth: a smaller window gets no snow on top ...
	WindowMinWidth = 80.0
	// WindowMinHeight: ... but still hides the ground snow behind it.
	WindowMinHeight = 40.0
	// WindowInset: a window's snow pile is this much narrower than the window.
	WindowInset = 6.5
	// BackdropWidth/Height: a window this wide and tall is a "backdrop":
	// occluder only.
	BackdropWidth  = 0.92
	BackdropHeight = 0.85
	// SpaceGrace: windows that move right after a workspace switch do not fling.
	SpaceGrace = 1.0
	// RelaxInterval: piles slump at this rate.
	RelaxInterval = 1.0 / 30
)

// HitRect is an interactive rectangle in scene coordinates (y up).
type HitRect struct {
	X, Y, W, H float64
}

// WinRect is a window rectangle in scene coordinates (y up).
type WinRect struct {
	MinX, MinY, MaxX, MaxY float64
}

// WindowInfo is what the X11 glue last reported about one top-level window,
// front to back order in the list.
type WindowInfo struct {
	ID   int
	Rect WinRect
}

// Window is one tracked window of the scene.
type Window struct {
	ID   int
	Rect WinRect
	Pile *Pile
}

// Mouse is the pointer in scene coordinates, with the move since the last frame.
type Mouse struct {
	X, Y, Dx, Dy float64
	Down, Inside bool
	DownX, DownY float64
}

// Stats: what happened in this scene since it was created.
type Stats struct {
	FlakesToday  int
	SnowmenBuilt int
	PlowTrips    int
}

// FrameRect is a monitor rectangle in X11 global coordinates (y down) —
// the multi-display neighbour logic works in those.
type FrameRect struct {
	X, Y, W, H float64
}

// Scene is one monitor's world.
type Scene struct {
	Index      int
	Width      float64
	Height     float64
	Frame      *FrameRect
	Settings   *Settings
	Fullscreen bool // a fullscreen window covers this monitor
	Paused     bool // nothing moves, nothing is drawn
	T          float64
	Dt         float64
	Mouse      Mouse

	rand *mulberry32

	Flakes    *Sim // the falling-flake simulation (y downwards)
	Ground    *Pile
	Windows   []*Window // front ... back
	Particles *Particles
	Balls     *SnowballSystem
	Festive   *FestiveSystem
	Buddies   *Crew

	Stats          Stats
	flakeLanded    int
	OnStatsChanged func(what string) // called after AddSnowman/AddPlowTrip/landings
	OnSound        func(name string) // called with 'santa' | 'bells'

	dragOwner string // 'buddies' | 'balls' | 'festive' or ""

	lastMouseX, lastMouseY float64
	lastMouseValid         bool
	spaceGraceUntil        float64
	frame                  int
	relaxedAt              float64
	windowInfo             []WindowInfo
	appliedOrder           []int
	lastPollSig            string
	dmg                    *damage
}

// NewScene creates a scene.
func NewScene(index int, width, height float64, settings *Settings, seed uint32) *Scene {
	s := &Scene{
		Index:    index,
		Width:    width,
		Height:   height,
		Settings: settings,
		rand:     newRand(seed),
	}
	s.Ground = NewPile(0, 0, width, settings.GroundPileMax, true)
	s.Ground.OwnerID = ownerGround
	s.Flakes = NewSim(seed ^ 0x5bd1e995)
	s.Particles = NewParticles(s)
	s.Balls = NewSnowballs(s)
	s.Festive = NewFestive(s)
	s.Buddies = NewCrew(s)
	return s
}

// ownerGround is the ground pile's owner id; clumps torn off a pile never
// land back on it.
const ownerGround = -1

// Rand: uniform in 0 ... 1.
func (s *Scene) Rand() float64 { return s.rand.next() }

// Rnd: uniform float in [a, b].
func (s *Scene) Rnd(a, b float64) float64 { return a + (b-a)*s.rand.next() }

// Pick: a random element of the slice.
func (s *Scene) Pick(n int) int { return int(s.rand.next() * float64(n)) }

// ApplySettings: the settings snapshot was replaced — apply what the piles
// depend on.
func (s *Scene) ApplySettings() {
	S := s.Settings
	s.Ground.SetMaxH(S.GroundPileMax)
	for _, win := range s.Windows {
		if win.Pile != nil {
			win.Pile.SetMaxH(S.WindowPileMax)
		}
	}
	s.Festive.SyncSettings()
}

// AddSnowman: the system finished building a snowman.
func (s *Scene) AddSnowman() {
	s.Stats.SnowmenBuilt++
	if s.OnStatsChanged != nil {
		s.OnStatsChanged("snowman")
	}
}

// AddPlowTrip: a plow completed its sweep.
func (s *Scene) AddPlowTrip() {
	s.Stats.PlowTrips++
	if s.OnStatsChanged != nil {
		s.OnStatsChanged("plow")
	}
}

// Sound: a synthesized sound effect is due ('santa' | 'bells' | 'thud').
func (s *Scene) Sound(name string) {
	if !s.Settings.SoundEffects || (name == "bells" && !s.Settings.Jingle) {
		return
	}
	if s.OnSound != nil {
		s.OnSound(name)
	}
}

// Piles: all piles that can carry snow — window piles front ... back, then
// the ground.
func (s *Scene) Piles() []*Pile {
	out := make([]*Pile, 0, len(s.Windows)+1)
	for _, win := range s.Windows {
		if win.Pile != nil {
			out = append(out, win.Pile)
		}
	}
	out = append(out, s.Ground)
	return out
}

// LandingSurface: the first snow a falling thing meets between fromY and
// toY — the pile's base line, not the snow height.
func (s *Scene) LandingSurface(x, fromY, toY float64) *Pile {
	hit := s.pileUnder(x, fromY, toY)
	if hit == nil {
		return nil
	}
	return hit.pile
}

// SnowSurface: the actual snow surface between fromY and toY.
func (s *Scene) SnowSurface(x, fromY, toY float64) (pile *Pile, col int) {
	hit := s.pileUnder(x, fromY, toY)
	if hit == nil {
		return nil, -1
	}
	return hit.pile, hit.col
}

type pileHit struct {
	pile *Pile
	col  int
}

// pileUnder: the frontmost pile with an unoccluded column at x whose base
// line lies in [toY, fromY].
func (s *Scene) pileUnder(x, fromY, toY float64) *pileHit {
	var best *pileHit
	for _, win := range s.Windows {
		pile := win.Pile
		if pile == nil || pile.Width <= 60 {
			continue
		}
		c := pile.ColAt(x)
		if c < 0 || pile.Occ[c] != 0 {
			continue
		}
		if pile.TopY <= fromY && pile.TopY >= toY && (best == nil || pile.TopY > best.pile.TopY) {
			best = &pileHit{pile, c}
		}
	}
	gc := s.Ground.ColAt(x)
	if gc >= 0 && s.Ground.Occ[gc] == 0 && s.Ground.TopY <= fromY && s.Ground.TopY >= toY &&
		(best == nil || s.Ground.TopY > best.pile.TopY) {
		best = &pileHit{s.Ground, gc}
	}
	return best
}

// SurfaceUnder: the pile under the pointer — window pile or ground.
func (s *Scene) SurfaceUnder(x, y float64) *Pile {
	for _, win := range s.Windows {
		r := win.Rect
		if x < r.MinX || x > r.MaxX || y < r.MinY || y > r.MaxY+60 {
			continue
		}
		pile := win.Pile
		if pile != nil {
			c := pile.ColAt(x)
			if c >= 0 && pile.Occ[c] == 0 && y >= pile.TopY-6 && y <= pile.TopY+float64(pile.H[c])+14 {
				return pile
			}
		}
		return nil
	}
	c := s.Ground.ColAt(x)
	if c >= 0 && s.Ground.Occ[c] == 0 && y >= s.Ground.TopY-6 && y <= s.Ground.TopY+float64(s.Ground.H[c])+14 {
		return s.Ground
	}
	return nil
}

// PollWindows: the poller reported a window list. Stacking changes land one
// poll late so a re-raise is never mistaken for a move (scene.js
// pollWindows).
func (s *Scene) PollWindows(poll []WindowInfo) {
	sigOf := func(list []WindowInfo) string {
		out := ""
		for i, w := range list {
			if i > 0 {
				out += ","
			}
			out += itoa(w.ID)
		}
		return out
	}
	pollSig := sigOf(poll)
	appliedSig := ""
	if s.appliedOrder != nil {
		first := true
		for _, id := range s.appliedOrder {
			if !first {
				appliedSig += ","
			}
			appliedSig += itoa(id)
			first = false
		}
	}
	if pollSig == appliedSig {
		ids := make([]int, len(poll))
		for i, w := range poll {
			ids[i] = w.ID
		}
		s.appliedOrder = ids
		s.SyncWindows(poll)
		return
	}
	if pollSig == s.lastPollSig {
		// a repeat of the new order: it is the stable state, wait for the next
		s.lastPollSig = pollSig
		return
	}
	s.lastPollSig = pollSig
	inApplied := func(id int) bool {
		for _, o := range s.appliedOrder {
			if o == id {
				return true
			}
		}
		return false
	}
	var order []int
	for _, w := range poll {
		if inApplied(w.ID) {
			order = append(order, w.ID)
		}
	}
	var prev []int
	for _, w := range s.windowInfo {
		if inApplied(w.ID) {
			prev = append(prev, w.ID)
		}
	}
	if intsEqual(order, prev) {
		return // the ordering of the piled windows did not change at all
	}
	s.appliedOrder = order
	s.SyncWindows(s.windowInfo)
}

func itoa(v int) string {
	if v == 0 {
		return "0"
	}
	neg := v < 0
	if neg {
		v = -v
	}
	var buf [12]byte
	i := len(buf)
	for v > 0 {
		i--
		buf[i] = byte('0' + v%10)
		v /= 10
	}
	if neg {
		i--
		buf[i] = '-'
	}
	return string(buf[i:])
}

func intsEqual(a, b []int) bool {
	if len(a) != len(b) {
		return false
	}
	for i := range a {
		if a[i] != b[i] {
			return false
		}
	}
	return true
}

// SyncWindows applies one window list: piles follow their windows.
func (s *Scene) SyncWindows(list []WindowInfo) {
	s.windowInfo = list
	ids := make([]int, len(list))
	for i, w := range list {
		ids[i] = w.ID
	}
	s.appliedOrder = ids
	s.syncWindows()
}

// ClearAll: "⏸ 暂停" — empty the piles and take the plows, the sleigh, the
// gifts and the balls away.
func (s *Scene) ClearAll() {
	s.Festive.ClearAll()
	s.Balls.RemoveAll()
	for _, win := range s.Windows {
		if win.Pile != nil {
			win.Pile.Clear()
		}
	}
	s.Ground.Clear()
	s.Particles.Clear()
}

func (s *Scene) windowWantsPile(info WindowInfo) bool {
	S := s.Settings
	if s.Fullscreen || !S.SnowOnWindows {
		return false
	}
	w := info.Rect.MaxX - info.Rect.MinX
	h := info.Rect.MaxY - info.Rect.MinY
	if w < WindowMinWidth || h < WindowMinHeight {
		return false
	}
	return !(w >= BackdropWidth*s.Width && h >= BackdropHeight*s.Height)
}

// syncWindows brings s.Windows in line with what was last reported.
func (s *Scene) syncWindows() {
	S := s.Settings
	dt := s.Dt
	if dt <= 0 {
		dt = 1.0 / 30
	}
	spaceSwitching := s.T < s.spaceGraceUntil
	byID := map[int]*Window{}
	for _, win := range s.Windows {
		byID[win.ID] = win
	}
	var kept []*Window
	for _, info := range s.windowInfo {
		win := byID[info.ID]
		if win == nil {
			win = &Window{ID: info.ID}
		} else {
			delete(byID, info.ID)
		}
		rect := info.Rect
		old := win.Rect
		hadOld := win.Pile != nil || old != (WinRect{})
		win.Rect = rect
		wants := s.windowWantsPile(info)
		pile := win.Pile
		if pile != nil && !wants {
			if spaceSwitching {
				s.releasePile(pile, nil, win.ID)
			} else {
				s.releasePile(pile, &pvec{0, 0}, win.ID)
			}
			pile = nil
			win.Pile = nil
		}
		if pile != nil {
			width := math.Max(24, (rect.MaxX-rect.MinX)-2*WindowInset)
			resized := math.Abs(width-pile.Width) > 0.5
			moved := hadOld && (math.Abs(rect.MinX-old.MinX) > 0.3 || math.Abs(rect.MaxY-old.MaxY) > 0.3)
			switch {
			case spaceSwitching:
				pile.Move(rect.MinX+WindowInset, rect.MaxY, width)
			case resized:
				s.releasePile(pile, &pvec{0, 0}, win.ID)
				pile = nil
				win.Pile = nil
			case moved:
				vx := (rect.MinX - old.MinX) / dt
				vy := (rect.MaxY - old.MaxY) / dt
				pile.Move(rect.MinX+WindowInset, rect.MaxY, width)
				s.releasePile(pile, &pvec{vx, vy}, win.ID)
			default:
				pile.Move(rect.MinX+WindowInset, rect.MaxY, width)
			}
		}
		if pile == nil && wants {
			pile = NewPile(rect.MinX+WindowInset, rect.MaxY,
				math.Max(24, (rect.MaxX-rect.MinX)-2*WindowInset),
				S.WindowPileMax, false)
			pile.OwnerID = win.ID
			win.Pile = pile
		}
		kept = append(kept, win)
	}
	for _, win := range byID {
		if win.Pile != nil {
			if spaceSwitching {
				s.releasePile(win.Pile, nil, win.ID)
			} else {
				s.releasePile(win.Pile, &pvec{0, 0}, win.ID)
			}
		}
	}
	s.Windows = kept
	s.ComputeOcclusion()
	s.Festive.SyncWindows()
}

// SetFullscreen: a window is about to be shown fullscreen / was — the
// window piles go, the ground stays.
func (s *Scene) SetFullscreen(fullscreen bool) {
	if fullscreen == s.Fullscreen {
		return
	}
	s.Fullscreen = fullscreen
	if fullscreen {
		for _, win := range s.Windows {
			if win.Pile != nil {
				win.Pile.Clear()
				win.Pile = nil
			}
		}
		s.Balls.EnterFullscreen()
	} else {
		s.Balls.LeaveFullscreen()
		s.syncWindows()
	}
	s.Ground.AllowMoundGrowth = !fullscreen
	s.Ground.ResetCaps()
	s.Festive.SetFullscreen(fullscreen)
	s.Buddies.SetFullscreen(fullscreen)
	s.Invalidate()
}

// releasePile: the snow of a pile goes — the resting balls drop with the
// window's velocity, the snow becomes settling clumps when it moved.
func (s *Scene) releasePile(pile *Pile, vel *pvec, id int) {
	var f pvec
	if vel != nil {
		f = *vel
	}
	fling := pvec{clampf64(f.x*0.5, -900, 900), clampf64(f.y*0.4, -300, 500)}
	s.Balls.DropOnPile(pile, pvec{
		fling.x*0.35 + s.Rnd(-20, 20),
		clampf64(fling.y*0.25, -60, 140) + s.Rnd(10, 45),
	}, true, false)
	if vel != nil {
		s.releaseClumps(pile, &fling, id)
	}
	pile.Clear()
}

func (s *Scene) releaseClumps(pile *Pile, fling *pvec, id int) {
	if fling == nil || pile.Total < 0.5 {
		return
	}
	budget := math.Max(0, float64(s.Settings.MaxClumps-s.Particles.Count()))
	clumps := pile.Release(PileClump{X: fling.x, Y: fling.y}, budget, s.Rand)
	for _, c := range clumps {
		s.Particles.SpawnClump(c.X, c.Y, c.Vx, c.Vy,
			&ClumpOpts{CanSettle: true, HasSettleBelowY: true, SettleBelowY: pile.TopY, HasSource: true, SourceID: id})
	}
}

// ComputeOcclusion: window piles hide behind the windows in front; the
// ground hides behind all of them.
func (s *Scene) ComputeOcclusion() {
	for i, win := range s.Windows {
		if win.Pile == nil {
			continue
		}
		var inFront []OcclusionRect
		for j := 0; j < i; j++ {
			r := s.Windows[j].Rect
			inFront = append(inFront, OcclusionRect{MinX: r.MinX, MinY: r.MinY, MaxX: r.MaxX, MaxY: r.MaxY})
		}
		win.Pile.Occlude(inFront, 1)
	}
	var all []OcclusionRect
	for _, win := range s.Windows {
		r := win.Rect
		all = append(all, OcclusionRect{MinX: r.MinX, MinY: r.MinY, MaxX: r.MaxX, MaxY: r.MaxY})
	}
	s.Ground.Occlude(all, 1)
	s.Balls.RefreshVisibility()
}

// HitRegions: the interactive regions in scene coordinates — empty while
// paused or covered by a fullscreen app.
func (s *Scene) HitRegions() []HitRect {
	if s.Paused || s.Fullscreen {
		return nil
	}
	out := s.Balls.HitRegions(nil)
	out = s.Festive.HitRegions(out)
	out = s.Buddies.HitRegions(out)
	return out
}

// Press: a pointer button went down — the frontmost thing there takes the drag.
func (s *Scene) Press(x, y float64) bool {
	if s.Paused || s.Fullscreen || s.dragOwner != "" {
		return false
	}
	s.Mouse.Down = true
	s.Mouse.DownX = x
	s.Mouse.DownY = y
	switch {
	case s.Buddies.Press(x, y):
		s.dragOwner = "buddies"
	case s.Balls.Press(x, y):
		s.dragOwner = "balls"
	case s.Festive.Press(x, y):
		s.dragOwner = "festive"
	}
	if s.dragOwner == "" {
		s.Mouse.Down = false
		return false
	}
	return true
}

// Drag the grabbed thing.
func (s *Scene) Drag(x, y float64) {
	if s.dragOwner == "" {
		return
	}
	s.Mouse.X = x
	s.Mouse.Y = y
	switch s.dragOwner {
	case "buddies":
		s.Buddies.Drag(x, y)
	case "balls":
		s.Balls.Drag(x, y)
	default:
		s.Festive.Drag(x, y)
	}
}

// Release the grabbed thing.
func (s *Scene) Release(x, y float64) {
	if s.dragOwner == "" {
		return
	}
	s.Mouse.X = x
	s.Mouse.Y = y
	s.Mouse.Down = false
	owner := s.dragOwner
	s.dragOwner = ""
	switch owner {
	case "buddies":
		s.Buddies.Release(x, y)
	case "balls":
		s.Balls.Release(x, y)
	default:
		s.Festive.Release(x, y)
	}
}

// NoteWorkspaceSwitch: windows that move in the next second do so silently.
func (s *Scene) NoteWorkspaceSwitch() {
	s.spaceGraceUntil = s.T + SpaceGrace
}

// SetMouse: the poller read the pointer — scene coordinates and the move
// since the last frame.
func (s *Scene) SetMouse(x, y float64, inside bool) {
	m := &s.Mouse
	if s.lastMouseValid {
		m.Dx = x - s.lastMouseX
		m.Dy = y - s.lastMouseY
	} else {
		m.Dx = 0
		m.Dy = 0
	}
	s.lastMouseX = x
	s.lastMouseY = y
	s.lastMouseValid = true
	m.X = x
	m.Y = y
	m.Inside = inside
}

// flakeLands: true when a flake that moved from fromY to y (scene
// coordinates, y up) landed on the snow.
func (s *Scene) flakeLands(x, fromY, y, size float64) bool {
	pile, col := s.SnowSurface(x, fromY, y)
	if pile == nil {
		return false
	}
	if s.Festive != nil && s.Festive.CleanupGraceUntil > 0 && s.T < s.Festive.CleanupGraceUntil && pile == s.Ground {
		return false
	}
	s.flakeLanded++
	pile.Add(col, size*0.12)
	return true
}

// stepFlakes advances the falling snow: the Sim lives in screen coordinates
// (y down); the scene's are y up.
func (s *Scene) stepFlakes(dt float64) {
	sim := s.Flakes
	if sim == nil {
		return
	}
	h := s.Height
	var landTest func(x, y, prevY float64, i int) bool
	if !s.Fullscreen {
		landTest = func(x, y, prevY float64, i int) bool {
			size := float64(sim.Vis0[i]) / 2.75 // layer size; visual diameter is 2.2×1.25 that
			return s.flakeLands(x, h-prevY, h-y, size)
		}
	}
	sim.Step(dt, landTest)
	if s.flakeLanded > 0 {
		s.Stats.FlakesToday += s.flakeLanded
		if s.OnStatsChanged != nil {
			s.OnStatsChanged("flakes")
		}
		s.flakeLanded = 0
	}
}

// Step advances the scene by dt seconds; called once per frame.
func (s *Scene) Step(dt float64) {
	if s.Paused || !(dt > 0) {
		return
	}
	if dt > MaxDt {
		dt = MaxDt
	}
	s.Dt = dt
	s.T += dt
	s.frame++
	if s.T-s.relaxedAt >= RelaxInterval {
		s.relaxedAt = s.T
		s.Ground.Relax()
		for _, win := range s.Windows {
			if win.Pile != nil {
				win.Pile.Relax()
			}
		}
	}
	s.Festive.StepEarly(dt)
	s.stepFlakes(dt)
	if !s.Fullscreen {
		s.Festive.StepTrees(dt)
		s.Buddies.Step(dt)
		s.Balls.Step(dt)
	}
	s.Particles.Step(dt)
	s.Festive.StepLate(dt)
	s.collectDamage()
}

// Draw draws everything except the falling flakes (the renderer draws
// those, unflipped).
func (s *Scene) Draw(cr *vec.Ctx) {
	if s.Paused {
		return
	}
	fs := s.Fullscreen
	s.Festive.DrawNight(cr)
	if !fs {
		for i := len(s.Windows) - 1; i >= 0; i-- {
			if s.Windows[i].Pile != nil {
				s.Windows[i].Pile.Draw(cr)
			}
		}
		s.Ground.Draw(cr)
	}
	s.Festive.DrawWindowGarlands(cr)
	if !fs {
		s.Festive.DrawTrees(cr)
		s.Particles.DrawClumps(cr)
		s.Balls.Draw(cr)
		s.Festive.DrawGifts(cr)
		s.Buddies.Draw(cr)
	}
	s.Particles.DrawBursts(cr)
	s.Festive.DrawTop(cr)
	if !fs {
		s.Festive.DrawPlows(cr)
	}
}

// SyncFlakes sizes and configures the falling-flake simulation from the
// scene's settings and size. Call it after creating or resizing the scene
// and after ApplySettings. The CrystalChance override, when the caller
// sets it on the Sim directly (the X11 app's flake styles), is left alone.
func (s *Scene) SyncFlakes() {
	S := s.Settings
	sim := s.Flakes
	sim.Resize(int(s.Width), int(s.Height))
	target := int(math.Round(float64(S.EffectiveTargetFlakes) * ScaleForArea(s.Width, s.Height)))
	sim.Configure(SimConfig{
		Intensity: S.Intensity, HasIntensity: true,
		FlakeScale: S.FlakeSizeScale, HasScale: true,
		Wind: S.WindBias, HasWind: true,
		Sway: S.Sway, HasSway: true,
		Prefill: true, HasPrefill: true,
		Count: target, HasCount: true,
	})
}
