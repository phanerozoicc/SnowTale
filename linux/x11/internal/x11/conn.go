// Package x11 is a small, dependency-free client for the X11 wire protocol.
//
// It implements only what a full-screen overlay needs: the connection
// handshake, a handful of core requests, round trips, and event delivery.
// Every request is encoded by hand with encoding/binary; no cgo, no third
// party code. Requests are sent in the client's native byte order (the
// "l" authorization in the handshake), which is little-endian on the
// platforms this program targets.
package x11

import (
	"bufio"
	"encoding/binary"
	"errors"
	"fmt"
	"io"
	"log"
	"net"
	"os"
	"strings"
	"sync"
	"sync/atomic"
	"time"
)

// le is the byte order used for all requests (see package comment).
var le = binary.LittleEndian

// be is the byte order of the handshake and of .Xauthority files.
var be = binary.BigEndian

// debug enables raw protocol tracing on stderr (SNOWTALE_X11_DEBUG=1).
var debug = os.Getenv("SNOWTALE_X11_DEBUG") != ""

const (
	roundTripTimeout = 15 * time.Second

	replyByte      = 1
	errorByte      = 0
	keymapNotify   = 11
	genericEvent   = 35
	eventQueueSize = 4096
)

// ErrNoDisplay is returned when neither an explicit display nor $DISPLAY is set.
var ErrNoDisplay = errors.New("未设置 DISPLAY 环境变量：当前会话里没有可用的 X server")

// ---------------------------------------------------------------------------
// Errors

// Error is an error report sent by the server for one of our requests.
type Error struct {
	Code  byte
	Seq   uint16
	Value uint32
	Major byte
	Minor uint16
}

var errorNames = [...]string{
	0: "请求", 1: "Request", 2: "Value", 3: "Window", 4: "Pixmap", 5: "Atom",
	6: "Cursor", 7: "Font", 8: "Match", 9: "Drawable", 10: "Access",
	11: "Alloc", 12: "Colormap", 13: "GContext", 14: "IDChoice", 15: "Name",
	16: "Length", 17: "Implementation",
}

// Error codes from the core protocol.
const (
	ErrCodeRequest        = 1
	ErrCodeValue          = 2
	ErrCodeWindow         = 3
	ErrCodePixmap         = 4
	ErrCodeMatch          = 8
	ErrCodeDrawable       = 9
	ErrCodeAlloc          = 11
	ErrCodeGContext       = 13
	ErrCodeImplementation = 17
)

func (e *Error) Error() string {
	name := "Unknown"
	if int(e.Code) < len(errorNames) && errorNames[e.Code] != "" {
		name = errorNames[e.Code]
	}
	return fmt.Sprintf("X11 错误 %d (%s)，请求 %d.%d，资源 0x%x", e.Code, name, e.Major, e.Minor, e.Value)
}

// HasCode reports whether the error has the given code.
func (e *Error) HasCode(code byte) bool { return e != nil && e.Code == code }

// ---------------------------------------------------------------------------
// Setup information

// Format describes one pixmap format advertised by the server.
type Format struct {
	Depth, BPP, ScanlinePad byte
}

// Visual is one colormap-capable colour model.
type Visual struct {
	ID                           uint32
	Class                        byte
	BitsPerRGB                   byte
	RedMask, GreenMask, BlueMask uint32
}

// Depth lists the visuals available at one window depth.
type Depth struct {
	Depth   byte
	Visuals []Visual
}

// Screen describes one X screen (a "display" in the traditional sense).
type Screen struct {
	Root, DefaultColormap, White, Black uint32
	Width, Height, WidthMM, HeightMM    uint16
	RootVisual                          uint32
	RootDepth                           byte
	Depths                              []Depth
}

// Setup is the result of the connection handshake.
type Setup struct {
	Release, IDBase, IDMask                                      uint32
	Vendor                                                       string
	MaxReqLen                                                    uint32 // in 4-byte units
	ImageByteOrder, BitmapBitOrder, ScanlinePadUnit, ScanlinePad byte
	Screens                                                      []Screen
	Formats                                                      []Format
}

// Format returns the pixmap format for a depth, if the server has one.
func (s *Setup) Format(depth byte) (Format, bool) {
	for _, f := range s.Formats {
		if f.Depth == depth {
			return f, true
		}
	}
	return Format{}, false
}

