// SnowTale — tests for the festive module (snowtale/festive.js + festiveart.js).
// gjs tests/test-festive.js
'use strict';
imports.searchPath.unshift(imports.gi.GLib.path_get_dirname(imports.system.programInvocationName) || '.');
const H = imports['scene-harness'];
const T = H.Mod.snowtale;
const real = H.load();
T.festiveart.FestiveArt.Paint = T.paint.Paint;
T.festive.Festive.Art = T.festiveart.FestiveArt;
T.particles.SnowParticles.Paint = T.paint.Paint;
T.snowballs.Snowballs.Paint = T.paint.Paint;
T.pile.SnowPile.Paint = T.paint.Paint;

function scene(opts) {
    return H.makeScene({Pile: real.Pile, Particles: real.Particles, Snowballs: real.Snowballs, Festive: real.Festive},
        Object.assign({width: 800, height: 600, seed: 7}, opts || {}));
}

function stepN(scene, n, dt) {
    for (let i = 0; i < n; i++)
        scene.step(dt || 1 / 60);
}

function snowyGround(scene, h) {
    for (let c = 0; c < scene.ground.n; c++) {
        scene.ground.h[c] = Math.min(h, scene.ground.caps[c]);
    }
    scene.ground._recount();
}

// ----- groundFullness --------------------------------------------------------------

H.test('groundFullness is the mean h/caps ratio of the visible capped columns', () => {
    const s = scene();
    H.eq(s.festive.groundFullness(), 0, 'empty ground is empty');
    for (let c = 0; c < s.ground.n; c++) {
        s.ground.h[c] = s.ground.caps[c] * 0.5;
    }
    s.ground._recount();
    H.near(s.festive.groundFullness(), 0.5, 1e-4, 'half full');
    for (let c = 0; c < s.ground.n; c++)
        s.ground.h[c] = s.ground.caps[c];
    s.ground._recount();
    H.near(s.festive.groundFullness(), 1.0, 1e-4, 'capped out is full');
    // occluded columns do not count
    for (let c = 0; c < s.ground.n; c++)
        s.ground.occ[c] = 1;
    H.eq(s.festive.groundFullness(), 0, 'no visible columns');
});

// ----- the plow sweep ----------------------------------------------------------------

H.test('a sweep wipes the ground snow in the plow path, poofs balls, counts a trip, resets', () => {
    const s = scene();
    snowyGround(s, 20);
    const before = s.ground.total;
    H.ok(before > 100, 'there is snow');
    // a resting snowball on the ground in the plow's path
    const ball = s.balls.toss(400, 40, 0, 0, 10, {});
    ball.falling = false;
    ball.pile = s.ground;
    ball.y = s.ground.topY + ball.r - 1.5;
    const tripsBefore = s.stats.plowTrips;
    H.ok(s.festive.sweep(true), 'the sweep started');
    H.ok(s.festive.isCleaning(), 'cleaning');
    H.eq(s.stats.plowTrips, tripsBefore + 1, 'one more plow trip');
    H.eq(s.festive.sweep(false), false, 'no second sweep while cleaning');
    stepN(s, 700);
    H.ok(!s.festive.isCleaning(), 'the sweep is over');
    H.eq(s.festive.sweepers.length, 0, 'the plows are gone');
    H.eq(s.ground.total, 0, 'the ground is wiped clean');
    H.eq(s.balls.count(), 0, 'the snowball was shattered by the plow');
});

H.test('a sweep with no snow anywhere starts no plow and counts no trip', () => {
    const s = scene();
    const tripsBefore = s.stats.plowTrips;
    s.festive.sweep(false);
    H.ok(!s.festive.isCleaning(), 'nothing to do');
    H.eq(s.stats.plowTrips, tripsBefore, 'no trip counted');
});

H.test('window-top snow is swept by a smaller plow that sheds snow over the edge', () => {
    const s = scene();
    s.syncWindows([{id: 'w', rect: {minX: 200, minY: 100, maxX: 600, maxY: 400}}]);
    const pile = s.windows[0].pile;
    for (let c = 0; c < pile.n; c++)
        pile.h[c] = Math.min(10, pile.caps[c]);
    pile._recount();
    const before = pile.total;
    H.ok(before > 10, 'snow on the ledge');
    s.festive.sweep(false);
    H.ok(s.festive.isCleaning(), 'a plow is out');
    H.eq(s.festive.sweepers.length, 1, 'only the ledge plow (the ground is bare)');
    H.near(s.festive.sweepers[0].scale, 0.65, 1e-9, 'window plows are scale 0.65');
    stepN(s, 700);
    H.ok(!s.festive.isCleaning(), 'done');
    H.eq(pile.total, 0, 'the ledge is wiped');
});

