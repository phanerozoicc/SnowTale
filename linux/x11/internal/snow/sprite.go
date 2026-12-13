package snow

import "math"

// Pixel bytes are stored in the X server's memory order (blue, green, red,
// alpha on little-endian machines); PixelLayout.OA is -1 without alpha.

// stop is a gradient colour stop.
type stop struct{ pos, r, g, b, a float64 }

// Soft-flake gradient, ported from the macOS app: a radial gradient with a
// warm-white core and a faint golden halo. pos is the distance from the
// centre as a fraction of the radius.
var softStops = [...]stop{
	{0.00, 1.00, 0.99, 0.95, 1.00},
	{0.32, 1.00, 0.96, 0.86, 0.72},
	{0.62, 1.00, 0.84, 0.52, 0.22},
	{1.00, 1.00, 0.80, 0.45, 0.00},
}

// lut is one entry of the soft-flake lookup table: straight (not
// premultiplied) colour and opacity, all 0..255.
type lut struct{ b, g, r, a uint8 }

// softLUT[i] is the soft flake's colour where ρ² = i/255 and ρ is the
// distance from the centre as a fraction of the radius. Indexing by ρ²
// avoids a square root per pixel.
var softLUT [256]lut

func init() {
	for i := range softLUT {
		rho := math.Sqrt(float64(i) / 255)
		r, g, b, a := gradient(softStops[:], rho)
		softLUT[i] = lut{
			b: uint8(b*255 + 0.5),
			g: uint8(g*255 + 0.5),
			r: uint8(r*255 + 0.5),
			a: uint8(a*255 + 0.5),
		}
	}
}

// gradient evaluates a gradient with linear interpolation at pos.
func gradient(stops []stop, pos float64) (r, g, b, a float64) {
	if pos <= stops[0].pos {
		s := stops[0]
		return s.r, s.g, s.b, s.a
	}
	for i := 1; i < len(stops); i++ {
		if pos <= stops[i].pos {
			s0, s1 := stops[i-1], stops[i]
			t := (pos - s0.pos) / (s1.pos - s0.pos)
			return s0.r + (s1.r-s0.r)*t, s0.g + (s1.g-s0.g)*t, s0.b + (s1.b-s0.b)*t, s0.a + (s1.a-s0.a)*t
		}
	}
	s := stops[len(stops)-1]
	return s.r, s.g, s.b, s.a
}

// Crystal geometry, in units of the crystal's drawn size s. The values come
// from the macOS texture, which is drawn at 96 px: six arms with two
// chevrons each, a glowing core and a soft golden glow.
const (
	crystArmLen  = 0.45
	crystArmCap  = 3.4 / 96 / 2 // half line width
	crystChevCap = 2.4 / 96 / 2
	crystCoreR   = 5.2 / 96
	crystGlowR   = 0.34
)

// Sprite is a pre-rendered crystal: premultiplied RGBA at full opacity.
type Sprite struct {
	W, H int
	Pix  []byte // W*H*4 bytes, blue, green, red, alpha
}

var crystGlowStops = [...]stop{
	{0, 1.00, 0.88, 0.56, 0.65},
	{1, 1.00, 0.80, 0.42, 0.00},
}

// renderCrystal draws a six-armed crystal of drawn size d pixels.
func renderCrystal(d float64) *Sprite {
	w := int(math.Ceil(d)) + 2
	if w < 4 {
		w = 4
	}
	s := &Sprite{W: w, H: w, Pix: make([]byte, w*w*4)}
	c := float64(w) / 2
	cos, sin := math.Cos, math.Sin

	// Soft glow behind everything.
	gr := crystGlowR * d
	for py := 0; py < w; py++ {
		for px := 0; px < w; px++ {
			dist := math.Hypot(float64(px)+0.5-c, float64(py)+0.5-c)
			if dist >= gr {
				continue
			}
			// Fade linearly to the rim, with a one pixel anti-aliased edge.
			t := gr - dist
			if t > 1 {
				t = 1
			}
			t *= 1 - dist/gr
			r, g, b, a := gradient(crystGlowStops[:], dist/gr)
			s.set(px, py, r, g, b, a*t)
		}
	}
	// Six arms with two chevrons each.
	for i := 0; i < 6; i++ {
		a := float64(i) * math.Pi / 3
		dx, dy := cos(a), sin(a)
		s.capsule(c, c, c+dx*crystArmLen*d, c+dy*crystArmLen*d, crystArmCap*d, 1.0, 0.99, 0.94, 0.98)
		for _, ch := range [][2]float64{{0.20, 0.11}, {0.33, 0.095}} {
			bx := c + dx*ch[0]*d
			by := c + dy*ch[0]*d
			for side := -1.0; side <= 1.0; side += 2 {
				a2 := a + side*(math.Pi/3.4)
				s.capsule(bx, by, bx+cos(a2)*ch[1]*d, by+sin(a2)*ch[1]*d, crystChevCap*d, 1.0, 0.99, 0.94, 0.98)
			}
		}
	}
	// Bright core.
	s.disc(c, c, crystCoreR*d, 1.0, 1.0, 0.97, 1.0)
	return s
}

