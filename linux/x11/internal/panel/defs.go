// Package panel is the SnowTale settings window: a normal, managed X11
// top-level window opened from the tray menu's 设置… item. It is an
// immediate-mode interface drawn into one pixel buffer and pushed with
// PutImage — no widget library, no cgo: hit-tested rectangles, a redraw
// on every state change, and the tray's own config-edit helpers behind
// every control.
package panel

import (
	"math"

	"github.com/zeyu-snowtale/SnowTale/linux/x11/internal/config"
	"github.com/zeyu-snowtale/SnowTale/linux/x11/internal/tray"
)

// Window geometry. The window is fixed-size: everything fits, nothing
// scrolls. The height assumes at most two rows of display chips (four
// monitors); with fewer the bottom padding simply grows.
const (
	WinW = 560
	WinH = 706

	margin   = 20
	contentW = WinW - 2*margin

	rowH     = 34 // one control row (sliders, toggles, radios)
	sliderH  = 42 // sliders need the value text next to the label
	buttonH  = 34
	labelCol = 150 // width of the leading label on radio rows
)

// Palette. The window is dark like the evening the snow falls into.
var (
	colBG      = rgba(30, 33, 39)
	colPanel   = rgba(42, 46, 54) // buttons, radio pills
	colText    = rgba(230, 234, 240)
	colDim     = rgba(140, 148, 160)
	colAccent  = rgba(96, 165, 250)
	colTrack   = rgba(66, 72, 84)
	colSep     = rgba(56, 61, 71)
	colOn      = rgba(96, 165, 250)
	colOff     = rgba(92, 98, 110)
	colThumb   = rgba(235, 238, 244)
	colBtnText = rgba(226, 232, 240)
	colCheck   = rgba(24, 26, 31)
)

func rgba(r, g, b uint8) [4]uint8 { return [4]uint8{r, g, b, 255} }

// sliderDef describes one continuous control. Values are the config's own
// units; frac is the number of decimals the display keeps (and the quantum
// the value is rounded to).
type sliderDef struct {
	label       string
	lo, hi      float64
	frac        int
	center      bool   // draw a centre notch (wind: 静风 in the middle)
	centerLabel string // annotation under the centre notch
	get         func(st tray.State) float64
	apply       func(v float64) func(*config.Config)
}

var sliderDefs = []sliderDef{
	{
		label: "下雪强度", lo: config.MinIntensity, hi: config.MaxIntensity, frac: 0,
		get: func(st tray.State) float64 { return float64(st.Intensity) },
		apply: func(v float64) func(*config.Config) {
			n := int(math.Round(v))
			return func(c *config.Config) { c.Intensity = n }
		},
	},
	{
		label: "雪花大小", lo: 0.55, hi: 1.65, frac: 2,
		get: func(st tray.State) float64 { return st.FlakeSize },
		apply: func(v float64) func(*config.Config) {
			return func(c *config.Config) { c.FlakeSize = v }
		},
	},
	{
		label: "风力风向", lo: -1, hi: 1, frac: 2, center: true, centerLabel: "静风",
		get: func(st tray.State) float64 { return st.Wind },
		apply: func(v float64) func(*config.Config) {
			return func(c *config.Config) { c.Wind = v }
		},
	},
}

// sliderValue maps a horizontal fraction of the track (0..1) onto the
// slider's value, quantized to its decimals and clamped into range.
func (s *sliderDef) sliderValue(frac float64) float64 {
	if frac < 0 {
		frac = 0
	}
	if frac > 1 {
		frac = 1
	}
	v := s.lo + frac*(s.hi-s.lo)
	q := math.Pow(10, float64(s.frac))
	return math.Round(v*q) / q
}

// sliderFrac maps a value back onto the track.
func (s *sliderDef) sliderFrac(v float64) float64 {
	if s.hi == s.lo {
		return 0
	}
	f := (v - s.lo) / (s.hi - s.lo)
	if f < 0 {
		f = 0
	}
	if f > 1 {
		f = 1
	}
	return f
}

