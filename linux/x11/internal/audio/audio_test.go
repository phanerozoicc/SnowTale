package audio

import (
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/zeyu-snowtale/SnowTale/linux/x11/internal/scene"
)

// fakeRunner records every player invocation. Handles stay "playing"
// until finish is called or Kill happens, like a real sound process.
type fakeRunner struct {
	mu    sync.Mutex
	calls []*fakeCall
}

type fakeCall struct {
	name string
	args []string
	done chan struct{}
	once sync.Once
}

type fakeHandle struct{ c *fakeCall }

func (h *fakeHandle) Wait() error {
	<-h.c.done
	return nil
}

func (h *fakeHandle) Kill() { h.c.finish() }

func (c *fakeCall) finish() {
	c.once.Do(func() { close(c.done) })
}

func (f *fakeRunner) start(name string, args ...string) (handle, error) {
	c := &fakeCall{name: name, args: append([]string{}, args...), done: make(chan struct{})}
	f.mu.Lock()
	f.calls = append(f.calls, c)
	f.mu.Unlock()
	return &fakeHandle{c}, nil
}

func (f *fakeRunner) count() int {
	f.mu.Lock()
	defer f.mu.Unlock()
	return len(f.calls)
}

func (f *fakeRunner) last() *fakeCall {
	f.mu.Lock()
	defer f.mu.Unlock()
	return f.calls[len(f.calls)-1]
}

// finishAll ends every running fake process.
func (f *fakeRunner) finishAll() {
	f.mu.Lock()
	defer f.mu.Unlock()
	for _, c := range f.calls {
		c.finish()
	}
}

// fileArgs returns the trailing file argument of each call.
func (f *fakeRunner) files() []string {
	f.mu.Lock()
	defer f.mu.Unlock()
	out := []string{}
	for _, c := range f.calls {
		out = append(out, c.args[len(c.args)-1])
	}
	return out
}

type fakeClock struct {
	mu  sync.Mutex
	now time.Time
}

func (c *fakeClock) time() time.Time {
	c.mu.Lock()
	defer c.mu.Unlock()
	return c.now
}

func (c *fakeClock) advance(d time.Duration) {
	c.mu.Lock()
	c.now = c.now.Add(d)
	c.mu.Unlock()
}

func newTestSystem(t *testing.T, player string) (*System, *fakeRunner, *fakeClock) {
	t.Helper()
	fr := &fakeRunner{}
	clock := &fakeClock{now: time.Now()}
	look := func(name string) (string, error) {
		if name == player {
			return "/usr/bin/" + name, nil
		}
		return "", fmt.Errorf("not found: %s", name)
	}
	sys := New(Options{
		Runner:   fr,
		LookPath: look,
		Now:      clock.time,
		CacheDir: t.TempDir(),
		MusicDir: t.TempDir(), // empty: no music unless a test copies tracks in
		Logf:     func(string, ...interface{}) {},
	})
	return sys, fr, clock
}

func TestPlayerSelectionOrder(t *testing.T) {
	// With every player present pw-play wins; without it paplay; aplay last.
	present := map[string]bool{"pw-play": true, "paplay": true, "aplay": true}
	look := func(name string) (string, error) {
		if present[name] {
			return "/usr/bin/" + name, nil
		}
		return "", fmt.Errorf("missing")
	}
	clock := &fakeClock{now: time.Now()}
	sys := New(Options{
		Runner: &fakeRunner{}, LookPath: look, Now: clock.time,
		CacheDir: t.TempDir(), MusicDir: t.TempDir(),
		Logf: func(string, ...interface{}) {},
	})
	if got := sys.player(); got != playerPwPlay {
		t.Fatalf("all present: got %v, want pw-play", got)
	}
	delete(present, "pw-play")
	sys.kind = playerNone
	if got := sys.player(); got != playerPaPlay {
		t.Fatalf("no pw-play: got %v, want paplay", got)
	}
	delete(present, "paplay")
	sys.kind = playerNone
	if got := sys.player(); got != playerAplay {
		t.Fatalf("only aplay: got %v, want aplay", got)
	}
	delete(present, "aplay")
	sys.kind = playerNone
	if got := sys.player(); got != playerNone {
		t.Fatalf("nothing left: got %v, want none", got)
	}
}

