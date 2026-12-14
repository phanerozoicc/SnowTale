// SnowTale — the christmas buddies: six little fellows that stroll over the ground strip and
// the window ledges, hop, throw snowballs, build snowmen, unwrap Santa's gifts, man a snowball
// cannon, get grabbed and tossed, stick to the screen edges, and visit the other monitors.
//
// Classic GJS module: only top-level `var` is visible to importers. Pure logic: no GNOME
// imports, no Math.random (scene.rnd / the coordinator's own mulberry32), no wall clock
// (scene.t / the coordinator's own tick clock). Port of spec-buddies.md (the macOS app's
// SnowScene+Buddies.swift and the crew half of MultiDisplay.swift), minus the Dock: GNOME has
// none — no dock strip, no ladder, no pushing trees off the dock. Walking-off migrations enter
// the target display by parachute (the Linux port's decision).
//
// Drawing goes through Buddies.Art (snowtale/buddyart.js, injected before use):
//   Art.draw(cr, kind, pose)              pose = {hop, lean, squashX, squashY, paw, tail, wing}
//   Art.drawParachute(cr, openK)          openK = opening scale 0.15 .. 1.08 .. 1.0
//   Art.drawCannon(cr, aimAngle, fuse)    fuse = true while the fuse is still there
//   Art.drawMiniPrize(cr, kind)           kind 0..3: teddy / candy cane / star / bell
// Everything in body units facing +x; this file mirrors (dir) and scales (x1.24) itself.

