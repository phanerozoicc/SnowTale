// SnowTale — tests for the christmas buddies (snowtale/buddies.js). gjs tests/test-buddies.js
'use strict';
imports.searchPath.unshift(imports.gi.GLib.path_get_dirname(imports.system.programInvocationName) || '.');
const H = imports['scene-harness'];
const T = H.Mod.snowtale;
const real = H.load();
T.particles.SnowParticles.Paint = T.paint.Paint;
T.snowballs.Snowballs.Paint = T.paint.Paint;
if (T.buddyart && T.buddyart.BuddyArt) {
    T.buddyart.BuddyArt.Paint = T.paint.Paint;
    T.buddies.Buddies.Art = T.buddyart.BuddyArt;
}
const Buddies = T.buddies.Buddies;
const SnowCfg = T.cfg.SnowCfg;

function scene(opts) {
    opts = opts || {};
    return H.makeScene({Pile: real.Pile, Particles: real.Particles, Snowballs: real.Snowballs, Buddies: real.Buddies}, opts);
}

function stepN(sc, n, dt) {
    dt = dt || 1 / 60;
    for (let i = 0; i < n; i++)
        sc.step(dt);
}

function coordinator(scenes, settingsValues, rand) {
    const snapshot = SnowCfg.snapshotOf(settingsValues || {});
    const K = Buddies.createCoordinator({
        settings: () => snapshot,
        log: () => {},
        rand,
    });
    K.setScenes(scenes);
    return K;
}

// ---------------------------------------------------------------------------

H.test('spawnSingleBuddy creates a buddy of the right kind walking on the ground strip', () => {
    const sc = scene({seed: 7, width: 800, height: 600});
    const b = sc.buddies.spawnSingleBuddy(3, 0, false);
    H.eq(b.kind, 3, 'kind');
    H.eq(b.action, 'stroll', 'a fresh buddy strolls');
    H.eq(b.y, 0, 'feet on the ground strip');
    H.ok(b.x >= 40 && b.x <= 800 - 40, 'inside the strip');
    H.eq(sc.buddies.countOfKind(3), 1, 'countOfKind 1');
    H.eq(sc.buddies.countOfKind(0), 0, 'other kinds 0');
    // a dock lover (puppy) spawns in the middle band x in [0.24W, 0.76W], on the ground
    const p = sc.buddies.spawnSingleBuddy(0, 0, false);
    H.eq(p.y, 0, 'puppy on the ground too (no Dock on Linux)');
    H.ok(p.x >= 0.24 * 800 - 1 && p.x <= 0.76 * 800 + 1, 'puppy in the middle band');
    H.eq(sc.buddies.countOfKind(0), 1);
});

H.test('a buddy walks, turns at the strip edges and never leaves [minX, maxX]', () => {
    const sc = scene({seed: 11, width: 800, height: 600});
    const b = sc.buddies.spawnSingleBuddy(2, 0, false);
    const x0 = b.x;
    let sawMove = false;
    let touchedEdge = false;
    let dirs = {};
    for (let i = 0; i < 60 * 40; i++) {
        sc.step(1 / 60);
        if (b.falling || b.dying)
            continue;
        if (b.x !== x0)
            sawMove = true;
        dirs[b.dir] = true;
        if (!b.windowPile) {
            H.ok(b.x >= 40 - 0.01 && b.x <= 800 - 40 + 0.01, `x in strip, got ${b.x}`);
        }
        if (b.x <= 40.6 || b.x >= 800 - 40.6)
            touchedEdge = true;
    }
    H.ok(sawMove, 'the buddy moves');
    H.ok(touchedEdge, 'reaches a strip edge');
    H.ok(dirs[-1] && dirs[1], 'turned around at least once');
});

