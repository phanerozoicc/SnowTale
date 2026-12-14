// SnowTale — the festive side of a scene: garlands on the top edge and the window tops,
// christmas trees, the four snowplow liveries sweeping the piles clean, Santa's sleigh with
// the reindeer and the gifts he drops, the christmas meteor, and the computer-wide scheduler
// that times the meteors, sweeps and flybys.
//
// Classic GJS module: only top-level `var` is visible to importers. Pure logic: no GNOME
// imports, no Math.random, no wall clock — everything random comes from scene.rnd()/rand()
// and time from scene.t/dt. All drawing is delegated to Festive.Art (snowtale/festiveart.js,
// injected as Festive.Art by the integrator or the tests); every draw function returns
// silently when no Art is injected, so the logic is testable headless.
//
// Port of Sources/SnowScene+Festive.swift (the line numbers in the comments) plus the
// scheduler of MultiDisplay.swift:544-648. There is no Dock on GNOME: what the macOS app hung
// on its Dock is absent or lives on the bottom edge of the monitor, which is the ground pile
// (see CONTRACT.md "No Dock").

var Festive = (function () {
    'use strict';

    const GRAVITY = 900;                 // pt/s^2 (Cfg.gravity, ConfigAndStats.swift:15)

    function clamp(v, lo, hi) {
        return v < lo ? lo : (v > hi ? hi : v);
    }

    /** SpriteKit's sine ease-in-out: 0 -> 1 over p in [0, 1]. */
    function easeInOut(p) {
        return 0.5 - 0.5 * Math.cos(p * Math.PI);
    }

    /** SpriteKit's sine ease-out. */
    function easeOut(p) {
        return Math.sin(Math.min(1, p) * Math.PI / 2);
    }

    /** SpriteKit's sine ease-in. */
    function easeIn(p) {
        return 1 - Math.cos(Math.min(1, p) * Math.PI / 2);
    }

    /** Linear triangle wave of period T: -1 at u=0, 0 at T/4, +1 at T/2, 0 at 3T/4. */
    function tri(u, T) {
        const k = ((u % T) + T) % T / T;
        return k < 0.5 ? 4 * k - 1 : 3 - 4 * k;
    }

    /** Positive-only linear triangle wave of period T: 0, up to +1 at T/2, back to 0. */
    function triUp(u, T) {
        const k = ((u % T) + T) % T / T;
        return k < 0.5 ? 2 * k : 2 - 2 * k;
    }

    function mix(c, other, f) {
        return [c[0] + (other[0] - c[0]) * f, c[1] + (other[1] - c[1]) * f, c[2] + (other[2] - c[2]) * f];
    }

    // ----- garlands (SnowScene+Festive.swift:7-329) --------------------------------------------

    // The four bulb colour presets (7-26), rgb 0..1.
    const PALETTES = [
        [[1, 0.24, 0.22], [1, 0.78, 0.28], [0.24, 0.84, 0.40], [1, 0.90, 0.68]],   // 0 经典
        [[1, 0.86, 0.56], [1, 0.72, 0.30], [1, 0.93, 0.78]],                        // 1 暖光
        [[0.62, 0.88, 1], [0.34, 0.70, 1], [0.94, 0.98, 1]],                        // 2 冰晶
        [[1, 0.30, 0.52], [0.32, 0.92, 0.72], [1, 0.70, 0.85], [0.98, 0.96, 1]],    // 3 糖果
    ];
    const BULBS_PER_SWAG = 4;              // 186

    /** Wire geometry (155-160): `inset` from each end, swags of stepW each sagging `sag`. */
    function garlandWire(w, sag, swagTargetW) {
        const inset = 14;
        const span = Math.max(40, w - inset * 2);
        const swags = Math.max(2, Math.round(span / swagTargetW));
        return {inset: inset, swags: swags, stepW: span / swags, sag: sag};
    }

    /** A point on one swag's parabola, u in [0, 1] (145-147): lowest at u = 0.5. */
    function wirePoint(wire, swag, u) {
        return {
            x: wire.inset + (swag + u) * wire.stepW,
            y: -1 - 4 * u * (1 - u) * wire.sag,
        };
    }

    /** The 12-segment polyline samples over all swags (150-152), for the clipped wire. */
    function wireSamples(wire) {
        const out = [];
        for (let i = 0; i < wire.swags; i++) {
            for (let k = 0; k <= 12; k++)
                out.push(wirePoint(wire, i, k / 12));
        }
        return out;
    }

    /**
     * One garland string (makeWindowGarland, 163-244): the wire shape plus the bulbs with
     * their local positions, palette index and twinkle phase. Positions are local to the
     * garland's attach point (the top edge the garland hangs from), y negative downwards.
     */
    function buildGarland(w, sag, swagTargetW, preset) {
        const wire = garlandWire(w, sag, swagTargetW);
        const palette = PALETTES[clamp(preset, 0, PALETTES.length - 1)];
        const bulbs = [];
        if (w >= 110) {                    // makeWindowGarland bails out below 110 (165-166)
            let idx = 0;
            for (let i = 0; i < wire.swags; i++) {
                const x0 = wire.inset + i * wire.stepW;
                for (let k = 0; k < BULBS_PER_SWAG; k++) {
                    const u = (k + 0.5) / BULBS_PER_SWAG;
                    bulbs.push({
                        x: x0 + u * wire.stepW,
                        y: -1 - 4 * u * (1 - u) * wire.sag,
                        color: palette[idx % palette.length],
                        colorIdx: idx % palette.length,
                        phase: idx * 0.85,         // 239
                        // live state
                        touchBoost: 0,
                        lastTouchT: -10,
                        swingT0: -10,
                        swingDir: 1,
                        rot: 0,
                        glowA: 0.7,
                        scaleK: 1,
                        coreA: 0.8,
                        hidden: false,
                    });
                    idx++;
                }
            }
        }
        return {width: w, wire: wire, bulbs: bulbs, hidden: false};
    }

    /** The rect a bulb occupies around its pivot (bulbSpace, 261-263). */
    function bulbIntersects(bx, by, covers) {
        for (let i = 0; i < covers.length; i++) {
            const r = covers[i];
            // bulbSpace: (x-5.5, y-11) size 11x12
            if (bx - 5.5 < r.maxX && bx + 5.5 > r.minX && by - 11 < r.maxY && by + 1 > r.minY)
                return true;
        }
        return false;
    }

    /**
     * Clip one garland against the covering windows, already in garland-local coordinates
     * (clip, 267-284): hidden bulbs, and the visible wire segments as a list of polylines —
     * samples inside a cover expanded by 1 pt are dropped, a gap restarts the polyline.
     */
    function clipGarland(garland, covers) {
        for (let i = 0; i < garland.bulbs.length; i++) {
            const b = garland.bulbs[i];
            b.hidden = bulbIntersects(b.x, b.y, covers);
        }
        const segments = [];
        let current = null;
        let drawn = 0;
        const samples = wireSamples(garland.wire);
        for (let i = 0; i < samples.length; i++) {
            const p = samples[i];
            let inside = false;
            for (let c = 0; c < covers.length; c++) {
                const r = covers[c];
                if (p.x > r.minX - 1 && p.x < r.maxX + 1 && p.y > r.minY - 1 && p.y < r.maxY + 1) {
                    inside = true;
                    break;
                }
            }
            if (!inside) {
                drawn++;
                if (!current) {
                    current = [];
                    segments.push(current);
                }
                current.push([p.x, p.y]);
            } else {
                current = null;
            }
        }
        garland.segments = segments;
        let anyBulb = false;
        for (let i = 0; i < garland.bulbs.length; i++) {
            if (!garland.bulbs[i].hidden) {
                anyBulb = true;
                break;
            }
        }
        garland.hidden = drawn === 0 && !anyBulb;
    }

    // ----- the scene system ----------------------------------------------------------------------

    function create(scene) {
        return new System(scene);
    }

    function System(scene) {
        this.scene = scene;
        this.gifts = [];           // dropped gift boxes, newest last
        this.trees = [];
        this.sweepers = [];        // the active plows
        this.cleanupActive = false;
        this.cleanupGraceUntil = 0;
        this.reindeer = null;
        this.meteor = null;
        this._fx = [];             // garland sparkles, tree-tap rings, meteor dust, tree-combo dots
        this._sparkles = [];       // the sleigh's gold sparkle trail
        this.topGarland = null;
        this.windowGarlands = {};  // window id -> garland entry
        this.draggedTree = null;
        this._dragOffset = {x: 0, y: 0};
        this._pressPos = {x: 0, y: 0};
        this._fullscreen = false;
        this._waveCounter = 0;     // wave ids for direct fly() calls (the scheduler numbers its own)
        const S = scene.settings;
        this._setWatched = {
            garlandsEnabled: S.garlandsEnabled, garlandPreset: S.garlandPreset,
            treesEnabled: S.christmasTreesEnabled, treePlacement: S.christmasTreePlacement,
        };
        this._rebuildGarlands();
        this._rebuildTrees();
    }

    // ----- garlands ------------------------------------------------------------------------------

    /**
     * The top-edge garland (rebuildGarlands, 28-47): on Linux the monitor has no menu bar, so
     * barBottomY is the monitor's top edge. Width + 20, sag 18, swags of ~148 pt.
     */
    System.prototype._rebuildGarlands = function () {
        const s = this.scene;
        this.windowGarlands = {};
        if (!s.settings.garlandsEnabled || s.width <= 120) {
            this.topGarland = null;
        } else {
            const g = buildGarland(s.width + 20, 18.0, 148, s.settings.garlandPreset);
            g.x = -10;
            g.y = s.height;              // barBottomY: no menu-bar inset on GNOME
            this.topGarland = g;
        }
        this._syncWindowGarlands();
    };

    /**
     * Window garlands (syncWindowGarlands, 286-329): the first 8 windows in z-order, at least
     * 140 pt wide, their top edge at most height - 16. Reused while the width is within 4 pt;
     * clipped against the windows in front.
     */
    System.prototype._syncWindowGarlands = function () {
        const s = this.scene;
        const enabled = s.settings.garlandsEnabled && !this._fullscreen;
        const keep = {};
        if (enabled) {
            const limit = Math.min(8, s.windows.length);
            for (let i = 0; i < limit; i++) {
                const win = s.windows[i];
                const r = win.rect;
                const w = r.maxX - r.minX;
                const existing = this.windowGarlands[win.id];
                if (w < 140 || r.maxY > s.height - 16) {
                    if (existing) {
                        keep[win.id] = existing;
                        existing.hidden = true;
                        existing.coverKey = null;
                    }
                    continue;
                }
                let entry;
                if (existing && Math.abs(existing.width - w) < 4) {
                    entry = existing;
                    entry.hidden = false;
                } else {
                    entry = buildGarland(w, 11.0, 112, s.settings.garlandPreset);
                    entry.width = w;
                }
                entry.x = r.minX;
                entry.y = r.maxY;
                // Windows in front of this one (z-order is front ... back) covering the band
                // (r.minX, r.maxY - 26, w, 27), converted into garland-local coordinates.
                const covers = [];
                for (let j = 0; j < i; j++) {
                    const cr = s.windows[j].rect;
                    if (cr.maxX > r.minX && cr.minX < r.maxX && cr.maxY > r.maxY - 26 && cr.minY < r.maxY + 1) {
                        covers.push({
                            minX: cr.minX - r.minX, maxX: cr.maxX - r.minX,
                            minY: cr.minY - r.maxY, maxY: cr.maxY - r.maxY,
                        });
                    }
                }
                const key = covers.map(c => `${Math.round(c.minX)},${Math.round(c.minY)},${Math.round(c.maxX)},${Math.round(c.maxY)}`).join('|');
                if (entry.coverKey !== key) {
                    entry.coverKey = key;
                    clipGarland(entry, covers);
                } else if (entry.hidden && covers.length === 0) {
                    entry.hidden = false;
                }
                keep[win.id] = entry;
            }
        }
        this.windowGarlands = keep;
    };

    /**
     * Twinkle, hover swing and touch boost (stepGarlands, 49-105). Runs every frame, even over
     * a fullscreen app. The music box (settings.musicPlaying) speeds the twinkle 1.45x.
     */
    System.prototype._stepGarlands = function (dt) {
        const s = this.scene;
        if (!s.settings.garlandsEnabled)
            return;
        const freq = 1.2 + s.settings.garlandTwinkle * 7.8;      // 51
        const amp = 0.22 + s.settings.garlandTwinkle * 0.65;     // 52
        const musicBoost = s.settings.musicPlaying ? 1.45 : 1.0; // 53
        const m = s.mouse;
        const mMoved = Math.hypot(m.dx, m.dy) > 1.5;             // 61
        const t = s.t;
        const self = this;

        function updateBulb(b, gx, gy) {
            if (b.touchBoost > 0)
                b.touchBoost = Math.max(0, b.touchBoost - dt * 1.65);   // 57 (decay 1.65/s)
            if (mMoved && t - b.lastTouchT > 0.35 && !b.hidden) {
                const wx = gx + b.x;
                const wy = gy + b.y;
                if (Math.hypot(m.x - wx, m.y - (wy - 4.5)) < 20) {      // 63-64
                    b.lastTouchT = t;
                    b.touchBoost = 1.0;
                    b.swingDir = m.dx >= 0 ? 1 : -1;
                    b.swingT0 = t;
                    // two sparkles from the touched bulb (78-89)
                    for (let k = 0; k < 2; k++) {
                        self._fx.push({
                            kind: 'sparkle', x: wx, y: wy - 5,
                            dx: s.rnd(-18, 18), dy: s.rnd(-22, -6),
                            r: s.rnd(1.3, 2.2), born: t, dur: 0.55,
                            color: mix(b.color, [1, 1, 1], 0.45),
                        });
                    }
                }
            }
            // The swing sequence (70-74): rotate to dir*0.44 (0.08 s), -dir*0.28 (0.12),
            // dir*0.14 (0.11), -dir*0.05 (0.10), 0 (0.09) — piecewise-linear targets.
            const sw = t - b.swingT0;
            const d = b.swingDir;
            if (sw >= 0 && sw < 0.50) {
                if (sw < 0.08)
                    b.rot = d * 0.44 * (sw / 0.08);
                else if (sw < 0.20)
                    b.rot = d * 0.44 + (-d * 0.28 - d * 0.44) * ((sw - 0.08) / 0.12);
                else if (sw < 0.31)
                    b.rot = -d * 0.28 + (d * 0.14 + d * 0.28) * ((sw - 0.20) / 0.11);
                else if (sw < 0.41)
                    b.rot = d * 0.14 + (-d * 0.05 - d * 0.14) * ((sw - 0.31) / 0.10);
                else
                    b.rot = -d * 0.05 * (1 - (sw - 0.41) / 0.09);
            } else {
                b.rot = 0;
            }
            const w = 0.5 + 0.5 * Math.sin(t * freq * musicBoost + b.phase);   // 93
            b.glowA = Math.max(0.18, Math.min(1.0, (1.0 - amp) + amp * w + b.touchBoost * 0.65));
            b.scaleK = 0.85 + 0.28 * w + b.touchBoost * 0.55;
            b.coreA = Math.min(1.0, 0.55 + 0.45 * b.glowA + b.touchBoost * 0.35);
        }

        if (this.topGarland && !this.topGarland.hidden) {
            const g = this.topGarland;
            for (let i = 0; i < g.bulbs.length; i++)
                updateBulb(g.bulbs[i], g.x, g.y);
        }
        for (const id of Object.keys(this.windowGarlands)) {
            const g = this.windowGarlands[id];
            if (g.hidden)
                continue;
            for (let i = 0; i < g.bulbs.length; i++)
                updateBulb(g.bulbs[i], g.x, g.y);
        }
    };

    // ----- christmas trees (463-935) --------------------------------------------------------------

    const TREE_HIT_HW = 28;                // hit box half width x scale (582)
    const TREE_HIT_H = 76;                 // hit box height x scale (583)

    function makeTree(x, y, scale, phase, anchorFrac) {
        return {
            x: x, y: y,                    // the base point (bottom of the trunk)
            vx: 0, vy: 0, rotVel: 0, rot: 0,
            currentScale: scale, baseScale: scale, targetScale: scale,
            targetX: x, targetY: y,
            anchorFrac: anchorFrac,
            phase: phase,
            falling: false, removing: false, removeT0: -1, hidden: false,
            tapRot: 0,
            windowPile: null, windowOffsetX: 0,
            giftsHung: [],                 // {style, slotIdx, hungT}
            lastWaveID: 0, hungInWave: 0,
            lastTapTime: -10, tapCombo: 0,
            tapT0: -10,                    // tap-shake animation start
            rotEaseT0: -10, rotFrom: 0,    // the rotate-to-0 landing ease
            dumpT0: -1,                    // the 9-gift dump countdown
            alpha: 1,
        };
    }

    /**
     * The default trees (rebuildTrees, 471-500). No Dock on Linux (CONTRACT "No Dock"):
     * placement 0/2 plants the two corner trees on the ground at frac 0.03/0.97 of the width
     * (clamped 20 px from the edge), scale 0.84; placement 1/2 the bottom pair at
     * margin min(92, 0.12 w), scale 1.12, y = 2.
     */
    System.prototype._rebuildTrees = function () {
        const s = this.scene;
        this.trees = [];
        if (!s.settings.christmasTreesEnabled || s.width <= 200)
            return;
        const mode = s.settings.christmasTreePlacement;
        if (mode === 0 || mode === 2) {
            // The macOS Dock trees (480-482), on the monitor's bottom corners on Linux.
            const fracs = [[0.03, 0.0], [0.97, 1.7]];
            for (let i = 0; i < 2; i++) {
                const frac = fracs[i][0];
                const x = Math.max(20, Math.min(s.width - 20, s.width * frac));
                this.trees.push(makeTree(x, 2, 0.84, fracs[i][1], frac));
            }
        }
        if (mode === 1 || mode === 2) {
            // The bottom pair (489-494); without a Dock the margins are the plain ones.
            const leftMargin = Math.min(92, s.width * 0.12);
            const leftX = leftMargin;
            const rightX = s.width - leftMargin;
            const pair = [[leftX, 0.8], [rightX, 2.5]];
            for (let i = 0; i < 2; i++) {
                const x = pair[i][0];
                this.trees.push(makeTree(x, 2, 1.12, pair[i][1], x / Math.max(1, s.width)));
            }
        }
    };

    /** Retarget the parked trees (syncTreeTargets, 502-517; the dock branch is absent on Linux). */
    System.prototype._syncTreeTargets = function () {
        const s = this.scene;
        if (!s.settings.christmasTreesEnabled)
            return;
        if (this.trees.length === 0) {
            this._rebuildTrees();
            return;
        }
        for (let i = 0; i < this.trees.length; i++) {
            const tr = this.trees[i];
            if (tr.falling || tr.removing || tr.windowPile)
                continue;
            tr.targetY = 2;
            tr.targetX = clamp(s.width * tr.anchorFrac, 36, s.width - 36);
        }
    };

    /**
     * "+ 加树" (addExtraTree, 519-552): no Dock on Linux, so extra trees always go to the
     * bottom edge, scale 0.92, growing in from 0.1 with a heart burst.
     */
    System.prototype.addTree = function () {
        const s = this.scene;
        if (this._fullscreen)
            return false;
        const x = s.rnd(50, Math.max(70, s.width - 50));     // 533
        const phase = s.rnd(0, 2.5);                          // 549
        const tr = makeTree(x, 2, 0.92, phase, x / Math.max(1, s.width));
        tr.currentScale = 0.1;
        this.trees.push(tr);
        s.particles.spawnBurst(tr.targetX, tr.targetY + 36, true);   // 552
        return true;
    };

    /** "清除" (clearTreesOneByOne, 554-576): staggered 0.18 s, shrink/rotate/fade over 0.24 s. */
    System.prototype.clearTrees = function () {
        const t = this.scene.t;
        let idx = 0;
        for (let i = 0; i < this.trees.length; i++) {
            const tr = this.trees[i];
            if (tr.removing)
                continue;
            tr.removing = true;
            tr.removeT0 = t + idx * 0.18;
            idx++;
        }
    };

    /** Hit test (treeAt, 578-589): |dx| <= 28*scale, 0 <= dy <= 76*scale, topmost last wins. */
    System.prototype.treeAt = function (x, y) {
        if (!this.scene.settings.christmasTreesEnabled)
            return null;
        for (let i = this.trees.length - 1; i >= 0; i--) {
            const tr = this.trees[i];
            if (tr.removing || tr.falling || tr.hidden)
                continue;
            const hw = TREE_HIT_HW * tr.currentScale;
            const h = TREE_HIT_H * tr.currentScale;
            if (Math.abs(x - tr.x) <= hw && y >= tr.y && y <= tr.y + h)
                return tr;
        }
        return null;
    };

    /**
     * A tap (triggerTreeTap, 591-625): the wobble rotation, hearts at the top, 8 clumps off
     * the branches, and the triple-tap combo: ring + 18 bursts + the santa chime.
     */
    System.prototype.tapTree = function (tr) {
        const s = this.scene;
        const t = s.t;
        tr.tapT0 = t;
        const top = {x: tr.x, y: tr.y + 46 * tr.currentScale};
        s.particles.spawnBurst(top.x, top.y, true);
        for (let i = 0; i < 8; i++) {
            s.particles.spawnClump(tr.x + s.rnd(-16, 16), tr.y + s.rnd(18, 52) * tr.currentScale,
                s.rnd(-85, 85), s.rnd(45, 130), {sourceID: -2, discardOnLanding: true});
        }
        if (t - tr.lastTapTime < 2.4)
            tr.tapCombo += 1;
        else
            tr.tapCombo = 1;
        tr.lastTapTime = t;
        if (tr.tapCombo >= 3) {
            tr.tapCombo = 0;
            // The ring scaling to 5.5x and fading over 0.85 s, 18 dot bursts around the top (606-618).
            this._fx.push({kind: 'ring', x: top.x, y: top.y, born: t, dur: 0.85});
            for (let i = 0; i < 18; i++)
                s.particles.spawnBurst(top.x + s.rnd(-26, 26), top.y + s.rnd(-10, 26), false);
            // 618: Jingle.playSantaArrival, played only when the bells setting is on; the
            // scene's sound() additionally gates on the sound-effects master switch.
            if (s.settings.jingle)
                s.sound('santa');
        }
    };

    /** canTreeAcceptGift (627-631): max 3 gifts of the same wave, 9 total. */
    System.prototype.canTreeAcceptGift = function (tr, waveID) {
        if (!tr || tr.falling || tr.removing)
            return false;
        if (waveID > 0 && tr.lastWaveID === waveID && tr.hungInWave >= 3)
            return false;
        return tr.giftsHung.length < 9;
    };

    /**
     * hangGiftOnTree (633-699): the gift leaves the dropped list and is hung at the next slot
     * (the slots live in festiveart.js, shared through Festive.TREE_SLOTS); the tree grows and
     * shakes. At 9 hung gifts they all drop again after 0.65 s and the tree shrinks back.
     */
    System.prototype.giftHangOnTree = function (gift, tr) {
        const s = this.scene;
        if (!tr || tr.removing)
            return;
        const idx = this.gifts.indexOf(gift);
        if (idx >= 0)
            this.gifts.splice(idx, 1);
        const waveID = gift.waveID || 0;
        if (waveID > 0) {
            if (tr.lastWaveID !== waveID) {
                tr.lastWaveID = waveID;
                tr.hungInWave = 1;
            } else {
                tr.hungInWave += 1;
            }
        }
        tr.giftsHung.push({style: gift.style, slotIdx: tr.giftsHung.length % 9, hungT: s.t});
        tr.targetScale = Math.min(tr.baseScale * 2.26, tr.baseScale * (1.0 + tr.giftsHung.length * 0.14));  // 662
        this.tapTree(tr);                                        // 663: the tree shakes as it accepts
        if (tr.giftsHung.length >= 9 && tr.dumpT0 < 0)
            tr.dumpT0 = s.t + 0.65;                              // 667
    };

    /**
     * A buddy tosses the gift to a snowman (Buddies.md): it flies there over 0.42 s shrinking
     * to 0.6 and fades out. snowman: {x, y} of the head, as from scene.balls.snowmen().
     */
    System.prototype.giftToSnowman = function (gift, snowman) {
        gift.state = 'toSnowman';
        gift.animT0 = this.scene.t;
        gift.animFrom = {x: gift.x, y: gift.y};
        gift.animTo = {x: snowman.x, y: snowman.y};
        gift.animDur = 0.42;
        gift.baseScale = gift.scale || 1;
    };

    /** A buddy balances the gift on its head (0.85 s, then it bursts into hearts). */
    System.prototype.giftCarried = function (gift) {
        gift.state = 'carried';
        gift.animT0 = this.scene.t;
        gift.scale = 0.75;
    };

    /**
     * The unwrapping (click or a buddy opening it, SnowScene.swift:613-622, 671): the box pops
     * to 1.5x over 0.14 s, fades over 0.22 s and is gone; an 8-heart burst at (x, y + 10).
     * Returns {style} for the caller (the buddies spawn the mini prize, their side of it).
     */
    System.prototype.giftUnwrap = function (gift, x, y) {
        if (gift.state === 'dying')
            return {style: gift.style};
        const idx = this.gifts.indexOf(gift);
        if (idx < 0)
            return {style: gift.style};
        const s = this.scene;
        gift.state = 'dying';
        gift.animT0 = s.t;
        gift.restingPile = null;
        s.particles.spawnBurst(gift.x, gift.y + 10, true);
        return {style: gift.style};
    };

    /** Tree physics and easing (stepTrees, 711-810). The scene skips this in fullscreen. */
    System.prototype.stepTrees = function (dt) {
        const s = this.scene;
        const posBlend = 1 - Math.pow(0.0004, dt);      // 712
        const scaleBlend = 1 - Math.pow(0.003, dt);     // 713
        const t = s.t;
        for (let i = this.trees.length - 1; i >= 0; i--) {
            const tr = this.trees[i];
            if (tr.removing) {
                // scale -> 0.05, rotate +0.55, fade, all over 0.24 s after the stagger (560-568)
                const k = t - tr.removeT0;
                if (k >= 0 && !tr.removeBurst) {
                    tr.removeBurst = true;
                    s.particles.spawnBurst(tr.x, tr.y + 34, true);
                }
                if (k >= 0.24) {
                    this.trees.splice(i, 1);
                    continue;
                }
                if (k >= 0)
                    tr.removeP = Math.min(1, k / 0.24);    // scale -> 0.05, rotate +0.55, fade
                continue;
            }
            if (tr === this.draggedTree)
                continue;
            if (tr.falling) {
                const prevY = tr.y;
                tr.vy -= GRAVITY * 0.65 * dt;           // 718
                tr.x += tr.vx * dt;
                tr.y += tr.vy * dt;
                tr.rot += tr.rotVel * dt;
                let landed = false;
                if (tr.vy < 0) {
                    // A window pile (719-730): wide enough, inset 16, the column visible,
                    // the base crossing the topY-4 .. topY-1 band.
                    for (let w = 0; w < s.windows.length; w++) {
                        const wp = s.windows[w].pile;
                        if (!wp || wp.width <= 70)
                            continue;
                        if (tr.x < wp.minX + 16 || tr.x > wp.minX + wp.width - 16)
                            continue;
                        const c = wp.colAt(tr.x);
                        if (c < 0 || wp.occ[c])
                            continue;
                        if (!(prevY >= wp.topY - 4 && tr.y <= wp.topY - 1))
                            continue;
                        tr.windowPile = wp;
                        tr.windowOffsetX = tr.x - wp.minX;
                        tr.baseScale = 0.80;
                        tr.targetScale = tr.baseScale * (1.0 + tr.giftsHung.length * 0.14);
                        tr.targetX = tr.x;
                        tr.targetY = wp.topY - 1;
                        tr.y = tr.targetY;
                        landed = true;
                        break;
                    }
                }
                if (landed) {
                    tr.falling = false;
                    tr.vx = 0;
                    tr.vy = 0;
                    tr.rotVel = 0;
                    tr.rotEaseT0 = t;
                    tr.rotFrom = tr.rot;
                    for (let k = 0; k < 8; k++) {
                        s.particles.spawnClump(tr.x + s.rnd(-16, 16), tr.y + 6,
                            s.rnd(-90, 90), s.rnd(50, 140), {sourceID: -3, discardOnLanding: true});
                    }
                } else if (tr.y <= 2) {
                    // The ground (741-756), baseScale 1.12.
                    tr.y = 2;
                    tr.falling = false;
                    tr.windowPile = null;
                    tr.baseScale = 1.12;
                    tr.targetScale = tr.baseScale * (1.0 + tr.giftsHung.length * 0.14);
                    tr.vx = 0;
                    tr.vy = 0;
                    tr.rotVel = 0;
                    tr.rotEaseT0 = t;
                    tr.rotFrom = tr.rot;
                    tr.targetX = clamp(tr.x, 36, s.width - 36);
                    tr.targetY = 2;
                    tr.anchorFrac = tr.targetX / Math.max(1, s.width);
                    for (let k = 0; k < 8; k++) {
                        s.particles.spawnClump(tr.x + s.rnd(-16, 16), 8,
                            s.rnd(-90, 90), s.rnd(50, 140), {sourceID: -3, discardOnLanding: true});
                    }
                }
            } else {
                // A parked tree follows its window pile; a pile that vanished drops it (759-771).
                if (tr.windowPile) {
                    const wp = tr.windowPile;
                    let alive = false;
                    for (let w = 0; w < s.windows.length; w++) {
                        if (s.windows[w].pile === wp) {
                            alive = true;
                            break;
                        }
                    }
                    if (alive && tr.windowOffsetX >= 12 && tr.windowOffsetX <= wp.width - 12) {
                        tr.targetX = wp.minX + tr.windowOffsetX;
                        tr.targetY = wp.topY - 1;
                        const c = wp.colAt(tr.targetX);
                        tr.hidden = c >= 0 ? !!wp.occ[c] : false;
                    } else {
                        tr.windowPile = null;
                        tr.hidden = false;
                        tr.falling = true;
                        tr.vx = s.rnd(-30, 30);
                        tr.vy = 25;
                        tr.rotVel = s.rnd(-1.2, 1.2);
                    }
                }
                tr.x += (tr.targetX - tr.x) * posBlend;
                tr.y += (tr.targetY - tr.y) * posBlend;
            }
            if (Math.abs(tr.currentScale - tr.targetScale) > 0.002)
                tr.currentScale += (tr.targetScale - tr.currentScale) * scaleBlend;
            // The rotate-to-0 ease after a landing (0.22 s).
            if (tr.rotEaseT0 >= 0) {
                const p = Math.min(1, (t - tr.rotEaseT0) / 0.22);
                tr.rot = tr.rotFrom * (1 - p);
                if (p >= 1)
                    tr.rotEaseT0 = -1;
            }
            // The tap wobble (591-596): rotate to 0.11 (0.08 s), -0.11 (0.10), 0.06 (0.08), 0 (0.08).
            const tw = t - tr.tapT0;
            if (tw >= 0 && tw < 0.34) {
                if (tw < 0.08)
                    tr.tapRot = 0.11 * (tw / 0.08);
                else if (tw < 0.18)
                    tr.tapRot = 0.11 + (-0.11 - 0.11) * ((tw - 0.08) / 0.10);
                else if (tw < 0.26)
                    tr.tapRot = -0.11 + (0.06 + 0.11) * ((tw - 0.18) / 0.08);
                else
                    tr.tapRot = 0.06 * (1 - (tw - 0.26) / 0.08);
            } else {
                tr.tapRot = 0;
            }
            // The 9-gift dump (667-697): hearts at the top, the gifts fall again.
            if (tr.dumpT0 >= 0 && t >= tr.dumpT0) {
                tr.dumpT0 = -1;
                const sc = tr.currentScale;
                s.particles.spawnBurst(tr.x, tr.y + 62 * sc, true);
                const hung = tr.giftsHung;
                tr.giftsHung = [];
                tr.hungInWave = 0;
                for (let g = 0; g < hung.length; g++) {
                    const slot = Festive.TREE_SLOTS[hung[g].slotIdx % 9];
                    this._spawnGift({
                        x: tr.x + slot[0] * sc, y: tr.y + slot[1] * sc,
                        vx: s.rnd(-95, 95), vy: s.rnd(90, 175),
                        rotVel: s.rnd(-4.5, 4.5),
                        style: g % 4, waveID: 0, scale: 0.76,
                    });
                }
                tr.targetScale = tr.baseScale;
            }
        }
    };

    // ----- gifts (2032-2127) ----------------------------------------------------------------------

    const GIFT_SIZES = [[18, 16], [21, 15], [16, 19], [20, 18]];   // w x h per style (1949-1954)

    /** One falling/resting gift box. opts as in the drops: x, y, vx, vy, rotVel, style, waveID, scale. */
    System.prototype._spawnGift = function (opts) {
        const size = GIFT_SIZES[opts.style % 4];
        const scale = opts.scale !== undefined ? opts.scale : 1;
        const g = {
            x: opts.x, y: opts.y,
            vx: opts.vx || 0, vy: opts.vy || 0,
            rot: 0, rotVel: opts.rotVel || 0,
            style: opts.style % 4,
            scale: scale,
            halfH: (size[1] / 2) * scale,     // 2030: makeChristmasGiftBox returns halfH = h/2
            waveID: opts.waveID || 0,
            state: 'fall',                    // 'fall' | 'rest' | 'dying' | 'toSnowman' | 'carried'
            bounced: false,
            restingPile: null,
            hidden: false,
            restAge: 0,
            animT0: 0,
            claimed: false,                   // a buddy is coming for it (their side of the contract)
        };
        this.gifts.push(g);
        return g;
    };

    /**
     * stepSantaGifts (2032-2127): Santa drops batches of 2-3 gifts every 0.28 s while crossing
     * the screen; gifts fall with 0.34x gravity and the wind, bounce once when they hit hard,
     * rest on whatever snow surface catches them, follow their pile, and fade after 36 s.
     */
    System.prototype._stepGifts = function (dt) {
        const s = this.scene;
        const t = s.t;
        // 1) dropping (2034-2064)
        if (this.reindeer && this.santaDropActiveThisFlight) {
            const rx = this.reindeer.x;
            const ry = this.reindeer.y;
            if (rx > 10 && rx < s.width - 10) {
                this.santaDropAcc += dt;
                if (this.santaDropAcc >= 0.28) {
                    this.santaDropAcc = 0;
                    const batch = s.rand() < 0.5 ? 2 : 3;         // Int.random(in: 2...3)
                    for (let b = 0; b < batch; b++) {
                        if (this.gifts.length >= 72)               // the live-gift cap
                            break;
                        const style = Math.floor(s.rand() * 4);
                        const dir = this.reindeerDir;
                        this._spawnGift({
                            x: rx - dir * s.rnd(32, 58) + s.rnd(-12, 12),
                            y: ry - s.rnd(4, 14),
                            vx: dir * s.rnd(-55, 75) + s.rnd(-45, 45),
                            vy: s.rnd(20, 95),
                            rotVel: s.rnd(-3.4, 3.4),
                            style: style,
                            waveID: this.reindeer.waveID,
                        });
                    }
                    s.particles.spawnBurst(rx - dirx(this.reindeerDir) * 44, ry - 2, true);
                }
            }
        }
        // 2) physics (2067-2126)
        for (let i = this.gifts.length - 1; i >= 0; i--) {
            const g = this.gifts[i];
            if (g.state === 'dying') {
                // the unwrap pop is quick (0.22-0.24 s); the 36 s old-age fade takes 0.8 s
                if (t - g.animT0 >= (g.dieSlow ? 0.8 : 0.24))
                    this.gifts.splice(i, 1);
                continue;
            }
            if (g.state === 'toSnowman') {
                const p = Math.min(1, (t - g.animT0) / g.animDur);
                const e = easeOut(p);
                g.x = g.animFrom.x + (g.animTo.x - g.animFrom.x) * e;
                g.y = g.animFrom.y + (g.animTo.y - g.animFrom.y) * e;
                g.scale = g.baseScale + (0.6 - g.baseScale) * e;
                if (p >= 1)
                    this.gifts.splice(i, 1);
                continue;
            }
            if (g.state === 'carried') {
                if (t - g.animT0 >= 0.85) {
                    s.particles.spawnBurst(g.x, g.y, true);
                    this.gifts.splice(i, 1);
                }
                continue;
            }
            if (g.state === 'fall') {
                const prevY = g.y;
                g.vy -= GRAVITY * 0.34 * dt;                      // 2072
                g.vx += s.settings.windBias * 28 * dt;            // 2073
                g.x += g.vx * dt;
                g.y += g.vy * dt;
                g.rot += g.rotVel * dt;
                if (g.vy < 0) {
                    // Caught by the snow surface itself (flakes land there too): in deep snow
                    // the gift never sinks in and snaps back up.
                    const hit = s.snowSurface(g.x, prevY - g.halfH + 1, g.y - g.halfH);
                    if (hit) {
                        const pile = hit.pile;
                        const c = pile.colAt(g.x);
                        const surfaceY = (c >= 0 ? pile.surface(c) : pile.topY);
                        const sy = surfaceY + g.halfH - 1;        // 2080
                        g.y = Math.max(g.y, sy);
                        if (!g.bounced && Math.abs(g.vy) > 95) {
                            g.bounced = true;                     // one bounce, 2082-2084
                            g.vy = Math.abs(g.vy) * 0.28;
                            g.vx *= 0.45;
                            g.rotVel *= 0.25;
                        } else {
                            g.state = 'rest';
                            g.restingPile = pile;
                            g.vx = 0;
                            g.vy = 0;
                            g.rotVel = 0;
                            g.rotEaseT0 = t;
                            g.rotFrom = g.rot;
                            for (let k = 0; k < 4; k++) {
                                s.particles.spawnClump(g.x + s.rnd(-6, 6), sy,
                                    s.rnd(-50, 50), s.rnd(30, 80), {sourceID: -3, discardOnLanding: true});
                            }
                        }
                    }
                }
                if (g.y < -45 || g.x < -60 || g.x > s.width + 60)    // off-screen: gone (2100)
                    this.gifts.splice(i, 1);
            } else if (g.state === 'rest') {
                const rp = g.restingPile;
                // The pile is gone (the window closed): the gift drops again (2109-2116).
                let valid = rp === s.ground;
                if (!valid) {
                    for (let w = 0; w < s.windows.length; w++) {
                        if (s.windows[w].pile === rp) {
                            valid = true;
                            break;
                        }
                    }
                }
                const c = valid ? rp.colAt(g.x) : -1;
                if (valid && c >= 0) {
                    // Once resting it stays put (the macOS original): snow may well pile up
                    // around it, but it never hops.
                    g.hidden = !!rp.occ[c];
                } else {
                    g.state = 'fall';
                    g.bounced = false;
                    g.restingPile = null;
                    g.hidden = false;
                    g.vx = s.rnd(-25, 25);
                    g.vy = 10;
                }
                g.restAge += dt;
                if (g.restAge > 36.0) {                          // 36 s on the snow, then gone (2118-2121)
                    g.state = 'dying';
                    g.animT0 = t;
                    g.dieSlow = true;                            // the 0.8 s fade
                    g.restingPile = null;
                }
            }
            // The rotate-to-0 settle ease (0.14 s, 2088).
            if (g.rotEaseT0 !== undefined && g.rotEaseT0 >= 0) {
                const p = Math.min(1, (t - g.rotEaseT0) / 0.14);
                g.rot = g.rotFrom * (1 - p);
                if (p >= 1)
                    g.rotEaseT0 = -1;
            }
        }
    };

    function dirx(dir) {
        return dir >= 0 ? 1 : -1;
    }

    /**
     * A dragged window shakes loose what rests on it (pileYanked, SnowScene.swift:1556-1566):
     * gifts within 6 pt of the pile edge or on a fast yank fall again with a share of the speed.
     * (Not in CONTRACT.md, but scene.js calls it — same as the buddies' hook.)
     */
    System.prototype.pileYanked = function (pile, minX, width, speed, vx, vy) {
        const s = this.scene;
        for (let i = 0; i < this.gifts.length; i++) {
            const g = this.gifts[i];
            if (g.state !== 'rest' || g.restingPile !== pile)
                continue;
            const nearEdge = g.x < pile.minX + 6 || g.x > pile.minX + pile.width - 6;
            if (!nearEdge && speed <= 220)
                continue;
            g.state = 'fall';
            g.bounced = false;
            g.restingPile = null;
            g.hidden = false;
            g.vx = clamp(vx * 0.2, -180, 180);
            g.vy = 20;
        }
        // A fast yank (> 320 pt/s) also throws the trees parked on the pile (SnowScene.swift:1567-1573).
        if (speed > 320) {
            for (let i = 0; i < this.trees.length; i++) {
                const tr = this.trees[i];
                if (tr.falling || tr.removing || tr.windowPile !== pile)
                    continue;
                tr.windowPile = null;
                tr.hidden = false;
                tr.falling = true;
                tr.vx = clamp(vx * 0.2, -160, 160);
                tr.vy = 40;
            }
        }
    };

    // ----- the reindeer and Santa (1619-2030) ------------------------------------------------------

    /**
     * startReindeer (1619-1658). `flight` (optional, from the scheduler, MultiDisplay.swift
     * 615-628): {leftToRight, withSanta, santaDropsGifts, santaFlightNumber, quiet} — shared by
     * every display so they fly together; without one the parameters are drawn here, with
     * santa deciding per `santa` (true/false, or null/undefined = the setting).
     */
    System.prototype.fly = function (santa, forced, flight) {
        const s = this.scene;
        if (forced) {
            this._removeReindeer();
        } else {
            if (this.cleanupActive || this.reindeer)
                return false;
        }
        if (!flight) {
            const withSanta = santa === undefined || santa === null ? s.settings.santaWithReindeer : !!santa;
            let drops = false;
            let number = 0;
            if (withSanta) {
                this._waveCounter++;
                number = this._waveCounter;
                drops = s.rand() < 0.98;      // the first Santa flight's drop chance (MultiDisplay.swift:624)
            }
            flight = {
                leftToRight: s.rand() < 0.5,
                withSanta: withSanta,
                santaDropsGifts: drops,
                santaFlightNumber: number,
            };
        }
        const margin = flight.withSanta ? 210 : 140;        // 1638
        const y = s.rnd(s.height * 0.78, s.height * 0.90);  // 1640
        this.reindeerDir = flight.leftToRight ? 1 : -1;
        this.santaDropActiveThisFlight = !!flight.santaDropsGifts;
        this.santaDropAcc = 0.22;                           // 1631: first drop 0.06 s in
        this.reindeer = {
            leftToRight: flight.leftToRight,
            withSanta: flight.withSanta,
            waveID: flight.santaFlightNumber || 0,
            x0: flight.leftToRight ? -margin : s.width + margin,
            x1: flight.leftToRight ? s.width + margin : -margin,
            x: 0, y: y,
            born: s.t,
            dur: s.settings.reindeerFlightDuration,         // 9.0 s, 1644
            wobbleY: 0, sparkleAcc: 0,
        };
        this.reindeer.x = this.reindeer.x0;
        if (!flight.quiet) {
            // One chime per flight (spec §1.5): Santa's arrival, or the bells on deer-only
            // flights; scene.sound() gates on the sound-effects and jingle settings.
            s.sound(flight.withSanta ? 'santa' : 'bells');
        }
        return true;
    };

    System.prototype._removeReindeer = function () {
        this.reindeer = null;
        this.santaDropActiveThisFlight = false;
    };

    System.prototype.hasReindeer = function () {
        return !!this.reindeer;
    };

    /**
     * The sleigh's flight (1638-1656): a straight horizontal line over 9 s with sine
     * ease-in-out, the ±6 pt wobble (triangle wave, period 1.5 s), plus the gold sparkle
     * trail every 0.09 s while Santa is aboard (1912-1935).
     */
    System.prototype._stepReindeer = function (dt) {
        const r = this.reindeer;
        if (!r)
            return;
        const s = this.scene;
        const t = s.t;
        const age = t - r.born;
        if (age >= r.dur) {
            this._removeReindeer();
            return;
        }
        const p = easeInOut(age / r.dur);
        r.x = r.x0 + (r.x1 - r.x0) * p;
        // The wobble: 6 x (+6 in 0.75 s, -6 in 0.75 s), linear — a triangle wave.
        r.wobbleY = 6 * triUp(age, 1.5) * (age < r.dur ? 1 : 0);
        if (r.withSanta) {
            r.sparkleAcc = (r.sparkleAcc || 0) + dt;
            while (r.sparkleAcc >= 0.09) {
                r.sparkleAcc -= 0.09;
                const xScale = this.reindeerDir;
                this._sparkles.push({
                    x: r.x - xScale * s.rnd(68, 92), y: r.y + s.rnd(-22, 16),
                    vx: -xScale * s.rnd(24, 52), vy: s.rnd(-20, 12),
                    r: s.rnd(1.4, 3.0), born: t, dur: 0.55,
                    // gold or icy white-blue (1917-1919)
                    color: s.rand() < 0.5 ? [1.0, 0.86, 0.34] : [0.82, 0.94, 1.0],
                });
            }
        }
        for (let i = this._sparkles.length - 1; i >= 0; i--) {
            const sp = this._sparkles[i];
            if (t - sp.born >= sp.dur) {
                this._sparkles.splice(i, 1);
                continue;
            }
            sp.x += sp.vx * dt;
            sp.y += sp.vy * dt;
        }
    };

    // ----- the meteor (409-461) ---------------------------------------------------------------------

    /**
     * The christmas meteor: 1.05 s of sine ease-out along (dx, dy), trail dust every 0.06 s,
     * fading after 0.45 s. z 18 in the world — it appears even over fullscreen apps.
     */
    System.prototype.launchMeteor = function (leftToRight) {
        const s = this.scene;
        const startX = leftToRight ? s.rnd(s.width * 0.06, s.width * 0.48) : s.rnd(s.width * 0.52, s.width * 0.94);
        const startY = s.rnd(s.height * 0.70, s.height * 0.95);
        this.meteor = {
            x0: startX, y0: startY,
            x: startX, y: startY,
            dx: (leftToRight ? 1 : -1) * s.rnd(320, 500),
            dy: -s.rnd(115, 195),
            born: s.t, dur: 1.05,
            dustAcc: 0, dustLeft: 14,
        };
    };

    System.prototype._stepMeteor = function (dt) {
        const m = this.meteor;
        if (!m)
            return;
        const s = this.scene;
        const t = s.t;
        const age = t - m.born;
        if (age >= m.dur) {
            this.meteor = null;
            return;
        }
        const p = easeOut(age / m.dur);
        m.x = m.x0 + m.dx * p;
        m.y = m.y0 + m.dy * p;
        m.alpha = age < 0.45 ? 1 : Math.max(0, 1 - (age - 0.45) / 0.60);
        // Trail dust: a spark at the meteor's position every 0.06 s, 14 times (448-458).
        m.dustAcc += dt;
        while (m.dustAcc >= 0.06 && m.dustLeft > 0) {
            m.dustAcc -= 0.06;
            m.dustLeft--;
            this._fx.push({
                kind: 'mdust',
                x: m.x + s.rnd(-4, 4), y: m.y + s.rnd(-4, 4),
                r: s.rnd(1.4, 2.8),
                color: s.rand() < 0.5 ? [1.0, 0.92, 0.56] : [0.99, 0.99, 0.99],
                born: t, dur: 0.5,
            });
        }
    };

    // ----- snowplows (940-1290) -----------------------------------------------------------------------

    /**
     * groundFullness (940-949): the mean fill ratio of the visible ground columns with a cap
     * over 1 — the automatic sweep's trigger metric.
     */
    System.prototype.groundFullness = function () {
        const g = this.scene.ground;
        let sum = 0;
        let n = 0;
        for (let c = 0; c < g.n; c++) {
            if (g.occ[c] || g.caps[c] <= 1)
                continue;
            sum += g.h[c] / g.caps[c];
            n++;
        }
        return n > 0 ? sum / n : 0;
    };

    /**
     * startCleanup (951-1065): one plow per snowy surface — the ground (scale 1.0) and every
     * window-top pile (0.65), no Dock on Linux. Forced sweeps run even on bare surfaces.
     * Returns false when a sweep is already running.
     */
    System.prototype.sweep = function (force) {
        const s = this.scene;
        if (this.cleanupActive)
            return false;
        this.cleanupActive = true;
        const self = this;

        function addSweeper(pile, scale, alwaysRun, isGround) {
            let hasSnow = false;
            for (let c = 0; c < pile.n; c++) {
                if (pile.h[c] > 0.4) {
                    hasSnow = true;
                    break;
                }
            }
            if (!alwaysRun && !hasSnow)
                return;
            const margin = 78 * scale;
            let startX, endX;
            if (isGround) {
                startX = pile.minX + pile.width + margin;         // 1019
                endX = pile.minX - margin;
            } else {
                // Windows drive in from the right end of the surface and tip over the left
                // edge; they never float off the surface (1021-1023).
                startX = pile.minX + Math.max(20 * scale, pile.width - 18 * scale);
                endX = pile.minX + 4 * scale;
            }
            const baseDuration = Math.min(s.settings.sweepDuration,
                Math.max(1.8, s.settings.sweepDuration * pile.width / Math.max(1, s.width)));   // 1025
            const baseSpeed = (endX - startX) / baseDuration;
            const frontOffset = 42 * scale;                        // 1050
            const sw = {
                pile: pile,
                isGround: isGround,
                scale: scale,
                style: s.settings.plowStyle,
                x: startX, y: pile.topY,
                prevFrontX: startX - frontOffset,
                frontOffset: frontOffset,
                baseSpeed: baseSpeed,
                speed: baseSpeed * Math.max(0.45, s.settings.plowSpeedScale),   // 1054
                endX: endX,
                waveMass: 0, waveW: 0, waveH: 0,
                born: s.t,
                tumbleT0: -1, tumbleX: 0, tumbleY: 0,
                exitT0: -1,
                dead: false,
            };
            self.sweepers.push(sw);
            // Entry: fade-in over 0.16 s, a 10-dot burst at the start (1044-1048).
            s.particles.spawnBurst(startX, pile.topY + 14, false);
        }

        addSweeper(s.ground, 1.0, !!force, true);                 // 1057
        for (let i = 0; i < s.windows.length; i++) {
            const pile = s.windows[i].pile;
            if (pile)
                addSweeper(pile, 0.65, false, false);             // 1059
        }
        if (this.sweepers.length === 0) {
            this._finishCleanup();
        } else {
            s.addPlowTrip();                                      // 1060-1064
        }
        return this.sweepers.length > 0 || this.cleanupActive;
    };

    System.prototype.isCleaning = function () {
        return this.cleanupActive;
    };

    /**
     * Live livery preview (previewPlowStyle, 1068-1103): running plows repaint in place with a
     * heart burst; with none running a forced preview sweep starts.
     */
    System.prototype.previewPlowStyle = function () {
        const s = this.scene;
        if (this.cleanupActive && this.sweepers.length > 0) {
            for (let i = 0; i < this.sweepers.length; i++) {
                const sw = this.sweepers[i];
                sw.style = s.settings.plowStyle;
                s.particles.spawnBurst(sw.x, sw.y + 18, true);
            }
        } else {
            this.sweep(true);
        }
    };

    /**
     * The speed slider moved (updatePlowSpeedLive, 1105-1114): retune the in-flight plows;
     * with none running and the live preview on, start a forced preview sweep.
     */
    System.prototype.syncPlowSpeed = function () {
        const s = this.scene;
        const mul = Math.max(0.45, s.settings.plowSpeedScale);
        if (this.cleanupActive && this.sweepers.length > 0) {
            for (let i = 0; i < this.sweepers.length; i++)
                this.sweepers[i].speed = this.sweepers[i].baseSpeed * mul;
        } else if (s.settings.plowLivePreview) {
            this.sweep(true);
        }
    };

    /**
     * Wipe the columns the blade passed (burstCleanupColumns, 1124-1152): every column with
     * h > 0.4 becomes hh/4.5 clumps of powder flying up-left (they never settle again);
     * returns how much snow was gathered into the pushed wave.
     */
    System.prototype._burstColumns = function (pile, from, to, budget) {
        const s = this.scene;
        const loX = Math.min(from, to);
        const hiX = Math.max(from, to);
        let gathered = 0;
        for (let c = 0; c < pile.n; c++) {
            const x = pile.colX(c);
            if (x < loX || x >= hiX || pile.occ[c] || pile.h[c] <= 0.4)
                continue;
            const hh = pile.h[c];
            gathered += hh;
            pile.setColumn(c, 0);
            let amount = hh / 4.5;
            while (amount > 0 && budget.v > 0) {
                if (amount < 1 && s.rand() > amount)
                    break;
                s.particles.spawnClump(x + s.rnd(-2, 2), pile.topY + s.rnd(0, Math.min(14, hh)),
                    s.rnd(-320, -140), s.rnd(90, 220),
                    {size: s.rnd(2.5, 5), canSettle: false, discardOnLanding: true, sourceID: pile.ownerId});
                amount -= 1;
                budget.v -= 1;
            }
        }
        return gathered;
    };

    /**
     * finishCleanup (1175-1198): the grace window in which landing flakes do not deposit,
     * every pile on the scene cleared, the plows gone.
     */
    System.prototype._finishCleanup = function () {
        const s = this.scene;
        this.cleanupActive = false;
        this.cleanupGraceUntil = s.t + 1.2;
        const piles = s.piles();
        for (let i = 0; i < piles.length; i++)
            piles[i].clear();
        this.sweepers.length = 0;
    };

    /**
     * stepCleanup (1200-1290): the plows drive right to left at constant speed, the blade
     * wipes the columns it passes, snowballs and snowmen in the path burst, the wave of
     * pushed snow grows and sheds over the left edge of window piles, and at the end the
     * window plows tumble off the edge while the ground plow fades out.
     */
    System.prototype._stepCleanup = function (dt) {
        const s = this.scene;
        const t = s.t;
        if (this.sweepers.length === 0) {
            if (this.cleanupActive)
                this._finishCleanup();
            return;
        }
        const flakeCount = s.flakes ? (s.flakes.count || 0) : 0;
        const budget = {v: Math.max(0, s.settings.maxClumps - flakeCount + s.settings.effectiveTargetFlakes)};  // 1202
        for (let i = this.sweepers.length - 1; i >= 0; i--) {
            const sw = this.sweepers[i];
            if (sw.dead) {
                // The tumble-off-the-edge animation (1272-1280) or the ground fade (1282).
                if (t - sw.exitT0 >= 0.72)
                    this.sweepers.splice(i, 1);
                continue;
            }
            const pile = sw.pile;
            // A pile whose window closed mid-sweep: the plow fades out early (1205-1208).
            let pileAlive = pile === s.ground;
            if (!pileAlive) {
                for (let w = 0; w < s.windows.length; w++) {
                    if (s.windows[w].pile === pile) {
                        pileAlive = true;
                        break;
                    }
                }
            }
            if (!pileAlive) {
                sw.dead = true;
                sw.exitT0 = t - 0.52;      // only the fade remains of the animation
                continue;
            }
            sw.x += sw.speed * dt;
            const front = sw.x - sw.frontOffset;
            const gathered = this._burstColumns(pile, sw.prevFrontX, front, budget);
            if (s.balls && s.balls.poofOnPile)
                s.balls.poofOnPile(pile, sw.prevFrontX, front, -340, -180);   // 1154-1173
            sw.prevFrontX = front;
            // The pushed wave (1220-1249): mass up to 32, decaying, growing with what was wiped.
            let waveM = Math.max(0, Math.min(32, sw.waveMass * (1 - dt * 1.4) + gathered * 0.28));
            let w = 18 + waveM * 1.5;
            const h = 5 + waveM * 0.72;
            if (!sw.isGround) {
                // Near the window's left edge the wave sheds snow that cascades down and
                // settles on whatever lies below (1226-1237).
                const sc = Math.max(0.2, sw.scale);
                const maxLocalX = (sw.x - pile.minX) / sc;
                if (maxLocalX < 37 + w) {
                    const shed = Math.min(waveM, Math.max(4.0, waveM * 9.0) * dt);
                    waveM = Math.max(0, waveM - shed);
                    const dropCount = Math.min(6, Math.max(1, Math.ceil(shed * 0.9)));
                    for (let d = 0; d < dropCount && budget.v > 0; d++) {
                        s.particles.spawnClump(pile.minX - s.rnd(0, 6), pile.topY + s.rnd(0, 8),
                            s.rnd(-95, -22), s.rnd(-35, 35),
                            {sourceID: -3, canSettle: true, settleBelowY: pile.topY});
                        budget.v -= 1;
                    }
                    w = Math.max(0, Math.min(w, maxLocalX - 37));
                }
            }
            sw.waveMass = waveM;
            sw.waveW = waveM > 0.6 && w >= 3 ? w : 0;
            sw.waveH = h;
            // Buddies jump out of the way (SnowScene+Buddies.swift:1207-1217).
            if (s.buddies && s.buddies.dodge)
                s.buddies.dodge(sw.x, sw.y);
            if (sw.x <= sw.endX) {
                sw.dead = true;
                sw.exitT0 = t;
                sw.tumbleT0 = t;
                sw.tumbleX = sw.x;
                sw.tumbleY = sw.y;
                if (!sw.isGround) {
                    // The remaining snow cascades off the edge in 12 settling clumps (1263-1266),
                    // a burst, and the plow tumbles off the ledge.
                    for (let d = 0; d < 12; d++) {
                        s.particles.spawnClump(pile.minX + s.rnd(-5, 4), pile.topY + s.rnd(2, 12),
                            s.rnd(-110, -25), s.rnd(-20, 65),
                            {sourceID: -3, canSettle: true, settleBelowY: pile.topY});
                    }
                    s.particles.spawnBurst(sw.x - 10, sw.y + 12, false);
                    sw.waveW = 0;
                }
            }
        }
        // finishCleanup waits for the exits to complete: the sweepers array empties first.
        if (this.sweepers.length === 0 && this.cleanupActive)
            this._finishCleanup();
    };

    // ----- the frame --------------------------------------------------------------------------------

    /** Garlands, the sleigh with its gifts, the meteor — also over fullscreen apps. */
    System.prototype.stepEarly = function (dt) {
        this._stepGarlands(dt);
        this._stepReindeer(dt);
        this._stepGifts(dt);
        this._stepMeteor(dt);
        // Generic short-lived effects (sparkles, the combo ring, meteor dust).
        const t = this.scene.t;
        for (let i = this._fx.length - 1; i >= 0; i--) {
            if (t - this._fx[i].born >= this._fx[i].dur)
                this._fx.splice(i, 1);
        }
    };

    /** The plows. */
    System.prototype.stepLate = function (dt) {
        this._stepCleanup(dt);
    };

    // ----- input --------------------------------------------------------------------------------------

    /** Pointer regions: one per resting/falling gift (r 22) and per tree. */
    System.prototype.hitRegions = function (out) {
        for (let i = 0; i < this.gifts.length; i++) {
            const g = this.gifts[i];
            if (g.hidden || g.state === 'dying' || g.state === 'toSnowman' || g.claimed)
                continue;
            out.push({x: g.x - 22, y: g.y - 22, w: 44, h: 44});
        }
        for (let i = 0; i < this.trees.length; i++) {
            const tr = this.trees[i];
            if (tr.removing || tr.falling || tr.hidden)
                continue;
            const hw = TREE_HIT_HW * tr.currentScale;
            const h = TREE_HIT_H * tr.currentScale;
            out.push({x: tr.x - hw, y: tr.y, w: 2 * hw, h: h});
        }
    };

    /** The gift under the pointer (SnowScene.swift:613-622): within 22 pt, not claimed. */
    System.prototype._giftAt = function (x, y) {
        for (let i = this.gifts.length - 1; i >= 0; i--) {
            const g = this.gifts[i];
            if (g.hidden || g.claimed || g.state === 'dying' || g.state === 'toSnowman' || g.state === 'carried')
                continue;
            if (Math.hypot(x - g.x, y - g.y) <= 22)
                return g;
        }
        return null;
    };

    System.prototype.press = function (x, y) {
        // A click on a gift unwraps it (671).
        const g = this._giftAt(x, y);
        if (g) {
            this.giftUnwrap(g, x, y);
            return true;
        }
        const tr = this.treeAt(x, y);
        if (!tr)
            return false;
        // Grab the tree (SnowScene.swift:752-800: drag re-parks it, a short release is a tap).
        this.draggedTree = tr;
        this._dragOffset.x = tr.x - x;
        this._dragOffset.y = tr.y - y;
        this._pressPos.x = x;
        this._pressPos.y = y;
        tr.falling = false;
        tr.vx = 0;
        tr.vy = 0;
        tr.rotVel = 0;
        return true;
    };

    System.prototype.drag = function (x, y) {
        const tr = this.draggedTree;
        if (!tr)
            return;
        tr.x = x + this._dragOffset.x;
        tr.y = y + this._dragOffset.y;
        tr.targetX = tr.x;
        tr.targetY = tr.y;
    };

    System.prototype.release = function (x, y) {
        const tr = this.draggedTree;
        if (!tr)
            return;
        this.draggedTree = null;
        if (Math.hypot(x - this._pressPos.x, y - this._pressPos.y) <= 8) {
            // A tap: shake, hearts, the combo.
            this.tapTree(tr);
            return;
        }
        // Dropped elsewhere: it falls and lands on a window pile or the ground (752-800).
        tr.windowPile = null;
        tr.hidden = false;
        tr.falling = true;
        tr.vx = 0;
        tr.vy = 0;
        tr.rotVel = 0;
    };

    // ----- actions (1478-1567) -------------------------------------------------------------------------

    /**
     * "摇落积雪" (shakeItOff, 1543-1560): every pile is released as clumps and cleared
     * (windows ±260 / 260-440, the ground ±220 / 280-460), every resting ball drops and bursts.
     */
    System.prototype.shakeItOff = function () {
        const s = this.scene;
        for (let i = 0; i < s.windows.length; i++) {
            const pile = s.windows[i].pile;
            if (pile)
                this._releasePileAsClumps(pile, s.rnd(-260, 260), s.rnd(260, 440));
        }
        this._releasePileAsClumps(s.ground, s.rnd(-220, 220), s.rnd(280, 460));
        if (s.balls && s.balls.dropAll)
            s.balls.dropAll();
    };

    System.prototype._releasePileAsClumps = function (pile, vx, vy) {
        const s = this.scene;
        const budget = Math.max(0, s.settings.maxClumps - s.particles.count);
        const clumps = pile.release({x: vx, y: vy}, budget, () => s.rand());
        for (let i = 0; i < clumps.length; i++) {
            const c = clumps[i];
            s.particles.spawnClump(c.x, c.y, c.vx, c.vy,
                {canSettle: true, settleBelowY: pile.topY, sourceID: pile.ownerId});
        }
        pile.clear();
    };

    /**
     * "暴雪爆发" (snowBurst, 1562-1567): a burst of extra flakes above the top edge. The Linux
     * flake simulation's burst() takes the count directly; the port brief pins it at 180.
     */
    System.prototype.snowBurst = function () {
        const s = this.scene;
        if (s.flakes && s.flakes.burst)
            s.flakes.burst(180);
    };

    /** "⏸ 暂停" / the computer-wide clear: plows, the sleigh and the gifts go, piles are the scene's job. */
    System.prototype.clearAll = function () {
        this.sweepers.length = 0;
        this.cleanupActive = false;
        this.cleanupGraceUntil = this.scene.t;
        this._removeReindeer();
        this.gifts.length = 0;
        this._sparkles.length = 0;
        this.meteor = null;
    };

    // ----- settings, fullscreen, windows ---------------------------------------------------------------

    /** The settings snapshot changed: rebuild what depends on them (garlands, trees). */
    System.prototype.syncSettings = function () {
        const s = this.scene.settings;
        const w = this._setWatched;
        if (w.garlandsEnabled !== s.garlandsEnabled || w.garlandPreset !== s.garlandPreset) {
            w.garlandsEnabled = s.garlandsEnabled;
            w.garlandPreset = s.garlandPreset;
            this._rebuildGarlands();
        }
        if (w.treesEnabled !== s.christmasTreesEnabled || w.treePlacement !== s.christmasTreePlacement) {
            w.treesEnabled = s.christmasTreesEnabled;
            w.treePlacement = s.christmasTreePlacement;
            this._rebuildTrees();
        }
    };

    /**
     * A fullscreen app appeared/left (SnowScene.swift:502-573): trees and garlands hide, the
     * sleigh and the falling gifts are removed, resting gifts hide, the plows are cancelled
     * (the piles keep their snow). The top garland and the meteors stay.
     */
    System.prototype.setFullscreen = function (fullscreen) {
        if (fullscreen === this._fullscreen)
            return;
        this._fullscreen = fullscreen;
        const s = this.scene;
        if (fullscreen) {
            for (let i = 0; i < this.trees.length; i++)
                this.trees[i].hidden = true;
            this.windowGarlands = {};
            this._removeReindeer();
            for (let i = this.gifts.length - 1; i >= 0; i--) {
                const g = this.gifts[i];
                if (g.state === 'fall')
                    this.gifts.splice(i, 1);
                else
                    g.hidden = true;
            }
            this.sweepers.length = 0;
            this.cleanupActive = false;
        } else {
            for (let i = 0; i < this.trees.length; i++) {
                const tr = this.trees[i];
                tr.hidden = false;
            }
            for (let i = 0; i < this.gifts.length; i++)
                this.gifts[i].hidden = false;
            this._syncWindowGarlands();
            this._syncTreeTargets();
        }
    };

    /** The window list changed: the garlands re-clip. */
    System.prototype.syncWindows = function () {
        this._syncWindowGarlands();
    };

    // ----- drawing --------------------------------------------------------------------------------------

    function art() {
        return Festive.Art;
    }

    /** The night-sky band (drawn first, z -5; SnowScene.swift:326-344). */
    System.prototype.drawNight = function (cr) {
        const A = art();
        if (!A)
            return;
        A.drawNight(cr, this.scene.width, this.scene.height);
    };

    /** Window-top garlands (z 5.4), clipped against the windows in front. */
    System.prototype.drawWindowGarlands = function (cr) {
        const A = art();
        if (!A)
            return;
        for (const id of Object.keys(this.windowGarlands)) {
            const g = this.windowGarlands[id];
            if (!g.hidden)
                A.drawGarland(cr, g);
        }
    };

    System.prototype.drawTrees = function (cr) {
        const A = art();
        if (!A)
            return;
        const t = this.scene.t;
        for (let i = 0; i < this.trees.length; i++) {
            const tr = this.trees[i];
            if (tr.hidden)
                continue;
            A.drawTree(cr, tr, t);
        }
    };

    /** The dropped gift boxes (z 7.2). */
    System.prototype.drawGifts = function (cr) {
        const A = art();
        if (!A)
            return;
        const t = this.scene.t;
        for (let i = 0; i < this.gifts.length; i++) {
            const g = this.gifts[i];
            if (g.hidden)
                continue;
            let alpha = 1;
            let scale = g.scale;
            if (g.state === 'dying') {
                const age = t - g.animT0;
                if (g.dieSlow) {
                    alpha = Math.max(0, 1 - age / 0.8);          // the 36 s fade (2118-2121)
                } else {
                    // The unwrap pop: 1.5x over 0.14 s, fading over 0.22 s (671).
                    scale = g.scale * (1 + 0.5 * Math.min(1, age / 0.14));
                    alpha = Math.max(0, 1 - age / 0.22);
                }
            }
            A.drawGift(cr, g.x, g.y, g.rot, scale, g.style, alpha);
        }
    };

    /**
     * The top garland and the meteor (drawn near the end, z 20/18), plus the small effects:
     * garland sparkles, tap-combo rings, meteor dust.
     */
    System.prototype.drawTop = function (cr) {
        const A = art();
        if (!A)
            return;
        const t = this.scene.t;
        if (this.topGarland && !this.topGarland.hidden)
            A.drawGarland(cr, this.topGarland);
        if (this.meteor)
            A.drawMeteor(cr, this.meteor);
        for (let i = 0; i < this._fx.length; i++)
            A.drawFx(cr, this._fx[i], t);
    };

    /** The plows with their pushed waves, the sleigh's sparkle trail, the reindeer (z 500-600). */
    System.prototype.drawPlows = function (cr) {
        const A = art();
        if (!A)
            return;
        const s = this.scene;
        const t = s.t;
        for (let i = 0; i < this.sweepers.length; i++) {
            const sw = this.sweepers[i];
            // The exit animation pose (1272-1282).
            let alpha = 1;
            let rot = 0;
            let scaleK = 1;
            let x = sw.x;
            let y = sw.y;
            if (sw.dead) {
                const age = t - sw.exitT0;
                if (sw.isGround) {
                    alpha = Math.max(0, 1 - age / 0.3);
                } else {
                    const p = easeIn(Math.min(1, age / 0.72));
                    const tx = sw.tumbleX - 54 * sw.scale;
                    const ty = Math.max(-40, sw.tumbleY - 210);
                    const cx = sw.tumbleX - 24 * sw.scale;
                    const cy = sw.tumbleY - 2;
                    // quadratic bezier interpolation along the tumble arc
                    const q = p;
                    x = (1 - q) * (1 - q) * sw.tumbleX + 2 * (1 - q) * q * cx + q * q * tx;
                    y = (1 - q) * (1 - q) * sw.tumbleY + 2 * (1 - q) * q * cy + q * q * ty;
                    rot = 0.96 * p;
                    scaleK = 1 - 0.45 * p;
                    alpha = age < 0.32 ? 1 : Math.max(0, 1 - (age - 0.32) / 0.40);
                }
            } else {
                alpha = Math.min(1, (t - sw.born) / 0.16);       // the entry fade-in
            }
            A.drawPlow(cr, {
                x: x, y: y, scale: sw.scale * scaleK, rot: rot, alpha: alpha,
                style: sw.style, waveW: sw.waveW, waveH: sw.waveH, t: t,
                wheelPeriod: 0.45 / Math.max(0.5, s.settings.plowSpeedScale),
            });
        }
        // The gold sparkle trail behind Santa's sleigh (595).
        for (let i = 0; i < this._sparkles.length; i++) {
            const sp = this._sparkles[i];
            const p = (t - sp.born) / sp.dur;
            A.drawSparkle(cr, sp.x, sp.y, sp.r * (1 - 0.8 * p), Math.max(0, 1 - p), sp.color);
        }
        if (this.reindeer) {
            const r = this.reindeer;
            const age = t - r.born;
            // The rig's own bob (1938-1941): moveBy +5/-5 (a 0 -> +5 -> 0 triangle, period 0.9 s)
            // grouped with rotate-to +-0.04 (alternating targets, a linear swing).
            A.drawReindeer(cr, {
                x: r.x, y: r.y + r.wobbleY,
                flip: r.leftToRight ? 1 : -1,
                rigScale: r.withSanta ? 0.76 : 0.62,     // 1937
                rigBobY: 5 * triUp(age, 0.9),
                rigRot: 0.04 * tri(age, 0.9),
                withSanta: r.withSanta,
                t: age,
            });
        }
    };

    // ----- the computer-wide scheduler (MultiDisplay.swift:544-648) -------------------------------------

    /**
     * One TimedEventScheduler for the whole computer: activeTime only advances while at least
     * one scene is animating; meteors (countdown 18 s at launch, then rnd(20, 36) s, paused by
     * the battery saver); once per second the sweep and flight checks on the live scenes
     * (not fullscreen). hooks: {scenes() -> the live scenes, settings() -> snapshot, log()}.
     */
    function createScheduler(hooks) {
        return {
            activeTime: 0,
            lastCheckAt: 0,
            lastSweepAt: 0,
            lastFlightAt: 0,
            meteorCountdown: 18.0,               // MultiDisplay.swift:553
            santaFlightCount: 0,
            _rngState: 12345,

            /** Deterministic per-machine randomness is not required here; use the first scene's. */
            _rand(scenes) {
                if (scenes.length > 0 && scenes[0].rand)
                    return scenes[0].rand();
                // No scene yet (should not happen while animating): a local mulberry32.
                this._rngState = (this._rngState + 0x6D2B79F5) >>> 0;
                let z = this._rngState;
                z = Math.imul(z ^ (z >>> 15), z | 1);
                z ^= z + Math.imul(z ^ (z >>> 7), z | 61);
                return ((z ^ (z >>> 14)) >>> 0) / 4294967296;
            },

            tick(dt) {
                const scenes = hooks.scenes() || [];
                const settings = hooks.settings();
                const animating = [];
                for (let i = 0; i < scenes.length; i++) {
                    if (!scenes[i].paused)
                        animating.push(scenes[i]);
                }
                if (animating.length === 0)
                    return;
                dt = Math.min(Math.max(dt, 0), 0.2);         // 561: the frame-dt clamp
                this.activeTime += dt;

                // Meteors (579-585): before the live filter — every animating scene gets one,
                // fullscreen or not; the countdown sinks through the battery saver.
                this.meteorCountdown -= dt;
                if (this.meteorCountdown <= 0 && !settings.saveBattery) {
                    this.meteorCountdown = 20 + this._rand(animating) * 16;
                    const l2r = this._rand(animating) < 0.5;
                    for (let i = 0; i < animating.length; i++) {
                        if (animating[i].festive && animating[i].festive.launchMeteor)
                            animating[i].festive.launchMeteor(l2r);
                    }
                }

                if (this.activeTime - this.lastCheckAt < 1.0)   // the 1 Hz checks
                    return;
                this.lastCheckAt = this.activeTime;

                const live = [];
                for (let i = 0; i < animating.length; i++) {
                    if (!animating[i].fullscreen)
                        live.push(animating[i]);
                }
                if (live.length === 0)
                    return;
                let anyCleaning = false;
                for (let i = 0; i < live.length; i++) {
                    if (live[i].festive && live[i].festive.isCleaning && live[i].festive.isCleaning()) {
                        anyCleaning = true;
                        break;
                    }
                }
                if (anyCleaning)
                    return;

                // The automatic sweep (593-596): autoClear gates both triggers.
                if (settings.autoClear) {
                    let full = false;
                    for (let i = 0; i < live.length; i++) {
                        const f = live[i].festive;
                        if (f && f.groundFullness && f.groundFullness() >= settings.cleanupThreshold) {
                            full = true;
                            break;
                        }
                    }
                    if (full || this.activeTime - this.lastSweepAt >= settings.sweepInterval) {
                        this.lastSweepAt = this.activeTime;
                        for (let i = 0; i < live.length; i++) {
                            if (live[i].festive && live[i].festive.sweep)
                                live[i].festive.sweep(false);
                        }
                        return;      // a sweep start blocks the flight check this second (591)
                    }
                }

                // The scheduled flight (597-600, 615-628): one struct shared by every display.
                if (this.activeTime - this.lastFlightAt >= settings.reindeerInterval) {
                    let anyReindeer = false;
                    for (let i = 0; i < live.length; i++) {
                        if (live[i].festive && live[i].festive.hasReindeer && live[i].festive.hasReindeer()) {
                            anyReindeer = true;
                            break;
                        }
                    }
                    if (!anyReindeer) {
                        const withSanta = !!settings.santaWithReindeer;
                        const flight = {
                            leftToRight: this._rand(live) < 0.5,
                            withSanta: withSanta,
                            santaDropsGifts: false,
                            santaFlightNumber: this.santaFlightCount,
                        };
                        if (withSanta) {
                            this.santaFlightCount += 1;
                            const dropChance = 0.50 + 0.48 * Math.pow(0.74, this.santaFlightCount - 1);  // 624
                            flight.santaDropsGifts = this._rand(live) < dropChance;
                            flight.santaFlightNumber = this.santaFlightCount;
                        }
                        let launched = false;
                        for (let i = 0; i < live.length; i++) {
                            const f = live[i].festive;
                            if (!f || !f.fly)
                                continue;
                            // One chime per flight: the first scene plays it, the rest is quiet.
                            const fl = {
                                leftToRight: flight.leftToRight,
                                withSanta: flight.withSanta,
                                santaDropsGifts: flight.santaDropsGifts,
                                santaFlightNumber: flight.santaFlightNumber,
                                quiet: launched,
                            };
                            if (f.fly(null, false, fl))
                                launched = true;
                        }
                        if (launched)
                            this.lastFlightAt = this.activeTime;   // else retried every second
                    }
                }
            },

            /**
             * The panel buttons: a forced flight (santa true = "🎅 圣诞老人驾临", replacing a
             * reindeer in flight; null = "🦌 放飞" following the setting, non-forced) on every
             * non-paused scene — including displays under a fullscreen app (MultiDisplay.swift
             * 1354-1357).
             */
            flyNow(santa) {
                const scenes = hooks.scenes() || [];
                const settings = hooks.settings();
                const forced = santa === true;
                const withSanta = santa === true ? true : !!settings.santaWithReindeer;
                const flight = {
                    leftToRight: this._rand(scenes) < 0.5,
                    withSanta: withSanta,
                    santaDropsGifts: false,
                    santaFlightNumber: this.santaFlightCount,
                };
                if (withSanta) {
                    this.santaFlightCount += 1;
                    const dropChance = 0.50 + 0.48 * Math.pow(0.74, this.santaFlightCount - 1);
                    flight.santaDropsGifts = this._rand(scenes) < dropChance;
                    flight.santaFlightNumber = this.santaFlightCount;
                }
                let launched = false;
                for (let i = 0; i < scenes.length; i++) {
                    if (scenes[i].paused)
                        continue;
                    const f = scenes[i].festive;
                    if (!f || !f.fly)
                        continue;
                    const fl = {
                        leftToRight: flight.leftToRight,
                        withSanta: flight.withSanta,
                        santaDropsGifts: flight.santaDropsGifts,
                        santaFlightNumber: flight.santaFlightNumber,
                        quiet: launched,
                    };
                    if (f.fly(null, forced, fl))
                        launched = true;
                }
                return launched;
            },

            /** "🚜 立即铲雪": a forced sweep on every scene that is not paused and not cleaning. */
            sweepNow() {
                const scenes = hooks.scenes() || [];
                let any = false;
                for (let i = 0; i < scenes.length; i++) {
                    if (scenes[i].paused)
                        continue;
                    const f = scenes[i].festive;
                    if (f && f.sweep && !f.isCleaning()) {
                        if (f.sweep(true))
                            any = true;
                    }
                }
                if (any)
                    this.lastSweepAt = this.activeTime;
                return any;
            },
        };
    }

    // The tree gift slots in tree-local units (642-658), shared with festiveart.js.
    const TREE_SLOTS = [
        [-14, 20], [13, 23], [0, 28], [-11, 36], [11, 40], [-6, 48], [7, 52], [-3, 58], [4, 63],
    ];

    return {
        create: create,
        createScheduler: createScheduler,
        PALETTES: PALETTES,
        GIFT_SIZES: GIFT_SIZES,
        TREE_SLOTS: TREE_SLOTS,
        Art: null,          // injected: snowtale/festiveart.js's FestiveArt
    };
})();
