package vec

import "testing"

func pixAt(im *Image, x, y int) (r, g, b, a int) {
	off := y*im.Stride + x*4
	return int(im.Pix[off]), int(im.Pix[off+1]), int(im.Pix[off+2]), int(im.Pix[off+3])
}

func TestFillRectOpaque(t *testing.T) {
	im := NewImage(20, 20)
	c := NewCtx(im)
	c.SetSourceRGB(1, 0, 0)
	c.Rectangle(2.5, 2, 10, 10)
	c.Fill()
	r, _, _, a := pixAt(im, 7, 7)
	if a != 255 || r != 255 {
		t.Fatalf("centre pixel = %d,%d want opaque red", r, a)
	}
	_, _, _, a = pixAt(im, 0, 0)
	if a != 0 {
		t.Fatalf("corner alpha = %d want 0", a)
	}
	// edge pixel must be partially covered, not zero or full
	_, _, _, a = pixAt(im, 2, 7)
	if a == 0 || a == 255 {
		t.Fatalf("edge alpha = %d, want partial coverage", a)
	}
}

func TestTransform(t *testing.T) {
	im := NewImage(40, 40)
	c := NewCtx(im)
	c.Translate(10, 10)
	c.Scale(2, 2)
	c.SetSourceRGB(0, 1, 0)
	c.Rectangle(2, 2, 4, 4) // device: x 14..22, y 14..22
	c.Fill()
	_, g, _, a := pixAt(im, 18, 18)
	if a != 255 || g != 255 {
		t.Fatalf("transformed fill missing: g=%d a=%d", g, a)
	}
	_, _, _, a = pixAt(im, 12, 18)
	if a != 0 {
		t.Fatalf("pixel outside transform covered")
	}
}

func TestStrokeAndAlpha(t *testing.T) {
	im := NewImage(30, 30)
	c := NewCtx(im)
	c.SetLineWidth(4)
	c.SetSourceRGBA(0, 0, 1, 0.5)
	c.MoveTo(5, 15)
	c.LineTo(25, 15)
	c.Stroke()
	_, _, b, a := pixAt(im, 15, 15)
	if a < 100 || a > 155 {
		t.Fatalf("alpha = %d want ~128", a)
	}
	if b == 0 {
		t.Fatalf("no blue at stroke centre")
	}
}

func TestGroupAndClip(t *testing.T) {
	im := NewImage(20, 20)
	c := NewCtx(im)
	c.PushGroup()
	c.SetSourceRGB(1, 1, 1)
	c.Rectangle(0, 0, 20, 20)
	c.Fill()
	c.PopGroupToSource()
	c.Rectangle(5, 5, 8, 8)
	c.Clip()
	c.PaintWithAlpha(0.5)
	_, _, _, a := pixAt(im, 7, 7)
	if a < 100 || a > 155 {
		t.Fatalf("clipped group alpha = %d want ~128", a)
	}
	_, _, _, a = pixAt(im, 2, 2)
	if a != 0 {
		t.Fatalf("outside clip painted: a=%d", a)
	}
}

func TestAdditive(t *testing.T) {
	im := NewImage(10, 10)
	c := NewCtx(im)
	c.SetSourceRGBA(1, 0, 0, 0.6)
	c.Rectangle(0, 0, 10, 10)
	c.FillPreserve()
	c.SetOperator(Add)
	c.Fill()
	r, _, _, a := pixAt(im, 5, 5)
	if r < 200 {
		t.Fatalf("additive red = %d want near 255", r)
	}
	_ = a
}
