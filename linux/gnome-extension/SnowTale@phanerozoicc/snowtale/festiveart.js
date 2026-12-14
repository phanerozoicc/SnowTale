// SnowTale — the cairo drawing of everything festive: the night-sky band, the garlands (wire,
// bulbs, glows), the christmas trees, the four snowplow liveries with their pushed snow wave,
// the reindeer team with sleigh and Santa, the gift boxes, the meteor, and the small effects
// (sparkles, tap rings, meteor dust).
//
// Classic GJS module: only top-level `var` is visible to importers. Pure logic: no GNOME
// imports; drawing uses the cairo context it is handed (already transformed to scene
// coordinates: x right, y up, origin bottom-left) through FestiveArt.Paint (injected).
// Stateless: every function draws from its arguments alone; animation phases come in through
// the pose objects that snowtale/festive.js computes from scene time.
//
// Public functions:
//   drawNight(cr, width, height)          the night band gradient + a faint moon and aurora
//   drawGarland(cr, garland)              one garland: {x, y, wire, bulbs, segments}
//   drawTree(cr, tree, t)                 one christmas tree, scaled/rotated per its pose
//   drawPlow(cr, pose)                    one snowplow: {x, y, scale, rot, alpha, style, waveW, waveH, t, wheelPeriod}
//   drawReindeer(cr, pose)                the team: {x, y, flip, rigScale, rigBobY, rigRot, withSanta, t}
//   drawGift(cr, x, y, rot, scale, style, alpha)   one gift box
//   drawMeteor(cr, meteor)                the meteor at its current position
//   drawSparkle(cr, x, y, r, alpha)       one gold trail sparkle
//   drawFx(cr, fx, t)                     one effect: sparkle | ring | mdust
//
// The shapes, positions and colours are the macOS app's, ported shape for shape from
// Sources/SnowScene+Festive.swift (line numbers in the comments).