// sliderText renders the current value for display.
func (s *sliderDef) sliderText(v float64) string {
	return formatFloat(v, s.frac)
}

func formatFloat(v float64, frac int) string {
	if frac == 0 {
		return itoa(int(math.Round(v)))
	}
	scaled := int64(math.Round(v * math.Pow(10, float64(frac))))
	neg := scaled < 0
	if neg {
		scaled = -scaled
	}
	q := int64(math.Pow(10, float64(frac)))
	whole := scaled / q
	part := scaled % q
	s := itoa(int(whole)) + "."
	digits := itoa(int(part))
	for len(digits) < frac {
		digits = "0" + digits
	}
	s += digits
	if neg {
		return "-" + s
	}
	return s
}

func itoa(n int) string {
	if n == 0 {
		return "0"
	}
	neg := n < 0
	if neg {
		n = -n
	}
	var buf [20]byte
	i := len(buf)
	for n > 0 {
		i--
		buf[i] = byte('0' + n%10)
		n /= 10
	}
	if neg {
		i--
		buf[i] = '-'
	}
	return string(buf[i:])
}

// toggleRows are the two columns of switches, in display order.
type toggleRow struct {
	label  string
	get    func(st tray.State) bool
	live   func() bool // overrides get when non-nil (autostart is a file, not config)
	flip   func(c *config.Config)
	direct func() // when set, this runs instead of a config edit (autostart)
}

var toggleRows = []toggleRow{
	{label: "窗口积雪", get: func(st tray.State) bool { return st.SnowOnWindows },
		flip: func(c *config.Config) { c.SnowOnWindows = !c.SnowOnWindows }},
	{label: "自动铲雪", get: func(st tray.State) bool { return st.AutoPlow },
		flip: func(c *config.Config) { c.AutoPlow = !c.AutoPlow }},
	{label: "雪球雪人", get: func(st tray.State) bool { return st.Snowballs },
		flip: func(c *config.Config) { c.Snowballs = !c.Snowballs }},
	{label: "顶部彩灯", get: func(st tray.State) bool { return st.Garlands },
		flip: func(c *config.Config) { c.Garlands = !c.Garlands }},
	{label: "圣诞树", get: func(st tray.State) bool { return st.Trees },
		flip: func(c *config.Config) { c.Trees = !c.Trees }},
	{label: "圣诞老人", get: func(st tray.State) bool { return st.Santa },
		flip: func(c *config.Config) { c.Santa = !c.Santa }},
	{label: "全屏覆盖", get: func(st tray.State) bool { return st.OverFullscreen },
		flip: func(c *config.Config) { c.OverFullscreen = !c.OverFullscreen }},
	{label: "音效", get: func(st tray.State) bool { return st.Sound },
		flip: func(c *config.Config) { c.Sound = !c.Sound }},
	{label: "音乐", get: func(st tray.State) bool { return st.Music },
		flip: func(c *config.Config) { c.Music = !c.Music }},
	{label: "省电模式", get: func(st tray.State) bool { return st.SaveBattery },
		flip: func(c *config.Config) { c.SaveBattery = !c.SaveBattery }},
	{label: "开机自启", live: tray.AutostartEnabled, direct: tray.ToggleAutostart},
}

// radioDef describes one row of mutually exclusive options. cur derives the
// selected index from the state (-1: nothing selected — possible when a
// hand-edited value matches no option); opt applies option i.
type radioDef struct {
	label string
	opts  []string
	cur   func(st tray.State) int
	apply func(i int) func(*config.Config)
}

