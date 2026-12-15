package tray

import (
	"strings"
	"sync"

	"github.com/godbus/dbus/v5"
	"github.com/zeyu-snowtale/SnowTale/linux/x11/internal/config"
)

// Menu item ids. They are stable so that ItemsPropertiesUpdated can name
// exactly one of them, and so a host that caches layouts keeps working.
const (
	idPause       = 1
	idDensity     = 10
	idDensitySub  = 11 // first of four radio items: light, normal, heavy, blizzard
	idDisplays    = 20
	idDisplaysSub = 21 // first of the per-monitor items, then 全部, then items per monitor
	idFPS         = 40
	idFPSSub      = 41 // first of two radio items: 30, 60
	idSepStats    = 50
	idStatsHead   = 51
	idStatFlakes  = 52
	idStatSnowmen = 53
	idStatPlows   = 54
	idSepQuit     = 60
	idQuit        = 70
)

// intensityPresets are the density radio items in menu order, matched
// against the config presets.
var intensityPresets = []struct {
	label string
	value int
}{
	{"小", config.Presets["light"]},
	{"中", config.Presets["normal"]},
	{"大", config.Presets["heavy"]},
	{"暴雪", config.Presets["blizzard"]},
}

// Monitor is one connected display as the menu needs it.
type Monitor struct {
	Name     string
	Width    int
	Height   int
	Primary  bool
	Selected bool
}

// State is everything the menu shows, taken from the running app. The app
// refreshes it about once a second and after every tray action.
type State struct {
	Paused        bool
	Intensity     int
	FPS           int
	Displays      []string // the raw config selection; empty means "all"
	Monitors      []Monitor
	FlakesToday   int
	SnowmenBuilt  int
	PlowTrips     int
	MonitorsKnown bool
}

// layoutNode is one dbusmenu item as the spec's wire format: (ia{sv}av),
// children handed over as variants of the same shape recursively.
type layoutNode struct {
	ID       int32
	Props    map[string]dbus.Variant
	Children []dbus.Variant
}

// eventTuple is the input of the dbusmenu v4 EventGroup: (isvu).
type eventTuple struct {
	ID        int32
	EventID   string
	Data      dbus.Variant
	Timestamp uint32
}

// menu implements com.canonical.dbusmenu on /MenuBar.
type menu struct {
	tray *Tray

	mu       sync.Mutex
	revision uint32
	root     *node
	sig      string // structural fingerprint of root, for change detection
	statsSig string // fingerprint of the stats labels only
}

// node is the internal, mutable menu tree; layoutNode is its wire form.
type node struct {
	id       int32
	props    map[string]dbus.Variant
	children []*node
	action   func()
}

// newMenu returns the menu object with its first (empty) layout.
func newMenu(t *Tray) *menu {
	m := &menu{tray: t, revision: 1}
	m.rebuild(t.state())
	return m
}

// escLabel escapes a menu label: a literal underscore is a mnemonic marker
// in dbusmenu and doubles itself.
func escLabel(s string) string {
	return strings.ReplaceAll(s, "_", "__")
}

// v makes a variant.
func v(x interface{}) dbus.Variant { return dbus.MakeVariant(x) }

func standard(id int32, label string) *node {
	return &node{id: id, props: map[string]dbus.Variant{
		"type":    v("standard"),
		"label":   v(escLabel(label)),
		"enabled": v(true),
		"visible": v(true),
	}}
}

func separator(id int32) *node {
	return &node{id: id, props: map[string]dbus.Variant{
		"type":    v("separator"),
		"visible": v(true),
	}}
}

func passive(id int32, label string) *node {
	n := standard(id, label)
	n.props["enabled"] = v(false)
	return n
}

func submenu(id int32, label string, children ...*node) *node {
	n := standard(id, label)
	n.props["children-display"] = v("submenu")
	n.children = children
	return n
}

func radio(id int32, label string, on bool, action func()) *node {
	n := standard(id, label)
	n.props["toggle-type"] = v("radio")
	n.props["toggle-state"] = v(int32(btoi(on)))
	n.action = action
	return n
}

func checkmark(id int32, label string, on bool, action func()) *node {
	n := standard(id, label)
	n.props["toggle-type"] = v("checkmark")
	n.props["toggle-state"] = v(int32(btoi(on)))
	n.action = action
	return n
}

func btoi(b bool) int {
	if b {
		return 1
	}
	return 0
}

