package app

// Falling-flake rasterization: a compact port of the GNOME extension's
// renderer.js sprite atlas. Every flake is a pre-rendered sprite — a soft
// round dot or one of six sparkling crystals — generated once per ladder
// size and alpha-blended per flake. Sizes snap to a geometric ladder;
// at 1.15 per step the error against the exact diameter is invisible.

import (
	"math"

	"github.com/zeyu-snowtale/SnowTale/linux/x11/internal/scene"
	"github.com/zeyu-snowtale/SnowTale/linux/x11/internal/vec"
)

const (
	flakeLadderMin   = 3.0
	flakeLadderMax   = 150.0
	flakeLadderRatio = 1.15
	flakeMinDiameter = 2.0
)

var flakeLadder = func() []float64 {
	var l []float64
	for size := flakeLadderMin; size <= flakeLadderMax; size *= flakeLadderRatio {
		l = append(l, size)
	}
	return l
}()

// sprite is one pre-rendered flake image in the window's pixel layout,
// premultiplied, 4 bytes per pixel.
type sprite struct {
	pix  []byte
	w, h int
}

// flakeAtlas caches sprites in the pixel layout of one overlay.
type flakeAtlas struct {
	lay     PixelLayout
	sprites map[[2]int]*sprite // [shape, ladderIndex]
}

func newFlakeAtlas(lay PixelLayout) *flakeAtlas {
	return &flakeAtlas{lay: lay, sprites: map[[2]int]*sprite{}}
}

// ladderIndex returns the ladder step nearest to diameter d.
func ladderIndex(d float64) int {
	if d < flakeMinDiameter {
		d = flakeMinDiameter
	}
	best, bestErr := 0, math.MaxFloat64
	for i, size := range flakeLadder {
		if e := math.Abs(size - d); e < bestErr {
			best, bestErr = i, e
		}
		if size > d {
			break
		}
	}
	return best
}

// spriteFor returns (generating on first use) the sprite of shape at the
// ladder size. Shape 0 is the soft dot, 1..6 the crystals.
func (a *flakeAtlas) spriteFor(shape, idx int) *sprite {
	key := [2]int{shape, idx}
	if sp, ok := a.sprites[key]; ok {
		return sp
	}
	D := flakeLadder[idx]
	side := 2 * int(math.Ceil((D+2)/2)) // even, so the centre is a whole number of pixels
	img := vec.NewImage(side, side)
	cr := vec.NewCtx(img)
	if shape == 0 {
		paintSoftFlake(cr, side, D)
	} else {
		paintCrystalFlake(cr, side, D, float64(shape-1)*math.Pi/6)
	}
	sp := &sprite{pix: make([]byte, side*side*4), w: side, h: side}
	// vec renders premultiplied RGBA; the sprites live in the window's
	// pixel layout so the blitter needs no conversion.
	for i := 0; i < side*side; i++ {
		r, g, b, al := img.Pix[i*4+0], img.Pix[i*4+1], img.Pix[i*4+2], img.Pix[i*4+3]
		sp.pix[i*4+a.lay.OB] = b
		sp.pix[i*4+a.lay.OG] = g
		sp.pix[i*4+a.lay.OR] = r
		if a.lay.OA >= 0 {
			sp.pix[i*4+a.lay.OA] = al
		}
	}
	a.sprites[key] = sp
	return sp
}

// paintSoftFlake renders the soft round flake (renderer.js paintSoft).
func paintSoftFlake(cr *vec.Ctx, side int, D float64) {
	c := float64(side) / 2
	cr.SetSource(vec.GradRadial(c, c, 0, c, c, D/2, []vec.Stop{
		{Off: 0, Color: vec.Color{R: 1, G: 0.99, B: 0.95, A: 1}},
		{Off: 0.32, Color: vec.Color{R: 1, G: 0.96, B: 0.86, A: 0.72}},
		{Off: 0.62, Color: vec.Color{R: 1, G: 0.84, B: 0.52, A: 0.22}},
		{Off: 1, Color: vec.Color{R: 1, G: 0.80, B: 0.45, A: 0}},
	}))
	cr.Paint()
}

