package scene

import (
	"math"
	"sort"

	"github.com/zeyu-snowtale/SnowTale/linux/x11/internal/paint"
	"github.com/zeyu-snowtale/SnowTale/linux/x11/internal/vec"
)

// Snowball constants: the mouse part of SnowScene.swift (§3 of snow.md).
const (
	ballStartR = 3.0  // Cfg.ballStartRadius
	ballMaxR   = 28.0 // Cfg.ballMaxRadius
)

// Ball is one snowball; (x, y) is its CENTRE. Resting on a pile it sits at
// topY + r - 1.5.
type Ball struct {
	X, Y, R     float64
	Vx, Vy      float64
	Pile        *Pile
	Below       *Ball
	Falling     bool
	Dragging    bool
	Hidden      bool
	SlideVx     float64
	DropStartY  float64
	BurstOnLand bool
	Decor       bool // snowman head
	DecorArms   bool // snowman middle tier
	Shooter     *Buddy
	SpeckRot    float64
	Born        float64
	BobUntil    float64
	RockUntil   float64
	RockDir     float64
	PopT        float64
	HasPopT     bool
}

// SnowballSystem: rolling, dragging, throwing and stacking.
type SnowballSystem struct {
	Scene    *Scene
	List     []*Ball
	Active   *Ball
	Dragged  *Ball
	dragOffX float64
	dragOffY float64
	dragVelX float64
	dragVelY float64
}

// NewSnowballs creates the snowball system of a scene.
func NewSnowballs(scene *Scene) *SnowballSystem {
	return &SnowballSystem{Scene: scene}
}

// Count returns the number of balls.
func (sbs *SnowballSystem) Count() int { return len(sbs.List) }

// StackFrom returns every ball of b's stack, bottom first.
func (sbs *SnowballSystem) StackFrom(b *Ball) []*Ball {
	var out []*Ball
	cur := sbs.baseOf(b)
	for cur != nil {
		out = append(out, cur)
		cur = sbs.above(cur)
	}
	return out
}

func (sbs *SnowballSystem) baseOf(b *Ball) *Ball {
	cur := b
	for cur != nil && cur.Below != nil {
		cur = cur.Below
	}
	return cur
}

func (sbs *SnowballSystem) above(b *Ball) *Ball {
	for _, o := range sbs.List {
		if o.Below == b {
			return o
		}
	}
	return nil
}

func (sbs *SnowballSystem) isStackTop(b *Ball) bool {
	return sbs.above(b) == nil
}

// Snowman is a resting, decorated base with its two tiers.
type Snowman struct {
	X, Y, R float64
	Balls   [3]*Ball
	base    *Ball
}

// Bob makes the snowman bob.
func (sm *Snowman) Bob(scene *Scene) { sm.base.BobUntil = scene.T + 1.2 }

// Rock makes the snowman rock.
func (sm *Snowman) Rock(scene *Scene) {
	sm.base.RockUntil = scene.T + 1.0
	if sm.base.RockDir == 0 {
		sm.base.RockDir = 1
	}
	sm.base.RockDir = -sm.base.RockDir
}

// Snowmen returns the snowmen of the scene.
func (sbs *SnowballSystem) Snowmen() []*Snowman {
	var out []*Snowman
	for _, base := range sbs.List {
		if base.Falling || base.Dragging || base.Hidden || base.Decor || base.Below != nil {
			continue
		}
		body := sbs.above(base)
		if body == nil {
			continue
		}
		head := sbs.above(body)
		if head == nil || !head.Decor {
			continue
		}
		out = append(out, &Snowman{
			X: head.X, Y: head.Y, R: head.R,
			Balls: [3]*Ball{base, body, head},
			base:  base,
		})
	}
	return out
}

// HitTest: the ball the pointer is over (SnowScene.swift:647) — resting or
// stacked, visible, within r+2 of its centre, highest y wins.
func (sbs *SnowballSystem) HitTest(x, y float64) *Ball {
	var best *Ball
	for _, b := range sbs.List {
		if b.Falling || b.Hidden {
			continue
		}
		dx := x - b.X
		dy := y - b.Y
		if dx*dx+dy*dy > (b.R+2)*(b.R+2) {
			continue
		}
		if best == nil || b.Y > best.Y {
			best = b
		}
	}
	return best
}

// HitRegions appends one input rectangle per hittable ball.
func (sbs *SnowballSystem) HitRegions(out []HitRect) []HitRect {
	if !sbs.Scene.Settings.SnowballsEnabled {
		return out
	}
	for _, b := range sbs.List {
		if b.Falling || b.Hidden {
			continue
		}
		pad := 4.0
		out = append(out, HitRect{X: b.X - b.R - pad, Y: b.Y - b.R - pad, W: 2 * (b.R + pad), H: 2 * (b.R + pad)})
	}
	return out
}

