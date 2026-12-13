package snow

import (
	"math/rand"
	"testing"
)

// TestErase checks on random pairs of frames that Erase is exactly the part
// of the previous frame's regions that the current ones do not cover: a
// pixel more would clear a flake that is still there, a pixel less would
// leave one behind.
func TestErase(t *testing.T) {
	const w, h = 200, 140
	rnd := rand.New(rand.NewSource(11))
	for trial := 0; trial < 500; trial++ {
		r := NewRenderer(w, h, PixelLayout{OB: 0, OG: 1, OR: 2, OA: 3}, false)
		maxRects := 6 + rnd.Intn(40)
		flakes := make([]Flake, 1+rnd.Intn(60))
		for i := range flakes {
			flakes[i] = Flake{X: float32(rnd.NormFloat64()*w/4 + w/2), Y: float32(rnd.NormFloat64()*h/4 + h/2),
				Size: float32(1 + rnd.Float64()*14), Alpha: 0.8, Crystal: rnd.Intn(4) == 0, Rot: rnd.Float32()}
		}
		// A few regions sit on or outside the edges.
		for i := 0; i < len(flakes)/6; i++ {
			flakes[i].X, flakes[i].Y = float32(rnd.Intn(8)-4), float32(h+rnd.Intn(8)-4)
		}
		var prev []Rect
		for step := 0; step < 4; step++ {
			for i := range flakes {
				// Most flakes drift, some jump as after a pause.
				dx, dy := rnd.NormFloat64()*3, rnd.NormFloat64()*3+2
				if rnd.Intn(8) == 0 {
					dx, dy = rnd.NormFloat64()*w/3, rnd.NormFloat64()*h/3
				}
				flakes[i].X += float32(dx)
				flakes[i].Y += float32(dy)
			}
			fr := r.Layout(flakes, maxRects)
			erase := r.Erase()
			if step == 0 {
				if len(fr.Old) != 0 || len(erase) != 0 {
					t.Fatalf("trial %d: the first frame has %d old and %d regions to erase", trial, len(fr.Old), len(erase))
				}
			} else {
				checkErase(t, w, h, fr, prev, erase)
				checkErase(t, w, h, fr, prev, r.Erase()) // asking twice gives the same answer
			}
			prev = append(prev[:0], fr.Rects...)
		}
	}
}

// TestEraseLongRun feeds a real simulation and checks the same property on
// every frame.
func TestEraseLongRun(t *testing.T) {
	const w, h = 640, 400
	r := NewRenderer(w, h, PixelLayout{OB: 0, OG: 1, OR: 2, OA: 3}, false)
	s := New(Params{Intensity: 340}, "mixed", 5)
	var prev []Rect
	for f := 0; f < 600; f++ {
		s.Step(1.0 / 60)
		fr := r.Layout(s.Flakes(), 600)
		erase := r.Erase()
		if f > 0 {
			checkErase(t, w, h, fr, prev, erase)
		}
		prev = append(prev[:0], fr.Rects...)
	}
}

// checkErase compares Erase with a pixel count of the previous and the
// current regions.
func checkErase(t *testing.T, w, h int, fr *Frame, prev, erase []Rect) {
	t.Helper()
	// Pixels to erase: covered by a previous region and by no current one.
	before, now := make([]int8, w*h), make([]int8, w*h)
	paint(before, w, prev, 1)
	paint(now, w, fr.Rects, 1)
	want := make([]int8, w*h)
	left := 0
	for i := range before {
		if before[i] != 0 && now[i] == 0 {
			want[i] = 1
			left++
		}
	}
	if len(erase) == 0 && left > 0 {
		t.Fatalf("nothing to erase, but %d pixels of the previous frame are not covered", left)
	}
	for i, e := range erase {
		if e.Empty() || e.X0 < 0 || e.Y0 < 0 || e.X1 > w || e.Y1 > h {
			t.Fatalf("erase[%d] = %+v is empty or outside the display", i, e)
		}
	}
	got := make([]int8, w*h)
	paint(got, w, erase, 1)
	for i := range want {
		if want[i] != got[i] {
			t.Fatalf("pixel (%d, %d): want %d, got %d (%d previous, %d current, %d erase regions)",
				i%w, i/w, want[i], got[i], len(prev), len(fr.Rects), len(erase))
		}
	}
}

// paint adds delta to every pixel of the regions.
func paint(bits []int8, w int, rects []Rect, delta int8) {
	for _, r := range rects {
		for y := r.Y0; y < r.Y1; y++ {
			for x := r.X0; x < r.X1; x++ {
				bits[y*w+x] += delta
			}
		}
	}
}
