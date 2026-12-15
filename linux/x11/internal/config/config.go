// Package config holds the user settings and the JSON file they live in.
//
// The file is plain JSON with a handful of keys, e.g.
//
//	{
//	  "displays": ["eDP-1", "HDMI-1"],
//	  "intensity": 340,
//	  "flakeSize": 1.0,
//	  "wind": 0,
//	  "fps": 60,
//	  "style": "mixed",
//	  "idleSeconds": 300,
//	  "transparency": "auto",
//	  "scale": "auto"
//	}
//
// Keys are matched leniently (case-insensitive, "_" and "-" ignored), so
// "flake_size" and "flakeSize" are the same key.
package config

import (
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"strconv"
	"strings"
)

// Setting ranges and defaults.
const (
	MinIntensity = 40
	MaxIntensity = 950
	MinFlakeSize = 0.5
	MaxFlakeSize = 3.0
	MinFPS       = 10
	MaxFPS       = 120
)

// Styles.
const (
	StyleMixed   = "mixed"
	StyleSoft    = "soft"
	StyleCrystal = "crystal"
)

// Transparency modes.
const (
	TransparencyAuto  = "auto"
	TransparencyARGB  = "argb"
	TransparencyShape = "shape"
)

// Presets maps the intensity words accepted by --intensity.
var Presets = map[string]int{
	"light": 140, "normal": 340, "heavy": 600, "blizzard": 950,
}

// Config is the complete set of user settings.
type Config struct {
	// Displays selects the monitors to cover: output names ("eDP-1"),
	// indices ("0", "1") or "all". Empty means all displays.
	Displays []string
	// Intensity is the target flake count for a 1920x1080 display.
	Intensity int
	// FlakeSize scales every flake (1.0 = as designed).
	FlakeSize float64
	// Wind is a bias from -1 (left) to 1 (right).
	Wind float64
	// Sway scales the flakes' sideways drift (1.0 = as designed).
	Sway float64
	// FPS caps the animation frame rate.
	FPS int
	// Style is mixed, soft or crystal.
	Style string
	// IdleSeconds pauses the snow after that much idle time (0 = never).
	IdleSeconds int
	// Transparency is auto, argb or shape.
	Transparency string
	// Scale is "auto" (derive from the DPI) or a fixed factor such as "1.5".
	Scale string

	// DriftDepth is how deep the snow piles grow, in points.
	DriftDepth float64
	// SnowOnWindows piles snow on the top edges of windows.
	SnowOnWindows bool
	// Snowballs enables the snowballs and the snowmen the buddies build.
	Snowballs bool
	// AutoPlow sends the snow plows that clear the ground now and then.
	AutoPlow bool
	// Garlands hangs blinking garlands across the monitor top and the windows.
	Garlands bool
	// Trees grows the christmas trees on the ground snow.
	Trees bool
	// Santa sends the sleigh with its reindeer across the sky.
	Santa bool
	// SantaInterval is the seconds between two sleigh flights.
	SantaInterval int
	// Buddies enables the christmas fellows walking the monitor.
	Buddies bool
	// BuddyVisiting lets the buddies visit the other monitors by parachute.
	BuddyVisiting bool
	// BuddyCount is how many buddies walk the monitor in total (0 = none,
	// distributed over the six kinds).
	BuddyCount int
	// BuddyVisitPace is how often the automatic visits happen: 0 少, 1 中, 2 多.
	BuddyVisitPace int
	// SweepInterval is the seconds between two automatic snow plow runs.
	SweepInterval int
	// SaveBattery caps the snow at the lightest density on battery.
	SaveBattery bool
	// PlowStyle picks the snow plow's paint job (0..3).
	PlowStyle int
	// PlowSpeed scales the plow's driving speed (0.5..2.2).
	PlowSpeed float64
	// OverFullscreen draws the snow over fullscreen windows too.
	OverFullscreen bool
	// Tray shows the StatusNotifierItem tray icon in the desktop panel.
	Tray bool
	// Sound enables the synthesized sound effects (bells, chimes, thuds).
	Sound bool
	// Music plays the bundled Christmas tracks in a loop.
	Music bool
	// SoundVolume is the playback volume of effects and music, 0-100.
	SoundVolume int
}