// ----- the reindeer flyby ----------------------------------------------------------------

H.test('a forced santa flyby crosses the scene in 9 s, drops gifts, plays the chime', () => {
    const s = scene({settings: {'sound-effects': true, jingle: true}});
    const sounds = [];
    s.onSound = name => sounds.push(name);
    H.ok(s.festive.fly(null, true, {leftToRight: true, withSanta: true, santaDropsGifts: true, santaFlightNumber: 1}),
        'the flyby started');
    H.ok(s.festive.hasReindeer(), 'reindeer in the sky');
    H.eq(sounds.join(','), 'santa', 'the santa chime played once');
    const r = s.festive.reindeer;
    H.eq(r.x, -210, 'starts off-screen left with the santa margin');
    // half way through the ease-in-out flight it is over the middle of the monitor
    stepN(s, 270);       // 4.5 s
    H.near(s.festive.reindeer.x, 400, 30, 'halfway across at t = 4.5');
    H.ok(s.festive.gifts.length > 0, 'santa dropped gifts');
    stepN(s, 270);       // 9 s total
    H.ok(!s.festive.hasReindeer(), 'gone after 9 s');
});

H.test('a non-forced flyby is refused while a sweep is running', () => {
    const s = scene();
    snowyGround(s, 20);
    s.festive.sweep(true);
    H.eq(s.festive.fly(true, false), false, 'no flight during a sweep');
    H.ok(!s.festive.hasReindeer(), 'no reindeer');
});

H.test('a deer-only flyby plays bells and uses the smaller margin', () => {
    const s = scene({settings: {'sound-effects': true, jingle: true}});
    const sounds = [];
    s.onSound = name => sounds.push(name);
    s.festive.fly(null, true, {leftToRight: false, withSanta: false, santaDropsGifts: false, santaFlightNumber: 0});
    H.eq(sounds.join(','), 'bells', 'bells for the deer');
    H.eq(s.festive.reindeer.x, s.width + 140, 'starts off-screen right with the deer margin');
    stepN(s, 300);
    // deer do not drop gifts
    H.eq(s.festive.gifts.length, 0, 'no gifts without santa');
});

// ----- gift physics ----------------------------------------------------------------

H.test('a dropped gift falls, bounces once at most, and rests on the snow surface', () => {
    const s = scene();
    snowyGround(s, 6);
    const g = s.festive._spawnGift({x: 400, y: 300, vx: 0, vy: 10, rotVel: 2, style: 0, waveID: 1});
    stepN(s, 300);
    H.eq(g.state, 'rest', 'the gift rests');
    H.ok(Math.abs(g.vy) < 1e-9 && Math.abs(g.rotVel) < 1e-9, 'at rest nothing moves');
    const c = s.ground.colAt(g.x);
    H.near(g.y, s.ground.surface(c) + g.halfH - 1, 2, 'rests at surface + halfH - 1');
    H.eq(g.restingPile, s.ground, 'on the ground');
});

H.test('a hard impact bounces the gift once with damped velocity', () => {
    const s = scene();
    const g = s.festive._spawnGift({x: 400, y: 500, vx: 0, vy: -300, rotVel: 3, style: 1, waveID: 1});
    let sawBounce = false;
    for (let i = 0; i < 300; i++) {
        s.step(1 / 60);
        if (g.bounced && g.state === 'fall')
            sawBounce = true;
    }
    H.ok(sawBounce, 'it bounced');
    H.eq(g.state, 'rest', 'then it rests');
});

