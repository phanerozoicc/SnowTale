package scene

import "math"

// Buddy constants (SnowScene+Buddies.swift).
const (
	BuddyKinds     = 6
	buddyBodyScale = 1.24 // SnowScene+Buddies.swift:138
	buddyHitR      = 34.0 // hit circle radius (lines 432-441)
	buddyCountMax  = 3    // per kind
	buddyTotalMax  = 14   // whole computer
)

var (
	buddySpeed     = [6]float64{46, 38, 48, 44, 40, 52} // lines 41-43
	buddyLovesDock = [6]bool{true, true, false, false, false, true}
)

// Buddy is one of the six christmas fellows. (x, y) is the FEET position in
// scene coordinates.
type Buddy struct {
	Kind              int
	X, Y              float64
	Dir               float64
	Speed             float64
	Action            string // 'stroll' | 'idle' | 'throwBall' | 'buildSnowman'
	Timer             float64
	SnowmanCooldown   float64
	TreeCooldown      float64
	SnowmanInteractCd float64
	PeerCooldown      float64
	WallCooldown      float64
	CannonCooldown    float64
	LastThrowT        float64
	MigrateCooldown   float64
	Falling           bool
	Vx, Vy            float64
	HasParachute      bool
	ParachuteT        float64
	ParachuteFloat    *parachuteFloat
	WallSide          int // -1 left, +1 right, 0 none
	WallTimer         float64
	WallClimbDir      float64
	WindowPile        *Pile
	JellyWobbleT      float64
	ReactionIndex     int
	TapCount          int
	LastTapT          float64
	SpinT             float64
	SquashT           float64
	RushingToGift     bool
	GiftTarget        *Gift
	CarryUntil        float64
	CarryStart        float64
	CelebrateStart    float64
	CelebrateUntil    float64
	Prize             *MiniPrize
	Cannon            *Cannon
	CannonActiveUntil float64
	TossAnimT         float64
	WaveT             float64
	HitT              float64
	Hidden            bool
	Dying             bool
	DieT              float64
	BornT             float64
	Pop               bool
	thrown, built     bool
}

type parachuteFloat struct {
	X, Y  float64
	Since float64
	Dx    float64
}

// MiniPrize is the unwrapped mini prize of a gift.
type MiniPrize struct {
	Kind  int
	X, Y  float64
	BornT float64
}

// Cannon is the snowball cannon easter egg.
type Cannon struct {
	X, Y    float64
	Dir     float64
	Aim     float64
	BornT   float64
	FireT   float64
	Fired   bool
	TargetX float64
	TargetY float64
	MuzzleX float64
	MuzzleY float64
	Puff1   bool
	Puff2   bool
}

// Crew is one scene's buddies.
type Crew struct {
	Scene                    *Scene
	List                     []*Buddy
	Dragged                  *Buddy
	dragTargetX, dragTargetY float64
	dragOffX, dragOffY       float64
	dragVelX, dragVelY       float64
	downX, downY             float64
	fullscreen               bool
}

// NewCrew creates the crew of a scene.
func NewCrew(scene *Scene) *Crew {
	return &Crew{Scene: scene}
}

func (c *Crew) initTimers(b *Buddy) {
	s := c.Scene
	offset := s.Rnd(0, 2.8)
	b.Timer = 1.6 + offset
	b.SnowmanCooldown = 5 + 4*offset
	b.TreeCooldown = 2 + offset
	b.SnowmanInteractCd = 3 + offset
	b.PeerCooldown = 5 + offset
	b.WallCooldown = 6
	b.CannonCooldown = 11
	b.LastThrowT = -10
	b.MigrateCooldown = 0
}

func (c *Crew) makeBuddy(kind int) *Buddy {
	s := c.Scene
	return &Buddy{
		Kind:              kind,
		Dir:               1,
		Speed:             buddySpeed[kind] + s.Rnd(-4, 5),
		Action:            "stroll",
		LastThrowT:        -10,
		SpinT:             -1,
		SquashT:           -1,
		CarryUntil:        -1,
		CarryStart:        -1,
		CelebrateStart:    -1,
		CelebrateUntil:    -1,
		CannonActiveUntil: -10,
		TossAnimT:         -10,
		WaveT:             -10,
		HitT:              -10,
		LastTapT:          -10,
		BornT:             s.T,
	}
}

// SpawnSingleBuddy (SnowScene+Buddies.swift:22-60). On Linux there is no
// Dock: the dock lovers use the fallback strip of the macOS code.
func (c *Crew) SpawnSingleBuddy(kind, nth int, animatePop bool) *Buddy {
	s := c.Scene
	W := s.Width
	b := c.makeBuddy(kind)
	c.initTimers(b)
	side := 1.0
	if kind == 0 || kind == 2 || (kind == 4 && nth%2 == 0) {
		side = -1
	}
	if buddyLovesDock[kind] {
		dockL := W * 0.24
		dockW := W * 0.52
		baseFrac := 0.80
		if kind == 0 {
			baseFrac = 0.20
		} else if kind == 5 {
			baseFrac = 0.50
		}
		jitter := float64(nth) * 0.10
		if kind == 1 {
			jitter = float64(nth) * -0.10
		}
		if animatePop {
			jitter += s.Rnd(-0.06, 0.06)
		}
		frac := clampf(baseFrac+jitter, 0.08, 0.92)
		b.X = dockL + dockW*frac
		b.Y = 0
	} else {
		offset := float64(nth) * 34
		if animatePop {
			offset += s.Rnd(0, 22)
		}
		if side < 0 {
			b.X = math.Min(0.42*W, 68+offset)
		} else {
			b.X = math.Max(0.58*W, W-68-offset)
		}
		b.Y = 0
	}
	if nth%2 == 0 {
		b.Dir = -side
	} else {
		b.Dir = side
	}
	b.Pop = animatePop
	b.BornT = s.T
	c.List = append(c.List, b)
	if animatePop {
		s.Particles.SpawnBurst(b.X, b.Y+26, true)
	}
	return b
}