// Press on or near a ball (mouseDown, SnowScene.swift:671-738): a snowman
// moves as a whole, a lone or upper ball comes apart from what sits on it.
func (sbs *SnowballSystem) Press(x, y float64) bool {
	if !sbs.Scene.Settings.SnowballsEnabled {
		return false
	}
	b := sbs.HitTest(x, y)
	if b == nil {
		return false
	}
	hasAbove := sbs.above(b) != nil
	if b.Below == nil && hasAbove {
		// Grabbing the base of a snowman: the whole snowman is dragged.
		for _, tier := range sbs.StackFrom(b) {
			tier.Pile = nil
			tier.Dragging = false
		}
		b.Dragging = true
		b.Pile = nil
	} else {
		// A lone or upper ball: everything above it drops off.
		above := sbs.above(b)
		for above != nil {
			next := sbs.above(above)
			sbs.drop(above, pvec{sbs.Scene.Rnd(-50, 50), sbs.Scene.Rnd(40, 100)}, false, false)
			above = next
		}
		sbs.removeDecor(sbs.baseOf(b))
		b.Below = nil
		b.Dragging = true
		b.Pile = nil
	}
	sbs.Dragged = b
	sbs.Active = nil
	sbs.dragOffX = b.X - x
	sbs.dragOffY = b.Y - y
	sbs.dragVelX = 0
	sbs.dragVelY = 0
	return true
}

// Drag (stepDrag, SnowScene.swift:846-860): the ball follows the pointer,
// its speed is smoothed.
func (sbs *SnowballSystem) Drag(x, y float64) {
	b := sbs.Dragged
	if b == nil {
		return
	}
	tx := x + sbs.dragOffX
	ty := y + sbs.dragOffY
	dt := sbs.Scene.Dt
	if dt <= 0 {
		dt = 1.0 / 60
	}
	vx := (tx - b.X) / dt
	vy := (ty - b.Y) / dt
	blend := 1 - math.Pow(0.7, dt*60)
	sbs.dragVelX = sbs.dragVelX*(1-blend) + vx*blend
	sbs.dragVelY = sbs.dragVelY*(1-blend) + vy*blend
	moved := tx - b.X
	b.X = tx
	b.Y = ty
	b.SpeckRot -= moved / b.R
	// Stacked tiers follow the base.
	under := b
	cur := sbs.above(b)
	for cur != nil {
		cur.X = under.X
		cur.Y = under.Y + under.R + cur.R*0.82
		under = cur
		cur = sbs.above(cur)
	}
}

// Release (mouseUp, SnowScene.swift:752-844): stack or throw.
func (sbs *SnowballSystem) Release(x, y float64) {
	b := sbs.Dragged
	if b == nil {
		return
	}
	b.Dragging = false
	sbs.Dragged = nil
	if sbs.isStackTop(b) && b.Below == nil {
		target := sbs.stackTarget(b)
		if target != nil {
			sbs.stack(b, target)
			return
		}
	}
	sbs.drop(b, pvec{
		clampf(sbs.dragVelX*0.5, -600, 600),
		clampf(sbs.dragVelY*0.5, -400, 400),
	}, true, false)
}

type pvec struct{ x, y float64 }

// stackTarget: a ball dropped just above another ball (that is not a full
// snowman yet) lands on it.
func (sbs *SnowballSystem) stackTarget(b *Ball) *Ball {
	var best *Ball
	bestDist := math.Inf(1)
	for _, c := range sbs.List {
		if c == b || c.Falling || c.Dragging || c.Hidden {
			continue
		}
		if sbs.above(c) != nil {
			continue
		}
		chain := sbs.StackFrom(sbs.baseOf(c))
		if len(chain) >= 3 {
			continue
		}
		dx := math.Abs(b.X - c.X)
		dy := b.Y - c.Y
		if dx >= c.R*0.9+b.R*0.3 || dy <= 0 || dy >= c.R+b.R+30 {
			continue
		}
		if dx < bestDist {
			best = c
			bestDist = dx
		}
	}
	return best
}

func (sbs *SnowballSystem) stack(b, target *Ball) {
	b.Below = target
	b.Falling = false
	b.Pile = nil
	b.Vx = 0
	b.Vy = 0
	b.X = target.X
	b.Y = target.Y + target.R + b.R*0.82
	chain := sbs.StackFrom(sbs.baseOf(b))
	if len(chain) == 3 {
		sbs.makeSnowman(chain)
	}
}

func (sbs *SnowballSystem) removeDecor(base *Ball) {
	for _, x := range sbs.StackFrom(base) {
		x.Decor = false
		x.DecorArms = false
	}
}

// hitSnowman (SnowScene.swift:1206-1207): the first resting ball that
// carries snowman decor within r + b.r + 4 of the thrown ball.
func (sbs *SnowballSystem) hitSnowman(b *Ball, list []*Ball) *Ball {
	for _, o := range list {
		if o == b || o.Falling || !(o.Decor || o.DecorArms) {
			continue
		}
		if math.Hypot(b.X-o.X, b.Y-o.Y) < o.R+b.R+4 {
			return o
		}
	}
	return nil
}

// hitBuddy (SnowScene.swift:1214): a buddy that is not the shooter, not
// falling, not on a wall and past its own firing's moment of immunity.
func (sbs *SnowballSystem) hitBuddy(b *Ball) *Buddy {
	s := sbs.Scene
	for _, victim := range s.Buddies.List {
		if victim == b.Shooter || victim.Falling || victim.WallSide != 0 ||
			s.T-victim.LastShotT <= 0.7 {
			continue
		}
		if math.Abs(b.X-victim.X) < 22 && math.Abs(b.Y-(victim.Y+18)) < 26 {
			return victim
		}
	}
	return nil
}

