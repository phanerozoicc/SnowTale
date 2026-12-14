// SnowTale — headless unit tests for the shell-independent logic.
//
//   gjs tests/run-tests.js
//
// Needs only gjs (no GNOME Shell, no display): the snow simulation (simulation.js), the
// monitor selection (monitorsel.js), the cairo renderer (renderer.js), plus sanity checks of
// the extension's files (the shared modules stay classic scripts, one entry file per GNOME
// Shell generation, metadata, schema, translations, silence).
// The exit status is 0 when every test passes and 1 otherwise.

'use strict';

const GLib = imports.gi.GLib;
const System = imports.system;

const UUID = 'SnowTale@phanerozoicc';
// The extension directory is a sibling of this tests/ directory, whatever the cwd is.
const testsDir = GLib.path_get_dirname(System.programInvocationName) || '.';
const extParent = GLib.path_get_dirname(testsDir);
imports.searchPath.unshift(extParent);

let Mod = null;
try {
    Mod = imports[UUID];
} catch (e) {
    print(`FAIL: cannot load the extension modules: ${e.message}`);
    System.exit(1);
}

const SnowSim = Mod.snowtale.simulation.SnowSim;
const MonitorSel = Mod.snowtale.monitorsel.MonitorSel;
const SnowRender = Mod.snowtale.renderer.SnowRender;
const cairo = imports.cairo;
let Gdk = null;
try {
    imports.gi.versions.Gdk = '3.0';
    Gdk = imports.gi.Gdk;
} catch (e) {
    print('note: GDK 3 is not available, the renderer pixel tests are skipped');
}

// ----- tiny harness --------------------------------------------------------------------

let passed = 0;
const failures = [];
let skipped = 0;

function test(name, fn) {
    try {
        fn();
        passed++;
    } catch (e) {
        failures.push(`${name}: ${e.message}`);
    }
}

function skip(reason) {
    skipped++;
    print(`skipped: ${reason}`);
}

function fail(message) {
    throw new Error(message);
}

function ok(condition, message) {
    if (!condition)
        fail(message || 'expected a truthy value');
}

function eq(actual, expected, message) {
    if (actual !== expected)
        fail(`${message ? `${message}: ` : ''}expected ${JSON.stringify(expected)}, got ${JSON.stringify(actual)}`);
}

function near(actual, expected, tolerance, message) {
    if (!(Math.abs(actual - expected) <= tolerance))
        fail(`${message ? `${message}: ` : ''}expected ${expected} ± ${tolerance}, got ${actual}`);
}

function same(a, b, message) {
    if (a.length !== b.length) {
        fail(`${message}: different lengths ${a.length} / ${b.length}`);
        return;
    }
    for (let i = 0; i < a.length; i++) {
        if (a[i] !== b[i]) {
            fail(`${message}: differs at ${i}: ${a[i]} vs ${b[i]}`);
            return;
        }
    }
}

function readSource(relative) {
    const [okFlag, bytes] = GLib.file_get_contents(GLib.build_filenamev([extParent, relative]));
    ok(okFlag, `${relative} is readable`);
    return imports.byteArray.toString(bytes);
}

function makeSim(overrides) {
    const sim = new SnowSim.Sim(12345);
    sim.resize(1920, 1080);
    sim.configure(Object.assign({
        count: SnowSim.flakeTarget(40),
        intensity: 40,
        flakeScale: 1,
        wind: 0,
        sway: 1,
        prefill: true,
    }, overrides || {}));
    return sim;
}

function run(sim, seconds, dt) {
    dt = dt || 1 / 60;
    const steps = Math.round(seconds / dt);
    for (let i = 0; i < steps; i++)
        sim.step(dt);
}

// ----- intensity / area ----------------------------------------------------------------

test('flake count follows the intensity', () => {
    eq(SnowSim.flakeTarget(0), SnowSim.MIN_COUNT);
    eq(SnowSim.flakeTarget(100), SnowSim.MAX_COUNT);
    near(SnowSim.flakeTarget(40), 343, 1, 'default intensity');       // like the macOS app
    eq(SnowSim.flakeTarget(-5), SnowSim.MIN_COUNT, 'below the range');
    eq(SnowSim.flakeTarget(150), SnowSim.MAX_COUNT, 'above the range');
    let last = -1;
    for (let i = 0; i <= 100; i++) {
        const n = SnowSim.flakeTarget(i);
        ok(n >= last, `not monotonic at ${i}`);
        last = n;
    }
    near(SnowSim.fallSpeedFactor(0), 1.15, 1e-9);
    near(SnowSim.fallSpeedFactor(100), 3.10, 1e-9);
    near(SnowSim.gustFactor(0), 0.75, 1e-9);
    near(SnowSim.gustFactor(100), 1.85, 1e-9);
});

test('flake count scales with the monitor area within bounds', () => {
    near(SnowSim.scaleForArea(1920, 1080), 1, 1e-9, 'Full HD');
    near(SnowSim.scaleForArea(2560, 1440), 1.7778, 1e-3, 'QHD');
    near(SnowSim.scaleForArea(3840, 2160), 2, 1e-9, '4K is capped');
    near(SnowSim.scaleForArea(1280, 720), 0.5, 1e-9, 'small monitors are floored');
    near(SnowSim.scaleForArea(0, 0), 0.5, 1e-9, 'degenerate size');
    // A monitor selection of two Full HD screens gets the same count per monitor.
    const one = Math.round(SnowSim.flakeTarget(40) * SnowSim.scaleForArea(1920, 1080));
    const two = [0, 1].map(() => Math.round(SnowSim.flakeTarget(40) * SnowSim.scaleForArea(1920, 1080)));
    eq(two[0] + two[1], 2 * one);
});

// ----- population ----------------------------------------------------------------------