// RemoveSingleBuddy (lines 63-82): animated = a white burst and a 0.22 s
// shrink-and-fade, instant otherwise (migration).
func (c *Crew) RemoveSingleBuddy(buddy *Buddy, animated bool) {
	s := c.Scene
	i := indexOfBuddy(c.List, buddy)
	if i < 0 {
		return
	}
	if c.Dragged == buddy {
		c.Dragged = nil
	}
	if !animated {
		c.List = append(c.List[:i], c.List[i+1:]...)
		return
	}
	s.Particles.SpawnBurst(buddy.X, buddy.Y+22, false)
	buddy.Dying = true
	buddy.DieT = 0
	buddy.Falling = false
	buddy.Vx, buddy.Vy = 0, 0
	buddy.WallSide = 0
}

func indexOfBuddy(list []*Buddy, b *Buddy) int {
	for i, o := range list {
		if o == b {
			return i
		}
	}
	return -1
}

// RemoveAllBuddies: instant, no animation.
func (c *Crew) RemoveAllBuddies() {
	c.List = c.List[:0]
	c.Dragged = nil
}

// SpawnMigratedBuddy (lines 86-107): a buddy that walked in from a side
// neighbour. The macOS original uses this for every edge crossing — the
// walker simply continues on the next display, no burst. The Linux port
// briefly dropped crossers by parachute instead, which made routine edge
// traffic pop explosions at the same corner over and over.
func (c *Crew) SpawnMigratedBuddy(kind int, x, y, dir float64) *Buddy {
	s := c.Scene
	b := c.makeBuddy(kind)
	c.initTimers(b)
	b.X = x
	if dir < 0 {
		b.Dir = -1
	} else {
		b.Dir = 1
	}
	b.WindowPile = nil
	b.MigrateCooldown = s.Rnd(12, 22)
	groundTop := 0.0
	if y > groundTop+34 {
		b.Y = y
		b.Falling = true
		b.Vy = -30
	} else {
		b.Y = math.Max(groundTop, y)
	}
	c.List = append(c.List, b)
	return b
}

// SpawnParachutingBuddy (lines 115-133): drops in from the top with the
// canopy open.
func (c *Crew) SpawnParachutingBuddy(kind int, x float64) *Buddy {
	s := c.Scene
	b := c.makeBuddy(kind)
	c.initTimers(b)
	b.X = clampf(x, 16, s.Width-16)
	b.Y = s.Height - 56
	b.Vy = -35
	b.Falling = true
	b.HasParachute = true
	b.ParachuteT = 0
	b.WindowPile = nil
	b.MigrateCooldown = s.Rnd(12, 22)
	if b.X < s.Width/2 {
		b.Dir = 1
	} else {
		b.Dir = -1
	}
	c.List = append(c.List, b)
	s.Particles.SpawnBurst(b.X, b.Y-10, true)
	return b
}

// CountOfKind counts the living buddies of one kind.
func (c *Crew) CountOfKind(kind int) int {
	n := 0
	for _, b := range c.List {
		if b.Kind == kind && !b.Dying {
			n++
		}
	}
	return n
}

// Travellers (MultiDisplay.swift:812-818): buddies free to leave for
// another display.
func (c *Crew) Travellers(ignoreCooldown bool) []*Buddy {
	var strollers, resting []*Buddy
	for _, b := range c.List {
		if b.Falling || b.Dying || b == c.Dragged || b.WallSide != 0 {
			continue
		}
		if !ignoreCooldown && b.MigrateCooldown > 0 {
			continue
		}
		if b.WindowPile == nil {
			strollers = append(strollers, b)
		} else {
			resting = append(resting, b)
		}
	}
	if len(strollers) > 0 {
		return strollers
	}
	return resting
}

// SetFullscreen (SnowScene.swift:499-554): everything hidden and stilled.
func (c *Crew) SetFullscreen(fullscreen bool) {
	c.fullscreen = fullscreen
	for _, b := range c.List {
		if fullscreen {
			if c.Dragged == b {
				c.Dragged = nil
			}
			c.removeParachute(b, false)
			b.CannonActiveUntil = -10
			b.Cannon = nil
			b.Falling = false
			b.Vx, b.Vy = 0, 0
			b.WallSide = 0
			b.JellyWobbleT = 0
			b.SpinT = -1
			b.SquashT = -1
		}
		b.Hidden = fullscreen
	}
}

// Dodge: a plow sweeps past (x, y) — every nearby buddy jumps
// (SnowScene+Buddies.swift:1206-1217).
func (c *Crew) Dodge(x, y float64) {
	s := c.Scene
	for _, b := range c.List {
		if b.Dying || b.Falling || b == c.Dragged || b.WallSide != 0 {
			continue
		}
		if math.Abs(y-b.Y) < 24 && math.Abs(x-b.X) < 62 {
			b.Vy = 280
			b.Falling = true
			b.WindowPile = nil
			s.Particles.SpawnBurst(b.X, b.Y+18, false)
		}
	}
}

