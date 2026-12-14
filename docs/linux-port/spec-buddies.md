# SnowTale macOS — Buddy / Crew / Migration behavioural specification

Sources read in full: `Sources/SnowScene+Buddies.swift` (1564 lines), plus every buddy-relevant passage of `MultiDisplay.swift`, `SnowScene.swift`, `AppDelegate.swift`, `PanelUI.swift`, `ConfigAndStats.swift`, `SnowPhysics.swift`, `Screensaver.swift`, `Audio.swift`. All coordinates are **scene-local points, origin = bottom-left of the display, y up** (`SnowScene.swift:6-16`). `rnd(a,b)` = uniform float in `[a,b]` (`SnowPhysics.swift:19`). `t` = the scene's own accumulated seconds (paused ⇒ frozen, `SnowScene.swift:85-88`). `dt` is capped at `1/20 s` per frame (`SnowScene.swift:573`).

---

## 0. Inventory of `Sources/SnowScene+Buddies.swift`

| Line | Symbol | Role |
|---|---|---|
| 10 | `func removeAllBuddies()` | drop the whole crew on this display (no animation) |
| 22 | `func spawnSingleBuddy(kind:nth:animatePop:)` | create one buddy on its default surface |
| 63 | `func removeSingleBuddy(_:animated:)` | take one buddy away (shrink+fade or instant) |
| 86 | `func spawnMigratedBuddy(kind:enteringX:groundY:dir:throughLeftEdge:)` | buddy that walked in from a side neighbour |
| 115 | `func spawnParachutingBuddy(kind:droppingAtX:)` | buddy that drops in with a parachute |
| 135 | `func makeBuddyNode(kind:)` | all procedural drawing (root → scaler → body) |
| 408 | `func buddySurfaceBounds(for:)` | the strip a buddy may walk on |
| 432 | `func buddyAt(_:)` | hit test (radius 34) |
| 444 | `func spawnBurstParticles(at:hearts:)` | hearts/stars or white dots burst |
| 472 | `func spawnFireworkBurst(at:)` | 18-spark firework (easter egg) |
| 493 | `func triggerBuddyReaction(_:)` | click/tap reactions (3-cycle + triple-click) |
| 534 | `func makeMiniPrizeNode(kind:)` | 4 mini toys from unwrapped gifts |
| 591 | `func unwrapGift(_:at:by:)` | gift interaction C |
| 642 | `func fireSnowballCannon(by:toward:)` | snowball cannon easter egg |
| 769 | `func buddyTossSnowball(_:towardX:)` | throw a snowball |
| 790 | `func makeChristmasLadder(from:to:)` | Dock ⇄ ground ladder drawing |
| 897 | `func makeParachuteNode()` | parachute drawing |
| 954 | `func removeParachute(_:floatAway:)` | detach canopy |
| 974 | `func attachBuddyToWall(_:side:)` | stick to a vertical screen edge |
| 993 | `func stepBuddies(_ dt:)` | the per-frame state machine (lines 993-1563) |

State lives in `SnowScene.swift`: `enum BuddyKind` (191-207), `enum BuddyAction { stroll, idle, throwBall, buildSnowman }` (209), `final class SnowBuddy` (210-274), `var buddies / draggedBuddy / buddyDownPos / buddyDragOffset / buddyDragTarget / buddyDragVel` (276-281).

---

## 1. Kinds of buddies

### 1.1 Table of kinds (`SnowScene.swift:191-207`)

| raw | Swift case | Panel title | Chip emoji | `lovesDock` | Default count | Base walk speed (pt/s) |
|---|---|---|---|---|---|---|
| 0 | `.puppy` | "🐶 小狗" | 🐶 | **yes** | 1 | 46 |
| 1 | `.penguin` | "🐧 企鹅" | 🐧 | **yes** | 1 | 38 |
| 2 | `.reindeer` | "🦌 麋鹿" | 🦌 | no | 1 | 48 |
| 3 | `.gingerbread` | "🧁 姜饼人" | 🧁 | no | 1 | 44 |
| 4 | `.polarBear` | "🐻‍❄️ 北极熊" | 🐻‍❄️ | no | 1 | 40 |
| 5 | `.elf` | "🧝 小精灵" | 🧝 | **yes** | 1 | 52 |

`speedMap` is at `SnowScene+Buddies.swift:41-43`; actual spawn speed = `speedMap[kind] + rnd(-4, 5)` (line 44). `lovesDock` = `puppy || penguin || elf` (`SnowScene.swift:195`).

**Probabilities:** there is no random kind selection anywhere. The crew is an explicit per-kind count (`Cfg.buddyCounts`, 6 ints, each 0…3, default `[1,1,1,1,1,1]`). Migrating buddies keep their kind. The only random choice over kinds is nothing; `Int.random(in: 0...3)` at line 606 is the gift-prize style, not a kind.

**Maximum crew:** 3 per kind and `total < 14` enforced in `adjustBuddy` (`AppDelegate.swift:1719`).

### 1.2 Node tree and size (`SnowScene+Buddies.swift:135-141`)

```
root (SKNode)            position = (b.x, b.y) = the buddy's FEET point; zPosition = 9 (line 48)
 └─ scaler (SKNode)      setScale(1.24)  (line 138)
     └─ body (SKNode)    all parts; body.xScale/yScale/zRotation are animated (jelly, hop, lean)
         ├─ pawF (SKNode)  the animated limb ("front paw"/wing/hand); zPosition = 3
         └─ head (SKNode)  position given per kind; zPosition = 4
```

All drawing coordinates below are **body-local, before the ×1.24 scale**. So multiply by 1.24 for on-screen points. Drawn in profile facing **+x** (right). Facing left is `root.xScale = -1` (line 1560), a pure mirror — no separate left artwork. Total height ≈ 44 body-units (≈ 55 pt with scale): feet at y≈0, head centre ≈ y 24–29, hats to ≈ y 46.

Every part is an `SKShapeNode` with `fillColor = c`, `strokeColor = .clear`, positioned at `p`, z = `z` (helper `shape()`, line 143). `ellipseOf: CGSize(w,h)` is a filled ellipse centred at the position; `circleOfRadius: r` likewise; `rectOf: CGSize, cornerRadius:` is a rounded rect centred at the position. Positive `zRotation` = counter-clockwise.

### 1.3 Shared palette (line 152-156)

| name | RGB | alpha |
|---|---|---|
| `red` | (0.88, 0.16, 0.22) | 1 |
| `green` | (0.16, 0.62, 0.34) | 1 |
| `gold` | (0.98, 0.80, 0.26) | 1 |
| `dark` | white 0.12 (grey 0.12) | 1 |
| `cheek` | (1.00, 0.62, 0.70) | 0.74 |

Conventions used by every kind: eyes are `dark` circles r≈1.4–1.5; cheeks are `cheek` circles; the face is drawn **in three-quarter view toward +x** (eyes at x ≈ 0 and x ≈ +6, both in the right half of the head), so the buddy visibly "looks" the way it walks.

### 1.4 Puppy (lines 159-202) — `fur` white 0.98; `shade` (0.89,0.92,0.97); `earWarm` (0.93,0.81,0.68)

Painting order (z): 
1. **tail** node at (-11, 12), z −0.5; one ellipse 9×12 in `shade` at (-2, 5) rotated 0.45; animates forever `rotate 0.28 (0.18 s) → -0.22 (0.18 s)` (line 169) — a 0.36 s wag.
2. hind foot ellipse 8×5 `shade` at (-6, 3) z 0; front foot ellipse 8×5 `fur` at (6, 3) z 2.
3. body ellipse 22×17 `fur` at (-1, 10) z 1.
4. `pawF` at (7, 11) z 3: ellipse 8×5.5 `fur` at (3, -2) (the front paw).
5. scarf bar rounded-rect 17×5 r2.5 `red` at (2, 17) z 3.5; scarf tail rounded-rect 4.5×9 r2 `green` at (-4, 13) rotated 0.22, z 3.6.
6. `head` at (3, 24) z 4: ears ellipse 7.5×11 `earWarm` at (±10.5, 0) z −0.2 rotated `sx * -0.24`; head ellipse 22×19 `fur` z 0; cheeks r2.4 at (-3.5, -2.2) and (8.5, -2.2) z 1; eyes r1.5 `dark` at (0.2, 1.5), (6.8, 1.5) z 1.5; nose ellipse 3.4×2.4 `dark` at (4.0, -0.6) z 1.5.
7. hat cone `red` z 2 (path line 195-200): `move(-7,8) → quadCurve(to (-9,20), ctrl (-3,19)) → quadCurve(to (7,8), ctrl (3,16)) → close`. Brim rounded-rect 17×4.5 r2.2 `fur` at (0, 8) z 2.5; pompom circle r3.2 `fur` at (-9.5, 20) z 2.6.

### 1.5 Penguin (lines 204-238) — `navy` (0.14,0.21,0.36); `white` 0.99; `orange` (0.98,0.58,0.14)

