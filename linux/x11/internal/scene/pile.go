package scene

import (
	"math"

	"github.com/zeyu-snowtale/SnowTale/linux/x11/internal/paint"
	"github.com/zeyu-snowtale/SnowTale/linux/x11/internal/vec"
)

// ColW is the pile column width in points (Cfg.colW).
const ColW = 3.0

// pileFootprint: weights of the deposit footprint (SnowPhysics.swift:312),
// 21 pt wide, sum 3.8.
var pileFootprint = [][2]float64{{0, 1}, {-1, 0.75}, {1, 0.75}, {-2, 0.45}, {2, 0.45}, {-3, 0.2}, {3, 0.2}}

var (
	pileShade = paint.RGBA(0.52, 0.62, 0.86, 0.9)
	pileBody  = paint.RGBA(1.0, 0.985, 0.955, 0.97)
	pileRim   = paint.RGBA(1.0, 0.86, 0.52, 0.72)
)

func clampf(v, lo, hi float64) float64 {
	if v < lo {
		return lo
	}
	if v > hi {
		return hi
	}
	return v
}

// Pile is a snow pile: the height-map strip snow accumulates on (the ground
// or a window top). A row of 3 pt columns over [minX, minX+width] standing
// on the base line topY; the snow in a column is h[c] tall, capped per
// column by caps[c], and can be hidden behind a window (occ).
type Pile struct {
	MinX, TopY, Width float64
	OwnerID           int // clumps torn off it never land back on it (-1 = ground)
	MaxH              float64
	N                 int
	H                 []float32
	Caps              []float32
	Occ               []uint8
	AllowMoundGrowth  bool
	Total             float64

	// Dirty-column tracking for the damage tracker: qh is the height of
	// every column rounded to whole pixels as it was last reported, dc0/dc1
	// the half-open range of columns that changed since. hwater is the
	// high-water mark of every column since it was last emptied: the erase
	// strip must reach as high as the snow ever painted there, or slumped
	// snow leaves ghosts of its taller self on screen.
	qh      []int16
	hwater  []float32
	dc0     int
	dc1     int
	touched bool

	// The bitmap cache: the pile's art rasterized once, updated strip by
	// strip as columns change, then blitted per repaint instead of
	// rebuilding and re-rasterizing the heightmap polygons every time.
	// bdirty is the column bitset the bitmap is stale in.
	bmp    *vec.Image
	bmpCtx *vec.Ctx
	bdirty []uint64
	bw     int // bitmap generation: N, MaxH it was rendered for
	bmaxH  float64

	// bmpCells counts the bitmap pixels the last updateBitmap pass
	// re-rendered — the frame cost of the incremental cache, for tests
	// and profiling.
	bmpCells int
}

// NewPile creates a pile strip. allowMoundGrowth: only the ground grows
// mounds (and only outside fullscreen).
func NewPile(minX, topY, width, maxH float64, allowMoundGrowth bool) *Pile {
	n := int(math.Max(1, math.Ceil(width/ColW)))
	p := &Pile{
		bdirty:           make([]uint64, (n+63)/64),
		MinX:             minX,
		TopY:             topY,
		Width:            width,
		MaxH:             maxH,
		N:                n,
		H:                make([]float32, n),
		Caps:             make([]float32, n),
		Occ:              make([]uint8, n),
		AllowMoundGrowth: allowMoundGrowth,
		dc0:              -1,
	}
	p.qh = make([]int16, n)
	p.hwater = make([]float32, n)
	p.ResetCaps()
	return p
}

// qHeight quantizes a column height to whole pixels: the damage tracker
// repaints what the eye can see, not every subpixel drift.
func qHeight(h float32) int16 {
	if h < 0.4 {
		return 0
	}
	return int16(math.Round(float64(h)))
}

