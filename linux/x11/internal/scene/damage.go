package scene

// Damage tracking for the incremental renderer of the X11 overlay.
//
// The scene is drawn into a persistent framebuffer; every frame the
// renderer must know which parts of it changed. This file computes that as
// a list of pixel rectangles in screen coordinates (origin top-left, y
// down — the overlay's own coordinates). The rules mirror what Draw()
// paints:
//
//   - piles report exactly the columns whose rendered height changed;
//     position/size/visibility changes of a pile damage its whole box;
//   - animated content damages per element, not per group: a walking
//     buddy damages its own box, not the union of every buddy. Twinkling
//     garland bulbs damage per bulb. Each element emits the union of its
//     previous and current box — the previous pixels have to be erased,
//     the current ones repainted — plus its current box every frame while
//     it animates in place;
//   - static content (the night band, resting balls, hung gifts) damages
//     only when its box changes.
//
// The per-element keys are the scene's own object pointers; they are
// stable for as long as an element lives.
//
// The damage is consumed once per frame with ConsumeDamage.

import (
	"math"

	"github.com/zeyu-snowtale/SnowTale/linux/x11/internal/vec"
)

// rectF is a float rectangle in scene coordinates (y up).
type rectF struct {
	x0, y0, x1, y1 float64
}

func (r rectF) empty() bool    { return r.x1 <= r.x0 || r.y1 <= r.y0 }
func (r rectF) nonempty() bool { return !r.empty() }

func rectUnion(a, b rectF) rectF {
	if a.empty() {
		return b
	}
	if b.empty() {
		return a
	}
	return rectF{
		math.Min(a.x0, b.x0), math.Min(a.y0, b.y0),
		math.Max(a.x1, b.x1), math.Max(a.y1, b.y1),
	}
}

// damageGroup is one tracked piece of scene content whose box is a single
// rectangle (piles keep their own per-column tracking on top).
type damageGroup struct {
	prev rectF
	seen bool
}

// elems tracks one kind of scene content element by element. Keys are
// the pointers of the live elements; each frame collectDamage walks the
// elements and reports their boxes.
type elems struct {
	prev map[any]rectF
	slot map[any]int // the phase slot of a continuously animating element
	seq  int
	keep map[any]bool // scratch, reused every frame
}

func newElems() elems {
	return elems{prev: map[any]rectF{}, slot: map[any]int{}, keep: map[any]bool{}}
}

// track processes one element: key identifies it across frames, cur is
// its current box (empty when the element is hidden — nothing to paint
// or erase beyond what its previous box already covers), anim whether it
// animates continuously.
//
// Continuous animators repaint at one frame in q, staggered per element,
// instead of every frame: vector rasterization of a twinkling bulb or a
// breathing buddy costs far too much for a change nobody can see at
// 60 fps, and the erase-repaint union covers however far the element
// moved since its last repaint. q == 1 repaints every frame.
func (e *elems) track(d *damage, key any, cur rectF, anim bool, q int) {
	prev, ok := e.prev[key]
	e.keep[key] = true
	if !ok {
		e.slot[key] = e.seq % q
		e.seq++
		if cur.nonempty() {
			d.add(cur)
		}
		e.prev[key] = cur
		return
	}
	if cur.empty() {
		// Hidden right now: erase at once, do not wait for the slot.
		if prev.nonempty() {
			d.add(prev)
		}
		e.prev[key] = cur
		return
	}
	repaint := false
	if anim {
		repaint = (d.frame+e.slot[key])%q == 0
	} else if cur != prev {
		repaint = true
	}
	if repaint {
		d.add(rectUnion(prev, cur))
		e.prev[key] = cur
	}
}

// sweep erases the boxes of elements that are gone since the last frame.
func (e *elems) sweep(d *damage) {
	for k, prev := range e.prev {
		if !e.keep[k] {
			if prev.nonempty() {
				d.add(prev)
			}
			delete(e.prev, k)
			delete(e.slot, k)
		}
	}
	for k := range e.keep {
		delete(e.keep, k)
	}
}

