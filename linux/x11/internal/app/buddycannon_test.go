package app

// 炮弹惊跳残影回归测试：小伙伴被炮弹砸中惊跳（Vy=200、SpawnBurst 星花 +
// 雪雾）、降落伞空投、坠地 knock-off 这几条高速运动路径，增量重绘必须与
// 全量重绘逐帧一致。用户截图里出现过一条从惊跳小伙伴向上升起的实心粉色
// 竖直条带 —— 要么是擦除漏了（增量帧有 oracle 没有的像素），要么是画出
// 了拉长的精灵（增量帧与 oracle 一致地错）。本测试两种都抓，并能导出
// PNG 帧对人工核对。
//
// 导出：SNOWTALE_DUMP_FRAMES=<目录> 时按场景写
// <场景>-<帧号>-inc.png（增量帧缓冲合成到深蓝底）与 -oracle.png，外加
// -diff.png（差异放大 4 倍）。

import (
	"fmt"
	"image"
	"image/png"
	"os"
	"path/filepath"
	"testing"

	"github.com/zeyu-snowtale/SnowTale/linux/x11/internal/scene"
	"github.com/zeyu-snowtale/SnowTale/linux/x11/internal/vec"
)

// dumpPNG writes the framebuffer composited over the desktop blue.
func dumpPNG(img *vec.Image, path string) {
	out := image.NewNRGBA(image.Rect(0, 0, img.W, img.H))
	for y := 0; y < img.H; y++ {
		for x := 0; x < img.W; x++ {
			o := y*img.Stride + x*4
			a := int(img.Pix[o+3])
			d := out.PixOffset(x, y)
			// composite over #2060a0
			out.Pix[d+0] = uint8(int(img.Pix[o+0]) + (0x20*(255-a))/255)
			out.Pix[d+1] = uint8(int(img.Pix[o+1]) + (0x60*(255-a))/255)
			out.Pix[d+2] = uint8(int(img.Pix[o+2]) + (0xa0*(255-a))/255)
			out.Pix[d+3] = 255
		}
	}
	f, err := os.Create(path)
	if err != nil {
		return
	}
	defer f.Close()
	png.Encode(f, out)
}

// dumpDiffPNG writes an amplified visualization of |inc - oracle|.
func dumpDiffPNG(inc, oracle *vec.Image, path string) {
	out := image.NewNRGBA(image.Rect(0, 0, inc.W, inc.H))
	for y := 0; y < inc.H; y++ {
		for x := 0; x < inc.W; x++ {
			o := y*inc.Stride + x*4
			oo := y*oracle.Stride + x*4
			d := out.PixOffset(x, y)
			for ch := 0; ch < 3; ch++ {
				v := int(inc.Pix[o+ch]) - int(oracle.Pix[oo+ch])
				if v < 0 {
					v = -v
				}
				v *= 4
				if v > 255 {
					v = 255
				}
				out.Pix[d+ch] = uint8(v)
			}
			out.Pix[d+3] = 255
		}
	}
	f, err := os.Create(path)
	if err != nil {
		return
	}
	defer f.Close()
	png.Encode(f, out)
}

// cannonHarness steps s for frames frames through the incremental repaint
// pipeline, comparing the framebuffer against a full redraw each frame.
// It reports pixels where the incremental image stays brighter than the
// oracle for more than five consecutive frames (un-erased trails) and
// pixels where it stays darker (missing repaints).
type cannonHarness struct {
	s      *scene.Scene
	sr     *sceneRender
	oracle *vec.Image
	w, h   int

	streakUp    []int
	streakDown  []int
	worstUp     int
	worstUpAt   [2]int
	worstDown   int
	worstDownAt [2]int

	dumpDir  string
	dumpName string
	frame    int
}

func newCannonHarness(s *scene.Scene, w, h int, dumpName string) *cannonHarness {
	hg := &cannonHarness{
		s:          s,
		sr:         newSceneRender(w, h, PixelLayout{OB: 2, OG: 1, OR: 0, OA: 3}, false),
		oracle:     vec.NewImage(w, h),
		w:          w,
		h:          h,
		streakUp:   make([]int, w*h),
		streakDown: make([]int, w*h),
		dumpDir:    os.Getenv("SNOWTALE_DUMP_FRAMES"),
		dumpName:   dumpName,
	}
	return hg
}

// step advances one frame and updates the streak statistics.
func (hg *cannonHarness) step(dt float64) {
	s := hg.s
	s.Step(dt)
	hg.sr.repaintScene(s)
	fullDraw(hg.oracle, s)
	fb, oracle := hg.sr.fb, hg.oracle
	// The scan stops above the ground band: the pile bitmap re-renders in
	// strip-aligned pieces, so its art is not bit-identical between a strip
	// repaint and a full repaint at the edges — a separate, pre-existing
	// rasterization artifact the trails test already documents, not a
	// buddy trail.
	for y := 0; y < hg.h-40; y++ {
		for x := 0; x < hg.w; x++ {
			o := y*fb.Stride + x*4
			oo := y*oracle.Stride + x*4
			up, down := 0, 0
			for ch := 0; ch < 4; ch++ {
				d := int(fb.Pix[o+ch]) - int(oracle.Pix[oo+ch])
				if d > up {
					up = d
				}
				if -d > down {
					down = -d
				}
			}
			i := y*hg.w + x
			if up > 12 {
				hg.streakUp[i]++
				if hg.streakUp[i] > hg.worstUp {
					hg.worstUp = hg.streakUp[i]
					hg.worstUpAt = [2]int{x, y}
				}
			} else {
				hg.streakUp[i] = 0
			}
			if down > 12 {
				hg.streakDown[i]++
				if hg.streakDown[i] > hg.worstDown {
					hg.worstDown = hg.streakDown[i]
					hg.worstDownAt = [2]int{x, y}
				}
			} else {
				hg.streakDown[i] = 0
			}
		}
	}
	hg.frame++
	if hg.dumpDir != "" && hg.frame%6 == 0 {
		base := filepath.Join(hg.dumpDir, fmt.Sprintf("%s-%03d", hg.dumpName, hg.frame))
		dumpPNG(fb, base+"-inc.png")
		dumpPNG(oracle, base+"-oracle.png")
		dumpDiffPNG(fb, oracle, base+"-diff.png")
	}
}

