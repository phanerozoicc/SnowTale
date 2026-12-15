package app

// 残影回归测试：增量重绘管线（repaintScene 只重画损伤矩形）对圣诞雪橇
// 空投礼物、流星这类高速小精灵必须做到擦除完整。损伤矩形若罩不住实际
// 画出的范围（旋转的礼物、带长尾的流星），合并重绘矩形会把边缘像素
// 画进帧缓冲，而后续帧的 prev∪cur 并集又盖不到那里 —— 像素从此永远
// 留在屏上，就是用户看到的残影。
//
// 判据：同一像素连续 6 帧以上与全量重绘不一致才算残留。花环灯泡、
// 圣诞树是 q=4 交错重绘的（artwork 本身滞后几帧是设计行为），一两帧
// 的瞬时差异不算 bug。

import (
	"testing"

	"github.com/zeyu-snowtale/SnowTale/linux/x11/internal/scene"
	"github.com/zeyu-snowtale/SnowTale/linux/x11/internal/vec"
)

// fullDraw renders the whole scene into fb from scratch.
func fullDraw(fb *vec.Image, s *scene.Scene) {
	fb.Clear()
	cr := vec.NewCtx(fb)
	cr.Translate(0, s.Height)
	cr.Scale(1, -1)
	s.Draw(cr)
}

// TestFlightLeavesNoTrails runs a full santa flight with gift drops plus a
// meteor through the incremental repaint pipeline. A pixel counts as a
// trail when the incremental framebuffer stays brighter than the oracle
// for more than five consecutive frames: art was painted somewhere the
// erase never reaches. The scan stops above the ground snow band: the
// pile bitmap cache re-renders in strip-aligned pieces, so its art is not
// bit-identical between a strip repaint and a full-scene repaint there —
// a separate, pre-existing rasterization artifact, not a trail.
func TestFlightLeavesNoTrails(t *testing.T) {
	w, h := 640, 400
	settings := scene.NewSettings(scene.DefaultRawSettings())
	s := scene.NewScene(0, float64(w), float64(h), settings, 7)
	s.SyncFlakes()

	sr := newSceneRender(w, h, PixelLayout{OB: 2, OG: 1, OR: 0, OA: 3}, false)
	oracle := vec.NewImage(w, h)

	dt := 1.0 / 60
	frames := 60 * 18 // 9 s 的飞行 + 礼物落地弹跳 + 淡出的开头
	flew, meteored := false, false
	// 每个像素的连续残留帧数（行优先，用满幅避免分配）。
	streak := make([]int, w*h)
	worstPixel := 0
	var worstAt [2]int

	for f := 0; f < frames; f++ {
		if !flew && s.T > 1.0 {
			flew = true
			s.Festive.Fly(true, true, true, &scene.Flight{
				LeftToRight: true, WithSanta: true, SantaDropsGifts: true, SantaFlightNumber: 1,
			})
		}
		if !meteored && s.T > 2.0 {
			meteored = true
			s.Festive.LaunchMeteor(true)
		}
		s.Step(dt)
		sr.repaintScene(s)
		fullDraw(oracle, s)
		for y := 0; y < h-70; y++ {
			for x := 0; x < w; x++ {
				o := y*sr.fb.Stride + x*4
				oo := y*oracle.Stride + x*4
				d := int(sr.fb.Pix[o+3]) - int(oracle.Pix[oo+3])
				i := y*w + x
				if d > 12 {
					streak[i]++
					if streak[i] > worstPixel {
						worstPixel = streak[i]
						worstAt = [2]int{x, y}
					}
				} else {
					streak[i] = 0
				}
			}
		}
	}
	if worstPixel > 5 {
		t.Errorf("发现残影：像素 (%d,%d) 连续 %d 帧擦不干净（雪橇+流星全程）", worstAt[0], worstAt[1], worstPixel)
	}
}

// TestRepaintIsIdempotent guards the other half of the trail mechanism:
// repainting one already-painted rectangle must reproduce the same pixels.
// If the repaint composited onto the previous content instead of starting
// from a cleared rectangle, every semi-transparent sprite would double its
// alpha each frame and burn itself permanently into the framebuffer.
func TestRepaintIsIdempotent(t *testing.T) {
	w, h := 320, 240
	settings := scene.NewSettings(scene.DefaultRawSettings())
	s := scene.NewScene(0, float64(w), float64(h), settings, 7)
	s.SyncFlakes()
	sr := newSceneRender(w, h, PixelLayout{OB: 2, OG: 1, OR: 0, OA: 3}, false)

	dt := 1.0 / 60
	for f := 0; f < 90; f++ {
		s.Step(dt)
	}
	s.ConsumeDamage() // 丢掉启动损伤，手动驱动重绘
	rc := Rect{X0: 40, Y0: 40, X1: 200, Y1: 160}
	sr.paintSceneRect(s, rc)
	first := make([]byte, len(sr.fb.Pix))
	copy(first, sr.fb.Pix)
	sr.paintSceneRect(s, rc)
	for i := range first {
		if first[i] != sr.fb.Pix[i] {
			t.Fatalf("同一矩形重绘两次结果不同（字节 %d: %d → %d）—— 擦除没有先清零", i, first[i], sr.fb.Pix[i])
		}
	}
}