// hideAll erases every element (fullscreen mode: nothing of this kind is
// drawn) and clears the tracking.
func (e *elems) hideAll(d *damage) {
	for k, prev := range e.prev {
		if prev.nonempty() {
			d.add(prev)
		}
		delete(e.prev, k)
		delete(e.slot, k)
	}
	for k := range e.keep {
		delete(e.keep, k)
	}
}

// damage holds the accumulated, not yet consumed damage of a scene.
type damage struct {
	rects   []rectF
	invalid bool // the whole scene must be repainted
	frame   int  // the scene's frame counter (the stagger clock)

	ground damageGroup
	wpiles map[int]damageGroup // window ID → box

	balls    elems
	clumps   elems
	bursts   elems
	gifts    elems
	buddies  elems
	cannons  elems // the snowball cannons — they reach past the buddy's box
	prizes   elems // the unwrapped mini prizes (positioned at the gift)
	trees    elems
	fx       elems
	plows    elems
	garwires elems // the garland wires and caps
	bulbs    elems // the twinkling bulbs
}

// Invalidate marks the whole scene for a full repaint (creation, resize,
// mode changes).
func (s *Scene) Invalidate() {
	if s.dmg == nil {
		s.dmg = newDamage()
	}
	s.dmg.invalid = true
}

func newDamage() *damage {
	return &damage{
		wpiles:   map[int]damageGroup{},
		balls:    newElems(),
		clumps:   newElems(),
		bursts:   newElems(),
		gifts:    newElems(),
		buddies:  newElems(),
		cannons:  newElems(),
		prizes:   newElems(),
		trees:    newElems(),
		fx:       newElems(),
		plows:    newElems(),
		garwires: newElems(),
		bulbs:    newElems(),
	}
}

// dmgOf returns the scene's damage tracker, creating it on first use.
func (s *Scene) dmgOf() *damage {
	if s.dmg == nil {
		s.dmg = newDamage()
		s.dmg.invalid = true
	}
	return s.dmg
}

func (d *damage) add(r rectF) {
	if !r.empty() {
		d.rects = append(d.rects, r)
	}
}

// trackGroup applies the emission rule of one single-rect group: emit the
// union of the previous and the current box when the box changed, or when
// the content animates inside it.
func (g *damageGroup) track(d *damage, cur rectF, anim bool) {
	changed := !g.seen || cur != g.prev
	if anim || changed {
		d.add(rectUnion(g.prev, cur))
	}
	g.prev = cur
	g.seen = true
}

// pileBox is the conservative box of one pile in scene coordinates: its
// strip, as tall as the snow can get. The ground's mounds grow to about
// 2.3x maxH (Pile.Add). A pile without snow draws nothing and has no box:
// its first flakes arrive through the column damage.
func pileBox(p *Pile) rectF {
	if p.Width <= 0 || p.Total < 0.5 {
		return rectF{}
	}
	maxH := p.MaxH + 2
	if p.OwnerID == ownerGround {
		maxH = p.MaxH*2.3 + 2
	}
	return rectF{p.MinX, p.TopY, p.MinX + p.Width, p.TopY + maxH}
}

// ballBox is the box of one ball: the body plus the arms/sticks and the
// rocking margin.
func ballBox(b *Ball) rectF {
	if b.Hidden {
		return rectF{}
	}
	r := b.R + 14
	return rectF{b.X - r, b.Y - r, b.X + r, b.Y + r}
}

// ballAnim reports whether one ball moves or plays an animation inside
// its box (rolling, falling, dragged, bobbing, rocking, popping in).
func ballAnim(b *Ball, t float64) bool {
	if b.Falling || b.Dragging || b.SlideVx != 0 {
		return true
	}
	if b.BobUntil > t || b.RockUntil > t {
		return true
	}
	if b.HasPopT && t-b.PopT < 0.6 {
		return true
	}
	return false
}