// makeSnowman: three stacked balls become a snowman (makeSnowman); the
// statistics count one more.
func (sbs *SnowballSystem) makeSnowman(chain []*Ball) {
	base := chain[0]
	body := chain[1]
	head := chain[2]
	sbs.removeDecor(base)
	head.Decor = true
	body.DecorArms = true
	sbs.Scene.AddSnowman()
}

// stepRolling (updateRolling, SnowScene.swift:1001-1067): moving the
// pointer sideways over snow rolls the ball under it (or starts one).
func (sbs *SnowballSystem) stepRolling() {
	s := sbs.Scene
	m := &s.Mouse
	if !s.Settings.SnowballsEnabled || s.Fullscreen || sbs.Dragged != nil {
		return
	}
	dx := m.Dx
	var p *Pile
	b := sbs.Active
	if b != nil && !b.Falling && !b.Dragging && b.Pile != nil && sbs.isStackTop(b) &&
		math.Abs(m.Y-b.Pile.TopY) < math.Max(42, 2*b.R+12) && math.Abs(dx) < b.R+36 {
		p = b.Pile
	} else {
		b = nil
		p = s.SurfaceUnder(m.X, m.Y)
		if p == nil {
			sbs.Active = nil
			return
		}
	}
	if math.Abs(dx) <= 0.2 {
		return
	}
	if b == nil || b.Pile != p || !sbs.isStackTop(b) || math.Abs(b.X-(m.X-dx)) >= b.R+32 {
		b = nil
		for _, c := range sbs.List {
			if c.Pile != p || c.Falling || c.Dragging {
				continue
			}
			if math.Abs(c.X-m.X) >= c.R+10 {
				continue
			}
			// Snowmen are never started by rolling (SnowScene.swift:1029).
			if sbs.baseOf(c) == c && len(sbs.StackFrom(c)) >= 3 {
				sbs.Active = nil
				return
			}
			b = c
			break
		}
		if b == nil {
			c := p.ColAt(m.X)
			if c < 0 || p.Occ[c] != 0 || p.H[c] <= 1.5 {
				sbs.Active = nil
				return
			}
			b = &Ball{
				X: m.X, Y: p.TopY + ballStartR - 1.5, R: ballStartR,
				Pile:     p,
				SpeckRot: s.Rnd(0, 6.28),
				Born:     s.T,
			}
			sbs.List = append(sbs.List, b)
			sbs.TrimBalls()
		}
	}
	sbs.Active = b
	// Roll it through the snow; it leaves the pile at the edge (a window ledge).
	var newX float64
	isGround := p == s.Ground
	if isGround {
		newX = clampf(m.X, p.MinX+b.R, p.MinX+p.Width-b.R)
	} else {
		newX = clampf(m.X, p.MinX-2, p.MinX+p.Width+2)
	}
	moved := newX - b.X
	if math.Abs(moved) > 0.01 {
		sbs.roll(b, p, newX)
		dir := 1.0
		if moved < 0 {
			dir = -1
		}
		sbs.push(b, p, dir)
	}
	if !isGround && (m.X < p.MinX+1 || m.X > p.MinX+p.Width-1) {
		offLeft := m.X < p.MinX+1
		b.X = p.MinX + p.Width + 2
		if offLeft {
			b.X = p.MinX - 2
		}
		b.Y = p.TopY + b.R - 1.5
		sbs.Active = nil
		extra := 45.0
		if offLeft {
			extra = -45
		}
		sbs.drop(b, pvec{clampf(dx*20, -220, 220) + extra, 8}, true, false)
	}
}

// roll (SnowScene.swift:1069-1093): the ball collects the snow it passes
// over and grows.
func (sbs *SnowballSystem) roll(b *Ball, p *Pile, newX float64) {
	if b.R < ballMaxR {
		collected := 0.0
		from := math.Min(b.X, newX) - b.R*0.8
		to := math.Max(b.X, newX) + b.R*0.8
		moved := math.Abs(newX - b.X)
		frac := math.Min(0.6, 0.6*moved/(1.6*b.R))
		c0 := int(math.Max(0, float64(p.ColAt(from))))
		c1 := int(math.Min(float64(p.N-1), float64(p.ColAt(to))))
		if c0 >= 0 {
			for c := c0; c <= c1; c++ {
				if p.Occ[c] != 0 {
					continue
				}
				take := float64(p.H[c]) * frac
				p.H[c] -= float32(take)
				p.Total -= take
				collected += take
			}
		}
		area := math.Pi*b.R*b.R + collected*3*0.8
		b.R = math.Min(ballMaxR, math.Sqrt(area/math.Pi))
	}
	moved := newX - b.X
	b.X = newX
	b.SpeckRot -= moved / b.R
}

