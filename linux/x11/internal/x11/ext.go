package x11

// Extensions used by the overlay: SHAPE, RANDR, MIT-SHM, MIT-SCREEN-SAVER
// and COMPOSITE. Only the handful of requests we need are implemented.
//
// Layouts follow the protocol descriptions (xcbproto). Requests and replies
// are in the client's byte order (little-endian).

import (
	"fmt"
	"sync/atomic"
)

// errExt is returned when a required extension is missing.
func errExt(name string) error { return fmt.Errorf("X server 不支持 %s 扩展", name) }

// extension opcode lookup with a helpful error.
func (c *Conn) opcode(name string) (byte, error) {
	e, ok, err := c.Extension(name)
	if err != nil {
		return 0, err
	}
	if !ok {
		return 0, errExt(name)
	}
	return e.Major, nil
}

// errEventBase returns the first event number of an extension.
func (c *Conn) eventBase(name string) (byte, error) {
	e, ok, err := c.Extension(name)
	if err != nil {
		return 0, err
	}
	if !ok {
		return 0, errExt(name)
	}
	return e.FirstEvent, nil
}

// extReq builds a request header for an extension.
func extReq(op byte, minor byte, words int) *req {
	r := newReq(op, words)
	r.u8(1, minor)
	return r
}

// ---------------------------------------------------------------- SHAPE ----

// Shape region kinds, operations and ordering.
const (
	ShapeBounding byte = 0
	ShapeClip     byte = 1
	ShapeInput    byte = 2

	ShapeSet       byte = 0
	ShapeUnion     byte = 1
	ShapeIntersect byte = 2
	ShapeSubtract  byte = 3
	ShapeInvert    byte = 4

	ShapeUnsorted byte = 0
	ShapeYSorted  byte = 1
	ShapeYXBanded byte = 2
)

// ShapeQueryVersion returns the server's SHAPE version.
func (c *Conn) ShapeQueryVersion() (major, minor uint16, err error) {
	op, err := c.opcode("SHAPE")
	if err != nil {
		return 0, 0, err
	}
	rep, err := c.roundTrip(extReq(op, 0, 0).bytes())
	if err != nil {
		return 0, 0, err
	}
	return le.Uint16(rep[8:]), le.Uint16(rep[10:]), nil
}

// ShapeRectangles sets a window region from a list of rectangles. The
// rectangles are sent YX BAND sorted only if the caller guarantees it;
// Unsorted is always accepted.
func (c *Conn) ShapeRectangles(win uint32, kind, op byte, xOff, yOff int16, rects []Rect, ordering byte) error {
	code, err := c.opcode("SHAPE")
	if err != nil {
		return err
	}
	per := (c.MaxRequestSize() - 16) / 8
	if per < 1 {
		per = 1
	}
	// An empty list must still be sent: ShapeSet with zero rectangles
	// removes the shape completely.
	start := 0
	for {
		end := imin(start+per, len(rects))
		n := end - start
		b := make([]byte, 16+8*n)
		b[0], b[1] = code, 1
		le.PutUint16(b[2:], uint16(len(b)/4))
		b[4], b[5], b[6] = op, kind, ordering
		le.PutUint32(b[8:], win)
		le.PutUint16(b[12:], uint16(xOff))
		le.PutUint16(b[14:], uint16(yOff))
		off := 16
		for _, rc := range rects[start:end] {
			le.PutUint16(b[off:], uint16(rc.X))
			le.PutUint16(b[off+2:], uint16(rc.Y))
			le.PutUint16(b[off+4:], rc.Width)
			le.PutUint16(b[off+6:], rc.Height)
			off += 8
		}
		if start > 0 {
			b[4] = ShapeUnion
		}
		if err := c.send(b); err != nil {
			return err
		}
		if end >= len(rects) {
			break
		}
		start = end
	}
	return nil
}

// ShapeSelectInput asks for ShapeNotify events (we do not use them yet).
func (c *Conn) ShapeSelectInput(win uint32, enable bool) error {
	code, err := c.opcode("SHAPE")
	if err != nil {
		return err
	}
	r := extReq(code, 6, 2)
	r.u32(4, win)
	if enable {
		r.u8(8, 1)
	} else {
		r.u8(8, 0)
	}
	return c.send(r.bytes())
}