// PileYanked: the window a buddy was strolling on was yanked
// (SnowScene.swift:1547-1553).
func (c *Crew) PileYanked(pile *Pile, minX, width, speed, vx, vy float64) {
	for _, b := range c.List {
		if b.WindowPile != pile || b.Falling || b == c.Dragged {
			continue
		}
		if speed > 260 || b.X < minX+12 || b.X > minX+width-12 {
			b.WindowPile = nil
			b.Falling = true
			b.Vx = clampf(vx*0.25, -220, 220)
			b.Vy = clampf(vy*0.2, 0, 160)
			b.JellyWobbleT = 0.5
		}
	}
}

// HitTest (buddyAt, lines 432-441): radius 34, centre 22 above the feet;
// later-spawned win.
func (c *Crew) HitTest(x, y float64) *Buddy {
	if !c.Scene.Settings.DockBuddyEnabled {
		return nil
	}
	for i := len(c.List) - 1; i >= 0; i-- {
		b := c.List[i]
		if b.Hidden || b.Dying {
			continue
		}
		cx := b.X
		cy := b.Y + 22
		if b.WallSide != 0 {
			if b.WallSide < 0 {
				cx = b.X + 22
			} else {
				cx = b.X - 22
			}
			cy = b.Y
		}
		dx := x - cx
		dy := y - cy
		if dx*dx+dy*dy <= buddyHitR*buddyHitR {
			return b
		}
	}
	return nil
}

// HitRegions appends one input rectangle per hittable buddy.
func (c *Crew) HitRegions(out []HitRect) []HitRect {
	if c.fullscreen || !c.Scene.Settings.DockBuddyEnabled {
		return out
	}
	for _, b := range c.List {
		if b.Hidden || b.Dying {
			continue
		}
		out = append(out, HitRect{X: b.X - 34, Y: b.Y - 12, W: 68, H: 68})
	}
	return out
}

// Press: mouseDown on a buddy (SnowScene.swift:671-688).
func (c *Crew) Press(x, y float64) bool {
	b := c.HitTest(x, y)
	if b == nil {
		return false
	}
	c.removeParachute(b, false)
	b.WallSide = 0
	b.WindowPile = nil
	b.Falling = false
	b.Vx = 0
	b.Vy = 0
	b.JellyWobbleT = 0.50
	b.RushingToGift = false
	b.GiftTarget = nil
	c.Dragged = b
	c.downX = x
	c.downY = y
	c.dragTargetX = x
	c.dragTargetY = y
	c.dragVelX = 0
	c.dragVelY = 0
	c.dragOffX = b.X - x
	c.dragOffY = b.Y - y
	return true
}

// Drag updates the drag target.
func (c *Crew) Drag(x, y float64) {
	if c.Dragged == nil {
		return
	}
	c.dragTargetX = x
	c.dragTargetY = y
}

// Release: mouseUp (SnowScene.swift:806-825) — tap reaction / stick to the
// wall / thrown.
func (c *Crew) Release(x, y float64) {
	s := c.Scene
	b := c.Dragged
	if b == nil {
		return
	}
	c.Dragged = nil
	speed := math.Hypot(c.dragVelX, c.dragVelY)
	moved := math.Hypot(x-c.downX, y-c.downY)
	if moved < 8 && speed < 90 {
		// (a) a tap: snap back to the surface and react.
		surf := c.surfaceFor(b)
		b.X = clampf(b.X, surf.minX, surf.maxX)
		b.Y = surf.topY
		c.triggerReaction(b)
	} else if (b.X <= 68 || b.X >= s.Width-68) && b.Y > 60 {
		// (b) released near a side edge above y 60: sticks to the wall.
		side := 1
		if b.X < s.Width*0.5 {
			side = -1
		}
		c.attachWall(b, side)
	} else {
		// (c) thrown: 62% of the smoothed drag velocity.
		b.WindowPile = nil
		b.Falling = true
		b.Vx = clampf(c.dragVelX*0.62, -950, 950)
		b.Vy = clampf(c.dragVelY*0.62, -550, 880)
		b.JellyWobbleT = 0.58
	}
}

type buddySurface struct {
	pile       *Pile
	minX, maxX float64
	topY       float64
}

// surfaceFor (buddySurfaceBounds, lines 408-430, minus the Dock).
func (c *Crew) surfaceFor(b *Buddy) buddySurface {
	s := c.Scene
	if b.WindowPile != nil {
		alive := false
		for i := range s.Windows {
			if s.Windows[i].Pile == b.WindowPile {
				alive = true
				break
			}
		}
		wp := b.WindowPile
		if alive && wp.Width > 60 {
			return buddySurface{pile: wp, minX: wp.MinX + 16, maxX: wp.MinX + wp.Width - 16, topY: wp.TopY}
		}
		b.WindowPile = nil
		if !b.Falling {
			b.Falling = true
			b.Vy = math.Min(b.Vy, 0)
		}
	}
	return buddySurface{pile: s.Ground, minX: 40, maxX: math.Max(60, s.Width-40), topY: s.Ground.TopY}
}

func (c *Crew) hearts(x, y float64) {
	c.Scene.Particles.SpawnBurst(x, y, true)
}

func (c *Crew) whiteBurst(x, y float64) {
	c.Scene.Particles.SpawnBurst(x, y, false)
}

