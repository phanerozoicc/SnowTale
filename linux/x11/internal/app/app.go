// Package app ties the X connection, the displays and the snow simulation
// together: it owns the overlay windows, reacts to signals, watches for
// monitor and compositor changes and paces the animation.
package app

import (
	"encoding/binary"
	"errors"
	"fmt"
	"log"
	"os"
	"os/signal"
	"path/filepath"
	"strings"
	"sync"
	"syscall"
	"time"

	"github.com/zeyu-snowtale/SnowTale/linux/x11/internal/audio"
	"github.com/zeyu-snowtale/SnowTale/linux/x11/internal/config"
	"github.com/zeyu-snowtale/SnowTale/linux/x11/internal/display"
	"github.com/zeyu-snowtale/SnowTale/linux/x11/internal/panel"
	"github.com/zeyu-snowtale/SnowTale/linux/x11/internal/scene"
	"github.com/zeyu-snowtale/SnowTale/linux/x11/internal/tray"
	"github.com/zeyu-snowtale/SnowTale/linux/x11/internal/winlist"
	"github.com/zeyu-snowtale/SnowTale/linux/x11/internal/x11"
)

// Options are the command-line switches the App needs.
type Options struct {
	// Display is the X server to connect to; "" means $DISPLAY.
	Display string
	// ConfigPath is the config file that SIGHUP reloads.
	ConfigPath string
	// Apply, if set, re-applies the command-line overrides on top of a
	// config that was just loaded from the file.
	Apply func(cfg *config.Config)
	// Force starts even when the session looks like Wayland.
	Force bool
	// ListOnly prints the displays and exits.
	ListOnly bool
	// Verbose logs a statistics line every few seconds.
	Verbose bool
}

// Timings and limits.
const (
	pollEvery      = time.Second // compositor and idle checks
	randrDebounce  = 300 * time.Millisecond
	raiseDelay     = 150 * time.Millisecond
	raiseBackoff   = 2 * time.Second // do not fight a window that insists on being on top
	adaptWindow    = 3 * time.Second
	recoverWindows = 3   // adapt windows in a row without a late frame before the rate goes up a step
	minFrameRate   = 20  // frames per second the adaptive cap stops at
	maxRectsSHM    = 600 // rectangles per display and frame before flakes are merged
	maxRectsSocket = 300
	statsEvery     = 5 * time.Second

	// instanceLockFile is flocked so that only one copy runs per session.
	instanceLockFile = "snowtale-x11.lock"

	// genericEvent is the event type that carries extension events with a
	// payload (RandR notifications).
	genericEvent = 35
	// visibilityFullyObscured is the VisibilityNotify state for "covered".
	visibilityFullyObscured = 2
)

// App is one running instance: a connection, the overlays and the main loop.
type App struct {
	opt      Options
	cfg      config.Config
	c        *x11.Conn
	tr       *transport
	sel      display.Selector
	over     []*overlay
	settings *scene.Settings    // shared by every overlay's scene
	crew     *scene.Coordinator // the multi-monitor buddy coordinator
	sched    *scene.Scheduler   // the computer-wide festive scheduler (sweeps, sleigh flights, meteors)

	argbOK []bool             // per screen: a 32-bit visual with alpha exists
	comp   []bool             // per screen: a compositor owns _NET_WM_CM_S<n>
	cmAtom []uint32           // per screen: that selection
	raise  []raiseState       // per screen: re-raise bookkeeping
	wins   [][]winlist.Window // per screen: visible top-level windows, topmost first

	maxRects int
	paused   bool // toggled by SIGUSR1
	idle     bool // the user is away (MIT-SCREEN-SAVER)
	saverOK  bool
	seed     int64

	lock     *os.File
	rrBase   byte
	errCount int

	// tray is the StatusNotifierItem in the desktop panel, nil when the
	// session bus has no watcher (or the tray is disabled). trayMu guards
	// the state snapshot the dbus handlers read; trayMonitors is the
	// monitor list refreshDisplays maintains, for the settings window's
	// display section.
	tray         *tray.Tray
	trayMu       sync.RWMutex
	trayState    tray.State
	trayMonitors []tray.Monitor

	// jobs runs closures on the main loop: the tray's immediate actions
	// (sweep, shake, burst, snowman) must touch the scenes from here
	// because the scenes are not thread-safe.
	jobs chan func()

	// panel is the settings window. It is created with the app and opens
	// lazily when the tray menu's 设置… item is clicked.
	panel *panel.Panel

	// snd plays the sound effects and the music through the first
	// available command-line player; sndWatch diffs the scenes once per
	// frame for the events the scene does not report itself. Both are nil
	// before run() creates them.
	snd      *audio.System
	sndWatch *audio.Watcher
}

type raiseState struct {
	top    uint32
	raised time.Time
}

// Run connects to the X server and runs until a signal or an error ends the
// program. cfg must already be normalized.
func Run(opt Options, cfg config.Config) error {
	c, err := x11.Connect(opt.Display)
	if err != nil {
		return err
	}
	defer c.Close()
	a := &App{
		opt:  opt,
		cfg:  cfg,
		c:    c,
		sel:  display.ParseSelector(strings.Join(cfg.Displays, ",")),
		seed: time.Now().UnixNano(),
		jobs: make(chan func(), 8),
	}
	c.OnError = func(e *x11.Error) {
		a.errCount++
		if opt.Verbose {
			log.Printf("X 协议错误（已忽略）：%v", e)
		}
	}
	if opt.ListOnly {
		return a.list()
	}
	return a.run()
}

// list prints the monitors, which of them are selected and what each screen
// can do.
func (a *App) list() error {
	all, err := display.Enumerate(a.c)
	if err != nil {
		return err
	}
	sel, unmatched := a.sel.Match(all)
	name := a.opt.Display
	if name == "" {
		name = os.Getenv("DISPLAY")
	}
	fmt.Printf("X 显示 %s 上的显示器（* = 已选择）：\n", name)
	fmt.Print(display.Describe(all, sel))
	for _, u := range unmatched {
		fmt.Printf("注意：没有与 %q 匹配的显示器\n", u)
	}
	a.cmAtom = make([]uint32, len(a.c.Setup.Screens))
	for i := range a.c.Setup.Screens {
		_, _, argb := argbVisual(&a.c.Setup.Screens[i], a.c.Setup)
		a.cmAtom[i], _ = a.c.InternAtom(fmt.Sprintf("_NET_WM_CM_S%d", i))
		fmt.Printf("屏幕 %d：%s\n", i, describeMode(argb, a.compositor(i)))
	}
	return nil
}

