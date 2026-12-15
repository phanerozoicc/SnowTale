package scene

import (
	"testing"
)

// spawnVictim: one buddy at rest on the ground, no spawn burst particles.
func spawnVictim(s *Scene) *Buddy {
	b := s.Buddies.SpawnSingleBuddy(1, 0, false)
	b.Action = "idle"
	b.Timer = 100
	return b
}

func TestCannonballScattersSnowman(t *testing.T) {
	s := testScene(800, 600)
	parts := s.Balls.BuildSnowman(s.Ground, 300, [3]float64{19, 14, 10})
	head := parts[2]
	b := s.Balls.Toss(head.X, head.Y, 0, 0, 10.5, true, s.Buddies.SpawnSingleBuddy(2, 0, false))
	s.Balls.Step(1.0 / 60)
	if indexOf(s.Balls.List, b) >= 0 {
		t.Error("the cannonball is gone (poofed)")
	}
	for i, part := range parts {
		if !part.Falling {
			t.Errorf("part %d is falling", i)
		}
		if part.Decor || part.DecorArms {
			t.Errorf("part %d keeps no decor", i)
		}
		if !part.BurstOnLand {
			t.Errorf("part %d shatters where it lands", i)
		}
		if part.Below != nil {
			t.Errorf("part %d is unstacked", i)
		}
		if part.Vx < -120-1e-9 || part.Vx > 120+1e-9 {
			t.Errorf("part %d vx %v outside rnd(-120, 120)", i, part.Vx)
		}
		if part.Vy < 90-1e-6 || part.Vy > 210+1e-9 {
			t.Errorf("part %d vy %v outside rnd(90, 210)", i, part.Vy)
		}
	}
	if len(s.Particles.Clumps) == 0 {
		t.Error("the poof spawned loose snow")
	}
}

func TestCannonballStartlesBuddy(t *testing.T) {
	s := testScene(800, 600)
	victim := spawnVictim(s)
	shooter := s.Buddies.SpawnSingleBuddy(3, 0, false)
	b := s.Balls.Toss(victim.X, victim.Y+18, 0, 0, 10.5, true, shooter)
	burstsBefore := len(s.Particles.Bursts)
	s.Balls.Step(1.0 / 60)
	if indexOf(s.Balls.List, b) >= 0 {
		t.Error("the cannonball is gone (poofed)")
	}
	if !victim.Falling {
		t.Error("the victim jumps")
	}
	if victim.Vy != 200 {
		t.Errorf("vy is 200, got %v", victim.Vy)
	}
	if len(s.Particles.Bursts) != burstsBefore+10 {
		t.Errorf("a star burst of 10 dots (hearts=false), got %d more", len(s.Particles.Bursts)-burstsBefore)
	} else if got := s.Particles.Bursts[len(s.Particles.Bursts)-1]; got.X0 != victim.X || got.Y0 != victim.Y+30 {
		t.Errorf("the burst is centred at (victim.x, victim.y+30), got (%v, %v)", got.X0, victim.Y+30)
	}
}

func TestUntargetedBallsPassThrough(t *testing.T) {
	s := testScene(800, 600)
	parts := s.Balls.BuildSnowman(s.Ground, 300, [3]float64{19, 14, 10})
	head := parts[2]
	victim := spawnVictim(s)

	// A snowball without a shooter (rolled/dropped) hits neither the
	// snowman nor the buddy.
	rolling := s.Balls.Toss(head.X, head.Y, 0, 0, 10.5, true, nil)
	s.Balls.Step(1.0 / 60)
	if indexOf(s.Balls.List, rolling) < 0 {
		t.Error("the shooter-less ball is still in flight")
	}
	for i, part := range parts {
		if part.Falling {
			t.Errorf("snowman part %d is untouched", i)
		}
	}
	if victim.Falling {
		t.Error("the buddy is untouched")
	}

	// Even a thrown ball ignores the shooter itself.
	own := s.Balls.Toss(victim.X, victim.Y+18, 0, 0, 10.5, true, victim)
	s.Balls.Step(1.0 / 60)
	if indexOf(s.Balls.List, own) < 0 {
		t.Error("the shooter's own ball is still in flight")
	}
	if victim.Falling {
		t.Error("the shooter is immune to its own ball")
	}
}

func TestVictimImmunityAfterFiring(t *testing.T) {
	s := testScene(800, 600)
	victim := spawnVictim(s)
	shooter := s.Buddies.SpawnSingleBuddy(3, 0, false)
	// macOS: t - victim.lastShotT > 0.7 — within 0.7 s of readying the
	// cannon the buddy cannot be hit.
	victim.LastShotT = s.T - 0.5
	b := s.Balls.Toss(victim.X, victim.Y+18, 0, 0, 10.5, true, shooter)
	s.Balls.Step(1.0 / 60)
	if indexOf(s.Balls.List, b) < 0 {
		t.Error("the ball flies on past an immune buddy")
	}
	if victim.Falling {
		t.Error("the immune buddy does not jump")
	}
}
