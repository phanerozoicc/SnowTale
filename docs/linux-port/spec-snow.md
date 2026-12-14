# SnowTale macOS snow core — behavioural specification for the Linux port

## Summary

- The snow is a **variable-timestep, per-display simulation** (`SnowScene`), capped at dt = 1/20 s and rendered at 60 fps (30 in battery mode). Each display owns an independent scene; nothing is shared between scenes except a window-list snapshot, the Dock frame and a timed-event clock.
- Flakes come in 3 depth layers with fixed tables; only 4 sliders drive physics: intensity (count + fall speed + gust), size, wind, drift depth. There is **no sway setting**.
- Snow accumulates as a **column height field** (`Pile`, 3 pt columns) on the ground strip, on top of eligible windows, and on top of the Dock. There is **no melting or shrinking anywhere**; snow only leaves via the plow sweep, window moves/closes, shake actions, occlusion, fullscreen entry, pause, and resize.
- Snowballs are rolled by moving the mouse horizontally over snow; they collect pile height and grow to r ≤ 28. Three stacked balls become a snowman that stays until something knocks it off. Max 20 balls per display.
- **There is no scene↔scene hand-off of flakes between displays.** Each scene wraps flakes within its own width (±40 pt). Only buddies cross displays. The premise of question 5 does not exist in the macOS source.
- Only 6 settings + 4 statistics persist (keys listed in §7); all other `Cfg` values reset per launch.

## Files

| File | Contents |
|---|---|
| `Sources/main.swift` (29 lines) | Entry point: test overrides, single-instance `flock`, `NSApplication` `.accessory`, `app.run()` |
| `Sources/ConfigAndStats.swift` (≈290 lines) | `enum Cfg` (5-73): every tunable constant; `Stats` (76-140): persisted counters; `DockTracker` (149-): Dock geometry + autohide query |
| `Sources/SnowPhysics.swift` (400 lines) | `Layer`/`layers` (4-17), textures (22-140), `Snowball` (143-191), `Flake` (194-213), `Pile` height map (218-400) |
| `Sources/SnowScene.swift` (≈1966 lines) | Scene setup, flake pool, `stepFlakes`, window polling, Dock frame, occlusion, snowball drag/roll/stack, snowman drawing, fullscreen visibility |
| `Sources/MultiDisplay.swift` (≈1350 lines) | `LaunchOptions`, `Persisted`, `DisplayInfo`, `DisplayOverlay`, `TimedEventScheduler`, `SnowCoordinator` (overlay lifecycle, fullscreen/suspend/pause state) |
| `Sources/AppDelegate.swift` (settings only) | 1546-1606 label/apply functions; 1848-1911 toggles; 1934 `togglePause`; 1964 `screensChanged`; 199-226 idle/suspend handlers |
| `Sources/SnowScene+Festive.swift` (snow-state parts only) | 107 Dock hover shake; 940 `groundFullness`; 1175 `finishCleanup`; 1478-1615 `buildRandomSnowman`, `shakeItOff`, `snowBurst`, `syncDriftDepth`, `setSnowOnWindows/Dock` |
| `Sources/Screensaver.swift` | 7-19 `OverlaySKView`/`OverlayWindow`; 478-620 aurora screensaver controller |

## Architecture

```
main.swift → AppDelegate → SnowCoordinator (one per app)
                              ├─ overlays: [DisplayOverlay]  (one per selected display)
                              │     ├─ OverlayWindow (transparent, level statusWindow+1, sharingType .none)
                              │     ├─ OverlaySKView (preferredFramesPerSecond 60/30)
                              │     └─ SnowScene  ← all snow math, local coords (origin = bottom-left of display)
                              ├─ sharedWindowList (CGWindowListCopyWindowInfo, every pollInterval)
                              ├─ DockTracker (CoreDockGetRect / AX), pollDock every 0.45 s (0.09 s near Dock)
                              └─ TimedEventScheduler.tick() (called by whichever scene updates first)
```

Coordinate spaces: scene-local (pt, y up, origin bottom-left of that display); global AppKit (y up, origin bottom-left of main display); global Core Graphics (y down, origin top-left of main display). Conversions in `MultiDisplay.swift:373-400`.

Scene z-order (all SpriteKit zPositions): nightSky −5 · pile shade 4 · pile body 5 · pile rim 5.1 · glint 5.3 · treeRoot 5.5 · far flakes 1 · mid flakes 2 · near flakes 7 · clumps 6 · snowball 6.5 (+0.3 per stack tier, 8 while dragging) · specks +0.1 rel. · decor +0.5 rel. · cannonRoot 8.6 · garlandRoot 20 · sweeper/crop 499-500.

---

## 0. Declaration inventory

**main.swift**: `MainActor.assumeIsolated { Persisted.applyTestOverrides(); Persisted.loadCrew(); … }`; `--render-settings-png <file>` → `AppDelegate().renderSettingsPNG(to:)` then `exit(0)`; lock file `LaunchOptions.lockPath` with `flock(LOCK_EX|LOCK_NB)` → on failure prints `❄︎ 冬雪已经在飘了 — 请查看菜单栏的 ❄︎ 图标。` and exits 0; `app.setActivationPolicy(.accessory)`.

**ConfigAndStats.swift — `enum Cfg`** (line: name = default):

| Line | Constant | Value | Meaning |
|---|---|---|---|
| 6 | `targetFlakes` | 340 | concurrent flakes per display (40…950) |
| 7 | `flakeSizeScale` | 1.0 | size multiplier (0.55…1.65) |
| 8 | `windBias` | 0 | −1 left … +1 right |
| 9 | `driftDepth` | 24 pt | ground max depth (10…48) |
| 10 | `windowPileMax` | `max(8, driftDepth×0.68)` | computed |
| 11 | `dockPileMax` | `max(10, driftDepth×0.85)` | computed |
| 12 | `groundPileMax` | `driftDepth` | computed |
| 14 | `colW` | 3 pt | height-map column width |
| 15 | `gravity` | 900 pt/s² | clumps & balls |
| 16 | `pollInterval` | 1/30 s (1/15 s battery) | window-list poll |
| 17 | `maxClumps` | 900 | clump budget |
| 18 | `dockPad` | 10 pt | AX-fallback Dock padding |
| 19 | `dockTopOffset` | −1 pt | Dock pile top offset |
| 20-28 | `intensityFraction`, `fallSpeed`, `gustScale` | see §1 | derived from `targetFlakes` |
| 29 | `flakesInFront` | true | smallest layer may fall in front of windows |
| 30 | `inFrontFraction` | 0.45 | share of far-layer flakes that do |
| 31 | `ballStartRadius` | 3 pt | new snowball radius |
| 32 | `ballMaxRadius` | 28 pt | growth cap |
| 33 | `maxBalls` | 20 | balls per display |
| 34 | `dockGain` | 3.0 | Dock deposit multiplier |
| 36-40 | `snowOnWindows`, `snowOnDock`, `dockHoverDropSnow`, `autoClear`, `snowballsEnabled` | true, true, **false**, true, true | feature switches |
| 41-46 | buddy settings | — | non-goal |
| 47-49 | `plowStyle` 0, `plowSpeedScale` 1.0, `plowLivePreview` true | — | non-goal |
| 50 | `cleanupThreshold` | 0.8 | ground fullness that triggers auto sweep |
| 51 | `sweepDuration` | 7.0 s | plow base duration (non-goal) |
| 52 | `sweepInterval` | 180 s | auto sweep interval |
| 54-59 | garland/tree settings | — | non-goal |
| 61 | `showOverFullscreen` | true | snow over fullscreen apps |
| 62 | `saveBattery` | false | 30 fps, ≤140 flakes, 15 Hz poll |
| 63 | `screensaverIdleSeconds` | 0 | idle trigger (0/30/60/180/300/600) |
| 65-68 | reindeer settings | — | non-goal |
| 70-72 | `effectiveTargetFlakes` | `saveBattery ? min(targetFlakes,140) : targetFlakes` | actual per-display target |