// run performs the start-up checks, creates the overlays and enters the
// main loop.
func (a *App) run() error {
	if _, ok, err := a.c.Extension("SHAPE"); err != nil {
		return err
	} else if !ok {
		return errors.New("X server 不支持 XShape 扩展，无法绘制点击穿透的雪花")
	}
	if err := checkWayland(a.c, a.opt.Force); err != nil {
		return err
	}
	if err := a.claimInstance(); err != nil {
		return err
	}
	defer a.releaseInstance()
	a.startSound()
	a.applySettings()
	a.crew = scene.NewCoordinator(func() *scene.Settings { return settingsOf(a) }, uint32(a.seed))
	a.sched = scene.NewScheduler(func() []*scene.Scene { return scenesOf(a) }, func() *scene.Settings { return settingsOf(a) })
	act := a.trayActions()
	a.panel = panel.New(a.c, panel.Hooks{
		State:        a.readTrayState,
		Monitors:     a.readMonitors,
		ConfigPath:   a.opt.ConfigPath,
		SweepNow:     act.SweepNow,
		ShakeItOff:   act.ShakeItOff,
		SnowBurst:    act.SnowBurst,
		BuildSnowman: act.BuildSnowman,
	})
	if err := a.setup(); err != nil {
		return err
	}
	defer a.shutdown()
	return a.loop()
}

// settingsOf returns the app's current scene settings (the coordinator
// reads them through this indirection because the snapshot is replaced on
// reload).
func settingsOf(a *App) *scene.Settings { return a.settings }

// scenesOf lists the live scenes for the computer-wide festive scheduler.
// The slice is rebuilt every call; the scheduler only reads it.
func scenesOf(a *App) []*scene.Scene {
	out := make([]*scene.Scene, 0, len(a.over))
	for _, o := range a.over {
		if o.sc != nil {
			out = append(out, o.sc)
		}
	}
	return out
}

// startTray puts the StatusNotifierItem on the session bus. It runs after
// the overlays exist so the menu's display list reflects them; a session
// bus without a watcher only means the app runs without a tray icon.
func (a *App) startTray() {
	if !a.cfg.Tray {
		return
	}
	a.refreshTrayState()
	tr, err := tray.New(a.opt.ConfigPath, a.readTrayState, a.trayActions())
	if err != nil {
		log.Printf("托盘图标不可用，程序继续运行：%v", err)
		return
	}
	a.tray = tr
}

// enqueue hands a closure to the main loop; the queue is small and a full
// queue means a burst of clicks, so extra ones drop quietly.
func (a *App) enqueue(job func()) {
	select {
	case a.jobs <- job:
	default:
	}
}

// trayActions are the menu's immediate effects. They run inside the app's
// main loop via the jobs queue, next to the frames that use the scenes.
func (a *App) trayActions() tray.Actions {
	return tray.Actions{
		SweepNow: func() {
			a.enqueue(func() {
				if a.sched != nil && a.sched.SweepNow() {
					log.Printf("立即铲雪：铲雪车已出动")
				} else {
					log.Printf("立即铲雪：现在没有可铲的积雪")
				}
			})
		},
		ShakeItOff: func() {
			a.enqueue(func() {
				n := 0
				for _, sc := range scenesOf(a) {
					if sc.Paused {
						continue
					}
					sc.Festive.ShakeItOff()
					n++
				}
				log.Printf("摇落积雪：%d 个显示器的积雪已抖落", n)
			})
		},
		SnowBurst: func() {
			a.enqueue(func() {
				n := 0
				for _, sc := range scenesOf(a) {
					if sc.Paused {
						continue
					}
					sc.Festive.SnowBurst()
					n++
				}
				log.Printf("暴雪爆发：%d 个显示器雪花暴增", n)
			})
		},
		BuildSnowman: func() {
			a.enqueue(func() {
				n := 0
				for _, sc := range scenesOf(a) {
					if sc.Paused {
						continue
					}
					sc.Balls.BuildRandomSnowman()
					n++
				}
				log.Printf("堆个雪人：%d 个显示器各堆了一个雪人", n)
			})
		},
		OpenSettings: func() {
			// The dbus handler runs on its own goroutine; the window is
			// opened on the main loop like everything else that touches X.
			a.enqueue(func() { a.panel.Open() })
		},
	}
}

// readTrayState is the tray's view into the app. The dbus handlers call it
// from their own goroutines, so it is a plain snapshot read.
func (a *App) readTrayState() tray.State {
	a.trayMu.RLock()
	defer a.trayMu.RUnlock()
	return a.trayState
}

// readMonitors is the settings window's monitor list: the same snapshot
// refreshDisplays maintains for every overlay decision, copy included so
// the panel never shares the mutable backing array.
func (a *App) readMonitors() []tray.Monitor {
	a.trayMu.RLock()
	defer a.trayMu.RUnlock()
	return append([]tray.Monitor{}, a.trayMonitors...)
}

// refreshTrayState updates the snapshot the tray menu reads. Cheap enough
// to run once per main-loop iteration: a few field copies and a short sum.
func (a *App) refreshTrayState() {
	st := tray.State{
		Paused:         a.paused,
		Intensity:      a.cfg.Intensity,
		FlakeSize:      a.cfg.FlakeSize,
		Wind:           a.cfg.Wind,
		FPS:            a.cfg.FPS,
		SnowOnWindows:  a.cfg.SnowOnWindows,
		AutoPlow:       a.cfg.AutoPlow,
		Snowballs:      a.cfg.Snowballs,
		Garlands:       a.cfg.Garlands,
		Trees:          a.cfg.Trees,
		Santa:          a.cfg.Santa,
		SantaInterval:  a.cfg.SantaInterval,
		SweepInterval:  a.cfg.SweepInterval,
		Buddies:        a.cfg.Buddies,
		BuddyCount:     a.cfg.BuddyCount,
		BuddyVisiting:  a.cfg.BuddyVisiting,
		BuddyVisitPace: a.cfg.BuddyVisitPace,
		IdleSeconds:    a.cfg.IdleSeconds,
		OverFullscreen: a.cfg.OverFullscreen,
		SaveBattery:    a.cfg.SaveBattery,
		PlowStyle:      a.cfg.PlowStyle,
		PlowSpeed:      a.cfg.PlowSpeed,
		Sound:          a.cfg.Sound,
		Music:          a.cfg.Music,
	}
	for _, o := range a.over {
		st.FlakesToday += o.sc.Stats.FlakesToday
		st.SnowmenBuilt += o.sc.Stats.SnowmenBuilt
		st.PlowTrips += o.sc.Stats.PlowTrips
	}
	a.trayMu.Lock()
	a.trayState = st
	a.trayMu.Unlock()
}