// Default returns the settings used when no file exists.
func Default() Config {
	return Config{
		Intensity:    340,
		FlakeSize:    1.0,
		Wind:         0,
		Sway:         1.0,
		FPS:          60,
		Style:        StyleMixed,
		IdleSeconds:  300,
		Transparency: TransparencyAuto,
		Scale:        "auto",

		DriftDepth:     24,
		SnowOnWindows:  true,
		Snowballs:      true,
		AutoPlow:       true,
		Garlands:       true,
		Trees:          true,
		Santa:          true,
		SantaInterval:  600,
		Buddies:        true,
		BuddyVisiting:  true,
		BuddyCount:     6,
		BuddyVisitPace: 1,
		SweepInterval:  180,
		PlowStyle:      0,
		PlowSpeed:      1.0,
		OverFullscreen: true,
		Tray:           true,
		Sound:          false,
		Music:          false,
		SoundVolume:    40,
	}
}

// Normalize clamps every value into range and resolves presets. It returns
// human-readable notes for everything that had to be changed.
func (c *Config) Normalize() []string {
	var notes []string
	note := func(format string, a ...interface{}) {
		notes = append(notes, fmt.Sprintf(format, a...))
	}

	if c.Displays == nil {
		c.Displays = []string{}
	}
	clean := c.Displays[:0]
	for _, d := range c.Displays {
		d = strings.TrimSpace(d)
		if d != "" {
			clean = append(clean, d)
		}
	}
	c.Displays = clean

	if c.Intensity < MinIntensity || c.Intensity > MaxIntensity {
		note("雪花密度 %d 超出范围，已改为 %d", c.Intensity, clampInt(c.Intensity, MinIntensity, MaxIntensity))
		c.Intensity = clampInt(c.Intensity, MinIntensity, MaxIntensity)
	}
	if c.FlakeSize < MinFlakeSize || c.FlakeSize > MaxFlakeSize {
		v := clampFloat(c.FlakeSize, MinFlakeSize, MaxFlakeSize)
		note("雪花大小 %.2f 超出范围，已改为 %.2f", c.FlakeSize, v)
		c.FlakeSize = v
	}
	if c.Wind < -1 || c.Wind > 1 {
		v := clampFloat(c.Wind, -1, 1)
		note("风力 %.2f 超出范围，已改为 %.2f", c.Wind, v)
		c.Wind = v
	}
	if c.FPS < MinFPS || c.FPS > MaxFPS {
		v := clampInt(c.FPS, MinFPS, MaxFPS)
		note("帧率 %d 超出范围，已改为 %d", c.FPS, v)
		c.FPS = v
	}
	switch c.Style {
	case StyleMixed, StyleSoft, StyleCrystal:
	default:
		note("未知的雪花样式 %q，已改为 %q", c.Style, StyleMixed)
		c.Style = StyleMixed
	}
	if c.Sway < 0 || c.Sway > 4 {
		v := clampFloat(c.Sway, 0, 4)
		note("摇摆 %.2f 超出范围，已改为 %.2f", c.Sway, v)
		c.Sway = v
	}
	if c.DriftDepth < 10 || c.DriftDepth > 48 {
		v := clampFloat(c.DriftDepth, 10, 48)
		note("积雪深度 %.1f 超出范围，已改为 %.1f", c.DriftDepth, v)
		c.DriftDepth = v
	}
	switch c.SantaInterval {
	case 60, 300, 600, 1800:
	default:
		c.SantaInterval = 600
	}
	switch c.SweepInterval {
	case 60, 180, 300, 600:
	default:
		c.SweepInterval = 180
	}
	if c.BuddyCount < 0 || c.BuddyCount > 12 {
		v := clampInt(c.BuddyCount, 0, 12)
		note("伙伴数量 %d 超出范围，已改为 %d", c.BuddyCount, v)
		c.BuddyCount = v
	}
	if c.BuddyVisitPace < 0 || c.BuddyVisitPace > 2 {
		v := clampInt(c.BuddyVisitPace, 0, 2)
		note("串门频率 %d 超出范围，已改为 %d", c.BuddyVisitPace, v)
		c.BuddyVisitPace = v
	}
	if c.PlowStyle < 0 || c.PlowStyle > 3 {
		v := clampInt(c.PlowStyle, 0, 3)
		note("铲雪车涂装 %d 超出范围，已改为 %d", c.PlowStyle, v)
		c.PlowStyle = v
	}
	if c.PlowSpeed < 0.5 || c.PlowSpeed > 2.2 {
		v := clampFloat(c.PlowSpeed, 0.5, 2.2)
		note("铲雪车速度 %.2f 超出范围，已改为 %.2f", c.PlowSpeed, v)
		c.PlowSpeed = v
	}
	if c.IdleSeconds < 0 {
		c.IdleSeconds = 0
	}
	if c.SoundVolume < 0 || c.SoundVolume > 100 {
		v := clampInt(c.SoundVolume, 0, 100)
		note("音量 %d 超出范围，已改为 %d", c.SoundVolume, v)
		c.SoundVolume = v
	}
	switch c.Transparency {
	case TransparencyAuto, TransparencyARGB, TransparencyShape:
	default:
		note("未知的透明模式 %q，已改为 %q", c.Transparency, TransparencyAuto)
		c.Transparency = TransparencyAuto
	}
	if c.Scale != "auto" {
		if _, err := strconv.ParseFloat(c.Scale, 64); err != nil {
			note("缩放 %q 不是数字也不是 auto，已改为 auto", c.Scale)
			c.Scale = "auto"
		}
	}
	if c.Scale == "" {
		c.Scale = "auto"
	}
	return notes
}

