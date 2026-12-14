# Your task: snowtale/buddies.js + tests/test-buddies.js

Read FIRST, in this order:
1. `docs/linux-port/prompt-common.md (in the repo)` — the shared context (module system, scene API, testing).
2. `docs/linux-port/CONTRACT.md` — your exact API surface (section "buddies.js").
3. `docs/linux-port/spec-buddies.md` — the complete behavioural spec (57 KB, read ALL of it:
   §1 kinds, §2 spawning, §3 surfaces, §4 click reactions, §5 gifts, §6 mouse interactions
   including the cannon, §7 stepBuddies state machine, Appendix B cannon details, Appendix C
   coordinator timing).
4. `/home/unt/code/prod/SnowTale/linux/gnome-extension/SnowTale@phanerozoicc/snowtale/scene.js`,
   `.../snowballs.js`, `.../particles.js`, `.../cfg.js` — the frozen modules you interact with.
5. `/home/unt/code/prod/SnowTale/linux/gnome-extension/tests/test-snowballs.js` — the test style.

## Deliverables

1. `/home/unt/code/prod/SnowTale/linux/gnome-extension/SnowTale@phanerozoicc/snowtale/buddies.js`
   — the buddy system: per-scene state machine (stepBuddies port) + the computer-wide crew
   coordinator. Classic GJS module, top-level `var Buddies`, returning AT LEAST:
   `createCrew(scene)`, `createCoordinator(opts)`, `TITLES`, `EMOJI`, `SPEED`, `LOVES_DOCK`,
   `COUNT_MAX`, `TOTAL_MAX`.
   Drawing goes through `Buddies.Art` (injected; being written in parallel — call
   `Buddies.Art.draw(cr, kind, pose)`, `Buddies.Art.drawParachute(cr, openK)`,
   `Buddies.Art.drawCannon(cr, aimAngle, fuse)`, `Buddies.Art.drawMiniPrize(cr, kind)` exactly
   as documented in CONTRACT.md; never implement drawing yourself, never read buddyart.js).
   Guard every Art call with `if (!Buddies.Art) return;` in draw paths.
2. `/home/unt/code/prod/SnowTale/linux/gnome-extension/tests/test-buddies.js` — behavioural tests.

## Scope notes (decisions already made — follow them)

- No Dock on Linux: dock walking strips, the dock ladder, tree-push-off-dock and dock shovel
  scenes do NOT exist. Window-ledge walking strips DO exist (the contract's walkableSurfaces).
  On the ground strip y = 0; on ledges y = pile.topY.
- `justLanded` does not exist (no first-frame landing); new strollers pick a target immediately.
- `edgeExitDir` does not exist: walking-off exits are parachute entries on the target display.
- Interactions with festive objects: call the festive API per the contract —
  `scene.festive.gifts` (array of {x, y, pile, state}), `scene.festive.treeAt(x, y)`,
  `scene.festive.trees`, `scene.festive.pushTreeOffLedge(tree, dir)` if you implement tree
  pushing (ONLY if the contract lists it — check), `scene.festive.buddyShovelAt(x)` per contract.
  Wrap every festive access in existence checks (`scene.festive && scene.festive.gifts`) so the
  tests pass with the festive STUB (tests/scene-harness.js) — the stub implements the contract
  with empty arrays and no-op returns.
- Cannon, gift unwrapping, click reactions, grab/toss physics, balloon descents, wall sticks,
  celebration hops, music dancing, shovel/snowman-building activities: implement per spec.
- The crew coordinator (per CONTRACT.md): team-of-the-whole-computer, weighted distribution,
  settleCrew fading, visit scheduler with the exact probabilities/timing of Appendix C,
  parachute visits across scenes through coordinator.sceneFor(x)/xToScene.

## Behaviours your tests MUST cover (in addition to what you choose)

- spawnSingleBuddy creates a buddy of the right kind walking on the ground strip; countOfKind.
- adjustCrew: per-kind counts are clamped to ≤3 and total ≤14; defaults [1×6] place one of each
  across two scenes weighted by area (seeded, deterministic).
- A buddy walks toward its target, turns around at strip edges, never leaves [minX, maxX].
- press/drag/release: grabbing a buddy interrupts its action; release with horizontal speed
  tosses it (it becomes ballistic, lands on a pile); a gentle release resumes strolling.
- The cannon cycle: after enough time a buddy builds the cannon (cannon.state progresses),
  fires snowball projectiles, then walks away.
- triggerReaction cycle: first click hop+hearts, the reaction kinds rotate; triple-click within
  the window triggers the firework easter egg.
- settleCrew on two scenes: movers fade out on the source and reappear on the target.
- The visit scheduler: with autoVisit 'more' and a rigged random sequence a parachute visit
  happens within the deadline; travellers() reports it; the target scene gains the buddy.
- Reaching a screen edge with a visit intent migrates the buddy (parachute spawn on target).
- step() never throws with the festive stub and 2000 frames at dt 1/60 with 6+ buddies.

## Acceptance

- `docker run --rm -v /home/unt/code/prod/SnowTale/linux/gnome-extension:/src:ro snowtale-gnome-headless:24.04 gjs /src/tests/test-buddies.js` passes, every test green.
- You report: test output tail, the contract methods you implemented, any spec point you
  consciously simplified (should be none without asking), exact file sizes.