// syncTray re-reads the snapshot into the menu and emits the updates; it
// runs when something the menu shows has just changed.
func (a *App) syncTray() {
	if a.tray == nil {
		return
	}
	a.refreshTrayState()
	a.tray.Sync()
}

// checkWayland refuses to run inside a Wayland session unless forced: an
// X11 overlay can only cover Xwayland's own windows, never Wayland ones.
func checkWayland(c *x11.Conn, force bool) error {
	reason := ""
	if strings.Contains(strings.ToLower(os.Getenv("XDG_SESSION_TYPE")), "wayland") {
		reason = "XDG_SESSION_TYPE=wayland"
	} else if exts, err := c.ListExtensions(); err == nil {
		for _, e := range exts {
			if strings.EqualFold(e, "XWAYLAND") {
				reason = "DISPLAY 指向 Xwayland"
				break
			}
		}
	}
	if reason == "" {
		return nil
	}
	const advice = "\n" +
		"  独立的 X11 覆盖层只能画在 Xwayland（X11 窗口）之上，盖不住 Wayland 原生窗口和桌面。\n" +
		"  · GNOME 桌面请改用附带的 GNOME Shell 扩展（linux/gnome-extension）；\n" +
		"  · 或者在登录界面选择 \"Ubuntu on Xorg\"（或其他 X11 会话）；\n" +
		"  · 只想给 X11 窗口加雪花，可以加上 --force 参数。"
	if force {
		log.Printf("警告：当前会话是 Wayland（%s）。%s\n", reason, advice)
		return nil
	}
	return fmt.Errorf("当前会话是 Wayland（%s），X11 版本的 SnowTale 在这里无法覆盖整个桌面。%s", reason, advice)
}

// claimInstance fails if another SnowTale already holds the session lock.
// An flock is used rather than an X selection because the kernel releases it
// automatically when the process dies, so a crash never leaves a stale lock.
func (a *App) claimInstance() error {
	if noOverlay {
		return nil // test instances do not fight the real snow for the lock
	}
	dir := os.Getenv("XDG_RUNTIME_DIR")
	if dir == "" {
		if home, err := os.UserHomeDir(); err == nil && home != "" {
			dir = filepath.Join(home, ".cache")
		} else {
			dir = os.TempDir()
		}
	}
	if err := os.MkdirAll(dir, 0o700); err != nil {
		return err
	}
	f, err := os.OpenFile(filepath.Join(dir, instanceLockFile), os.O_CREATE|os.O_RDWR, 0o600)
	if err != nil {
		return err
	}
	if err := syscall.Flock(int(f.Fd()), syscall.LOCK_EX|syscall.LOCK_NB); err != nil {
		f.Close()
		if err == syscall.EWOULDBLOCK || err == syscall.EAGAIN {
			return errors.New("SnowTale 已经在运行（每个会话只允许一个实例）")
		}
		return err
	}
	f.Truncate(0)
	fmt.Fprintf(f, "%d\n", os.Getpid())
	a.lock = f
	return nil
}

func (a *App) releaseInstance() {
	if a.lock != nil {
		syscall.Flock(int(a.lock.Fd()), syscall.LOCK_UN)
		a.lock.Close()
		a.lock = nil
	}
}

// setup detects what the server can do and creates the overlays.
func (a *App) setup() error {
	screens := a.c.Setup.Screens
	n := len(screens)
	a.argbOK = make([]bool, n)
	a.comp = make([]bool, n)
	a.cmAtom = make([]uint32, n)
	a.raise = make([]raiseState, n)
	a.wins = make([][]winlist.Window, n)
	for i := range screens {
		_, _, a.argbOK[i] = argbVisual(&screens[i], a.c.Setup)
		a.cmAtom[i], _ = a.c.InternAtom(fmt.Sprintf("_NET_WM_CM_S%d", i))
		a.comp[i] = a.compositor(i)
	}
	a.tr = newTransport(a.c, screens[0].Root, screens[0].RootDepth)
	log.Printf("像素传输：%s", a.tr)
	if a.tr.shm {
		a.maxRects = maxRectsSHM
	} else {
		a.maxRects = maxRectsSocket
	}
	if b, err := a.c.RandREventBase(); err == nil {
		a.rrBase = b
	}
	a.watchRoots()
	a.saverOK = a.cfg.IdleSeconds > 0
	if a.saverOK {
		if _, _, err := a.c.SaverQueryVersion(); err != nil {
			a.saverOK = false
			log.Printf("X server 不支持 MIT-SCREEN-SAVER 扩展：不会在空闲时暂停")
		}
	}
	if err := a.refreshDisplays(); err != nil {
		return err
	}
	a.syncCrew()
	a.startTray()
	for i := range screens {
		log.Printf("屏幕 %d：%s", i, describeMode(a.argbOK[i], a.comp[i]))
	}
	return nil
}

// describeMode explains how the snow will be drawn on a screen.
func describeMode(argb, compositor bool) string {
	switch {
	case compositor && argb:
		return "检测到合成器，使用 ARGB 半透明窗口"
	case compositor:
		return "合成器在运行，但 X server 没有 32 位视觉，退回 XShape 轮廓模式"
	default:
		return "没有合成器，使用 XShape 轮廓模式（雪花区域不透明，其余部分完全透明）"
	}
}