**`Stats`** (76-140): `shared`, `flakesToday`, `snowmenBuilt`, `plowTrips`, `dayKey`, `dirty`, `lastFlush`, `dayFmt` ("yyyy-MM-dd", local time), `init`, `rollDayIfNeeded`, `addFlakeLanded` (flush at most every 2.5 s), `addSnowman`, `addPlowTrip`, `flush`.
**`DockTracker`** (149-): `isTrusted`, `refreshTrust`, `requestTrustAndOpenSettings`, `isAutoHideEnabled` (reads `com.apple.dock/autohide` at most every 0.5 s), `fetchFrame` (async), `queryFrame`. Linux equivalent needed: a panel geometry provider.

**SnowPhysics.swift**: `struct Layer {size, speed, alpha, sway, wind, z}` (4-10); `layers` (13-17); `rnd(a,b)` (19); `makeFlakeTexture` (22), `makeSparkleFlakeTexture` (42), `makeSnowballTexture` (83), `makeSpeckTexture` (106), `makeBulbTexture` (122); `final class Snowball` (143): `node, body, specks, x, y, r, pile(weak), below(weak), falling, dragging, vel, slideVx, burstOnLand, dropStartY, markedForRemoval, decor, shooter(weak)`, `init`, `layout`, `drop(vel:keepStack:burst:)`; `final class Flake` (194): `node, vel, size, swayAmp, swayFreq, phase, windFactor, inFront, isClump, ignoreID, ignoreUntil, canSettle, settleBelowY, discardOnLanding, sparkle, baseAlpha, baseVisualSize`; `final class Pile` (218): `minX, topY, width(let), maxH, h[], caps[], occ[], allowMoundGrowth, dockGapZone, body, shade, rim, dirty`, `init`, `makeCaps`, `updateMaxH`, `applyDockGapCap`, `count`, `total`, `col(at:)`, `colX`, `surface`, `add(at:amount:)`, `copySnow`, `relax`, `clear`, `redraw`, `remove`.

**SnowScene.swift** (function: line): `noteSpaceChange` 285 · `didMove` 289 · `didChangeSize` 315 · `layoutNightSky` 328 · `resetGround` 346 · `clearAll` 357 · `obtain` 398 · `recycle` 405 · `spawnFlake` 413 · `spawnClump` 445 · `release` 471 · `applyFullscreenSceneVisibility` 499 · `update` 575 · `updateMouseCapture` 627 · `ballAt` 647 · `above`/`base`/`stack` 656-669 · `mouseDown` 671 · `mouseDragged` 739 · `mouseUp` 752 · `stepDrag` 846 · `stackTarget` 862 · `removeDecor` 874 · `makeSnowman` 882 · `mouseOver` 978 · `surfaceUnderMouse` 984 · `updateRolling` 1001 · `roll` 1069 · `push` 1095 · `trimBalls` 1117 · `shatterStack` 1125 · `stepBalls` 1142 · `landingSurface` 1288 · `splat` 1304 · `poof` 1326 · `pollWindows` 1336 · `updateDock` 1593 · `applyDockFrame` 1599 · `estimateFullDockWidth` 1748 · `computeOcclusion` 1777 · `applyVerticalFade` 1828 · `rescaleFlakeSpeeds` 1838 · `stepFlakes` 1846 · `spawnSnowGlint` 1947. Nested types: `CleanupSurface` 36, `ActiveSweeper` 42, `GarlandBulb` 56, `DroppedGift`, `ChristmasTree`, `BuddyKind`, `BuddyAction`, `SnowBuddy` (non-goals). State vars 10-188: `display`, `coordinator`, `hostsDock`, `flakes`, `pool`, `piles: [Int: Pile]`, `lastRect: [Int: CGRect]`, `order: [(id, rect)]` (front→back), `frontOccluders`, `orderRawIdx`, `ground`, `dockPile`, `dockRect`, `dockGlassRect`, `dockIsEstimated`, `balls`, `activeBall`, `dragBall`, `dragTarget/Offset/Vel`, `lastMouse`, `cleanupActive`, `cleanupGraceUntil`, `sweepers`, `spaceGraceUntil`, `snowfallEnabled`, `hasFullscreenApp`, `onFullscreenChange`, `onDockStatusChange`, `static let dockID = -2` (188), `t`, `lastT`, `polledWindowListGeneration`.

**MultiDisplay.swift**: `DebugLog` 10 · `LaunchOptions` 21 (env switches) · `Persisted` 95 · `TestCommand` 193 · `TestCommandListener` 249 · `DisplayInfo` 314 (`current()`, `pixelSize`, `hasDockAtItsBottom` 359: `visibleFrame.minY − frame.minY > 20`, `hasDockAtItsSide` 362, conversions 373-400) · `DisplaySelection.resolve` 416 · `DisplayOverlay` 427 (`targetFrameRate` 436, `init` 438, `move(to:)` 495, `tearDown` 517) · `ReindeerFlight` · `TimedEventScheduler` 544 (`tick` 564, `sweep` 604, `fly` 615) · `SnowCoordinator` 652 (`hidesOverFullscreen` 659, `animatingScenes` 695, `setDisplay` 1055, `scheduleRebuild` 1086, `reconcileOverlays` 1103, `makeOverlay` 1130, `remove` 1147, `refreshWindowList` 1159, `advanceDockPoll` 1176, `pollDock` 1189, `dockHost` 1210, `fullscreenChanged` 1232, `applyFullscreenState` 1237, `updateFullscreenMonitor` 1261, `pollHiddenDisplays` 1275, `setStopped` 1286, `setSuspended` 1329, `handleSpaceChange` 1340).

---

## 1. Flakes

### 1.1 Depth layers (`SnowPhysics.swift:13-17`, all values per flake drawn uniformly from the range)

| Layer | Share (`r<0.28 / <0.62 / else`, SnowScene.swift:416) | `size` pt (× `flakeSizeScale`) | Base fall speed pt/s | alpha | sway amplitude pt/s | wind factor | z | Sparkle chance (432) | inFront chance (417) |
|---|---|---|---|---|---|---|---|---|---|
| far | 28 % | 2.0…3.3 | 24…40 | 0.36…0.56 | 5…10 | 0.5 | 1 | 0 | 45 % |
| mid | 34 % | 3.4…5.2 | 44…70 | 0.65…0.85 | 9…16 | 0.85 | 2 | 35 % | 0 |
| near | 38 % | 5.2…8.2 | 75…115 | 0.88…1.00 | 14…24 | 1.15 | 7 | 75 % | 0 |

Overall ≈ 40.4 % crystal flakes; 12.6 % of all flakes are "inFront".

### 1.2 Per-flake fields set at spawn (`spawnFlake`, SnowScene.swift:413-443)

```swift
f.size = CGFloat.random(in: L.size) * Cfg.flakeSizeScale
f.vel = CGVector(dx: burst ? rnd(-35, 35) : 0, dy: -CGFloat.random(in: L.speed) * Cfg.fallSpeed * speedMul) // speedMul = burst ? rnd(1.15,1.55) : 1
f.swayAmp = CGFloat.random(in: L.sway); f.swayFreq = rnd(0.6, 1.6); f.phase = rnd(0, 6.28)
f.windFactor = L.wind
f.node.zRotation = f.sparkle ? rnd(0, 1.05) : 0
f.baseAlpha = CGFloat.random(in: L.alpha)
let visual = f.size * 2.2 * (f.sparkle ? 1.95 : 1.25)     // visual only; physics use f.size
let spawnY = y ?? size.height + rnd(2, 30)
f.node.position = CGPoint(x: rnd(-40, size.width + 40), y: spawnY)
```
Visual diameter = `size × 2.75` (soft flake) or `size × 4.29` (crystal). The sprite is square, centred, anchor (0.5, 0.5). `vel.dx` is never used for normal flakes (dead value).

### 1.3 Settings → physics

