package app

import (
	"fmt"
	"log"
	"time"

	"github.com/zeyu-snowtale/SnowTale/linux/x11/internal/x11"
)

// transport moves rendered rectangles to the X server.
//
// With the MIT-SHM extension the pixels travel through a SysV shared memory
// segment instead of the socket, so a rectangle costs only a 40-byte
// request. The segment is split into zones; every frame fills one zone and
// a zone is not reused before the server has reported that it finished the
// frame that used it (a ShmCompletion event, asked for by a tiny extra
// upload at the end of the frame). The completion events are counted where
// they arrive, on the connection's reader goroutine, so the count is right
// even when the event queue overflows. While the server is behind with its
// confirmations the pixels of the next frames go through the socket, as
// without MIT-SHM or for rectangles that do not fit in a zone.
type transport struct {
	c     *x11.Conn
	shm   bool
	mem   *x11.SharedMem
	seg   uint32
	zones int
	size  int // bytes per zone
	zone  int // zone of the current frame
	used  int // bytes used in the current zone

	// The server answers barriers in order, so counting is enough:
	// lastUse[z] is the number of barriers sent up to and including the
	// frame that used zone z, and the zone is free once as many
	// completion events have arrived. sentAt holds, oldest first, when
	// the barriers that are not confirmed yet were sent.
	lastUse []int
	sent    int
	sentAt  []time.Time
	// late is set when a completion did not arrive in time: until the
	// server has caught up, put uses the socket.
	late     bool
	good     int           // frames that started with every earlier frame confirmed, since the last late completion
	relapse  int           // late completions in a row with fewer than two good frames in between
	timeouts int           // late completions in total
	slowest  time.Duration // the slowest completion

	// enabled records that the shared memory path was set up, for the
	// statistics.
	enabled bool

	barrierPix, barrierGC uint32
	depth                 byte

	shmRects, sockRects int
}

// zoneAttempts are tried from the largest: systems with a small shared
// memory limit still get the smaller layouts.
var zoneAttempts = [...]struct{ size, count int }{
	{8 << 20, 3}, {4 << 20, 3}, {2 << 20, 2}, {1 << 20, 1},
}

const (
	completionTimeout = 2 * time.Second
	// giveUpRelapses late completions in a row, with fewer than two good
	// frames in between, mean that the server cannot keep up with the
	// confirmations: the shared memory is given up for good.
	giveUpRelapses = 2
)

// newTransport prepares pixel transport for windows of the given depth.
func newTransport(c *x11.Conn, root uint32, depth byte) *transport {
	t := &transport{c: c, depth: depth}
	t.initSHM(root)
	return t
}

// initSHM tries to enable the shared memory path; on any problem the
// transport silently stays on the socket path.
func (t *transport) initSHM(root uint32) {
	c := t.c
	if err := c.WatchShmCompletions(); err != nil {
		log.Printf("X server 没有 MIT-SHM 扩展，像素将通过 socket 传输")
		return
	}
	for _, a := range zoneAttempts {
		mem, err := x11.NewSharedMem(a.size * a.count)
		if err != nil {
			continue
		}
		seg, err := c.NewID()
		if err == nil {
			err = c.ShmAttach(seg, int32(mem.ID), false)
		}
		if err == nil {
			// A round trip waits for the server: if it may not attach the
			// segment (not a local connection) the error shows up here.
			err = c.GetInputFocus()
		}
		if err != nil {
			mem.Destroy()
			log.Printf("无法使用共享内存（%v），像素将通过 socket 传输", err)
			return
		}
		// The server has attached the segment: mark it for removal so it
		// cannot outlive us, but keep our mapping.
		mem.Release()
		t.mem, t.seg, t.zones, t.size = mem, seg, a.count, a.size
		break
	}
	if t.mem == nil {
		log.Printf("无法创建共享内存段，像素将通过 socket 传输")
		return
	}
	// Resources for the end-of-frame barrier: a 1×1 upload with
	// sendEvent set, which produces the completion event.
	t.barrierPix, _ = c.NewID()
	t.barrierGC, _ = c.NewID()
	err := c.CreatePixmap(t.barrierPix, root, 1, 1, t.depth)
	if err == nil {
		err = c.CreateGC(t.barrierGC, t.barrierPix, &x11.Values{})
	}
	if err != nil {
		t.abandon()
		return
	}
	t.lastUse = make([]int, t.zones)
	t.sentAt = make([]time.Time, 0, t.zones+1)
	t.shm, t.enabled = true, true
}

// closeSHM waits briefly for the frames still in flight and releases the
// shared memory.
func (t *transport) closeSHM() {
	if !t.shm {
		return
	}
	t.flush()
	t.abandon()
}

// abandon releases the shared memory right away. The server keeps its own
// attachment until it disconnects, so frames it is still reading stay valid.
func (t *transport) abandon() {
	t.shm = false
	t.c.FreeGC(t.barrierGC)
	t.c.FreePixmap(t.barrierPix)
	t.c.ShmDetach(t.seg)
	t.mem.Destroy()
	t.mem = nil
}

// flush waits, for at most completionTimeout, until the server has finished
// the frames that used the shared memory.
func (t *transport) flush() {
	deadline := time.Now().Add(completionTimeout)
	for t.completions() < t.sent && time.Now().Before(deadline) {
		time.Sleep(2 * time.Millisecond)
	}
}

// completions returns how many barriers the server has confirmed.
func (t *transport) completions() int { return t.c.ShmCompletions() }