// push: chain push (SnowScene.swift:1095-1115) — resting balls ahead are
// shoved along.
func (sbs *SnowballSystem) push(pusher *Ball, p *Pile, dir float64) {
	for _, o := range sbs.List {
		if o == pusher || o.Falling || o.Dragging || !sbs.isStackTop(o) || o.Pile != p {
			continue
		}
		if dir > 0 && o.X <= pusher.X {
			continue
		}
		if dir < 0 && o.X >= pusher.X {
			continue
		}
		need := pusher.X + dir*(pusher.R+o.R)
		gap := need - o.X
		if dir < 0 {
			gap = o.X - need
		}
		if gap <= 0 {
			continue
		}
		isGround := p == sbs.Scene.Ground
		lo := p.MinX
		hi := p.MinX + p.Width
		if isGround {
			lo = p.MinX + o.R
			hi = p.MinX + p.Width - o.R
		}
		nx := need
		off := false
		if nx < lo {
			nx = lo
			off = !isGround
		} else if nx > hi {
			nx = hi
			off = !isGround
		}
		sbs.roll(o, p, nx)
		if off {
			o.X = nx
			o.Y = p.TopY + o.R - 1.5
			sbs.drop(o, pvec{dir * 140, 25}, true, false)
		} else if isGround {
			o.X = clampf(o.X, lo, hi)
		}
	}
}

func (sbs *SnowballSystem) drop(b *Ball, vel pvec, keepStack, burst bool) {
	b.Falling = true
	b.Dragging = false
	b.Pile = nil
	b.SlideVx = 0
	b.DropStartY = b.Y
	b.BurstOnLand = burst
	b.Vx = vel.x
	b.Vy = vel.y
	if !keepStack {
		b.Below = nil
	}
}

func indexOf(list []*Ball, b *Ball) int {
	for i, o := range list {
		if o == b {
			return i
		}
	}
	return -1
}

func removeBall(list []*Ball, i int) []*Ball {
	return append(list[:i], list[i+1:]...)
}

// Step (stepBalls, SnowScene.swift:1142-1286): falling, sliding, stacking,
// resting.
func (sbs *SnowballSystem) Step(dt float64) {
	s := sbs.Scene
	sbs.stepRolling()
	if sbs.Dragged != nil {
		sbs.Drag(s.Mouse.X, s.Mouse.Y)
	}
	list := sbs.List
	for i := len(list) - 1; i >= 0; i-- {
		b := list[i]
		if b.Dragging {
			continue
		}
		if b.Below != nil {
			under := b.Below
			if indexOf(list, under) < 0 {
				b.Below = nil
				sbs.drop(b, pvec{0, 0}, false, false)
				continue
			}
			b.X = under.X
			b.Y = under.Y + under.R + b.R*0.82
			continue
		}
		if b.Falling {
			prevY := b.Y
			prevBottom := prevY - b.R
			b.Vy -= s.Settings.Gravity * dt
			b.X += b.Vx * dt
			b.Y += b.Vy * dt
			b.SpeckRot -= b.Vx * dt / b.R
			if b.Vy < 0 {
				bottom := b.Y - b.R
				pile := s.LandingSurface(b.X, prevBottom, bottom)
				if pile != nil {
					list = sbs.land(b, pile, list, i)
					continue
				}
			}
			// Thrown balls only (SnowScene.swift:1206-1225): the cannonball
			// collisions are checked before the out-of-bounds removal.
			if b.Shooter != nil {
				if hit := sbs.hitSnowman(b, list); hit != nil {
					// 炮弹雪球砸中雪人：震散雪人并爆开雪雾
					for _, part := range sbs.StackFrom(sbs.baseOf(hit)) {
						part.Decor = false
						part.DecorArms = false
					}
					for _, part := range sbs.StackFrom(sbs.baseOf(hit)) {
						sbs.drop(part, pvec{s.Rnd(-120, 120), s.Rnd(90, 210)}, false, true)
					}
					s.Sound("thud")
					s.Particles.Poof(b.X, b.Y, b.R, b.Vx, nil)
					if idx := indexOf(list, b); idx >= 0 {
						list = removeBall(list, idx)
					}
					continue
				}
				if victim := sbs.hitBuddy(b); victim != nil {
					// 炮弹雪球打中其他卡通伙伴：惊跳冒星花！
					victim.Vy = 200
					victim.Falling = true
					victim.WindowPile = nil
					s.Particles.SpawnBurst(victim.X, victim.Y+30, false)
					s.Sound("thud")
					s.Particles.Poof(b.X, b.Y, b.R, b.Vx, nil)
					if idx := indexOf(list, b); idx >= 0 {
						list = removeBall(list, idx)
					}
					continue
				}
			}
			if b.Y < -2*b.R || b.X < -100 || b.X > s.Width+100 {
				list = removeBall(list, i)
				continue
			}
			continue
		}
		if b.Pile != nil {
			p := b.Pile
			if math.Abs(b.SlideVx) > 2 {
				b.X += b.SlideVx * dt
				b.SlideVx *= math.Max(0, 1-6.5*dt)
				b.SpeckRot -= b.SlideVx * dt / b.R
			} else {
				b.SlideVx = 0
			}
			if p == s.Ground {
				b.X = clampf(b.X, p.MinX+b.R, p.MinX+p.Width-b.R)
			} else if b.X < p.MinX || b.X > p.MinX+p.Width {
				sbs.drop(b, pvec{b.SlideVx, 5}, true, false)
				continue
			}
			b.Y = p.TopY + b.R - 1.5
			c := p.ColAt(b.X)
			b.Hidden = c < 0 || p.Occ[c] != 0
		} else {
			sbs.drop(b, pvec{0, 0}, false, false)
		}
	}
	sbs.List = list
}

