package x11

// Core protocol requests (encoding only) and typed event accessors.
//
// Layouts follow the X11 protocol specification; offsets are counted from
// the start of the request, which begins with a 4-byte header.

import "errors"

// --- request builder -------------------------------------------------------

// req builds one request. hi tracks the end of the last field written so
// that tests can catch buffers whose declared size differs from the fields:
// a buffer that is too short panics, one that is too long desynchronises the
// server's request stream.
type req struct {
	b  []byte
	hi int
}

// newReq allocates a fixed-size request: header plus extraWords 4-byte words.
func newReq(opcode byte, extraWords int) *req {
	r := &req{b: make([]byte, 4+4*extraWords), hi: 4}
	r.b[0] = opcode
	return r
}

func (r *req) mark(off, size int) {
	if off+size > r.hi {
		r.hi = off + size
	}
}

func (r *req) u8(off int, v byte) {
	r.b[off] = v
	r.mark(off, 1)
}

func (r *req) u16(off int, v uint16) {
	le.PutUint16(r.b[off:], v)
	r.mark(off, 2)
}

func (r *req) i16(off int, v int16) {
	le.PutUint16(r.b[off:], uint16(v))
	r.mark(off, 2)
}

func (r *req) u32(off int, v uint32) {
	le.PutUint32(r.b[off:], v)
	r.mark(off, 4)
}

func (r *req) values(off int, v *Values) {
	r.u32(off, v.Mask)
	for i, x := range v.Vals {
		r.u32(off+4+4*i, x)
	}
}

// bytes fills in the length field and returns the encoded request.
func (r *req) bytes() []byte {
	le.PutUint16(r.b[2:], uint16(len(r.b)/4))
	if reqAudit != nil {
		reqAudit(r.b, r.slack())
	}
	return r.b
}

// reqAudit, when set by tests, receives every encoded request together with
// its unused tail so that size mistakes are caught before they reach a server.
var reqAudit func(b []byte, slack int)

// slack is the number of allocated bytes beyond the last written field.
func (r *req) slack() int { return len(r.b) - r.hi }

// Values is a value-list for CreateWindow / ChangeWindowAttributes / CreateGC.
// Bits are set in the order they appear in the protocol (ascending).
type Values struct {
	Mask uint32
	Vals []uint32
}

// Set adds one attribute.
func (v *Values) Set(bit, val uint32) *Values {
	v.Mask |= bit
	v.Vals = append(v.Vals, val)
	return v
}

func (v *Values) empty() *Values {
	if v == nil {
		return &Values{}
	}
	return v
}

func imin(a, b int) int {
	if a < b {
		return a
	}
	return b
}

// --- constants -------------------------------------------------------------

// Window attributes (CreateWindow / ChangeWindowAttributes value masks).
const (
	CWBackPixmap uint32 = 1 << iota
	CWBackPixel
	CWBorderPixmap
	CWBorderPixel
	CWBitGravity
	CWWinGravity
	CWBackingStore
	CWBackingPlanes
	CWBackingPixel
	CWOverrideRedirect
	CWSaveUnder
	CWEventMask
	CWDontPropagate
	CWColormap
	CWCursor
)

// Event mask bits.
const (
	EventMaskKeyPress uint32 = 1 << iota
	EventMaskKeyRelease
	EventMaskButtonPress
	EventMaskButtonRelease
	EventMaskEnterWindow
	EventMaskLeaveWindow
	EventMaskPointerMotion
	EventMaskPointerMotionHint
	EventMaskButton1Motion
	EventMaskButton2Motion
	EventMaskButton3Motion
	EventMaskButton4Motion
	EventMaskButton5Motion
	EventMaskButtonMotion
	EventMaskKeymapState
	EventMaskExposure
	EventMaskVisibilityChange
	EventMaskStructureNotify
	EventMaskResizeRedirect
	EventMaskSubstructureNotify
	EventMaskSubstructureRedirect
	EventMaskFocusChange
	EventMaskPropertyChange
	EventMaskColormapChange
	EventMaskOwnerGrabButton
)

// GC attributes.
const (
	GCFunction uint32 = 1 << iota
	GCPlaneMask
	GCForeground
	GCBackground
	GCLineWidth
	GCLineStyle
	GCCapStyle
	GCJoinStyle
	GCFillStyle
	GCFillRule
	GCTile
	GCStipple
	GCTileStipXOrigin
	GCTileStipYOrigin
	GCFont
	GCSubwindowMode
	GCGraphicsExposures
	GCClipXOrigin
	GCClipYOrigin
	GCClipMask
	GCDashOffset
	GCDashList
	GCArcMode
)

