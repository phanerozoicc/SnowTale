package tray

import (
	"fmt"
	"log"
	"os"
	"path/filepath"
	"sync"
	"syscall"
	"time"

	"github.com/godbus/dbus/v5"
	"github.com/godbus/dbus/v5/introspect"
	"github.com/zeyu-snowtale/SnowTale/linux/x11/internal/config"
)

// Actions are the immediate, in-process effects the menu can trigger. The
// app hands them in at startup; each runs on the app's main loop because
// the scenes are not thread-safe. Nil means the item silently does
// nothing (tests build a Tray without an app behind it).
type Actions struct {
	// SweepNow starts a snow plow run on every display right away.
	SweepNow func()
	// ShakeItOff releases every window pile as falling clumps, once.
	ShakeItOff func()
	// SnowBurst throws a burst of extra flakes into the sky.
	SnowBurst func()
	// BuildSnowman builds one three-tier snowman on the ground snow.
	BuildSnowman func()
}

// Tray is the StatusNotifierItem of one running snowtale instance.
type Tray struct {
	configPath string
	stateFn    func() State
	actions    Actions

	conn *dbus.Conn
	name string
	sni  *sniObject
	menu *menu

	actionMu sync.Mutex // serializes config write + SIGHUP sequences

	syncCh       chan struct{} // non-blocking wake-up after a menu click
	iconMu       sync.Mutex
	iconWasDim   bool
	iconSyncDone bool
}

// New connects to the session bus, exports the item and its menu and
// registers with the StatusNotifierWatcher. stateFn must be safe to call
// from any goroutine; the app keeps it a cheap read of a mutex-protected
// snapshot. A missing session bus or watcher is not fatal to the caller:
// New returns an error and the app simply runs without a tray.
func New(configPath string, stateFn func() State, actions Actions) (*Tray, error) {
	// NoAutoStartup: a machine without a session bus should not have the
	// app spawn dbus-launch just for a tray icon; the snow matters, not
	// the menu.
	conn, err := dbus.SessionBusPrivateNoAutoStartup()
	if err != nil {
		return nil, fmt.Errorf("无法连接会话总线：%w", err)
	}
	if err := conn.Auth(nil); err != nil {
		conn.Close()
		return nil, fmt.Errorf("会话总线认证失败：%w", err)
	}
	if err := conn.Hello(); err != nil {
		conn.Close()
		return nil, fmt.Errorf("会话总线握手失败：%w", err)
	}
	t := &Tray{
		configPath: configPath,
		stateFn:    stateFn,
		actions:    actions,
		conn:       conn,
		syncCh:     make(chan struct{}, 1),
	}
	if err := t.export(); err != nil {
		conn.Close()
		return nil, err
	}
	t.register()
	t.watchWatcher()
	go t.syncLoop()
	return t, nil
}

func (t *Tray) state() State {
	if t.stateFn == nil {
		return State{}
	}
	return t.stateFn()
}

// serviceName is the well-known name the item owns, per the spec.
func serviceName() string {
	return fmt.Sprintf("org.kde.StatusNotifierItem-%d-1", os.Getpid())
}

// export puts the two objects and the name on the bus.
func (t *Tray) export() error {
	t.name = serviceName()
	reply, err := t.conn.RequestName(t.name, dbus.NameFlagDoNotQueue)
	if err != nil {
		return fmt.Errorf("无法请求总线名称 %s：%w", t.name, err)
	}
	if reply != dbus.RequestNameReplyPrimaryOwner {
		return fmt.Errorf("总线名称 %s 已被占用", t.name)
	}

	t.sni = newSNI(t)
	if err := t.conn.Export(t.sni, "/StatusNotifierItem", "org.kde.StatusNotifierItem"); err != nil {
		return fmt.Errorf("导出 StatusNotifierItem 失败：%w", err)
	}
	t.menu = newMenu(t)
	if err := t.conn.ExportAll(t.menu, "/MenuBar", "com.canonical.dbusmenu"); err != nil {
		return fmt.Errorf("导出 dbusmenu 失败：%w", err)
	}

	if err := t.conn.Export(t.sni, "/StatusNotifierItem", "org.freedesktop.DBus.Properties"); err != nil {
		return fmt.Errorf("导出 SNI 属性接口失败：%w", err)
	}
	if err := t.conn.Export(dbusmenuProps{}, "/MenuBar", "org.freedesktop.DBus.Properties"); err != nil {
		return fmt.Errorf("导出 dbusmenu 属性接口失败：%w", err)
	}
	if err := t.conn.Export(
		introspect.NewIntrospectable(t.sniNode()),
		"/StatusNotifierItem", "org.freedesktop.DBus.Introspectable"); err != nil {
		return err
	}
	if err := t.conn.Export(
		introspect.NewIntrospectable(t.menuNode()),
		"/MenuBar", "org.freedesktop.DBus.Introspectable"); err != nil {
		return err
	}
	return nil
}

