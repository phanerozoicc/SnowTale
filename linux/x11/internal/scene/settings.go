package scene

import "math"

// Settings is the snapshot the scenes read — the macOS app's Cfg names,
// built like the extension's SnowCfg.snapshot. All behaviour numbers come
// from here so the port can match the reference implementation exactly.
type Settings struct {
	// snow
	TargetFlakes          int     // concurrent flakes on a 1920x1080 monitor
	Intensity             float64 // 0..100, drives fall speed and gust
	FlakeSizeScale        float64 // 0.55..1.65
	WindBias              float64 // -1..1
	Sway                  float64 // 0..4
	FPS                   int
	DriftDepth            float64
	WindowPileMax         float64
	GroundPileMax         float64
	SaveBattery           bool
	EffectiveTargetFlakes int
	SnowOnWindows         bool
	SnowballsEnabled      bool
	// plows
	AutoClear       bool
	PlowStyle       int
	PlowSpeedScale  float64
	PlowLivePreview bool
	SweepInterval   int
	// garlands, trees
	GarlandsEnabled        bool
	GarlandPreset          int
	GarlandTwinkle         float64
	ChristmasTreesEnabled  bool
	ChristmasTreePlacement int
	// reindeer and Santa
	ReindeerInterval       int
	SantaWithReindeer      bool
	Jingle                 bool
	ReindeerFlightDuration float64
	// sound
	SoundEffects bool
	// buddies
	DockBuddyEnabled     bool
	BuddyCounts          [6]int
	BuddyVisitingEnabled bool
	BuddyVisitFrequency  int
	// chrome
	ShowOverFullscreen bool
	// Fixed values of Cfg that the macOS app never lets the user change.
	ColW             float64
	Gravity          float64
	MaxClumps        int
	MaxBalls         int
	CleanupThreshold float64
	SweepDuration    float64
	// Not settings, but read like them.
	MusicPlaying bool
}

// NormalizeBuddyCounts clamps the per-kind counts: six entries, each 0..3.
func NormalizeBuddyCounts(value []int) [6]int {
	out := [6]int{1, 1, 1, 1, 1, 1}
	if len(value) != 6 {
		return out
	}
	for i := 0; i < 6; i++ {
		out[i] = int(clampf64(float64(value[i]), 0, 3))
	}
	return out
}