// GC functions.
const (
	GXclear       uint32 = iota // 0
	GXand                       // 1
	GXandReverse                // 2
	GXcopy                      // 3
	GXandInverted               // 4
	GXnoop                      // 5
	GXxor                       // 6
	GXor                        // 7
	GXinvert                    // 10
	GXset                       // 15
)

// GC fill styles.
const (
	FillSolid uint32 = iota
	FillTiled
	FillStippled
	FillOpaqueStippled
)

// Window classes, pixmaps and image formats.
const (
	ClassCopyFromParent uint16 = 0
	ClassInputOutput    uint16 = 1
	ClassInputOnly      uint16 = 2

	PixmapNone           uint32 = 0
	PixmapParentRelative uint32 = 1

	ImageFormatXYBitmap byte = 0
	ImageFormatXYPixmap byte = 1
	ImageFormatZPixmap  byte = 2

	StackModeAbove uint32 = 0
	StackModeBelow uint32 = 1

	PropModeReplace byte = 0
	PropModePrepend byte = 1
	PropModeAppend  byte = 2
)

// Predefined atoms.
const (
	AtomAtom     uint32 = 4
	AtomString   uint32 = 31
	AtomCardinal uint32 = 6
	AtomPixmap   uint32 = 20

	// AtomNone is the type of an unset property; AtomAny is the type
	// filter of GetProperty that accepts everything.
	AtomNone uint32 = 0
	AtomAny  uint32 = 0
)

// ConfigureWindow value-mask bits.
const (
	CWX uint16 = 1 << iota
	CWY
	CWWidth
	CWHeight
	CWBorderWidth
	CWSibling
	CWStackMode
)

// Rect is a protocol rectangle (x, y, width, height).
type Rect struct {
	X, Y          int16
	Width, Height uint16
}

// Event type codes (core).
const (
	KeyPress         = 2
	KeyRelease       = 3
	ButtonPress      = 4
	ButtonRelease    = 5
	MotionNotify     = 6
	Expose           = 12
	VisibilityNotify = 15
	DestroyNotify    = 16
	UnmapNotify      = 17
	MapNotify        = 18
	ConfigureNotify  = 22
	PropertyNotify   = 28
	CirculateNotify  = 26
	ClientMessage    = 33
)

// GrabMode values (GrabPointer).
const (
	GrabModeSync  byte = 0
	GrabModeAsync byte = 1
)

// GrabPointer status codes.
const (
	GrabSuccess     byte = 0
	GrabAlreadyGrab byte = 1
	GrabFrozen      byte = 4
)

// CurrentTime is the timestamp that means "now".
const CurrentTime uint32 = 0

// GrabPointer grabs the pointer for ownerEvents to the given window.
func (c *Conn) GrabPointer(win uint32, ownerEvents bool, eventMask uint32, confineTo uint32, cursor uint32, time uint32) (byte, error) {
	r := newReq(26, 5)
	if ownerEvents {
		r.u8(1, 1)
	}
	r.u32(4, win)
	r.u16(8, uint16(eventMask))
	r.u8(10, GrabModeAsync) // pointer
	r.u8(11, GrabModeAsync) // keyboard
	r.u32(12, confineTo)
	r.u32(16, cursor)
	r.u32(20, time)
	rep, err := c.roundTrip(r.bytes())
	if err != nil {
		return GrabFrozen, err
	}
	return rep[1], nil
}

// UngrabPointer releases a pointer grab.
func (c *Conn) UngrabPointer(time uint32) error {
	r := newReq(27, 1)
	r.u32(4, time)
	return c.send(r.bytes())
}

// QueryPointer reads the pointer position relative to win.
func (c *Conn) QueryPointer(win uint32) (x, y, rootX, rootY int16, err error) {
	r := newReq(38, 1)
	r.u32(4, win)
	rep, err := c.roundTrip(r.bytes())
	if err != nil {
		return 0, 0, 0, 0, err
	}
	return int16(le.Uint16(rep[12:])), int16(le.Uint16(rep[14:])),
		int16(le.Uint16(rep[8:])), int16(le.Uint16(rep[10:])), nil
}

