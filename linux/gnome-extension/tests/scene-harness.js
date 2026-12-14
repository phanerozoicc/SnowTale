// SnowTale — a scene for the unit tests of the scene modules.
//
// Loads with plain gjs (no GNOME Shell): makeScene() builds a SnowScene.Scene with the real
// modules that exist and lifeless stand-ins for the ones a test does not care about, so every
// module can be tested on its own.
//
//   const H = imports['scene-harness'];       (after imports.searchPath.unshift(this directory))
//   const scene = H.makeScene({Snowballs: H.load().Snowballs}, {width: 800, settings: {snowballs: false}});
//
// The stand-ins below are also the contract between the modules: whatever they no-op is what the
// others may call. See spec/CONTRACT.md.

'use strict';

var GLib = imports.gi.GLib;
var System = imports.system;

var harnessDir = GLib.path_get_dirname(System.programInvocationName) || '.';
var extParent = GLib.path_get_dirname(harnessDir);  // the directory holding SnowTale@phanerozoicc
imports.searchPath.unshift(extParent);
imports.searchPath.unshift(harnessDir);

var UUID = 'SnowTale@phanerozoicc';

var Mod = null;
try {
    Mod = imports[UUID];
} catch (e) {
    print(`FAIL: cannot load the extension modules: ${e.message}`);
    System.exit(1);
}
var T = Mod.snowtale;

/** The real modules that exist: {Pile, Particles, Snowballs, Buddies, Festive} (any may be missing). */
function load() {
    const out = {};
    const names = [['Pile', 'pile', 'SnowPile'], ['Particles', 'particles', 'SnowParticles'],
        ['Snowballs', 'snowballs', 'Snowballs'], ['Buddies', 'buddies', 'Buddies'],
        ['Festive', 'festive', 'Festive']];
    for (let i = 0; i < names.length; i++) {
        try {
            out[names[i][0]] = T[names[i][1]][names[i][2]];
        } catch (e) {
            out[names[i][0]] = null;
        }
    }
    return out;
}

// ----- stand-ins ----------------------------------------------------------------------------

var StubPile = {
    Pile: function (minX, topY, width, maxH) {
        this.minX = minX;
        this.topY = topY;
        this.width = width;
        this.maxH = maxH;
        this.h = new Float32Array(1);
        this.occ = new Uint8Array(1);
    },
};

function noopSystem(extra) {
    const list = [];
    const sys = {
        list,
        step() {},
        draw() {},
        hitTest() { return null; },
        hitRegions() {},
        press() { return false; },
        drag() {},
        release() {},
        removeAll() {},
        count() { return 0; },
    };
    if (extra)
        Object.assign(sys, extra);
    return sys;
}

var STUBS = {
    Pile: StubPile,
    Particles: {
        create(scene) {
            return noopSystem({count: 0, spawnClump() {}, spawnBurst() {}, spawnFirework() {}, clear() {},
                drawClumps() {}, drawBursts() {}});
        },
    },
    Snowballs: {
        create(scene) {
            return noopSystem({toss() {}, dropOnPile() {}, poofOnPile() {}, dropAll() {}, enterFullscreen() {},
                leaveFullscreen() {}, refreshVisibility() {}, buildRandomSnowman() {}});
        },
    },
    Buddies: {
        createCrew(scene) {
            return noopSystem({spawnSingleBuddy() {}, removeSingleBuddy() {}, removeAllBuddies() {},
                spawnMigratedBuddy() {}, spawnParachutingBuddy() {}, travellers() { return []; },
                countOfKind() { return 0; }, setFullscreen() {}, dodge() {}});
        },
        createCoordinator() {
            return {setScenes() {}, settleCrew() {}, adjustCrew() { return false; }, setEnabled() {}, tick() {},
                sendVisitNow() { return null; }, resetDeadlines() {}};
        },
    },
    Festive: {
        create(scene) {
            return noopSystem({stepEarly() {}, stepTrees() {}, stepLate() {}, drawNight() {}, drawWindowGarlands() {},
                drawTrees() {}, drawGifts() {}, drawTop() {}, drawPlows() {}, fly() { return false; },
                hasReindeer() { return false; }, sweep() { return false; }, isCleaning() { return false; },
                groundFullness() { return 0; }, shakeItOff() {}, snowBurst() {}, buildRandomSnowman() {},
                addTree() { return false; }, clearTrees() {}, clearAll() {}, treeAt() { return null; },
                tapTree() {}, gifts: [], trees: [], setFullscreen() {}, syncSettings() {}, syncWindows() {}});
        },
        createScheduler() {
            return {tick() {}};
        },
    },
};

