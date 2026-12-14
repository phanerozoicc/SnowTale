package scene

import (
	"testing"
)

func testScene(width, height float64) *Scene {
	s := NewScene(0, width, height, NewSettings(DefaultRawSettings()), 7)
	return s
}

func stepN(s *Scene, n int) {
	for i := 0; i < n; i++ {
		s.Step(1.0 / 60)
	}
}

func snowyGround(s *Scene, depth float64) {
	for c := 0; c < s.Ground.N; c++ {
		s.Ground.H[c] = float32(depth)
		if float64(s.Ground.Caps[c]) < depth+4 {
			s.Ground.Caps[c] = float32(depth + 4)
		}
	}
	s.Ground.recount()
}

func makeFlakes(s *Scene, count int) {
	s.Flakes.Resize(int(s.Width), int(s.Height))
	s.Flakes.Configure(SimConfig{Count: count, HasCount: true, Prefill: true, HasPrefill: true})
}

func TestWindowPileFollowsDrag(t *testing.T) {
	s := testScene(800, 600)
	s.SyncWindows([]WindowInfo{{ID: 1, Rect: WinRect{200, 100, 600, 300}}})
	pile := s.Windows[0].Pile
	if pile == nil {
		t.Fatal("pile exists")
	}
	near(t, pile.TopY, 300, 0.01, "at the window top edge")
	near(t, pile.MinX, 200+6.5, 0.01, "inset 6.5")
	near(t, pile.Width, 400-13, 0.01, "width minus insets")
	pile.H[pile.ColAt(400)] = 5
	pile.Total = 5
	before := pile.Total
	s.Dt = 1.0 / 30
	s.SyncWindows([]WindowInfo{{ID: 1, Rect: WinRect{260, 100, 660, 300}}})
	if pile.Total >= before {
		t.Error("snow thrown off")
	}
	if s.Particles.Count() == 0 {
		t.Error("clumps flying")
	}
	near(t, pile.MinX, 260+6.5, 0.01, "pile followed")
}

func TestWindowResizeDropsSnow(t *testing.T) {
	s := testScene(800, 600)
	s.SyncWindows([]WindowInfo{{ID: 1, Rect: WinRect{200, 100, 600, 300}}})
	pile := s.Windows[0].Pile
	pile.H[pile.ColAt(400)] = 5
	pile.Total = 5
	s.SyncWindows([]WindowInfo{{ID: 1, Rect: WinRect{200, 100, 640, 300}}})
	if s.Windows[0].Pile == pile {
		t.Error("new pile")
	}
	near(t, s.Windows[0].Pile.Total, 0, 0.01, "empty")
}

func TestWindowCloseReleasesClumps(t *testing.T) {
	s := testScene(800, 600)
	s.SyncWindows([]WindowInfo{{ID: 1, Rect: WinRect{200, 100, 600, 300}}})
	pile := s.Windows[0].Pile
	pile.H[pile.ColAt(400)] = 5
	pile.Total = 5
	s.SyncWindows(nil)
	if len(s.Windows) != 0 {
		t.Error("gone")
	}
	if s.Particles.Count() == 0 {
		t.Error("clumps released")
	}
}

func TestSmallAndBackdropWindowsGetNoPile(t *testing.T) {
	s := testScene(800, 600)
	s.SyncWindows([]WindowInfo{
		{ID: 1, Rect: WinRect{0, 0, 60, 30}},
		{ID: 2, Rect: WinRect{0, 0, 800, 600}},
	})
	for _, w := range s.Windows {
		if w.Pile != nil {
			t.Errorf("window %d has no pile", w.ID)
		}
	}
}