// watchRoots asks for monitor-change and stacking events.
func (a *App) watchRoots() {
	for i := range a.c.Setup.Screens {
		root := a.c.Setup.Screens[i].Root
		v := &x11.Values{}
		v.Set(x11.CWEventMask, x11.EventMaskStructureNotify|x11.EventMaskSubstructureNotify)
		a.c.ChangeWindowAttributes(root, v)
		if a.rrBase != 0 {
			a.c.RandRSelectInput(root, x11.RRNotifyMaskScreenChange)
		}
	}
	a.c.Flush()
}

// compositor reports whether a compositor owns the screen's manager selection.
func (a *App) compositor(screen int) bool {
	if screen >= len(a.cmAtom) || a.cmAtom[screen] == 0 {
		return false
	}
	owner, err := a.c.GetSelectionOwner(a.cmAtom[screen])
	return err == nil && owner != 0
}

// useARGB decides the drawing mode of a screen's overlays.
func (a *App) useARGB(screen int) bool {
	ok := a.argbOK[screen]
	switch a.cfg.Transparency {
	case config.TransparencyShape:
		return false
	case config.TransparencyARGB:
		return ok
	default:
		return ok && a.comp[screen]
	}
}

// noOverlay is the SNOWTALE_NO_OVERLAY test mode: tray menu and config
// reloads run, no windows are covered and the instance lock is skipped so
// it can live next to the real snow.
var noOverlay = os.Getenv("SNOWTALE_NO_OVERLAY") != ""

// sceneRawSettings maps the app config onto the scene's raw settings. The
// units differ: the scene follows the macOS app's percent sliders while
// the config uses the X11 app's own units. The intensity of the config is
// the target flake count at 1920×1080; the scene's intensity is a 0..100
// slider whose fall speed and gusts it also drives, so the conversion goes
// through IntensityForCount.
func sceneRawSettings(c config.Config) scene.RawSettings {
	raw := scene.DefaultRawSettings()
	raw.Intensity = scene.IntensityForCount(c.Intensity)
	raw.FlakeScale = c.FlakeSize * 100
	raw.Wind = c.Wind * 100
	raw.Sway = c.Sway * 100
	raw.FPS = float64(c.FPS)
	raw.DriftDepth = c.DriftDepth
	raw.SnowOnWindows = c.SnowOnWindows
	raw.Snowballs = c.Snowballs
	raw.AutoPlow = c.AutoPlow
	raw.Garlands = c.Garlands
	raw.Trees = c.Trees
	raw.SantaWithReindeer = c.Santa
	raw.ReindeerInterval = c.SantaInterval
	raw.BuddiesEnabled = c.Buddies
	raw.BuddyVisiting = c.BuddyVisiting
	raw.BuddyVisitPace = c.BuddyVisitPace
	raw.SweepInterval = c.SweepInterval
	raw.SaveBattery = c.SaveBattery
	raw.PlowStyle = c.PlowStyle
	raw.PlowSpeed = c.PlowSpeed
	raw.OverFullscreen = c.OverFullscreen
	raw.SoundEffects = c.Sound
	raw.Jingle = c.Sound
	// The single count becomes per-kind counts: distribute evenly, kinds
	// in front first (the scene normalizes to 0..3 per kind).
	raw.BuddyCounts = buddyCountSpread(c.BuddyCount)
	return raw
}

// buddyCountSpread distributes a total buddy count over the six kinds,
// rounding up the first kinds.
func buddyCountSpread(total int) []int {
	counts := make([]int, 6)
	if total <= 0 {
		return counts
	}
	base, extra := total/6, total%6
	for i := range counts {
		counts[i] = base
		if i < extra {
			counts[i]++
		}
	}
	return counts
}

// applySettings rebuilds the shared settings snapshot and hands it to
// every scene; the crew coordinator hears about it on its next tick.
func (a *App) applySettings() {
	a.settings = scene.NewSettings(sceneRawSettings(a.cfg))
	for _, o := range a.over {
		o.sc.Settings = a.settings
		o.sc.ApplySettings()
		o.sc.SyncFlakes()
		o.applyFlakeStyle()
	}
	if a.crew != nil {
		a.crew.SettleCrew()
		a.crew.ResetDeadlines()
	}
	a.syncSound()
}

// syncCrew keeps the coordinator's scene list in line with the overlays:
// every overlay's scene carries its monitor's frame in global X11
// coordinates for the neighbour logic.
func (a *App) syncCrew() {
	if a.crew == nil {
		return
	}
	scenes := make([]*scene.Scene, 0, len(a.over))
	for _, o := range a.over {
		fr := &scene.FrameRect{
			X: float64(o.info.X), Y: float64(o.info.Y),
			W: float64(o.info.Width), H: float64(o.info.Height),
		}
		if o.sc.Frame == nil ||
			o.sc.Frame.X != fr.X || o.sc.Frame.Y != fr.Y ||
			o.sc.Frame.W != fr.W || o.sc.Frame.H != fr.H {
			o.sc.Frame = fr
		}
		scenes = append(scenes, o.sc)
	}
	if len(scenes) != len(a.crew.Scenes) {
		a.crew.Scenes = scenes
		a.crew.SettleCrew()
		return
	}
	same := true
	for i := range scenes {
		if a.crew.Scenes[i] != scenes[i] {
			same = false
			break
		}
	}
	if !same {
		a.crew.Scenes = scenes
		a.crew.SettleCrew()
	}
}