// ButtonEvent dissects a ButtonPress/ButtonRelease/MotionNotify event:
// window it was delivered to, position in it, button (0 for motion) and
// the modifier/button state.
func ButtonEvent(b []byte) (win uint32, x, y int16, detail byte, state uint16) {
	if len(b) < 30 {
		return 0, 0, 0, 0, 0
	}
	return le.Uint32(b[12:]), int16(le.Uint16(b[24:])), int16(le.Uint16(b[26:])), b[1], le.Uint16(b[28:])
}

// --- core requests ---------------------------------------------------------

// CreateWindow creates a window (core request 1).
func (c *Conn) CreateWindow(wid, parent uint32, depth byte, x, y int16, w, h, border uint16, class uint16, visual uint32, v *Values) error {
	v = v.empty()
	r := newReq(1, 7+len(v.Vals))
	r.u8(1, depth)
	r.u32(4, wid)
	r.u32(8, parent)
	r.i16(12, x)
	r.i16(14, y)
	r.u16(16, w)
	r.u16(18, h)
	r.u16(20, border)
	r.u16(22, class)
	r.u32(24, visual)
	r.values(28, v)
	return c.send(r.bytes())
}

// ChangeWindowAttributes changes attributes of an existing window.
// ClearArea repaints the given rectangle of a window from its background. An
// empty rectangle (all zeros) means the whole window; exposures asks the
// server to generate Expose events for the cleared area.
func (c *Conn) ClearArea(win uint32, x, y int16, w, h uint16, exposures bool) error {
	r := newReq(61, 3)
	if exposures {
		r.u8(1, 1)
	}
	r.u32(4, win)
	r.i16(8, x)
	r.i16(10, y)
	r.u16(12, w)
	r.u16(14, h)
	return c.send(r.bytes())
}

func (c *Conn) ChangeWindowAttributes(wid uint32, v *Values) error {
	v = v.empty()
	r := newReq(2, 2+len(v.Vals))
	r.u32(4, wid)
	r.values(8, v)
	return c.send(r.bytes())
}

// DestroyWindow destroys a window.
func (c *Conn) DestroyWindow(wid uint32) error {
	r := newReq(4, 1)
	r.u32(4, wid)
	return c.send(r.bytes())
}

// MapWindow maps a window.
func (c *Conn) MapWindow(wid uint32) error {
	r := newReq(8, 1)
	r.u32(4, wid)
	return c.send(r.bytes())
}

// UnmapWindow unmaps a window.
func (c *Conn) UnmapWindow(wid uint32) error {
	r := newReq(10, 1)
	r.u32(4, wid)
	return c.send(r.bytes())
}

// ConfigureWindow changes position, size or stacking order. mask uses CW*
// bits; values follow ascending bit order.
func (c *Conn) ConfigureWindow(wid uint32, mask uint16, values []uint32) error {
	r := newReq(12, 2+len(values))
	r.u32(4, wid)
	r.u16(8, mask)
	for i, x := range values {
		r.u32(12+4*i, x)
	}
	return c.send(r.bytes())
}

// RaiseWindow puts the window at the top of the stacking order.
func (c *Conn) RaiseWindow(wid uint32) error {
	return c.ConfigureWindow(wid, CWStackMode, []uint32{StackModeAbove})
}

// Geometry is the result of GetGeometry.
type Geometry struct {
	X, Y          int16
	Width, Height uint16
	Border        uint16
	Depth         byte
}

// GetGeometry returns the geometry of a drawable.
func (c *Conn) GetGeometry(drawable uint32) (Geometry, error) {
	var g Geometry
	r := newReq(14, 1)
	r.u32(4, drawable)
	rep, err := c.roundTrip(r.bytes())
	if err != nil {
		return g, err
	}
	// The depth is the reply's second byte (right after the type).
	g.X = int16(le.Uint16(rep[12:]))
	g.Y = int16(le.Uint16(rep[14:]))
	g.Width = le.Uint16(rep[16:])
	g.Height = le.Uint16(rep[18:])
	g.Border = le.Uint16(rep[20:])
	g.Depth = rep[1]
	return g, nil
}

// QueryTree lists the children of a window (bottom-most first).
func (c *Conn) QueryTree(wid uint32) (children []uint32, err error) {
	r := newReq(15, 1)
	r.u32(4, wid)
	rep, err := c.roundTrip(r.bytes())
	if err != nil {
		return
	}
	n := int(le.Uint16(rep[16:]))
	children = make([]uint32, n)
	for i := range children {
		children[i] = le.Uint32(rep[32+4*i:])
	}
	return
}

