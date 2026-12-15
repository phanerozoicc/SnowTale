package scene

// Regression tests for the incremental pile bitmap cache: the tiled
// strip-by-strip re-render must converge to the same pixels a full
// re-render of the same heights produces. Vertical seam stripes appear
// when strips rendered at different times disagree at their shared edge.

import (
	"math"
	"math/rand"
	"testing"

	"github.com/zeyu-snowtale/SnowTale/linux/x11/internal/vec"
)

// renderRefBitmap rasterizes the pile's whole strip from scratch, the way
// updateBitmap's full pass does — the oracle every incremental bitmap must
// match.
func renderRefBitmap(p *Pile) *vec.Image {
	height := p.MaxH + 8
	if height < 24 {
		height = 24
	}
	wpx := int(math.Ceil(p.Width * pileBmpScale))
	hpx := int(math.Ceil(height * pileBmpScale))
	img := vec.NewImage(wpx, hpx)
	ctx := vec.NewCtx(img)
	ctx.Scale(pileBmpScale, pileBmpScale)
	ctx.Translate(0, 4)
	ctx.ClipRect(vec.Rect{X1: wpx, Y1: hpx})
	p.drawArt(ctx, 0, p.N-1)
	return img
}

// bmpDiff compares two bitmaps pixel by pixel. total counts pixels whose
// any channel differs at all; strong counts pixels with a channel
// difference of 96+ (structural disagreement, not AA noise). maxD is the
// largest channel difference. Returns total, strong, maxD.
func bmpDiff(a, b *vec.Image) (total, strong, maxD int) {
	hh := a.H
	if b.H < hh {
		hh = b.H
	}
	ww := a.W
	if b.W < ww {
		ww = b.W
	}
	for y := 0; y < hh; y++ {
		ar := a.Pix[y*a.Stride:]
		br := b.Pix[y*b.Stride:]
		for x := 0; x < ww; x++ {
			any := false
			for ch := 0; ch < 4; ch++ {
				d := int(ar[x*4+ch]) - int(br[x*4+ch])
				if d < 0 {
					d = -d
				}
				if d > 0 {
					any = true
				}
				if d > maxD {
					maxD = d
				}
				if d >= 96 {
					strong++
					break
				}
			}
			if any {
				total++
			}
		}
	}
	return total, strong, maxD
}

// drivePile runs the incremental bitmap pipeline exactly like Draw does:
// consume the dirty columns, re-render the stale strips.
func drivePile(p *Pile) {
	p.ResetDirty()
	p.updateBitmap()
}

// TestBitmapSeamAdjacentColumns is the oracle case: a snow run whose
// neighbours sit stable on exact integers while one column climbs quantum
// by quantum, alone. Every re-rendered strip is a singleton cluster, so
// its edges are the truncation boundary: pre-fix the strip's fake
// end-of-run ramp baked a notch into the flat surface left of the column
// (the seam stripes), post-fix the bitmap is the full re-render exactly.
// All heights are integers: there is no quantization noise in this test —
// any mismatched pixel is a geometry error.
func TestBitmapSeamAdjacentColumns(t *testing.T) {
	p := NewPile(0, 0, 600, 24, false)
	c := 100
	for n := c - 3; n <= c+3; n++ {
		p.SetColumn(n, 8)
	}
	drivePile(p)
	for h := 9; h <= 14; h++ {
		p.SetColumn(c, float64(h))
		drivePile(p)
	}
	if p.bmp == nil {
		t.Fatal("no bitmap")
	}
	ref := renderRefBitmap(p)
	total, strong, maxD := bmpDiff(p.bmp, ref)
	t.Logf("adjacent-columns seam: total=%d strong=%d maxD=%d (bitmap %dx%d)",
		total, strong, maxD, p.bmp.W, p.bmp.H)
	if total > 0 {
		t.Errorf("bitmap disagrees with full re-render in %d pixels (maxD=%d)", total, maxD)
	}
}