// refreshDisplays matches the current monitor list against the selection
// and creates, resizes or removes overlays accordingly.
func (a *App) refreshDisplays() error {
	all, err := display.Enumerate(a.c)
	if err != nil {
		return err
	}
	sel, unmatched := a.sel.Match(all)
	for _, u := range unmatched {
		log.Printf("警告：没有与 %q 匹配的显示器（--list-displays 可以查看名称）", u)
	}
	// The settings window's display section shows the same list.
	mons := make([]tray.Monitor, len(all))
	for i, info := range all {
		mons[i] = tray.Monitor{
			Name: info.Name, Width: info.Width, Height: info.Height,
			Primary: info.Primary, Selected: sel[i],
		}
	}
	a.trayMu.Lock()
	a.trayMonitors = mons
	a.trayMu.Unlock()
	if noOverlay {
		// SNOWTALE_NO_OVERLAY: a test instance serves only the tray menu —
		// the live snow must not be doubled. Still flush so the RandR
		// watches and errors surface.
		return a.c.Flush()
	}
	// Overlays whose monitor disappeared or was deselected go away.
	kept := a.over[:0]
	for _, o := range a.over {
		if i := findInfo(all, o.info.Screen, o.info.Name); i >= 0 && sel[i] {
			kept = append(kept, o)
		} else {
			log.Printf("不再覆盖显示器 %s", o.info.Name)
			o.destroy()
		}
	}
	a.over = kept
	for i, info := range all {
		if !sel[i] {
			continue
		}
		o := findOverlay(a.over, info.Screen, info.Name)
		if o != nil {
			if err := o.resize(info); err != nil {
				log.Printf("调整显示器 %s 失败：%v", info.Name, err)
			}
			continue
		}
		o, err := a.newOverlay(info, a.seed+int64(i))
		if err != nil {
			log.Printf("无法在显示器 %s 上显示雪花：%v", info.Name, err)
			continue
		}
		a.over = append(a.over, o)
		o.report()
	}
	a.syncCrew()
	a.syncTray()
	if len(a.over) == 0 {
		if err := a.c.Flush(); err != nil {
			return err
		}
		return fmt.Errorf("没有可以选择的显示器。当前的显示器列表：\n%s", display.Describe(all, sel))
	}
	return a.c.Flush()
}

// rebuild recreates the overlays of one screen (or all with -1): the
// drawing mode changed with the compositor. The scene and everything it
// accumulated starts over; a mode switch is rare enough for that.
func (a *App) rebuild(screen int) {
	kept := a.over[:0]
	for _, o := range a.over {
		if screen >= 0 && o.info.Screen != screen {
			kept = append(kept, o)
			continue
		}
		info := o.info
		o.destroy()
		n, err := a.newOverlay(info, a.seed)
		if err != nil {
			log.Printf("无法在显示器 %s 上显示雪花：%v", o.info.Name, err)
			continue
		}
		kept = append(kept, n)
		n.report()
	}
	a.over = kept
	a.syncCrew()
	a.c.Flush()
}

// findOverlay returns the overlay for a monitor, matched by screen and name.
func findOverlay(over []*overlay, screen int, name string) *overlay {
	for _, o := range over {
		if o.info.Screen == screen && o.info.Name == name {
			return o
		}
	}
	return nil
}

// findInfo returns the index of a monitor in a list, matched by screen and
// name.
func findInfo(all []display.Info, screen int, name string) int {
	for i := range all {
		if all[i].Screen == screen && all[i].Name == name {
			return i
		}
	}
	return -1
}

// isOverlay reports whether a window belongs to us.
func (a *App) isOverlay(win uint32) bool {
	for _, o := range a.over {
		if o.win == win {
			return true
		}
	}
	return false
}

// isRoot reports whether a window is one of the screen roots.
func (a *App) isRoot(win uint32) bool {
	for i := range a.c.Setup.Screens {
		if a.c.Setup.Screens[i].Root == win {
			return true
		}
	}
	return false
}

// pollCompositor notices compositors that start or stop and switches the
// drawing mode: an ARGB window without a compositor would show black, so
// stopping the compositor puts the snow back onto the XShape path.
func (a *App) pollCompositor() {
	for i := range a.c.Setup.Screens {
		now := a.compositor(i)
		if now == a.comp[i] {
			continue
		}
		a.comp[i] = now
		log.Printf("屏幕 %d：%s", i, describeMode(a.argbOK[i], now))
		a.rebuild(i)
	}
}

// pollWindows inventories the visible top-level windows once per second and
// hands every overlay the part of the list that concerns its monitor. The
// scene uses it to pile snow on the windows and to hide its actors while a
// fullscreen window covers the monitor. Polling is fast enough for this:
// windows move far slower than the snow, and a one-second lag before a pile
// forms is invisible next to the time the pile itself takes to grow.
func (a *App) pollWindows() {
	screens := a.c.Setup.Screens
	if len(a.wins) != len(screens) {
		a.wins = make([][]winlist.Window, len(screens))
	}
	used := make([]bool, len(screens))
	for _, o := range a.over {
		if o.info.Screen < len(used) {
			used[o.info.Screen] = true
		}
	}
	for i := range screens {
		if !used[i] {
			a.wins[i] = nil
			continue
		}
		list, err := winlist.Poll(a.c, screens[i].Root)
		if err != nil {
			// The last inventory stays in place: a failing poll is a
			// passing problem far more often than a dying window manager.
			if a.opt.Verbose {
				log.Printf("读取屏幕 %d 的窗口列表失败：%v", i, err)
			}
			continue
		}
		a.wins[i] = list
	}
	for _, o := range a.over {
		mon := winlist.Rectangle{X: o.info.X, Y: o.info.Y, W: o.info.Width, H: o.info.Height}
		o.wins, o.fullscreen = distributeWindows(a.wins[o.info.Screen], mon, o.wins[:0])
		o.applyWindows()
	}
}

// applyWindows feeds the overlay's share of the window inventory into its
// scene and applies the fullscreen state: the scene hides its decorations
// under a fullscreen window, and the whole overlay hides unless the user
// asked for snow over fullscreen apps.
func (o *overlay) applyWindows() {
	infos := windowsToSceneInfo(o.wins, float64(o.info.X), float64(o.info.Y),
		float64(o.info.Width), float64(o.info.Height))
	o.sc.PollWindows(infos)
	o.sc.SetFullscreen(o.fullscreen)

	// A fullscreen window (video, game) gets no snow unless the user asked
	// for it — core.js _applyVisibility.
	hidden := o.fullscreen && !o.sc.Settings.ShowOverFullscreen
	if hidden == o.hidden {
		return
	}
	o.hidden = hidden
	if hidden {
		log.Printf("显示器 %s：有全屏窗口，暂停下雪", o.info.Name)
		o.clear()
	} else {
		log.Printf("显示器 %s：全屏窗口已关闭，继续下雪", o.info.Name)
	}
}

