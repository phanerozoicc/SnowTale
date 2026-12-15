package scene

import (
	"math"

	"github.com/zeyu-snowtale/SnowTale/linux/x11/internal/vec"
)

// pose: the animated pose of one buddy, all angles in radians, hop/offsets
// in body units — the SKAction-driven transforms of the macOS app computed
// from the scene clock.
func (c *Crew) pose(b *Buddy) *BuddyPose {
	s := c.Scene
	t := s.T
	pose := &BuddyPose{SquashX: 1, SquashY: 1}

	// The kind-specific loops (lines 169, 221): the puppy's tail wags 0.36 s,
	// the penguin's wing flaps 0.56 s — triangle waves.
	if b.Kind == 0 {
		ph := math.Mod(t, 0.36) / 0.18
		k := ph
		if ph >= 1 {
			k = 2 - ph
		}
		pose.Tail = -0.22 + (0.28-(-0.22))*k
	} else if b.Kind == 1 {
		ph := math.Mod(t, 0.56) / 0.28
		k := ph
		if ph >= 1 {
			k = 2 - ph
		}
		pose.Wing = -0.14 + (0.22-(-0.14))*k
	}

	if b == c.Dragged {
		// The drag squash (lines 1002-1027).
		vx := c.dragVelX
		vy := c.dragVelY
		spd := math.Hypot(vx, vy)
		stretch := math.Min(0.30, spd/1500.0)
		wob := math.Sin(t*26) * 0.11 * math.Min(1, b.JellyWobbleT*2.2+stretch*2.5)
		sx := 1 - stretch*0.6
		if math.Abs(vx) > math.Abs(vy) {
			sx = 1 + stretch
		}
		sx += wob
		pose.SquashX = sx
		pose.SquashY = 1.0 / math.Max(0.74, math.Min(1.36, sx))
		pose.Lean = clampf(-vx*0.00055, -0.40, 0.40)
		pose.Paw = math.Sin(t*16) * 0.42
		return pose
	}

	if b.WallSide != 0 {
		pose.Lean = -math.Pi / 2
		pose.Hop = math.Abs(math.Sin(t*7.5)) * 2
		pose.Paw = math.Sin(t*10) * 0.45
	} else if b.Falling {
		if b.HasParachute {
			pose.Lean = math.Sin(t*3.1+float64(b.Kind)) * 0.14 // the sway (§4.5)
		} else {
			pose.Lean = clampf(-b.Vx*0.00085, -0.36, 0.36) // the air lean
		}
	} else if t < b.CannonActiveUntil {
		// Manning the cannon: the pose is held (1199-1204).
	} else if b.CelebrateUntil > 0 && t < b.CelebrateUntil {
		ph := (t - b.CelebrateStart) / 1.65 * 3
		pose.Hop = math.Abs(math.Sin(ph*math.Pi)) * (18 / buddyBodyScale)
	} else if b.CarryUntil > 0 && t >= b.CarryStart {
		ph := (t - b.CarryStart) / 0.85 * 2
		pose.Hop = math.Abs(math.Sin(ph*math.Pi)) * (12 / buddyBodyScale)
	} else if b.Action == "stroll" {
		dancing := 1.0
		if s.Settings.MusicPlaying {
			dancing = 1.45
		}
		danceMul := dancing
		if b.RushingToGift {
			danceMul = 1.55
		}
		hopFreq := 10.5
		if b.RushingToGift {
			hopFreq = 16.5
		}
		phase := t*hopFreq + float64(b.Kind)*1.4
		pose.Hop = math.Abs(math.Sin(phase)) * 3.0 * danceMul
		pose.Lean = math.Sin(phase) * 0.05 * danceMul
	} else if b.Action == "idle" {
		pose.Hop = math.Abs(math.Sin(t*3.2+float64(b.Kind))) * 1.0
	} else if b.Action == "buildSnowman" {
		pose.Hop = math.Abs(math.Sin(t*12)) * 2.5 // line 1523
	}

	// The reaction spin: a full turn over 0.46 s (line 508).
	if b.SpinT >= 0 {
		pose.Lean += (b.SpinT / 0.46) * math.Pi * 2
	}

	// The squash reaction: 0.76 -> 1.12 -> 1.0 over 0.08/0.12/0.08 s.
	if b.SquashT >= 0 {
		sy := 1.0
		if b.SquashT < 0.08 {
			sy = 1 - (1-0.76)*(b.SquashT/0.08)
		} else if b.SquashT < 0.20 {
			sy = 0.76 + (1.12-0.76)*((b.SquashT-0.08)/0.12)
		} else {
			sy = 1.12 - 0.12*((b.SquashT-0.20)/0.08)
		}
		pose.SquashY *= sy
		pose.SquashX *= 1 / math.Max(0.74, math.Min(1.36, sy))
	}

	// The jelly wobble (lines 1028-1037).
	if b.JellyWobbleT > 0 {
		damp := b.JellyWobbleT / 0.60
		wob := math.Sin(t*30) * 0.18 * damp
		pose.SquashX *= 1 + wob
		pose.SquashY *= 1 - wob*0.85
	}

	// The paw: the throw wind-up wins, then the unwrapping wave, then the cannon wave.
	if t-b.TossAnimT < 0.33 {
		k := t - b.TossAnimT
		if k < 0.09 {
			pose.Paw = 0.9 * (k / 0.09)
		} else if k < 0.21 {
			pose.Paw = 0.9 - 1.5*((k-0.09)/0.12)
		} else {
			pose.Paw = -0.6 + 0.6*((k-0.21)/0.12)
		}
	} else if t-b.WaveT < 1.12 {
		k := math.Mod(t-b.WaveT, 0.28)
		if k < 0.14 {
			pose.Paw = 0.95 - 1.2*(k/0.14)
		} else {
			pose.Paw = -0.25 + 1.2*((k-0.14)/0.14)
		}
	} else if b.Cannon != nil && b.Cannon.Fired && t-b.Cannon.FireT < 0.46 {
		k := t - b.Cannon.FireT
		if k < 0.16 {
			pose.Paw = 0.85 * (k / 0.16)
		} else if k < 0.32 {
			pose.Paw = 0.85 - 1.1*((k-0.16)/0.16)
		} else {
			pose.Paw = -0.25 + 0.25*((k-0.32)/0.14)
		}
	}
	return pose
}