// rebuild recreates the menu tree from the current state. It runs in the
// dbus handler goroutines; everything it reads comes through the thread-safe
// state function.
func (m *menu) rebuild(st State) {
	t := m.tray
	rootChildren := []*node{}

	pause := checkmark(idPause, "❄ 下雪中", !st.Paused, t.togglePause)
	if st.Paused {
		pause.props["label"] = v(escLabel("⏸ 已暂停"))
	}
	rootChildren = append(rootChildren, pause)

	density := make([]*node, len(intensityPresets))
	for i, p := range intensityPresets {
		p := p
		density[i] = radio(int32(idDensitySub+i), p.label, st.Intensity == p.value,
			func() { t.setIntensity(p.value) })
	}
	rootChildren = append(rootChildren, submenu(idDensity, "密度", density...))

	if st.MonitorsKnown && len(st.Monitors) > 1 {
		items := []*node{}
		items = append(items, checkmark(idDisplaysSub, "全部", len(st.Displays) == 0, t.selectAllDisplays))
		for i, mon := range st.Monitors {
			mon := mon
			label := mon.Name
			if mon.Primary {
				label += "（主显示器）"
			}
			items = append(items, checkmark(int32(idDisplaysSub+1+i), label, mon.Selected,
				func() { t.toggleDisplay(mon.Name) }))
		}
		rootChildren = append(rootChildren, submenu(idDisplays, "显示器", items...))
	}

	fps := []*node{
		radio(idFPSSub, "30 fps", st.FPS == 30, func() { t.setFPS(30) }),
		radio(idFPSSub+1, "60 fps", st.FPS == 60, func() { t.setFPS(60) }),
	}
	rootChildren = append(rootChildren, submenu(idFPS, "帧率", fps...))

	rootChildren = append(rootChildren,
		separator(idSepStats),
		passive(idStatsHead, "今日统计"),
		passive(idStatFlakes, numLabel("落地雪花", st.FlakesToday)),
		passive(idStatSnowmen, numLabel("堆成雪人", st.SnowmenBuilt)),
		passive(idStatPlows, numLabel("铲雪", st.PlowTrips)+" 次"),
		separator(idSepQuit),
	)

	quit := standard(idQuit, "退出")
	quit.action = t.quit
	rootChildren = append(rootChildren, quit)

	root := &node{id: 0, props: map[string]dbus.Variant{
		"children-display": v("submenu"),
	}, children: rootChildren}

	m.mu.Lock()
	m.root = root
	m.mu.Unlock()
}