H.test('a resting gift whose pile vanishes drops again; it fades away after 36 s', () => {
    const s = scene();
    s.syncWindows([{id: 'w', rect: {minX: 200, minY: 100, maxX: 600, maxY: 400}}]);
    const pile = s.windows[0].pile;
    const g = s.festive._spawnGift({x: 400, y: pile.topY + 30, vx: 0, vy: -10, rotVel: 0, style: 2, waveID: 1});
    stepN(s, 120);
    H.eq(g.state, 'rest', 'resting on the ledge');
    H.eq(g.restingPile, pile, 'on the window pile');
    // close the window: the pile vanishes and the gift falls again
    s.syncWindows([]);
    stepN(s, 5);
    H.eq(g.state, 'fall', 'falling again');
    // age it out
    stepN(s, 600);
    if (g.state === 'rest') {
        g.restAge = 35.9;
        stepN(s, 30);
        H.eq(g.state, 'dying', 'fading after 36 s');
        stepN(s, 60);
    }
    H.ok(s.festive.gifts.indexOf(g) < 0, 'gone in the end');
});

H.test('unwrapping a gift bursts hearts and returns its style', () => {
    const s = scene();
    const g = s.festive._spawnGift({x: 400, y: 60, vx: 0, vy: 0, rotVel: 0, style: 3, waveID: 1});
    g.state = 'rest';
    g.restingPile = s.ground;
    const res = s.festive.giftUnwrap(g, 400, 60);
    H.eq(res.style, 3, 'the style comes back for the prize');
    H.eq(g.state, 'dying', 'the box is unwrapping');
    H.ok(s.particles.bursts.length > 0, 'hearts burst out');
    stepN(s, 30);
    H.ok(s.festive.gifts.indexOf(g) < 0, 'removed');
});

// ----- christmas trees ----------------------------------------------------------------

H.test('placement 0 plants the two corner trees on the ground at frac 0.03/0.97, scale 0.84', () => {
    const s = scene();
    H.eq(s.festive.trees.length, 2, 'two trees');
    H.near(s.festive.trees[0].x, 800 * 0.03, 0.5, 'left corner');
    H.near(s.festive.trees[1].x, 800 * 0.97, 0.5, 'right corner');
    H.eq(s.festive.trees[0].y, 2, 'on the ground strip');
    H.near(s.festive.trees[0].baseScale, 0.84, 1e-9, 'corner scale');
});

H.test('placement 1 plants the bottom pair at margin min(92, 0.12w), scale 1.12', () => {
    const s = scene({settings: {'tree-placement': 1}});
    H.eq(s.festive.trees.length, 2, 'two trees');
    H.near(s.festive.trees[0].x, Math.min(92, 0.12 * 800), 0.5, 'left margin');
    H.near(s.festive.trees[1].x, 800 - Math.min(92, 0.12 * 800), 0.5, 'right margin');
    H.near(s.festive.trees[0].baseScale, 1.12, 1e-9, 'bottom scale');
    const s2 = scene({settings: {'tree-placement': 2}});
    H.eq(s2.festive.trees.length, 4, 'both sets in mode 2');
});

H.test('treeAt hits the tree box and nothing else; tapTree shakes and sheds clumps', () => {
    const s = scene();
    const tr = s.festive.trees[0];
    H.ok(s.festive.treeAt(tr.x, tr.y + 20), 'hit inside');
    H.eq(s.festive.treeAt(tr.x + 200, tr.y + 20), null, 'no hit far away');
    H.eq(s.festive.treeAt(tr.x, tr.y - 5), null, 'no hit below the base');
    const clumpsBefore = s.particles.count;
    s.festive.tapTree(tr);
    H.ok(tr.tapT0 >= 0, 'the shake is running');
    H.ok(s.particles.count > clumpsBefore, 'clumps came off the branches');
    H.eq(tr.tapCombo, 1, 'combo started');
});

H.test('the triple tap within 2.4 s fires the combo: a ring and 18 bursts', () => {
    const s = scene({settings: {'sound-effects': true, jingle: true}});
    const sounds = [];
    s.onSound = name => sounds.push(name);
    const tr = s.festive.trees[0];
    s.festive.tapTree(tr);
    stepN(s, 30);         // 0.5 s < 2.4 s window
    s.festive.tapTree(tr);
    stepN(s, 30);
    const burstsBefore = s.particles.bursts.length;
    s.festive.tapTree(tr);
    H.eq(tr.tapCombo, 0, 'combo consumed');
    H.ok(s.festive._fx.some(f => f.kind === 'ring'), 'the aurora ring appeared');
    H.ok(s.particles.bursts.length > burstsBefore, 'the gold bursts fired');
    H.eq(sounds.join(','), 'santa', 'the chime played (jingle on)');
});