// popScale: the pop-in scale of spawnSingleBuddy (lines 55-58).
func (c *Crew) popScale(b *Buddy) float64 {
	if !b.Pop {
		return 1
	}
	k := c.Scene.T - b.BornT
	if k >= 0.28 {
		return 1
	}
	if k < 0 {
		return 0.1
	}
	if k < 0.16 {
		return 0.1 + (1.18-0.1)*(k/0.16)
	}
	return 1.18 - 0.18*((k-0.16)/0.12)
}

// Draw renders the crew.
func (c *Crew) Draw(cr *vec.Ctx) {
	s := c.Scene
	t := s.T
	for _, b := range c.List {
		if b.Hidden {
			continue
		}

		// The cannon sits behind the buddy (z 8.6 vs the buddy's 9).
		if b.Cannon != nil {
			c.drawCannon(cr, b)
		}

		// The parachute is at z -0.3 in root space (behind the buddy, lines 897-952).
		if b.HasParachute {
			cr.Save()
			cr.Translate(b.X, b.Y)
			sway := math.Sin(t*3.1+float64(b.Kind)) * 0.14 * 0.55
			cr.Rotate(sway)
			cr.Scale(buddyBodyScale, buddyBodyScale)
			k := b.ParachuteT
			openK := 1.0
			if k < 0.14 {
				openK = 0.15 + (1.08-0.15)*(k/0.14)
			} else if k < 0.24 {
				openK = 1.08 - 0.08*((k-0.14)/0.10)
			}
			DrawParachute(cr, openK)
			cr.Restore()
		}

		cr.Save()
		cr.Translate(b.X, b.Y)
		scale := c.popScale(b) * buddyBodyScale
		alpha := 1.0
		if b.Dying {
			k := clampf(b.DieT/0.22, 0, 1)
			scale *= 1 - 0.92*k
			alpha = 1 - k
		}
		// The gift-carry mirror flip: scaleX flips in 0.14 s steps (Appendix A).
		flip := 1.0
		if b.CarryUntil > 0 && t >= b.CarryStart {
			if int(math.Floor((t-b.CarryStart)/0.14))%2 == 0 {
				flip = -1
			}
		}
		cr.Scale(b.Dir*flip*scale, scale)
		pose := c.pose(b)
		if alpha >= 1 {
			drawBuddySprites(cr, b.Kind, pose, 1)
		} else {
			// The fade needs a group so the whole body fades as one.
			// Dying is a fraction of a second; the vector drawing is
			// cheap enough there.
			cr.PushGroup()
			DrawBuddy(cr, b.Kind, pose)
			cr.PopGroupToSource()
			cr.PaintWithAlpha(alpha)
		}
		cr.Restore()

		// The mini prize of an unwrapped gift: rises 38 pt, grows, wiggles.
		if b.Prize != nil {
			p := b.Prize
			age := t - p.BornT
			rise := math.Min(1, age/0.55)
			grow := 1.15
			if age < 0.55 {
				grow = 0.2 + (1.15-0.2)*rise
			}
			wiggle := 0.0
			if age < 1.1 {
				wiggle = math.Sin(age*math.Pi*4/0.55) * 0.16
			}
			cr.Save()
			cr.Translate(p.X, p.Y+38*rise)
			cr.Rotate(wiggle)
			cr.Scale(grow, grow)
			DrawMiniPrize(cr, p.Kind)
			cr.Restore()
		}
	}

	// Canopies floating away after a landing (lines 954-972): 0.45 s of wind drift.
	for _, b := range c.List {
		f := b.ParachuteFloat
		if f == nil {
			continue
		}
		k := (t - f.Since) / 0.45
		if k >= 1 {
			b.ParachuteFloat = nil
			continue
		}
		cr.Save()
		cr.Translate(f.X+f.Dx*k, f.Y+24*k)
		shrink := 1 - 0.35*k
		cr.Scale(buddyBodyScale*shrink, buddyBodyScale*shrink)
		DrawParachute(cr, 1)
		cr.Restore()
	}
}