// register hands the item's service name to the watcher. A missing watcher
// is not an error: the NameOwnerChanged listener registers as soon as one
// shows up.
func (t *Tray) register() {
	obj := t.conn.Object("org.kde.StatusNotifierWatcher", "/StatusNotifierWatcher")
	call := obj.Call("org.kde.StatusNotifierWatcher.RegisterStatusNotifierItem", 0, t.name)
	if call.Err != nil {
		log.Printf("托盘：StatusNotifierWatcher 未在运行（%v），等它出现后自动注册", call.Err)
		return
	}
	log.Printf("托盘：已注册到 StatusNotifierWatcher（%s）", t.name)
}

// watchWatcher listens for the watcher coming or going and re-registers:
// the GNOME shell restarts its watcher when the shell itself restarts, and
// the registration does not survive that.
func (t *Tray) watchWatcher() {
	if err := t.conn.BusObject().Call(
		"org.freedesktop.DBus.AddMatch", 0,
		"type='signal',sender='org.freedesktop.DBus',interface='org.freedesktop.DBus',member='NameOwnerChanged',arg0='org.kde.StatusNotifierWatcher'",
	).Err; err != nil {
		log.Printf("托盘：无法监听 StatusNotifierWatcher 的变动：%v", err)
		return
	}
	ch := make(chan *dbus.Signal, 8)
	t.conn.Signal(ch)
	go func() {
		for sig := range ch {
			if sig.Name != "org.freedesktop.DBus.NameOwnerChanged" || len(sig.Body) != 3 {
				continue
			}
			name, _ := sig.Body[0].(string)
			if name != "org.kde.StatusNotifierWatcher" {
				continue
			}
			newOwner, _ := sig.Body[2].(string)
			if newOwner != "" {
				log.Printf("托盘：StatusNotifierWatcher 出现，重新注册")
				t.register()
			}
		}
	}()
}

// Close releases the bus name and the connection.
func (t *Tray) Close() {
	t.conn.Close()
}

// --- emission of updates ---

// Sync re-reads the app state and emits layout/property updates for what
// changed. The app calls it after every state change (pause toggles, config
// reloads) and about once a second while it runs.
func (t *Tray) Sync() {
	t.menu.sync()
	t.syncIcon()
}

// syncIcon emits the SNI property changes that come with a pause toggle:
// the dimmed icon set and NewIcon for the hosts that listen to the legacy
// signals rather than PropertiesChanged.
func (t *Tray) syncIcon() {
	dim := t.state().Paused
	t.iconMu.Lock()
	if t.iconSyncDone && dim == t.iconWasDim {
		t.iconMu.Unlock()
		return
	}
	t.iconSyncDone = true
	t.iconWasDim = dim
	t.iconMu.Unlock()
	props := map[string]dbus.Variant{
		"IconPixmap": t.sni.props()["IconPixmap"],
	}
	t.conn.Emit("/StatusNotifierItem", "org.freedesktop.DBus.Properties.PropertiesChanged",
		"org.kde.StatusNotifierItem", props, []string{})
	t.conn.Emit("/StatusNotifierItem", "org.kde.StatusNotifierItem.NewIcon")
}

// syncSoon schedules a Sync without blocking a dbus handler: the action an
// item click ran may take a moment to land (config write + SIGHUP), so the
// loop waits a little before re-reading.
func (t *Tray) syncSoon() {
	select {
	case t.syncCh <- struct{}{}:
	default:
	}
}

