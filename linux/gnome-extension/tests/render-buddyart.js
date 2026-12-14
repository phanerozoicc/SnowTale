// Renders the buddy art to /tmp/buddyart.png for a visual check. gjs tests/render-buddyart.js
'use strict';
imports.searchPath.unshift(imports.gi.GLib.path_get_dirname(imports.system.programInvocationName) || '.');
const H = imports['scene-harness'];
const T = H.Mod.snowtale;
T.buddyart.BuddyArt.Paint = T.paint.Paint;
const cairo = imports.cairo;
const Art = T.buddyart.BuddyArt;

const SCALE = 3;
const W = 6 * 120 + 40;
const Hh = 160;
const surface = new cairo.ImageSurface(cairo.Format.ARGB32, W * SCALE, Hh * SCALE);
const cr = new cairo.Context(surface);
// white backdrop for the check
cr.setSourceRGB(0.2, 0.25, 0.35);
cr.paint();
cr.scale(SCALE, SCALE);
// scene coords: y up, origin bottom-left
cr.translate(0, Hh);
cr.scale(1, -1);
const P = T.paint.Paint;
for (let kind = 0; kind < 6; kind++) {
    cr.save();
    cr.translate(60 + kind * 120, 30);
    cr.scale(1.24, 1.24);
    Art.draw(cr, kind, {paw: -0.5, tail: 0.4, wing: 0.3});
    cr.restore();
}
// parachute over the first buddy
cr.save();
cr.translate(60, 66);
cr.scale(1.24, 1.24);
Art.drawParachute(cr, 1);
cr.restore();
// cannon + prizes in the back row
cr.save();
cr.translate(60, 130);
Art.drawCannon(cr, 0.5, true);
cr.restore();
for (let k = 0; k < 4; k++) {
    cr.save();
    cr.translate(160 + k * 70, 125);
    Art.drawMiniPrize(cr, k);
    cr.restore();
}
surface.writeToPNG('/tmp/buddyart.png');
print('written /tmp/buddyart.png');
