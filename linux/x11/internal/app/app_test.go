package app

import (
	"testing"
	"time"
)

// While the machine is busy the frame rate goes down to minFrameRate; when
// the machine calms down it comes back to the configured rate, with
// statistics periods ending in between. They used to clear the bookkeeping
// of adapt() every five seconds, so the rate never recovered from a busy
// spell.
func TestAdaptRecoversAfterBusySpell(t *testing.T) {
	const fps = 60
	base := time.Second / fps
	interval := base
	st := newStats(time.Unix(0, 0))
	busy := 3 * fps / 3    // frames that end late while the machine is busy
	uneasy := 3 * fps / 8  // an eighth late: neither busy nor quiet
	hiccup := 3 * fps / 20 // five percent late: a desktop as usual
	// window is one adapt window with the given number of late frames; a
	// statistics period ends after it, as it does every few seconds.
	window := func(late int) {
		st.window = 3 * fps
		st.late = late
		adapt(&interval, base, st.adaptAt, st)
		st.startPeriod(time.Unix(0, 0), 0)
	}

	for i := 0; i < 20; i++ {
		window(busy)
	}
	limit := time.Second / time.Duration(minFrameRate)
	if interval != limit {
		t.Fatalf("busy machine: frame interval %v, want %v", interval, limit)
	}

	// A few late frames do not keep the rate down.
	for i := 0; i < recoverWindows; i++ {
		window(hiccup)
	}
	if want := limit - limit/4; interval != want {
		t.Fatalf("machine with hiccups: frame interval %v after %d windows, want %v",
			interval, recoverWindows, want)
	}

	// A window with more than hiccups starts the quiet spell over.
	window(uneasy)
	for i := 0; i < recoverWindows-1; i++ {
		window(0)
	}
	if want := limit - limit/4; interval != want {
		t.Fatalf("one busy window did not reset the quiet spell: interval %v, want %v",
			interval, want)
	}

	for i := 0; i < 100 && interval > base; i++ {
		window(0)
	}
	if interval != base {
		t.Fatalf("idle machine: frame interval is %v after 100 windows, want %v",
			interval, base)
	}
}