// TestBitmapSeamAccumulation simulates steady accumulation: random flakes
// land frame after frame and every frame drives the incremental bitmap the
// way the renderer does. Afterwards the cached bitmap is compared against
// a full re-render of the final heights. AA noise on the surface line is
// fine (sub-quantum drift is invisible by design); structural
// disagreements are not.
func TestBitmapSeamAccumulation(t *testing.T) {
	rng := rand.New(rand.NewSource(42))
	p := NewPile(0, 0, 600, 30, false)
	const frames = 600
	dirtySum := 0
	dirtyFrames := 0
	dirtyMax := 0
	cellSum := 0
	cellMax := 0
	for f := 0; f < frames; f++ {
		for k := 0; k < 4; k++ {
			c := 20 + rng.Intn(p.N-40)
			p.Add(c, 0.04+rng.Float64()*0.08)
		}
		if f%25 == 24 {
			p.Relax()
		}
		c0, c1 := p.DirtyRange()
		if c0 >= 0 {
			dirtySum += c1 - c0
			dirtyFrames++
			if c1-c0 > dirtyMax {
				dirtyMax = c1 - c0
			}
		}
		drivePile(p)
		cellSum += p.bmpCells
		if p.bmpCells > cellMax {
			cellMax = p.bmpCells
		}
	}
	ref := renderRefBitmap(p)
	total, strong, maxD := bmpDiff(p.bmp, ref)
	// Separate quantization noise from geometry errors by depth: the
	// surface line of the final heights is row 4+h(x); sub-quantum drift
	// can only shift AA coverage within ~1 px of that line, while a seam
	// notch cuts deep into the body. depth = (4+h(x))-y is positive
	// inside the snow.
	surfAt := func(x int) float64 {
		ux := float64(x) + 0.5 // pixel centre, pile-local user units
		c := int(math.Floor((ux - 1.5) / ColW))
		if c < 0 {
			c = 0
		}
		if c+1 >= p.N {
			c = p.N - 2
		}
		cx := (float64(c) + 0.5) * ColW
		t := (ux - cx) / ColW
		return float64(p.H[c])*(1-t) + float64(p.H[c+1])*t
	}
	deepIn, highAbove, nearLine := 0, 0, 0
	xhist := map[int]int{}
	for y := 0; y < ref.H && y < p.bmp.H; y++ {
		for x := 0; x < ref.W && x < p.bmp.W; x++ {
			bad := false
			for ch := 0; ch < 4; ch++ {
				d := int(p.bmp.Pix[y*p.bmp.Stride+x*4+ch]) - int(ref.Pix[y*ref.Stride+x*4+ch])
				if d < 0 {
					d = -d
				}
				if d >= 96 {
					bad = true
					break
				}
			}
			if !bad {
				continue
			}
			depth := (4 + surfAt(x)) - float64(y)
			switch {
			case depth > 2.5:
				deepIn++
				xhist[x/10*10]++
			case depth < -3.5:
				highAbove++
			default:
				nearLine++
			}
		}
	}
	t.Logf("strong by depth: deepInside=%d highAbove=%d nearSurfaceLine=%d", deepIn, highAbove, nearLine)
	t.Logf("deep-inside x-histogram (10px buckets): %v", xhist)
	mean := float64(dirtySum) / float64(dirtyFrames)
	cellMean := float64(cellSum) / frames
	fullFrame := float64(p.bmp.W * p.bmp.H)
	t.Logf("accumulation: total=%d strong=%d maxD=%d", total, strong, maxD)
	t.Logf("dirty columns/frame: mean %.1f max %d over %d dirty frames (strip %d cols, full re-render would be %d/frame)",
		mean, dirtyMax, dirtyFrames, p.N, p.N)
	t.Logf("re-rendered cells/frame: mean %.0f max %d (full strip %.0f/frame)", cellMean, cellMax, fullFrame)
	if deepIn+highAbove > 0 {
		t.Errorf("bitmap disagrees with full re-render deep inside the body: deepInside=%d highAbove=%d (maxD=%d)", deepIn, highAbove, maxD)
	}
	// Cost regression guard: clustered re-renders must stay orders of
	// magnitude below the full strip — the pre-optimization 350-450k
	// cells/frame hot spot. Low thousands per frame is the target.
	if cellMean > fullFrame/20 || cellMean > 5000 {
		t.Errorf("re-render cost regressed: mean %.0f cells/frame (full strip %.0f, budget 5000)", cellMean, fullFrame)
	}
}