| Setting | Effect |
|---|---|
| `targetFlakes` (40…950, default 340) | target count **per display** (no area normalisation); `intensityFraction = clamp((n−40)/910, 0, 1)`; `fallSpeed = 1.15 + 1.95·f` (1.15…3.10); `gustScale = 0.75 + 1.10·f` (0.75…1.85). Defaults: f = 0.3297, fallSpeed 1.793, gustScale 1.113. Slider change rescales existing flakes: `vel.dy *= new/old` (SnowScene.swift:1838-1844). |
| `saveBattery` | `effectiveTargetFlakes = min(targetFlakes, 140)`; 30 fps; poll 1/15 s. Excess flakes are not culled, they just stop being replaced. |
| `flakeSizeScale` (0.55…1.65) | multiplies `size` of **new** flakes only; affects visual size and deposit amount, not speed. |
| `windBias` (−1…1) | horizontal drift `windBias × 150` pt/s for normal flakes (× wind factor), `windBias × 55` pt/s for clumps. UI snaps \|v\| < 0.05 to 0 (AppDelegate.swift:1595-1600). |
| `driftDepth` (10…48, rounded) | pile caps: window `max(8, d×0.68)`, Dock `max(10, d×0.85)`, ground `d`. Defaults 16.32 / 20.4 / 24. |
| sway | **no setting exists**; only the layer table and per-flake `swayFreq = rnd(0.6,1.6)` Hz. |

### 1.4 Motion (`stepFlakes`, SnowScene.swift:1846-1945)

```swift
let gust = (14 * sin(t * 0.11) + 9 * sin(t * 0.37 + 1.3) + 6 * sin(t * 0.9 + 0.4)) * Cfg.gustScale   // ±29 pt/s × gustScale
let wind = Cfg.windBias * 150 + gust
// normal flake:
let sway = sin(t * f.swayFreq + f.phase) * f.swayAmp          // pt/s
p.x += (wind * f.windFactor + sway) * dt
p.y += f.vel.dy * dt
if p.x < -40 { p.x += size.width + 80 } else if p.x > size.width + 40 { p.x -= size.width + 80 }   // torus in x
// clump:
f.vel.dy -= Cfg.gravity * dt; f.vel.dx *= max(0, 1 - 1.2 * dt)
p.x += (f.vel.dx + Cfg.windBias * 55) * dt; p.y += f.vel.dy * dt
```
So: vx = `windBias×150×windFactor + gust×windFactor + sway`; vy = constant per flake (−24…−115 × fallSpeed). Gust period content: 0.11, 0.37, 0.9 rad/s. With windBias = ±1 a near flake drifts up to 150×1.15 + 29×1.85×1.15 + 24 ≈ 258 pt/s.

**Vertical fade** (`applyVerticalFade`, 1828-1836), applied every frame to live normal flakes:
```swift
let fadeT = min(1, (y / size.height) / 0.75); let factor = 0.45 + 0.55 * fadeT   // 1.0 at y ≥ 0.75·H, 0.45 at y = 0
node.size = baseVisualSize * factor
let tw = f.sparkle ? (0.62 + 0.38 * sin(t * 4.2 + f.phase * 3.0)) : 1.0
node.alpha = f.baseAlpha * factor * tw
if f.sparkle { f.node.zRotation += dt * 0.5 }                                   // rad/s
```

**Top-up** (1939-1943): `if snowfallEnabled { deficit = min(14, effectiveTargetFlakes − normalCount); spawn that many }` — max 14 new flakes per frame (340 flakes refill ≈ 25 frames; 950 ≈ 68 frames at 60 fps). Scene creation pre-fills `effectiveTargetFlakes` flakes at `y = rnd(0, height)` (line 309).

**Removal**: landed (§2.3); inside any `order` window rect (only if `!inFront && !canSettle`); `p.y < −20`; clumps also when `|x| > width+80`. Landed crystal flakes spawn a **glint** (1947-1966): bulb sprite 14×14 tinted (1.0, 0.80, 0.42), additive, alpha 0.9, scale 0.35 → 1.15/α 0.75 over 0.18 s → 0.6/fade over 0.5 s; max 24 live; z 5.3.

**Textures** (all procedural):
- Soft flake (`makeFlakeTexture`, SnowPhysics.swift:22-40): 64×64 radial gradient, centre, radius 32; stops 0 → (1.00, 0.99, 0.95, 1.0), 0.32 → (1.00, 0.96, 0.86, 0.72), 0.62 → (1.00, 0.84, 0.52, 0.22), 1 → (1.00, 0.80, 0.45, 0).
- Crystal (`makeSparkleFlakeTexture`, 42-81): 96×96; glow radial gradient radius 0.34·s from (1, 0.88, 0.56, 0.65) to (1, 0.80, 0.42, 0); six arms at `i·60°` from centre to 0.45·s, stroke (1.0, 0.99, 0.94, 0.98) width 3.4 round caps; per arm two chevron pairs (base at 0.20·s, length 0.11·s and base 0.33·s, length 0.095·s) branching at ±π/3.4, width 2.4; centre disc Ø 10.4 (1, 1, 0.97).
- Bulb (`makeBulbTexture`, 122-140): 48×48 radial (1,1,1,α) α = 1.0 / 0.72 / 0.18 / 0 at 0 / 0.24 / 0.56 / 1.

**Clumps** (`spawnClump`, 445-469): `isClump = true`, soft texture, `size = rnd(2.5, 5)`, visual `size × 2.2`, alpha 0.95, z 6, `ignoreUntil = t + 0.35`, flags `canSettle`, `settleBelowY`, `discardOnLanding`, `ignoreID = sourceID`.

---

## 2. Accumulation

### 2.1 Surfaces and representation

A `Pile` is a height map: `n = max(1, ceil(width / 3))` columns of 3 pt (`SnowPhysics.swift:238`); column centre `colX(c) = minX + (c + 0.5)·3`; surface `topY + h[c]`; `h` in pt. Per pile: `caps[]` (max height per column), `occ[]` (hidden), `maxH`.

| Surface | Where | Geometry | `maxH` | Created in |
|---|---|---|---|---|
| Ground | one per scene | `minX 0, topY 0, width = scene.width` | `groundPileMax = driftDepth` | `resetGround` (SnowScene.swift:346-355) |
| Window top | one per eligible window id | `minX = r.minX + winInset` (6.5 pt; 10 pt on macOS 26+), `width = max(24, r.width − 2·winInset)`, `topY = r.maxY` | `windowPileMax` | `pollWindows` 1519-1585 |
| Dock top | only on the Dock's display | see §2.6 | `dockPileMax` | `applyDockFrame` 1599-1746 |

Rendering per pile (three `SKShapeNode`s): **body** fill (1.0, 0.985, 0.955, 0.97), no stroke, z 5; **shade** same path, fill (0.52, 0.62, 0.86, 0.9), offset (0, −1.5), z 4; **rim** open polyline stroke (1.0, 0.86, 0.52, 0.72), width 2.2, round caps/joins, additive, offset (0, +0.6), z 5.1 (`SnowPhysics.swift:242-259`).

### 2.2 Shaping

**Caps (rounded ends)** — `makeCaps` (265-270):
```swift
let edgeDist = min(CGFloat(i) + 0.5, CGFloat(n - i) - 0.5) * Cfg.colW   // distance of column centre from nearest end
let t = min(1, edgeDist / (maxH * 2.2))
return maxH * t.squareRoot()
```
Full depth is reached 2.2·maxH pt from each end (ground: 52.8 pt at default; window 35.9; Dock 44.9).

