package x11

import (
	"bufio"
	"encoding/hex"
	"io"
	"reflect"
	"strings"
	"sync"
	"testing"
	"time"
)

// fakeConn is a connection to no server: every round trip is answered with the
// next of the replies (with 64 zero bytes once they are used up). The caller
// must call stop before the test returns.
func fakeConn(replies ...[]byte) (c *Conn, stop func()) {
	c = &Conn{
		wr:      bufio.NewWriter(io.Discard),
		pending: map[uint16]chan *replyMsg{},
		Setup: &Setup{
			MaxReqLen: 65535, // in 4-byte units
			Formats:   []Format{{Depth: 24, BPP: 32, ScanlinePad: 32}},
		},
		ext: map[string]Extension{
			"SHAPE":            {Name: "SHAPE", Major: 129, FirstEvent: 64},
			"RANDR":            {Name: "RANDR", Major: 140, FirstEvent: 89},
			"MIT-SHM":          {Name: "MIT-SHM", Major: 130, FirstEvent: 65},
			"MIT-SCREEN-SAVER": {Name: "MIT-SCREEN-SAVER", Major: 131, FirstEvent: 66},
			"Composite":        {Name: "Composite", Major: 132},
		},
	}
	done := make(chan struct{})
	var wg sync.WaitGroup
	wg.Add(1)
	go func() {
		defer wg.Done()
		seen := map[uint16]bool{}
		i := 0
		for {
			select {
			case <-done:
				return
			default:
			}
			c.mu.Lock()
			for seq, ch := range c.pending {
				if !seen[seq] {
					seen[seq] = true
					data := make([]byte, 64)
					if i < len(replies) {
						data = replies[i]
					}
					i++
					ch <- &replyMsg{data: data}
				}
			}
			c.mu.Unlock()
			time.Sleep(time.Millisecond)
		}
	}()
	return c, func() {
		close(done)
		wg.Wait()
	}
}

// wire decodes a reply as it was captured from a server (spaces allowed).
func wire(t *testing.T, s string) []byte {
	t.Helper()
	b, err := hex.DecodeString(strings.ReplaceAll(s, " ", ""))
	if err != nil {
		t.Fatalf("bad hex in the test: %v", err)
	}
	return b
}

// The replies below were captured from a real X server (Xorg 21.1, NVIDIA driver,
// HDMI-0 above eDP-1-1). A test server with a single screen never showed that the
// RandR, SHAPE and MIT-SCREEN-SAVER readers were four bytes off: every reply looked
// empty or wrong, and the program fell back to "the whole screen is one monitor".
const (
	rrOutputHDMI0 = "01 00 04 00 23 00 00 00 a3 cf 11 07 b8 01 00 00 10 02 00 00 29 01 00 00 00 00 04 00" +
		" 1c 00 01 00 00 00 06 00 b8 01 00 00 b9 01 00 00 ba 01 00 00 bb 01 00 00" +
		" bd 01 00 00 be 01 00 00 bf 01 00 00 c0 01 00 00 c1 01 00 00 c2 01 00 00" +
		" c3 01 00 00 c4 01 00 00 c5 01 00 00 c6 01 00 00 c7 01 00 00 c8 01 00 00" +
		" c9 01 00 00 ca 01 00 00 cb 01 00 00 cc 01 00 00 cd 01 00 00 ce 01 00 00" +
		" cf 01 00 00 d0 01 00 00 d1 01 00 00 d2 01 00 00 d3 01 00 00 d4 01 00 00" +
		" d5 01 00 00 d6 01 00 00 d7 01 00 00 d8 01 00 00 48 44 4d 49 2d 30 00 00"
	rrOutputDP0 = "01 00 05 00 06 00 00 00 a3 cf 11 07 00 00 00 00 00 00 00 00 00 00 00 00" +
		" 01 00 04 00 00 00 00 00 00 00 04 00 b8 01 00 00 b9 01 00 00 ba 01 00 00" +
		" bb 01 00 00 44 50 2d 30"
	rrCrtcHDMI0 = "01 00 07 00 03 00 00 00 a3 cf 11 07 00 00 00 00 80 07 38 04 be 01 00 00" +
		" 01 00 3f 00 01 00 02 00 bc 01 00 00 bc 01 00 00 d9 01 00 00"
	rrCrtceDP11 = "01 00 08 00 06 00 00 00 a3 cf 11 07 00 00 38 04 80 07 b0 04 0d 02 00 00" +
		" 01 00 3f 00 01 00 05 00 fc 01 00 00 fc 01 00 00 fd 01 00 00 fe 01 00 00" +
		" ff 01 00 00 00 02 00 00"
	rrPrimary       = "01 00 0a 00 00 00 00 00 bc 01 00 00 00 00 00 00 00 00 00 00 00 00 00 00 00 00 00 00 00 00 00 00 00"
	saverReply      = "01 03 04 00 00 00 00 00 43 02 00 00 00 00 00 00 c5 09 00 00 00 00 00 00 00 00 00 00 00 00 00 00"
	shapeExtents    = "01 00 05 00 00 00 00 00 01 00 00 00 00 00 00 00 64 00 96 00 00 00 00 00 2c 01 c8 00 00 00 00 00"
	shapeRectangles = "01 03 06 00 04 00 00 00 02 00 00 00 00 00 00 00 00 00 00 00 00 00 00 00 00 00 00 00 00 00 00 00" +
		"00 00 00 00 64 00 32 00 00 00 64 00 64 00 32 00"
)