// triggerReaction (lines 493-531): triple-tap within 2 s fires the firework
// easter egg; otherwise a 3-cycle of jump+spin / squash+spray / hop-and-throw.
func (c *Crew) triggerReaction(b *Buddy) {
	s := c.Scene
	t := s.T
	if t-b.LastTapT < 2.0 {
		b.TapCount++
	} else {
		b.TapCount = 1
	}
	b.LastTapT = t
	if b.TapCount >= 3 {
		b.TapCount = 0
		s.Particles.SpawnFirework(b.X, b.Y+52)
		for _, o := range c.List {
			if o != b && o.Vy <= 1 && !o.Dying {
				o.Vy = 240
				o.Falling = true
				o.WindowPile = nil
			}
			c.hearts(o.X, o.Y+26)
		}
		return
	}
	reaction := b.ReactionIndex
	b.ReactionIndex = (b.ReactionIndex + 1) % 3
	if reaction == 0 {
		if b.Vy <= 1 {
			b.Vy = 260
			b.Falling = true
		}
		b.SpinT = 0
		c.hearts(b.X, b.Y+26)
	} else if reaction == 1 {
		b.SquashT = 0
		c.whiteBurst(b.X, b.Y+14)
		for i := 0; i < 8; i++ {
			s.Particles.SpawnClump(b.X+s.Rnd(-10, 10), b.Y+10,
				s.Rnd(-110, 110), s.Rnd(90, 190), &ClumpOpts{DiscardOnLanding: true})
		}
	} else {
		if b.Vy <= 1 {
			b.Vy = 195
			b.Falling = true
		}
		c.toss(b, b.X+b.Dir*s.Rnd(130, 240))
		c.hearts(b.X, b.Y+28)
	}
}

// toss (buddyTossSnowball, lines 769-787): radius 7-10.5, burst on landing.
func (c *Crew) toss(b *Buddy, towardX float64) {
	s := c.Scene
	if !s.Settings.SnowballsEnabled {
		return
	}
	dir := 1.0
	if towardX < b.X {
		dir = -1
	}
	s.Balls.Toss(b.X+dir*14, b.Y+18,
		dir*s.Rnd(150, 240), s.Rnd(190, 270), s.Rnd(7, 10.5), true, b)
	b.TossAnimT = s.T
}

// ----- gifts (Appendix A) -----

func giftResting(g *Gift) bool {
	return g != nil && !g.Claimed && g.Resting
}

// scanGifts: scan and resolve Santa's dropped gifts
// (SnowScene+Buddies.swift:1301-1403).
func (c *Crew) scanGifts(b *Buddy, surf buddySurface) {
	s := c.Scene
	festive := s.Festive
	if festive == nil || len(festive.Gifts) == 0 {
		return
	}
	g := b.GiftTarget
	if g != nil && (indexOfGift(festive.Gifts, g) < 0 || !giftResting(g)) {
		g = nil
		b.GiftTarget = nil
	}
	if g == nil {
		for i := len(festive.Gifts) - 1; i >= 0; i-- {
			cd := festive.Gifts[i]
			if !giftResting(cd) {
				continue
			}
			if math.Abs(cd.Y-b.Y) >= 44 || math.Abs(cd.X-b.X) >= 360 {
				continue
			}
			if cd.X < surf.minX-28 || cd.X > surf.maxX+28 {
				continue
			}
			g = cd
			break
		}
		if g == nil {
			b.RushingToGift = false
			return
		}
		b.GiftTarget = g
	}
	dx := g.X - b.X
	atEdge := (b.X <= surf.minX+0.5 && dx < 0) || (b.X >= surf.maxX-0.5 && dx > 0)
	if math.Abs(dx) < 34 || (atEdge && math.Abs(dx) < 75) {
		c.resolveGift(b, g, surf)
	} else {
		b.Action = "stroll"
		b.RushingToGift = true
		if math.Abs(dx) > 2 {
			if dx > 0 {
				b.Dir = 1
			} else {
				b.Dir = -1
			}
		}
	}
}

func (c *Crew) resolveGift(b *Buddy, g *Gift, surf buddySurface) {
	s := c.Scene
	festive := s.Festive
	t := s.T
	b.GiftTarget = nil
	b.RushingToGift = false
	// 1. A nearby tree that still accepts gifts of this wave, with 80%.
	var tree *Tree
	for _, tr := range festive.Trees {
		if math.Abs(tr.X-g.X) < 420 && math.Abs(tr.Y-g.Y) < 80 {
			if festive.canTreeAcceptGift(tr, g.WaveID) {
				tree = tr
				break
			}
		}
	}
	if tree != nil && s.Rand() < 0.80 {
		festive.giftHangOnTree(g, tree)
		b.Action = "stroll"
		b.Timer = 0.6
		b.Vy = 165
		b.Falling = true
		c.hearts(b.X, b.Y+26)
		return
	}
	roll := s.Rand()
	// 2. A snowman nearby, roll < 0.38: the gift flies onto it.
	var sm *Snowman
	if s.Settings.SnowballsEnabled {
		for _, m := range s.Balls.Snowmen() {
			if math.Abs(m.X-g.X) < 280 && math.Abs(m.Y-g.Y) < 70 {
				sm = m
				break
			}
		}
	}
	if sm != nil && roll < 0.38 {
		festive.giftToSnowman(g, sm)
		sm.Bob(s)
		sm.Rock(s)
		b.Action = "stroll"
		b.Timer = 0.8
		b.Vy = 160
		b.Falling = true
		return
	}
	if roll < 0.70 {
		// 3. Balanced on the head: two bounces with a mirror flip, then it bursts.
		festive.giftCarried(g)
		b.CarryStart = t
		b.CarryUntil = t + 0.85
		b.Action = "stroll"
		b.Timer = 0.9
		return
	}
	// 4. Unwrapped: the box pops, a mini prize rises and wiggles.
	style := int(s.Rnd(0, 3.999))
	if res := festive.giftUnwrap(g, b.X, b.Y); res >= 0 {
		style = res
	}
	b.Prize = &MiniPrize{Kind: int(clampf(float64(style), 0, 3)), X: g.X, Y: g.Y, BornT: t}
	if g.X >= b.X {
		b.Dir = 1
	} else {
		b.Dir = -1
	}
	b.Action = "idle"
	b.Timer = 1.65
	b.WaveT = t
	b.CelebrateStart = t
	b.CelebrateUntil = t + 1.65
	c.hearts(b.X, b.Y+30)
}