// buddyBox is the box of one buddy: body, raised arms and snow trail.
func buddyBox(b *Buddy) rectF {
	if b.Hidden {
		return rectF{}
	}
	return rectF{b.X - 48, b.Y - 16, b.X + 48, b.Y + 84}
}

// buddyAnim reports whether a buddy repaints every frame: breathing,
// walking or any action — a buddy is never truly static while alive.
func buddyAnim(b *Buddy) bool { return true }

// cannonBox is the box of one manned snowball cannon. The cannon is drawn
// at (cn.X, cn.Y) — off to the side of the buddy, NOT inside the buddy's
// box — with the barrel rotated up by the aim (0.34–0.70 rad), the pop-in
// scale reaching 1.12×, the fade-out shrinking it and the recoil sliding
// it 4.5 back. The barrel's local end (x 0..24, y ±7 around a pivot 11 up)
// reaches about 27·1.24·1.12+4.5+aa ≈ 42 sideways of cn.X and about 35
// up; the wheel and the back of the barrel reach about -11. Underestimating
// this box was the pink-column bug: when a neighbour's damage merged with
// the cannon area, the barrel painted through the merged clip, and the
// buddy-only erase rect cut it off — red barrel pixels orphaned forever.
func cannonBox(cn *Cannon) rectF {
	back := -11.0 - 3
	front := 42.0 + 3
	x0, x1 := cn.X+cn.Dir*back, cn.X+cn.Dir*front
	if x0 > x1 {
		x0, x1 = x1, x0
	}
	return rectF{x0 - 2, cn.Y - 4, x1 + 2, cn.Y + 38}
}

// prizeBox is the box of one unwrapped mini prize: it rises 38, grows to
// 1.15× and wiggles ±0.16 rad — the glow reaches 12·1.15·1.15 ≈ 16 plus
// the wiggle tilt, so a 24 radius covers it everywhere along the rise.
func prizeBox(p *MiniPrize) rectF {
	return rectF{p.X - 24, p.Y - 24, p.X + 24, p.Y + 38 + 24}
}

// giftBox is the box of one dropped gift. Falling gifts tumble freely and
// every state scales the art, so the box is the rotated, scaled extent of
// the bowed box around (X, Y) — underestimating it leaves erased pixels
// behind the moving gift, which read as trails on screen. The unwrap pop
// grows the scale to 1.5x.
func giftBox(g *Gift) rectF {
	if g.Hidden {
		return rectF{}
	}
	sc := g.Scale * 1.5
	if sc < 1 {
		sc = 1
	}
	// drawGiftArt 的未缩放范围：盒体 x ±10.5·h/2+…，蝴蝶结到 x ±7.3、
	// y 顶端 +15.8、底端 -10.75；统一取旋转后的包围盒再加描边/AA 余量。
	hw, hh := 11.7*sc, 11.0*sc
	bow := 4.8 * sc // 蝴蝶结露出盒体的额外高度
	c, sn := math.Cos(g.Rot), math.Sin(g.Rot)
	if c < 0 {
		c = -c
	}
	if sn < 0 {
		sn = -sn
	}
	ex := hw*c + hh*sn + 2
	ey := hh*c + hw*sn + 2
	return rectF{g.X - ex, g.Y - ey, g.X + ex, g.Y + ey + bow}
}

func giftAnim(g *Gift) bool {
	switch g.State {
	case "resting", "hung", "":
		return false
	}
	return true
}

// treeBox is the box of one christmas tree, including the star's glow and
// the scale animation margin.
func treeBox(tr *Tree) rectF {
	if tr.Hidden {
		return rectF{}
	}
	sc := tr.CurrentScale
	if sc <= 0 {
		sc = tr.BaseScale
	}
	if sc <= 0 {
		sc = 1
	}
	return rectF{tr.X - 38*sc - 6, tr.Y - 8, tr.X + 38*sc + 6, tr.Y + 90*sc + 6}
}

