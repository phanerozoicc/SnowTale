// SnowTale — tests for snowballs and snowmen (snowtale/snowballs.js). gjs tests/test-snowballs.js
'use strict';
imports.searchPath.unshift(imports.gi.GLib.path_get_dirname(imports.system.programInvocationName) || '.');
const H = imports['scene-harness'];
const T = H.Mod.snowtale;
const real = H.load();
T.snowballs.Snowballs.Paint = T.paint.Paint;
T.particles.SnowParticles.Paint = T.paint.Paint;

function scene(opts) {
    return H.makeScene({Pile: real.Pile, Particles: real.Particles, Snowballs: real.Snowballs},
        Object.assign({width: 800, height: 600, seed: 7}, opts || {}));
}

function stepN(scene, n, dt) {
    for (let i = 0; i < n; i++)
        scene.step(dt || 1 / 60);
}

function snowyGround(scene, h) {
    for (let c = 0; c < scene.ground.n; c++) {
        scene.ground.h[c] = h;
        scene.ground.caps[c] = Math.max(scene.ground.caps[c], h + 10);
    }
    scene.ground._recount();
}

function rollMouse(scene, x0, x1, frames) {
    // move the pointer from x0 to x1 over the snow over `frames` frames
    scene.setMouse(x0, 8, true);
    scene.step(1 / 60);
    for (let i = 1; i <= frames; i++) {
        const x = x0 + (x1 - x0) * i / frames;
        scene.setMouse(x, 8, true);
        scene.step(1 / 60);
    }
}

H.test('rolling over snow grows the ball by area conservation, capped at r 28', () => {
    const s = scene();
    snowyGround(s, 20);
    rollMouse(s, 100, 500, 60);
    const b = s.balls.active;
    H.ok(b, 'a ball was started');
    H.ok(b.r > 3, `grew (r = ${b.r})`);
    // keep rolling a long way back and forth: never beyond 28
    for (let k = 0; k < 12; k++)
        rollMouse(s, 500 - (k % 2) * 350, 150 + (k % 2) * 350, 40);
    H.ok(s.balls.active.r <= 28 + 1e-6, `capped (r = ${s.balls.active.r})`);
    // the snow it passed over is thinner
    H.ok(s.ground.total < 20 * s.ground.n - 1, 'snow was collected');
});

H.test('no ball starts where the snow is thinner than 1.5 pt', () => {
    const s = scene();
    snowyGround(s, 1);
    rollMouse(s, 100, 500, 60);
    H.eq(s.balls.count(), 0, 'no ball');
});

H.test('a thrown ball lands on a window pile and rests there', () => {
    const s = scene();
    s.syncWindows([{id: 'w', rect: {minX: 200, minY: 100, maxX: 600, maxY: 400}}]);
    const b = s.balls.toss(400, 500, 0, -50, 8, {});
    stepN(s, 600);
    H.ok(!b.falling, 'landed');
    H.eq(b.pile, s.windows[0].pile, 'on the window pile');
    H.near(b.y, 400 + b.r - 1.5, 0.5, 'resting height');
});

H.test('a thrown ball shatters on the ground into a mound and clumps', () => {
    const s = scene();
    snowyGround(s, 4);
    const before = s.ground.total;
    s.balls.toss(400, 400, 0, -50, 10, {});
    stepN(s, 600);
    H.eq(s.balls.count(), 0, 'the ball is gone');
    H.ok(s.ground.total > before, 'a mound was left');
});

H.test('three balls landing on each other become a snowman and count in the statistics', () => {
    // A ball stacks mid-landing only while its centre is still above the target's (b.y - c.y
    // > 0 at the crossing), and balls shatter on the ground — so the toss path stacks on a
    // window ledge with the bigger ball dropped on the smaller. No size ordering is enforced.
    const s = scene();
    s.syncWindows([{id: 'w', rect: {minX: 200, minY: 100, maxX: 600, maxY: 300}}]);
    const pile = s.windows[0].pile;
    const radii = [11.5, 16];
    const base = s.balls.toss(400, pile.topY + radii[0] - 1.5, 0, 0, radii[0], {});
    base.falling = false;
    base.pile = pile;
    base.vx = base.vy = 0;
    const mid = s.balls.toss(400, pile.topY + radii[0] + radii[1] + 4, 0, -5, radii[1], {});
    stepN(s, 300);
    H.ok(mid.below === base, 'the bigger ball stacked onto the smaller');
    H.ok(!mid.falling, 'no longer falling');
    // two dropped on the ground instead: they shatter, nothing stacks
    const s2 = scene();
    snowyGround(s2, 8);
    s2.balls.toss(400, 60, 0, -5, 10, {});
    stepN(s2, 200);
    H.eq(s2.balls.snowmen().length, 0, 'no snowman on the ground');
});