func (t *Tray) syncLoop() {
	for {
		if _, ok := <-t.syncCh; !ok {
			return
		}
		// Give the action a moment: config writes are quick, but the
		// SIGHUP-driven reload that applies them runs in the main loop.
		timer := time.NewTimer(150 * time.Millisecond)
		select {
		case <-timer.C:
		case <-t.conn.Context().Done():
			timer.Stop()
			return
		}
		t.menu.sync()
		t.syncIcon()
	}
}

// refreshStatsOnly updates the stats counters' labels in place and emits
// ItemsPropertiesUpdated for them; used when the menu is about to open.
func (t *Tray) refreshStatsOnly() {
	structural, stats := t.menu.rebuildAndDiff(t.state())
	t.emitUpdates(structural, stats)
}

// emitUpdates sends LayoutUpdated and ItemsPropertiesUpdated as needed.
func (t *Tray) emitUpdates(structural bool, stats []int32) {
	if structural {
		t.menu.mu.Lock()
		t.menu.revision++
		rev := t.menu.revision
		t.menu.mu.Unlock()
		t.conn.Emit("/MenuBar", "com.canonical.dbusmenu.LayoutUpdated", rev, int32(0))
	}
	// ItemsPropertiesUpdated carries a(ia{sv}) as: one array holding every
	// updated item. Emitting it once per item as an array of VARIANTS of
	// tuples (the natural mistake) breaks the host's unpacking — GNOME's
	// appindicator extension logs "JS ERROR: TypeError: (destructured
	// parameter) is not iterable" and drops the menu entirely.
	updated := []itemProps{}
	for _, id := range stats {
		n := t.menu.find(id)
		if n == nil {
			continue
		}
		props := map[string]dbus.Variant{}
		for k, pv := range n.props {
			props[k] = pv
		}
		updated = append(updated, itemProps{id, props})
	}
	if len(updated) > 0 {
		// removed is a(is) — (item id, property names) tuples, NOT as.
		// (The appindicator shell destructures each entry as a tuple.)
		type removedProps struct {
			ID    int32
			Names []string
		}
		removed := []removedProps{}
		t.conn.Emit("/MenuBar", "com.canonical.dbusmenu.ItemsPropertiesUpdated", updated, removed)
	}
}

// --- menu actions ---

// signal sends sig to this very process: the running loop already turns
// SIGUSR1 into a pause toggle, SIGHUP into a config reload and SIGTERM
// into a clean shutdown, so the tray rides on the same mechanism.
func signal(sig syscall.Signal) {
	p, err := os.FindProcess(os.Getpid())
	if err != nil {
		return
	}
	p.Signal(sig)
}

func (t *Tray) togglePause() {
	signal(syscall.SIGUSR1)
}

func (t *Tray) quit() {
	signal(syscall.SIGTERM)
}

// editConfig applies one change to the config file and makes the app pick
// it up: write first (the reload reads the file), then SIGHUP. Edits are
// serialized because two clicks in quick succession would otherwise race
// the read-modify-write.
func (t *Tray) editConfig(change func(*config.Config)) {
	t.actionMu.Lock()
	defer t.actionMu.Unlock()
	cfg, _, err := config.Load(t.configPath)
	if err != nil {
		log.Printf("托盘：读取配置失败，菜单改动没有保存：%v", err)
		return
	}
	change(&cfg)
	cfg.Normalize()
	if err := config.Save(t.configPath, cfg); err != nil {
		log.Printf("托盘：保存配置失败：%v", err)
		return
	}
	signal(syscall.SIGHUP)
}

func (t *Tray) setIntensity(v int) {
	t.editConfig(func(c *config.Config) { c.Intensity = v })
}

func (t *Tray) setFPS(v int) {
	t.editConfig(func(c *config.Config) { c.FPS = v })
}

func (t *Tray) setFlakeSize(v float64) {
	t.editConfig(func(c *config.Config) { c.FlakeSize = v })
}

func (t *Tray) setWind(v float64) {
	t.editConfig(func(c *config.Config) { c.Wind = v })
}

func (t *Tray) toggleSnowOnWindows() {
	t.editConfig(func(c *config.Config) { c.SnowOnWindows = !c.SnowOnWindows })
}

