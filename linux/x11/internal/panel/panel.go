package panel

import (
	"image"
	"log"
	"math/bits"

	"github.com/zeyu-snowtale/SnowTale/linux/x11/internal/config"
	"github.com/zeyu-snowtale/SnowTale/linux/x11/internal/tray"
	"github.com/zeyu-snowtale/SnowTale/linux/x11/internal/x11"
)

// Hooks connect the panel to the running app. Everything runs on the app's
// main-loop goroutine: the panel never touches the X connection or the
// scenes from anywhere else.
type Hooks struct {
	// State reads the app's current tray/state snapshot. It must be a cheap
	// mutex-protected read: the panel calls it at about 1 Hz and on redraws.
	State func() tray.State
	// Monitors reads the connected displays with their selection state.
	// The display section re-enumerates on every refresh, so hotplugged
	// monitors appear and disappear without reopening the window. Nil
	// means the panel shows no display section (tests).
	Monitors func() []tray.Monitor
	// ConfigPath is the config file every control edits (tray.EditConfig).
	ConfigPath string

	// The immediate scene effects, same as the tray menu's actions.
	SweepNow     func()
	ShakeItOff   func()
	SnowBurst    func()
	BuildSnowman func()
}

// Panel is the settings window. The zero value is valid but useless; New
// prepares everything that does not need the window itself, and Open
// creates it lazily on the first click.
type Panel struct {
	c     *x11.Conn
	scr   int
	hooks Hooks

	open bool // the window exists
	win  uint32
	gc   uint32

	wmDelete    uint32
	wmProtocols uint32
	netWmType   uint32
	typeNormal  uint32

	lay    pixelLayout
	depth  byte
	stride int
	pix    []byte // scratch conversion buffer, reused every redraw
	img    *image.RGBA

	hits []hit
	geo  layoutGeo
	mons []tray.Monitor // the monitor list the current layout was built from
	cv   canvas

	dragging bool // a slider drag is in progress
	dragHit  hit
	pressHit int // the hit a button press started on (-1: none)

	fontWarned bool
	fontOK     bool
}

// pixelLayout is where the red/green/blue bytes of one 32-bit pixel live,
// derived from the root visual's masks.
type pixelLayout struct {
	or, og, ob int
	ok         bool
}

// rootPixelLayout decodes the root visual of the screen. Only TrueColor
// visuals with byte-aligned channels qualify, which is everything an Xvfb
// or a real server offers at depth 24/32.
func rootPixelLayout(scr *x11.Screen) pixelLayout {
	var v *x11.Visual
	for di := range scr.Depths {
		for vi := range scr.Depths[di].Visuals {
			if scr.Depths[di].Visuals[vi].ID == scr.RootVisual {
				v = &scr.Depths[di].Visuals[vi]
			}
		}
	}
	if v == nil {
		return pixelLayout{}
	}
	lay := pixelLayout{ok: true}
	for i, m := range [3]uint32{v.RedMask, v.GreenMask, v.BlueMask} {
		if m == 0 || bits.OnesCount32(m) != 8 {
			return pixelLayout{ok: false}
		}
		shift := bits.TrailingZeros32(m)
		if shift%8 != 0 {
			return pixelLayout{ok: false}
		}
		switch i {
		case 0:
			lay.or = shift / 8
		case 1:
			lay.og = shift / 8
		case 2:
			lay.ob = shift / 8
		}
	}
	return lay
}

// New prepares a panel on the default screen. It does not open the window.
func New(c *x11.Conn, hooks Hooks) *Panel {
	return &Panel{c: c, scr: c.DefaultScreen(), hooks: hooks, pressHit: -1}
}

// IsOpen reports whether the window currently exists.
func (p *Panel) IsOpen() bool { return p.open }

