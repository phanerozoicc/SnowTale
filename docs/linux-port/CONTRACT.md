# SnowTale GNOME extension — contract between the scene modules

You are implementing part of the Linux (GNOME Shell) edition of SnowTale. The macOS edition is
complete; its behaviour has been written down as specifications that you port number for number.
This file is the contract between the people working in parallel on separate files. Read it fully
before writing code.

Repository: `/home/unt/code/prod/SnowTale`. Extension sources:
`linux/gnome-extension/SnowTale@phanerozoicc/snowtale/` (classic GJS modules), tests in
`linux/gnome-extension/tests/`. Specifications: `/tmp/snowtale-real/spec/` (`snow.md`,
`buddies.md`, `festive.md`, `panel-audio.md`). The Swift sources are in `Sources/` when the spec
leaves a doubt — read the Swift there, never guess a number.

## Files — who writes what

Only touch the files you own. Everything else is someone else's, in flight right now.

| Owner | Files |
|---|---|
| integrator | `snowtale/core.js`, `scene.js`, `cfg.js`, `paint.js`, `simulation.js`, `renderer.js`, `monitorsel.js`, `windows.js`, `input.js`, `esm/`, `legacy/`, `Makefile`, `install.sh`, `scripts/`, `tests/run-tests.js`, `tests/scene-harness.js` |
| snow | `snowtale/pile.js`, `snowtale/snowballs.js`, `snowtale/particles.js`, `tests/test-pile.js`, `tests/test-snowballs.js`, `tests/test-particles.js` |
| buddies | `snowtale/buddies.js`, `snowtale/buddyart.js`, `tests/test-buddies.js`, `tests/test-crew.js` |
| festive | `snowtale/festive.js`, `snowtale/festiveart.js`, `tests/test-festive.js` |
| prefs | `snowtale/prefsUI.js`, `snowtale/audio.js`, `schemas/*.gschema.xml`, `po/*`, `tests/test-prefs.js` |

If a contract item is wrong or missing, do not work around it silently and do not edit another
owner's file: implement what the contract says, and list the problem in your final report.

## Code rules

- Classic GJS module: top-level `'use strict'`, wrap everything in `var Name = (function () { ... return api; })();`
  — only top-level `var` is visible to importers. No `import`, no `require`. It must run on
  GJS 1.72 (GNOME Shell 42, SpiderMonkey 91) as well as 46: no `Array.prototype.at`,
  `Object.hasOwn`, `structuredClone`, top-level `await`, `using`, decorators. `const`/`let`,
  classes, arrow functions, `?.`, `??`, spread, `for...of`, template literals are fine.
- Scene modules (`pile`, `snowballs`, `particles`, `buddies`, `buddyart`, `festive`, `festiveart`)
  are **pure logic**: they import nothing from GNOME (`imports.gi...` is forbidden there), never
  touch actors, settings or timers, and never call `Math.random` — they use `scene.rand()`,
  `scene.rnd(a, b)`, `scene.pick(array)` and the scene clock `scene.t`. Only `paint.js` may
  touch cairo, and only through the context it is handed. They must run under plain `gjs`.
- Drawing: every `draw*(cr)` gets a cairo context already transformed to **scene coordinates**
  (origin bottom-left of the monitor, y up). Use `Paint` from `snowtale/paint.js` — you cannot
  import it, so the integrator hands it in: your module's namespace object has a `Paint` field
  that the integrator fills in before anything is drawn (`Snowballs.Paint = Paint`). Write
  `var P = <YourModule>.Paint;` inside each draw function (not at module load). For tests set
  it yourself: `H.load().Snowballs.Paint = T.paint.Paint`. Colours are `[r, g, b]` /
  `[r, g, b, a]` arrays in 0...1 — copy the Swift's numbers. Glyphs would come out mirrored
  under the flipped context, so use `Paint.text` for any text.
