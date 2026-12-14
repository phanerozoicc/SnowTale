// SnowTale — the Christmas buddies' look: the six kinds, the parachute, the snowball cannon and
// the mini prizes, drawn with cairo.
//
// Classic GJS module: only top-level `var` is visible to importers. No GNOME imports; the only
// drawing help is Paint (handed in: BuddyArt.Paint).
//
// Port of makeBuddyNode / makeParachuteNode / the cannon of Sources/SnowScene+Buddies.swift
// (buddies.md §1.3-1.9, §6.7, Appendix B). Everything is drawn in BODY units, facing +x; the
// caller scales by 1.24 and mirrors for dir −1. Feet are at y 0, the head around y 24-29.
//
// draw(cr, kind, pose) draws one buddy. pose fields (all optional, the defaults are a buddy
// standing still facing right):
//   hop         body lift (body units)            lean     body rotation (rad)
//   squashX     body x scale                      squashY  body y scale
//   paw         front paw rotation (rad)          tail     tail rotation (rad, puppy)
//   wing        wing rotation (rad, penguin)

var BuddyArt = (function () {
    'use strict';

    // The shared palette (SnowScene+Buddies.swift:152-156).
    const RED = [0.88, 0.16, 0.22];
    const GREEN = [0.16, 0.62, 0.34];
    const GOLD = [0.98, 0.80, 0.26];
    const DARK = [0.12, 0.12, 0.12];
    const CHEEK = [1.00, 0.62, 0.70, 0.74];
    const WHITE99 = [0.99, 0.99, 0.99];
    const ICING = [0.99, 0.99, 0.99];

    const KIND_COLORS = [
        {fur: [0.98, 0.98, 0.98], shade: [0.89, 0.92, 0.97], earWarm: [0.93, 0.81, 0.68]},      // puppy
        {navy: [0.14, 0.21, 0.36], white: [0.99, 0.99, 0.99], orange: [0.98, 0.58, 0.14]},      // penguin
        {caramel: [0.58, 0.34, 0.18], cream: [0.93, 0.82, 0.66], antler: [0.92, 0.78, 0.42]},   // reindeer
        {cookie: [0.72, 0.43, 0.21], icing: ICING},                                             // gingerbread
        {fur: [0.98, 0.99, 1.0], shade: [0.85, 0.91, 0.97]},                                    // polar bear
        {skin: [0.99, 0.85, 0.74], boots: [0.36, 0.20, 0.12]},                                  // elf
    ];

    function ellipse(cr, x, y, w, h, color) {
        const P = BuddyArt.Paint;
        P.ellipse(cr, x, y, w, h);
        P.fill(cr, color);
    }

    function circle(cr, x, y, r, color) {
        const P = BuddyArt.Paint;
        P.circle(cr, x, y, r);
        P.fill(cr, color);
    }

    function rr(cr, x, y, w, h, r, color) {
        const P = BuddyArt.Paint;
        P.roundRect(cr, x, y, w, h, r);
        P.fill(cr, color);
    }

    function rotated(cr, x, y, angle, draw) {
        const P = BuddyArt.Paint;
        P.node(cr, x, y, angle, 1, 1, draw);
    }

    function cheeks(cr, x1, x2, y, r) {
        circle(cr, x1, y, r, CHEEK);
        circle(cr, x2, y, r, CHEEK);
    }

    function eyes(cr, x1, x2, y, r) {
        circle(cr, x1, y, r, DARK);
        circle(cr, x2, y, r, DARK);
    }

    // ----- the six kinds ---------------------------------------------------------------------

    function drawPuppy(cr, pose) {
        const P = BuddyArt.Paint;
        const C = KIND_COLORS[0];
        // wagging tail
        rotated(cr, -11, 12, pose.tail || 0, () => {
            rotated(cr, -2, 5, 0.45, () => ellipse(cr, 0, 0, 9, 12, C.shade));
        });
        ellipse(cr, -6, 3, 8, 5, C.shade);          // hind foot
        ellipse(cr, 6, 3, 8, 5, C.fur);             // front foot
        ellipse(cr, -1, 10, 22, 17, C.fur);         // body
        rotated(cr, 7, 11, pose.paw || 0, () => {
            ellipse(cr, 3, -2, 8, 5.5, C.fur);
        });
        rr(cr, 2, 17, 17, 5, 2.5, RED);             // scarf bar
        rotated(cr, -4, 13, 0.22, () => rr(cr, 0, 0, 4.5, 9, 2, GREEN));
        // head
        rotated(cr, 3, 24, 0, () => {
            for (const sx of [-1, 1])
                rotated(cr, sx * 10.5, 0, sx * -0.24, () => ellipse(cr, 0, 0, 7.5, 11, C.earWarm));
            ellipse(cr, 0, 0, 22, 19, C.fur);
            cheeks(cr, -3.5, 8.5, -2.2, 2.4);
            eyes(cr, 0.2, 6.8, 1.5, 1.5);
            ellipse(cr, 4.0, -0.6, 3.4, 2.4, DARK);
            // hat
            P.path(cr, [['m', -7, 8], ['q', -3, 19, -9, 20], ['q', 3, 16, 7, 8]]);
            P.fill(cr, RED);
            rr(cr, 0, 8, 17, 4.5, 2.2, C.fur);
            circle(cr, -9.5, 20, 3.2, C.fur);
        });
    }

    function drawPenguin(cr, pose) {
        const P = BuddyArt.Paint;
        const C = KIND_COLORS[1];
        ellipse(cr, -4, 2, 8, 4, C.orange);
        ellipse(cr, 6, 2, 8, 4, C.orange);
        ellipse(cr, 0, 15, 24, 26, C.navy);
        ellipse(cr, 2, 13, 16, 18, C.white);
        rotated(cr, 5, 15, (pose.wing || 0) - 0.35, () => {
            ellipse(cr, 5, -2, 7, 13, C.navy);
        });
        rr(cr, 1, 22, 19, 4.5, 2.2, RED);
        rr(cr, -4, 17, 4.5, 8, 1.8, GOLD);
        rotated(cr, 1, 29, 0, () => {
            ellipse(cr, 0, 0, 20, 18, C.navy);
            ellipse(cr, 2.5, -1.5, 15, 12, C.white);
            cheeks(cr, -1.5, 7.5, -2.5, 2.1);
            eyes(cr, 0.5, 6.5, 1.0, 1.4);
            P.polygon(cr, [[5, -0.8], [11.5, -2.2], [5, -3.8]]);
            P.fill(cr, C.orange);
            circle(cr, -9, 1, 4.2, RED);
        });
    }

    function drawReindeer(cr, pose) {
        const C = KIND_COLORS[2];
        circle(cr, -11, 13, 4.2, C.cream);
        ellipse(cr, -6, 3, 6, 6.5, DARK);
        ellipse(cr, 6, 3, 6, 6.5, DARK);
        ellipse(cr, -1, 11, 23, 17, C.caramel);
        ellipse(cr, 1, 9, 13, 9, C.cream);
        rotated(cr, 7, 10, pose.paw || 0, () => {
            ellipse(cr, 3, -2, 6.5, 5.5, C.caramel);
        });
        rr(cr, 2, 18, 15, 4, 2, GREEN);
        circle(cr, 7, 15.5, 3.0, GOLD);
        rotated(cr, 3, 25, 0, () => {
            for (const sx of [-1, 1]) {
                rotated(cr, sx * 5, 12, sx * -0.25, () => rr(cr, 0, 0, 2.8, 12, 1.4, C.antler));
                rotated(cr, sx * 7.5, 14, sx * -0.8, () => rr(cr, 0, 0, 2.2, 6, 1.1, C.antler));
            }
            ellipse(cr, 0, 0, 20, 18, C.caramel);
            ellipse(cr, 5, -3, 12, 9, C.cream);
            eyes(cr, 0.5, 6.8, 2.0, 1.5);
            circle(cr, 9.5, -1.2, 3.0, RED);
        });
    }

    function drawGingerbread(cr, pose) {
        const P = BuddyArt.Paint;
        const C = KIND_COLORS[3];
        ellipse(cr, -5, 4, 8, 7, C.cookie);
        ellipse(cr, 5, 4, 8, 7, C.cookie);
        ellipse(cr, 0, 12, 21, 19, C.cookie);
        circle(cr, 2, 14, 2.2, RED);
        circle(cr, 2, 8.5, 2.2, GREEN);
        ellipse(cr, 2, 19, 10, 5, GREEN);
        circle(cr, 2, 19, 2.0, RED);
        rotated(cr, 8, 13, pose.paw || 0, () => {
            ellipse(cr, 3, 0, 8, 5.5, C.cookie);
            rr(cr, 4.5, 0, 2.2, 5, 1, ICING);
        });
        rotated(cr, 1, 27, 0, () => {
            ellipse(cr, 0, 0, 20, 18, C.cookie);
            ellipse(cr, 0, 7.5, 14, 5, ICING);
            cheeks(cr, -2.5, 7.5, -2, 2.1);
            circle(cr, 0, 1.5, 1.5, ICING);
            circle(cr, 6, 1.5, 1.5, ICING);
            circle(cr, 0.4, 1.5, 0.8, DARK);
            circle(cr, 6.4, 1.5, 0.8, DARK);
            cr.newPath();
            cr.moveTo(0, -3.2);
            P.quadTo(cr, 3.2, -6.2, 6.5, -3.2);
            P.stroke(cr, ICING, 1.6);
        });
    }

    function drawPolarBear(cr, pose) {
        const P = BuddyArt.Paint;
        const C = KIND_COLORS[4];
        circle(cr, -11, 12, 4.5, C.shade);
        ellipse(cr, -6, 3.5, 9, 6.5, C.shade);
        ellipse(cr, 6, 3.5, 9, 6.5, C.fur);
        ellipse(cr, 0, 11, 24, 19, C.fur);
        rotated(cr, 8, 12, pose.paw || 0, () => {
            ellipse(cr, 3, -1, 8, 6, C.fur);
        });
        rr(cr, 1, 19, 19, 5, 2.5, RED);
        rotated(cr, -4, 14, 0.18, () => rr(cr, 0, 0, 4.5, 9, 2, RED));
        rotated(cr, 2, 26, 0, () => {
            for (const sx of [-1, 1]) {
                circle(cr, sx * 8.5, 7.5, 4.2, C.fur);
                circle(cr, sx * 8.5, 7.5, 2.2, C.shade);
            }
            ellipse(cr, 0, 0, 22, 19, C.fur);
            ellipse(cr, 3.5, -2.2, 11, 8, C.shade);
            cheeks(cr, -3.2, 8.5, -2, 2.3);
            eyes(cr, 0.2, 6.8, 1.6, 1.5);
            ellipse(cr, 4.2, -0.8, 3.8, 2.8, DARK);
            // beanie
            P.path(cr, [['m', -7, 7], ['q', 0, 19, 7, 7]]);
            P.fill(cr, GREEN);
            rr(cr, 0, 7.2, 15, 3.8, 1.8, GOLD);
            circle(cr, 0, 15.5, 3.2, C.fur);
        });
    }

    function drawElf(cr, pose) {
        const P = BuddyArt.Paint;
        const C = KIND_COLORS[5];
        ellipse(cr, -4.5, 2.5, 8, 4.5, C.boots);
        ellipse(cr, 5.5, 2.5, 8, 4.5, C.boots);
        P.polygon(cr, [[-10, 5], [-7, 20], [7, 20], [10, 5]]);
        P.fill(cr, GREEN);
        rr(cr, 0, 11, 17, 3.2, 1, DARK);
        rr(cr, 1.5, 11, 4.5, 4.2, 0.8, GOLD);
        ellipse(cr, 0, 19, 18, 6, RED);
        rotated(cr, 7, 15, pose.paw || 0, () => {
            ellipse(cr, 2, -1, 7.5, 4.5, GREEN);
            circle(cr, 5.5, -1, 2.6, RED);
        });
        rotated(cr, 0.5, 27, 0, () => {
            for (const sx of [-1, 1]) {
                P.polygon(cr, [[sx * 7, -1], [sx * 13.5, 3], [sx * 7, 3.5]]);
                P.fill(cr, C.skin);
            }
            ellipse(cr, 0, 0, 18, 16.5, C.skin);
            cheeks(cr, -2.8, 6.6, -2, 2.0);
            eyes(cr, -0.6, 5.0, 1.2, 1.4);
            cr.newPath();
            cr.moveTo(0, -2.8);
            P.quadTo(cr, 2.5, -5.2, 5, -2.8);
            P.stroke(cr, DARK, 1.3);
            // hat
            P.path(cr, [['m', -8, 6], ['q', -2, 18, -10, 19], ['q', 4, 15, 8, 6]]);
            P.fill(cr, GREEN);
            rr(cr, 0, 6.5, 17, 4, 2, RED);
            circle(cr, -10.5, 19, 2.7, GOLD);
        });
    }

    const KIND_DRAW = [drawPuppy, drawPenguin, drawReindeer, drawGingerbread, drawPolarBear, drawElf];

    /**
     * One buddy at the origin of the current transform (its feet), in body units, facing +x.
     */
    function draw(cr, kind, pose) {
        pose = pose || {};
        const P = BuddyArt.Paint;
        P.node(cr, 0, 0, pose.lean || 0, pose.squashX || 1, pose.squashY || 1, () => {
            cr.translate(0, pose.hop || 0);
            KIND_DRAW[kind](cr, pose);
        });
    }

    /**
     * The parachute (buddies.md §6.7): centred above the buddy's shoulders, in body units.
     * openK: 0 -> 1 pop-in progress. Returns nothing.
     */
    function drawParachute(cr, openK) {
        const P = BuddyArt.Paint;
        const scale = openK === undefined ? 1 : (openK < 0.583 ? 0.15 + (1.08 - 0.15) * (openK / 0.583) : 1.08 - 0.08 * ((openK - 0.583) / 0.417));
        P.node(cr, 0, 18, 0, scale, scale, () => {
            const redA = [0.88, 0.16, 0.22, 0.96];
            const cream = [0.98, 0.96, 0.92, 0.96];
            const gold = [0.98, 0.82, 0.30];
            // cords
            cr.setSourceRGBA(0.96, 0.96, 0.96, 0.72);
            cr.setLineWidth(1.0);
            for (const cx of [-19, -7.5, 7.5, 19]) {
                cr.moveTo(0, 0);
                cr.lineTo(cx, 20);
                cr.stroke();
            }
            // canopy
            cr.newPath();
            cr.moveTo(-22, 20);
            P.quadTo(cr, 0, 48, 22, 20);
            // scalloped bottom edge back to the left
            P.quadTo(cr, 16.5, 23, 11, 20);
            P.quadTo(cr, 5.5, 23, 0, 20);
            P.quadTo(cr, -5.5, 23, -11, 20);
            P.quadTo(cr, -16.5, 23, -22, 20);
            cr.closePath();
            cr.setSourceRGBA(redA[0], redA[1], redA[2], redA[3]);
            cr.fillPreserve();
            cr.setSourceRGB(gold[0], gold[1], gold[2]);
            cr.setLineWidth(1.2);
            cr.stroke();
            // cream stripe
            cr.newPath();
            cr.moveTo(-8.5, 20.5);
            P.quadTo(cr, 0, 47, 8.5, 20.5);
            cr.closePath();
            P.fill(cr, cream);
            // top gem
            circle(cr, 0, 35, 2.6, gold);
        });
    }

    /**
     * The snowball cannon (Appendix B) at the origin, facing +x, barrel up by aimAngle.
     * fuse: false once it has fired.
     */
    function drawCannon(cr, aimAngle, fuse) {
        const P = BuddyArt.Paint;
        // base and wheel
        circle(cr, -1, 7.5, 7.5, [0.44, 0.25, 0.12]);
        cr.newPath();
        cr.arc(-1, 7.5, 7.5, 0, 2 * Math.PI);
        cr.setSourceRGB(0.98, 0.80, 0.28);
        cr.setLineWidth(1.8);
        cr.stroke();
        circle(cr, -1, 7.5, 2.5, [0.98, 0.80, 0.28]);
        rotated(cr, 0, 11, aimAngle, () => {
            circle(cr, -6.5, 0, 3.4, [0.98, 0.80, 0.28]);
            rr(cr, 7, 0, 24, 11, 3.2, [0.84, 0.14, 0.18]);
            P.roundRect(cr, 7, 0, 24, 11, 3.2);
            P.stroke(cr, [0.98, 0.80, 0.28], 1.4);
            rr(cr, 19.5, 0, 5, 14, 2, [0.98, 0.80, 0.28]);
            if (fuse !== false)
                circle(cr, -3, 7, 2.2, [1.0, 0.92, 0.42]);
        });
    }

    /**
     * The mini prizes (makeMiniPrizeNode): 0 teddy, 1 candy cane, 2 star, 3 bell.
     * In body units at the origin.
     */
    function drawMiniPrize(cr, kind) {
        const P = BuddyArt.Paint;
        P.glow(cr, 0, 0, 12, [0.98, 0.80, 0.26], 0.34);
        if (kind === 0) {
            // teddy: body + head + ears + paws in warm brown
            const fur = [0.62, 0.42, 0.24];
            circle(cr, 0, -2, 5.2, fur);
            circle(cr, 0, 4.5, 3.6, fur);
            circle(cr, -2.8, 7.2, 1.4, fur);
            circle(cr, 2.8, 7.2, 1.4, fur);
            circle(cr, -4.6, -1, 1.5, fur);
            circle(cr, 4.6, -1, 1.5, fur);
            circle(cr, -2, -6.4, 1.6, fur);
            circle(cr, 2, -6.4, 1.6, fur);
            circle(cr, 0, 4, 1.5, [0.93, 0.82, 0.66]);
        } else if (kind === 1) {
            // candy cane: white with red stripes, hooked at the top
            cr.setLineCap(1);
            cr.newPath();
            cr.moveTo(0, -7);
            cr.lineTo(0, 3);
            cr.arc(2.6, 3, 2.6, Math.PI, 0.2 * Math.PI);
            cr.setSourceRGB(0.98, 0.98, 0.98);
            cr.setLineWidth(3.4);
            cr.stroke();
            cr.setLineWidth(1.4);
            cr.setSourceRGB(0.88, 0.16, 0.22);
            for (const y of [-5.5, -2.5, 0.5]) {
                cr.moveTo(-1.7, y - 0.8);
                cr.lineTo(1.7, y + 0.8);
                cr.stroke();
            }
        } else if (kind === 2) {
            // star
            cr.newPath();
            for (let i = 0; i < 10; i++) {
                const r = i % 2 === 0 ? 8 : 3.4;
                const a = -Math.PI / 2 + i * Math.PI / 5;
                const x = Math.cos(a) * r;
                const y = Math.sin(a) * r;
                if (i === 0)
                    cr.moveTo(x, y);
                else
                    cr.lineTo(x, y);
            }
            cr.closePath();
            P.fill(cr, [0.98, 0.84, 0.32]);
            cr.setSourceRGB(0.98, 0.95, 0.6);
            cr.setLineWidth(1);
            cr.stroke();
        } else {
            // bell
            cr.newPath();
            cr.moveTo(-5, -4);
            P.quadTo(cr, -5.5, 5, 0, 5.5);
            P.quadTo(cr, 5.5, 5, 5, -4);
            cr.closePath();
            P.fill(cr, [0.98, 0.80, 0.26]);
            circle(cr, 0, -5.5, 2, [0.88, 0.16, 0.22]);
            cr.newPath();
            cr.moveTo(-5, -4);
            cr.lineTo(5, -4);
            P.stroke(cr, [0.88, 0.16, 0.22], 1.4);
        }
    }

    return {
        draw: draw,
        drawParachute: drawParachute,
        drawCannon: drawCannon,
        drawMiniPrize: drawMiniPrize,
        KIND_COLORS: KIND_COLORS,
    };
})();