1. feet ellipse 8×4 `orange` at (-4, 2) z 0 and (6, 2) z 2.
2. body ellipse 24×26 `navy` at (0, 15) z 1; belly ellipse 16×18 `white` at (2, 13) z 1.5.
3. `pawF` at (5, 15) z 3: wing ellipse 7×13 `navy` at (5, -2) rotated −0.35; animates forever `rotate 0.22 (0.28 s) → -0.14 (0.28 s)` (line 221) — a 0.56 s flap.
4. scarf bar 19×4.5 r2.2 `red` at (1, 22) z 3.4; scarf tail 4.5×8 r1.8 `gold` at (-4, 17) z 3.5.
5. `head` at (1, 29) z 4: head ellipse 20×18 `navy`; face patch ellipse 15×12 `white` at (2.5, -1.5) z 0.5; cheeks r2.1 at (-1.5,-2.5), (7.5,-2.5); eyes r1.4 at (0.5, 1.0), (6.5, 1.0) z 1.5; beak `orange` triangle `(5,-0.8) (11.5,-2.2) (5,-3.8)` z 2; earmuff circle r4.2 `red` at (-9, 1) z 2.2.

### 1.6 Reindeer (lines 240-271) — `caramel` (0.58,0.34,0.18); `cream` (0.93,0.82,0.66); `antler` (0.92,0.78,0.42)

1. tail circle r4.2 `cream` at (-11, 13) z −0.2; hooves ellipse 6×6.5 `dark` at (-6, 3) z 0 and (6, 3) z 2.
2. body ellipse 23×17 `caramel` at (-1, 11) z 1; belly ellipse 13×9 `cream` at (1, 9) z 1.3.
3. `pawF` at (7, 10) z 3: ellipse 6.5×5.5 `caramel` at (3, -2).
4. collar rounded-rect 15×4 r2 `green` at (2, 18) z 3.4; bell circle r3.0 `gold` at (7, 15.5) z 3.6.
5. `head` at (3, 25) z 4: antlers z −0.2 — per side `sx ∈ {-1, 1}`: stem rounded-rect 2.8×12 r1.4 `antler` at (sx·5, 12) rotated `sx·-0.25`; branch 2.2×6 r1.1 at (sx·7.5, 14) rotated `sx·-0.8`. Head ellipse 20×18 `caramel`; muzzle ellipse 12×9 `cream` at (5, -3) z 0.8; eyes r1.5 at (0.5, 2.0), (6.8, 2.0) z 1.5; **nose** circle r3.0 `red` at (9.5, -1.2) z 2.2.

### 1.7 Gingerbread (lines 273-309) — `cookie` (0.72,0.43,0.21); `icing` white 0.99

1. legs ellipse 8×7 `cookie` at (-5, 4) z 0 and (5, 4) z 2; body ellipse 21×19 `cookie` at (0, 12) z 1.
2. buttons circle r2.2 `red` at (2, 14) and `green` at (2, 8.5) z 2.2; bow tie ellipse 10×5 `green` at (2, 19) z 3.3 with knot circle r2.0 `red` z 3.4.
3. `pawF` at (8, 13) z 3: arm ellipse 8×5.5 `cookie` at (3, 0); cuff rounded-rect 2.2×5 r1 `icing` at (4.5, 0) z 1.
4. `head` at (1, 27) z 4: head ellipse 20×18 `cookie`; icing cap ellipse 14×5 `icing` at (0, 7.5) z 1; cheeks r2.1 at (-2.5,-2), (7.5,-2); eyes r1.5 `icing` at (0,1.5), (6,1.5) z 1.5 with pupils r0.8 `dark` at (0.4,1.5), (6.4,1.5) z 1.8; **smile stroke** `icing` lineWidth 1.6 round cap z 1.8: `move(0,-3.2) → quadCurve(to (6.5,-3.2), ctrl (3.2,-6.2))`.

### 1.8 Polar bear (lines 311-350) — `fur` (0.98,0.99,1.0); `shade` (0.85,0.91,0.97)

1. tail circle r4.5 `shade` at (-11, 12) z −0.4; hind foot ellipse 9×6.5 `shade` at (-6, 3.5) z 0; front foot ellipse 9×6.5 `fur` at (6, 3.5) z 2.
2. body ellipse 24×19 `fur` at (0, 11) z 1.
3. `pawF` at (8, 12) z 3: ellipse 8×6 `fur` at (3, -1).
4. scarf bar 19×5 r2.5 `red` at (1, 19) z 3.4; scarf tail 4.5×9 r2 `red` at (-4, 14) rotated 0.18 z 3.5.
5. `head` at (2, 26) z 4: ears circle r4.2 `fur` at (±8.5, 7.5) z −0.2 with inner circle r2.2 `shade` z −0.1; head ellipse 22×19 `fur`; muzzle ellipse 11×8 `shade` at (3.5, -2.2) z 0.6; cheeks r2.3 at (-3.2,-2), (8.5,-2); eyes r1.5 at (0.2,1.6), (6.8,1.6) z 1.5; nose ellipse 3.8×2.8 `dark` at (4.2, -0.8) z 1.6.
6. beanie `green` z 2 (line 344-348): `move(-7,7) → quadCurve(to (7,7), ctrl (0,19)) → close`; band rounded-rect 15×3.8 r1.8 `gold` at (0, 7.2) z 2.2; pompom circle r3.2 `fur` at (0, 15.5) z 2.4.

### 1.9 Elf (lines 352-403) — `skin` (0.99,0.85,0.74); `boots` (0.36,0.20,0.12)

1. boots ellipse 8×4.5 `boots` at (-4.5, 2.5) z 0 and (8.5×4.5) at (5.5, 2.5) z 2.
2. coat `green` trapezoid z 1 (line 359-365): `(-10,5) (-7,20) (7,20) (10,5)`.
3. belt rounded-rect 17×3.2 r1 `dark` at (0, 11) z 1.5; buckle rounded-rect 4.5×4.2 r0.8 `gold` at (1.5, 11) z 1.8; collar ellipse 18×6 `red` at (0, 19) z 2.2.
4. `pawF` at (7, 15) z 3: sleeve ellipse 7.5×4.5 `green` at (2, -1); mitten circle r2.6 `red` at (5.5, -1) z 0.5.
5. `head` at (0.5, 27) z 4: pointed ears `skin` triangles `(sx·7,-1) (sx·13.5,3) (sx·7,3.5)` z −0.2; head ellipse 18×16.5 `skin`; cheeks r2.0 at (-2.8,-2), (6.6,-2); eyes r1.4 at (-0.6,1.2), (5.0,1.2) z 1.5; smile stroke `dark` lineWidth 1.3 z 1.6: `move(0,-2.8) → quadCurve(to (5,-2.8), ctrl (2.5,-5.2))`.
6. hat `green` z 2 (line 395-400): `move(-8,6) → quadCurve(to (-10,19), ctrl (-2,18)) → quadCurve(to (8,6), ctrl (4,15)) → close`; brim rounded-rect 17×4 r2 `red` at (0, 6.5) z 2.4; bell circle r2.7 `gold` at (-10.5, 19) z 2.6.

**Not present in the source:** no leg nodes, no arm nodes other than `pawF`, no blink animation, no separate "sitting/sleeping" artwork. Locomotion is a whole-body hop (see §2).

---

## 2. Animation

### 2.1 Locomotion = whole-body hop (`SnowScene+Buddies.swift:1477-1481`)
```swift
let phaseShift = CGFloat(b.kind.rawValue) * 1.4
let danceMul: CGFloat = HolidayPlayer.shared.isPlaying ? 1.45 : (rushingToGift ? 1.55 : 1.0)
let hopFreq: CGFloat = rushingToGift ? 16.5 : 10.5
b.body.position.y = abs(sin(t * hopFreq + phaseShift)) * 3.0 * danceMul
b.body.zRotation = sin(t * hopFreq + phaseShift) * 0.05 * danceMul
```
- Phase is driven by the **scene clock `t`**, not by distance: frequency is fixed at **10.5 rad/s** (≈1.67 hops/s) regardless of `b.speed`; each kind gets a phase offset `kind × 1.4 rad` so the crew doesn't hop in lockstep.
- Hop amplitude 3 body-units (×1.24 = 3.7 pt on screen) × `danceMul`; body rocks ±0.05 rad.
- `danceMul` = 1.45 while the Christmas music player is playing (`Audio.swift:158`), 1.55 while rushing to a gift, else 1.0. Rushing also raises `hopFreq` to 16.5.
- `pawF` is **not** animated during the stroll — only by kind-specific loops (puppy tail 0.36 s cycle, penguin wing 0.56 s cycle) and by the explicit actions below.

### 2.2 Idle bob (`.idle`, lines 1503-1504)
`body.position.y = |sin(t·3.2 + kind)| × 1.0`, `body.zRotation = 0`. Slow breathing only.

### 2.3 Throw wind-up (`.throwBall`, lines 1512-1521)
`body.position.y = 0`. When the timer crosses **0.45 s** from above, `buddyTossSnowball` runs the arm animation (line 774-776): `pawF rotate → 0.9 rad in 0.09 s → −0.6 rad in 0.12 s → 0 in 0.12 s`.

### 2.4 Build-snowman bounce (`.buildSnowman`, line 1523)
`body.position.y = |sin(t·12)| × 2.5`. At timer crossing **0.4 s** the 3-ball snowman appears (line 1524-1552).