H.test('addTree grows an extra tree from scale 0.1 toward 0.92; clearTrees removes all', () => {
    const s = scene();
    const before = s.festive.trees.length;
    H.ok(s.festive.addTree(), 'added');
    H.eq(s.festive.trees.length, before + 1, 'one more');
    const tr = s.festive.trees[s.festive.trees.length - 1];
    H.near(tr.currentScale, 0.1, 0.01, 'starts small');
    H.near(tr.targetScale, 0.92, 1e-9, 'grows toward 0.92');
    stepN(s, 120);        // 2 s of easing
    H.ok(tr.currentScale > 0.6, `well on its way (${tr.currentScale})`);
    s.festive.clearTrees();
    stepN(s, 60);
    H.eq(s.festive.trees.length, 0, 'all gone');
});

H.test('hanging gifts grows the tree; at 9 they dump off and it shrinks back', () => {
    const s = scene();
    const tr = s.festive.trees[0];
    const baseScale = tr.baseScale;
    const g = s.festive._spawnGift({x: tr.x, y: 100, vx: 0, vy: 0, rotVel: 0, style: 0, waveID: 5});
    H.ok(s.festive.canTreeAcceptGift(tr, 5), 'accepts the wave');
    s.festive.giftHangOnTree(g, tr);
    H.eq(tr.giftsHung.length, 1, 'one hung');
    H.near(tr.targetScale, baseScale * (1 + 0.14), 1e-6, 'grew 14%');
    H.ok(s.festive.gifts.indexOf(g) < 0, 'no longer a dropped gift');
    for (let i = 0; i < 3; i++) {
        H.ok(!s.festive.canTreeAcceptGift(tr, 5) || tr.hungInWave < 3, 'three per wave at most');
        const g2 = s.festive._spawnGift({x: tr.x, y: 100, vx: 0, vy: 0, rotVel: 0, style: 1, waveID: i === 2 ? 6 : 5});
        if (!s.festive.canTreeAcceptGift(g2 ? tr : tr, 5))
            break;
        s.festive.giftHangOnTree(g2, tr);
    }
    // fill it to 9
    while (tr.giftsHung.length < 9) {
        const gx = s.festive._spawnGift({x: tr.x, y: 100, vx: 0, vy: 0, rotVel: 0, style: 2, waveID: 7 + tr.giftsHung.length});
        s.festive.giftHangOnTree(gx, tr);
    }
    H.ok(!s.festive.canTreeAcceptGift(tr, 99), 'full at 9');
    stepN(s, 60);         // the 0.65 s dump delay passes
    H.eq(tr.giftsHung.length, 0, 'the gifts dropped off');
    H.near(tr.targetScale, baseScale, 1e-9, 'back to base scale');
    H.ok(s.festive.gifts.length >= 9, 'nine falling gifts');
});

// ----- shake it off ------------------------------------------------------------------

H.test('shakeItOff empties the ground and window piles and drops the balls', () => {
    const s = scene();
    snowyGround(s, 12);
    s.syncWindows([{id: 'w', rect: {minX: 200, minY: 100, maxX: 600, maxY: 400}}]);
    const pile = s.windows[0].pile;
    for (let c = 0; c < pile.n; c++)
        pile.h[c] = Math.min(8, pile.caps[c]);
    pile._recount();
    const ball = s.balls.toss(400, 40, 0, 0, 10, {});
    ball.falling = false;
    ball.pile = s.ground;
    H.ok(s.ground.total > 0 && pile.total > 0, 'snow everywhere');
    s.festive.shakeItOff();
    H.eq(s.ground.total, 0, 'ground empty');
    H.eq(pile.total, 0, 'ledge empty');
    H.ok(ball.falling, 'the ball dropped');
    H.ok(s.particles.count > 0, 'the snow flies as clumps');
});

// ----- snow burst --------------------------------------------------------------------

H.test('snowBurst calls flakes.burst(180)', () => {
    const s = scene();
    const calls = [];
    s.flakes = {count: 0, burst(n) { calls.push(n); }};
    s.festive.snowBurst();
    H.eq(calls.length, 1, 'one burst');
    H.eq(calls[0], 180, 'of 180 flakes');
});

// ----- buildRandomSnowman (scene.balls' job per the contract correction) --------------