// paintCrystalFlake renders one sparkling six-armed crystal (renderer.js
// paintCrystal).
func paintCrystalFlake(cr *vec.Ctx, side int, D, tilt float64) {
	c := float64(side) / 2
	cr.SetSource(vec.GradRadial(c, c, 0, c, c, 0.34*D, []vec.Stop{
		{Off: 0, Color: vec.Color{R: 1, G: 0.88, B: 0.56, A: 0.65}},
		{Off: 1, Color: vec.Color{R: 1, G: 0.80, B: 0.42, A: 0}},
	}))
	cr.Paint()

	cr.Save()
	cr.Translate(c, c)
	cr.Rotate(tilt)
	cr.SetSourceRGBA(1, 0.99, 0.94, 0.98)

	// Six arms.
	cr.SetLineWidth(0.0354 * D)
	for a := 0; a < 6; a++ {
		ang := float64(a) * math.Pi / 3
		cr.MoveTo(0, 0)
		cr.LineTo(math.Cos(ang)*0.45*D, math.Sin(ang)*0.45*D)
	}
	cr.Stroke()

	// Two little chevrons on every arm, pointing outwards.
	chevron := math.Pi / 3.4
	ca, sa := math.Cos(chevron), math.Sin(chevron)
	cr.SetLineWidth(0.025 * D)
	for a := 0; a < 6; a++ {
		armAngle := float64(a) * math.Pi / 3
		dx, dy := math.Cos(armAngle), math.Sin(armAngle)
		for k := 0; k < 2; k++ {
			frac := 0.33
			if k == 0 {
				frac = 0.20
			}
			length := 0.095 * D
			if k == 0 {
				length = 0.11 * D
			}
			bx, by := dx*frac*D, dy*frac*D
			cr.MoveTo(bx, by)
			cr.LineTo(bx+length*(dx*ca-dy*sa), by+length*(dx*sa+dy*ca))
			cr.MoveTo(bx, by)
			cr.LineTo(bx+length*(dx*ca+dy*sa), by+length*(dy*ca-dx*sa))
		}
	}
	cr.Stroke()

	cr.SetSourceRGBA(1, 1, 0.97, 1)
	cr.Arc(0, 0, 0.0542*D, 0, 2*math.Pi)
	cr.Fill()
	cr.Restore()
}

// flakeCount is how many flakes the simulation holds.
type flakeDrawer struct {
	atlas *flakeAtlas
	lay   PixelLayout

	// Precomputed per-flake render data of the current frame: the sprite,
	// its pixel box and the alpha. Frames push dozens of rectangles, and
	// every one used to re-derive all of this for all of the flakes —
	// quadratic overhead that dwarfed the blending itself.
	fsp   []*sprite
	fleft []int
	ftop  []int
	fk8   []uint32
	fn    int
}

// prepare snapshots the per-flake render data once per frame.
func (d *flakeDrawer) prepare(sim *scene.Sim) {
	n := sim.Count
	if cap(d.fsp) < n {
		d.fsp = make([]*sprite, n+64)
		d.fleft = make([]int, n+64)
		d.ftop = make([]int, n+64)
		d.fk8 = make([]uint32, n+64)
	}
	for i := 0; i < n; i++ {
		alpha := sim.A[i]
		if alpha <= 0.004 {
			d.fsp[i] = nil
			continue
		}
		di := float64(sim.D[i])
		if di < flakeMinDiameter {
			di = flakeMinDiameter
		}
		shape := 0
		if sim.Tilt[i] >= 0 {
			shape = int(sim.Tilt[i]) + 1
		}
		sp := d.atlas.spriteFor(shape, ladderIndex(di))
		d.fsp[i] = sp
		d.fleft[i] = int(math.Round(float64(sim.X[i]))) - sp.w/2
		d.ftop[i] = int(math.Round(float64(sim.Y[i]))) - sp.h/2
		d.fk8[i] = uint32(alpha*255 + 0.5)
	}
	d.fn = n
}

// drawFlakes blends the prepared flakes into buf (the rect rc of the
// output, stride bytes per row, window pixel layout). Sprites are
// premultiplied at full opacity; the flake's alpha scales them.
func (d *flakeDrawer) drawFlakes(buf []byte, stride int, rc Rect) {
	l := &d.lay
	// The sprite's channels live at the same byte offsets as the output's:
	// both use the window pixel layout. Only the alpha byte differs: at
	// l.OA when the layout has one, at 3 in the sprite otherwise.
	sa := 3
	if l.OA >= 0 {
		sa = l.OA
	}
	for i := 0; i < d.fn; i++ {
		sp := d.fsp[i]
		if sp == nil {
			continue
		}
		left, top := d.fleft[i], d.ftop[i]
		x0, y0 := left, top
		x1, y1 := left+sp.w, top+sp.h
		if x1 <= rc.X0 || x0 >= rc.X1 || y1 <= rc.Y0 || y0 >= rc.Y1 {
			continue
		}
		if x0 < rc.X0 {
			x0 = rc.X0
		}
		if y0 < rc.Y0 {
			y0 = rc.Y0
		}
		if x1 > rc.X1 {
			x1 = rc.X1
		}
		if y1 > rc.Y1 {
			y1 = rc.Y1
		}
		k8 := d.fk8[i]
		for py := y0; py < y1; py++ {
			src := sp.pix[((py-top)*sp.w+(x0-left))*4:]
			dst := buf[(py-rc.Y0)*stride+(x0-rc.X0)*4:]
			n := x1 - x0
			for j := 0; j < n; j++ {
				pa := uint32(src[j*4+sa])
				if pa == 0 {
					continue
				}
				a8 := pa * k8 / 255
				ia := 255 - a8
				p := dst[j*4:]
				s := src[j*4:]
				p[l.OB] = uint8((uint32(s[l.OB])*k8 + uint32(p[l.OB])*ia + 127) / 255)
				p[l.OG] = uint8((uint32(s[l.OG])*k8 + uint32(p[l.OG])*ia + 127) / 255)
				p[l.OR] = uint8((uint32(s[l.OR])*k8 + uint32(p[l.OR])*ia + 127) / 255)
				if l.OA >= 0 {
					p[l.OA] = uint8((a8<<8 - a8 + uint32(p[l.OA])*ia + 127) / 255)
				}
			}
		}
	}
}
