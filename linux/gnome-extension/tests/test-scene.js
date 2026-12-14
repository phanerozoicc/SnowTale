// SnowTale — tests for the scene core (snowtale/scene.js): window lifecycle, occlusion,
// flake landing, fullscreen. gjs tests/test-scene.js
'use strict';
imports.searchPath.unshift(imports.gi.GLib.path_get_dirname(imports.system.programInvocationName) || '.');
const H = imports['scene-harness'];
const T = H.Mod.snowtale;
const real = H.load();
T.particles.SnowParticles.Paint = T.paint.Paint;
T.snowballs.Snowballs.Paint = T.paint.Paint;

function scene(opts) {
    return H.makeScene({Pile: real.Pile, Particles: real.Particles, Snowballs: real.Snowballs},
        Object.assign({width: 800, height: 600, seed: 7}, opts || {}));
}

function stepN(scene, n, dt) {
    for (let i = 0; i < n; i++)
        scene.step(dt || 1 / 60);
}

function snowyGround(s, depth) {
    for (let c = 0; c < s.ground.n; c++) {
        s.ground.h[c] = depth;
        s.ground.caps[c] = Math.max(s.ground.caps[c], depth + 4);
    }
    s.ground._recount();
}

H.test('a window gets a pile, its snow follows the drag and is thrown off', () => {
    const s = scene();
    s.syncWindows([{id: 'w', rect: {minX: 200, minY: 100, maxX: 600, maxY: 300}}]);
    const pile = s.windows[0].pile;
    H.ok(pile, 'pile exists');
    H.near(pile.topY, 300, 0.01, 'at the window top edge');
    H.near(pile.minX, 200 + 6.5, 0.01, 'inset 6.5');
    H.near(pile.width, 400 - 13, 0.01, 'width minus insets');
    // accumulate, then drag fast to the right
    pile.h[pile.colAt(400)] = 5;
    pile.total = 5;
    const before = pile.total;
    // two syncs 1/30 s apart: the window moves 60 px right => vx 1800
    s.dt = 1 / 30;
    s.syncWindows([{id: 'w', rect: {minX: 260, minY: 100, maxX: 660, maxY: 300}}]);
    H.ok(pile.total < before, 'snow thrown off');
    H.ok(s.particles.count > 0, 'clumps flying');
    H.near(pile.minX, 260 + 6.5, 0.01, 'pile followed');
});

H.test('resizing a window drops the snow and starts a new pile', () => {
    const s = scene();
    s.syncWindows([{id: 'w', rect: {minX: 200, minY: 100, maxX: 600, maxY: 300}}]);
    const pile = s.windows[0].pile;
    pile.h[pile.colAt(400)] = 5;
    pile.total = 5;
    s.syncWindows([{id: 'w', rect: {minX: 200, minY: 100, maxX: 640, maxY: 300}}]);
    H.ok(s.windows[0].pile !== pile, 'new pile');
    H.near(s.windows[0].pile.total, 0, 0.01, 'empty');
});

H.test('closing a window releases its snow as clumps', () => {
    const s = scene();
    s.syncWindows([{id: 'w', rect: {minX: 200, minY: 100, maxX: 600, maxY: 300}}]);
    const pile = s.windows[0].pile;
    pile.h[pile.colAt(400)] = 5;
    pile.total = 5;
    s.syncWindows([]);
    H.eq(s.windows.length, 0, 'gone');
    H.ok(s.particles.count > 0, 'clumps released');
});

H.test('small windows and backdrops get no pile', () => {
    const s = scene();
    s.syncWindows([
        {id: 'tiny', rect: {minX: 0, minY: 0, maxX: 60, maxY: 30}},
        {id: 'backdrop', rect: {minX: 0, minY: 0, maxX: 800, maxY: 600}},
    ]);
    for (const w of s.windows)
        H.ok(!w.pile, w.id + ' has no pile');
});

H.test('occlusion: a window above another hides its snow silently', () => {
    const s = scene();
    // bottom window first in time; cover comes above it (first in the array = topmost)
    s.syncWindows([
        {id: 'under', rect: {minX: 200, minY: 100, maxX: 600, maxY: 300}},
    ]);
    const pile = s.windows[0].pile;
    pile.h[pile.colAt(400)] = 5;
    pile.total = 5;
    // a covering window appears over the right half of the ledge
    s.syncWindows([
        {id: 'cover', rect: {minX: 350, minY: 260, maxX: 700, maxY: 500}},
        {id: 'under', rect: {minX: 200, minY: 100, maxX: 600, maxY: 300}},
    ]);
    const under = s.windows[1];
    H.ok(under.pile === pile, 'pile survives');
    H.ok(pile.occ[pile.colAt(400)] === 1, 'column occluded');
    H.near(pile.total, 0, 0.01, 'snow silently gone');
    // uncovering does not bring it back
    s.syncWindows([
        {id: 'under', rect: {minX: 200, minY: 100, maxX: 600, maxY: 300}},
    ]);
    H.ok(pile.occ[pile.colAt(400)] === 0, 'no longer occluded');
    H.near(pile.total, 0, 0.01, 'snow stays gone');
});