var radioDefs = []radioDef{
	{
		label: "帧率", opts: []string{"30", "60"},
		cur: func(st tray.State) int {
			if st.FPS == 30 {
				return 0
			}
			if st.FPS == 60 {
				return 1
			}
			return -1
		},
		apply: func(i int) func(*config.Config) {
			fps := []int{30, 60}[i]
			return func(c *config.Config) { c.FPS = fps }
		},
	},
	{
		label: "伙伴数量", opts: []string{"关", "3", "6", "9", "12"},
		cur: func(st tray.State) int {
			if !st.Buddies || st.BuddyCount <= 0 {
				return 0
			}
			switch st.BuddyCount {
			case 3:
				return 1
			case 6:
				return 2
			case 9:
				return 3
			case 12:
				return 4
			}
			return -1
		},
		apply: func(i int) func(*config.Config) {
			n := []int{0, 3, 6, 9, 12}[i]
			// 关 also turns the master switch off, any positive count
			// turns it back on — same rule the tray menu had.
			return func(c *config.Config) { c.BuddyCount = n; c.Buddies = n > 0 }
		},
	},
	{
		label: "自动串门", opts: []string{"关", "少", "中", "多"},
		cur: func(st tray.State) int {
			if !st.BuddyVisiting {
				return 0
			}
			return 1 + st.BuddyVisitPace
		},
		apply: func(i int) func(*config.Config) {
			en := i > 0
			pace := 1
			if en {
				pace = i - 1
			}
			return func(c *config.Config) { c.BuddyVisiting = en; c.BuddyVisitPace = pace }
		},
	},
	{
		label: "圣诞老人间隔", opts: []string{"1分", "5分", "10分", "30分"},
		cur:   secondsIndex(stSantaInts, func(st tray.State) int { return st.SantaInterval }),
		apply: secondsApply(stSantaInts, func(c *config.Config, v int) { c.SantaInterval = v }),
	},
	{
		label: "铲雪间隔", opts: []string{"1分", "3分", "5分", "10分"},
		cur:   secondsIndex(stSweepInts, func(st tray.State) int { return st.SweepInterval }),
		apply: secondsApply(stSweepInts, func(c *config.Config, v int) { c.SweepInterval = v }),
	},
	{
		label: "铲雪车涂装", opts: []string{"经典黄", "圣诞红", "姜饼糖", "冰晶雪"},
		cur: func(st tray.State) int {
			if st.PlowStyle >= 0 && st.PlowStyle <= 3 {
				return st.PlowStyle
			}
			return -1
		},
		apply: func(i int) func(*config.Config) {
			return func(c *config.Config) { c.PlowStyle = i }
		},
	},
	{
		label: "铲雪速度", opts: []string{"慢", "标准", "快"},
		cur: func(st tray.State) int {
			switch st.PlowSpeed {
			case 0.7:
				return 0
			case 1.0:
				return 1
			case 1.6:
				return 2
			}
			return -1
		},
		apply: func(i int) func(*config.Config) {
			v := []float64{0.7, 1.0, 1.6}[i]
			return func(c *config.Config) { c.PlowSpeed = v }
		},
	},
	{
		label: "空闲暂停", opts: []string{"关", "1分", "5分", "10分"},
		cur:   secondsIndex(stIdleInts, func(st tray.State) int { return st.IdleSeconds }),
		apply: secondsApply(stIdleInts, func(c *config.Config, v int) { c.IdleSeconds = v }),
	},
}

// The interval choices in seconds, in the order of the radio labels.
var (
	stSantaInts = []int{60, 300, 600, 1800}
	stSweepInts = []int{60, 180, 300, 600}
	stIdleInts  = []int{0, 60, 300, 600}
)

// secondsIndex matches a state field against a choice list.
func secondsIndex(vals []int, get func(st tray.State) int) func(st tray.State) int {
	return func(st tray.State) int {
		cur := get(st)
		for i, v := range vals {
			if v == cur {
				return i
			}
		}
		return -1
	}
}

func secondsApply(vals []int, set func(c *config.Config, v int)) func(i int) func(*config.Config) {
	return func(i int) func(*config.Config) {
		v := vals[i]
		return func(c *config.Config) { set(c, v) }
	}
}