// windowsToSceneInfo converts the front-to-back inventory of one monitor
// into the scene's window list. Scene coordinates: x relative to the
// monitor, y up from its bottom edge; windows fully outside the monitor
// are dropped.
func windowsToSceneInfo(wins []winlist.Window, monX, monY, monW, monH float64) []scene.WindowInfo {
	infos := make([]scene.WindowInfo, 0, len(wins))
	for _, w := range wins {
		if !w.Onscreen {
			continue
		}
		minX := float64(w.X) - monX
		maxX := float64(w.X+w.W) - monX
		maxY := monH - (float64(w.Y) - monY)
		minY := monH - (float64(w.Y+w.H) - monY)
		if maxX <= 0 || minX >= monW || maxY <= 0 || minY >= monH {
			continue
		}
		infos = append(infos, scene.WindowInfo{
			ID:   int(w.XID),
			Rect: scene.WinRect{MinX: minX, MinY: minY, MaxX: maxX, MaxY: maxY},
		})
	}
	return infos
}

// distributeWindows selects the windows of a screen inventory that intersect
// the monitor, reusing dst; fullscreen is true when a fullscreen window
// covers the monitor completely.
func distributeWindows(list []winlist.Window, mon winlist.Rectangle, dst []winlist.Window) (out []winlist.Window, fullscreen bool) {
	out = dst
	for _, w := range list {
		if w.Rect().Overlaps(mon) {
			out = append(out, w)
		}
		if w.Fullscreen && w.Rect().Covers(mon) {
			fullscreen = true
		}
	}
	return out, fullscreen
}

// pollIdle pauses the snow while the user is away or the screen is locked.
func (a *App) pollIdle() {
	if !a.saverOK {
		return
	}
	info, err := a.c.SaverQueryInfo(a.c.Setup.Screens[0].Root)
	if err != nil {
		a.saverOK = false
		log.Printf("读取空闲时间失败，不再自动暂停：%v", err)
		return
	}
	idle := info.MsSinceUserInput >= uint32(a.cfg.IdleSeconds)*1000 || info.State == x11.SaverOn
	if idle == a.idle {
		return
	}
	a.idle = idle
	if idle {
		log.Printf("用户已空闲 %d 秒，暂停下雪（移动鼠标或按键后继续）", a.cfg.IdleSeconds)
		a.clearAll()
	} else {
		log.Printf("用户回来了，继续下雪")
	}
}

// raiseAll puts the overlays back on top when another window was stacked
// above them. A window that keeps taking the top is left alone for a while
// instead of fighting over it.
func (a *App) raiseAll() {
	now := time.Now()
	any := false
	for i := range a.c.Setup.Screens {
		children, err := a.c.QueryTree(a.c.Setup.Screens[i].Root)
		if err != nil || len(children) == 0 {
			continue
		}
		top := children[len(children)-1]
		if a.isOverlay(top) {
			continue
		}
		rs := &a.raise[i]
		if top == rs.top && now.Sub(rs.raised) < raiseBackoff {
			continue
		}
		mine := false
		for _, o := range a.over {
			if o.info.Screen == i {
				o.raise()
				mine = true
			}
		}
		if mine {
			rs.top, rs.raised = top, now
			any = true
		}
	}
	if any {
		a.c.Flush()
	}
}

// clearAll removes the snow from every display.
func (a *App) clearAll() {
	for _, o := range a.over {
		o.clear()
	}
	a.c.Flush()
}

// togglePause is SIGUSR1: snow on, snow off.
func (a *App) togglePause() {
	a.paused = !a.paused
	if a.paused {
		a.clearAll()
		log.Printf("已暂停（再发一次 SIGUSR1 继续）")
	} else {
		log.Printf("继续下雪")
	}
	a.syncTray()
}

// reload is SIGHUP: read the config file again and apply it.
func (a *App) reload() {
	cfg, _, err := config.Load(a.opt.ConfigPath)
	if err != nil {
		log.Printf("重新加载配置失败，继续使用原来的设置：%v", err)
		return
	}
	if a.opt.Apply != nil {
		a.opt.Apply(&cfg)
	}
	for _, n := range cfg.Normalize() {
		log.Printf("配置：%s", n)
	}
	transparencyChanged := cfg.Transparency != a.cfg.Transparency
	a.cfg = cfg
	a.sel = display.ParseSelector(strings.Join(cfg.Displays, ","))
	a.saverOK = cfg.IdleSeconds > 0
	if a.idle && !a.saverOK {
		a.idle = false
	}
	// The scenes live on: the settings snapshot is replaced underneath
	// them, the accumulated snow and the buddies stay.
	a.applySettings()
	if err := a.refreshDisplays(); err != nil {
		log.Printf("%v", err)
	}
	a.syncCrew()
	if transparencyChanged {
		a.rebuild(-1)
	}
	if a.cfg.Tray && a.tray == nil {
		a.startTray()
	} else if !a.cfg.Tray && a.tray != nil {
		a.tray.Close()
		a.tray = nil
	}
	a.syncTray()
	if a.panel != nil {
		// The window shows the same values the reload just applied.
		a.panel.Refresh()
	}
	log.Printf("配置已重新加载：%s", describeConfig(cfg))
}

// dumpState is SIGUSR2: one machine-readable line per monitor with the
// scene's state — buddy positions, drag state, pile totals. Tests and
// curious users read it from the log.
func (a *App) dumpState() {
	for _, o := range a.over {
		sc := o.sc
		buddies := ""
		for i, b := range sc.Buddies.List {
			if i > 0 {
				buddies += ","
			}
			buddies += fmt.Sprintf("#%d@%.1f,%.1f", b.Kind, b.X, b.Y)
		}
		if buddies == "" {
			buddies = "none"
		}
		log.Printf("状态 显示器 %s：屏幕 %d，全屏 %v，隐藏 %v，拖拽 %v，积雪 %.1f，雪球 %d，小伙伴 [%s]，雪花 %d",
			o.info.Name, o.info.Screen, o.fullscreen, o.hidden, o.dragging,
			sc.Ground.Total, sc.Balls.Count(), buddies, sc.Flakes.Count)
	}
}

// describeConfig renders the settings as one line for the log.
func describeConfig(c config.Config) string {
	displays := strings.Join(c.Displays, ",")
	if displays == "" {
		displays = "全部"
	}
	return fmt.Sprintf("显示器 %s，密度 %d，雪花大小 %.2f，风力 %.2f，帧率上限 %d，样式 %s，空闲 %d 秒后暂停，透明模式 %s",
		displays, c.Intensity, c.FlakeSize, c.Wind, c.FPS, styleName(c.Style), c.IdleSeconds, c.Transparency)
}