// note records the current state of column c; a change since the last
// repainted state extends the dirty range. The bitmap cache follows the
// same invalidation — it is keyed on exactly what the eye can see:
// sub-pixel drifts the damage tracker does not report never reach the
// screen either, so they must not invalidate the bitmap.
//
// The rendered profile interpolates between neighbouring column centres,
// so a visible change in column c repaints the snow of c-1 and c+1 too:
// the damage range and the bitmap's dirty set both spread one column to
// each side. Without the spread the neighbour's half of the slope keeps
// its pre-change pixels — the vertical seam stripes of the tiled
// re-render, baked permanently once the snow stops moving.
func (p *Pile) note(c int) {
	if c < 0 || c >= p.N || len(p.qh) != p.N {
		return
	}
	q := qHeight(p.H[c])
	if p.H[c] > p.hwater[c] {
		p.hwater[c] = p.H[c]
	}
	if q == p.qh[c] {
		return
	}
	p.qh[c] = q
	p.touched = true
	d0, d1 := c-1, c+2
	if d0 < 0 {
		d0 = 0
	}
	if d1 > p.N {
		d1 = p.N
	}
	for n := d0; n < d1; n++ {
		p.bdirty[n/64] |= 1 << uint(n%64)
	}
	if p.dc0 < 0 {
		p.dc0, p.dc1 = d0, d1
		return
	}
	if d0 < p.dc0 {
		p.dc0 = d0
	}
	if d1 > p.dc1 {
		p.dc1 = d1
	}
}

// noteAll marks every column.
func (p *Pile) noteAll() {
	for c := range p.H {
		p.note(c)
	}
}

// noteRange marks the columns overlapping x in [x0, x1].
func (p *Pile) noteRange(x0, x1 float64) {
	c0 := p.ColAt(math.Min(x0, x1))
	c1 := p.ColAt(math.Max(x0, x1))
	if c0 < 0 {
		c0 = 0
	}
	if c1 < 0 {
		c1 = p.N - 1
	}
	for c := c0; c <= c1; c++ {
		p.note(c)
	}
}

// DirtyRange returns the half-open range of columns whose rendered state
// changed since ResetDirty, or -1, 0 when nothing did.
func (p *Pile) DirtyRange() (int, int) {
	if !p.touched {
		return -1, 0
	}
	return p.dc0, p.dc1
}

// ResetDirty clears the dirty range; the renderer has the state now.
func (p *Pile) ResetDirty() {
	p.dc0, p.dc1, p.touched = -1, 0, false
}

// ColAt returns the column under x, or -1 outside the strip.
func (p *Pile) ColAt(x float64) int {
	c := int(math.Floor((x - p.MinX) / ColW))
	if c >= 0 && c < p.N {
		return c
	}
	return -1
}

// ColX returns the centre x of column c.
func (p *Pile) ColX(c int) float64 {
	return p.MinX + (float64(c)+0.5)*ColW
}

// Surface returns the snow surface height of column c.
func (p *Pile) Surface(c int) float64 {
	return p.TopY + float64(p.H[c])
}

// SurfaceAt returns the surface height under x, or -inf outside the strip.
func (p *Pile) SurfaceAt(x float64) float64 {
	c := p.ColAt(x)
	if c >= 0 {
		return p.Surface(c)
	}
	return math.Inf(-1)
}

// MakeCaps: rounded ends — full depth only 2.2*maxH pt from each end
// (SnowPhysics.swift:265-270).
func (p *Pile) MakeCaps() {
	n := p.N
	for i := 0; i < n; i++ {
		edgeDist := math.Min(float64(i)+0.5, float64(n-i)-0.5) * ColW
		t := math.Min(1, edgeDist/(p.MaxH*2.2))
		p.Caps[i] = float32(p.MaxH * math.Sqrt(t))
	}
}

// ResetCaps recomputes the caps and clamps the snow to them.
func (p *Pile) ResetCaps() {
	p.MakeCaps()
	for i := 0; i < p.N; i++ {
		if p.H[i] > p.Caps[i] {
			p.H[i] = p.Caps[i]
			p.note(i)
		}
	}
	p.recount()
}

