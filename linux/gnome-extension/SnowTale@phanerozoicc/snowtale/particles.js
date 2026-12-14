// SnowTale — small flying things: snow clumps torn off piles, splashes, poofs, and the little
// bursts of stars and hearts around a buddy.
//
// Classic GJS module: only top-level `var` is visible to importers. Pure logic: no GNOME imports;
// drawing uses the cairo context it is handed (scene coordinates: x right, y up).
//
// Clump motion is the clump branch of stepFlakes (SnowScene.swift:1846-1945): gravity 900 pt/s²,
// horizontal drag, the wind's 55 pt/s share, removal at y < -20 or |x| beyond the wrap band.
// A clump that "can settle" lands on piles below its origin and deposits 1.6 pt; every other
// clump vanishes at the first surface it reaches.

var SnowParticles = (function () {
    'use strict';

    const GRAVITY = 900;                 // pt/s² (Cfg.gravity)
    const DRAG = 1.2;                    // horizontal drag per second
    const CLUMP_WIND = 55;               // pt/s at windBias ±1
    const IGNORE_TIME = 0.35;            // s a clump ignores landing after spawning
    const MAX_CLUMPS_DEFAULT = 900;      // Cfg.maxClumps

    const CLUMP_COLOR = [1.0, 0.985, 0.955, 0.95];
    const STAR = [1.0, 0.84, 0.26];
    const HEART = [1.0, 0.44, 0.62];
    const WHITE = [0.99, 0.99, 0.99, 0.95];
    const FIREWORK_COLORS = [
        [1.0, 0.27, 0.23],      // systemRed (approximate; see buddies.md)
        [1.0, 0.84, 0.26],
        [0.26, 0.88, 0.54],
        [0.45, 0.84, 1.0],
    ];

    function create(scene) {
        return new Particles(scene);
    }

    function Particles(scene) {
        this.scene = scene;
        this.clumps = [];
        this.bursts = [];      // {x0, y0, dx, dy, size, color, glyph, born, dur, kind}
        this.fireworks = [];
    }

    Object.defineProperty(Particles.prototype, 'count', {
        get() { return this.clumps.length; },
    });

    /**
     * A snow clump (spawnClump, SnowScene.swift:445-469). opts:
     *   size            visual scale; default rnd(2.5, 5)
     *   canSettle       may land on piles whose base line is below settleBelowY (never on sourceID)
     *   settleBelowY    that limit; default: everything
     *   sourceID        the pile this clump was torn off (it never lands back on it)
     *   discardOnLanding  vanish instead of depositing
     *   burst           ignored by particles; callers use it for balls
     *   alpha           visual alpha; default 0.95
     */
    Particles.prototype.spawnClump = function (x, y, vx, vy, opts) {
        opts = opts || {};
        const s = this.scene;
        const maxClumps = s.settings.maxClumps || MAX_CLUMPS_DEFAULT;
        if (this.clumps.length >= maxClumps)
            return;
        this.clumps.push({
            x, y,
            vx: vx || 0,
            vy: vy || 0,
            size: opts.size !== undefined ? opts.size : s.rnd(2.5, 5),
            alpha: opts.alpha !== undefined ? opts.alpha : 0.95,
            born: s.t,
            ignoreUntil: s.t + IGNORE_TIME,
            canSettle: !!opts.canSettle,
            settleBelowY: opts.settleBelowY !== undefined ? opts.settleBelowY : 1e9,
            sourceID: opts.sourceID !== undefined ? opts.sourceID : null,
            discardOnLanding: !!opts.discardOnLanding,
        });
    };

    /** n clumps thrown out at once that vanish where they land (a splash). */
    Particles.prototype.splash = function (x, y, n, vxMin, vxMax, vyMin, vyMax) {
        const s = this.scene;
        for (let i = 0; i < n; i++) {
            this.spawnClump(x, y, s.rnd(vxMin, vxMax), s.rnd(vyMin, vyMax),
                {discardOnLanding: true});
        }
    };

    /**
     * A snowball bursting apart (poof / shatter): count clumps with a share of the impact's
     * horizontal speed. canSettle: the clumps may settle again (shatterStack's base; the
     * projectile poof discards).
     */
    Particles.prototype.poof = function (x, y, r, vx, opts) {
        const s = this.scene;
        opts = opts || {};
        const n = Math.min(40, Math.floor(r * 1.6));
        for (let i = 0; i < n; i++) {
            this.spawnClump(x + s.rnd(-r * 0.4, r * 0.4), y + s.rnd(-r * 0.3, r * 0.3),
                vx * (opts.vxFactor !== undefined ? opts.vxFactor : 0.3) + s.rnd(-90, 90),
                s.rnd(opts.vyMin !== undefined ? opts.vyMin : 40, opts.vyMax !== undefined ? opts.vyMax : 170),
                {discardOnLanding: !opts.canSettle, canSettle: !!opts.canSettle,
                    settleBelowY: opts.settleBelowY, sourceID: opts.sourceID});
        }
    };

    /**
     * Hearts and stars (or white dots) flying out around a point, over 0.48 s
     * (spawnBurstParticles, SnowScene+Buddies.swift:444-469).
     */
    Particles.prototype.spawnBurst = function (x, y, hearts) {
        const s = this.scene;
        const count = hearts ? 8 : 10;
        for (let i = 0; i < count; i++) {
            const angle = (i / count) * 2 * Math.PI + s.rnd(-0.2, 0.2);
            const dist = s.rnd(24, 46);
            const dx = Math.cos(angle) * dist;
            const dy = Math.abs(Math.sin(angle)) * dist + 14;
            let glyph = null;
            let color = WHITE;
            let size = s.rnd(2.2, 4.0);
            if (hearts && i % 2 === 0) {
                if (i % 4 === 0) {
                    glyph = '★';
                    color = STAR;
                } else {
                    glyph = '♥';
                    color = HEART;
                }
                size = s.rnd(11, 15);
            }
            this.bursts.push({
                x0: x, y0: y, dx, dy, size, color, glyph,
                born: s.t, dur: 0.48,
            });
        }
    };

    /** The triple-tap firework: 18 sparks in 4 colours, 0.65 s (SnowScene+Buddies.swift:472-490). */
    Particles.prototype.spawnFirework = function (x, y) {
        const s = this.scene;
        for (let i = 0; i < 18; i++) {
            const angle = (i / 18) * 2 * Math.PI + s.rnd(-0.15, 0.15);
            const dist = s.rnd(42, 76);
            this.fireworks.push({
                x0: x, y0: y,
                dx: Math.cos(angle) * dist,
                dy: Math.sin(angle) * dist,
                size: s.rnd(2.2, 3.8),
                color: FIREWORK_COLORS[i % FIREWORK_COLORS.length],
                born: s.t, dur: 0.65,
            });
        }
    };

    /**
     * One step: clumps fall with gravity and drag; the ones that reach a surface deposit or
     * vanish. Bursts and fireworks only age (their motion is ease-out, computed when drawing).
     */
    Particles.prototype.step = function (dt) {
        const s = this.scene;
        const wind = s.settings.windBias * CLUMP_WIND;
        const clumps = this.clumps;
        for (let i = clumps.length - 1; i >= 0; i--) {
            const c = clumps[i];
            c.vy -= GRAVITY * dt;
            c.vx *= Math.max(0, 1 - DRAG * dt);
            const prevY = c.y;
            c.x += (c.vx + wind) * dt;
            c.y += c.vy * dt;
            // Off the monitor: gone (clumps do not wrap).
            if (c.y < -20 || c.x < -(s.width + 80) || c.x > s.width + 80) {
                clumps.splice(i, 1);
                continue;
            }
            if (c.vy >= 0 || s.t < c.ignoreUntil)
                continue;
            const target = s.snowSurface(c.x, prevY, c.y);
            if (!target)
                continue;
            const pile = target.pile;
            const isOwn = c.sourceID !== null && pile.ownerId === c.sourceID;
            const belowLimit = pile.topY < c.settleBelowY - 0.5;
            if (c.canSettle && !isOwn && belowLimit && !c.discardOnLanding) {
                // Ledge snow settling again: deposit 1.6 in the column under x.
                const col = pile.colAt(c.x);
                if (col >= 0 && !pile.occ[col])
                    pile.add(col, 1.6);
            }
            clumps.splice(i, 1);
        }
        const bursts = this.bursts;
        for (let i = bursts.length - 1; i >= 0; i--) {
            if (s.t - bursts[i].born >= bursts[i].dur)
                bursts.splice(i, 1);
        }
        const fireworks = this.fireworks;
        for (let i = fireworks.length - 1; i >= 0; i--) {
            if (s.t - fireworks[i].born >= fireworks[i].dur)
                fireworks.splice(i, 1);
        }
    };

    /** Clumps: soft warm dots (like the falling flakes, but solid). */
    Particles.prototype.drawClumps = function (cr) {
        const P = SnowParticles.Paint;
        const clumps = this.clumps;
        for (let i = 0; i < clumps.length; i++) {
            const c = clumps[i];
            const r = c.size * 1.1;
            const g = P.radialGradient(cr, c.x, c.y, 0, c.x, c.y, r, [
                [0, [CLUMP_COLOR[0], CLUMP_COLOR[1], CLUMP_COLOR[2], c.alpha]],
                [1, [CLUMP_COLOR[0], CLUMP_COLOR[1], CLUMP_COLOR[2], 0]],
            ]);
            cr.save();
            cr.setSource(g);
            P.circle(cr, c.x, c.y, r);
            cr.fill();
            cr.restore();
        }
    };

    /** Bursts and fireworks: ease-out motion, fading out. */
    Particles.prototype.drawBursts = function (cr) {
        const P = SnowParticles.Paint;
        const t = this.scene.t;
        for (let i = 0; i < this.bursts.length; i++) {
            const b = this.bursts[i];
            const k = Math.min(1, (t - b.born) / b.dur);
            const ease = 1 - (1 - k) * (1 - k);
            const alpha = 1 - k;
            const x = b.x0 + b.dx * ease;
            const y = b.y0 + b.dy * ease;
            if (b.glyph) {
                P.text(cr, b.glyph, x, y, b.size, b.color, null, alpha);
            } else {
                P.circle(cr, x, y, b.size);
                P.fill(cr, b.color, alpha);
            }
        }
        for (let i = 0; i < this.fireworks.length; i++) {
            const f = this.fireworks[i];
            const k = Math.min(1, (t - f.born) / f.dur);
            const ease = 1 - (1 - k) * (1 - k);
            const alpha = 1 - k;
            const x = f.x0 + f.dx * ease;
            const y = f.y0 + f.dy * ease;
            P.glow(cr, x, y, f.size * 2, f.color, alpha);
        }
    };

    Particles.prototype.clear = function () {
        this.clumps.length = 0;
        this.bursts.length = 0;
        this.fireworks.length = 0;
    };

    return {create: create, GRAVITY: GRAVITY};
})();
