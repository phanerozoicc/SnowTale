# SnowTale macOS festive features — behavioural specification

Source of truth: `Sources/SnowScene+Festive.swift` (2127 lines, read in full), plus everything it calls in `SnowScene.swift`, `ConfigAndStats.swift`, the shared scheduler in `MultiDisplay.swift`, the settings UI in `AppDelegate.swift`, and the sound synth in `Audio.swift`. Nothing was modified; no builds/tests were run (read-only investigation).

Conventions: all coordinates are **scene points**, origin at the display's bottom-left, +y up, +x right (SpriteKit). Colours are `rgb(r,g,b)` in 0…1, `a=` only when ≠ 1 (Swift uses `NSColor(calibratedRed:…)`, i.e. non-colour-managed RGB; treat as sRGB). `rnd(a,b)` = uniform float in [a,b]. `t` = scene time in seconds (does not advance while paused). Line refs marked `≈` are derived from the enclosing function's start; all others were grepped.

---

## 0. Inventory of `Sources/SnowScene+Festive.swift`

The file is `extension SnowScene` only. **No `enum` is declared in this file.** Types declared here: `private struct GarlandWire` (138–153) and `final class WindowGarland` (248–258). The only static constant is `static let garlandPalettes` (7–26). Types it consumes live in `SnowScene.swift`: `enum CleanupSurface {ground, dock, window(Int)}` (36–40), `struct ActiveSweeper` (42–54), `final class GarlandBulb` (56–66), `final class DroppedGift` (117–132), `final class ChristmasTree` (140–166).

| Line | Function | Purpose |
|---|---|---|
| 7–26 | `garlandPalettes` | 4 bulb colour presets |
| 28–47 | `rebuildGarlands()` | Rebuild top-bar garland + window garlands |
| 49–105 | `stepGarlands(_ dt:)` (nested `updateBulb` 60–98) | Twinkle, music boost, hover swing |
| 107–134 | `stepDockHoverShake()` | Dock-magnify shake-off (setting-gated) |
| 145–147 | `GarlandWire.point(swag:u:)` | Parabola of one swag |
| 150–152 | `GarlandWire.samples` | 12-segment polyline per swag |
| 155–160 | `garlandWire(width:sag:swagTargetW:)` (private static) | Wire geometry |
| 163–244 | `makeWindowGarland(width:sag:swagTargetW:)` | Builds one garland node |
| 261–263 | `bulbSpace(_:)` (private static) | Hit rect of a bulb for occlusion |
| 267–284 | `clip(_:to:)` (private) | Clip wire/bulbs against covering windows |
| 286–329 | `syncWindowGarlands()` | Attach/move/clip garlands on top 8 windows |
| 336–387 | `writeWindowSnowState(to:)` | **Test-only dump** (`dump=` command) |
| 389–403 | `columnRanges(_:)` (private static) | Helper for the dump |
| 409–461 | `launchMeteor(leftToRight:)` | Christmas meteor |
| 465–469 | `setChristmasTrees(_:placement:)` | Setting entry point |
| 471–500 | `rebuildTrees()` | Place default trees |
| 502–517 | `syncTreeTargets()` | Retarget trees when Dock moves |
| 519–552 | `addExtraTree()` | "+ 加树" |
| 554–576 | `clearTreesOneByOne()` | "清除" |
| 578–589 | `treeAt(_:)` | Hit test |
| 591–625 | `triggerTreeTap(_:)` | Shake + combo easter egg |
| 627–631 | `canTreeAcceptGift(_:waveID:)` | Tree gift admission rule |
| 633–699 | `hangGiftOnTree(_:style:waveID:)` | Hang gift, grow, dump at 9 |
| 701–709 | `pushTreeOffDock(_:dir:)` | Buddy pushes tree off Dock |
| 711–810 | `stepTrees(_ dt:)` | Tree physics + easing |
| 812–935 | `makeChristmasTree(scale:phase:)` (nested `addShape`) | Tree artwork |
| 940–949 | `groundFullness()` | Trigger metric for the plow |
| 951–1065 | `startCleanup(force:)` (nested `setupGroundDockOcclusion` 955–1008, `addSweeper` 1012–1055) | Launch plows |
| 1068–1103 | `previewPlowStyle()` | Live repaint while plows run |
| 1105–1114 | `updatePlowSpeedLive(spawnIfIdle:)` | Live speed change |
| 1116–1122 | `cleanupPile(for:)` | Surface → Pile |
| 1124–1152 | `burstCleanupColumns(in:on:from:to:budget:)` | Wipe columns → powder |
| 1154–1173 | `poofBalls(from:to:on:)` | Destroy snowballs in path |
| 1175–1198 | `finishCleanup()` | End of sweep |
| 1200–1290 | `stepCleanup(_ dt:)` | Per-frame plow motion |
| 1294–1474 | `makeSnowplow(style:)` (nested `shape`) | 4 liveries artwork |
| 1478–1541 | `buildRandomSnowman()` (nested `pickOpenColumn`) | "堆个雪人" |
| 1543–1560 | `shakeItOff()` | "摇落积雪" |
| 1562–1567 | `snowBurst()` | "暴雪爆发" |
| 1569–1575 | `syncDriftDepth()` | Apply pile max heights |
| 1577–1590 | `setSnowOnWindows(_:)` | Setting entry point |
| 1592–1610 | `setSnowOnDock(_:)` | Setting entry point |
| 1619–1658 | `startReindeer(_:forced:)` | Launch a flyby on this display |
| 1660–1943 | `makeReindeer(withSanta:)` (nested `shape`, `makeDeer` 1685–1744, `addGift` 1808–1816) | Sleigh + deer + Santa artwork |
| 1947–2030 | `makeChristmasGiftBox(style:)` (nested `add`) | Gift box artwork, 4 sizes/themes |
| 2032–2127 | `stepSantaGifts(_ dt:)` | Gift dropping + gift physics |

**Not in this file** (so not specified in depth): aurora/screensaver (`Screensaver.swift`), the panel's own decorative garland (`PanelUI.swift:82–130`), snowfall style presets `mixed/soft/crystal` (exist only in `linux/README.md:113` as the Linux X11 CLI option; the Swift app has no such preset).

---

## 1. Santa's sleigh with reindeer

### 1.1 Schedule (one clock for all displays)

Implemented by `TimedEventScheduler` (`MultiDisplay.swift:544–648`), a single instance owned by `SnowCoordinator`; any scene's `update` calls `coordinator?.events.tick()` (`SnowScene.swift:593`).

```swift
// MultiDisplay.swift:561-600 (condensed)
let dt = CGFloat(min(max(now - lastTickAt, 0), 0.2))   // frame dt clamp
activeTime += dt                                         // only while >= 1 scene is animating
guard activeTime - lastCheckAt >= 1.0 else { return }    // checks once per second
let live = running.filter { !$0.hasFullscreenApp }
guard !live.isEmpty, !live.contains(where: { $0.cleanupActive }) else { return }
if activeTime - lastFlightAt >= Cfg.reindeerInterval,
   !live.contains(where: { $0.reindeer != nil }) {
    fly(santa: Cfg.santaWithReindeer, forced: false, on: live, reason: "interval reached")
}
```

- **First delay / interval**: `reindeerInterval = 600 // s, ConfigAndStats.swift:65`. `lastFlightAt` starts at 0, so the first automatic flight happens `reindeerInterval` seconds of *active* time after launch; then again `reindeerInterval` after each successful launch. UI options: 1 / 5 / 10 / 30 min (`reindeerOptions = [1, 5, 10, 30]`, `AppDelegate.swift:58`, × 60 s).
- **Randomness in timing**: none. Random only in: direction (`Bool.random()`), height, gift-drop decision, gift batch size/position/velocity.
- **Blocking conditions** (auto flights only): no flight while any live scene has `cleanupActive` (a plow sweep running) or already has a reindeer in the sky. If nothing could launch, `lastFlightAt` is not updated → retried every second.
- **Which displays**: auto flights go to `live` = animating scenes *without a fullscreen app*. All of them receive the *same* `ReindeerFlight` struct (`MultiDisplay.swift:531–539`) so they take off together. Forced flights (buttons) go to **all non-paused scenes**, including displays under a fullscreen app.
- **Per-flight parameters** (`MultiDisplay.swift:615–628`):

```swift
let withSanta = forcedSanta ?? Cfg.santaWithReindeer
var flight = ReindeerFlight(leftToRight: Bool.random(), withSanta: withSanta,
                            santaDropsGifts: false, santaFlightNumber: santaFlightCount)
if withSanta {
    santaFlightCount += 1
    let dropChance = 0.50 + 0.48 * pow(0.74, Double(santaFlightCount - 1))
    flight = ReindeerFlight(leftToRight: flight.leftToRight, withSanta: true,
                            santaDropsGifts: Double.random(in: 0..<1) < dropChance,
                            santaFlightNumber: santaFlightCount)
}
```

  `dropChance` by Santa-flight number n: 0.98, 0.855, 0.763, 0.694, 0.644, … → 0.50. `santaFlightCount` is app-wide and also serves as the gift **wave ID**.
- **Manual triggers**: "🎅 圣诞老人驾临" → `flyReindeer(santa: true)` → forced = true (replaces a reindeer currently crossing; ignores `cleanupActive`). "🦌 放飞" → `flyReindeer(santa: nil)` → follows the "定时附带圣诞老人" setting, non-forced (waits for a sweep/flyby). (`AppDelegate.swift:1949–1957`, `MultiDisplay.swift:1354–1357`.)
- **Per-scene admission** (`startReindeer`, 1619–1658): forced → remove any existing reindeer first; else `guard !cleanupActive, reindeer == nil`.

### 1.2 Path, speed, direction

```swift
// Festive.swift:1638-1656
let margin: CGFloat = withSanta ? 210 : 140
r.position = CGPoint(x: leftToRight ? -margin : size.width + margin,
                     y: rnd(size.height * 0.78, size.height * 0.90))
r.xScale = leftToRight ? 1 : -1          // artwork faces +x
r.zPosition = 600
let fly = SKAction.moveTo(x: leftToRight ? size.width + margin : -margin,
                          duration: TimeInterval(Cfg.reindeerFlightDuration))   // 9.0 s
fly.timingMode = .easeInEaseOut
let wobble = SKAction.repeat(.sequence([.moveBy(x: 0, y: 6, duration: 0.75),
                                        .moveBy(x: 0, y: -6, duration: 0.75)]),
                             count: max(1, Int(ceil(Cfg.reindeerFlightDuration / 1.5))))  // 6
```