H.test('settleCrew with default counts places one of each kind, split by area (largest remainder)', () => {
    const big = scene({seed: 3, width: 1920, height: 1080, index: 0});
    const small = scene({seed: 4, width: 640, height: 480, index: 1});
    big.frame = {x: 0, y: 0, width: 1920, height: 1080};
    small.frame = {x: 1920, y: 0, width: 640, height: 480};
    const K = coordinator([big, small]);
    K.settleCrew('test');
    // quotas per kind: 1 x 0.871 / 1 x 0.129 -> floor 0/0, leftover to the larger remainder
    // (the big display): all six kinds land on the big monitor.
    let totalBig = 0;
    let totalSmall = 0;
    for (let kind = 0; kind < 6; kind++) {
        H.eq(big.buddies.countOfKind(kind) + small.buddies.countOfKind(kind), 1, `one of kind ${kind}`);
        totalBig += big.buddies.countOfKind(kind);
        totalSmall += small.buddies.countOfKind(kind);
    }
    H.eq(totalBig, 6, 'all on the large display by area');
    H.eq(totalSmall, 0, 'none on the small one');
});

H.test('settleCrew with two of each kind splits them over two displays', () => {
    const big = scene({seed: 3, width: 1000, height: 600, index: 0});
    const small = scene({seed: 4, width: 500, height: 600, index: 1});
    big.frame = {x: 0, y: 0, width: 1000, height: 600};
    small.frame = {x: 1000, y: 0, width: 500, height: 600};
    const counts = {'buddy-counts': [2, 2, 2, 2, 2, 2]};
    const K = coordinator([big, small], counts);
    K.settleCrew('test');
    // quotas per kind: 2 x 2/3 = 1.33, 2 x 1/3 = 0.67 -> 1/1 per kind.
    for (let kind = 0; kind < 6; kind++) {
        H.eq(big.buddies.countOfKind(kind), 1, `big display one of kind ${kind}`);
        H.eq(small.buddies.countOfKind(kind), 1, `small display one of kind ${kind}`);
    }
});

H.test('settleCrew moves the difference: the source buddy fades out, the target pops in', () => {
    const one = scene({seed: 5, width: 800, height: 600, index: 0});
    const two = scene({seed: 6, width: 800, height: 600, index: 1});
    one.frame = {x: 0, y: 0, width: 800, height: 600};
    two.frame = {x: 800, y: 0, width: 800, height: 600};
    const K = coordinator([one], {'buddy-counts': [2, 0, 0, 0, 0, 0]});
    K.settleCrew('one display');
    H.eq(one.buddies.countOfKind(0), 2, 'both puppies on the single display');
    // A second display appears: the split becomes 1/1 — one leaves (animated), one pops in.
    K.setScenes([one, two]);
    K.settleCrew('second display');
    H.eq(two.buddies.countOfKind(0), 1, 'the new display gained a puppy');
    const dying = one.buddies.list.filter(b => b.dying);
    H.eq(dying.length, 1, 'one puppy fading out on the source');
    H.ok(!two.buddies.list.some(b => b.dying), 'the target puppy is alive');
    // The fade is over after 0.22 s of scene time.
    stepN(one, 30);
    H.eq(one.buddies.list.filter(b => b.dying).length, 0, 'the fade finished');
    H.eq(one.buddies.countOfKind(0), 1, 'one puppy remains on the source');
});

H.test('adjustCrew refuses beyond 3 per kind and 14 in total', () => {
    const sc = scene({seed: 8, width: 800, height: 600, index: 0});
    sc.frame = {x: 0, y: 0, width: 800, height: 600};
    const K = coordinator([sc], {'buddy-counts': [3, 1, 1, 1, 1, 1]});
    K.settleCrew('test');
    H.eq(sc.buddies.countOfKind(0), 3, 'three puppies');
    H.ok(!K.adjustCrew(0, +1), 'a fourth of a kind is refused');
    const K2 = coordinator([sc], {'buddy-counts': [3, 3, 3, 3, 1, 1]});   // total 14
    H.ok(!K2.adjustCrew(4, +1), 'a fifteenth buddy is refused');
    const K3 = coordinator([sc], {'buddy-counts': [3, 3, 3, 2, 1, 1]});   // total 13
    H.ok(K3.adjustCrew(3, +1), 'within the limits it spawns');
});