func TestOcclusionAcrossWindows(t *testing.T) {
	s := testScene(800, 600)
	s.SyncWindows([]WindowInfo{{ID: 1, Rect: WinRect{200, 100, 600, 300}}})
	pile := s.Windows[0].Pile
	pile.H[pile.ColAt(400)] = 5
	pile.Total = 5
	s.SyncWindows([]WindowInfo{
		{ID: 2, Rect: WinRect{350, 260, 700, 500}},
		{ID: 1, Rect: WinRect{200, 100, 600, 300}},
	})
	under := s.Windows[1]
	if under.Pile != pile {
		t.Error("pile survives")
	}
	if pile.Occ[pile.ColAt(400)] != 1 {
		t.Error("column occluded")
	}
	near(t, pile.Total, 0, 0.01, "snow silently gone")
	s.SyncWindows([]WindowInfo{{ID: 1, Rect: WinRect{200, 100, 600, 300}}})
	if pile.Occ[pile.ColAt(400)] != 0 {
		t.Error("no longer occluded")
	}
	near(t, pile.Total, 0, 0.01, "snow stays gone")
}

func TestSnowSurfaceFindsWindowPiles(t *testing.T) {
	s := testScene(800, 600)
	snowyGround(s, 8)
	s.SyncWindows([]WindowInfo{{ID: 1, Rect: WinRect{200, 100, 600, 300}}})
	pile := s.Windows[0].Pile
	pile.H[pile.ColAt(400)] = 4
	pile.Total = 4
	hit, c := s.SnowSurface(400, 320, 290)
	if hit != pile {
		t.Error("window pile hit")
	}
	near(t, float64(hit.H[c])+hit.TopY, 304, 0.01, "surface height")
	hit2, _ := s.SnowSurface(700, 320, -1)
	if hit2 != s.Ground {
		t.Error("ground hit")
	}
}

func TestFullscreenHidesPiles(t *testing.T) {
	s := testScene(800, 600)
	s.SyncWindows([]WindowInfo{{ID: 1, Rect: WinRect{200, 100, 600, 300}}})
	pile := s.Windows[0].Pile
	pile.H[pile.ColAt(400)] = 5
	pile.Total = 5
	snowyGround(s, 8)
	s.SetFullscreen(true)
	if len(s.Windows) > 0 && s.Windows[0].Pile != nil {
		t.Error("window piles removed")
	}
	if s.Ground.Total <= 0 {
		t.Error("ground heights kept (only hidden)")
	}
	if s.Ground.AllowMoundGrowth {
		t.Error("mounds paused")
	}
	s.SetFullscreen(false)
	if s.Fullscreen {
		t.Error("back to normal")
	}
	if !s.Ground.AllowMoundGrowth {
		t.Error("mounds resume")
	}
}

func TestFlakesLandThroughHook(t *testing.T) {
	s := testScene(800, 600)
	makeFlakes(s, 80)
	snowyGround(s, 10)
	stepN(s, 600)
	if s.Stats.FlakesToday == 0 {
		t.Error("landed flakes counted")
	}
	if s.Ground.Total <= 0 {
		t.Error("ground snow grows")
	}
}

func TestPilesOrder(t *testing.T) {
	s := testScene(800, 600)
	s.SyncWindows([]WindowInfo{
		{ID: 1, Rect: WinRect{200, 100, 600, 400}},
		{ID: 2, Rect: WinRect{250, 50, 550, 250}},
	})
	piles := s.Piles()
	if piles[len(piles)-1] != s.Ground {
		t.Error("ground last")
	}
	if len(piles) != 3 {
		t.Error("two ledges plus ground")
	}
	if piles[0] != s.Windows[0].Pile {
		t.Error("topmost window first")
	}
}

func TestLandingSurface(t *testing.T) {
	s := testScene(800, 600)
	snowyGround(s, 8)
	s.SyncWindows([]WindowInfo{{ID: 1, Rect: WinRect{200, 100, 600, 300}}})
	hit := s.LandingSurface(400, 320, 290)
	if hit != s.Windows[0].Pile {
		t.Error("window pile")
	}
	near(t, hit.TopY, 300, 0.01, "at its base line")
	hit2 := s.LandingSurface(700, 320, -1)
	if hit2 != s.Ground {
		t.Error("ground")
	}
	near(t, hit2.TopY, 0, 0.01, "ground base line")
}