### 2.5 Jelly wobble (drag release / landings; lines 1028-1037)
When `jellyWobbleT > 0` and not dragged: `damp = jellyWobbleT/0.60; wob = sin(t·30)·0.18·damp; body.xScale = 1+wob; body.yScale = 1−wob·0.85`. Otherwise both scales are 1. `jellyWobbleT` is set to: 0.55 on landing (1178), 0.42 on ceiling bounce (1109), 0.48 on wall kick-off (1094), 0.55 on wall attach (989), 0.58 on throw (SnowScene.swift:824), 0.50 on grab (SnowScene.swift:682).

### 2.6 Reactions to clicks (`triggerBuddyReaction`, lines 493-531)
Tap = release with mouse moved < 8 pt and drag speed < 90 pt/s (SnowScene.swift:811).
- **Triple tap within 2 s** (`t − lastTapT < 2.0` increments `tapCount`; ≥3 fires, line 495-503): firework at (x, y+52); every peer with `vy ≤ 1` gets `vy = 240, falling = true`; every buddy gets a hearts burst. `tapCount` resets to 0.
- Otherwise `reactionIndex` cycles 0→1→2→0 (line 506):
  - **0** "big jump + 360° spin + hearts": `vy = 260` (if vy ≤ 1), `body.rotate(by: 2π, 0.46 s)` then `zRotation = 0`; hearts burst at (x, y+26).
  - **1** "squash bounce + snow spray": `body.scaleY 0.76 (0.08 s) → 1.12 (0.12 s) → 1.0 (0.08 s)`; white burst at (x, y+14); 8 clumps from (x±10, y+10) with vel (rnd(−110,110), rnd(90,190)), `discardOnLanding`.
  - **2** "hop and throw": `vy = 195`, throws a snowball toward `x + dir·rnd(130, 240)`, hearts at (x, y+28).

### 2.7 Not implemented (state plainly)
There is **no blinking, no looking around, no sitting, no sleeping, no waving, no legs** in the macOS source. "Waving" exists only as gift-celebration `pawF` rotation (line 629-632) and cannon loading (line 705).

### 2.8 Facing
`dir ∈ {−1, +1}`; `root.xScale = dir` every frame (line 1560) and after every direction change. Drawn art faces +x. `dir` flips on: reaching an edge (1475), end of idle with p = 0.5 (1507), velocity sign while airborne if |vx| > 25 and no parachute (1187-1190), and to face a tree/snowman/peer/gift/mouse/cannon target before each interaction.

---

## 3. Movement

### 3.1 What is "ground"
The walking surface is `buddySurfaceBounds(for:)` (lines 408-430), returning `(pile, minX, maxX, topY)`:

1. **Window pile** (`b.windowPile`, a buddy that landed on a window top): if the pile still exists and `width > 60` → `(wp, wp.minX+16, wp.minX+wp.width−16, wp.topY)`. Otherwise the pile reference is dropped and the buddy starts falling (409-415).
2. **Dock** (`prefersDock && dockPile.width > 60`): `(dock, dock.minX+18, dock.minX+dock.width−18, dock.topY)` (416-418). `dock.topY = dockRect.maxY + Cfg.dockTopOffset(−1)` (SnowScene.swift:1724) — i.e. the snow line on top of the Dock glass pill, not the screen bottom.
3. **Ground beside the Dock** (when a `dockRect` exists on this display): `safeSpan = min(148, W·0.14)`. Left side: `x ∈ [28, max(62, min(safeSpan, dockRect.minX − 24))]`. Right side: `x ∈ [min(W−62, max(W−safeSpan, dockRect.maxX+24)), max(lo+20, W−28)]` (419-427).
4. **Ground, no Dock on this display**: `x ∈ [40, max(60, W−40)]`, `topY = ground.topY` (429).

`ground.topY` is **0** (bottom edge of the screen): `resetGround()` builds `Pile(minX: 0, topY: 0, width: size.width, …)` (SnowScene.swift:346-349). So buddies stand with their feet at **y = 0** on the bottom edge of the display (on top of the snow pile's base line, not on the snow's surface height), on the Dock's snow line when on the Dock, or on a window's top edge. Each frame while walking, `b.y = surf.topY; b.x = clamp(b.x, surf.minX, surf.maxX)` (1195-1196).

### 3.2 Spawn placement (`spawnSingleBuddy`, lines 22-60)
- `dockTop = dockPile?.topY ?? 0`, `dockL = dockPile?.minX ?? W·0.24`, `dockW = dockPile?.width ?? W·0.52` (23-25).
- `side = −1` for puppy, reindeer, and even-`nth` polar bears; `+1` otherwise (27).
- Dock lovers: `baseFrac = puppy 0.20 / elf 0.50 / penguin(and others) 0.80`; `jitter = nth·(penguin ? −0.10 : 0.10) + (animatePop ? rnd(−0.06, 0.06) : 0)`; `frac = clamp(baseFrac+jitter, 0.08, 0.92)`; `x = dockL + dockW·frac; y = dockTop` (33-37). *Note:* this uses the display's own `dockPile`, so on a display without a Dock the "dock lovers" spawn at y = 0 on a virtual strip `x ∈ [0.24W, 0.76W]` — but `settleCrew` puts all dock lovers on the Dock display only (§5).
- Others: `offset = nth·34 + (animatePop ? rnd(0, 22) : 0)`; `x = side<0 ? min(0.42W, 68+offset) : max(0.58W, W−68−offset)`; `y = 0` (39-40).
- `dir`: `nth` even → `−side`; odd → `side` (45).
- Timers at birth (`SnowScene.swift:269-273`, `offset = rnd(0, 2.8)`): `timer = 1.6+offset`, `snowmanCooldown = 5+4·offset`, `treeCooldown = 2+offset`, `snowmanInteractCooldown = 3+offset`, `peerCooldown = 5+offset`; fixed: `wallCooldown = 6`, `ladderCooldown = 2`, `cannonCooldown = 11`, `lastThrowT = −10`, `migrateCooldown = 0`, `action = .stroll`.
- Pop-in when `animatePop` (55-58): `root.scale 0.1 → 1.18 (0.16 s) → 1.0 (0.12 s)` + hearts burst at (x, y+26).

### 3.3 Behaviour state machine (`BuddyAction`, lines 1426-1558)
All timers tick every frame by `dt` (1227-1235). `timer` only counts down while on a surface (not falling/dragging/on wall/on ladder).

| State | Motion | Body | Exit |
|---|---|---|---|
| `.stroll` | `x += dir·speed·dt` (speed = `max(92, speed·1.9)` when rushing to a gift) | hop (§2.1) | On `timer ≤ 0`, roll `r ∈ [0,1)`: `r < 0.30 && snowballsEnabled` → `.throwBall`, timer **0.8**; else `r < 0.44 && snowballsEnabled && snowmanCooldown ≤ 0` → `.buildSnowman`, timer **1.0**, `snowmanCooldown = 34`; else `.idle`, timer `rnd(1.0, 2.2)` (1489-1501). Without snowballs both branches fall through to idle. |
| `.idle` | none | bob | On `timer ≤ 0`: with p = 0.5 `dir = −dir`; → `.stroll`, `speed = rnd(36, 58)`, timer `rnd(2.5, 5.5)` (1506-1510) |
| `.throwBall` | none | flat | At timer crossing 0.45: toss toward `x + dir·rnd(100, 210)`; on `timer ≤ 0` → `.stroll`, timer `rnd(2.5, 4.5)` |
| `.buildSnowman` | none | bounce | At timer crossing 0.4: build snowman (below); on `timer ≤ 0` → `.stroll`, timer `rnd(3.0, 5.5)` |

So the walk/idle cycle is a simple timer chain: stroll 2.5–5.5 s → (30 % throw 0.8 s | 14 % build 1.0 s | else idle 1.0–2.2 s) → stroll…, with a fresh random speed 36–58 pt/s after each idle.

### 3.4 Turning at edges (lines 1430-1476)
When `x ≤ surf.minX` or `x ≥ surf.maxX`: clamp `x` to the edge, then in priority order:
1. **Wall climb** (only if not rushing, not on Dock, not on a window, `wallCooldown ≤ 0`, the edge is the real screen edge: `x ≤ 34` or `x ≥ W−34`, and `random() < 0.45`): `y = 84`, `attachBuddyToWall(side)`, `wallClimbDir = 1` (1436-1442).
2. **Ladder** (not rushing, `ladderCooldown ≤ 0`, `dockPile` exists with `topY > 24`):
   - climbing **down** from the Dock: `prefersDock && random() < 0.78` → from `(hitLeft ? dock.minX+12 : dock.minX+dock.width−12, dock.topY)` to `(hitLeft ? max(24, dock.minX−28) : min(W−24, dock.minX+dock.width+28), 2)`; target `prefersDock = false` (1446-1459).
   - climbing **up**: `!prefersDock && ((groundSide<0 && !hitLeft) || (groundSide>0 && hitLeft)) && random() < 0.78` → from `(max(24, dock.minX−28) | min(W−24, dock.maxX+28), 2)` to `(dock.minX+12 | dock.minX+dock.width−12, dock.topY)`; target `prefersDock = true` (1447, 1460-1472).
3. Otherwise `dir = hitLeft ? +1 : −1` (1475).

Before any of this, each frame, the coordinator is asked whether the buddy may **walk across to a neighbouring display** (lines 1238-1243; §6.3).