H.test('grabbing interrupts the action; a fast release tosses the buddy onto the ground', () => {
    const sc = scene({seed: 13, width: 800, height: 600});
    const b = sc.buddies.spawnSingleBuddy(4, 0, false);
    stepN(sc, 5);
    // The hit circle is at (x, y + 22) with radius 34.
    H.ok(sc.press(b.x, b.y + 22), 'press grabs the buddy');
    H.ok(sc.buddies.dragged === b, 'it is the dragged one');
    H.ok(!b.falling, 'not falling while held');
    // Fling rightwards: drag events with steps in between so the velocity EMA builds up.
    let x = b.x;
    for (let i = 0; i < 8; i++) {
        x += 30;
        sc.drag(x, 300);
        sc.step(1 / 60);
    }
    sc.release(x, 300);
    H.ok(sc.buddies.dragged === null, 'released');
    H.ok(b.falling, 'thrown: ballistic');
    H.ok(b.vx > 100, `horizontal toss speed, got ${b.vx}`);
    // It lands (no bounce) and resumes the surface life.
    let landed = false;
    for (let i = 0; i < 600 && !landed; i++) {
        sc.step(1 / 60);
        if (!b.falling)
            landed = true;
    }
    H.ok(landed, 'landed again');
    H.eq(b.y, 0, 'on the ground');
    H.eq(b.vx, 0, 'dead stop on landing');
});

H.test('a gentle release snaps back to the surface and cycles the click reactions', () => {
    const sc = scene({seed: 17, width: 800, height: 600});
    const b = sc.buddies.spawnSingleBuddy(1, 0, false);
    b.x = 400;
    b.y = 0;
    H.eq(b.reactionIndex, 0, 'starts at reaction 0');
    // Tap 1: press and release without moving.
    sc.press(400, 22);
    sc.release(400, 22);
    H.eq(b.reactionIndex, 1, 'first click -> reaction 0 fired');
    H.eq(b.y, 0, 'snapped back to the ground');
    // Tap 2 quickly: still the normal cycle (tapCount 2 < 3).
    sc.press(400, 22);
    sc.release(400, 22);
    H.eq(b.reactionIndex, 2, 'second click -> reaction 1 fired');
    // Let it land and the triple-tap window pass; pin it back where the tap lands
    // (it has been strolling in the meantime).
    stepN(sc, 200);
    b.x = 400;
    b.y = 0;
    b.falling = false;
    b.vx = 0;
    b.vy = 0;
    sc.press(400, 22);
    sc.release(400, 22);
    H.eq(b.reactionIndex, 0, 'third reaction wraps the cycle');
});

H.test('triple click within 2 seconds fires the firework easter egg', () => {
    const sc = scene({seed: 19, width: 800, height: 600});
    const b = sc.buddies.spawnSingleBuddy(5, 0, false);
    b.x = 400;
    b.y = 0;
    const before = sc.particles.fireworks.length;
    for (let tap = 0; tap < 3; tap++) {
        // keep the buddy hittable where it started
        b.x = 400;
        if (!b.falling)
            b.y = 0;
        sc.press(400, b.y + 22);
        sc.release(400, b.y + 22);
        sc.step(1 / 60);
    }
    H.ok(sc.particles.fireworks.length > before, 'the firework fired (its sparks)');
    H.eq(b.tapCount, 0, 'the tap counter reset');
});