// SetMaxH is the drift-depth slider: new caps, snow clamped to them, mounds
// gone (updateMaxH).
func (p *Pile) SetMaxH(maxH float64) {
	if math.Abs(maxH-p.MaxH) < 0.2 {
		return
	}
	p.MaxH = maxH
	p.ResetCaps()
}

// Move: the strip followed its window — same snow, new place.
func (p *Pile) Move(minX, topY, width float64) {
	p.MinX = minX
	p.TopY = topY
	if math.Abs(width-p.Width) > 0.5 {
		p.Width = width
		p.N = int(math.Max(1, math.Ceil(width/ColW)))
		p.H = make([]float32, p.N)
		p.Caps = make([]float32, p.N)
		p.Occ = make([]uint8, p.N)
		p.qh = make([]int16, p.N)
		p.dc0, p.dc1, p.touched = -1, 0, false
		p.ResetCaps()
		p.Total = 0
	}
}

// Add deposits snow in the column under x's neighbourhood
// (SnowPhysics.swift:309-331): the footprint spreads over 7 columns;
// occluded columns are skipped; caps hold. The ground's caps grow into
// mounds where the snow reaches them.
func (p *Pile) Add(c int, amount float64) {
	if !(amount > 0) || c < 0 || c >= p.N {
		return
	}
	for _, fw := range pileFootprint {
		off, w := int(fw[0]), fw[1]
		i := c + off
		if i < 0 || i >= p.N || p.Occ[i] != 0 {
			continue
		}
		nextH := math.Min(float64(p.Caps[i]), float64(p.H[i])+amount*w)
		gained := nextH - float64(p.H[i])
		if gained <= 0 {
			continue
		}
		p.H[i] = float32(nextH)
		p.Total += gained
		p.note(i)
		if p.AllowMoundGrowth && nextH >= float64(p.Caps[i])*0.94 {
			// Ground mounds: the cap itself grows, up to about 2.3x maxH in waves.
			wave := 0.72 + 0.28*math.Sin(float64(i)*0.045)
			moundCeiling := p.MaxH * (1.75 + 0.55*wave)
			edgeDist := math.Min(float64(i)+0.5, float64(p.N-i)-0.5) * ColW
			edgeT := math.Min(1, edgeDist/(moundCeiling*1.8))
			maxCap := moundCeiling * math.Sqrt(edgeT)
			if float64(p.Caps[i]) < maxCap {
				p.Caps[i] = float32(math.Min(maxCap, float64(p.Caps[i])+amount*w*0.35))
			}
		}
	}
}

// SetColumn sets one column's height.
func (p *Pile) SetColumn(c int, h float64) {
	if c < 0 || c >= p.N {
		return
	}
	p.Total += h - float64(p.H[c])
	p.H[c] = float32(h)
	p.note(c)
}

// OcclusionRect is a window rectangle for occlusion tests.
type OcclusionRect struct{ MinX, MinY, MaxX, MaxY float64 }

// Occlude hides columns whose probe point (colX, topY+probeY) is inside one
// of rects; hidden snow is lost silently and uncovering does not bring it
// back. Returns true when anything changed.
func (p *Pile) Occlude(rects []OcclusionRect, probeY float64) bool {
	changed := false
	for c := 0; c < p.N; c++ {
		x := p.ColX(c)
		y := p.TopY + probeY
		hidden := false
		for _, rect := range rects {
			if x >= rect.MinX && x <= rect.MaxX && y >= rect.MinY && y <= rect.MaxY {
				hidden = true
				break
			}
		}
		if hidden && p.Occ[c] == 0 {
			p.Occ[c] = 1
			p.Total -= float64(p.H[c])
			p.H[c] = 0
			p.note(c)
			changed = true
		} else if !hidden && p.Occ[c] != 0 {
			p.Occ[c] = 0
			p.note(c)
			changed = true
		}
	}
	return changed
}

