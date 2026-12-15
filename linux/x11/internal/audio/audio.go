// Package audio plays SnowTale's sound effects and background music on
// Linux by shelling out to the first available command-line player:
// pw-play (PipeWire), paplay (PulseAudio/PipeWire shim) or aplay (ALSA),
// in that order. There is no sound server inside the program itself — no
// cgo, no audio library — so a machine without any of the three players
// simply stays silent.
//
// The effects (sleigh bells, Santa's chime, snowball thud, snowman
// fanfare, gift chime) are synthesized at startup into small WAV files in
// the user's cache directory, with the volume baked into the samples —
// aplay has no volume switch, so scaling the samples is the only way the
// volume reaches every player. The music is the five bundled Christmas
// tracks (Opus transcodes of the macOS edition's Kevin MacLeod mp3s) read
// from the package's /usr/share/snowtale/audio (or a development tree);
// aplay cannot decode Opus, so with aplay alone only the effects play.
package audio

import (
	"fmt"
	"log"
	"os"
	"os/exec"
	"path/filepath"
	"strconv"
	"sync"
	"time"
)

// playerKind is one of the supported command-line players.
type playerKind int

const (
	playerNone playerKind = iota
	playerPwPlay
	playerPaPlay
	playerAplay
)

func (k playerKind) String() string {
	switch k {
	case playerPwPlay:
		return "pw-play"
	case playerPaPlay:
		return "paplay"
	case playerAplay:
		return "aplay"
	}
	return "none"
}

// handle is a running player process.
type handle interface {
	// Wait blocks until the process exits; the error of a killed process
	// is reported as well, callers compare against their own bookkeeping.
	Wait() error
	// Kill stops playback at once.
	Kill()
}

// runner starts a player process; the real one is execRunner, tests
// substitute a fake that records the invocations.
type runner interface {
	start(name string, args ...string) (handle, error)
}

type execRunner struct{}

type execHandle struct{ cmd *exec.Cmd }

func (execRunner) start(name string, args ...string) (handle, error) {
	cmd := exec.Command(name, args...)
	cmd.Stdout = nil
	cmd.Stderr = nil
	if err := cmd.Start(); err != nil {
		return nil, err
	}
	return &execHandle{cmd}, nil
}

func (h *execHandle) Wait() error { return h.cmd.Wait() }

func (h *execHandle) Kill() {
	if h.cmd.Process != nil {
		h.cmd.Process.Kill()
	}
}

// Options are the system's dependencies; nil/zero fields get the real
// implementations.
type Options struct {
	Runner   runner // starts player processes (fake in tests)
	LookPath func(string) (string, error)
	Now      func() time.Time
	// MusicDir overrides the track search; "" means the standard search.
	MusicDir string
	// CacheDir overrides the effect WAV cache; "" means the user's cache.
	CacheDir string
	// Logf receives the diagnostic lines (default log.Printf).
	Logf func(format string, args ...interface{})
}

// System owns effect playback, the music playlist and the debounce. All
// methods are safe for concurrent use; the app calls them from its single
// main loop, the music watcher goroutine is internal.
type System struct {
	runner   runner
	lookPath func(string) (string, error)
	now      func() time.Time
	logf     func(format string, args ...interface{})
	cacheDir string

	mu       sync.Mutex
	kind     playerKind
	volume   float64 // 0..1, baked into effect samples and passed to the music player
	fxDir    string  // cache directory the effect WAVs live in; "" = effects unavailable
	fxFile   map[string]string
	fxBusy   map[string]bool      // an instance of the effect is still playing
	fxVolume int                  // the percent the cached files were rendered at
	lastFx   map[string]time.Time // per effect: when the last instance started

	// music
	tracks    []musicTrack
	musicDir  string // directory the tracks were found in; "" = none
	musicWant bool   // the app wants music right now (enabled and active)
	musicCmd  handle
	musicIdx  int
	musicVol  int  // percent the running track was started with
	musicGen  int  // generation of the running track; a stale watcher ignores exits
	musicBusy bool // a music process spawn is in flight

	closed bool
}

const debounceEvery = 300 * time.Millisecond

// New creates the system. Nothing is played until Update/Effect are
// called; the players are probed lazily on first use so the startup cost
// of a soundless configuration stays zero.
func New(opt Options) *System {
	s := &System{
		runner:   execRunner{},
		lookPath: exec.LookPath,
		now:      time.Now,
		logf:     log.Printf,
		fxBusy:   map[string]bool{},
		lastFx:   map[string]time.Time{},
	}
	if opt.Runner != nil {
		s.runner = opt.Runner
	}
	if opt.LookPath != nil {
		s.lookPath = opt.LookPath
	}
	if opt.Now != nil {
		s.now = opt.Now
	}
	s.cacheDir = opt.CacheDir
	if s.cacheDir == "" {
		dir, err := os.UserCacheDir()
		if err != nil || dir == "" {
			dir = os.TempDir()
		}
		s.cacheDir = filepath.Join(dir, "snowtale", "audio")
	}
	s.scanMusic(opt.MusicDir)
	return s
}

// player probes the PATH for the players in order of preference. The
// result is memoized; a missing player appearing mid-run is rare enough
// not to be worth a rescan.
func (s *System) player() playerKind {
	if s.kind != playerNone {
		return s.kind
	}
	for _, cand := range []struct {
		kind playerKind
		name string
	}{
		{playerPwPlay, "pw-play"},
		{playerPaPlay, "paplay"},
		{playerAplay, "aplay"},
	} {
		if _, err := s.lookPath(cand.name); err == nil {
			s.kind = cand.kind
			return s.kind
		}
	}
	s.logf("声音：找不到 pw-play、paplay 或 aplay，音效和音乐不可用")
	// playerNone means "probe again next time" — do not memoize the
	// negative result, a session can gain PipeWire after a login change.
	return playerNone
}

