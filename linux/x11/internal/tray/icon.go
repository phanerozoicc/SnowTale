// Package tray puts a StatusNotifierItem on the user's top bar: a snowflake
// icon with a menu that pauses the snow, changes the density, the displays
// and the frame rate, and quits the app — the X11 counterpart of the macOS
// status item and the GNOME extension's panel indicator.
//
// The protocol is KDE's StatusNotifierItem for the icon (exported on
// /StatusNotifierItem) plus libappindicator's dbusmenu for the menu itself
// (exported on /MenuBar), which is what GNOME with Ubuntu's appindicator
// extension speaks.
package tray

import (
	"math"

	"github.com/zeyu-snowtale/SnowTale/linux/x11/internal/vec"
)

// Pixmap is one entry of the StatusNotifierItem IconPixmap array: pixels in
// ARGB32, stored A first in memory, rows top to bottom, not premultiplied.
// The two icon sizes the panel bar usually asks for are 22 and 24 px.
type Pixmap struct {
	Width  int32
	Height int32
	Data   []byte
}

// iconSizes are the pixmap variants handed to the notifier host.
var iconSizes = []int{22, 24}

// normalIcon is the bright snowflake, dimIcon the paused one. Both are
// white-on-transparent: the GNOME top bar is dark, and grayscale is what a
// symbolic tray icon is supposed to be. The dim variant is the same flake
// at half opacity rather than a different drawing, so the user sees a state
// change, not a different icon.
var normalIcon, dimIcon []Pixmap

func init() {
	normalIcon = makeIcons(1.0)
	dimIcon = makeIcons(0.45)
}

// makeIcons draws the snowflake in every size at the given alpha.
func makeIcons(alpha float64) []Pixmap {
	out := make([]Pixmap, len(iconSizes))
	for i, size := range iconSizes {
		out[i] = drawSnowflake(size, alpha)
	}
	return out
}

// drawSnowflake rasterizes a six-armed flake: every arm carries two pairs of
// side branches at 60 degrees, like a stellar dendrite's hexagonal symmetry.
// Drawing goes through the scene's own vector rasterizer, so the strokes are
// anti-aliased the same way the flakes on screen are.
func drawSnowflake(size int, alpha float64) Pixmap {
	img := vec.NewImage(size, size)
	c := vec.NewCtx(img)
	c.SetLineWidth(float64(size) / 15)
	c.SetSourceRGBA(1, 1, 1, alpha)

	cx, cy := float64(size)/2, float64(size)/2
	r := float64(size)*0.5 - c.LineWidth()/2 - 0.5

	for arm := 0; arm < 6; arm++ {
		a := float64(arm)*math.Pi/3 - math.Pi/2 // start one arm straight up
		// The main arm, slightly inset from the center so the six arms
		// read as six strokes instead of one blob.
		x0, y0 := cx+math.Cos(a)*r*0.08, cy+math.Sin(a)*r*0.08
		x1, y1 := cx+math.Cos(a)*r, cy+math.Sin(a)*r
		c.MoveTo(x0, y0)
		c.LineTo(x1, y1)
		// One pair of short barbs per arm, angled 60 degrees forward
		// (toward the arm tip) — the chevrons of a stellar dendrite.
		// Longer or denser barbs fill the 22 px canvas into a lattice
		// blob, so they stay sparse and short.
		t := 0.62
		bx, by := cx+math.Cos(a)*r*t, cy+math.Sin(a)*r*t
		bl := r * 0.2
		for _, side := range []float64{-1, 1} {
			ba := a + side*math.Pi/3
			c.MoveTo(bx, by)
			c.LineTo(bx+math.Cos(ba)*bl, by+math.Sin(ba)*bl)
		}
	}
	c.Stroke()

	// vec renders premultiplied RGBA with red first; the SNI spec wants
	// straight (not premultiplied) ARGB32, bytes ordered A, R, G, B.
	pix := img.Pix
	data := make([]byte, size*size*4)
	for i := 0; i < size*size; i++ {
		sr, sg, sb, sa := pix[i*4], pix[i*4+1], pix[i*4+2], pix[i*4+3]
		if sa != 0 && sa != 255 {
			// Un-premultiply.
			r := uint32(sr) * 255 / uint32(sa)
			g := uint32(sg) * 255 / uint32(sa)
			b := uint32(sb) * 255 / uint32(sa)
			if r > 255 {
				r = 255
			}
			if g > 255 {
				g = 255
			}
			if b > 255 {
				b = 255
			}
			sr, sg, sb = byte(r), byte(g), byte(b)
		}
		data[i*4] = sa
		data[i*4+1] = sr
		data[i*4+2] = sg
		data[i*4+3] = sb
	}
	return Pixmap{Width: int32(size), Height: int32(size), Data: data}
}