// ShapeQueryExtents returns the current bounding and clip extents.
func (c *Conn) ShapeQueryExtents(win uint32) (bounding Rect, clip Rect, err error) {
	code, err := c.opcode("SHAPE")
	if err != nil {
		return
	}
	r := extReq(code, 5, 1)
	r.u32(4, win)
	rep, err := c.roundTrip(r.bytes())
	if err != nil {
		return
	}
	// xShapeQueryExtentsReply: boundingShaped at 8, clipShaped at 9, then the
	// bounding extents at 12 and the clip extents at 20.
	bounding = Rect{int16(le.Uint16(rep[12:])), int16(le.Uint16(rep[14:])), le.Uint16(rep[16:]), le.Uint16(rep[18:])}
	clip = Rect{int16(le.Uint16(rep[20:])), int16(le.Uint16(rep[22:])), le.Uint16(rep[24:]), le.Uint16(rep[26:])}
	return
}

// ShapeGetRectangles returns one of a window's regions.
func (c *Conn) ShapeGetRectangles(win uint32, kind byte) ([]Rect, error) {
	code, err := c.opcode("SHAPE")
	if err != nil {
		return nil, err
	}
	r := extReq(code, 8, 2)
	r.u32(4, win)
	r.u8(8, kind)
	rep, err := c.roundTrip(r.bytes())
	if err != nil {
		return nil, err
	}
	n := int(le.Uint32(rep[8:])) // nrects is a CARD32
	out := make([]Rect, n)
	for i := range out {
		off := 32 + 8*i
		out[i] = Rect{int16(le.Uint16(rep[off:])), int16(le.Uint16(rep[off+2:])), le.Uint16(rep[off+4:]), le.Uint16(rep[off+6:])}
	}
	return out, nil
}

// ---------------------------------------------------------------- RANDR ----

// RandR connection / status constants.
const (
	RRConnected    byte = 0
	RRDisconnected byte = 1
	RRUnknown      byte = 2

	RRStatusSuccess           byte = 0
	RRStatusInvalidConfigTime byte = 1
	RRStatusInvalidTime       byte = 2
	RRStatusFailed            byte = 3

	RRNotifyCrtcChange       byte = 0
	RRNotifyOutputChange     byte = 1
	RRNotifyOutputProperty   byte = 2
	RRNotifyProviderChange   byte = 3
	RRNotifyProviderProperty byte = 4
	RRNotifyResourceChange   byte = 5

	// SelectInput mask: screen changes plus CRTC/output changes.
	RRNotifyMaskScreenChange uint16 = 1
	RRNotifyMaskCrtcChange   uint16 = 2
	RRNotifyMaskOutputChange uint16 = 4
)

// RRMode is a mode line advertised by the server.
type RRMode struct {
	ID     uint32
	Width  uint16
	Height uint16
	Name   string
}

// RRResources is a GetScreenResources(Current) reply.
type RRResources struct {
	Timestamp       uint32
	ConfigTimestamp uint32
	Crtcs           []uint32
	Outputs         []uint32
	Modes           []RRMode
}

// RRCrtc is a GetCrtcInfo reply.
type RRCrtc struct {
	X, Y          int16
	Width, Height uint16
	Mode          uint32
	Outputs       []uint32
}

// RROutput is a GetOutputInfo reply.
type RROutput struct {
	Connection byte
	Crtc       uint32
	MmWidth    uint32
	MmHeight   uint32
	Name       string
}

// RandRQueryVersion negotiates the protocol version.
func (c *Conn) RandRQueryVersion(wantMajor, wantMinor uint32) (major, minor uint32, err error) {
	op, err := c.opcode("RANDR")
	if err != nil {
		return 0, 0, err
	}
	r := extReq(op, 0, 2)
	r.u32(4, wantMajor)
	r.u32(8, wantMinor)
	rep, err := c.roundTrip(r.bytes())
	if err != nil {
		return 0, 0, err
	}
	return le.Uint32(rep[8:]), le.Uint32(rep[12:]), nil
}

// RandRSelectInput subscribes a window to RandR events. The mask uses
// RRNotifyMask* bits; ScreenChangeNotify is always delivered.
func (c *Conn) RandRSelectInput(win uint32, mask uint16) error {
	op, err := c.opcode("RANDR")
	if err != nil {
		return err
	}
	r := extReq(op, 4, 2)
	r.u32(4, win)
	r.u16(8, mask)
	return c.send(r.bytes())
}

