// shot renders the scene framebuffer to a PNG for visual verification.
package main

import (
	"fmt"
	"image"
	"image/png"
	"os"

	"github.com/zeyu-snowtale/SnowTale/linux/x11/internal/scene"
	"github.com/zeyu-snowtale/SnowTale/linux/x11/internal/vec"
)

func main() {
	out := os.Args[1]
	settings := scene.NewSettings(scene.DefaultRawSettings())
	sc := scene.NewScene(0, 1920, 1080, settings, 7)
	sc.SyncFlakes()
	sc.SyncWindows([]scene.WindowInfo{
		{ID: 1, Rect: scene.WinRect{MinX: 300, MinY: 480, MaxX: 950, MaxY: 880}},
		{ID: 2, Rect: scene.WinRect{MinX: 1100, MinY: 330, MaxX: 1580, MaxY: 730}},
	})
	sc.Buddies.SpawnSingleBuddy(0, 0, false)
	sc.Buddies.SpawnSingleBuddy(1, 0, false)
	for i := 0; i < 60*20; i++ {
		sc.Step(1.0 / 60)
	}
	sc.ConsumeDamage()

	fb := vec.NewImage(1920, 1080)
	cr := vec.NewCtx(fb)
	cr.Translate(0, sc.Height)
	cr.Scale(1, -1)
	sc.Draw(cr)

	img := image.NewRGBA(image.Rect(0, 0, 1920, 1080))
	// unpremultiply for viewing: cheap approximation, alpha blend over dark blue-gray
	for y := 0; y < 1080; y++ {
		for x := 0; x < 1920; x++ {
			off := y*fb.Stride + x*4
			a := fb.Pix[off+3]
			doff := img.PixOffset(x, y)
			img.Pix[doff] = fb.Pix[off] + uint8((255-int(a))*30/255)
			img.Pix[doff+1] = fb.Pix[off+1] + uint8((255-int(a))*30/255)
			img.Pix[doff+2] = fb.Pix[off+2] + uint8((255-int(a))*40/255)
			img.Pix[doff+3] = 255
		}
	}
	f, err := os.Create(out)
	if err != nil {
		panic(err)
	}
	defer f.Close()
	png.Encode(f, img)
	fmt.Println("written", out)
}