test('prefill scatters the first population over the whole monitor', () => {
    const sim = makeSim();
    eq(sim.count, sim.target);
    eq(sim.count, SnowSim.flakeTarget(40));
    let minY = Infinity;
    let maxY = -Infinity;
    for (let i = 0; i < sim.count; i++) {
        ok(sim.y[i] >= 0 && sim.y[i] < sim.height, `flake ${i} inside vertically (${sim.y[i]})`);
        ok(sim.x[i] >= -40 && sim.x[i] <= sim.width + 40, `flake ${i} inside horizontally (${sim.x[i]})`);
        minY = Math.min(minY, sim.y[i]);
        maxY = Math.max(maxY, sim.y[i]);
    }
    ok(minY < 60 && maxY > sim.height - 60, `flakes cover the whole height (${minY} .. ${maxY})`);
    eq(sim.time, 0);
});

test('three depth layers with the ported size / speed / alpha ranges', () => {
    const sim = makeSim();
    const totals = [0, 0, 0];
    for (let i = 0; i < sim.count; i++) {
        const li = sim.layer[i];
        ok(li <= 2, `valid layer (${li})`);
        totals[li]++;
        const L = SnowSim.LAYERS[li];
        ok(sim.v0[i] >= L.speed[0] && sim.v0[i] < L.speed[1], `layer ${li} speed ${sim.v0[i]}`);
        ok(sim.alpha0[i] >= L.alpha[0] && sim.alpha0[i] < L.alpha[1], `layer ${li} alpha ${sim.alpha0[i]}`);
        const minVisual = L.size[0] * 2.2 * 1.25;
        const maxVisual = L.size[1] * 2.2 * 1.95;
        ok(sim.vis0[i] >= minVisual && sim.vis0[i] < maxVisual,
            `layer ${li} visual size ${sim.vis0[i]} in ${minVisual}..${maxVisual}`);
        ok(sim.tilt[i] >= -1 && sim.tilt[i] < SnowSim.CRYSTAL_SHAPES, `shape ${sim.tilt[i]}`);
        if (li === 0)
            eq(sim.tilt[i], -1, 'far layer has no crystals');
    }
    for (let li = 0; li < 3; li++) {
        const share = totals[li] / sim.count;
        near(share, SnowSim.LAYER_SHARE[li], 0.05, `layer ${li} share`);
    }
    // Layers are ordered: near flakes are bigger and faster.
    let farIdx = -1;
    let nearIdx = -1;
    for (let i = 0; i < sim.count && (farIdx < 0 || nearIdx < 0); i++) {
        if (farIdx < 0 && sim.layer[i] === 0)
            farIdx = i;
        if (nearIdx < 0 && sim.layer[i] === 2)
            nearIdx = i;
    }
    ok(farIdx >= 0 && nearIdx >= 0, 'both layers are populated');
    ok(sim.vis0[nearIdx] > sim.vis0[farIdx], 'near layer is larger');
    ok(sim.v0[nearIdx] > sim.v0[farIdx], 'near layer is faster');
    // The ranges themselves are ordered, so every near flake outruns every far flake.
    ok(SnowSim.LAYERS[2].speed[0] > SnowSim.LAYERS[0].speed[1], 'near speed range above far speed range');
});

test('without prefill the snow enters from the top edge', () => {
    const sim = new SnowSim.Sim(7);
    sim.resize(800, 600);
    sim.configure({ count: 100, prefill: false });
    eq(sim.count, 0, 'nothing at first');
    sim.step(1 / 60);
    eq(sim.count, SnowSim.SPAWN_PER_FRAME);
    for (let i = 0; i < sim.count; i++)
        ok(sim.y[i] < 0 && sim.y[i] >= -30, `new flake ${i} starts above the top (${sim.y[i]})`);
    run(sim, 1);
    eq(sim.count, 100);
});

// ----- motion --------------------------------------------------------------------------

test('flakes fall at their layer speed times the intensity factor', () => {
    const sim = makeSim();
    const y0 = Float32Array.from(sim.y);
    const dt = 1 / 60;
    const fall = SnowSim.fallSpeedFactor(40);
    sim.step(dt);
    for (let i = 0; i < sim.count; i++)
        near(sim.y[i] - y0[i], sim.v0[i] * fall * dt, 0.01, `flake ${i}`);
    near(sim.time, dt, 1e-9);
});

test('flakes stay inside the horizontal band and the population stays constant', () => {
    for (const wind of [-1, 0, 1]) {
        const sim = makeSim({ wind, intensity: 100 });
        run(sim, 20);
        eq(sim.count, sim.target, `wind ${wind}: count`);
        for (let i = 0; i < sim.count; i++) {
            ok(sim.x[i] >= -40 && sim.x[i] <= sim.width + 40, `wind ${wind}: flake ${i} x=${sim.x[i]}`);
            ok(sim.y[i] <= sim.height + 45 && sim.y[i] >= -30, `wind ${wind}: flake ${i} y=${sim.y[i]}`);
        }
    }
});

test('wind bias pushes every flake in the right direction', () => {
    const right = makeSim({ wind: 1 });
    const left = makeSim({ wind: -1 });
    right.sway = 0;
    left.sway = 0;
    for (const sim of [right, left])
        sim.time = 1.234;                          // same gust phase for both
    const dx = sim => {
        const x0 = Float32Array.from(sim.x);
        sim.step(1 / 60);
        const out = [];
        for (let i = 0; i < sim.count; i++) {
            const d = sim.x[i] - x0[i];
            if (Math.abs(d) < 100)                 // ignore flakes that wrapped around
                out.push(d);
        }
        return out;
    };
    ok(Math.min(...dx(right)) > 0, 'wind +1 moves every flake to the right');
    ok(Math.max(...dx(left)) < 0, 'wind -1 moves every flake to the left');
    right.configure({ wind: 5 });
    left.configure({ wind: -5 });
    eq(right.wind, 1, 'wind is clamped');
    eq(left.wind, -1, 'wind is clamped');
});

