package audio

import (
	"time"

	"github.com/zeyu-snowtale/SnowTale/linux/x11/internal/scene"
)

// Watcher turns scene state into sound events. The scene itself only
// knows the two macOS sounds ('santa' and 'bells' through its OnSound
// hook, plus the snowball 'thud'); everything else is observed here by
// diffing the scene's exported state once per frame, so the festive
// system needs no further hooks:
//
//   - sleigh flight: while any scene carries a reindeer the bells loop
//     (retriggered when the previous instance went quiet)
//   - snowman completed: the Stats.SnowmenBuilt counter grows
//   - gift landed: a gift enters the resting state (diffed per gift
//     pointer — a restack after a plow hit never chimes twice)
type Watcher struct {
	sys *System

	snowmen  int // snowmen already accounted for (negative = not yet seeded)
	bellsAt  time.Time
	bellsAir bool // the bells loop is airborne
	giftSeen map[*scene.Gift]bool
	frames   int
}

// bellsLen matches the synthesized bells (2.1 s): the retrigger fires as
// the previous instance goes quiet, and while it is still sounding the
// overlap guard drops the retry — the loop simply tries again next frame.
const bellsLen = 2100 * time.Millisecond

// NewWatcher creates a watcher feeding sys.
func NewWatcher(sys *System) *Watcher {
	return &Watcher{sys: sys, snowmen: -1, giftSeen: map[*scene.Gift]bool{}}
}

// Observe diffs the scenes of one frame. Order matters: the one-shot
// events (snowman, gifts) are rarer than the bells loop and win the
// shared debounce when both fall into the same frame.
func (w *Watcher) Observe(scenes []*scene.Scene) {
	if len(scenes) == 0 {
		return
	}
	w.frames++

	men := 0
	flying := false
	resting := map[*scene.Gift]bool{}
	for _, sc := range scenes {
		if sc == nil {
			continue
		}
		men += sc.Stats.SnowmenBuilt
		if sc.Festive != nil && sc.Festive.Reindeer != nil {
			flying = true
		}
		if sc.Festive != nil {
			for _, g := range sc.Festive.Gifts {
				if g.State == "rest" {
					resting[g] = true
					if !w.giftSeen[g] {
						w.sys.effect("gift")
					}
				}
			}
		}
	}

	if w.snowmen < 0 {
		// First frame: adopt the counter as the baseline so the snowmen
		// built before the audio system came up stay silent.
		w.snowmen = men
	} else if men > w.snowmen {
		w.sys.effect("snowman")
		w.snowmen = men
	} else if men < w.snowmen {
		w.snowmen = men // stats reset (never happens today, but cheap)
	}

	// The gift bookkeeping follows the live set; gifts that were carried
	// off, unwrapped or dumped leave the map, and nothing ever re-chimes:
	// the pointer is only reused after the object is garbage, never for a
	// different live gift.
	if w.frames%60 == 0 || len(w.giftSeen) > len(resting)+64 {
		for g := range w.giftSeen {
			if !resting[g] {
				delete(w.giftSeen, g)
			}
		}
	}
	for g := range resting {
		w.giftSeen[g] = true
	}

	// The bells loop: restart once the previous instance has ended. The
	// loop is itself an effect, so bursts of thuds and the arrival chime
	// do not block it (the debounce is per effect).
	if flying {
		now := w.sys.now()
		if !w.bellsAir || now.Sub(w.bellsAt) >= bellsLen {
			if w.sys.effect("bells") {
				w.bellsAt = now
			}
		}
		w.bellsAir = true
	} else {
		w.bellsAir = false
	}
}