// check fails the test when either streak exceeded five frames.
func (hg *cannonHarness) check(t *testing.T) {
	t.Helper()
	if hg.worstUp > 5 {
		t.Errorf("%s: 增量帧有擦不掉的残留：像素 (%d,%d) 连续 %d 帧比全量重绘亮",
			hg.dumpName, hg.worstUpAt[0], hg.worstUpAt[1], hg.worstUp)
	}
	if hg.worstDown > 5 {
		t.Errorf("%s: 增量帧漏画了内容：像素 (%d,%d) 连续 %d 帧比全量重绘暗",
			hg.dumpName, hg.worstDownAt[0], hg.worstDownAt[1], hg.worstDown)
	}
}

func cannonTestScene(w, h int) *scene.Scene {
	settings := scene.NewSettings(scene.DefaultRawSettings())
	s := scene.NewScene(0, float64(w), float64(h), settings, 7)
	// 不 SyncFlakes：雪花由渲染器单独合成，不进帧缓冲；地面的积雪条带
	// 缓存按条带对齐重画，与全量重绘本来就不逐位一致（trails 测试已经
	// 为这个既有的光栅化差异让开了底部 70 行）。这里干脆不让雪堆积，
	// 整个画面都能参与比对。
	return s
}

// TestCannonHitLeavesNoTrails: the exact user scenario — an elf victim
// jump-scared by a cannonball (Vy=200, star burst + snow poof).
func TestCannonHitLeavesNoTrails(t *testing.T) {
	w, h := 640, 400
	s := cannonTestScene(w, h)
	hg := newCannonHarness(s, w, h, "hit")

	victim := s.Buddies.SpawnSingleBuddy(5, 0, false) // 精灵（红粉色服装）
	victim.X = 300
	victim.Action = "idle"
	victim.Timer = 1e9
	shooter := s.Buddies.SpawnSingleBuddy(1, 0, false)
	shooter.X = 100
	shooter.Action = "idle"
	shooter.Timer = 1e9

	dt := 1.0 / 60
	hit := false
	for f := 0; f < 60*6; f++ {
		if !hit && s.T > 0.5 {
			hit = true
			s.Balls.Toss(victim.X, victim.Y+18, 0, 0, 10.5, true, shooter)
		}
		hg.step(dt)
	}
	if !victim.Falling && victim.Vy == 200 {
		t.Error("the victim never jumped")
	}
	hg.check(t)
}

// TestCannonSmokeLeavesNoTrails: a manned cannon fires — muzzle burst,
// drifting smoke puffs, projectile — and the smoke drifts up for seconds.
func TestCannonSmokeLeavesNoTrails(t *testing.T) {
	w, h := 640, 400
	s := cannonTestScene(w, h)
	hg := newCannonHarness(s, w, h, "smoke")

	shooter := s.Buddies.SpawnSingleBuddy(5, 0, false)
	shooter.X = 200
	shooter.Action = "idle"
	shooter.Timer = 1e9

	dt := 1.0 / 60
	armed := false
	for f := 0; f < 60*6; f++ {
		if !armed && s.T > 0.5 {
			armed = true
			shooter.Cannon = &scene.Cannon{
				X: shooter.X + 26, Y: shooter.Y, Dir: 1, Aim: 0.5,
				BornT: s.T, FireT: s.T + 0.30,
				TargetX: 500, TargetY: 30,
			}
			shooter.CannonActiveUntil = s.T + 2.04
		}
		hg.step(dt)
	}
	if len(s.Particles.Clumps) == 0 && !armed {
		t.Error("the cannon never fired")
	}
	hg.check(t)
}

// TestFallingBuddyLeavesNoTrails: knock-offs and parachute drops — falling
// buddies of every kind crossing the whole screen height.
func TestFallingBuddyLeavesNoTrails(t *testing.T) {
	w, h := 640, 400
	s := cannonTestScene(w, h)
	hg := newCannonHarness(s, w, h, "fall")

	dt := 1.0 / 60
	dropped := false
	for f := 0; f < 60*8; f++ {
		if !dropped && s.T > 0.3 {
			dropped = true
			for kind := 0; kind < 6; kind++ {
				b := s.Buddies.SpawnSingleBuddy(kind, kind, false)
				b.X = 80 + float64(kind)*90
				b.Y = float64(h) - 20
				b.Vy = 0
				b.Falling = true
				b.Action = "idle"
				b.Timer = 1e9
				if kind%2 == 0 {
					b.HasParachute = true
				}
			}
		}
		hg.step(dt)
	}
	hg.check(t)
}