// land: the ball reached a surface (SnowScene.swift:1173-1286) — shatter,
// stack or rest.
func (sbs *SnowballSystem) land(b *Ball, pile *Pile, list []*Ball, i int) []*Ball {
	s := sbs.Scene
	// The impact sound: any falling ball that meets a surface, whether it
	// shatters, stacks or comes to rest. The audio side debounces bursts.
	s.Sound("thud")
	shatter := b.BurstOnLand || b.Shooter != nil || pile == s.Ground
	if shatter {
		return sbs.shatter(b, pile, list, i)
	}
	if sbs.isStackTop(b) && !b.Decor {
		target := sbs.stackTarget(b)
		if target != nil && math.Abs(target.Y-(pile.TopY+target.R)) < 60 {
			sbs.stack(b, target)
			return list
		}
	}
	// Lands intact on the ledge.
	b.Falling = false
	b.Pile = pile
	b.SlideVx = clampf(b.Vx*0.42, -170, 170)
	b.Y = pile.TopY + b.R - 1.5
	b.Vx = 0
	b.Vy = 0
	b.Shooter = nil
	s.Particles.Splash(b.X, b.Y, 5, -70, 70, 30, 100)
	return list
}

// shatter (shatterStack / splat, SnowScene.swift:1125-1140): the base
// leaves a mound in the pile, upper tiers and projectiles just poof.
func (sbs *SnowballSystem) shatter(b *Ball, pile *Pile, list []*Ball, i int) []*Ball {
	s := sbs.Scene
	above := sbs.above(b)
	for above != nil {
		next := sbs.above(above)
		idx := indexOf(list, above)
		if idx >= 0 {
			s.Particles.Poof(above.X, above.Y, above.R, b.Vx, nil)
			list = removeBall(list, idx)
		}
		above = next
	}
	// A mound of snow where it hit: pi r^2 x 0.7 of ball area spread as column height.
	snow := math.Pi * b.R * b.R * 0.7 / 3
	half := int(math.Max(2, math.Floor(b.R*1.4/3)))
	c0 := pile.ColAt(b.X)
	if c0 >= 0 {
		weightSum := 0.0
		for k := -half; k <= half; k++ {
			weightSum += float64(half + 1 - abs(k))
		}
		for k := -half; k <= half; k++ {
			c := c0 + k
			if c < 0 || c >= pile.N || pile.Occ[c] != 0 {
				continue
			}
			w := float64(half+1-abs(k)) / weightSum
			room := float64(pile.Caps[c] - pile.H[c])
			deposit := math.Min(room, snow*w)
			if deposit > 0 {
				pile.H[c] += float32(deposit)
				pile.Total += deposit
			}
		}
	}
	n := int(math.Min(14, math.Floor(b.R*0.6)+2))
	for k := 0; k < n; k++ {
		s.Particles.SpawnClump(b.X, pile.TopY+2,
			b.Vx*0.2+s.Rnd(-90, 90), s.Rnd(60, 180),
			&ClumpOpts{CanSettle: true, HasSettleBelowY: true, SettleBelowY: pile.TopY + 1, HasSource: true, SourceID: pile.OwnerID})
	}
	idx := indexOf(list, b)
	if idx >= 0 {
		list = removeBall(list, idx)
	}
	return list
}

func abs(v int) int {
	if v < 0 {
		return -v
	}
	return v
}

// PoofBall: poof a ball in place (projectile hit by the plow).
func (sbs *SnowballSystem) PoofBall(b *Ball) {
	if indexOf(sbs.List, b) < 0 {
		return
	}
	sbs.Scene.Particles.Poof(b.X, b.Y, b.R, b.Vx, nil)
	above := sbs.above(b)
	for above != nil {
		next := sbs.above(above)
		ai := indexOf(sbs.List, above)
		if ai >= 0 {
			sbs.Scene.Particles.Poof(above.X, above.Y, above.R, 0, nil)
			sbs.List = removeBall(sbs.List, ai)
		}
		above = next
	}
	idx := indexOf(sbs.List, b)
	if idx >= 0 {
		sbs.List = removeBall(sbs.List, idx)
	}
}

// DropOnPile: every resting ball on the pile starts falling
// (SnowScene.swift:471-479).
func (sbs *SnowballSystem) DropOnPile(pile *Pile, vel pvec, keepStack, burst bool) {
	if pile == nil {
		return
	}
	s := sbs.Scene
	for _, b := range sbs.List {
		if b.Pile != pile || b.Falling || b.Dragging {
			continue
		}
		if !keepStack && (b.Below != nil || sbs.above(b) != nil) {
			for _, tier := range sbs.StackFrom(sbs.baseOf(b)) {
				if tier.Falling || tier.Dragging {
					continue
				}
				sbs.removeDecor(sbs.baseOf(tier))
				tier.Below = nil
				sbs.drop(tier, pvec{vel.x + s.Rnd(-30, 30), vel.y + s.Rnd(-20, 40)}, false, burst)
			}
			continue
		}
		sbs.drop(b, vel, keepStack, burst)
	}
}