var Buddies = (function () {
    'use strict';

    var KINDS = 6;
    var SPEED = [46, 38, 48, 44, 40, 52];            // SnowScene+Buddies.swift:41-43
    var LOVES_DOCK = [1, 1, 0, 0, 0, 1];             // SnowScene.swift:195 (no Dock on Linux:
                                                    // they walk the ground like the others)
    var TITLES = ['🐶 小狗', '🐧 企鹅', '🦌 麋鹿', '🧁 姜饼人', '🐻‍❄️ 北极熊', '🧝 小精灵'];
    var EMOJI = ['🐶', '🐧', '🦌', '🧁', '🐻‍❄️', '🧝'];
    var COUNT_MAX = 3;                               // per kind (AppDelegate.swift:1719)
    var TOTAL_MAX = 14;                              // whole computer (total < 14 enforced as <= 14 - 1 + 1)
    var BODY_SCALE = 1.24;                           // SnowScene+Buddies.swift:138
    var GRAVITY = 900;                               // pt/s², Cfg.gravity (ConfigAndStats.swift:15)
    var HIT_R = 34;                                  // hit circle radius (SnowScene+Buddies.swift:432-441)

    function clamp(v, lo, hi) {
        return v < lo ? lo : (v > hi ? hi : v);
    }

    function mulberry32(seed) {
        var a = seed >>> 0;
        return function () {
            a = (a + 0x6D2B79F5) >>> 0;
            var t = a;
            t = Math.imul(t ^ (t >>> 15), t | 1);
            t ^= t + Math.imul(t ^ (t >>> 7), t | 61);
            return ((t ^ (t >>> 14)) >>> 0) / 4294967296;
        };
    }

    // =====================================================================================
    // One scene's crew
    // =====================================================================================

    function createCrew(scene) {
        return new Crew(scene);
    }

    function Crew(scene) {
        this.scene = scene;
        this.list = [];
        this.dragged = null;
        this._dragTarget = {x: 0, y: 0};
        this._dragOffset = {x: 0, y: 0};
        this._dragVel = {x: 0, y: 0};
        this._downPos = {x: 0, y: 0};
        this._fullscreen = false;
    }

    /** The birth timers of every buddy (SnowScene.swift:269-273). */
    Crew.prototype._initTimers = function (b) {
        const s = this.scene;
        const offset = s.rnd(0, 2.8);
        b.timer = 1.6 + offset;
        b.snowmanCooldown = 5 + 4 * offset;
        b.treeCooldown = 2 + offset;
        b.snowmanInteractCooldown = 3 + offset;
        b.peerCooldown = 5 + offset;
        b.wallCooldown = 6;
        b.cannonCooldown = 11;
        b.lastThrowT = -10;
        b.migrateCooldown = 0;
    };

    /** A fresh buddy object with every field of SnowScene.swift:210-274 the port uses. */
    Crew.prototype._makeBuddy = function (kind) {
        const s = this.scene;
        return {
            kind: kind,
            x: 0, y: 0,                     // FEET position, scene coordinates
            dir: 1,
            speed: SPEED[kind] + s.rnd(-4, 5),  // SnowScene+Buddies.swift:44
            action: 'stroll',               // 'stroll' | 'idle' | 'throwBall' | 'buildSnowman'
            timer: 0,
            snowmanCooldown: 0, treeCooldown: 0, snowmanInteractCooldown: 0, peerCooldown: 0,
            wallCooldown: 0, cannonCooldown: 0, lastThrowT: -10, migrateCooldown: 0,
            falling: false, vx: 0, vy: 0,
            hasParachute: false, parachuteT: 0, parachuteFloat: null,
            wallSide: 0, wallTimer: 0, wallClimbDir: 1,
            windowPile: null,
            jellyWobbleT: 0,
            reactionIndex: 0, tapCount: 0, lastTapT: -10,
            spinT: -1, squashT: -1,
            rushingToGift: false, giftTarget: null,
            carryUntil: -1, carryStart: -1, celebrateStart: -1, celebrateUntil: -1,
            prize: null,                    // {kind, x, y, bornT} the unwrapped mini prize
            cannon: null, cannonActiveUntil: -10,
            tossAnimT: -10, waveT: -10,
            hitT: -10,                      // last time a cannon ball hit it
            hidden: false,
            dying: false, dieT: 0,          // the shrink-and-fade removal
            bornT: s.t, pop: false,
        };
    };

    /**
     * spawnSingleBuddy (SnowScene+Buddies.swift:22-60). On Linux there is no Dock: the dock
     * lovers use the fallback strip of the macOS code (x in 0.24W..0.76W at y = 0) and every
     * other kind its side of the ground.
     */
    Crew.prototype.spawnSingleBuddy = function (kind, nth, animatePop) {
        const s = this.scene;
        const W = s.width;
        const b = this._makeBuddy(kind);
        this._initTimers(b);
        const side = (kind === 0 || kind === 2 || (kind === 4 && nth % 2 === 0)) ? -1 : 1;  // line 27
        if (LOVES_DOCK[kind]) {
            // No Dock on Linux: dockPile is null, so dockTop = 0, dockL = 0.24W, dockW = 0.52W
            // (lines 23-25) — the lovers spawn on the ground in the middle band.
            const dockL = W * 0.24;
            const dockW = W * 0.52;
            const baseFrac = kind === 0 ? 0.20 : (kind === 5 ? 0.50 : 0.80);   // line 33
            let jitter = nth * (kind === 1 ? -0.10 : 0.10);                    // line 34
            if (animatePop)
                jitter += s.rnd(-0.06, 0.06);
            const frac = clamp(baseFrac + jitter, 0.08, 0.92);
            b.x = dockL + dockW * frac;
            b.y = 0;
        } else {
            let offset = nth * 34;
            if (animatePop)
                offset += s.rnd(0, 22);                                        // line 39
            b.x = side < 0 ? Math.min(0.42 * W, 68 + offset) : Math.max(0.58 * W, W - 68 - offset);
            b.y = 0;
        }
        b.dir = nth % 2 === 0 ? -side : side;                                  // line 45
        b.pop = !!animatePop;
        b.bornT = s.t;
        this.list.push(b);
        if (animatePop && s.particles && s.particles.spawnBurst)
            s.particles.spawnBurst(b.x, b.y + 26, true);                       // lines 55-58
        return b;
    };

    /**
     * removeSingleBuddy (lines 63-82): animated = a white burst and a 0.22 s shrink-and-fade,
     * instant otherwise (migration).
     */
    Crew.prototype.removeSingleBuddy = function (buddy, animated) {
        const s = this.scene;
        const i = this.list.indexOf(buddy);
        if (i < 0)
            return;
        if (this.dragged === buddy)
            this.dragged = null;
        if (!animated) {
            this.list.splice(i, 1);
            return;
        }
        if (s.particles && s.particles.spawnBurst)
            s.particles.spawnBurst(buddy.x, buddy.y + 22, false);
        buddy.dying = true;
        buddy.dieT = 0;
        buddy.falling = false;
        buddy.vx = buddy.vy = 0;
        buddy.wallSide = 0;
    };

    /** removeAllBuddies (line 10): instant, no animation. */
    Crew.prototype.removeAllBuddies = function () {
        this.list.length = 0;
        this.dragged = null;
    };

    /**
     * spawnMigratedBuddy (lines 86-107): a buddy that walked in from a side neighbour.
     * Kept for the contract; the Linux walk-across enters by parachute instead.
     */
    Crew.prototype.spawnMigratedBuddy = function (kind, x, y, dir) {
        const s = this.scene;
        const b = this._makeBuddy(kind);
        this._initTimers(b);
        b.x = x;
        b.dir = dir < 0 ? -1 : 1;
        b.windowPile = null;
        b.migrateCooldown = s.rnd(12, 22);                                     // line 95
        const groundTop = 0;
        if (y > groundTop + 34) {
            b.y = y;
            b.falling = true;
            b.vy = -30;
        } else {
            b.y = Math.max(groundTop, y);
        }
        this.list.push(b);
        if (s.particles && s.particles.spawnBurst)
            s.particles.spawnBurst(b.x, b.y + 22, true);
        return b;
    };

    /** spawnParachutingBuddy (lines 115-133): drops in from the top with the canopy open. */
    Crew.prototype.spawnParachutingBuddy = function (kind, x) {
        const s = this.scene;
        const b = this._makeBuddy(kind);
        this._initTimers(b);
        b.x = clamp(x, 16, s.width - 16);
        b.y = s.height - 56;                                                   // line 121
        b.vy = -35;
        b.falling = true;
        b.hasParachute = true;
        b.parachuteT = 0;
        b.windowPile = null;
        b.migrateCooldown = s.rnd(12, 22);                                     // line 125
        b.dir = b.x < s.width / 2 ? 1 : -1;
        this.list.push(b);
        if (s.particles && s.particles.spawnBurst)
            s.particles.spawnBurst(b.x, b.y - 10, true);                       // line 130
        return b;
    };

    Crew.prototype.countOfKind = function (kind) {
        let n = 0;
        for (let i = 0; i < this.list.length; i++) {
            if (this.list[i].kind === kind && !this.list[i].dying)
                n++;
        }
        return n;
    };

    /**
     * travellers (MultiDisplay.swift:812-818): buddies free to leave for another display.
     * Ground strollers are preferred; one resting on a window pile only when nobody strolls.
     */
    Crew.prototype.travellers = function (ignoreCooldown) {
        const strollers = [];
        const resting = [];
        for (let i = 0; i < this.list.length; i++) {
            const b = this.list[i];
            if (b.falling || b.dying || b === this.dragged || b.wallSide !== 0)
                continue;
            if (!ignoreCooldown && b.migrateCooldown > 0)
                continue;
            if (!b.windowPile)
                strollers.push(b);
            else
                resting.push(b);
        }
        return strollers.length > 0 ? strollers : resting;
    };

    /**
     * applyFullscreenSceneVisibility (SnowScene.swift:499-554): everything hidden and stilled
     * while a fullscreen app covers the monitor; positions and actions survive.
     */
    Crew.prototype.setFullscreen = function (fullscreen) {
        this._fullscreen = !!fullscreen;
        for (let i = 0; i < this.list.length; i++) {
            const b = this.list[i];
            if (fullscreen) {
                if (this.dragged === b)
                    this.dragged = null;
                this._removeParachute(b, false);
                b.cannonActiveUntil = -10;
                b.cannon = null;
                b.falling = false;
                b.vx = b.vy = 0;
                b.wallSide = 0;
                b.jellyWobbleT = 0;
                b.spinT = -1;
                b.squashT = -1;
            }
            b.hidden = !!fullscreen;
        }
    };

    /**
     * A plow sweeps past (x, y): every nearby buddy jumps (SnowScene+Buddies.swift:1206-1217,
     * festive.md §2) — the only plow interaction, there is no riding.
     */
    Crew.prototype.dodge = function (x, y) {
        const s = this.scene;
        for (let i = 0; i < this.list.length; i++) {
            const b = this.list[i];
            if (b.dying || b.falling || b === this.dragged || b.wallSide !== 0)
                continue;
            if (Math.abs(y - b.y) < 24 && Math.abs(x - b.x) < 62) {
                b.vy = 280;
                b.falling = true;
                b.windowPile = null;
                if (s.particles && s.particles.spawnBurst)
                    s.particles.spawnBurst(b.x, b.y + 18, false);
            }
        }
    };

    /**
     * The window a buddy was strolling on was yanked (SnowScene.swift:1547-1553): a fast drag
     * or being left past the edge throws the buddy off with a share of the window's speed.
     */
    Crew.prototype.pileYanked = function (pile, minX, width, speed, vx, vy) {
        for (let i = 0; i < this.list.length; i++) {
            const b = this.list[i];
            if (b.windowPile !== pile || b.falling || b === this.dragged)
                continue;
            if (speed > 260 || b.x < minX + 12 || b.x > minX + width - 12) {
                b.windowPile = null;
                b.falling = true;
                b.vx = clamp(vx * 0.25, -220, 220);
                b.vy = clamp(vy * 0.2, 0, 160);
                b.jellyWobbleT = 0.5;
            }
        }
    };

    // ----- input ----------------------------------------------------------------------------

    /** buddyAt (lines 432-441): radius 34, centre 22 above the feet; later-spawned win. */
    Crew.prototype.hitTest = function (x, y) {
        if (!this.scene.settings.dockBuddyEnabled)
            return null;
        for (let i = this.list.length - 1; i >= 0; i--) {
            const b = this.list[i];
            if (b.hidden || b.dying)
                continue;
            const cx = b.wallSide !== 0 ? (b.wallSide < 0 ? b.x + 22 : b.x - 22) : b.x;
            const cy = b.wallSide !== 0 ? b.y : b.y + 22;
            const dx = x - cx;
            const dy = y - cy;
            if (dx * dx + dy * dy <= HIT_R * HIT_R)
                return b;
        }
        return null;
    };

    Crew.prototype.hitRegions = function (out) {
        if (this._fullscreen || !this.scene.settings.dockBuddyEnabled)
            return;
        for (let i = 0; i < this.list.length; i++) {
            const b = this.list[i];
            if (b.hidden || b.dying)
                continue;
            out.push({x: b.x - 34, y: b.y - 12, w: 68, h: 68});
        }
    };

    /** mouseDown on a buddy (SnowScene.swift:671-688): the grab point is preserved. */
    Crew.prototype.press = function (x, y) {
        const b = this.hitTest(x, y);
        if (!b)
            return false;
        this._removeParachute(b, false);
        b.wallSide = 0;
        b.windowPile = null;
        b.falling = false;
        b.vx = 0;
        b.vy = 0;
        b.jellyWobbleT = 0.50;
        b.rushingToGift = false;
        b.giftTarget = null;
        this.dragged = b;
        this._downPos.x = x;
        this._downPos.y = y;
        this._dragTarget.x = x;
        this._dragTarget.y = y;
        this._dragVel.x = 0;
        this._dragVel.y = 0;
        this._dragOffset.x = b.x - x;
        this._dragOffset.y = b.y - y;
        return true;
    };

    Crew.prototype.drag = function (x, y) {
        if (!this.dragged)
            return;
        this._dragTarget.x = x;
        this._dragTarget.y = y;
    };

    /** mouseUp (SnowScene.swift:806-825): tap reaction / stick to the wall / thrown. */
    Crew.prototype.release = function (x, y) {
        const s = this.scene;
        const b = this.dragged;
        if (!b)
            return;
        this.dragged = null;
        const speed = Math.hypot(this._dragVel.x, this._dragVel.y);
        const moved = Math.hypot(x - this._downPos.x, y - this._downPos.y);
        if (moved < 8 && speed < 90) {
            // (a) a tap: snap back to the surface and react.
            const surf = this._surfaceFor(b);
            b.x = clamp(b.x, surf.minX, surf.maxX);
            b.y = surf.topY;
            this._triggerReaction(b);
        } else if ((b.x <= 68 || b.x >= s.width - 68) && b.y > 60) {
            // (b) released near a side edge above y 60: sticks to the wall.
            this._attachWall(b, b.x < s.width * 0.5 ? -1 : 1);
        } else {
            // (c) thrown: 62% of the smoothed drag velocity.
            b.windowPile = null;
            b.falling = true;
            b.vx = clamp(this._dragVel.x * 0.62, -950, 950);
            b.vy = clamp(this._dragVel.y * 0.62, -550, 880);
            b.jellyWobbleT = 0.58;
        }
    };

    // ----- surfaces ---------------------------------------------------------------------------

    /**
     * buddySurfaceBounds (lines 408-430), minus the Dock: a window-pile stroller keeps its
     * ledge while the pile exists and is wider than 60; everybody else walks the ground strip
     * x in [40, max(60, W-40)] at y = ground.topY = 0.
     */
    Crew.prototype._surfaceFor = function (b) {
        const s = this.scene;
        if (b.windowPile) {
            let alive = false;
            for (let i = 0; i < s.windows.length; i++) {
                if (s.windows[i].pile === b.windowPile) {
                    alive = true;
                    break;
                }
            }
            const wp = b.windowPile;
            if (alive && wp.width > 60)
                return {pile: wp, minX: wp.minX + 16, maxX: wp.minX + wp.width - 16, topY: wp.topY};
            // The window closed, moved or narrowed: the ledge is gone, the buddy falls.
            b.windowPile = null;
            if (!b.falling) {
                b.falling = true;
                b.vy = Math.min(b.vy, 0);
            }
        }
        return {pile: s.ground, minX: 40, maxX: Math.max(60, s.width - 40), topY: s.ground.topY};
    };

    // ----- bursts ----------------------------------------------------------------------------

    Crew.prototype._hearts = function (x, y) {
        const p = this.scene.particles;
        if (p && p.spawnBurst)
            p.spawnBurst(x, y, true);
    };

    Crew.prototype._whiteBurst = function (x, y) {
        const p = this.scene.particles;
        if (p && p.spawnBurst)
            p.spawnBurst(x, y, false);
    };

    // ----- reactions --------------------------------------------------------------------------

    /**
     * triggerBuddyReaction (lines 493-531): triple-tap within 2 s fires the firework easter
     * egg; otherwise a 3-cycle of jump+spin / squash+spray / hop-and-throw.
     */
    Crew.prototype._triggerReaction = function (b) {
        const s = this.scene;
        const t = s.t;
        if (t - b.lastTapT < 2.0)
            b.tapCount++;
        else
            b.tapCount = 1;
        b.lastTapT = t;
        if (b.tapCount >= 3) {
            // The easter egg: a firework over the buddy and every peer tossed skyward.
            b.tapCount = 0;
            if (s.particles && s.particles.spawnFirework)
                s.particles.spawnFirework(b.x, b.y + 52);
            for (let i = 0; i < this.list.length; i++) {
                const o = this.list[i];
                if (o !== b && o.vy <= 1 && !o.dying) {
                    o.vy = 240;
                    o.falling = true;
                    o.windowPile = null;
                }
                this._hearts(o.x, o.y + 26);
            }
            return;
        }
        const reaction = b.reactionIndex;
        b.reactionIndex = (b.reactionIndex + 1) % 3;
        if (reaction === 0) {
            // Big jump with a 360 spin and hearts.
            if (b.vy <= 1) {
                b.vy = 260;
                b.falling = true;
            }
            b.spinT = 0;
            this._hearts(b.x, b.y + 26);
        } else if (reaction === 1) {
            // Squash bounce with a spray of snow.
            b.squashT = 0;
            this._whiteBurst(b.x, b.y + 14);
            if (s.particles && s.particles.spawnClump) {
                for (let i = 0; i < 8; i++) {
                    s.particles.spawnClump(b.x + s.rnd(-10, 10), b.y + 10,
                        s.rnd(-110, 110), s.rnd(90, 190), {discardOnLanding: true});
                }
            }
        } else {
            // Hop and throw a snowball forward.
            if (b.vy <= 1) {
                b.vy = 195;
                b.falling = true;
            }
            this._toss(b, b.x + b.dir * s.rnd(130, 240));
            this._hearts(b.x, b.y + 28);
        }
    };

    /** buddyTossSnowball (lines 769-787): radius 7-10.5, burst on landing. */
    Crew.prototype._toss = function (b, towardX) {
        const s = this.scene;
        if (!s.balls || !s.balls.toss || !s.settings.snowballsEnabled)
            return;
        const dir = towardX >= b.x ? 1 : -1;
        s.balls.toss(b.x + dir * 14, b.y + 18,
            dir * s.rnd(150, 240), s.rnd(190, 270), s.rnd(7, 10.5),
            {burst: true, shooter: b});
        b.tossAnimT = s.t;
    };

    // ----- gifts (Appendix A) -------------------------------------------------------------------

    Crew.prototype._giftResting = function (g) {
        return !!(g && !g.claimed && (g.resting || g.state === 'resting'));
    };

    /** Scan and resolve Santa's dropped gifts (SnowScene+Buddies.swift:1301-1403). */
    Crew.prototype._scanGifts = function (b, surf) {
        const s = this.scene;
        const festive = s.festive;
        if (!festive || !festive.gifts || !festive.gifts.length)
            return;
        const gifts = festive.gifts;
        let g = b.giftTarget;
        if (g && (gifts.indexOf(g) < 0 || !this._giftResting(g)))
            g = b.giftTarget = null;
        if (!g) {
            // Newest first: same surface height, within reach of the strip.
            for (let i = gifts.length - 1; i >= 0; i--) {
                const c = gifts[i];
                if (!this._giftResting(c))
                    continue;
                if (Math.abs(c.y - b.y) >= 44 || Math.abs(c.x - b.x) >= 360)
                    continue;
                if (c.x < surf.minX - 28 || c.x > surf.maxX + 28)
                    continue;
                g = c;
                break;
            }
            if (!g) {
                b.rushingToGift = false;
                return;
            }
            b.giftTarget = g;
        }
        const dx = g.x - b.x;
        const atEdge = (b.x <= surf.minX + 0.5 && dx < 0) || (b.x >= surf.maxX - 0.5 && dx > 0);
        if (Math.abs(dx) < 34 || (atEdge && Math.abs(dx) < 75)) {
            this._resolveGift(b, g, surf);
        } else {
            // Not there yet: rush (speed x1.9, min 92; the hop quickens, §2.1).
            b.action = 'stroll';
            b.rushingToGift = true;
            if (Math.abs(dx) > 2)
                b.dir = dx > 0 ? 1 : -1;
        }
    };

    Crew.prototype._resolveGift = function (b, g, surf) {
        const s = this.scene;
        const festive = s.festive;
        const t = s.t;
        b.giftTarget = null;
        b.rushingToGift = false;
        // 1. A nearby tree that still accepts gifts of this wave, with 80%.
        let tree = null;
        if (festive.trees) {
            for (let i = 0; i < festive.trees.length; i++) {
                const tr = festive.trees[i];
                if (Math.abs(tr.x - g.x) < 420 && Math.abs(tr.y - g.y) < 80) {
                    if (!festive.canTreeAcceptGift || festive.canTreeAcceptGift(tr, g.waveID || 0)) {
                        tree = tr;
                        break;
                    }
                }
            }
        }
        if (tree && s.rand() < 0.80) {
            if (festive.giftHangOnTree)
                festive.giftHangOnTree(g, tree);
            b.action = 'stroll';
            b.timer = 0.6;
            b.vy = 165;
            b.falling = true;
            this._hearts(b.x, b.y + 26);
            return;
        }
        const roll = s.rand();
        // 2. A snowman nearby, roll < 0.38: the gift flies onto it.
        let sm = null;
        if (s.settings.snowballsEnabled && s.balls && s.balls.snowmen) {
            const men = s.balls.snowmen();
            for (let i = 0; i < men.length; i++) {
                if (Math.abs(men[i].x - g.x) < 280 && Math.abs(men[i].y - g.y) < 70) {
                    sm = men[i];
                    break;
                }
            }
        }
        if (sm && roll < 0.38) {
            if (festive.giftToSnowman)
                festive.giftToSnowman(g, sm);
            if (sm.bob)
                sm.bob();
            if (sm.rock)
                sm.rock();
            b.action = 'stroll';
            b.timer = 0.8;
            b.vy = 160;
            b.falling = true;
            return;
        }
        if (roll < 0.70) {
            // 3. Balanced on the head: two bounces with a mirror flip, then it bursts.
            if (festive.giftCarried)
                festive.giftCarried(g);
            b.carryStart = t;
            b.carryUntil = t + 0.85;
            b.action = 'stroll';
            b.timer = 0.9;
            return;
        }
        // 4. Unwrapped: the box pops, a mini prize rises and wiggles, the buddy celebrates.
        let style = Math.floor(s.rnd(0, 3.999));   // Int.random(in: 0...3), line 606
        if (festive.giftUnwrap) {
            const res = festive.giftUnwrap(g, b.x, b.y);
            if (res && res.style !== undefined)
                style = res.style;
        }
        b.prize = {kind: clamp(style | 0, 0, 3), x: g.x, y: g.y, bornT: t};
        b.dir = g.x >= b.x ? 1 : -1;
        b.action = 'idle';
        b.timer = 1.65;
        b.waveT = t;
        b.celebrateStart = t;
        b.celebrateUntil = t + 1.65;
        this._hearts(b.x, b.y + 30);
    };

    // ----- the cannon (Appendix B) --------------------------------------------------------------

    /**
     * The cannon easter egg (lines 1406-1422): while strolling, with p = 0.025 per frame, if a
     * target stands 75-560 pt away horizontally — a tree at y + 34*scale, a snowman at y + 12,
     * another buddy at y + 18.
     */
    Crew.prototype._maybeStartCannon = function (b) {
        const s = this.scene;
        if (b.action !== 'stroll' || b.cannonCooldown > 0 || b.rushingToGift ||
            !s.settings.snowballsEnabled || b.cannon)
            return;
        if (s.rand() >= 0.025)
            return;
        const targets = [];
        const festive = s.festive;
        if (festive && festive.trees && s.settings.christmasTreesEnabled) {
            for (let i = 0; i < festive.trees.length; i++) {
                const tr = festive.trees[i];
                const scale = tr.scale || tr.baseScale || 1;
                const d = Math.abs(tr.x - b.x);
                if (d >= 75 && d <= 560)
                    targets.push({x: tr.x, y: tr.y + 34 * scale});
            }
        }
        if (s.balls && s.balls.snowmen) {
            const men = s.balls.snowmen();
            for (let i = 0; i < men.length; i++) {
                const d = Math.abs(men[i].x - b.x);
                if (d >= 75 && d <= 560)
                    targets.push({x: men[i].x, y: men[i].y + 12});
            }
        }
        for (let i = 0; i < this.list.length; i++) {
            const o = this.list[i];
            if (o === b || o.dying)
                continue;
            const d = Math.abs(o.x - b.x);
            if (d >= 75 && d <= 560)
                targets.push({x: o.x, y: o.y + 18});
        }
        if (targets.length === 0)
            return;
        const target = s.pick(targets);
        b.dir = target.x >= b.x ? 1 : -1;
        b.cannonCooldown = s.rnd(16, 26);
        b.action = 'idle';
        b.timer = 2.8;
        // fireSnowballCannon (lines 642-767): the cannon pops in at (x + dir*26, y).
        const cx = b.x + b.dir * 26;
        const rawDx = Math.max(60, Math.abs(target.x - cx));
        const rawDy = target.y - (b.y + 16);
        const aim = clamp(Math.atan2(rawDy + rawDx * 0.42, rawDx), 0.34, 0.70);
        const bornT = s.t;
        b.cannon = {
            x: cx, y: b.y, dir: b.dir, aim: aim,
            bornT: bornT, fireT: bornT + 0.50, fired: false,
            target: target,
            puff1: false, puff2: false,
        };
        b.cannonActiveUntil = bornT + 2.04;    // pop 0.24 + wait 0.5 + fire + fade at +1.30..1.54
    };

    /** The cannon fires (Appendix B): recoil, muzzle burst and smoke, the projectile. */
    Crew.prototype._fireCannon = function (b) {
        const s = this.scene;
        const c = b.cannon;
        c.fired = true;
        // Muzzle at the end of the 22 pt barrel, pivot 11 pt above the cannon base.
        const mx = c.x + c.dir * Math.cos(c.aim) * 22;
        const my = c.y + 11 + Math.sin(c.aim) * 22;
        c.muzzleX = mx;
        c.muzzleY = my;
        this._whiteBurst(mx, my);
        if (s.particles && s.particles.spawnClump) {
            for (let i = 0; i < 8; i++) {
                s.particles.spawnClump(mx, my, c.dir * s.rnd(70, 160), s.rnd(40, 130),
                    {discardOnLanding: true});
            }
        }
        // The projectile: a flat-ish arc solved for the flight time (Appendix B).
        const dx = c.target.x - mx;
        const dy = c.target.y - my;
        const flightT = clamp(Math.abs(dx) / 480 + 0.28, 0.55, 0.95);
        const vx = dx / flightT;
        const vy = (dy + 0.5 * GRAVITY * flightT * flightT) / flightT;
        if (s.balls && s.balls.toss)
            s.balls.toss(mx, my, vx, vy, 10.5, {burst: true, shooter: b});
    };

    /** One smoke puff (Appendix B: circles of rnd(3.2, 5.2) drifting up, alpha 0.55). */
    Crew.prototype._cannonPuff = function (c) {
        const s = this.scene;
        if (s.particles && s.particles.spawnClump) {
            s.particles.spawnClump(c.muzzleX, c.muzzleY, c.dir * s.rnd(8, 22), s.rnd(18, 36),
                {size: s.rnd(3.2, 5.2), alpha: 0.55, discardOnLanding: true});
        }
    };

    // ----- walls (§3.6) ---------------------------------------------------------------------------

    /** attachBuddyToWall (lines 974-991): feet against the wall, body rotated -90 deg. */
    Crew.prototype._attachWall = function (b, side) {
        const s = this.scene;
        this._removeParachute(b, false);
        b.wallSide = side;
        b.x = side < 0 ? 2 : s.width - 2;
        b.y = clamp(b.y, 90, s.height - 95);
        b.dir = side < 0 ? 1 : -1;
        b.wallTimer = s.rnd(5.5, 9.5);
        b.wallClimbDir = s.rand() < 0.5 ? 1 : -1;
        b.falling = false;
        b.vx = b.vy = 0;
        b.jellyWobbleT = 0.55;
        b.windowPile = null;
        this._hearts(side < 0 ? 16 : s.width - 16, b.y);
    };

    Crew.prototype._stepWall = function (b, dt) {
        const s = this.scene;
        b.wallTimer -= dt;
        b.y += b.wallClimbDir * 20 * dt;
        if (b.y <= 90) {
            b.y = 90;
            b.wallClimbDir = 1;
        } else if (b.y >= s.height - 95) {
            b.y = s.height - 95;
            b.wallClimbDir = -1;
        }
        if (b.wallTimer <= 0) {
            // The jump back into the room (lines 1087-1097).
            const pushDir = b.wallSide < 0 ? 1 : -1;
            b.wallSide = 0;
            b.x += pushDir * 14;
            b.vx = pushDir * s.rnd(105, 175);
            b.vy = s.rnd(115, 190);
            b.falling = true;
            b.wallCooldown = s.rnd(14, 24);
            b.jellyWobbleT = 0.48;
        }
    };

    // ----- parachute (§4.6) -----------------------------------------------------------------------

    /**
     * removeParachute (lines 954-972): floatAway re-parents the canopy into the world where it
     * drifts off with the wind for 0.45 s; otherwise it is simply gone.
     */
    Crew.prototype._removeParachute = function (b, floatAway) {
        if (!b.hasParachute)
            return;
        b.hasParachute = false;
        if (floatAway) {
            const s = this.scene;
            b.parachuteFloat = {
                x: b.x, y: b.y,
                since: s.t,
                dx: (s.settings.windBias || 0) * 28 + s.rnd(-14, 14),
            };
        }
    };

    // ----- flight (§4.5) --------------------------------------------------------------------------

    Crew.prototype._stepFalling = function (b, dt) {
        const s = this.scene;
        const W = s.width;
        const H = s.height;
        const prevY = b.y;
        b.x += b.vx * dt;
        b.vx *= Math.pow(0.985, dt * 60);                        // horizontal drag, per frame@60Hz
        if (b.y > H - 52 && b.vy > 0) {
            // The ceiling, restitution 0.45.
            b.y = H - 52;
            b.vy = -b.vy * 0.45;
            b.jellyWobbleT = 0.42;
        }
        if (b.y > 75 && ((b.x <= 18 && b.vx < -35) || (b.x >= W - 18 && b.vx > 35))) {
            // Slammed into a wall fast: sticks to it.
            this._attachWall(b, b.x < W * 0.5 ? -1 : 1);
            return;
        }
        if (b.x < 16) {
            b.x = 16;
            b.vx = Math.abs(b.vx) * 0.45;
        } else if (b.x > W - 16) {
            b.x = W - 16;
            b.vx = -Math.abs(b.vx) * 0.45;
        }
        const surf = this._surfaceFor(b);
        if (!b.hasParachute && b.vy < -75 && b.y > surf.topY + 150) {
            // The canopy opens by itself on a fast fall from high up.
            b.hasParachute = true;
            b.parachuteT = 0;
        }
        if (b.hasParachute) {
            // Ease toward -72 pt/s; the wind pushes toward windBias*44 pt/s.
            b.vy += (-72 - b.vy) * Math.min(1, dt * 6.5);
            b.vx += ((s.settings.windBias || 0) * 44 - b.vx * 0.85) * dt;
        } else {
            b.vy -= GRAVITY * dt;
            if (Math.abs(b.vx) > 25)
                b.dir = b.vx > 0 ? 1 : -1;                       // lines 1187-1190
        }
        b.y += b.vy * dt;

        // Landing, only while moving down (lines 1144-1171): window tops front to back, then
        // the ground. No Dock on Linux.
        if (b.vy < 0) {
            let landedY = null;
            let landedPile = null;
            for (let i = 0; i < s.windows.length; i++) {
                const wp = s.windows[i].pile;
                if (!wp || wp.width <= 60)
                    continue;
                if (b.x < wp.minX + 16 || b.x > wp.minX + wp.width - 16)
                    continue;
                const col = wp.colAt(b.x);
                if (col >= 0 && wp.occ[col])
                    continue;
                if (prevY >= wp.topY - 4 && b.y <= wp.topY) {
                    landedY = wp.topY;
                    landedPile = wp;
                    break;
                }
            }
            if (landedY === null && b.y <= s.ground.topY) {
                landedY = s.ground.topY;
                landedPile = null;      // the ground: windowPile cleared
            }
            if (landedY !== null) {
                // No bounce: a dead stop, a jelly wobble, the canopy floats away (1172-1179).
                b.y = landedY;
                b.vx = 0;
                b.vy = 0;
                b.falling = false;
                b.windowPile = landedPile;
                b.jellyWobbleT = 0.55;
                this._removeParachute(b, true);
            }
        }
        if (b.y < -40) {
            // The safety net (1180-1186): nobody is ever lost below the monitor.
            b.y = surf.topY;
            b.vx = 0;
            b.vy = 0;
            b.falling = false;
            b.windowPile = null;
            this._removeParachute(b, false);
        }
    };

    // ----- interactions (§7) ----------------------------------------------------------------------

    Crew.prototype._scanInteractions = function (b, surf) {
        const s = this.scene;
        const t = s.t;
        const festive = s.festive;

        // Mouse-proximity throw (1222-1225): the pointer close by — but not on top — is a target.
        if (s.settings.snowballsEnabled && t - b.lastThrowT > 4.5) {
            const m = s.mouse;
            if (m && m.inside) {
                const mdx = Math.abs(m.x - b.x);
                if (mdx < 135 && Math.abs(m.y - b.y) < 85 && mdx > 28) {
                    b.lastThrowT = t;
                    this._toss(b, m.x);
                }
            }
        }

        // Trees (1247-1261): a hop and a tap; there is no dock tree to push off on Linux.
        if (s.settings.christmasTreesEnabled && b.treeCooldown <= 0 && festive && festive.trees) {
            for (let i = 0; i < festive.trees.length; i++) {
                const tr = festive.trees[i];
                if (Math.abs(tr.x - b.x) < 30 && Math.abs(tr.y - b.y) < 35) {
                    b.treeCooldown = s.rnd(9, 15);
                    b.dir = tr.x >= b.x ? 1 : -1;
                    b.vy = 150;
                    b.falling = true;
                    if (festive.tapTree)
                        festive.tapTree(tr);
                    break;
                }
            }
        }

        // Snowmen (1265-1279): greeting hop, the snowman bobs and rocks.
        if (s.settings.snowballsEnabled && b.snowmanInteractCooldown <= 0 &&
            s.balls && s.balls.snowmen) {
            const men = s.balls.snowmen();
            for (let i = 0; i < men.length; i++) {
                const sm = men[i];
                if (Math.abs(sm.x - b.x) < 34 && Math.abs(sm.y - b.y) < 42) {
                    b.snowmanInteractCooldown = s.rnd(10, 16);
                    b.dir = sm.x >= b.x ? 1 : -1;
                    b.vy = 170;
                    b.falling = true;
                    this._hearts((b.x + sm.x) / 2, (b.y + sm.y) / 2 + 34);
                    if (sm.bob)
                        sm.bob();
                    if (sm.rock)
                        sm.rock();
                    break;
                }
            }
        }

        // Peer greeting (1283-1297): face each other, hearts, a snowball or a shared hop.
        if (b.peerCooldown <= 0) {
            for (let i = 0; i < this.list.length; i++) {
                const o = this.list[i];
                if (o === b || o.dying || o.falling || o === this.dragged || o.wallSide !== 0)
                    continue;
                if (o.peerCooldown > 0)
                    continue;
                if (Math.abs(o.y - b.y) < 25 && Math.abs(o.x - b.x) < 32) {
                    const cd = s.rnd(10, 16);
                    b.peerCooldown = cd;
                    o.peerCooldown = s.rnd(10, 16);
                    b.dir = o.x >= b.x ? 1 : -1;
                    o.dir = b.x >= o.x ? 1 : -1;
                    this._hearts((b.x + o.x) / 2, (b.y + o.y) / 2 + 32);
                    if (s.settings.snowballsEnabled && s.rand() < 0.5) {
                        this._toss(b, o.x + b.dir * 80);
                    } else {
                        if (b.vy <= 1) {
                            b.vy = 140;
                            b.falling = true;
                        }
                        if (o.vy <= 1) {
                            o.vy = 140;
                            o.falling = true;
                        }
                    }
                    break;
                }
            }
        }

        // Santa's gifts (Appendix A).
        this._scanGifts(b, surf);

        // Hit by a cannon ball (SnowScene.swift:1214-1219): tossed up with a white burst.
        if (s.balls && s.balls.list && t - b.hitT > 0.7) {
            const balls = s.balls.list;
            for (let i = 0; i < balls.length; i++) {
                const ball = balls[i];
                if (!ball.shooter || ball.shooter === b || !ball.falling)
                    continue;
                if (Math.abs(ball.x - b.x) < 22 && Math.abs(ball.y - (b.y + 18)) < 26) {
                    b.hitT = t;
                    b.vy = 200;
                    b.falling = true;
                    b.windowPile = null;
                    this._whiteBurst(b.x, b.y + 18);
                    break;
                }
            }
        }
    };

    // ----- the snowman a buddy builds (§7, lines 1524-1552) ----------------------------------------

    Crew.prototype._buildSnowman = function (b, surf) {
        const s = this.scene;
        const pile = surf.pile;
        if (!pile || !s.balls || !s.balls.list)
            return;
        const bx = clamp(b.x + b.dir * 24, surf.minX + 20, surf.maxX - 20);
        const radii = [19, 14, 10];      // no Dock pile on Linux: always the large set
        if (s.balls.buildSnowman) {
            s.balls.buildSnowman(pile, bx, radii);
        } else {
            // snowballs.js does not export buildSnowman yet (contract): build the three balls
            // here exactly as buildRandomSnowman does (bottom on the pile base, tiers stacked).
            const t = s.t;
            const balls = [];
            let y = 0;
            let under = null;
            for (let i = 0; i < 3; i++) {
                const r = radii[i];
                const cy = i === 0 ? pile.topY + r - 1.5 : y + balls[i - 1].r + r * 0.82;
                const ball = {
                    x: bx, y: cy, r: r,
                    vx: 0, vy: 0, pile: i === 0 ? pile : null, below: under,
                    falling: false, dragging: false, hidden: false,
                    slideVx: 0, dropStartY: 0, burstOnLand: false,
                    decor: i === 2, decorArms: i === 1, shooter: null,
                    speckRot: s.rnd(0, 6.28),
                    born: t, popT: t + i * 0.08,
                };
                balls.push(ball);
                under = ball;
                y = cy;
                s.balls.list.push(ball);
            }
            s.addSnowman();
        }
        this._hearts(bx, pile.topY + 34);
    };

    // ----- the per-frame state machine (stepBuddies, lines 993-1563) --------------------------------

    Crew.prototype.step = function (dt) {
        const s = this.scene;
        const t = s.t;
        if (!(dt > 0))
            return;

        // The dragged buddy follows the pointer exactly; the velocity is an EMA of the
        // per-frame instantaneous velocity (lines 1002-1027).
        const dragged = this.dragged;
        if (dragged && this.list.indexOf(dragged) >= 0) {
            const tx = this._dragTarget.x + this._dragOffset.x;
            const ty = this._dragTarget.y + this._dragOffset.y;
            const blend = 1 - Math.pow(0.72, dt * 60);
            this._dragVel.x += ((tx - dragged.x) / dt - this._dragVel.x) * blend;
            this._dragVel.y += ((ty - dragged.y) / dt - this._dragVel.y) * blend;
            dragged.x = tx;
            dragged.y = ty;
            dragged.jellyWobbleT = Math.max(0, dragged.jellyWobbleT - dt);
        }

        for (let i = this.list.length - 1; i >= 0; i--) {
            const b = this.list[i];

            // The removal animation (lines 63-82): shrink and fade over 0.22 s.
            if (b.dying) {
                b.dieT += dt;
                if (b.dieT >= 0.22) {
                    if (this.dragged === b)
                        this.dragged = null;
                    this.list.splice(i, 1);
                }
                continue;
            }

            // Cooldowns tick every frame (1227-1235).
            b.snowmanCooldown -= dt;
            b.treeCooldown -= dt;
            b.snowmanInteractCooldown -= dt;
            b.peerCooldown -= dt;
            b.wallCooldown -= dt;
            b.cannonCooldown -= dt;
            b.migrateCooldown -= dt;
            if (b.jellyWobbleT > 0)
                b.jellyWobbleT = Math.max(0, b.jellyWobbleT - dt);
            if (b.spinT >= 0) {
                b.spinT += dt;
                if (b.spinT > 0.46)
                    b.spinT = -1;
            }
            if (b.squashT >= 0) {
                b.squashT += dt;
                if (b.squashT > 0.28)
                    b.squashT = -1;
            }
            if (b.hasParachute)
                b.parachuteT += dt;

            // The carried gift bursts into hearts after 0.85 s on the head (Appendix A).
            if (b.carryUntil > 0 && t >= b.carryUntil) {
                this._hearts(b.x, b.y + 40);
                b.carryUntil = -1;
                b.carryStart = -1;
            }

            // The mini prize wiggles 1.1 s, then fades out by 1.45 s (line 629-639).
            if (b.prize && t - b.prize.bornT > 1.45)
                b.prize = null;

            // The cannon timeline: fire at +0.50 s, smoke puffs after, gone at +2.04 s.
            if (b.cannon) {
                const c = b.cannon;
                if (!c.fired && t >= c.fireT)
                    this._fireCannon(b);
                if (c.fired) {
                    if (!c.puff1 && t >= c.fireT + 0.55) {
                        c.puff1 = true;
                        this._cannonPuff(c);
                    }
                    if (!c.puff2 && t >= c.fireT + 0.65) {
                        c.puff2 = true;
                        this._cannonPuff(c);
                    }
                }
                if (t >= c.bornT + 2.04)
                    b.cannon = null;
            }

            if (b === dragged)
                continue;

            if (b.wallSide !== 0) {
                this._stepWall(b, dt);
                continue;
            }

            if (b.falling) {
                this._stepFalling(b, dt);
                if (b.falling)
                    continue;
                // landed this frame: fall through into the surface logic below
            }

            const surf = this._surfaceFor(b);
            if (b.falling)
                continue;       // the window pile vanished under it

            // Pinned to the strip (1195-1196).
            b.y = surf.topY;
            b.x = clamp(b.x, surf.minX, surf.maxX);

            // While the cannon is being manhandled the buddy holds its pose (1199-1204).
            if (t < b.cannonActiveUntil) {
                b.timer -= dt;
                continue;
            }

            // Nearby trees, snowmen, peers, gifts, the mouse, cannon balls.
            this._scanInteractions(b, surf);

            // The cannon easter egg.
            this._maybeStartCannon(b);

            // Turning at the strip's ends (1430-1476): the wall climb can trigger at the real
            // screen edge; otherwise the stroll simply turns around. No ladder on Linux.
            if (!b.rushingToGift && !b.windowPile && b.wallCooldown <= 0) {
                const atScreenEdge = b.x <= 34 || b.x >= s.width - 34;
                if ((b.x <= surf.minX + 0.5 || b.x >= surf.maxX - 0.5) && atScreenEdge && s.rand() < 0.45) {
                    b.y = 84;
                    this._attachWall(b, b.x < s.width * 0.5 ? -1 : 1);
                    b.wallClimbDir = 1;         // walking climbs start upwards (line 1442)
                    continue;
                }
            }
            if (b.x <= surf.minX + 0.5 && b.dir < 0)
                b.dir = 1;
            else if (b.x >= surf.maxX - 0.5 && b.dir > 0)
                b.dir = -1;

            // The state machine (1426-1558). timer only counts down on a surface.
            b.timer -= dt;
            if (b.action === 'stroll') {
                let speed = b.speed;
                if (b.rushingToGift)
                    speed = Math.max(92, speed * 1.9);
                b.x += b.dir * speed * dt;
                if (b.timer <= 0 && !b.rushingToGift) {
                    const r = s.rand();
                    if (r < 0.30 && s.settings.snowballsEnabled) {
                        b.action = 'throwBall';
                        b.timer = 0.8;
                        b._thrown = false;
                    } else if (r < 0.44 && s.settings.snowballsEnabled && b.snowmanCooldown <= 0) {
                        b.action = 'buildSnowman';
                        b.timer = 1.0;
                        b._built = false;
                        b.snowmanCooldown = 34;
                    } else {
                        b.action = 'idle';
                        b.timer = s.rnd(1.0, 2.2);
                    }
                }
            } else if (b.action === 'idle') {
                if (b.timer <= 0) {
                    if (s.rand() < 0.5)
                        b.dir = -b.dir;
                    b.action = 'stroll';
                    b.speed = s.rnd(36, 58);
                    b.timer = s.rnd(2.5, 5.5);
                }
            } else if (b.action === 'throwBall') {
                if (!b._thrown && b.timer <= 0.45) {
                    b._thrown = true;
                    this._toss(b, b.x + b.dir * s.rnd(100, 210));
                }
                if (b.timer <= 0) {
                    b.action = 'stroll';
                    b.timer = s.rnd(2.5, 4.5);
                }
            } else if (b.action === 'buildSnowman') {
                if (!b._built && b.timer <= 0.4) {
                    b._built = true;
                    this._buildSnowman(b, surf);
                }
                if (b.timer <= 0) {
                    b.action = 'stroll';
                    b.timer = s.rnd(3.0, 5.5);
                }
            }

            // Snow kicked up while walking (1483-1486): every 16 frames of the 60 fps clock.
            if (b.action === 'stroll' && surf.pile && s.particles && s.particles.spawnClump) {
                if (Math.floor(t * 60) % 16 === 0) {
                    const c = surf.pile.colAt(b.x);
                    if (c >= 0 && surf.pile.h && surf.pile.h[c] > 4) {
                        s.particles.spawnClump(b.x - b.dir * 6, b.y + 3,
                            -b.dir * s.rnd(20, 45), s.rnd(30, 65), {discardOnLanding: true});
                    }
                }
            }
        }
    };

    // ----- drawing ----------------------------------------------------------------------------

    /**
     * The animated pose of one buddy, all angles in radians, hop/offsets in body units — the
     * SKAction-driven transforms of the macOS app computed from the scene clock.
     */
    Crew.prototype._pose = function (b) {
        const s = this.scene;
        const t = s.t;
        const pose = {hop: 0, lean: 0, squashX: 1, squashY: 1, paw: 0, tail: 0, wing: 0};

        // The kind-specific loops (lines 169, 221): the puppy's tail wags 0.36 s, the
        // penguin's wing flaps 0.56 s — triangle waves between their two keyframe angles.
        if (b.kind === 0) {
            const ph = (t % 0.36) / 0.18;
            const k = ph < 1 ? ph : 2 - ph;
            pose.tail = -0.22 + (0.28 - (-0.22)) * k;
        } else if (b.kind === 1) {
            const ph = (t % 0.56) / 0.28;
            const k = ph < 1 ? ph : 2 - ph;
            pose.wing = -0.14 + (0.22 - (-0.14)) * k;
        }

        if (b === this.dragged) {
            // The drag squash (lines 1002-1027): stretch along the dominant axis, wobble, lean.
            const vx = this._dragVel.x;
            const vy = this._dragVel.y;
            const spd = Math.hypot(vx, vy);
            const stretch = Math.min(0.30, spd / 1500.0);
            const wob = Math.sin(t * 26) * 0.11 * Math.min(1, b.jellyWobbleT * 2.2 + stretch * 2.5);
            let sx = (Math.abs(vx) > Math.abs(vy) ? 1 + stretch : 1 - stretch * 0.6) + wob;
            pose.squashX = sx;
            pose.squashY = 1.0 / Math.max(0.74, Math.min(1.36, sx));
            pose.lean = clamp(-vx * 0.00055, -0.40, 0.40);
            pose.paw = Math.sin(t * 16) * 0.42;
            return pose;
        }

        if (b.wallSide !== 0) {
            // On the wall: feet against it (-90 deg), small climbing bob, paw paddling.
            pose.lean = -Math.PI / 2;
            pose.hop = Math.abs(Math.sin(t * 7.5)) * 2;
            pose.paw = Math.sin(t * 10) * 0.45;
        } else if (b.falling) {
            if (b.hasParachute) {
                pose.lean = Math.sin(t * 3.1 + b.kind) * 0.14;      // the sway (§4.5)
            } else {
                pose.lean = clamp(-b.vx * 0.00085, -0.36, 0.36);    // the air lean
            }
        } else if (t < b.cannonActiveUntil) {
            // Manning the cannon: the pose is held (1199-1204).
        } else if (b.celebrateUntil > 0 && t < b.celebrateUntil) {
            // The unwrapping celebration: three 18-pt bounces (18 / 1.24 in body units).
            const ph = (t - b.celebrateStart) / 1.65 * 3;
            pose.hop = Math.abs(Math.sin(ph * Math.PI)) * (18 / BODY_SCALE);
        } else if (b.carryUntil > 0 && t >= b.carryStart) {
            // Carrying a gift on the head: two 12-pt bounces.
            const ph = (t - b.carryStart) / 0.85 * 2;
            pose.hop = Math.abs(Math.sin(ph * Math.PI)) * (12 / BODY_SCALE);
        } else if (b.action === 'stroll') {
            // The whole-body hop (lines 1477-1481): 10.5 rad/s, kind-shifted, faster and
            // higher while rushing to a gift or dancing to the music.
            const dancing = s.settings.musicPlaying ? 1.45 : 1.0;
            const danceMul = b.rushingToGift ? 1.55 : dancing;
            const hopFreq = b.rushingToGift ? 16.5 : 10.5;
            const phase = t * hopFreq + b.kind * 1.4;
            pose.hop = Math.abs(Math.sin(phase)) * 3.0 * danceMul;
            pose.lean = Math.sin(phase) * 0.05 * danceMul;
        } else if (b.action === 'idle') {
            // The idle bob (1503-1504): slow breathing.
            pose.hop = Math.abs(Math.sin(t * 3.2 + b.kind)) * 1.0;
        } else if (b.action === 'buildSnowman') {
            pose.hop = Math.abs(Math.sin(t * 12)) * 2.5;            // line 1523
        }

        // The reaction spin: a full turn over 0.46 s (line 508).
        if (b.spinT >= 0)
            pose.lean += (b.spinT / 0.46) * Math.PI * 2;

        // The squash reaction: 0.76 -> 1.12 -> 1.0 over 0.08/0.12/0.08 s (lines 511-514).
        if (b.squashT >= 0) {
            let sy = 1;
            if (b.squashT < 0.08)
                sy = 1 - (1 - 0.76) * (b.squashT / 0.08);
            else if (b.squashT < 0.20)
                sy = 0.76 + (1.12 - 0.76) * ((b.squashT - 0.08) / 0.12);
            else
                sy = 1.12 - 0.12 * ((b.squashT - 0.20) / 0.08);
            pose.squashY *= sy;
            pose.squashX *= 1 / Math.max(0.74, Math.min(1.36, sy));
        }

        // The jelly wobble (lines 1028-1037): landings, wall kicks, grabs and throws.
        if (b.jellyWobbleT > 0) {
            const damp = b.jellyWobbleT / 0.60;
            const wob = Math.sin(t * 30) * 0.18 * damp;
            pose.squashX *= 1 + wob;
            pose.squashY *= 1 - wob * 0.85;
        }

        // The paw: the throw wind-up wins, then the unwrapping wave, then the cannon wave.
        if (t - b.tossAnimT < 0.33) {
            // rotate -> 0.9 in 0.09 s -> -0.6 in 0.12 s -> 0 in 0.12 s (lines 774-776)
            const k = t - b.tossAnimT;
            if (k < 0.09)
                pose.paw = 0.9 * (k / 0.09);
            else if (k < 0.21)
                pose.paw = 0.9 - 1.5 * ((k - 0.09) / 0.12);
            else
                pose.paw = -0.6 + 0.6 * ((k - 0.21) / 0.12);
        } else if (t - b.waveT < 1.12) {
            // The gift wave: 0.95 -> -0.25 in 0.14 s steps, 4 times (lines 629-632).
            const k = (t - b.waveT) % 0.28;
            pose.paw = k < 0.14 ? 0.95 - 1.2 * (k / 0.14) : -0.25 + 1.2 * ((k - 0.14) / 0.14);
        } else if (b.cannon && b.cannon.fired && t - b.cannon.fireT < 0.46) {
            // The cannon paw: 0.85 (0.16) -> -0.25 (0.16) -> 0 (0.14) (Appendix B).
            const k = t - b.cannon.fireT;
            if (k < 0.16)
                pose.paw = 0.85 * (k / 0.16);
            else if (k < 0.32)
                pose.paw = 0.85 - 1.1 * ((k - 0.16) / 0.16);
            else
                pose.paw = -0.25 + 0.25 * ((k - 0.32) / 0.14);
        }
        return pose;
    };

    /** The pop-in scale of spawnSingleBuddy (lines 55-58): 0.1 -> 1.18 (0.16 s) -> 1.0 (0.12 s). */
    Crew.prototype._popScale = function (b) {
        if (!b.pop)
            return 1;
        const k = this.scene.t - b.bornT;
        if (k >= 0.28)
            return 1;
        if (k < 0)
            return 0.1;
        if (k < 0.16)
            return 0.1 + (1.18 - 0.1) * (k / 0.16);
        return 1.18 - 0.18 * ((k - 0.16) / 0.12);
    };

    Crew.prototype.draw = function (cr) {
        const Art = Buddies.Art;
        if (!Art)
            return;
        const s = this.scene;
        const t = s.t;
        for (let i = 0; i < this.list.length; i++) {
            const b = this.list[i];
            if (b.hidden)
                continue;

            // The cannon sits behind the buddy (z 8.6 vs the buddy's 9).
            if (b.cannon && Art.drawCannon)
                this._drawCannon(cr, b);

            cr.save();
            cr.translate(b.x, b.y);
            let scale = this._popScale(b) * BODY_SCALE;
            let alpha = 1;
            if (b.dying) {
                const k = clamp(b.dieT / 0.22, 0, 1);
                scale *= 1 - 0.92 * k;      // scale -> 0.08 over 0.22 s
                alpha = 1 - k;
            }
            // The gift-carry mirror flip: scaleX flips in 0.14 s steps (Appendix A).
            let flip = 1;
            if (b.carryUntil > 0 && t >= b.carryStart)
                flip = Math.floor((t - b.carryStart) / 0.14) % 2 === 0 ? -1 : 1;
            cr.scale(b.dir * flip * scale, scale);
            const pose = this._pose(b);
            if (alpha >= 1 || !cr.pushGroup) {
                Art.draw(cr, b.kind, pose);
            } else {
                // The fade needs a group so the whole body fades as one (not part over part).
                cr.pushGroup();
                Art.draw(cr, b.kind, pose);
                cr.popGroupToSource();
                cr.paintWithAlpha(alpha);
            }
            cr.restore();

            // The open parachute rides above the buddy (z -0.3 in root space, drawn after the
            // body here because cairo has no z: the canopy hangs high enough not to overlap).
            if (b.hasParachute && Art.drawParachute) {
                cr.save();
                cr.translate(b.x, b.y);
                const sway = Math.sin(t * 3.1 + b.kind) * 0.14 * 0.55;
                cr.rotate(sway);
                cr.scale(BODY_SCALE, BODY_SCALE);
                const k = b.parachuteT;
                let openK = 1;
                if (k < 0.14)
                    openK = 0.15 + (1.08 - 0.15) * (k / 0.14);
                else if (k < 0.24)
                    openK = 1.08 - 0.08 * ((k - 0.14) / 0.10);
                Art.drawParachute(cr, openK);
                cr.restore();
            }

            // The mini prize of an unwrapped gift: rises 38 pt, grows 0.2 -> 1.15, wiggles.
            if (b.prize && Art.drawMiniPrize) {
                const p = b.prize;
                const age = t - p.bornT;
                const rise = Math.min(1, age / 0.55);
                const grow = age < 0.55 ? 0.2 + (1.15 - 0.2) * rise : 1.15;
                const wiggle = age < 1.1 ? Math.sin(age * Math.PI * 4 / 0.55) * 0.16 : 0;
                cr.save();
                cr.translate(p.x, p.y + 38 * rise);
                cr.rotate(wiggle);
                cr.scale(grow, grow);
                Art.drawMiniPrize(cr, p.kind);
                cr.restore();
            }
        }

        // Canopies floating away after a landing (lines 954-972): 0.45 s of wind drift.
        for (let i = 0; i < this.list.length; i++) {
            const b = this.list[i];
            const f = b.parachuteFloat;
            if (!f || !Art.drawParachute)
                continue;
            const k = (t - f.since) / 0.45;
            if (k >= 1) {
                b.parachuteFloat = null;
                continue;
            }
            cr.save();
            cr.translate(f.x + f.dx * k, f.y + 24 * k);
            const shrink = 1 - 0.35 * k;
            cr.scale(BODY_SCALE * shrink, BODY_SCALE * shrink);
            Art.drawParachute(cr, 1);
            cr.restore();
        }
    };

    /** The cannon node (Appendix B): pop-in, aim, recoil after the shot, gone after +1.54 s. */
    Crew.prototype._drawCannon = function (cr, b) {
        const Art = Buddies.Art;
        const s = this.scene;
        const c = b.cannon;
        const t = s.t;
        const age = t - c.bornT;
        let scale = BODY_SCALE;
        if (age < 0.14)
            scale *= 0.1 + (1.12 - 0.1) * (age / 0.14);
        else if (age < 0.24)
            scale *= 1.12 - 0.12 * ((age - 0.14) / 0.10);
        if (age > 1.30) {
            // scale -> 0.1 and fade over 0.24 s (the fade has no alpha channel in the Art API:
            // the shrink carries the disappearance)
            const k = clamp((age - 1.30) / 0.24, 0, 1);
            scale *= 1 - 0.9 * k;
        }
        // The recoil: -4.5 pt in 0.07 s, back in 0.18 s (Appendix B).
        let recoil = 0;
        if (c.fired) {
            const k = t - c.fireT;
            if (k < 0.07)
                recoil = -4.5 * (k / 0.07);
            else if (k < 0.25)
                recoil = -4.5 + 4.5 * ((k - 0.07) / 0.18);
        }
        cr.save();
        cr.translate(c.x + c.dir * recoil, c.y);
        cr.scale(c.dir * scale, scale);
        Art.drawCannon(cr, c.aim, !c.fired);
        cr.restore();
    };

    // =====================================================================================
    // The crew coordinator — one for the whole computer (MultiDisplay.swift)
    // =====================================================================================

    // The visit pace (MultiDisplay.swift:765-772): uniform random seconds before the first
    // visit from a display and between the later ones.
    var PACE = [
        [150, 240, 240, 420],     // 0 少
        [45, 80, 100, 200],       // 1 中
        [18, 36, 36, 80],         // 2 多
    ];

    function createCoordinator(hooks) {
        return new Coordinator(hooks || {});
    }

    function Coordinator(hooks) {
        this.hooks = hooks;
        this.scenes = [];
        this.clock = 0;
        this.nextVisitAt = {};           // scene.index -> deadline on this clock
        this.crewSettled = false;
        this._rand = mulberry32(hooks.seed === undefined ? 20261214 : hooks.seed);
    }

    Coordinator.prototype._rnd = function (a, b) {
        // hooks.rand lets a test rig the random sequence; otherwise the coordinator's own stream.
        const r = this.hooks.rand ? this.hooks.rand() : this._rand();
        return a + (b - a) * r;
    };

    Coordinator.prototype._settings = function () {
        return this.hooks.settings ? this.hooks.settings() : null;
    };

    Coordinator.prototype._log = function (msg) {
        if (this.hooks.log)
            this.hooks.log(msg);
    };

    Coordinator.prototype.setScenes = function (scenes) {
        this.scenes = scenes || [];
    };

    /** crewShares (MultiDisplay.swift:993-997): each display's share of the crew, by area. */
    Coordinator.prototype._shares = function () {
        const areas = this.scenes.map(sc => {
            const f = sc.frame;
            const w = f ? f.width : sc.width;
            const h = f ? f.height : sc.height;
            return Math.max(1, w * h);
        });
        let total = 0;
        for (let i = 0; i < areas.length; i++)
            total += areas[i];
        return areas.map(a => a / total);
    };

    /**
     * crewTargets (MultiDisplay.swift:1003-1017): largest-remainder apportionment by area.
     * The dock branch never applies on Linux — there is no Dock display.
     */
    Coordinator.prototype._targets = function (total) {
        const shares = this._shares();
        const n = this.scenes.length;
        if (total <= 0 || n === 0)
            return shares.map(() => 0);
        const quotas = shares.map(share => total * share);
        const result = quotas.map(q => Math.floor(q));
        let left = total - result.reduce((a, v) => a + v, 0);
        // Largest remainder first; ties go to the larger share (display).
        const order = quotas.map((q, i) => i).sort((a, b) => {
            const ra = quotas[a] - result[a];
            const rb = quotas[b] - result[b];
            return ra !== rb ? rb - ra : shares[b] - shares[a];
        });
        for (let i = 0; i < left && i < order.length; i++)
            result[order[i]]++;
        return result;
    };

    /**
     * furthest (MultiDisplay.swift:1021-1026): the display most above or below its target for
     * this kind; exact ties go to the LATER index (max(by:) keeps the last maximal element).
     */
    Coordinator.prototype._furthest = function (counts, targets, over) {
        let best = -1;
        let bestD = 0;
        for (let i = 0; i < counts.length; i++) {
            const d = counts[i] - targets[i];
            // over: the largest positive surplus; under: the largest deficit (most negative);
            // exact ties go to the later index, like max(by:) keeping the last maximal element.
            if (over ? (d > 0 && d >= bestD) : (d < 0 && d <= bestD)) {
                bestD = d;
                best = i;
            }
        }
        return best;
    };

    /**
     * settleCrew (MultiDisplay.swift:930-959): re-split the crew over the displays, touching
     * only the difference — over-target displays lose their last buddy of the kind with the
     * shrink-and-fade, under-target displays gain a pop-in spawn.
     */
    Coordinator.prototype.settleCrew = function (reason) {
        const settings = this._settings();
        if (!settings)
            return;
        this.crewSettled = true;
        const counts = settings.buddyCounts || [1, 1, 1, 1, 1, 1];
        if (!settings.dockBuddyEnabled || this.scenes.length === 0) {
            for (let i = 0; i < this.scenes.length; i++) {
                if (this.scenes[i].buddies && this.scenes[i].buddies.removeAllBuddies)
                    this.scenes[i].buddies.removeAllBuddies();
            }
            return;
        }
        for (let kind = 0; kind < KINDS; kind++) {
            const total = clamp(counts[kind] || 0, 0, COUNT_MAX);
            const targets = this._targets(total);
            const have = this.scenes.map(sc =>
                sc.buddies && sc.buddies.countOfKind ? sc.buddies.countOfKind(kind) : 0);
            // Remove from the displays most above target.
            for (;;) {
                const idx = this._furthest(have, targets, true);
                if (idx < 0)
                    break;
                const crew = this.scenes[idx].buddies;
                let victim = null;
                for (let i = crew.list.length - 1; i >= 0; i--) {
                    if (crew.list[i].kind === kind && !crew.list[i].dying) {
                        victim = crew.list[i];
                        break;
                    }
                }
                if (!victim)
                    break;
                crew.removeSingleBuddy(victim, true);
                have[idx]--;
            }
            // Spawn on the displays most below target.
            for (;;) {
                const idx = this._furthest(have, targets, false);
                if (idx < 0)
                    break;
                const crew = this.scenes[idx].buddies;
                if (!crew || !crew.spawnSingleBuddy)
                    break;
                crew.spawnSingleBuddy(kind, have[idx], true);
                have[idx]++;
            }
        }
    };

    /**
     * adjustCrew (MultiDisplay.swift:968-982): a single +/-1 for one kind — remove the last
     * buddy of the kind from the display furthest above target, or spawn on the one furthest
     * below. Returns false when nothing could be done.
     */
    Coordinator.prototype.adjustCrew = function (kind, delta) {
        const settings = this._settings();
        if (!settings || !settings.dockBuddyEnabled || this.scenes.length === 0)
            return false;
        const counts = settings.buddyCounts || [1, 1, 1, 1, 1, 1];
        const targets = this._targets(clamp(counts[kind] || 0, 0, COUNT_MAX));
        const have = this.scenes.map(sc =>
            sc.buddies && sc.buddies.countOfKind ? sc.buddies.countOfKind(kind) : 0);
        if (delta > 0) {
            // AppDelegate.swift:1719 — 3 per kind and 14 in total are the hard limits.
            if ((counts[kind] || 0) > COUNT_MAX)
                return false;
            let total = 0;
            for (let i = 0; i < KINDS; i++)
                total += counts[i] || 0;
            if (total > TOTAL_MAX)
                return false;
            const idx = this._furthest(have, targets, false);
            if (idx < 0)
                return false;
            const crew = this.scenes[idx].buddies;
            if (!crew || !crew.spawnSingleBuddy)
                return false;
            crew.spawnSingleBuddy(kind, have[idx], true);
            return true;
        }
        // Removal: the display furthest above target; when none is above (the count was just
        // lowered), the one with the most of the kind.
        let idx = this._furthest(have, targets, true);
        if (idx < 0) {
            let most = 0;
            for (let i = 0; i < have.length; i++) {
                if (have[i] >= most && have[i] > 0) {
                    most = have[i];
                    idx = i;
                }
            }
        }
        if (idx < 0)
            return false;
        const crew = this.scenes[idx].buddies;
        for (let i = crew.list.length - 1; i >= 0; i--) {
            if (crew.list[i].kind === kind && !crew.list[i].dying) {
                crew.removeSingleBuddy(crew.list[i], true);
                return true;
            }
        }
        return false;
    };

    /** The crew switch (setDockBuddyEnabled): re-settling applies it everywhere. */
    Coordinator.prototype.setEnabled = function (on) {
        this.settleCrew('the crew\'s switch');
    };

    /** visitPaceChanged (MultiDisplay.swift:777-779): every display draws a fresh interval. */
    Coordinator.prototype.resetDeadlines = function () {
        this.nextVisitAt = {};
    };

    /** Displays that may be visited or walked to: no fullscreen app, not paused (§6.2). */
    Coordinator.prototype._visitable = function (scene) {
        const out = [];
        for (let i = 0; i < this.scenes.length; i++) {
            const sc = this.scenes[i];
            if (sc !== scene && !sc.fullscreen && !sc.paused)
                out.push(sc);
        }
        return out;
    };

    /**
     * horizontalNeighbor (MultiDisplay.swift:714-726): frames whose vertical edges touch
     * within 3 pt and whose y-spans overlap by at least 80 pt (global coordinates, y down).
     */
    Coordinator.prototype._neighbor = function (scene, side) {
        const f = scene.frame;
        if (!f)
            return null;
        const aMinX = f.x;
        const aMaxX = f.x + f.width;
        const aMinY = f.y;
        const aMaxY = f.y + f.height;
        for (let i = 0; i < this.scenes.length; i++) {
            const sc = this.scenes[i];
            if (sc === scene || !sc.frame)
                continue;
            const g = sc.frame;
            const bMinX = g.x;
            const bMaxX = g.x + g.width;
            const touch = side < 0
                ? Math.abs(aMinX - bMaxX) <= 3     // the neighbour is on the left
                : Math.abs(aMaxX - bMinX) <= 3;    // the neighbour is on the right
            if (!touch)
                continue;
            const overlap = Math.min(aMaxY, g.y + g.height) - Math.max(aMinY, g.y);
            if (overlap >= 80)
                return sc;
        }
        return null;
    };

    /**
     * Walk-across (§6.3): a ground buddy pressed against a screen edge that a visitable
     * neighbour shares crosses over with p = 0.72 per frame. The Linux port enters the target
     * display by parachute ("walking-off exits are parachute entries"), just inside the edge
     * it walked towards.
     */
    Coordinator.prototype._walkAcross = function () {
        const settings = this._settings();
        if (!settings || !settings.buddyVisitingEnabled)
            return;
        for (let i = 0; i < this.scenes.length; i++) {
            const scene = this.scenes[i];
            const crew = scene.buddies;
            if (!crew || !crew.list)
                continue;
            // Copy: a migration mutates the list.
            const list = crew.list.slice();
            for (let j = 0; j < list.length; j++) {
                const b = list[j];
                if (b.falling || b.dying || b.wallSide !== 0 || b.windowPile ||
                    b === crew.dragged || b.migrateCooldown > 0)
                    continue;
                let side = 0;
                if (b.x <= 44)
                    side = -1;
                else if (b.x >= scene.width - 44)
                    side = 1;
                else
                    continue;
                const neighbor = this._neighbor(scene, side);
                if (!neighbor || neighbor.fullscreen || neighbor.paused)
                    continue;
                if (this._rnd(0, 1) >= 0.72)
                    continue;
                // Off it goes: instant removal here, a parachute entry on the target.
                const entryX = side > 0 ? 16 : neighbor.width - 16;
                crew.removeSingleBuddy(b, false);
                if (neighbor.buddies && neighbor.buddies.spawnParachutingBuddy)
                    neighbor.buddies.spawnParachutingBuddy(b.kind, entryX);
            }
        }
    };

    /**
     * maybeSendBuddyVisiting (MultiDisplay.swift:785-806): per-display deadlines; the target
     * is a less crowded display (or any when all are equal); no traveller or no target defers
     * the visit — the deadline stays in the past and it retries every frame.
     */
    Coordinator.prototype._parachuteVisits = function () {
        const settings = this._settings();
        if (!settings || !settings.buddyVisitingEnabled)
            return;
        const pace = PACE[clamp(settings.buddyVisitFrequency, 0, 2)] || PACE[1];
        for (let i = 0; i < this.scenes.length; i++) {
            const scene = this.scenes[i];
            if (scene.fullscreen || scene.paused)
                continue;
            const key = scene.index !== undefined ? scene.index : i;
            const visitable = this._visitable(scene);
            if (visitable.length === 0)
                continue;       // no deadline is created: nothing is banked (§6.4 step 2)
            if (this.nextVisitAt[key] === undefined) {
                this.nextVisitAt[key] = this.clock + this._rnd(pace[0], pace[1]);
                continue;
            }
            if (this.clock < this.nextVisitAt[key])
                continue;
            // Crowded -> less crowded (step 5).
            const crew = scene.buddies;
            const here = crew && crew.list ? crew.list.length : 0;
            const fewer = visitable.filter(sc => {
                const n = sc.buddies && sc.buddies.list ? sc.buddies.list.length : 0;
                return n < here;
            });
            let targets = fewer;
            if (fewer.length === 0) {
                const allEqual = visitable.every(sc => {
                    const n = sc.buddies && sc.buddies.list ? sc.buddies.list.length : 0;
                    return n === here;
                });
                if (allEqual)
                    targets = visitable;
            }
            if (targets.length === 0)
                continue;       // deferred: the deadline stays in the past
            const travellers = crew && crew.travellers ? crew.travellers(false) : [];
            if (travellers.length === 0)
                continue;       // deferred the same way
            const target = targets[Math.floor(this._rnd(0, 1) * targets.length) % targets.length];
            const buddy = travellers[Math.floor(this._rnd(0, 1) * travellers.length) % travellers.length];
            this.nextVisitAt[key] = this.clock + this._rnd(pace[2], pace[3]);
            this._parachute(buddy, scene, target);
        }
    };

    /** parachute (MultiDisplay.swift:821-826): instant removal, a parachute drop at rnd x. */
    Coordinator.prototype._parachute = function (buddy, from, to) {
        const margin = 70;
        const x = to.width > 180 ? this._rnd(margin, to.width - margin) : to.width * 0.5;
        from.buddies.removeSingleBuddy(buddy, false);
        if (to.buddies && to.buddies.spawnParachutingBuddy)
            to.buddies.spawnParachutingBuddy(buddy.kind, x);
    };

    /** Every frame: walk-across first, then the parachute visit deadlines. */
    Coordinator.prototype.tick = function (dt) {
        if (!(dt > 0))
            return;
        this.clock += dt;
        this._walkAcross();
        this._parachuteVisits();
    };

    /**
     * sendBuddyVisitingNow (MultiDisplay.swift:878-896): one parachute visit right now — onto
     * the display the user clicked on when possible. Does NOT check buddyVisitingEnabled: the
     * button works with 自动串门 off. hereIndex is the position of that scene in the array
     * given to setScenes, or -1.
     */
    Coordinator.prototype.sendVisitNow = function (hereIndex) {
        const scenes = this.scenes;
        const free = scenes.filter(sc => !sc.fullscreen && !sc.paused);
        if (free.length < 2)
            return null;
        const here = (hereIndex >= 0 && hereIndex < scenes.length) ? scenes[hereIndex] : null;
        for (let pass = 0; pass < 2; pass++) {
            const ignoreCooldown = pass === 1;
            // candidates = every (scene, traveller) pair, shuffled
            const candidates = [];
            for (let i = 0; i < scenes.length; i++) {
                const crew = scenes[i].buddies;
                if (!crew || !crew.travellers)
                    continue;
                const travellers = crew.travellers(ignoreCooldown);
                for (let j = 0; j < travellers.length; j++)
                    candidates.push({scene: scenes[i], buddy: travellers[j]});
            }
            // Fisher-Yates with the coordinator's stream.
            for (let i = candidates.length - 1; i > 0; i--) {
                const j = Math.floor(this._rnd(0, 1) * (i + 1));
                const tmp = candidates[i];
                candidates[i] = candidates[j];
                candidates[j] = tmp;
            }
            for (let k = 0; k < candidates.length; k++) {
                const cand = candidates[k];
                // First onto the display the user clicked on, then any visitable one.
                let target = null;
                if (here && cand.scene !== here && !here.fullscreen && !here.paused)
                    target = here;
                else {
                    const visitable = this._visitable(cand.scene);
                    if (visitable.length > 0)
                        target = visitable[Math.floor(this._rnd(0, 1) * visitable.length) % visitable.length];
                }
                if (!target || target === cand.scene)
                    continue;
                const fromIndex = scenes.indexOf(cand.scene);
                const toIndex = scenes.indexOf(target);
                this._parachute(cand.buddy, cand.scene, target);
                return {kind: cand.buddy.kind, from: fromIndex, to: toIndex};
            }
        }
        return null;
    };

    return {
        createCrew: createCrew,
        createCoordinator: createCoordinator,
        KINDS: KINDS,
        SPEED: SPEED,
        LOVES_DOCK: LOVES_DOCK,
        TITLES: TITLES,
        EMOJI: EMOJI,
        COUNT_MAX: COUNT_MAX,
        TOTAL_MAX: TOTAL_MAX,
        Art: null,
        Paint: null,
    };
})();