H.test('the cannon: a buddy builds it, fires snowball projectiles and walks away', () => {
    const sc = scene({seed: 23, width: 1000, height: 600});
    const shooter = sc.buddies.spawnSingleBuddy(0, 0, false);
    shooter.x = 200;
    const target = sc.buddies.spawnSingleBuddy(1, 0, false);
    target.x = 460;             // 260 pt away: inside 75..560
    target.dir = -1;
    let sawCannon = false;
    let firedBall = false;
    let cannonGone = false;
    let sawProjectile = false;
    for (let i = 0; i < 60 * 120 && !cannonGone; i++) {
        sc.step(1 / 60);
        if (shooter.cannon) {
            sawCannon = true;
        } else if (sawCannon) {
            cannonGone = true;
        }
        if (shooter.cannon && shooter.cannon.fired)
            firedBall = true;
        // the projectile shatters on landing (burst: true), so catch it in flight
        if (sc.balls.list.some(ball => ball.shooter === shooter))
            sawProjectile = true;
        // keep the target in range: it strolls, so pin it back for the test
        if (!sawCannon) {
            target.x = 460;
            target.y = 0;
        }
    }
    H.ok(sawCannon, 'the cannon appeared within two minutes');
    H.ok(firedBall, 'it fired');
    H.ok(sawProjectile, 'a projectile with the buddy as shooter');
    // After the cannon is gone the buddy holds no pose: it walks again.
    let walksAgain = false;
    const xAfter = shooter.x;
    for (let i = 0; i < 60 * 10 && !walksAgain; i++) {
        sc.step(1 / 60);
        if (!shooter.falling && shooter.action === 'stroll' && Math.abs(shooter.x - xAfter) > 30)
            walksAgain = true;
    }
    H.ok(walksAgain, 'the buddy walks away afterwards');
});

H.test('parachute visits: with pace 多 and rigged randomness a visit happens within the deadline', () => {
    const here = scene({seed: 29, width: 800, height: 600, index: 0});
    const there = scene({seed: 31, width: 800, height: 600, index: 1});
    here.frame = {x: 0, y: 0, width: 800, height: 600};
    there.frame = {x: 0, y: 2000, width: 800, height: 600};  // not adjacent: no walk-across
    const b = here.buddies.spawnSingleBuddy(2, 0, false);
    b.migrateCooldown = 0;
    const K = coordinator([here, there], {'buddy-visit-pace': 2}, () => 0);   // rand 0: shortest deadline 18 s
    // The deadline is created on the first tick; 18 s later the visit fires.
    let fired = false;
    for (let i = 0; i < 25 && !fired; i++) {
        K.tick(1);
        if (there.buddies.list.length > 0)
            fired = true;
    }
    H.ok(fired, 'a parachute visit happened within the deadline');
    H.eq(here.buddies.list.length, 0, 'the buddy left the source display');
    const visitor = there.buddies.list[0];
    H.ok(visitor, 'the target scene gained the buddy');
    H.eq(visitor.kind, 2, 'same kind');
    H.ok(visitor.hasParachute, 'drops in with the parachute');
    H.ok(visitor.falling, 'still falling at spawn');
    // It lands and becomes a traveller of its new home (ignoring the arrival cooldown).
    stepN(there, 60 * 12);
    H.ok(!visitor.falling, 'landed');
    H.ok(!visitor.hasParachute, 'the canopy is gone after landing');
    H.eq(there.buddies.travellers(true).length, 1, 'travellers() reports it');
    H.eq(there.buddies.travellers(false).length, 0, 'but the migrate cooldown still shields it');
});

H.test('walk-across: reaching the shared screen edge migrates the buddy (parachute entry)', () => {
    const left = scene({seed: 37, width: 800, height: 600, index: 0});
    const right = scene({seed: 41, width: 800, height: 600, index: 1});
    left.frame = {x: 0, y: 0, width: 800, height: 600};
    right.frame = {x: 800, y: 0, width: 800, height: 600};   // touching edges, full overlap
    const b = left.buddies.spawnSingleBuddy(3, 0, false);
    b.x = 770;                  // >= W - 44: pressed against the right edge
    b.y = 0;
    b.dir = 1;
    b.migrateCooldown = 0;
    const K = coordinator([left, right], {}, () => 0);        // rand 0 < 0.72: always cross
    K.tick(1 / 60);
    H.eq(left.buddies.list.length, 0, 'gone from the left display');
    H.eq(right.buddies.list.length, 1, 'appeared on the right display');
    const moved = right.buddies.list[0];
    H.eq(moved.kind, 3, 'same kind migrated');
    H.ok(moved.hasParachute, 'walking-off entries are parachute entries');
    H.near(moved.x, 16, 0.001, 'just inside the edge it walked towards');
});