func parseResources(rep []byte) *RRResources {
	res := &RRResources{
		Timestamp:       le.Uint32(rep[8:]),
		ConfigTimestamp: le.Uint32(rep[12:]),
	}
	nCrtcs, nOutputs, nModes := int(le.Uint16(rep[16:])), int(le.Uint16(rep[18:])), int(le.Uint16(rep[20:]))
	namesLen := int(le.Uint16(rep[22:]))
	off := 32
	res.Crtcs = make([]uint32, nCrtcs)
	for i := range res.Crtcs {
		res.Crtcs[i] = le.Uint32(rep[off:])
		off += 4
	}
	res.Outputs = make([]uint32, nOutputs)
	for i := range res.Outputs {
		res.Outputs[i] = le.Uint32(rep[off:])
		off += 4
	}
	names := rep[off+32*nModes:]
	if len(names) > namesLen {
		names = names[:namesLen]
	}
	res.Modes = make([]RRMode, nModes)
	for i := range res.Modes {
		m := &res.Modes[i]
		m.ID = le.Uint32(rep[off:])
		m.Width = le.Uint16(rep[off+4:])
		m.Height = le.Uint16(rep[off+6:])
		nameLen := int(le.Uint16(rep[off+24:])) // xRRModeInfo: nameLength at +24
		off += 32
		if nameLen <= len(names) {
			m.Name = string(names[:nameLen])
			names = names[nameLen:]
		}
	}
	return res
}

// RandRGetScreenResources lists CRTCs, outputs and modes of a screen.
func (c *Conn) RandRGetScreenResources(root uint32) (*RRResources, error) {
	return c.rrResources(root, 8)
}

// RandRGetScreenResourcesCurrent is the non-invalidating variant (>= 1.3).
func (c *Conn) RandRGetScreenResourcesCurrent(root uint32) (*RRResources, error) {
	return c.rrResources(root, 25)
}

func (c *Conn) rrResources(root uint32, minor byte) (*RRResources, error) {
	op, err := c.opcode("RANDR")
	if err != nil {
		return nil, err
	}
	r := extReq(op, minor, 1)
	r.u32(4, root)
	rep, err := c.roundTrip(r.bytes())
	if err != nil {
		return nil, err
	}
	return parseResources(rep), nil
}

// RandRGetOutputInfo describes one output (connector).
func (c *Conn) RandRGetOutputInfo(output, configTimestamp uint32) (*RROutput, error) {
	op, err := c.opcode("RANDR")
	if err != nil {
		return nil, err
	}
	r := extReq(op, 9, 2)
	r.u32(4, output)
	r.u32(8, configTimestamp)
	rep, err := c.roundTrip(r.bytes())
	if err != nil {
		return nil, err
	}
	if rep[1] != RRStatusSuccess {
		return nil, fmt.Errorf("RandR GetOutputInfo 失败（状态 %d）", rep[1])
	}
	// xRRGetOutputInfoReply: status at 1; timestamp at 8, crtc at 12, mmWidth at 16,
	// mmHeight at 20, connection at 24, subpixelOrder at 25, nCrtcs at 26, nModes at
	// 28, nPreferred at 30, nClones at 32, nameLength at 34. The fixed part is 36
	// bytes and is not padded: crtcs, modes, clones and the name follow at 36. The
	// server always answers in this layout, whichever RandR version was negotiated.
	nCrtcs, nModes, nClones := int(le.Uint16(rep[26:])), int(le.Uint16(rep[28:])), int(le.Uint16(rep[32:]))
	nameLen := int(le.Uint16(rep[34:]))
	off := 36 + 4*(nCrtcs+nModes+nClones)
	o := &RROutput{
		Crtc:       le.Uint32(rep[12:]),
		MmWidth:    le.Uint32(rep[16:]),
		MmHeight:   le.Uint32(rep[20:]),
		Connection: rep[24],
	}
	if off+nameLen <= len(rep) {
		o.Name = string(rep[off : off+nameLen])
	}
	return o, nil
}

// RandRGetOutputPrimary returns the output RandR marks as the primary monitor
// of a screen (RandR ≥ 1.3), or 0 when the server has none.
func (c *Conn) RandRGetOutputPrimary(root uint32) (uint32, error) {
	op, err := c.opcode("RANDR")
	if err != nil {
		return 0, err
	}
	// xRRGetOutputPrimaryReq: the window; xRRGetOutputPrimaryReply: the output at 8.
	r := extReq(op, 31, 1)
	r.u32(4, root)
	rep, err := c.roundTrip(r.bytes())
	if err != nil {
		return 0, err
	}
	return le.Uint32(rep[8:]), nil
}