**Ground mounds** (only `allowMoundGrowth`, i.e. the ground while not fullscreen), inside `add` (316-325):
```swift
if allowMoundGrowth && !inGap && nextH >= caps[i] * 0.94 {
    let wave = 0.72 + 0.28 * sin(CGFloat(i) * 0.045)                 // spatial period ≈ 139.6 columns ≈ 419 pt
    let moundCeiling = maxH * (1.75 + 0.55 * wave)                    // 1.992…2.30 × maxH
    let edgeDist = min(CGFloat(i) + 0.5, CGFloat(count - i) - 0.5) * Cfg.colW
    let edgeT = min(1, edgeDist / (moundCeiling * 1.8))
    let maxCap = moundCeiling * edgeT.squareRoot()
    if caps[i] < maxCap { caps[i] = min(maxCap, caps[i] + amount * w * 0.35) }
}
```
So a column at ≥ 94 % of its cap lets the cap grow at 0.35× the deposit rate, up to 2.3× `driftDepth` (55.2 pt at default). `updateMaxH` (273) and a Dock-gap change reset caps to `makeCaps`.

**Dock gap zone** (ground only, `computeOcclusion` 1798-1810): `gap = (gr.minX, gr.maxX, max(5.5, gr.minY + 0.5))` with `gr = dockGlassRect ?? dockRect`; columns inside `[minX, maxX]` get `caps = min(caps, gap.maxH)` and no mound growth. Effect: snow fills the strip under the Dock up to its underside.

**Slump** (`relax`, 344-357), run once per redraw: for each unoccluded adjacent pair, if `|h[i] − h[i+1]| > 1.0` move `m = (|d| − 1) × 0.3` from the higher to the lower (clamped to `[0, caps]`). Slopes steeper than 1 pt / 3 pt decay 30 % per redraw. Redraw happens only when `pollWindows` runs → **every pollInterval (1/30 s; 1/15 s in battery mode)**, plus on Dock/settings changes. `redraw()` keeps `dirty` true while `relax()` still moves > 0.02.

**Path** (364-395): if `total < 0.5` nothing is drawn; else polygon `(minX, topY)` → `(colX(c), topY + h[c])` for all c → `(minX+width, topY)` → close. Rim: polyline only through columns with `h > 0.6` (breaks elsewhere).

### 2.3 Growth rate (deposits)

`Pile.add(at: c, amount:)` (309-331): offsets/weights `(0,1) (−1,0.75) (1,0.75) (−2,0.45) (2,0.45) (−3,0.2) (3,0.2)`; occluded columns skipped; each `h[i] = min(caps[i], h[i] + amount·w)`; `dirty = true`. Footprint 21 pt wide, total height-sum added = 3.8 × amount.

Landing rules (`stepFlakes` 1876-1912), only while `!hasFullscreenApp` and the flake moved down (`p.y < prevY`):

1. **Dock** first (if `dockPile`, column exists, not ignored): crossing `prevY >= s && p.y < s` → `add(c, (isClump ? 1.6 : size×0.16) × dockGain(3.0))`; a normal flake also adds `size×0.15` to the **ground** at the same x (if that ground column is unoccluded). Flake removed.
2. **Window tops**, front → back, only if `!inFront`, column unoccluded, same crossing test → `add(c, isClump ? 1.6 : size×0.16)`; removed.
3. **Ground**: `p.y < ground.surface(c)` → if unoccluded `add(c, isClump ? 1.6 : size×0.12)`; removed even if occluded (snow discarded there).

Deposit is gated: `deposit = !discardOnLanding && (canSettle || (!cleanupActive && t >= cleanupGraceUntil))`. Ledge clumps (`canSettle`) may only land on a pile with `topY < settleBelowY − 0.5` and never on `ignoreID` (for `canSettle` clumps, permanently).

Numbers at defaults (mid flake size ≈ 4.3): ground +0.52 pt, window +0.69 pt, Dock +2.06 pt at the centre column per landing. [computed] A 24 pt ground column needs roughly 46 centre hits (~175 spread hits) → several minutes on a 1920×1080 display at 340 flakes.

`Stats.flakesToday` increments for every landed **normal** flake (Dock, window, ground), regardless of deposit.

### 2.4 Occlusion (`computeOcclusion`, 1777-1826)

- Window pile column c: occluded if `(colX, topY+1)` lies off-screen or inside a rect of a window **in front** (`frontOccluders` with smaller raw index). Becoming occluded sets `h = 0` (snow silently discarded); uncovering leaves 0.
- Ground column: occluded if `(colX, 1)` is inside any `order` window rect (a window reaching the bottom hides the ground snow behind it); `h = 0` on transition.

### 2.5 Window eligibility and lifecycle (`pollWindows`, 1336-1591)

Shared list `CGWindowListCopyWindowInfo([.optionOnScreenOnly, .excludeDesktopElements])` refreshed every `pollInterval` (`MultiDisplay.swift:1159-1170`). A window gets a pile iff: onscreen; `storeType != 0`; alpha ≥ 0.05; width ≥ 80 and height ≥ 40; intersects this display; owner ≠ own PID; app not terminated/hidden; not system chrome (bundle ids `com.apple.dock/controlcenter/notificationcenterui/screencaptureui/WindowManager/systemuiserver`, contains `wallpaper`; owner names Dock/程序坞/Wallpaper/Window Server/screencaptureui/Screenshot/截屏/WindowManager/ControlCenter/控制中心/NotificationCenter/通知中心); not QuickLook; **layer == 0**; app activation policy `.regular` (when known); not native-fullscreen; not backdrop-sized (`width ≥ 0.92·hostW && height ≥ 0.85·hostH`). Floating panels (layer 0…19, alpha ≥ 0.15, ≥ 100×60) and backdrop/fullscreen windows become occluders only.

**Fullscreen verdict** (1439-1472): `host` = display sharing most area; `notchSafeTop = max(56, 0.055·hostH)`; `reachesBottom = maxY ≥ host.maxY − 2`; `reachesTop = minY − host.minY ≤ notchSafeTop`;
`isNativeFullscreen = host == myDisplay && width ≥ 0.99·hostW && reachesBottom && reachesTop && (height ≥ 0.99·hostH || dockHoldsBottom || dockHiddenHere || !menuBarVisible || (keepExistingFS && dockIsOnHost))`. Finder desktop (menu bar + Dock visible) is exempt. On change → `onFullscreenChange`, `applyFullscreenSceneVisibility` (§4).

Per window (1509-1585), with `spaceSwitching = t < spaceGraceUntil` (1.0 s after a Space change):
- Gone / minimized / `snowOnWindows` off: `release(pile, vel: 0)` (no burst while space-switching), pile removed.
- Width changed by > 0.5: `release(vel: 0)`, new empty pile.
- `minX` or `maxY` moved by > 0.3 (drag): `v = (ΔminX/dt, ΔmaxY/dt)` with `dt` = the current frame's dt (not the time since the last poll — velocities are ~2× over-estimated at 60 fps vs 30 Hz polling); pile repositioned, then `release(pile, vel: v)`.
- Height-only resize (same width/minX/top): pile kept as is.
- Space switching: pile silently repositioned.

**`release(pile, vel, id)`** (471-497) — turns a pile into clumps:
```swift
let fling = CGVector(dx: clamp(vel.dx * 0.5, -900, 900), dy: clamp(vel.dy * 0.4, -300, 500))
for b in balls where b.pile === p { b.drop(vel: (fling.dx*0.35 + rnd(-20,20), clamp(fling.dy*0.25,-60,140) + rnd(10,45)), keepStack: true, burst: false) }
let total = p.total; guard total > 0.5 else { p.clear(); return }
let budget = CGFloat(max(0, Cfg.maxClumps - flakes.count + Cfg.targetFlakes))      // ≈ 900 − live clumps
let k = min(1, budget / max(1, total / 3.5))
for c in 0..<p.count where p.h[c] > 0.6 { var amount = p.h[c] / 3.5 * k
    while amount > 0 { if amount < 1 && random() > amount { break }
        spawnClump(at: (colX(c) + rnd(-1.5,1.5), topY + rnd(0, h[c])), vel: (fling.dx + rnd(-40,40), fling.dy + rnd(10,80)),
                   sourceID: id, canSettle: true, settleBelowY: p.topY); amount -= 1 } }
p.clear()
```
One clump per 3.5 pt of column height; balls on the pile drop intact (keep stack) and may land on lower surfaces.