func styleName(style string) string {
	switch style {
	case config.StyleSoft:
		return "柔和"
	case config.StyleCrystal:
		return "晶体"
	}
	return "混合"
}

// shutdown takes the snow off the screen and frees everything.
func (a *App) shutdown() {
	a.stopSound()
	if a.panel != nil {
		a.panel.Close()
	}
	if a.tray != nil {
		a.tray.Close()
		a.tray = nil
	}
	for _, o := range a.over {
		o.clear()
	}
	a.c.Flush()
	for _, o := range a.over {
		o.destroy()
	}
	if a.tr != nil {
		a.tr.closeSHM()
	}
	a.c.Flush()
}

// loop is the main loop: it paces the frames and handles events, signals
// and periodic checks between them.
func (a *App) loop() error {
	sig := make(chan os.Signal, 5)
	signal.Notify(sig, syscall.SIGUSR1, syscall.SIGUSR2, syscall.SIGHUP, syscall.SIGINT, syscall.SIGTERM)
	defer signal.Stop(sig)
	dead := make(chan error, 1)
	a.c.OnClose = func(err error) {
		select {
		case dead <- err:
		default:
		}
	}

	base := time.Second / time.Duration(a.cfg.FPS) // configured frame interval
	fps := a.cfg.FPS                               // FPS that base was computed from
	interval := base                               // current frame interval (adapts to load)
	next := time.Now()                             // when the next frame is due
	last := next                                   // start of the previous frame
	wasActive := false
	poll := next.Add(pollEvery)
	var rrDue, raiseDue time.Time
	st := newStats(time.Now())
	timer := time.NewTimer(0)
	defer timer.Stop()

	for {
		now := time.Now()
		a.refreshTrayState()
		a.stepSound()
		if !now.Before(poll) {
			poll = now.Add(pollEvery)
			a.pollCompositor()
			a.pollIdle()
			a.pollWindows()
			if a.panel != nil {
				a.panel.Tick()
			}
		}
		if !rrDue.IsZero() && !now.Before(rrDue) {
			rrDue = time.Time{}
			if err := a.refreshDisplays(); err != nil {
				log.Printf("%v", err)
			}
		}
		if !raiseDue.IsZero() && !now.Before(raiseDue) {
			raiseDue = time.Time{}
			a.raiseAll()
		}

		// Draw a frame if one is due and the snow is running. In the
		// SNOWTALE_NO_OVERLAY test mode there is nothing to draw — the
		// loop only services signals, jobs and events.
		active := !a.paused && !a.idle && !noOverlay
		if active {
			if !wasActive {
				last, next = now, now
			}
			if !now.Before(next) {
				t0 := time.Now()
				if err := a.frame(t0.Sub(last).Seconds(), st, &rrDue, &raiseDue); err != nil {
					return err
				}
				last = t0
				if next = next.Add(interval); next.Before(t0) {
					// The machine is too busy for this frame rate.
					next = t0
					st.late++
				}
			}
			adapt(&interval, base, now, st)
		}
		wasActive = active

		// Sleep until the next frame or the next periodic check.
		wake := poll
		if active && next.Before(wake) {
			wake = next
		}
		if !rrDue.IsZero() && rrDue.Before(wake) {
			wake = rrDue
		}
		if !raiseDue.IsZero() && raiseDue.Before(wake) {
			wake = raiseDue
		}
		if d := wake.Sub(time.Now()); d > 0 {
			timer.Reset(d)
		} else {
			timer.Reset(0)
		}

		select {
		case err := <-dead:
			return err
		case s := <-sig:
			switch s {
			case syscall.SIGINT, syscall.SIGTERM:
				log.Printf("退出")
				return nil
			case syscall.SIGUSR1:
				a.togglePause()
				last = time.Now() // resume without a jump
			case syscall.SIGUSR2:
				a.dumpState()
			case syscall.SIGHUP:
				a.reload()
				// reload() may change FPS; the frame interval must follow it,
				// otherwise the new rate is logged but never used.
				if a.cfg.FPS != fps {
					fps = a.cfg.FPS
					base = time.Second / time.Duration(fps)
					interval = base
					st.clean = 0
				}
			}
		case job := <-a.jobs:
			job()
		case ev, ok := <-a.c.Events:
			if !ok {
				return a.c.Err()
			}
			a.onEvent(ev, &rrDue, &raiseDue)
		case <-timer.C:
		}
		if a.opt.Verbose && !time.Now().Before(st.next) {
			a.report(st)
		}
	}
}

// beginFrame selects the shared memory zone for the next frame. While the
// server is still reading the zone that comes next, the events it sends
// (including the completion we are waiting for) are processed here instead
// of in the main loop, which is blocked in this call.
func (a *App) beginFrame(rrDue, raiseDue *time.Time) {
	if a.tr.beginFrame() {
		return
	}
	deadline := time.Now().Add(completionTimeout)
	for !a.tr.pollBegin() {
		select {
		case ev, ok := <-a.c.Events:
			if !ok {
				return
			}
			a.onEvent(ev, rrDue, raiseDue)
		case <-time.After(time.Until(deadline)):
			a.tr.beginTimedOut()
			return
		}
	}
}

// frame advances the simulation of every display and pushes the result.
func (a *App) frame(dt float64, st *stats, rrDue, raiseDue *time.Time) error {
	t0 := time.Now()
	defer func() { st.cost += time.Since(t0) }()
	a.beginFrame(rrDue, raiseDue)
	if a.crew != nil {
		a.crew.Tick(dt)
	}
	if a.sched != nil {
		a.sched.Tick(dt)
	}
	for _, o := range a.over {
		if d := time.Duration(dt * float64(time.Second)); d > st.gap {
			st.gap = d
		}
		o.step(dt)
		if err := o.push(); err != nil {
			return err
		}
		st.rects += len(o.frame)
		st.flakes += o.sc.Flakes.Count
		if len(o.frame) == 0 {
			st.empty++
		}
	}
	st.frames++
	st.window++
	if err := a.tr.end(); err != nil {
		return err
	}
	return a.c.Flush()
}