- Keep per-frame work small: the scene runs at 30–60 fps on every selected monitor; no
  allocations in hot loops where an index works, no closures created per flake.
- Comments explain *why* and cite the Swift source (`SnowScene.swift:1234`) so numbers can be
  checked. Match the existing modules' style (see `snowtale/simulation.js`).
- Do not run the GNOME Shell, docker containers other than for unit tests, or anything that
  touches the user's desktop session.

## Coordinates, time, settings

- Scene coordinates: logical pixels, origin at the monitor's **bottom-left**, x right, **y up**.
  Angles: positive = counter-clockwise on screen (as in SpriteKit). All macOS numbers port
  unchanged. `scene.width`, `scene.height` are the monitor's size.
- `scene.t` is the scene clock in seconds; `scene.dt` the last step (≤ 1/20 s). Animation
  phases that SpriteKit drives with `SKAction` are computed from timestamps you store
  (`bornT`, `until`, ...). Timers count down by `dt` each step.
- Settings: read fields of `scene.settings` — a snapshot with the macOS `Cfg` names
  (`snowballsEnabled`, `plowStyle`, `garlandTwinkle`, `windBias`, ...). See `snowtale/cfg.js`
  for every field. A new snapshot is assigned on change; `scene.festive.syncSettings()` is called
  when it is (festive: re-layout what depends on settings there; everything else reads fields
  live each step).

## The scene (integrator's `snowtale/scene.js`) — what you may use

Read the file. In short, a `Scene` has: `width`, `height`, `t`, `dt`, `settings`, `fullscreen`
(a fullscreen window covers the monitor), `paused`, `mouse` `{x, y, dx, dy, down, downX, downY,
inside}` (scene coordinates; `dx`/`dy` the move since the last frame), `ground` (the ground
`Pile`), `windows` (front ... back: `{id, rect: {minX, minY, maxX, maxY}, pile}`), `flakes` (the
flake simulation or null), `particles`, `balls`, `buddies`, `festive` (the module systems), and:

```
scene.rand()  scene.rnd(a, b)  scene.pick(array)
scene.piles()                 // window piles front ... back, then the ground
scene.landingSurface(x, fromY, toY)   // {pile, y} of the first pile with an unoccluded column
                                      // at x whose BASE line (pile.topY) lies in [toY, fromY]:
                                      // where balls and buddies land, else null
scene.snowSurface(x, fromY, toY)      // the same for flakes and clumps: y is pile.surface(c),
                                      // the top of the snow in the column under x
scene.surfaceUnder(x, y)      // the pile whose snow is under the pointer, else null
scene.sound('santa' | 'bells')// sound effects (does nothing while they are off)
scene.addSnowman()  scene.addPlowTrip()          // statistics
scene.flakes.burst(n)         // n flakes appear above the top edge and fall out (🌨️ 暴雪爆发)
scene.frame                   // {x, y, width, height} of the monitor in the shell's global
                              // coordinates (y down), set by the shell glue; for neighbours
```

Per frame the scene calls, in this order: `festive.stepEarly(dt)`, flakes, `festive.stepTrees(dt)`,
`buddies.step(dt)`, `balls.step(dt)`, `particles.step(dt)`, `festive.stepLate(dt)`. Drawing
order (back to front): night band, window piles + ground pile, window garlands, trees, clumps,
balls, gifts, buddies (+ parachute, cannon), bursts, top garland + meteor, plows, reindeer.
On "⏸ 暂停" the scene does not step and `scene.clearAll()` ran. When a window goes fullscreen:
`scene.fullscreen` is true, `festive.setFullscreen(true)`, `buddies.setFullscreen(true)` and
`balls.enterFullscreen()` ran, window piles are gone, and only `festive.stepEarly`, the flakes and
`festive.stepLate` run; nothing but the night band, the window garlands and `drawTop` is drawn.