// ---------------------------------------------------------------------------
// Connection

// Event is a raw 32-byte event (plus payload for generic events).
type Event struct {
	Type byte
	Data []byte
}

// Seq returns the sequence number of the request that generated the event.
func (e Event) Seq() uint16 { return le.Uint16(e.Data[2:]) }

// Generic reports the extension's event base and the extension's own event
// type for events delivered as "generic" events (type 35).
func (e Event) Generic() (extension, eventType byte, ok bool) {
	if e.Type != genericEvent {
		return 0, 0, false
	}
	return e.Data[1], e.Data[8], true
}

type replyMsg struct {
	data []byte
	err  error
}

// Conn is a connection to one X server.
type Conn struct {
	conn   net.Conn
	rd     *bufio.Reader
	wr     *bufio.Writer
	Setup  *Setup
	Events chan Event

	mu      sync.Mutex // guards everything below and the write buffer
	seq     uint16
	nextID  uint32
	pending map[uint16]chan *replyMsg
	deadErr error

	idStep  uint32
	display *display
	ext     map[string]Extension
	// OnError receives asynchronous protocol errors (called on the reader
	// goroutine; it must return quickly).
	OnError func(e *Error)
	// OnClose, if set, is called once when the connection dies.
	OnClose       func(err error)
	onCloseCalled int32
	droppedEvents int32
	// shmFirst is MIT-SHM's first event code once the completion events
	// are counted (WatchShmCompletions); shmDone is that count.
	shmFirst int32
	shmDone  int32
}

// Extension describes where an extension lives in the opcode/event space.
type Extension struct {
	Name       string
	Major      byte
	Minor      byte
	FirstEvent byte
	FirstError byte
}

// Connect connects to the given display ("" means $DISPLAY).
func Connect(display string) (*Conn, error) {
	if display == "" {
		display = os.Getenv("DISPLAY")
	}
	if strings.TrimSpace(display) == "" {
		return nil, ErrNoDisplay
	}
	d, err := parseDisplay(display)
	if err != nil {
		return nil, err
	}
	name, data := readAuth(d)

	var lastErr error = fmt.Errorf("无法连接到显示 %q", display)
	for _, addr := range d.addresses() {
		nc, err := net.DialTimeout(addr.network, addr.addr, 5*time.Second)
		if err != nil {
			lastErr = err
			continue
		}
		c, err := handshake(nc, name, data)
		if err != nil {
			nc.Close()
			lastErr = err
			continue
		}
		c.display = d
		return c, nil
	}
	return nil, fmt.Errorf("无法连接到 X server %s：%w", d.String(), lastErr)
}

// handshake performs the connection setup and starts the reader goroutine.
func handshake(nc net.Conn, authName, authData []byte) (*Conn, error) {
	nc.SetDeadline(time.Now().Add(roundTripTimeout))

	// The setup request: byte order, 11, 0, authorization lengths, pad2,
	// then the (padded) authorization name and data.
	req := make([]byte, 12+pad4(len(authName))+pad4(len(authData)))
	req[0] = 'l'
	le.PutUint16(req[2:], 11)
	le.PutUint16(req[6:], uint16(len(authName)))
	le.PutUint16(req[8:], uint16(len(authData)))
	copy(req[12:], authName)
	copy(req[12+pad4(len(authName)):], authData)
	if _, err := nc.Write(req); err != nil {
		return nil, err
	}

	hdr := make([]byte, 8)
	if _, err := io.ReadFull(nc, hdr); err != nil {
		return nil, fmt.Errorf("X server 未响应连接请求：%w", err)
	}
	// The prefix is in the byte order we announced: success (1) or 0, the
	// reason length on failure, the server's protocol version, and the
	// length of the additional data in 4-byte units.
	bodyLen := int(le.Uint16(hdr[6:8])) * 4
	body := make([]byte, bodyLen)
	if len(body) > 1<<20 {
		return nil, errors.New("X server 的连接应答大得离谱")
	}
	if _, err := io.ReadFull(nc, body); err != nil {
		return nil, err
	}
	if hdr[0] == 0 {
		reason := "(无说明)"
		if n := int(hdr[1]); n > 0 && n <= len(body) {
			reason = string(body[:n])
		}
		return nil, fmt.Errorf("X server 拒绝连接：%s", reason)
	}

	c := &Conn{
		conn:    nc,
		rd:      bufio.NewReaderSize(nc, 1<<16),
		wr:      bufio.NewWriterSize(nc, 1<<18),
		pending: make(map[uint16]chan *replyMsg),
		Events:  make(chan Event, eventQueueSize),
		ext:     make(map[string]Extension),
	}
	var err error
	if c.Setup, err = parseSetup(body); err != nil {
		return nil, err
	}
	c.idStep = lowbit(c.Setup.IDMask)
	nc.SetDeadline(time.Time{})
	go c.readLoop()
	return c, nil
}