H.test('sendVisitNow parachutes a buddy even with 自动串门 off', () => {
    const one = scene({seed: 43, width: 800, height: 600, index: 0});
    const two = scene({seed: 47, width: 800, height: 600, index: 1});
    one.frame = {x: 0, y: 0, width: 800, height: 600};
    two.frame = {x: 0, y: 2000, width: 800, height: 600};
    one.buddies.spawnSingleBuddy(5, 0, false);
    const K = coordinator([one, two], {'buddy-visiting': false});
    const visit = K.sendVisitNow(1);        // the user clicked on display 1
    H.ok(visit, 'a visit fired');
    H.eq(visit.kind, 5, 'the elf travelled');
    H.eq(visit.to, 1, 'onto the display that was clicked');
    H.eq(two.buddies.list.length, 1, 'it arrived there');
    H.eq(one.buddies.list.length, 0, 'and left its home');
});

H.test('a released buddy sticks to the wall near the edge and climbs it', () => {
    const sc = scene({seed: 53, width: 800, height: 600});
    const b = sc.buddies.spawnSingleBuddy(2, 0, false);
    stepN(sc, 3);
    sc.press(b.x, b.y + 22);
    // Drag slowly (no throw speed) to the left edge, high up.
    sc.drag(30, 300);
    for (let i = 0; i < 10; i++)
        sc.step(1 / 60);
    sc.release(30, 300);
    H.ok(b.wallSide !== 0, 'stuck to the wall');
    H.eq(b.x, 2, 'pinned on the left edge');
    const y0 = b.y;
    stepN(sc, 30);
    H.ok(b.y !== y0, 'it climbs while clinging');
    // The wall timer eventually lets go: a jump back into the room.
    let free = false;
    for (let i = 0; i < 60 * 12 && !free; i++) {
        sc.step(1 / 60);
        if (b.wallSide === 0)
            free = true;
    }
    H.ok(free, 'it lets go of the wall');
});

H.test('window ledges: a buddy strolls on a window pile and falls when the window goes', () => {
    const sc = scene({seed: 59, width: 1200, height: 800});
    sc.syncWindows([{id: 1, rect: {minX: 300, minY: 100, maxX: 700, maxY: 400}}]);
    const wp = sc.windows[0].pile;
    H.ok(wp, 'the window has a pile');
    const b = sc.buddies.spawnSingleBuddy(4, 0, false);
    b.windowPile = wp;
    b.x = 500;
    b.y = wp.topY;
    stepN(sc, 60 * 5);
    if (!b.falling) {
        H.eq(b.y, wp.topY, 'walks on the ledge height');
        H.ok(b.x >= wp.minX + 16 - 0.01 && b.x <= wp.minX + wp.width - 16 + 0.01, 'within the ledge');
    } else {
        H.fail('the buddy should still be strolling on the ledge');
    }
    // The window closes: the ledge vanishes under the buddy's feet.
    sc.syncWindows([]);
    sc.step(1 / 60);
    H.ok(b.falling, 'it falls when the window is gone');
    let landed = false;
    for (let i = 0; i < 600 && !landed; i++) {
        sc.step(1 / 60);
        if (!b.falling)
            landed = true;
    }
    H.ok(landed, 'and lands on the ground');
    H.eq(b.y, 0, 'on the ground strip');
});