Input: the shell glue keeps one transparent reactive actor per rectangle that
`scene.hitRegions()` lists (modules push `{x, y, w, h}` — lower-left corner, size — for things
the pointer can hit). A press there calls `scene.press(x, y)`, which asks `buddies.press`,
then `balls.press`, then `festive.press` — the first that returns true owns the drag and gets
`drag(x, y)` for every move and one `release(x, y)`. Things that only react to the pointer's
presence (rolling a snowball, the mouse-proximity throw, the garland hover) read `scene.mouse`
every frame instead — the pointer is polled there by the shell glue.

## No Dock

GNOME has no Dock. Everything the macOS app hangs on its Dock is either absent or lives on the
bottom edge of the monitor, which is the ground pile:

- Absent (do not implement, there is no setting for them): the Dock pile, snow on the Dock, the
  Dock magnification shake (`dockHoverDropSnow`), the Dock's Accessibility fit, the ladder
  between Dock and ground (`makeChristmasLadder`).
- The crew's "dock lovers" (puppy, penguin, elf) therefore walk on the ground like the others;
  in `crewTargets` the `lovesDock` branch never applies (no scene `hostsDock`).
- Tree placement pills are "两侧 / 底部 / 全部" (Linux): 0 = the two trees at the monitor's
  bottom corners (the macOS Dock-tree placement: frac 0.03/0.97, scale 0.84, phases 0/1.7,
  clamped 20 px from the edge, on the ground), 1 = the macOS bottom trees (margin
  min(92, 0.12·w), scale 1.12, phases 0.8/2.5, y 2), 2 = both sets. "+ 加树" puts extra trees
  on the ground only (scale 0.92).
- `settleCrew` does not wait for a Dock measurement: it runs as soon as there are scenes.
- Pushing a tree "off the Dock" does not exist; a buddy that reaches a tree taps it.

## Module APIs

The stand-ins in `tests/scene-harness.js` list every call the others make. **Implement exactly
these names** (extra private members are free).

### `snowtale/pile.js` — `var SnowPile` (snow)

```
SnowPile.Pile(minX, topY, width, maxH, opts)   // opts.allowMoundGrowth (ground only)
  .minX .topY .width .maxH .n .colW (3)        // n = ceil(width / 3) columns
  .h      Float32Array(n)  snow height per column (pt)
  .caps   Float32Array(n)  max height per column (rounded ends, mounds)
  .occ    Uint8Array(n)    1 = hidden behind a window
  .allowMoundGrowth  .total (sum of h)
  .colAt(x) → column index or -1        .colX(c) → column centre
  .surface(c) → topY + h[c]             .surfaceAt(x) → surface height or -Infinity
  .add(c, amount)                        // SnowPhysics.swift:309-331 (footprint, caps, mounds)
  .setMaxH(maxH)                         // drift-depth slider: updateMaxH (clamps h, resets caps)
  .move(minX, topY, width)               // same snow, new place (width unchanged)
  .occlude(rects, probeY) → changed      // a column is hidden when (colX, topY + probeY) is
                                         // inside a rect {minX, minY, maxX, maxY}; h = 0 when it
                                         // becomes hidden, stays 0 when uncovered
  .resetCaps()
  .relax() → moved (pt)                  // SnowPhysics.swift:344-357
  .release(fling, budget) → [{x, y, vx, vy}]   // SnowScene.swift:471-497: clumps for every
                                         // column (one per 3.5 pt, scaled by budget / (total/3.5));
                                         // does NOT clear — the caller does
  .clear()                               // h = 0
  .draw(cr)                              // shade, body, rim (SnowPhysics.swift:242-259; the
                                          // rim blends additively: Paint.setOperator(cr, Paint.OPERATOR_ADD))
```

### `snowtale/particles.js` — `var SnowParticles` (snow)