// ----- the cannon (Appendix B) -----

func (c *Crew) maybeStartCannon(b *Buddy) {
	s := c.Scene
	if b.Action != "stroll" || b.CannonCooldown > 0 || b.RushingToGift ||
		!s.Settings.SnowballsEnabled || b.Cannon != nil {
		return
	}
	if s.Rand() >= 0.025 {
		return
	}
	type target struct{ x, y float64 }
	var targets []target
	festive := s.Festive
	if festive != nil && s.Settings.ChristmasTreesEnabled {
		for _, tr := range festive.Trees {
			scale := tr.CurrentScale
			if scale == 0 {
				scale = 1
			}
			d := math.Abs(tr.X - b.X)
			if d >= 75 && d <= 560 {
				targets = append(targets, target{tr.X, tr.Y + 34*scale})
			}
		}
	}
	for _, m := range s.Balls.Snowmen() {
		d := math.Abs(m.X - b.X)
		if d >= 75 && d <= 560 {
			targets = append(targets, target{m.X, m.Y + 12})
		}
	}
	for _, o := range c.List {
		if o == b || o.Dying {
			continue
		}
		d := math.Abs(o.X - b.X)
		if d >= 75 && d <= 560 {
			targets = append(targets, target{o.X, o.Y + 18})
		}
	}
	if len(targets) == 0 {
		return
	}
	tgt := targets[int(s.Rand()*float64(len(targets)))%len(targets)]
	if tgt.x >= b.X {
		b.Dir = 1
	} else {
		b.Dir = -1
	}
	b.CannonCooldown = s.Rnd(16, 26)
	b.Action = "idle"
	b.Timer = 2.8
	cx := b.X + b.Dir*26
	rawDx := math.Max(60, math.Abs(tgt.x-cx))
	rawDy := tgt.y - (b.Y + 16)
	aim := clampf(math.Atan2(rawDy+rawDx*0.42, rawDx), 0.34, 0.70)
	bornT := s.T
	b.Cannon = &Cannon{
		X: cx, Y: b.Y, Dir: b.Dir, Aim: aim,
		BornT: bornT, FireT: bornT + 0.50,
		TargetX: tgt.x, TargetY: tgt.y,
	}
	b.CannonActiveUntil = bornT + 2.04
}

// fireCannon: recoil, muzzle burst and smoke, the projectile.
func (c *Crew) fireCannon(b *Buddy) {
	s := c.Scene
	cn := b.Cannon
	cn.Fired = true
	mx := cn.X + cn.Dir*math.Cos(cn.Aim)*22
	my := cn.Y + 11 + math.Sin(cn.Aim)*22
	cn.MuzzleX = mx
	cn.MuzzleY = my
	c.whiteBurst(mx, my)
	for i := 0; i < 8; i++ {
		s.Particles.SpawnClump(mx, my, cn.Dir*s.Rnd(70, 160), s.Rnd(40, 130),
			&ClumpOpts{DiscardOnLanding: true})
	}
	dx := cn.TargetX - mx
	dy := cn.TargetY - my
	flightT := clampf(math.Abs(dx)/480+0.28, 0.55, 0.95)
	vx := dx / flightT
	vy := (dy + 0.5*s.Settings.Gravity*flightT*flightT) / flightT
	s.Balls.Toss(mx, my, vx, vy, 10.5, true, b)
}

// cannonPuff: one smoke puff (circles of rnd(3.2, 5.2) drifting up, alpha 0.55).
func (c *Crew) cannonPuff(cn *Cannon) {
	s := c.Scene
	s.Particles.SpawnClump(cn.MuzzleX, cn.MuzzleY, cn.Dir*s.Rnd(8, 22), s.Rnd(18, 36),
		&ClumpOpts{Size: s.Rnd(3.2, 5.2), HasSize: true, Alpha: 0.55, HasAlpha: true, DiscardOnLanding: true})
}

// ----- walls (§3.6) -----