// RandRGetCrtcInfo describes one CRTC (scan-out: position and mode).
func (c *Conn) RandRGetCrtcInfo(crtc, configTimestamp uint32) (*RRCrtc, error) {
	op, err := c.opcode("RANDR")
	if err != nil {
		return nil, err
	}
	r := extReq(op, 20, 2)
	r.u32(4, crtc)
	r.u32(8, configTimestamp)
	rep, err := c.roundTrip(r.bytes())
	if err != nil {
		return nil, err
	}
	if rep[1] != RRStatusSuccess {
		return nil, fmt.Errorf("RandR GetCrtcInfo 失败（状态 %d）", rep[1])
	}
	// xRRGetCrtcInfoReply: status at 1; timestamp at 8, x at 12, y at 14, width at
	// 16, height at 18, mode at 20, rotation at 24, rotations at 26, nOutput at 28,
	// nPossibleOutput at 30; the outputs follow at 32.
	nOut := int(le.Uint16(rep[28:]))
	cc := &RRCrtc{
		X:      int16(le.Uint16(rep[12:])),
		Y:      int16(le.Uint16(rep[14:])),
		Width:  le.Uint16(rep[16:]),
		Height: le.Uint16(rep[18:]),
		Mode:   le.Uint32(rep[20:]),
	}
	cc.Outputs = make([]uint32, nOut)
	for i := range cc.Outputs {
		cc.Outputs[i] = le.Uint32(rep[32+4*i:])
	}
	return cc, nil
}

// RRScreenChange is the payload of a ScreenChangeNotify event.
type RRScreenChange struct {
	Root            uint32
	ConfigTimestamp uint32
	Width, Height   uint16
}

// ParseScreenChangeNotify decodes a RandR ScreenChangeNotify event.
func ParseScreenChangeNotify(b []byte) RRScreenChange {
	return RRScreenChange{
		ConfigTimestamp: le.Uint32(b[8:]),
		Root:            le.Uint32(b[12:]),
		Width:           le.Uint16(b[24:]),
		Height:          le.Uint16(b[26:]),
	}
}

// RRNotifySubCode returns the sub-code of a RandR Notify generic event.
func RRNotifySubCode(b []byte) byte { return b[9] }

// RandREventBase returns the RandR extension's first event code.
func (c *Conn) RandREventBase() (byte, error) { return c.eventBase("RANDR") }

// ------------------------------------------------------------ MIT-SHM ----

// ShmVersion is a ShmQueryVersion reply.
type ShmVersion struct {
	Major, Minor  uint16
	SharedPixmaps bool
	PixmapFormat  byte
}

// ShmQueryVersion returns the server's MIT-SHM version.
func (c *Conn) ShmQueryVersion() (*ShmVersion, error) {
	op, err := c.opcode("MIT-SHM")
	if err != nil {
		return nil, err
	}
	rep, err := c.roundTrip(extReq(op, 0, 0).bytes())
	if err != nil {
		return nil, err
	}
	return &ShmVersion{
		Major:         le.Uint16(rep[8:]),
		Minor:         le.Uint16(rep[10:]),
		SharedPixmaps: rep[1] != 0, // BOOL right after the reply determinant
		PixmapFormat:  rep[16],
	}, nil
}

// ShmAttach attaches a SysV shared memory segment to the connection.
func (c *Conn) ShmAttach(shmseg uint32, shmid int32, readOnly bool) error {
	op, err := c.opcode("MIT-SHM")
	if err != nil {
		return err
	}
	r := extReq(op, 1, 3)
	r.u32(4, shmseg)
	r.u32(8, uint32(shmid))
	if readOnly {
		r.u8(12, 1)
	} else {
		r.u8(12, 0)
	}
	return c.send(r.bytes())
}

// ShmDetach stops the server from using a segment.
func (c *Conn) ShmDetach(shmseg uint32) error {
	op, err := c.opcode("MIT-SHM")
	if err != nil {
		return err
	}
	r := extReq(op, 2, 1)
	r.u32(4, shmseg)
	return c.send(r.bytes())
}

// ShmPutImage copies a sub-rectangle of an image living in shared memory
// to a drawable. The image is totalW × totalH pixels at segment offset
// (offset must be a multiple of 4); scanlines are padded to 32 bits.
func (c *Conn) ShmPutImage(drawable, gc, shmseg, offset uint32, totalW, totalH, srcX, srcY, srcW, srcH, dstX, dstY uint16, depth byte, sendEvent bool) error {
	code, err := c.opcode("MIT-SHM")
	if err != nil {
		return err
	}
	b := make([]byte, 40)
	b[0], b[1] = code, 3
	le.PutUint16(b[2:], 10) // 40 bytes / 4 (the header counts too)
	le.PutUint32(b[4:], drawable)
	le.PutUint32(b[8:], gc)
	le.PutUint16(b[12:], totalW)
	le.PutUint16(b[14:], totalH)
	le.PutUint16(b[16:], srcX)
	le.PutUint16(b[18:], srcY)
	le.PutUint16(b[20:], srcW)
	le.PutUint16(b[22:], srcH)
	le.PutUint16(b[24:], dstX)
	le.PutUint16(b[26:], dstY)
	b[28] = depth
	b[29] = ImageFormatZPixmap
	if sendEvent {
		b[30] = 1
	}
	le.PutUint32(b[32:], shmseg)
	le.PutUint32(b[36:], offset)
	return c.send(b)
}