// drawCannon: the cannon node (Appendix B) — pop-in, aim, recoil after the
// shot, gone after +1.54 s.
func (c *Crew) drawCannon(cr *vec.Ctx, b *Buddy) {
	s := c.Scene
	cn := b.Cannon
	t := s.T
	age := t - cn.BornT
	scale := buddyBodyScale
	if age < 0.14 {
		scale *= 0.1 + (1.12-0.1)*(age/0.14)
	} else if age < 0.24 {
		scale *= 1.12 - 0.12*((age-0.14)/0.10)
	}
	if age > 1.30 {
		k := clampf((age-1.30)/0.24, 0, 1)
		scale *= 1 - 0.9*k
	}
	recoil := 0.0
	if cn.Fired {
		k := t - cn.FireT
		if k < 0.07 {
			recoil = -4.5 * (k / 0.07)
		} else if k < 0.25 {
			recoil = -4.5 + 4.5*((k-0.07)/0.18)
		}
	}
	cr.Save()
	cr.Translate(cn.X+cn.Dir*recoil, cn.Y)
	cr.Scale(cn.Dir*scale, scale)
	DrawCannon(cr, cn.Aim, !cn.Fired)
	cr.Restore()
}

// ----- the crew coordinator (MultiDisplay.swift), one for the whole computer -----

// Visit pace (MultiDisplay.swift:765-772): uniform random seconds before
// the first visit from a display and between the later ones.
var visitPace = [3][4]float64{
	{150, 240, 240, 420}, // 0 少
	{45, 80, 100, 200},   // 1 中
	{18, 36, 36, 80},     // 2 多
}