// beginFrame selects the zone for the next frame. It returns false when the
// zone is still in use by the server; call pollBegin until it returns true
// (the completion of an earlier frame may have arrived), or give up with
// beginTimedOut.
func (t *transport) beginFrame() bool {
	if !t.shm {
		return true
	}
	t.zone = (t.zone + 1) % t.zones
	t.used = 0
	if t.note() >= t.sent {
		t.good++
	}
	return t.pollBegin()
}

// pollBegin reports whether the current frame may go on: the zone is free,
// or the pixels will take the socket because the server is behind with its
// confirmations.
func (t *transport) pollBegin() bool {
	if !t.shm {
		return true
	}
	d := t.note()
	if t.late {
		if d < t.sent {
			return true
		}
		t.late = false
	}
	return d >= t.lastUse[t.zone]
}

// beginTimedOut records that the server did not confirm the previous frames
// in time. The zones are left alone until the confirmations arrive.
func (t *transport) beginTimedOut() {
	if !t.shm {
		return
	}
	t.timeouts++
	t.late = true
	if t.good < 2 {
		t.relapse++
	} else {
		t.relapse = 0
	}
	t.good = 0
	if t.relapse >= giveUpRelapses {
		log.Printf("X server 的确认总是迟到，放弃共享内存传输，改用 socket")
		t.abandon()
		return
	}
	if t.timeouts == 1 || t.timeouts%10 == 0 {
		log.Printf("等待 X server 的共享内存回执超时（第 %d 次）：服务器追上之前，像素改走 socket", t.timeouts)
	}
}

// end finishes a frame: the barrier upload makes the server send one
// completion event once every rectangle of the frame is on screen.
func (t *transport) end() error {
	if !t.shm || t.used == 0 {
		return nil
	}
	t.sent++
	t.lastUse[t.zone] = t.sent
	t.sentAt = append(t.sentAt, time.Now())
	return t.c.ShmPutImage(t.barrierPix, t.barrierGC, t.seg, uint32(t.zone*t.size),
		1, 1, 0, 0, 1, 1, 0, 0, t.depth, true)
}

// note takes notice of the completion events that arrived since the last
// call and returns how many there are in total.
func (t *transport) note() int {
	d := t.completions()
	k := d - (t.sent - len(t.sentAt)) // newly confirmed frames
	if k <= 0 {
		return d
	}
	if k > len(t.sentAt) {
		k = len(t.sentAt)
	}
	now := time.Now()
	for _, at := range t.sentAt[:k] {
		if l := now.Sub(at); l > t.slowest {
			t.slowest = l
		}
	}
	t.sentAt = t.sentAt[:copy(t.sentAt, t.sentAt[k:])]
	return d
}

// reserve allocates w×h·4 bytes in the current zone for the rectangle at
// (dstX, dstY): rendering writes straight into the shared memory instead
// of a scratch copy. It returns the slice, the segment offset for the
// upload and true, or false when the rectangle cannot ride the shared
// memory this frame — the caller falls back to scratch + put.
func (t *transport) reserve(w, h, dstX, dstY int) ([]byte, uint32, bool) {
	if !t.shm || t.late {
		return nil, 0, false
	}
	need := w * h * 4
	if t.used+need > t.size || w > 65535 || h > 65535 ||
		dstX < -32768 || dstX > 32767 || dstY < -32768 || dstY > 32767 {
		return nil, 0, false
	}
	off := t.zone*t.size + t.used
	t.used += (need + 3) &^ 3
	t.shmRects++
	return t.mem.Data[off : off+need : off+need], uint32(off), true
}

// putReserved uploads the rectangle a successful reserve rendered into
// the zone.
func (t *transport) putReserved(drawable, gc uint32, dstX, dstY int, depth byte, off uint32, w, h int) error {
	return t.c.ShmPutImage(drawable, gc, t.seg, off, uint16(w), uint16(h),
		0, 0, uint16(w), uint16(h), uint16(int16(dstX)), uint16(int16(dstY)), depth, false)
}

// put uploads a w×h image (4 bytes per pixel, no padding) to (dstX, dstY).
// depth must be the depth of the drawable: 24 for the shape-mode window,
// 32 for the ARGB window (the server rejects a mismatch with BadMatch).
func (t *transport) put(drawable, gc uint32, dstX, dstY int, depth byte, pix []byte, w, h int) error {
	if t.shm && !t.late {
		need := w * h * 4
		if t.used+need <= t.size && w <= 65535 && h <= 65535 && dstX >= -32768 && dstX <= 32767 && dstY >= -32768 && dstY <= 32767 {
			off := t.zone*t.size + t.used
			copy(t.mem.Data[off:off+need], pix)
			t.used += (need + 3) &^ 3
			t.shmRects++
			return t.c.ShmPutImage(drawable, gc, t.seg, uint32(off), uint16(w), uint16(h),
				0, 0, uint16(w), uint16(h), uint16(int16(dstX)), uint16(int16(dstY)), depth, false)
		}
	}
	t.sockRects++
	return t.c.PutImage(drawable, gc, dstX, dstY, &x11.Image{
		Width: w, Height: h, Depth: depth, Data: pix, Stride: w * 4,
	})
}

// stats returns how many rectangles went through shared memory and the socket.
func (t *transport) stats() (shm, sock int) { return t.shmRects, t.sockRects }

// String describes the transport for the log.
func (t *transport) String() string {
	if t.shm {
		return fmt.Sprintf("共享内存（%d 个 %d MB 区域）", t.zones, t.size>>20)
	}
	return "socket"
}
