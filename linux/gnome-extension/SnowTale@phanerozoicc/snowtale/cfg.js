// SnowTale — the settings: which exist, their defaults, and the snapshot the scenes read.
//
// Classic GJS module: only top-level `var` is visible to importers.
//
// A scene never talks to GSettings: it reads plain fields of `scene.settings` (the names are the
// macOS app's Cfg names, so the behaviour can be ported number for number). The shell glue builds
// that snapshot from GSettings with SnowCfg.snapshot(read), where read(key) returns the value of
// a key of KEYS; a test builds one from an object with SnowCfg.snapshotOf({...})). Keys that the
// macOS app does not have (frame rate, monitor selection, the sway of the flakes) are read by the
// shell glue directly.
//
// GNOME keeps every setting (that is what GSettings is for); the macOS app resets all but a few
// at every launch.

var SnowCfg = (function () {
    'use strict';

    /**
     * Every GSettings key: name, type (b, i, d, s, ai, as) and default. Keys of the first release
     * of the Linux edition keep their names.
     */
    var KEYS = [
        // snow
        {key: 'enabled', type: 'b', def: true},
        {key: 'intensity', type: 'i', def: 40},
        {key: 'flake-scale', type: 'i', def: 100},
        {key: 'wind', type: 'i', def: 0},
        {key: 'sway', type: 'i', def: 100},
        {key: 'fps', type: 'i', def: 60},
        {key: 'drift-depth', type: 'i', def: 24},
        {key: 'sway', type: 'i', def: 100},
        {key: 'snow-on-windows', type: 'b', def: true},
        {key: 'snowballs', type: 'b', def: true},
        {key: 'save-battery', type: 'b', def: false},
        // plows
        {key: 'auto-plow', type: 'b', def: true},
        {key: 'plow-style', type: 'i', def: 0},
        {key: 'plow-speed', type: 'd', def: 1.0},
        {key: 'plow-live-preview', type: 'b', def: true},
        {key: 'sweep-interval', type: 'i', def: 180},
        // garlands, trees
        {key: 'garlands', type: 'b', def: true},
        {key: 'garland-preset', type: 'i', def: 0},
        {key: 'garland-twinkle', type: 'd', def: 0.45},
        {key: 'trees', type: 'b', def: true},
        {key: 'tree-placement', type: 'i', def: 0},
        // reindeer and Santa
        {key: 'reindeer-interval', type: 'i', def: 600},
        {key: 'santa-with-reindeer', type: 'b', def: true},
        {key: 'jingle', type: 'b', def: false},
        // sound and music
        {key: 'sound-effects', type: 'b', def: false},
        {key: 'music-volume', type: 'd', def: 0.68},
        {key: 'music-shuffle', type: 'b', def: false},
        {key: 'music-paths', type: 'as', def: []},
        // buddies
        {key: 'buddies-enabled', type: 'b', def: true},
        {key: 'buddy-counts', type: 'ai', def: [1, 1, 1, 1, 1, 1]},
        {key: 'buddy-visiting', type: 'b', def: true},
        {key: 'buddy-visit-pace', type: 'i', def: 1},
        // monitors, chrome
        {key: 'monitors', type: 's', def: 'all'},
        {key: 'over-fullscreen', type: 'b', def: true},
        {key: 'show-indicator', type: 'b', def: true},
        // The channel between the preferences window (its own process) and the shell: a one-shot
        // command and a number that changes with every one of them; what the shell reports back.
        // Read by the shell glue only, never part of the scene settings.
        {key: 'command', type: 's', def: '', chrome: true},
        {key: 'command-serial', type: 'i', def: 0, chrome: true},
        {key: 'music-state', type: 's', def: 'stopped', chrome: true},
        {key: 'music-current', type: 'i', def: 0, chrome: true},
        {key: 'music-tracks', type: 's', def: '[]', chrome: true},
        {key: 'fullscreen-hidden', type: 'b', def: false, chrome: true},
        {key: 'visit-message', type: 's', def: '', chrome: true},
        {key: 'visit-message-serial', type: 'i', def: 0, chrome: true},
        // statistics
        {key: 'stats-day', type: 's', def: ''},
        {key: 'flakes-today', type: 'i', def: 0},
        {key: 'snowmen-built', type: 'i', def: 0},
        {key: 'plow-trips', type: 'i', def: 0},
    ];

    var DEFAULTS = {};
    for (var k = 0; k < KEYS.length; k++)
        DEFAULTS[KEYS[k].key] = KEYS[k].def;

    function clamp(v, lo, hi) {
        return v < lo ? lo : (v > hi ? hi : v);
    }

    /** Snowfall badge, as on the macOS panel. flakes = concurrent flakes on a 1920x1080 monitor. */
    function snowfallLabel(flakes) {
        return flakes < 140 ? '微雪' : flakes < 280 ? '小雪' : flakes < 460 ? '中雪' : flakes < 700 ? '大雪' : '暴雪';
    }

    function flakeSizeLabel(scale) {
        return scale < 0.75 ? '细雪' : scale < 0.95 ? '轻盈' : scale < 1.18 ? '适中' : scale < 1.42 ? '蓬松' : '鹅毛';
    }

    function windLabel(wind) {
        if (Math.abs(wind) < 0.08)
            return '无风';
        return (Math.abs(wind) > 0.55 ? '强' : '') + (wind < 0 ? '左风' : '右风');
    }

    function twinkleLabel(twinkle) {
        return twinkle < 0.25 ? '慢呼吸' : twinkle < 0.55 ? '微暖' : twinkle < 0.80 ? '欢快' : '派对';
    }

    /** The six kinds in their fixed order. */
    var BUDDY_KINDS = 6;
    var MAX_BUDDIES = 14;

    /** Normalises the per-kind counts: six entries, each 0...3. */
    function normalizeBuddyCounts(value) {
        var out = [1, 1, 1, 1, 1, 1];
        if (!Array.isArray(value) || value.length !== BUDDY_KINDS)
            return out;
        for (var i = 0; i < BUDDY_KINDS; i++) {
            var n = Math.floor(Number(value[i]));
            out[i] = Number.isFinite(n) ? clamp(n, 0, 3) : 1;
        }
        return out;
    }

    function buddyTotal(counts) {
        var total = 0;
        for (var i = 0; i < counts.length; i++)
            total += counts[i];
        return total;
    }

    /**
     * The snapshot the scenes read, built from the GSettings values (read(key)).
     *   targetFlakes  concurrent flakes on a 1920x1080 monitor (the intensity slider's number)
     */
    function snapshot(read) {
        var raw = {};
        for (var i = 0; i < KEYS.length; i++) {
            if (!KEYS[i].chrome)
                raw[KEYS[i].key] = read(KEYS[i].key);
        }
        return fromRaw(raw, {});
    }

    /** The same from a plain object {key: value}; missing keys take their defaults. */
    function snapshotOf(values) {
        var raw = {};
        for (var i = 0; i < KEYS.length; i++) {
            const key = KEYS[i].key;
            if (!KEYS[i].chrome)
                raw[key] = values[key] !== undefined ? values[key] : DEFAULTS[key];
        }
        return fromRaw(raw, {});
    }

    function fromRaw(raw, s) {
        var drift = clamp(Math.round(raw['drift-depth']), 10, 48);
        var intensity = clamp(raw.intensity, 0, 100);
        // The macOS slider is the flake count itself (40 ... 950); the Linux one is 0 ... 100
        // with the same curve the simulation has always used.
        var t = intensity / 100;
        s.targetFlakes = Math.round(40 + (950 - 40) * Math.pow(t, 1.2));
        s.intensity = intensity;
        s.flakeSizeScale = clamp(raw['flake-scale'] / 100, 0.55, 1.65);
        s.windBias = clamp(raw.wind / 100, -1, 1);
        s.windBias = Math.abs(s.windBias) < 0.05 ? 0 : s.windBias;
        s.sway = clamp(raw.sway / 100, 0, 4);          // Linux only: the flakes' side-to-side drift
        s.fps = clamp(Math.round(raw.fps), 10, 120);   // Linux only: frames per second
        s.driftDepth = drift;
        s.windowPileMax = Math.max(8, 0.68 * drift);
        s.groundPileMax = drift;
        s.saveBattery = !!raw['save-battery'];
        // Battery saver caps the flakes (Cfg.effectiveTargetFlakes).
        s.effectiveTargetFlakes = s.saveBattery ? Math.min(s.targetFlakes, 140) : s.targetFlakes;

        s.snowOnWindows = !!raw['snow-on-windows'];
        s.snowballsEnabled = !!raw.snowballs;
        s.autoClear = !!raw['auto-plow'];
        s.plowStyle = clamp(Math.round(raw['plow-style']), 0, 3);
        s.plowSpeedScale = clamp(raw['plow-speed'], 0.5, 2.2);
        s.plowLivePreview = !!raw['plow-live-preview'];
        s.sweepInterval = [60, 180, 300, 600].indexOf(raw['sweep-interval']) >= 0 ? raw['sweep-interval'] : 180;

        s.garlandsEnabled = !!raw.garlands;
        s.garlandPreset = clamp(Math.round(raw['garland-preset']), 0, 3);
        s.garlandTwinkle = clamp(raw['garland-twinkle'], 0, 1);
        s.christmasTreesEnabled = !!raw.trees;
        s.christmasTreePlacement = clamp(Math.round(raw['tree-placement']), 0, 2);

        s.reindeerInterval = [60, 300, 600, 1800].indexOf(raw['reindeer-interval']) >= 0 ? raw['reindeer-interval'] : 600;
        s.santaWithReindeer = !!raw['santa-with-reindeer'];
        s.jingle = !!raw.jingle;
        s.reindeerFlightDuration = 9.0;

        s.soundEffects = !!raw['sound-effects'];

        s.dockBuddyEnabled = !!raw['buddies-enabled'];
        s.buddyCounts = normalizeBuddyCounts(raw['buddy-counts']);
        s.buddyVisitingEnabled = !!raw['buddy-visiting'];
        s.buddyVisitFrequency = raw['buddy-visit-pace'] === 0 || raw['buddy-visit-pace'] === 2 ? raw['buddy-visit-pace'] : 1;

        s.showOverFullscreen = !!raw['over-fullscreen'];

        // Fixed values of Cfg that the macOS app never lets the user change.
        s.colW = 3;
        s.gravity = 900;
        s.maxClumps = 900;
        s.maxBalls = 20;
        s.cleanupThreshold = 0.8;
        s.sweepDuration = 7.0;

        // Not settings, but read like them.
        s.musicPlaying = false;     // the shell glue keeps it current (buddies dance, garlands twinkle faster)
        s.flakesToday = raw['flakes-today'];
        s.snowmenBuilt = raw['snowmen-built'];
        s.plowTrips = raw['plow-trips'];
        s.statsDay = raw['stats-day'];
        s._raw = raw;
        return s;
    }

    return {
        KEYS: KEYS,
        DEFAULTS: DEFAULTS,
        BUDDY_KINDS: BUDDY_KINDS,
        MAX_BUDDIES: MAX_BUDDIES,
        snapshot: snapshot,
        snapshotOf: snapshotOf,
        normalizeBuddyCounts: normalizeBuddyCounts,
        buddyTotal: buddyTotal,
        snowfallLabel: snowfallLabel,
        flakeSizeLabel: flakeSizeLabel,
        windLabel: windLabel,
        twinkleLabel: twinkleLabel,
    };
})();