// Open creates the window on first use; when it already exists it is
// raised and focused instead.
func (p *Panel) Open() {
	if p.open {
		p.c.RaiseWindow(p.win)
		p.c.SetInputFocus(p.win, x11.RevertToNone, x11.CurrentTime)
		p.c.Flush()
		return
	}
	if err := loadFaces(); err != nil {
		// The embedded font failing to parse is a build-time bug; the
		// window still opens so the user can click, the text is simply
		// absent. One log line, once.
		if !p.fontWarned {
			log.Printf("设置窗口：内嵌字体无法解析，文字将缺失：%v", err)
			p.fontWarned = true
		}
	} else {
		p.fontOK = true
	}

	scr := &p.c.Setup.Screens[p.scr]
	p.lay = rootPixelLayout(scr)
	if !p.lay.ok {
		log.Printf("设置窗口：屏幕的像素格式不受支持，无法打开")
		return
	}
	p.depth = scr.RootDepth
	f, ok := p.c.Setup.Format(p.depth)
	if !ok || f.BPP != 32 {
		log.Printf("设置窗口：像素格式不是每像素 32 位（深度 %d），无法打开", p.depth)
		return
	}
	p.stride = WinW * 4

	win, err := p.c.NewID()
	if err != nil {
		log.Printf("设置窗口：%v", err)
		return
	}
	gc, err := p.c.NewID()
	if err != nil {
		return
	}

	// Atoms for the window-manager integration.
	p.wmProtocols, _ = p.c.InternAtom("WM_PROTOCOLS")
	p.wmDelete, _ = p.c.InternAtom("WM_DELETE_WINDOW")
	p.netWmType, _ = p.c.InternAtom("_NET_WM_WINDOW_TYPE")
	p.typeNormal, _ = p.c.InternAtom("_NET_WM_WINDOW_TYPE_NORMAL")
	wmName, _ := p.c.InternAtom("WM_NAME")
	wmClass, _ := p.c.InternAtom("WM_CLASS")
	wmHints, _ := p.c.InternAtom("WM_NORMAL_HINTS")
	wmSizeHints, _ := p.c.InternAtom("WM_SIZE_HINTS")

	v := &x11.Values{}
	v.Set(x11.CWEventMask, x11.EventMaskExposure|
		x11.EventMaskButtonPress|x11.EventMaskButtonRelease|
		x11.EventMaskButtonMotion|x11.EventMaskPointerMotion|
		x11.EventMaskStructureNotify)
	// Centre on the screen. The height follows the content: one display
	// row per monitor.
	if p.hooks.Monitors != nil {
		p.mons = p.hooks.Monitors()
	}
	p.hits, p.geo = buildLayout(p.mons)
	h := p.geo.height
	x := int16((int(scr.Width) - WinW) / 2)
	y := int16((int(scr.Height) - h) / 2)
	if y < 0 {
		y = 0
	}
	if err := p.c.CreateWindow(win, scr.Root, 0, x, y, WinW, uint16(h), 0,
		x11.ClassInputOutput, 0, v); err != nil {
		log.Printf("设置窗口：创建失败：%v", err)
		return
	}

	// Title, class, fixed size, delete protocol. Non-ASCII titles need
	// both properties: WM_NAME is latin-1-only (mojibake for Chinese),
	// _NET_WM_NAME carries the UTF-8 original that modern WMs display.
	title := "SnowTale 设置"
	p.c.ChangeProperty(win, wmName, x11.AtomString, 8, []byte("SnowTale"))
	if netName, _ := p.c.InternAtom("_NET_WM_NAME"); netName != 0 {
		if utf8, _ := p.c.InternAtom("UTF8_STRING"); utf8 != 0 {
			p.c.ChangeProperty(win, netName, utf8, 8, []byte(title))
		}
	}
	p.c.ChangeProperty(win, wmClass, x11.AtomString, 8, []byte("snowtale\x00snowtale\x00"))
	if wmHints != 0 {
		if wmSizeHints == 0 {
			wmSizeHints = wmHints
		}
		// WM_NORMAL_HINTS (ICCCM): flags PMinSize|PMaxSize, then the fixed
		// size twice. Format 32, 15 longs of padding after the flags.
		hints := make([]byte, 18*4)
		le32 := func(i int, val uint32) {
			hints[i*4] = byte(val)
			hints[i*4+1] = byte(val >> 8)
			hints[i*4+2] = byte(val >> 16)
			hints[i*4+3] = byte(val >> 24)
		}
		le32(0, 0x30) // PMinSize | PMaxSize
		le32(5, WinW)
		le32(6, uint32(h))
		le32(7, WinW)
		le32(8, uint32(h))
		p.c.ChangeProperty(win, wmHints, wmSizeHints, 32, hints)
	}
	if p.wmProtocols != 0 && p.wmDelete != 0 {
		buf := make([]byte, 4)
		buf[0] = byte(p.wmDelete)
		buf[1] = byte(p.wmDelete >> 8)
		buf[2] = byte(p.wmDelete >> 16)
		buf[3] = byte(p.wmDelete >> 24)
		p.c.ChangeProperty(win, p.wmProtocols, x11.AtomAtom, 32, buf)
	}
	if p.netWmType != 0 && p.typeNormal != 0 {
		buf := make([]byte, 4)
		buf[0] = byte(p.typeNormal)
		buf[1] = byte(p.typeNormal >> 8)
		buf[2] = byte(p.typeNormal >> 16)
		buf[3] = byte(p.typeNormal >> 24)
		p.c.ChangeProperty(win, p.netWmType, x11.AtomAtom, 32, buf)
	}

	gcv := &x11.Values{}
	gcv.Set(x11.GCFunction, x11.GXcopy)
	gcv.Set(x11.GCGraphicsExposures, 0)
	if err := p.c.CreateGC(gc, win, gcv); err != nil {
		p.c.DestroyWindow(win)
		return
	}

	p.win, p.gc = win, gc
	p.img = image.NewRGBA(image.Rect(0, 0, WinW, h))
	p.open = true

	if err := p.c.MapWindow(win); err != nil {
		p.open = false
		return
	}
	p.c.SetInputFocus(win, x11.RevertToNone, x11.CurrentTime)
	log.Printf("设置窗口已打开")
	p.Refresh()
	p.c.Flush()
}