func parseSetup(b []byte) (*Setup, error) {
	if len(b) < 32 {
		return nil, errors.New("连接应答过短")
	}
	s := &Setup{
		Release:         le.Uint32(b[0:]),
		IDBase:          le.Uint32(b[4:]),
		IDMask:          le.Uint32(b[8:]),
		MaxReqLen:       uint32(le.Uint16(b[18:])) * 4,
		ImageByteOrder:  b[22],
		BitmapBitOrder:  b[23],
		ScanlinePadUnit: b[24],
		ScanlinePad:     b[25],
	}
	nScreens, nFormats := int(b[20]), int(b[21])
	if nScreens == 0 || nFormats == 0 {
		return nil, errors.New("X server 没有任何屏幕或像素格式")
	}
	vendorLen := int(le.Uint16(b[16:]))
	off := 32 + vendorLen
	s.Vendor = string(b[32:off])
	off = pad4(off)
	s.Formats = make([]Format, nFormats)
	for i := range s.Formats {
		if off+8 > len(b) {
			return nil, errors.New("连接应答被截断")
		}
		s.Formats[i] = Format{Depth: b[off], BPP: b[off+1], ScanlinePad: b[off+2]}
		off += 8
	}
	s.Screens = make([]Screen, nScreens)
	for i := range s.Screens {
		if off+40 > len(b) {
			return nil, errors.New("连接应答被截断")
		}
		sc := &s.Screens[i]
		sc.Root = le.Uint32(b[off+0:])
		sc.DefaultColormap = le.Uint32(b[off+4:])
		sc.White = le.Uint32(b[off+8:])
		sc.Black = le.Uint32(b[off+12:])
		sc.Width = le.Uint16(b[off+20:])
		sc.Height = le.Uint16(b[off+22:])
		sc.WidthMM = le.Uint16(b[off+24:])
		sc.HeightMM = le.Uint16(b[off+26:])
		sc.RootVisual = le.Uint32(b[off+32:])
		sc.RootDepth = b[off+38]
		nDepths := int(b[off+39])
		off += 40
		sc.Depths = make([]Depth, nDepths)
		for j := range sc.Depths {
			if off+8 > len(b) {
				return nil, errors.New("连接应答被截断")
			}
			// DEPTH: depth, pad, number of visuals (16-bit), 4 bytes of pad.
			sc.Depths[j].Depth = b[off]
			nVis := int(le.Uint16(b[off+2:]))
			off += 8
			sc.Depths[j].Visuals = make([]Visual, nVis)
			for k := range sc.Depths[j].Visuals {
				if off+24 > len(b) {
					return nil, errors.New("连接应答被截断")
				}
				v := &sc.Depths[j].Visuals[k]
				v.ID = le.Uint32(b[off:])
				v.Class = b[off+4]
				v.BitsPerRGB = b[off+5]
				v.RedMask = le.Uint32(b[off+8:])
				v.GreenMask = le.Uint32(b[off+12:])
				v.BlueMask = le.Uint32(b[off+16:])
				off += 24
			}
		}
	}
	return s, nil
}

// NewID allocates a fresh resource identifier.
// DefaultScreen returns the index (into Setup.Screens) of the screen that the
// display name selected, i.e. the number after the final dot of DISPLAY.
func (c *Conn) DefaultScreen() int { return c.display.screen }

func (c *Conn) NewID() (uint32, error) {
	c.mu.Lock()
	defer c.mu.Unlock()
	if c.deadErr != nil {
		return 0, c.deadErr
	}
	id := c.Setup.IDBase | (c.nextID & c.Setup.IDMask)
	c.nextID += c.idStep
	if c.nextID > c.Setup.IDMask {
		return 0, errors.New("X11 资源 ID 用尽")
	}
	return id, nil
}