H.test('buildRandomSnowman places a full snowman on the ground and counts it', () => {
    const s = scene();
    const before = s.stats.snowmenBuilt;
    s.balls.buildRandomSnowman();
    H.eq(s.stats.snowmenBuilt, before + 1, 'counted');
    H.eq(s.balls.snowmen().length, 1, 'a full snowman');
    const sm = s.balls.snowmen()[0];
    H.eq(sm.balls.length, 3, 'three tiers');
    H.near(sm.balls[0].r, 22, 1e-9, 'ground radii base 22');
});

// ----- the scheduler -----------------------------------------------------------------

function schedulerScene(opts) {
    const s = scene(opts);
    const sched = real.Festive.createScheduler({
        scenes: () => [s],
        settings: () => s.settings,
        log: () => {},
    });
    return {s, sched};
}

H.test('the scheduler launches a meteor on the scene after the 18 s countdown', () => {
    const {s, sched} = schedulerScene();
    for (let i = 0; i < 17.5 / 0.2; i++)
        sched.tick(0.2);
    H.eq(s.festive.meteor, null, 'no meteor yet');
    for (let i = 0; i < 6; i++)
        sched.tick(0.2);
    H.ok(s.festive.meteor, 'a meteor after 18 s of active time');
});

H.test('the scheduler sweeps when the ground is full, counting through the scenes', () => {
    const {s, sched} = schedulerScene();
    for (let c = 0; c < s.ground.n; c++)
        s.ground.h[c] = s.ground.caps[c];
    s.ground._recount();
    H.ok(s.festive.groundFullness() >= s.settings.cleanupThreshold, 'full enough');
    sched.tick(0.2);
    H.ok(!s.festive.isCleaning(), 'checks run at 1 Hz');
    for (let i = 0; i < 6; i++)
        sched.tick(0.2);
    H.ok(s.festive.isCleaning(), 'the sweep started');
});

H.test('the scheduler flies the reindeer after the interval, once across all scenes', () => {
    const {s, sched} = schedulerScene({settings: {'reindeer-interval': 60, 'sound-effects': true}});
    const sounds = [];
    s.onSound = name => sounds.push(name);
    for (let i = 0; i < 59 / 0.2; i++)
        sched.tick(0.2);
    H.ok(!s.festive.hasReindeer(), 'not yet');
    for (let i = 0; i < 10; i++)
        sched.tick(0.2);
    H.ok(s.festive.hasReindeer(), 'flying after 60 s');
    H.eq(sounds.length, 1, 'one chime for the flight');
});

H.test('no automatic flight while a scene is cleaning or one already flies', () => {
    // a scene that is always cleaning blocks every scheduled flight
    let flew = false;
    const cleaningScene = {
        paused: false, fullscreen: false, rand: () => 0.5,
        festive: {
            isCleaning: () => true, hasReindeer: () => false, groundFullness: () => 0,
            sweep: () => false, fly: () => { flew = true; return true; }, launchMeteor() {},
        },
    };
    const settings = T.cfg.SnowCfg.snapshotOf({'reindeer-interval': 60, 'auto-plow': false});
    const sched = real.Festive.createScheduler({
        scenes: () => [cleaningScene],
        settings: () => settings,
        log: () => {},
    });
    for (let i = 0; i < 65 / 0.2; i++)
        sched.tick(0.2);
    H.ok(!flew, 'no flight while cleaning');
    // the same with a reindeer already in the sky
    let flew2 = false;
    const flyingScene = {
        paused: false, fullscreen: false, rand: () => 0.5,
        festive: {
            isCleaning: () => false, hasReindeer: () => true, groundFullness: () => 0,
            sweep: () => false, fly: () => { flew2 = true; return true; }, launchMeteor() {},
        },
    };
    const sched2 = real.Festive.createScheduler({
        scenes: () => [flyingScene],
        settings: () => settings,
        log: () => {},
    });
    for (let i = 0; i < 65 / 0.2; i++)
        sched2.tick(0.2);
    H.ok(!flew2, 'no second flight while one is up');
});

H.test('fullscreen scenes are skipped by flights and sweeps but still get meteors', () => {
    const s2 = scene({settings: {'reindeer-interval': 60}, seed: 9});
    s2.setFullscreen(true);
    let meteors = 0;
    const orig = s2.festive.launchMeteor.bind(s2.festive);
    s2.festive.launchMeteor = l2r => { meteors++; orig(l2r); };
    const sched2 = real.Festive.createScheduler({
        scenes: () => [s2],
        settings: () => s2.settings,
        log: () => {},
    });
    for (let i = 0; i < 65 / 0.2; i++)
        sched2.tick(0.2);
    H.ok(!s2.festive.hasReindeer(), 'fullscreen scenes are skipped');
    H.ok(!s2.festive.isCleaning(), 'no sweep either');
    H.ok(meteors > 0, 'but meteors still appear over fullscreen');
});

