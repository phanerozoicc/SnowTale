package scene

import "testing"

// 串门爆发回归测试：两台并排显示器之间，穿过屏幕边缘的小伙伴应该悄悄
// 从对侧走进来（macOS 原版的语义），而不是跳伞降落还炸开花。曾经的
// 实现让每次日常越界都在同一个角落炸一次 burst，小伙伴在边缘区反复
// 往返，屏幕上就是连绵不断的爆炸。五分钟模拟里同一位置的爆发次数
// 必须保持在个位数（定时访问本身就会跳伞+爆发，那不是 bug）。
func TestWalkAcrossDoesNotBurstLoop(t *testing.T) {
	settings := NewSettings(DefaultRawSettings())
	settings.BuddyCounts = NormalizeBuddyCounts([]int{2, 2, 2, 2, 2, 2})
	settings.BuddyVisitingEnabled = true
	settings.BuddyVisitFrequency = 2

	mk := func(idx int) *Scene {
		s := NewScene(idx, 1920, 1080, settings, uint32(7+idx))
		s.SyncFlakes()
		return s
	}
	sa, sb := mk(0), mk(1)
	sa.Frame = &FrameRect{X: 0, Y: 0, W: 1920, H: 1080}
	sb.Frame = &FrameRect{X: 1920, Y: 0, W: 1920, H: 1080}
	cd := NewCoordinator(func() *Settings { return settings }, 3)
	cd.Scenes = []*Scene{sa, sb}
	cd.SettleCrew()

	dt := 1.0 / 60
	// 开局 settle 的入场 pop 是设计行为，先热身 10 秒再统计。
	for f := 0; f < 600; f++ {
		cd.Tick(dt)
		sa.Step(dt)
		sb.Step(dt)
	}
	type key struct{ x, y int }
	spots := map[key]int{}
	seen := make(map[*Burst]bool)
	for f := 0; f < 60*300; f++ {
		cd.Tick(dt)
		sa.Step(dt)
		sb.Step(dt)
		for _, sc := range []*Scene{sa, sb} {
			fresh := 0
			var bx, by float64
			for i := range sc.Particles.Bursts {
				b := &sc.Particles.Bursts[i]
				if seen[b] {
					continue
				}
				seen[b] = true
				fresh++
				bx, by = b.X0, b.Y0
			}
			if fresh > 0 {
				spots[key{int(bx / 60), int(by / 60)}]++
			}
		}
	}
	worst := 0
	for k, n := range spots {
		if n > worst {
			worst = n
			_ = k
		}
	}
	// 修复前同一角落 5 分钟爆发 60+ 次；修后定时访问偶发的跳伞爆发
	// 散布在随机落点，最密集点只有 2 次。阈值取 10 留足余量。
	if worst > 10 {
		t.Errorf("越界串门仍在连环爆发：同一位置 5 分钟 %d 次（修复前 112 次/10 分钟）", worst)
	}
}