func lowbit(v uint32) uint32 {
	if v == 0 {
		return 1
	}
	return v & -v
}

// display describes a parsed DISPLAY string.
type display struct {
	host      string
	protocol  string
	number    string
	screen    int
	localPath string // explicit socket path (rare "unix:/path:0" forms)
	hasScreen bool
}

func (d *display) String() string {
	s := d.protocol
	if s != "" && !strings.HasSuffix(s, "/") {
		s += "/"
	}
	return fmt.Sprintf("%s%s:%s", s, d.host, d.number)
}

func pad4(n int) int { return (n + 3) &^ 3 }

// parseDisplay understands [protocol/][host]:display[.screen].
func parseDisplay(s string) (*display, error) {
	s = strings.TrimSpace(s)
	colon := strings.LastIndex(s, ":")
	if colon < 0 {
		return nil, fmt.Errorf("DISPLAY 格式不正确：%q（应为 [主机]:显示号[.屏幕号]）", s)
	}
	d := &display{}
	rest := s[colon+1:]
	if dot := strings.Index(rest, "."); dot >= 0 {
		num, scr := rest[:dot], rest[dot+1:]
		n, err := atoi(scr)
		if err != nil {
			return nil, fmt.Errorf("DISPLAY 中的屏幕号无效：%q", s)
		}
		d.screen = n
		d.number = num
	} else {
		d.number = rest
	}
	if _, err := atoi(d.number); err != nil {
		return nil, fmt.Errorf("DISPLAY 中的显示号无效：%q", s)
	}
	hostPart := s[:colon]
	if i := strings.Index(hostPart, "/"); i >= 0 {
		d.protocol, hostPart = strings.ToLower(hostPart[:i]), hostPart[i+1:]
	}
	if hostPart == "" || isLocalHost(hostPart) || d.protocol == "unix" {
		d.host = ""
	} else {
		d.host = hostPart
	}
	switch d.protocol {
	case "", "unix", "tcp", "inet", "inet6":
	default:
		return nil, fmt.Errorf("不支持的 DISPLAY 协议：%q", d.protocol)
	}
	return d, nil
}

func atoi(s string) (int, error) {
	if s == "" {
		return 0, errors.New("空")
	}
	n := 0
	for i := 0; i < len(s); i++ {
		if s[i] < '0' || s[i] > '9' {
			return 0, errors.New("非数字")
		}
		n = n*10 + int(s[i]-'0')
		if n > 1<<20 {
			return 0, errors.New("过大")
		}
	}
	return n, nil
}

func isLocalHost(h string) bool {
	switch h {
	case "localhost", "localhost.localdomain", "127.0.0.1", "::1", "[::1]":
		return true
	}
	if hn, err := os.Hostname(); err == nil && (h == hn || strings.SplitN(hn, ".", 2)[0] == h) {
		return true
	}
	return false
}

type netAddr struct{ network, addr string }

// addresses lists the sockets to try, in order of preference.
func (d *display) addresses() []netAddr {
	var out []netAddr
	if d.host == "" {
		path := "/tmp/.X11-unix/X" + d.number
		// Linux also listens in the abstract socket namespace; this works
		// even when /tmp/.X11-unix is private to another namespace.
		out = append(out, netAddr{"unix", "@" + path})
		out = append(out, netAddr{"unix", path})
		return out
	}
	return []netAddr{{"tcp", net.JoinHostPort(d.host, fmt.Sprint(6000+atoiOr0(d.number)))}}
}

func atoiOr0(s string) int {
	n, err := atoi(s)
	if err != nil {
		return 0
	}
	return n
}