test('sway adds a gentle horizontal oscillation', () => {
    const sim = makeSim({ wind: 0, sway: 1 });
    sim.sway = 0;
    const still = Float32Array.from(sim.x);
    sim.sway = 1;
    sim.step(1 / 60);
    let moved = 0;
    for (let i = 0; i < sim.count; i++) {
        if (Math.abs(sim.x[i] - still[i] - sim.windNow * sim.windF[i] / 60) > 1e-6)
            moved++;
    }
    eq(moved, sim.count, 'every flake gets a sway term');
    sim.configure({ sway: 99 });
    eq(sim.sway, 4, 'sway is clamped');
});

test('vertical fade: flakes are smallest and faintest at the bottom', () => {
    const sim = makeSim();
    const top = [];
    const bottom = [];
    for (let i = 0; i < sim.count; i++) {
        ok(sim.fade[i] >= 0.45 - 1e-6 && sim.fade[i] <= 1 + 1e-6, `fade ${sim.fade[i]}`);
        near(sim.d[i], sim.vis0[i] * sim.flakeScale * sim.fade[i], 1e-4, `diameter ${i}`);
        ok(sim.a[i] > 0 && sim.a[i] <= 1 + 1e-6, `alpha ${sim.a[i]}`);
        if (sim.y[i] < 0.25 * sim.height)
            top.push(sim.fade[i]);
        else if (sim.y[i] > 0.97 * sim.height)
            bottom.push(sim.fade[i]);
    }
    ok(Math.min(...top) > 0.9999, 'full size in the top quarter');
    ok(Math.max(...bottom) < 0.48, 'about 45 % just above the bottom edge');
    // One pixel above the bottom: exactly the minimum.
    sim.y[0] = sim.height - 1;
    sim.step(1 / 60);
    near(sim.fade[0], SnowSim.MIN_FADE, 0.002, 'the minimum fade at the very bottom');
    eq(SnowSim.MIN_FADE, 0.45, 'the minimum is 45 % (as in the macOS app)');
});

test('flake size setting scales every flake', () => {
    const normal = makeSim();
    const big = makeSim({ flakeScale: 1.65 });
    eq(big.flakeScale, 1.65);
    let ratioMin = Infinity;
    let ratioMax = 0;
    for (let i = 0; i < normal.count; i++) {
        const ratio = big.d[i] / normal.d[i];
        ratioMin = Math.min(ratioMin, ratio);
        ratioMax = Math.max(ratioMax, ratio);
    }
    near(ratioMin, 1.65, 1e-4);
    near(ratioMax, 1.65, 1e-4);
    big.configure({ flakeScale: -3 });
    eq(big.flakeScale, 0.05, 'size is floored');
});

// ----- population changes --------------------------------------------------------------

test('more flakes appear from the top at a limited rate', () => {
    const sim = makeSim({ count: 0, prefill: false });
    eq(sim.count, 0);
    sim.setTarget(300);
    eq(sim.target, 300);
    sim.step(1 / 60);
    eq(sim.count, SnowSim.SPAWN_PER_FRAME);
    for (let i = 0; i < sim.count; i++)
        ok(sim.y[i] < 0 && sim.y[i] >= -30, `flake ${i} enters above the top edge (y = ${sim.y[i]})`);
    run(sim, 1);
    eq(sim.count, 300);
    for (let i = 0; i < sim.count; i++)
        ok(sim.y[i] >= -30, `flake ${i} entered from the top (y = ${sim.y[i]})`);
    // The last 14 flakes were spawned during the last second: at most 222 px/s * 0.7 s down.
    for (let i = sim.count - SnowSim.SPAWN_PER_FRAME; i < sim.count; i++)
        ok(sim.y[i] < 160, `the newest flake ${i} is still near the top edge (y = ${sim.y[i]})`);
    const prefilled = makeSim({ count: 0 });
    prefilled.setTarget(300);
    eq(prefilled.count, 300, 'without the opt-out the first population is prefilled');
    let scattered = 0;
    for (let i = 0; i < prefilled.count; i++)
        if (prefilled.y[i] > 150)
            scattered++;
    ok(scattered > 250, `the prefilled flakes are spread over the monitor (${scattered})`);
});

test('surplus flakes fall out at the bottom and are not replaced', () => {
    const sim = makeSim({ count: 300 });
    sim.setTarget(100);
    let dying = 0;
    for (let i = 0; i < sim.count; i++)
        dying += sim.dying[i];
    eq(dying, 200);
    eq(sim.count, 300, 'they are still there right after the change');
    run(sim, 30);
    eq(sim.count, 100);
    for (let i = 0; i < sim.count; i++)
        eq(sim.dying[i], 0, `survivor ${i} is not dying`);
});

test('flakes on their way out get a reprieve when the target rises again', () => {
    const sim = makeSim({ count: 200 });
    sim.setTarget(100);
    run(sim, 2);
    const before = sim.count;
    sim.setTarget(200);
    eq(sim.target, 200);
    run(sim, 1);
    ok(sim.count > before, `new flakes are spawned up to the target (${before} -> ${sim.count})`);
    let dying = 0;
    for (let i = 0; i < sim.count; i++)
        dying += sim.dying[i];
    eq(dying, 0);
});

test('snowing off: every flake falls out, on: the monitor fills again', () => {
    const sim = makeSim();
    sim.setTarget(0);
    run(sim, 30);
    eq(sim.count, 0);
    sim.setTarget(SnowSim.flakeTarget(40));
    run(sim, 2);
    eq(sim.count, SnowSim.flakeTarget(40));
});

// ----- robustness ----------------------------------------------------------------------

test('pause / clock jumps: zero, negative, NaN and huge steps are safe', () => {
    const sim = makeSim();
    const y0 = Float32Array.from(sim.y);
    sim.step(0);
    sim.step(-1);
    sim.step(NaN);
    sim.step(undefined);
    eq(sim.time, 0);
    same(sim.y, y0, 'nothing moved');
    sim.step(5);
    near(sim.time, 0.1, 1e-9, 'a huge step is clamped');
    for (let i = 0; i < sim.count; i++)
        ok(Number.isFinite(sim.x[i]) && Number.isFinite(sim.y[i]), `flake ${i} finite`);
});