func TestEffectPlaysWavWithVolumeArg(t *testing.T) {
	sys, fr, clock := newTestSystem(t, "pw-play")
	sys.Update(40, false)
	if !sys.effect("thud") {
		t.Fatal("thud should play")
	}
	call := fr.last()
	if call.name != "pw-play" {
		t.Fatalf("player = %q, want pw-play", call.name)
	}
	if !strings.Contains(strings.Join(call.args, " "), "--volume=0.40") {
		t.Fatalf("volume arg missing: %v", call.args)
	}
	file := call.args[len(call.args)-1]
	if !strings.HasSuffix(file, "thud-40.wav") {
		t.Fatalf("file = %q, want thud-40.wav", file)
	}
	data, err := os.ReadFile(file)
	if err != nil {
		t.Fatalf("wav unreadable: %v", err)
	}
	if string(data[:4]) != "RIFF" || string(data[8:12]) != "WAVE" {
		t.Fatalf("not a WAV file: %x", data[:12])
	}
	clock.advance(time.Second)
}

func TestDebounceAndOverlap(t *testing.T) {
	sys, fr, clock := newTestSystem(t, "paplay")
	sys.Update(40, false)

	if !sys.effect("thud") {
		t.Fatal("first thud should play")
	}
	// The debounce is per effect: a different effect inside the window
	// still plays — Santa's chime must survive a burst of thuds.
	clock.advance(100 * time.Millisecond)
	if !sys.effect("gift") {
		t.Fatal("a different effect inside the window should still play")
	}
	// The same effect within 300 ms is dropped even if it already ended.
	clock.advance(100 * time.Millisecond)
	if sys.effect("gift") {
		t.Fatal("same effect inside the 300 ms window should be debounced")
	}
	// …and overlapping itself is dropped even after the window.
	clock.advance(250 * time.Millisecond)
	if sys.effect("thud") {
		t.Fatal("thud while the first still plays should be dropped")
	}
	if n := fr.count(); n != 2 {
		t.Fatalf("calls = %d, want 2", n)
	}
	// Once the process exits the effect may fire again — the debounce
	// window counts from the start, which is long past.
	fr.finishAll()
	deadline := time.Now().Add(time.Second)
	for sys.fxBusy["thud"] && time.Now().Before(deadline) {
		time.Sleep(5 * time.Millisecond)
	}
	clock.advance(100 * time.Millisecond)
	if !sys.effect("thud") {
		t.Fatal("thud after the first finished should play again")
	}
	if n := fr.count(); n != 3 {
		t.Fatalf("calls = %d, want 3", n)
	}
}

func TestVolumeBakedIntoSamples(t *testing.T) {
	dir := t.TempDir()
	quiet := writeWAVTo(t, dir, "q.wav", 20)
	loud := writeWAVTo(t, dir, "l.wav", 80)
	if loud == quiet {
		t.Fatal("different volumes must render different samples")
	}
	// 20 % must be quieter than 80 %: compare peak amplitude of the first
	// bell strike.
	if peakAmp(quiet) >= peakAmp(loud) {
		t.Fatalf("quiet peak %d should be below loud peak %d", peakAmp(quiet), peakAmp(loud))
	}
}

func writeWAVTo(t *testing.T, dir, name string, volume int) string {
	t.Helper()
	path := filepath.Join(dir, name)
	if err := writeWAV(path, synthBells(float64(volume)/100)); err != nil {
		t.Fatal(err)
	}
	data, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	return string(data)
}

func peakAmp(wav string) int {
	peak := 0
	// Skip the 44-byte header; samples are little-endian int16.
	for i := 44; i+1 < len(wav); i += 2 {
		v := int(int16(uint16(wav[i]) | uint16(wav[i+1])<<8))
		if v < 0 {
			v = -v
		}
		if v > peak {
			peak = v
		}
	}
	return peak
}

func TestSynthIsNotSilentAndFinite(t *testing.T) {
	for name, synth := range fxSynth {
		samples := synth(0.4)
		peak := 0
		for _, s := range samples {
			v := int(s)
			if v < 0 {
				v = -v
			}
			if v > peak {
				peak = v
			}
		}
		if peak < 1000 {
			t.Fatalf("%s is (almost) silent: peak %d", name, peak)
		}
		if len(samples) < sampleRate/5 {
			t.Fatalf("%s is too short: %d samples", name, len(samples))
		}
	}
}