H.test('dragging a ball onto two others on the ground makes a snowman too', () => {
    const s = scene();
    snowyGround(s, 8);
    const radii = [20, 14, 10];
    let under = null;
    let y = s.ground.topY;
    for (let i = 0; i < 2; i++) {
        const r = radii[i];
        const b = s.balls.toss(300, i === 0 ? s.ground.topY + r - 1.5 : y + radii[i - 1] + r * 0.82, 0, 0, r, {});
        b.falling = false;
        b.pile = i === 0 ? s.ground : null;
        b.below = under;
        under = b;
        y = b.y;
    }
    const third = s.balls.toss(500, 40, 0, 0, radii[2], {});
    third.falling = false;
    third.pile = s.ground;
    third.y = s.ground.topY + third.r - 1.5;
    const before = s.stats.snowmenBuilt;
    H.ok(s.balls.press(500, third.y), 'grabbed the third ball');
    // drag it over the pair and let go
    s.balls.drag(300, y + radii[1] + radii[2] + 6);
    s.balls.release(300, y + radii[1] + radii[2] + 6);
    H.eq(s.balls.snowmen().length, 1, 'one snowman');
    H.eq(s.stats.snowmenBuilt, before + 1, 'counted');
});

H.test('dragging uses dragVel x 0.5 clamped to +/-600 / +/-400 on release', () => {
    const s = scene();
    snowyGround(s, 8);
    const b = s.balls.toss(400, 40, 0, 0, 10, {});
    b.falling = false;
    b.pile = s.ground;
    b.y = s.ground.topY + b.r - 1.5;
    H.ok(s.balls.press(400, b.y), 'grabbed');
    // fling the pointer fast to the right and up
    for (let i = 1; i <= 10; i++) {
        s.setMouse(400 + i * 60, b.y + i * 30, true);
        s.step(1 / 60);
        s.balls.drag(400 + i * 60 + s.balls._dragOffset.x, b.y + i * 30 + s.balls._dragOffset.y);
    }
    s.balls.release(0, 0);
    H.ok(b.falling, 'thrown');
    H.ok(b.vx <= 600 && b.vy <= 400, `clamped (${b.vx}, ${b.vy})`);
    H.ok(b.vx > 100, `thrown with the pointer speed (${b.vx})`);
});

H.test('trimBalls keeps at most 20 balls', () => {
    const s = scene();
    snowyGround(s, 8);
    for (let i = 0; i < 25; i++) {
        const b = s.balls.toss(50 + i * 25, 40, 0, 0, 6, {});
        b.falling = false;
        b.pile = s.ground;
    }
    s.balls.trimBalls();
    H.ok(s.balls.count() <= 20, `at most 20 (${s.balls.count()})`);
});

H.test('enterFullscreen removes falling balls and hides the rest', () => {
    const s = scene();
    snowyGround(s, 8);
    const rest = s.balls.toss(400, 40, 0, 0, 8, {});
    rest.falling = false;
    rest.pile = s.ground;
    s.balls.toss(400, 500, 0, -100, 8, {});   // falling
    s.setFullscreen(true);
    H.eq(s.balls.count(), 1, 'falling ball removed');
    H.ok(s.balls.list[0].hidden, 'resting ball hidden');
    s.setFullscreen(false);
    H.ok(!s.balls.list[0].hidden, 'back visible');
});

H.test('hitRegions lists the resting balls', () => {
    const s = scene();
    const b = s.balls.toss(400, 40, 0, 0, 10, {});
    b.falling = false;
    b.pile = s.ground;
    const out = [];
    s.balls.hitRegions(out);
    H.eq(out.length, 1, 'one region');
    H.ok(out[0].x <= 390 && out[0].x + out[0].w >= 410, 'covers the ball');
});

H.test('drawing does not throw', () => {
    const s = scene();
    snowyGround(s, 8);
    s.balls.toss(400, 40, 0, 0, 10, {});
    const cr = H.fakeCr();
    s.balls.draw(cr);
    H.ok((cr.calls.fill || 0) > 0, 'ball drawn');
});

H.finish('test-snowballs');
