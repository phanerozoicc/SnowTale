package scene

// Sprite caching: static vector art (buddy bodies, tree silhouettes, bulb
// glass, snowball shells) is rasterized once into a small premultiplied
// bitmap and then alpha-blitted per repaint instead of re-running the
// path construction and scanline rasterization every time. Animation that
// is a pure transform (translation, scale, rotation, alpha fade) happens
// in the blit; only art whose SHAPE changes is re-rendered.

import (
	"github.com/zeyu-snowtale/SnowTale/linux/x11/internal/vec"
)

// spriteScale is the capture resolution of the bitmaps in device pixels
// per user unit. Sprites draw scaled down most of the time, so 2× keeps
// them crisp under the pop-in/squash magnification (up to ~1.7×) while a
// full scene's cache stays within a few MB.
const spriteScale = 2.0

// spriteKey identifies one piece of cached art. The integers are small
// enums, quantized sizes or color bits — whatever the art depends on.
type spriteKey struct {
	kind int32
	a    int32
	b    int32
	c    int32
}

const spriteCacheCap = 512 // entries; beyond this the cache resets

// spriteCache is the scene's lazily-populated bitmap store. Entries never
// change once rendered: art that depends on mutable state keys that state.
type spriteCache struct {
	m       map[spriteKey]*sprite
	entries int
}

type sprite struct {
	im *vec.Image
	// ox, oy: the user-space origin of the art inside the bitmap — pixel
	// (ox·scale, oy·scale) corresponds to user (0,0). Drawing the sprite
	// at the art's origin is Translate back by the origin.
	ox, oy float64
	scale  float64
}

var sprites = &spriteCache{m: map[spriteKey]*sprite{}}

// renderSprite rasterizes draw into a fresh bitmap: the art's user bounds
// (x0,y0)-(x1,y1) padded by pad, at spriteScale resolution.
func renderSprite(x0, y0, x1, y1, pad float64, draw func(cr *vec.Ctx)) *sprite {
	return renderSpriteAt(spriteScale, x0, y0, x1, y1, pad, draw)
}

// renderSpriteAt is renderSprite at a custom capture resolution — flat
// gradients and soft glows have nothing to gain from supersampling, so
// big static art (the night band) captures at device resolution.
func renderSpriteAt(scale, x0, y0, x1, y1, pad float64, draw func(cr *vec.Ctx)) *sprite {
	x0 -= pad
	y0 -= pad
	x1 += pad
	y1 += pad
	w := int((x1-x0)*scale + 0.99)
	h := int((y1-y0)*scale + 0.99)
	if w < 1 {
		w = 1
	}
	if h < 1 {
		h = 1
	}
	im := vec.NewImage(w, h)
	cr := vec.NewCtx(im)
	// Rows of the bitmap increase in +x/+y user order: user (x0,y0) is
	// pixel (0,0), one user unit spans scale pixels. The same mapping is
	// composed into every blit, so art lands where the vector drawing
	// would under ANY outer transform, mirrors included.
	cr.Scale(scale, scale)
	cr.Translate(-x0, -y0)
	draw(cr)
	// Trim the bitmap to its non-zero content: capture boxes are generous
	// for safety, and every transparent border pixel is wasted blit work
	// on every repaint, forever.
	tx0, ty0, tx1, ty1 := contentBox(im)
	if tx0 > 0 || ty0 > 0 || tx1 < w || ty1 < h {
		if tx1 <= tx0 || ty1 <= ty0 {
			// Fully transparent art: keep a single pixel.
			tx0, ty0, tx1, ty1 = 0, 0, 1, 1
		}
		im = im.Sub(tx0, ty0, tx1, ty1)
		x0 += float64(tx0) / scale
		y0 += float64(ty0) / scale
	}
	return &sprite{im: im, ox: x0, oy: y0, scale: scale}
}

// contentBox scans the alpha channel for the bounding box of non-zero
// pixels, half-open coordinates.
func contentBox(im *vec.Image) (x0, y0, x1, y1 int) {
	x0, y0, x1, y1 = im.W, im.H, 0, 0
	for y := 0; y < im.H; y++ {
		row := im.Pix[y*im.Stride:]
		for x := 0; x < im.W; x++ {
			if row[x*4+3] != 0 {
				if x < x0 {
					x0 = x
				}
				if x+1 > x1 {
					x1 = x + 1
				}
				if y < y0 {
					y0 = y
				}
				if y+1 > y1 {
					y1 = y + 1
				}
			}
		}
	}
	return
}

// get returns the cached sprite, rendering it on first use.
func (sc *spriteCache) get(key spriteKey, x0, y0, x1, y1, pad float64, draw func(cr *vec.Ctx)) *sprite {
	return sc.getAt(key, spriteScale, x0, y0, x1, y1, pad, draw)
}

// getAt is get at a custom capture resolution.
func (sc *spriteCache) getAt(key spriteKey, scale, x0, y0, x1, y1, pad float64, draw func(cr *vec.Ctx)) *sprite {
	if sp, ok := sc.m[key]; ok {
		return sp
	}
	if sc.entries >= spriteCacheCap {
		// Art keys are few and stable; a reset only costs a one-time
		// re-render of what is actually visible.
		sc.m = map[spriteKey]*sprite{}
		sc.entries = 0
	}
	sp := renderSpriteAt(scale, x0, y0, x1, y1, pad, draw)
	sc.m[key] = sp
	sc.entries++
	return sp
}

// blit composites the sprite with the current transform so that the art
// lands exactly where the vector drawing at the same transform would:
// the caller sets up the transform of the art's ORIGIN, and blit anchors
// the bitmap's captured user bounds there. alpha scales every channel.
func blit(cr *vec.Ctx, sp *sprite, alpha float64) {
	cr.Save()
	// User (ox,oy) sits at bitmap pixel (0,0); pixels are 1/spriteScale
	// user units. This composes to exactly the capture mapping, so every
	// outer transform (translate/scale/mirror/rotate) applies to the art
	// the way it would to the vectors.
	cr.Translate(sp.ox, sp.oy)
	cr.Scale(1/sp.scale, 1/sp.scale)
	cr.DrawImage(sp.im, alpha)
	cr.Restore()
}

// blitAt is blit for art drawn at a translated origin.
func blitAt(cr *vec.Ctx, sp *sprite, x, y, alpha float64) {
	cr.Save()
	cr.Translate(x, y)
	blit(cr, sp, alpha)
	cr.Restore()
}