- Straight horizontal line from x = −210 (or `width+210`) to `width+210` (or −210); 140 margin without Santa. Duration `reindeerFlightDuration = 9.0 // s, ConfigAndStats.swift:68`, ease-in-ease-out. Average speed = `(width + 2·margin)/9` pt/s (e.g. 206 pt/s on a 1440-pt display with Santa); instantaneous speed follows SpriteKit's sine ease (≈0 at both ends, ≈π/2 × average mid-way).
- **Direction alternation**: none — each flight is an independent coin flip (`Bool.random()`), shared by all displays. (Only the *screensaver's* golden sleigh alternates; see §3.9.)
- y ∈ [0.78h, 0.90h] random per display. z = 600 inside `world`.
- Removed when the action group ends (9 s); `reindeer = nil`.

### 1.3 Animation

| What | Motion | Ref |
|---|---|---|
| Whole team bob | `y +6` over 0.75 s, `y −6` over 0.75 s, ×6 (linear → triangle wave, period 1.5 s) | 1649–1651 |
| Rig bob/tilt | forever: `(+5 y, rotate to +0.04 rad)` 0.45 s, `(−5 y, −0.04 rad)` 0.45 s | 1938–1941 |
| Reindeer legs | 4 legs per deer; each rotates between `+a` and `−a`, `a = 0.72 rad` for leg index 0,2 and `−0.72` for 1,3 (diagonal pairs), 0.17 s per half (period 0.34 s); start delay = deer `phase + i·0.025 s` | 1729–1741 |
| Santa's wave arm | rotate `0.25` ↔ `−0.18 rad`, 0.42 s each half | 1877–1878 |
| Gold sparkle trail (Santa only) | every 0.09 s one circle r∈[1.4,3.0] at world `(node.x − xScale·rnd(68…92), node.y + rnd(−22…16))`, z 595, glowWidth 2.5; moves `(−xScale·rnd(24…52), rnd(−20…12))` over 0.55 s, fades, scales to 0.2 | 1912–1935 |

Deer phases: with Santa `[0.10, 0.04, 0.12, 0.00]`, without `[0.08, 0.00]`.

### 1.4 Drawing (`makeReindeer`, 1660–1943)

Node hierarchy: `n` (positioned/moved, xScale flips) → `rig` (scaled **0.76** with Santa, **0.62** without; bobbing). All numbers below are rig-local units before that scale; +x is forward. The node origin sits between sleigh (negative x) and deer (positive x). Approximate extent at scale 1: x −132…175, y −38…+40.

Palette (1673–1683): `brown rgb(0.48,0.27,0.13)`, `darkBrown rgb(0.34,0.18,0.09)`, `midBrown rgb(0.41,0.22,0.11)`, `antlerBrown rgb(0.24,0.12,0.06)`, `belly rgb(0.76,0.56,0.35)`, `cream rgb(0.90,0.76,0.56)`, `red rgb(0.88,0.12,0.14)`, `deepRed rgb(0.66,0.08,0.10)`, `gold rgb(0.96,0.74,0.22)`, `green rgb(0.12,0.48,0.25)`, `sackBrown rgb(0.56,0.36,0.18)`.

**Reindeer count**: 4 with Santa ("领航鲁道夫 + 3 匹"), 2 without. Specs `(pos, scale, colour, lead, phase, z)` — 1746–1754:
- Santa: `((12,−2), 0.82, darkBrown, false, 0.10, 0.8)`, `((34,9), 0.78, midBrown, false, 0.04, 1.0)`, `((84,4), 0.76, darkBrown, false, 0.12, 1.4)`, `((128,15), 0.74, brown, true, 0.00, 1.8)`.
- No Santa: `((15,0), 0.82, darkBrown, false, 0.08, 1.0)`, `((78,13), 0.72, brown, true, 0.00, 2.0)`.

One deer (`makeDeer`, 1685–1744), local units (×spec.scale):
- tail: filled triangle (−31,5) (−47,13) (−42,−2), cream, z −1
- body: ellipse 67×34 at (−2,0), colour, z 0; belly ellipse 43×14 at (1,−6), belly, z 1
- collar: rounded rect 11×22 r4, red, at (25,4), rotation −0.35, z 1.5; bell circle r3.4 gold at (31,−5) z 2
- head ellipse 27×31 at (35,11) z 1; muzzle ellipse 25×14 at (50,5) cream z 2; ear ellipse 9×14 at (28,24) cream z 1; eye r2.1 antlerBrown at (42,15) z 3
- antlers ×2 at base (29,23) and (41,23), z −1: stem rounded rect 3×24 r1.5 rotated 0.12 at (0,10); 3 branches rounded rect 2.5×13 r1.2 at `(y 9, rot −0.85, x −5)`, `(15, 0.8, 5)`, `(21, −0.75, −5)` (1706–1720)
- nose: lead deer → circle r8 red a=0.28 with glowWidth 6 at (63,6) z 2 + circle r4.4 red at (63,6) z 3; others circle r2.8 darkBrown at (62,6) z 3
- legs: pivot (x,−10) for x ∈ {−24,−9,9,24}; rounded rect 5×26 r2 centred (0,−11), colour, z −1

Reins (1756–1767): one path; per deer `move(−46,12)`, `quad → (pos.x + 28·scale, pos.y + 8·scale)`, control `((pos.x − 46)·0.5, pos.y − 6)`; stroke gold 1.6, round cap, z 0.5.

Sleigh (1777–1806):
```swift
sleighBody.move(to: CGPoint(x: -130, y: 12))
sleighBody.addQuadCurve(to: CGPoint(x: -44, y: 10), control: CGPoint(x: -88, y: 4))
sleighBody.addQuadCurve(to: CGPoint(x: -34, y: -19), control: CGPoint(x: -36, y: -8))
sleighBody.addLine(to: CGPoint(x: -116, y: -19))
sleighBody.addQuadCurve(to: CGPoint(x: -130, y: 12), control: CGPoint(x: -129, y: -4))
// fill red, z 3
runnerPath.move(to: CGPoint(x: -132, y: -31))
runnerPath.addCurve(to: CGPoint(x: -42, y: -31), control1: CGPoint(x: -112, y: -38), control2: CGPoint(x: -64, y: -38))
runnerPath.addQuadCurve(to: CGPoint(x: -24, y: -14), control: CGPoint(x: -22, y: -32))
// stroke gold 5, round cap, z 2
```
- trim bar: rounded rect 86×5.5 r2.8 gold at (−86,9) z 4; back rest: rounded rect 11×56 r5.5 deepRed at (−124,22), rot −0.14, z 3; two struts rounded rect 4×18 r2 gold at x −108 and −52, y −23, z 2.
- `addGift(p,size,colour,ribbon)` = rounded rect `size` r2 + vertical ribbon 4×h + horizontal ribbon w×4, z 2.4.
- With Santa (1820–1822): sack ellipse 34×34 sackBrown at (−102,18) z 2.2; gifts (−108,31) 15×14 green/gold; (−94,29) 14×16 cream/red. Without (1882–1883): (−94,18) 24×25 green/cream; (−68,16) 27×21 cream/red.

Santa (node at (−66,20), z 3.5; 1824–1880), facing +x:
- coat ellipse 32×30 red at (−1,−2) z0; fur front rounded rect 5.5×24 r2.5 white at (4,−2) z0.6; collar ellipse 24×8 white at (0,10) z0.8; belt rounded rect 28×5.5 r2 grey0.10 at (−1,−6) z1; buckle rounded rect 7.5×6.5 r1.2 gold at (4,−6) z1.2
- face circle r10.5 `rgb(0.99,0.82,0.72)` at (1,16) z1.2; cheeks r2.6 red a=0.45 at (2.5,14),(8.5,14) z1.6; beard ellipse 22×18 white at (3,7) z2.0 + ellipse 14×11 at (5,2) z2.1; moustache ellipse 13×5 at (6,12) z2.5; eyebrows ellipse 4.5×2 white at (2,21),(7.5,21) z2.5; eyes r1.4 grey0.14 at (2.8,18.5),(7.5,18.5) z2.5; nose r2.4 red at (7.8,15.2) z2.8
- hat: path (−9,21) → line (11,21) → quad to (−16,31) ctrl (−2,38) → close, red, z3; band rounded rect 22×6 r3 white at (1,21) z3.3; pom-pom r4 white at (−16,31) z3.4
- rein arm: pivot (8,4) z3.5, rounded rect 17×6.5 r3 red at (7,0), hand r3.8 white at (16,0); wave arm: pivot (−4,8) z3.6, rounded rect 15×6 r3 red at (−6,6), hand r3.5 white at (−13,11)

Santa-only depth effects (1887–1909): aura ellipse 240×92 `rgb(1.0,0.84,0.38) a=0.14`, glowWidth 18, at (−10,8) z −2; inner shadow ellipse 78×18 black a=0.28 at (−86,−12) z 3.1; highlight rounded rect 68×2.5 r1.2 `rgb(1.0,0.94,0.72) a=0.85` at (−84,10.5) z 4.2.

### 1.5 Gifts

**Dropping** (`stepSantaGifts`, 2032–2065): only while `reindeer != nil && santaDropActiveThisFlight` and the node's x is inside `(10, width−10)`.

```swift
santaDropAcc += dt
if santaDropAcc >= 0.28 {                  // every 0.28 s
    santaDropAcc = 0
    let batch = Int.random(in: 2...3)
    for _ in 0..<batch {
        guard droppedGifts.count < 72 else { break }        // live-gift cap
        let style = Int.random(in: 0...3)
        node.position = CGPoint(x: rx - reindeerDir * rnd(32, 58) + rnd(-12, 12),
                                y: ry - rnd(4, 14))           // behind the origin, above the sleigh
        node.zPosition = 7.2
        vel = (dx: reindeerDir * rnd(-55, 75) + rnd(-45, 45), dy: rnd(20, 95))   // initial upward pop
        rotVel = rnd(-3.4, 3.4)                              // rad/s
    }
    spawnBurstParticles(at: CGPoint(x: rx - reindeerDir * 44, y: ry - 2), hearts: true)
}
```
`santaDropAcc` starts at 0.22 (1631) → first drop 0.06 s after entering the screen. Over a 9 s flight ≈ 32 batches ≈ 80 gifts, capped at 72 live. `reindeerDir = leftToRight ? 1 : −1`. Gift `waveID = santaFlightCount`.

**Gift box artwork** (`makeChristmasGiftBox`, 1947–2030), local units, returns `(node, halfHeight = h/2)`:

| style | size w×h | box | lid | ribbon | dot |
|---|---|---|---|---|---|
| 0 | 18×16 | rgb(0.86,0.14,0.18) | rgb(0.94,0.22,0.24) | rgb(0.98,0.80,0.24) | white |
| 1 | 21×15 | rgb(0.11,0.50,0.28) | rgb(0.16,0.58,0.34) | rgb(0.90,0.18,0.22) | rgb(0.98,0.86,0.40) |
| 2 | 16×19 | rgb(0.96,0.76,0.28) | rgb(1.00,0.84,0.38) | rgb(0.84,0.12,0.18) | white |
| 3 | 20×18 | rgb(0.96,0.95,0.92) | rgb(0.90,0.16,0.22) | rgb(0.14,0.56,0.32) | rgb(0.90,0.16,0.22) |

Parts (stroke black a=0.16, width 0.6 unless noted): body rounded rect w×h r2.5 at origin z0; lid rounded rect (w+2.4)×4.5 r1.5 at (0, h/2−1.8) z0.5; 2 dots r1.4 (dot colour a=0.75, no stroke) at (±0.26w, −0.14h) z0.6; vertical ribbon 3.6×(h+2.4) at origin z1 and horizontal ribbon (w+1.8)×3.2 at (0,−1) z1 (no stroke); bow: two ellipses 6.5×4.2 at (±3.5, topY+1.2) rotated ∓0.35 (stroke white a=0.35, 0.5) z1.4, knot r2 at (0, topY+0.4) z1.6, `topY = h/2 + 1.4`.

**Fall physics** (2067–2126): `vy −= gravity·0.34·dt` (900×0.34 = 306 pt/s²); `vx += windBias·28·dt` (wind setting −1…1); `rotation += rotVel·dt`. Landing tested only while `vy < 0` via `landingSurface(x:, from: prevY − halfH + 1, to: y − halfH)` (`SnowScene.swift:1288–1304`): Dock pile first, then window piles front-to-back, then the ground (which "catches everything that reaches the bottom, even where a window covers it"); a column hidden behind a front window is skipped.

```swift
// 2079-2097
let sy = (surf.col(at: np.x).map { surf.surface($0) } ?? surf.topY) + g.halfH - 1
np.y = max(np.y, sy)
if !g.bounced && abs(g.vel.dy) > 95 {          // one bounce max
    g.bounced = true; g.vel.dy = abs(g.vel.dy) * 0.28; g.vel.dx *= 0.45; g.rotVel *= 0.25
} else {
    g.resting = true; g.restingPile = surf; g.vel = .zero; g.rotVel = 0
    g.node.run(.rotate(toAngle: 0, duration: 0.14))
    for _ in 0..<4 { spawnClump(at: (x ± 6, sy), vel: (rnd(-50,50), rnd(30,80)), sourceID: -3, discardOnLanding: true) }
}
```
- **When a gift lands it stays**: upright at surface height + halfH − 1, on whatever it hit (ground strip, window-top pile or Dock pile). It does **not** add snow, melt, or get cleared by the plow.
- **Lifetime**: `restAge > 36.0 s` → `fadeOut 0.8 s` then removed (2118–2121). Falls off-screen (y < −45 or x outside [−60, width+60]) → removed (2100).
- **Follows its surface**: while resting, `isHidden = pile.occ[column]` (hidden behind a covering window). If the pile disappears → drops again with vel `(rnd(−25,25), 10)`. A dragged window re-drops gifts within 6 pt of the pile edge or when drag speed > 220 (`SnowScene.swift ≈1556–1566`), vel `(clamp(v.dx·0.2, ±180), 20)`.
- **Fullscreen app appears**: falling gifts are removed, resting gifts hidden until it leaves (`SnowScene.swift:502–573`).
- **Click** (`giftAt`, within 22 pt, not claimed; `SnowScene.swift:613–622`, `671`): box scales to 1.5 (0.14 s) + fades (0.22 s) + removed; 8-heart burst at (x, y+10); a random mini prize (`makeMiniPrizeNode`, Buddies 542–589: teddy / candy cane / gold star / bell) starts at scale 0.2 → 1.2 (0.25 s) while rising 42 pt (0.55 s, easeOut), waits 0.9 s, fades 0.35 s.
- **Buddies pick them up** (`SnowScene+Buddies.swift:1300–1395`): a buddy on the same surface (|Δy| < 44, |Δx| < 360, gift x within `surf.minX−28…maxX+28`) runs to it; within 34 pt (75 pt at a surface edge): if a tree within 420×80 pt accepts the wave and `random < 0.80` → gift arcs to the tree (quad Bezier, apex +52, 0.38 s, scale→0.5) and `hangGiftOnTree`; else `roll < 0.38` with a snowman within 280×70 → tossed to the snowman (0.42 s, scale 0.6) and fades; else `roll < 0.70` → balanced on the buddy's head (scale 0.75, y+40) for 0.85 s then bursts; else `unwrapGift` (buddy opens it: scale 1.45/fade 0.22, prize rises 38 pt and wiggles, buddy jumps 3×) (Buddies 591–640).

**Sound**: one sound per flight, played by the scheduler: Santa → `Jingle.playSantaArrival()`; deer-only → `Jingle.play()` only if `Cfg.jingle`. Both are gated by "🔔 音效" (`Persisted.soundEffectsEnabled`). Synth recipes (`Audio.swift`): bells (14–69): 44.1 kHz mono 2.1 s; 6 notes at `(0,0.24)(0.30,0.24)(0.60,0.36)(1.08,0.24)(1.38,0.24)(1.68,0.36)`; f = 659.25 Hz; attack `min(1, age/0.008)`; decay `exp(−7·age/dur)`; `sin(p) + 0.38·sin(2.03p) + 0.18·sin(3.91p)`; gain 0.11. Santa chime (81–141): 2.4 s; notes `(start, dur, Hz)`: (0,0.45,523.25)(0.14,0.45,659.25)(0.28,0.50,783.99)(0.42,0.65,1046.50)(0.62,0.85,1318.51)(0.95,0.35,783.99)(1.12,0.40,1046.50)(1.30,0.85,1567.98); attack age/0.006; decay `exp(−5.2·age/dur)`; `sin(p)+0.36·sin(2.01p)+0.16·sin(3.96p)`; gain 0.10; plus shimmer `(sin 2π·2637t·0.018 + sin 2π·3136t·0.014) · exp(−1.2t)·(0.5+0.5·sin(2π·7.5t))`; clamp ±0.85.

---

## 2. Snow plows (铲雪车 / 铲雪小推车)

### 2.1 Schedule

```swift
// MultiDisplay.swift:593-596 — note: the comma is an AND, the || binds inside the 2nd condition
if Cfg.autoClear,
   live.contains(where: { $0.groundFullness() >= Cfg.cleanupThreshold }) || activeTime - lastSweepAt >= Cfg.sweepInterval {
    sweep(force: false, on: live)
}
```
- Checked once per second of active time, only on `live` scenes (no fullscreen app), and **not while any live scene is already cleaning** or has a plow (`guard !live.contains { $0.cleanupActive }`, 591).
- Triggers: (a) `groundFullness() ≥ cleanupThreshold = 0.8` (`ConfigAndStats.swift:50`) — `groundFullness` (940–949) = mean of `h[c]/caps[c]` over visible ground columns with `caps > 1`; or (b) `activeTime − lastSweepAt ≥ sweepInterval = 180 // s (ConfigAndStats.swift:52)`. Options 1/3/5/10 min (`sweepOptions = [1,3,5,10]`, `AppDelegate.swift:76`). `lastSweepAt` starts at 0 → first interval sweep at 180 s. **Randomness: none.**
- **Important**: with "🚜 自动铲雪" off (`autoClear = false`) the interval never fires; only "立即铲雪" works.
- Manual "🚜 立即铲雪" → `sweep(force: true)` on scenes that are not paused and not already cleaning (`AppDelegate.swift:1940–1947`). `sweep()` sets `lastSweepAt = activeTime` and calls `startCleanup(force:)` on each target (604–610).
- **Several at once**: yes, on two levels. (1) every live display starts its plows together; (2) *per scene* one plow per snowy surface: ground (scale 1.0), Dock pile (0.78), **each** window-top pile (0.65) — all driving simultaneously. One sweep per scene at a time (`guard !cleanupActive`, 952).
- `Stats.addPlowTrip()` (persisted `"wic_plow_trips"`, `ConfigAndStats.swift:97,122`) when a sweep starts with ≥1 plow (1060–1064).

### 2.2 Route, speed, direction, size (1012–1055)

```swift
if !alwaysRun && !pile.h.contains(where: { $0 > 0.4 }) { return }   // need snow
let margin = 78 * scale
if case .ground = surface { startX = pile.minX + pile.width + margin; endX = pile.minX - margin }
else { startX = pile.minX + max(20 * scale, pile.width - 18 * scale); endX = pile.minX + 4 * scale }
let baseDuration = min(Cfg.sweepDuration, max(1.8, Cfg.sweepDuration * pile.width / max(1, size.width)))
let baseSpeed = (endX - startX) / baseDuration
s.xScale = -scale; s.yScale = scale          // artwork faces +x, flipped to drive right→left
s.position = CGPoint(x: startX, y: pile.topY)
speed = baseSpeed * max(0.45, Cfg.plowSpeedScale)
```
- **Direction**: always right → left, at constant speed (no easing). `sweepDuration = 7.0 // s` (`ConfigAndStats.swift:51`): a full-width surface takes 7 s; narrower ones `max(1.8, 7·w/W)` s. Speed multiplier `plowSpeedScale` (UI 0.5…2.2, default 1.0; floored at 0.45). Example: 1440-pt display → 1596 pt in 7 s = 228 pt/s; 400-pt window → 386 pt in 1.94 s = 199 pt/s.
- **Ground line**: ground pile is `Pile(minX: 0, topY: 0, width: size.width, maxH: driftDepth)` (`SnowScene.swift:349`); the plow's origin y = `pile.topY` = 0 (very bottom of the display; wheel bottoms at y 0). Dock plow at `dockRect.maxY + dockTopOffset(−1)`; window plow at the window's top edge.
- **Size**: artwork spans x −35…+39, y 0…40 at scale 1 (≈74×40 pt); ×0.78 on the Dock (≈58×31); ×0.65 on windows (≈48×26).
- **Blade front**: `frontOffset = 42·scale`, `front = x − frontOffset` (slightly ahead of the blade tip at 39·scale). `prevFrontX` starts at `startX − frontOffset`.
- **Entry**: z 500 in `world`, alpha 0 → `fadeIn 0.16 s`; 10-dot burst at `(startX, topY+14)` (1044–1048). The **ground** plow is instead put inside a crop node so it passes *behind* the Dock glass (§2.5).

### 2.3 The four liveries (`makeSnowplow`, 1294–1474)

Local coords, faces +x, origin on the surface line. Palette tuple = `(bodyMain, bodyTrim, bedAccent, beaconCol, glassCol, bladeCol, bladeEdgeCol)` (1302–1340):

| style | name | bodyMain | bodyTrim | bedAccent | beacon | glass | blade | bladeEdge |
|---|---|---|---|---|---|---|---|---|
| 0 | 经典工程黄 (Classic yellow) | 0.98,0.76,0.14 | 0.85,0.60,0.08 | 0.16,0.18,0.22 | 1.00,0.45,0.08 | 0.66,0.84,0.98 | 0.76,0.80,0.86 | 0.52,0.56,0.62 |
| 1 | 圣诞红快车 (Santa Red) | 0.86,0.16,0.20 | 0.96,0.78,0.24 | 0.14,0.54,0.30 | 1.00,0.86,0.28 | 0.72,0.90,1.00 | 0.94,0.80,0.36 | 0.72,0.52,0.14 |
| 2 | 姜饼糖果车 (Gingerbread candy) | 0.74,0.44,0.22 | 0.99,0.97,0.94 | 0.90,0.22,0.28 | 1.00,0.46,0.62 | 0.76,0.92,0.98 | 0.98,0.95,0.92 | 0.88,0.22,0.28 |
| 3 | 冰晶雪橇铲 (Ice-crystal sleigh) | 0.32,0.72,0.96 | 0.86,0.96,1.00 | 0.20,0.48,0.80 | 0.68,0.94,1.00 | 0.90,0.98,1.00 | 0.82,0.94,1.00 | 0.42,0.72,0.92 |

Shared: `charcoal rgb(0.16,0.18,0.22)`, `tire rgb(0.12,0.13,0.15)`, `hub rgb(0.62,0.66,0.72)` (1342–1344). `.systemGreen` for the middle gumdrop ≈ rgb(0.20,0.78,0.35).

Parts in draw order (z in parentheses):
1. **Cargo** (1346–1363): style 1 → two gifts: rounded rect 11×10 r1.5 rgb(0.14,0.60,0.34) at (−24,27) [z1] + ribbon 2.5×10 bodyTrim [z1.5]; rounded rect 12×12 r1.5 bodyTrim at (−11,28) [z1] + ribbon 2.5×12 bodyMain [z1.5]. Other styles → snow mound: path (−32,24) → quad to (−4,24) ctrl (−18,31) → close; white 0.98 [z1].
2. **Rear bed** (1365): rounded rect 32×16 r3.5 bodyMain at (−18,16) [z2].
3. **Bed decoration** by style:
   - 2 (1368–1379): 3 candy stripes rounded rect 3.5×9 r1 rotated −0.38 at x −27,−19,−11, y 13, bedAccent [z3]; icing bar rounded rect 32×3 r1.5 bodyTrim at (−18,23) [z3]; 3 gumdrops r1.8 at x −26,−18,−10, y 20 (middle `.systemGreen`, others bedAccent) [z3.5].
   - 1 (1380–1390): gold belt rounded rect 32×3 r1.2 bodyTrim at (−18,16) [z3]; wreath ring r4.5 stroke bedAccent 2.4 at (−18,16) [z3.5]; berry r1.3 bodyMain at (−18,20) [z4].
   - 3 (1391–1404): stripe rounded rect 32×3.5 r1.5 bodyTrim at (−18,16) [z3]; 3 white dots r1.6 at x −25,−18,−11, y 16 [z3.5].
   - 0 (1398–1404): the 3 stripes as style 2, bedAccent [z3].
4. **Cab** (1405–1408): rounded rect 24×22 r4.5 bodyMain at (11,19) [z2]; roof strip rounded rect 23×3.5 r1.7 bodyTrim at (11,29.2) [z3]; window rounded rect 12×10 r2 glass at (15,22) [z3].
5. **Roof beacon** (1410–1416): glow circle r6.5 beacon a=0.38, glowWidth 4.5, at (12,33.5) [z4], node alpha forever `0.95 (0.26 s) ↔ 0.16 (0.26 s)` (effective glow alpha ≈0.36 ↔ 0.06); lamp rounded rect 5.5×4.2 r1.5 beacon at (12,32.5) [z5], steady.
6. **Chassis** (1418–1447): style 3 → sleigh runner stroke path (−35,2) → line (24,2) → quad to (31,8) ctrl (30,2), bodyTrim, width 3.2, round cap [z4]; two struts rounded rect 3×6 r1 bodyTrim at x −20,14, y 5 [z3]. Others → chassis rounded rect 60×5 r2 charcoal at (−4,7) [z3]; **two wheels** at x −20 and 14, y 5.5 [z4]: tyre r5.5 tire, hub r2.3 hub [z1], spoke rect 3.5×1 tire [z2]; each wheel rotates −2π every `0.45 / max(0.5, plowSpeedScale)` s (period 0.45 s at 1×).
7. **Arm & blade** (1449–1460): arm rounded rect 14×3.5 r1.5 bladeEdge at (28,6) [z2];

```swift
bladePath.move(to: CGPoint(x: 32, y: 18))
bladePath.addQuadCurve(to: CGPoint(x: 39, y: 0.5), control: CGPoint(x: 34, y: 7))
bladePath.addLine(to: CGPoint(x: 35, y: 0.5))
bladePath.addQuadCurve(to: CGPoint(x: 29, y: 17), control: CGPoint(x: 31, y: 7))
// fill bladeCol, stroke bladeEdgeCol 0.8, z 4
```
8. **Pushed wave** (1462–1468): shape node, fill white 0.99 a=0.97, stroke rgb(0.78,0.85,0.96) a=0.7 width 0.6, z 5, path set per frame (§2.4).
9. **Vibration** (1470–1473): whole node `y +0.8` (0.09 s), `y −0.8` (0.09 s), forever.

### 2.4 What is cleared and how (per frame, `stepCleanup` 1200–1290)

- `budget = max(0, maxClumps − flakes.count + effectiveTargetFlakes)` (`maxClumps = 900`, `ConfigAndStats.swift:17`; battery saver caps target at 140). Shared by all plows that frame.
- Node moves `x += speed·dt`; `front = x − frontOffset`. Then, for the sweeper's own pile:
  - **Height-map columns** (`burstCleanupColumns`, 1124–1152): every column with `colX ∈ [min(prev,front), max(prev,front))`, not occluded, `h > 0.4` → `h = 0`. For each cleared column of height `hh`: `amount = hh/4.5` clumps (fractional part probabilistic), limited by budget; each clump = flake of size rnd(2.5…5), spawned at `(x ± 2, topY + rnd(0…min(14,hh)))`, vel `(rnd(−320…−140), rnd(90…220))`, `canSettle: false, discardOnLanding: true` → **powder flies up-left behind the blade and vanishes on landing; it never re-piles**. sourceID: ground −4, Dock −2, window id.
  - **Snowballs and snowmen** (`poofBalls`, 1154–1173): any resting (not dragging, not falling) ball whose `pile` is this surface and `x` inside the swept range, plus the whole stack above it: decor removed, `poof(b)` (up to 40 clumps, discarding) and the balls are **deleted**. So snowmen are shattered, not pushed.
  - **Not touched**: Christmas trees, gift boxes, buddies, other piles.
- **Pushed wave (visual only)**:

```swift
// 1220-1222, 1241-1249
var waveM = max(0, min(32, sweepers[i].waveMass * (1 - dt * 1.4) + gathered * 0.28))
var w = 18 + waveM * 1.5
let h = 5 + waveM * 0.72
if waveM > 0.6 && w >= 3 {
    wp.move(to: CGPoint(x: 37, y: 0))
    wp.addQuadCurve(to: CGPoint(x: 37 + w * 0.45, y: h), control: CGPoint(x: 37 + w * 0.15, y: h * 0.9))
    wp.addQuadCurve(to: CGPoint(x: 37 + w, y: 0), control: CGPoint(x: 37 + w * 0.78, y: h * 0.65))
    wp.closeSubpath()
}
```
  `waveMass` ∈ [0,32] decays 1.4/s and grows 0.28 per cleared pt; drawn ahead of the blade in plow-local coords (x 37…37+w, flipped → left of the blade). Width 18…66, height 5…28 local units.
- **Pushing snow to the edge**: on the **ground** nothing accumulates at the edge (all snow becomes vanishing powder). On **windows/Dock**, as the blade nears the left edge the wave "sheds" snow that **cascades down** and settles on the surface below:

```swift
// 1226-1237
let maxLocalX = (node.position.x - p.minX) / sc
if maxLocalX < 37 + w {
    let shed = min(waveM, max(4.0, waveM * 9.0) * dt)
    waveM = max(0, waveM - shed)
    let dropCount = min(6, max(1, Int(ceil(shed * 0.9))))
    for _ in 0..<dropCount where budget > 0 {
        spawnClump(at: (p.minX - rnd(0, 6), p.topY + rnd(0, 8)),
                   vel: (rnd(-95, -22), rnd(-35, 35)), sourceID: -3, canSettle: true, settleBelowY: p.topY)
    }
    w = max(0, min(w, maxLocalX - 37))
}
```
  These clumps land on whatever lies below (`landingSurface`/`stepFlakes` honour `canSettle`/`settleBelowY`) and add 1.6 pt to that pile.
- **End of run** (`x ≤ endX`, 1254–1286):
  - Window/Dock: wave cleared; **12 more clumps** at `(p.minX + rnd(−5,4), p.topY + rnd(2,12))` vel `(rnd(−110…−25), rnd(−20…65))` settling below `topY`; burst at `(x−10, y+12)`; the plow **tumbles off the edge**: follows quad arc from its position to `(x − 54·sc, max(−40, y − 210))` with control `(x − 24·sc, y − 2)`, 0.72 s easeIn, rotating +0.96 rad, scaling to (−0.55·sc, 0.55·sc), fade after 0.32 s over 0.40 s, removed.
  - Ground: `fadeOut 0.3 s` (and its frosted twin), removed.
- **`finishCleanup`** (1175–1198): `cleanupActive = false`; `cleanupGraceUntil = t + 1.2` (while `cleanupActive || t < cleanupGraceUntil` landing flakes/clumps do **not** deposit, `SnowScene.swift:1870`); **every pile on the scene** — all windows, Dock, ground — is cleared and redrawn; crop nodes removed after 0.35 s.

### 2.5 Dock glass effect (955–1008) — macOS-specific look

If the scene has a Dock rect (`dockGlassRect ?? dockRect`) and width > 40: `pillRect = (gr.minX, max(5, gr.minY), gr.width, max(12, gr.maxY − bottom))`, corner radius `min(19, h·0.26)` on macOS 26 (Liquid Glass) else `min(15, h·0.22)`. Two crop nodes: "outside" (white mask of a screen-wide strip of height `max(140, gr.maxY+40)` minus the rounded pill, z 500) holds the ground plow; "inside" (pill mask, z 499) holds a Gaussian-blurred copy (`CIGaussianBlur` radius 5.5 / 7.5, alpha 0.36 / 0.22). Net effect: the plow looks frosted where it passes behind the Dock, crisp in the 5-pt gap under the Dock and outside it. For cairo: draw the plow clipped to the pill with a blur at ≈1/3 opacity.

### 2.6 Buddies, sound, live preview

- **Buddies dodge** (`SnowScene+Buddies.swift:1207–1217`): for each sweeper, if `|plow.y − buddy.y| < 24 && |plow.x − buddy.x| < 62` → buddy jumps (`vy = 280`, `falling = true`), 10-dot burst at (x, y+18), and skips the rest of its AI that frame. **No riding** on the plow.
- **Sound**: none for plows. The only synthesized sounds in the app are the two `Jingle`s (§1.5).
- **Live preview** (`plowLivePreview`, default true): changing livery while plows run rebuilds them in place + heart burst (`previewPlowStyle`, 1068–1103); moving the speed slider retunes in-flight plows immediately and, 0.32 s after the slider settles, launches a forced sweep if none is running (`AppDelegate.swift:1613–1630`, 1105–1114).

---

## 3. Every other festive element in the file (and the night band it relies on)

### 3.1 Night sky band — `SnowScene.swift:326–344` (always on, not setting-gated)
`bandH = max(120, 0.20·height)`; 4×256 image with a vertical linear gradient from `rgb(0.03,0.07,0.20) a=0` (bottom) → `rgb(0.04,0.09,0.24) a=0.10` at 0.55 → `rgb(0.05,0.10,0.28) a=0.30` (top); anchored (0,1) at (0, height), z −5. Relaid in `didMove`/`didChangeSize`.

### 3.2 Garlands (彩灯串) — top bar + window tops
**Settings**: `garlandsEnabled = true`, `garlandPreset = 0`, `garlandTwinkle = 0.45` (`ConfigAndStats.swift:54–56`).

**Wire geometry** (155–160, 145–152):
```swift
let inset: CGFloat = 14
let span = max(40, w - inset * 2)
let swags = max(2, Int((span / swagTargetW).rounded()))
return GarlandWire(inset: inset, swags: swags, stepW: span / CGFloat(swags), sag: sag)
// point(swag, u) = (inset + (swag + u) * stepW,  -1 - 4*u*(1-u)*sag)     // parabola, lowest at u=0.5
```
The stroked wire is one quadratic Bezier per swag from `point(i,0)` to `point(i,1)` with control `(x(0.5), −1 − 2·sag)` (a Bezier whose mid-point is exactly on the parabola). Stroke `rgb(0.09,0.24,0.14) a=0.92`, width 1.45, round caps.

**Two placements**:
- **Top bar** (`rebuildGarlands`, 28–47): needs `garlandsEnabled && width > 120`. `makeWindowGarland(width: width + 20, sag: 18.0, swagTargetW: 148)` positioned at `(−10, barBottomY)` where `barBottomY = height − (display.frame.maxY − display.visibleFrame.maxY)` (= menu-bar bottom on that display; 0 on displays without one). zPosition 5.6 inside `garlandRoot` (z 20, child of the scene → absolute 25.6). Never clipped. Rebuilt on: toggle/preset change, scene resize, menu-bar inset change (`MultiDisplay.swift:492–510`), initial `didMove`.
- **Window tops** (`syncWindowGarlands`, 286–329): only the first 8 windows in z-order (`order.prefix(8)`), width ≥ 140 and top edge `≤ height − 16`. Node at `(r.minX, r.maxY)`, made with defaults `sag 11.0, swagTargetW 112`, root z 5.4 inside `world` (above pile rim 5.1, below trees 5.5). Reused if width unchanged (±4 pt) else rebuilt. **Occlusion**: `band = (r.minX, r.maxY − 26, r.width, 27)`; covers = windows in front (`rawIdx < mine`) intersecting the band, converted to garland coords. `clip` (267–284): a bulb is hidden if its `bulbSpace` rect `(x−5.5, y−11, 11×12)` intersects a cover; the wire is redrawn as the 12-segment polyline with any sample inside a cover expanded by 1 pt dropped (new sub-path after a gap); node hidden if nothing is left. Re-clipped only when the cover set changes. Removed when garlands are off or the window leaves the top 8. Called from `pollWindows` (`SnowScene.swift:1585`) and `rebuildGarlands`.

**Bulb** (186–240): `bulbsPerSwag = 4` at `u = 0.125, 0.375, 0.625, 0.875`; `x = x0 + u·stepW`, `y = −1 − 4u(1−u)·sag`; colour = `palette[idx % palette.count]`, `phase = idx · 0.85` (idx global along the string). Per bulb, a pivot node at (x,y) z 0.8 containing: cap rounded rect 2.8×2.4 r0.8 `rgb(0.78,0.66,0.34) a=0.95` at (0,−1.5) z0.2; glow sprite from `bulbTex` (48×48 radial white gradient: a 1 → 0.72 @0.24 → 0.18 @0.56 → 0 @1, `SnowPhysics.swift:122–140`), size 22×22, tinted `col` (colorBlend 1.0, additive), at (0,−5.2) z0.4; glass ellipse 4.8×6.8 fill `col blended 28% toward white`, stroke `col a=0.65` 0.5, at (0,−5.5) z0.8; highlight circle r0.95 white a=0.88 at (−0.8,−4.2) z1.0.

**Palettes** (7–26): 0 经典 `[rgb(1,0.24,0.22), rgb(1,0.78,0.28), rgb(0.24,0.84,0.40), rgb(1,0.90,0.68)]`; 1 暖光 `[rgb(1,0.86,0.56), rgb(1,0.72,0.30), rgb(1,0.93,0.78)]`; 2 冰晶 `[rgb(0.62,0.88,1), rgb(0.34,0.70,1), rgb(0.94,0.98,1)]`; 3 糖果 `[rgb(1,0.30,0.52), rgb(0.32,0.92,0.72), rgb(1,0.70,0.85), rgb(0.98,0.96,1)]`. Preset index clamped to 0…3 (185).

**Twinkle** (`stepGarlands`, 49–105), every frame, even over fullscreen apps:
```swift
let freq = 1.2 + Cfg.garlandTwinkle * 7.8                 // rad/s; 0.45 → 4.71 (period 1.33 s)
let amp  = 0.22 + Cfg.garlandTwinkle * 0.65               // 0.45 → 0.5125
let musicBoost: CGFloat = HolidayPlayer.shared.isPlaying ? 1.45 : 1.0
let s = 0.5 + 0.5 * sin(t * freq * musicBoost + b.phase)
let glowA = max(0.18, min(1.0, (1.0 - amp) + amp * s + b.touchBoost * 0.65))
b.sprite.alpha = glowA
b.sprite.setScale(0.85 + 0.28 * s + b.touchBoost * 0.55)
b.core.alpha = min(1.0, 0.55 + 0.45 * glowA + b.touchBoost * 0.35)
```
At twinkle 0: slow 5.2-s breathing with ±22% alpha; at 1: 0.70-s party strobe with ±87%. While the 🎵 music box plays, 1.45× faster.

**Hover** (62–91): if the pointer moved > 1.5 pt this frame, the bulb wasn't touched for 0.35 s, and the distance from the pointer to the bulb's world position `(wp.x, wp.y − 4.5)` is < 20 → `touchBoost = 1` (decays 1.65/s), pivot swings in the pointer's x direction: rotate to `dir·0.44` (0.08 s), `−dir·0.28` (0.12), `dir·0.14` (0.11), `−dir·0.05` (0.10), `0` (0.09); two sparkles (circle r∈[1.3,2.2], fill = `baseColor` 45% toward white, glow 2.5, z 20 in `world`) at `(wp.x, wp.y − 5)` move `(rnd(−18…18), rnd(−22…−6))`, fade and scale to 0.2 over 0.55 s.

### 3.3 Christmas meteor (流星) — `launchMeteor`, 409–461
- **Trigger** (`MultiDisplay.swift:579–585`): `meteorCountdown` starts at **18.0 s**; when ≤ 0 and `!saveBattery` → reset to `rnd(20, 36)` s, `leftToRight = Bool.random()`, launched on **all animating scenes at once** (including displays under a fullscreen app; this check precedes the `live` filter). Edge case: with battery saver on the countdown keeps decreasing without reset, so the first meteor after switching it off fires on the next tick.
- Start: `x = l2r ? rnd(0.06w, 0.48w) : rnd(0.52w, 0.94w)`, `y = rnd(0.70h, 0.95h)`; displacement `dx = ±rnd(320, 500)`, `dy = −rnd(115, 195)`; z 18 in `world`.
- Look: tail line from (0,0) to `(−0.36dx, −0.36dy)`: outer stroke `rgb(0.58,0.88,1.0) a=0.72` width 4.6 glow 5.0 round cap; core `rgb(1.0,0.98,0.86) a=0.92` width 2.0; head circle r4.2 `rgb(1.0,0.96,0.72)` glow 8.5.
- Motion/lifetime: moves by (dx,dy) over **1.05 s easeOut**; trail dust every 0.06 s ×14: circle r∈[1.3,2.8] at meteor ±4, fill random `rgb(1.0,0.92,0.56) a=0.95` or white, glow 2.5, z 17, fade 0.5 s to scale 0.2; meteor fades after 0.45 s over 0.60 s; removed at 1.05 s.

### 3.4 Christmas trees (圣诞树) — 463–935
**Settings**: `christmasTreesEnabled = true`, `christmasTreePlacement = 0` (`0 仅 Dock 两侧 / 1 仅屏幕底部 / 2 Dock + 底部`) (`ConfigAndStats.swift:58–59`). `treeRoot` z 5.5 in `world`.

**Placement** (`rebuildTrees`, 471–500; needs enabled && width > 200):
- Dock (mode 0 or 2, `dockRect != nil && width > 120`): 2 trees at `x = dr.minX + clamp(dr.width·frac, 20, dr.width−20)` for frac 0.03 / 0.97; `y = dr.maxY + dockTopOffset(−1) − 1`; scale 0.84; phases 0.0 / 1.7.
- Bottom (mode 1 or 2): `leftMargin = min(92, 0.12·width)`; `leftX = dockRect.map { max(46, min(leftMargin, dr.minX − 48)) } ?? leftMargin`; `rightX = dockRect.map { min(width−46, max(width−leftMargin, dr.maxX+48)) } ?? width−leftMargin`; y = 2; scale 1.12; phases 0.8 / 2.5.
- `syncTreeTargets` (502–517): Dock trees → `targetX = dr.minX + 12 + max(10, dr.width−24)·anchorFrac`, `targetY = dr.maxY + dockTopOffset − 1`; bottom trees → `targetX = clamp(width·anchorFrac, 36, width−36)`, `targetY = 2`. Called when the Dock frame changes and on leaving fullscreen.
- `addExtraTree` ("+ 加树", 519–552): Dock tree (if mode 0, or mode 2 with coin flip, and a Dock exists): frac rnd(0.14…0.86), scale 0.72; else bottom tree left/right at random: `x = left ? rnd(36, max(54, min(140, dr.minX−24))) : rnd(min(width−54, max(width−140, dr.maxX+24)), width−36)` (or `rnd(50, max(70, width−50))` without a Dock), scale 0.92. Grows from scale 0.1; heart burst at (targetX, targetY+36).
- `clearTreesOneByOne` ("清除", 554–576): each non-removing tree, staggered `0.18 s` apart: heart burst at (x, y+34), then scale→0.05, rotate +0.55 rad, fade out, all over 0.24 s.

**Easing/physics** (`stepTrees`, 711–810; skipped while a fullscreen app is present):
- `posBlend = 1 − 0.0004^dt` (τ ≈ 0.128 s), `scaleBlend = 1 − 0.003^dt` (τ ≈ 0.172 s).
- Falling: `vy −= gravity·0.65·dt` (585 pt/s²), rotation += rotVel·dt. Lands on the Dock pile if `dockPile.width > 80`, x ∈ [minX+12, maxX−12], crossing `topY − 4 → topY − 1` (rests at `topY + dockTopOffset − 1`, baseScale 0.84); else on a window pile if width > 70, x ∈ [minX+16, maxX−16], column visible (rests at `topY − 1`, baseScale 0.80, hidden while its column is occluded); else at y ≤ 2 on the ground (baseScale 1.12, x clamped 36…width−36). On landing: rotate→0 in 0.22 s + 8 snow puffs vel `(rnd(−90…90), rnd(50…140))`.
- `pushTreeOffDock` (701–709): `vx = dir·rnd(110…175)`, `vy = rnd(140…210)`, `rotVel = −dir·rnd(2.2…3.6)`; buddies push with dir = −1 if anchorFrac < 0.5 else +1, with 22% chance when they reach a Dock tree (Buddies 1246–1261, cooldown rnd(9…15) s); otherwise the buddy taps it.
- Mouse: hit box `|dx| ≤ 28·scale`, `0 ≤ dy ≤ 76·scale` (578–589). Drag moves it; release within 8 pt = tap; drop onto Dock zone / window top / bottom re-parks it at scales 0.84 / 0.80 / 1.12 (`SnowScene.swift:752–800`).
- `triggerTreeTap` (591–625): rotate 0.11 (0.08 s), −0.11 (0.10), 0.06 (0.08), 0 (0.08); hearts at (x, y + 46·scale); 8 clumps from the branches (x ± 16, y + rnd(18…52)·scale, vel `(rnd(−85…85), rnd(45…130))`, discard). **Combo**: taps within 2.4 s; at 3 → ring (r16, stroke `rgb(0.36,0.96,0.78) a=0.88` 3.0, glow 6, z 20) scaling to 5.5 and fading over 0.85 s, 18 dot bursts around the top (±26, −10…26), and `Jingle.playSantaArrival()` if `Cfg.jingle` (still gated by 音效).
- `canTreeAcceptGift` (627–631): not falling/removing; ≤ 3 gifts per wave (`waveID`) per tree; < 9 gifts total. `hangGiftOnTree` (633–699): slots in tree-local units `(−14,20) (13,23) (0,28) (−11,36) (11,40) (−6,48) (7,52) (−3,58) (4,63)` in order; mini gift box scale 0.54 z 2.8 (pop 0.72→0.54, 0.12 s each); **tree grows**: `targetScale = min(baseScale·2.26, baseScale·(1 + 0.14·giftsHung.count))`. At 9: after 0.65 s, heart burst at (x, y + 62·scale), the gifts detach as falling `DroppedGift`s (scale 0.76, vel `(rnd(−95…95), rnd(90…175))`, rotVel rnd(−4.5…4.5), waveID 0) and the tree shrinks back to `baseScale`.

**Artwork** (`makeChristmasTree`, 812–935), local units (× currentScale), y up from the base:
- trunk rounded rect 11×14 r2 `rgb(0.44,0.25,0.13)` at (0,7) z0.2.
- 2 base gifts: (−15,5) size 11 box `rgb(0.86,0.20,0.24)` ribbon `rgb(0.98,0.80,0.28)`; (14,4.5) size 10 box `rgb(0.14,0.50,0.28)` ribbon gold — box height = 0.86·size, r1.5, z2.2; ribbon 2.2 wide z2.3.
- 3 tiers `(bottomY, topY, halfW, colour)`: (11,38,28, `rgb(0.08,0.36,0.20)`), (28,56,22, `rgb(0.10,0.44,0.25)`), (46,72,15, `rgb(0.13,0.52,0.29)`); z 0.5 + idx·0.2; stroke `rgb(0.05,0.22,0.12) a=0.55` 1.0:

```swift
p.move(to: CGPoint(x: 0, y: t.topY))
p.addQuadCurve(to: CGPoint(x: t.halfW, y: t.bottomY), control: CGPoint(x: t.halfW * 0.52, y: (t.bottomY + t.topY) * 0.5 - 2))
p.addQuadCurve(to: CGPoint(x: 0, y: t.bottomY + 3.5), control: CGPoint(x: t.halfW * 0.45, y: t.bottomY - 2))
p.addQuadCurve(to: CGPoint(x: -t.halfW, y: t.bottomY), control: CGPoint(x: -t.halfW * 0.45, y: t.bottomY - 2))
p.addQuadCurve(to: CGPoint(x: 0, y: t.topY), control: CGPoint(x: -t.halfW * 0.52, y: (t.bottomY + t.topY) * 0.5 - 2))
```
- snow edge highlights per tier: stroke white 0.96 a=0.78, 2.0, round cap, z 0.65 + idx·0.2: `(−0.82·halfW, bottomY+2.2)` → quad to `(−0.18·halfW, bottomY+6.0)` ctrl `(−0.45·halfW, bottomY+1.5)`; `(0.20·halfW, bottomY+5.8)` → quad to `(0.80·halfW, bottomY+2.0)` ctrl `(0.50·halfW, bottomY+1.2)`.
- star at (0,76): 10 vertices alternating r 7.2 / 3.2 at angles `i·π/5 − π/2`, `y = −sin(angle)` (point up); fill `rgb(1.0,0.84,0.22)`, stroke `rgb(1.0,0.95,0.65) a=0.9` 0.8, z 2.5; pulse scale 1.14 (0.9 s) ↔ 0.94 (0.9 s), delayed by `phase`.
- 6 baubles r2.3 z2.4 with an 11×11 additive glow (bulbTex, tint, a 0.72) z2.35 pulsing a 0.25 ↔ 0.95, half-period `0.55 + (i%3)·0.18` s, delay `phase + i·0.22`: (−12,20) `.systemRed`; (6,23) `rgb(1,0.84,0.24)`; (16,17) `rgb(1,0.62,0.20)`; (−8,37) gold; (9,41) `.systemRed`; (0,56) `rgb(1,0.92,0.66)`.

### 3.5 Dock hover shake — `stepDockHoverShake`, 107–134 (only on the Dock's display; skipped under a fullscreen app)
Requires `Cfg.dockHoverDropSnow` (default **false**) `&& Cfg.snowOnDock && dockPile != nil && dockRect != nil`. `inDock` = no drag in progress and `0 ≤ mouse.y ≤ dr.maxY + 18` and `dr.minX ≤ mouse.x ≤ dr.maxX`. Fires on entering the Dock area, or while inside if ≥ 0.45 s since the last shake and the pointer moved > 10 pt since the last trigger. If any Dock column `h > 0.8` or a resting snowball sits on the Dock pile: snowballs drop with vel `(rnd(−120…120), rnd(140…260))` (decor removed); the pile is `release`d as clumps with base vel `(rnd(−80…80), 215)` and cleared.

### 3.6 Extra actions (panel buttons)
- `buildRandomSnowman` (1478–1541): 75% prefer the Dock pile (free column with 44-pt gap, 8-column margin) else the ground (55-pt gap, 14-col margin); fallbacks in order Dock random col / ground `rnd(80, max(90, width−80))`. Radii Dock `[17, 12.5, 9]` else `[22, 16, 11.5]`; bottom at `topY + r − 1.5`, each next at `under.y + under.r + r·0.82`; z 6.5 + i·0.3; pop-in from 0.2 → 1.08 (0.14 s, staggered 0.08 s) → 1.0 (0.08 s).
- `shakeItOff` (1543–1560): window piles released with `(rnd(−260,260), rnd(260,440))`, Dock `(rnd(−240,240), rnd(240,400))`, ground `(rnd(−220,220), rnd(280,460))`; all resting balls dropped `(rnd(−220,220), rnd(200,380))` and burst.
- `snowBurst` (1562–1567): `saveBattery ? 110 : 220` flakes at `y = height + rnd(4,240)`, burst mode.
- `syncDriftDepth` (1569–1575): `windowPileMax = max(8, driftDepth·0.68)`, `dockPileMax = max(10, driftDepth·0.85)`, `groundPileMax = driftDepth` (`driftDepth = 24` default, UI 10…48).
- `setSnowOnWindows(false)` / `setSnowOnDock(false)` (1577–1610): release + remove the piles, recompute occlusion, redraw ground; Dock on → waits for the next Dock poll.
- `writeWindowSnowState` / `columnRanges` (336–403): plain-text debug dump for the occlusion test only.

### 3.7 Not in this file, for completeness
- **Aurora screensaver** (`Screensaver.swift:24+`, `AuroraScreensaverScene`): cosy-cabin backdrop, bokeh lights, fire glow, its own **golden Santa sleigh** (196–266: 4 deer, scale 0.70, linear flight 11.0 s, `y = baseY + sin(pπ)·44 + sin(4pπ)·5`, baseY ∈ [0.58h, 0.68h], margin 150, direction **alternates**, first at 1.6 s then `rnd(15…22)` s after each flight ends). Needs its own spec if it is to be ported.
- **Panel header garland** (`PanelUI.swift:82–130`): UI decoration only (7 segments, 22 bulbs, 5 colours).

---

## 4. Displays, fullscreen, pause, settings, "cliff edges"

### 4.1 Per-display vs shared
- One `SnowScene` per selected display (`DisplayOverlay`); each scene owns its own `garlandRoot`, `treeRoot`, `reindeer`, `sweepers`, `droppedGifts`, piles. Dock snow/Dock trees/Dock-hover shake exist only on the display that hosts the Dock (`hostsDock`).
- Shared app-wide: `TimedEventScheduler` (sweeps, flights, meteors — decided once, executed on every display together), `Jingle`, `Stats`, `Cfg` (global settings).
- Button fan-out: `addExtraTree`, `buildRandomSnowman`, `shakeItOff`, `snowBurst` → all non-paused scenes; `clearTreesOneByOne` → all scenes; `rebuildGarlands`/`rebuildTrees` → all scenes.

### 4.2 Fullscreen (`hasFullscreenApp`, per display; `SnowScene.swift:502–573`)
With "🎬 全屏上方下雪" **on** (default) the scene keeps animating over the fullscreen app but: trees hidden (`treeRoot.isHidden = true`), window garlands removed, any reindeer removed, falling gifts removed and resting gifts hidden, plows removed and `cleanupActive = false` (piles are *not* cleared), ground pile hidden, buddies/balls hidden, overlay window ignores mouse (no click targets; the garland hover still reacts to the pointer). `stepGarlands`, `stepFlakes`, `stepSantaGifts` and the scheduler tick keep running. Auto sweeps/flights skip such displays (`live` filter); **meteors still appear**. With the setting **off**, the overlay is hidden and paused (`MultiDisplay.swift:1236–1256`), so it receives nothing until the app leaves fullscreen; a 0.5-s monitor polls the window list meanwhile.

### 4.3 Pause ("⏸ 暂停下雪", `MultiDisplay.swift:1286–1322`; `clearAll` `SnowScene.swift:355–398`)
Stopping: every scene runs `clearAll()` — removes plows and crop nodes (`cleanupActive = false`, `cleanupGraceUntil = t`), reindeer, all gifts, balls; clears all piles — then after 0.08 s is paused, rendering paused and the window ordered out. Garlands and trees are nodes in `garlandRoot`/`treeRoot` and survive. The scheduler's `activeTime` and each scene's `t` stop advancing, so no event fires the instant snow resumes. Resuming: `clearAll()` again, `isPaused = false`, fullscreen rule re-applied.

### 4.4 Settings that control these features (labels as shown; defaults from `Cfg`)

| Feature | Label (UI) | Cfg / key | Range / options | Default | Persisted? |
|---|---|---|---|---|---|
| Reindeer timing | "飞过间隔" pills "1分/5分/10分/30分" | `reindeerInterval` (`AppDelegate.swift:811–837, 1893`) | 60/300/600/1800 s | 600 s | No |
| Santa on flights | "定时附带圣诞老人" pill | `santaWithReindeer` (1680) | on/off | on | No |
| Manual flight | "🦌 放飞" | `flyNow` (1949) | — | — | — |
| Manual Santa | "🎅 圣诞老人驾临" | `summonSantaNow` (1954) | forced | — | — |
| Deer-only bells | "🔔 铃" pill | `jingle` (1959) | on/off | off | No |
| All sound | "🔔 音效" switch ("圣诞老人钟琴与驯鹿铃铛") | `Persisted.soundEffectsEnabled`, key **`wic_sound_effects_enabled`** (`MultiDisplay.swift:98,113`) | on/off | **off** | **Yes** |
| Plow auto | "🚜 自动铲雪" toggle | `autoClear` (1864) | on/off | on | No |
| Plow now | "🚜 立即铲雪" | `sweepNow` (1940) | forced | — | — |
| Plow interval | "自动间隔" pills "1分/3分/5分/10分" | `sweepInterval` (1887) | 60/180/300/600 s | 180 s | No (only effective if 自动铲雪 on) |
| Plow livery | "经典黄/圣诞红/姜饼糖/冰晶雪" | `plowStyle` (1665) | 0…3 | 0 | No |
| Plow speed | "推车速度" slider ("悠闲"…"疾风") | `plowSpeedScale` (1613) | 0.5…2.2 | 1.0 | No |
| Plow preview | "调配实时出车" pill | `plowLivePreview` (1675) | on/off | on | No |
| Garlands | "✨ 顶部彩灯" switch | `garlandsEnabled` (1832) | on/off | on | No |
| Garland colours | "经典/暖光/冰晶/糖果" | `garlandPreset` (1838) | 0…3 | 0 | No |
| Garland twinkle | "闪烁频率" slider ("慢呼吸"…"派对"; badge <0.25 慢呼吸, <0.55 微暖, <0.80 欢快, else 派对) | `garlandTwinkle` (1609) | 0…1 | 0.45 | No |
| Trees | "🎄 圣诞树" switch, "+ 加树", "清除" | `christmasTreesEnabled` (1685) | on/off | on | No |
| Tree placement | "摆放位置" pills "Dock/底部/全部" | `christmasTreePlacement` (1691) | 0/1/2 | 0 | No |
| Dock shake | "🧲 Dock 放大震落积雪" ("关闭后触碰 Dock 不掉雪球") | `dockHoverDropSnow` (1642) | on/off | off | No |
| Over fullscreen | "🎬 全屏上方下雪" ("关掉看视频更省电") | `showOverFullscreen` (1899) | on/off | on | No |
| Battery saver | "🔋 省电模式" | `saveBattery` (1905) | on/off | off | No (disables meteors, halves frame rate, caps flakes at 140) |
| Window/Dock snow | "🏠 窗口积雪", "🏔️ Dock 积雪" | `snowOnWindows`, `snowOnDock` (1848, 1854) | on/off | on | No |
| Actions | "💨 摇落积雪", "🌨️ 暴雪爆发", "⛄ 堆个雪人" | 1879, 1883, 1874 | — | — | — |

Persistence: only sound effects, display selection, buddy settings and stats survive relaunch (`Persisted`, `MultiDisplay.swift:94–153`; README "其余面板调节项…每次启动恢复默认"). Stats keys: `wic_plow_trips`, `wic_flakes_today`, `wic_snowmen_built`, `wic_stats_day`. Test hooks (not user settings): env `SNOWTALE_TEST_FORCE_SANTA/DEER=<s>` and `TestCommand` `santa`/`deer`/`sweep`/`jingle=on|off`/`sound=on|off`/`pause`/`resume`/`dump=` (`MultiDisplay.swift:74–75, 205–215`, `AppDelegate.swift:2070–2150`).

### 4.5 "Cliff edges" (悬崖边缘)
The phrase occurs once, in `README.md:13` ("再看 4 款不同涂装的铲雪车驶过屏幕将积雪与悬崖边缘清理干净"). There is **no code identifier** named cliff/ledge/悬崖. What the code does that could match:
- `Pile.caps` taper at both ends (`makeCaps`, `SnowPhysics.swift:265–272`: `edgeDist = min(i+0.5, n−i−0.5)·colW`, `cap = maxH·sqrt(min(1, edgeDist/(maxH·2.2)))`) — every pile has rounded, cliff-like shoulders.
- `Pile.relax()` (`SnowPhysics.swift:343–358`) slumps slopes steeper than 1.0 pt per 3-pt column: `m = (|Δh| − 1)·0.3`.
- Ground mounds (`allowMoundGrowth = !hasFullscreenApp`, `SnowScene.swift:350`; `SnowPhysics.swift:316–325`): columns at ≥ 94% of cap keep raising their cap up to `maxH·(1.75 + 0.55·wave)`, `wave = 0.72 + 0.28·sin(i·0.045)` (≤ 2.3·maxH), with their own edge taper `edgeDist/(moundCeiling·1.8)`.
- The plow wipes every column with `h > 0.4` under its blade, so mound shoulders go with the rest.
`[INFERENCE]` The README sentence most plausibly means "the steep sides/shoulders of accumulated ground snow". The exact intended meaning cannot be determined from the source.

---

## 5. Constants

### 5.1 `Cfg` / `Stats` — `Sources/ConfigAndStats.swift`
| Name | Value | Unit | Line |
|---|---|---|---|
| `colW` | 3 | pt per height-map column | 14 |
| `gravity` | 900 | pt/s² (gifts ×0.34, trees ×0.65, clumps ×1) | 15 |
| `maxClumps` | 900 | max flying flakes/clumps | 17 |
| `dockPad` | 10 | pt, Dock snow rect side padding | 18 |
| `dockTopOffset` | −1 | pt, Dock pile top vs Dock top | 19 |
| `maxBalls` | 20 | resting balls cap | 33 |
| `dockGain` | 3.0 | ×, Dock deposit amount | 34 |
| `snowOnWindows` | true | | 36 |
| `snowOnDock` | true | | 37 |
| `dockHoverDropSnow` | false | | 38 |
| `autoClear` | true | plow auto trigger | 39 |
| `plowStyle` | 0 | 0 黄 / 1 红 / 2 姜饼 / 3 冰晶 | 47 |
| `plowSpeedScale` | 1.0 | ×, 0.5…2.2, floor 0.45 | 48 |
| `plowLivePreview` | true | | 49 |
| `cleanupThreshold` | 0.8 | ground fullness 0…1 | 50 |
| `sweepDuration` | 7.0 | s for a full-width sweep | 51 |
| `sweepInterval` | 180 | s | 52 |
| `garlandsEnabled` | true | | 54 |
| `garlandPreset` | 0 | 0 经典 / 1 暖光 / 2 冰晶 / 3 糖果 | 55 |
| `garlandTwinkle` | 0.45 | 0…1 | 56 |
| `christmasTreesEnabled` | true | | 58 |
| `christmasTreePlacement` | 0 | 0 Dock / 1 底部 / 2 both | 59 |
| `showOverFullscreen` | true | | 61 |
| `saveBattery` | false | | 62 |
| `reindeerInterval` | 600 | s | 65 |
| `jingle` | false | bells on deer-only flights | 66 |
| `santaWithReindeer` | true | | 67 |
| `reindeerFlightDuration` | 9.0 | s | 68 |
| `effectiveTargetFlakes` | `saveBattery ? min(targetFlakes,140) : targetFlakes` | | 70 |
| `driftDepth / windowPileMax / dockPileMax / groundPileMax` | 24 / max(8, 0.68·d) / max(10, 0.85·d) / d | pt | 9–12 |
| `Stats.plowTrips` key | `"wic_plow_trips"` | | 79, 97 |

### 5.2 Reindeer / Santa / gifts — `SnowScene+Festive.swift`
| Constant | Value | Meaning | Line |
|---|---|---|---|
| `margin` | 210 / 140 | pt off-screen start/end (Santa / no Santa) | 1638 |
| start y | rnd(0.78h, 0.90h) | | 1640 |
| z | 600 (trail 595) | | 1642, ≈1925 |
| wobble | ±6 pt, 0.75 s each, ×6 | | 1649–1651 |
| rig scale | 0.76 / 0.62 | Santa / no Santa | 1937 |
| rig bob | ±5 pt, ±0.04 rad, 0.45 s each | | 1938–1941 |
| leg swing | ±0.72 rad, 0.17 s, stagger 0.025 s | | 1737–1740 |
| wave arm | 0.25 / −0.18 rad, 0.42 s | | 1877 |
| sparkle trail | every 0.09 s, r 1.4–3.0, offset 68–92, drift 24–52, 0.55 s | | 1912–1930 |
| `santaDropAcc` init / period | 0.22 / 0.28 | s | 1631, 2039 |
| drop window | 10 < x < width−10 | pt | 2037 |
| batch | 2…3 gifts, style 0…3 | | 2041, 2044 |
| live gift cap | 72 | | 2043 |
| spawn offset | (−dir·rnd(32…58) + rnd(−12…12), −rnd(4…14)) | pt | 2046 |
| gift z | 7.2 | | 2048 |
| gift vel | (dir·rnd(−55…75) + rnd(−45…45), rnd(20…95)), rot rnd(−3.4…3.4) | pt/s, rad/s | 2052–2054 |
| gravity factor / wind | 0.34 / `windBias·28` | | 2072–2073 |
| bounce threshold & factors | \|vy\| > 95; vy×0.28, vx×0.45, rot×0.25 | | 2081–2084 |
| rest settle | `+halfH − 1`, rotate 0.14 s, 4 puffs | | 2079–2096 |
| off-screen kill | y<−45, x<−60, x>width+60 | | 2100 |
| re-fall vel | (rnd(−25,25), 10) | | 2114 |
| gift lifetime | restAge > 36 s → fade 0.8 s | | 2118–2120 |
| gift sizes | 18×16, 21×15, 16×19, 20×18 | | 1949–1954 |
| box parts | lid (w+2.4)×4.5 r1.5; dots r1.4 at ±0.26w,−0.14h; ribbons 3.6 & 3.2 wide; loops 6.5×4.2 at ±3.5 rot ∓0.35; knot r2 | | 1993–2026 |
| scheduler `dropChance` | 0.50 + 0.48·0.74^(n−1) | | `MultiDisplay.swift:624` |
| click radius | 22 pt | | `SnowScene.swift:620` |

### 5.3 Plows
| Constant | Value | Meaning | Line |
|---|---|---|---|
| surface scales | ground 1.0, Dock 0.78, window 0.65 | | 1057–1059 |
| snow needed | any column h > 0.4 (unless forced) | | 1013 |
| `margin` | 78·scale | ground off-screen margin | 1014 |
| window/Dock start / end | minX + max(20·s, w − 18·s) / minX + 4·s | | 1022–1023 |
| `baseDuration` | min(7, max(1.8, 7·w/W)) | s | 1025 |
| `speed` | baseSpeed · max(0.45, plowSpeedScale) | | 1054 |
| fade-in / entry burst | 0.16 s at (startX, topY+14) | | 1047–1048 |
| `frontOffset` | 42·scale | blade front | 1050 |
| crop z | 500 outside / 499 inside; blur r 5.5/7.5, alpha 0.36/0.22; corner r min(19,h·0.26)/min(15,h·0.22); stripH max(140, gr.maxY+40) | | 971–1003 |
| column threshold | h > 0.4 | | 1136 |
| clumps per cleared pt | hh/4.5; size 2.5–5; vel (−320…−140, 90…220); y topY+rnd(0…min(14,hh)) | | 1141–1146 |
| snowball poof vel | (−340…−180, 80…200); up to 40 clumps | | 1165; `SnowScene.swift:1327` |
| grace after sweep | `cleanupGraceUntil = t + 1.2` | no deposits meanwhile | 1177 |
| crop removal delay | 0.35 s | | 1190, 1194 |
| wave | mass 0…32, decay ×(1−1.4dt), gain 0.28/pt; w = 18 + 1.5m; h = 5 + 0.72m; draw if m > 0.6 && w ≥ 3 | | 1220–1222, 1242 |
| edge shed | when maxLocalX < 37+w; shed = min(m, max(4, 9m)·dt); drops = min(6, max(1, ceil(0.9·shed))); vel (−95…−22, −35…35) at minX−rnd(0…6) | | 1227–1237 |
| final cascade | 12 clumps, vel (−110…−25, −20…65) | | 1263–1266 |
| tumble | arc to (x−54s, max(−40, y−210)) ctrl (x−24s, y−2), 0.72 s easeIn, +0.96 rad, scale 0.55s, fade 0.32+0.40 | | 1272–1280 |
| ground exit fade | 0.3 s | | 1184, 1282 |
| beacon | glow r6.5 a0.38, alpha 0.95↔0.16 per 0.26 s; lamp 5.5×4.2 | | 1411–1416 |
| wheel | r5.5 tyre, r2.3 hub, period 0.45/max(0.5, speed) s | | 1436–1444 |
| vibration | ±0.8 pt, 0.09 s | | 1471 |
| blade | (32,18)→(39,0.5)→(35,0.5)→(29,17), stroke 0.8 | | 1452–1459 |
| wave fill/stroke | white 0.99 a0.97 / rgb(0.78,0.85,0.96) a0.7, 0.6 | | 1464–1466 |
| buddy dodge box | \|Δy\| < 24, \|Δx\| < 62; vy 280 | | `Buddies 1209–1211` |
| scheduler check | 1.0 s; `cleanupThreshold` 0.8 | | `MultiDisplay.swift:588–596` |

### 5.4 Garlands, meteor, trees, misc
| Constant | Value | Meaning | Line |
|---|---|---|---|
| `garlandRoot` z | 20 | scene child | `SnowScene.swift:304` |
| top bar | width+20, sag 18, swagTargetW 148, pos (−10, barBottomY), z 5.6, min width 120 | | 35–43 |
| window garland | sag 11, swagTargetW 112, z 5.4, min w 110; top-8 windows; w ≥ 140; top ≤ h−16; band 27 tall (−26…+1) | | 163, 165–166, 292–320 |
| `inset` / `span` / `swags` | 14 / max(40, w−28) / max(2, round(span/target)) | | 156–158 |
| wire | rgb(0.09,0.24,0.14) a0.92, 1.45, round cap | | 179–181 |
| bulbs per swag / phase | 4 / idx·0.85 | | 186, 239 |
| cap / glow / glass / spec | 2.8×2.4 r0.8 rgb(0.78,0.66,0.34) a0.95 /(0,−1.5); glow 22×22 a0.72 /(0,−5.2); ellipse 4.8×6.8 /(0,−5.5); r0.95 white a0.88 /(−0.8,−4.2) | | ≈205–237 |
| `bulbSpace` | (x−5.5, y−11, 11×12) | | 262 |
| clip expansion | 1 pt | | 275 |
| `freq` / `amp` / `musicBoost` | 1.2 + 7.8·twinkle rad/s / 0.22 + 0.65·twinkle / 1.45 | | 51–53 |
| hover | move > 1.5 pt; cooldown 0.35 s; radius 20 at (x, y−4.5); boost decay 1.65/s | | 57, 61–64 |
| swing | 0.44/0.08, −0.28/0.12, 0.14/0.11, −0.05/0.10, 0/0.09 (rad/s) | | 70–74 |
| sparkle | r 1.3–2.2, glow 2.5, z 20, 0.55 s | | ≈78–89 |
| bulb alpha/scale/core | clamp(0.18…1, (1−amp)+amp·s+0.65·boost) / 0.85+0.28s+0.55boost / min(1, 0.55+0.45·glowA+0.35boost) | | 94–97 |
| meteor | countdown 18 → rnd(20,36) s; start (0.06–0.48w or 0.52–0.94w, 0.70–0.95h); d (±320…500, −115…195); z 18; 1.05 s easeOut; tail 0.36×; dust 0.06 s ×14 r1.4–2.8; fade 0.45+0.60 | | `MultiDisplay.swift:553,581`; 410–460 |
| tree modes / min width | 0/1/2, width > 200 | | 475–477 |
| dock trees | frac 0.03/0.97, scale 0.84, phases 0/1.7, clamp 20 | | 480–482 |
| bottom trees | margin min(92, 0.12w), scale 1.12, phases 0.8/2.5, y 2 | | 489–494 |
| extra tree | scale 0.72 (Dock, frac 0.14–0.86) / 0.92 (bottom); start scale 0.1; phase 0–2.5 | | 529, 543, 549 |
| clear stagger / anim | 0.18 s; scale 0.05, rot 0.55, 0.24 s | | ≈560–568 |
| hit box | 28 × 76 × scale | | 582–583 |
| tap combo | 2.4 s window, 3 taps; ring r16→5.5, 0.85 s, stroke 3.0 glow 6 | | 606–618 |
| blends | `1 − 0.0004^dt` (pos), `1 − 0.003^dt` (scale) | | 712–713 |
| tree fall | gravity ×0.65; land window topY−4…−1; push (110–175, 140–210, rot 2.2–3.6) | | 718, 705–707 |
| gift slots | 9 (see §3.4); scale 0.54, z 2.8 | | 642–658 |
| growth | ×(1 + 0.14·n), cap ×2.26; dump after 0.65 s; falling scale 0.76, vel (±95, 90–175) | | 662, 673, 682–689 |
| tier colours | rgb(0.08,0.36,0.20) / rgb(0.10,0.44,0.25) / rgb(0.13,0.52,0.29) | | 843–847 |
| star | r 7.2/3.2 at (0,76), pulse 1.14↔0.94 per 0.9 s | | 881–896 |
| baubles | r2.3, glow 11×11 a0.72, pulse 0.25↔0.95 | | 911–928 |
| dock hover | +18 pt above Dock; 0.45 s; move > 10 pt; snow > 0.8; ball vel (±120, 140–260); pile vel (±80, 215) | | 115–128 |
| night band | max(120, 0.20h); gradient a 0 → 0.10@0.55 → 0.30 | | `SnowScene.swift:329–337` |
| burst particles | 8 (hearts) / 10 (dots); dist 24–46, +14 up, 0.48 s | | `Buddies 446–448, 466` |
| clump (generic) | size rnd(2.5…5), alpha 0.95, z 6 | | `SnowScene.swift:456–467` |

### 5.5 z-order map (ascending)
nightSky −5 · pile shade 4 / body 5 / rim 5.1 · window garlands 5.4 · treeRoot 5.5 · clumps 6 · balls 6.5+ · gifts 7.2 · cannon 8.6 · burst particles 12 · meteor dust 17 / meteor 18 · garlandRoot 20 (top bar 25.6) · Dock glass blur 499 / plows 500 · sparkle trail 595 · reindeer 600.

---

## 6. What could not be determined from the source
- **"Cliff edges"** (`README.md:13`): no matching code symbol; see §4.5 for the candidates. The intended meaning is not derivable.
- **Exact look of `.systemRed` / `.systemGreen` / `.white`**: AppKit named colours depend on the macOS appearance; `.systemRed` ≈ rgb(0.22,0.17,0.90)→ as rendered ≈ rgb(1.0,0.15,0.26)? Not fixed in source. `.systemGreen` ≈ rgb(0.20,0.78,0.35). All other colours are explicit.
- **SpriteKit curve timing**: `easeInEaseOut`/`easeOut`/`easeIn` are SpriteKit's built-in timing modes (documented as sine-in-out / sine-out / sine-in); the exact closed form is Apple's, not in this repo.
- **Dock geometry** is macOS-specific (CoreDock/Accessibility, Liquid Glass insets 8.0 vs 6.5, `dockPad 10`, `dockTopOffset −1`). A GNOME port must choose its own "Dock" (e.g. Dash-to-Dock) or treat the whole bottom strip as the ground.
- `writeWindowSnowState`/`columnRanges` and the `SNOWTALE_TEST_*` hooks are test scaffolding; their output format is described in comments at 331–335 but no test expectations were read.
- `Screensaver.swift` (aurora, bokeh, fire glow, golden sleigh) and `PanelUI.swift`'s decorative garland were only skimmed for the sleigh schedule; a full spec of the screensaver would need its own pass.