// PoofOnPile: the plow passes — balls on the pile between the columns poof
// into loose snow.
func (sbs *SnowballSystem) PoofOnPile(pile *Pile, fromX, toX, vxMin, vxMax float64) {
	if pile == nil {
		return
	}
	s := sbs.Scene
	lo := math.Min(fromX, toX)
	hi := math.Max(fromX, toX)
	for i := len(sbs.List) - 1; i >= 0; i-- {
		b := sbs.List[i]
		if b.Pile != pile || b.Falling || b.Dragging {
			continue
		}
		if b.X < lo || b.X > hi {
			continue
		}
		for _, tier := range sbs.StackFrom(sbs.baseOf(b)) {
			idx := indexOf(sbs.List, tier)
			if idx < 0 {
				continue
			}
			s.Particles.Poof(tier.X, tier.Y, tier.R, s.Rnd(vxMin, vxMax), &PoofOpts{VyMin: 90, VyMax: 220})
			sbs.List = removeBall(sbs.List, idx)
		}
	}
}

// DropAll: every resting ball drops and shatters where it lands (摇落积雪).
func (sbs *SnowballSystem) DropAll() {
	s := sbs.Scene
	for _, b := range sbs.List {
		if b.Falling || b.Dragging || b.Pile == nil {
			continue
		}
		if b.Below != nil {
			continue
		}
		sbs.removeDecor(b)
		for _, tier := range sbs.StackFrom(b) {
			tier.Below = nil
		}
		sbs.drop(b, pvec{s.Rnd(-220, 220), s.Rnd(200, 380)}, false, true)
	}
}

// EnterFullscreen: falling balls and projectiles vanish; resting ones are
// hidden (SnowScene.swift:499-540).
func (sbs *SnowballSystem) EnterFullscreen() {
	for i := len(sbs.List) - 1; i >= 0; i-- {
		b := sbs.List[i]
		if b.Falling || b.Shooter != nil {
			sbs.removeDecor(sbs.baseOf(b))
			above := sbs.above(b)
			for above != nil {
				next := sbs.above(above)
				idx := indexOf(sbs.List, above)
				if idx >= 0 {
					sbs.List = removeBall(sbs.List, idx)
				}
				above = next
			}
			idx := indexOf(sbs.List, b)
			if idx >= 0 {
				sbs.List = removeBall(sbs.List, idx)
			}
		}
	}
	for _, b := range sbs.List {
		b.Hidden = true
	}
	sbs.Active = nil
	if sbs.Dragged != nil {
		sbs.Dragged.Dragging = false
		sbs.Dragged = nil
	}
}

// LeaveFullscreen restores visibility.
func (sbs *SnowballSystem) LeaveFullscreen() {
	for _, b := range sbs.List {
		if b.Pile != nil {
			c := b.Pile.ColAt(b.X)
			b.Hidden = c < 0 || b.Pile.Occ[c] != 0
		} else {
			b.Hidden = false
		}
	}
}

// RefreshVisibility: visibility follows the occlusion of the column the
// ball rests in.
func (sbs *SnowballSystem) RefreshVisibility() {
	if sbs.Scene.Fullscreen {
		return
	}
	for _, b := range sbs.List {
		if b.Pile == nil || b.Falling || b.Dragging {
			continue
		}
		c := b.Pile.ColAt(b.X)
		b.Hidden = c < 0 || b.Pile.Occ[c] != 0
	}
}

// RemoveAll drops every ball at once.
func (sbs *SnowballSystem) RemoveAll() {
	sbs.List = sbs.List[:0]
	sbs.Active = nil
	sbs.Dragged = nil
}

// TrimBalls (SnowScene.swift:1117-1123): at most 20 balls per display; the
// earliest resting, decor-less ball that is not being rolled goes first.
func (sbs *SnowballSystem) TrimBalls() {
	maxBalls := sbs.Scene.Settings.MaxBalls
	if maxBalls <= 0 {
		maxBalls = 20
	}
	for len(sbs.List) > maxBalls {
		victim := -1
		for i, b := range sbs.List {
			if b.Falling || b.Dragging || b.Decor || b == sbs.Active {
				continue
			}
			victim = i
			break
		}
		if victim < 0 {
			break
		}
		b := sbs.List[victim]
		sbs.List = removeBall(sbs.List, victim)
		above := sbs.above(b)
		for above != nil {
			next := sbs.above(above)
			sbs.drop(above, pvec{0, 20}, false, false)
			above = next
		}
	}
}

// Toss: a snowball in flight (buddyTossSnowball or a cannon ball).
func (sbs *SnowballSystem) Toss(x, y, vx, vy, r float64, burst bool, shooter *Buddy) *Ball {
	b := &Ball{
		X: x, Y: y, R: r,
		Vx: vx, Vy: vy,
		Falling:     true,
		DropStartY:  y,
		BurstOnLand: burst,
		Shooter:     shooter,
		SpeckRot:    sbs.Scene.Rnd(0, 6.28),
		Born:        sbs.Scene.T,
	}
	sbs.List = append(sbs.List, b)
	sbs.TrimBalls()
	return b
}