test('resize keeps the population and moves it onto the new area', () => {
    const sim = makeSim();
    sim.resize(1280, 720);
    eq(sim.width, 1280);
    eq(sim.height, 720);
    eq(sim.count, sim.target);
    for (let i = 0; i < sim.count; i++)
        ok(sim.x[i] >= -40 && sim.x[i] <= 1320 && sim.y[i] >= 0 && sim.y[i] < 720, `flake ${i} moved`);
    sim.resize(0, 0);
    eq(sim.width, 1);
    eq(sim.height, 1);
    run(sim, 1);
    eq(sim.count, sim.target, 'survives a degenerate size');
});

test('the same seed reproduces the same snow', () => {
    const a = new SnowSim.Sim(99);
    const b = new SnowSim.Sim(99);
    const c = new SnowSim.Sim(100);
    for (const sim of [a, b, c]) {
        sim.resize(640, 480);
        sim.configure({ count: 150, prefill: true });
        run(sim, 3);
    }
    same(a.x, b.x, 'x');
    same(a.y, b.y, 'y');
    same(a.tilt, b.tilt, 'tilt');
    let differs = 0;
    for (let i = 0; i < a.count; i++)
        differs += a.y[i] === c.y[i] ? 0 : 1;
    ok(differs > a.count / 2, 'another seed gives other flakes');
    const rnd = SnowSim.mulberry32(5);
    const first = [rnd(), rnd(), rnd()];
    const again = SnowSim.mulberry32(5);
    eq(String([again(), again(), again()]), String(first), 'PRNG is seedable');
});

// ----- frame pacing --------------------------------------------------------------------

test('frame pacer: 60 fps on a 60 Hz clock steps on every tick', () => {
    const pacer = new SnowSim.FramePacer(60);
    eq(pacer.fps, 60);
    const tickUs = 1e6 / 60;
    eq(pacer.tick(tickUs), 0, 'the first tick only records the time');
    let steps = 0;
    for (let i = 2; i <= 121; i++) {
        const dt = pacer.tick(i * tickUs);
        if (dt > 0) {
            near(dt, 1 / 60, 0.0005, 'one frame of time');
            steps++;
        }
    }
    eq(steps, 120);
});

test('frame pacer: 30 fps on a 60 Hz clock steps on every second tick', () => {
    const pacer = new SnowSim.FramePacer(30);
    const tickUs = 1e6 / 60;
    pacer.tick(tickUs);
    const pattern = [];
    for (let i = 2; i <= 13; i++)
        pattern.push(pacer.tick(i * tickUs) > 0 ? 1 : 0);
    eq(String(pattern), String([0, 1, 0, 1, 0, 1, 0, 1, 0, 1, 0, 1]));
});

test('frame pacer: 60 fps on a 30 Hz clock uses every tick with a longer step', () => {
    const pacer = new SnowSim.FramePacer(60);
    const tickUs = 1e6 / 30;
    pacer.tick(tickUs);
    for (let i = 2; i <= 20; i++)
        near(pacer.tick(i * tickUs), 1 / 30, 0.0005, 'tick');
});

test('frame pacer: pauses, clock jumps and out-of-range rates', () => {
    const pacer = new SnowSim.FramePacer(60);
    pacer.tick(1e6);
    eq(pacer.tick(1e6 + 5e9), 0, 'a long pause is not accumulated');
    near(pacer.tick(1e6 + 5e9 + 16667), 1 / 60, 0.0005, 'and then runs normally');
    eq(pacer.tick(10), 0, 'a clock that jumps backwards is ignored');
    pacer.reset();
    eq(pacer.tick(1e9), 0, 'after reset() the first tick only records the time');
    near(pacer.tick(1e9 + 16667), 1 / 60, 0.0005);
    eq(new SnowSim.FramePacer(0).fps, 60, '0 -> default');
    eq(new SnowSim.FramePacer(NaN).fps, 60, 'NaN -> default');
    pacer.setFps(1000);
    eq(pacer.fps, SnowSim.MAX_FPS, 'clamped to the maximum');
    pacer.setFps(1);
    eq(pacer.fps, SnowSim.MIN_FPS, 'clamped to the minimum');
    pacer.setFps(24.4);
    eq(pacer.fps, 24, 'rounded');
});

// ----- monitor selection (multi-select, persisted as connector names) -------------------

const CONNECTORS = ['eDP-1', 'DP-1', 'HDMI-A-1'];

test('monitor selection: all / none / a list', () => {
    eq(String(MonitorSel.resolve('all', CONNECTORS)), 'true,true,true');
    eq(String(MonitorSel.resolve('', CONNECTORS)), 'false,false,false');
    eq(String(MonitorSel.resolve('DP-1', CONNECTORS)), 'false,true,false');
    eq(String(MonitorSel.resolve(' HDMI-A-1 , DP-1 ', CONNECTORS)), 'false,true,true');
    eq(String(MonitorSel.resolve('HDMI-A-1,DP-1', CONNECTORS)), 'false,true,true', 'order does not matter');
    eq(String(MonitorSel.resolve('DP-1,DP-1', CONNECTORS)), 'false,true,false', 'duplicates');
    eq(String(MonitorSel.resolve('all', [])), '');
    eq(String(MonitorSel.resolve('DP-1', [])), '');
    eq(String(MonitorSel.resolve(undefined, CONNECTORS)), 'false,false,false', 'undefined is a list of nothing');
    eq(String(MonitorSel.resolve(42, CONNECTORS)), 'false,false,false', 'garbage is a list of nothing');
});

test('monitor selection: a stale list falls back to all monitors', () => {
    eq(String(MonitorSel.resolve('DP-3', CONNECTORS)), 'true,true,true', 'nothing matches');
    eq(String(MonitorSel.resolve('eDP-1,DP-3', CONNECTORS)), 'true,false,false', 'one still matches');
    eq(String(MonitorSel.resolve('', CONNECTORS)), 'false,false,false', 'none selected is not stale');
});