// attachWall (lines 974-991): feet against the wall, body rotated -90 deg.
func (c *Crew) attachWall(b *Buddy, side int) {
	s := c.Scene
	c.removeParachute(b, false)
	b.WallSide = side
	if side < 0 {
		b.X = 2
	} else {
		b.X = s.Width - 2
	}
	b.Y = clampf(b.Y, 90, s.Height-95)
	if side < 0 {
		b.Dir = 1
	} else {
		b.Dir = -1
	}
	b.WallTimer = s.Rnd(5.5, 9.5)
	if s.Rand() < 0.5 {
		b.WallClimbDir = 1
	} else {
		b.WallClimbDir = -1
	}
	b.Falling = false
	b.Vx, b.Vy = 0, 0
	b.JellyWobbleT = 0.55
	b.WindowPile = nil
	if side < 0 {
		c.hearts(16, b.Y)
	} else {
		c.hearts(s.Width-16, b.Y)
	}
}

func (c *Crew) stepWall(b *Buddy, dt float64) {
	s := c.Scene
	b.WallTimer -= dt
	b.Y += b.WallClimbDir * 20 * dt
	if b.Y <= 90 {
		b.Y = 90
		b.WallClimbDir = 1
	} else if b.Y >= s.Height-95 {
		b.Y = s.Height - 95
		b.WallClimbDir = -1
	}
	if b.WallTimer <= 0 {
		pushDir := 1.0
		if b.WallSide >= 0 {
			pushDir = -1
		}
		b.WallSide = 0
		b.X += pushDir * 14
		b.Vx = pushDir * s.Rnd(105, 175)
		b.Vy = s.Rnd(115, 190)
		b.Falling = true
		b.WallCooldown = s.Rnd(14, 24)
		b.JellyWobbleT = 0.48
	}
}

// ----- parachute (§4.6) -----

func (c *Crew) removeParachute(b *Buddy, floatAway bool) {
	if !b.HasParachute {
		return
	}
	b.HasParachute = false
	if floatAway {
		s := c.Scene
		b.ParachuteFloat = &parachuteFloat{
			X: b.X, Y: b.Y,
			Since: s.T,
			Dx:    s.Settings.WindBias*28 + s.Rnd(-14, 14),
		}
	}
}

// ----- flight (§4.5) -----

func (c *Crew) stepFalling(b *Buddy, dt float64) {
	s := c.Scene
	W := s.Width
	H := s.Height
	prevY := b.Y
	b.X += b.Vx * dt
	b.Vx *= math.Pow(0.985, dt*60) // horizontal drag, per frame@60Hz
	if b.Y > H-52 && b.Vy > 0 {
		// The ceiling, restitution 0.45.
		b.Y = H - 52
		b.Vy = -b.Vy * 0.45
		b.JellyWobbleT = 0.42
	}
	if b.Y > 75 && ((b.X <= 18 && b.Vx < -35) || (b.X >= W-18 && b.Vx > 35)) {
		side := 1
		if b.X < W*0.5 {
			side = -1
		}
		c.attachWall(b, side)
		return
	}
	if b.X < 16 {
		b.X = 16
		b.Vx = math.Abs(b.Vx) * 0.45
	} else if b.X > W-16 {
		b.X = W - 16
		b.Vx = -math.Abs(b.Vx) * 0.45
	}
	surf := c.surfaceFor(b)
	if !b.HasParachute && b.Vy < -75 && b.Y > surf.topY+150 {
		b.HasParachute = true
		b.ParachuteT = 0
	}
	if b.HasParachute {
		b.Vy += (-72 - b.Vy) * math.Min(1, dt*6.5)
		b.Vx += (s.Settings.WindBias*44 - b.Vx*0.85) * dt
	} else {
		b.Vy -= s.Settings.Gravity * dt
		if math.Abs(b.Vx) > 25 {
			if b.Vx > 0 {
				b.Dir = 1
			} else {
				b.Dir = -1
			}
		}
	}
	b.Y += b.Vy * dt

	// Landing, only while moving down (lines 1144-1171).
	if b.Vy < 0 {
		landedY := math.Inf(-1)
		var landedPile *Pile
		landed := false
		for i := range s.Windows {
			wp := s.Windows[i].Pile
			if wp == nil || wp.Width <= 60 {
				continue
			}
			if b.X < wp.MinX+16 || b.X > wp.MinX+wp.Width-16 {
				continue
			}
			col := wp.ColAt(b.X)
			if col >= 0 && wp.Occ[col] != 0 {
				continue
			}
			if prevY >= wp.TopY-4 && b.Y <= wp.TopY {
				landedY = wp.TopY
				landedPile = wp
				landed = true
				break
			}
		}
		if !landed && b.Y <= s.Ground.TopY {
			landedY = s.Ground.TopY
			landedPile = nil
			landed = true
		}
		if landed {
			b.Y = landedY
			b.Vx = 0
			b.Vy = 0
			b.Falling = false
			b.WindowPile = landedPile
			b.JellyWobbleT = 0.55
			c.removeParachute(b, true)
		}
	}
	if b.Y < -40 {
		// The safety net (1180-1186): nobody is ever lost below the monitor.
		b.Y = surf.topY
		b.Vx = 0
		b.Vy = 0
		b.Falling = false
		b.WindowPile = nil
		c.removeParachute(b, false)
	}
}

// ----- interactions (§7) -----