### 3.5 Ladder traversal (lines 1040-1070)
`ladderProgress += dt / 1.35` → the climb takes **1.35 s** regardless of length. Position lerps start→end; `dir` = sign(end.x − start.x); `body.position.y = |sin(p·7π)|·3.5`; `body.zRotation = sin(p·7π)·0.08`; `pawF.zRotation = sin(p·10π)·0.35`. On completion: `prefersDock = ladderTargetPrefersDock`; if no longer on the Dock, `groundSide = (x < W/2) ? −1 : 1`; `ladderCooldown = rnd(6, 11)`; white burst at (x, y+22); ladder node fades out 0.25 s.

### 3.6 Wall cling (lines 1071-1097, attach at 974-991)
`attachBuddyToWall(b, side)`: parachute removed, ladder dropped, `wallSide = side`, `x = side<0 ? 2 : W−2`, `y = clamp(y, 90, H−95)`, `dir = side<0 ? +1 : −1`, `body.zRotation = −π/2` (feet against the wall), `wallTimer = rnd(5.5, 9.5)`, `wallClimbDir = ±1`, `jellyWobbleT = 0.55`, hearts burst at (side<0 ? 16 : W−16, y).
While clinging: `y += wallClimbDir·20·dt`, reversing at `y ≤ 90` / `y ≥ H−95`; `body.position.y = |sin(t·7.5)|·2`; `pawF.zRotation = sin(t·10)·0.45`. When `wallTimer ≤ 0`: `wallSide = 0`, `body.zRotation = 0`, `x += pushDir·14`, `vx = pushDir·rnd(105, 175)`, `vy = rnd(115, 190)`, `falling = true`, `wallCooldown = rnd(14, 24)`, `jellyWobbleT = 0.48` — a jump back into the room, then normal falling/landing.

### 3.7 Gravity and y
Buddies have **no vertical physics while walking**: `y` is pinned to `surf.topY`. Gravity acts only while `falling` (§4.4): `vy −= Cfg.gravity·dt` with **`Cfg.gravity = 900 pt/s²`** (`ConfigAndStats.swift:15`), unless the parachute is open.

### 3.8 Snow kicked up while walking (lines 1483-1486)
If the surface pile has snow `h[col] > 4` and `Int(t·60) % 16 == 0` (i.e. every 16 frames): one clump at `(x − dir·6, y+3)` with vel `(−dir·rnd(20,45), rnd(30,65))`, discarded on landing.

---

## 4. Pick up and throw

### 4.1 Hit test (`buddyAt`, lines 432-441)
```swift
guard Cfg.dockBuddyEnabled else { return nil }
for b in buddies.reversed() where !b.root.isHidden {
    let cx = b.wallSide != 0 ? (b.wallSide < 0 ? b.x + 22 : b.x - 22) : b.x
    let cy = b.wallSide != 0 ? b.y : (b.y + 22)
    if dx*dx + dy*dy <= 34*34 { return b }   // dx = m.x - cx, dy = m.y - cy
}
```
- Hit circle **radius 34 pt**, centred 22 pt above the feet (or 22 pt inward from the wall when clinging). Later-spawned buddies win ties (`reversed()`). Hidden buddies (fullscreen) are never hit.
- The overlay normally passes clicks through; it captures the mouse only when the pointer is over a buddy/ball/gift/tree or while dragging one, and not over the settings panel (`updateMouseCapture`, SnowScene.swift:627-645).

### 4.2 Grab (`mouseDown`, SnowScene.swift:671-688)
Parachute removed (instant), ladder dropped, `ladderProgress = −1`, `wallSide = 0`, `windowPile = nil`, `falling = false`, `vx = vy = 0`, `jellyWobbleT = 0.50`, `draggedBuddy = buddy`, `buddyDownPos = m`, `buddyDragTarget = m`, `buddyDragVel = 0`, `buddyDragOffset = (buddy.x − m.x, buddy.y − m.y)` — the grab point is preserved.

### 4.3 While dragged (lines 1002-1027)
```swift
let target = CGPoint(x: buddyDragTarget.x + buddyDragOffset.x, y: buddyDragTarget.y + buddyDragOffset.y)
if dt > 0 {
    let v = CGVector(dx: (target.x - b.x) / dt, dy: (target.y - b.y) / dt)
    let blend = 1 - pow(0.72, dt * 60)
    buddyDragVel = EMA(v, buddyDragVel, blend)          // per-frame instantaneous velocity, smoothed
}
b.x = target.x; b.y = target.y; b.root.position = target
let spd = hypot(buddyDragVel.dx, buddyDragVel.dy)
let stretch = min(0.30, spd / 1500.0)
let wob = sin(t * 26) * 0.11 * min(1, b.jellyWobbleT * 2.2 + stretch * 2.5)
let sx = (|vx| > |vy| ? 1 + stretch : 1 - stretch*0.6) + wob
let sy = 1.0 / max(0.74, min(1.36, sx))     // volume-preserving
b.body.xScale = sx; b.body.yScale = sy
b.body.zRotation = clamp(-buddyDragVel.dx * 0.00055, -0.40, 0.40)
b.pawF.zRotation = sin(t * 16) * 0.42
```
- Position follows the pointer **exactly** (no positional lag); the offset is kept.
- Velocity estimate: instantaneous `(target − b.x)/dt` each frame, exponentially smoothed with time-constant `1 − 0.72^(60·dt)` (≈ 28 % new sample per 60 Hz frame). **No sample window** — a single EMA.
- Stretch along the dominant axis up to 30 % at 1500 pt/s, counter-scaled on the other axis (clamped 0.74…1.36), a 26 Hz wobble overlay, lean ±0.40 rad from horizontal velocity (`−vx·0.00055`), paw flutters at 16 Hz ±0.42 rad.
- `mouseDragged` only records `buddyDragTarget = m` (SnowScene.swift:739-743).

### 4.4 Release (`mouseUp`, SnowScene.swift:806-825)
```swift
draggedBuddy = nil; buddy.body.zRotation = 0
let speed = hypot(buddyDragVel.dx, buddyDragVel.dy)
if hypot(m.x - buddyDownPos.x, m.y - buddyDownPos.y) < 8 && speed < 90 {
    buddy.y = buddySurfaceBounds(for: buddy).topY
    triggerBuddyReaction(buddy)                       // (a) tap
} else if (buddy.x <= 68 || buddy.x >= size.width - 68) && buddy.y > 60 {
    attachBuddyToWall(buddy, side: buddy.x < size.width * 0.5 ? -1 : 1)   // (b) stick to wall
} else {
    buddy.prefersDock = false; buddy.windowPile = nil; buddy.falling = true
    buddy.vx = max(-950, min(950, buddyDragVel.dx * 0.62))
    buddy.vy = max(-550, min(880, buddyDragVel.dy * 0.62))
    buddy.jellyWobbleT = 0.58                         // (c) thrown
}
```
- (a) **Tap**: moved < 8 pt and speed < 90 pt/s → snap to surface, reaction (§2.6).
- (b) **Wall**: released within 68 pt of a side edge and above y 60 → sticks to that wall.
- (c) **Throw**: velocity = 62 % of the smoothed drag velocity, clamped `vx ∈ [−950, 950]`, `vy ∈ [−550, 880]` pt/s. Dock/window affinity is cleared.

### 4.5 Flight physics (lines 1100-1191)
```swift
let prevY = b.y
b.x += b.vx * dt
b.vx *= pow(0.985, dt * 60)                                   // horizontal drag: ×0.985 per frame@60Hz
if b.y > size.height - 52 && b.vy > 0 {                        // ceiling
    b.y = size.height - 52; b.vy = -b.vy * 0.45; b.jellyWobbleT = 0.42
}
if b.y > 75 && ((b.x <= 18 && b.vx < -35) || (b.x >= size.width - 18 && b.vx > 35)) {
    attachBuddyToWall(b, side: b.x < size.width * 0.5 ? -1 : 1)   // sticks to the wall
    ...continue
}
if b.x < 16 { b.x = 16; b.vx = abs(b.vx) * 0.45 }
else if b.x > size.width - 16 { b.x = size.width - 16; b.vx = -abs(b.vx) * 0.45 }
if !b.hasParachute && b.vy < -75 && b.y > surf.topY + 150 {    // auto-open parachute
    b.hasParachute = true; ... makeParachuteNode()
}
if b.hasParachute {
    let targetVy: CGFloat = -72
    b.vy += (targetVy - b.vy) * min(1, dt * 6.5)
    b.vx += (Cfg.windBias * 44 - b.vx * 0.85) * dt
    let sway = sin(t * 3.1 + CGFloat(b.kind.rawValue)) * 0.14
    b.body.zRotation = sway; b.parachuteNode?.zRotation = sway * 0.55
} else {
    b.vy -= Cfg.gravity * dt
    b.body.zRotation = max(-0.36, min(0.36, -b.vx * 0.00085))
}
b.y += b.vy * dt
```
- **Gravity** 900 pt/s²; **horizontal drag** factor `0.985^(60·dt)`; **air lean** `clamp(−vx·0.00085, ±0.36)` rad (no tumbling).
- **Ceiling** at `y = H − 52`: restitution 0.45 on vy.
- **Side walls**: if moving into the wall at > 35 pt/s and `y > 75` → sticks to the wall (§3.6). Otherwise clamped at x = 16 / W − 16 and vx reversed × 0.45. Nothing ever leaves through a side or the top — **buddies cannot be thrown off the display** by the user; cross-display moves only happen via migration (§6).
- **Parachute auto-opens** when falling faster than 75 pt/s and more than 150 pt above the landing surface; descent eases toward **−72 pt/s** (rate `dt·6.5`), horizontal drifts toward `windBias·44` pt/s (`windBias ∈ [−1, 1]`, the "风力风向" slider), body sways `sin(t·3.1 + kind)·0.14` rad, canopy sways ×0.55.
- **Facing** follows `vx` when |vx| > 25 and no parachute.