// Close destroys the window, dropping every resource with it.
func (p *Panel) Close() {
	if !p.open {
		return
	}
	p.c.FreeGC(p.gc)
	p.c.DestroyWindow(p.win)
	p.c.Flush()
	p.open = false
	p.dragging = false
	log.Printf("设置窗口已关闭")
}

// Window returns the X window id while the panel is open (0 otherwise);
// tests use it to drive the window.
func (p *Panel) Window() uint32 {
	if !p.open {
		return 0
	}
	return p.win
}

// HandleEvent routes one X event to the window. It returns true when the
// event belonged to the panel and nobody else should see it.
func (p *Panel) HandleEvent(ev x11.Event) bool {
	if !p.open {
		return false
	}
	switch ev.Type {
	case x11.ButtonPress, x11.ButtonRelease, x11.MotionNotify:
		win, x, y, detail, _ := x11.ButtonEvent(ev.Data)
		if win != p.win {
			return false
		}
		p.pointer(ev.Type, int(x), int(y), detail)
		return true
	case x11.Expose:
		if x11.EventWindow(ev.Data) != p.win {
			return false
		}
		// Redraw only on the last event of a batch; the whole window is
		// repainted anyway, so intermediate exposes would duplicate work.
		if x11.ExposeCount(ev.Data) == 0 {
			p.Redraw()
		}
		return true
	case x11.ConfigureNotify, x11.MapNotify, x11.UnmapNotify, x11.DestroyNotify:
		// The window is fixed-size; nothing to do. (DestroyNotify arrives
		// after our own DestroyWindow, the state is already cleaned up.)
		return x11.EventWindow(ev.Data) == p.win
	case x11.ClientMessage:
		win, typ, data0, _ := x11.ClientMessageEvent(ev.Data)
		if win != p.win {
			return false
		}
		if typ == p.wmProtocols && data0 == p.wmDelete {
			p.Close()
		}
		return true
	}
	return false
}