H.test('snowSurface finds window piles above the ground', () => {
    const s = scene();
    snowyGround(s, 8);
    s.syncWindows([{id: 'w', rect: {minX: 200, minY: 100, maxX: 600, maxY: 300}}]);
    const pile = s.windows[0].pile;
    pile.h[pile.colAt(400)] = 4;
    pile.total = 4;
    // crossing the window snow surface first
    const hit = s.snowSurface(400, 320, 290);
    H.ok(hit && hit.pile === pile, 'window pile hit');
    H.near(hit.y, 304, 0.01);
    // passing beside the window reaches the ground
    const hit2 = s.snowSurface(700, 320, -1);
    H.ok(hit2 && hit2.pile === s.ground, 'ground hit');
});

H.test('fullscreen hides the piles and drops the snow; leaving it stays empty', () => {
    const s = scene();
    s.syncWindows([{id: 'w', rect: {minX: 200, minY: 100, maxX: 600, maxY: 300}}]);
    const pile = s.windows[0].pile;
    pile.h[pile.colAt(400)] = 5;
    pile.total = 5;
    snowyGround(s, 8);
    s.setFullscreen(true);
    H.ok(!s.windows[0] || !s.windows[0].pile, 'window piles removed');
    H.ok(s.ground.total > 0, 'ground heights kept (only hidden)');
    H.ok(!s.ground.allowMoundGrowth, 'mounds paused');
    s.setFullscreen(false);
    H.ok(!s.fullscreen, 'back to normal');
    H.ok(s.ground.allowMoundGrowth, 'mounds resume');
});

H.test('flakes land on piles through the landTest hook', () => {
    const s = scene();
    H.makeFlakes(s, 80);
    snowyGround(s, 10);
    stepN(s, 600);
    H.ok(s.stats.flakesToday > 0, 'landed flakes counted');
    H.ok(s.ground.total > 0, 'ground snow grows');
});

H.test('piles(): window piles front-to-back, then the ground', () => {
    const s = scene();
    s.syncWindows([
        {id: 'top', rect: {minX: 200, minY: 100, maxX: 600, maxY: 400}},
        {id: 'under', rect: {minX: 250, minY: 50, maxX: 550, maxY: 250}},
    ]);
    const piles = s.piles();
    H.eq(piles[piles.length - 1], s.ground, 'ground last');
    H.eq(piles.length, 3, 'two ledges plus ground');
    H.eq(piles[0], s.windows[0].pile, 'topmost window first');
});

H.test('landingSurface: base line for balls and buddies, snow surface for flakes and gifts', () => {
    const s = scene();
    snowyGround(s, 8);
    s.syncWindows([{id: 'w', rect: {minX: 200, minY: 100, maxX: 600, maxY: 300}}]);
    // balls/buddies probe the base line, window piles win over the ground
    const hit = s.landingSurface(400, 320, 290);
    H.ok(hit && hit.pile === s.windows[0].pile, 'window pile');
    H.near(hit.y, 300, 0.01, 'at its base line');
    const hit2 = s.landingSurface(700, 320, -1);
    H.ok(hit2 && hit2.pile === s.ground, 'ground');
    H.near(hit2.y, 0, 0.01, 'at the ground base line, not through deep snow but below it');
    // flakes/gifts probe the snow surface: 8 deep on the ground catches at 8
    const sh = s.snowSurface(700, 320, -1);
    H.ok(sh && sh.pile === s.ground, 'ground snow');
    H.near(sh.y, 8, 0.01, 'at the snow surface');
    // a bare window pile's surface IS its base line
    const sh2 = s.snowSurface(400, 320, 290);
    H.ok(sh2 && sh2.pile === s.windows[0].pile, 'window pile snow probe');
    H.near(sh2.y, 300, 0.01);
});

H.test('scene survives 1000 frames with windows, snow and a seed', () => {
    const s = scene();
    H.makeFlakes(s, 120);
    s.syncWindows([
        {id: 'a', rect: {minX: 100, minY: 200, maxX: 500, maxY: 450}},
        {id: 'b', rect: {minX: 300, minY: 80, maxX: 700, maxY: 300}},
    ]);
    snowyGround(s, 12);
    stepN(s, 1000);
    H.ok(s.t > 16, 'time passed');
});

H.finish('test-scene');
