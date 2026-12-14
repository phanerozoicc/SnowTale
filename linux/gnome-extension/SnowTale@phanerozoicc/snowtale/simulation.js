// SnowTale — snow simulation (pure logic, no GNOME / Clutter imports).
//
// Classic GJS module: only top-level `var` is visible to importers.
// Runnable and testable with plain `gjs` — see tests/run-tests.js.
//
// Coordinate system: logical pixels, origin top-left, y grows downward.
// Falling = y increases. The feel (layer sizes / speeds / alpha / sway,
// gusty wind, vertical fade, twinkle) is ported from the macOS app's
// Sources/SnowPhysics.swift.

var SnowSim = (function () {
    'use strict';

    // Three depth layers: far = small / slow / faint, near = large / fast / bright.
    var LAYERS = [
        { size: [2.0, 3.3], speed: [24, 40],  alpha: [0.36, 0.56], sway: [5, 10],  wind: 0.50 },
        { size: [3.4, 5.2], speed: [44, 70],  alpha: [0.65, 0.85], sway: [9, 16],  wind: 0.85 },
        { size: [5.2, 8.2], speed: [75, 115], alpha: [0.88, 1.00], sway: [14, 24], wind: 1.15 },
    ];
    var LAYER_SHARE = [0.28, 0.34, 0.38];

    // Probability that a flake is a sparkling crystal (shape 0..CRYSTAL_SHAPES-1) instead of a soft dot.
    var CRYSTAL_CHANCE = [0.00, 0.35, 0.75];
    var CRYSTAL_SHAPES = 6;

    var VISUAL_BASE = 2.2;       // visual diameter = layer size * VISUAL_BASE * factor
    var SOFT_FACTOR = 1.25;
    var CRYSTAL_FACTOR = 1.95;

    var MIN_COUNT = 40;          // flake count at intensity 0 ...
    var MAX_COUNT = 950;         // ... and at intensity 100 (default 40 -> ~343, like the macOS app)
    var SPAWN_PER_FRAME = 14;    // new flakes appear at most this fast (they enter from the top edge)
    var MARGIN = 40;             // flakes may spawn / wrap this far outside the monitor
    var TOP_FADE = 0.75;         // flakes shrink and fade while crossing the top 75% of the monitor ...
    var MIN_FADE = 0.45;         // ... down to 45% of size and alpha
    var MAX_DT = 0.1;            // seconds; larger steps (hiccup, resume) are clamped

    var MIN_FPS = 10;
    var MAX_FPS = 120;
    var PACER_TOLERANCE_US = 4000;   // accept a frame slightly early, so fps >= refresh rate steps on every tick
    var PACER_RESET_US = 500000;     // a gap larger than this (pause, clock jump) is not accumulated

    function clamp(v, lo, hi) {
        return v < lo ? lo : (v > hi ? hi : v);
    }

    // Small, fast, seedable PRNG (mulberry32) — deterministic tests, no Math.random in the loop.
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

    function intensityFraction(intensity) {
        return clamp(intensity, 0, 100) / 100;
    }

    /** Number of flakes for an intensity of 0..100 (at a 1920x1080 monitor). */
    function flakeTarget(intensity) {
        var t = intensityFraction(intensity);
        return Math.round(MIN_COUNT + (MAX_COUNT - MIN_COUNT) * Math.pow(t, 1.2));
    }

    /** Fall-speed multiplier linked to the intensity (light snow 1.15x ... blizzard 3.10x). */
    function fallSpeedFactor(intensity) {
        return 1.15 + 1.95 * intensityFraction(intensity);
    }

    /** Gust-strength multiplier linked to the intensity (light snow 0.75x ... blizzard 1.85x). */
    function gustFactor(intensity) {
        return 0.75 + 1.10 * intensityFraction(intensity);
    }

    /** Scale the flake count with the monitor area (logical pixels), in bounded steps. */
    function scaleForArea(width, height) {
        var factor = (Math.max(1, width) * Math.max(1, height)) / (1920 * 1080);
        return clamp(factor, 0.5, 2.0);
    }

    function Sim(seed) {
        this._rand = mulberry32(seed === undefined ? 1 : seed);
        this._cap = 0;
        this.width = 0;
        this.height = 0;
        this.count = 0;        // number of live flakes (indexes < count)
        this.target = 0;       // wanted number of flakes
        this.time = 0;         // simulated seconds
        this.windNow = 0;      // base wind of the last step (px/s), diagnostics / tests
        this.flakeScale = 1;   // user size multiplier
        this.wind = 0;         // user wind bias, -1 (left) .. 1 (right)
        this.sway = 1;         // user sway multiplier
        this._fallSpeed = fallSpeedFactor(40);
        this._gustScale = gustFactor(40);
        this._filled = false;  // true once the first population was scattered over the monitor

        // Structure-of-arrays flake state (all length _cap, valid for indexes < count).
        var cap = this._cap;
        this.x = new Float32Array(cap);         // logical px
        this.y = new Float32Array(cap);         // logical px
        this.v0 = new Float32Array(cap);        // fall speed at fallSpeed 1 (px/s)
        this.alpha0 = new Float32Array(cap);    // base alpha (top of the monitor)
        this.swayAmp = new Float32Array(cap);   // px/s
        this.swayFreq = new Float32Array(cap);  // rad/s
        this.phase = new Float32Array(cap);
        this.windF = new Float32Array(cap);     // layer wind factor
        this.vis0 = new Float32Array(cap);      // visual diameter at fade 1 (px)
        // Per-frame output for the renderer:
        this.fade = new Float32Array(cap);      // vertical fade factor
        this.d = new Float32Array(cap);         // current visual diameter (px, includes flakeScale)
        this.a = new Float32Array(cap);         // current alpha 0..1 (includes twinkle)
        this.tilt = new Int8Array(cap);         // -1 = soft dot, 0.. = crystal variant
        this.layer = new Uint8Array(cap);
        this.dying = new Uint8Array(cap);       // 1 = falls out and is not replaced
    }

    Sim.prototype._grow = function (n) {
        var cap = Math.max(64, this._cap);
        while (cap < n)
            cap *= 2;
        if (cap === this._cap)
            return;
        this._cap = cap;
        var names = ['x', 'y', 'v0', 'alpha0', 'swayAmp', 'swayFreq', 'phase', 'windF', 'vis0',
            'fade', 'd', 'a'];
        for (var i = 0; i < names.length; i++) {
            var name = names[i];
            var arr = new Float32Array(cap);
            arr.set(this[name]);
            this[name] = arr;
        }
        var tilt = new Int8Array(cap);
        tilt.set(this.tilt);
        this.tilt = tilt;
        var layer = new Uint8Array(cap);
        layer.set(this.layer);
        this.layer = layer;
        var dying = new Uint8Array(cap);
        dying.set(this.dying);
        this.dying = dying;
    };

    /** Give the flake at index i new random properties. fromTop: let it enter above the top edge. */
    Sim.prototype._new = function (i, fromTop) {
        var r = this._rand;
        var pick = r();
        var li = pick < LAYER_SHARE[0] ? 0 : (pick < LAYER_SHARE[0] + LAYER_SHARE[1] ? 1 : 2);
        var L = LAYERS[li];
        var size = L.size[0] + r() * (L.size[1] - L.size[0]);
        var crystal = r() < CRYSTAL_CHANCE[li];

        this.x[i] = -MARGIN + r() * (this.width + 2 * MARGIN);
        this.y[i] = fromTop ? -(2 + r() * 28) : r() * this.height;
        this.v0[i] = L.speed[0] + r() * (L.speed[1] - L.speed[0]);
        this.alpha0[i] = L.alpha[0] + r() * (L.alpha[1] - L.alpha[0]);
        this.swayAmp[i] = L.sway[0] + r() * (L.sway[1] - L.sway[0]);
        this.swayFreq[i] = 0.6 + r();
        this.phase[i] = r() * Math.PI * 2;
        this.windF[i] = L.wind;
        this.vis0[i] = size * VISUAL_BASE * (crystal ? CRYSTAL_FACTOR : SOFT_FACTOR);
        this.tilt[i] = crystal ? Math.floor(r() * CRYSTAL_SHAPES) : -1;
        this.layer[i] = li;
        this.dying[i] = 0;
        this.fade[i] = 1;
        this.d[i] = this.vis0[i] * this.flakeScale;
        this.a[i] = this.alpha0[i];
    };

    Sim.prototype._append = function (fromTop) {
        this._grow(this.count + 1);
        this._new(this.count, fromTop);
        this.count++;
    };

    /** Remove the flake at i by moving the last flake into its slot. */
    Sim.prototype._removeAt = function (i) {
        var last = --this.count;
        if (i === last)
            return;
        var names = ['x', 'y', 'v0', 'alpha0', 'swayAmp', 'swayFreq', 'phase', 'windF', 'vis0',
            'fade', 'd', 'a'];
        for (var k = 0; k < names.length; k++) {
            var name = names[k];
            this[name][i] = this[name][last];
        }
        this.tilt[i] = this.tilt[last];
        this.layer[i] = this.layer[last];
        this.dying[i] = this.dying[last];
    };

    /** Set / change the monitor size in logical pixels. */
    Sim.prototype.resize = function (width, height) {
        width = Math.max(1, Math.round(width));
        height = Math.max(1, Math.round(height));
        if (width === this.width && height === this.height)
            return;
        this.width = width;
        this.height = height;
        // Keep the current population, but scatter it over the new area.
        var r = this._rand;
        for (var i = 0; i < this.count; i++) {
            this.x[i] = -MARGIN + r() * (width + 2 * MARGIN);
            this.y[i] = r() * height;
        }
        this.refresh();
    };

    /**
     * Change the simulation parameters. All fields are optional:
     *   count       wanted number of flakes (see flakeTarget / scaleForArea)
     *   intensity   0..100, drives fall speed and gust strength
     *   flakeScale  size multiplier (1 = normal)
     *   wind        -1 (left) .. 1 (right)
     *   sway        sway multiplier (0 = none, 1 = normal, 2 = strong)
     *   prefill     true to scatter the first population over the whole monitor instead of
     *               letting it enter from the top
     */
    Sim.prototype.configure = function (opts) {
        opts = opts || {};
        if (opts.intensity !== undefined) {
            this._fallSpeed = fallSpeedFactor(opts.intensity);
            this._gustScale = gustFactor(opts.intensity);
        }
        if (opts.flakeScale !== undefined)
            this.flakeScale = Math.max(0.05, opts.flakeScale);
        if (opts.wind !== undefined)
            this.wind = clamp(opts.wind, -1, 1);
        if (opts.sway !== undefined)
            this.sway = clamp(opts.sway, 0, 4);
        if (opts.prefill !== undefined)
            this._prefillWanted = !!opts.prefill;
        if (opts.count !== undefined)
            this.setTarget(opts.count);
        this.refresh();
    };

    /** Recompute size and alpha of every flake (positions or settings changed without a step). */
    Sim.prototype.refresh = function () {
        this._updateDerived(0, this.count);
    };

    /** Size, alpha and fade factor of the flakes in [from, to) from their position and the time. */
    Sim.prototype._updateDerived = function (from, to) {
        var t = this.time;
        var h = this.height;
        for (var i = from; i < to; i++) {
            // Vertical fade: flakes shrink and soften as they leave the top sky band.
            var hNorm = clamp(1 - this.y[i] / h, 0, 1);
            var factor = MIN_FADE + (1 - MIN_FADE) * Math.min(1, hNorm / TOP_FADE);
            var a = this.alpha0[i] * factor;
            if (this.tilt[i] >= 0)
                a *= 0.62 + 0.38 * Math.sin(t * 4.2 + this.phase[i] * 3.0);   // twinkle
            this.fade[i] = factor;
            this.d[i] = this.vis0[i] * this.flakeScale * factor;
            this.a[i] = a;
        }
    };

    /** Set the wanted number of flakes. New flakes enter from the top, surplus flakes fall out. */
    Sim.prototype.setTarget = function (n) {
        n = Math.max(0, Math.round(n));
        if (n === this.target)
            return;
        if (n > this.target) {
            // Flakes that were on their way out get a reprieve.
            var end = Math.min(n, this.count);
            for (var i = this.target; i < end; i++)
                this.dying[i] = 0;
        } else {
            for (var j = n; j < this.count; j++)
                this.dying[j] = 1;
        }
        this.target = n;

        // First use: fill the monitor at once instead of waiting for the snow to fall in.
        if (this._prefillWanted && !this._filled && this.count === 0 && n > 0 && this.height > 0) {
            this._filled = true;
            for (var k = 0; k < n; k++)
                this._append(false);
        }
    };

    /**
     * 🌨️ 暴雪爆发: n flakes appear above the top edge and fall out faster than usual; they are
     * not replaced when they are gone (SnowScene+Festive.swift:1562, spawnFlake's burst mode).
     */
    Sim.prototype.burst = function (n) {
        var r = this._rand;
        for (var k = 0; k < n; k++) {
            this._grow(this.count + 1);
            var i = this.count;
            this._new(i, false);
            this.y[i] = -(4 + r() * 236);
            this.v0[i] *= 1.15 + r() * 0.40;
            this.dying[i] = 1;
            this.count++;
        }
        this._updateDerived(this.count - n, this.count);
    };

    /**
     * Advance the simulation by dt seconds.
     * landTest(x, y, prevY, i), when given, is asked for every flake that moved down (y is the
     * new position, prevY the old, both downwards); when it returns true the flake has landed
     * on something (a snow pile) and is recycled at once.
     */
    Sim.prototype.step = function (dt, landTest) {
        if (!(dt > 0))
            return;
        if (dt > MAX_DT)
            dt = MAX_DT;
        var t = (this.time += dt);
        var w = this.width;
        var h = this.height;
        var fall = this._fallSpeed;

        // A few sines at different frequencies add up to gusty wind.
        var gust = (14 * Math.sin(t * 0.11) + 9 * Math.sin(t * 0.37 + 1.3) + 6 * Math.sin(t * 0.9 + 0.4)) * this._gustScale;
        var wind = this.wind * 150 + gust;
        this.windNow = wind;

        var i = 0;
        while (i < this.count) {
            var y = this.y[i] + this.v0[i] * fall * dt;
            var x = this.x[i] +
                (wind * this.windF[i] + Math.sin(t * this.swayFreq[i] + this.phase[i]) * this.swayAmp[i] * this.sway) * dt;
            if (x < -MARGIN)
                x += w + 2 * MARGIN;
            else if (x > w + MARGIN)
                x -= w + 2 * MARGIN;

            var landed = false;
            if (y > h + MARGIN / 2) {
                landed = true;    // reached the bottom
            } else if (landTest && y > this.y[i] && landTest(x, y, this.y[i], i)) {
                landed = true;    // reached a snow pile
            }
            if (landed) {
                // Recycle, unless the population is shrinking.
                if (this.dying[i]) {
                    this._removeAt(i);
                    continue;
                }
                this._new(i, true);
                i++;
                continue;
            }

            this.x[i] = x;
            this.y[i] = y;
            this._updateDerived(i, i + 1);
            i++;
        }

        var spawn = Math.min(this.target - this.count, SPAWN_PER_FRAME);
        for (var s = 0; s < spawn; s++)
            this._append(true);
        if (spawn > 0)
            this._updateDerived(this.count - spawn, this.count);
    };

    /**
     * Turns tick timestamps into simulation steps of at most `fps` per second.
     * tick() returns the elapsed seconds when a step is due, or 0 when the tick should be skipped.
     */
    function FramePacer(fps) {
        this.fps = 60;
        this.interval = 1e6 / 60;
        this._last = 0;
        this._acc = 0;
        this.setFps(fps);
    }

    FramePacer.prototype.setFps = function (fps) {
        this.fps = clamp(Math.round(fps) || 60, MIN_FPS, MAX_FPS);
        this.interval = 1e6 / this.fps;
    };

    /** Forget the last tick; the next tick() only records the time (call after every pause). */
    FramePacer.prototype.reset = function () {
        this._last = 0;
        this._acc = 0;
    };

    FramePacer.prototype.tick = function (nowUs) {
        if (this._last === 0) {
            this._last = nowUs;
            return 0;
        }
        var elapsed = nowUs - this._last;
        this._last = nowUs;
        if (elapsed < 0 || elapsed > PACER_RESET_US) {
            this._acc = 0;
            return 0;
        }
        this._acc += elapsed;
        if (this._acc + PACER_TOLERANCE_US < this.interval)
            return 0;
        var dt = this._acc / 1e6;
        this._acc = 0;
        return dt;
    };

    return {
        LAYERS: LAYERS,
        LAYER_SHARE: LAYER_SHARE,
        CRYSTAL_SHAPES: CRYSTAL_SHAPES,
        MIN_COUNT: MIN_COUNT,
        MAX_COUNT: MAX_COUNT,
        MAX_FPS: MAX_FPS,
        MIN_FPS: MIN_FPS,
        SPAWN_PER_FRAME: SPAWN_PER_FRAME,
        MARGIN: MARGIN,
        MIN_FADE: MIN_FADE,
        TOP_FADE: TOP_FADE,
        MAX_DT: MAX_DT,
        Sim: Sim,
        FramePacer: FramePacer,
        flakeTarget: flakeTarget,
        fallSpeedFactor: fallSpeedFactor,
        gustFactor: gustFactor,
        scaleForArea: scaleForArea,
        clamp: clamp,
        mulberry32: mulberry32,
    };
})();