// pointer handles one mouse event in window coordinates.
func (p *Panel) pointer(evType byte, x, y int, detail byte) {
	switch evType {
	case x11.ButtonPress:
		if detail != 1 {
			return
		}
		i := hitAt(p.hits, x, y)
		if i < 0 {
			return
		}
		p.pressHit = i
		h := p.hits[i]
		if h.kind == hitSlider {
			p.dragging = true
			p.dragHit = h
			p.dragTo(x)
		}
	case x11.MotionNotify:
		if p.dragging {
			p.dragTo(x)
		}
	case x11.ButtonRelease:
		if detail != 1 {
			return
		}
		if p.dragging {
			h := p.dragHit
			p.dragging = false
			p.cv.dragging = false
			p.applySlider(h, x)
			return
		}
		i := hitAt(p.hits, x, y)
		if i < 0 || i != p.pressHit {
			return
		}
		h := p.hits[i]
		switch h.kind {
		case hitToggle:
			p.applyToggle(h.toggle)
		case hitDisplay:
			p.applyDisplay(h.display)
		case hitRadio:
			p.applyRadio(h.radio, h.opt)
		case hitButton:
			buttonDefs[h.button].run(p.hooks)
		}
	}
}

// dragTo moves the dragged slider's thumb to the pointer and repaints.
func (p *Panel) dragTo(x int) {
	sd := &sliderDefs[p.dragHit.slider]
	p.cv.dragging = true
	p.cv.dragIdx = p.dragHit.slider
	p.cv.dragVal = sd.sliderValue(trackFrac(p.dragHit.track, x))
	p.Redraw()
}

// applySlider writes the dragged value into the config.
func (p *Panel) applySlider(h hit, x int) {
	sd := &sliderDefs[h.slider]
	v := sd.sliderValue(trackFrac(h.track, x))
	p.cv.dragVal = 0
	tray.EditConfig(p.hooks.ConfigPath, sd.apply(v))
	// Optimistic refresh: the redraw shows the new value at once; the
	// SIGHUP reload confirms it a moment later.
	p.Refresh()
	p.c.Flush()
}

// applyToggle flips one switch.
func (p *Panel) applyToggle(i int) {
	td := &toggleRows[i]
	if td.direct != nil {
		td.direct()
	} else {
		tray.EditConfig(p.hooks.ConfigPath, td.flip)
	}
	p.Refresh()
	p.c.Flush()
}

// applyRadio selects one option of a radio group.
func (p *Panel) applyRadio(ri, oi int) {
	rd := &radioDefs[ri]
	tray.EditConfig(p.hooks.ConfigPath, rd.apply(oi))
	p.Refresh()
	p.c.Flush()
}

// displaySelection computes the explicit name list a click on one display
// chip writes into the config. It is a pure function so the rules can be
// tested without an X connection:
//
//   - Every monitor selected writes [] (the empty list is the config's
//     "all displays" sentinel — a future hotplugged monitor joins in).
//   - Unselecting the LAST selected monitor is impossible to represent:
//     an empty list means "all", the exact opposite of what the click
//     asked for. The click is refused (ok = false) and the chip stays on.
func displaySelection(mons []tray.Monitor, idx int) (list []string, ok bool) {
	if idx < 0 || idx >= len(mons) {
		return nil, false
	}
	target := !mons[idx].Selected
	if !target {
		on := 0
		for _, m := range mons {
			if m.Selected {
				on++
			}
		}
		if on <= 1 {
			return nil, false
		}
	}
	list = []string{}
	for i, m := range mons {
		sel := m.Selected
		if i == idx {
			sel = target
		}
		if sel {
			list = append(list, m.Name)
		}
	}
	if len(list) == len(mons) {
		list = []string{} // everything selected is spelled "all"
	}
	return list, true
}

// applyDisplay flips one monitor's snow coverage. The raw config selection
// can mix names, indices and the word "all", but once the user picks
// monitors by clicking, the explicit name list replaces it — entries for
// unplugged monitors and index tokens do not survive, same rule the tray
// submenu had.
func (p *Panel) applyDisplay(i int) {
	list, ok := displaySelection(p.mons, i)
	if !ok {
		// The last selected monitor may not turn off (see displaySelection).
		// There is no error styling in the panel; the chip simply stays on.
		log.Printf("设置：至少保留一个显示器下雪")
		return
	}
	tray.EditConfig(p.hooks.ConfigPath, func(c *config.Config) {
		c.Displays = append([]string{}, list...)
	})
	p.Refresh()
	p.c.Flush()
}