// ScaleFactor returns the flake scale derived from the "scale" setting and,
// for "auto", the monitor's DPI (96 dpi = 1.0).
func (c Config) ScaleFactor(dpi float64) float64 {
	if c.Scale != "auto" {
		if v, err := strconv.ParseFloat(c.Scale, 64); err == nil && v > 0 {
			return v
		}
	}
	if dpi <= 0 {
		return 1
	}
	return clampFloat(sqrt(dpi/96), 1, 2)
}

func sqrt(v float64) float64 {
	if v <= 0 {
		return 0
	}
	x := v
	for i := 0; i < 40; i++ {
		x = (x + v/x) / 2
	}
	return x
}

func clampInt(v, lo, hi int) int {
	if v < lo {
		return lo
	}
	if v > hi {
		return hi
	}
	return v
}

func clampFloat(v, lo, hi float64) float64 {
	if v < lo {
		return lo
	}
	if v > hi {
		return hi
	}
	return v
}

// ResolveIntensity turns a command-line token into a number: either an
// integer or one of the Presets words. ok is false for garbage.
func ResolveIntensity(s string) (int, bool) {
	s = strings.ToLower(strings.TrimSpace(s))
	if v, ok := Presets[s]; ok {
		return v, true
	}
	v, err := strconv.Atoi(s)
	if err != nil {
		return 0, false
	}
	return v, true
}

// DefaultPath returns the config file location: $XDG_CONFIG_HOME/snowtale/
// config.json, or ~/.config/snowtale/config.json.
func DefaultPath() string {
	dir := os.Getenv("XDG_CONFIG_HOME")
	if dir == "" {
		home, err := os.UserHomeDir()
		if err != nil || home == "" {
			// Last resort: keep the file next to the binary's idea of "home".
			return "snowtale-config.json"
		}
		dir = filepath.Join(home, ".config")
	}
	return filepath.Join(dir, "snowtale", "config.json")
}

// file is the lenient on-disk representation.
type file struct {
	Displays     interface{} `json:"displays"`
	Intensity    interface{} `json:"intensity"`
	FlakeSize    interface{} `json:"flakeSize"`
	Wind         interface{} `json:"wind"`
	FPS          interface{} `json:"fps"`
	Style        interface{} `json:"style"`
	IdleSeconds  interface{} `json:"idleSeconds"`
	Transparency interface{} `json:"transparency"`
	Scale        interface{} `json:"scale"`
}

// Load reads the config file. A missing file yields the defaults and
// exists=false; a malformed file yields an error.
func Load(path string) (cfg Config, exists bool, err error) {
	cfg = Default()
	data, err := os.ReadFile(path)
	if err != nil {
		if os.IsNotExist(err) {
			return cfg, false, nil
		}
		return cfg, false, err
	}
	cfg, err = Parse(data)
	return cfg, true, err
}