// set blends a straight colour with opacity a over the pixel (x, y).
func (s *Sprite) set(x, y int, r, g, b, a float64) {
	if x < 0 || y < 0 || x >= s.W || y >= s.H || a <= 0 {
		return
	}
	p := s.Pix[(y*s.W+x)*4:]
	ia := 1 - a
	p[0] = uint8(b*255*a + float64(p[0])*ia + 0.5)
	p[1] = uint8(g*255*a + float64(p[1])*ia + 0.5)
	p[2] = uint8(r*255*a + float64(p[2])*ia + 0.5)
	p[3] = uint8(a*255 + float64(p[3])*ia + 0.5)
}

// capsule blends a round-capped line segment into the sprite.
func (s *Sprite) capsule(x0, y0, x1, y1, radius, r, g, b, a float64) {
	pad := radius + 1
	xa, xb := math.Min(x0, x1)-pad, math.Max(x0, x1)+pad
	ya, yb := math.Min(y0, y1)-pad, math.Max(y0, y1)+pad
	vx, vy := x1-x0, y1-y0
	ll := vx*vx + vy*vy
	for py := int(math.Max(0, math.Floor(ya))); py < s.H && float64(py) < yb; py++ {
		for px := int(math.Max(0, math.Floor(xa))); px < s.W && float64(px) < xb; px++ {
			// Distance from the pixel centre to the segment.
			wx, wy := float64(px)+0.5-x0, float64(py)+0.5-y0
			t := 0.0
			if ll > 0 {
				t = (wx*vx + wy*vy) / ll
				if t > 1 {
					t = 1
				}
			}
			dx, dy := wx-vx*t, wy-vy*t
			cov := 0.5 - (math.Sqrt(dx*dx+dy*dy) - radius)
			if cov <= 0 {
				continue
			}
			if cov > 1 {
				cov = 1
			}
			s.set(px, py, r, g, b, a*cov)
		}
	}
}

// disc blends a filled circle into the sprite.
func (s *Sprite) disc(x0, y0, radius, r, g, b, a float64) {
	lo := math.Max(0, math.Floor(x0-radius-1))
	hi := math.Min(float64(s.W), x0+radius+1)
	for py := int(math.Max(0, math.Floor(y0-radius-1))); py < s.H && float64(py) < y0+radius+1; py++ {
		for px := int(lo); px < s.W && float64(px) < hi; px++ {
			cov := radius - math.Hypot(float64(px)+0.5-x0, float64(py)+0.5-y0) + 0.5
			if cov <= 0 {
				continue
			}
			if cov > 1 {
				cov = 1
			}
			s.set(px, py, r, g, b, a*cov)
		}
	}
}

// Sprites are cached by drawn size (half-pixel steps) and orientation.
// A crystal has six-fold symmetry with mirror axes, so only a 30° sector
// of orientations matters.
const (
	spriteSizeSteps = 512
	spriteRotSteps  = 12
	spriteBytesMax  = 32 << 20
)

type spriteCache struct {
	tab   [spriteSizeSteps][spriteRotSteps]*Sprite
	bytes int
}

// get returns the sprite for a crystal, rendering it when needed.
func (sc *spriteCache) get(size, rot float32) *Sprite {
	si := int(size*2 + 0.5)
	if si < 2 {
		si = 2
	}
	if si >= spriteSizeSteps {
		si = spriteSizeSteps - 1
	}
	sector := math.Pi / 6
	a := math.Mod(float64(rot), sector)
	if a < 0 {
		a += sector
	}
	if a > sector/2 {
		a = sector - a
	}
	ri := int(a / sector * spriteRotSteps)
	if ri >= spriteRotSteps {
		ri = spriteRotSteps - 1
	}
	sp := sc.tab[si][ri]
	if sp == nil {
		if sc.bytes > spriteBytesMax {
			// Full: forget everything, the sprites in use are re-rendered.
			sc.tab = [spriteSizeSteps][spriteRotSteps]*Sprite{}
			sc.bytes = 0
		}
		sp = renderCrystal(float64(si) / 2)
		sc.bytes += len(sp.Pix)
		sc.tab[si][ri] = sp
	}
	return sp
}