// Relax slumps snow from higher columns to lower ones; slopes steeper than
// 1 pt per column decay 30 % per pass. Returns how much snow moved.
func (p *Pile) Relax() float64 {
	moved := 0.0
	h := p.H
	caps := p.Caps
	occ := p.Occ
	for i := 0; i+1 < p.N; i++ {
		if occ[i] != 0 || occ[i+1] != 0 {
			continue
		}
		d := float64(h[i] - h[i+1])
		if math.Abs(d) <= 1.0 {
			continue
		}
		m := (math.Abs(d) - 1) * 0.3
		if d < 0 {
			m = -m
		}
		h[i] = float32(math.Max(0, math.Min(float64(caps[i]), float64(h[i])-m)))
		h[i+1] = float32(math.Max(0, math.Min(float64(caps[i+1]), float64(h[i+1])+m)))
		p.note(i)
		p.note(i + 1)
		moved += math.Abs(m)
	}
	p.recount()
	return moved
}

// PileClump is one clump released from a pile.
type PileClump struct{ X, Y, Vx, Vy float64 }

// Release turns the pile into clumps (SnowScene.swift:471-497): one clump
// per 3.5 pt of column height, scaled down to the clump budget, flung off
// with fling. rand01 is the scene's random source. Does not clear the pile.
func (p *Pile) Release(fling PileClump, budget float64, rand01 func() float64) []PileClump {
	var out []PileClump
	total := p.Total
	if total <= 0.5 {
		return out
	}
	k := math.Min(1, budget/math.Max(1, total/3.5))
	for c := 0; c < p.N; c++ {
		if p.H[c] <= 0.6 {
			continue
		}
		amount := float64(p.H[c]) / 3.5 * k
		for amount > 0 {
			if amount < 1 && rand01() > amount {
				break
			}
			out = append(out, PileClump{
				X:  p.ColX(c) + (rand01()*3 - 1.5),
				Y:  p.TopY + rand01()*float64(p.H[c]),
				Vx: fling.X + (rand01()*80 - 40),
				Vy: fling.Y + (10 + rand01()*70),
			})
			amount -= 1
		}
	}
	return out
}

// Clear empties the pile.
func (p *Pile) Clear() {
	for i := range p.H {
		if p.H[i] != 0 {
			p.H[i] = 0
			p.note(i)
		}
		p.hwater[i] = 0
	}
	p.Total = 0
}

func (p *Pile) recount() {
	total := 0.0
	for i := 0; i < p.N; i++ {
		total += float64(p.H[i])
	}
	p.Total = total
}

// Wipe empties the columns between fromX and toX (the plow's path); returns
// how much was taken.
func (p *Pile) Wipe(fromX, toX float64) float64 {
	c0 := p.ColAt(math.Min(fromX, toX))
	c1 := p.ColAt(math.Max(fromX, toX))
	taken := 0.0
	lo := int(math.Max(0, float64(c0)))
	hi := int(math.Min(float64(p.N-1), float64(c1)))
	for c := lo; c <= hi; c++ {
		if p.H[c] > 0.4 {
			taken += float64(p.H[c])
			p.Total -= float64(p.H[c])
			p.H[c] = 0
			p.note(c)
		}
		p.hwater[c] = 0
	}
	return taken
}

// Draw composites the pile's cached bitmap: the shade, body and rim are
// rasterized into it once and refreshed strip by strip as columns change
// (Pile.updateBitmap), so a repaint costs a blit of the damaged area
// instead of rebuilding and re-rasterizing the heightmap polygons.
func (p *Pile) Draw(cr *vec.Ctx) {
	if p.Total < 0.5 {
		return
	}
	p.updateBitmap()
	if p.bmp == nil {
		return
	}
	// The bitmap is in pile-local user units captured at device
	// resolution with rows increasing in +y; user (0,-4) is its pixel
	// (0,0). Blitted so the base line lands on (MinX, TopY).
	cr.Save()
	cr.Translate(p.MinX, p.TopY)
	cr.Translate(0, -4)
	cr.Scale(1/pileBmpScale, 1/pileBmpScale)
	cr.DrawImage(p.bmp, 1)
	cr.Restore()
}