// Parse decodes config JSON over the defaults.
func Parse(data []byte) (Config, error) {
	cfg := Default()
	var raw map[string]json.RawMessage
	if err := json.Unmarshal(data, &raw); err != nil {
		return cfg, fmt.Errorf("配置文件不是合法的 JSON：%w", err)
	}
	get := func(name string) (json.RawMessage, bool) {
		for k, v := range raw {
			if normKey(k) == name {
				return v, true
			}
		}
		return nil, false
	}
	var parseErr error
	bad := func(key string, err error) {
		if parseErr == nil {
			parseErr = fmt.Errorf("配置项 %q 无法解析：%w", key, err)
		}
	}

	if v, ok := get("displays"); ok {
		var list []string
		if err := json.Unmarshal(v, &list); err == nil {
			cfg.Displays = list
		} else {
			var one string
			if err := json.Unmarshal(v, &one); err != nil {
				bad("displays", err)
			} else {
				cfg.Displays = strings.Split(one, ",")
			}
		}
	}
	if v, ok := get("intensity"); ok {
		if n, ok2 := number(v); ok2 {
			cfg.Intensity = int(n)
		} else {
			var word string
			if json.Unmarshal(v, &word) == nil {
				if n, ok3 := ResolveIntensity(word); ok3 {
					cfg.Intensity = n
				} else {
					bad("intensity", fmt.Errorf("既不是数字也不是预设（%s）", strings.Join(presetNames(), "/")))
				}
			} else {
				bad("intensity", fmt.Errorf("类型不支持"))
			}
		}
	}
	if v, ok := get("flakesize"); ok {
		if n, ok2 := number(v); ok2 {
			cfg.FlakeSize = n
		} else {
			bad("flakeSize", fmt.Errorf("不是数字"))
		}
	}
	if v, ok := get("wind"); ok {
		if n, ok2 := number(v); ok2 {
			cfg.Wind = n
		} else {
			bad("wind", fmt.Errorf("不是数字"))
		}
	}
	if v, ok := get("fps"); ok {
		if n, ok2 := number(v); ok2 {
			cfg.FPS = int(n)
		} else {
			bad("fps", fmt.Errorf("不是数字"))
		}
	}
	str := func(key, dst string) string {
		if v, ok := get(key); ok {
			var s string
			if err := json.Unmarshal(v, &s); err != nil {
				bad(key, fmt.Errorf("不是字符串"))
			} else {
				return strings.TrimSpace(s)
			}
		}
		return dst
	}
	cfg.Style = str("style", cfg.Style)
	cfg.Transparency = str("transparency", cfg.Transparency)
	cfg.Scale = str("scale", cfg.Scale)
	if v, ok := get("idleseconds"); ok {
		if n, ok2 := number(v); ok2 {
			cfg.IdleSeconds = int(n)
		} else {
			bad("idleSeconds", fmt.Errorf("不是数字"))
		}
	}
	num := func(key string, dst float64) float64 {
		if v, ok := get(key); ok {
			if n, ok2 := number(v); ok2 {
				return n
			}
			bad(key, fmt.Errorf("不是数字"))
		}
		return dst
	}
	cfg.Sway = num("sway", cfg.Sway)
	cfg.DriftDepth = num("driftdepth", cfg.DriftDepth)
	cfg.SantaInterval = int(num("santainterval", float64(cfg.SantaInterval)))
	boolean := func(key string, dst bool) bool {
		if v, ok := get(key); ok {
			var b bool
			if err := json.Unmarshal(v, &b); err != nil {
				bad(key, fmt.Errorf("不是布尔值"))
			} else {
				return b
			}
		}
		return dst
	}
	cfg.SnowOnWindows = boolean("snowonwindows", cfg.SnowOnWindows)
	cfg.Snowballs = boolean("snowballs", cfg.Snowballs)
	cfg.AutoPlow = boolean("autoplow", cfg.AutoPlow)
	cfg.Garlands = boolean("garlands", cfg.Garlands)
	cfg.Trees = boolean("trees", cfg.Trees)
	cfg.Santa = boolean("santa", cfg.Santa)
	cfg.Buddies = boolean("buddies", cfg.Buddies)
	cfg.BuddyVisiting = boolean("buddyvisiting", cfg.BuddyVisiting)
	cfg.SaveBattery = boolean("savebattery", cfg.SaveBattery)
	cfg.OverFullscreen = boolean("overfullscreen", cfg.OverFullscreen)
	cfg.Tray = boolean("tray", cfg.Tray)
	cfg.BuddyCount = int(num("buddycount", float64(cfg.BuddyCount)))
	cfg.BuddyVisitPace = int(num("buddyvisitpace", float64(cfg.BuddyVisitPace)))
	cfg.SweepInterval = int(num("sweepinterval", float64(cfg.SweepInterval)))
	cfg.PlowStyle = int(num("plowstyle", float64(cfg.PlowStyle)))
	cfg.PlowSpeed = num("plowspeed", cfg.PlowSpeed)
	cfg.Sound = boolean("sound", cfg.Sound)
	cfg.Music = boolean("music", cfg.Music)
	cfg.SoundVolume = int(num("soundvolume", float64(cfg.SoundVolume)))
	return cfg, parseErr
}