// adapt lowers the frame rate when frames are consistently late and
// restores it when the machine has calmed down. It keeps its own counters
// (st.window, st.late, st.clean): they must survive the statistics lines,
// which clear their numbers every few seconds.
func adapt(interval *time.Duration, base time.Duration, now time.Time, st *stats) {
	if now.Before(st.adaptAt) {
		return
	}
	st.adaptAt = now.Add(adaptWindow)
	frames, late := st.window, st.late
	st.window, st.late = 0, 0
	if frames == 0 {
		return
	}
	limit := time.Second / minFrameRate
	// More than a quarter of the frames late: the machine is too busy for
	// this rate. Up to five percent late still counts as quiet, that is a
	// desktop with its usual hiccups.
	busy, quiet := late*4 > frames, late*20 <= frames
	switch {
	case busy && *interval < limit:
		n := *interval + *interval/4
		if n > limit {
			n = limit
		}
		*interval = n
		log.Printf("机器比较忙：帧率上限降为 %.0f", float64(time.Second)/float64(n))
	case quiet && *interval > base:
		if st.clean++; st.clean >= recoverWindows {
			// Up in the same steps as down, but only after a quiet spell.
			n := *interval - *interval/4
			if n < base {
				n = base
			}
			*interval = n
			st.clean = 0
			if n == base {
				log.Printf("负载恢复：帧率上限回到 %.0f", float64(time.Second)/float64(n))
			}
		}
	case !quiet:
		st.clean = 0
	}
}

// onEvent dispatches one X event.
func (a *App) onEvent(ev x11.Event, rrDue, raiseDue *time.Time) {
	if a.panel != nil && a.panel.HandleEvent(ev) {
		return
	}
	switch {
	case ev.Type == genericEvent:
		if ext, _, ok := ev.Generic(); ok && ext == a.rrBase {
			*rrDue = time.Now().Add(randrDebounce)
		}
	case ev.Type == a.rrBase: // RRScreenChangeNotify
		*rrDue = time.Now().Add(randrDebounce)
	case ev.Type == x11.MapNotify, ev.Type == x11.ConfigureNotify, ev.Type == x11.CirculateNotify:
		if a.isRoot(x11.EventWindow(ev.Data)) {
			a.scheduleRaise(raiseDue)
		}
	case ev.Type == x11.VisibilityNotify:
		if len(ev.Data) >= 13 && ev.Data[12] == visibilityFullyObscured && a.isOverlay(binary.LittleEndian.Uint32(ev.Data[8:])) {
			a.scheduleRaise(raiseDue)
		}
	case ev.Type == x11.ButtonPress, ev.Type == x11.ButtonRelease, ev.Type == x11.MotionNotify:
		win, x, y, _, _ := x11.ButtonEvent(ev.Data)
		o := a.overlayByWindow(win)
		if o == nil {
			return
		}
		switch ev.Type {
		case x11.ButtonPress:
			o.press(int(x), int(y))
		case x11.ButtonRelease:
			o.release(int(x), int(y))
		default:
			o.drag(int(x), int(y))
		}
	}
}

// overlayByWindow returns the overlay of a window id, if it is one.
func (a *App) overlayByWindow(win uint32) *overlay {
	for _, o := range a.over {
		if o.win == win {
			return o
		}
	}
	return nil
}

func (a *App) scheduleRaise(raiseDue *time.Time) {
	if raiseDue.IsZero() {
		*raiseDue = time.Now().Add(raiseDelay)
	}
}

// stats collects the numbers shown by --verbose.
type stats struct {
	frames, rects, flakes int
	empty                 int           // displays that drew nothing in a frame
	gap                   time.Duration // longest interval between two frames
	cost                  time.Duration
	next                  time.Time
	cpu                   time.Duration
	adaptAt               time.Time
	window, late          int // frames of the current adapt window, and those that ended late
	clean                 int // adapt windows in a row without a late frame
}

func newStats(now time.Time) *stats {
	return &stats{adaptAt: now.Add(adaptWindow), next: now.Add(statsEvery), cpu: processCPU()}
}

// report prints one statistics line and starts a new period.
func (a *App) report(s *stats) {
	now := time.Now()
	secs := now.Sub(s.next).Seconds() + statsEvery.Seconds()
	cpu := processCPU()
	fps, ms := 0.0, 0.0
	if s.frames > 0 {
		fps = float64(s.frames) / secs
		ms = float64(s.cost.Microseconds()) / 1000 / float64(s.frames)
	}
	load := float64(cpu-s.cpu) / (secs * float64(time.Second))
	line := "统计：%.1f 帧/秒，每帧 %.2f ms，最长帧间隔 %.0f ms，进程 CPU %.1f%%，每帧 %d 片雪花 / %d 个矩形，空帧 %d，X 错误 %d，丢弃事件 %d"
	args := []any{fps, ms, float64(s.gap.Microseconds()) / 1000, load * 100,
		s.flakes / maxInt(s.frames, 1), s.rects / maxInt(s.frames, 1), s.empty, a.errCount, a.c.DroppedEvents()}
	if a.tr.enabled {
		shm, sock := a.tr.stats()
		line += "，回执超时 %d 次，回执最慢 %.0f ms，矩形累计 共享内存 %d / socket %d"
		args = append(args, a.tr.timeouts, float64(a.tr.slowest.Microseconds())/1000,
			shm, sock)
	}
	log.Printf(line, args...)
	profReport(s.frames)
	s.startPeriod(now, cpu)
}

// startPeriod begins a new statistics period. Only the numbers of the
// period go back to zero; adapt() keeps its bookkeeping, otherwise a
// frame rate that was lowered while the machine was busy would never
// come back up.
func (s *stats) startPeriod(now time.Time, cpu time.Duration) {
	s.frames, s.rects, s.flakes, s.empty = 0, 0, 0, 0
	s.gap, s.cost = 0, 0
	s.next, s.cpu = now.Add(statsEvery), cpu
}

func maxInt(a, b int) int {
	if a > b {
		return a
	}
	return b
}

// processCPU returns the CPU time this process has used.
func processCPU() time.Duration {
	var ru syscall.Rusage
	if err := syscall.Getrusage(syscall.RUSAGE_SELF, &ru); err != nil {
		return 0
	}
	return time.Duration(ru.Utime.Sec)*time.Second + time.Duration(ru.Utime.Usec)*time.Microsecond +
		time.Duration(ru.Stime.Sec)*time.Second + time.Duration(ru.Stime.Usec)*time.Microsecond
}