func (c *Crew) scanInteractions(b *Buddy, surf buddySurface) {
	s := c.Scene
	t := s.T
	festive := s.Festive

	// Mouse-proximity throw (1222-1225).
	if s.Settings.SnowballsEnabled && t-b.LastThrowT > 4.5 {
		m := &s.Mouse
		if m.Inside {
			mdx := math.Abs(m.X - b.X)
			if mdx < 135 && math.Abs(m.Y-b.Y) < 85 && mdx > 28 {
				b.LastThrowT = t
				c.toss(b, m.X)
			}
		}
	}

	// Trees (1247-1261): a hop and a tap.
	if s.Settings.ChristmasTreesEnabled && b.TreeCooldown <= 0 && festive != nil {
		for _, tr := range festive.Trees {
			if math.Abs(tr.X-b.X) < 30 && math.Abs(tr.Y-b.Y) < 35 {
				b.TreeCooldown = s.Rnd(9, 15)
				if tr.X >= b.X {
					b.Dir = 1
				} else {
					b.Dir = -1
				}
				b.Vy = 150
				b.Falling = true
				festive.TapTree(tr)
				break
			}
		}
	}

	// Snowmen (1265-1279): greeting hop, the snowman bobs and rocks.
	if s.Settings.SnowballsEnabled && b.SnowmanInteractCd <= 0 {
		for _, sm := range s.Balls.Snowmen() {
			if math.Abs(sm.X-b.X) < 34 && math.Abs(sm.Y-b.Y) < 42 {
				b.SnowmanInteractCd = s.Rnd(10, 16)
				if sm.X >= b.X {
					b.Dir = 1
				} else {
					b.Dir = -1
				}
				b.Vy = 170
				b.Falling = true
				c.hearts((b.X+sm.X)/2, (b.Y+sm.Y)/2+34)
				sm.Bob(s)
				sm.Rock(s)
				break
			}
		}
	}

	// Peer greeting (1283-1297).
	if b.PeerCooldown <= 0 {
		for _, o := range c.List {
			if o == b || o.Dying || o.Falling || o == c.Dragged || o.WallSide != 0 {
				continue
			}
			if o.PeerCooldown > 0 {
				continue
			}
			if math.Abs(o.Y-b.Y) < 25 && math.Abs(o.X-b.X) < 32 {
				cd := s.Rnd(10, 16)
				b.PeerCooldown = cd
				o.PeerCooldown = s.Rnd(10, 16)
				if o.X >= b.X {
					b.Dir = 1
				} else {
					b.Dir = -1
				}
				if b.X >= o.X {
					o.Dir = 1
				} else {
					o.Dir = -1
				}
				c.hearts((b.X+o.X)/2, (b.Y+o.Y)/2+32)
				if s.Settings.SnowballsEnabled && s.Rand() < 0.5 {
					c.toss(b, o.X+b.Dir*80)
				} else {
					if b.Vy <= 1 {
						b.Vy = 140
						b.Falling = true
					}
					if o.Vy <= 1 {
						o.Vy = 140
						o.Falling = true
					}
				}
				break
			}
		}
	}

	// Santa's gifts (Appendix A).
	c.scanGifts(b, surf)

	// Hit by a cannon ball (SnowScene.swift:1214-1219).
	if t-b.HitT > 0.7 {
		for _, ball := range s.Balls.List {
			if ball.Shooter == nil || ball.Shooter == b || !ball.Falling {
				continue
			}
			if math.Abs(ball.X-b.X) < 22 && math.Abs(ball.Y-(b.Y+18)) < 26 {
				b.HitT = t
				b.Vy = 200
				b.Falling = true
				b.WindowPile = nil
				c.whiteBurst(b.X, b.Y+18)
				break
			}
		}
	}
}

// buildSnowman (§7, lines 1524-1552).
func (c *Crew) buildSnowman(b *Buddy, surf buddySurface) {
	s := c.Scene
	pile := surf.pile
	if pile == nil {
		return
	}
	bx := clampf(b.X+b.Dir*24, surf.minX+20, surf.maxX-20)
	radii := [3]float64{19, 14, 10} // no Dock pile on Linux: always the large set
	s.Balls.BuildSnowman(pile, bx, radii)
	c.hearts(bx, pile.TopY+34)
}