test('monitor selection: the index of a monitor does not matter', () => {
    // The same two monitors in another order (layout changed): the same connectors are selected.
    const a = MonitorSel.resolve('DP-1,HDMI-A-1', ['DP-1', 'HDMI-A-1', 'eDP-1']);
    const b = MonitorSel.resolve('DP-1,HDMI-A-1', ['eDP-1', 'HDMI-A-1', 'DP-1']);
    eq(String(a), 'true,true,false', 'first layout');
    eq(String(b), 'false,true,true', 'second layout');
    eq(String(MonitorSel.resolve('all', ['eDP-1', 'DP-1'])), 'true,true');
    eq(b[0], false);
});

test('monitor selection: resolved through the connector-to-index lookup of the shell', () => {
    const connectors = ['eDP-1', 'DP-1', 'HDMI-A-1'];
    const indexOf = name => connectors.indexOf(name);
    eq(String(MonitorSel.resolveByIndex('all', 3, indexOf)), 'true,true,true');
    eq(String(MonitorSel.resolveByIndex('', 3, indexOf)), 'false,false,false');
    eq(String(MonitorSel.resolveByIndex('HDMI-A-1,eDP-1', 3, indexOf)), 'true,false,true');
    eq(String(MonitorSel.resolveByIndex('eDP-1', 1, indexOf)), 'true', 'a monitor was unplugged');
    eq(String(MonitorSel.resolveByIndex('HDMI-A-1', 1, indexOf)), 'true', 'the stale list falls back to all');
    eq(String(MonitorSel.resolveByIndex('eDP-1', 0, indexOf)), '', 'no monitor at all');
    eq(String(MonitorSel.resolve('DP-1', ['eDP-1', 'DP-1'])), 'false,true', 'resolve() and resolveByIndex() agree');
    eq(String(MonitorSel.resolve('DP-1', [null, 'DP-1'])), 'false,true', 'an unknown connector never matches');
});

test('monitor selection: connector names from the DisplayConfig reply', () => {
    const logical = [
        [0, 0, 1.0, 0, true, [['eDP-1', 'AUO', '1234', '0']], {}],
        [1920, 0, 2.0, 0, false, [['DP-3', 'DEL', 'abcd', '1'], ['DP-5', 'DEL', 'abcd', '1']], {}],
    ];
    // A monitor can be driven through several connectors; the first one names it.
    const names = MonitorSel.connectorsFromDisplayState(logical, 2);
    eq(names && names.join('|'), 'eDP-1|DP-3');
    eq(String(MonitorSel.connectorsFromDisplayState(logical, 3)), 'eDP-1,DP-3,', 'missing monitors stay unknown');
    eq(MonitorSel.connectorsFromDisplayState(undefined, 2), null, 'not a reply');
    eq(MonitorSel.connectorsFromDisplayState([[0, 0, 1, 0, true, [], {}]], 1)[0], null, 'no connector in the reply');
    eq(MonitorSel.connectorsFromDisplayState([[0, 0, 1, 0, true, [['', 'x', 'y', 'z']], {}]], 1)[0], null, 'empty name');
    eq(MonitorSel.connectorsFromDisplayState([[0, 0, 1, 0, true, [['VGA-1']], {}]], 1)[0], 'VGA-1');
});

test('monitor selection: toggling monitors like in the menu', () => {
    let value = 'all';
    value = MonitorSel.toggle(value, 'DP-1', CONNECTORS);
    eq(value, 'eDP-1,HDMI-A-1', 'unchecking one leaves a list');
    eq(String(MonitorSel.resolve(value, CONNECTORS)), 'true,false,true');
    value = MonitorSel.toggle(value, 'HDMI-A-1', CONNECTORS);
    eq(value, 'eDP-1');
    eq(String(MonitorSel.resolve(value, CONNECTORS)), 'true,false,false');
    value = MonitorSel.toggle(value, 'DP-1', CONNECTORS);
    eq(value, 'eDP-1,DP-1');
    value = MonitorSel.toggle(value, 'HDMI-A-1', CONNECTORS);
    eq(value, 'all', 'checking the last one stores the default again');
    eq(String(MonitorSel.resolve(value, CONNECTORS)), 'true,true,true');
});

test('monitor selection: switching everything off and on', () => {
    eq(MonitorSel.toggle('all', 'eDP-1', ['eDP-1']), '', 'single monitor: off');
    eq(String(MonitorSel.resolve('', ['eDP-1'])), 'false');
    eq(MonitorSel.toggle('', 'eDP-1', ['eDP-1']), 'all', 'single monitor: on');
    eq(MonitorSel.selectAll(), 'all');
    eq(MonitorSel.selectNone(), '');
    eq(String(MonitorSel.parse('all')), '');
    eq(String(MonitorSel.parse(' a, b ,, a ')), 'a,b');
    eq(MonitorSel.fromList([]), '');
    eq(MonitorSel.fromList(['DP-1', 'HDMI-A-1'], CONNECTORS), 'DP-1,HDMI-A-1');
    eq(MonitorSel.fromList(['DP-1', 'HDMI-A-1', 'eDP-1'], CONNECTORS), 'all', 'a complete list is "all"');
    eq(MonitorSel.fromList(['X-1'], CONNECTORS), 'X-1');
    // The menu works on a stale list too (it starts from the effective selection).
    eq(MonitorSel.toggle('DP-3', 'DP-1', ['DP-1', 'HDMI-A-1']), 'HDMI-A-1');
});

// ----- renderer ------------------------------------------------------------------------

const atlas = SnowRender.createAtlas();

function render(sim, scale) {
    const w = Math.ceil(sim.width * scale);
    const h = Math.ceil(sim.height * scale);
    const surface = new cairo.ImageSurface(cairo.Format.ARGB32, w, h);
    SnowRender.draw(new cairo.Context(surface), atlas, sim, scale);
    surface.flush();
    return surface;
}

