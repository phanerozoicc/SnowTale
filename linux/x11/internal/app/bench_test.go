package app

import (
	"testing"

	"github.com/zeyu-snowtale/SnowTale/linux/x11/internal/scene"
)

func benchScene() (*scene.Scene, *sceneRender) {
	settings := scene.NewSettings(scene.DefaultRawSettings())
	sc := scene.NewScene(0, 1920, 1080, settings, 7)
	sc.SyncFlakes()
	sr := newSceneRender(1920, 1080, PixelLayout{OB: 0, OG: 1, OR: 2, OA: 3}, false)
	return sc, sr
}

// step the scene 20s so buddies/balls/piles exist, then measure frames.
func warmup(sc *scene.Scene, sr *sceneRender) {
	sc.SyncWindows([]scene.WindowInfo{
		{ID: 1, Rect: scene.WinRect{MinX: 300, MinY: 480, MaxX: 950, MaxY: 880}},
		{ID: 2, Rect: scene.WinRect{MinX: 1100, MinY: 330, MaxX: 1580, MaxY: 730}},
	})
	sc.Buddies.SpawnSingleBuddy(0, 0, false)
	sc.Buddies.SpawnSingleBuddy(1, 0, false)
	sc.Buddies.SpawnSingleBuddy(2, 0, false)
	sc.Buddies.SpawnSingleBuddy(3, 0, false)
	sc.Buddies.SpawnSingleBuddy(4, 0, false)
	sc.Buddies.SpawnSingleBuddy(5, 0, false)
	for i := 0; i < 60*20; i++ {
		sc.Step(1.0 / 60)
		sr.frame(sc, 600)
	}
}

func BenchmarkFrame(b *testing.B) {
	sc, sr := benchScene()
	warmup(sc, sr)
	b.ResetTimer()
	for i := 0; i < b.N; i++ {
		sc.Step(1.0 / 60)
		rects := sr.frame(sc, 600)
		for _, rc := range rects {
			sr.drawRect(sc, rc)
		}
	}
}

func BenchmarkSceneStepOnly(b *testing.B) {
	sc, sr := benchScene()
	warmup(sc, sr)
	b.ResetTimer()
	for i := 0; i < b.N; i++ {
		sc.Step(1.0 / 60)
	}
}

func BenchmarkRepaintOnly(b *testing.B) {
	sc, sr := benchScene()
	warmup(sc, sr)
	b.ResetTimer()
	for i := 0; i < b.N; i++ {
		sc.Step(1.0 / 60)
		sr.frame(sc, 600)
	}
}

func BenchmarkSceneDrawFull(b *testing.B) {
	sc, sr := benchScene()
	warmup(sc, sr)
	rc := Rect{X0: 0, Y0: 0, X1: 1920, Y1: 1080}
	b.ResetTimer()
	for i := 0; i < b.N; i++ {
		sr.paintSceneRect(sc, rc)
	}
}

func BenchmarkSceneDrawStrip(b *testing.B) {
	sc, sr := benchScene()
	warmup(sc, sr)
	rc := Rect{X0: 0, Y0: 0, X1: 1920, Y1: 48}
	b.ResetTimer()
	for i := 0; i < b.N; i++ {
		sr.paintSceneRect(sc, rc)
	}
}