**Landing test** (lines 1144-1171, only while `vy < 0`), priority: Dock → window tops → ground:
- Dock: `dockPile` exists, `x ∈ [dock.minX+12, dock.minX+dock.width−12]`, and the feet crossed `dock.topY` this frame (`prevY ≥ topY − 4 && y ≤ topY`) → `prefersDock = true`, `windowPile = nil`, land at `dock.topY`.
- Windows: iterate `order` (front to back); `wp.width > 60`, `x ∈ [wp.minX+16, wp.minX+wp.width−16]`, the column under x is not occluded (`!wp.occ[col]`), same crossing test → `prefersDock = false`, `windowPile = wp`.
- Ground: `y ≤ ground.topY (0)` → `prefersDock = false`, `windowPile = nil`, `groundSide = (x < W/2) ? −1 : 1`.
- **No bounce on landing**: `y = landedY; vx = vy = 0; falling = false; body.zRotation = 0; jellyWobbleT = 0.55; removeParachute(floatAway: true)` (1172-1179). Safety net: `y < −40` → teleport to `surf.topY`, stop, parachute removed instantly (1180-1186).
- There is no friction phase: horizontal velocity is zeroed on landing.

### 4.6 Parachute removal (lines 954-972)
`floatAway: true` → the canopy is re-parented into `world` at its world position, z 11, and animates 0.45 s: move `(windBias·28 + rnd(−14,14), +24)`, fade out, scale to 0.65, then removed. `false` → removed instantly. In both cases `hasParachute = false`.

### 4.7 Limits
- Grab/throw requires `Cfg.dockBuddyEnabled` (hit test).
- Cannot be grabbed while the scene is under a fullscreen app (buddies hidden, window ignores mouse, SnowScene.swift:499-554).
- While dragged, the buddy is excluded from migration (`travellers` filter, MultiDisplay.swift:814) and all other buddy logic (`continue` at 1026).

---

## 5. The crew (one crew for the whole computer)

### 5.1 Settings
| Setting | Panel text | Range | Default | Persisted key | Type |
|---|---|---|---|---|---|
| Crew switch | toggle in the "🐾 圣诞伙伴团（N位）" row (`AppDelegate.swift:900-911`), sub-hint "点 −/+ 选留加，拖拽甩飞开伞/吸侧壁" | on/off | **on** | `wic_dock_buddy_enabled` | Bool |
| Per-kind count | 6 `BuddyStepperChip`s in 2 rows: [🐶 🐧 🦌] / [🧁 🐻‍❄️ 🧝] (`AppDelegate.swift:925-942`, `PanelUI.swift:751-846`) | each **0…3**, total **< 14** | `[1,1,1,1,1,1]` | `wic_buddy_counts` | `[Int]` of 6, order 0小狗 1企鹅 2麋鹿 3姜饼人 4北极熊 5小精灵 |

Chip behaviour (`PanelUI.swift:834-843`): click x < 30 % width → `onDelta(−1)`; x > 70 % → `onDelta(+1)`; middle → `onDelta(count > 0 ? −count : 1)` (removes all of that kind, or re-adds one when at 0). Middle label is "emoji+count" (alpha 1) or the emoji alone (alpha 0.45) when count is 0.

Persistence (`MultiDisplay.swift:102-106, 126-160`): `dockBuddyEnabled` defaults to `true` when missing; `buddyCounts` getter returns `[1,1,1,1,1,1]` unless the saved value is an `[Int]` of length 6, and clamps each to 0…3. `Persisted.loadCrew()` is called once at launch (`main.swift:6`) to copy these into `Cfg.dockBuddyEnabled`, `Cfg.buddyCounts`, `Cfg.buddyVisitingEnabled`, `Cfg.buddyVisitFrequency` (`MultiDisplay.swift:155-160`). In-memory defaults: `ConfigAndStats.swift:41,44-46`.

There are **no per-display counts** persisted; the split is always recomputed.

### 5.2 Split per display (`crewShares`, `crewTargets`; MultiDisplay.swift:993-1017)
```swift
// crewShares
let areas = scenes.map { max(1, $0.display.frame.width * $0.display.frame.height) }
return areas.map { $0 / total }                         // share_i = area_i / Σarea   (frame = full display, points)

// crewTargets(kind, total)
guard total > 0 else { return zeros }
if kind.lovesDock, let dock = scenes.firstIndex(where: { $0.hostsDock }) {
    return scenes.indices.map { $0 == dock ? total : 0 }   // ALL dock lovers go to the Dock display
}
let quotas = shares.map { CGFloat(total) * $0 }
var result = quotas.map { Int($0.rounded(.down)) }         // floor
let left = total - result.sum
let byRemainder = quotas.indices.sorted { a, b in          // largest remainder; ties → larger share (display)
    let ra = quotas[a] - CGFloat(result[a]), rb = quotas[b] - CGFloat(result[b])
    return ra != rb ? ra > rb : shares[b] < shares[a] }
for i in byRemainder.prefix(left) { result[i] += 1 }
```
- **Dock lovers (puppy, penguin, elf)**: all `total` of the kind sit on the display whose scene has `hostsDock == true` (the first in `NSScreen.screens` order — main first). If no scene hosts the Dock, they fall through to the area rule.
- **Others (reindeer, gingerbread, polar bear)**: largest-remainder apportionment by display area (`frame.width × frame.height`). Example: 3 reindeer, displays 60 %/40 % → quotas 1.8/1.2 → floors 1/1 → the leftover goes to display 0 (remainder 0.8 > 0.2) → 2/1.
- **Minimum per display: 0**. There is no guaranteed minimum; only the tie rule ("three buddies on two displays never end up three-and-none") in the doc comment (MultiDisplay.swift:998-1001) — in practice with `total ≤ 3` and largest remainders, 3 is split ≥1 on each of 2 displays only when remainders allow.
- Only **selected, attached** displays have scenes, so deselected displays get nothing.

### 5.3 When the split is (re)computed
`settleCrew(reason:)` (MultiDisplay.swift:930-959) is called from:
1. **Start-up**: `settleCrewIfNeeded()` from every scene's `stepBuddies` (line 994) — `guard dockKnown || now − startedAt > 1.0` (921). I.e. the crew is placed on the first frame after the coordinator's first Dock poll answer arrives, or **1.0 s after coordinator init at the latest** (in case the Dock query never returns). `dockKnown` becomes `true` in `pollDock`'s completion (1204), which then also calls `settleCrewIfNeeded()` directly (1205).
2. **Overlays changed** (display selection toggled, screen plugged/unplugged/re-arranged): `reconcileOverlays` → `if crewSettled, before != after { settleCrew(reason:) }` (1125). Screen-parameter notifications are debounced by 0.25 s (`scheduleRebuild`, 1086-1094).
3. **Dock moved to another display**: `applyDockFrame` detects `hostsDock` flip → `coordinator?.dockMovedToAnotherDisplay()` (SnowScene.swift:1602) → `dispatch_async { settleCrew("the Dock moved") }` (MultiDisplay.swift:986-990).
4. **Crew switch** (`setDockBuddyEnabled`, AppDelegate.swift:1744-1753).

The "home" display for dock lovers is determined by `dockHost(for:attached:)` (MultiDisplay.swift:1210-1231): (a) the measured Dock rect's display with the largest overlap if Accessibility/CoreDock gave a frame; else (b) the first display whose `visibleFrame` leaves > 20 pt at the bottom; else (c) > 20 pt at a side; else (d) **the main display is assumed**. Each scene's `hostsDock` is set to that (`applyDockFrame`, SnowScene.swift:1599-1603). Initially `hostsDock = display.isMain` (SnowScene.swift:28).

### 5.4 How the crew is applied (diff only)
`settleCrew`: `crewSettled = true`; pad `Cfg.buddyCounts` to 6 with 1s; if the switch is off → `removeAllBuddies()` on every scene and return. Else, **per kind**: compute `targets[i]` and `counts[i]`; repeatedly pick the display furthest above target (`furthest(…, over: true)`), remove its **last** buddy of that kind with the shrink-and-fade animation, until none is over; then repeatedly pick the display furthest below target and `spawnSingleBuddy(kind, nth: counts[i], animatePop: true)`. Buddies already on the right display are untouched. `furthest` = argmax of `|counts − targets|` on the requested side (ties → the later index, since `max(by:)` with `da < db` keeps the last maximal element — MultiDisplay.swift:1021-1026).

`adjustCrew(kind:by:)` (968-982) does the same for a single ±1: `−1` → remove from the display furthest above target (last buddy of the kind, animated); `+1` → spawn on the display furthest below target. Returns false if nothing could be done.

