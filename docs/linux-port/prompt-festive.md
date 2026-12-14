# Your task: snowtale/festive.js + snowtale/festiveart.js + tests/test-festive.js

Read FIRST, in this order:
1. `docs/linux-port/prompt-common.md (in the repo)` — the shared context (module system, scene API, testing).
2. `docs/linux-port/CONTRACT.md` — your exact API surface (section "festive.js").
3. `docs/linux-port/spec-festive.md` — the complete behavioural spec (63 KB, read ALL of it:
   garlands, trees, meteor, plows §3, reindeer/sleigh §4, gifts §5, snowman builder, shake it
   off, snow burst, sweep scheduling).
4. `/home/unt/code/prod/SnowTale/linux/gnome-extension/SnowTale@phanerozoicc/snowtale/scene.js`,
   `.../pile.js`, `.../particles.js`, `.../snowballs.js`, `.../cfg.js` — frozen modules.
5. `/home/unt/code/prod/SnowTale/linux/gnome-extension/tests/test-snowballs.js` — test style.

## Deliverables

1. `snowtale/festive.js` — logic: garlands state/twinkle, christmas trees, the meteor, snowplow
   sweeps (4 liveries), santa/reindeer flybys + gift dropping + gift physics, buildRandomSnowman,
   shakeItOff, snowBurst, the shared TimedEventScheduler. Classic GJS module, top-level
   `var Festive`, returning at least `create(scene)`, `createScheduler()` per CONTRACT.md.
   ALL drawing is delegated to `Festive.Art` = festiveart.js (your second file): keep logic and
   drawing strictly separated so the logic is testable headless.
2. `snowtale/festiveart.js` — cairo drawing of everything festive: night sky + moon + aurora,
   garland wires+bulbs, christmas trees, the 4 snowplow liveries, reindeer+sleigh+santa+elf,
   gift boxes, meteor. Classic GJS module, top-level `var FestiveArt`, using
   `FestiveArt.Paint` (injected) — the precise shape list is yours to design from festive.md's
   artwork sections (§3.x plows, §4.x sleigh, Appendix: trees/garlands/gifts); expose small
   functions (drawTree(cr, scale, phase, ...), drawPlow(cr, style, ...), drawReindeer(...),
   drawSleigh(...), drawGift(cr, style, size), drawGarland(...), drawNightSky(...)) and document
   them in the file header. Fidelity target: the spec's shapes, positions and colours — this is
   a visual app, the look matters.
3. `tests/test-festive.js` — behavioural tests of festive.js (drawing only as draw-smoke with
   H.fakeCr()).

## Scope notes (decisions already made — follow them)

- No Dock on Linux: the dock pile, dock garland, dock hover shake, dock trees/plow surfaces do
  not exist. Surfaces are: the ground strip and window ledges. The bottom bar IS the ground
  strip (user decision). Trees plant on the ground or on ledges per spec's placement rules,
  with 'dock' placement meaning the ground strip ends.
- The top garland hangs from the top edge of the monitor (where the macOS menu-bar garland
  hangs) only if the spec says so — check; otherwise skip it. Window garlands on the top-8
  windows DO exist (windows[i].rect available; z-order = array order).
- stepEarly/stepTrees/stepLate split per CONTRACT.md. drawNight/drawGifts/drawTop/drawPlows/
  drawTrees/drawWindowGarlands per contract.
- `scene.sound('bells')`/`scene.sound('santa')` for the chimes — already gated; call them when
  the spec says a sound plays.
- The scheduler is computer-wide: createScheduler() independent of scenes; the shell glue calls
  tick(dt, scenes) — implement per spec MultiDisplay TimedEventScheduler (read the spec section;
  the reindeer interval setting and sweep minutes come from scene.settings of the first scene).
- Guard festive object interactions so tests pass with stub buddies: buddies may be the harness
  stub; never call scene.buddies methods beyond CONTRACT.md without an existence check.

## Behaviours your tests MUST cover (in addition to what you choose)

- groundFullness() ratio math.
- startCleanup/sweep: a plow enters, wipes ground columns in its path (ground.total drops),
  poofs balls (scene.balls stubbed or real), exits; finishCleanup resets; plowTrips stat +1.
- Reindeer flyby: startReindeer forced → hasReindeer() true, sleigh crosses the scene in the
  spec'd time, gifts are dropped when withSanta, scene.sound called.
- Gift physics: a dropped gift falls, lands on a pile or the ground, comes to rest; buddy
  unwrapping hooks exist per contract (treeAt/gifts).
- Trees: planting at spec positions, growth easing, hit test treeAt, tapTree shake.
- shakeItOff empties ground+window piles (ground.total → 0) and drops balls.
- snowBurst calls scene.flakes.burst(180) — with a stub flakes object you inject.
- buildRandomSnowman places a full snowman via scene.balls helpers when snowballs enabled.
- step() never throws with stub buddies over 2000 frames dt 1/60 with an active sweep + flyby.
- Draw smoke: every draw method runs against H.fakeCr() without throwing.

## Acceptance

- `docker run --rm -v /home/unt/code/prod/SnowTale/linux/gnome-extension:/src:ro snowtale-gnome-headless:24.04 gjs /src/tests/test-festive.js` green.
- You report: test output tail, contract methods implemented, spec points consciously
  simplified (none without asking), exact file sizes.