function pixelsOf(surface) {
    // gjs 1.72 has no cairo.Surface.getData(); the pixels are read through GDK 3 instead.
    if (!Gdk)
        fail('GDK 3 is not available, so the rendered pixels cannot be read');
    surface.flush();
    const pixbuf = Gdk.pixbuf_get_from_surface(surface, 0, 0, surface.getWidth(), surface.getHeight());
    return {
        data: pixbuf.get_pixels(),
        width: surface.getWidth(),
        height: surface.getHeight(),
        stride: pixbuf.get_rowstride(),
    };
}

function testWithGdk(name, fn) {
    test(name, () => {
        if (!Gdk)
            return skip(`${name} (GDK 3 is not available)`);
        fn();
    });
}

function sameBytes(p, q) {
    if (p.length !== q.length)
        return false;
    for (let i = 0; i < p.length; i++) {
        if (p[i] !== q[i])
            return false;
    }
    return true;
}

function coveredPixels(surface) {
    const { data, width, height, stride } = pixelsOf(surface);
    let n = 0;
    for (let y = 0; y < height; y++) {
        let offset = y * stride;
        for (let x = 0; x < width; x++, offset += 4) {
            if (data[offset + 3] > 40)
                n++;
        }
    }
    return n;
}

function centroid(surface, scale) {
    const { data, width, height, stride } = pixelsOf(surface);
    let sumX = 0;
    let sumY = 0;
    let weight = 0;
    for (let y = 0; y < height; y++) {
        let offset = y * stride;
        for (let x = 0; x < width; x++, offset += 4) {
            const a = data[offset + 3];
            if (a > 40) {
                sumX += x;
                sumY += y;
                weight += 1;
            }
        }
    }
    return { x: sumX / weight / scale, y: sumY / weight / scale, weight };
}

function smallSim(opts) {
    const sim = makeSim(Object.assign({ count: 80 }, opts || {}));
    sim.resize(480, 270);
    return sim;
}

testWithGdk('renderer draws soft round flakes', () => {
    const sim = smallSim();
    const surface = render(sim, 1);
    const covered = coveredPixels(surface);
    ok(covered > 60, `pixels were drawn (${covered})`);
    ok(covered < 0.3 * 480 * 270, `not everything is covered (${covered})`);
    let crystals = 0;
    for (let i = 0; i < sim.count; i++) {
        if (sim.tilt[i] >= 0)
            crystals++;
    }
    ok(crystals > 0, `crystals are in the scene (${crystals})`);
    ok(atlas.hits > 0, 'sprites are reused from the atlas');
});

testWithGdk('renderer is deterministic', () => {
    const a = render(smallSim(), 1);
    const b = render(smallSim(), 1);
    eq(sameBytes(pixelsOf(a).data, pixelsOf(b).data), true);
});

testWithGdk('renderer clears the canvas before drawing', () => {
    const sim = smallSim({ count: 0 });
    const surface = new cairo.ImageSurface(cairo.Format.ARGB32, 64, 64);
    const ctx = new cairo.Context(surface);
    ctx.setSourceRGBA(1, 1, 1, 1);
    ctx.paint();
    SnowRender.draw(ctx, atlas, sim, 1);
    surface.flush();
    eq(coveredPixels(surface), 0);
});

test('larger flakes cover more pixels', () => {
    const normal = coveredPixels(render(smallSim(), 1));
    const big = coveredPixels(render(smallSim({ flakeScale: 1.65 }), 1));
    const small = coveredPixels(render(smallSim({ flakeScale: 0.55 }), 1));
    ok(big > normal * 1.5, `big ${big} > normal ${normal}`);
    ok(small < normal * 0.7, `small ${small} < normal ${normal}`);
});

testWithGdk('renderer at 2x (HiDPI) draws the same flakes on a canvas with twice the pixels', () => {
    const sim = smallSim();
    const s1 = render(sim, 1);
    const s2 = render(sim, 2);
    eq(s2.getWidth(), 960);
    eq(s2.getHeight(), 540);
    const c1 = centroid(s1, 1);
    const c2 = centroid(s2, 2);
    near(c2.x, c1.x, 1.5, 'same horizontal position');
    near(c2.y, c1.y, 1.5, 'same vertical position');
    // A flake drawn at 2x covers four times the pixels of the same flake at 1x.
    ok(Math.abs(c2.weight - 4 * c1.weight) < 0.4 * 4 * c1.weight, `similar coverage (1x ${c1.weight} -> 4x ${4 * c1.weight}, measured ${c2.weight})`);
});

testWithGdk('renderer survives broken flake data', () => {
    const sim = smallSim();
    sim.a[0] = 2;
    sim.d[0] = 0;
    sim.a[1] = NaN;
    sim.d[1] = 1e6;
    sim.d[2] = NaN;
    sim.x[3] = -5000;
    const surface = render(sim, 1);
    ok(coveredPixels(surface) > 0);
});

testWithGdk('renderer clears its sprite cache when it grows too large', () => {
    const own = SnowRender.createAtlas();
    const sim = smallSim();
    for (let i = 0; i < sim.count; i++)
        sim.a[i] = (i % 32) / 32;
    const surface = new cairo.ImageSurface(cairo.Format.ARGB32, 480, 270);
    SnowRender.draw(new cairo.Context(surface), own, sim, 1);
    ok(own.bytes > 0 && own.shapes.length > 0, 'sprites were created');
    SnowRender.clearAtlas(own);
    eq(own.bytes, 0);
    eq(own.shapes.length, 0);
    ok(atlas.bytes < 64 * 1024 * 1024, 'cache stays bounded');
});