// NewSettings builds the scene settings snapshot from the raw config
// values, mirroring SnowCfg.fromRaw.
func NewSettings(raw RawSettings) *Settings {
	s := &Settings{}
	drift := clampf64(math.Round(raw.DriftDepth), 10, 48)
	intensity := clampf64(raw.Intensity, 0, 100)
	t := intensity / 100
	s.TargetFlakes = int(math.Round(40 + (950-40)*math.Pow(t, 1.2)))
	s.Intensity = intensity
	s.FlakeSizeScale = clampf64(raw.FlakeScale/100, 0.55, 1.65)
	s.WindBias = clampf64(raw.Wind/100, -1, 1)
	if math.Abs(s.WindBias) < 0.05 {
		s.WindBias = 0
	}
	s.Sway = clampf64(raw.Sway/100, 0, 4)
	s.FPS = int(clampf64(math.Round(raw.FPS), 10, 120))
	s.DriftDepth = drift
	s.WindowPileMax = math.Max(8, 0.68*drift)
	s.GroundPileMax = drift
	s.SaveBattery = raw.SaveBattery
	if s.SaveBattery {
		s.EffectiveTargetFlakes = int(math.Min(float64(s.TargetFlakes), 140))
	} else {
		s.EffectiveTargetFlakes = s.TargetFlakes
	}

	s.SnowOnWindows = raw.SnowOnWindows
	s.SnowballsEnabled = raw.Snowballs
	s.AutoClear = raw.AutoPlow
	s.PlowStyle = int(clampf64(math.Round(float64(raw.PlowStyle)), 0, 3))
	s.PlowSpeedScale = clampf64(raw.PlowSpeed, 0.5, 2.2)
	s.PlowLivePreview = raw.PlowLivePreview
	s.SweepInterval = raw.SweepInterval
	switch s.SweepInterval {
	case 60, 180, 300, 600:
	default:
		s.SweepInterval = 180
	}

	s.GarlandsEnabled = raw.Garlands
	s.GarlandPreset = int(clampf64(math.Round(float64(raw.GarlandPreset)), 0, 3))
	s.GarlandTwinkle = clampf64(raw.GarlandTwinkle, 0, 1)
	s.ChristmasTreesEnabled = raw.Trees
	s.ChristmasTreePlacement = int(clampf64(math.Round(float64(raw.TreePlacement)), 0, 2))

	s.ReindeerInterval = raw.ReindeerInterval
	switch s.ReindeerInterval {
	case 60, 300, 600, 1800:
	default:
		s.ReindeerInterval = 600
	}
	s.SantaWithReindeer = raw.SantaWithReindeer
	s.Jingle = raw.Jingle
	s.ReindeerFlightDuration = 9.0

	s.SoundEffects = raw.SoundEffects

	s.DockBuddyEnabled = raw.BuddiesEnabled
	s.BuddyCounts = NormalizeBuddyCounts(raw.BuddyCounts)
	s.BuddyVisitingEnabled = raw.BuddyVisiting
	s.BuddyVisitFrequency = raw.BuddyVisitPace
	if s.BuddyVisitFrequency != 0 && s.BuddyVisitFrequency != 2 {
		s.BuddyVisitFrequency = 1
	}

	s.ShowOverFullscreen = raw.OverFullscreen

	s.ColW = 3
	s.Gravity = 900
	s.MaxClumps = 900
	s.MaxBalls = 20
	s.CleanupThreshold = 0.8
	s.SweepDuration = 7.0
	return s
}

// RawSettings are the user-facing config values in the extension's units
// (percent sliders), before normalization.
type RawSettings struct {
	Intensity         float64 // 0..100
	FlakeScale        float64 // percent, 55..165
	Wind              float64 // percent, -100..100
	Sway              float64 // percent
	FPS               float64
	DriftDepth        float64
	SnowOnWindows     bool
	Snowballs         bool
	SaveBattery       bool
	AutoPlow          bool
	PlowStyle         int
	PlowSpeed         float64
	PlowLivePreview   bool
	SweepInterval     int
	Garlands          bool
	GarlandPreset     int
	GarlandTwinkle    float64
	Trees             bool
	TreePlacement     int
	ReindeerInterval  int
	SantaWithReindeer bool
	Jingle            bool
	SoundEffects      bool
	BuddiesEnabled    bool
	BuddyCounts       []int
	BuddyVisiting     bool
	BuddyVisitPace    int
	OverFullscreen    bool
}

// DefaultRawSettings returns the defaults of the extension's GSettings keys.
func DefaultRawSettings() RawSettings {
	return RawSettings{
		Intensity:         40,
		FlakeScale:        100,
		Wind:              0,
		Sway:              100,
		FPS:               60,
		DriftDepth:        24,
		SnowOnWindows:     true,
		Snowballs:         true,
		AutoPlow:          true,
		PlowStyle:         0,
		PlowSpeed:         1.0,
		PlowLivePreview:   true,
		SweepInterval:     180,
		Garlands:          true,
		GarlandPreset:     0,
		GarlandTwinkle:    0.45,
		Trees:             true,
		TreePlacement:     0,
		ReindeerInterval:  600,
		SantaWithReindeer: true,
		Jingle:            false,
		SoundEffects:      false,
		BuddiesEnabled:    true,
		BuddyCounts:       []int{1, 1, 1, 1, 1, 1},
		BuddyVisiting:     true,
		BuddyVisitPace:    1,
		OverFullscreen:    true,
	}
}