### 2.6 Dock pile (`applyDockFrame`, 1599-1746; poll in `MultiDisplay.swift:1176-1230`)

Poll: skipped unless `snowOnDock || christmasTreesEnabled || dockBuddyEnabled`; every 0.45 s, or 0.09 s when the pointer on the Dock display is within 150 pt of the bottom. Host display = largest overlap with the Dock rect; without a frame: first display with `hasDockAtItsBottom`, else side, else main.

Frame acceptance: `effectiveF = nil` if fullscreen, or `hostsDock && autoHide && mouse.y > 96` (auto-hidden Dock not revealed), or not host. Then `glassTopY = rawTopY − 4`; `reserved = visibleFrame.minY − frame.minY`; if `10 < reserved ≤ rawTopY + 2` → `glassTopY = reserved − 4`; `glassBottomY = max(5, rawBottomY + 5)`; accepted only if `f.width > f.height && rawBottomY < 40 && glassTopY > 12` (bottom Dock). If `!dockHoverDropSnow` and the pointer is within the glass rect inflated by (36, 26), the update is skipped (no magnification tracking). Snow rect `r = (glass.minX + snowInset, glass.minY, max(60, glass.width − 2·snowInset), glass.height)`, `snowInset` 6.5 (8 on macOS 26+). Pile: `minX r.minX, width r.width, topY r.maxY + dockTopOffset(−1)`. Fallback estimate (no AX trust, `reserved > 20`): `estW = estimateFullDockWidth`, centred, glass `(estX−8, 5, estW+16, max(12, reserved−9))`.

Change handling: unchanged rect (±0.5) → nothing. Otherwise, with an old pile:
- fullscreen / autoHidden / space-grace → balls on it removed silently; pile removed.
- `dockHoverDropSnow || r == nil || !snowOnDock` → resting balls (and snowmen) dropped with `(rnd(−115,115), rnd(130,250))`, decor removed; `release(p, vel: hoverDrop ? (rnd(−70,70), 215) : 0, id: dockID)`; pile removed.
- otherwise (geometry change, hover-drop off) → pile removed and recreated; **snow copied column-by-column by x** (`copySnow`: `h = min(caps, old.h)`), balls re-parented, clamped inside, `y = topY + r − 1.5`.

**Dock hover shake** (`stepDockHoverShake`, Festive 107-136; only when `dockHoverDropSnow`): trigger when the pointer (no drag active) is inside `0 ≤ y ≤ dockRect.maxY + 18`, `minX ≤ x ≤ maxX`, on entry or after 0.45 s with a > 10 pt move; if the pile has `h > 0.8` anywhere or resting balls → balls drop `(rnd(−120,120), rnd(140,260))`, pile `release(vel: (rnd(−80,80), 215))`.

### 2.7 What clears snow (complete list)

| Event | Effect |
|---|---|
| Plow sweep (non-goal, snow state only) | `startCleanup` → each pile with any `h > 0.4` gets a sweeper; columns passed (`h > 0.4`) zeroed, 1 clump per 4.5 pt thrown left `(rnd(−320,−140), rnd(90,220))`, `discardOnLanding`; balls on the surface poofed; `finishCleanup` (Festive 1175) clears **all** piles and sets `cleanupGraceUntil = t + 1.2` (no deposits for 1.2 s). Trigger (`TimedEventScheduler.tick`, MultiDisplay 588-603): every 1 s, if `autoClear` and (`groundFullness ≥ 0.8` on any live scene or `activeTime − lastSweepAt ≥ sweepInterval`), and no live scene is already cleaning. `groundFullness` = mean `h/caps` over unoccluded columns with `caps > 1`. |
| "💨 摇落积雪" (`shakeItOff`, Festive 1543) | every pile `release` with upward fling (windows `(rnd(−260,260), rnd(260,440))`, Dock `(±240, 240…400)`, ground `(±220, 280…460)`); every resting ball drops `(±220, 200…380)`, `keepStack: false`, `burst: true` → shatters on landing. |
| Window closed/resized/moved, Dock moved, settings off | §2.5, §2.6 (`setSnowOnWindows` 1577, `setSnowOnDock` 1592) |
| Occlusion transition | `h = 0` for that column |
| Fullscreen entry | all window piles removed, Dock pile removed, ground hidden (kept, `allowMoundGrowth = false`) |
| Scene size change | `resetGround`: ground recreated **empty**; balls resting on the ground are dropped and shatter into mounds on the new ground (SnowScene.swift:346-355, 315-326) |
| Pause | `clearAll`: every pile cleared, balls removed, flakes recycled (357-396) |
| Drift-depth slider | `updateMaxH` clamps `h` to new caps (≥ 0.2 pt change), mounds reset |

No melting: grep for melt/evaporate/decay finds nothing outside `Audio.swift`.

---

## 3. Mouse: rolling, dragging, snowmen

### 3.1 Click-through and hit testing

The overlay window has `ignoresMouseEvents = true`; each frame `updateMouseCapture` (627-645) sets capture iff dragging something or the pointer is over a ball (`ballAt`: resting, visible, `dist ≤ r + 2`, highest y wins), buddy, gift or tree, and not over the settings panel. So clicks reach the scene only while hovering a ball.

### 3.2 Rolling (`updateRolling`, 1001-1067) — runs every frame when `snowballsEnabled`, not fullscreen, no drag

1. `dx = mouse.x − lastMouse.x` (lastMouse updated here and in `stepDrag`).
2. Pick pile `p`: keep `activeBall.pile` if the ball is resting, is a stack top, `|mouse.y − topY| < max(42, 2r + 12)` and `|dx| < r + 36`; else `surfaceUnderMouse(mouse)`; else `activeBall = nil`, stop.
3. `guard |dx| > 0.2` — slower horizontal motion does nothing.
4. Ball: keep active ball if on `p`, stack top, `|b.x − (mouse.x − dx)| < r + 32`; else first resting ball on `p` with `|x − mouse.x| < r + 10` (if it is a snowman base → stop: snowmen are never *started* by rolling); else **create** a new ball if the column under the pointer has `h > 1.5` and is unoccluded: `r = 3`, `x = mouse.x`, `y = topY + r − 1.5`, `pile = p`, then `trimBalls()`; else stop.
5. Ground: `newX = clamp(mouse.x, minX + r, minX + width − r)`; if moved > 0.01 → `roll` + `push`.
6. Window/Dock: `rollX = clamp(mouse.x, minX − 2, minX + width + 2)` → `roll` + `push`; if `mouse.x < minX + 1` or `> minX + width − 1`: ball placed 2 pt outside the edge, `activeBall = nil`, `drop(vel: (clamp(dx×20, ±220) + (offLeft ? −45 : 45), 8), keepStack: true)` → it falls off the ledge.

`surfaceUnderMouse(m)` (984-999): (a) any resting base ball whose pile is `p` with `|m.x − b.x| < r + 8` and `topY − 6 ≤ m.y ≤ topY + 2r + 8` → `p`; (b) Dock pile if `mouseOver`; (c) pointer inside `dockRect` → nil; (d) windows front → back: pile under pointer → it, else rect contains → nil; (e) ground if `mouseOver`; else nil. `mouseOver` (978-981): column exists, unoccluded, `topY − 6 ≤ m.y ≤ topY + h + 14`.

### 3.3 What a ball collects (`roll`, 1069-1093)

```swift
if b.r < Cfg.ballMaxRadius {
    var collected: CGFloat = 0
    let from = min(b.x, newX) - b.r * 0.8, to = max(b.x, newX) + b.r * 0.8
    let frac = min(0.6, 0.6 * abs(moved) / (1.6 * b.r))
    for c in c0...c1 where !p.occ[c] { let take = p.h[c] * frac; p.h[c] -= take; collected += take }
    let area = CGFloat.pi * b.r * b.r + collected * Cfg.colW * 0.8     // 1 pt of column height = 2.4 pt²
    b.r = min(Cfg.ballMaxRadius, (area / .pi).squareRoot())
}
b.x = newX; b.specks.zRotation -= moved / b.r
```
Up to 60 % of the snow under the ball's footprint is taken per pass (scaled by `|moved| / (1.6 r)`); the ball grows from r = 3 to r = 28 (needs ≈ 1014 pt of collected column height). The speck layer rotates by `moved / r` radians (clockwise for rightward motion); the lit body never rotates.