// Coordinator: the crew coordinator — one for the whole computer.
type Coordinator struct {
	Scenes       []*Scene
	Clock        float64
	NextVisitAt  map[int]float64
	CrewSettled  bool
	rand         *mulberry32
	SettingsFunc func() *Settings
	Log          func(string)
}

// NewCoordinator creates the coordinator.
func NewCoordinator(settings func() *Settings, seed uint32) *Coordinator {
	return &Coordinator{
		NextVisitAt:  map[int]float64{},
		rand:         newRand(seed),
		SettingsFunc: settings,
	}
}

func (cd *Coordinator) rnd(a, b float64) float64 {
	return a + (b-a)*cd.rand.next()
}

func (cd *Coordinator) settings() *Settings {
	if cd.SettingsFunc != nil {
		return cd.SettingsFunc()
	}
	return nil
}

// crewShares (MultiDisplay.swift:993-997): each display's share of the crew, by area.
func (cd *Coordinator) shares() []float64 {
	areas := make([]float64, len(cd.Scenes))
	total := 0.0
	for i, sc := range cd.Scenes {
		areas[i] = math.Max(1, sc.Width*sc.Height)
		total += areas[i]
	}
	if total == 0 {
		total = 1
	}
	for i := range areas {
		areas[i] /= total
	}
	return areas
}

// crewTargets (MultiDisplay.swift:1003-1017): largest-remainder
// apportionment by area.
func (cd *Coordinator) targets(total int) []int {
	shares := cd.shares()
	n := len(cd.Scenes)
	out := make([]int, n)
	if total <= 0 || n == 0 {
		return out
	}
	quotas := make([]float64, n)
	left := total
	for i := range quotas {
		quotas[i] = float64(total) * shares[i]
		out[i] = int(math.Floor(quotas[i]))
		left -= out[i]
	}
	// Largest remainder first; ties go to the larger share.
	order := make([]int, n)
	for i := range order {
		order[i] = i
	}
	for i := 0; i < n; i++ {
		for j := i + 1; j < n; j++ {
			a, b := order[i], order[j]
			ra := quotas[a] - float64(out[a])
			rb := quotas[b] - float64(out[b])
			if rb > ra || (ra == rb && shares[b] > shares[a]) {
				order[i], order[j] = order[j], order[i]
			}
		}
	}
	for i := 0; i < left && i < len(order); i++ {
		out[order[i]]++
	}
	return out
}

// furthest (MultiDisplay.swift:1021-1026): the display most above or below
// its target for this kind; exact ties go to the LATER index.
func furthest(counts, targets []int, over bool) int {
	best := -1
	bestD := 0
	for i := range counts {
		d := counts[i] - targets[i]
		if over {
			if d > 0 && d >= bestD {
				bestD = d
				best = i
			}
		} else {
			if d < 0 && d <= bestD {
				bestD = d
				best = i
			}
		}
	}
	return best
}

// SettleCrew (MultiDisplay.swift:930-959): re-split the crew over the
// displays, touching only the difference.
func (cd *Coordinator) SettleCrew() {
	settings := cd.settings()
	if settings == nil {
		return
	}
	cd.CrewSettled = true
	counts := settings.BuddyCounts
	if !settings.DockBuddyEnabled || len(cd.Scenes) == 0 {
		for _, sc := range cd.Scenes {
			sc.Buddies.RemoveAllBuddies()
		}
		return
	}
	for kind := 0; kind < BuddyKinds; kind++ {
		total := int(clampf(float64(counts[kind]), 0, buddyCountMax))
		targets := cd.targets(total)
		have := make([]int, len(cd.Scenes))
		for i, sc := range cd.Scenes {
			have[i] = sc.Buddies.CountOfKind(kind)
		}
		// Remove from the displays most above target.
		for {
			idx := furthest(have, targets, true)
			if idx < 0 {
				break
			}
			crew := cd.Scenes[idx].Buddies
			var victim *Buddy
			for i := len(crew.List) - 1; i >= 0; i-- {
				if crew.List[i].Kind == kind && !crew.List[i].Dying {
					victim = crew.List[i]
					break
				}
			}
			if victim == nil {
				break
			}
			crew.RemoveSingleBuddy(victim, true)
			have[idx]--
		}
		// Spawn on the displays most below target.
		for {
			idx := furthest(have, targets, false)
			if idx < 0 {
				break
			}
			crew := cd.Scenes[idx].Buddies
			crew.SpawnSingleBuddy(kind, have[idx], true)
			have[idx]++
		}
	}
}