// Refresh re-reads the state snapshot and redraws if the window is open.
// The app calls it after a config reload; Tick calls it once a second for
// the stats line. The monitor list is re-enumerated here as well: displays
// hotplug, and the section's rows (and everything below them) follow the
// count — a monitor that vanishes simply drops out of the list.
func (p *Panel) Refresh() {
	if !p.open || p.hooks.State == nil {
		return
	}
	if p.hooks.Monitors != nil {
		mons := p.hooks.Monitors()
		if !sameMonitors(mons, p.mons) {
			p.mons = mons
			hits, geo := buildLayout(mons)
			if geo.height != p.geo.height {
				p.resizeWindow(geo.height)
			}
			p.hits, p.geo = hits, geo
		}
	}
	p.cv.st = p.hooks.State()
	p.Redraw()
}

// sameMonitors compares two monitor lists; the layout is rebuilt only when
// the count or a name/selection actually changed, so the once-a-second
// refresh does not reshuffle anything underneath a click in progress.
func sameMonitors(a, b []tray.Monitor) bool {
	if len(a) != len(b) {
		return false
	}
	for i := range a {
		if a[i] != b[i] {
			return false
		}
	}
	return true
}

// resizeWindow adapts the open window to a new content height — a display
// was plugged in or removed. The image buffer and the fixed-size hints
// follow; the next Redraw repaints everything.
func (p *Panel) resizeWindow(h int) {
	if err := p.c.ConfigureWindow(p.win, x11.CWHeight, []uint32{uint32(h)}); err != nil {
		return
	}
	p.img = image.NewRGBA(image.Rect(0, 0, WinW, h))
	// Same property pair the creation writes: WM_NORMAL_HINTS carrying
	// WM_SIZE_HINTS-typed data.
	wmHints, _ := p.c.InternAtom("WM_NORMAL_HINTS")
	wmSizeHints, _ := p.c.InternAtom("WM_SIZE_HINTS")
	if wmHints != 0 {
		if wmSizeHints == 0 {
			wmSizeHints = wmHints
		}
		hints := make([]byte, 18*4)
		le32 := func(i int, val uint32) {
			hints[i*4] = byte(val)
			hints[i*4+1] = byte(val >> 8)
			hints[i*4+2] = byte(val >> 16)
			hints[i*4+3] = byte(val >> 24)
		}
		le32(0, 0x30) // PMinSize | PMaxSize
		le32(5, WinW)
		le32(6, uint32(h))
		le32(7, WinW)
		le32(8, uint32(h))
		p.c.ChangeProperty(p.win, wmHints, wmSizeHints, 32, hints)
	}
}

// Redraw renders the current frame and pushes it to the window.
func (p *Panel) Redraw() {
	if !p.open {
		return
	}
	p.cv.img = p.img
	p.cv.hits = p.hits
	p.cv.geo = p.geo
	p.cv.mons = p.mons
	if p.fontOK {
		render(&p.cv)
	}
	p.push()
	p.c.Flush()
}

// push converts the RGBA frame into the server's pixel format and puts it
// on the window. The conversion buffer is reused; redraws allocate nothing.
func (p *Panel) push() {
	h := p.img.Bounds().Dy()
	need := p.stride * h
	if len(p.pix) != need {
		p.pix = make([]byte, need)
	}
	src := p.img.Pix
	or, og, ob := p.lay.or, p.lay.og, p.lay.ob
	for i := 0; i < WinW*h; i++ {
		d := p.pix[i*4:]
		s := src[i*4:]
		d[or] = s[0]
		d[og] = s[1]
		d[ob] = s[2]
	}
	p.c.PutImage(p.win, p.gc, 0, 0, &x11.Image{
		Width: WinW, Height: h, Depth: p.depth, Data: p.pix, Stride: p.stride,
	})
}

// Tick is the app's periodic heartbeat (once per second): the stats line
// counts up while the window is open.
func (p *Panel) Tick() {
	if p.open {
		p.Refresh()
	}
}