func TestSceneSurvives1000Frames(t *testing.T) {
	s := testScene(800, 600)
	makeFlakes(s, 120)
	s.SyncWindows([]WindowInfo{
		{ID: 1, Rect: WinRect{100, 200, 500, 450}},
		{ID: 2, Rect: WinRect{300, 80, 700, 300}},
	})
	snowyGround(s, 12)
	stepN(s, 1000)
	if s.T <= 16 {
		t.Error("time passed")
	}
}

// ----- particles (test-particles.js) -----

func TestClumpFallsWithGravity(t *testing.T) {
	s := testScene(800, 600)
	s.Particles.SpawnClump(400, 500, 100, 0, &ClumpOpts{DiscardOnLanding: true})
	s.Step(1.0 / 60)
	c := s.Particles.Clumps[0]
	near(t, c.Vy, -900.0/60, 0.1, "gravity")
	if c.Vx >= 100 {
		t.Error("horizontal drag")
	}
	x0 := c.X
	stepN(s, 10)
	c = s.Particles.Clumps[0]
	if c.X <= x0 {
		t.Error("still moving right")
	}
	if c.Y >= 490 {
		t.Error("falling")
	}
}

func TestDiscardClumpVanishes(t *testing.T) {
	s := testScene(800, 600)
	s.Ground.H[s.Ground.ColAt(400)] = 10
	s.Ground.Total = 10
	s.Particles.SpawnClump(400, 300, 0, -50, &ClumpOpts{DiscardOnLanding: true})
	stepN(s, 240)
	if s.Particles.Count() != 0 {
		t.Error("gone")
	}
	near(t, s.Ground.Total, 10, 0.01, "nothing deposited")
}

func TestSettleClumpDepositsOnLowerPile(t *testing.T) {
	s := testScene(800, 600)
	s.SyncWindows([]WindowInfo{{ID: 5, Rect: WinRect{200, 100, 600, 400}}})
	win := s.Windows[0]
	if win.Pile == nil {
		t.Fatal("window pile exists")
	}
	s.Particles.SpawnClump(400, 430, 0, -10, &ClumpOpts{CanSettle: true, HasSettleBelowY: true, SettleBelowY: win.Pile.TopY, HasSource: true, SourceID: win.ID})
	stepN(s, 600)
	if s.Particles.Count() != 0 {
		t.Error("landed")
	}
	near(t, win.Pile.Total, 0, 0.01, "not back on its own pile")
	if s.Ground.Total <= 0 {
		t.Error("settled on the ground")
	}
}

func TestBurstsAgeOut(t *testing.T) {
	s := testScene(800, 600)
	s.Particles.SpawnBurst(100, 100, true)
	if len(s.Particles.Bursts) != 8 {
		t.Errorf("hearts burst has 8 particles: %d", len(s.Particles.Bursts))
	}
	s.Particles.SpawnFirework(100, 100)
	if len(s.Particles.Fireworks) != 18 {
		t.Errorf("firework has 18 sparks: %d", len(s.Particles.Fireworks))
	}
	stepN(s, 30) // 0.5 s
	if len(s.Particles.Bursts) != 0 {
		t.Error("burst over")
	}
	if len(s.Particles.Fireworks) == 0 {
		t.Error("firework still going")
	}
	stepN(s, 12) // 0.7 s
	if len(s.Particles.Fireworks) != 0 {
		t.Error("firework over")
	}
}

func TestClumpsDoNotLandWhileIgnoring(t *testing.T) {
	s := testScene(800, 600)
	s.Particles.SpawnClump(400, 6, 0, -400, &ClumpOpts{DiscardOnLanding: true})
	s.Step(1.0 / 60)
	if s.Particles.Count() != 1 {
		t.Error("still there")
	}
	stepN(s, 30)
	if s.Particles.Count() != 0 {
		t.Error("gone below the monitor")
	}
}