H.test('a buddy thrown onto a window ledge lands there', () => {
    const sc = scene({seed: 61, width: 1200, height: 800});
    sc.syncWindows([{id: 1, rect: {minX: 300, minY: 100, maxX: 700, maxY: 400}}]);
    const wp = sc.windows[0].pile;
    const b = sc.buddies.spawnSingleBuddy(0, 0, false);
    // Drop it from right above the ledge.
    b.x = 500;
    b.y = wp.topY + 120;
    b.falling = true;
    b.vy = -40;
    b.vx = 0;
    let landed = false;
    for (let i = 0; i < 600 && !landed; i++) {
        sc.step(1 / 60);
        if (!b.falling)
            landed = true;
    }
    H.ok(landed, 'landed');
    H.ok(b.windowPile === wp, 'on the window pile');
    H.eq(b.y, wp.topY, 'at the ledge height');
});

H.test('dodge: a plow passing nearby makes buddies jump', () => {
    const sc = scene({seed: 67, width: 800, height: 600});
    const b = sc.buddies.spawnSingleBuddy(1, 0, false);
    b.x = 400;
    b.y = 0;
    stepN(sc, 2);
    sc.buddies.dodge(420, 0);       // |dx| = 20 < 62, same height
    H.ok(b.falling, 'the buddy jumped');
    H.eq(b.vy, 280, 'with the dodge speed');
});

H.test('gifts: a buddy rushes to a resting gift and interacts with it', () => {
    const sc = scene({seed: 71, width: 800, height: 600});
    const b = sc.buddies.spawnSingleBuddy(3, 0, false);
    b.x = 200;
    b.y = 0;
    // A resting unclaimed gift on the ground, 150 pt to the right.
    const gift = {x: 350, y: 0, resting: true, claimed: false, waveID: 0};
    const calls = [];
    sc.festive.gifts = [gift];
    sc.festive.giftUnwrap = (g, x, y) => {
        g.claimed = true;
        calls.push('unwrap');
        return {style: 2};
    };
    sc.festive.giftCarried = g => {
        g.claimed = true;
        calls.push('carried');
    };
    sc.festive.giftToSnowman = g => {
        g.claimed = true;
        calls.push('snowman');
    };
    sc.festive.giftHangOnTree = g => {
        g.claimed = true;
        calls.push('tree');
    };
    let rushed = false;
    for (let i = 0; i < 60 * 20 && calls.length === 0; i++) {
        sc.step(1 / 60);
        if (b.rushingToGift)
            rushed = true;
        if (!b.falling && b.x > 200)
            b._movedRight = true;
    }
    H.ok(rushed, 'the buddy rushed toward the gift');
    H.ok(calls.length === 1, `exactly one gift interaction happened (${calls.join(',')})`);
    H.ok(!b.giftTarget, 'no longer targeting');
});

H.test('unwrapping a gift celebrates with a mini prize', () => {
    const sc = scene({seed: 271, width: 800, height: 600});
    const b = sc.buddies.spawnSingleBuddy(3, 0, false);
    b.x = 200;
    b.y = 0;
    const gift = {x: 210, y: 0, resting: true, claimed: false, waveID: 0};
    sc.festive.gifts = [gift];
    sc.festive.giftUnwrap = (g, x, y) => {
        g.claimed = true;
        return {style: 2};
    };
    // no trees and no snowmen around: roll decides between carry and unwrap; keep stepping
    // gifts until one is unwrapped (the seeded run makes at least one deterministic)
    let sawPrize = false;
    for (let tries = 0; tries < 8 && !sawPrize; tries++) {
        if (!gift.claimed) {
            for (let i = 0; i < 60 * 6 && !gift.claimed; i++)
                sc.step(1 / 60);
        }
        if (b.prize)
            sawPrize = true;
        else {
            gift.claimed = false;
            gift.x = b.x + 8;
            gift.y = b.y;
        }
    }
    H.ok(sawPrize, 'an unwrapped gift produced the mini prize');
    H.eq(b.prize ? b.prize.kind : -1, 2, 'the prize style festive returned');
});