// internAtom implements InternAtom and LookupAtom.
func (c *Conn) internAtom(name string, onlyIfExists bool) (uint32, error) {
	// The request is 2 + (n+p)/4 words long: the 4-byte header, the nbytes
	// field plus 2 bytes of padding, then the padded name. newReq counts the
	// words after the header.
	r := newReq(16, 1+pad4(len(name))/4)
	if onlyIfExists {
		r.u8(1, 1)
	}
	r.u16(4, uint16(len(name)))
	copy(r.b[8:], name)
	r.mark(8, pad4(len(name)))
	rep, err := c.roundTrip(r.bytes())
	if err != nil {
		return 0, err
	}
	return le.Uint32(rep[8:]), nil
}

// InternAtom returns the atom for a name, creating it if needed.
func (c *Conn) InternAtom(name string) (uint32, error) {
	return c.internAtom(name, false)
}

// LookupAtom returns the atom for a name, or 0 when no atom with that name
// exists yet. Unlike InternAtom it does not create one, so a client that is
// only interested in what a window manager defines never pollutes the
// server's atom table on its own.
func (c *Conn) LookupAtom(name string) (uint32, error) {
	return c.internAtom(name, true)
}

// Property is the value of a window property.
type Property struct {
	// Type is the property's type atom (AtomNone when the property is
	// unset: Data is empty then).
	Type uint32
	// Format is 8, 16 or 32: the size of one element of Data in bits.
	Format byte
	// Data is the raw little-endian content, a whole number of elements.
	Data []byte
}

// GetProperty reads a property of a window (core request 20). A type of
// AtomAny accepts every type; a property that is not set yields a Property
// with Type AtomNone and no error.
func (c *Conn) GetProperty(wid, property, typ uint32, longLength uint32) (*Property, error) {
	r := newReq(20, 5)
	r.u8(1, 0) // delete = false
	r.u32(4, wid)
	r.u32(8, property)
	r.u32(12, typ)
	r.u32(16, 0) // longOffset
	r.u32(20, longLength)
	rep, err := c.roundTrip(r.bytes())
	if err != nil {
		return nil, err
	}
	n := int(le.Uint32(rep[16:]))
	p := &Property{Type: le.Uint32(rep[8:]), Format: rep[1]}
	bytesPerUnit := int(p.Format / 8)
	if p.Format != 0 && bytesPerUnit > 0 && len(rep)-32 >= n*bytesPerUnit {
		p.Data = rep[32 : 32+n*bytesPerUnit]
	}
	return p, nil
}

// TranslateCoordinates converts a position in the coordinate system of src
// into the coordinate system of dst (core request 40); sameScreen is false
// when the two windows live on different screens, in which case the answer
// is meaningless.
func (c *Conn) TranslateCoordinates(src, dst uint32, x, y int) (dstX, dstY int, sameScreen bool, err error) {
	r := newReq(40, 3)
	r.u32(4, src)
	r.u32(8, dst)
	r.i16(12, int16(x))
	r.i16(14, int16(y))
	rep, err := c.roundTrip(r.bytes())
	if err != nil {
		return 0, 0, false, err
	}
	// Reply: type@0, same-screen@1, child@8, x@12, y@14.
	return int(int16(le.Uint16(rep[12:]))), int(int16(le.Uint16(rep[14:]))), rep[1] != 0, nil
}

// ChangeProperty replaces a property on a window. format is 8/16/32 and
// data must be a whole number of units.
func (c *Conn) ChangeProperty(wid, prop, typ uint32, format byte, data []byte) error {
	units := len(data) * 8 / int(format)
	if len(data)%int(format/8) != 0 || units == 0 {
		return errors.New("ChangeProperty: 数据长度与格式不符")
	}
	b := make([]byte, 24+pad4(len(data)))
	b[0], b[1] = 18, PropModeReplace
	le.PutUint32(b[4:], wid)
	le.PutUint32(b[8:], prop)
	le.PutUint32(b[12:], typ)
	b[16] = format
	le.PutUint32(b[20:], uint32(units))
	copy(b[24:], data)
	le.PutUint16(b[2:], uint16(len(b)/4))
	return c.send(b)
}

