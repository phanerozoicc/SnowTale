package panel

import (
	"image"
	"image/color"
	"math"

	"golang.org/x/image/font"
	"golang.org/x/image/math/fixed"

	"github.com/zeyu-snowtale/SnowTale/linux/x11/internal/tray"
)

// canvas is the pixel buffer one frame is drawn into. Text rendering goes
// through font.Drawer with a color.Uniform source per colour; the glyphs
// are drawn once per redraw, which is rare (a click or a state change).
type canvas struct {
	img  *image.RGBA
	st   tray.State
	hits []hit
	geo  layoutGeo
	mons []tray.Monitor
	// During a slider drag the thumb and the value text follow the pointer
	// before the change is applied; dragging is false otherwise.
	dragging bool
	dragIdx  int
	dragVal  float64
}

func toColor(c [4]uint8) color.RGBA { return color.RGBA{R: c[0], G: c[1], B: c[2], A: c[3]} }

func fillRect(img *image.RGBA, r image.Rectangle, c [4]uint8) {
	r = r.Intersect(img.Bounds())
	col := toColor(c)
	for y := r.Min.Y; y < r.Max.Y; y++ {
		off := img.PixOffset(r.Min.X, y)
		for x := r.Min.X; x < r.Max.X; x++ {
			img.Pix[off+0] = col.R
			img.Pix[off+1] = col.G
			img.Pix[off+2] = col.B
			img.Pix[off+3] = 255
			off += 4
		}
	}
}

// fillRoundRect fills a rounded rectangle scanline by scanline: rows inside
// the caps are inset by the corner circle, everything between them spans
// the full width. radius is small (4-13 px), so this costs nothing.
func fillRoundRect(img *image.RGBA, r image.Rectangle, radius int, c [4]uint8) {
	if radius <= 0 {
		fillRect(img, r, c)
		return
	}
	if radius*2 > r.Dy() {
		radius = r.Dy() / 2
	}
	if radius*2 > r.Dx() {
		radius = r.Dx() / 2
	}
	fr := float64(radius)
	for y := r.Min.Y; y < r.Max.Y; y++ {
		// Vertical distance of the scanline centre from the nearer corner
		// circle's midline; the circles sit at (radius, radius) from each
		// corner. Rows beyond the caps have dy ≥ radius and no inset.
		cy := float64(r.Min.Y + radius)
		if y >= r.Max.Y-radius {
			cy = float64(r.Max.Y - radius)
		}
		dy := math.Abs(float64(y) + 0.5 - cy)
		inset := 0
		if dy < fr {
			half := math.Sqrt(fr*fr - dy*dy)
			inset = radius - int(math.Ceil(half))
			if inset < 0 {
				inset = 0
			}
		} else if y < r.Min.Y+radius || y >= r.Max.Y-radius {
			inset = radius
		}
		fillRect(img, image.Rect(r.Min.X+inset, y, r.Max.X-inset, y+1), c)
	}
}

func drawText(img *image.RGBA, face font.Face, x, y int, c [4]uint8, s string) {
	d := &font.Drawer{
		Dst:  img,
		Src:  image.NewUniform(toColor(c)),
		Face: face,
		Dot:  fixed.Point26_6{X: fixed.I(x), Y: fixed.I(y)},
	}
	d.DrawString(s)
}

func textWidth(face font.Face, s string) int {
	d := &font.Drawer{Face: face}
	return d.MeasureString(s).Ceil()
}

