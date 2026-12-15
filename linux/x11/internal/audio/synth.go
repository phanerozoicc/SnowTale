package audio

import (
	"encoding/binary"
	"math"
	"math/rand"
	"os"
	"path/filepath"
)

// The effect recipes come from the macOS app's Audio.swift: the reindeer
// bells and Santa's arrival chime are ported note for note. The thud, the
// snowman-completion chime and the gift-landing chime have no macOS
// counterpart (that edition stays silent for them); they are simple
// synthesized sounds in the same spirit — short, soft, bell-like.
//
// Everything is mono 44100 Hz 16-bit PCM in a WAV container, written once
// per volume into the cache directory. The volume is baked into the
// samples: aplay, the fallback of last resort, has no volume switch, so
// scaling the samples is the one way the volume is honoured by every
// player.

const sampleRate = 44100

// synthNote is one struck bell: it starts at start seconds, lives for dur
// seconds and sounds at freq Hz.
type synthNote struct {
	start, dur, freq float64
}

// bell renders the additive bell voice of Audio.swift: a fundamental with
// two inharmonic partials, a sharp attack and an exponential decay.
func bell(age, dur, freq float64) float64 {
	if age < 0 || age >= dur {
		return 0
	}
	attack := math.Min(1, age/0.008)
	decay := math.Exp(-5.2 * age / dur)
	phase := 2 * math.Pi * freq * age
	return attack * decay * (math.Sin(phase) + 0.36*math.Sin(phase*2.01) + 0.16*math.Sin(phase*3.96))
}

// renderNotes mixes bell notes into a mono buffer of the given length.
func renderNotes(seconds float64, notes []synthNote, gain float64) []float64 {
	n := int(sampleRate * seconds)
	out := make([]float64, n)
	for i := range out {
		t := float64(i) / sampleRate
		v := 0.0
		for _, note := range notes {
			v += gain * bell(t-note.start, note.dur, note.freq)
		}
		out[i] = v
	}
	return out
}

// clampSamples turns the float mix into 16-bit samples with a soft ceiling
// like Audio.swift's min/max clamp, scaled by the baked-in volume.
func clampSamples(mix []float64, volume float64, extra func(i int, t float64) float64) []int16 {
	out := make([]int16, len(mix))
	for i, v := range mix {
		if extra != nil {
			v += extra(i, float64(i)/sampleRate)
		}
		v *= volume
		v = math.Max(-0.85, math.Min(0.85, v))
		out[i] = int16(math.Round(v * 32767))
	}
	return out
}

// synthBells: 驯鹿飞过时的铃铛 (Audio.swift Jingle.play) — two phrases of
// three E5 bells, ~2.1 s.
func synthBells(volume float64) []int16 {
	notes := []synthNote{
		{0.00, 0.24, 659.25}, {0.30, 0.24, 659.25}, {0.60, 0.36, 659.25},
		{1.08, 0.24, 659.25}, {1.38, 0.24, 659.25}, {1.68, 0.36, 659.25},
	}
	return clampSamples(renderNotes(2.1, notes, 0.11), volume, nil)
}

// synthSanta: 圣诞老人登场专属欢快钟琴与雪橇铃铛和弦音效 (Audio.swift
// playSantaArrival) — an ascending christmas chime arpeggio with a sleigh
// bell shimmer on top, ~2.4 s.
func synthSanta(volume float64) []int16 {
	notes := []synthNote{
		{0.00, 0.45, 523.25}, {0.14, 0.45, 659.25}, {0.28, 0.50, 783.99},
		{0.42, 0.65, 1046.50}, {0.62, 0.85, 1318.51},
		{0.95, 0.35, 783.99}, {1.12, 0.40, 1046.50}, {1.30, 0.85, 1567.98},
	}
	return clampSamples(renderNotes(2.4, notes, 0.10), volume, func(i int, t float64) float64 {
		env := math.Exp(-1.2*t) * (0.5 + 0.5*math.Sin(2*math.Pi*7.5*t))
		return env * (math.Sin(2*math.Pi*2637.0*t)*0.018 + math.Sin(2*math.Pi*3136.0*t)*0.014)
	})
}

// synthThud: a snowball hitting a surface — a short burst of low-passed
// noise with a fast decay. Deterministic noise (fixed seed) so the cached
// file is stable.
func synthThud(volume float64) []int16 {
	const seconds = 0.22
	n := int(sampleRate * seconds)
	rnd := rand.New(rand.NewSource(20261215))
	out := make([]int16, n)
	low := 0.0
	for i := range out {
		t := float64(i) / sampleRate
		// One-pole low-pass over white noise; the 90 Hz hum gives it body.
		low += 0.12 * ((rnd.Float64()*2 - 1) - low)
		env := math.Exp(-t * 28)
		v := (low*1.6 + math.Sin(2*math.Pi*90*t)*0.25) * env * 0.5
		v *= volume
		v = math.Max(-0.85, math.Min(0.85, v))
		out[i] = int16(math.Round(v * 32767))
	}
	return out
}

// synthSnowman: 雪人完工 — a small three-note major triad (E-G#-B up an
// octave), bright and quick, ~1.1 s.
func synthSnowman(volume float64) []int16 {
	notes := []synthNote{
		{0.00, 0.35, 659.25}, {0.12, 0.35, 830.61}, {0.24, 0.70, 987.77},
	}
	return clampSamples(renderNotes(1.1, notes, 0.12), volume, nil)
}

// synthGift: 礼物落地 — one soft high bell strike, like a small glass
// chime, ~0.8 s.
func synthGift(volume float64) []int16 {
	notes := []synthNote{
		{0.00, 0.55, 1567.98}, {0.05, 0.45, 2093.00},
	}
	return clampSamples(renderNotes(0.8, notes, 0.09), volume, nil)
}

// writeWAV encodes mono 16-bit samples as a canonical WAV file.
func writeWAV(path string, samples []int16) error {
	data := make([]byte, len(samples)*2)
	for i, s := range samples {
		binary.LittleEndian.PutUint16(data[i*2:], uint16(s))
	}
	var hdr [44]byte
	copy(hdr[0:], "RIFF")
	binary.LittleEndian.PutUint32(hdr[4:], uint32(36+len(data)))
	copy(hdr[8:], "WAVE")
	copy(hdr[12:], "fmt ")
	binary.LittleEndian.PutUint32(hdr[16:], 16)
	binary.LittleEndian.PutUint16(hdr[20:], 1) // PCM
	binary.LittleEndian.PutUint16(hdr[22:], 1) // mono
	binary.LittleEndian.PutUint32(hdr[24:], sampleRate)
	binary.LittleEndian.PutUint32(hdr[28:], sampleRate*2)
	binary.LittleEndian.PutUint16(hdr[32:], 2)
	binary.LittleEndian.PutUint16(hdr[34:], 16)
	copy(hdr[36:], "data")
	binary.LittleEndian.PutUint32(hdr[40:], uint32(len(data)))

	tmp, err := os.CreateTemp(filepath.Dir(path), ".fx-*.tmp")
	if err != nil {
		return err
	}
	tmpName := tmp.Name()
	defer os.Remove(tmpName)
	if _, err := tmp.Write(hdr[:]); err != nil {
		tmp.Close()
		return err
	}
	if _, err := tmp.Write(data); err != nil {
		tmp.Close()
		return err
	}
	if err := tmp.Close(); err != nil {
		return err
	}
	if err := os.Chmod(tmpName, 0o644); err != nil {
		return err
	}
	// Atomic replace: a player that is still reading the previous volume's
	// file keeps its own open file handle.
	return os.Rename(tmpName, path)
}