func (t *Tray) toggleAutoPlow() {
	t.editConfig(func(c *config.Config) { c.AutoPlow = !c.AutoPlow })
}

func (t *Tray) toggleSnowballs() {
	t.editConfig(func(c *config.Config) { c.Snowballs = !c.Snowballs })
}

func (t *Tray) toggleGarlands() {
	t.editConfig(func(c *config.Config) { c.Garlands = !c.Garlands })
}

func (t *Tray) toggleTrees() {
	t.editConfig(func(c *config.Config) { c.Trees = !c.Trees })
}

func (t *Tray) toggleSanta() {
	t.editConfig(func(c *config.Config) { c.Santa = !c.Santa })
}

func (t *Tray) setSantaInterval(v int) {
	t.editConfig(func(c *config.Config) { c.SantaInterval = v })
}

func (t *Tray) setSweepInterval(v int) {
	t.editConfig(func(c *config.Config) { c.SweepInterval = v })
}

// setBuddyCount picks how many buddies walk the monitor; 关 (0) also turns
// the master switch off, any positive count turns it back on.
func (t *Tray) setBuddyCount(n int) {
	t.editConfig(func(c *config.Config) {
		c.BuddyCount = n
		c.Buddies = n > 0
	})
}

func (t *Tray) setVisiting(enabled bool, pace int) {
	t.editConfig(func(c *config.Config) {
		c.BuddyVisiting = enabled
		c.BuddyVisitPace = pace
	})
}

func (t *Tray) setIdleSeconds(v int) {
	t.editConfig(func(c *config.Config) { c.IdleSeconds = v })
}

func (t *Tray) toggleOverFullscreen() {
	t.editConfig(func(c *config.Config) { c.OverFullscreen = !c.OverFullscreen })
}

func (t *Tray) toggleSaveBattery() {
	t.editConfig(func(c *config.Config) { c.SaveBattery = !c.SaveBattery })
}

func (t *Tray) setPlowStyle(v int) {
	t.editConfig(func(c *config.Config) { c.PlowStyle = v })
}

func (t *Tray) setPlowSpeed(v float64) {
	t.editConfig(func(c *config.Config) { c.PlowSpeed = v })
}

// --- immediate scene actions ---

func (t *Tray) sweepNow() {
	if t.actions.SweepNow != nil {
		t.actions.SweepNow()
	}
}

func (t *Tray) shakeItOff() {
	if t.actions.ShakeItOff != nil {
		t.actions.ShakeItOff()
	}
}

func (t *Tray) snowBurst() {
	if t.actions.SnowBurst != nil {
		t.actions.SnowBurst()
	}
}

func (t *Tray) buildSnowman() {
	if t.actions.BuildSnowman != nil {
		t.actions.BuildSnowman()
	}
}

// --- autostart ---

// autostartPath is the freedesktop autostart entry of this binary.
func autostartPath() string {
	dir := os.Getenv("XDG_CONFIG_HOME")
	if dir == "" {
		home, err := os.UserHomeDir()
		if err != nil || home == "" {
			return ""
		}
		dir = filepath.Join(home, ".config")
	}
	return filepath.Join(dir, "autostart", "snowtale.desktop")
}

// autostartEnabled reports whether the entry exists; the menu reads it live
// so a file the user removed by hand shows up as off.
func autostartEnabled() bool {
	p := autostartPath()
	if p == "" {
		return false
	}
	_, err := os.Stat(p)
	return err == nil
}