// pileBmpScale is the capture resolution of the pile bitmaps: flat fills
// and a soft additive rim gain nothing from supersampling beyond AA, so
// device resolution is enough (and point sampling is exact there).
const pileBmpScale = 1.0

// updateBitmap re-renders the stale column strips of the pile bitmap.
// Everything mutating the pile's art lands in note(), so the dirty set is
// precise; a resize or a depth change re-renders the whole strip. Dirty
// columns render in clusters: snowfall dirties scattered columns across
// the strip, and one union span would cost the whole width for a handful
// of changed pixels — clusters merge only when the gap between them is
// cheaper to re-render than another strip pass.
func (p *Pile) updateBitmap() {
	full := p.bmp == nil || p.bw != p.N || p.bmaxH != p.MaxH
	if !full && p.bdirtyZero() {
		p.bmpCells = 0
		return
	}
	p.bmpCells = 0
	// Bitmap height: the deepest the snow can stand plus the shade offset
	// below and the rim glow above.
	height := p.MaxH + 8
	if height < 24 {
		height = 24
	}
	wpx := int(math.Ceil(p.Width * pileBmpScale))
	hpx := int(math.Ceil(height * pileBmpScale))
	if wpx < 1 || hpx < 1 {
		p.bmp = nil
		return
	}
	if full {
		if p.bmp == nil || p.bmp.W != wpx || p.bmp.H != hpx {
			p.bmp = vec.NewImage(wpx, hpx)
		} else {
			p.bmp.Clear()
		}
		if p.bmpCtx == nil {
			p.bmpCtx = vec.NewCtx(p.bmp)
		}
		p.bw = p.N
		p.bmaxH = p.MaxH
		p.renderStrip(0, p.N, wpx, hpx)
		for i := range p.bdirty {
			p.bdirty[i] = 0
		}
		return
	}
	// Re-render the dirty columns cluster by cluster. Gaps of a few
	// columns join their neighbours: a strip pass costs setup either way,
	// and the seam columns in between come out identical.
	c := 0
	for c < p.N {
		if !p.bitDirty(c) {
			c++
			continue
		}
		c0 := c
		last := c
		c++
		for c < p.N {
			if p.bitDirty(c) {
				last = c
				c++
				continue
			}
			// Join across gaps narrower than what a separate pass costs.
			gap := 0
			for gap < 8 && c+gap < p.N && !p.bitDirty(c+gap) {
				gap++
			}
			if gap >= 8 || c+gap >= p.N {
				break
			}
			c += gap
		}
		p.renderStrip(c0, last+1, wpx, hpx)
		for cc := c0; cc < last+1; cc++ {
			p.bdirty[cc/64] &^= 1 << uint(cc%64)
		}
	}
}

func (p *Pile) bitDirty(c int) bool { return p.bdirty[c/64]&(1<<uint(c%64)) != 0 }

func (p *Pile) bdirtyZero() bool {
	for _, w := range p.bdirty {
		if w != 0 {
			return false
		}
	}
	return true
}

