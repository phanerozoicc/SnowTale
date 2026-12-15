package vec

// Optional caller-attributed rasterization counters, off unless
// SNOWTALE_VECPROF=1. When on, every rasterize/DrawImage/put-through
// invocation attributes its supersample-cell count (or blitted device
// pixels) to a call chain: the leaf-most scene function and the scene
// subsystem directly under (*Scene).Draw (or the first frame outside
// scene for bitmap captures like the pile). Read with ProfSnapshot,
// which the app dumps into its periodic statistics log.

import (
	"os"
	"runtime"
	"sort"
	"strings"
	"sync/atomic"
)

var profOn = os.Getenv("SNOWTALE_VECPROF") == "1"

type profEntry struct {
	rastCalls int64
	rastCells int64
	blitCalls int64
	blitPx    int64
	copyPx    int64
	axisPx    int64
	affinePx  int64
}

var profMap atomic.Value // map[string]*profEntry, copy-on-write; reads rare

func profTable() map[string]*profEntry {
	if v := profMap.Load(); v != nil {
		return v.(map[string]*profEntry)
	}
	return nil
}

func profKey(chain string) *profEntry {
	m := profTable()
	if e, ok := m[chain]; ok {
		return e
	}
	// Rare path: rebuild the table with the new key. Profiling runs are
	// single-threaded in practice (one repaint goroutine), so a plain
	// copy is enough; collisions just lose one increment.
	nm := make(map[string]*profEntry, len(m)+1)
	for k, v := range m {
		nm[k] = v
	}
	e := &profEntry{}
	nm[chain] = e
	profMap.Store(nm)
	return e
}

// profChain walks the stack and returns the attribution key: the
// subsystem drawing pass (the scene frame closest below (*Scene).Draw or
// Pile.updateBitmap) plus the leaf-most scene function in between.
func profChain() string {
	var pcs [40]uintptr
	n := runtime.Callers(3, pcs[:])
	frames := runtime.CallersFrames(pcs[:n])
	leaf := ""
	sub := ""
	var list []runtime.Frame
	for {
		fr, more := frames.Next()
		list = append(list, fr)
		if !more {
			break
		}
	}
	for _, fr := range list {
		fn := fr.Function
		if strings.Contains(fn, "/scene.") || strings.Contains(fn, "/scene(") {
			if leaf == "" {
				leaf = shortName(fn)
			}
			sub = shortName(fn)
		}
		if strings.Contains(fn, "scene.(*Scene).Draw") || strings.Contains(fn, "scene.(*Pile).updateBitmap") ||
			strings.Contains(fn, "scene.(*Pile).Draw") || strings.Contains(fn, "scene.renderSpriteAt") {
			break
		}
	}
	if sub == "" {
		// Outside the scene package entirely (flake atlas, tests): name
		// the immediate non-vec caller.
		for _, fr := range list {
			if !strings.Contains(fr.Function, "/vec.") && !strings.Contains(fr.Function, "/vec(") {
				return shortName(fr.Function)
			}
		}
		return "?"
	}
	if leaf == sub {
		return sub
	}
	return sub + "/" + leaf
}

func shortName(fn string) string {
	if i := strings.LastIndex(fn, "/scene."); i >= 0 {
		return fn[i+len("/scene."):]
	}
	if i := strings.LastIndex(fn, "/"); i >= 0 {
		return fn[i+1:]
	}
	return fn
}

func profRast(cells int) {
	if !profOn {
		return
	}
	e := profKey(profChain())
	atomic.AddInt64(&e.rastCalls, 1)
	atomic.AddInt64(&e.rastCells, int64(cells))
}

func profBlit(px int) {
	if !profOn {
		return
	}
	e := profKey(profChain())
	atomic.AddInt64(&e.blitCalls, 1)
	atomic.AddInt64(&e.blitPx, int64(px))
}

func profBlitPath(px int, path byte) {
	if !profOn {
		return
	}
	e := profKey(profChain())
	switch path {
	case 'c':
		atomic.AddInt64(&e.copyPx, int64(px))
	case 'a':
		atomic.AddInt64(&e.axisPx, int64(px))
	default:
		atomic.AddInt64(&e.affinePx, int64(px))
	}
}

// ProfLine is one row of ProfSnapshot.
type ProfLine struct {
	Chain     string
	RastCalls int64
	RastCells int64
	BlitCalls int64
	BlitPx    int64
	CopyPx    int64
	AxisPx    int64
	AffinePx  int64
}

// ProfSnapshot returns the accumulated counters, ordered by cost, and
// resets them. ok is false when profiling is off.
func ProfSnapshot() ([]ProfLine, bool) {
	if !profOn {
		return nil, false
	}
	m := profTable()
	out := make([]ProfLine, 0, len(m))
	for k, e := range m {
		out = append(out, ProfLine{
			Chain:     k,
			RastCalls: atomic.SwapInt64(&e.rastCalls, 0),
			RastCells: atomic.SwapInt64(&e.rastCells, 0),
			BlitCalls: atomic.SwapInt64(&e.blitCalls, 0),
			BlitPx:    atomic.SwapInt64(&e.blitPx, 0),
			CopyPx:    atomic.SwapInt64(&e.copyPx, 0),
			AxisPx:    atomic.SwapInt64(&e.axisPx, 0),
			AffinePx:  atomic.SwapInt64(&e.affinePx, 0),
		})
	}
	sort.Slice(out, func(i, j int) bool {
		return out[i].RastCells+out[i].BlitPx > out[j].RastCells+out[j].BlitPx
	})
	return out, true
}