// volumeArgs renders the volume switch of the player. aplay has none; its
// effect volume is already baked into the samples and music simply does
// not play through it.
func volumeArgs(kind playerKind, volume float64) []string {
	switch kind {
	case playerPwPlay:
		return []string{"--volume=" + strconv.FormatFloat(volume, 'f', 2, 64)}
	case playerPaPlay:
		return []string{fmt.Sprintf("--volume=%d", int(volume*65536+0.5))}
	}
	return nil
}

// Close stops every sound for good.
func (s *System) Close() {
	s.mu.Lock()
	if s.closed {
		s.mu.Unlock()
		return
	}
	s.closed = true
	cmd := s.musicCmd
	s.musicCmd = nil
	s.musicWant = false
	s.mu.Unlock()
	if cmd != nil {
		cmd.Kill()
	}
}

// ---- effects ----

// fxNames are the effects the system knows: the scene's OnSound names plus
// the watcher-driven events.
var fxSynth = map[string]func(volume float64) []int16{
	"bells":   synthBells,
	"santa":   synthSanta,
	"thud":    synthThud,
	"snowman": synthSnowman,
	"gift":    synthGift,
}

// prepareFx renders the effect WAVs into the cache directory at the
// current volume. One file per effect and volume; re-rendered only when
// the volume changes.
func (s *System) prepareFx(volume int) bool {
	if s.fxFile != nil && s.fxVolume == volume {
		return true
	}
	if err := os.MkdirAll(s.cacheDir, 0o755); err != nil {
		s.logf("声音：无法创建缓存目录 %s：%v", s.cacheDir, err)
		return false
	}
	files := map[string]string{}
	for name, synth := range fxSynth {
		path := filepath.Join(s.cacheDir, fmt.Sprintf("%s-%d.wav", name, volume))
		if _, err := os.Stat(path); err != nil {
			if err := writeWAV(path, synth(float64(volume)/100)); err != nil {
				s.logf("声音：无法写入音效文件 %s：%v", path, err)
				return false
			}
		}
		files[name] = path
	}
	s.fxFile = files
	s.fxVolume = volume
	return true
}

// effect plays one sound effect. Rules of the port: one effect never
// overlaps itself and starts at most once per 300 ms (a burst of snowball
// impacts becomes a drip, not a machine gun). Different effects may sound
// together — the sleigh's chime, a thud and a landing gift are genuinely
// simultaneous events, and the rare one-shots (Santa arrives once per
// flight) must never be eaten by the frequent ones. The effect's own
// volume is baked into its samples. It returns true when the effect was
// started.
func (s *System) effect(name string) bool {
	if _, ok := fxSynth[name]; !ok {
		return false
	}
	s.mu.Lock()
	if s.closed {
		s.mu.Unlock()
		return false
	}
	now := s.now()
	if now.Sub(s.lastFx[name]) < debounceEvery {
		s.mu.Unlock()
		return false
	}
	if s.fxBusy[name] {
		s.mu.Unlock()
		return false
	}
	volume := int(s.volume * 100)
	if !s.prepareFx(volume) {
		s.mu.Unlock()
		return false
	}
	path := s.fxFile[name]
	kind := s.player()
	if kind == playerNone {
		s.mu.Unlock()
		return false
	}
	s.lastFx[name] = now
	s.fxBusy[name] = true
	s.mu.Unlock()

	h, err := s.runner.start(kind.String(), append(volumeArgs(kind, float64(volume)/100), path)...)
	if err != nil {
		s.logf("声音：%s 启动失败：%v", kind, err)
		s.mu.Lock()
		s.fxBusy[name] = false
		s.mu.Unlock()
		return false
	}
	go func() {
		h.Wait()
		s.mu.Lock()
		s.fxBusy[name] = false
		s.mu.Unlock()
	}()
	return true
}

// Effect reports one scene sound event ('santa', 'bells', 'thud'). It is
// what the scenes' OnSound hook is wired to.
func (s *System) Effect(name string) {
	s.effect(name)
}

// ---- configuration ----

// Update applies the user configuration: volume in percent, whether the
// effects are wanted at all and whether music should be playing right now
// (the app combines the `music` key with the paused/idle state). Hot
// reload safe: only real changes re-render files or restart the track.
func (s *System) Update(volume int, musicWant bool) {
	if volume < 0 {
		volume = 0
	}
	if volume > 100 {
		volume = 100
	}
	s.mu.Lock()
	s.volume = float64(volume) / 100
	restart := false
	switch {
	case !musicWant:
		if s.musicCmd != nil {
			s.stopMusicLocked()
		}
	case len(s.tracks) == 0:
		// No tracks on disk: nothing to do, logged once in scanMusic.
	case s.musicCmd == nil:
		s.musicWant = true
		s.musicIdx = s.musicIdx % len(s.tracks)
		restart = true
	case s.musicVol != volume:
		// No seek support in command-line players: the track restarts.
		s.stopMusicLocked()
		s.musicWant = true
		restart = true
	}
	s.mu.Unlock()
	if restart {
		s.startMusic()
	}
}

// MusicDir reports where the tracks were found, "" when they are missing.
func (s *System) MusicDir() string {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.musicDir
}

// HasMusic reports whether any bundled track exists on disk.
func (s *System) HasMusic() bool {
	s.mu.Lock()
	defer s.mu.Unlock()
	return len(s.tracks) > 0
}

// musicCapable reports whether the player can decode the Opus tracks.
// aplay cannot; with only aplay the effects still work (they are WAV) but
// the music stays silent.
func (s *System) musicCapable(kind playerKind) bool {
	return kind == playerPwPlay || kind == playerPaPlay
}