// GetSelectionOwner returns the owner of a selection (0 = none).
func (c *Conn) GetSelectionOwner(selection uint32) (uint32, error) {
	r := newReq(23, 1)
	r.u32(4, selection)
	rep, err := c.roundTrip(r.bytes())
	if err != nil {
		return 0, err
	}
	return le.Uint32(rep[8:]), nil
}

// SetSelectionOwner makes window owner the owner of a selection. The
// ownership ends automatically when the window or the connection goes away,
// which is what makes it a convenient single-instance lock.

// GetInputFocus is a cheap round trip (used as a barrier / liveness probe).
func (c *Conn) GetInputFocus() error {
	r := newReq(43, 0)
	_, err := c.roundTrip(r.bytes())
	return err
}

// QueryExtension looks an extension up by name; nil means "not present".
func (c *Conn) QueryExtension(name string) (*Extension, error) {
	r := newReq(98, 1+pad4(len(name))/4)
	r.u16(4, uint16(len(name)))
	copy(r.b[8:], name)
	r.mark(8, pad4(len(name)))
	rep, err := c.roundTrip(r.bytes())
	if err != nil {
		return nil, err
	}
	if rep[8] == 0 {
		return nil, nil
	}
	// Reply: present@8, major opcode@9, first event@10, first error@11
	// (verified against the raw reply of X.Org 1.21).
	return &Extension{Name: name, Major: rep[9], FirstEvent: rep[10], FirstError: rep[11]}, nil
}

// ListExtensions returns the names of all supported extensions.
func (c *Conn) ListExtensions() ([]string, error) {
	r := newReq(99, 0)
	rep, err := c.roundTrip(r.bytes())
	if err != nil {
		return nil, err
	}
	// The count is in the second header byte; the names follow the 32-byte
	// reply as [length byte, characters] pairs without padding in between.
	n := int(rep[1])
	var names []string
	pos := 32
	for i := 0; i < n && pos < len(rep); i++ {
		l := int(rep[pos])
		pos++
		if pos+l > len(rep) {
			break
		}
		names = append(names, string(rep[pos:pos+l]))
		pos += l
	}
	return names, nil
}

// Extension returns an extension's opcode range, querying the server on
// first use. ok is false when the server lacks the extension.
func (c *Conn) Extension(name string) (ext *Extension, ok bool, err error) {
	if e, hit := c.ext[name]; hit {
		if e.Name == "" {
			return nil, false, nil
		}
		return &e, true, nil
	}
	e, err := c.QueryExtension(name)
	if err != nil {
		return nil, false, err
	}
	if e == nil {
		c.ext[name] = Extension{}
		return nil, false, nil
	}
	c.ext[name] = *e
	return e, true, nil
}

// --- drawables -------------------------------------------------------------

// CreatePixmap creates a pixmap of the given depth.
func (c *Conn) CreatePixmap(pid, refDrawable uint32, w, h uint16, depth byte) error {
	r := newReq(53, 3)
	r.u8(1, depth)
	r.u32(4, pid)
	r.u32(8, refDrawable)
	r.u16(12, w)
	r.u16(14, h)
	return c.send(r.bytes())
}

// FreePixmap frees a pixmap.
func (c *Conn) FreePixmap(pid uint32) error {
	r := newReq(54, 1)
	r.u32(4, pid)
	return c.send(r.bytes())
}

// CreateColormap creates a colormap for the given visual, associated with win.
// A window that uses a non-default visual (such as a 32-bit ARGB visual) must
// reference a colormap created for that visual, otherwise CreateWindow fails
// with BadMatch. allocAll asks for every cell to be allocated (AllocAll);
// otherwise none are (AllocNone), which suits TrueColor visuals.
func (c *Conn) CreateColormap(mid, win, visual uint32, allocAll bool) error {
	r := newReq(78, 3)
	if allocAll {
		r.u8(1, 1)
	}
	r.u32(4, mid)
	r.u32(8, win)
	r.u32(12, visual)
	return c.send(r.bytes())
}

// FreeColormap deletes a colormap created with CreateColormap.
func (c *Conn) FreeColormap(mid uint32) error {
	r := newReq(79, 1)
	r.u32(4, mid)
	return c.send(r.bytes())
}

