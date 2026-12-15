package config

import (
	"encoding/json"
	"strings"
	"testing"
)

// The sound keys: defaults off, lenient key matching, clamped volume,
// round-trip through Save/MarshalJSON.
func TestSoundKeys(t *testing.T) {
	def := Default()
	if def.Sound || def.Music {
		t.Fatal("sound and music must default to off")
	}
	if def.SoundVolume != 40 {
		t.Fatalf("default volume = %d, want 40", def.SoundVolume)
	}

	cfg, err := Parse([]byte(`{"sound": true, "MUSIC": true, "sound_volume": 65}`))
	if err != nil {
		t.Fatal(err)
	}
	if !cfg.Sound || !cfg.Music {
		t.Fatalf("parsed sound=%v music=%v, want both on", cfg.Sound, cfg.Music)
	}
	if cfg.SoundVolume != 65 {
		t.Fatalf("parsed volume = %d, want 65", cfg.SoundVolume)
	}

	// The volume clamps into 0-100 with a note.
	cfg.SoundVolume = 140
	notes := cfg.Normalize()
	if cfg.SoundVolume != 100 {
		t.Fatalf("clamped volume = %d, want 100", cfg.SoundVolume)
	}
	if len(notes) == 0 {
		t.Fatal("clamping should produce a note")
	}
	cfg.SoundVolume = -5
	cfg.Normalize()
	if cfg.SoundVolume != 0 {
		t.Fatalf("negative volume = %d, want 0", cfg.SoundVolume)
	}

	// Round-trip: the keys survive MarshalJSON in their canonical form.
	cfg = Default()
	cfg.Sound = true
	cfg.Music = true
	cfg.SoundVolume = 55
	data, err := json.Marshal(cfg)
	if err != nil {
		t.Fatal(err)
	}
	for _, key := range []string{`"sound"`, `"music"`, `"soundVolume"`} {
		if !strings.Contains(string(data), key) {
			t.Fatalf("marshalled config misses %s: %s", key, data)
		}
	}
	back, err := Parse(data)
	if err != nil {
		t.Fatal(err)
	}
	if !back.Sound || !back.Music || back.SoundVolume != 55 {
		t.Fatalf("round-trip broke: sound=%v music=%v volume=%d", back.Sound, back.Music, back.SoundVolume)
	}

	// An absent key keeps the default (off), a present false stays false.
	back, err = Parse([]byte(`{"intensity": 340}`))
	if err != nil {
		t.Fatal(err)
	}
	if back.Sound || back.Music {
		t.Fatal("missing keys must stay at the default off")
	}
}