// toggleAutostart writes or removes the autostart entry. It does not touch
// the config file: the entry existing IS the setting.
func (t *Tray) toggleAutostart() {
	p := autostartPath()
	if p == "" {
		return
	}
	t.actionMu.Lock()
	defer t.actionMu.Unlock()
	if autostartEnabled() {
		if err := os.Remove(p); err != nil {
			log.Printf("无法删除开机自启项：%v", err)
		} else {
			log.Printf("开机自启已关闭")
		}
		return
	}
	exe, err := os.Executable()
	if err != nil {
		log.Printf("无法确定程序路径，开机自启未开启：%v", err)
		return
	}
	if err := os.MkdirAll(filepath.Dir(p), 0o755); err != nil {
		log.Printf("无法创建 autostart 目录：%v", err)
		return
	}
	content := "[Desktop Entry]\n" +
		"Type=Application\n" +
		"Name=SnowTale\n" +
		"Comment=Falling snow over the desktop\n" +
		"Exec=" + exe + "\n" +
		"Icon=snowtale\n" +
		"Terminal=false\n" +
		"X-GNOME-Autostart-enabled=true\n"
	if err := os.WriteFile(p, []byte(content), 0o644); err != nil {
		log.Printf("无法写入开机自启项：%v", err)
		return
	}
	log.Printf("开机自启已开启：%s", p)
}

func (t *Tray) selectAllDisplays() {
	t.editConfig(func(c *config.Config) { c.Displays = []string{} })
}

// toggleDisplay adds or removes one monitor from the selection. The raw
// config value can mix names, indices and the word "all", but once the user
// picks monitors by clicking, the explicit name list replaces it. Removing
// the last selected monitor is refused: an empty list means "all", which
// is the opposite of what the click asked for.
func (t *Tray) toggleDisplay(name string) {
	st := t.state()
	if len(st.Monitors) == 0 {
		return
	}
	selected := map[string]bool{}
	if len(st.Displays) == 0 {
		for _, m := range st.Monitors {
			selected[m.Name] = true
		}
	} else {
		for _, m := range st.Monitors {
			selected[m.Name] = m.Selected
		}
		// Selection entries that match nothing (indices, unplugged
		// monitors) stay as they are — dropping them would silently
		// rewrite the user's file.
	}
	now := !selected[name]
	if !now {
		count := 0
		for _, on := range selected {
			if on {
				count++
			}
		}
		if count <= 1 {
			log.Printf("托盘：至少保留一个显示器下雪")
			return
		}
	}
	selected[name] = now

	list := []string{}
	for _, m := range st.Monitors {
		if selected[m.Name] {
			list = append(list, m.Name)
		}
	}
	if len(list) == len(st.Monitors) {
		list = []string{} // everything selected is spelled "all"
	}
	t.editConfig(func(c *config.Config) { c.Displays = append([]string{}, list...) })
}

// --- StatusNotifierItem object ---

type sniObject struct {
	tray *Tray
}

func newSNI(t *Tray) *sniObject { return &sniObject{tray: t} }

func (s *sniObject) Activate(x, y int32) *dbus.Error          { return nil }
func (s *sniObject) SecondaryActivate(x, y int32) *dbus.Error { return nil }
func (s *sniObject) ContextMenu(x, y int32) *dbus.Error       { return nil }
func (s *sniObject) Scroll(delta int32, orientation string) *dbus.Error {
	return nil
}
func (s *sniObject) ProvideXdgActivationToken(token string) *dbus.Error { return nil }

// props renders the current property set of org.kde.StatusNotifierItem.
// The paused state dims the icon; everything else is constant.
func (s *sniObject) props() map[string]dbus.Variant {
	st := s.tray.state()
	icons := normalIcon
	if st.Paused {
		icons = dimIcon
	}
	pixmaps := make([]Pixmap, len(icons))
	copy(pixmaps, icons)
	return map[string]dbus.Variant{
		"Category":            dbus.MakeVariant("ApplicationStatus"),
		"Id":                  dbus.MakeVariant("snowtale"),
		"Title":               dbus.MakeVariant("SnowTale"),
		"Status":              dbus.MakeVariant(sniStatus(st)),
		"WindowId":            dbus.MakeVariant(int32(0)),
		"IconName":            dbus.MakeVariant(""),
		"IconPixmap":          dbus.MakeVariant(pixmaps),
		"OverlayIconName":     dbus.MakeVariant(""),
		"OverlayIconPixmap":   dbus.MakeVariant([]Pixmap{}),
		"AttentionIconName":   dbus.MakeVariant(""),
		"AttentionIconPixmap": dbus.MakeVariant([]Pixmap{}),
		"AttentionMovieName":  dbus.MakeVariant(""),
		"IconThemePath":       dbus.MakeVariant(""),
		"Menu":                dbus.MakeVariant(dbus.ObjectPath("/MenuBar")),
		"ItemIsMenu":          dbus.MakeVariant(true),
		"ToolTip": dbus.MakeVariant(struct {
			IconName string
			Pixmaps  []Pixmap
			Title    string
			SubTitle string
		}{"snowtale", []Pixmap{}, "SnowTale", tooltipSub(st)}),
	}
}