func TestParseRandRReplies(t *testing.T) {
	c, stop := fakeConn(wire(t, rrOutputHDMI0), wire(t, rrOutputDP0), wire(t, rrCrtcHDMI0),
		wire(t, rrCrtceDP11), wire(t, rrPrimary))
	defer stop()

	o, err := c.RandRGetOutputInfo(0x1bc, 0x79ed)
	if err != nil {
		t.Fatal(err)
	}
	want := RROutput{Connection: RRConnected, Crtc: 0x1b8, MmWidth: 528, MmHeight: 297, Name: "HDMI-0"}
	if *o != want {
		t.Errorf("HDMI-0: got %+v, want %+v", *o, want)
	}
	o, err = c.RandRGetOutputInfo(0x1d9, 0x79ed)
	if err != nil {
		t.Fatal(err)
	}
	want = RROutput{Connection: RRDisconnected, Name: "DP-0"}
	if *o != want {
		t.Errorf("DP-0: got %+v, want %+v", *o, want)
	}

	cc, err := c.RandRGetCrtcInfo(0x1b8, 0x79ed)
	if err != nil {
		t.Fatal(err)
	}
	wantCrtc := RRCrtc{X: 0, Y: 0, Width: 1920, Height: 1080, Mode: 0x1be, Outputs: []uint32{0x1bc}}
	if !reflect.DeepEqual(*cc, wantCrtc) {
		t.Errorf("CRTC of HDMI-0: got %+v, want %+v", *cc, wantCrtc)
	}
	cc, err = c.RandRGetCrtcInfo(0x1f8, 0x79ed)
	if err != nil {
		t.Fatal(err)
	}
	wantCrtc = RRCrtc{X: 0, Y: 1080, Width: 1920, Height: 1200, Mode: 0x20d, Outputs: []uint32{0x1fc}}
	if !reflect.DeepEqual(*cc, wantCrtc) {
		t.Errorf("CRTC of eDP-1-1: got %+v, want %+v", *cc, wantCrtc)
	}

	primary, err := c.RandRGetOutputPrimary(0x244)
	if err != nil {
		t.Fatal(err)
	}
	if primary != 0x1bc {
		t.Errorf("primary output: got %#x, want 0x1bc (HDMI-0)", primary)
	}
}

func TestParseRandRStatus(t *testing.T) {
	// The status is the second byte of the reply; here RRStatusInvalidConfigTime.
	failed := wire(t, rrCrtcHDMI0)
	failed[1] = RRStatusInvalidConfigTime
	c, stop := fakeConn(failed)
	defer stop()
	if _, err := c.RandRGetCrtcInfo(0x1b8, 1); err == nil ||
		!strings.Contains(err.Error(), "状态 1") {
		t.Errorf("GetCrtcInfo with status 1: got %v, want an error naming status 1", err)
	}
}

func TestParseSaverInfo(t *testing.T) {
	c, stop := fakeConn(wire(t, saverReply))
	defer stop()
	info, err := c.SaverQueryInfo(1)
	if err != nil {
		t.Fatal(err)
	}
	want := SaverInfo{State: SaverDisabled, SaverWindow: 0x243, MsUntilServer: 0, MsSinceUserInput: 2501}
	if *info != want {
		t.Errorf("got %+v, want %+v", *info, want)
	}
}

func TestParseShapeReaders(t *testing.T) {
	c, stop := fakeConn(wire(t, shapeExtents), wire(t, shapeRectangles))
	defer stop()
	bounding, clip, err := c.ShapeQueryExtents(1)
	if err != nil {
		t.Fatal(err)
	}
	if want := (Rect{X: 0, Y: 0, Width: 100, Height: 150}); bounding != want {
		t.Errorf("bounding extents: got %+v, want %+v", bounding, want)
	}
	if want := (Rect{X: 0, Y: 0, Width: 300, Height: 200}); clip != want {
		t.Errorf("clip extents (no clip shape: the whole 300x200 window): got %+v, want %+v", clip, want)
	}
	rects, err := c.ShapeGetRectangles(1, ShapeBounding)
	if err != nil {
		t.Fatal(err)
	}
	wantRects := []Rect{{X: 0, Y: 0, Width: 100, Height: 50}, {X: 0, Y: 100, Width: 100, Height: 50}}
	if len(rects) != len(wantRects) {
		t.Fatalf("rectangles: got %+v, want %+v", rects, wantRects)
	}
	for i := range wantRects {
		if rects[i] != wantRects[i] {
			t.Errorf("rectangle %d: got %+v, want %+v", i, rects[i], wantRects[i])
		}
	}
}
