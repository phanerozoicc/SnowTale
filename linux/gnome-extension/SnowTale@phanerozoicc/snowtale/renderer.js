// SnowTale — cairo renderer (only imports.cairo; no Clutter / GNOME imports).
//
// Every flake is a pre-rendered sprite from a shared atlas, so drawing a frame costs two
// cheap cairo calls per flake instead of re-tracing gradients hundreds of times per frame.
//
// The look is ported from the macOS app: soft round flakes plus a few sparkling six-armed
// crystals, in three depth layers (small/faint ... large/bright).

var SnowRender = (function () {
    'use strict';

    var cairo = imports.cairo;

    // Sprite ladder: diameters in device pixels, LADDER_MIN * 1.1^k up to LADDER_MAX.
    // A flake of any size is drawn as a blend of its two neighbouring ladder sizes, so the
    // continuous size fade looks smooth while every sprite is still rendered natively (crisp).
    var LADDER_MIN = 3;
    var LADDER_MAX = 150;
    var LADDER_RATIO = 1.1;
    var LEVELS = 32;              // alpha levels baked into the sprites (no per-flake paintWithAlpha for alpha)
    var CROSSFADE_MIN = 0.02;     // skip a blend partner below this weight
    var CACHE_LIMIT_BYTES = 64 * 1024 * 1024;
    var MIN_DIAMETER = 2;         // device px

    var LADDER = [];
    for (var size = LADDER_MIN; size <= LADDER_MAX; size *= LADDER_RATIO)
        LADDER.push(size);
    var LOG_RATIO = Math.log(LADDER_RATIO);

    // --- sprite painting (in device pixels, D = visual diameter) -------------------------

    function paintSoft(cr, side, D) {
        var c = side / 2;
        var gradient = new cairo.RadialGradient(c, c, 0, c, c, D / 2);
        gradient.addColorStopRGBA(0, 1, 0.99, 0.95, 1);
        gradient.addColorStopRGBA(0.32, 1, 0.96, 0.86, 0.72);
        gradient.addColorStopRGBA(0.62, 1, 0.84, 0.52, 0.22);
        gradient.addColorStopRGBA(1, 1, 0.80, 0.45, 0);
        cr.setSource(gradient);
        cr.paint();
    }

    function paintCrystal(cr, side, D, tilt) {
        var c = side / 2;
        var a;

        var glow = new cairo.RadialGradient(c, c, 0, c, c, 0.34 * D);
        glow.addColorStopRGBA(0, 1, 0.88, 0.56, 0.65);
        glow.addColorStopRGBA(1, 1, 0.80, 0.42, 0);
        cr.setSource(glow);
        cr.paint();

        cr.save();
        cr.translate(c, c);
        cr.rotate(tilt);
        cr.setLineCap(cairo.LineCap.ROUND);
        cr.setSourceRGBA(1, 0.99, 0.94, 0.98);

        // Six arms.
        cr.setLineWidth(0.0354 * D);
        for (a = 0; a < 6; a++) {
            var ang = a * Math.PI / 3;
            cr.moveTo(0, 0);
            cr.lineTo(Math.cos(ang) * 0.45 * D, Math.sin(ang) * 0.45 * D);
        }
        cr.stroke();

        // Two little chevrons on every arm, pointing outwards.
        var chevron = Math.PI / 3.4;
        var ca = Math.cos(chevron);
        var sa = Math.sin(chevron);
        cr.setLineWidth(0.025 * D);
        for (a = 0; a < 6; a++) {
            var armAngle = a * Math.PI / 3;
            var dx = Math.cos(armAngle);
            var dy = Math.sin(armAngle);
            for (var k = 0; k < 2; k++) {
                var frac = k === 0 ? 0.20 : 0.33;
                var len = (k === 0 ? 0.11 : 0.095) * D;
                var bx = dx * frac * D;
                var by = dy * frac * D;
                cr.moveTo(bx, by);
                cr.lineTo(bx + len * (dx * ca - dy * sa), by + len * (dx * sa + dy * ca));
                cr.moveTo(bx, by);
                cr.lineTo(bx + len * (dx * ca + dy * sa), by + len * (dy * ca - dx * sa));
            }
        }
        cr.stroke();

        cr.setSourceRGBA(1, 1, 0.97, 1);
        cr.arc(0, 0, 0.0542 * D, 0, 2 * Math.PI);
        cr.fill();
        cr.restore();
    }

    /** Copy `base` and multiply its alpha by `alpha` (level 0 .. 1). */
    function bakeLevel(base, alpha) {
        var surface = new cairo.ImageSurface(cairo.Format.ARGB32, base.getWidth(), base.getHeight());
        var cr = new cairo.Context(surface);
        cr.setOperator(cairo.Operator.SOURCE);
        cr.setSourceSurface(base, 0, 0);
        cr.paint();
        cr.setOperator(cairo.Operator.DEST_IN);
        cr.setSourceRGBA(0, 0, 0, alpha);
        cr.paint();
        surface.flush();
        return surface;
    }

    function clearAtlas(atlas) {
        atlas.shapes = [];
        atlas.bytes = 0;
        atlas.hits = 0;
    }

    /** An atlas is shared by all monitors (sprites are in device pixels). */
    function createAtlas() {
        return { shapes: [], bytes: 0, hits: 0 };
    }

    /** Get (creating on first use) the sprite for a shape / ladder index / alpha level. */
    function sprite(atlas, shape, sizeIndex, level) {
        var bySize = atlas.shapes[shape];
        if (!bySize)
            bySize = atlas.shapes[shape] = [];
        var byLevel = bySize[sizeIndex];
        if (!byLevel)
            byLevel = bySize[sizeIndex] = [];
        var surface = byLevel[level];
        if (!surface) {
            var D = LADDER[sizeIndex];
            var side = 2 * Math.ceil((D + 2) / 2);      // even, so the centre is a whole number of pixels
            var base = new cairo.ImageSurface(cairo.Format.ARGB32, side, side);
            var cr = new cairo.Context(base);
            if (shape === 0)
                paintSoft(cr, side, D);
            else
                paintCrystal(cr, side, D, (shape - 1) * Math.PI / 6);
            base.flush();
            surface = bakeLevel(base, (level + 0.5) / LEVELS);
            byLevel[level] = surface;
            atlas.bytes += side * side * 4;
        } else {
            atlas.hits++;
        }
        return surface;
    }

    function blit(ctx, surface, cx, cy, weight) {
        var half = surface.getWidth() / 2;
        ctx.setSourceSurface(surface, cx - half, cy - half);
        if (weight >= 0.999)
            ctx.paint();
        else
            ctx.paintWithAlpha(weight);
    }

    /**
     * Clear the target surface and draw all flakes of `sim` on it.
     *   ctx     cairo context of the target surface (top-left origin)
     *   scale   device pixels per logical pixel
     */
    function draw(ctx, atlas, sim, scale) {
        var n = sim.count;
        ctx.save();
        ctx.identityMatrix();
        ctx.setOperator(cairo.Operator.CLEAR);
        ctx.paint();
        ctx.setOperator(cairo.Operator.OVER);

        var xs = sim.x;
        var ys = sim.y;
        var ds = sim.d;
        var as = sim.a;
        var tilts = sim.tilt;
        var maxIndex = LADDER.length - 1;
        var i;

        for (i = 0; i < n; i++) {
            var alpha = as[i];
            if (alpha <= 0.004)
                continue;

            var D = ds[i] * scale;
            if (D < MIN_DIAMETER)
                D = MIN_DIAMETER;

            var level = Math.round(alpha * LEVELS - 0.5);
            if (level < 0)
                level = 0;
            else if (level >= LEVELS)
                level = LEVELS - 1;

            // Blend between the two ladder sizes around D.
            var pos = Math.log(D / LADDER_MIN) / LOG_RATIO;
            if (!(pos > 0))               // NaN or below the smallest sprite
                pos = 0;
            var lo = Math.floor(pos);
            if (lo > maxIndex)
                lo = maxIndex;
            var hi = lo + 1;
            var t = 0;
            if (hi <= maxIndex) {
                t = (D - LADDER[lo]) / (LADDER[hi] - LADDER[lo]);
                if (t < 0)
                    t = 0;
                else if (t > 1)
                    t = 1;
            } else {
                hi = lo;
            }

            var shape = tilts[i] < 0 ? 0 : tilts[i] + 1;
            var cx = Math.round(xs[i] * scale);
            var cy = Math.round(ys[i] * scale);
            if (t >= CROSSFADE_MIN)
                blit(ctx, sprite(atlas, shape, hi, level), cx, cy, t);
            if (1 - t >= CROSSFADE_MIN)
                blit(ctx, sprite(atlas, shape, lo, level), cx, cy, 1 - t);
        }

        ctx.restore();

        if (atlas.bytes > CACHE_LIMIT_BYTES)
            clearAtlas(atlas);
    }

    /**
     * The sprite one flake of `sim` (index i) maps to, for sprite-actor rendering:
     * {shape, sizeIndex, ratio} — the atlas sprite (shape, sizeIndex) is a device-pixel
     * bitmap of LADDER[sizeIndex] diameter; drawn ratio times as large it shows the flake's
     * current visual diameter. alpha is the flake's current alpha (for the actor's opacity).
     *   scale   device pixels per logical pixel
     */
    function flakeSprite(sim, i, scale, out) {
        out = out || {};
        var D = sim.d[i] * scale;
        if (D < MIN_DIAMETER)
            D = MIN_DIAMETER;
        var pos = Math.log(D / LADDER_MIN) / LOG_RATIO;
        if (!(pos > 0))
            pos = 0;
        var lo = Math.floor(pos);
        var maxIndex = LADDER.length - 1;
        if (lo > maxIndex)
            lo = maxIndex;
        out.shape = sim.tilt[i] < 0 ? 0 : sim.tilt[i] + 1;
        out.sizeIndex = lo;
        out.ratio = D / LADDER[lo];
        out.alpha = sim.a[i];
        return out;
    }

    return {
        LADDER: LADDER,
        LEVELS: LEVELS,
        createAtlas: createAtlas,
        clearAtlas: clearAtlas,
        sprite: sprite,
        flakeSprite: flakeSprite,
        draw: draw,
    };
})();