// ----- robustness and fullscreen ---------------------------------------------------------

H.test('step never throws over 2000 frames with an active sweep and a flyby', () => {
    const s = scene();
    snowyGround(s, 20);
    s.syncWindows([{id: 'w', rect: {minX: 200, minY: 100, maxX: 600, maxY: 400}}]);
    const pile = s.windows[0].pile;
    for (let c = 0; c < pile.n; c++)
        pile.h[c] = Math.min(8, pile.caps[c]);
    pile._recount();
    s.festive.sweep(true);
    s.festive.fly(null, true, {leftToRight: true, withSanta: true, santaDropsGifts: true, santaFlightNumber: 3});
    s.festive.launchMeteor(true);
    s.festive.addTree();
    stepN(s, 2000);
    H.ok(true, 'survived 2000 frames');
});

H.test('fullscreen removes the reindeer, the falling gifts and the plows; trees hide', () => {
    const s = scene();
    snowyGround(s, 20);
    s.festive.sweep(true);
    s.festive.fly(null, true, {leftToRight: true, withSanta: true, santaDropsGifts: true, santaFlightNumber: 1});
    const g = s.festive._spawnGift({x: 400, y: 300, vx: 0, vy: -10, rotVel: 0, style: 0, waveID: 1});
    const gr = s.festive._spawnGift({x: 500, y: 60, vx: 0, vy: 0, rotVel: 0, style: 1, waveID: 1});
    gr.state = 'rest';
    gr.restingPile = s.ground;
    s.setFullscreen(true);
    H.ok(!s.festive.hasReindeer(), 'the sleigh is gone');
    H.ok(s.festive.gifts.indexOf(g) < 0, 'falling gifts removed');
    H.ok(gr.hidden, 'resting gifts hidden');
    H.ok(!s.festive.isCleaning(), 'the sweep is cancelled');
    H.ok(s.festive.trees.every(tr => tr.hidden), 'trees hidden');
    H.ok(s.ground.total > 0, 'the snow itself stays');
    s.setFullscreen(false);
    H.ok(!gr.hidden, 'resting gifts back');
    H.ok(s.festive.trees.every(tr => !tr.hidden), 'trees back');
});

// ----- input ----------------------------------------------------------------------------

H.test('pressing a tree grabs it; a short release is a tap, a long one re-parks it', () => {
    const s = scene();
    const tr = s.festive.trees[0];
    H.ok(s.press(tr.x, tr.y + 20), 'grabbed');
    H.eq(s.dragOwner, 'festive', 'festive owns the drag');
    // a tap: release within 8 pt
    s.release(tr.x + 2, tr.y + 22);
    H.ok(tr.tapCombo >= 1, 'tapped');
    H.ok(!tr.falling, 'a tap does not drop the tree');
    // a real drag across the scene: the tree falls and lands on the ground
    H.ok(s.press(tr.x, tr.y + 20), 'grabbed again');
    for (let i = 1; i <= 10; i++)
        s.drag(tr.x + i * 20, tr.y + 100);
    s.release(tr.x + 200, tr.y + 100);
    H.ok(tr.falling || tr.y < 100, 'dropped');
    stepN(s, 200);
    H.ok(!tr.falling, 'landed');
    H.eq(tr.y, 2, 'back on the ground');
});

H.test('pressing a gift unwraps it and owns the press', () => {
    const s = scene();
    const g = s.festive._spawnGift({x: 400, y: 60, vx: 0, vy: 0, rotVel: 0, style: 0, waveID: 1});
    g.state = 'rest';
    g.restingPile = s.ground;
    H.ok(s.press(400, 60), 'the press hit');
    H.eq(g.state, 'dying', 'unwrapped');
});

// ----- garlands --------------------------------------------------------------------------