// BuildRandomSnowman (buildRandomSnowman, festive.md §3.6): three balls at
// an open spot of the ground, popping in staggered.
func (sbs *SnowballSystem) BuildRandomSnowman() []*Ball {
	s := sbs.Scene
	pile := s.Ground
	radii := [3]float64{22, 16, 11.5}
	margin := 14
	var open []int
	for c := margin; c < pile.N-margin; c++ {
		if pile.Occ[c] != 0 {
			continue
		}
		x := pile.ColX(c)
		clear := true
		for _, b := range sbs.List {
			if math.Abs(b.X-x) < 55 {
				clear = false
				break
			}
		}
		if clear {
			open = append(open, c)
		}
	}
	var x float64
	if len(open) > 0 {
		x = pile.ColX(open[int(s.Rand()*float64(len(open)))%len(open)])
	} else {
		x = s.Rnd(80, math.Max(90, s.Width-80))
	}
	return sbs.BuildSnowman(pile, x, radii)
}

// BuildSnowman builds one three-tier snowman at x on pile. The bottom ball
// rests on the pile surface, the tiers stack with a 0.82 overlap, head and
// arms wear the decor. Returns the three balls (bottom first).
func (sbs *SnowballSystem) BuildSnowman(pile *Pile, x float64, radii [3]float64) []*Ball {
	s := sbs.Scene
	y := pile.TopY
	var under *Ball
	var balls []*Ball
	for i := 0; i < 3; i++ {
		r := radii[i]
		cy := pile.TopY + r - 1.5
		if i > 0 {
			cy = y + balls[i-1].R + r*0.82
		}
		b := &Ball{
			X: x, Y: cy, R: r,
			Below:     under,
			Decor:     i == 2,
			DecorArms: i == 1,
			SpeckRot:  s.Rnd(0, 6.28),
			Born:      s.T,
			PopT:      s.T + float64(i)*0.08,
			HasPopT:   true,
		}
		if i == 0 {
			b.Pile = pile
		}
		balls = append(balls, b)
		under = b
		y = cy
		sbs.List = append(sbs.List, b)
	}
	sbs.Scene.AddSnowman()
	return balls
}

// Draw renders the balls (makeSnowballTexture / specks, snow.md §3.6): a
// lit body that never rotates and a speck layer that does.
func (sbs *SnowballSystem) Draw(cr *vec.Ctx) {
	s := sbs.Scene
	sorted := make([]*Ball, len(sbs.List))
	copy(sorted, sbs.List)
	sort.Slice(sorted, func(i, j int) bool {
		return (sorted[i].Y - sorted[i].R) < (sorted[j].Y - sorted[j].R)
	})
	for i, b := range sorted {
		if b.Hidden {
			continue
		}
		scale := 1.0
		if b.HasPopT {
			k := s.T - b.PopT
			if k < 0 {
				continue
			}
			if k < 0.14 {
				scale = 0.2 + (1.08-0.2)*(k/0.14)
			} else if k < 0.22 {
				scale = 1.08 - 0.08*((k-0.14)/0.08)
			}
		}
		r := b.R * scale
		if r < 0.5 {
			continue
		}
		// Sprites keyed by the whole-pixel radius; the fractional part is
		// a blit-time scale, so growth animates smoothly while the art is
		// rasterized once per size.
		rq := math.Max(1, math.Round(r))
		k := r / rq
		// The lit body: a radial gradient, brightest up-left. It never
		// rotates.
		cr.Save()
		cr.Translate(b.X, b.Y)
		cr.Scale(k, k)
		blit(cr, ballBodySprite(rq), 1)
		cr.Restore()
		// The specks: small blue-gray discs that rotate with the rolling.
		// The baked pattern is the index-0 layout; the per-ball offset is
		// a rigid rotation of the same disc, folded into the blit angle.
		cr.Save()
		cr.Translate(b.X, b.Y)
		cr.Rotate(b.SpeckRot + float64(i%5)*0.35)
		cr.Scale(k, k)
		blit(cr, ballSpeckSprite(rq), 1)
		cr.Restore()
		if b.DecorArms {
			cr.Save()
			cr.Translate(b.X, b.Y)
			cr.Scale(k, k)
			blit(cr, ballArmsSprite(rq), 1)
			cr.Restore()
		}
		if b.Decor {
			cr.Save()
			cr.Translate(b.X, b.Y)
			cr.Scale(k, k)
			blit(cr, ballFaceSprite(rq), 1)
			cr.Restore()
		}
	}
}

const (
	skBallBody = 100 + iota
	skBallSpeck
	skBallFace
	skBallArms
)

// ballBodySprite: the lit sphere — radial gradient brightest up-left,
// at radius rq user units around the origin.
func ballBodySprite(rq float64) *sprite {
	key := spriteKey{skBallBody, int32(rq), 0, 0}
	return sprites.get(key, -rq, -rq, rq, rq, 1, func(cr *vec.Ctx) {
		g := vec.GradRadial(-rq*0.24, rq*0.28, 0, 0, 0, rq*1.1, []vec.Stop{
			{Off: 0, Color: paint.RGB(1, 1, 1)},
			{Off: 0.55, Color: paint.RGB(0.94, 0.96, 1.00)},
			{Off: 1, Color: paint.RGB(0.68, 0.75, 0.88)},
		})
		cr.Save()
		cr.SetSource(g)
		paint.Circle(cr, 0, 0, rq)
		cr.Fill()
		cr.Restore()
	})
}

