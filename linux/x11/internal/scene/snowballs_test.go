package scene

import (
	"testing"
)

func rollMouse(s *Scene, x0, x1 float64, frames int) {
	s.SetMouse(x0, 8, true)
	s.Step(1.0 / 60)
	for i := 1; i <= frames; i++ {
		x := x0 + (x1-x0)*float64(i)/float64(frames)
		s.SetMouse(x, 8, true)
		s.Step(1.0 / 60)
	}
}

func TestRollingGrowsBall(t *testing.T) {
	s := testScene(800, 600)
	snowyGround(s, 20)
	rollMouse(s, 100, 500, 60)
	b := s.Balls.Active
	if b == nil {
		t.Fatal("a ball was started")
	}
	if b.R <= 3 {
		t.Errorf("grew (r = %v)", b.R)
	}
	for k := 0; k < 12; k++ {
		x0 := 500 - float64(k%2)*350
		x1 := 150 + float64(k%2)*350
		rollMouse(s, x0, x1, 40)
	}
	if s.Balls.Active.R > 28+1e-6 {
		t.Errorf("capped (r = %v)", s.Balls.Active.R)
	}
	if s.Ground.Total >= 20*float64(s.Ground.N)-1 {
		t.Error("snow was collected")
	}
}

func TestNoBallOnThinSnow(t *testing.T) {
	s := testScene(800, 600)
	snowyGround(s, 1)
	rollMouse(s, 100, 500, 60)
	if s.Balls.Count() != 0 {
		t.Error("no ball")
	}
}

func TestThrownBallLandsOnWindowPile(t *testing.T) {
	s := testScene(800, 600)
	s.SyncWindows([]WindowInfo{{ID: 1, Rect: WinRect{200, 100, 600, 400}}})
	b := s.Balls.Toss(400, 500, 0, -50, 8, false, nil)
	stepN(s, 600)
	if b.Falling {
		t.Error("landed")
	}
	if b.Pile != s.Windows[0].Pile {
		t.Error("on the window pile")
	}
	near(t, b.Y, 400+b.R-1.5, 0.5, "resting height")
}

func TestThrownBallShattersOnGround(t *testing.T) {
	s := testScene(800, 600)
	snowyGround(s, 4)
	before := s.Ground.Total
	s.Balls.Toss(400, 400, 0, -50, 10, false, nil)
	stepN(s, 600)
	if s.Balls.Count() != 0 {
		t.Error("the ball is gone")
	}
	if s.Ground.Total <= before {
		t.Error("a mound was left")
	}
}

func TestStackingMakesSnowman(t *testing.T) {
	s := testScene(800, 600)
	s.SyncWindows([]WindowInfo{{ID: 1, Rect: WinRect{200, 100, 600, 300}}})
	pile := s.Windows[0].Pile
	radii := [2]float64{11.5, 16}
	base := s.Balls.Toss(400, pile.TopY+radii[0]-1.5, 0, 0, radii[0], false, nil)
	base.Falling = false
	base.Pile = pile
	base.Vx = 0
	base.Vy = 0
	mid := s.Balls.Toss(400, pile.TopY+radii[0]+radii[1]+4, 0, -5, radii[1], false, nil)
	stepN(s, 300)
	if mid.Below != base {
		t.Error("the bigger ball stacked onto the smaller")
	}
	if mid.Falling {
		t.Error("no longer falling")
	}
	s2 := testScene(800, 600)
	snowyGround(s2, 8)
	s2.Balls.Toss(400, 60, 0, -5, 10, false, nil)
	stepN(s2, 200)
	if len(s2.Balls.Snowmen()) != 0 {
		t.Error("no snowman on the ground")
	}
}

func TestDragOntoTwoBallsMakesSnowman(t *testing.T) {
	s := testScene(800, 600)
	snowyGround(s, 8)
	radii := [3]float64{20, 14, 10}
	var under *Ball
	y := s.Ground.TopY
	for i := 0; i < 2; i++ {
		r := radii[i]
		by := s.Ground.TopY + r - 1.5
		if i != 0 {
			by = y + radii[i-1] + r*0.82
		}
		b := s.Balls.Toss(300, by, 0, 0, r, false, nil)
		b.Falling = false
		if i == 0 {
			b.Pile = s.Ground
		}
		b.Below = under
		under = b
		y = b.Y
	}
	third := s.Balls.Toss(500, 40, 0, 0, radii[2], false, nil)
	third.Falling = false
	third.Pile = s.Ground
	third.Y = s.Ground.TopY + third.R - 1.5
	if !s.Balls.Press(500, third.Y) {
		t.Fatal("grabbed the third ball")
	}
	s.Balls.Drag(300, y+radii[1]+radii[2]+6)
	s.Balls.Release(300, y+radii[1]+radii[2]+6)
	if len(s.Balls.Snowmen()) != 1 {
		t.Error("one snowman")
	}
}