// treeAnim: the star pulses, the baubles twinkle — a visible tree always
// repaints.
func treeAnim(tr *Tree) bool { return true }

// garlandBox: the box one garland's wire spans: the wire sags Sag below
// the attach line.
func garlandWireBox(g *Garland) rectF {
	if g.Hidden {
		return rectF{}
	}
	return rectF{g.X - 8, g.Y - g.Wire.Sag - 8, g.X + g.Width + 8, g.Y + 12}
}

// bulbBox is the box of one garland bulb: the glass drop plus the
// additive glow halo.
func bulbBox(g *Garland, b *GarlandBulb) rectF {
	if g.Hidden || b.Hidden {
		return rectF{}
	}
	scaleK := b.ScaleK
	if scaleK == 0 {
		scaleK = 1
	}
	r := 11*scaleK + 2
	x, y := g.X+b.X, g.Y+b.Y
	return rectF{x - r, y - r - 6, x + r, y + r}
}

// bulbAnim: the bulbs twinkle continuously.
func bulbAnim(b *GarlandBulb) bool { return true }

// collectDamage computes the damage of the frame that just stepped. Called
// at the end of Step.
func (s *Scene) collectDamage() {
	d := s.dmgOf()
	fs := s.Fullscreen
	t := s.T

	// --- the piles: exact dirty columns plus box changes ---
	if !fs {
		s.trackPile(d, &d.ground, s.Ground)
		ids := map[int]bool{}
		for _, win := range s.Windows {
			if win.Pile == nil {
				continue
			}
			ids[win.ID] = true
			g := d.wpiles[win.ID]
			s.trackPile(d, &g, win.Pile)
			d.wpiles[win.ID] = g
		}
		for id, g := range d.wpiles {
			if !ids[id] {
				// The window (or its pile) vanished: its box is damage.
				d.add(g.prev)
				delete(d.wpiles, id)
			}
		}
	} else {
		// Fullscreen hides every pile; their boxes are damage once.
		if d.ground.seen {
			d.add(d.ground.prev)
			d.ground = damageGroup{}
		}
		for id, g := range d.wpiles {
			d.add(g.prev)
			delete(d.wpiles, id)
		}
	}

	// --- the animated content, element by element ---
	d.frame = s.frame
	if !fs {
		for i := range s.Particles.Clumps {
			c := &s.Particles.Clumps[i]
			d.clumps.track(d, c, rectF{c.X - 8, c.Y - 8, c.X + 8, c.Y + 8}, true, 1)
		}
		d.clumps.sweep(d)

		for _, b := range s.Balls.List {
			d.balls.track(d, b, ballBox(b), !b.Hidden && ballAnim(b, t), 1)
		}
		d.balls.sweep(d)

		for _, g := range s.Festive.Gifts {
			d.gifts.track(d, g, giftBox(g), !g.Hidden && giftAnim(g), 1)
		}
		d.gifts.sweep(d)

		for _, b := range s.Buddies.List {
			q := 2
			if b == s.Buddies.Dragged {
				q = 1 // a dragged buddy must stick to the cursor
			}
			d.buddies.track(d, b, buddyBox(b), !b.Hidden && buddyAnim(b), q)
			if cn := b.Cannon; cn != nil {
				d.cannons.track(d, cn, cannonBox(cn), true, 1)
			}
			if p := b.Prize; p != nil {
				d.prizes.track(d, p, prizeBox(p), true, 1)
			}
		}
		d.buddies.sweep(d)
		d.cannons.sweep(d)
		d.prizes.sweep(d)

		for _, tr := range s.Festive.Trees {
			d.trees.track(d, tr, treeBox(tr), !tr.Hidden && treeAnim(tr), 4)
		}
		d.trees.sweep(d)
	} else {
		d.clumps.hideAll(d)
		d.balls.hideAll(d)
		d.gifts.hideAll(d)
		d.buddies.hideAll(d)
		d.cannons.hideAll(d)
		d.prizes.hideAll(d)
		d.trees.hideAll(d)
	}

	// Bursts and fireworks draw over fullscreen too. The box follows the
	// spark along its ease-out path instead of spanning the whole flight:
	// erase works off the union with the previous box, so the constant
	// 160×130 rectangle was dozens of times the pixels the spark can
	// actually touch.
	for i := range s.Particles.Bursts {
		b := &s.Particles.Bursts[i]
		k := math.Min(1, (t-b.Born)/b.Dur)
		ease := 1 - (1-k)*(1-k)
		x := b.X0 + b.Dx*ease
		y := b.Y0 + b.Dy*ease
		r := b.Size + 6 // the glyph or the dot plus AA
		d.bursts.track(d, b, rectF{x - r, y - r, x + r, y + r}, true, 1)
	}
	for i := range s.Particles.Fireworks {
		f := &s.Particles.Fireworks[i]
		k := math.Min(1, (t-f.Born)/f.Dur)
		ease := 1 - (1-k)*(1-k)
		x := f.X0 + f.Dx*ease
		y := f.Y0 + f.Dy*ease
		r := f.Size*2 + 6 // the glow reaches about twice the size
		d.bursts.track(d, f, rectF{x - r, y - r, x + r, y + r}, true, 1)
	}
	d.bursts.sweep(d)

	// Garlands: the wires repaint only when they change; the bulbs twinkle
	// all the time and damage per bulb.
	garlands := make([]*Garland, 0, len(s.Festive.WindowGarlands)+1)
	if g := s.Festive.TopGarland; g != nil {
		garlands = append(garlands, g)
	}
	for _, g := range s.Festive.WindowGarlands {
		garlands = append(garlands, g)
	}
	for _, g := range garlands {
		d.garwires.track(d, g, garlandWireBox(g), false, 1)
		for _, b := range g.Bulbs {
			d.bulbs.track(d, b, bulbBox(g, b), !b.Hidden && bulbAnim(b), 4)
		}
	}
	d.garwires.sweep(d)
	d.bulbs.sweep(d)

	// Top effects and the meteor.
	for _, fx := range s.Festive.Fx {
		// sparkle 的光晕半径到 R·2.5，中心还要漂移 (Dx,Dy)；ring 最大
		// 半径 16·5.5=88 加描边；mdust 光晕 R·2.2。
		r := 12.0
		if fx.Kind == "ring" {
			r = 92
		} else if fx.Kind == "sparkle" {
			r = fx.R*2.5 + math.Max(math.Abs(fx.Dx), math.Abs(fx.Dy)) + 3
		} else if fx.Kind == "mdust" {
			r = fx.R*2.2 + 3
		}
		d.fx.track(d, fx, rectF{fx.X - r, fx.Y - r, fx.X + r, fx.Y + r}, true, 1)
	}
	if m := s.Festive.Meteor; m != nil {
		// drawMeteorArt 的光晕半径 8.5，但彗尾是拖到头后 -0.36·(Dx,Dy)
		// 的粗线（速度分量最高 ±500/±195，尾端偏移可达 ±180/±70）。
		// 损伤框必须连尾巴一起罩住，否则尾巴画进合并矩形后无处可擦。
		tx := -m.Dx * 0.36
		ty := -m.Dy * 0.36
		x0 := math.Min(0, tx) - 13
		x1 := math.Max(0, tx) + 13
		y0 := math.Min(0, ty) - 13
		y1 := math.Max(0, ty) + 13
		d.fx.track(d, m, rectF{m.X + x0, m.Y + y0, m.X + x1, m.Y + y1}, true, 1)
	}
	d.fx.sweep(d)

	// Plows, sparkles and the reindeer (hidden under fullscreen).
	if !fs {
		for _, sw := range s.Festive.Sweepers {
			d.plows.track(d, sw, rectF{sw.X - 100, sw.Y - 30, sw.X + 100, sw.Y + 70}, true, 1)
		}
		for _, sp := range s.Festive.Sparkles {
			// 光晕半径到 R·2≈6，位置本身随帧移动（擦除靠 prev∪cur 的
			// 并集覆盖），半径余量 9 盖住光晕和 AA。
			d.plows.track(d, sp, rectF{sp.X - 9, sp.Y - 9, sp.X + 9, sp.Y + 9}, true, 1)
		}
		if rn := s.Festive.Reindeer; rn != nil {
			d.plows.track(d, rn, rectF{rn.X - 210, rn.Y - 50, rn.X + 210, rn.Y + 60}, true, 1)
		}
		d.plows.sweep(d)
	} else {
		d.plows.hideAll(d)
	}
}