**Chain push** (`push`, 1095-1115): resting stack-top balls ahead on the same pile are moved to `need = pusher.x + dir·(pusher.r + o.r)` (they also collect snow via `roll`); if `need` falls outside `[minX(+o.r), maxX(−o.r)]` (r-inset on the ground, raw edges elsewhere) the ball is placed there and `drop(vel: (dir·140, 25), keepStack: true)`.

### 3.4 Ball states and physics (`stepBalls`, 1142-1286)

| State | Behaviour |
|---|---|
| `falling` | `vel.dy −= 900·dt`; `x += vx·dt`, `y += vy·dt`; specks rotate by `−vx·dt / r`. When `vy < 0` and `landingSurface` crossed (Dock → windows front→back → ground, `prevBottom ≥ s && bottom < s`, column unoccluded): `fallDist = dropStartY − (topY + r)`; **shatter** iff `burstOnLand \|\| shooter \|\| p === ground \|\| (p === dockPile && (fallDist > 95 \|\| \|vy\| > 250))`; else if stack-top, no decor, `stackTarget` with `|target.y − (topY + target.r)| < 60` → **stack** (3 → snowman); else **land intact**: `slideVx = clamp(vx×0.42, ±170)`, `y = topY + r − 1.5`, 5 splash clumps `(rnd(−70,70), rnd(30,100))` discard-on-land. Removed at `y < −2r` or `x < −100` / `> width + 100`. |
| `dragging` | position set by `stepDrag` |
| stacked (`below != nil`) | `x = under.x`, `y = under.y + under.r + r×0.82`; if `under` vanished → `drop(vel: 0, keepStack: false)` |
| resting on pile | slide: `x += slideVx·dt`, `slideVx *= max(0, 1 − 6.5·dt)` until `|slideVx| ≤ 2`; non-ground pile: `x` outside `[minX, minX+width]` → `drop(vel: (slideVx, 5), keepStack: true)`; ground: x clamped to `[minX+r, maxX−r]`; `isHidden = occ[column]` (or true if no column); `y = topY + r − 1.5` |
| no support | `drop(vel: 0)` |

`drop(vel, keepStack, burst)` (SnowPhysics 179-191): `falling = true, dragging = false, pile = nil, slideVx = 0, dropStartY = y, burstOnLand = burst`, `below = nil` unless `keepStack`.

`shatterStack` (1125-1140): base → `splat` on the pile: mound `snow = π r² × 0.7 / 3` pt of height-sum spread over `half = max(2, Int(r×1.4/3))` columns each side with triangular weights, capped; plus `min(14, Int(r×0.6)+2)` clumps `(vx×0.2 + rnd(−90,90), rnd(60,180))` that may re-deposit. Upper balls → `poof` (`min(40, Int(r×1.6))` clumps, discard-on-land). `poof` alone (projectile hits) also emits `min(40, Int(r×1.6))` clumps `(vx×0.3 + rnd(−90,90), rnd(40,170))`.

**Stacking rule** (`stackTarget`, 862-872): candidate `c` ≠ b, resting, not dragging/hidden, is a stack top, stack size < 3; `|b.x − c.x| < c.r×0.9 + b.r×0.3`; `0 < b.y − c.y < c.r + b.r + 30`; nearest `dx` wins. Stack tiers overlap 18 % of the upper radius (`y = under.y + under.r + r×0.82`).

### 3.5 Dragging (mouseDown 671-738, mouseDragged 739-750, stepDrag 846-860, mouseUp 752-844)

- Down on a **snowman base** (no `below`, has `above`) → whole snowman dragged: `pile = nil`, z = `8 + 0.3·idx`.
- Down on a lone or upper ball → every ball above it is dropped `(rnd(−50,50), rnd(40,100))`; decor of the stack removed; `below = nil`; z = 8.
- `dragOffset = (b.x − m.x, b.y − m.y)`; each frame `target = dragTarget + dragOffset`, ball teleports to target; `dragVel` = smoothed pointer velocity with `blend = 1 − 0.7^(dt·60)`; specks rotate by `Δx / r`.
- Up: if the ball is a stack top and a `stackTarget` exists → `below = target`, z = `6.5 + 0.3·idx`, **3 balls → `makeSnowman`**. Else `drop(vel: (clamp(dragVel.dx×0.5, ±600), clamp(dragVel.dy×0.5, ±400)), keepStack: true, burst: false)` — thrown with half the pointer speed; shatters on the ground, lands intact on windows, shatters on the Dock only if `fallDist > 95 || |vy| > 250`.

### 3.6 Snowman (`makeSnowman`, 882-976) — exactly 3 balls: base `st[0]`, body `st[1]`, head `st[2]`

With `R = head.r`, decor node (z +0.5) on the head: eyes Ø `2·max(1, 0.09R)` at `(±0.3R, 0.22R)`, gray 0.08; carrot triangle `(0.02R, 0.06R) → (0.75R, −0.04R) → (0.02R, −0.12R)`, (0.96, 0.52, 0.13); 5 smile dots Ø `2·max(0.7, 0.05R)` at angle `π(1.2 + 0.15k)`, radius `0.42R`, y − 0.05R, gray 0.1; scarf rounded rect `(−0.85R, −0.98R, 1.7R × 0.3R)` corner 0.12R, red (0.82, 0.16, 0.18); scarf tail `(0.3R, −1.55R, 0.28R × 0.7R)` corner 0.08R, rotated −0.15 rad; hat gray 0.14: brim `1.55R × max(2.2, 0.22R)` corner 0.08R at `(0, 0.88R)`, crown `1.0R × 0.85R` corner 0.1R at `(0, 1.32R)`, red band `1.02R × max(1.6, 0.18R)` at `(0, 1.03R)`. Body decor (`B = body.r`): 3 buttons Ø `2·max(0.8, 0.07B)` at `(0, B(0.35 − 0.33k))` gray 0.08; stick arms brown (0.42, 0.28, 0.16), width `max(1.2, 0.09B)`, round caps: `(±0.85B, 0.15B) → (±1.75B, 0.65B)` and twig `(±1.4B, 0.45B) → (±1.55B, 0.85B)`. Then `Stats.addSnowman()`.

Afterwards: **stays, does not melt, does not shrink**. It can be dragged as a whole (grab base), or split (grab an upper ball), pushed by a rolling ball (base moves, tiers follow), rolled/slid off a ledge (falls intact, `keepStack: true`), shattered on the ground/Dock hard landing, poofed by the plow, burst by "摇落积雪" or the Dock hover shake, removed on fullscreen entry/pause. No size ordering of the three balls is enforced.

**Limits / other producers**: `maxBalls = 20` per display; `trimBalls` (1117-1123) removes the earliest resting, non-dragging, **decor-less** ball that is not `activeBall`. [INFERENCE from code] snowman *bases* carry no decor, so they are trimmable (body/head then fall and shatter). "⛄ 堆个雪人" (`buildRandomSnowman`, Festive 1478-1541): 75 % prefers an open Dock column (≥ 44 pt from balls, 8 columns margin), else ground (55 pt, 14 columns margin), fallbacks random; radii Dock `[17, 12.5, 9]`, ground `[22, 16, 11.5]`; pop-in scale 0.2 → 1.08 (0.14 s) → 1.0 (0.08 s) staggered 0.08 s per tier. Buddies build them with radii Dock `[15, 11, 8]`, elsewhere `[19, 14, 10]` (Buddies 1478-1556); buddies toss balls r `rnd(7, 10.5)` and cannon balls r 10.5 with `burst: true`.