// CreateGC creates a graphics context bound to a drawable.
func (c *Conn) CreateGC(gc, drawable uint32, v *Values) error {
	v = v.empty()
	r := newReq(55, 3+len(v.Vals))
	r.u32(4, gc)
	r.u32(8, drawable)
	r.values(12, v)
	return c.send(r.bytes())
}

// ChangeGC changes graphics-context attributes.
func (c *Conn) ChangeGC(gc uint32, v *Values) error {
	v = v.empty()
	r := newReq(56, 2+len(v.Vals))
	r.u32(4, gc)
	r.values(8, v)
	return c.send(r.bytes())
}

// FreeGC frees a graphics context.
func (c *Conn) FreeGC(gc uint32) error {
	r := newReq(60, 1)
	r.u32(4, gc)
	return c.send(r.bytes())
}

// CopyArea copies a rectangle between drawables of the same depth.
func (c *Conn) CopyArea(src, dst, gc uint32, srcX, srcY, dstX, dstY int16, w, h uint16) error {
	r := newReq(62, 6)
	r.u32(4, src)
	r.u32(8, dst)
	r.u32(12, gc)
	r.i16(16, srcX)
	r.i16(18, srcY)
	r.i16(20, dstX)
	r.i16(22, dstY)
	r.u16(24, w)
	r.u16(26, h)
	return c.send(r.bytes())
}

// PolyFillRectangle fills rectangles with the GC foreground.
func (c *Conn) PolyFillRectangle(drawable, gc uint32, rects []Rect) error {
	if len(rects) == 0 {
		return nil
	}
	per := (c.MaxRequestSize() - 12) / 8
	for start := 0; start < len(rects); start += per {
		end := imin(start+per, len(rects))
		r := newReq(70, 2+2*(end-start))
		r.u32(4, drawable)
		r.u32(8, gc)
		off := 12
		for _, rc := range rects[start:end] {
			r.i16(off, rc.X)
			r.i16(off+2, rc.Y)
			r.u16(off+4, rc.Width)
			r.u16(off+6, rc.Height)
			off += 8
		}
		if err := c.send(r.bytes()); err != nil {
			return err
		}
	}
	return nil
}

// Image is a Z-pixmap image in the server's native pixel layout.
type Image struct {
	Width, Height int
	Depth         byte
	// Data holds Height scanlines of Stride bytes.
	Data   []byte
	Stride int
}

// PutImage sends a Z-pixmap image, splitting it into bands so that no
// request exceeds the server's maximum request length.
func (c *Conn) PutImage(drawable, gc uint32, dstX, dstY int, img *Image) error {
	if img.Width <= 0 || img.Height <= 0 {
		return nil
	}
	rows := (c.MaxRequestSize() - 24) / img.Stride
	if rows <= 0 {
		return errors.New("PutImage: 图像宽度超过服务器的请求长度上限")
	}
	buf := make([]byte, 24+rows*img.Stride)
	for y := 0; y < img.Height; y += rows {
		n := imin(rows, img.Height-y)
		b := buf[:24+n*img.Stride]
		b[0], b[1] = 72, ImageFormatZPixmap
		le.PutUint16(b[2:], uint16(len(b)/4))
		le.PutUint32(b[4:], drawable)
		le.PutUint32(b[8:], gc)
		le.PutUint16(b[12:], uint16(img.Width))
		le.PutUint16(b[14:], uint16(n))
		le.PutUint16(b[16:], uint16(int16(dstX)))
		le.PutUint16(b[18:], uint16(int16(dstY+y)))
		b[20], b[21] = 0, img.Depth
		copy(b[24:], img.Data[y*img.Stride:(y+n)*img.Stride])
		if err := c.send(b); err != nil {
			return err
		}
	}
	return nil
}

// GetImage reads a Z-pixmap rectangle from a drawable. planeMask ~0 selects
// all bit planes; the returned Image has the server's scanline padding.
func (c *Conn) GetImage(drawable uint32, x, y int, w, h uint16, planeMask uint32) (*Image, error) {
	if w == 0 || h == 0 {
		return &Image{Width: int(w), Height: int(h)}, nil
	}
	r := newReq(73, 4)
	r.u8(1, ImageFormatZPixmap)
	r.u32(4, drawable)
	r.i16(8, int16(x))
	r.i16(10, int16(y))
	r.u16(12, w)
	r.u16(14, h)
	r.u32(16, planeMask)
	rep, err := c.roundTrip(r.bytes())
	if err != nil {
		return nil, err
	}
	// The reply carries the depth in its second byte (the fifth is the
	// visual, which is not the depth).
	img := &Image{Width: int(w), Height: int(h), Depth: rep[1]}
	if f, ok := c.Setup.Format(img.Depth); ok {
		img.Stride = (int(w)*int(f.BPP) + int(f.ScanlinePad) - 1) / int(f.ScanlinePad) * int(f.ScanlinePad) / 8
	} else {
		// A depth the server did not list (a 32-bit window on a screen
		// that lists no such format): pixels take four bytes.
		img.Stride = int(w) * 4
	}
	img.Data = make([]byte, img.Stride*int(h))
	copy(img.Data, rep[32:])
	return img, nil
}

