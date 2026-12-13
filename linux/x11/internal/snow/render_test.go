package snow

import (
	"math/rand"
	"testing"
)

// TestRendererDraw renders random layouts, with many flakes at the window
// edges, and checks that Draw never panics and covers its rectangle.
func TestRendererDraw(t *testing.T) {
	for _, opaque := range []bool{true, false} {
		lay := PixelLayout{OB: 0, OG: 1, OR: 2, OA: -1}
		if !opaque {
			lay.OA = 3
		}
		r := NewRenderer(320, 200, lay, opaque)
		bg := make([]byte, 320*200*4)
		for i := range bg {
			bg[i] = byte(i * 7)
		}
		if opaque {
			copy(r.Background(), bg)
		}
		rnd := rand.New(rand.NewSource(7))
		for round := 0; round < 300; round++ {
			flakes := make([]Flake, 40)
			for i := range flakes {
				// Half of the flakes sit exactly on or outside an edge.
				x, y := rnd.Float64()*320, rnd.Float64()*200
				if i%2 == 0 {
					switch rnd.Intn(4) {
					case 0:
						x = 0
					case 1:
						x = 319
					case 2:
						y = 0
					default:
						y = 199
					}
				}
				flakes[i] = Flake{X: float32(x), Y: float32(y), Size: float32(1 + rnd.Float64()*16),
					Alpha: rnd.Float32(), Crystal: rnd.Intn(2) == 0, Rot: rnd.Float32(), Layer: rnd.Intn(3)}
			}
			fr := r.Layout(flakes, 1000)
			for i := range fr.Rects {
				func() {
					defer func() {
						if p := recover(); p != nil {
							t.Fatalf("opaque=%v round=%d rect=%d %+v: %v", opaque, round, i, fr.Rects[i], p)
						}
					}()
					pix, w, h := r.Draw(i, flakes)
					if w != fr.Rects[i].W() || h != fr.Rects[i].H() || len(pix) != w*h*4 {
						t.Fatalf("rect %d: got %dx%d (%d bytes), want %dx%d", i, w, h, len(pix), fr.Rects[i].W(), fr.Rects[i].H())
					}
				}()
			}
		}
	}
}