// Informational: the number depends on the machine and on whatever else is running, so only a
// generous bound is enforced by default. Set SNOWTALE_TIMING_STRICT=1 for the 40 ms budget.
testWithGdk('renderer is fast enough for 60 fps (informational timing)', () => {
    const sim = makeSim();                                   // 1920x1080, default intensity
    const surface = new cairo.ImageSurface(cairo.Format.ARGB32, 1920, 1080);
    const ctx = new cairo.Context(surface);
    SnowRender.draw(ctx, atlas, sim, 1);                     // warm up (creates the sprites)
    const frames = 30;
    const start = GLib.get_monotonic_time();
    for (let i = 0; i < frames; i++) {
        sim.step(1 / 60);
        SnowRender.draw(ctx, atlas, sim, 1);
    }
    const msPerFrame = (GLib.get_monotonic_time() - start) / 1000 / frames;
    const budget = GLib.getenv('SNOWTALE_TIMING_STRICT') === '1' ? 40 : 250;
    print(`info: 1920x1080, ${sim.count} flakes: ${msPerFrame.toFixed(2)} ms per frame ` +
        `(software cairo, budget ${budget} ms)`);
    ok(msPerFrame < budget, `${msPerFrame.toFixed(1)} ms per frame`);
});

// ----- extension files -----------------------------------------------------------------

// Everything except the entry files is shared by both GNOME Shell generations and is a
// classic GJS module: no `import` / `export` (the classic loader of GNOME Shell 42 could
// not read that), and nothing from the shell is imported — the entry file hands it in.
const SHARED_FILES = ['core.js', 'prefsUI.js', 'simulation.js', 'renderer.js', 'monitorsel.js'];
const CLASSIC_FILES = ['legacy/extension.js', 'legacy/prefs.js'];
const TRANSLATED_FILES = ['snowtale/core.js', 'snowtale/prefsUI.js'];

SHARED_FILES.forEach(file => {
    test(`snowtale/${file} is a classic GJS module without imports of its own`, () => {
        const source = readSource(`${UUID}/snowtale/${file}`);
        ok(!/^\s*(?:import|export)\s/m.test(source), 'no import or export statement');
        ok(!/imports\.(?!gi\b|cairo\b)[a-z]/.test(source), 'nothing is imported from the shell or from here');
        new Function(source);
    });
});

CLASSIC_FILES.forEach(file => {
    test(`${file} parses as a classic GJS script`, () => {
        const source = readSource(`${UUID}/${file}`);
        ok(!/^\s*(?:import|export)\s/m.test(source), 'no ESM import or export (GNOME 42 cannot load it)');
        new Function(source);
    });
});

