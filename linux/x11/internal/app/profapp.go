package app

// Optional per-phase frame cost accounting, off unless
// SNOWTALE_PHASEPROF=1: the phases of the frame pipeline (simulation
// step, scene repaint inside the damage, framebuffer→window conversion,
// flake compositing) accumulate their wall time and pixel counts, and the
// periodic --verbose statistics line prints the per-frame averages. The
// vec package's SNOWTALE_VECPROF=1 counters (caller-attributed
// rasterization) dump in the same place.

import (
	"log"
	"os"
	"time"

	"github.com/zeyu-snowtale/SnowTale/linux/x11/internal/vec"
)

var phaseProfOn = os.Getenv("SNOWTALE_PHASEPROF") == "1"

type phaseCounters struct {
	stepT, repaintT, convertT, flakesT, frameT time.Duration
	repaintPx, convertPx, flakePx              int64
	repaintRects                               int64
}

var phases phaseCounters

func (p *phaseCounters) reset() { *p = phaseCounters{} }

func profSince(t time.Time) time.Duration { return time.Since(t) }

// profReport logs the phase averages of the period and resets them. The
// per-frame divisor matches the statistics line's frame count.
func profReport(frames int) {
	if !phaseProfOn {
		return
	}
	f := float64(frames)
	if f < 1 {
		f = 1
	}
	ms := func(d time.Duration) float64 { return float64(d.Microseconds()) / 1000 / f }
	log.Printf("阶段：步进 %.2f ms，重绘 %.2f ms（%d 矩形），转换 %.2f ms，雪花 %.2f ms，帧内合计 %.2f ms；重绘像素 %d，转换像素 %d，雪花像素 %d",
		ms(phases.stepT), ms(phases.repaintT), phases.repaintRects/max64(int64(frames), 1),
		ms(phases.convertT), ms(phases.flakesT), ms(phases.frameT),
		phases.repaintPx/max64(int64(frames), 1), phases.convertPx/max64(int64(frames), 1),
		phases.flakePx/max64(int64(frames), 1))
	if lines, ok := vec.ProfSnapshot(); ok {
		for _, l := range lines {
			if l.RastCalls+l.BlitCalls == 0 {
				continue
			}
			log.Printf("光栅 %s：填充 %d 次/%d 超采样格（每帧 %d），位块 %d 次/%d 像素（每帧 %d，拷贝 %d 轴 %d 仿射 %d）",
				l.Chain, l.RastCalls, l.RastCells, l.RastCells/max64(int64(frames), 1),
				l.BlitCalls, l.BlitPx, l.BlitPx/max64(int64(frames), 1),
				l.CopyPx/max64(int64(frames), 1), l.AxisPx/max64(int64(frames), 1), l.AffinePx/max64(int64(frames), 1))
		}
	}
	phases.reset()
}

func max64(a, b int64) int64 {
	if a > b {
		return a
	}
	return b
}
