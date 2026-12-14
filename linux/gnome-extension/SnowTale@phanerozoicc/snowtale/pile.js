// SnowTale — a snow pile: the height-map strip snow accumulates on (the ground or a window top).
//
// Classic GJS module: only top-level `var` is visible to importers. Pure logic: no GNOME imports;
// drawing uses the cairo context it is handed (coordinates already flipped to scene space:
// x right, y up, origin at the monitor's bottom-left).
//
// Port of `Pile` in Sources/SnowPhysics.swift:218-400 — same numbers, same behaviour. A pile is
// a row of 3 pt columns over [minX, minX + width] standing on the base line topY; the snow in a
// column is h[c] tall, capped per column by caps[c], and can be hidden behind a window (occ).

var SnowPile = (function () {
    'use strict';

    const COLW = 3;                      // pt per column (Cfg.colW)

    function clamp(v, lo, hi) {
        return v < lo ? lo : (v > hi ? hi : v);
    }

    // Weights of the deposit footprint (SnowPhysics.swift:312): 21 pt wide, sum 3.8.
    const FOOTPRINT = [[0, 1], [-1, 0.75], [1, 0.75], [-2, 0.45], [2, 0.45], [-3, 0.2], [3, 0.2]];

    const SHADE = [0.52, 0.62, 0.86, 0.9];
    const BODY = [1.0, 0.985, 0.955, 0.97];
    const RIM = [1.0, 0.86, 0.52, 0.72];

    /**
     * minX, topY: the strip's left edge and base line; width: the strip; maxH: the cap of a
     * middle column. opts.allowMoundGrowth: only the ground grows mounds (and only outside
     * fullscreen).
     */
    function Pile(minX, topY, width, maxH, opts) {
        this.minX = minX;
        this.topY = topY;
        this.width = width;
        this.maxH = maxH;
        this.colW = COLW;
        this.n = Math.max(1, Math.ceil(width / COLW));
        this.h = new Float32Array(this.n);
        this.caps = new Float32Array(this.n);
        this.occ = new Uint8Array(this.n);
        this.allowMoundGrowth = !!(opts && opts.allowMoundGrowth);
        this.total = 0;
        this.resetCaps();
    }

    Pile.prototype.colAt = function (x) {
        const c = Math.floor((x - this.minX) / COLW);
        return c >= 0 && c < this.n ? c : -1;
    };

    Pile.prototype.colX = function (c) {
        return this.minX + (c + 0.5) * COLW;
    };

    Pile.prototype.surface = function (c) {
        return this.topY + this.h[c];
    };

    /** The surface height under x, or -Infinity outside the strip. */
    Pile.prototype.surfaceAt = function (x) {
        const c = this.colAt(x);
        return c >= 0 ? this.surface(c) : -Infinity;
    };

    /** Rounded ends: full depth only 2.2 x maxH pt from each end (SnowPhysics.swift:265-270). */
    Pile.prototype.makeCaps = function () {
        const caps = this.caps;
        const n = this.n;
        const maxH = this.maxH;
        for (let i = 0; i < n; i++) {
            const edgeDist = Math.min(i + 0.5, n - i - 0.5) * COLW;
            const t = Math.min(1, edgeDist / (maxH * 2.2));
            caps[i] = maxH * Math.sqrt(t);
        }
    };

    Pile.prototype.resetCaps = function () {
        this.makeCaps();
        for (let i = 0; i < this.n; i++) {
            if (this.h[i] > this.caps[i])
                this.h[i] = this.caps[i];
        }
        this._recount();
    };

    /** The drift-depth slider: new caps, snow clamped to them, mounds gone (updateMaxH). */
    Pile.prototype.setMaxH = function (maxH) {
        if (Math.abs(maxH - this.maxH) < 0.2)
            return;
        this.maxH = maxH;
        this.resetCaps();
    };

    /** The strip followed its window: same snow, new place. */
    Pile.prototype.move = function (minX, topY, width) {
        this.minX = minX;
        this.topY = topY;
        if (Math.abs(width - this.width) > 0.5) {
            // Widths never change here in practice (the scene starts a new pile instead), but
            // keep the arrays consistent if they do.
            this.width = width;
            this.n = Math.max(1, Math.ceil(width / COLW));
            this.h = new Float32Array(this.n);
            this.caps = new Float32Array(this.n);
            this.occ = new Uint8Array(this.n);
            this.resetCaps();
            this.total = 0;
        }
    };

    /**
     * Deposits snow in the column under x's neighbourhood (SnowPhysics.swift:309-331): the
     * footprint spreads over 7 columns; occluded columns are skipped; caps hold. The ground's
     * caps grow into mounds where the snow reaches them.
     */
    Pile.prototype.add = function (c, amount) {
        if (!(amount > 0) || !(c >= 0) || c >= this.n)
            return;
        for (let k = 0; k < FOOTPRINT.length; k++) {
            const off = FOOTPRINT[k][0];
            const w = FOOTPRINT[k][1];
            const i = c + off;
            if (i < 0 || i >= this.n || this.occ[i])
                continue;
            const nextH = Math.min(this.caps[i], this.h[i] + amount * w);
            const gained = nextH - this.h[i];
            if (gained <= 0)
                continue;
            this.h[i] = nextH;
            this.total += gained;
            if (this.allowMoundGrowth && nextH >= this.caps[i] * 0.94) {
                // Ground mounds: the cap itself grows, up to about 2.3 x maxH in waves.
                const wave = 0.72 + 0.28 * Math.sin(i * 0.045);
                const moundCeiling = this.maxH * (1.75 + 0.55 * wave);
                const edgeDist = Math.min(i + 0.5, this.n - i - 0.5) * COLW;
                const edgeT = Math.min(1, edgeDist / (moundCeiling * 1.8));
                const maxCap = moundCeiling * Math.sqrt(edgeT);
                if (this.caps[i] < maxCap)
                    this.caps[i] = Math.min(maxCap, this.caps[i] + amount * w * 0.35);
            }
        }
    };

    Pile.prototype.setColumn = function (c, h) {
        if (c < 0 || c >= this.n)
            return;
        this.total += h - this.h[c];
        this.h[c] = h;
    };

    /**
     * Occlusion (SnowPhysics.swift:333-342): a column whose probe point (colX, topY + probeY) is
     * inside one of rects [{minX, minY, maxX, maxY}] becomes hidden and loses its snow silently;
     * uncovering does not bring it back. Returns true when anything changed.
     */
    Pile.prototype.occlude = function (rects, probeY) {
        let changed = false;
        for (let c = 0; c < this.n; c++) {
            const x = this.colX(c);
            const y = this.topY + probeY;
            let hidden = false;
            for (let r = 0; r < rects.length; r++) {
                const rect = rects[r];
                if (x >= rect.minX && x <= rect.maxX && y >= rect.minY && y <= rect.maxY) {
                    hidden = true;
                    break;
                }
            }
            if (hidden && !this.occ[c]) {
                this.occ[c] = 1;
                this.total -= this.h[c];
                this.h[c] = 0;
                changed = true;
            } else if (!hidden && this.occ[c]) {
                this.occ[c] = 0;
                changed = true;
            }
        }
        return changed;
    };

    /**
     * Slump (SnowPhysics.swift:344-357): snow flows from higher columns to lower ones; slopes
     * steeper than 1 pt per column decay 30 % per pass. Returns how much snow moved.
     */
    Pile.prototype.relax = function () {
        let moved = 0;
        const h = this.h;
        const caps = this.caps;
        const occ = this.occ;
        for (let i = 0; i + 1 < this.n; i++) {
            if (occ[i] || occ[i + 1])
                continue;
            const d = h[i] - h[i + 1];
            if (Math.abs(d) <= 1.0)
                continue;
            const m = (Math.abs(d) - 1) * 0.3 * (d > 0 ? 1 : -1);
            // SnowPhysics.swift:344-357: the move is not flow-limited; the columns are clamped
            // to [0, caps] afterwards.
            h[i] = Math.max(0, Math.min(caps[i], h[i] - m));
            h[i + 1] = Math.max(0, Math.min(caps[i + 1], h[i + 1] + m));
            moved += Math.abs(m);
        }
        this._recount();
        return moved;
    };

    /**
     * Turns the pile into clumps (SnowScene.swift:471-497): one clump per 3.5 pt of column
     * height, scaled down to the clump budget, flung off with `fling` {x, y}. rand01() is the
     * scene's random source. Does not clear the pile — the caller does.
     */
    Pile.prototype.release = function (fling, budget, rand01) {
        const out = [];
        const total = this.total;
        if (total <= 0.5)
            return out;
        const k = Math.min(1, budget / Math.max(1, total / 3.5));
        for (let c = 0; c < this.n; c++) {
            if (this.h[c] <= 0.6)
                continue;
            let amount = this.h[c] / 3.5 * k;
            while (amount > 0) {
                if (amount < 1 && rand01() > amount)
                    break;
                out.push({
                    x: this.colX(c) + (rand01() * 3 - 1.5),
                    y: this.topY + rand01() * this.h[c],
                    vx: fling.x + (rand01() * 80 - 40),
                    vy: fling.y + (10 + rand01() * 70),
                });
                amount -= 1;
            }
        }
        return out;
    };

    Pile.prototype.clear = function () {
        this.h.fill(0);
        this.total = 0;
    };

    Pile.prototype._recount = function () {
        let total = 0;
        for (let i = 0; i < this.n; i++)
            total += this.h[i];
        this.total = total;
    };

    /** Empties the columns between fromX and toX (the plow's path); returns how much was taken. */
    Pile.prototype.wipe = function (fromX, toX) {
        const c0 = this.colAt(Math.min(fromX, toX));
        const c1 = this.colAt(Math.max(fromX, toX));
        let taken = 0;
        const lo = Math.max(0, c0);
        const hi = Math.min(this.n - 1, c1);
        for (let c = lo; c <= hi; c++) {
            if (this.h[c] > 0.4) {
                taken += this.h[c];
                this.total -= this.h[c];
                this.h[c] = 0;
            }
        }
        return taken;
    };

    /**
     * Shade, body, rim (SnowPhysics.swift:242-259, 364-395). The body is the polygon along the
     * snow surface; the rim an additive warm line along columns with h > 0.6.
     */
    Pile.prototype.draw = function (cr) {
        if (this.total < 0.5)
            return;
        const P = SnowPile.Paint;
        const topY = this.topY;
        const h = this.h;
        const occ = this.occ;
        const n = this.n;

        // The snow surface as a list of segments: hidden columns are gaps.
        cr.save();
        cr.translate(0, -1.5);
        this._bodyPath(cr);
        P.fill(cr, SHADE);
        cr.restore();

        this._bodyPath(cr);
        P.fill(cr, BODY);

        cr.save();
        P.setOperator(cr, P.OPERATOR_ADD);
        cr.translate(0, 0.6);
        let open = false;
        cr.newPath();
        for (let c = 0; c < n; c++) {
            if (occ[c] || h[c] <= 0.6) {
                if (open) {
                    P.stroke(cr, RIM, 2.2);
                    cr.newPath();
                    open = false;
                }
                continue;
            }
            const x = this.colX(c);
            const y = topY + h[c];
            if (!open) {
                cr.moveTo(x, y);
                open = true;
            } else {
                cr.lineTo(x, y);
            }
        }
        if (open)
            P.stroke(cr, RIM, 2.2);
        cr.restore();
    };

    Pile.prototype._bodyPath = function (cr) {
        cr.newPath();
        let started = false;
        let lastC = -1;
        for (let c = 0; c < this.n; c++) {
            if (this.occ[c] || this.h[c] <= 0.01) {
                if (started) {
                    cr.lineTo(this.colX(lastC) + this.colW / 2, this.topY);
                    cr.closePath();
                    started = false;
                }
                continue;
            }
            if (!started) {
                cr.moveTo(this.colX(c) - this.colW / 2, this.topY);
                started = true;
            }
            cr.lineTo(this.colX(c), this.topY + this.h[c]);
            lastC = c;
        }
        if (started) {
            cr.lineTo(this.colX(lastC) + this.colW / 2, this.topY);
            cr.closePath();
        }
    };

    return {Pile: Pile, COLW: COLW};
})();
