package app

// Pixel rectangles and the merging that keeps the per-frame rectangle
// count bounded. Ported from the old snow renderer (internal/snow), which
// the scene pipeline replaced.

import (
	"math"
	"sort"

	"github.com/zeyu-snowtale/SnowTale/linux/x11/internal/vec"
)

// Rect is a pixel rectangle on the display, half-open: X0 <= x < X1.
type Rect = vec.Rect

// PixelLayout says where the colour components live inside a 4-byte pixel.
type PixelLayout struct {
	OB, OG, OR int // byte offsets of blue, green and red
	OA         int // byte offset of alpha, or -1 when the pixel has none
}

// rectArea returns a rectangle's area in pixels.
func rectArea(b Rect) int { return (b.X1 - b.X0) * (b.Y1 - b.Y0) }

// unionRects returns the smallest rectangle containing both.
func unionRects(a, b Rect) Rect {
	if b.X0 < a.X0 {
		a.X0 = b.X0
	}
	if b.Y0 < a.Y0 {
		a.Y0 = b.Y0
	}
	if b.X1 > a.X1 {
		a.X1 = b.X1
	}
	if b.Y1 > a.Y1 {
		a.Y1 = b.Y1
	}
	return a
}

// rectMerger merges rectangles until at most maxRects remain, reusing its
// scratch buffers across frames. Neighbouring rectangles are glued while
// the union is not much larger than its parts, so the extra pixels that
// have to be redrawn stay limited.
type rectMerger struct {
	order   []int32
	in, out []Rect
	scratch []Rect
}

// mergeDown merges rects until at most maxRects remain. The input is not
// modified; the result is valid until the next call.
func (m *rectMerger) mergeDown(rects []Rect, maxRects int) []Rect {
	if len(rects) <= maxRects {
		return rects
	}
	m.order = m.order[:0]
	for i := range rects {
		m.order = append(m.order, int32(i))
	}
	sort.Slice(m.order, func(a, b int) bool { return rects[m.order[a]].Y0 < rects[m.order[b]].Y0 })
	m.in = m.in[:0]
	for _, i := range m.order {
		m.in = append(m.in, rects[i])
	}
	in := m.in
	scratch := m.scratch
	threshold := 1.3
	for iter := 0; iter < 10; iter++ {
		out := m.out[:0]
		cur := in[0]
		for _, b := range in[1:] {
			if b.Y0 <= cur.Y1+4 {
				u := unionRects(cur, b)
				if float64(rectArea(u)) <= threshold*float64(rectArea(cur)+rectArea(b)) {
					cur = u
					continue
				}
			}
			out = append(out, cur)
			cur = b
		}
		out = append(out, cur)
		if len(out) <= maxRects {
			m.out = out
			return out
		}
		// Not enough: start over from the result with a looser threshold.
		threshold *= 1.6
		in, scratch = out, in
		m.in, m.scratch = in, scratch
	}
	// Still too many (huge spread-out clouds): group them by force.
	out := m.out[:0]
	per := (len(in) + maxRects - 1) / maxRects
	if per < 2 {
		per = 2
	}
	for i := 0; i < len(in); i += per {
		cur := in[i]
		for _, b := range in[i+1 : minInt(i+per, len(in))] {
			cur = unionRects(cur, b)
		}
		out = append(out, cur)
	}
	m.out = out
	return out
}

func minInt(a, b int) int {
	if a < b {
		return a
	}
	return b
}

// clipRect limits a rectangle to a w×h display.
func clipRect(b Rect, w, h int) Rect {
	if b.X0 < 0 {
		b.X0 = 0
	}
	if b.Y0 < 0 {
		b.Y0 = 0
	}
	if b.X1 > w {
		b.X1 = w
	}
	if b.Y1 > h {
		b.Y1 = h
	}
	return b
}

// flakeBox returns the pixels a flake covers: its sprite plus margin,
// clipped to the display.
func flakeBox(x, y, d float32, w, h int) Rect {
	half := 0.5*float64(d) + 2
	return clipRect(Rect{
		X0: int(math.Floor(float64(x) - half)), Y0: int(math.Floor(float64(y) - half)),
		X1: int(math.Ceil(float64(x) + half)), Y1: int(math.Ceil(float64(y) + half)),
	}, w, h)
}