// --- typed events ----------------------------------------------------------

// ConfigureNotifyEvent reports a geometry change of some window.
type ConfigureNotifyEvent struct {
	Event, Window, AboveSibling uint32
	X, Y                        int16
	Width, Height, BorderWidth  uint16
	OverrideRedirect            bool
}

// ParseConfigureNotify decodes a ConfigureNotify event.
func ParseConfigureNotify(b []byte) ConfigureNotifyEvent {
	return ConfigureNotifyEvent{
		Event:            le.Uint32(b[4:]),
		Window:           le.Uint32(b[8:]),
		AboveSibling:     le.Uint32(b[12:]),
		X:                int16(le.Uint16(b[16:])),
		Y:                int16(le.Uint16(b[18:])),
		Width:            le.Uint16(b[20:]),
		Height:           le.Uint16(b[22:]),
		BorderWidth:      le.Uint16(b[24:]),
		OverrideRedirect: b[26] != 0,
	}
}

// EventWindow returns the window an event is about (offset 4 for all the
// events we consume: MapNotify, UnmapNotify, DestroyNotify, ConfigureNotify,
// PropertyNotify, Expose).
func EventWindow(b []byte) uint32 { return le.Uint32(b[4:]) }

// --- window-manager integration -------------------------------------------

// SendEvent delivers an event to another client, as if it came from the
// server. This is how WM_DELETE_WINDOW and the other WM_PROTOCOLS messages
// reach a window. propagate carries the third byte of the wire format.
func (c *Conn) SendEvent(dst uint32, propagate bool, eventMask uint32, event []byte) error {
	if len(event) != 32 {
		return errors.New("SendEvent: 事件必须是 32 字节")
	}
	r := newReq(25, 10)
	if propagate {
		r.u8(1, 1)
	}
	r.u32(4, dst)
	r.u32(8, eventMask)
	copy(r.b[12:], event)
	r.hi = len(r.b)
	return c.send(r.bytes())
}

// SetInputFocus moves the keyboard focus (core request 42). revertTo is
// RevertToNone/Parent/PointerRoot.
func (c *Conn) SetInputFocus(win uint32, revertTo byte, time uint32) error {
	r := newReq(42, 2)
	r.u8(1, revertTo)
	r.u32(4, win)
	r.u32(8, time)
	return c.send(r.bytes())
}

// RevertTo values of SetInputFocus.
const (
	RevertToNone        byte = 0
	RevertToPointerRoot byte = 1
	RevertToParent      byte = 2
)

// ClientMessageEvent decodes the payload of a ClientMessage: the type atom
// and, for format 32, the first data element (the protocol atom of a
// WM_PROTOCOLS message, a window id of an activation message, ...).
func ClientMessageEvent(b []byte) (window, typ, data0 uint32, format byte) {
	if len(b) < 32 {
		return 0, 0, 0, 0
	}
	return le.Uint32(b[4:]), le.Uint32(b[8:]), le.Uint32(b[12:]), b[1]
}

// NewClientMessage builds the 32-byte event body of a format-32
// ClientMessage, ready for SendEvent.
func NewClientMessage(win, typ uint32, data [5]uint32) []byte {
	b := make([]byte, 32)
	b[0], b[1] = ClientMessage, 32
	le.PutUint32(b[4:], win)
	le.PutUint32(b[8:], typ)
	for i, d := range data {
		le.PutUint32(b[12+i*4:], d)
	}
	return b
}

// ExposeCount returns the count field of an Expose event: zero means no
// further expose events of this region follow, which is when a redraw is
// worth doing.
func ExposeCount(b []byte) int {
	if len(b) < 18 {
		return 0
	}
	return int(le.Uint16(b[16:]))
}