// garlandBox: the box one garland spans: the wire sags Sag below the
// attach line, the bulbs and their glow hang lower.
func garlandBox(g *Garland) rectF {
	return rectF{g.X - 8, g.Y - g.Wire.Sag - 26, g.X + g.Width + 8, g.Y + 12}
}

// trackPile emits the damage of one pile: the strips of the columns whose
// rendered height changed, plus its box when the box itself moved or the
// pile appeared.
func (s *Scene) trackPile(d *damage, g *damageGroup, p *Pile) {
	box := pileBox(p)
	changed := !g.seen || box != g.prev
	if changed {
		d.add(rectUnion(g.prev, box))
	}
	g.prev = box
	g.seen = true

	c0, c1 := p.DirtyRange()
	if c0 < 0 {
		return
	}
	// The strip must cover everything the snowfall ever painted in these
	// columns, not just what is there now: the erase pass starts from
	// scratch inside the rectangle, so an art pixel painted by taller snow
	// (or by a neighbour's slope before Relax levelled it) that falls
	// outside the strip survives forever — the same ghost mechanism as the
	// gift trails. The snowline rarely drops: grow the high-water mark,
	// never shrink it. A plow wipe or a clear re-seeds it through the
	// box-change union above (they zero the columns, shrinking nothing
	// that was not already overpainted).
	maxH := float64(p.hwater[c0])
	for c := c0; c < c1; c++ {
		if float64(p.hwater[c]) > maxH {
			maxH = float64(p.hwater[c])
		}
		if float64(p.H[c]) > maxH {
			maxH = float64(p.H[c])
		}
	}
	if maxH < 1 {
		maxH = 1 // a column that just emptied still has to be repainted
	}
	// Horizontally the strip must reach everything the bitmap re-render
	// can change, not just the dirty columns: renderStrip expands its
	// re-rendered pixel span ±3 past the column range (stroke caps and
	// the AA fringe of the rim glow reach there), so a narrower damage
	// strip leaves the framebuffer showing the pre-change rim/body edge
	// pixels of the margins forever — golden rim smudges that no later
	// repaint ever erases.
	d.add(rectF{
		p.MinX + float64(c0)*ColW - 3, p.TopY - 2,
		p.MinX + float64(c1)*ColW + 3, p.TopY + maxH + 4,
	})
	p.ResetDirty()
}