// sniStatus maps the pause state onto Status. The spec suggests Passive for
// an item that wants no attention, but the ubuntu-appindicators extension
// hides Passive items outright (appIndicator.js / indicatorStatusIcon.js
// keep them invisible), which would leave the user without any way to
// unpause. The item therefore always reports Active and only the icon dims.
func sniStatus(st State) string {
	return "Active"
}

func tooltipSub(st State) string {
	if st.Paused {
		return "已暂停"
	}
	return "正在下雪"
}

// Get implements org.freedesktop.DBus.Properties.Get for the SNI interface.
func (s *sniObject) Get(iface, property string) (dbus.Variant, *dbus.Error) {
	if iface != "org.kde.StatusNotifierItem" {
		return dbus.Variant{}, dbus.MakeFailedError(errIface(iface))
	}
	pv, ok := s.props()[property]
	if !ok {
		return dbus.Variant{}, dbus.MakeFailedError(errProp(property))
	}
	return pv, nil
}

// GetAll implements org.freedesktop.DBus.Properties.GetAll.
func (s *sniObject) GetAll(iface string) (map[string]dbus.Variant, *dbus.Error) {
	if iface != "org.kde.StatusNotifierItem" {
		return nil, dbus.MakeFailedError(errIface(iface))
	}
	return s.props(), nil
}

// Set implements org.freedesktop.DBus.Properties.Set: everything is read-only.
func (s *sniObject) Set(iface, property string, v dbus.Variant) *dbus.Error {
	return dbus.MakeFailedError(errReadOnly(property))
}

type propError string

func (e propError) Error() string { return string(e) }

func errIface(iface string) error { return propError("unknown interface " + iface) }
func errProp(p string) error      { return propError("unknown property " + p) }
func errReadOnly(p string) error  { return propError("property " + p + " is read-only") }

// menuProps renders the com.canonical.dbusmenu property set.
func menuProps() map[string]dbus.Variant {
	return map[string]dbus.Variant{
		"Version":       dbus.MakeVariant(uint32(3)),
		"TextDirection": dbus.MakeVariant("ltr"),
		"Status":        dbus.MakeVariant("normal"),
		"IconThemePath": dbus.MakeVariant([]string{}),
	}
}

// dbusmenuProps is the Properties implementation for the menu object.
type dbusmenuProps struct{}

func (dbusmenuProps) Get(iface, property string) (dbus.Variant, *dbus.Error) {
	if iface != "com.canonical.dbusmenu" {
		return dbus.Variant{}, dbus.MakeFailedError(errIface(iface))
	}
	pv, ok := menuProps()[property]
	if !ok {
		return dbus.Variant{}, dbus.MakeFailedError(errProp(property))
	}
	return pv, nil
}

func (dbusmenuProps) GetAll(iface string) (map[string]dbus.Variant, *dbus.Error) {
	if iface != "com.canonical.dbusmenu" {
		return nil, dbus.MakeFailedError(errIface(iface))
	}
	return menuProps(), nil
}

func (dbusmenuProps) Set(iface, property string, v dbus.Variant) *dbus.Error {
	return dbus.MakeFailedError(errReadOnly(property))
}

// --- introspection ---