func normKey(k string) string {
	return strings.ToLower(strings.NewReplacer("_", "", "-", "", " ", "").Replace(k))
}

func number(v json.RawMessage) (float64, bool) {
	var f float64
	if err := json.Unmarshal(v, &f); err != nil {
		return 0, false
	}
	return f, true
}

func presetNames() []string {
	return []string{"light", "normal", "heavy", "blizzard"}
}

// MarshalJSON writes the canonical, commented-in-README form.
func (c Config) MarshalJSON() ([]byte, error) {
	out := struct {
		Displays       []string `json:"displays"`
		Intensity      int      `json:"intensity"`
		FlakeSize      float64  `json:"flakeSize"`
		Wind           float64  `json:"wind"`
		Sway           float64  `json:"sway"`
		FPS            int      `json:"fps"`
		Style          string   `json:"style"`
		IdleSeconds    int      `json:"idleSeconds"`
		Transparency   string   `json:"transparency"`
		Scale          string   `json:"scale"`
		DriftDepth     float64  `json:"driftDepth"`
		SnowOnWindows  bool     `json:"snowOnWindows"`
		Snowballs      bool     `json:"snowballs"`
		AutoPlow       bool     `json:"autoPlow"`
		Garlands       bool     `json:"garlands"`
		Trees          bool     `json:"trees"`
		Santa          bool     `json:"santa"`
		SantaInterval  int      `json:"santaInterval"`
		Buddies        bool     `json:"buddies"`
		BuddyVisiting  bool     `json:"buddyVisiting"`
		BuddyCount     int      `json:"buddyCount"`
		BuddyVisitPace int      `json:"buddyVisitPace"`
		SweepInterval  int      `json:"sweepInterval"`
		SaveBattery    bool     `json:"saveBattery"`
		PlowStyle      int      `json:"plowStyle"`
		PlowSpeed      float64  `json:"plowSpeed"`
		OverFullscreen bool     `json:"overFullscreen"`
		Tray           bool     `json:"tray"`
		Sound          bool     `json:"sound"`
		Music          bool     `json:"music"`
		SoundVolume    int      `json:"soundVolume"`
	}{
		c.Displays, c.Intensity, c.FlakeSize, c.Wind, c.Sway, c.FPS, c.Style,
		c.IdleSeconds, c.Transparency, c.Scale, c.DriftDepth, c.SnowOnWindows,
		c.Snowballs, c.AutoPlow, c.Garlands, c.Trees, c.Santa, c.SantaInterval,
		c.Buddies, c.BuddyVisiting, c.BuddyCount, c.BuddyVisitPace, c.SweepInterval,
		c.SaveBattery, c.PlowStyle, c.PlowSpeed, c.OverFullscreen, c.Tray,
		c.Sound, c.Music, c.SoundVolume,
	}
	if out.Displays == nil {
		out.Displays = []string{}
	}
	return json.MarshalIndent(out, "", "  ")
}

// Save writes the config atomically (temp file + rename), creating the
// directory if needed.
func Save(path string, c Config) error {
	data, err := c.MarshalJSON()
	if err != nil {
		return err
	}
	data = append(data, '\n')
	dir := filepath.Dir(path)
	if err := os.MkdirAll(dir, 0o755); err != nil {
		return fmt.Errorf("无法创建配置目录 %s：%w", dir, err)
	}
	tmp, err := os.CreateTemp(dir, ".config-*.json.tmp")
	if err != nil {
		return err
	}
	tmpName := tmp.Name()
	defer os.Remove(tmpName)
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
	if err := os.Rename(tmpName, path); err != nil {
		return fmt.Errorf("无法写入配置文件 %s：%w", path, err)
	}
	return nil
}