// ResetDeadlines (visitPaceChanged): every display draws a fresh interval.
func (cd *Coordinator) ResetDeadlines() {
	cd.NextVisitAt = map[int]float64{}
}

// visitable: displays that may be visited — no fullscreen app, not paused (§6.2).
func (cd *Coordinator) visitable(scene *Scene) []*Scene {
	var out []*Scene
	for _, sc := range cd.Scenes {
		if sc != scene && !sc.Fullscreen && !sc.Paused {
			out = append(out, sc)
		}
	}
	return out
}

// neighbor (horizontalNeighbor, MultiDisplay.swift:714-726): frames whose
// vertical edges touch within 3 pt and whose y-spans overlap by at least 80
// pt (global coordinates, y down).
func (cd *Coordinator) neighbor(scene *Scene, side int) *Scene {
	f := scene.Frame
	if f == nil {
		return nil
	}
	aMinX := f.X
	aMaxX := f.X + f.W
	aMinY := f.Y
	aMaxY := f.Y + f.H
	for _, sc := range cd.Scenes {
		if sc == scene || sc.Frame == nil {
			continue
		}
		g := sc.Frame
		touch := false
		if side < 0 {
			touch = math.Abs(aMinX-(g.X+g.W)) <= 3
		} else {
			touch = math.Abs(aMaxX-g.X) <= 3
		}
		if !touch {
			continue
		}
		overlap := math.Min(aMaxY, g.Y+g.H) - math.Max(aMinY, g.Y)
		if overlap >= 80 {
			return sc
		}
	}
	return nil
}

// walkAcross (§6.3): a ground buddy pressed against a screen edge that a
// visitable neighbour shares crosses over with p = 0.72 per frame, walking
// in silently at the opposite edge — like the macOS original. Dropping by
// parachute here instead put the newcomer right inside the re-trigger
// zone (x ≤ 44): it kept migrating back and forth forever, and every
// crossing popped a burst at the same corner — endless explosions.
func (cd *Coordinator) walkAcross() {
	settings := cd.settings()
	if settings == nil || !settings.BuddyVisitingEnabled {
		return
	}
	for _, scene := range cd.Scenes {
		crew := scene.Buddies
		list := make([]*Buddy, len(crew.List))
		copy(list, crew.List)
		for _, b := range list {
			if b.Falling || b.Dying || b.WallSide != 0 || b.WindowPile != nil ||
				b == crew.Dragged || b.MigrateCooldown > 0 {
				continue
			}
			side := 0
			if b.X <= 44 {
				side = -1
			} else if b.X >= scene.Width-44 {
				side = 1
			} else {
				continue
			}
			neighbor := cd.neighbor(scene, side)
			if neighbor == nil || neighbor.Fullscreen || neighbor.Paused {
				continue
			}
			if cd.rnd(0, 1) >= 0.72 {
				continue
			}
			entryX := neighbor.Width - 10
			dir := -1.0
			if side > 0 {
				entryX = 10
				dir = 1
			}
			crew.RemoveSingleBuddy(b, false)
			neighbor.Buddies.SpawnMigratedBuddy(b.Kind, entryX, 0, dir)
		}
	}
}

