# SnowTale Linux port — shared context for every implementation task

You are implementing one module of the Linux (GNOME Shell) port of SnowTale, a desktop snow app.
The macOS edition (Swift, `Sources/*.swift` in the repo) is feature-complete; the behavioural
specs extracted from it live in `docs/linux-port/spec-*.md` inside the repo (each 52-68 KB —
read your spec file COMPLETELY, including appendices, before writing code).

## Repo layout (absolute paths)

- Repo root: `/home/unt/code/prod/SnowTale`
- Extension source: `/home/unt/code/prod/SnowTale/linux/gnome-extension/SnowTale@phanerozoicc/snowtale/`
- Tests: `/home/unt/code/prod/SnowTale/linux/gnome-extension/tests/`
- Contract: `docs/linux-port/CONTRACT.md` — READ IT FIRST. It defines the exact APIs the modules
  expose to each other. Implement your module's side of it EXACTLY (names, signatures). Where
  the contract and the spec disagree, the contract wins; where both are silent, the spec numbers
  win.
- Handoff/state: `docs/linux-port/HANDOFF.md` — read section 4 (已踩过的坑) at minimum.

## Module system — classic GJS (NOT ES modules)

- Each file is one IIFE: `var Snowballs = (function () { 'use strict'; ... return {...}; })();`
- Only top-level `var` declarations are visible to importers.
- Importers see the module as `imports['SnowTale@phanerozoicc'].snowtale.<filename>.<TopLevelVar>`
  — e.g. the scene class is `snowtale.scene.SnowScene.Scene`. One top-level `var` per file.
- Pure logic: NO `imports.gi.*` in scene modules (no GObject, no Gio, no GLib). cairo only as a
  drawing target handed in. Randomness ONLY via `scene.rnd(a, b)` / `scene.chance(p)` or a local
  mulberry32 — never Math.random (tests must be deterministic). Time ONLY via `scene.t` /
  `scene.dt` / dt passed to step() — never wall clock.

## The scene API — READ docs/linux-port/CONTRACT.md, section "The scene", it is the source of
truth. Then read snowtale/scene.js. In short:

- geometry: `scene.width`, `scene.height`; scene coords: x right, y up, origin bottom-left,
  ground strip at the bottom (ground pile base y = 0). `scene.frame` = the monitor in shell
  global coords (y down) — for neighbour math in the coordinator.
- `scene.rand()`, `scene.rnd(a, b)`, `scene.pick(array)` — deterministic. NOTE: there is no
  `scene.chance` — use `scene.rand() < p`.
- `scene.t` (s, freezes in pause), `scene.dt`, `scene.settings` (SnowCfg snapshot, cfg.js).
- `scene.ground` — the ground SnowPile; `scene.windows` — `[{id, rect, pile}]` FRONT TO BACK
  (topmost first), rect {minX, minY, maxX, maxY} in scene coords, pile may be null.
- `scene.piles()` — window piles front...back, then the ground.
- `scene.landingSurface(x, fromY, toY)` — where balls/buddies land: the first pile whose BASE
  line lies in the fall path. `scene.snowSurface(x, fromY, toY)` — the same for flakes/clumps:
  the top of the snow in the column under x. `scene.surfaceUnder(x, y)` — pile under a point.
- `scene.mouse` -> {x, y, dx, dy, down, downX, downY, inside}
- `scene.fullscreen`, `scene.paused`
- `scene.sound('santa'|'bells')` — already gated by sound-effects/jingle
- `scene.addSnowman()`, `scene.addPlowTrip()` — statistics
- `scene.particles`, `scene.balls`, `scene.buddies`, `scene.festive` — the sibling modules,
  being written in parallel: code against CONTRACT.md only, never read their files, guard every
  call with existence checks so tests pass with the harness stubs.
- `scene.flakes` — the flake sim (has burst(n)); may be null in tests.
- Input routing: `scene.press/drag/release` dispatch to buddies → balls → festive (first true
  wins). Modules advertise pointer regions via `hitRegions(out)` pushing {x, y, w, h} (lower-left).

IMPORTANT CORRECTION vs the first version of this file: `walkableSurfaces`, `pilesUnder`,
`computeSurface`, `belowSnowY`, `scene.chance` DO NOT EXIST. Buddy walking strips come from the
SPEC (buddies.md §3): the strip over a pile is computed from the pile itself
(`pile.minX + inset` … `pile.minX + width − inset`, y = the snow surface or pile.topY per spec).
If you already wrote code against the wrong names, fix it now.

## Paint (snowtale/paint.js — read it)

Injection pattern: your module references `<YourTopVar>.Paint`, assigned by tests/shell before
use. Helpers: ellipse/circle/roundRect/polygon/polyline/path(m,l,q segments)/quadTo/line/text/
glow/node(x, y, rot, sx, sy, draw)/fill/stroke, radialGradient(), setOperator(), OPERATOR_ADD,
mix(), withAlpha(). Colours are [r,g,b,(a)] 0..1 — the spec's rgb() values copy over directly.

## Testing

- Harness: `tests/scene-harness.js` — read it.
  `H.makeScene({Pile: real.Pile, Particles: real.Particles, Snowballs: real.Snowballs, ...}, {width, height, seed, settings})`;
  real modules from `H.load()`; unlisted modules are stubs. `H.test(name, fn)`, `H.ok/eq/near`,
  `H.finish('test-x')`. `H.fakeCr()` for draw smoke tests.
- Your test file MUST start with the searchPath prologue (copy from tests/test-pile.js) and
  assign the Paint injections before use (see test-snowballs.js).
- Run (the image exists):
  `docker run --rm -v /home/unt/code/prod/SnowTale/linux/gnome-extension:/src:ro snowtale-gnome-headless:24.04 gjs /src/tests/test-<yours>.js`
- NEVER run other test files or the whole suite. NEVER edit files outside your target list.
  scene.js/pile.js/particles.js/snowballs.js/paint.js/cfg.js/buddyart.js are FROZEN — read, don't
  edit. If you believe one of them is wrong, report it in your final message instead of editing.

## Style

- English explanatory comments like the existing modules, citing the Swift file:line for every
  number/behaviour taken from the spec. No emojis in code except inside spec'd strings.
  `const`/`let`, prototype/factory style like the existing modules (no ES classes).