func numLabel(label string, n int) string {
	return label + " " + itoa(n)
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

// fingerprint renders the parts of the tree a host must be told about:
// every id, the labels, toggle states and the enabled flags. Pointers and
// actions do not take part.
func fingerprint(n *node, sb *strings.Builder) {
	writeInt := func(x int32) {
		var buf [12]byte
		i := len(buf)
		neg := x < 0
		v := x
		if neg {
			v = -v
		}
		for {
			i--
			buf[i] = byte('0' + v%10)
			v /= 10
			if v == 0 {
				break
			}
		}
		if neg {
			i--
			buf[i] = '-'
		}
		sb.Write(buf[i:])
		sb.WriteByte(';')
	}
	writeInt(n.id)
	for _, k := range []string{"label", "toggle-state", "enabled", "toggle-type", "type", "children-display"} {
		if pv, ok := n.props[k]; ok {
			sb.WriteString(k)
			sb.WriteByte('=')
			switch x := pv.Value().(type) {
			case string:
				sb.WriteString(x)
			case int32:
				writeInt(x)
			case bool:
				if x {
					sb.WriteByte('1')
				} else {
					sb.WriteByte('0')
				}
			}
			sb.WriteByte('|')
		}
	}
	sb.WriteByte('(')
	for _, c := range n.children {
		fingerprint(c, sb)
	}
	sb.WriteByte(')')
}

// sync re-reads the state and emits whatever changed since the last sync:
// a structural change is a LayoutUpdated, a stats-only change is an
// ItemsPropertiesUpdated for the three counters. It returns whether the
// visible layout or properties changed.
func (m *menu) sync() {
	m.tray.emitUpdates(m.rebuildAndDiff(m.tray.state()))
}

// rebuildAndDiff rebuilds the tree and computes how it differs from the
// previous one. It is split from sync so the dbus handlers can use it too.
func (m *menu) rebuildAndDiff(st State) (structural bool, statsChanged []int32) {
	m.rebuild(st)

	m.mu.Lock()
	defer m.mu.Unlock()
	var sb strings.Builder
	fingerprint(m.root, &sb)
	sig := sb.String()
	structural = sig != m.sig && m.sig != ""
	m.sig = sig

	// The stats counters change with every landed flake, which is far too
	// noisy for a full menu refetch; their labels update through
	// ItemsPropertiesUpdated only.
	ss := statFingerprint(m.root)
	stats := ss != m.statsSig && m.statsSig != ""
	m.statsSig = ss
	if stats {
		statsChanged = []int32{idStatFlakes, idStatSnowmen, idStatPlows}
	}
	return structural, statsChanged
}

func statFingerprint(n *node) string {
	var sb strings.Builder
	var walk func(x *node)
	walk = func(x *node) {
		switch x.id {
		case idStatFlakes, idStatSnowmen, idStatPlows:
			if lv, ok := x.props["label"]; ok {
				if s, ok := lv.Value().(string); ok {
					sb.WriteString(s)
					sb.WriteByte('|')
				}
			}
		}
		for _, c := range x.children {
			walk(c)
		}
	}
	walk(n)
	return sb.String()
}

// --- dbusmenu interface implementation ---

func (m *menu) find(id int32) *node {
	m.mu.Lock()
	defer m.mu.Unlock()
	var walk func(n *node) *node
	walk = func(n *node) *node {
		if n.id == id {
			return n
		}
		for _, c := range n.children {
			if r := walk(c); r != nil {
				return r
			}
		}
		return nil
	}
	return walk(m.root)
}

// layoutOf converts a node into the wire layout, honouring the recursion
// depth (-1: everything, 0: only this node, n: that many child levels) and
// the property filter (empty: all).
func layoutOf(n *node, depth int32, filter map[string]bool) layoutNode {
	out := layoutNode{ID: n.id, Props: map[string]dbus.Variant{}, Children: []dbus.Variant{}}
	for k, pv := range n.props {
		if len(filter) == 0 || filter[k] {
			out.Props[k] = pv
		}
	}
	if depth != 0 {
		next := depth - 1
		if depth < 0 {
			next = -1
		}
		for _, c := range n.children {
			l := layoutOf(c, next, filter)
			out.Children = append(out.Children, dbus.MakeVariant(l))
		}
	}
	return out
}

// GetLayout implements com.canonical.dbusmenu.GetLayout. The tree is rebuilt
// first so that a menu opening always shows the live state — the stats
// counters in particular. Rebuilding here never emits signals: the host is
// already fetching the new layout, an update signal would just loop.
func (m *menu) GetLayout(parentID int32, recursionDepth int32, propertyNames []string) (uint32, layoutNode, *dbus.Error) {
	m.rebuildAndDiff(m.tray.state())
	m.mu.Lock()
	defer m.mu.Unlock()
	filter := map[string]bool{}
	for _, p := range propertyNames {
		filter[p] = true
	}
	n := m.root
	if parentID != 0 {
		if found := findIn(n, parentID); found != nil {
			n = found
		}
	}
	return m.revision, layoutOf(n, recursionDepth, filter), nil
}

func findIn(n *node, id int32) *node {
	if n.id == id {
		return n
	}
	for _, c := range n.children {
		if r := findIn(c, id); r != nil {
			return r
		}
	}
	return nil
}

// itemProps is one dbusmenu item-properties entry on the wire: (ia{sv}).
type itemProps struct {
	ID    int32
	Props map[string]dbus.Variant
}

// GetGroupProperties implements com.canonical.dbusmenu.GetGroupProperties:
// the full property map of each requested item. The reply is a(ia{sv}) —
// an array of tuples, NOT an array of variants of tuples. (Returning
// variants instead breaks the shell's unpacking with "not iterable".)
func (m *menu) GetGroupProperties(ids []int32, propertyNames []string) ([]itemProps, *dbus.Error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	filter := map[string]bool{}
	for _, p := range propertyNames {
		filter[p] = true
	}
	out := []itemProps{}
	for _, id := range ids {
		n := findIn(m.root, id)
		if n == nil {
			continue
		}
		props := map[string]dbus.Variant{}
		for k, pv := range n.props {
			if len(filter) == 0 || filter[k] {
				props[k] = pv
			}
		}
		out = append(out, itemProps{n.id, props})
	}
	return out, nil
}

// GetProperty implements com.canonical.dbusmenu.GetProperty.
func (m *menu) GetProperty(id int32, name string) (dbus.Variant, *dbus.Error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	n := findIn(m.root, id)
	if n == nil {
		return dbus.MakeVariant(""), nil
	}
	if pv, ok := n.props[name]; ok {
		return pv, nil
	}
	return dbus.MakeVariant(""), nil
}

// Event implements com.canonical.dbusmenu.Event: "clicked" runs the item's
// action; the other events (hovered, opened, closed) need nothing.
func (m *menu) Event(id int32, eventID string, data dbus.Variant, timestamp uint32) *dbus.Error {
	if eventID != "clicked" {
		return nil
	}
	n := m.find(id)
	if n == nil || n.action == nil {
		return nil
	}
	n.action()
	// The action rewrites state asynchronously (config write, SIGHUP);
	// sync() is invoked from the app's main loop once that lands, and an
	// immediate sync here covers the actions that are instant.
	m.tray.syncSoon()
	return nil
}

// EventGroup implements the dbusmenu v4 batched Event.
func (m *menu) EventGroup(events []eventTuple) ([]int32, *dbus.Error) {
	for _, e := range events {
		m.Event(e.ID, e.EventID, e.Data, e.Timestamp)
	}
	return []int32{}, nil
}

// EventBatch is the legacy name of EventGroup (draft versions of the spec).
func (m *menu) EventBatch(events []eventTuple) ([]int32, *dbus.Error) {
	return m.EventGroup(events)
}

// AboutToShow implements com.canonical.dbusmenu.AboutToShow. Everything the
// menu shows was already pushed when it changed; the stats labels update
// here because the menu is about to be read. false means: no further
// LayoutUpdated is needed, GetLayout will already return the new state.
func (m *menu) AboutToShow(id int32) (bool, *dbus.Error) {
	m.tray.refreshStatsOnly()
	return false, nil
}

// AboutToShowGroup implements the dbusmenu v4 batched AboutToShow.
func (m *menu) AboutToShowGroup(ids []int32) ([]int32, []int32, *dbus.Error) {
	m.tray.refreshStatsOnly()
	return []int32{}, []int32{}, nil
}