**Ball textures**: body (`makeSnowballTexture`, 83-104) 128×128, ellipse inset 1 clipped, radial gradient from centre (0.38s, 0.64s) r 0 to (0.5s, 0.5s) r 0.55s (`drawsAfterEndLocation`): 0 → (1, 1, 1), 0.55 → (0.94, 0.96, 1.00), 1 → (0.68, 0.75, 0.88). Specks (106-120) 128×128, clipped to ellipse inset 6, 30 discs Ø `rnd(3, 8)` at `(rnd(6, 114), rnd(6, 114))`, (0.66, 0.73, 0.87, rnd(0.25, 0.55)), initial rotation `rnd(0, 6.28)`. Both sprites are drawn at `2r × 2r`.

---

## 4. Fullscreen / screensaver / hide rules

**Fullscreen app on a display** (verdict in §2.5; `applyFullscreenSceneVisibility`, SnowScene.swift:499-573):
- Scene side (always): Dock frame cleared (Dock pile + balls on it removed), cannon/buddies/trees/gifts/reindeer hidden or removed, **falling and projectile balls removed, other balls hidden**, sweeper state cleared, **ground `allowMoundGrowth = false`, body/shade/rim hidden** (heights kept), all clumps recycled, **all window piles removed** (`piles`, `lastRect`, `order` emptied), window garlands removed, `view.window.ignoresMouseEvents = true`. Flakes keep falling but the landing block is skipped, so they fall through and vanish at `y < −20`. `update` skips trees/buddies/rolling/drag/balls. Scheduler ignores the scene (`live` = non-fullscreen scenes).
- Coordinator side (`applyFullscreenState`, MultiDisplay 1237-1259): `hide = fullscreen && !Cfg.showOverFullscreen` → `setRenderingPaused(true)` + `orderOut()`; a 0.5 s timer then calls `refreshWindowList()` + `scene.pollWindows(dt: 0.5)` for hidden overlays only. On exit: ground unhidden and mounds re-enabled, everything re-shown, `updateDock()`, `syncTreeTargets()`; window piles reappear empty at the next poll.

**Pause "⏸ 暂停"** (`setStopped`, MultiDisplay 1286-1327): `snowfallEnabled = false`, `clearAll()`; 80 ms later (if still stopped, same generation) `clearAll()`, `scene.isPaused = true`, view paused, window ordered out. Resume: `clearAll()`, `snowfallEnabled = true`, unpaused, fullscreen rule re-applied, ordered front. Sky refills at 14 flakes/frame.

**Suspend** (display sleep / fast user switch, AppDelegate 218-225 → `setSuspended` 1329-1338): render loops paused (`view.isPaused`), windows stay; on wake unpaused + ordered front. `update` is not called while paused, so `t` and the scheduler clock do not advance; on resume dt is clamped to 0.05 s.

**Space switch** (`handleSpaceChange` 1340-1349): `noteSpaceChange()` → `spaceGraceUntil = t + 1.0` (windows vanish/move silently, Dock changes hide silently); overlays un-paused and ordered front; Dock polled at once.

**Screensaver / "idle"**: `Cfg.screensaverIdleSeconds` (0 default; pill cycles 0/30/60/180/300/600). Every 5 s (AppDelegate.swift:194, 199-206): if set and the saver is not active, `idle = seconds since last input of any type`; if `idle ≥ threshold` → close settings, `auroraSaver.start()` — an opaque panel per **attached** display at window level `screenSaver + 5`, fades in 0.45 s, exits on any click/key or a mouse move ≥ 16 pt after 0.65 s. It does **not** pause, clear or hide the snow overlays; they keep simulating underneath (overlay level `statusWindow + 1` is below the saver). There is no other "idle" behaviour for snow.

**Dock pile hidden** when: not the Dock's display; fullscreen; auto-hidden Dock with pointer > 96 pt above the bottom; Dock not at the bottom edge / frame invalid; `snowOnDock` off; estimate impossible (`reserved ≤ 20`).

**Ground snow hidden** when: fullscreen; column occluded by a window touching the bottom; whole overlay hidden (pause / fullscreen-hide). Never otherwise (no "hide ground" setting).

**Night band** (`layoutNightSky`, 328-344): sprite `max(120, 0.20·H)` tall at the top, z −5, 4×256 image, linear gradient bottom→top: (0.03, 0.07, 0.20, α 0) → (0.04, 0.09, 0.24, α 0.10) at 0.55 → (0.05, 0.10, 0.28, α 0.30).

Overlay window facts relevant to Linux (`DisplayOverlay.init`, MultiDisplay 438-475): borderless non-activating transparent panel, `sharingType = .none` (never captured by screen recording), level `statusWindow + 1`, `.canJoinAllSpaces, .stationary, .fullScreenAuxiliary, .ignoresCycle`, `ignoresMouseEvents = true`, view `allowsTransparency`, `preferredFramesPerSecond` 60/30.

---

## 5. Scene↔scene hand-off of flakes

**Not implemented.** Each scene's flakes are independent: they spawn at `x ∈ rnd(−40, W+40)` and wrap inside their own display (`SnowScene.swift:1866`), so a flake leaving display A's right edge re-enters A's left edge; display B's sky is filled independently from its own count. There is no shared flake list, no neighbour lookup for flakes, and clumps simply die beyond ±80 pt. [verified by grep for neighbour/handoff/migrate code: only buddies use `horizontalNeighbor`]

For reference only (buddy mechanism, non-goal): two displays are "walkable neighbours" when their vertical edges touch within 3 pt and their y-spans overlap ≥ 80 pt (`MultiDisplay.swift:714-728`); otherwise buddies parachute. Coordinate mapping available to a port: `localPoint(fromGlobal:) = p − frame.origin` (373), `globalPoint(fromLocal:) = p + frame.origin` (378), `appKitRect(fromCoreGraphics:)` flips y by the main display height (393). A Linux implementation of flake continuity would be new behaviour; the natural transform is `global = local + displayOrigin`, keeping y only where displays overlap.

---

## 6. Frame loop and per-display lifecycle

**Timestep** (`update`, SnowScene.swift:575-614):
```swift
if lastT == 0 { lastT = currentTime }
let dt = CGFloat(min(currentTime - lastT, 1.0 / 20.0))   // variable step, max 0.05 s
lastT = currentTime; t += dt
```
No fixed step, no sub-stepping, no interpolation. Order per frame: window poll if generation changed → garlands → `stepFlakes` → Santa gifts → trees/buddies (if not fullscreen) → `coordinator.events.tick()` → Dock hover shake → `updateMouseCapture` → drag / rolling → `stepBalls` → `stepCleanup`. Frame rate: `view.preferredFramesPerSecond = saveBattery ? 30 : 60` (MultiDisplay 436); SpriteKit may drop frames but dt is clamped.

**Shared clocks** (`TimedEventScheduler.tick`, 564-602): called by the first scene each frame; `dt = min(max(now − lastTick, 0), 0.2)`; only advances while ≥ 1 scene is animating (`!scene.isPaused && !view.isPaused`); drives `refreshWindowList()` (every `pollInterval`), `advanceDockPoll`, meteors (countdown 18 s then `rnd(20, 36)`, skipped in battery), and the 1 Hz sweep/reindeer checks.