['extension.js', 'prefs.js', 'importer.js'].forEach(file => {
    test(`esm/${file} is an ES module`, () => {
        const source = readSource(`${UUID}/esm/${file}`);
        ok(/^\s*import\s/m.test(source) || file === 'importer.js', 'imports with ESM syntax');
        ok(!/imports\.(?!gi\b|cairo\b|snowtale\b|searchPath\b)[a-z]/.test(source), 'nothing is loaded the classic way from the shell');
        ok(!/^\s*function init\(/m.test(source), 'no classic init()');
    });
});

test('the shared code is what both entry files run, and it uses the layout manager', () => {
    const core = readSource(`${UUID}/snowtale/core.js`);
    ok(/Clutter\.Canvas/.test(core) && /St\.DrawingArea/.test(core) &&
        /get_surface_size\(\)/.test(core), 'draws with a Clutter.Canvas, or an St.DrawingArea since GNOME Shell 46');
    ok(/layoutManager/.test(core), 'layout manager');
    ok(/monitors-changed/.test(core), 'rebuilds on monitors-changed');
    ok(/affectsInputRegion:\s*false/.test(core), 'does not take input');
    ['legacy/extension.js', 'esm/extension.js'].forEach(file => {
        const entry = readSource(`${UUID}/${file}`);
        ok(/snowtale/.test(entry) && /core\.define\(/.test(entry) && /createExtension\(\)/.test(entry),
            `${file} defines the shared code and creates the extension from it`);
    });
    ['legacy/prefs.js', 'esm/prefs.js'].forEach(file => {
        ok(/prefsUI\.fill\(/.test(readSource(`${UUID}/${file}`)), `${file} fills the window with the shared code`);
    });
});

test('legacy/ is the entry for GNOME Shell 42 (classic module)', () => {
    const extension = readSource(`${UUID}/legacy/extension.js`);
    const prefs = readSource(`${UUID}/legacy/prefs.js`);
    ok(/imports\.misc\.extensionUtils/.test(extension), 'imports.misc.extensionUtils');
    ok(/ExtensionUtils\.initTranslations\(/.test(extension), 'initTranslations()');
    ok(/ExtensionUtils\.getSettings\(/.test(extension), 'getSettings()');
    ok(/imports\.ui\.main/.test(extension), 'the shell modules as classic imports');
    ok(/^function init\(\) \{/m.test(extension), 'init() hands the extension to the shell');
    ok(/ExtensionUtils\.initTranslations\(/.test(prefs), 'prefs: initTranslations()');
    ok(/function fillPreferencesWindow\(/.test(prefs), 'prefs: fillPreferencesWindow()');
});

test('esm/ is the entry for GNOME Shell 45+ (ES modules)', () => {
    const extension = readSource(`${UUID}/esm/extension.js`);
    const prefs = readSource(`${UUID}/esm/prefs.js`);
    ok(/export default class \w+ extends Extension \{/.test(extension), 'exports the Extension class');
    ['extensions/extension.js', 'ui/main.js', 'ui/panelMenu.js', 'ui/popupMenu.js'].forEach(m =>
        ok(extension.includes(`resource:///org/gnome/shell/${m}'`), `imports ${m}`));
    ok(/this\.getSettings\(\)/.test(extension) && /this\.openPreferences\(\)/.test(extension),
        'settings and preferences through the Extension base class');
    ok(/export default class \w+ extends ExtensionPreferences \{/.test(prefs), 'prefs: exports the ExtensionPreferences class');
    ok(prefs.includes("resource:///org/gnome/Shell/Extensions/js/extensions/prefs.js'"), 'prefs: base class of the preferences process');
    ok(/this\.getSettings\(\)/.test(prefs), 'prefs: settings through the base class');
    const importer = readSource(`${UUID}/esm/importer.js`);
    ok(/imports\.searchPath = \[directory\.get_path\(\)\]/.test(importer) && /imports\.searchPath = searchPath;/.test(importer),
            'the scoped importer leaves the global search path alone');
});

test('the audio module synthesizes the two chimes inside their envelopes', () => {
    const SnowAudio = Mod.snowtale.audio.SnowAudio;
    ok(SnowAudio, 'snowtale/audio.js exists');
    const bells = SnowAudio.synthesize('bells');
    near(bells.length, 2.1 * 44100, 2, 'bells are 2.1 s');
    let peak = 0;
    for (let i = 0; i < bells.length; i++)
        peak = Math.max(peak, Math.abs(bells[i]));
    ok(peak > 0.02 && peak <= 0.85, `bells have a clipped envelope (peak ${peak})`);
    const santa = SnowAudio.synthesize('santa');
    near(santa.length, 2.4 * 44100, 2, 'the Santa chime is 2.4 s');
    ok(Math.abs(santa[Math.floor(0.5 * 44100)]) >= 0, 'santa samples exist');
    // The first bell note starts at t=0 with frequency 659.25 Hz: the zero crossings of the
    // first milliseconds are about 1/659.25 s apart.
    let crossings = 0;
    for (let i = 1; i < 441; i++) {
        if ((bells[i] >= 0) !== (bells[i - 1] >= 0))
            crossings++;
    }
    ok(crossings >= 8 && crossings <= 24, `bell zero crossings in the first 10 ms (${crossings})`);
});

// One metadata.json per generation: only the shells each build was loaded in are listed
// (42 in the Ubuntu 22.04 container of scripts/verify-in-docker.sh, 46 on a real desktop).
[['legacy', '42'], ['esm', '45,46']].forEach(([build, versions]) => {
    test(`${build}/metadata.json is valid and targets GNOME Shell ${versions}`, () => {
        const meta = JSON.parse(readSource(`${UUID}/${build}/metadata.json`));
        eq(meta.uuid, UUID, 'uuid equals the directory name');
        eq(typeof meta.name, 'string');
        ok(meta.name.length > 0);
        eq(typeof meta.description, 'string');
        ok(meta.description.length > 0);
        ok(Array.isArray(meta['shell-version']) && meta['shell-version'].length > 0, 'shell-version');
        eq(meta['shell-version'].join(','), versions, `targets GNOME Shell ${versions}`);
        eq(meta['gettext-domain'], 'snowtale-gnome', 'gettext-domain');
        eq(meta['settings-schema'], 'org.gnome.shell.extensions.snowtale', 'settings-schema');
        eq(typeof meta.version, 'number');
        ok(Number.isInteger(meta.version));
        ok(Number.isFinite(meta.version));
    });
});
readSource(`${UUID}/icons/snowflake-symbolic.svg`);

test('settings schema matches every SnowCfg key (including the chrome keys)', () => {
    const schema = readSource(`${UUID}/schemas/org.gnome.shell.extensions.snowtale.gschema.xml`);
    ok(schema.includes('id="org.gnome.shell.extensions.snowtale"'), 'schema id');
    ok(schema.includes('path="/org/gnome/shell/extensions/snowtale/"'), 'schema path');
    const keys = new Map();
    const keyRe = /<key name="([^"]+)" type="([^"]+)">[\s\S]*?<default>([^<]*)<\/default>/g;
    let k;
    while ((k = keyRe.exec(schema)) !== null)
        keys.set(k[1], {type: k[2], def: k[3]});
    const SnowCfg = Mod.snowtale.cfg.SnowCfg;
    const missing = [];
    for (const entry of SnowCfg.KEYS) {
        if (!keys.has(entry.key))
            missing.push(entry.key);
    }
    eq(missing.length, 0, `every SnowCfg key is in the schema (missing: ${missing.join(', ')})`);
    const extra = [];
    for (const key of keys.keys()) {
        if (!SnowCfg.KEYS.some(e => e.key === key))
            extra.push(key);
    }
    eq(extra.length, 0, `no unexpected keys in the schema (extra: ${extra.join(', ')})`);
    // Types line up: the GVariant type letter must match what SnowCfg expects.
    const typeMismatch = [];
    for (const entry of SnowCfg.KEYS) {
        const got = keys.get(entry.key);
        if (!got)
            continue;
        if (got.type !== entry.type)
            typeMismatch.push(`${entry.key}: schema ${got.type} vs cfg ${entry.type}`);
    }
    eq(typeMismatch.length, 0, `types match (${typeMismatch.join('; ')})`);
});

test('zh_CN translations cover every translatable string', () => {
    const po = readSource('po/zh_CN.po');
    ok(/charset=UTF-8/.test(po), 'UTF-8');
    const translations = new Map();
    const entryRe = /msgid "((?:[^"\\]|\\.)*)"\nmsgstr "((?:[^"\\]|\\.)*)"/g;
    let m;
    while ((m = entryRe.exec(po)) !== null) {
        if (m[1] === '')
            continue;
        translations.set(m[1], m[2]);
    }
    const used = new Set();
    TRANSLATED_FILES.forEach(file => {
        const source = readSource(`${UUID}/${file}`);
        const literalRe = /_\('((?:[^'\\]|\\.)*)'\)/g;
        let q;
        while ((q = literalRe.exec(source)) !== null)
            used.add(q[1]);
    });
    ok(used.size >= 20, `found translatable strings (${used.size})`);
    for (const id of used) {
        ok(translations.has(id), `no zh_CN translation for: ${id}`);
        ok(translations.get(id).length > 0, `empty zh_CN translation for: ${id}`);
    }
});

// ----- summary -------------------------------------------------------------------------

for (const failure of failures)
    print(`FAIL ${failure}`);
print(`${passed} passed, ${failures.length} failed, ${skipped} skipped`);
if (failures.length > 0)
    System.exit(1);