// render draws the whole window contents into the canvas.
func render(cv *canvas) {
	img := cv.img
	fillRect(img, img.Bounds(), colBG)
	t := faces.text
	small := faces.small

	// --- sliders ---
	for i := range sliderDefs {
		sd := &sliderDefs[i]
		y := cv.geo.sliderY[i]
		val := sd.get(cv.st)
		if cv.dragging && cv.dragIdx == i {
			val = cv.dragVal
		}
		drawText(img, t, margin, y+16, colText, sd.label)
		vt := sd.sliderText(val)
		vw := textWidth(t, vt)
		drawText(img, t, WinW-margin-vw, y+16, colAccent, vt)

		var tr image.Rectangle
		for _, h := range cv.hits {
			if h.kind == hitSlider && h.slider == i {
				tr = h.track
			}
		}
		// Track: a thin rounded bar, filled part in the accent colour.
		fillRoundRect(img, tr, 2, colTrack)
		f := sd.sliderFrac(val)
		fw := int(f * float64(tr.Dx()))
		if fw > 0 {
			fillRoundRect(img, image.Rect(tr.Min.X, tr.Min.Y, tr.Min.X+fw, tr.Max.Y), 2, colAccent)
		}
		if sd.center {
			cx := tr.Min.X + tr.Dx()/2
			fillRect(img, image.Rect(cx, tr.Min.Y-3, cx+1, tr.Max.Y+3), colDim)
		}
		// Thumb.
		tx := tr.Min.X + fw
		fillRoundRect(img, image.Rect(tx-7, tr.Min.Y-7, tx+7, tr.Max.Y+7), 7, colThumb)
		if sd.center {
			cx := tr.Min.X + tr.Dx()/2
			drawText(img, small, cx-textWidth(small, sd.centerLabel)/2, tr.Max.Y+13, colDim, sd.centerLabel)
		}
	}

	// --- separators ---
	fillRect(img, image.Rect(margin, cv.geo.sep1Y, WinW-margin, cv.geo.sep1Y+1), colSep)
	fillRect(img, image.Rect(margin, cv.geo.sep2Y, WinW-margin, cv.geo.sep2Y+1), colSep)

	// --- toggles and display chips: the same switch, two sections ---
	for _, h := range cv.hits {
		if h.kind != hitToggle && h.kind != hitDisplay {
			continue
		}
		on := false
		label := ""
		if h.kind == hitToggle {
			td := &toggleRows[h.toggle]
			if td.live != nil {
				on = td.live()
			} else if td.get != nil {
				on = td.get(cv.st)
			}
			label = td.label
		} else {
			if h.display >= len(cv.mons) {
				continue
			}
			m := cv.mons[h.display]
			on = m.Selected
			label = monitorLabel(m)
		}
		// Switch: a pill with the knob on the on side.
		pill := image.Rect(h.r.Min.X, h.r.Min.Y+4, h.r.Min.X+34, h.r.Min.Y+4+18)
		pc := colOff
		if on {
			pc = colOn
		}
		fillRoundRect(img, pill, 9, pc)
		knobX := pill.Min.X + 3
		if on {
			knobX = pill.Max.X - 15
		}
		fillRoundRect(img, image.Rect(knobX, pill.Min.Y+3, knobX+12, pill.Min.Y+15), 6, colThumb)
		drawText(img, t, pill.Max.X+10, h.r.Min.Y+19, colText, label)
	}
	if cv.geo.dispRows > 0 {
		fillRect(img, image.Rect(margin, cv.geo.sep3Y, WinW-margin, cv.geo.sep3Y+1), colSep)
	}

	// --- radios ---
	for ri := range radioDefs {
		rd := &radioDefs[ri]
		y := cv.geo.radioY[ri]
		drawText(img, t, margin, y+20, colText, rd.label)
		cur := rd.cur(cv.st)
		for _, h := range cv.hits {
			if h.kind != hitRadio || h.radio != ri {
				continue
			}
			on := h.opt == cur
			bg := colPanel
			fg := colDim
			if on {
				bg = colAccent
				fg = rgba(16, 22, 30)
			}
			fillRoundRect(img, h.r, 13, bg)
			label := rd.opts[h.opt]
			w := textWidth(small, label)
			drawText(img, small, h.r.Min.X+(h.r.Dx()-w)/2, h.r.Min.Y+18, fg, label)
		}
	}

	// --- buttons ---
	for _, h := range cv.hits {
		if h.kind != hitButton {
			continue
		}
		fillRoundRect(img, h.r, 8, colPanel)
		label := buttonDefs[h.button].label
		w := textWidth(t, label)
		drawText(img, t, h.r.Min.X+(h.r.Dx()-w)/2, h.r.Min.Y+22, colBtnText, label)
	}

	// --- stats ---
	line := statsLine(cv.st)
	w := textWidth(small, line)
	drawText(img, small, (WinW-w)/2, cv.geo.statsY+12, colDim, line)
}
