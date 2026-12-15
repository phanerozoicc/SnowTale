package app

import (
	"testing"

	"github.com/zeyu-snowtale/SnowTale/linux/x11/internal/vec"
)

func benchConvert(b *testing.B, conv func(dst, src []byte, stride, x0, y0, w, h int, lay *PixelLayout), lay PixelLayout) {
	w, h := 240, 90
	src := vec.NewImage(1920, 1080)
	for i := range src.Pix {
		src.Pix[i] = byte(i * 7)
	}
	dst := make([]byte, w*h*4)
	b.SetBytes(int64(w * h * 4))
	b.ResetTimer()
	for i := 0; i < b.N; i++ {
		conv(dst, src.Pix, src.Stride, 500, 200, w, h, &lay)
	}
}

func bgraWord(dst, src []byte, stride, x0, y0, w, h int, lay *PixelLayout) {
	r := &sceneRender{lay: *lay, fb: &vec.Image{Pix: src, Stride: stride, W: 1920, H: 1080}}
	r.copyConvert(dst, Rect{X0: x0, Y0: y0, X1: x0 + w, Y1: y0 + h})
}

func bgraByte(dst, src []byte, stride, x0, y0, w, h int, lay *PixelLayout) {
	row := w * 4
	for y := 0; y < h; y++ {
		srcOff := (y0+y)*stride + x0*4
		s := src[srcOff : srcOff+row]
		d := dst[y*row : y*row+row]
		for x := 0; x < row; x += 4 {
			d[x] = s[x+2]
			d[x+1] = s[x+1]
			d[x+2] = s[x]
			d[x+3] = s[x+3]
		}
	}
}

func BenchmarkConvertBGRAword(b *testing.B) {
	benchConvert(b, bgraWord, PixelLayout{OB: 0, OG: 1, OR: 2, OA: 3})
}
func BenchmarkConvertBGRAbyte(b *testing.B) {
	benchConvert(b, bgraByte, PixelLayout{OB: 0, OG: 1, OR: 2, OA: 3})
}

// correctness: word path must match the byte reference exactly
func TestConvertBGRAequal(t *testing.T) {
	w, h := 37, 23 // odd width exercises the u32 tail
	src := vec.NewImage(1920, 1080)
	for i := range src.Pix {
		src.Pix[i] = byte(i*7 + 3)
	}
	a := make([]byte, w*h*4)
	c := make([]byte, w*h*4)
	lay := PixelLayout{OB: 0, OG: 1, OR: 2, OA: 3}
	bgraWord(a, src.Pix, src.Stride, 501, 203, w, h, &lay)
	bgraByte(c, src.Pix, src.Stride, 501, 203, w, h, &lay)
	for i := range a {
		if a[i] != c[i] {
			t.Fatalf("byte %d: word %d != ref %d", i, a[i], c[i])
		}
	}
}