// readAuth finds the MIT-MAGIC-COOKIE-1 entry for the display, if any.
func readAuth(d *display) (name, data []byte) {
	path := os.Getenv("XAUTHORITY")
	if path == "" {
		home, _ := os.UserHomeDir()
		if home == "" {
			return nil, nil
		}
		path = home + "/.Xauthority"
	}
	f, err := os.Open(path)
	if err != nil {
		return nil, nil
	}
	defer f.Close()
	b, err := io.ReadAll(f)
	if err != nil || len(b) > 16<<20 {
		return nil, nil
	}
	pos := 0
	readField := func() ([]byte, bool) {
		if pos+2 > len(b) {
			return nil, false
		}
		n := int(be.Uint16(b[pos:]))
		pos += 2
		if n > 1<<16 || pos+n > len(b) {
			return nil, false
		}
		v := b[pos : pos+n]
		pos += n
		return v, true
	}
	type entry struct {
		family uint16
		number string
		name   string
		data   []byte
	}
	var entries []entry
	for pos+2 <= len(b) {
		family := be.Uint16(b[pos:])
		pos += 2
		_, ok := readField()
		num, ok2 := readField()
		nm, ok3 := readField()
		dt, ok4 := readField()
		if !ok || !ok2 || !ok3 || !ok4 {
			break
		}
		entries = append(entries, entry{family, string(num), string(nm), dt})
	}
	const (
		familyInternet  = 0
		familyInternet6 = 6
		familyLocal     = 256
		familyWild      = 65535
	)
	for _, e := range entries {
		if e.name != "MIT-MAGIC-COOKIE-1" || (e.number != "" && e.number != d.number) {
			continue
		}
		if d.host == "" {
			if e.family == familyLocal || e.family == familyWild {
				return []byte(e.name), e.data
			}
			continue
		}
		if e.family == familyInternet || e.family == familyInternet6 || e.family == familyWild {
			return []byte(e.name), e.data
		}
	}
	return nil, nil
}

// ---------------------------------------------------------------------------
// Reader

func (c *Conn) readLoop() {
	defer close(c.Events)
	hdr := make([]byte, 32)
	for {
		if _, err := io.ReadFull(c.rd, hdr); err != nil {
			c.fail(err)
			return
		}
		switch hdr[0] {
		case errorByte:
			e := &Error{
				Code:  hdr[1],
				Seq:   le.Uint16(hdr[2:]),
				Value: le.Uint32(hdr[4:]),
				Minor: le.Uint16(hdr[8:]),
				Major: hdr[10],
			}
			if debug {
				log.Printf("[debug] X error: % x", hdr)
			}
			if !c.deliver(e.Seq, &replyMsg{err: e}) && c.OnError != nil {
				c.OnError(e)
			}
		case replyByte:
			extra := int(le.Uint32(hdr[4:])) * 4
			buf, err := readExtra(c.rd, hdr, extra)
			if err != nil {
				c.fail(err)
				return
			}
			seq := le.Uint16(hdr[2:])
			c.deliver(seq, &replyMsg{data: buf}) // unsolicited replies are dropped
		case keymapNotify:
			buf, err := readExtra(c.rd, hdr, 32)
			if err != nil {
				c.fail(err)
				return
			}
			c.pushEvent(Event{Type: keymapNotify, Data: buf})
		default:
			extra := 0
			if hdr[0] == genericEvent {
				extra = int(le.Uint32(hdr[4:])) * 4
			}
			buf, err := readExtra(c.rd, hdr, extra)
			if err != nil {
				c.fail(err)
				return
			}
			if debug {
				log.Printf("[debug] << ev % x", buf)
			}
			if atomic.LoadInt32(&c.shmFirst) != 0 && int32(buf[0]&0x7f) == atomic.LoadInt32(&c.shmFirst) {
				atomic.AddInt32(&c.shmDone, 1)
			}
			// The high bit marks events sent by another client with
			// SendEvent (WM_DELETE_WINDOW and the other WM_PROTOCOLS
			// messages arrive exactly like this).
			c.pushEvent(Event{Type: buf[0] & 0x7f, Data: buf})
		}
	}
}

func readExtra(rd io.Reader, hdr []byte, extra int) ([]byte, error) {
	if extra > 64<<20 {
		return nil, fmt.Errorf("X server 发来了过大的应答（%d 字节）", extra)
	}
	buf := make([]byte, 32+extra)
	copy(buf, hdr)
	if extra > 0 {
		if _, err := io.ReadFull(rd, buf[32:]); err != nil {
			return nil, err
		}
	}
	return buf, nil
}

// deliver routes a reply or error to the waiting round trip.
func (c *Conn) deliver(seq uint16, r *replyMsg) bool {
	c.mu.Lock()
	ch, ok := c.pending[seq]
	delete(c.pending, seq)
	c.mu.Unlock()
	if !ok {
		return false
	}
	ch <- r
	return true
}