/**
 * A scene. real = the real modules to use ({Pile, ...} as from load()), opts as for
 * SnowScene.Scene: {index, width, height, seed, settings (a plain {key: value} object or a
 * snapshot), flakes}. Without opts.settings the defaults are used.
 */
function makeScene(real, opts) {
    real = real || {};
    opts = opts || {};
    const modules = {};
    for (const name of Object.keys(STUBS))
        modules[name] = real[name] || STUBS[name];
    const settings = opts.settings && opts.settings.targetFlakes !== undefined
        ? opts.settings
        : T.cfg.SnowCfg.snapshotOf(opts.settings || {});
    return new T.scene.SnowScene.Scene({
        index: opts.index || 0,
        width: opts.width || 800,
        height: opts.height || 600,
        seed: opts.seed,
        settings,
        modules,
        flakes: opts.flakes || null,
        log: opts.log,
    });
}

/** A flake simulation for a scene (SnowSim.Sim), as the shell glue would hand it in. */
function makeFlakes(scene, count) {
    const sim = new T.simulation.SnowSim.Sim(7);
    sim.resize(scene.width, scene.height);
    sim.configure({count: count === undefined ? 60 : count, prefill: true});
    scene.flakes = sim;
    return sim;
}

// ----- tiny assert helpers -------------------------------------------------------------------

var passed = 0;
var failures = [];

function test(name, fn) {
    try {
        fn();
        passed++;
    } catch (e) {
        failures.push(`${name}: ${e.message}`);
    }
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

/** Prints the summary and exits with 0 when every test passed. */
function finish(what) {
    for (let i = 0; i < failures.length; i++)
        print(`FAIL ${failures[i]}`);
    print(`${what}: ${passed} passed, ${failures.length} failed`);
    if (failures.length > 0)
        System.exit(1);
}

/**
 * A cairo context for drawing tests that only checks that drawing does not throw and draws
 * something: every method is accepted, the counters say how often each was called.
 * Methods of the real context that return something (getMatrix, textExtents) return a stub.
 */
function fakeCr() {
    const calls = {};
    const cr = {
        calls,
        matrix: {xx: 1, yx: 0, xy: 0, yy: -1, x0: 0, y0: 600},
        getMatrix() { return {xx: this.matrix.xx, yy: this.matrix.yy}; },
        getCurrentPoint() { return this._pt || [0, 0]; },
        _pt: [0, 0],
        textExtents() { return {width: 10, x_bearing: 1, height: 8}; },
    };
    const names = ['save', 'restore', 'translate', 'scale', 'rotate', 'newPath', 'closePath', 'moveTo',
        'lineTo', 'curveTo', 'arc', 'arcNegative', 'relLineTo', 'relMoveTo', 'rectangle', 'fill', 'fillPreserve',
        'stroke', 'strokePreserve', 'paint', 'paintWithAlpha', 'clip', 'clipPreserve', 'setSourceRGBA',
        'setSource', 'setSourceRGB', 'setLineWidth', 'setLineCap', 'setLineJoin', 'setDash', 'selectFontFace',
        'setFontSize', 'showText', 'setOperator', 'pushGroup', 'popGroupToSource', 'appendPath'];
    for (const name of names) {
        cr[name] = function () {
            calls[name] = (calls[name] || 0) + 1;
            return {};
        };
    }
    cr.userToDeviceDistance = function (x, y) {
        calls.userToDeviceDistance = (calls.userToDeviceDistance || 0) + 1;
        return [x * cr.matrix.xx, y * cr.matrix.yy];
    };
    cr.moveTo = function (x, y) { calls.moveTo = (calls.moveTo || 0) + 1; cr._pt = [x, y]; };
    cr.lineTo = function (x, y) { calls.lineTo = (calls.lineTo || 0) + 1; cr._pt = [x, y]; };
    cr.curveTo = function (x1, y1, x2, y2, x, y) { calls.curveTo = (calls.curveTo || 0) + 1; cr._pt = [x, y]; };
    return cr;
}

// Classic GJS exports only top-level var: re-export the function declarations.
var load = load;
var makeScene = makeScene;
var makeFlakes = makeFlakes;
var test = test;
var fail = fail;
var ok = ok;
var eq = eq;
var near = near;
var finish = finish;
var fakeCr = fakeCr;
var noopSystem = noopSystem;