// ConsumeDamage returns the damage accumulated since the last call as
// pixel rectangles in screen coordinates (origin top-left, y down), and
// resets it. Overlapping rectangles are not merged — the renderer merges.
func (s *Scene) ConsumeDamage() []vec.Rect {
	d := s.dmgOf()
	out := make([]vec.Rect, 0, len(d.rects)+1)
	h := s.Height
	if d.invalid {
		out = append(out, vec.Rect{X1: int(s.Width), Y1: int(s.Height)})
	}
	for _, r := range d.rects {
		sx0 := int(math.Floor(r.x0))
		sx1 := int(math.Ceil(r.x1))
		sy0 := int(math.Floor(h - r.y1))
		sy1 := int(math.Ceil(h - r.y0))
		rc := vec.Rect{X0: sx0, Y0: sy0, X1: sx1, Y1: sy1}.Intersect(vec.Rect{X1: int(s.Width), Y1: int(s.Height)})
		if !rc.Empty() {
			out = append(out, rc)
		}
	}
	d.rects = d.rects[:0]
	d.invalid = false
	return out
}

// VisibleScreenBoxes returns the boxes of everything the scene draws right
// now (except the falling flakes, which the renderer boxes itself), as
// pixel rectangles in screen coordinates (origin top-left, y down). The
// XShape bounding region of the shape-mode overlay covers exactly these.
func (s *Scene) VisibleScreenBoxes() []vec.Rect {
	fs := s.Fullscreen
	var boxes []rectF
	add := func(r rectF) {
		if !r.empty() {
			boxes = append(boxes, r)
		}
	}
	if s.Paused {
		return nil
	}
	// The night band is always on (Festive.DrawNight draws it even in
	// fullscreen).
	bandH := math.Max(120, 0.20*s.Height)
	add(rectF{0, s.Height - bandH, s.Width, s.Height})
	if !fs {
		if b := pileBox(s.Ground); !b.empty() {
			add(b)
		}
		for _, win := range s.Windows {
			if win.Pile != nil {
				add(pileBox(win.Pile))
			}
		}
		for _, b := range s.Balls.List {
			add(ballBox(b))
		}
		for _, g := range s.Festive.Gifts {
			add(giftBox(g))
		}
		for _, b := range s.Buddies.List {
			add(buddyBox(b))
		}
		for _, tr := range s.Festive.Trees {
			add(treeBox(tr))
		}
		for i := range s.Particles.Clumps {
			c := &s.Particles.Clumps[i]
			add(rectF{c.X - 8, c.Y - 8, c.X + 8, c.Y + 8})
		}
		for _, sw := range s.Festive.Sweepers {
			add(rectF{sw.X - 100, sw.Y - 30, sw.X + 100, sw.Y + 70})
		}
		if rn := s.Festive.Reindeer; rn != nil {
			add(rectF{rn.X - 210, rn.Y - 50, rn.X + 210, rn.Y + 60})
		}
	}
	if g := s.Festive.TopGarland; g != nil && !g.Hidden {
		add(garlandBox(g))
	}
	for _, g := range s.Festive.WindowGarlands {
		if !g.Hidden {
			add(garlandBox(g))
		}
	}
	for _, b := range s.Particles.Bursts {
		add(rectF{b.X0 - 80, b.Y0 - 30, b.X0 + 80, b.Y0 + 100})
	}
	for _, b := range s.Particles.Fireworks {
		add(rectF{b.X0 - 80, b.Y0 - 80, b.X0 + 80, b.Y0 + 80})
	}
	for _, fx := range s.Festive.Fx {
		// sparkle 的光晕半径到 R·2.5，中心还要漂移 (Dx,Dy)；ring 最大
		// 半径 16·5.5=88 加描边；mdust 光晕 R·2.2。
		r := 12.0
		if fx.Kind == "ring" {
			r = 92
		} else if fx.Kind == "sparkle" {
			r = fx.R*2.5 + math.Max(math.Abs(fx.Dx), math.Abs(fx.Dy)) + 3
		} else if fx.Kind == "mdust" {
			r = fx.R*2.2 + 3
		}
		add(rectF{fx.X - r, fx.Y - r, fx.X + r, fx.Y + r})
	}
	if m := s.Festive.Meteor; m != nil {
		add(rectF{m.X - 26, m.Y - 26, m.X + 26, m.Y + 26})
	}

	out := make([]vec.Rect, 0, len(boxes))
	h := s.Height
	for _, r := range boxes {
		sx0 := int(math.Floor(r.x0))
		sx1 := int(math.Ceil(r.x1))
		sy0 := int(math.Floor(h - r.y1))
		sy1 := int(math.Ceil(h - r.y0))
		rc := vec.Rect{X0: sx0, Y0: sy0, X1: sx1, Y1: sy1}.Intersect(vec.Rect{X1: int(s.Width), Y1: int(s.Height)})
		if !rc.Empty() {
			out = append(out, rc)
		}
	}
	return out
}
