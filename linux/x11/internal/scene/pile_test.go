package scene

import (
	"math"
	"testing"
)

func near(t *testing.T, got, want, tol float64, what string) {
	t.Helper()
	if math.Abs(got-want) > tol {
		t.Errorf("%s: got %v, want %v ± %v", what, got, want, tol)
	}
}

func TestCapsTaper(t *testing.T) {
	p := NewPile(0, 0, 300, 24, false)
	if p.N != 100 {
		t.Errorf("columns: got %d, want 100", p.N)
	}
	if !(p.Caps[0] < 8 && p.Caps[0] > 0) {
		t.Errorf("first column small but nonzero: %v", p.Caps[0])
	}
	near(t, float64(p.Caps[50]), 24, 0.01, "middle cap")
	near(t, float64(p.Caps[20]), 24, 0.5, "cap at 60 pt in")
	if !(float64(p.Caps[3]) < 12) {
		t.Errorf("cap at 12 pt in less than half: %v", p.Caps[3])
	}
}

func TestAddFootprint(t *testing.T) {
	p := NewPile(0, 0, 300, 24, false)
	p.Add(50, 1)
	near(t, float64(p.H[50]), 1, 1e-6, "centre weight")
	near(t, float64(p.H[49]), 0.75, 1e-6, "neighbour weight")
	near(t, float64(p.H[47]), 0.2, 1e-6, "edge weight")
	near(t, float64(p.H[46]), 0, 1e-9, "outside the footprint")
	near(t, p.Total, 3.8, 1e-6, "height-sum")
	for i := 0; i < 200; i++ {
		p.Add(50, 1)
	}
	if float64(p.H[50]) > float64(p.Caps[50])+1e-6 {
		t.Errorf("cap holds: h=%v cap=%v", p.H[50], p.Caps[50])
	}
}

func TestOcclusion(t *testing.T) {
	p := NewPile(0, 0, 300, 24, false)
	p.Add(50, 4)
	changed := p.Occlude([]OcclusionRect{{MinX: p.ColX(50) - 1, MinY: -10, MaxX: p.ColX(50) + 1, MaxY: 10}}, 1)
	if !changed {
		t.Error("changed")
	}
	if p.Occ[50] != 1 {
		t.Error("hidden")
	}
	if p.H[50] != 0 {
		t.Error("snow gone")
	}
	p.Occlude(nil, 1)
	if p.Occ[50] != 0 {
		t.Error("visible again")
	}
	if p.H[50] != 0 {
		t.Error("snow stays gone")
	}
}

func TestRelax(t *testing.T) {
	p := NewPile(0, 0, 6, 24, false)
	for c := 0; c < p.N; c++ {
		p.Caps[c] = 24
	}
	p.H[0] = 10
	p.H[1] = 2
	p.Total = 12
	p.Relax()
	near(t, float64(p.H[0]), 10-2.1, 1e-4, "higher column")
	near(t, float64(p.H[1]), 2+2.1, 1e-4, "lower column")
}

func TestRelease(t *testing.T) {
	p := NewPile(0, 0, 90, 24, false)
	for c := 0; c < p.N; c++ {
		p.H[c] = 7
		p.Occ[c] = 0
	}
	p.recount()
	full := p.Release(PileClump{}, 900, func() float64 { return 0.5 })
	if len(full) != 60 {
		t.Errorf("one per 3.5 pt: got %d", len(full))
	}
	half := p.Release(PileClump{}, 30, func() float64 { return 0.5 })
	if len(half) != 30 {
		t.Errorf("budget scales: got %d", len(half))
	}
	if p.Total <= 0 {
		t.Error("release does not clear")
	}
	for _, c := range full {
		if c.X < -2 || c.X > 92 {
			t.Errorf("x within the strip: %v", c.X)
		}
		if c.Y < 0 || c.Y > 7 {
			t.Errorf("y within the column: %v", c.Y)
		}
	}
}

func TestSetMaxH(t *testing.T) {
	p := NewPile(0, 0, 300, 24, false)
	for i := 0; i < 60; i++ {
		p.Add(50, 1)
	}
	before := p.H[50]
	p.SetMaxH(10)
	near(t, float64(p.Caps[50]), 10, 0.01, "new cap")
	if float64(p.H[50]) > 10+1e-6 {
		t.Error("snow clamped")
	}
	if float64(before) <= float64(p.H[50]) {
		t.Error("snow was clamped")
	}
}

func TestGroundMounds(t *testing.T) {
	p := NewPile(0, 0, 300, 24, true)
	for i := 0; i < 400; i++ {
		p.Add(50, 1)
	}
	if float64(p.Caps[50]) <= 24 {
		t.Errorf("cap grew: %v", p.Caps[50])
	}
	if float64(p.Caps[50]) > 24*2.31 {
		t.Error("within the mound ceiling")
	}
	plain := NewPile(0, 0, 300, 24, false)
	for i := 0; i < 400; i++ {
		plain.Add(50, 1)
	}
	near(t, float64(plain.Caps[50]), 24, 0.01, "window piles do not mound")
}
