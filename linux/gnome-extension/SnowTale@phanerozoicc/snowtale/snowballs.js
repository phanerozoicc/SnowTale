// SnowTale — snowballs and snowmen: rolling them over the snow, dragging and throwing them,
// stacking three into a snowman.
//
// Classic GJS module: only top-level `var` is visible to importers. Pure logic: no GNOME imports;
// drawing uses the cairo context it is handed (scene coordinates: x right, y up).
//
// Port of the mouse part of Sources/SnowScene.swift (§3 of snow.md): the same numbers, the same
// state machine. A ball's (x, y) is its CENTRE; resting on a pile it sits at topY + r - 1.5.

var Snowballs = (function () {
    'use strict';

    const GRAVITY = 900;
    const START_R = 3;                   // Cfg.ballStartRadius
    const MAX_R = 28;                    // Cfg.ballMaxRadius

    function clamp(v, lo, hi) {
        return v < lo ? lo : (v > hi ? hi : v);
    }

    function create(scene) {
        return new System(scene);
    }

    function System(scene) {
        this.scene = scene;
        this.list = [];
        this.active = null;      // the ball being rolled by the pointer
        this.dragged = null;     // the ball being dragged
        this._dragOffset = {x: 0, y: 0};
        this._dragVel = {x: 0, y: 0};
    }

    System.prototype.count = function () {
        return this.list.length;
    };

    // ----- small helpers ----------------------------------------------------------------

    /** Every ball of b's stack, bottom first (b itself included when it is the base). */
    System.prototype.stackFrom = function (b) {
        const out = [];
        let cur = this.baseOf(b);
        while (cur) {
            out.push(cur);
            cur = this.above(cur);
        }
        return out;
    };

    System.prototype.baseOf = function (b) {
        let cur = b;
        while (cur && cur.below)
            cur = cur.below;
        return cur;
    };

    System.prototype.above = function (b) {
        for (let i = 0; i < this.list.length; i++) {
            if (this.list[i].below === b)
                return this.list[i];
        }
        return null;
    };

    System.prototype.isStackTop = function (b) {
        return !this.above(b);
    };

    /** The balls of a snowman: a resting, decorated base with its two tiers. */
    System.prototype.snowmen = function () {
        const out = [];
        for (let i = 0; i < this.list.length; i++) {
            const base = this.list[i];
            if (base.falling || base.dragging || base.hidden || base.decor || base.below)
                continue;
            const body = this.above(base);
            if (!body)
                continue;
            const head = this.above(body);
            if (!head || !head.decor)
                continue;
            out.push({
                x: head.x, y: head.y, r: head.r,
                balls: [base, body, head],
                bob: () => { base.bobUntil = this.scene.t + 1.2; },
                rock: () => { base.rockUntil = this.scene.t + 1.0; base.rockDir = -base.rockDir || 1; },
            });
        }
        return out;
    };

    // ----- hit testing and input ---------------------------------------------------------

    /**
     * The ball the pointer is over (SnowScene.swift:647): resting (or stacked), visible,
     * within r + 2 of its centre, highest y wins.
     */
    System.prototype.hitTest = function (x, y) {
        let best = null;
        for (let i = 0; i < this.list.length; i++) {
            const b = this.list[i];
            if (b.falling || b.hidden)
                continue;
            const dx = x - b.x;
            const dy = y - b.y;
            if (dx * dx + dy * dy > (b.r + 2) * (b.r + 2))
                continue;
            if (!best || b.y > best.y)
                best = b;
        }
        return best;
    };

    /** One input rectangle per hittable ball (the shell glue turns them into reactive actors). */
    System.prototype.hitRegions = function (out) {
        if (!this.scene.settings.snowballsEnabled)
            return;
        for (let i = 0; i < this.list.length; i++) {
            const b = this.list[i];
            if (b.falling || b.hidden)
                continue;
            const pad = 4;
            out.push({x: b.x - b.r - pad, y: b.y - b.r - pad, w: 2 * (b.r + pad), h: 2 * (b.r + pad)});
        }
    };

    /**
     * A press on or near a ball (mouseDown, SnowScene.swift:671-738): a snowman moves as a
     * whole, a lone or upper ball comes apart from what sits on it.
     */
    System.prototype.press = function (x, y) {
        if (!this.scene.settings.snowballsEnabled)
            return false;
        const b = this.hitTest(x, y);
        if (!b)
            return false;
        const hasAbove = !!this.above(b);
        if (!b.below && hasAbove) {
            // Grabbing the base of a snowman: the whole snowman is dragged.
            for (const tier of this.stackFrom(b)) {
                tier.pile = null;
                tier.dragging = false;
            }
            b.dragging = true;
            b.pile = null;
        } else {
            // A lone or upper ball: everything above it drops off.
            let above = this.above(b);
            while (above) {
                const next = this.above(above);
                this._drop(above, {x: this.scene.rnd(-50, 50), y: this.scene.rnd(40, 100)}, false, false);
                above = next;
            }
            this._removeDecor(this.baseOf(b));
            b.below = null;
            b.dragging = true;
            b.pile = null;
        }
        this.dragged = b;
        this.active = null;
        this._dragOffset.x = b.x - x;
        this._dragOffset.y = b.y - y;
        this._dragVel.x = 0;
        this._dragVel.y = 0;
        this._lastDragPos = {x: b.x, y: b.y};
        return true;
    };

    /** stepDrag (SnowScene.swift:846-860): the ball follows the pointer, its speed is smoothed. */
    System.prototype.drag = function (x, y) {
        const b = this.dragged;
        if (!b)
            return;
        const target = {x: x + this._dragOffset.x, y: y + this._dragOffset.y};
        const dt = this.scene.dt > 0 ? this.scene.dt : 1 / 60;
        const v = {x: (target.x - b.x) / dt, y: (target.y - b.y) / dt};
        const blend = 1 - Math.pow(0.7, dt * 60);
        this._dragVel.x = this._dragVel.x * (1 - blend) + v.x * blend;
        this._dragVel.y = this._dragVel.y * (1 - blend) + v.y * blend;
        const moved = target.x - b.x;
        b.x = target.x;
        b.y = target.y;
        b.speckRot -= moved / b.r;
        // Stacked tiers follow the base.
        let under = b;
        let cur = this.above(b);
        while (cur) {
            cur.x = under.x;
            cur.y = under.y + under.r + cur.r * 0.82;
            under = cur;
            cur = this.above(cur);
        }
    };

    /** mouseUp (SnowScene.swift:752-844): stack or throw. */
    System.prototype.release = function () {
        const b = this.dragged;
        if (!b)
            return;
        b.dragging = false;
        this.dragged = null;
        if (this.isStackTop(b) && !b.below) {
            const target = this._stackTarget(b);
            if (target) {
                this._stack(b, target);
                return;
            }
        }
        this._drop(b, {
            x: clamp(this._dragVel.x * 0.5, -600, 600),
            y: clamp(this._dragVel.y * 0.5, -400, 400),
        }, true, false);
    };

    // ----- stacking -----------------------------------------------------------------------

    /** A ball dropped just above another ball (that is not a full snowman yet) lands on it. */
    System.prototype._stackTarget = function (b) {
        let best = null;
        let bestDist = Infinity;
        for (let i = 0; i < this.list.length; i++) {
            const c = this.list[i];
            if (c === b || c.falling || c.dragging || c.hidden)
                continue;
            if (this.above(c))
                continue;
            const chain = this.stackFrom(this.baseOf(c));
            if (chain.length >= 3)
                continue;
            const dx = Math.abs(b.x - c.x);
            const dy = b.y - c.y;
            if (dx >= c.r * 0.9 + b.r * 0.3 || dy <= 0 || dy >= c.r + b.r + 30)
                continue;
            if (dx < bestDist) {
                best = c;
                bestDist = dx;
            }
        }
        return best;
    };

    System.prototype._stack = function (b, target) {
        b.below = target;
        b.falling = false;
        b.pile = null;
        b.vx = 0;
        b.vy = 0;
        b.x = target.x;
        b.y = target.y + target.r + b.r * 0.82;
        const chain = this.stackFrom(this.baseOf(b));
        if (chain.length === 3)
            this._makeSnowman(chain);
    };

    System.prototype._removeDecor = function (base) {
        for (const x of this.stackFrom(base))
            x.decor = false;
    };

    /**
     * Three stacked balls become a snowman (makeSnowman): the decor is drawn from the ball
     * radii at draw time, and the statistics count one more.
     */
    System.prototype._makeSnowman = function (chain) {
        const base = chain[0];
        const body = chain[1];
        const head = chain[2];
        this._removeDecor(base);
        head.decor = true;
        body.decorArms = true;
        this.scene.addSnowman();
    };

    // ----- rolling ------------------------------------------------------------------------

    /**
     * updateRolling (SnowScene.swift:1001-1067), every frame while nothing is dragged: moving
     * the pointer sideways over snow rolls the ball under it (or starts one) through the snow.
     */
    System.prototype._stepRolling = function () {
        const s = this.scene;
        const m = s.mouse;
        if (!s.settings.snowballsEnabled || s.fullscreen || this.dragged)
            return;
        const dx = m.dx;
        // Pick the pile: the active ball keeps its pile while the pointer stays close.
        let p = null;
        let b = this.active;
        if (b && !b.falling && !b.dragging && b.pile && this.isStackTop(b) &&
            Math.abs(m.y - b.pile.topY) < Math.max(42, 2 * b.r + 12) && Math.abs(dx) < b.r + 36) {
            p = b.pile;
        } else {
            b = null;
            p = s.surfaceUnder(m.x, m.y);
            if (!p) {
                this.active = null;
                return;
            }
        }
        if (Math.abs(dx) <= 0.2)
            return;
        // Pick or create the ball on that pile.
        if (!b || b.pile !== p || !this.isStackTop(b) || Math.abs(b.x - (m.x - dx)) >= b.r + 32) {
            b = null;
            for (let i = 0; i < this.list.length; i++) {
                const c = this.list[i];
                if (c.pile !== p || c.falling || c.dragging)
                    continue;
                if (Math.abs(c.x - m.x) >= c.r + 10)
                    continue;
                // Snowmen are never started by rolling (SnowScene.swift:1029).
                if (this.baseOf(c) === c && this.stackFrom(c).length >= 3) {
                    this.active = null;
                    return;
                }
                b = c;
                break;
            }
            if (!b) {
                const c = p.colAt(m.x);
                if (c < 0 || p.occ[c] || p.h[c] <= 1.5) {
                    this.active = null;
                    return;
                }
                b = {
                    x: m.x, y: p.topY + START_R - 1.5, r: START_R,
                    vx: 0, vy: 0, pile: p, below: null,
                    falling: false, dragging: false, hidden: false,
                    slideVx: 0, dropStartY: 0, burstOnLand: false,
                    decor: false, decorArms: false, shooter: null,
                    speckRot: this.scene.rnd(0, 6.28),
                    born: s.t,
                };
                this.list.push(b);
                this.trimBalls();
            }
        }
        this.active = b;
        // Roll it through the snow; it leaves the pile at the edge (a window ledge).
        let newX;
        const isGround = p === s.ground;
        if (isGround) {
            newX = clamp(m.x, p.minX + b.r, p.minX + p.width - b.r);
        } else {
            newX = clamp(m.x, p.minX - 2, p.minX + p.width + 2);
        }
        const moved = newX - b.x;
        if (Math.abs(moved) > 0.01) {
            this._roll(b, p, newX);
            this._push(b, p, moved > 0 ? 1 : -1);
        }
        if (!isGround && (m.x < p.minX + 1 || m.x > p.minX + p.width - 1)) {
            // Rolled off the ledge: it falls.
            const offLeft = m.x < p.minX + 1;
            b.x = offLeft ? p.minX - 2 : p.minX + p.width + 2;
            b.y = p.topY + b.r - 1.5;
            this.active = null;
            this._drop(b, {x: clamp(dx * 20, -220, 220) + (offLeft ? -45 : 45), y: 8}, true, false);
        }
    };


    /** roll (SnowScene.swift:1069-1093): the ball collects the snow it passes over and grows. */
    System.prototype._roll = function (b, p, newX) {
        if (b.r < MAX_R) {
            let collected = 0;
            const from = Math.min(b.x, newX) - b.r * 0.8;
            const to = Math.max(b.x, newX) + b.r * 0.8;
            const moved = Math.abs(newX - b.x);
            const frac = Math.min(0.6, 0.6 * moved / (1.6 * b.r));
            const c0 = Math.max(0, p.colAt(from));
            const c1 = Math.min(p.n - 1, p.colAt(to));
            for (let c = c0; c <= c1 && c0 >= 0; c++) {
                if (p.occ[c])
                    continue;
                const take = p.h[c] * frac;
                p.h[c] -= take;
                p.total -= take;
                collected += take;
            }
            const area = Math.PI * b.r * b.r + collected * 3 * 0.8;
            b.r = Math.min(MAX_R, Math.sqrt(area / Math.PI));
        }
        const moved = newX - b.x;
        b.x = newX;
        b.speckRot -= moved / b.r;
    };

    /** Chain push (SnowScene.swift:1095-1115): resting balls ahead are shoved along. */
    System.prototype._push = function (pusher, p, dir) {
        for (let i = 0; i < this.list.length; i++) {
            const o = this.list[i];
            if (o === pusher || o.falling || o.dragging || !this.isStackTop(o) || o.pile !== p)
                continue;
            if (dir > 0 && o.x <= pusher.x)
                continue;
            if (dir < 0 && o.x >= pusher.x)
                continue;
            const need = pusher.x + dir * (pusher.r + o.r);
            const gap = dir > 0 ? need - o.x : o.x - need;
            if (gap <= 0)
                continue;
            const isGround = p === this.scene.ground;
            const lo = isGround ? p.minX + o.r : p.minX;
            const hi = isGround ? p.minX + p.width - o.r : p.minX + p.width;
            let nx = need;
            let off = false;
            if (nx < lo) {
                nx = lo;
                off = !isGround;
            } else if (nx > hi) {
                nx = hi;
                off = !isGround;
            }
            this._roll(o, p, nx);
            if (off) {
                o.x = nx;
                o.y = p.topY + o.r - 1.5;
                this._drop(o, {x: dir * 140, y: 25}, true, false);
            } else if (isGround) {
                o.x = clamp(o.x, lo, hi);
            }
        }
    };

    // ----- physics -------------------------------------------------------------------------

    System.prototype._drop = function (b, vel, keepStack, burst) {
        b.falling = true;
        b.dragging = false;
        b.pile = null;
        b.slideVx = 0;
        b.dropStartY = b.y;
        b.burstOnLand = !!burst;
        b.vx = vel.x;
        b.vy = vel.y;
        if (!keepStack)
            b.below = null;
    };

    /** stepBalls (SnowScene.swift:1142-1286): falling, sliding, stacking, resting. */
    System.prototype.step = function (dt) {
        const s = this.scene;
        this._stepRolling();
        if (this.dragged)
            this.drag(s.mouse.x + 0, s.mouse.y + 0);   // keep the drag fresh even without moves
        const list = this.list;
        for (let i = list.length - 1; i >= 0; i--) {
            const b = list[i];
            if (b.dragging)
                continue;
            if (b.below) {
                // Stacked: glued to the tier underneath.
                const under = b.below;
                if (list.indexOf(under) < 0) {
                    b.below = null;
                    this._drop(b, {x: 0, y: 0}, false, false);
                    continue;
                }
                b.x = under.x;
                b.y = under.y + under.r + b.r * 0.82;
                continue;
            }
            if (b.falling) {
                const prevY = b.y;
                const prevBottom = prevY - b.r;
                b.vy -= GRAVITY * dt;
                b.x += b.vx * dt;
                b.y += b.vy * dt;
                b.speckRot -= b.vx * dt / b.r;
                if (b.y < -2 * b.r || b.x < -100 || b.x > s.width + 100) {
                    list.splice(i, 1);
                    continue;
                }
                if (b.vy < 0) {
                    const bottom = b.y - b.r;
                    const target = s.landingSurface(b.x, prevBottom, bottom);
                    if (target) {
                        this._land(b, target.pile, list, i);
                        continue;
                    }
                }
                continue;
            }
            if (b.pile) {
                // Resting: sliding to a stop, following its pile, possibly slipping off a ledge.
                const p = b.pile;
                if (Math.abs(b.slideVx) > 2) {
                    b.x += b.slideVx * dt;
                    b.slideVx *= Math.max(0, 1 - 6.5 * dt);
                    b.speckRot -= b.slideVx * dt / b.r;
                } else {
                    b.slideVx = 0;
                }
                if (p === s.ground) {
                    b.x = clamp(b.x, p.minX + b.r, p.minX + p.width - b.r);
                } else if (b.x < p.minX || b.x > p.minX + p.width) {
                    this._drop(b, {x: b.slideVx, y: 5}, true, false);
                    continue;
                }
                b.y = p.topY + b.r - 1.5;
                const c = p.colAt(b.x);
                b.hidden = c < 0 || !!p.occ[c];
            } else {
                // No support: it drops.
                this._drop(b, {x: 0, y: 0}, false, false);
            }
        }
    };

    /** The ball reached a surface (SnowScene.swift:1173-1286): shatter, stack or rest. */
    System.prototype._land = function (b, pile, list, i) {
        const s = this.scene;
        const fallDist = b.dropStartY - (pile.topY + b.r);
        const isGround = pile === s.ground;
        const shatter = b.burstOnLand || b.shooter || isGround;
        if (shatter) {
            this._shatter(b, pile, list, i);
            return;
        }
        if (this.isStackTop(b) && !b.decor) {
            const target = this._stackTarget(b);
            if (target && Math.abs(target.y - (pile.topY + target.r)) < 60) {
                this._stack(b, target);
                return;
            }
        }
        // Lands intact on the ledge.
        b.falling = false;
        b.pile = pile;
        b.slideVx = clamp(b.vx * 0.42, -170, 170);
        b.y = pile.topY + b.r - 1.5;
        b.vx = 0;
        b.vy = 0;
        b.shooter = null;
        s.particles.splash(b.x, b.y, 5, -70, 70, 30, 100);
    };

    /**
     * The ball shatters (shatterStack / splat, SnowScene.swift:1125-1140): the base leaves a
     * mound in the pile, upper tiers and projectiles just poof.
     */
    System.prototype._shatter = function (b, pile, list, i) {
        const s = this.scene;
        // What was stacked on it goes too.
        let above = this.above(b);
        while (above) {
            const next = this.above(above);
            const idx = list.indexOf(above);
            if (idx >= 0) {
                s.particles.poof(above.x, above.y, above.r, b.vx, {});
                list.splice(idx, 1);
            }
            above = next;
        }
        // A mound of snow where it hit: pi r^2 x 0.7 of ball area spread as column height.
        const snow = Math.PI * b.r * b.r * 0.7 / 3;
        const half = Math.max(2, Math.floor(b.r * 1.4 / 3));
        const c0 = pile.colAt(b.x);
        if (c0 >= 0) {
            let weightSum = 0;
            for (let k = -half; k <= half; k++)
                weightSum += half + 1 - Math.abs(k);
            for (let k = -half; k <= half; k++) {
                const c = c0 + k;
                if (c < 0 || c >= pile.n || pile.occ[c])
                    continue;
                const w = (half + 1 - Math.abs(k)) / weightSum;
                const room = pile.caps[c] - pile.h[c];
                const deposit = Math.min(room, snow * w);
                if (deposit > 0) {
                    pile.h[c] += deposit;
                    pile.total += deposit;
                }
            }
        }
        const n = Math.min(14, Math.floor(b.r * 0.6) + 2);
        for (let k = 0; k < n; k++) {
            s.particles.spawnClump(b.x, pile.topY + 2,
                b.vx * 0.2 + s.rnd(-90, 90), s.rnd(60, 180),
                {canSettle: true, settleBelowY: pile.topY + 1, sourceID: pile.ownerId});
        }
        list.splice(list.indexOf(b), 1);
    };

    /** splat alias kept for the contract: poof a ball in place (projectile hit by the plow). */
    System.prototype.poofBall = function (b) {
        const idx = this.list.indexOf(b);
        if (idx < 0)
            return;
        this.scene.particles.poof(b.x, b.y, b.r, b.vx || 0, {});
        let above = this.above(b);
        while (above) {
            const next = this.above(above);
            const ai = this.list.indexOf(above);
            if (ai >= 0) {
                this.scene.particles.poof(above.x, above.y, above.r, 0, {});
                this.list.splice(ai, 1);
            }
            above = next;
        }
        this.list.splice(this.list.indexOf(b), 1);
    };

    // ----- mass operations (plows, shake-off, fullscreen) -------------------------------------

    /** Every resting ball on the pile starts falling (SnowScene.swift:471-479). */
    System.prototype.dropOnPile = function (pile, vel, keepStack, burst) {
        if (!pile)
            return;
        const s = this.scene;
        for (let i = 0; i < this.list.length; i++) {
            const b = this.list[i];
            if (b.pile !== pile || b.falling || b.dragging)
                continue;
            if (!keepStack && (b.below || this.above(b))) {
                // Breaking a snowman apart: each tier falls on its own.
                for (const tier of this.stackFrom(this.baseOf(b))) {
                    if (tier.falling || tier.dragging)
                        continue;
                    this._removeDecor(this.baseOf(tier));
                    tier.below = null;
                    this._drop(tier, {
                        x: vel.x + s.rnd(-30, 30),
                        y: vel.y + s.rnd(-20, 40),
                    }, false, burst);
                }
                continue;
            }
            this._drop(b, {x: vel.x, y: vel.y}, keepStack, burst);
        }
    };

    /** The plow passes: balls on the pile between the columns poof into loose snow. */
    System.prototype.poofOnPile = function (pile, fromX, toX, vxMin, vxMax) {
        if (!pile)
            return;
        const s = this.scene;
        const lo = Math.min(fromX, toX);
        const hi = Math.max(fromX, toX);
        for (let i = this.list.length - 1; i >= 0; i--) {
            const b = this.list[i];
            if (b.pile !== pile || b.falling || b.dragging)
                continue;
            if (b.x < lo || b.x > hi)
                continue;
            for (const tier of this.stackFrom(this.baseOf(b))) {
                const idx = this.list.indexOf(tier);
                if (idx < 0)
                    continue;
                s.particles.poof(tier.x, tier.y, tier.r, s.rnd(vxMin, vxMax), {vyMin: 90, vyMax: 220});
                this.list.splice(idx, 1);
            }
        }
    };

    /** "💨 摇落积雪": every resting ball drops and shatters where it lands. */
    System.prototype.dropAll = function () {
        const s = this.scene;
        for (let i = 0; i < this.list.length; i++) {
            const b = this.list[i];
            if (b.falling || b.dragging || !b.pile)
                continue;
            if (b.below)
                continue;      // tiers fall with their base
            this._removeDecor(b);
            for (const tier of this.stackFrom(b))
                tier.below = null;
            this._drop(b, {x: s.rnd(-220, 220), y: s.rnd(200, 380)}, false, true);
        }
    };

    System.prototype.enterFullscreen = function () {
        // Falling balls and projectiles vanish; resting ones are hidden (SnowScene.swift:499-540).
        for (let i = this.list.length - 1; i >= 0; i--) {
            const b = this.list[i];
            if (b.falling || b.shooter) {
                this._removeDecor(this.baseOf(b));
                let above = this.above(b);
                while (above) {
                    const next = this.above(above);
                    const idx = this.list.indexOf(above);
                    if (idx >= 0)
                        this.list.splice(idx, 1);
                    above = next;
                }
                const idx = this.list.indexOf(b);
                if (idx >= 0)
                    this.list.splice(idx, 1);
            }
        }
        for (const b of this.list)
            b.hidden = true;
        this.active = null;
        if (this.dragged) {
            this.dragged.dragging = false;
            this.dragged = null;
        }
    };

    System.prototype.leaveFullscreen = function () {
        for (const b of this.list) {
            if (b.pile) {
                const c = b.pile.colAt(b.x);
                b.hidden = c < 0 || !!b.pile.occ[c];
            } else {
                b.hidden = false;
            }
        }
    };

    /** Visibility follows the occlusion of the column the ball rests in. */
    System.prototype.refreshVisibility = function () {
        if (this.scene.fullscreen)
            return;
        for (const b of this.list) {
            if (!b.pile || b.falling || b.dragging)
                continue;
            const c = b.pile.colAt(b.x);
            b.hidden = c < 0 || !!b.pile.occ[c];
        }
    };

    System.prototype.removeAll = function () {
        this.list.length = 0;
        this.active = null;
        this.dragged = null;
    };

    /**
     * trimBalls (SnowScene.swift:1117-1123): at most 20 balls per display; the earliest resting,
     * decor-less ball that is not being rolled goes first.
     */
    System.prototype.trimBalls = function () {
        const maxBalls = this.scene.settings.maxBalls || 20;
        while (this.list.length > maxBalls) {
            let victim = -1;
            for (let i = 0; i < this.list.length; i++) {
                const b = this.list[i];
                if (b.falling || b.dragging || b.decor || b === this.active)
                    continue;
                victim = i;
                break;
            }
            if (victim < 0)
                break;
            const b = this.list[victim];
            this.list.splice(victim, 1);
            // What was stacked on it falls apart.
            let above = this.above(b);
            while (above) {
                const next = this.above(above);
                this._drop(above, {x: 0, y: 20}, false, false);
                above = next;
            }
        }
    };

    // ----- throwing (buddies, the cannon) ---------------------------------------------------

    /** A snowball in flight: toss (buddyTossSnowball) or a cannon ball. */
    System.prototype.toss = function (x, y, vx, vy, r, opts) {
        opts = opts || {};
        const b = {
            x, y, r,
            vx, vy, pile: null, below: null,
            falling: true, dragging: false, hidden: false,
            slideVx: 0, dropStartY: y, burstOnLand: !!opts.burst,
            decor: false, decorArms: false, shooter: opts.shooter || null,
            speckRot: this.scene.rnd(0, 6.28),
            born: this.scene.t,
        };
        this.list.push(b);
        this.trimBalls();
        return b;
    };

    // ----- the random snowman ---------------------------------------------------------------

    /**
     * ⛄ 堆个雪人 (buildRandomSnowman, festive.md §3.6): three balls at an open spot of the
     * ground, popping in staggered. There is no Dock on GNOME: the ground is the only place.
     */
    System.prototype.buildRandomSnowman = function () {
        const s = this.scene;
        const pile = s.ground;
        const radii = [22, 16, 11.5];
        // An open column: 55 pt away from other balls, 14 columns from the edges.
        const margin = 14;
        const open = [];
        for (let c = margin; c < pile.n - margin; c++) {
            if (pile.occ[c])
                continue;
            const x = pile.colX(c);
            let clear = true;
            for (let i = 0; i < this.list.length; i++) {
                if (Math.abs(this.list[i].x - x) < 55) {
                    clear = false;
                    break;
                }
            }
            if (clear)
                open.push(c);
        }
        let x;
        if (open.length > 0) {
            x = pile.colX(s.pick(open));
        } else {
            x = s.rnd(80, Math.max(90, s.width - 80));
        }
        return this.buildSnowman(pile, x, radii);
    };

    /**
     * Builds one three-tier snowman at x on pile (contract: the buddies use it for their own
     * snowmen). The bottom ball rests on the pile surface, the tiers stack with a 0.82 overlap,
     * head and arms wear the decor. Returns the three balls (bottom first).
     */
    System.prototype.buildSnowman = function (pile, x, radii) {
        const s = this.scene;
        let y = pile.topY;
        let under = null;
        const balls = [];
        for (let i = 0; i < 3; i++) {
            const r = radii[i];
            const cy = i === 0 ? pile.topY + r - 1.5 : y + balls[i - 1].r + r * 0.82;
            const b = {
                x, y: cy, r,
                vx: 0, vy: 0, pile: i === 0 ? pile : null, below: under,
                falling: false, dragging: false, hidden: false,
                slideVx: 0, dropStartY: 0, burstOnLand: false,
                decor: i === 2, decorArms: i === 1, shooter: null,
                speckRot: s.rnd(0, 6.28),
                born: s.t, popT: s.t + i * 0.08,
            };
            balls.push(b);
            under = b;
            y = cy;
            this.list.push(b);
        }
        this.scene.addSnowman();
        return balls;
    };

    // ----- drawing --------------------------------------------------------------------------

    /**
     * The balls (makeSnowballTexture / specks, snow.md §3.6): a lit body that never rotates and
     * a speck layer that does. Snowmen wear their decor (makeSnowman).
     */
    System.prototype.draw = function (cr) {
        const P = Snowballs.Paint;
        const s = this.scene;
        // Painter order: lower balls first, stacked tiers after their base.
        const sorted = this.list.slice().sort((a, b) => (a.y - a.r) - (b.y - b.r));
        for (let i = 0; i < sorted.length; i++) {
            const b = sorted[i];
            if (b.hidden)
                continue;
            let scale = 1;
            if (b.popT !== undefined) {
                // buildRandomSnowman's pop-in: scale 0.2 -> 1.08 (0.14 s) -> 1.0 (0.08 s).
                const k = s.t - b.popT;
                if (k < 0)
                    continue;
                if (k < 0.14)
                    scale = 0.2 + (1.08 - 0.2) * (k / 0.14);
                else if (k < 0.22)
                    scale = 1.08 - 0.08 * ((k - 0.14) / 0.08);
            }
            const r = b.r * scale;
            // The lit body: a radial gradient, brightest up-left.
            const g = P.radialGradient(cr, b.x - r * 0.24, b.y + r * 0.28, 0, b.x, b.y, r * 1.1, [
                [0, [1, 1, 1]],
                [0.55, [0.94, 0.96, 1.00]],
                [1, [0.68, 0.75, 0.88]],
            ]);
            cr.save();
            cr.setSource(g);
            P.circle(cr, b.x, b.y, r);
            cr.fill();
            cr.restore();
            // The specks: small blue-gray discs that rotate with the rolling.
            cr.save();
            P.circle(cr, b.x, b.y, r * 0.94);
            cr.clip();
            cr.translate(b.x, b.y);
            cr.rotate(b.speckRot);
            cr.setSourceRGBA(0.66, 0.73, 0.87, 0.4);
            for (let k = 0; k < 8; k++) {
                const a = k * 0.7854 + (i % 5) * 0.35;
                const rr = r * (0.3 + (k % 3) * 0.22);
                cr.arc(Math.cos(a) * rr, Math.sin(a) * rr, Math.max(1, r * 0.05), 0, 2 * Math.PI);
                cr.fill();
            }
            cr.restore();
            if (b.decorArms)
                this._drawArms(cr, b, r);
            if (b.decor)
                this._drawFace(cr, b, r);
        }
    };

    /** The snowman's face, scarf and hat (makeSnowman, R = the head's radius). */
    System.prototype._drawFace = function (cr, b, R) {
        const P = Snowballs.Paint;
        const x = b.x;
        const y = b.y;
        // Eyes
        for (const sx of [-1, 1]) {
            P.circle(cr, x + sx * R * 0.3, y + R * 0.22, Math.max(1, R * 0.09));
            P.fill(cr, [0.08, 0.08, 0.08]);
        }
        // Carrot
        P.polygon(cr, [
            [x + R * 0.02, y + R * 0.06],
            [x + R * 0.75, y - R * 0.04],
            [x + R * 0.02, y - R * 0.12],
        ]);
        P.fill(cr, [0.96, 0.52, 0.13]);
        // Smile
        for (let k = 0; k < 5; k++) {
            const a = Math.PI * (1.2 + 0.15 * k);
            P.circle(cr, x + Math.cos(a) * R * 0.42, y + Math.sin(a) * R * 0.42 - R * 0.05, Math.max(0.7, R * 0.05));
            P.fill(cr, [0.1, 0.1, 0.1]);
        }
        // Scarf
        P.roundRect(cr, x, y - R * 0.83, R * 1.7, R * 0.3, R * 0.12);
        P.fill(cr, [0.82, 0.16, 0.18]);
        P.node(cr, x + R * 0.44, y - R * 1.2, -0.15, 1, 1, () => {
            P.roundRect(cr, 0, 0, R * 0.28, R * 0.7, R * 0.08);
            P.fill(cr, [0.82, 0.16, 0.18]);
        });
        // Hat
        P.roundRect(cr, x, y + R * 0.88, R * 1.55, Math.max(2.2, R * 0.22), R * 0.08);
        P.fill(cr, [0.14, 0.14, 0.14]);
        P.roundRect(cr, x, y + R * 1.32, R * 1.0, R * 0.85, R * 0.1);
        P.fill(cr, [0.14, 0.14, 0.14]);
        P.roundRect(cr, x, y + R * 1.03, R * 1.02, Math.max(1.6, R * 0.18), R * 0.05);
        P.fill(cr, [0.82, 0.16, 0.18]);
    };

    /** Buttons and stick arms on the middle ball (B = its radius). */
    System.prototype._drawArms = function (cr, b, B) {
        const P = Snowballs.Paint;
        const x = b.x;
        const y = b.y;
        for (let k = 0; k < 3; k++) {
            P.circle(cr, x, y + B * (0.35 - 0.33 * k), Math.max(0.8, B * 0.07));
            P.fill(cr, [0.08, 0.08, 0.08]);
        }
        const brown = [0.42, 0.28, 0.16];
        const w = Math.max(1.2, B * 0.09);
        for (const sx of [-1, 1]) {
            P.line(cr, [[x + sx * B * 0.85, y + B * 0.15], [x + sx * B * 1.75, y + B * 0.65]], w, brown);
            P.line(cr, [[x + sx * B * 1.4, y + B * 0.45], [x + sx * B * 1.55, y + B * 0.85]], w * 0.8, brown);
        }
    };

    return {create: create, START_R: START_R, MAX_R: MAX_R};
})();