H.test('snowman building: the buildSnowman action adds a three-ball snowman', () => {
    const sc = scene({seed: 73, width: 800, height: 600});
    const b = sc.buddies.spawnSingleBuddy(2, 0, false);
    b.x = 400;
    b.y = 0;
    // Force the action directly: the state machine probabilities are covered elsewhere.
    b.action = 'buildSnowman';
    b.timer = 1.0;
    b._built = false;
    const before = sc.balls.list.length;
    const snowmenBefore = sc.stats.snowmenBuilt;
    stepN(sc, 50);      // 0.83 s: past the timer crossing 0.4 s from 1.0
    H.eq(sc.balls.list.length, before + 3, 'three balls appeared');
    H.eq(sc.stats.snowmenBuilt, snowmenBefore + 1, 'the snowman counted in the statistics');
    H.ok(sc.balls.snowmen().length >= 1, 'it is a decorated snowman');
});

H.test('throwBall action tosses a snowball with the buddy as shooter', () => {
    const sc = scene({seed: 79, width: 800, height: 600});
    const b = sc.buddies.spawnSingleBuddy(0, 0, false);
    b.x = 400;
    b.y = 0;
    b.action = 'throwBall';
    b.timer = 0.8;
    b._thrown = false;
    // The ball bursts on landing, so catch it while it flies: the throw is at 0.35 s.
    let sawToss = false;
    for (let i = 0; i < 60; i++) {
        sc.step(1 / 60);
        if (sc.balls.list.some(ball => ball.shooter === b))
            sawToss = true;
    }
    H.ok(sawToss, 'a snowball was tossed with the buddy as shooter');
    H.ok(b.action !== 'throwBall', 'back to strolling after the throw');
});

H.test('2000 frames with six buddies and the festive stub never throw', () => {
    const sc = scene({seed: 83, width: 1024, height: 768});
    for (let kind = 0; kind < 6; kind++)
        sc.buddies.spawnSingleBuddy(kind, 0, true);
    H.eq(sc.buddies.list.length, 6, 'six buddies');
    stepN(sc, 2000);
    H.ok(sc.buddies.list.length > 0, 'the crew is still there');
    // everybody is within the monitor and above the ground line
    for (const b of sc.buddies.list) {
        H.ok(b.x >= -1 && b.x <= 1025, `x sane (${b.x})`);
        H.ok(b.y >= -1 && b.y <= 769, `y sane (${b.y})`);
    }
});

H.test('drawing does not throw', () => {
    const sc = scene({seed: 89, width: 800, height: 600});
    const b = sc.buddies.spawnSingleBuddy(0, 0, true);
    sc.buddies.spawnSingleBuddy(1, 0, true);
    sc.buddies.spawnParachutingBuddy(2, 400);
    stepN(sc, 10);
    const cr = H.fakeCr();
    // fakeCr knows the common verbs; buddyart also uses these — count them like the rest.
    for (const extra of ['fillPreserve', 'strokePreserve', 'setDash', 'paintWithAlpha', 'pushGroup', 'popGroupToSource', 'transform', 'setSourceRGB']) {
        if (!cr[extra])
            cr[extra] = function () { cr.calls[extra] = (cr.calls[extra] || 0) + 1; };
    }
    sc.buddies.draw(cr);
    H.ok((cr.calls.save || 0) > 0, 'drawing actually drew');
    // cannon + prize + dying paths
    b.cannon = {x: b.x + 26, y: b.y, dir: 1, aim: 0.5, bornT: sc.t, fireT: sc.t + 0.5, fired: false, target: {x: 500, y: 18}};
    b.cannonActiveUntil = sc.t + 2;
    b.prize = {kind: 1, x: 300, y: 0, bornT: sc.t};
    const c = sc.buddies.list[1];
    c.dying = true;
    c.dieT = 0.1;
    sc.buddies.draw(cr);
    stepN(sc, 20);
    sc.buddies.draw(cr);
});

H.finish('test-buddies');
