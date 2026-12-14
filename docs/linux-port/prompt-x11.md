# Your task: port the full feature set to the X11 standalone app (Go)

**Prerequisite: the GNOME extension implementation must be finished and its tests green
(buddies/festive/prefs-audio/integration). The JS modules are the reference implementation —
you port them 1:1. If they don't exist yet, STOP and report.**

Read FIRST:
1. `docs/linux-port/HANDOFF.md` and `docs/linux-port/CONTRACT.md`
2. The spec files `docs/linux-port/spec-*.md` — same behaviour, second implementation.
3. The JS reference: `linux/gnome-extension/SnowTale@phanerozoicc/snowtale/{scene,pile,particles,snowballs,buddies,festive}.js`
   (the logic) and `{paint,buddyart,festiveart}.js` (the drawing).
4. The existing X11 app: `linux/x11/` — read ALL of it: `main.go`, `internal/app/` (overlay
   loop, per-display windows), `internal/snow/` (flake sim + renderer — the JS simulation.js/
   renderer.js equivalents), `internal/config/`, `internal/display/`, `internal/x11/`.

## Architecture decisions (already made — follow them)

- The X11 app draws into per-display override-redirect windows with the X Shape extension
  (input passes through everywhere). Interactive objects (buddies, snowballs) need input:
  shape the input region to the objects' bounding boxes only (the X11 app already owns
  `internal/x11` shape code — check what exists; the macOS-style hit-actors become xinput shape
  rectangles, updated at most a few times per second).
- Rendering: the existing renderer uses Go image/draw into a shared-memory pixmap — keep that
  pipeline; port the cairo drawing to Go vector drawing. There is no cairo binding requirement:
  implement the needed primitives (filled ellipse/rounded rect/polygon/quadratic path, alpha
  blending, radial gradients) in a small `internal/sceneimg` rasterizer over image.RGBA — or use
  cairo via cgo IF the build system already tolerates cgo (check scripts/build-deb.sh: the .deb
  is built in CI on ubuntu-22.04 — cgo+libcairo dev packages there are fine IF you can vendor
  the flags; prefer pure Go if feasible, decide and state why).
- Structure mirrors the JS: `internal/scene/` package with scene.go, pile.go, particles.go,
  snowballs.go, buddies.go, festive.go + `internal/sceneimg` for drawing. Same names, same
  constants, same math — the JS is the reference; deviation only where Go forces it.
- Sound/music: shell out to `gst-launch-1.0`/`gst-play-1.0` for the opus tracks (music files
  ship in the .deb at /usr/share/snowtale/music/ — extend scripts/build-deb.sh) with a volume
  control via stream volume — or skip audio in X11 v1 and say so in the report; the extension
  is the primary edition.
- Config: extend `internal/config` with the new settings (same names as the schema keys, JSON
  snake-case; check what exists). CLI flags: only what exists today plus `--displays`.

## Verification

- Unit tests per module in Go (`go test ./internal/scene/...`) mirroring the JS test cases.
- `go build ./...` green.
- Container end-to-end: `bash linux/x11/scripts/verify-in-docker.sh` — read it; extend the
  in-container verify program minimally for the new modules.
- Real-machine: run `snowtale` in the user's X11 session with low fps first (it is the user's
  live desktop — be careful: 5 fps, no input shaping at first), verify visually via screenshots
  ONLY IF the user approved screenshotting in this session (they did once — check with the
  orchestrator), then interactive features.

## Acceptance

`go test ./...` green, docker verify green, real-machine run verified, report of what was
simplified (audio?) and exact file list. Update the X11 sections of linux/README.md.