// renderStrip re-renders the art of columns [c0,c1) into the bitmap.
func (p *Pile) renderStrip(c0, c1, wpx, hpx int) {
	// The strip in user x (pile-local), expanded for the stroke caps and
	// the AA fringe.
	ux0 := float64(c0)*ColW - 3
	ux1 := float64(c1)*ColW + 3
	px0 := int(math.Floor(ux0 * pileBmpScale))
	px1 := int(math.Ceil(ux1 * pileBmpScale))
	if px0 < 0 {
		px0 = 0
	}
	if px1 > wpx {
		px1 = wpx
	}
	if px1 <= px0 {
		return
	}
	p.bmpCells += (px1 - px0) * hpx
	sub := p.bmp.Sub(px0, 0, px1, hpx)
	sub.Clear()
	bcr := p.bmpCtx
	bcr.Reset(sub)
	// Canvas mapping like renderSprite's: rows increase in +y user order,
	// user (px0/scale, -4) at sub-pixel (0,0) — the base line y=0 sits at
	// row 4, leaving room for the shade below it.
	bcr.Scale(pileBmpScale, pileBmpScale)
	bcr.Translate(-float64(px0)/pileBmpScale, 4)
	bcr.ClipRect(vec.Rect{X1: px1 - px0, Y1: hpx})
	// Only the strip's columns are rebuilt; the rasterizer's clip keeps
	// the seam exact. The art window reaches two columns past the strip
	// on both sides: the body path closes every snow run with a ramp to
	// the base line and the rim stroke caps its ends, so a window that
	// ends inside the painted span would draw that fake end-of-run art
	// where the full strip interpolates — a permanent notch exactly one
	// column wide wherever a cluster edge once fell. Two columns out,
	// every path node and stroke cap that can reach a painted pixel is
	// part of the window, and the truncation art lands in the clipped
	// margin.
	ac0 := c0 - 2
	if ac0 < 0 {
		ac0 = 0
	}
	ac1 := c1 + 2
	if ac1 >= p.N {
		ac1 = p.N - 1
	}
	p.drawArt(bcr, ac0, ac1)
}

// drawArt is the pile's vector art in pile-local user units (origin at
// MinX, TopY): the shade, the body and the additive rim. It renders into
// the bitmap cache; the columns are the full strip — the bitmap clip
// already limits the work.
func (p *Pile) drawArt(cr *vec.Ctx, c0, c1 int) {
	h := p.H
	occ := p.Occ

	cr.Save()
	cr.Translate(0, -1.5)
	p.bodyPathLocal(cr, c0, c1)
	paint.Fill(cr, pileShade, 0)
	cr.Restore()

	p.bodyPathLocal(cr, c0, c1)
	paint.Fill(cr, pileBody, 0)

	cr.Save()
	cr.SetOperator(vec.Add)
	cr.Translate(0, 0.6)
	open := false
	cr.NewPath()
	for c := c0; c <= c1; c++ {
		if occ[c] != 0 || h[c] <= 0.6 {
			if open {
				paint.Stroke(cr, pileRim, 2.2, 0)
				cr.NewPath()
				open = false
			}
			continue
		}
		x := p.ColX(c) - p.MinX
		y := float64(h[c])
		if !open {
			cr.MoveTo(x, y)
			open = true
		} else {
			cr.LineTo(x, y)
		}
	}
	if open {
		paint.Stroke(cr, pileRim, 2.2, 0)
	}
	cr.Restore()
}

// bodyPathLocal is bodyPath in pile-local units for the bitmap capture:
// the base line is y 0, the strip starts at x 0.
func (p *Pile) bodyPathLocal(cr *vec.Ctx, c0, c1 int) {
	cr.NewPath()
	started := false
	lastC := -1
	lx := func(c int) float64 { return p.ColX(c) - p.MinX }
	for c := c0; c <= c1; c++ {
		if p.Occ[c] != 0 || p.H[c] <= 0.01 {
			if started {
				cr.LineTo(lx(lastC)+ColW/2, 0)
				cr.ClosePath()
				started = false
			}
			continue
		}
		if !started {
			cr.MoveTo(lx(c)-ColW/2, 0)
			started = true
		}
		cr.LineTo(lx(c), float64(p.H[c]))
		lastC = c
	}
	if started {
		cr.LineTo(lx(lastC)+ColW/2, 0)
		cr.ClosePath()
	}
}