H.test('the top garland spans the monitor top; window garlands appear on the top-8 wide windows', () => {
    const s = scene();
    H.ok(s.festive.topGarland, 'a top garland');
    H.eq(s.festive.topGarland.y, s.height, 'hanging from the top edge');
    H.ok(s.festive.topGarland.bulbs.length >= 8, 'plenty of bulbs');
    s.syncWindows([
        {id: 'a', rect: {minX: 100, minY: 100, maxX: 500, maxY: 400}},
        {id: 'narrow', rect: {minX: 520, minY: 100, maxX: 600, maxY: 300}},
    ]);
    H.ok(s.festive.windowGarlands.a, 'the wide window got one');
    H.ok(!s.festive.windowGarlands.narrow, 'the narrow window did not');
    H.eq(s.festive.windowGarlands.a.x, 100, 'attached at the window left');
    H.eq(s.festive.windowGarlands.a.y, 400, 'at its top edge');
});

H.test('garland bulbs twinkle: glow alpha oscillates with the twinkle setting', () => {
    const s = scene();
    const g = s.festive.topGarland.bulbs[0];
    const seen = new Set();
    for (let i = 0; i < 120; i++) {
        s.step(1 / 60);
        seen.add(Math.round(s.festive.topGarland.bulbs[0].glowA * 100));
    }
    H.ok(seen.size > 3, `the glow oscillates (${seen.size} distinct levels)`);
    H.ok(g.glowA >= 0.18 - 1e-9 && g.glowA <= 1, 'within the clamp');
});

// ----- meteor ---------------------------------------------------------------------------

H.test('the meteor crosses in 1.05 s leaving dust, then is gone', () => {
    const s = scene();
    s.festive.launchMeteor(true);
    const m = s.festive.meteor;
    H.ok(m.dx > 0, 'left to right');
    H.ok(m.dy < 0, 'falling');
    stepN(s, 30);          // 0.5 s
    H.ok(s.festive._fx.some(f => f.kind === 'mdust'), 'dust behind it');
    stepN(s, 40);          // past 1.05 s
    H.eq(s.festive.meteor, null, 'burned out');
});

// ----- drawing smoke --------------------------------------------------------------------

H.test('every draw method runs against the fake cairo context without throwing', () => {
    const s = scene();
    snowyGround(s, 15);
    s.syncWindows([{id: 'w', rect: {minX: 200, minY: 100, maxX: 600, maxY: 400}}]);
    const pile = s.windows[0].pile;
    for (let c = 0; c < pile.n; c++)
        pile.h[c] = Math.min(8, pile.caps[c]);
    pile._recount();
    s.festive.sweep(true);
    s.festive.fly(null, true, {leftToRight: true, withSanta: true, santaDropsGifts: true, santaFlightNumber: 1});
    s.festive.launchMeteor(false);
    s.festive._spawnGift({x: 400, y: 300, vx: 0, vy: -10, rotVel: 1, style: 0, waveID: 1});
    s.festive._spawnGift({x: 500, y: 60, vx: 0, vy: 0, rotVel: 0, style: 2, waveID: 1});
    stepN(s, 120);
    const cr = H.fakeCr();
    s.festive.drawNight(cr);
    s.festive.drawWindowGarlands(cr);
    s.festive.drawTrees(cr);
    s.festive.drawGifts(cr);
    s.festive.drawTop(cr);
    s.festive.drawPlows(cr);
    H.ok((cr.calls.fill || 0) > 50, `the scene draws (${cr.calls.fill} fills)`);
    // and the whole scene too, in one go
    const cr2 = H.fakeCr();
    s.draw(cr2);
    H.ok((cr2.calls.fill || 0) > 0, 'scene.draw works');
    // all four liveries
    const cr3 = H.fakeCr();
    for (let style = 0; style < 4; style++)
        T.festiveart.FestiveArt.drawPlow(cr3, {x: 100, y: 0, scale: 1, rot: 0, alpha: 1, style, waveW: 30, waveH: 12, t: 1.2, wheelPeriod: 0.45});
    H.ok((cr3.calls.fill || 0) > 20, 'all liveries draw');
    // deer-only team as well
    const cr4 = H.fakeCr();
    T.festiveart.FestiveArt.drawReindeer(cr4, {x: 400, y: 500, flip: -1, rigScale: 0.62, rigBobY: 2, rigRot: 0.02, withSanta: false, t: 3});
    H.ok((cr4.calls.fill || 0) > 10, 'the deer-only team draws');
});

H.finish('test-festive');