// ShmCompletion is a ShmCompletion event: the server finished reading
// a shared-memory image.
type ShmCompletion struct {
	Drawable uint32
	Shmseg   uint32
	Offset   uint32
}

// ParseShmCompletion decodes a ShmCompletion event.
func ParseShmCompletion(b []byte) ShmCompletion {
	return ShmCompletion{
		Drawable: le.Uint32(b[4:]),
		Shmseg:   le.Uint32(b[12:]),
		Offset:   le.Uint32(b[16:]),
	}
}

// ShmEventBase returns MIT-SHM's first event code (ShmCompletion).
func (c *Conn) ShmEventBase() (byte, error) { return c.eventBase("MIT-SHM") }

// WatchShmCompletions makes the connection count the ShmCompletion events
// as they arrive, on the reader goroutine, so that the count stays right
// even when the event queue overflows and events are dropped.
func (c *Conn) WatchShmCompletions() error {
	b, err := c.ShmEventBase()
	if err != nil {
		return err
	}
	atomic.StoreInt32(&c.shmDone, 0)
	atomic.StoreInt32(&c.shmFirst, int32(b))
	return nil
}

// ShmCompletions returns how many ShmCompletion events have arrived since
// WatchShmCompletions was called.
func (c *Conn) ShmCompletions() int { return int(atomic.LoadInt32(&c.shmDone)) }

// ------------------------------------------------------ MIT-SCREEN-SAVER ----

// ScreenSaver states.
const (
	SaverOff      byte = 0
	SaverOn       byte = 1
	SaverCycle    byte = 2
	SaverDisabled byte = 3 // the server's screen saver is switched off (xset s off)
)

// SaverInfo is a ScreenSaver QueryInfo reply.
type SaverInfo struct {
	State            byte
	SaverWindow      uint32
	MsUntilServer    uint32
	MsSinceUserInput uint32
}

// SaverQueryVersion returns the MIT-SCREEN-SAVER version.
func (c *Conn) SaverQueryVersion() (major, minor byte, err error) {
	op, err := c.opcode("MIT-SCREEN-SAVER")
	if err != nil {
		return 0, 0, err
	}
	r := extReq(op, 0, 1)
	r.u8(4, 1)
	r.u8(5, 1)
	rep, err := c.roundTrip(r.bytes())
	if err != nil {
		return 0, 0, err
	}
	return rep[8], rep[9], nil
}

// SaverQueryInfo reports how long the user has been idle and whether the
// screen saver is active.
func (c *Conn) SaverQueryInfo(drawable uint32) (*SaverInfo, error) {
	op, err := c.opcode("MIT-SCREEN-SAVER")
	if err != nil {
		return nil, err
	}
	r := extReq(op, 1, 1)
	r.u32(4, drawable)
	rep, err := c.roundTrip(r.bytes())
	if err != nil {
		return nil, err
	}
	// xScreenSaverQueryInfoReply: state at 1, window at 8, tilOrSince at 12, idle at
	// 16, eventMask at 20, kind at 24.
	return &SaverInfo{
		State:            rep[1],
		SaverWindow:      le.Uint32(rep[8:]),
		MsUntilServer:    le.Uint32(rep[12:]),
		MsSinceUserInput: le.Uint32(rep[16:]),
	}, nil
}

// ------------------------------------------------------------ COMPOSITE ----

// CompositeQueryVersion returns the COMPOSITE version (for diagnostics).
func (c *Conn) CompositeQueryVersion() (major, minor uint32, err error) {
	op, err := c.opcode("COMPOSITE")
	if err != nil {
		return 0, 0, err
	}
	r := extReq(op, 0, 2)
	r.u32(4, 1)
	r.u32(8, 1)
	rep, err := c.roundTrip(r.bytes())
	if err != nil {
		return 0, 0, err
	}
	return le.Uint32(rep[8:]), le.Uint32(rep[12:]), nil
}