var FestiveArt = (function () {
    'use strict';

    function P() {
        return FestiveArt.Paint;
    }

    function mix(c, other, f) {
        return [c[0] + (other[0] - c[0]) * f, c[1] + (other[1] - c[1]) * f, c[2] + (other[2] - c[2]) * f];
    }

    /** Linear triangle wave of period T (linear SKActions): 0 at u=0, +1 at T/4, 0 at T/2, -1 at 3T/4. */
    function tri(u, T) {
        const k = ((u % T) + T) % T / T;
        return k < 0.5 ? 4 * k - 1 : 3 - 4 * k;
    }

    const WHITE = [1, 1, 1];

    // NOTE: paint.js's Paint.OPERATOR_ADD is undefined — gjs exposes the cairo enums namespaced
    // (imports.cairo.Operator.ADD), not flat. Passing undefined to setOperator selects operator
    // 0 (CLEAR), which paints black holes instead of additive light. CAIRO_OPERATOR_ADD is 12.
    const OPERATOR_ADD = 12;

    // ----- the night sky (SnowScene.swift:326-344) ------------------------------------------------

    /**
     * The night band: a vertical gradient over the top max(120, 0.20 h) of the monitor, from
     * transparent at the bottom to rgb(0.05,0.10,0.28) a=0.30 at the top (the 4x256 lookup
     * image of the macOS app, as a real gradient). The brief adds a faint moon and aurora
     * hint — dim enough that the band stays the spec's.
     */
    function drawNight(cr, width, height) {
        const Paint = P();
        const bandH = Math.max(120, 0.20 * height);
        const y0 = height - bandH;
        const g = Paint.linearGradient(cr, 0, y0, 0, height, [
            [0, [0.03, 0.07, 0.20, 0]],
            [0.55, [0.04, 0.09, 0.24, 0.10]],
            [1, [0.05, 0.10, 0.28, 0.30]],
        ]);
        cr.save();
        cr.setSource(g);
        cr.rectangle(0, y0, width, bandH);
        cr.fill();
        cr.restore();
        // A faint aurora curtain and a small moon, decorative extras of the Linux edition.
        cr.save();
        Paint.setOperator(cr, OPERATOR_ADD);
        Paint.glow(cr, width * 0.30, height - bandH * 0.28, bandH * 0.85, [0.24, 0.84, 0.62], 0.028);
        Paint.glow(cr, width * 0.52, height - bandH * 0.18, bandH * 0.7, [0.42, 0.55, 0.95], 0.022);
        cr.restore();
        const mx = width - width * 0.10;
        const my = height - bandH * 0.42;
        const mr = Math.min(26, bandH * 0.22);
        Paint.glow(cr, mx, my, mr * 2.6, [1.0, 0.96, 0.80], 0.10);
        Paint.circle(cr, mx, my, mr);
        Paint.fill(cr, [1.0, 0.97, 0.86, 0.30]);
        Paint.circle(cr, mx - mr * 0.34, my + mr * 0.18, mr * 0.78);
        Paint.fill(cr, [0.05, 0.10, 0.28, 0.16]);
    }

    // ----- garlands (SnowScene+Festive.swift:155-244) ----------------------------------------------

    const WIRE_COLOR = [0.09, 0.24, 0.14, 0.92];   // 179-181
    const CAP_COLOR = [0.78, 0.66, 0.34, 0.95];    // the gold cap (≈205)

    /**
     * One garland string. garland: {x, y, wire: {inset, swags, stepW, sag}, bulbs, segments,
     * width} as built by festive.js. The full wire is one quadratic bezier per swag whose
     * control makes the midpoint sit exactly on the parabola; a clipped garland (segments
     * set) is stroked as its surviving polyline runs instead.
     */
    function drawGarland(cr, garland) {
        const Paint = P();
        cr.save();
        cr.translate(garland.x, garland.y);
        // The wire (176-182).
        cr.newPath();
        if (garland.segments) {
            for (let i = 0; i < garland.segments.length; i++) {
                const seg = garland.segments[i];
                if (seg.length === 0)
                    continue;
                cr.moveTo(seg[0][0], seg[0][1]);
                for (let k = 1; k < seg.length; k++)
                    cr.lineTo(seg[k][0], seg[k][1]);
            }
        } else {
            const wire = garland.wire;
            const p0 = wirePoint(wire, 0, 0);
            cr.moveTo(p0.x, p0.y);
            for (let i = 0; i < wire.swags; i++) {
                const end = wirePoint(wire, i, 1);
                const mid = wirePoint(wire, i, 0.5);
                Paint.quadTo(cr, mid.x, -1 - wire.sag * 2, end.x, end.y);
            }
        }
        Paint.stroke(cr, WIRE_COLOR, 1.45);
        // The bulbs (186-240): cap, additive glow, glass drop, highlight.
        for (let i = 0; i < garland.bulbs.length; i++) {
            const b = garland.bulbs[i];
            if (b.hidden)
                continue;
            cr.save();
            cr.translate(b.x, b.y);
            if (b.rot)
                cr.rotate(b.rot);
            // the gold cap
            Paint.roundRect(cr, 0, -1.5, 2.8, 2.4, 0.8);
            Paint.fill(cr, CAP_COLOR);
            // the additive glow halo, size and alpha twinkling (94-96)
            const glowR = 11 * (b.scaleK !== undefined ? b.scaleK : 1);
            const glowA = (b.glowA !== undefined ? b.glowA : 0.7) * 0.72;
            if (glowA > 0.02) {
                cr.save();
                Paint.setOperator(cr, OPERATOR_ADD);
                Paint.glow(cr, 0, -5.2, glowR, b.color, glowA);
                cr.restore();
            }
            // the glass drop, 28% toward white, stroked in the bulb colour (221-228)
            const coreA = b.coreA !== undefined ? b.coreA : 0.8;
            Paint.ellipse(cr, 0, -5.5, 4.8, 6.8);
            Paint.fill(cr, mix(b.color, WHITE, 0.28), coreA);
            Paint.ellipse(cr, 0, -5.5, 4.8, 6.8);
            Paint.stroke(cr, [b.color[0], b.color[1], b.color[2], 0.65], 0.5, coreA);
            // the highlight
            Paint.circle(cr, -0.8, -4.2, 0.95);
            Paint.fill(cr, [1, 1, 1, 0.88]);
            cr.restore();
        }
        cr.restore();
    }

    function wirePoint(wire, swag, u) {
        return {
            x: wire.inset + (swag + u) * wire.stepW,
            y: -1 - 4 * u * (1 - u) * wire.sag,
        };
    }

    // ----- christmas trees (812-935) -------------------------------------------------------------------

    const TIER_COLORS = [
        [0.08, 0.36, 0.20],
        [0.10, 0.44, 0.25],
        [0.13, 0.52, 0.29],
    ];
    const TIER_STROKE = [0.05, 0.22, 0.12, 0.55];
    const TIERS = [[11, 38, 28], [28, 56, 22], [46, 72, 15]];    // bottomY, topY, halfW (843-847)
    const TREE_SLOTS = [
        [-14, 20], [13, 23], [0, 28], [-11, 36], [11, 40], [-6, 48], [7, 52], [-3, 58], [4, 63],
    ];
    // The six baubles: x, y, colour (911-928); systemRed approximated rgb(1.0, 0.23, 0.19).
    const BAUBLES = [
        [-12, 20, [1.0, 0.23, 0.19]],
        [6, 23, [1, 0.84, 0.24]],
        [16, 17, [1, 0.62, 0.20]],
        [-8, 37, [1, 0.84, 0.24]],
        [9, 41, [1.0, 0.23, 0.19]],
        [0, 56, [1, 0.92, 0.66]],
    ];

    /**
     * One christmas tree (makeChristmasTree): trunk, two base gifts, three foliage tiers with
     * snow-edge highlights, the pulsing star, six glowing baubles, and the gifts hung on it.
     * tree: the festive.js tree (x, y, rot, tapRot, currentScale, alpha, phase, giftsHung).
     */
    function drawTree(cr, tree, t) {
        const Paint = P();
        cr.save();
        cr.translate(tree.x, tree.y);
        let rot = (tree.rot || 0) + (tree.tapRot || 0);
        let sc = tree.currentScale;
        let fadeK = 1;
        if (tree.removing && tree.removeP !== undefined) {
            // the removal animation (560-568): scale -> 0.05, rotate +0.55 rad, fade out
            const p = tree.removeP;
            sc = tree.currentScale * (1 - p) + 0.05 * p;
            rot += 0.55 * p;
            fadeK = 1 - p;
        }
        if (rot)
            cr.rotate(rot);
        cr.scale(sc, sc);
        // The removal fade needs group alpha; push_group is absent on the tests' fake context,
        // which simply skips the fade then.
        const useGroup = fadeK < 1 && cr.pushGroup !== undefined;
        if (useGroup)
            cr.pushGroup();
        // trunk (840)
        Paint.roundRect(cr, 0, 7, 11, 14, 2);
        Paint.fill(cr, [0.44, 0.25, 0.13]);
        // the two base gifts (851-869): height 0.86x size, corner 1.5
        miniGift(cr, Paint, -15, 5, 11, [0.86, 0.20, 0.24], [0.98, 0.80, 0.28]);
        miniGift(cr, Paint, 14, 4.5, 10, [0.14, 0.50, 0.28], [0.98, 0.80, 0.28]);
        // the three tiers (843-877)
        for (let i = 0; i < TIERS.length; i++) {
            const bottomY = TIERS[i][0];
            const topY = TIERS[i][1];
            const halfW = TIERS[i][2];
            cr.newPath();
            cr.moveTo(0, topY);
            Paint.quadTo(cr, halfW * 0.52, (bottomY + topY) * 0.5 - 2, halfW, bottomY);
            Paint.quadTo(cr, halfW * 0.45, bottomY - 2, 0, bottomY + 3.5);
            Paint.quadTo(cr, -halfW * 0.45, bottomY - 2, -halfW, bottomY);
            Paint.quadTo(cr, -halfW * 0.52, (bottomY + topY) * 0.5 - 2, 0, topY);
            cr.closePath();
            Paint.fill(cr, TIER_COLORS[i]);
            Paint.stroke(cr, TIER_STROKE, 1.0);
            // snow-edge highlights (871-877)
            cr.newPath();
            cr.moveTo(-0.82 * halfW, bottomY + 2.2);
            Paint.quadTo(cr, -0.45 * halfW, bottomY + 1.5, -0.18 * halfW, bottomY + 6.0);
            Paint.stroke(cr, [0.96, 0.96, 0.96, 0.78], 2.0);
            cr.newPath();
            cr.moveTo(0.20 * halfW, bottomY + 5.8);
            Paint.quadTo(cr, 0.50 * halfW, bottomY + 1.2, 0.80 * halfW, bottomY + 2.0);
            Paint.stroke(cr, [0.96, 0.96, 0.96, 0.78], 2.0);
        }
        // the baubles with their pulsing additive glows (911-928)
        for (let i = 0; i < BAUBLES.length; i++) {
            const bx = BAUBLES[i][0];
            const by = BAUBLES[i][1];
            const col = BAUBLES[i][2];
            const half = 0.55 + (i % 3) * 0.18;
            const local = t - (tree.phase + i * 0.22);
            const k = tri(local, half * 2) * 0.5 + 0.5;
            const a = 0.25 + (0.95 - 0.25) * Math.max(0, k);
            cr.save();
            Paint.setOperator(cr, OPERATOR_ADD);
            Paint.glow(cr, bx, by, 5.5, col, a * 0.72);
            cr.restore();
            Paint.circle(cr, bx, by, 2.3);
            Paint.fill(cr, col);
        }
        // the star at the top (881-896): 10 alternating vertices, pulsing 1.14/0.94 per 0.9 s
        const starK = tri(t - tree.phase, 1.8) * 0.5 + 0.5;
        const starScale = 0.94 + (1.14 - 0.94) * Math.max(0, starK);
        cr.save();
        cr.translate(0, 76);
        cr.scale(starScale, starScale);
        cr.newPath();
        for (let v = 0; v < 10; v++) {
            const angle = v * Math.PI / 5 - Math.PI / 2;
            const r = v % 2 === 0 ? 7.2 : 3.2;
            const px = Math.cos(angle) * r;
            const py = -Math.sin(angle) * r;
            if (v === 0)
                cr.moveTo(px, py);
            else
                cr.lineTo(px, py);
        }
        cr.closePath();
        Paint.fill(cr, [1.0, 0.84, 0.22]);
        Paint.stroke(cr, [1.0, 0.95, 0.65, 0.9], 0.8);
        cr.restore();
        // the hung gifts (642-658): scale 0.54, popping 0.72 -> 0.54 over 0.12+0.12 s
        for (let i = 0; i < tree.giftsHung.length; i++) {
            const hung = tree.giftsHung[i];
            const slot = TREE_SLOTS[hung.slotIdx % 9];
            const age = t - hung.hungT;
            let hs = 0.54;
            if (age < 0.12)
                hs = 0.54 + (0.72 - 0.54) * (age / 0.12);
            else if (age < 0.24)
                hs = 0.72 + (0.54 - 0.72) * ((age - 0.12) / 0.12);
            drawGift(cr, slot[0], slot[1], 0, hs, hung.style, fadeK);
        }
        if (useGroup) {
            cr.popGroupToSource();
            cr.paintWithAlpha(fadeK);
        }
        cr.restore();
    }

    /** One of the little presents under the tree (851-869). */
    function miniGift(cr, Paint, x, y, size, boxCol, ribbonCol) {
        const h = size * 0.86;
        Paint.roundRect(cr, x, y, size, h, 1.5);
        Paint.fill(cr, boxCol);
        Paint.roundRect(cr, x, y, 2.2, h, 0.8);
        Paint.fill(cr, ribbonCol);
    }

    // ----- snowplows (1294-1474) -------------------------------------------------------------------------

    // The four liveries: (bodyMain, bodyTrim, bedAccent, beacon, glass, blade, bladeEdge) (1302-1340).
    const PLOW_STYLES = [
        [[0.98, 0.76, 0.14], [0.85, 0.60, 0.08], [0.16, 0.18, 0.22], [1.00, 0.45, 0.08], [0.66, 0.84, 0.98], [0.76, 0.80, 0.86], [0.52, 0.56, 0.62]],
        [[0.86, 0.16, 0.20], [0.96, 0.78, 0.24], [0.14, 0.54, 0.30], [1.00, 0.86, 0.28], [0.72, 0.90, 1.00], [0.94, 0.80, 0.36], [0.72, 0.52, 0.14]],
        [[0.74, 0.44, 0.22], [0.99, 0.97, 0.94], [0.90, 0.22, 0.28], [1.00, 0.46, 0.62], [0.76, 0.92, 0.98], [0.98, 0.95, 0.92], [0.88, 0.22, 0.28]],
        [[0.32, 0.72, 0.96], [0.86, 0.96, 1.00], [0.20, 0.48, 0.80], [0.68, 0.94, 1.00], [0.90, 0.98, 1.00], [0.82, 0.94, 1.00], [0.42, 0.72, 0.92]],
    ];
    const CHARCOAL = [0.16, 0.18, 0.22];
    const TIRE = [0.12, 0.13, 0.15];
    const HUB = [0.62, 0.66, 0.72];
    const SYSTEM_GREEN = [0.20, 0.78, 0.35];

    /**
     * One snowplow (makeSnowplow). pose: {x, y, scale, rot, alpha, style, waveW, waveH, t,
     * wheelPeriod}. The artwork faces +x in local units, the origin on the surface line;
     * festive drives right-to-left, so the x scale is negative.
     */
    function drawPlow(cr, pose) {
        const Paint = P();
        const st = PLOW_STYLES[Math.max(0, Math.min(3, pose.style))];
        const bodyMain = st[0], bodyTrim = st[1], bedAccent = st[2], beaconCol = st[3];
        const glassCol = st[4], bladeCol = st[5], bladeEdgeCol = st[6];
        const style = Math.max(0, Math.min(3, pose.style));
        cr.save();
        cr.translate(pose.x, pose.y);
        if (pose.rot)
            cr.rotate(pose.rot);
        cr.scale(-pose.scale, pose.scale);
        const alpha = pose.alpha !== undefined ? pose.alpha : 1;
        // the whole truck vibrates ±0.8 pt every 0.09 s (1470-1473)
        cr.translate(0, 0.8 * tri(pose.t, 0.18));
        const fade = alpha;

        // 1. cargo (1346-1363): the santa-red livery carries gifts, the others a snow mound
        if (style === 1) {
            Paint.roundRect(cr, -24, 27, 11, 10, 1.5);
            Paint.fill(cr, [0.14, 0.60, 0.34], fade);
            Paint.roundRect(cr, -24, 27, 2.5, 10, 0.9);
            Paint.fill(cr, bodyTrim, fade);
            Paint.roundRect(cr, -11, 28, 12, 12, 1.5);
            Paint.fill(cr, bodyTrim, fade);
            Paint.roundRect(cr, -11, 28, 2.5, 12, 0.9);
            Paint.fill(cr, bodyMain, fade);
        } else {
            cr.newPath();
            cr.moveTo(-32, 24);
            Paint.quadTo(cr, -18, 31, -4, 24);
            cr.closePath();
            Paint.fill(cr, [0.98, 0.98, 0.98], fade);
        }

        // 2. rear bed (1365)
        Paint.roundRect(cr, -18, 16, 32, 16, 3.5);
        Paint.fill(cr, bodyMain, fade);

        // 3. bed decoration by style (1368-1404)
        if (style === 2 || style === 0) {
            // candy stripes
            for (let i = 0; i < 3; i++) {
                cr.save();
                cr.translate(-27 + i * 8, 13);
                cr.rotate(-0.38);
                Paint.roundRect(cr, 0, 0, 3.5, 9, 1);
                Paint.fill(cr, bedAccent, fade);
                cr.restore();
            }
            if (style === 2) {
                // icing bar and gumdrops
                Paint.roundRect(cr, -18, 23, 32, 3, 1.5);
                Paint.fill(cr, bodyTrim, fade);
                for (let i = 0; i < 3; i++) {
                    Paint.circle(cr, -26 + i * 8, 20, 1.8);
                    Paint.fill(cr, i === 1 ? SYSTEM_GREEN : bedAccent, fade);
                }
            }
        } else if (style === 1) {
            // gold belt, wreath ring, berry
            Paint.roundRect(cr, -18, 16, 32, 3, 1.2);
            Paint.fill(cr, bodyTrim, fade);
            Paint.circle(cr, -18, 16, 4.5);
            Paint.stroke(cr, bedAccent, 2.4, fade);
            Paint.circle(cr, -18, 20, 1.3);
            Paint.fill(cr, bodyMain, fade);
        } else if (style === 3) {
            Paint.roundRect(cr, -18, 16, 32, 3.5, 1.5);
            Paint.fill(cr, bodyTrim, fade);
            for (let i = 0; i < 3; i++) {
                Paint.circle(cr, -25 + i * 7, 16, 1.6);
                Paint.fill(cr, [0.99, 0.99, 0.99], fade);
            }
        }

        // 4. cab (1405-1408)
        Paint.roundRect(cr, 11, 19, 24, 22, 4.5);
        Paint.fill(cr, bodyMain, fade);
        Paint.roundRect(cr, 11, 29.2, 23, 3.5, 1.7);
        Paint.fill(cr, bodyTrim, fade);
        Paint.roundRect(cr, 15, 22, 12, 10, 2);
        Paint.fill(cr, glassCol, fade);

        // 5. roof beacon (1410-1416): the glow blinks 0.95 <-> 0.16 per 0.26 s
        const blinkK = tri(pose.t, 0.52) * 0.5 + 0.5;
        const beaconA = (0.16 + (0.95 - 0.16) * Math.max(0, blinkK)) * 0.38 * fade;
        Paint.glow(cr, 12, 33.5, 6.5, beaconCol, beaconA);
        Paint.roundRect(cr, 12, 32.5, 5.5, 4.2, 1.5);
        Paint.fill(cr, beaconCol, fade);

        // 6. chassis (1418-1447): the ice-crystal sleigh rides on a runner, the others on wheels
        if (style === 3) {
            cr.newPath();
            cr.moveTo(-35, 2);
            cr.lineTo(24, 2);
            Paint.quadTo(cr, 30, 2, 31, 8);
            Paint.stroke(cr, bodyTrim, 3.2, fade);
            Paint.roundRect(cr, -20, 5, 3, 6, 1);
            Paint.fill(cr, bodyTrim, fade);
            Paint.roundRect(cr, 14, 5, 3, 6, 1);
            Paint.fill(cr, bodyTrim, fade);
        } else {
            Paint.roundRect(cr, -4, 7, 60, 5, 2);
            Paint.fill(cr, CHARCOAL, fade);
            // two wheels, rotating with the speed (1436-1444)
            const wheelRot = -2 * Math.PI * (pose.t / Math.max(0.05, pose.wheelPeriod));
            for (const wx of [-20, 14]) {
                Paint.circle(cr, wx, 5.5, 5.5);
                Paint.fill(cr, TIRE, fade);
                Paint.circle(cr, wx, 5.5, 2.3);
                Paint.fill(cr, HUB, fade);
                cr.save();
                cr.translate(wx, 5.5);
                cr.rotate(wheelRot);
                Paint.roundRect(cr, 0, 0, 3.5, 1, 0.5);
                Paint.fill(cr, TIRE, fade);
                cr.restore();
            }
        }

        // 7. arm and blade (1449-1460)
        Paint.roundRect(cr, 28, 6, 14, 3.5, 1.5);
        Paint.fill(cr, bladeEdgeCol, fade);
        cr.newPath();
        cr.moveTo(32, 18);
        Paint.quadTo(cr, 34, 7, 39, 0.5);
        cr.lineTo(35, 0.5);
        Paint.quadTo(cr, 31, 7, 29, 17);
        cr.closePath();
        Paint.fill(cr, bladeCol, fade);
        Paint.stroke(cr, bladeEdgeCol, 0.8, fade);

        // 8. the pushed wave of snow (1462-1468): filled white, ahead of the blade
        if (pose.waveW > 0 && pose.waveW >= 3) {
            const w = pose.waveW;
            const h = pose.waveH;
            cr.newPath();
            cr.moveTo(37, 0);
            Paint.quadTo(cr, 37 + w * 0.15, h * 0.9, 37 + w * 0.45, h);
            Paint.quadTo(cr, 37 + w * 0.78, h * 0.65, 37 + w, 0);
            cr.closePath();
            Paint.fill(cr, [0.99, 0.99, 0.99, 0.97], fade);
            Paint.stroke(cr, [0.78, 0.85, 0.96, 0.7], 0.6, fade);
        }
        cr.restore();
    }

    // ----- reindeer, sleigh and Santa (1660-1943) ----------------------------------------------------------

    const DEER = {
        brown: [0.48, 0.27, 0.13],
        darkBrown: [0.34, 0.18, 0.09],
        midBrown: [0.41, 0.22, 0.11],
        antlerBrown: [0.24, 0.12, 0.06],
        belly: [0.76, 0.56, 0.35],
        cream: [0.90, 0.76, 0.56],
    };
    const RED = [0.88, 0.12, 0.14];
    const DEEP_RED = [0.66, 0.08, 0.10];
    const GOLD = [0.96, 0.74, 0.22];
    const GREEN = [0.12, 0.48, 0.25];
    const SACK_BROWN = [0.56, 0.36, 0.18];
    const CREAM = [0.90, 0.76, 0.56];

    // (pos, scale, colour key, lead, phase, z) (1746-1754)
    const DEER_SPECS_SANTA = [
        [[12, -2], 0.82, 'darkBrown', false, 0.10],
        [[34, 9], 0.78, 'midBrown', false, 0.04],
        [[84, 4], 0.76, 'darkBrown', false, 0.12],
        [[128, 15], 0.74, 'brown', true, 0.00],
    ];
    const DEER_SPECS_PLAIN = [
        [[15, 0], 0.82, 'darkBrown', false, 0.08],
        [[78, 13], 0.72, 'brown', true, 0.00],
    ];

    /**
     * The reindeer team with the sleigh (makeReindeer). pose: {x, y, flip, rigScale, rigBobY,
     * rigRot, withSanta, t} — t is the flight's age in seconds, driving the leg gallop, the
     * rig bob and Santa's wave.
     */
    function drawReindeer(cr, pose) {
        const Paint = P();
        cr.save();
        cr.translate(pose.x, pose.y);
        if (pose.flip < 0)
            cr.scale(-1, 1);
        cr.translate(0, pose.rigBobY || 0);
        if (pose.rigRot)
            cr.rotate(pose.rigRot);
        cr.scale(pose.rigScale, pose.rigScale);
        const specs = pose.withSanta ? DEER_SPECS_SANTA : DEER_SPECS_PLAIN;

        // the sleigh (1777-1806), behind the deer
        drawSleigh(cr, Paint, pose.withSanta, pose.t);

        // the reins (1756-1767): one gold rope from the sleigh to each deer
        for (let i = 0; i < specs.length; i++) {
            const pos = specs[i][0];
            const scale = specs[i][1];
            cr.newPath();
            cr.moveTo(-46, 12);
            Paint.quadTo(cr, (pos[0] - 46) * 0.5, pos[1] - 6, pos[0] + 28 * scale, pos[1] + 8 * scale);
            Paint.stroke(cr, GOLD, 1.6);
        }

        // the deer, back to front
        for (let i = 0; i < specs.length; i++) {
            const spec = specs[i];
            drawDeer(cr, Paint, spec[0][0], spec[0][1], spec[1], DEER[spec[2]], spec[3], spec[4], pose.t);
        }

        if (pose.withSanta)
            drawSanta(cr, Paint, pose.t);
        cr.restore();
    }

    /** One reindeer (makeDeer, 1685-1744), x forward. */
    function drawDeer(cr, Paint, x, y, scale, colour, lead, phase, t) {
        cr.save();
        cr.translate(x, y);
        cr.scale(scale, scale);
        // legs first, behind the body: pivot (x, -10), rect 5x26 at (0, -11), galloping in
        // diagonal pairs ±0.72 rad, 0.34 s period, staggered i*0.025 s (1729-1741)
        const legXs = [-24, -9, 9, 24];
        for (let i = 0; i < 4; i++) {
            const a = (i === 0 || i === 2) ? 0.72 : -0.72;
            const rot = a * tri(t - (phase + i * 0.025), 0.34);
            cr.save();
            cr.translate(legXs[i], -10);
            cr.rotate(rot);
            Paint.roundRect(cr, 0, -11, 5, 26, 2);
            Paint.fill(cr, colour);
            cr.restore();
        }
        // tail
        Paint.polygon(cr, [[-31, 5], [-47, 13], [-42, -2]]);
        Paint.fill(cr, DEER.cream);
        // body and belly
        Paint.ellipse(cr, -2, 0, 67, 34);
        Paint.fill(cr, colour);
        Paint.ellipse(cr, 1, -6, 43, 14);
        Paint.fill(cr, DEER.belly);
        // collar and bell
        cr.save();
        cr.translate(25, 4);
        cr.rotate(-0.35);
        Paint.roundRect(cr, 0, 0, 11, 22, 4);
        Paint.fill(cr, RED);
        cr.restore();
        Paint.circle(cr, 31, -5, 3.4);
        Paint.fill(cr, GOLD);
        // head, muzzle, ear, eye
        Paint.ellipse(cr, 35, 11, 27, 31);
        Paint.fill(cr, colour);
        Paint.ellipse(cr, 28, 24, 9, 14);
        Paint.fill(cr, DEER.cream);
        Paint.ellipse(cr, 50, 5, 25, 14);
        Paint.fill(cr, DEER.cream);
        Paint.circle(cr, 42, 15, 2.1);
        Paint.fill(cr, DEER.antlerBrown);
        // antlers (1706-1720): stem plus three branches, behind the head
        for (const baseX of [29, 41]) {
            cr.save();
            cr.translate(baseX, 23);
            cr.save();
            cr.translate(0, 10);
            cr.rotate(0.12);
            Paint.roundRect(cr, 0, 0, 3, 24, 1.5);
            Paint.fill(cr, DEER.antlerBrown);
            cr.restore();
            const branches = [[9, -0.85, -5], [15, 0.8, 5], [21, -0.75, -5]];
            for (let b = 0; b < branches.length; b++) {
                cr.save();
                cr.translate(branches[b][2], branches[b][0]);
                cr.rotate(branches[b][1]);
                Paint.roundRect(cr, 0, 0, 2.5, 13, 1.2);
                Paint.fill(cr, DEER.antlerBrown);
                cr.restore();
            }
            cr.restore();
        }
        // the nose: rudolph's glowing red for the lead deer, dark otherwise
        if (lead) {
            Paint.glow(cr, 63, 6, 8, RED, 0.28 * 2.2);
            Paint.circle(cr, 63, 6, 4.4);
            Paint.fill(cr, RED);
        } else {
            Paint.circle(cr, 62, 6, 2.8);
            Paint.fill(cr, DEER.darkBrown);
        }
        cr.restore();
    }

    /** The sleigh with its gifts (1777-1806, 1820-1883). */
    function drawSleigh(cr, Paint, withSanta, t) {
        // the runner, stroked gold
        cr.newPath();
        cr.moveTo(-132, -31);
        cr.curveTo(-112, -38, -64, -38, -42, -31);
        Paint.quadTo(cr, -22, -32, -24, -14);
        Paint.stroke(cr, GOLD, 5);
        // struts
        Paint.roundRect(cr, -108, -23, 4, 18, 2);
        Paint.fill(cr, GOLD);
        Paint.roundRect(cr, -52, -23, 4, 18, 2);
        Paint.fill(cr, GOLD);
        // the body (1778-1784)
        cr.newPath();
        cr.moveTo(-130, 12);
        Paint.quadTo(cr, -88, 4, -44, 10);
        Paint.quadTo(cr, -36, -8, -34, -19);
        cr.lineTo(-116, -19);
        Paint.quadTo(cr, -129, -4, -130, 12);
        cr.closePath();
        Paint.fill(cr, RED);
        // trim bar and back rest
        Paint.roundRect(cr, -86, 9, 86, 5.5, 2.8);
        Paint.fill(cr, GOLD);
        cr.save();
        cr.translate(-124, 22);
        cr.rotate(-0.14);
        Paint.roundRect(cr, 0, 0, 11, 56, 5.5);
        Paint.fill(cr, DEEP_RED);
        cr.restore();
        if (withSanta) {
            // the sack and the two little gifts (1820-1822)
            Paint.ellipse(cr, -102, 18, 34, 34);
            Paint.fill(cr, SACK_BROWN);
            sleighGift(cr, Paint, -108, 31, 15, 14, GREEN, GOLD);
            sleighGift(cr, Paint, -94, 29, 14, 16, CREAM, RED);
        } else {
            sleighGift(cr, Paint, -94, 18, 24, 25, GREEN, CREAM);
            sleighGift(cr, Paint, -68, 16, 27, 21, CREAM, RED);
        }
    }

    /** addGift (1808-1816): a rounded box with both ribbons. */
    function sleighGift(cr, Paint, x, y, w, h, colour, ribbon) {
        Paint.roundRect(cr, x, y, w, h, 2);
        Paint.fill(cr, colour);
        Paint.roundRect(cr, x, y, 4, h, 1);
        Paint.fill(cr, ribbon);
        Paint.roundRect(cr, x, y, w, 4, 1);
        Paint.fill(cr, ribbon);
    }

    /** Santa waving in the sleigh (1824-1880). */
    function drawSanta(cr, Paint, t) {
        // the warm aura and the sleigh's inner shadow/highlight (1887-1909)
        Paint.glow(cr, -10, 8, 120, [1.0, 0.84, 0.38], 0.14);
        Paint.ellipse(cr, -86, -12, 78, 18);
        Paint.fill(cr, [0, 0, 0, 0.28]);
        Paint.roundRect(cr, -84, 10.5, 68, 2.5, 1.2);
        Paint.fill(cr, [1.0, 0.94, 0.72, 0.85]);

        cr.save();
        cr.translate(-66, 20);
        // coat, fur, collar, belt, buckle
        Paint.ellipse(cr, -1, -2, 32, 30);
        Paint.fill(cr, RED);
        Paint.roundRect(cr, 4, -2, 5.5, 24, 2.5);
        Paint.fill(cr, [0.99, 0.99, 0.99]);
        Paint.ellipse(cr, 0, 10, 24, 8);
        Paint.fill(cr, [0.99, 0.99, 0.99]);
        Paint.roundRect(cr, -1, -6, 28, 5.5, 2);
        Paint.fill(cr, [0.10, 0.10, 0.10]);
        Paint.roundRect(cr, 4, -6, 7.5, 6.5, 1.2);
        Paint.fill(cr, GOLD);
        // face
        Paint.circle(cr, 1, 16, 10.5);
        Paint.fill(cr, [0.99, 0.82, 0.72]);
        Paint.circle(cr, 2.5, 14, 2.6);
        Paint.fill(cr, [0.88, 0.12, 0.14, 0.45]);
        Paint.circle(cr, 8.5, 14, 2.6);
        Paint.fill(cr, [0.88, 0.12, 0.14, 0.45]);
        Paint.ellipse(cr, 3, 7, 22, 18);
        Paint.fill(cr, [0.99, 0.99, 0.99]);
        Paint.ellipse(cr, 5, 2, 14, 11);
        Paint.fill(cr, [0.99, 0.99, 0.99]);
        Paint.ellipse(cr, 6, 12, 13, 5);
        Paint.fill(cr, [0.99, 0.99, 0.99]);
        Paint.ellipse(cr, 2, 21, 4.5, 2);
        Paint.fill(cr, [0.99, 0.99, 0.99]);
        Paint.ellipse(cr, 7.5, 21, 4.5, 2);
        Paint.fill(cr, [0.99, 0.99, 0.99]);
        Paint.circle(cr, 2.8, 18.5, 1.4);
        Paint.fill(cr, [0.14, 0.14, 0.14]);
        Paint.circle(cr, 7.5, 18.5, 1.4);
        Paint.fill(cr, [0.14, 0.14, 0.14]);
        Paint.circle(cr, 7.8, 15.2, 2.4);
        Paint.fill(cr, RED);
        // the hat (1861-1868)
        cr.newPath();
        cr.moveTo(-9, 21);
        cr.lineTo(11, 21);
        Paint.quadTo(cr, -2, 38, -16, 31);
        cr.closePath();
        Paint.fill(cr, RED);
        Paint.roundRect(cr, 1, 21, 22, 6, 3);
        Paint.fill(cr, [0.99, 0.99, 0.99]);
        Paint.circle(cr, -16, 31, 4);
        Paint.fill(cr, [0.99, 0.99, 0.99]);
        // the rein arm, forward
        cr.save();
        cr.translate(8, 4);
        Paint.roundRect(cr, 7, 0, 17, 6.5, 3);
        Paint.fill(cr, RED);
        Paint.circle(cr, 16, 0, 3.8);
        Paint.fill(cr, [0.99, 0.99, 0.99]);
        cr.restore();
        // the waving arm (1877-1878): 0.25 <-> -0.18 rad, 0.42 s each half
        const waveK = tri(t, 0.84) * 0.5 + 0.5;
        const waveRot = -0.18 + (0.25 - -0.18) * Math.max(0, waveK);
        cr.save();
        cr.translate(-4, 8);
        cr.rotate(waveRot);
        Paint.roundRect(cr, -6, 6, 15, 6, 3);
        Paint.fill(cr, RED);
        Paint.circle(cr, -13, 11, 3.5);
        Paint.fill(cr, [0.99, 0.99, 0.99]);
        cr.restore();
        cr.restore();
    }

    // ----- gift boxes (1947-2030) ---------------------------------------------------------------------------

    // style -> [w, h, box, lid, ribbon, dot] (1949-1954)
    const GIFT_STYLES = [
        [18, 16, [0.86, 0.14, 0.18], [0.94, 0.22, 0.24], [0.98, 0.80, 0.24], [1, 1, 1]],
        [21, 15, [0.11, 0.50, 0.28], [0.16, 0.58, 0.34], [0.90, 0.18, 0.22], [0.98, 0.86, 0.40]],
        [16, 19, [0.96, 0.76, 0.28], [1.00, 0.84, 0.38], [0.84, 0.12, 0.18], [1, 1, 1]],
        [20, 18, [0.96, 0.95, 0.92], [0.90, 0.16, 0.22], [0.14, 0.56, 0.32], [0.90, 0.16, 0.22]],
    ];
    const GIFT_STROKE = [0, 0, 0, 0.16];

    /**
     * One christmas gift box (makeChristmasGiftBox) drawn centred at (x, y): body, lid, two
     * dots, cross ribbons, and the bow (two loops and a knot on top).
     */
    function drawGift(cr, x, y, rot, scale, style, alpha) {
        const Paint = P();
        const st = GIFT_STYLES[Math.max(0, Math.min(3, style))];
        const w = st[0], h = st[1], box = st[2], lid = st[3], ribbon = st[4], dot = st[5];
        cr.save();
        cr.translate(x, y);
        if (rot)
            cr.rotate(rot);
        cr.scale(scale, scale);
        const a = alpha !== undefined ? alpha : 1;
        // body
        Paint.roundRect(cr, 0, 0, w, h, 2.5);
        Paint.fill(cr, box, a);
        Paint.roundRect(cr, 0, 0, w, h, 2.5);
        Paint.stroke(cr, GIFT_STROKE, 0.6, a);
        // lid
        Paint.roundRect(cr, 0, h / 2 - 1.8, w + 2.4, 4.5, 1.5);
        Paint.fill(cr, lid, a);
        Paint.roundRect(cr, 0, h / 2 - 1.8, w + 2.4, 4.5, 1.5);
        Paint.stroke(cr, GIFT_STROKE, 0.6, a);
        // the two dots
        for (const sx of [-1, 1]) {
            Paint.circle(cr, sx * 0.26 * w, -0.14 * h, 1.4);
            Paint.fill(cr, dot, a * 0.75);
        }
        // the cross ribbons (no stroke)
        Paint.roundRect(cr, 0, 0, 3.6, h + 2.4, 1);
        Paint.fill(cr, ribbon, a);
        Paint.roundRect(cr, 0, -1, w + 1.8, 3.2, 1);
        Paint.fill(cr, ribbon, a);
        // the bow: two loops rotated away from each other, then the knot (2013-2026)
        const topY = h / 2 + 1.4;
        for (const sx of [-1, 1]) {
            cr.save();
            cr.translate(sx * 3.5, topY + 1.2);
            cr.rotate(-sx * 0.35);        // loops lean outward (rotated ∓0.35, 2018)
            Paint.ellipse(cr, 0, 0, 6.5, 4.2);
            Paint.fill(cr, ribbon, a);
            Paint.ellipse(cr, 0, 0, 6.5, 4.2);
            Paint.stroke(cr, [1, 1, 1, 0.35], 0.5, a);
            cr.restore();
        }
        Paint.circle(cr, 0, topY + 0.4, 2);
        Paint.fill(cr, ribbon, a);
        cr.restore();
    }

    // ----- the meteor (409-461) ------------------------------------------------------------------------------

    /**
     * The christmas meteor at its current position: the icy outer tail and the bright core
     * tail along -0.36 x the displacement, and the glowing head.
     */
    function drawMeteor(cr, meteor) {
        const Paint = P();
        const alpha = meteor.alpha !== undefined ? meteor.alpha : 1;
        cr.save();
        cr.translate(meteor.x, meteor.y);
        const tx = -meteor.dx * 0.36;
        const ty = -meteor.dy * 0.36;
        cr.save();
        Paint.setOperator(cr, OPERATOR_ADD);
        Paint.glow(cr, 0, 0, 8.5, [1.0, 0.96, 0.72], 0.5 * alpha);
        cr.restore();
        Paint.line(cr, [[0, 0], [tx, ty]], 4.6, [0.58, 0.88, 1.0], 0.72 * alpha);
        Paint.line(cr, [[0, 0], [tx, ty]], 2.0, [1.0, 0.98, 0.86], 0.92 * alpha);
        Paint.circle(cr, 0, 0, 4.2);
        Paint.fill(cr, [1.0, 0.96, 0.72], alpha);
        cr.restore();
    }

    /** One sparkle of the sleigh's trail (1912-1935): gold or icy white-blue. */
    function drawSparkle(cr, x, y, r, alpha, color) {
        const Paint = P();
        const col = color || GOLD;
        Paint.glow(cr, x, y, Math.max(0.5, r) * 2, col, 0.5 * alpha);
        Paint.circle(cr, x, y, Math.max(0.3, r));
        Paint.fill(cr, col, alpha);
    }

    /**
     * One small effect: 'sparkle' (a garland touch spark, drifting and shrinking over 0.55 s),
     * 'ring' (the triple-tap aurora ring: r 16 scaling to 5.5x over 0.85 s), 'mdust' (meteor
     * trail dust, fading and shrinking over 0.5 s).
     */
    function drawFx(cr, fx, t) {
        const Paint = P();
        const p = Math.min(1, Math.max(0, (t - fx.born) / fx.dur));
        if (fx.kind === 'sparkle') {
            const x = fx.x + fx.dx * p;
            const y = fx.y + fx.dy * p;
            const scale = 1 - 0.8 * p;
            Paint.glow(cr, x, y, fx.r * 2.5 * scale, fx.color, (1 - p) * 0.6);
            Paint.circle(cr, x, y, Math.max(0.2, fx.r * scale));
            Paint.fill(cr, fx.color, 1 - p);
        } else if (fx.kind === 'ring') {
            const r = 16 * (1 + (5.5 - 1) * p);
            Paint.circle(cr, fx.x, fx.y, r);
            Paint.stroke(cr, [0.36, 0.96, 0.78], 3.0, (1 - p) * 0.88);
        } else if (fx.kind === 'mdust') {
            const scale = 1 - 0.8 * p;
            Paint.glow(cr, fx.x, fx.y, fx.r * 2.2 * scale, fx.color, (1 - p) * 0.6);
            Paint.circle(cr, fx.x, fx.y, Math.max(0.2, fx.r * scale));
            Paint.fill(cr, fx.color, (1 - p) * 0.95);
        }
    }

    return {
        drawNight: drawNight,
        drawGarland: drawGarland,
        drawTree: drawTree,
        drawPlow: drawPlow,
        drawReindeer: drawReindeer,
        drawGift: drawGift,
        drawMeteor: drawMeteor,
        drawSparkle: drawSparkle,
        drawFx: drawFx,
        Paint: null,        // injected: snowtale/paint.js's Paint
    };
})();
