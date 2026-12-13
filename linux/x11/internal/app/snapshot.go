package app

import (
	"github.com/zeyu-snowtale/SnowTale/linux/x11/internal/snow"
	"github.com/zeyu-snowtale/SnowTale/linux/x11/internal/x11"
)

// snapshot keeps a copy of what lies under the snow on one display.
//
// Without a compositor an overlay window has to paint every pixel itself,
// so flakes are drawn over a copy of the desktop. The copy is taken when
// the overlay starts and then refreshed a few rows per frame, skipping the
// pixels that are under a flake at that moment (they would show the flake
// itself). A full pass over a 1080p display takes about 1.5 s, so changes
// below the flakes (moving windows, a new wallpaper) follow with a short
// delay only inside the flakes.
type snapshot struct {
	c    *x11.Conn
	root uint32
	x, y int // position of the display inside the root window
	w, h int
	bg   []byte  // w*h*4 bytes, shared with the renderer
	cov  []int32 // per pixel: how many snow rectangles cover it
	next int     // next row to refresh
}

// refreshBudget is how many bytes of background are re-read per frame.
const refreshBudget = 96 << 10

// captureRows is the height of one strip of a full capture.
const captureRows = 256

func newSnapshot(c *x11.Conn, root uint32, x, y, w, h int, ren *snow.Renderer) *snapshot {
	s := &snapshot{c: c, root: root}
	s.resize(x, y, w, h, ren.Background())
	return s
}

// resize prepares the snapshot for a new display size; the background
// buffer belongs to the renderer and was just replaced by it.
func (s *snapshot) resize(x, y, w, h int, bg []byte) {
	s.x, s.y, s.w, s.h, s.bg = x, y, w, h, bg
	s.cov = make([]int32, w*h)
	s.next = 0
}

// captureAll re-reads the whole display.
func (s *snapshot) captureAll() error {
	for y := 0; y < s.h; y += captureRows {
		n := captureRows
		if y+n > s.h {
			n = s.h - y
		}
		img, err := s.c.GetImage(s.root, s.x, s.y+y, uint16(s.w), uint16(n), ^uint32(0))
		if err != nil {
			return err
		}
		s.merge(img, y)
	}
	return nil
}

// update moves the coverage map from the previous frame's rectangles to
// the current ones.
func (s *snapshot) update(old, cur []snow.Rect) {
	for _, r := range old {
		s.add(r, -1)
	}
	for _, r := range cur {
		s.add(r, 1)
	}
}

func (s *snapshot) add(r snow.Rect, delta int32) {
	if r.X0 < 0 || r.Y0 < 0 || r.X1 > s.w || r.Y1 > s.h {
		return
	}
	for y := r.Y0; y < r.Y1; y++ {
		row := s.cov[y*s.w+r.X0 : y*s.w+r.X1]
		for i := range row {
			row[i] += delta
		}
	}
}

// refresh re-reads the next strip of the display, outside the flakes.
func (s *snapshot) refresh() error {
	if s.w <= 0 || s.h <= 0 {
		return nil
	}
	rows := refreshBudget / (s.w * 4)
	if rows < 1 {
		rows = 1
	}
	if rows > s.h {
		rows = s.h
	}
	if s.next >= s.h {
		s.next = 0
	}
	n := rows
	if s.next+n > s.h {
		n = s.h - s.next
	}
	img, err := s.c.GetImage(s.root, s.x, s.y+s.next, uint16(s.w), uint16(n), ^uint32(0))
	if err != nil {
		return err
	}
	s.merge(img, s.next)
	s.next += n
	return nil
}

// merge copies an image of the display (drawn at row y0) into the
// background, leaving covered pixels alone.
func (s *snapshot) merge(img *x11.Image, y0 int) {
	if img.Stride < s.w*4 || len(img.Data) < img.Stride*img.Height {
		return
	}
	for row := 0; row < img.Height && y0+row < s.h; row++ {
		cov := s.cov[(y0+row)*s.w:]
		dst := s.bg[(y0+row)*s.w*4:]
		src := img.Data[row*img.Stride:]
		for x := 0; x < s.w; {
			if cov[x] != 0 {
				x++
				continue
			}
			end := x
			for end < s.w && cov[end] == 0 {
				end++
			}
			copy(dst[x*4:end*4], src[x*4:end*4])
			x = end
		}
	}
}