// Step: the per-frame state machine (stepBuddies, lines 993-1563).
func (c *Crew) Step(dt float64) {
	s := c.Scene
	t := s.T
	if dt <= 0 {
		return
	}

	// The dragged buddy follows the pointer exactly (lines 1002-1027).
	dragged := c.Dragged
	if dragged != nil && indexOfBuddy(c.List, dragged) >= 0 {
		tx := c.dragTargetX + c.dragOffX
		ty := c.dragTargetY + c.dragOffY
		blend := 1 - math.Pow(0.72, dt*60)
		c.dragVelX += ((tx-dragged.X)/dt - c.dragVelX) * blend
		c.dragVelY += ((ty-dragged.Y)/dt - c.dragVelY) * blend
		dragged.X = tx
		dragged.Y = ty
		dragged.JellyWobbleT = math.Max(0, dragged.JellyWobbleT-dt)
	}

	for i := len(c.List) - 1; i >= 0; i-- {
		b := c.List[i]

		if b.Dying {
			b.DieT += dt
			if b.DieT >= 0.22 {
				if c.Dragged == b {
					c.Dragged = nil
				}
				c.List = append(c.List[:i], c.List[i+1:]...)
			}
			continue
		}

		// Cooldowns tick every frame (1227-1235).
		b.SnowmanCooldown -= dt
		b.TreeCooldown -= dt
		b.SnowmanInteractCd -= dt
		b.PeerCooldown -= dt
		b.WallCooldown -= dt
		b.CannonCooldown -= dt
		b.MigrateCooldown -= dt
		if b.JellyWobbleT > 0 {
			b.JellyWobbleT = math.Max(0, b.JellyWobbleT-dt)
		}
		if b.SpinT >= 0 {
			b.SpinT += dt
			if b.SpinT > 0.46 {
				b.SpinT = -1
			}
		}
		if b.SquashT >= 0 {
			b.SquashT += dt
			if b.SquashT > 0.28 {
				b.SquashT = -1
			}
		}
		if b.HasParachute {
			b.ParachuteT += dt
		}

		// The carried gift bursts into hearts after 0.85 s on the head.
		if b.CarryUntil > 0 && t >= b.CarryUntil {
			c.hearts(b.X, b.Y+40)
			b.CarryUntil = -1
			b.CarryStart = -1
		}

		// The mini prize wiggles 1.1 s, then fades out by 1.45 s.
		if b.Prize != nil && t-b.Prize.BornT > 1.45 {
			b.Prize = nil
		}

		// The cannon timeline: fire at +0.50 s, smoke puffs after, gone at +2.04 s.
		if b.Cannon != nil {
			cn := b.Cannon
			if !cn.Fired && t >= cn.FireT {
				c.fireCannon(b)
			}
			if cn.Fired {
				if !cn.Puff1 && t >= cn.FireT+0.55 {
					cn.Puff1 = true
					c.cannonPuff(cn)
				}
				if !cn.Puff2 && t >= cn.FireT+0.65 {
					cn.Puff2 = true
					c.cannonPuff(cn)
				}
			}
			if t >= cn.BornT+2.04 {
				b.Cannon = nil
			}
		}

		if b == dragged {
			continue
		}

		if b.WallSide != 0 {
			c.stepWall(b, dt)
			continue
		}

		if b.Falling {
			c.stepFalling(b, dt)
			if b.Falling {
				continue
			}
		}

		surf := c.surfaceFor(b)
		if b.Falling {
			continue
		}

		// Pinned to the strip (1195-1196).
		b.Y = surf.topY
		b.X = clampf(b.X, surf.minX, surf.maxX)

		if t < b.CannonActiveUntil {
			b.Timer -= dt
			continue
		}

		c.scanInteractions(b, surf)
		c.maybeStartCannon(b)

		// Turning at the strip's ends (1430-1476).
		if !b.RushingToGift && b.WindowPile == nil && b.WallCooldown <= 0 {
			atScreenEdge := b.X <= 34 || b.X >= s.Width-34
			if (b.X <= surf.minX+0.5 || b.X >= surf.maxX-0.5) && atScreenEdge && s.Rand() < 0.45 {
				b.Y = 84
				side := 1
				if b.X < s.Width*0.5 {
					side = -1
				}
				c.attachWall(b, side)
				b.WallClimbDir = 1
				continue
			}
		}
		if b.X <= surf.minX+0.5 && b.Dir < 0 {
			b.Dir = 1
		} else if b.X >= surf.maxX-0.5 && b.Dir > 0 {
			b.Dir = -1
		}

		// The state machine (1426-1558).
		b.Timer -= dt
		switch b.Action {
		case "stroll":
			speed := b.Speed
			if b.RushingToGift {
				speed = math.Max(92, speed*1.9)
			}
			b.X += b.Dir * speed * dt
			if b.Timer <= 0 && !b.RushingToGift {
				r := s.Rand()
				if r < 0.30 && s.Settings.SnowballsEnabled {
					b.Action = "throwBall"
					b.Timer = 0.8
					b.thrown = false
				} else if r < 0.44 && s.Settings.SnowballsEnabled && b.SnowmanCooldown <= 0 {
					b.Action = "buildSnowman"
					b.Timer = 1.0
					b.built = false
					b.SnowmanCooldown = 34
				} else {
					b.Action = "idle"
					b.Timer = s.Rnd(1.0, 2.2)
				}
			}
		case "idle":
			if b.Timer <= 0 {
				if s.Rand() < 0.5 {
					b.Dir = -b.Dir
				}
				b.Action = "stroll"
				b.Speed = s.Rnd(36, 58)
				b.Timer = s.Rnd(2.5, 5.5)
			}
		case "throwBall":
			if !b.thrown && b.Timer <= 0.45 {
				b.thrown = true
				c.toss(b, b.X+b.Dir*s.Rnd(100, 210))
			}
			if b.Timer <= 0 {
				b.Action = "stroll"
				b.Timer = s.Rnd(2.5, 4.5)
			}
		case "buildSnowman":
			if !b.built && b.Timer <= 0.4 {
				b.built = true
				c.buildSnowman(b, surf)
			}
			if b.Timer <= 0 {
				b.Action = "stroll"
				b.Timer = s.Rnd(3.0, 5.5)
			}
		}

		// Snow kicked up while walking (1483-1486): every 16 frames of the 60 fps clock.
		if b.Action == "stroll" && surf.pile != nil {
			if int(math.Floor(t*60))%16 == 0 {
				col := surf.pile.ColAt(b.X)
				if col >= 0 && surf.pile.H[col] > 4 {
					s.Particles.SpawnClump(b.X-b.Dir*6, b.Y+3,
						-b.Dir*s.Rnd(20, 45), s.Rnd(30, 65), &ClumpOpts{DiscardOnLanding: true})
				}
			}
		}
	}
}

// ----- poses and drawing (in buddies_draw.go) -----

// indexOfGift finds a gift in the list.
func indexOfGift(list []*Gift, g *Gift) int {
	for i, o := range list {
		if o == g {
			return i
		}
	}
	return -1
}
