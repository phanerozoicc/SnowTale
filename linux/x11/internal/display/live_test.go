package display

import (
	"os"
	"os/exec"
	"regexp"
	"strconv"
	"strings"
	"testing"

	x11 "github.com/zeyu-snowtale/SnowTale/linux/x11/internal/x11"
)

// TestLiveEnumerateMatchesXrandr compares the monitors Enumerate() reports with what
// xrandr says about the same server, screen by screen (set SNOWTALE_LIVE_X to run,
// e.g. on a desktop with two monitors: a test server with a single screen never
// showed the RandR readers being off).
func TestLiveEnumerateMatchesXrandr(t *testing.T) {
	addr := os.Getenv("SNOWTALE_LIVE_X")
	if addr == "" {
		t.Skip("set SNOWTALE_LIVE_X to a display name to run")
	}
	xrandr, err := exec.LookPath("xrandr")
	if err != nil {
		t.Skip("xrandr is needed as the reference")
	}
	c, err := x11.Connect(addr)
	if err != nil {
		t.Fatal(err)
	}
	defer c.Close()
	all, err := Enumerate(c)
	if err != nil {
		t.Fatal(err)
	}

	// HDMI-0 connected primary 1920x1080+0+0 (normal left inverted right x axis y axis) 528mm x 297mm
	// screen   connected 1920x1080+0+0 0mm x 0mm          (Xvfb)
	line := regexp.MustCompile(`^(\S+) connected(?: (primary))?(?: (\d+)x(\d+)\+(\d+)\+(\d+))? .*?(\d+)mm x (\d+)mm$`)
	type monitor struct {
		name                          string
		width, height, x, y, wmm, hmm int
		primary                       bool
	}
	primary := addr
	if !strings.Contains(primary, ".") {
		primary += ".0"
	}
	num := func(s string) int {
		n, _ := strconv.Atoi(s)
		return n
	}
	// Every xrandr line is checked once: outputs cloned onto one CRTC are
	// reported once by Enumerate(), so a monitor may stand for several of them.
	checked := map[string]bool{}
	names := map[string]bool{}
	for i := range c.Setup.Screens {
		display := addr
		if dot := strings.IndexByte(addr, '.'); dot >= 0 {
			display = addr[:dot]
		}
		out, err := exec.Command(xrandr, "--display", display+"."+strconv.Itoa(i), "--query").Output()
		if err != nil {
			t.Skipf("xrandr --query on screen %d failed: %v", i, err)
		}
		for _, l := range strings.Split(string(out), "\n") {
			m := line.FindStringSubmatch(l)
			if m == nil || m[3] == "" {
				continue // not connected, or connected but not enabled
			}
			w := monitor{m[1], num(m[3]), num(m[4]), num(m[5]), num(m[6]), num(m[7]), num(m[8]), m[2] != ""}
			names[w.name] = true
			found := false
			for _, d := range all {
				if d.Screen != i || !strings.HasPrefix(d.Name, w.name) {
					continue
				}
				same := d.Width == w.width && d.Height == w.height && d.X == w.x && d.Y == w.y
				if !checked[l] && same {
					checked[l] = true
					found = true
					if int(d.WidthMM) != w.wmm || int(d.HeightMM) != w.hmm {
						t.Errorf("%s: got %.0fx%.0f mm, xrandr says %dx%d mm", d.Name, d.WidthMM, d.HeightMM, w.wmm, w.hmm)
					}
					if d.Primary != w.primary {
						t.Errorf("%s: primary = %v, xrandr says %v", d.Name, d.Primary, w.primary)
					}
				}
			}
			if !found {
				t.Errorf("%s (xrandr: %s) is not among the monitors of screen %d", w.name, strings.Join(strings.Fields(l)[2:5], " "), i)
			}
		}
	}
	if len(names) == 0 {
		t.Skip("xrandr lists no enabled monitor")
	}
	for _, d := range all {
		if !names[d.Name] && !names[strings.SplitN(d.Name, "#", 2)[0]] {
			t.Errorf("Enumerate() lists %s on screen %d, which xrandr does not", d.Name, d.Screen)
		}
	}
}
