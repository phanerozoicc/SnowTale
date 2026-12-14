// SnowTale — tests for snow clumps and bursts (snowtale/particles.js). gjs tests/test-particles.js
'use strict';
imports.searchPath.unshift(imports.gi.GLib.path_get_dirname(imports.system.programInvocationName) || '.');
const H = imports['scene-harness'];
const T = H.Mod.snowtale;
const real = H.load();
T.particles.SnowParticles.Paint = T.paint.Paint;

function scene(opts) {
    return H.makeScene({Pile: real.Pile, Particles: real.Particles}, Object.assign({width: 800, height: 600, seed: 7}, opts || {}));
}

function stepN(scene, n, dt) {
    for (let i = 0; i < n; i++)
        scene.step(dt || 1 / 60);
}

H.test('a clump falls with gravity and wind drag', () => {
    const s = scene();
    s.particles.spawnClump(400, 500, 100, 0, {discardOnLanding: true});
    const c = s.particles.clumps[0];
    s.step(1 / 60);
    H.near(c.vy, -900 / 60, 0.1, 'gravity');
    H.ok(c.vx < 100, 'horizontal drag');
    const x0 = c.x;
    stepN(s, 10);
    H.ok(c.x > x0, 'still moving right');
    H.ok(c.y < 490, 'falling');
});

H.test('a discard-on-landing clump vanishes at the snow surface', () => {
    const s = scene();
    s.ground.h[s.ground.colAt(400)] = 10;
    s.ground.total = 10;
    s.particles.spawnClump(400, 300, 0, -50, {discardOnLanding: true});
    stepN(s, 240);
    H.eq(s.particles.count, 0, 'gone');
    H.near(s.ground.total, 10, 0.01, 'nothing deposited');
});

H.test('a canSettle clump deposits 1.6 on a lower pile, never back on its own', () => {
    const s = scene();
    s.syncWindows([
        {id: 'w', rect: {minX: 200, minY: 100, maxX: 600, maxY: 400}},
    ]);
    const win = s.windows[0];
    H.ok(win.pile, 'window pile exists');
    // canSettle from the window's own pile: never lands back on it, ends on the ground
    s.particles.spawnClump(400, 430, 0, -10, {canSettle: true, settleBelowY: win.pile.topY, sourceID: win.id});
    stepN(s, 600);
    H.eq(s.particles.count, 0, 'landed');
    H.near(win.pile.total, 0, 0.01, 'not back on its own pile');
    H.ok(s.ground.total > 0, 'settled on the ground');
});

H.test('bursts age out after 0.48 s and fireworks after 0.65 s', () => {
    const s = scene();
    s.particles.spawnBurst(100, 100, true);
    H.eq(s.particles.bursts.length, 8, 'hearts burst has 8 particles');
    s.particles.spawnFirework(100, 100);
    H.eq(s.particles.fireworks.length, 18, 'firework has 18 sparks');
    stepN(s, 30);    // 0.5 s
    H.eq(s.particles.bursts.length, 0, 'burst over');
    H.ok(s.particles.fireworks.length > 0, 'firework still going');
    stepN(s, 12);    // 0.7 s
    H.eq(s.particles.fireworks.length, 0, 'firework over');
});

H.test('clumps do not land while ignoring (the first 0.35 s)', () => {
    const s = scene();
    s.particles.spawnClump(400, 6, 0, -400, {discardOnLanding: true});
    // passes through the ground surface while ignoring
    s.step(1 / 60);
    H.eq(s.particles.count, 1, 'still there');
    stepN(s, 30);
    H.eq(s.particles.count, 0, 'gone below the monitor');
});

H.test('drawing does not throw', () => {
    const s = scene();
    s.particles.spawnClump(400, 300, 0, 0, {});
    s.particles.spawnBurst(100, 100, true);
    s.particles.spawnFirework(200, 200);
    const cr = H.fakeCr();
    s.particles.drawClumps(cr);
    s.particles.drawBursts(cr);
    H.ok((cr.calls.fill || 0) > 0, 'clumps drawn');
});

H.finish('test-particles');
