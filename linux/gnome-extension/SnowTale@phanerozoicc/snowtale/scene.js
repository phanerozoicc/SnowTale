// SnowTale — one monitor's scene: what is where on that monitor, and what happens next.
//
// Classic GJS module: only top-level `var` is visible to importers. Pure logic: it imports
// nothing and never touches GNOME; the shell glue (snowtale/core.js) feeds it monitor sizes,
// window rectangles, the pointer and the settings, and hands it the scene modules to drive
// (snowtale/pile.js, particles.js, snowballs.js, buddies.js, festive.js). Runnable with plain gjs.
//
// Coordinates: logical pixels, origin at the monitor's bottom-left corner, x to the right,
// y upwards — the macOS app's scene coordinates, so its numbers port unchanged. The shell glue
// converts. Time is the scene's own: `t` only advances while the scene runs.
//
// There is no Dock on a GNOME desktop: the macOS app's "Dock" features are either absent (snow
// on the Dock, the ladder, the Dock magnification) or live on the bottom edge of the monitor,
// which is the ground pile (the crew's "dock lovers" walk there like everybody else).

var SnowScene = (function () {
    'use strict';

    var MAX_DT = 1 / 20;           // s; a hiccup or a resume never advances more than this
    var WINDOW_MIN_WIDTH = 80;     // a smaller window gets no snow on top ...
    var WINDOW_MIN_HEIGHT = 40;    // ... but still hides the ground snow behind it
    var WINDOW_INSET = 6.5;        // pt; a window's snow pile is this much narrower than the window
    var BACKDROP_WIDTH = 0.92;     // a window this wide and tall is a "backdrop": occluder only
    var BACKDROP_HEIGHT = 0.85;
    var SPACE_GRACE = 1.0;         // s; windows that move right after a workspace switch do not fling
    var RELAX_INTERVAL = 1 / 30;   // s; piles slump at this rate (the macOS app's window poll)
    var STATS_FLAKES_PER_LANDING = 1;

    function clamp(v, lo, hi) {
        return v < lo ? lo : (v > hi ? hi : v);
    }

    /** Small, fast, seedable PRNG (mulberry32): deterministic tests, no Math.random in the loop. */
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

    function Scene(opts) {
        this.index = opts.index;
        this.width = opts.width;
        this.height = opts.height;
        this.settings = opts.settings;
        this.modules = opts.modules;
        this.log = opts.log || function () {};
        this.fullscreen = false;     // a fullscreen window covers this monitor
        this.paused = false;         // "⏸ 暂停": nothing moves, nothing is drawn
        this.t = 0;                  // s; the scene clock
        this.dt = 0;
        this.mouse = {x: 0, y: 0, dx: 0, dy: 0, down: false, inside: false, downX: 0, downY: 0};
        this._rand = mulberry32(opts.seed === undefined ? 1 : opts.seed);
        this.flakes = opts.flakes || null;    // the falling-flake simulation (SnowSim.Sim), y downwards
        this._flakeLanded = 0;                // flakes that landed since the statistics were last read
        // What happened in this scene since it was created; the shell glue adds the persisted
        // baseline when it writes the statistics back (per-scene baselines would double count).
        this.stats = {
            flakesToday: 0,
            snowmenBuilt: 0,
            plowTrips: 0,
        };
        this.onStatsChanged = null;  // called with this.stats after addSnowman() / addPlowTrip()
        this.onSound = null;         // called with 'santa' | 'bells'
        this.dragOwner = null;       // the module that took the current press: 'buddies' | 'balls' | 'festive'
        this._lastMouse = {x: 0, y: 0, valid: false};
        this.spaceGraceUntil = 0;
        this._frame = 0;
        this._relaxedAt = 0;
        this._lastPollSig = null;
        this._appliedOrder = null;
        const Pile = this.modules.Pile;
        const S = this.settings;
        this.ground = new Pile.Pile(0, 0, this.width, S.groundPileMax, {allowMoundGrowth: true});
        this.ground.ownerId = 'ground';
        this.windows = [];           // front ... back: {id, rect, pile, prev}
        this._windowInfo = [];       // what the shell glue last reported (front ... back)

        this.particles = this.modules.Particles.create(this);
        this.balls = this.modules.Snowballs.create(this);
        this.festive = this.modules.Festive.create(this);
        this.buddies = this.modules.Buddies.createCrew(this);
    }

    // ----- random ------------------------------------------------------------------------------

    /** Uniform in 0 ... 1. */
    Scene.prototype.rand = function () {
        return this._rand();
    };

    /** Uniform float in [a, b]. */
    Scene.prototype.rnd = function (a, b) {
        return a + (b - a) * this._rand();
    };

    /** A random element of the array. */
    Scene.prototype.pick = function (array) {
        return array[Math.floor(this._rand() * array.length)];
    };

    // ----- settings and statistics -------------------------------------------------------------

    /** The shell glue replaced the settings snapshot: apply what the piles depend on. */
    Scene.prototype.applySettings = function () {
        const S = this.settings;
        this.ground.setMaxH(S.groundPileMax);
        for (let i = 0; i < this.windows.length; i++) {
            if (this.windows[i].pile)
                this.windows[i].pile.setMaxH(S.windowPileMax);
        }
        this.festive.syncSettings();
    };

    /**
     * The statistics changed; called by the modules (snowman built, plow trip). The shell glue
     * counts for the whole computer in onStatsChanged(kind); this scene's number is for tests.
     */
    Scene.prototype.addSnowman = function () {
        this.stats.snowmenBuilt++;
        if (this.onStatsChanged)
            this.onStatsChanged('snowman');
    };

    Scene.prototype.addPlowTrip = function () {
        this.stats.plowTrips++;
        if (this.onStatsChanged)
            this.onStatsChanged('plow');
    };

    /**
     * Asks for a sound: 'santa' (Santa's chime: any flight with Santa) or 'bells' (reindeer
     * bells: deer-only flights and the tree's chime, which also need the 🔔 铃 setting).
     */
    Scene.prototype.sound = function (name) {
        if (!this.settings.soundEffects || (name === 'bells' && !this.settings.jingle))
            return;
        if (this.onSound)
            this.onSound(name);
    };

    // ----- geometry -----------------------------------------------------------------------------

    /** All piles that can carry snow: the window piles front ... back, then the ground. */
    Scene.prototype.piles = function () {
        const out = [];
        for (let i = 0; i < this.windows.length; i++) {
            if (this.windows[i].pile)
                out.push(this.windows[i].pile);
        }
        out.push(this.ground);
        return out;
    };

    /**
     * The pile a falling ball or buddy at (x, fromY) reaches first on its way down, and the
     * height it lands at — the pile's base line, where balls rest with their centre at
     * topY + r - 1.5 and buddies with their feet: {pile, y}, or null when there is none down
     * to `toY`. Only columns that are not hidden behind a window count.
     */
    Scene.prototype.landingSurface = function (x, fromY, toY) {
        const hit = this._pileUnder(x, fromY, toY, false);
        return hit ? {pile: hit.pile, y: hit.pile.topY} : null;
    };

    /**
     * The same for flakes and clumps, which land ON the snow: y is the surface of the column
     * under x (the pile's base line plus its snow height).
     */
    Scene.prototype.snowSurface = function (x, fromY, toY) {
        const hit = this._pileUnder(x, fromY, toY, true);
        return hit ? {pile: hit.pile, c: hit.c, y: hit.pile.surface(hit.c)} : null;
    };

    /**
     * The frontmost pile with an unoccluded column at x whose catching plane lies in
     * [toY, fromY]. onSnow false: the base line, where balls rest and buddies stand (the
     * original macOS semantics — in deep snow things sink in, they never ratchet upwards).
     * onSnow true: the snow surface of the column, where flakes land and gifts are caught.
     */
    Scene.prototype._pileUnder = function (x, fromY, toY, onSnow) {
        let best = null;
        for (let i = 0; i < this.windows.length; i++) {
            const pile = this.windows[i].pile;
            if (!pile || pile.width <= 60)
                continue;
            const c = pile.colAt(x);
            if (c < 0 || pile.occ[c])
                continue;
            const sy = onSnow ? pile.surface(c) : pile.topY;
            if (sy <= fromY && sy >= toY && (!best || sy > best.y))
                best = {pile, c, y: sy};
        }
        const gc = this.ground.colAt(x);
        if (gc >= 0 && !this.ground.occ[gc]) {
            const sy = onSnow ? this.ground.surface(gc) : this.ground.topY;
            if (sy <= fromY && sy >= toY && (!best || sy > best.y))
                best = {pile: this.ground, c: gc, y: sy};
        }
        return best;
    };

    /**
     * The pile under the pointer, front ... back: a window pile the point is over (or null
     * when a window covers the point without a pile), else the ground when the point is over its
     * snow, else null. The macOS app's surfaceUnderMouse.
     */
    Scene.prototype.surfaceUnder = function (x, y) {
        for (let i = 0; i < this.windows.length; i++) {
            const win = this.windows[i];
            const r = win.rect;
            if (x < r.minX || x > r.maxX || y < r.minY || y > r.maxY + 60)
                continue;
            const pile = win.pile;
            if (pile) {
                const c = pile.colAt(x);
                if (c >= 0 && !pile.occ[c] && y >= pile.topY - 6 && y <= pile.topY + pile.h[c] + 14)
                    return pile;
            }
            return null;
        }
        const c = this.ground.colAt(x);
        if (c >= 0 && !this.ground.occ[c] && y >= this.ground.topY - 6 && y <= this.ground.topY + this.ground.h[c] + 14)
            return this.ground;
        return null;
    };

    // ----- windows ------------------------------------------------------------------------------

    /**
     * The shell glue reports what is on the monitor, in the order it sees the window stack,
     * front to back: [{id, rect: {minX, minY, maxX, maxY}}], scene coordinates. A poll at a
     * new ordering is a poll for the next pass — the second poll that does not repeat it is
     * rolled back, like the macOS app's (SnowScene.swift: the window-passed-over-hand flicker).
     */
    Scene.prototype.pollWindows = function (poll) {
        poll = poll || [];
        const key = w => `${w.id}:${Math.round(w.rect.minX)},${Math.round(w.rect.minY)},` +
            `${Math.round(w.rect.maxX)},${Math.round(w.rect.maxY)}`;
        const sig = w => String(w.id);
        const pollSig = poll.map(sig).join(',');
        const applied = this._appliedOrder || [];
        const lastPollSig = this._lastPollSig;
        this._lastPollSig = pollSig;
        if (pollSig === applied.map(sig).join(',')) {
            this._appliedOrder = poll.map(w => w.id);
            this.syncWindows(poll);
            return;
        }
        if (pollSig === lastPollSig)
            return;      // a repeat of the new order: it is the stable state, wait for the next
        const appliedPileOrder = poll.filter(w => this._appliedOrder && this._appliedOrder.indexOf(w.id) >= 0);
        const orderSig = appliedPileOrder.map(sig).join(',');
        if (orderSig === (this._windowInfo || []).filter(w => this._appliedOrder && this._appliedOrder.indexOf(w.id) >= 0).map(sig).join(','))
            return;      // the ordering of the piled windows did not change at all
        this._appliedOrder = appliedPileOrder.map(w => w.id);
        this.syncWindows(this._windowInfo || []);
    };

    /** Applies one window list: piles follow their windows. */
    Scene.prototype.syncWindows = function (list) {
        this._windowInfo = list || [];
        this._appliedOrder = list ? list.map(w => w.id) : [];
        this._syncWindows();
    };

    /** "⏸ 暂停": empty the piles and take the plows, the sleigh, the gifts and the balls away. */
    Scene.prototype.clearAll = function () {
        this.festive.clearAll();
        this.balls.removeAll();
        for (let i = 0; i < this.windows.length; i++) {
            if (this.windows[i].pile)
                this.windows[i].pile.clear();
        }
        this.ground.clear();
        this.particles.clear();
    };

    Scene.prototype._windowWantsPile = function (info) {
        const S = this.settings;
        if (this.fullscreen || !S.snowOnWindows)
            return false;
        const w = info.rect.maxX - info.rect.minX;
        const h = info.rect.maxY - info.rect.minY;
        if (w < WINDOW_MIN_WIDTH || h < WINDOW_MIN_HEIGHT)
            return false;
        // A window as large as the monitor is a backdrop: it hides what is behind it, no snow on top.
        return !(w >= BACKDROP_WIDTH * this.width && h >= BACKDROP_HEIGHT * this.height);
    };

    /** Brings this.windows in line with what the shell glue last reported. */
    Scene.prototype._syncWindows = function () {
        const S = this.settings;
        const dt = this.dt > 0 ? this.dt : 1 / 30;
        const spaceSwitching = this.t < this.spaceGraceUntil;
        const byId = {};
        for (let i = 0; i < this.windows.length; i++)
            byId[this.windows[i].id] = this.windows[i];
        const kept = [];
        for (let i = 0; i < this._windowInfo.length; i++) {
            const info = this._windowInfo[i];
            let win = byId[info.id];
            if (!win)
                win = {id: info.id, rect: null, pile: null};
            delete byId[info.id];
            const rect = info.rect;
            const old = win.rect;
            win.rect = rect;
            const wants = this._windowWantsPile(info);
            let pile = win.pile;
            if (pile && !wants) {
                this._releasePile(pile, spaceSwitching ? null : {x: 0, y: 0}, win.id);
                pile = win.pile = null;
            }
            if (pile) {
                const width = Math.max(24, (rect.maxX - rect.minX) - 2 * WINDOW_INSET);
                const resized = Math.abs(width - pile.width) > 0.5;
                const moved = old &&
                    (Math.abs(rect.minX - old.minX) > 0.3 || Math.abs(rect.maxY - old.maxY) > 0.3);
                if (spaceSwitching) {
                    pile.move(rect.minX + WINDOW_INSET, rect.maxY, width);
                } else if (resized) {
                    // Width changed: the snow drops and a new pile starts (SnowScene.swift:1536).
                    this._releasePile(pile, {x: 0, y: 0}, win.id);
                    pile = win.pile = null;
                } else if (moved) {
                    // Window dragged: the pile follows and its snow is thrown off with the
                    // drag's speed, twice the y speed upward (SnowScene.swift:1544).
                    const vx = (rect.minX - old.minX) / dt;
                    const vy = (rect.maxY - old.maxY) / dt;
                    pile.move(rect.minX + WINDOW_INSET, rect.maxY, width);
                    this._releasePile(pile, {x: vx, y: vy}, win.id);
                    // What stands on the ledge rides it: the buddies' strips and the trees
                    // read the pile's position live every frame (buddies.md §3).
                } else {
                    pile.move(rect.minX + WINDOW_INSET, rect.maxY, width);
                }
            }
            if (!pile && wants) {
                pile = win.pile = new this.modules.Pile.Pile(
                    rect.minX + WINDOW_INSET, rect.maxY, Math.max(24, (rect.maxX - rect.minX) - 2 * WINDOW_INSET),
                    S.windowPileMax, {allowMoundGrowth: false});
                pile.ownerId = win.id;      // clumps torn off it never land back on it
            }
            kept.push(win);
        }
        // Windows that are gone drop their snow (silently right after a workspace switch).
        for (const id of Object.keys(byId)) {
            const pile = byId[id].pile;
            if (pile)
                this._releasePile(pile, spaceSwitching ? null : {x: 0, y: 0}, byId[id].id);
        }
        this.windows = kept;
        this.computeOcclusion();
        this.festive.syncWindows();
    };

    /** A window is about to be shown fullscreen / was: the window piles go, the ground stays. */
    Scene.prototype.setFullscreen = function (fullscreen) {
        if (fullscreen === this.fullscreen)
            return;
        this.fullscreen = fullscreen;
        if (fullscreen) {
            for (let i = 0; i < this.windows.length; i++) {
                const pile = this.windows[i].pile;
                if (pile) {
                    pile.clear();
                    this.windows[i].pile = null;
                }
            }
            this.balls.enterFullscreen();
        } else {
            this.balls.leaveFullscreen();
            this._syncWindows();
        }
        this.ground.allowMoundGrowth = !fullscreen;
        this.ground.resetCaps();
        this.festive.setFullscreen(fullscreen);
        this.buddies.setFullscreen(fullscreen);
    };

    /**
     * A pile goes away: the balls on it drop intact, its snow becomes clumps flying off with a
     * share of `fling` (none when fling is null), and the pile is emptied.
     */
    Scene.prototype._releasePile = function (pile, vel, id) {
        const f = vel || {x: 0, y: 0};
        const fling = {x: clamp(f.x * 0.5, -900, 900), y: clamp(f.y * 0.4, -300, 500)};
        this.balls.dropOnPile(pile, {
            x: fling.x * 0.35 + this.rnd(-20, 20),
            y: clamp(fling.y * 0.25, -60, 140) + this.rnd(10, 45),
        }, true, false);
        this._releaseClumps(pile, vel ? fling : null, id);
        pile.clear();
    };

    Scene.prototype._releaseClumps = function (pile, fling, id) {
        if (!fling || pile.total < 0.5)
            return;
        const budget = Math.max(0, this.settings.maxClumps - this.particles.count);
        const clumps = pile.release(fling, budget, () => this.rand());
        for (let i = 0; i < clumps.length; i++) {
            const c = clumps[i];
            this.particles.spawnClump(c.x, c.y, c.vx, c.vy, {canSettle: true, settleBelowY: pile.topY, sourceID: id});
        }
    };

    /**
     * Hides the snow behind windows: a pile's column is hidden when it is covered by a window
     * that is IN FRONT of the pile's window (or any window at all, for the ground pile).
     */
    Scene.prototype.computeOcclusion = function () {
        for (let i = 0; i < this.windows.length; i++) {
            const win = this.windows[i];
            if (!win.pile)
                continue;
            const inFront = [];
            for (let j = 0; j < i; j++)
                inFront.push(this.windows[j].rect);
            win.pile.occlude(inFront, 1);
        }
        const all = [];
        for (let i = 0; i < this.windows.length; i++)
            all.push(this.windows[i].rect);
        this.ground.occlude(all, 1);
        this.balls.refreshVisibility();
    };

    // ----- input --------------------------------------------------------------------------------

    /**
     * Rectangles that must catch the pointer (in front of the windows): [{x, y, w, h}] with
     * (x, y) the lower-left corner in scene coordinates. The shell glue keeps one transparent
     * reactive actor per rectangle.
     */
    Scene.prototype.hitRegions = function () {
        if (this.paused || this.fullscreen)
            return [];
        const out = [];
        this.balls.hitRegions(out);
        this.festive.hitRegions(out);
        this.buddies.hitRegions(out);
        return out;
    };

    /** A pointer button went down at (x, y): the frontmost thing there takes the drag. */
    Scene.prototype.press = function (x, y) {
        if (this.paused || this.fullscreen || this.dragOwner)
            return false;
        this.mouse.down = true;
        this.mouse.downX = x;
        this.mouse.downY = y;
        if (this.buddies.press(x, y))
            this.dragOwner = 'buddies';
        else if (this.balls.press(x, y))
            this.dragOwner = 'balls';
        else if (this.festive.press(x, y))
            this.dragOwner = 'festive';
        if (!this.dragOwner) {
            this.mouse.down = false;
            return false;
        }
        return true;
    };

    Scene.prototype.drag = function (x, y) {
        if (!this.dragOwner)
            return;
        this.mouse.x = x;
        this.mouse.y = y;
        if (this.dragOwner === 'buddies')
            this.buddies.drag(x, y);
        else if (this.dragOwner === 'balls')
            this.balls.drag(x, y);
        else
            this.festive.drag(x, y);
    };

    Scene.prototype.release = function (x, y) {
        if (!this.dragOwner)
            return;
        this.mouse.x = x;
        this.mouse.y = y;
        this.mouse.down = false;
        const owner = this.dragOwner;
        this.dragOwner = null;
        if (owner === 'buddies')
            this.buddies.release(x, y);
        else if (owner === 'balls')
            this.balls.release(x, y);
        else
            this.festive.release(x, y);
    };

    /** A workspace was switched: windows that move in the next second do so silently. */
    Scene.prototype.noteWorkspaceSwitch = function () {
        this.spaceGraceUntil = this.t + SPACE_GRACE;
    };

    // ----- frame --------------------------------------------------------------------------------

    /** The shell glue read the pointer: scene coordinates and the move since the last frame. */
    Scene.prototype.setMouse = function (x, y, inside) {
        const m = this.mouse;
        if (this._lastMouse.valid) {
            m.dx = x - this._lastMouse.x;
            m.dy = y - this._lastMouse.y;
        } else {
            m.dx = 0;
            m.dy = 0;
        }
        this._lastMouse.x = x;
        this._lastMouse.y = y;
        this._lastMouse.valid = true;
        m.x = x;
        m.y = y;
        m.inside = inside;
    };

    /** True when a flake that moved from fromY to y (scene coordinates) landed on the snow. */
    Scene.prototype._flakeLands = function (x, fromY, y, size) {
        const target = this.snowSurface(x, fromY, y);
        if (!target)
            return false;
        // Right after a sweep the plow's wake is still bare: flakes pass through instead of
        // piling back at once (festive.cleanupGraceUntil).
        if (this.festive && this.festive.cleanupGraceUntil && this.t < this.festive.cleanupGraceUntil
                && target.pile === this.ground)
            return false;
        this._flakeLanded += STATS_FLAKES_PER_LANDING;
        target.pile.add(target.c, size * 0.12);
        return true;
    };

    Scene.prototype.stepFlakes = function (dt) {
        const sim = this.flakes;
        if (!sim)
            return;
        const H = this.height;
        const scene = this;
        const vis0 = sim.vis0;
        // Landing on a pile: only while no fullscreen window covers the monitor.
        const landTest = this.fullscreen ? null : function (x, y, prevY, i) {
            const size = vis0[i] / 2.75;      // the layer size (visual diameter is 2.2 x 1.25 that)
            return scene._flakeLands(x, H - prevY, H - y, size);
        };
        sim.step(dt, landTest);
        if (this._flakeLanded > 0) {
            this.stats.flakesToday += this._flakeLanded;
            if (this.onStatsChanged)
                this.onStatsChanged('flakes');
            this._flakeLanded = 0;
        }
    };

    /** Advances the scene by dt seconds. The shell glue calls this once per frame. */
    Scene.prototype.step = function (dt) {
        if (this.paused)
            return;
        if (!(dt > 0))
            return;
        if (dt > MAX_DT)
            dt = MAX_DT;
        this.dt = dt;
        this.t += dt;
        this._frame++;
        // Snow slumps at the window-poll rate of the macOS app (1/30 s), not per frame.
        if (this.t - this._relaxedAt >= RELAX_INTERVAL) {
            this._relaxedAt = this.t;
            this.ground.relax();
            for (let i = 0; i < this.windows.length; i++) {
                if (this.windows[i].pile)
                    this.windows[i].pile.relax();
            }
        }
        // SnowScene.swift:575-625: garlands/sleigh/gifts, the flakes and the plows run even in
        // fullscreen (the flakes fall through); trees, buddies and balls do not.
        this.festive.stepEarly(dt);
        this.stepFlakes(dt);
        if (!this.fullscreen) {
            this.festive.stepTrees(dt);
            this.buddies.step(dt);
            this.balls.step(dt);
        }
        this.particles.step(dt);
        this.festive.stepLate(dt);
    };

    /** Draws everything except the falling flakes (the shell glue draws those, unflipped). */
    Scene.prototype.draw = function (cr) {
        if (this.paused)
            return;
        const fs = this.fullscreen;
        this.festive.drawNight(cr);
        if (!fs) {
            for (let i = this.windows.length - 1; i >= 0; i--) {
                if (this.windows[i].pile)
                    this.windows[i].pile.draw(cr);
            }
            this.ground.draw(cr);
        }
        this.festive.drawWindowGarlands(cr);
        if (!fs) {
            this.festive.drawTrees(cr);
            this.particles.drawClumps(cr);
            this.balls.draw(cr);
            this.festive.drawGifts(cr);
            this.buddies.draw(cr);
        }
        this.particles.drawBursts(cr);
        this.festive.drawTop(cr);
        if (!fs)
            this.festive.drawPlows(cr);
    };

    Scene.prototype.destroy = function () {
        this.onStatsChanged = null;
        this.onSound = null;
        this.flakes = null;
    };

    return {Scene: Scene, MAX_DT: MAX_DT};
})();
