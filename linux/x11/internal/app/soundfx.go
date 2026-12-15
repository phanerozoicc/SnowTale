package app

import (
	"github.com/zeyu-snowtale/SnowTale/linux/x11/internal/audio"
)

// The sound effects and the Christmas music live in the audio package;
// this file is the app's end of the wiring. The audio system is created
// with the app, configured in applySettings (so SIGHUP reloads reach it),
// fed by the frame loop and shut down with the app. Sounds stay off until
// the user switches on the `sound` config key — like the macOS edition's
// 「🔔 音效」 — and `music` needs its own key.

// startSound creates the audio system. Called once from run(); a machine
// without pw-play/paplay/aplay simply stays silent (the players are
// probed lazily, so a default soundless configuration costs nothing).
func (a *App) startSound() {
	a.snd = audio.New(audio.Options{})
	a.sndWatch = audio.NewWatcher(a.snd)
}

// syncSound pushes the current configuration into the audio system and
// re-arms the scenes' sound hooks. It runs from applySettings, which
// covers both startup and SIGHUP reloads.
func (a *App) syncSound() {
	if a.snd == nil {
		return
	}
	active := !a.paused && !a.idle
	a.snd.Update(a.cfg.SoundVolume, a.cfg.Music && active)
	hook := a.sceneSoundHook()
	for _, o := range a.over {
		if o.sc != nil && o.sc.OnSound == nil {
			o.sc.OnSound = hook
		}
	}
}

// sceneSoundHook forwards the scene's synthesized-sound events ('santa'
// at the sleigh's spawn, 'bells' for an empty reindeer flight, 'thud'
// when a snowball hits a surface) into the audio system. The bells that
// loop while the sleigh is up are the watcher's business; the hook only
// reports what the scene itself knows.
func (a *App) sceneSoundHook() func(string) {
	return func(name string) {
		if a.snd != nil && a.cfg.Sound {
			// The flight-start bells of an empty reindeer would double
			// the watcher's loop; the loop covers every flight.
			if name == "bells" {
				return
			}
			a.snd.Effect(name)
		}
	}
}

// stepSound is the frame-loop end of the audio: the watcher diffs the
// scenes and the music follows the paused/idle state.
func (a *App) stepSound() {
	if a.snd == nil {
		return
	}
	active := !a.paused && !a.idle
	a.snd.Update(a.cfg.SoundVolume, a.cfg.Music && active)
	a.sndWatch.Observe(scenesOf(a))
}

// stopSound silences everything for good at shutdown.
func (a *App) stopSound() {
	if a.snd != nil {
		a.snd.Close()
	}
}
