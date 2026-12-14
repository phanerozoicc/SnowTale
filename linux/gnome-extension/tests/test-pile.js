// SnowTale — tests for the snow pile (snowtale/pile.js). gjs tests/test-pile.js
'use strict';
// The harness lives next to this file, wherever the cwd is.
imports.searchPath.unshift(imports.gi.GLib.path_get_dirname(imports.system.programInvocationName) || '.');
const H = imports['scene-harness'];
const T = H.Mod.snowtale;
const Pile = T.pile.SnowPile.Pile;
T.pile.SnowPile.Paint = T.paint.Paint;

function make(width, maxH) {
    return new Pile(0, 0, width || 300, maxH === undefined ? 24 : maxH, {});
}

H.test('caps taper to zero at the ends and reach full depth 2.2 x maxH in', () => {
    const p = make(300, 24);
    H.eq(p.n, 100, 'columns');
    H.ok(p.caps[0] < 8 && p.caps[0] > 0, 'first column is small but nonzero');
    const middle = p.caps[50];
    H.near(middle, 24, 0.01, 'middle cap');
    // full depth at 52.8 pt (column 17.6) from the edge
    H.near(p.caps[20], 24, 0.5, 'cap at 60 pt in');
    H.ok(p.caps[3] < 12, 'cap at 12 pt in is less than half');
});

H.test('add deposits with the footprint and respects the caps', () => {
    const p = make(300, 24);
    p.add(50, 1);
    H.near(p.h[50], 1, 1e-6, 'centre weight');
    H.near(p.h[49], 0.75, 1e-6, 'neighbour weight');
    H.near(p.h[47], 0.2, 1e-6, 'edge weight');
    H.near(p.h[46], 0, 1e-9, 'outside the footprint');
    H.near(p.total, 3.8, 1e-6, 'height-sum');
    // capped
    for (let i = 0; i < 200; i++)
        p.add(50, 1);
    H.ok(p.h[50] <= p.caps[50] + 1e-6, 'cap holds');
});

H.test('occlusion zeroes the column and uncovering does not bring it back', () => {
    const p = make(300, 24);
    p.add(50, 4);
    const before = p.h[50];
    H.ok(before > 0);
    const changed = p.occlude([{minX: p.colX(50) - 1, minY: -10, maxX: p.colX(50) + 1, maxY: 10}], 1);
    H.ok(changed, 'changed');
    H.eq(p.occ[50], 1, 'hidden');
    H.eq(p.h[50], 0, 'snow gone');
    p.occlude([], 1);
    H.eq(p.occ[50], 0, 'visible again');
    H.eq(p.h[50], 0, 'snow stays gone');
});

H.test('relax moves (|d| - 1) x 0.3 from the higher column', () => {
    // Two columns: no cascade from other pairs (relax is a single left-to-right pass).
    const p = new Pile(0, 0, 6, 24, {});
    for (let c = 0; c < p.n; c++)
        p.caps[c] = 24;
    p.h[0] = 10;
    p.h[1] = 2;
    p.total = 12;
    p.relax();
    // d = 8, m = (8 - 1) x 0.3 = 2.1; the move is not flow-limited, columns clamp to [0, caps]
    H.near(p.h[0], 10 - 2.1, 1e-4);
    H.near(p.h[1], 2 + 2.1, 1e-4);
});

H.test('release yields one clump per 3.5 pt scaled by the budget', () => {
    const p = make(90, 24);
    for (let c = 0; c < p.n; c++) {
        p.h[c] = 7;
        p.occ[c] = 0;
    }
    p._recount();
    // total = 30 columns x 7 = 210 -> 60 clumps at full budget
    const full = p.release({x: 0, y: 0}, 900, () => 0.5);
    H.eq(full.length, 60, 'one per 3.5 pt');
    const half = p.release({x: 0, y: 0}, 30, () => 0.5);
    H.eq(half.length, 30, 'budget scales');
    // the pile is not cleared by release
    H.ok(p.total > 0, 'release does not clear');
    for (const c of full) {
        H.ok(c.x >= -2 && c.x <= 92, 'x within the strip');
        H.ok(c.y >= 0 && c.y <= 7, 'y within the column');
    }
});

H.test('setMaxH clamps the snow and resets the caps', () => {
    const p = make(300, 24);
    for (let i = 0; i < 60; i++)
        p.add(50, 1);
    const before = p.h[50];
    p.setMaxH(10);
    H.near(p.caps[50], 10, 0.01, 'new cap');
    H.ok(p.h[50] <= 10 + 1e-6, 'snow clamped');
    H.ok(before > p.h[50], 'snow was clamped');
});

H.test('ground mounds: caps grow where the snow reaches them', () => {
    const p = new Pile(0, 0, 300, 24, {allowMoundGrowth: true});
    for (let i = 0; i < 400; i++)
        p.add(50, 1);
    H.ok(p.caps[50] > 24, `cap grew (${p.caps[50]})`);
    H.ok(p.caps[50] <= 24 * 2.31, 'within the mound ceiling');
    const plain = make(300, 24);
    for (let i = 0; i < 400; i++)
        plain.add(50, 1);
    H.near(plain.caps[50], 24, 0.01, 'window piles do not mound');
});

H.test('drawing does not throw and draws when there is snow', () => {
    const cr = H.fakeCr();
    const p = make(300, 24);
    p.draw(cr);
    H.eq(cr.calls.fill || 0, 0, 'empty pile draws nothing');
    p.add(50, 4);
    p.draw(cr);
    H.ok((cr.calls.fill || 0) >= 2, 'shade and body filled');
});

H.finish('test-pile');