// sniNode is the introspection XML of /StatusNotifierItem. The methods come
// from reflect-driven introspect.Methods; the properties are spelled out so
// their types match the spec exactly.
func (t *Tray) sniNode() *introspect.Node {
	iface := introspect.Interface{
		Name:    "org.kde.StatusNotifierItem",
		Methods: introspect.Methods(t.sni),
	}
	skip := map[string]bool{"Get": true, "GetAll": true, "Set": true}
	filtered := iface.Methods[:0]
	for _, m := range iface.Methods {
		if !skip[m.Name] {
			filtered = append(filtered, m)
		}
	}
	iface.Methods = filtered
	for _, sig := range []struct {
		name, typ string
	}{
		{"NewIcon", ""},
		{"NewAttentionIcon", ""},
		{"NewOverlayIcon", ""},
		{"NewStatus", "s"},
		{"NewTitle", ""},
		{"NewToolTip", ""},
	} {
		s := introspect.Signal{Name: sig.name}
		if sig.typ != "" {
			s.Args = []introspect.Arg{{Name: "status", Type: sig.typ, Direction: "out"}}
		}
		iface.Signals = append(iface.Signals, s)
	}
	propTypes := map[string]string{
		"Category": "s", "Id": "s", "Title": "s", "Status": "s", "WindowId": "i",
		"IconName": "s", "IconPixmap": "a(iiay)", "OverlayIconName": "s",
		"OverlayIconPixmap": "a(iiay)", "AttentionIconName": "s",
		"AttentionIconPixmap": "a(iiay)", "AttentionMovieName": "s",
		"IconThemePath": "s", "Menu": "o", "ItemIsMenu": "b", "ToolTip": "(sa(iiay)ss)",
	}
	for name, typ := range propTypes {
		iface.Properties = append(iface.Properties, introspect.Property{
			Name:   name,
			Type:   typ,
			Access: "read",
			Annotations: []introspect.Annotation{{
				Name:  "org.freedesktop.DBus.Property.EmitsChangedSignal",
				Value: "true",
			}},
		})
	}
	propsIface := introspect.Interface{
		Name:    "org.freedesktop.DBus.Properties",
		Methods: introspect.Methods(t.sni),
	}
	kept := propsIface.Methods[:0]
	for _, m := range propsIface.Methods {
		if skip[m.Name] {
			kept = append(kept, m)
		}
	}
	propsIface.Methods = kept
	propsIface.Signals = []introspect.Signal{{
		Name: "PropertiesChanged",
		Args: []introspect.Arg{
			{Name: "interface", Type: "s", Direction: "out"},
			{Name: "changed_properties", Type: "a{sv}", Direction: "out"},
			{Name: "invalidated_properties", Type: "as", Direction: "out"},
		},
	}}
	return &introspect.Node{
		Name:       "/StatusNotifierItem",
		Interfaces: []introspect.Interface{iface, propsIface},
	}
}

// menuNode is the introspection XML of /MenuBar.
func (t *Tray) menuNode() *introspect.Node {
	iface := introspect.Interface{
		Name:    "com.canonical.dbusmenu",
		Methods: introspect.Methods(t.menu),
	}
	iface.Signals = []introspect.Signal{
		{
			Name: "ItemsPropertiesUpdated",
			Args: []introspect.Arg{
				{Name: "updatedProps", Type: "a(ia{sv})", Direction: "out"},
				{Name: "removedProps", Type: "a(ia{sv})", Direction: "out"},
			},
		},
		{
			Name: "LayoutUpdated",
			Args: []introspect.Arg{
				{Name: "revision", Type: "u", Direction: "out"},
				{Name: "parent", Type: "i", Direction: "out"},
			},
		},
	}
	for name, typ := range map[string]string{
		"Version": "u", "TextDirection": "s", "Status": "s", "IconThemePath": "as",
	} {
		iface.Properties = append(iface.Properties, introspect.Property{
			Name:   name,
			Type:   typ,
			Access: "read",
			Annotations: []introspect.Annotation{{
				Name:  "org.freedesktop.DBus.Property.EmitsChangedSignal",
				Value: "true",
			}},
		})
	}
	propsIface := introspect.Interface{
		Name:    "org.freedesktop.DBus.Properties",
		Methods: introspect.Methods(dbusmenuProps{}),
	}
	propsIface.Signals = []introspect.Signal{{
		Name: "PropertiesChanged",
		Args: []introspect.Arg{
			{Name: "interface", Type: "s", Direction: "out"},
			{Name: "changed_properties", Type: "a{sv}", Direction: "out"},
			{Name: "invalidated_properties", Type: "as", Direction: "out"},
		},
	}}
	return &introspect.Node{
		Name:       "/MenuBar",
		Interfaces: []introspect.Interface{iface, propsIface},
	}
}