### 5.5 Setting changes (`AppDelegate.swift:1703-1753`)
- `adjustBuddy(kind, +1)`: refuse if `count == 3` or `total == 14`; else increment, and if the switch is on call `adjustCrew(+1)` — if that fails, roll the count back. If the switch is off, **turn the whole crew on** instead (`setDockBuddyEnabled(true)`).
- `adjustBuddy(kind, −1)` (delta −1, or `−count` from the middle click): decrement (one step or all), call `adjustCrew(−1)` per step; when the total reaches 0, switch the crew **off**.
- `setDockBuddyEnabled(on)`: if turning on and total is 0 → reset `buddyCounts` to `[1×6]`; `snow.settleCrew("the crew's switch")`; persist both keys.
- Header text `"🐾 圣诞伙伴团（\(sum)位）"`; `Persisted.buddyCounts` is written after every change.

Removal animation (`removeSingleBuddy(animated: true)`, lines 63-82): white burst at (x, y+22); `root` group `scale → 0.08 (0.22 s)` + `fadeOut 0.22 s`, then removed. `animated: false` (migration): removed instantly.

### 5.6 Test hooks (not user-facing)
`SNOWTALE_TEST_COMMAND_FILE` commands `crew=<kind>:<count>,…` (kind 0…5, count 0…3), `autovisit=on|off`, `visit` (MultiDisplay.swift:219-250, AppDelegate.swift:2158-2171). Any `SNOWTALE_TEST_*` run forces the crew to on, `[1×6]`, visiting on, pace 1 and keeps settings in memory only (MultiDisplay.swift:161-178). `SNOWTALE_TEST_FAST_MIGRATE=1` → visit pace `(2...4, 4...7)` s.

---

## 6. Migration ("串门")

### 6.1 Settings
| Control | Values | Persisted |
|---|---|---|
| "🪂 自动串门" pills **关 / 少 / 中 / 多** (`AppDelegate.swift:1000-1015`) | index 0 → visiting **off**; 1 → on, pace **0 (少)**; 2 → on, pace **1 (中)**; 3 → on, pace **2 (多)** (`selectVisitMode`, 1759-1767) | `wic_buddy_visiting_enabled` (Bool, default **true**), `wic_buddy_visit_frequency` (Int 0/1/2, default **1**; anything else reads as 1) |
| "🪂 来一次串门" button (tooltip "马上让一位伙伴打降落伞去别的显示器") | one parachute visit now, **works even when 自动串门 is off** | — |

Tooltips of the pills: "伙伴各自留在自己的显示器上" / "伙伴偶尔自己走到别的显示器" / "伙伴隔一阵就自己去别的显示器转一圈" / "伙伴经常在显示器之间串门". The whole 显示器 card (display switches + visiting rows) is hidden when fewer than 2 displays are attached (`displayCard?.isHidden = displays.count < 2`, AppDelegate.swift:2013). It is a panel button, **not a status-bar menu item** (no buddy entries exist in the status menu).

**Pace → intervals** (`visitPace`, MultiDisplay.swift:765-772; uniform random in seconds):

| Pace | Before the first visit from a display | Between later visits from the same display |
|---|---|---|
| 0 少 | 150…240 s | 240…420 s |
| 1 中 (default) | 45…80 s | 100…200 s |
| 2 多 | 18…36 s | 36…80 s |
| test fast | 2…4 s | 4…7 s |

Switching the pill (`visitPaceChanged`, 777-779) clears all pending deadlines so each display draws a fresh first-visit interval.

### 6.2 Which displays are visitable
- `otherScenes` = other scenes that are not paused (`!isPaused && view?.isPaused == false`) (731-733).
- `visitableScenes` = `otherScenes` minus those with `hasFullscreenApp` (738-740): "Nothing strolls over a fullscreen app… such displays are simply not visited." Note this applies whether or not "全屏上方下雪" is on — a display with a fullscreen app is never a target.

### 6.3 Walk-across (strolling over a shared edge) — `buddy(_:of:reachedEdgeAtX:)`, MultiDisplay.swift:828-860
Called every frame for ground buddies (not falling, `wallSide == 0`, not on a ladder, `windowPile == nil`, `!prefersDock`, `migrateCooldown ≤ 0`; SnowScene+Buddies.swift:1238-1243):
```swift
guard Cfg.buddyVisitingEnabled, buddy.migrateCooldown <= 0 else { return false }
if x <= 44 { hitLeft = true } else if x >= W - 44 { hitLeft = false } else { return false }
guard let neighbor = horizontalNeighbor(of: scene, side: hitLeft ? -1 : 1),
      !neighbor.scene.hasFullscreenApp,
      Double.random(in: 0...1) < 0.72 else { return false }     // buddyWalkAcrossChance
let mapped = mapAcrossOverlap(fromY: buddy.y, in: scene, to: target, overlap: neighbor)
let enteringFromLeftEdgeOfTarget = side > 0
let entryX = enteringFromLeftEdgeOfTarget ? 16 : target.size.width - 16
removeBuddyForMigration(buddy, from: scene)                    // instant
target.spawnMigratedBuddy(kind:…, enteringX: entryX, groundY: mapped.y, dir: buddy.dir, throughLeftEdge: …)
return true
```
- **Walkable neighbour** (`horizontalNeighbor`, 714-726): the other scene's frame whose edge touches within **3 pt** (`|a.minX − b.maxX| ≤ 3` for the left side, `|a.maxX − b.minX| ≤ 3` for the right) **and** whose y-span overlaps this display's by ≥ **80 pt**. First match in scene order wins.
- **Crossing probability 0.72** per arrival at the edge (per frame while pressed against it, so effectively it crosses almost immediately when allowed); with visiting off the edge behaves as if nothing bordered it (turn/ladder/wall).
- **y mapping** (`mapAcrossOverlap`, 745-754): `frac = (globalY − overlapMinY)/span` (0.5 if span ≤ 1); `localY = (overlapMinY in target) + frac·span`, clamped to `[2, targetH − 120]`.
- Entry x = 16 pt inside the target's edge; the buddy keeps `dir` so the stroll continues; `migrateCooldown = rnd(12, 22)` s after any migration (Buddies.swift:95, 125).
- `spawnMigratedBuddy` (lines 86-107): spawns with `animatePop: false`, sets `prefersDock = false`, `windowPile = nil`, `groundSide = (x < W/2) ? −1 : 1`; if the mapped y is more than 34 pt above the target's ground, `falling = true, vy = −30` (drops the rest), else snaps to `max(groundTop, y)`; `root.xScale = dir`; hearts burst at (x, y+22).