// parachuteVisits (maybeSendBuddyVisiting, MultiDisplay.swift:785-806).
func (cd *Coordinator) parachuteVisits() {
	settings := cd.settings()
	if settings == nil || !settings.BuddyVisitingEnabled {
		return
	}
	pi := int(clampf(float64(settings.BuddyVisitFrequency), 0, 2))
	pace := visitPace[pi]
	for _, scene := range cd.Scenes {
		if scene.Fullscreen || scene.Paused {
			continue
		}
		key := scene.Index
		visitable := cd.visitable(scene)
		if len(visitable) == 0 {
			continue
		}
		if _, ok := cd.NextVisitAt[key]; !ok {
			cd.NextVisitAt[key] = cd.Clock + cd.rnd(pace[0], pace[1])
			continue
		}
		if cd.Clock < cd.NextVisitAt[key] {
			continue
		}
		crew := scene.Buddies
		here := len(crew.List)
		var fewer []*Scene
		for _, sc := range visitable {
			if len(sc.Buddies.List) < here {
				fewer = append(fewer, sc)
			}
		}
		targets := fewer
		if len(fewer) == 0 {
			allEqual := true
			for _, sc := range visitable {
				if len(sc.Buddies.List) != here {
					allEqual = false
					break
				}
			}
			if allEqual {
				targets = visitable
			}
		}
		if len(targets) == 0 {
			continue
		}
		travellers := crew.Travellers(false)
		if len(travellers) == 0 {
			continue
		}
		target := targets[int(cd.rnd(0, 1)*float64(len(targets)))%len(targets)]
		buddy := travellers[int(cd.rnd(0, 1)*float64(len(travellers)))%len(travellers)]
		cd.NextVisitAt[key] = cd.Clock + cd.rnd(pace[2], pace[3])
		cd.parachute(buddy, scene, target)
	}
}

// parachute: instant removal, a parachute drop at rnd x.
func (cd *Coordinator) parachute(buddy *Buddy, from, to *Scene) {
	margin := 70.0
	x := to.Width * 0.5
	if to.Width > 180 {
		x = cd.rnd(margin, to.Width-margin)
	}
	from.Buddies.RemoveSingleBuddy(buddy, false)
	to.Buddies.SpawnParachutingBuddy(buddy.Kind, x)
}

// Tick: every frame — walk-across first, then the parachute visit deadlines.
func (cd *Coordinator) Tick(dt float64) {
	if dt <= 0 {
		return
	}
	cd.Clock += dt
	cd.walkAcross()
	cd.parachuteVisits()
}

// SendVisitNow: one parachute visit right now — onto the display the user
// clicked on when possible. Does NOT check buddyVisitingEnabled.
func (cd *Coordinator) SendVisitNow(hereIndex int) (kind, from, to int, ok bool) {
	scenes := cd.Scenes
	var free []*Scene
	for _, sc := range scenes {
		if !sc.Fullscreen && !sc.Paused {
			free = append(free, sc)
		}
	}
	if len(free) < 2 {
		return 0, 0, 0, false
	}
	var here *Scene
	if hereIndex >= 0 && hereIndex < len(scenes) {
		here = scenes[hereIndex]
	}
	for pass := 0; pass < 2; pass++ {
		ignoreCooldown := pass == 1
		type candidate struct {
			scene *Scene
			buddy *Buddy
		}
		var candidates []candidate
		for _, sc := range scenes {
			for _, b := range sc.Buddies.Travellers(ignoreCooldown) {
				candidates = append(candidates, candidate{sc, b})
			}
		}
		for i := len(candidates) - 1; i > 0; i-- {
			j := int(cd.rnd(0, 1) * float64(i+1))
			candidates[i], candidates[j] = candidates[j], candidates[i]
		}
		for _, cand := range candidates {
			var target *Scene
			if here != nil && cand.scene != here && !here.Fullscreen && !here.Paused {
				target = here
			} else {
				visitable := cd.visitable(cand.scene)
				if len(visitable) > 0 {
					target = visitable[int(cd.rnd(0, 1)*float64(len(visitable)))%len(visitable)]
				}
			}
			if target == nil || target == cand.scene {
				continue
			}
			fromIndex := indexOfScene(scenes, cand.scene)
			toIndex := indexOfScene(scenes, target)
			cd.parachute(cand.buddy, cand.scene, target)
			return cand.buddy.Kind, fromIndex, toIndex, true
		}
	}
	return 0, 0, 0, false
}

func indexOfScene(scenes []*Scene, sc *Scene) int {
	for i, o := range scenes {
		if o == sc {
			return i
		}
	}
	return -1
}