func waitFor(t *testing.T, what string, cond func() bool) {
	t.Helper()
	deadline := time.Now().Add(2 * time.Second)
	for !cond() {
		if time.Now().After(deadline) {
			t.Fatalf("timed out waiting for %s", what)
		}
		time.Sleep(5 * time.Millisecond)
	}
}

func TestMusicLoopsAndFollowsConfig(t *testing.T) {
	dir := t.TempDir()
	for _, def := range builtInTracks {
		if err := os.WriteFile(filepath.Join(dir, def.file), []byte("fake opus"), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	sys, fr, _ := newTestSystem(t, "pw-play")
	sys.tracks = scanTracks(dir)
	sys.musicDir = dir
	if len(sys.tracks) != len(builtInTracks) {
		t.Fatalf("tracks = %d, want %d", len(sys.tracks), len(builtInTracks))
	}

	sys.Update(40, true)
	waitFor(t, "first track", func() bool { return fr.count() == 1 })
	first := fr.last()
	if first.name != "pw-play" {
		t.Fatalf("music player = %q", first.name)
	}
	if !strings.HasSuffix(first.args[len(first.args)-1], "We_Wish_You.opus") {
		t.Fatalf("first track = %v, want We_Wish_You.opus", first.args)
	}

	// Track end advances the playlist.
	first.finish()
	waitFor(t, "second track", func() bool { return fr.count() == 2 })
	if !strings.HasSuffix(fr.last().args[len(fr.last().args)-1], "Jingle_Bells.opus") {
		t.Fatalf("second track = %v", fr.last().args)
	}

	// Pausing the snow stops the music; resuming restarts it.
	sys.Update(40, false)
	waitFor(t, "stop", func() bool {
		sys.mu.Lock()
		defer sys.mu.Unlock()
		return sys.musicCmd == nil
	})
	callsAtStop := fr.count()
	// A stopped player must never advance the playlist by itself.
	time.Sleep(250 * time.Millisecond)
	if fr.count() != callsAtStop {
		t.Fatalf("stopped music kept playing: %d → %d", callsAtStop, fr.count())
	}
	sys.Update(40, true)
	waitFor(t, "resume", func() bool { return fr.count() == callsAtStop+1 })

	// Turning the music off must not deadlock Close.
	sys.Update(40, false)
	sys.Close()
}

func TestMusicNeedsOpusCapablePlayer(t *testing.T) {
	dir := t.TempDir()
	for _, def := range builtInTracks {
		os.WriteFile(filepath.Join(dir, def.file), []byte("x"), 0o644)
	}
	sys, fr, _ := newTestSystem(t, "aplay")
	sys.tracks = scanTracks(dir)
	sys.musicDir = dir
	sys.Update(40, true)
	time.Sleep(100 * time.Millisecond)
	if fr.count() != 0 {
		t.Fatalf("aplay must not start Opus music, got %d calls", fr.count())
	}
	// …but the WAV effects still play through it.
	if !sys.effect("thud") {
		t.Fatal("effects should still use aplay")
	}
	if fr.count() != 1 {
		t.Fatalf("effect calls = %d, want 1", fr.count())
	}
}

func TestWatcherEvents(t *testing.T) {
	sys, fr, clock := newTestSystem(t, "pw-play")
	sys.Update(40, false)
	w := NewWatcher(sys)
	settings := scene.NewSettings(scene.DefaultRawSettings())
	sc := scene.NewScene(0, 800, 600, settings, 1)

	between := func(d time.Duration) {
		clock.advance(d)
		fr.finishAll() // every fake process ends so effects never stay busy
		waitFor(t, "effects to go idle", func() bool {
			sys.mu.Lock()
			defer sys.mu.Unlock()
			for _, busy := range sys.fxBusy {
				if busy {
					return false
				}
			}
			return true
		})
	}

	// Sleigh flight loops the bells: two observations one bells-length
	// apart mean two bell starts.
	sc.Festive.Reindeer = &scene.Reindeer{}
	w.Observe([]*scene.Scene{sc})
	between(2300 * time.Millisecond)
	w.Observe([]*scene.Scene{sc})
	between(time.Second)
	bells := 0
	for _, f := range fr.files() {
		if strings.Contains(f, "bells") {
			bells++
		}
	}
	if bells != 2 {
		t.Fatalf("bells during flight = %d, want 2 (files %v)", bells, fr.files())
	}

	// Flight ends: no further bells.
	sc.Festive.Reindeer = nil
	n0 := fr.count()
	for i := 0; i < 3; i++ {
		between(2 * time.Second)
		w.Observe([]*scene.Scene{sc})
	}
	if fr.count() != n0 {
		t.Fatalf("bells continued after the flight ended: %d → %d", n0, fr.count())
	}

	// Snowman completion chimes exactly once per new snowman.
	sc.Stats.SnowmenBuilt++
	w.Observe([]*scene.Scene{sc})
	if n := countFile(fr, "snowman"); n != 1 {
		t.Fatalf("snowman chimes = %d, want 1", n)
	}
	between(time.Second)
	w.Observe([]*scene.Scene{sc})
	if n := countFile(fr, "snowman"); n != 1 {
		t.Fatalf("snowman chime repeated without a new snowman: %d", n)
	}

	// A gift entering rest chimes once; staying at rest never re-chimes.
	g := &scene.Gift{State: "fall"}
	sc.Festive.Gifts = []*scene.Gift{g}
	w.Observe([]*scene.Scene{sc})
	between(time.Second)
	g.State = "rest"
	w.Observe([]*scene.Scene{sc})
	if n := countFile(fr, "gift"); n != 1 {
		t.Fatalf("gift chimes = %d, want 1", n)
	}
	between(time.Second)
	w.Observe([]*scene.Scene{sc})
	between(time.Second)
	w.Observe([]*scene.Scene{sc})
	if n := countFile(fr, "gift"); n != 1 {
		t.Fatalf("gift re-chimed while resting: %d", n)
	}
	// …but a genuinely new gift does.
	g2 := &scene.Gift{State: "rest"}
	sc.Festive.Gifts = append(sc.Festive.Gifts, g2)
	between(time.Second)
	w.Observe([]*scene.Scene{sc})
	if n := countFile(fr, "gift"); n != 2 {
		t.Fatalf("second gift chimes = %d, want 2", n)
	}
}

func TestVolumeChangeRestartsMusicAndRendersEffects(t *testing.T) {
	dir := t.TempDir()
	for _, def := range builtInTracks {
		os.WriteFile(filepath.Join(dir, def.file), []byte("x"), 0o644)
	}
	sys, fr, clock := newTestSystem(t, "pw-play")
	sys.tracks = scanTracks(dir)
	sys.musicDir = dir

	// Music at 40 %: the player's volume switch reads 0.40.
	sys.Update(40, true)
	waitFor(t, "first track", func() bool { return fr.count() == 1 })
	if !strings.Contains(strings.Join(fr.last().args, " "), "--volume=0.40") {
		t.Fatalf("music volume args: %v", fr.last().args)
	}
	// Turning the volume to 70 % restarts the track with the new switch.
	n0 := fr.count()
	sys.Update(70, true)
	waitFor(t, "restarted track", func() bool { return fr.count() == n0+1 })
	if !strings.Contains(strings.Join(fr.last().args, " "), "--volume=0.70") {
		t.Fatalf("restarted music volume args: %v", fr.last().args)
	}

	// Effects render one WAV per volume, so aplayer-only machines honour
	// the volume too.
	if !sys.effect("thud") {
		t.Fatal("thud at 70 % should play")
	}
	if file := fr.last().args[len(fr.last().args)-1]; !strings.HasSuffix(file, "thud-70.wav") {
		t.Fatalf("effect file = %q, want thud-70.wav", file)
	}
	fr.finishAll()
	waitFor(t, "thud done", func() bool {
		sys.mu.Lock()
		defer sys.mu.Unlock()
		return !sys.fxBusy["thud"]
	})
	clock.advance(time.Second)
	// An unchanged volume reuses the same file, no re-render.
	sys.Update(70, true)
	mtime1 := fileModTime(t, filepath.Join(sys.cacheDir, "thud-70.wav"))
	if !sys.effect("thud") {
		t.Fatal("second thud should play")
	}
	if mtime2 := fileModTime(t, filepath.Join(sys.cacheDir, "thud-70.wav")); !mtime1.Equal(mtime2) {
		t.Fatal("unchanged volume must not re-render the effect")
	}
	sys.Close()
}

func fileModTime(t *testing.T, path string) time.Time {
	t.Helper()
	st, err := os.Stat(path)
	if err != nil {
		t.Fatal(err)
	}
	return st.ModTime()
}

func countFile(fr *fakeRunner, part string) int {
	n := 0
	for _, f := range fr.files() {
		if strings.Contains(f, part) {
			n++
		}
	}
	return n
}