// ballSpeckSprite: the rotating speck layer at radius rq, already clipped
// to the ball — the clip of the original becomes the bitmap's transparency.
func ballSpeckSprite(rq float64) *sprite {
	key := spriteKey{skBallSpeck, int32(rq), 0, 0}
	return sprites.get(key, -rq, -rq, rq, rq, 1, func(cr *vec.Ctx) {
		cr.Save()
		paint.Circle(cr, 0, 0, rq*0.94)
		cr.Clip()
		cr.SetSourceRGBA(0.66, 0.73, 0.87, 0.4)
		for k := 0; k < 8; k++ {
			a := float64(k) * 0.7854
			rr := rq * (0.3 + float64(k%3)*0.22)
			cr.Arc(math.Cos(a)*rr, math.Sin(a)*rr, math.Max(1, rq*0.05), 0, 2*math.Pi)
			cr.Fill()
		}
		cr.Restore()
	})
}

// ballFaceSprite: the snowman's face, scarf and hat at radius rq.
func ballFaceSprite(rq float64) *sprite {
	key := spriteKey{skBallFace, int32(rq), 0, 0}
	return sprites.get(key, -rq, -rq*1.1, rq, rq*1.9, 1, func(cr *vec.Ctx) {
		drawSnowmanFace(cr, 0, 0, rq)
	})
}

// ballArmsSprite: buttons and stick arms at radius rq.
func ballArmsSprite(rq float64) *sprite {
	key := spriteKey{skBallArms, int32(rq), 0, 0}
	return sprites.get(key, -rq*1.9, -rq, rq*1.9, rq, 1, func(cr *vec.Ctx) {
		drawSnowmanArms(cr, 0, 0, rq)
	})
}

// drawSnowmanFace: the snowman's face, scarf and hat (makeSnowman),
// centred on the head ball at (x, y) with radius R.
func drawSnowmanFace(cr *vec.Ctx, x, y, R float64) {
	black := paint.RGB(0.08, 0.08, 0.08)
	for _, sx := range [2]float64{-1, 1} {
		paint.Circle(cr, x+sx*R*0.3, y+R*0.22, math.Max(1, R*0.09))
		paint.Fill(cr, black, 0)
	}
	paint.Polygon(cr, [][2]float64{
		{x + R*0.02, y + R*0.06},
		{x + R*0.75, y - R*0.04},
		{x + R*0.02, y - R*0.12},
	})
	paint.Fill(cr, paint.RGB(0.96, 0.52, 0.13), 0)
	for k := 0; k < 5; k++ {
		a := math.Pi * (1.2 + 0.15*float64(k))
		paint.Circle(cr, x+math.Cos(a)*R*0.42, y+math.Sin(a)*R*0.42-R*0.05, math.Max(0.7, R*0.05))
		paint.Fill(cr, paint.RGB(0.1, 0.1, 0.1), 0)
	}
	red := paint.RGB(0.82, 0.16, 0.18)
	paint.RoundRect(cr, x, y-R*0.83, R*1.7, R*0.3, R*0.12)
	paint.Fill(cr, red, 0)
	cr.Save()
	cr.Translate(x+R*0.44, y-R*1.2)
	cr.Rotate(-0.15)
	paint.RoundRect(cr, 0, 0, R*0.28, R*0.7, R*0.08)
	paint.Fill(cr, red, 0)
	cr.Restore()
	hat := paint.RGB(0.14, 0.14, 0.14)
	paint.RoundRect(cr, x, y+R*0.88, R*1.55, math.Max(2.2, R*0.22), R*0.08)
	paint.Fill(cr, hat, 0)
	paint.RoundRect(cr, x, y+R*1.32, R*1.0, R*0.85, R*0.1)
	paint.Fill(cr, hat, 0)
	paint.RoundRect(cr, x, y+R*1.03, R*1.02, math.Max(1.6, R*0.18), R*0.05)
	paint.Fill(cr, red, 0)
}

// drawSnowmanArms: buttons and stick arms on the middle ball.
func drawSnowmanArms(cr *vec.Ctx, x, y, B float64) {
	for k := 0; k < 3; k++ {
		paint.Circle(cr, x, y+B*(0.35-0.33*float64(k)), math.Max(0.8, B*0.07))
		paint.Fill(cr, paint.RGB(0.08, 0.08, 0.08), 0)
	}
	brown := paint.RGB(0.42, 0.28, 0.16)
	w := math.Max(1.2, B*0.09)
	for _, sx := range [2]float64{-1, 1} {
		paint.Line(cr, [][2]float64{{x + sx*B*0.85, y + B*0.15}, {x + sx*B*1.75, y + B*0.65}}, w, brown, 0)
		paint.Line(cr, [][2]float64{{x + sx*B*1.4, y + B*0.45}, {x + sx*B*1.55, y + B*0.85}}, w*0.8, brown, 0)
	}
}