```
SnowParticles.create(scene) → P
  P.count                                 // live clumps (the budget of maxClumps counts these)
  P.spawnClump(x, y, vx, vy, opts)        // opts: {size, canSettle, settleBelowY, sourceID,
                                          //         burst, alpha}; default: discardOnLanding
  P.spawnBurst(x, y, hearts)              // Buddies.swift:444-469
  P.spawnFirework(x, y)                   // Buddies.swift:472-490
  P.splash(x, y, n, vxMin, vxMax, vyMin, vyMax)   // n clumps, discardOnLanding
  P.poof(x, y, r, vx)                     // SnowPhysics/SnowScene poof: min(40, r·1.6) clumps
  P.step(dt)  P.drawClumps(cr)  P.drawBursts(cr)  P.clear()
  // Paint also has radialGradient(cr, x0, y0, r0, x1, y1, r1, stops) for focal gradients (the
  // snowball body) and setOperator(cr, Paint.OPERATOR_ADD | Paint.OPERATOR_OVER); fakeCr() accepts
  // setOperator.
```

Clump motion and landing: snow.md §1.4 / §2.5 (`spawnClump`, `stepFlakes`' clump branch). A
`canSettle` clump lands (and deposits `1.6`) only on a pile with `topY < settleBelowY − 0.5`
and never on the pile with `sourceID`; use `scene.snowSurface`. Everything else vanishes at
the surface it reaches (`scene.snowSurface`) or off the monitor.

### `snowtale/snowballs.js` — `var Snowballs` (snow)

Port of snow.md §3 (and §2.5's `release` ball part, §2.7's clear list, `snowBurst` is festive's).

```
Snowballs.create(scene) → B
  B.list        // balls: {x, y, r, vx, vy, pile, below, above, falling, dragging, hidden, decor,
                //   burstOnLand, shooter, slideVx, dropStartY, ...}; y is the centre
  B.active      // the ball being rolled by the pointer      B.dragged   // the dragged ball
  B.step(dt)  B.draw(cr)  B.count()
  B.hitTest(x, y) → ball | null           // resting, visible, dist ≤ r + 2, highest y wins
  B.hitRegions(out)                       // one rect per snowman (its 3 balls) and per other hittable ball
  B.press(x, y) → bool   B.drag(x, y)   B.release(x, y)
  B.toss(x, y, vx, vy, r, opts)           // opts {burst, shooter}; a thrown snowball / cannon ball
  B.buildSnowman(pile, x, radii)          // radii [base, body, head]; calls scene.addSnowman()
  B.buildRandomSnowman()                  // ⛄ 堆个雪人, festive.md §3.6 (ground only: 55-pt gap,
                                          // 14-column margin, fallback rnd(80, max(90, W−80)), radii [22, 16, 11.5])
  B.snowmen() → [{x, y, r, balls: [base, body, head], bob(), rock()}]   // resting, decorated; y/r = head
  B.dropOnPile(pile, vel, keepStack, burst)   // every resting ball on the pile falls
  B.poofOnPile(pile, fromX, toX, vxMin, vxMax) // the plow's path
  B.dropAll(vel, keepStack, burst)        // shake-off
  B.enterFullscreen()  B.leaveFullscreen()  B.refreshVisibility()  B.removeAll()  B.trimBalls()
```

`step` order per frame: rolling from `scene.mouse` (only while nothing is dragged and
`settings.snowballsEnabled`), the drag, physics. Rolling needs the pointer's horizontal move:
`scene.mouse.dx`. Gated by `settings.snowballsEnabled`: rolling, drag, the tosses; not: physics
of what already exists.

### `snowtale/buddies.js` — `var Buddies`, `snowtale/buddyart.js` — `var BuddyArt` (buddies)

Port of buddies.md in full, minus the Dock items listed above. `buddyart.js` holds the cairo
drawing of the six kinds, the parachute, the cannon, the mini prizes; `buddies.js` the state
machine, physics, interactions, the crew and the migration. Both get `Paint` handed in
(`Buddies.Paint`, `BuddyArt.Paint`).

```
Buddies.KINDS = 6   Buddies.SPEED = [46, 38, 48, 44, 40, 52]   Buddies.LOVES_DOCK = [1,1,0,0,0,1]
Buddies.TITLES = ['🐶 小狗', '🐧 企鹅', '🦌 麋鹿', '🧁 姜饼人', '🐻‍❄️ 北极熊', '🧝 小精灵']

Buddies.createCrew(scene) → C            // one per scene
  C.list        // buddies; fields as in SnowScene.swift:210-274 and the spec (x, y = FEET, dir, kind,
                //   action, timer, cooldowns, falling, vx, vy, hasParachute, wallSide, jellyWobbleT, ...)
  C.step(dt)  C.draw(cr)  C.dragged
  C.hitTest(x, y) → buddy | null          // circle r 34 at (x, y + 22); later-spawned win
  C.hitRegions(out)
  C.press(x, y) → bool   C.drag(x, y)   C.release(x, y)
  C.spawnSingleBuddy(kind, nth, animatePop)  C.removeSingleBuddy(buddy, animated)  C.removeAllBuddies()
  C.spawnMigratedBuddy(kind, x, y, dir)  C.spawnParachutingBuddy(kind, x)
  C.travellers(ignoreCooldown) → [buddy]      C.countOfKind(kind)
  C.setFullscreen(fullscreen)             // hide / unhide everything (spec §7)
  C.dodge(x, y)                           // a plow at (x, y): buddies nearby jump (spec §7)

Buddies.createCoordinator(hooks) → K     // one for the whole computer
  hooks: {settings() → snapshot, log()}
  K.setScenes(scenes)                     // the live scenes (selected monitors), in monitor order
  K.settleCrew(reason)                    // Buddies.md §5.2–5.4
  K.adjustCrew(kind, delta) → bool        // §5.4 (±1 for one kind); reads hooks.settings()
  K.setEnabled(on)
  K.resetDeadlines()                      // the pace changed (§6.1)
  K.tick(dt)                              // every frame: walk-across (§6.3) and parachute visits (§6.4)
  K.sendVisitNow(hereIndex) → {kind, from, to} | null   // §6.5; hereIndex = the scene the user
                                          // clicked on, or -1
```

The coordinator keeps its own clock (advance it in `tick`). Neighbours: `scene.frame`
(`{x, y, width, height}`, global, y down): frames whose vertical edges touch within 3 px and
whose y-spans overlap by ≥ 80 px. Visitable = other scenes with `!fullscreen && !paused`.
Everything else — interactions with trees (`scene.festive.treeAt`, `tapTree`), gifts
(`scene.festive.gifts`, `giftHangOnTree`, `giftToSnowman`, `giftCarried`, `giftUnwrap`), snowmen
(`scene.balls.snowmen()`), plow dodges, snowball tosses (`scene.balls.toss`) — is in the spec;
`Cfg.dockBuddyEnabled` is `settings.dockBuddyEnabled`, `Cfg.buddyVisitingEnabled` is
`settings.buddyVisitingEnabled`, the pace is `settings.buddyVisitFrequency`. The crew settings
live in the snapshot: `buddyCounts` (6 entries), `dockBuddyEnabled`, `buddyVisitingEnabled`,
`buddyVisitFrequency`.

### `snowtale/festive.js` — `var Festive`, `snowtale/festiveart.js` — `var FestiveArt` (festive)

Port of festive.md: the sleigh with reindeer and Santa, the gifts, the four plows and the
cleanup, the trees, the garlands, the meteor, the night band. `festiveart.js` draws; `festive.js`
thinks. Both get `Paint` handed in (`Festive.Paint`, `FestiveArt.Paint`).

```
Festive.create(scene) → F                // one per scene
  F.gifts  F.trees                       // lists (newest gift last)
  F.stepEarly(dt)                        // garlands (twinkle, hover), sleigh + gifts, meteor
  F.stepTrees(dt)                        // tree physics / easing
  F.stepLate(dt)                         // plows (stepCleanup)
  F.drawNight(cr)  F.drawWindowGarlands(cr)  F.drawTrees(cr)  F.drawGifts(cr)  F.drawTop(cr)
  F.drawPlows(cr)                        // plows, their sparkle trail, the reindeer (z 600)
  F.fly(santa, forced) → bool            // startReindeer(_:forced:)
  F.hasReindeer()
  F.sweep(force) → bool                  // startCleanup(force:); counts a plow trip when it starts
  F.isCleaning()  F.groundFullness()
  F.shakeItOff()  F.snowBurst()  F.buildRandomSnowman()  F.addTree() → bool  F.clearTrees()  F.clearAll()
  F.treeAt(x, y) → tree | null           F.tapTree(tree)                   // triggerTreeTap
  F.hitRegions(out)  F.press(x, y) → bool  F.drag(x, y)  F.release(x, y)  // trees and gifts
  F.giftHangOnTree(gift, tree)  F.giftToSnowman(gift, snowman)  F.giftCarried(gift)
  F.giftUnwrap(gift, x, y) → {style}     // Buddies.md Appendix A, the buddy side is the buddies' job
  F.setFullscreen(fullscreen)  F.syncSettings()  F.syncWindows()
  F.previewPlowStyle()  F.syncPlowSpeed()   // live preview on running plows

Festive.createScheduler(hooks) → T      // one for the whole computer
  hooks: {scenes() → live scenes, settings() → snapshot, log()}
  T.tick(dt)                             // panel-audio.md §6.6 / festive.md §2.1: activeTime,
                                         // meteors, the 1 Hz sweep / flight checks
```

Snowballs, buddies and particles are reached through `scene.balls`, `scene.buddies`,
`scene.particles` (e.g. the plow calls `scene.balls.poofOnPile`, spawns clumps with
`scene.particles.spawnClump`, and `scene.buddies.dodge`; `shakeItOff` releases every pile in
`scene.piles()` through `pile.release` + `scene.particles.spawnClump` and drops the balls with
`scene.balls.dropAll`). The scene calls `scene.balls.buildRandomSnowman()` itself — festive's
`buildRandomSnowman` is not needed; leave it out. The night band is drawn with the opacity of
festive.md §3.1.

## Unit tests

Write `tests/test-<module>.js` as a classic script for plain gjs, using `tests/scene-harness.js`
(`makeScene`, `makeFlakes`, `test`, `ok`, `eq`, `near`, `finish`, `fakeCr`). Tests check behaviour
a user can see — numbers from the spec (a pile's caps, a ball's radius after rolling N pt, a
thrown buddy's landing, the crew split 3/2 displays, a parachute deadline, a plow clearing the
columns it passes) — not source text or wiring. Deterministic: seed the scene (`opts.seed`) and
never depend on wall-clock time.

gjs is not installed on this machine; run the tests in the container image that has it:

```bash
cd /home/unt/code/prod/SnowTale/linux/gnome-extension
docker run --rm -v "$PWD:/src:ro" snowtale-gnome-headless:24.04 gjs /src/tests/test-snowballs.js
```

(The image also has GNOME Shell 46's GJS; the result is the same for 42 apart from the syntax
rules above.) `finish('test-snowballs')` prints the summary and sets the exit status. Also run
`docker run --rm -v "$PWD:/src:ro" snowtale-gnome-headless:24.04 gjs -c "$(cat SnowTale@phanerozoicc/snowtale/<file>.js)"`
on each file you wrote (a syntax check: gjs 1.80's `-c` takes the code itself, not a file name).

## Report

When done, report: the files written with line counts, the tests (counts, pass/fail), every
place where you deviated from the macOS behaviour and why, every contract item that was
missing or wrong, and anything of the spec you left out.