**Display configuration changes**:
- `NSApplication.didChangeScreenParametersNotification` → `screensChanged()` (AppDelegate 1964) → `scheduleRebuild` (debounced 0.25 s, `MultiDisplay.swift:1086-1095`) + `applyFrameRate()`.
- `reconcileOverlays` (1103-1128): `attached = NSScreen.screens` (main first); `wanted` = saved IDs ∩ attached in screen order, or all attached if none match; if empty keep existing. Same display id with changed `DisplayInfo` (frame/visibleFrame/name/scale/isMain) → `move(to:)`; new id → `makeOverlay`; dropped ids → `remove` → `tearDown()` (callbacks nil, `scene.isPaused = true`, `view.isPaused = true`, `presentScene(nil)`, orderOut, close). Crew re-settled if the id set changed.
- `move(to:)` (495-515): `display` and `scene.display` updated; window reframed; if the size changed → `scene.size = newSize` → `didChangeSize` (315-326): `dockRect = nil`, `dockGlassRect = nil`, night band relaid, **`resetGround()` (ground emptied; its balls dropped → shatter into mounds)**, garlands/trees rebuilt, `updateDock()` (Dock pile recreated with snow copied by column x). Flakes in flight are untouched. Window piles: next poll compares rects in the new local coordinates → width change = drop, position change = fling (unless within the 1 s space grace). If only the menu-bar inset changed → garlands rebuilt only.
- `makeOverlay` (1130-1145): `SnowScene.init` → `didMove` (289-313): textures, night band, `world`, empty ground, garlands, trees, `effectiveTargetFlakes` flakes at random heights, `refreshWindowList()`, `pollWindows(dt: 1/60)`. Then state applied: fullscreen+hide → hidden; stopped → paused, not shown; suspended → render paused; else ordered front.
- `setDisplay(id, selected:)` (1055-1084): refuses to switch off the last active display; persists; rebuilds.

---

## 7. Persisted settings and user-visible controls

### 7.1 Keys read/written by these files

| Key (`UserDefaults.standard`, domain `com.snowtale.desktop`) | Type / default | Meaning | Where |
|---|---|---|---|
| `wic_selected_display_ids` | `[Int]` display ids, default `[]` = all displays | which displays get snow; unmatched → all | MultiDisplay.swift:100, 118-124, 1077 |
| `wic_sound_effects_enabled` | Bool, default **false** | 🔔 音效 (audio agent) | MultiDisplay.swift:98, 113-116 |
| `wic_buddy_visiting_enabled` | Bool, default true | 🪂 自动串门 (non-goal) | 102, 126-129 |
| `wic_buddy_visit_frequency` | Int 0/1/2, default 1 (invalid → 1) | pace 少/中/多 | 103, 132-138 |
| `wic_dock_buddy_enabled` | Bool, default true | crew switch | 105, 140-143 |
| `wic_buddy_counts` | `[Int]` × 6 each clamped 0…3, default `[1,1,1,1,1,1]`; any other shape → default | crew sizes | 106, 146-153 |
| `wic_stats_day` | String "yyyy-MM-dd" (local time) | day of `flakesToday`; mismatch → 0 | ConfigAndStats.swift:93-95, 135 |
| `wic_flakes_today` | Int, default 0 | landed normal flakes today | 95, 136 |
| `wic_snowmen_built` | Int, default 0 | lifetime snowmen | 96, 137 |
| `wic_plow_trips` | Int, default 0 | lifetime sweeps | 97, 138 |
| `wic_local_music_paths` | — | Audio.swift:166 (audio agent) | — |

`Persisted.read` prefers test overrides; `write` goes to memory when any `SNOWTALE_TEST_*` env var is set; stats `flush` is skipped in test runs. Everything else in `Cfg` is per-launch (README: "其余面板调节项…每次启动恢复默认"). Login item persists as `~/Library/LaunchAgents/com.snowtale.desktop.plist`.

### 7.2 Controls (labels as shown; AppDelegate.swift:528-600, 930-1270, 1401-1490, 1546-1606, 1652-1662)

| Control | Label / badge text | Range | Default | Persisted |
|---|---|---|---|---|
| Snowfall slider (card "🌨️ 天气微调") | "下雪强度", hints "微雪"…"暴雪"; badge 微雪 <140, 小雪 <280, 中雪 <460, 大雪 <700, 暴雪 | 40…950, `Int(round)` | 340 | no |
| Flake size | "雪花大小", "细雪"…"鹅毛"; 细雪 <0.75, 轻盈 <0.95, 适中 <1.18, 蓬松 <1.42, 鹅毛 | 0.55…1.65 continuous | 1.0 | no |
| Wind | "风力风向", "← 左风"…"右风 →" (centred track); 无风 \|w\|<0.08, 左风/右风, 强… \|w\|>0.55; snaps \|v\|<0.05→0 | −1.0…1.0 | 0 | no |
| Drift | "积雪厚度", "薄霜"…"深雪", badge "N pt" | 10…48 rounded | 24 | no |
| Toggles | "🏠 窗口积雪" · "🏔️ Dock 积雪" · "🚜 自动铲雪" · "⛄ 雪球雪人" | on/off | all on | no |
| "🧲 Dock 放大震落积雪" (sub "关闭后触碰 Dock 不掉雪球") | — | on/off | off | no |
| "自动间隔" pills "1分/3分/5分/10分" | sweep interval | 60/180/300/600 s | 180 | no |
| "🎬 全屏上方下雪" (sub "关掉看视频更省电") | — | on/off | on | no |
| "🍃 省电模式" | — | on/off | off | no |
| "⏱ 关 / ⏱ N秒 / ⏱ N分" | screensaver idle | 0/30/60/180/300/600 s | 0 | no |
| Card "🖥 显示器" ("选择要下雪的显示器"; ≥ 2 displays only; row "<name>（主显示器） · W × H 像素"; refusal hint "至少保留一个显示器下雪"; same switches in the ❄︎ quick menu) | per-display switch | — | all | **yes** |
| Status | badge "正在飘雪" / "已暂停" / "全屏省电中"; pill "⏸ 暂停" / "▶ 继续"; menu "⏸ 暂停下雪" / "▶ 继续下雪" | — | — | — |
| Actions | "💨 摇落积雪", "🌨️ 暴雪爆发" (220 flakes, 110 in battery, `y = H + rnd(4, 240)`, burst speeds), "🚜 立即铲雪", "⛄ 堆个雪人"; tip "拖动雪球叠三层可成雪人 · 点击小狗互动" | — | — | — |
| Stats chips | "❄️" flakes today, "⛄" snowmen, "🚜" trips | — | — | **yes** |

Environment switches (`LaunchOptions`, MultiDisplay.swift:21-92): `SNOWTALE_DEBUG=1`, `SNOWTALE_LOCK_PATH` (default `/tmp/winter-is-coming.<uid>.lock`), `SNOWTALE_TEST_SELECT=id,id`, `SNOWTALE_TEST_SOUND=1`, `SNOWTALE_TEST_NO_INTERACT=1`, `SNOWTALE_TEST_FAST_MIGRATE=1`, `SNOWTALE_TEST_NO_STATUS_ITEM=1`, `SNOWTALE_TEST_INVISIBLE=1`, `SNOWTALE_TEST_SNAPSHOT=<dir>`, `SNOWTALE_TEST_SNAPSHOT_DELAY=8` (list), `SNOWTALE_TEST_FORCE_SANTA=<s>`, `SNOWTALE_TEST_FORCE_DEER=<s>`, `SNOWTALE_TEST_MUTE=1`, `SNOWTALE_TEST_COMMAND_FILE=<path>`.

---

## 8. Not determinable / absent in the source

- **No flake hand-off between displays** (§5) and **no sway setting**; **no melting/evaporation** of piles or balls — any such behaviour on Linux would be new.
- `f.vel.dx` for normal flakes and the burst `vx` are computed but unused by the motion code.
- Pile redraw (and thus `relax`) runs at the window-poll rate (30 Hz / 15 Hz), not per rendered frame; exact visual smoothness depends on SpriteKit's `SKShapeNode` rasterisation, which cannot be reproduced numerically — path geometry is fully specified in §2.2.
- Window fling velocities use the frame dt, not the poll interval; the resulting numbers are as specified, their "feel" was not observable without running the app.
- Dock/AX specifics (`CoreDockGetRect`, `estimateFullDockWidth` formula: `max(6, tiles) × (tilesize 52 + 6.4) + seps × 14 + 22`, clamped `[340, W − 40]`, SnowScene.swift:1748-1774) are macOS-only; on Linux the Dock/panel geometry must come from GNOME Shell.
- Nothing was executed; all statements come from reading the sources at the cited lines.