### 6.4 Parachute visit (automatic) — `maybeSendBuddyVisiting(from:)`, MultiDisplay.swift:785-806
Called every frame from every scene's `stepBuddies` (Buddies.swift:996). Per-display deadline dictionary `nextParachuteVisitAt[displayID]`:
1. If visiting is off → return (deadlines untouched).
2. If no visitable display → return (no deadline is created, so a display with a fullscreen neighbour does not "bank" a visit).
3. If no deadline exists → set `now + rnd(pace.first)` and return (never fires on the frame it's created).
4. If `now < deadline` → return.
5. **Target rule (crowded → less crowded)**: `fewer = visitable displays with buddies.count < this display's buddies.count`. `targets = fewer.isEmpty && all visitable have exactly the same count ? all visitable : fewer`. If `targets` is empty (every other display has *more* buddies) the visit is **deferred** — the deadline stays in the past and it retries every frame until the counts change.
6. Pick a random target and a random `travellers(from:, ignoreCooldown: false)`; if no traveller → return (deferred the same way). Else set the next deadline `now + rnd(pace.then)` and `parachute(buddy, from, to)`.

**Travellers** (812-818): buddies that are not falling, not dragged, `wallSide == 0`, and (unless `ignoreCooldown`) `migrateCooldown ≤ 0`. Ground strollers (`!prefersDock && windowPile == nil && ladderProgress < 0`) are preferred; a buddy resting on a Dock or window pile is only called when nobody is strolling. *Note:* a buddy currently on a ladder can still be chosen (not filtered out).

**`parachute(buddy, from, to)`** (821-826): `margin = 70`; `x = targetW > 180 ? rnd(70, targetW − 70) : targetW·0.5`; remove from the source instantly; `target.spawnParachutingBuddy(kind, x)`.

**`spawnParachutingBuddy`** (Buddies.swift:115-133): spawns with `animatePop: false`; `y = H − 56`, `vy = −35`, `falling = true`, `hasParachute = true`, `prefersDock = false`, `windowPile = nil`, `groundSide` by x, `migrateCooldown = rnd(12, 22)`; a `makeParachuteNode()` is added to `root`; hearts burst at (x, y − 10). From then on the normal falling code applies: descent eases to −72 pt/s with wind drift and sway (§4.5), lands on Dock / window top / ground by the standard rules, the canopy floats away on landing, and the buddy resumes its stroll state machine (`action` stays whatever it was — `.stroll` with `timer` 1.6–4.4 s for a fresh spawn).

### 6.5 "来一次串门" now — `sendBuddyVisitingNow()`, MultiDisplay.swift:878-896
- `here` = the scene whose display frame contains the current mouse position (the panel was just clicked there).
- Two passes over `ignoreCooldown ∈ [false, true]`: candidates = all `(scene, traveller)` pairs across **all** scenes, shuffled. For each candidate, first try a target `here` (`ontoHere = true`), else any random visitable display (`ontoHere = false`). The first successful pair fires a parachute visit and returns `BuddyVisit(kind, from, to)`.
- **Does not check `Cfg.buddyVisitingEnabled`** — the button works with 自动串门 off (only the `visit` *test command* refuses when off, 899-903).
- Button feedback (`visitNow`, AppDelegate.swift:1776-1790): title becomes `"<kind title> 打伞飞往 <target displayName>"`, or "别的显示器正被全屏应用占着" if fewer than 2 scenes are free of fullscreen apps, or "这会儿没有能出发的伙伴，稍后再点"; reverts to "🪂 来一次串门" after **7 s**. `displayName` = `"<name>（主显示器）"` for the main display (MultiDisplay.swift:353).

### 6.6 Single display / fullscreen / display changes
- **Single display**: `visitableScenes` is empty → no automatic visits, no walk-across (no neighbour), button reports "别的显示器正被全屏应用占着" (since fewer than 2 non-fullscreen scenes), and the whole card is hidden anyway.
- **Fullscreen app on a display**: that display is neither a source for the timer (its scene doesn't run `stepBuddies`: `if !hasFullscreenApp { stepBuddies(dt) }`, SnowScene.swift:589-591) nor a target (visitable filter); walk-across also refuses (`!neighbor.scene.hasFullscreenApp`).
- **Displays change**: `settleCrew` re-splits the crew (§5.3); `nextParachuteVisitAt` keeps stale entries for gone displays but they are keyed by display ID and simply never consulted again; a new display gets a fresh first-visit interval on its first `stepBuddies` frame.
- **Paused (⏸ 暂停)**: paused scenes are excluded from `otherScenes`, and a paused scene's `stepBuddies` doesn't run.

### 6.7 Parachute drawing (`makeParachuteNode`, lines 897-952) — in `root` space (so ×1.24 as the body), zPosition −0.3 (behind the buddy)
Colours: `red` (0.88, 0.16, 0.22, α 0.96), `cream` (0.98, 0.96, 0.92, α 0.96), `gold` (0.98, 0.82, 0.30, α 1).
- **Cords**: 4 lines from `(0, 18)` (shoulder) to `(cx, 38)` for `cx ∈ {−19, −7.5, 7.5, 19}`; stroke white 0.96 α 0.72, width 1.0.
- **Canopy** z 0.5, fill `red`, stroke `gold` width 1.2:
  `move(−22,38) → quadCurve(to (22,38), ctrl (0,66))` (outer dome, apex ≈ y 52) then back along a scalloped bottom edge with 4 arcs, each with control point 3 units above the chord: `22,38 → 11,38 (ctrl 16.5,41) → 0,38 (ctrl 5.5,41) → −11,38 (ctrl −5.5,41) → −22,38 (ctrl −16.5,41)`, close.
- **Cream stripe** z 0.8: `move(−8.5, 38.5) → quadCurve(to (8.5, 38.5), ctrl (0, 65))`, close.
- **Top gem**: circle r2.6 `gold` at (0, 53), z 1.0.
- Opening animation: `scale 0.15 → 1.08 (0.14 s) → 1.0 (0.10 s)`.
- Size: 44 wide × ≈ 28 tall body-units → ≈ 55 × 35 pt on screen, hanging ≈ 47–74 pt above the feet (y 18→66 × 1.24).

### 6.8 Cooldown summary
| Timer | Value | Where |
|---|---|---|
| `migrateCooldown` after arriving on a display | `rnd(12, 22)` s | Buddies.swift:95, 125 |
| Walk-across chance at the edge | 0.72 | MultiDisplay.swift:758 |
| Edge detection tolerance | 44 pt from either side | MultiDisplay.swift:838-840 |
| Parachute timer per display | see pace table | MultiDisplay.swift:765-772 |
| Parachute drop x margin | 70 pt | MultiDisplay.swift:822 |

---

## 7. Buddies and windows / fullscreen / screensaver / ground snow

- **Window tops**: yes. Buddies land on window tops when thrown/parachuting (`wp.width > 60`, 16 pt inset, column not occluded, lines 1152-1155) and then **stroll on that window** (`buddySurfaceBounds` case 1). They never climb onto a window by themselves from the ground (no ladder to windows). If the window closes/moves/narrows, the pile disappears and the buddy falls (`buddySurfaceBounds` sets `falling = true`, 409-415); if the window is dragged fast (`speed > 260 pt/s`) or the buddy is left outside `pileMinX+12 … +width−12`, it is thrown off with `vx = clamp(v.dx·0.25, ±220)`, `vy = clamp(v.dy·0.2, 0…160)` (SnowScene.swift:1547-1553). Turning "窗口积雪" off removes all window piles → same fall.
- **Dock**: dock lovers spawn and stroll on the Dock's snow line (`dock.topY`); the other kinds can climb up/down with the ladder (0.78 chance at the Dock-side edge) and land on the Dock when thrown. When the Dock pile first appears (`prevDockPile == nil`), dock buddies standing at y 0 are moved onto it (SnowScene.swift:1736-1740).
- **Fullscreen app on the display** (`applyFullscreenSceneVisibility(true)`, SnowScene.swift:499-554): `draggedBuddy = nil`; for every buddy: ladder removed, `ladderProgress = −1`, parachute removed, `cannonActiveUntil = −10`, `falling = false`, `vx = vy = 0`, `wallSide = 0`, body/paw transforms reset, **`root.isHidden = true`**. `stepBuddies` is not called while `hasFullscreenApp` (589-591) and the overlay window ignores mouse events. On leaving fullscreen (555-569) all buddies are unhidden and `updateDock()` re-polls the Dock. Buddies keep their positions/actions across the fullscreen period. This happens regardless of the "全屏上方下雪" setting (the scene-level hiding is unconditional; that setting only decides whether the overlay window itself is hidden, MultiDisplay.swift:1237-1250).
- **Screensaver**: the Christmas screensaver (`AuroraScreensaverScene`, Screensaver.swift:24) is a separate `SKScene` with its own panels per display (Screensaver.swift:493-510); it contains **no buddies** (no reference in Screensaver.swift). The snow overlays keep running underneath; buddies are not hidden or paused by the screensaver.
- **Ground snow hidden / piles cleared**: there is no "hide ground snow" switch in the buddy code. Buddies stand on `ground.topY` (= 0, the pile's base), not on the snow height, so clearing snow (⏸ `clearAll`, plow sweeps) does not move them. With "铲雪车" sweeping: a buddy within `|Δy| < 24` and `|Δx| < 62` of an active sweeper **jumps** (`vy = 280`, `falling = true`, white burst; lines 1206-1217) — the only plow interaction. `Cfg.snowballsEnabled` off removes: throw actions, mouse-proximity throws, snowman building/interaction, peer snowball tosses, the cannon — but buddies still stroll/idle.
- **Mouse-proximity throw** (1222-1225): if `snowballsEnabled && t − lastThrowT > 4.5 && |mx − x| < 135 && |my − y| < 85 && |mx − x| > 28` → `lastThrowT = t`, throw a snowball toward the mouse.
- **Trees** (1247-1261, needs `christmasTreesEnabled`, `treeCooldown`): a tree within `|Δx| < 30, |Δy| < 35` → `treeCooldown = rnd(9, 15)`, face it, `vy = 150` hop; if it is on the Dock, 22 % chance to push it off (`pushTreeOffDock`, direction away from the Dock centre), else `triggerTreeTap`.
- **Snowmen** (1265-1279, needs `snowballsEnabled`): a resting decorated ball within `|Δx| < 34, |Δy| < 42` → `snowmanInteractCooldown = rnd(10, 16)`, face it, `vy = 170`, hearts at the midpoint (+34 y); every part of the snowman bobs 4 pt up/down (0.12 s each) and its decor rocks ±0.10 rad.
- **Peer greeting** (1283-1297): another buddy within `|Δy| < 25, |Δx| < 32` → both `peerCooldown = rnd(10, 16)`, face each other, hearts at the midpoint (+32 y); if `snowballsEnabled && coin flip` → `buddyTossSnowball(b, towardX: other.x + dir·80)`, else both hop `vy = 140`.
- **Build snowman** (1524-1552): at `bx = clamp(x + dir·24, surf.minX+20, surf.maxX−20)` on `surf.pile` (if it exists): radii `[15, 11, 8]` on the Dock pile else `[19, 14, 10]`; bottom ball at `p.topY + r − 1.5`, stacked balls at `under.y + under.r + r·0.82`; zPosition `6.5 + i·0.3`; each pops `0.2 → 1.0 (0.14 s)` after `i·0.08 s`; `makeSnowman`; hearts at `(bx, p.topY + 34)`.
- **Gifts from Santa** (1301-1403): see Appendix A.
- **Snowball cannon easter egg** (1406-1422): while `.stroll`, `cannonCooldown ≤ 0`, not rushing, `snowballsEnabled`, with **p = 0.025 per frame** (≈ 1 − 0.975^60 ≈ 78 %/s) and at least one target 75…560 pt away horizontally (a tree at `y + 34·scale`, a snowman at `y + 12`, or another buddy at `y + 18`): `cannonCooldown = rnd(16, 26)`, `.idle` for 2.8 s, `fireSnowballCannon` (Appendix B). While `t < cannonActiveUntil` the buddy holds its pose (1199-1204).
- **Hit by a cannon ball** (SnowScene.swift:1214-1219): a buddy (not the shooter, not falling, not on a wall, not shot within 0.7 s) within `|Δx| < 22, |Δy+18| < 26` → `vy = 200`, `falling = true`, white burst.
- **Thrown snowball** (`buddyTossSnowball`, 769-787): ball radius `rnd(7, 10.5)`, from `(x + dir·14, y + 18)`, velocity `(dir·rnd(150, 240), rnd(190, 270))`, `burst: true` (shatters on landing), `shooter = b`.

---

## 8. Persisted settings (complete list relevant to buddies; `MultiDisplay.swift:100-191`)

| Key | Type | Default | Meaning | Read by |
|---|---|---|---|---|
| `wic_dock_buddy_enabled` | Bool | `true` | crew master switch | `Persisted.dockBuddyEnabled` → `Cfg.dockBuddyEnabled` at launch (`loadCrew`) |
| `wic_buddy_counts` | `[Int]` (6 entries, each 0…3) | `[1,1,1,1,1,1]` (used if missing, wrong length or wrong type; values clamped) | number of each kind on the whole computer: 0小狗 1企鹅 2麋鹿 3姜饼人 4北极熊 5小精灵 | `Persisted.buddyCounts` → `Cfg.buddyCounts` |
| `wic_buddy_visiting_enabled` | Bool | `true` | 自动串门 on/off (covers both walk-across and parachute) | `Cfg.buddyVisitingEnabled` |
| `wic_buddy_visit_frequency` | Int 0…2 | `1` (中); any other value → 1 | pace 少/中/多 | `Cfg.buddyVisitFrequency` |

Related keys in the same `Persisted` enum that gate buddy behaviour indirectly: `wic_selected_display_ids` (`[Int]` of display IDs; missing/unmatched = all displays) decides which displays have scenes and therefore the crew split; `wic_sound_effects_enabled` (default false). Stats keys (`wic_stats_day`, `wic_flakes_today`, `wic_snowmen_built`, `wic_plow_trips`) live in `Stats` (ConfigAndStats.swift:83-100), not `Persisted`. Everything else (wind, gravity, etc.) is a per-launch `Cfg` default.

No per-display buddy counts, positions, or visit timers are persisted.

---

## Appendix A — Gift interactions (Santa's dropped gifts; `SnowScene+Buddies.swift:1301-1403`, `591-639`)
Scan `droppedGifts` newest-first for a `resting && !claimed` gift with `|Δy| < 44`, `|Δx| < 360`, `gx ∈ [surf.minX−28, surf.maxX+28]`:
- **Reach** (`|dx| < 34`, or stuck at the edge and `|dx| < 75`): roll —
  - a nearby tree (accepting gifts for this wave, `|Δx| < 420, |Δy| < 80`) with **80 %**: the gift flies (0.38 s, ease-in-out, quadratic arc with control 52 pt above, scale → 0.5) to `(tree.x, tree.y + 38·scale)` and hangs on the tree; buddy `.stroll` 0.6 s, `vy = 165`, hearts.
  - else if a snowman within `|Δx| < 280, |Δy| < 70` and `roll < 0.38`: gift arcs to `(sm.x, sm.y+18)` (0.42 s, ctrl +46, scale → 0.6), snowman bobs 5 pt and rocks ±0.14; buddy `.stroll` 0.8 s, `vy = 160`.
  - else if `roll < 0.70`: gift (scale 0.75) is attached to `buddy.root` at (0, 40); buddy does two 12-pt bounces with a mirror flip (`scaleX → −dir → dir`, 0.14 s steps); gift bursts into hearts at 0.85 s, scales 1.3 and fades 0.18 s; buddy `.stroll` 0.9 s.
  - else `unwrapGift`: gift pops (scale 1.45, fade 0.22 s), a random mini prize (`makeMiniPrizeNode`, kind 0…3: teddy / candy cane / star / bell; glow circle r12 gold α 0.34) rises 38 pt over 0.55 s from scale 0.2 → 1.15, wiggles ±0.16 rad 4×, fades 0.35 s; buddy faces the gift, `.idle` 1.65 s, `pawF` waves `0.95 → −0.25` (0.14 s each) ×4, three 18-pt bounces with `scaleY 1.12 / 0.90`; hearts at (x, y+30).
- **Not reached yet**: `.stroll`, face the gift, `rushingToGift = true` (speed ×1.9, min 92; hop 16.5 rad/s ×1.55 amplitude).

## Appendix B — Snowball cannon (lines 642-767)
Cannon node at `(x + dir·26, y)`, `xScale = dir`, z 8.6, pop `0.1 → 1.12 (0.14 s) → 1.0 (0.10 s)`. Aim: `rawDx = max(60, |target.x − cannonPos.x|)`, `rawDy = target.y − (cannonPos.y + 16)`, `aimAngle = clamp(atan2(rawDy + rawDx·0.42, rawDx), 0.34, 0.70)`. Barrel pivot `(0, 11)`: cascabel circle r3.4 `gold` at (−6.5, 0); tube rounded-rect 24×11 r3.2 fill (0.84,0.14,0.18) stroke (0.98,0.80,0.28) width 1.4 at (7, 0); muzzle rounded-rect 5×14 r2 `gold` at (19.5, 0); fuse circle r2.2 (1.0,0.92,0.42) glow 4 at (−3, 7). Wheel circle r7.5 fill (0.44,0.25,0.12) stroke gold 1.8 at (−1, 7.5); hub r2.5 gold. Timeline: wait 0.50 s → fire: fuse removed, barrel recoil −4.5 (0.06 s) back (0.16 s), cannon recoil ∓4.5 (0.07/0.18 s), white burst at the muzzle, 8 clumps `(dir·rnd(70,160), rnd(40,130))`; muzzle point `(cannonPos.x + dir·cos(aim)·22, cannonPos.y + 11 + sin(aim)·22)`; projectile `r = 10.5`, `flightT = clamp(|dx|/480 + 0.28, 0.55, 0.95)`, `vx = dx/flightT`, `vy = (dy + 0.5·900·flightT²)/flightT`, `burst: true`, `shooter = b`. Then 3 smoke puffs (circle `rnd(3.2,5.2)`, white α 0.55, z 8.9, 0.75 s move `(dir·rnd(8,22), rnd(18,36))` scale 2 fade) at +0, +0.55, +0.65 s; at +1.30 s after firing scale → 0.1 and fade 0.24 s. Buddy's `pawF`: `0.85 (0.16 s) → −0.25 (0.16 s) → 0 (0.14 s)`.

## Appendix C — Christmas ladder (lines 790-894)
Node z 8.4 between `startPt` and `endPt`; `len = max(24, hypot)`, unit normal `n = (−dy, dx)/len`, half-width **7.2**. Rails: 2 lines at ±7.2 along n, stroke (0.62,0.36,0.16, α 0.96) width 2.8 round caps. Rungs: `max(4, Int(len/13))` segments, drawn at `i/rungs` for `i ∈ 1..<rungs`, stroke (0.86,0.62,0.34, α 0.92) width 2.2, spanning ±6.7. Pine vine on each side: 6 points at `f = step/5` offset `side·(step even ? 2.2 : −1.2)` from the rail at 7.8, stroke (0.14,0.48,0.24, α 0.95) width 2.6, z 0.4. 4 bulbs r1.9 glow 2 at `f = k/5`, alternating sides, colour `k` even → (0.98,0.84,0.32) else (0.90,0.16,0.22). Bows (pine ellipse 12×5.5·s, two red 6.4×4.4·s loops rotated ±0.35, gold knot r2·s) at both top corners (s 0.92), the middle (s 1.02) and the bottom-left corner (s 0.82 at 0.85·halfW). Fades in 0.18 s.

## Appendix D — Burst particles (lines 444-469)
`count = hearts ? 8 : 10`; angle `i/count·2π + rnd(−0.2, 0.2)`, distance `rnd(24, 46)`; hearts mode: even indices are labels `"★"` (i % 4 == 0, colour (1.0,0.84,0.26)) or `"♥"` ((1.0,0.44,0.62)), font size `rnd(11, 15)`; odd indices and non-hearts mode: white 0.99 α 0.95 circles `rnd(2.2, 4.0)`. z 12; move `(cos·dist, |sin|·dist + 14)` over 0.48 s ease-out while fading, then removed. Firework (472-490): 18 sparks r `rnd(2.2, 3.8)` glow 2, z 14, distance `rnd(42, 76)`, colours in order [systemRed, (1.0,0.84,0.26), (0.26,0.88,0.54), (0.45,0.84,1.0)], 0.65 s.

---

## Could not be determined from the source
- The exact on-screen pixel size on a Retina display: all values are points; multiply by `backingScaleFactor` for pixels. No buddy drawing scales with display size (fixed ×1.24), unlike the ground strip.
- `NSColor.systemRed` (firework) has no literal RGB in the source.
- Whether `furthest(...)` tie-breaking (last maximal index) is the intended display on exact ties — only the code order is observable.
- The precise moment the first Dock poll answer arrives (`fetchFrame` is async on a utility queue; the only bound is the 1.0 s fallback in `settleCrewIfNeeded`).
- Fonts used for the "★"/"♥" labels: default `SKLabelNode` font (system), not specified.