func (c *Conn) pushEvent(ev Event) {
	select {
	case c.Events <- ev:
	default:
		// The consumer is not keeping up; dropping is better than stalling
		// the connection. This is reported in --verbose mode.
		atomic.AddInt32(&c.droppedEvents, 1)
	}
}

// DroppedEvents reports how many events were discarded because the queue was full.
func (c *Conn) DroppedEvents() int { return int(atomic.LoadInt32(&c.droppedEvents)) }

// fail marks the connection dead and wakes every waiter.
func (c *Conn) fail(err error) {
	c.mu.Lock()
	if c.deadErr == nil {
		c.deadErr = fmt.Errorf("与 X server 的连接已断开：%w", err)
	}
	dead := c.deadErr
	pending := c.pending
	c.pending = make(map[uint16]chan *replyMsg)
	c.mu.Unlock()
	c.conn.Close()
	for _, ch := range pending {
		ch <- &replyMsg{err: dead}
	}
	if c.OnClose != nil && atomic.CompareAndSwapInt32(&c.onCloseCalled, 0, 1) {
		c.OnClose(dead)
	}
}

// Err returns the error that killed the connection, if any.
func (c *Conn) Err() error {
	c.mu.Lock()
	defer c.mu.Unlock()
	return c.deadErr
}

// Close closes the connection.
func (c *Conn) Close() error {
	c.fail(io.EOF)
	return nil
}

// ---------------------------------------------------------------------------
// Writing

// seq allocates the sequence number for the next request (must hold c.mu).
func (c *Conn) nextSeqLocked() (uint16, error) {
	if c.deadErr != nil {
		return 0, c.deadErr
	}
	c.seq++
	return c.seq, nil
}

// send queues a request without waiting for a reply.
func (c *Conn) send(b []byte) error {
	c.mu.Lock()
	defer c.mu.Unlock()
	if _, err := c.nextSeqLocked(); err != nil {
		return err
	}
	if debug {
		log.Printf("[debug] >> % x", b)
	}
	_, err := c.wr.Write(b)
	if err != nil {
		c.failLocked(err)
	}
	return err
}

// Flush pushes queued requests to the server.
func (c *Conn) Flush() error {
	c.mu.Lock()
	defer c.mu.Unlock()
	if c.deadErr != nil {
		return c.deadErr
	}
	if err := c.wr.Flush(); err != nil {
		c.failLocked(err)
		return err
	}
	return nil
}

// roundTrip sends a request and waits for its reply or error.
func (c *Conn) roundTrip(b []byte) ([]byte, error) {
	c.mu.Lock()
	if _, err := c.nextSeqLocked(); err != nil {
		c.mu.Unlock()
		return nil, err
	}
	seq := c.seq
	ch := make(chan *replyMsg, 1)
	c.pending[seq] = ch
	if debug {
		log.Printf("[debug] >> % x", b)
	}
	if _, err := c.wr.Write(b); err != nil {
		delete(c.pending, seq)
		c.failLocked(err)
		c.mu.Unlock()
		return nil, err
	}
	if err := c.wr.Flush(); err != nil {
		delete(c.pending, seq)
		c.failLocked(err)
		c.mu.Unlock()
		return nil, err
	}
	c.mu.Unlock()

	timer := time.NewTimer(roundTripTimeout)
	defer timer.Stop()
	select {
	case r := <-ch:
		return r.data, r.err
	case <-timer.C:
		c.mu.Lock()
		delete(c.pending, seq)
		c.mu.Unlock()
		return nil, fmt.Errorf("X server 在 %v 内没有应答", roundTripTimeout)
	}
}

func (c *Conn) failLocked(err error) {
	if c.deadErr == nil {
		c.deadErr = fmt.Errorf("与 X server 的连接已断开：%w", err)
	}
	c.conn.Close()
	// Waiters are released by fail(); call it asynchronously to avoid
	// re-locking here. There is at most one transition, so the CAS in
	// fail() keeps this safe.
	go c.fail(err)
}

// MaxRequestSize is the largest request (in bytes) the server accepts.
func (c *Conn) MaxRequestSize() int {
	n := c.Setup.MaxReqLen * 4
	if n == 0 || n > 65535*4 {
		n = 65535 * 4
	}
	return int(n)
}
