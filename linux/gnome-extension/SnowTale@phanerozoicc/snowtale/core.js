// SnowTale — the extension itself: one scene (snow, piles, snowballs, buddies, the plows and
// Santa) per selected monitor, the top-bar snowflake with its menu, and the animation that
// drives the scenes.
//
// This is a classic GJS module that imports nothing: the entry file of each GNOME Shell
// generation hands in what the shell of that generation provides (legacy/extension.js for
// GNOME 42, esm/extension.js for 45 and later), so that this code exists only once. Loaded
// on its own it does nothing; define() must be called first.
//
// The scenes are pure logic (snowtale/scene.js and the modules it drives) and know nothing
// about GNOME; this file is the glue: monitor geometry, window rectangles, the pointer, the
// settings and the pointer targets go in, frames come out.

var defined = null;

/**
 * define(deps) makes the classes and returns them; the second call (the extension was
 * reloaded) returns the same ones, as the GObject types can only be registered once.
 *
 *   Clutter, GLib, Gio, GObject, Meta, St, Main, PanelMenu, PopupMenu   what the shell provides
 *   newSettings()                                                  the extension's GSettings object
 *   iconsDir, extDir                                               the extension's icons/ directory and the extension's own (Gio.File)
 *   _(s)                                                           translate s
 *   log, logError                                                  the shell's logging functions
 *   SnowSim, SnowRender, MonitorSel                               snowtale/simulation.js, renderer.js, monitorsel.js
 *   SnowCfg, SnowScene, Paint                                      snowtale/cfg.js, scene.js, paint.js
 *   SnowPile, SnowParticles, Snowballs, Buddies, BuddyArt, Festive, FestiveArt
 *                                                                  the scene modules (snowtale/*.js)
 *   SnowAudio                                                      snowtale/audio.js
 *   openPrefs()                                                    open the preferences window
 */
function define(deps) {
    if (defined)
        return defined;

    const cairo = imports.cairo;
    const Cogl = imports.gi.Cogl;
    const GdkPixbuf = imports.gi.GdkPixbuf;
    const {Clutter, GLib, Gio, GObject, Meta, Mtk, St, Main, PanelMenu, PopupMenu} = deps;
    const {newSettings, iconsDir, extDir, _, log, logError, openPrefs} = deps;
    const {SnowSim, SnowRender, MonitorSel, SnowCfg, SnowScene, Paint} = deps;
    const {SnowPile, SnowParticles, Snowballs, Buddies, BuddyArt, Festive, FestiveArt, SnowAudio} = deps;

    const ROLE = 'SnowTale';
    const MAX_DEVICE_PIXELS = 6.5e6;
    const TIMELINE_DURATION_MS = 3600000;   // ms; repeated forever (a whole hour fits easily)
    const CONNECTOR_ATTEMPTS = 6;           // tries to read the monitor connector names after start-up
    const CONNECTOR_RETRY_MS = 1000;       // first retry delay; grows with every failed attempt
    const WATCHDOG_MS = 800;                 // no timeline frame within this time -> use a timer instead
    const STATS_FLUSH_S = 10;                // the ❄️ counter of the preferences window is written this often
    const VISIT_MESSAGE_S = 7;               // how long the 来一次串门 button shows what happened
    // GNOME Shell 42 exports the ornament values on the module (PopupMenu.Ornament);
    // PopupMenuBase.Ornament, which older shells had, is undefined there.
    const Ornament = PopupMenu.PopupMenuBase.Ornament || PopupMenu.Ornament;

    /** Quantizes v coarsely: for animation signatures that need not be exact. */
    function q(v) {
        return Math.round(v * 20) / 20;
    }

    const SCENE_MODULES = {Pile: SnowPile, Particles: SnowParticles, Snowballs, Buddies, Festive};
    // The scene modules draw through Paint; classic modules cannot import each other.
    for (const name of ['SnowPile', 'SnowParticles', 'Snowballs', 'Buddies', 'Festive', 'BuddyArt', 'FestiveArt'])
        deps[name].Paint = Paint;
    // The logic modules draw through the art modules (injected, so the logic stays testable).
    Buddies.Art = BuddyArt;
    Festive.Art = FestiveArt;

    let _settings = null;

    function getSettings() {
        // The extension module stays loaded while the extension is disabled, so the GSettings
        // object (and its change subscriptions) is created once and re-used.
        if (_settings === null)
            _settings = newSettings();
        return _settings;
    }

    /** The scene settings as a plain snapshot, read from GSettings key by key. */
    function readSnapshot(settings) {
        return SnowCfg.snapshot(key => {
            const def = SnowCfg.DEFAULTS[key];
            if (typeof def === 'boolean')
                return settings.get_boolean(key);
            if (typeof def === 'number' && Number.isInteger(def))
                return settings.get_int(key);
            if (typeof def === 'number')
                return settings.get_double(key);
            if (Array.isArray(def) && def.length === 0)
                return settings.get_strv(key);
            if (Array.isArray(def))
                return settings.get_value(key).deep_unpack().map(Number);
            return settings.get_string(key);
        });
    }

    function canvasScale(index, width, height) {
        let scale = 1;
        try {
            const monitorScale = global.display.get_monitor_scale(index);
            if (monitorScale > 0)
                scale = monitorScale;
        } catch (e) {
            // keep 1
        }
        const limit = Math.sqrt(MAX_DEVICE_PIXELS / Math.max(1, width * height));
        return Math.max(0.5, Math.min(scale, limit));
    }

    function monitorLabel(info) {
        let label = `${_('Display')} ${info.index + 1}`;
        if (!info.connector.startsWith('monitor-'))
            label += ` · ${info.connector}`;
        if (info.primary)
            label += ` ${_('(primary)')}`;
        return label;
    }

    /** A menu item that toggles (check mark) without closing the menu — for multi-selection. */
    /**
     * All falling flakes of one monitor painted by one Clutter.Content implementation: the
     * actor that hosts it is a plain fixed-size Clutter.Actor; the content's paint_content
     * receives a real PaintNode and builds one texture node per (sprite, alpha bucket),
     * batching every flake of that bucket into it with add_rectangles. One actor where there
     * used to be one per flake — hundreds of moving actors made the compositor's paint walk
     * and damage bookkeeping cost most of a core. (An actor-level vfunc_paint cannot do this:
     * on Clutter 14 it receives a PaintContext, not a node; content is the supported route.)
     * Flake data arrives as flat typed arrays; nothing is allocated per flake per frame.
     */
    var SnowFlakeContent = GObject.registerClass({
        GTypeName: 'SnowTaleFlakeContent',
        Implements: [Clutter.Content],
    }, class SnowFlakeContent extends GObject.Object {
        _init() {
            super._init();
            this.batches = null;      // [{texture, color, count, coords: Float32Array}]
            this.contentW = 1;
            this.contentH = 1;
        }

        vfunc_get_preferred_size() {
            return [true, this.contentW, this.contentH];
        }

        vfunc_paint_content(actor, node, paintContext) {
            const batches = this.batches;
            if (!batches)
                return;
            // The constructor validates against Clutter.ScalingFilter, not Cogl's pipeline
            // filters (the Cogl values throw "not a valid value"). Raw 0 is LINEAR there
            // too, and the only value older Clutters know.
            const filter = Clutter.ScalingFilter && Clutter.ScalingFilter.LINEAR !== undefined
                ? Clutter.ScalingFilter.LINEAR : 0;
            for (let b = 0; b < batches.length; b++) {
                const batch = batches[b];
                if (!batch.texture || batch.count === 0)
                    continue;
                const tn = new Clutter.TextureNode(batch.texture, batch.color, filter, filter);
                // One argument: the array length carries the rectangle count (a second count
                // argument is rejected by this gir as "too many arguments").
                tn.add_rectangles(batch.coords.subarray(0, batch.count * 4));
                node.add_child(tn);
            }
        }
    });

    var SnowToggleItem = GObject.registerClass({
        Signals: { 'toggled': { param_types: [] } },
    }, class SnowToggleItem extends PopupMenu.PopupMenuItem {
        _init(text) {
            super._init(text);
        }

        // The stock item emits 'activate' here, which makes the shell close the whole menu.
        activate(_event) {
            this.emit('toggled');
        }
    });

    /**
     * The drawable of one group of a scene: an actor of the given size (props) that calls
     * onDraw(cairo context, device pixels per logical pixel) whenever the shell repaints it,
     * plus redraw() to ask for that and resize() when the group moved. This is the part that
     * changed between shells: up to GNOME Shell 45 an actor's content is a Clutter.Canvas,
     * drawn at `scale` times the actor's size; since 46 that class no longer exists and the
     * actor itself is an St.DrawingArea whose cairo surface has the size the shell chooses for it.
     *
     * The drawing is cheap precisely because these actors are small: the shell re-composites
     * only the rectangles a repaint damages. One full-monitor actor that is repainted every
     * frame (the architecture before this) kept the whole stage permanently damaged.
     */
    function createLayer(owner, props, scale, onDraw) {
        if (typeof Clutter.Canvas === 'function') {
            const canvas = new Clutter.Canvas();
            canvas.connectObject('draw', (canvas, cr) => onDraw(cr, scale), owner);
            canvas.set_scale_factor(scale);
            canvas.set_size(Math.max(1, props.width), Math.max(1, props.height));
            const actor = new Clutter.Actor(props);
            actor.content = canvas;
            let width = props.width;
            let height = props.height;
            return {
                actor,
                redraw: () => canvas.invalidate(),
                resize: (w, h) => {
                    if (w === width && h === height)
                        return;
                    width = w;
                    height = h;
                    canvas.set_size(Math.max(1, w), Math.max(1, h));   // also invalidates
                },
                disconnect: () => canvas.disconnectObject(owner),
            };
        }
        const area = new St.DrawingArea(props);
        area.connectObject('repaint', () => {
            const [w, h] = area.get_surface_size();
            const aw = Math.max(1, area.width);
            const ah = Math.max(1, area.height);
            const cr = area.get_context();
            cr.save();
            cr.scale(w / aw, h / ah);   // the drawing runs in logical (scene) coordinates
            onDraw(cr, w / aw);
            cr.restore();
        }, owner);
        return {
            actor: area,
            redraw: () => area.queue_repaint(),
            resize: () => {},
            disconnect: () => area.disconnectObject(owner),
        };
    }

    // The windows that can carry snow on top: normal windows and dialogs — not the panel, a
    // dock, a menu, a tooltip, the desktop icons or a notification.
    function windowTypeIsSnowable(metaWindow) {
        const type = metaWindow.get_window_type();
        return type === Meta.WindowType.NORMAL || type === Meta.WindowType.DIALOG ||
            type === Meta.WindowType.MODAL_DIALOG;
    }

    /**
     * Snow on one monitor: the scene (the whole simulation of that monitor), the layer it is
     * drawn on, and the transparent actors that catch the pointer over the things one can
     * grab (buddies, snowballs, trees, gifts).
     */
    var SnowView = class SnowView {
        constructor(index, connector, monitor, settings, snapshot, atlas, seed) {
            this.index = index;
            this.connector = connector;
            this.monitor = {x: monitor.x, y: monitor.y, width: monitor.width, height: monitor.height};
            this._atlas = atlas;
            this.onVisibilityChanged = null;
            this._wantVisible = false;     // the user wants snow on this monitor
            this._suspended = false;       // ... but the overview or the lock screen is up
            this._overFullscreen = false;
            this._fullscreen = false;      // what the scene was told last
            this._hits = [];               // the pointer targets: [{actor, x, y, w, h, visible}]

            const width = monitor.width;
            const height = monitor.height;

            this.scene = new SnowScene.Scene({
                index,
                width,
                height,
                seed,
                settings: snapshot,
                modules: SCENE_MODULES,
            });
            this.scene.frame = this.monitor;
            this.sim = new SnowSim.Sim(seed);
            this.sim.resize(width, height);
            this.scene.flakes = this.sim;
            this.applySimSettings();

            // Everything of this monitor in one actor directly above the windows. Inside it
            // the drawing is split into many SMALL actors — one per pile, garland, tree,
            // buddy crowd, effect — plus one texture actor per falling flake, so a frame
            // only damages the few rectangles that actually changed instead of the whole
            // monitor (repainting one full-monitor canvas every frame kept the compositor
            // busy re-compositing the entire stage and cost most of a core).
            this.actor = new Clutter.Actor({
                name: 'snowTaleSnow',
                reactive: false,
                x: monitor.x,
                y: monitor.y,
                width,
                height,
            });
            this._scale = canvasScale(index, width, height);
            this._groups = [];          // the scene-content actors (bottom ... top), z-ranked
            this._forceRepaint = true;  // settings changed / just created: repaint everything once
            this._makeStaticGroups();
            // one actor for every flake of this monitor (see the class for why)
            this._flakeLayer = new Clutter.Actor({reactive: false, x: 0, y: 0, width, height});
            this._flakeContent = new SnowFlakeContent();
            this._flakeContent.contentW = width;
            this._flakeContent.contentH = height;
            this._flakeActor = new Clutter.Actor({reactive: false});
            this._flakeActor.set_size(width, height);
            this._flakeActor.set_content(this._flakeContent);
            this._flakeLayer.add_child(this._flakeActor);
            this._flakeForceRedraw = true;
            this.actor.add_child(this._flakeLayer);
            this.actor.connectObject('notify::visible', () => this._onNotifyVisible(), this);

            const layoutManager = Main.layoutManager;
            layoutManager.addChrome(this.actor, {
                affectsInputRegion: false,     // the layer itself lets every click through
                affectsStruts: false,
                trackFullscreen: false,
            });
            // Directly above the windows: under the overview, the screen shield, the top bar,
            // override-redirect app menus and modal dialogs.
            layoutManager.uiGroup.set_child_above_sibling(this.actor, global.window_group);
            this.actor.visible = false;
        }

        matchesGeometry(monitor) {
            return this.actor.x === monitor.x && this.actor.y === monitor.y &&
                this.actor.width === monitor.width && this.actor.height === monitor.height;
        }

        /** The flake simulation follows the intensity, flake size, wind and battery saver. */
        applySimSettings() {
            const S = this.scene.settings;
            this.sim.configure({
                count: Math.round(S.effectiveTargetFlakes * SnowSim.scaleForArea(this.sim.width, this.sim.height)),
                intensity: S.intensity,
                flakeScale: S.flakeSizeScale,
                wind: S.windBias,
                sway: S.sway,
                prefill: true,
            });
        }

        // ----- the scene actors --------------------------------------------------------------
        //
        // One small actor per scene group. A group's spec: {key, rank, slow, hideFs, rect, draw,
        // sig} — rect(scene) is the group's bounding box in scene coordinates (y upwards) or null
        // when the group has nothing to show; draw(scene, cr) paints it there; sig(scene) is a
        // cheap value that changes whenever the pixels can change (scene.t for groups that are
        // animated anyway). slow groups (the piles) repaint at most twice a second — their snow
        // grows slowly, and their content is expensive enough to be worth throttling.

        /** A bounding box {x, y, w, h} covering boxes(items), or null when there is nothing. */
        static _union(items, box) {
            let x0 = Infinity;
            let y0 = Infinity;
            let x1 = -Infinity;
            let y1 = -Infinity;
            let n = 0;
            for (let i = 0; i < items.length; i++) {
                const b = box(items[i]);
                if (!b)
                    continue;
                n++;
                x0 = Math.min(x0, b.x);
                y0 = Math.min(y0, b.y);
                x1 = Math.max(x1, b.x + b.w);
                y1 = Math.max(y1, b.y + b.h);
            }
            return n ? {x: x0, y: y0, w: x1 - x0, h: y1 - y0} : null;
        }

        /** The rect a pile's snow occupies (it grows mounds above its nominal depth). */
        static _pileRect(pile) {
            if (!pile || pile.total < 0.5)
                return null;
            return {x: pile.minX - 2, y: pile.topY - 4, w: pile.width + 4, h: pile.maxH * 2.3 + 10};
        }

        /**
         * A cheap fingerprint of what a pile's drawing depends on: amount, position, slumping
         * shape (the squared heights catch redistribution, which conserves the total) and the
         * occlusion pattern. Computed only on the slow tick.
         */
        static _pileSig(pile) {
            if (!pile)
                return 0;
            let sig = pile.total * 1.7 + pile.minX * 3 + pile.topY * 5 + pile.width;
            const h = pile.h;
            const occ = pile.occ;
            let sq = 0;
            let oc = 0;
            const stride = Math.max(1, Math.floor(pile.n / 24));
            for (let c = 0; c < pile.n; c += stride) {
                sq += h[c] * h[c];
                oc = oc * 2 + occ[c];
            }
            return sig + sq * 0.31 + oc;
        }

        static _garlandRect(g) {
            if (!g || g.hidden)
                return null;
            return {x: g.x - 16, y: g.y - 46, w: g.width + 32, h: 50};
        }

        /** The fixed groups of every scene, in draw order (the rank is the z position). */
        _staticSpecs() {
            const F = () => this.scene.festive;
            const P = () => this.scene.particles;
            return [
                {
                    key: 'night', rank: 10, sig: () => 1,
                    rect: s => ({x: 0, y: 0, w: s.width, h: s.height}),
                    draw: (s, cr) => F().drawNight(cr),
                },
                {
                    key: 'ground-pile', rank: 21, slow: true, hideFs: true,
                    rect: s => SnowView._pileRect(s.ground),
                    draw: (s, cr) => s.ground.draw(cr),
                    contentSig: s => SnowView._pileSig(s.ground),
                },
                {
                    key: 'clumps', rank: 50, hideFs: true,
                    rect: s => SnowView._union(P().clumps,
                        c => ({x: c.x - 8, y: c.y - 8, w: 16, h: 16})),
                    draw: (s, cr) => P().drawClumps(cr),
                },
                {
                    key: 'balls', rank: 60, hideFs: true,
                    rect: s => SnowView._union(s.balls.list,
                        b => b.hidden ? null : {x: b.x - b.r - 14, y: b.y - b.r - 14, w: 2 * (b.r + 14), h: 2 * (b.r + 14)}),
                    draw: (s, cr) => s.balls.draw(cr),
                    sig: s => {
                        let sig = 0;
                        const list = s.balls.list;
                        for (let i = 0; i < list.length; i++) {
                            const b = list[i];
                            sig += q(b.x) * 3 + q(b.y) * 5 + q(b.speckRot || 0) * 2 + q(b.r) * 7 +
                                (b.hidden ? 1 : 0) +
                                // the pop-in scale animation
                                q(Math.min(1, Math.max(0, s.t - (b.popT === undefined ? 1e9 : b.popT))));
                        }
                        return sig;
                    },
                },
                {
                    key: 'gifts', rank: 70, hideFs: true,
                    rect: s => SnowView._union(F().gifts,
                        g => g.hidden ? null : {x: g.x - 26, y: g.y - 8, w: 52, h: 58}),
                    draw: (s, cr) => F().drawGifts(cr),
                    sig: s => {
                        let sig = 0;
                        const gifts = F().gifts;
                        for (let i = 0; i < gifts.length; i++) {
                            const g = gifts[i];
                            sig += q(g.x) + q(g.y) * 3 + q(g.rot) * 5 + (g.hidden ? 1 : 0) +
                                (g.state === 'dying'
                                    ? q(Math.min(1, (s.t - g.animT0) / (g.dieSlow ? 0.8 : 0.22)))
                                    : 0);
                        }
                        return sig;
                    },
                },
                {
                    key: 'buddies', rank: 80, hideFs: true,
                    rect: s => SnowView._union(s.buddies.list,
                        b => b.hidden ? null : {x: b.x - 48, y: b.y - 16, w: 96, h: 100}),
                    draw: (s, cr) => s.buddies.draw(cr),
                },
                {
                    key: 'bursts', rank: 90,
                    rect: s => {
                        const a = SnowView._union(P().bursts,
                            b => ({x: b.x0 - 80, y: b.y0 - 30, w: 160, h: 130}));
                        const c = SnowView._union(P().fireworks,
                            b => ({x: b.x0 - 80, y: b.y0 - 80, w: 160, h: 160}));
                        if (a && c)
                            return {x: Math.min(a.x, c.x), y: Math.min(a.y, c.y),
                                w: Math.max(a.x + a.w, c.x + c.w) - Math.min(a.x, c.x),
                                h: Math.max(a.y + a.h, c.y + c.h) - Math.min(a.y, c.y)};
                        return a || c;
                    },
                    draw: (s, cr) => P().drawBursts(cr),
                },
                {
                    key: 'top-garland', rank: 100, rate: 12,
                    rect: () => SnowView._garlandRect(F().topGarland),
                    draw: (s, cr) => {
                        const g = F().topGarland;
                        if (g && !g.hidden && FestiveArt)
                            FestiveArt.drawGarland(cr, g);
                    },
                },
                {
                    key: 'top-effects', rank: 105,
                    rect: s => {
                        const f = F();
                        return SnowView._union(f._fx, fx => {
                            const r = fx.kind === 'ring' ? 70 : 12;
                            return {x: fx.x - r, y: fx.y - r, w: 2 * r, h: 2 * r};
                        }) || (f.meteor
                            ? {x: f.meteor.x - 26, y: f.meteor.y - 26, w: 52, h: 52}
                            : null);
                    },
                    draw: (s, cr) => {
                        const f = F();
                        const t = s.t;
                        if (f.meteor)
                            FestiveArt.drawMeteor(cr, f.meteor);
                        for (let i = 0; i < f._fx.length; i++)
                            FestiveArt.drawFx(cr, f._fx[i], t);
                    },
                },
                {
                    key: 'plows', rank: 110,
                    rect: s => {
                        const f = F();
                        const a = SnowView._union(f.sweepers,
                            sw => ({x: sw.x - 100, y: sw.y - 30, w: 200, h: 100}));
                        const b = SnowView._union(f._sparkles,
                            sp => ({x: sp.x - 8, y: sp.y - 8, w: 16, h: 16}));
                        const parts = [a, b].filter(x => x);
                        if (f.reindeer)
                            parts.push({x: f.reindeer.x - 210, y: f.reindeer.y - 50, w: 420, h: 110});
                        if (!parts.length)
                            return null;
                        let x0 = Infinity, y0 = Infinity, x1 = -Infinity, y1 = -Infinity;
                        for (const p of parts) {
                            x0 = Math.min(x0, p.x);
                            y0 = Math.min(y0, p.y);
                            x1 = Math.max(x1, p.x + p.w);
                            y1 = Math.max(y1, p.y + p.h);
                        }
                        return {x: x0, y: y0, w: x1 - x0, h: y1 - y0};
                    },
                    draw: (s, cr) => F().drawPlows(cr),
                },
            ];
        }

        /** The spec of a dynamic group: a window pile, a window garland or one tree. */
        _groupFactory(key) {
            const F = () => this.scene.festive;
            if (key.startsWith('wpile:')) {
                const id = key.slice(6);
                return {
                    key, rank: 20, slow: true, hideFs: true, dynamic: true,
                    rect: s => {
                        const win = s.windows.find(w => String(w.id) === id);
                        return win ? SnowView._pileRect(win.pile) : null;
                    },
                    draw: (s, cr) => {
                        const win = s.windows.find(w => String(w.id) === id);
                        if (win && win.pile)
                            win.pile.draw(cr);
                    },
                    contentSig: s => {
                        const win = s.windows.find(w => String(w.id) === id);
                        return win ? SnowView._pileSig(win.pile) : 0;
                    },
                };
            }
            if (key.startsWith('wgar:')) {
                const id = key.slice(5);
                return {
                    key, rank: 30, dynamic: true, rate: 12,
                    rect: () => SnowView._garlandRect(F().windowGarlands[id]),
                    draw: (s, cr) => {
                        const g = F().windowGarlands[id];
                        if (g && !g.hidden)
                            FestiveArt.drawGarland(cr, g);
                    },
                };
            }
            // 'tree:<index>' — index-keyed on purpose: the rect and the paint both look the
            // tree up live, so a reshuffled array simply re-paints the actors.
            const index = parseInt(key.slice(5), 10);
            return {
                key, rank: 40 + index * 0.01, hideFs: true, dynamic: true, rate: 8,
                rect: () => {
                    const tr = F().trees[index];
                    if (!tr || tr.hidden)
                        return null;
                    const sc = tr.currentScale || 1;
                    return {x: tr.x - 38 * sc - 6, y: tr.y - 8, w: 76 * sc + 12, h: 90 * sc + 14};
                },
                draw: (s, cr) => {
                    const tr = F().trees[index];
                    if (tr && !tr.hidden)
                        FestiveArt.drawTree(cr, tr, s.t);
                },
            };
        }

        _makeStaticGroups() {
            for (const spec of this._staticSpecs())
                this._makeGroup(spec);
        }

        /** The actor the group of `rank` must be inserted below (the flakes are the anchor). */
        _groupSiblingAbove(rank) {
            let best = null;
            for (let i = 0; i < this._groups.length; i++) {
                const g = this._groups[i];
                if (g.spec.rank > rank && (best === null || g.spec.rank < best.spec.rank))
                    best = g;
            }
            return best ? best.actor : (this._flakeLayer || null);
        }

        _makeGroup(spec) {
            const g = {
                spec, dynamic: !!spec.dynamic,
                sig: undefined, paintedSig: undefined,
                visible: false, rect: null,
                layer: null, actor: null,
            };
            g.layer = createLayer(this, {reactive: false, x: 0, y: 0, width: 4, height: 4},
                this._scale, cr => this._paintGroup(cr, g));
            g.actor = g.layer.actor;
            const above = this._groupSiblingAbove(spec.rank);
            if (above)
                this.actor.insert_child_below(g.actor, above);
            else
                this.actor.add_child(g.actor);
            g.actor.visible = false;
            this._groups.push(g);
            this._groups.sort((a, b) => a.spec.rank - b.spec.rank);
            return g;
        }

        /** Keeps the dynamic group actors (window piles, window garlands, trees) in sync. */
        _syncDynamicGroups() {
            const scene = this.scene;
            const want = {};
            for (let i = 0; i < scene.windows.length; i++) {
                if (scene.windows[i].pile)
                    want['wpile:' + scene.windows[i].id] = true;
            }
            for (const id of Object.keys(scene.festive.windowGarlands))
                want['wgar:' + id] = true;
            for (let i = 0; i < scene.festive.trees.length; i++)
                want['tree:' + i] = true;
            const have = this._groupKeys || (this._groupKeys = {});
            for (const key of Object.keys(have))
                delete have[key];
            for (let i = 0; i < this._groups.length; i++)
                have[this._groups[i].spec.key] = true;
            for (const key of Object.keys(want)) {
                if (!have[key])
                    this._makeGroup(this._groupFactory(key));
            }
            for (let i = this._groups.length - 1; i >= 0; i--) {
                const g = this._groups[i];
                if (g.dynamic && !want[g.spec.key]) {
                    g.layer.disconnect();
                    g.actor.destroy();
                    this._groups.splice(i, 1);
                }
            }
        }

        /** The group's rect snapped to integer device-independent pixels, inside the monitor. */
        _groupRect(raw) {
            if (!raw)
                return null;
            const W = this.scene.width;
            const H = this.scene.height;
            let x0 = Math.max(0, Math.floor(raw.x) - 1);
            let y0 = Math.max(0, Math.floor(raw.y) - 1);
            let x1 = Math.min(W, Math.ceil(raw.x + raw.w) + 1);
            let y1 = Math.min(H, Math.ceil(raw.y + raw.h) + 1);
            if (x1 <= x0 || y1 <= y0)
                return null;
            return {x: x0, y: y0, w: x1 - x0, h: y1 - y0};
        }

        /** The canvas of one group repaints: clear, then draw in scene coordinates. */
        _paintGroup(cr, g) {
            try {
                cr.save();
                cr.identityMatrix();
                cr.setOperator(cairo.Operator.CLEAR);
                cr.paint();
                cr.restore();
                cr.save();
                const r = g.rect;
                if (r) {
                    // Scene coordinates have y upwards from the monitor's bottom edge; the
                    // group's origin is its rect's lower-left corner in those coordinates.
                    cr.translate(0, r.h);
                    cr.scale(1, -1);
                    cr.translate(-r.x, -r.y);
                    g.spec.draw(this.scene, cr);
                }
                cr.restore();
            } catch (e) {
                logError(e, '[SnowTale] drawing a scene group failed');
            }
        }

        /** One frame of the scene actors: visibility, position, and the repaints that are due. */
        _updateGroups() {
            this._syncDynamicGroups();
            const scene = this.scene;
            const paused = scene.paused;
            const forceAll = this._forceRepaint;
            // Rasterizing a group's cairo drawing is expensive (it happens synchronously in
            // queue_repaint), so animated groups repaint at most at a fraction of the frame
            // rate — the falling flakes (cheap GPU sprites) still move at full speed; a
            // twinkling garland or a pulsing tree does not visibly change that fast. Groups
            // that MOVE (buddies, plows, effects) get half the frame rate.
            const moveRate = Math.max(12, Math.min(30, scene.settings.fps / 2));
            for (let i = 0; i < this._groups.length; i++) {
                const g = this._groups[i];
                const spec = g.spec;
                const hidden = paused || (scene.fullscreen && spec.hideFs);
                let r = null;
                if (!hidden) {
                    try {
                        r = this._groupRect(spec.rect(scene));
                    } catch (e) {
                        r = null;
                    }
                }
                const wantVisible = !!r;
                if (wantVisible !== g.visible) {
                    g.actor.visible = wantVisible;
                    g.visible = wantVisible;
                    if (wantVisible)
                        g.paintedSig = undefined;    // repaint once when the group reappears
                }
                if (!wantVisible)
                    continue;
                if (!g.rect || r.x !== g.rect.x || r.y !== g.rect.y)
                    g.actor.set_position(r.x, scene.height - r.y - r.h);
                if (!g.rect || r.w !== g.rect.w || r.h !== g.rect.h)
                    g.actor.set_size(r.w, r.h);
                g.rect = r;
                const sig = spec.sig ? spec.sig(scene) : scene.t;
                if (sig === g.sig)
                    continue;
                g.sig = sig;
                let repaint = forceAll || sig !== g.paintedSig;
                if (repaint && g.paintedSig !== undefined && !forceAll) {
                    if (spec.slow) {
                        // Piles: at most twice a second, and only when the snow actually
                        // changed since the last repaint — a full pile costs nothing at all.
                        if (scene.t - g.paintedAt < 0.45 || !spec.contentSig ||
                            spec.contentSig(scene) === g.paintedContent)
                            repaint = false;
                    } else if (scene.t - g.paintedAt < 1 / (spec.rate || moveRate)) {
                        repaint = false;
                    }
                }
                if (!repaint)
                    continue;
                g.paintedSig = sig;
                g.paintedContent = spec.contentSig ? spec.contentSig(scene) : 0;
                g.paintedAt = scene.t;
                g.layer.resize(r.w, r.h);
                g.layer.redraw();
            }
            this._forceRepaint = false;
        }

        // ----- the falling flakes: one small texture actor per flake ------------------------------

        /**
         * The flake sprites as GPU textures, one per (shape, ladder size), shared by all
         * monitors through the atlas. gjs' cairo has no pixel access, so the surface takes
         * a PNG round trip (the sprite is painted exactly like the canvas renderer paints it,
         * then converted to the premultiplied BGRA Clutter wants).
         */
        _spriteTexture(shape, sizeIndex) {
            const key = shape + ':' + sizeIndex;
            const cache = this._atlas.textures || (this._atlas.textures = {});
            if (cache[key] !== undefined)
                return cache[key];
            let tex = null;
            try {
                const surface = SnowRender.sprite(this._atlas, shape, sizeIndex, SnowRender.LEVELS - 1);
                const w = surface.getWidth();
                const h = surface.getHeight();
                this._snowPngSeq = (this._snowPngSeq || 0) + 1;
                const tmp = GLib.build_filenamev([GLib.get_tmp_dir(),
                    `snowtale-sprite-${key}-${this._snowPngSeq}.png`]);
                surface.writeToPNG(tmp);
                const pixbuf = GdkPixbuf.Pixbuf.new_from_file(tmp);
                GLib.unlink(tmp);
                const src = new Uint8Array(pixbuf.get_pixels());
                const rowstride = pixbuf.get_rowstride();
                const channels = pixbuf.get_n_channels();
                const out = new Uint8Array(w * h * 4);
                for (let y = 0; y < h; y++) {
                    for (let x = 0; x < w; x++) {
                        const si = y * rowstride + x * channels;
                        const di = (y * w + x) * 4;
                        const a = src[si + 3];
                        out[di] = (src[si + 2] * a + 127) / 255 | 0;
                        out[di + 1] = (src[si + 1] * a + 127) / 255 | 0;
                        out[di + 2] = (src[si] * a + 127) / 255 | 0;
                        out[di + 3] = a;
                    }
                }
                const image = new Clutter.Image();
                image.set_bytes(new GLib.Bytes(out), Cogl.PixelFormat.BGRA_8888_PRE, w, h, w * 4);
                tex = {image, width: w};
            } catch (e) {
                logError(e, '[SnowTale] uploading a flake sprite failed');
            }
            cache[key] = tex;
            return tex;
        }

        /**
         * The cogl texture behind a sprite image, wrapped with the modulation color of one
         * alpha bucket. Buckets are eighths: per-flake alpha lands in the nearest, the 1/16
         * error is invisible against the sky.
         */
        _textureFor(spriteKey, alphaBucket) {
            if (!this._texCache)
                this._texCache = {};
            const key = spriteKey + '@' + alphaBucket;
            let entry = this._texCache[key];
            if (entry)
                return entry;
            const comma = spriteKey.indexOf(':');
            const tex = this._spriteTexture(Number(spriteKey.slice(0, comma)), Number(spriteKey.slice(comma + 1)));
            if (!tex) {
                this._texCache[key] = null;
                return null;
            }
            const texture = tex.image.get_texture();
            if (!texture) {
                this._texCache[key] = null;
                return null;
            }
            const alpha = Math.max(8, Math.round((alphaBucket + 0.5) * 255 / 8));
            entry = {
                texture,
                color: Clutter.Color.new(255, 255, 255, Math.min(255, alpha)),
                width: tex.width,
            };
            this._texCache[key] = entry;
            return entry;
        }

        /**
         * Batches every flake into the single flake-content: flat per-bucket coordinate
         * arrays, one clip for everything that moved. The actor only repaints the union of
         * the rectangles the flakes actually cover (old and new), so the compositor redraws
         * at most what a moving snowflake touches — not the whole monitor.
         */
        _updateFlakes() {
            const sim = this.sim;
            if (!sim)
                return;
            const actor = this._flakeActor;
            if (!actor)
                return;
            const n = sim.count;
            const scale = this._scale;
            const xs = sim.x;
            const ys = sim.y;
            const sp = this._flakePick || (this._flakePick = {});
            // buckets: key = shape*100 + sizeIndex, alpha bucket = 0..7 — linearized to one
            // batch index each; batches keep their own coordinate arrays across frames.
            if (!this._batches)
                this._batches = {};
            const batches = this._batches;
            for (const key in batches) {
                batches[key].count = 0;
                batches[key].listed = false;
            }
            const order = this._batchOrder || (this._batchOrder = []);
            order.length = 0;
            const clips = this._clipRects || (this._clipRects = new Float32Array(512 * 4));
            let nClips = 0;
            let saturated = false;
            const prev = this._prevRects || (this._prevRects = new Float32Array(4096 * 4));
            const curr = this._currRects || (this._currRects = new Float32Array(4096 * 4));
            let dirty = this._flakeForceRedraw === true;
            this._flakeForceRedraw = false;
            let visible = 0;
            for (let i = 0; i < n; i++) {
                SnowRender.flakeSprite(sim, i, scale, sp);
                const hadPx = prev[i * 4 + 2] > prev[i * 4];    // was drawn last frame?
                if (sp.alpha <= 0.004) {
                    if (hadPx) {
                        // vanished: its old rectangle needs one last repaint
                        if (nClips < 512) {
                            clips[nClips * 4] = prev[i * 4];
                            clips[nClips * 4 + 1] = prev[i * 4 + 1];
                            clips[nClips * 4 + 2] = prev[i * 4 + 2];
                            clips[nClips * 4 + 3] = prev[i * 4 + 3];
                            nClips++;
                        } else {
                            saturated = true;
                        }
                        dirty = true;
                        prev[i * 4 + 2] = prev[i * 4];
                    }
                    continue;
                }
                const key = sp.shape * 100 + sp.sizeIndex;
                const alphaBucket = Math.min(7, Math.max(0, Math.round(sp.alpha * 8 - 0.5)));
                const bkey = key * 8 + alphaBucket;
                let batch = batches[bkey];
                if (!batch) {
                    batch = batches[bkey] = {
                        entry: this._textureFor(String(sp.shape) + ':' + sp.sizeIndex, alphaBucket),
                        count: 0,
                        coords: new Float32Array(512 * 4),
                    };
                }
                if (!batch.entry) {
                    prev[i * 4 + 2] = prev[i * 4];
                    continue;
                }
                const wLogical = Math.max(1, sp.ratio * (batch.entry.width / scale));
                const half = wLogical / 2;
                const x0 = Math.round(xs[i] - half);
                const y0 = Math.round(ys[i] - half);
                const x1 = x0 + Math.ceil(wLogical);
                const y1 = y0 + Math.ceil(wLogical);
                if (batch.count * 4 + 4 > batch.coords.length) {
                    const bigger = new Float32Array(batch.coords.length * 2);
                    bigger.set(batch.coords);
                    batch.coords = bigger;
                }
                const o = batch.count * 4;
                batch.coords[o] = x0;
                batch.coords[o + 1] = y0;
                batch.coords[o + 2] = x1;
                batch.coords[o + 3] = y1;
                batch.count++;
                if (!batch.listed) {
                    batch.listed = true;
                    order.push(bkey);
                }
                curr[i * 4] = x0;
                curr[i * 4 + 1] = y0;
                curr[i * 4 + 2] = x1;
                curr[i * 4 + 3] = y1;
                visible++;
                // damage: union of the old and the new rectangle, but only when the flake
                // actually moved or changed bucket — a motionless flake repaints nothing.
                const moved = !hadPx || prev[i * 4] !== x0 || prev[i * 4 + 1] !== y0 ||
                    prev[i * 4 + 2] !== x1 || prev[i * 4 + 3] !== y1;
                if (moved) {
                    if (nClips < 512) {
                        const cx0 = hadPx ? Math.min(x0, prev[i * 4]) : x0;
                        const cy0 = hadPx ? Math.min(y0, prev[i * 4 + 1]) : y0;
                        const cx1 = hadPx ? Math.max(x1, prev[i * 4 + 2]) : x1;
                        const cy1 = hadPx ? Math.max(y1, prev[i * 4 + 3]) : y1;
                        clips[nClips * 4] = cx0;
                        clips[nClips * 4 + 1] = cy0;
                        clips[nClips * 4 + 2] = cx1;
                        clips[nClips * 4 + 3] = cy1;
                        nClips++;
                    } else {
                        saturated = true;
                    }
                    dirty = true;
                }
            }
            // publish the batches in a stable order and swap the rect buffers
            const list = this._batchList || (this._batchList = []);
            list.length = 0;
            for (let i = 0; i < order.length; i++) {
                const batch = batches[order[i]];
                if (batch.count > 0 && batch.entry) {
                    batch.texture = batch.entry.texture;
                    batch.color = batch.entry.color;
                    list.push(batch);
                }
            }
            this._flakeContent.batches = list;
            const swap = this._prevRects;
            this._prevRects = curr;
            this._currRects = swap;
            if (!dirty) {
                if (actor.visible !== (visible > 0))
                    actor.visible = visible > 0;
                return;
            }
            actor.visible = visible > 0;
            if (!actor.visible || !actor.queue_redraw_with_clip || saturated) {
                this._flakeContent.invalidate();
                actor.queue_redraw();
                return;
            }
            // One small clip per moved flake — never a union. The union of a few hundred
            // uniformly spread flakes is the whole monitor, and the compositor then repaints
            // every window under the snow at full frame rate (measured: half a CPU core at
            // intensity 40). Clipped per flake, only the pixels a flake actually crosses
            // damage the frame: the shell's cost drops to a twentieth of that. Mtk.Rectangle
            // exists on Shell 46+, cairo.RectangleInt on 42-45; without either, the full frame
            // repaints as before. More than 512 moved flakes saturate the collector and fall
            // back to a full redraw — at that density the union is the screen anyway.
            this._flakeContent.invalidate();
            const W = actor.width;
            const H = actor.height;
            const pool = this._clipPool || (this._clipPool = []);
            let anyClip = false;
            let rectsOK = true;
            for (let c = 0; c < nClips && rectsOK; c++) {
                const rx0 = Math.max(0, clips[c * 4]);
                const ry0 = Math.max(0, clips[c * 4 + 1]);
                const rx1 = Math.min(W, clips[c * 4 + 2]);
                const ry1 = Math.min(H, clips[c * 4 + 3]);
                if (rx1 <= rx0 || ry1 <= ry0)
                    continue;
                let clip = pool[c];
                if (!clip) {
                    clip = this._newClipRect();
                    if (!clip) {
                        rectsOK = false;
                        break;
                    }
                    pool[c] = clip;
                }
                clip.x = rx0;
                clip.y = ry0;
                clip.width = rx1 - rx0;
                clip.height = ry1 - ry0;
                try {
                    actor.queue_redraw_with_clip(clip);
                    anyClip = true;
                } catch (e) {
                    rectsOK = false;
                }
            }
            if (!anyClip)
                actor.queue_redraw();
        }

        /** One reusable clip rectangle for the redraw queue, or null where neither exists. */
        _newClipRect() {
            try {
                if (Mtk && Mtk.Rectangle)
                    return new Mtk.Rectangle({x: 0, y: 0, width: 1, height: 1});
                if (cairo.RectangleInt)
                    return new cairo.RectangleInt({x: 0, y: 0, width: 1, height: 1});
            } catch (e) { /* no clip support: the caller repaints the whole actor */ }
            return null;
        }

                isInFullscreen() {
            const monitor = Main.layoutManager.monitors[this.index];
            return !!(monitor && monitor.inFullscreen);
        }

        _applyVisibility() {
            if (this._suspended || !this._wantVisible) {
                if (this.actor.visible)
                    this.actor.visible = false;
                return;
            }
            // A fullscreen window (video, game) gets no snow unless the user asked for it.
            const visible = this._overFullscreen || !this.isInFullscreen();
            if (this.actor.visible !== visible)
                this.actor.visible = visible;
        }

        _onNotifyVisible() {
            // The layout manager may force the actor visible again; we decide ourselves.
            if (this.actor.visible && (this._suspended || !this._wantVisible)) {
                this.actor.visible = false;
                return;
            }
            if (this.onVisibilityChanged)
                this.onVisibilityChanged();
        }

        setWantVisible(visible) {
            this._wantVisible = visible;
            this._applyVisibility();
        }

        /** Hide the layer while it must not be seen (overview, lock screen) without losing the snow. */
        setSuspended(suspended) {
            this._suspended = suspended;
            this._applyVisibility();
            if (suspended)
                this._syncHits([]);
        }

        setOverFullscreen(overFullscreen) {
            this._overFullscreen = overFullscreen;
            this._applyVisibility();
        }

        /** Settings changed (or a rebuild): repaint every group once on the next frame. */
        redraw() {
            this._forceRepaint = true;
        }

        /** Global (shell) coordinates -> scene coordinates. */
        toScene(gx, gy) {
            const m = this.monitor;
            return {x: gx - m.x, y: m.y + m.height - gy};
        }

        // ----- what the scene needs to know ------------------------------------------------

        _updatePointer() {
            const [gx, gy] = global.get_pointer();
            const m = this.monitor;
            const inside = gx >= m.x && gx < m.x + m.width && gy >= m.y && gy < m.y + m.height;
            const p = this.toScene(gx, gy);
            this.scene.setMouse(p.x, p.y, inside);
        }

        /**
         * The windows of this monitor, front ... back, in scene coordinates. Every window that
         * is on the screen and intersects the monitor counts: the ones that can carry snow get
         * a pile from the scene, all of them hide the snow behind them.
         */
        _pollWindows() {
            const actors = global.get_window_actors();     // bottom ... top
            const m = this.monitor;
            const list = [];
            const workspaceManager = global.workspace_manager;
            const activeWorkspace = workspaceManager.get_active_workspace();
            for (let i = actors.length - 1; i >= 0; i--) {
                const metaWindow = actors[i].meta_window;
                if (!metaWindow || metaWindow.minimized || metaWindow.is_fullscreen())
                    continue;
                if (!windowTypeIsSnowable(metaWindow))
                    continue;
                if (!metaWindow.is_on_all_workspaces() && metaWindow.get_workspace() !== activeWorkspace)
                    continue;
                if (metaWindow.get_wm_class() === 'gnome-extensions-app')
                    continue;    // our own preferences window
                const r = metaWindow.get_frame_rect();
                if (r.x >= m.x + m.width || r.x + r.width <= m.x || r.y >= m.y + m.height ||
                    r.y + r.height <= m.y)
                    continue;
                list.push({
                    id: metaWindow.get_id(),
                    rect: {
                        minX: r.x - m.x,
                        maxX: r.x + r.width - m.x,
                        minY: m.y + m.height - (r.y + r.height),
                        maxY: m.y + m.height - r.y,
                    },
                });
            }
            this.scene.pollWindows(list);
        }

        _syncFullscreen() {
            const fullscreen = this.isInFullscreen();
            if (fullscreen !== this._fullscreen) {
                this._fullscreen = fullscreen;
                this.scene.setFullscreen(fullscreen);
                this._applyVisibility();
            }
        }

        // ----- pointer targets ---------------------------------------------------------------

        _hitEvent(hit, event) {
            const scene = this.scene;
            const [gx, gy] = event.get_coords();
            const p = this.toScene(gx, gy);
            if (event.type() === Clutter.EventType.BUTTON_PRESS) {
                if (event.get_button() !== 1)
                    return Clutter.EVENT_PROPAGATE;
                return scene.press(p.x, p.y) ? Clutter.EVENT_STOP : Clutter.EVENT_PROPAGATE;
            }
            if (!scene.dragOwner)
                return Clutter.EVENT_PROPAGATE;
            if (event.type() === Clutter.EventType.MOTION)
                scene.drag(p.x, p.y);
            else
                scene.release(p.x, p.y);
            return Clutter.EVENT_STOP;
        }

        _newHit() {
            const actor = new St.Widget({reactive: true, name: 'snowTaleHit'});
            actor.connectObject(
                'button-press-event', (a, e) => this._hitEvent(null, e),
                'motion-event', (a, e) => this._hitEvent(null, e),
                'button-release-event', (a, e) => this._hitEvent(null, e),
                this);
            this.actor.add_child(actor);
            actor.visible = false;
            // On X11 the shell only receives the pointer inside its input region: the targets
            // must be part of it (on Wayland the compositor gets every event anyway).
            Main.layoutManager.trackChrome(actor, {
                affectsInputRegion: true,
                affectsStruts: false,
                trackFullscreen: false,
            });
            return {actor, x: 0, y: 0, w: 0, h: 0, visible: false};
        }

        /** Keeps one transparent pointer target per rectangle the scene lists. */
        _syncHits(regions) {
            const height = this.scene.height;
            while (this._hits.length < regions.length)
                this._hits.push(this._newHit());
            for (let i = 0; i < this._hits.length; i++) {
                const hit = this._hits[i];
                const r = regions[i];
                if (!r) {
                    if (hit.visible) {
                        hit.actor.visible = false;
                        hit.visible = false;
                    }
                    continue;
                }
                // Scene coordinates (y up) -> the actor's (y down); rounded so a target that
                // jitters by a fraction of a pixel does not move the X11 input region.
                const x = Math.round(r.x);
                const y = Math.round(height - r.y - r.h);
                const w = Math.max(1, Math.round(r.w));
                const h = Math.max(1, Math.round(r.h));
                if (x !== hit.x || y !== hit.y) {
                    hit.actor.set_position(x, y);
                    hit.x = x;
                    hit.y = y;
                }
                if (w !== hit.w || h !== hit.h) {
                    hit.actor.set_size(w, h);
                    hit.w = w;
                    hit.h = h;
                }
                if (!hit.visible) {
                    hit.actor.visible = true;
                    hit.visible = true;
                }
            }
        }

        // ----- frame -------------------------------------------------------------------------

        /** One step of this monitor: pointer, windows, the scene, its actors, its pointer targets. */
        frame(dt) {
            this._updatePointer();
            // The window poll is expensive (it walks every window actor); the scene itself
            // expects it no faster than the macOS app's 30 Hz window poll.
            const t = this.scene.t;
            if (t - (this._lastPollT || 0) >= 1 / 30 || this._lastPollT === undefined) {
                this._lastPollT = t;
                this._pollWindows();
            }
            this._syncFullscreen();
            this.scene.step(dt);
            // The group bookkeeping (a dozen rect/sig computations) is decided by the same
            // 30 Hz ceiling the repaints obey — running it faster never changes a decision.
            if (t - (this._lastGroupsT || 0) >= 1 / 30 || this._lastGroupsT === undefined) {
                this._lastGroupsT = t;
                this._updateGroups();
            }
            this._updateFlakes();
            // Pointer targets are for the human hand; 10 Hz is plenty and saves a pile of
            // small object allocations per frame.
            if (t - (this._lastHitsT || 0) >= 0.1 || this._lastHitsT === undefined) {
                this._lastHitsT = t;
                this._syncHits(this.scene.hitRegions());
            }
        }

        destroy() {
            this.onVisibilityChanged = null;
            this.scene.destroy();
            this.actor.disconnectObject(this);
            for (let i = 0; i < this._groups.length; i++)
                this._groups[i].layer.disconnect();
            this._groups = [];
            this._batches = null;
            this._batchList = null;
            this._texCache = null;
            this._prevRects = null;
            this._currRects = null;
            if (this._flakeActor) {
                this._flakeActor.set_content(null);
                this._flakeActor = null;
            }
            if (this._flakeContent) {
                this._flakeContent.batches = null;
                this._flakeContent = null;
            }
            for (let i = 0; i < this._hits.length; i++)
                Main.layoutManager.untrackChrome(this._hits[i].actor);
            this._hits = [];
            Main.layoutManager.removeChrome(this.actor);
            this.actor.destroy();
            this.actor = null;
            this.sim = null;
        }
    };

    /** The top-bar snowflake and its menu. */
    var SnowTaleIndicator = GObject.registerClass(class SnowTaleIndicator extends PanelMenu.Button {
        _init(controller) {
            super._init(0.0, 'SnowTale', false);
            this._controller = controller;
            this.add_style_class_name('snowtale-indicator');

            const iconFile = iconsDir.get_child('snowflake-symbolic.svg');
            this._icon = new St.Icon({
                gicon: new Gio.FileIcon({ file: iconFile }),
                icon_size: 16,
            });
            this.add_child(this._icon);

            this._switchItem = new PopupMenu.PopupSwitchMenuItem(_('Snowing'), false);
            this._switchItem.connectObject('toggled', (item, state) => {
                this._controller.setEnabled(state);
            }, this);
            this.menu.addMenuItem(this._switchItem);
            this.menu.addMenuItem(new PopupMenu.PopupSeparatorMenuItem());

            this._soundItem = new PopupMenu.PopupSwitchMenuItem(_('Sound effects'), false);
            this._soundItem.connectObject('toggled', (item, state) => {
                this._controller.setSoundEffects(state);
            }, this);
            this.menu.addMenuItem(this._soundItem);

            this._visitItem = this.menu.addAction(_('Send a buddy to another display'),
                () => this._controller.sendVisitNow());
            this.menu.addMenuItem(new PopupMenu.PopupSeparatorMenuItem());

            this._monitorsItem = new PopupMenu.PopupSubMenuMenuItem(_('Monitors'));
            this.menu.addMenuItem(this._monitorsItem);
            this.menu.addMenuItem(new PopupMenu.PopupSeparatorMenuItem());

            this.menu.addAction(_('Preferences…'), () => this._controller.openPrefs());
            this.menu.addMenuItem(new PopupMenu.PopupMenuItem(_('SnowTale · falling snow, snowballs and Christmas buddies'), {
                reactive: false,
                activate: false,
            }));

            this.menu.connectObject('open-state-changed', (menu, open) => {
                if (open)
                    this.refreshMonitorMenu();
            }, this);
        }

        syncEnabled(enabled) {
            this._switchItem.setToggleState(enabled);
        }

        syncSoundEffects(enabled) {
            this._soundItem.setToggleState(enabled);
        }

        /** The visit item is there when buddies can actually go somewhere. */
        syncVisitable(visitable) {
            this._visitItem.visible = visitable;
        }

        refreshMonitorMenu() {
            const submenu = this._monitorsItem.menu;
            const monitors = this._controller.getMonitors();
            const connectors = monitors.map(m => m.connector);
            const selection = MonitorSel.resolve(this._controller.getMonitorsSetting(), connectors);
            let all = monitors.length > 0;
            for (let i = 0; i < selection.length; i++) {
                if (!selection[i])
                    all = false;
            }

            submenu.removeAll();
            const allItem = new SnowToggleItem(_('All monitors'));
            allItem.setOrnament(all ? Ornament.CHECK : Ornament.NONE);
            allItem.connectObject('toggled', () => {
                this._controller.setMonitors(all ? MonitorSel.selectNone() : MonitorSel.selectAll());
            }, allItem);
            submenu.addMenuItem(allItem);

            for (let i = 0; i < monitors.length; i++) {
                const info = monitors[i];
                const item = new SnowToggleItem(monitorLabel(info));
                item.setOrnament(selection[i] ? Ornament.CHECK : Ornament.NONE);
                item.connectObject('toggled', () => this._controller.toggleMonitor(info.connector), item);
                submenu.addMenuItem(item);
            }
        }
    });

    /** Owns the views (one scene per selected monitor), the animation driver and the indicator. */
    var SnowTale = class SnowTale {
        constructor() {
            // Field initialisation only — destroy() must be safe even if start() fails half-way.
            this._settings = getSettings();
            this._snapshot = readSnapshot(this._settings);
            this._atlas = SnowRender.createAtlas();
            this._views = [];
            this._connectors = [];
            this._indicator = null;
            this._timeline = null;
            this._timeoutId = 0;
            this._watchdogId = 0;
            this._running = false;
            this._frames = 0;
            this._overviewShown = false;
            this._shield = null;
            this._shieldUp = false;
            this._alive = true;
            this._startupWatch = null;
            this._connectorRetryId = 0;
            this._connectorAttempts = 0;
            this._seed = 1;
            this._pacer = new SnowSim.FramePacer(this.frameRate());
            this._audio = null;
            this._lastCommandSerial = -1;
            this._fullscreenHidden = null;
            this._statElapsed = 0;
            this._statDirty = false;
            // The counters of the whole computer (the preferences window shows them).
            this._flakesToday = 0;
            this._snowmenBuilt = this._snapshot.snowmenBuilt;
            this._plowTrips = this._snapshot.plowTrips;

            this._crew = Buddies.createCoordinator({
                settings: () => this._snapshot,
                log: message => log(`[SnowTale] ${message}`),
            });
            this._scheduler = Festive.createScheduler({
                scenes: () => this.liveScenes(),
                settings: () => this._snapshot,
                log: message => log(`[SnowTale] ${message}`),
            });
        }

        frameRate() {
            // 🍃 省电模式 halves the frame rate of the macOS app (60 -> 30).
            return this._snapshot.saveBattery ? Math.min(30, this._snapshot.fps) : this._snapshot.fps;
        }

        start() {
            const settings = this._settings;
            // Like the macOS app, most adjustments are per-launch (spec-panel-audio §1.1/1.2):
            // only the sound switch, the display selection, the crew and the visit settings,
            // the music playlist and the statistics survive an extension restart.
            const persisted = ['enabled', 'sound-effects', 'monitors', 'buddy-visiting',
                'buddy-visit-pace', 'buddies-enabled', 'buddy-counts', 'music-paths',
                'stats-day', 'flakes-today', 'snowmen-built', 'plow-trips'];
            for (const k of SnowCfg.KEYS) {
                if (k.chrome || persisted.indexOf(k.key) !== -1)
                    continue;
                try {
                    const v = settings.get_default_value(k.key);
                    if (v)
                        settings.set_value(k.key, v);
                } catch (e) { /* a key missing from an older schema is not fatal */ }
            }
            this._snapshot = readSnapshot(settings);
            const reconfigure = () => this._reconfigure();
            settings.connectObject(
                'changed::intensity', reconfigure,
                'changed::fps', reconfigure,
                'changed::flake-scale', reconfigure,
                'changed::wind', reconfigure,
                'changed::drift-depth', reconfigure,
                'changed::snow-on-windows', reconfigure,
                'changed::snowballs', reconfigure,
                'changed::save-battery', reconfigure,
                'changed::garlands', reconfigure,
                'changed::garland-preset', reconfigure,
                'changed::garland-twinkle', reconfigure,
                'changed::trees', reconfigure,
                'changed::tree-placement', reconfigure,
                'changed::jingle', reconfigure,
                'changed::santa-with-reindeer', reconfigure,
                'changed::reindeer-interval', reconfigure,
                'changed::auto-plow', reconfigure,
                'changed::sweep-interval', reconfigure,
                'changed::plow-style', () => this._plowStyleChanged(),
                'changed::plow-speed', () => this._plowStyleChanged(),
                'changed::plow-live-preview', () => this._plowStyleChanged(),
                'changed::buddies-enabled', () => {
                    this._reconfigure();
                    this._crew.setEnabled(this._snapshot.dockBuddyEnabled);
                },
                'changed::buddy-counts', () => {
                    this._reconfigure();
                    this._crew.settleCrew('the crew changed');
                },
                'changed::buddy-visiting', () => {
                    this._reconfigure();
                    this._crew.resetDeadlines();
                },
                'changed::buddy-visit-pace', () => {
                    this._reconfigure();
                    this._crew.resetDeadlines();
                },
                'changed::monitors', () => this._onMonitorsSettingChanged(),
                'changed::enabled', () => this._syncEnabled(),
                'changed::over-fullscreen', () => this._syncOverFullscreen(),
                'changed::show-indicator', () => this._syncIndicator(),
                'changed::sound-effects', () => this._syncSoundEffects(),
                'changed::command-serial', () => this._onCommand(),
                this);
            Main.layoutManager.connectObject('monitors-changed', () => {
                this._cancelConnectorRetry();
                this._connectorAttempts = 0;
                this._rebuildViews();
                this._fetchConnectorNames();
            }, this);
            Main.overview.connectObject(
                'showing', () => this._setOverviewShown(true),
                'hiding', () => this._setOverviewShown(false),
                this);
            global.workspace_manager.connectObject('active-workspace-changed', () => {
                // Windows that move right after the switch do so silently (no snow thrown off).
                this._eachView(view => view.scene.noteWorkspaceSwitch());
            }, this);
            // Main.screenShield is null when the session cannot lock (no logind or GDM, or locking
            // disabled in the lockdown settings): such sessions have no lock screen at all.
            this._shield = Main.screenShield;
            if (this._shield) {
                this._shield.connectObject(
                    'active-changed', () => this._syncShield(),
                    'locked-changed', () => this._syncShield(),
                    this);
            }

            this._overviewShown = Main.overview.visible;
            this._shieldUp = this._isShieldUp();

            this._resetDailyCounters();
            this._rebuildViews();
            this._fetchConnectorNames();

            this._audio = SnowAudio.create({
                settings,
                dir: extDir,
                log: message => log(`[SnowTale] ${message}`),
                logError,
                onMusicChanged: state => this._onMusicChanged(state),
            });
            this._onMusicChanged(this._audio.music.state);

            const stale = Main.panel.statusArea && Main.panel.statusArea[ROLE];
            if (stale)
                stale.destroy();
            this._indicator = new SnowTaleIndicator(this);
            Main.panel.addToStatusArea(ROLE, this._indicator);
            this._indicator.syncEnabled(settings.get_boolean('enabled'));
            this._indicator.syncSoundEffects(settings.get_boolean('sound-effects'));
            this._syncVisitable();

            this._syncOverFullscreen();
            this._syncEnabled();
            this._syncIndicator();
            this._lastCommandSerial = settings.get_int('command-serial');
        }

        // ----- API used by the menu ------------------------------------------------------

        getMonitorsSetting() {
            return this._settings.get_string('monitors');
        }

        /** All connected monitors: [{ index, connector, primary, width, height }]. */
        getMonitors() {
            const layoutManager = Main.layoutManager;
            const monitors = layoutManager.monitors || [];
            const out = [];
            for (let i = 0; i < monitors.length; i++) {
                out.push({
                    index: i,
                    connector: this._connectors[i] || `monitor-${i}`,
                    primary: i === layoutManager.primaryIndex,
                    width: monitors[i].width,
                    height: monitors[i].height,
                });
            }
            return out;
        }

        setEnabled(enabled) {
            this._settings.set_boolean('enabled', enabled);
        }

        setMonitors(value) {
            this._settings.set_string('monitors', value);
        }

        toggleMonitor(connector) {
            const connectors = this.getMonitors().map(m => m.connector);
            this.setMonitors(MonitorSel.toggle(this.getMonitorsSetting(), connector, connectors));
        }

        setSoundEffects(enabled) {
            this._settings.set_boolean('sound-effects', enabled);
        }

        openPrefs() {
            openPrefs();
        }

        // ----- views ---------------------------------------------------------------------

        /**
         * Index of the connected monitor with the given connector name, or -1. Works without any
         * D-Bus round trip, so a persisted selection can be applied during the shell start-up.
         */
        _indexOfConnector(name) {
            try {
                const manager = global.backend.get_monitor_manager();
                if (manager && typeof manager.get_monitor_for_connector === 'function') {
                    const index = manager.get_monitor_for_connector(name);
                    if (index >= 0)
                        return index;
                }
            } catch (e) {
                // Fall back to the names read over D-Bus.
            }
            return this._connectors.indexOf(name);
        }

        /**
         * Reads the connector names (for the labels in the menu and the preferences) in the
         * background from the shell's public org.gnome.Mutter.DisplayConfig API. The shell exports
         * that name only after its start-up, so a failed call is retried a few times. Nothing here
         * blocks the main loop.
         */
        _fetchConnectorNames() {
            const count = (Main.layoutManager.monitors || []).length;
            if (count === 0)
                return;
            Gio.DBus.session.call(
                'org.gnome.Mutter.DisplayConfig', '/org/gnome/Mutter/DisplayConfig',
                'org.gnome.Mutter.DisplayConfig', 'GetCurrentState',
                null, null, Gio.DBusCallFlags.NO_AUTO_START, 2000, null,
                (bus, result) => {
                    let names = null;
                    try {
                        const reply = bus.call_finish(result);
                        names = MonitorSel.connectorsFromDisplayState(reply.recursiveUnpack()[2], count);
                    } catch (e) {
                        names = null;
                    }
                    if (!this._alive)
                        return;
                    if (names !== null) {
                        this._connectorAttempts = 0;
                        this._applyConnectorNames(names);
                    } else if (this._connectorAttempts < CONNECTOR_ATTEMPTS) {
                        this._connectorAttempts++;
                        const delay = CONNECTOR_RETRY_MS * this._connectorAttempts;
                        this._cancelConnectorRetry();
                        this._connectorRetryId = GLib.timeout_add(
                            GLib.PRIORITY_DEFAULT, delay, () => {
                                this._connectorRetryId = 0;
                                this._fetchConnectorNames();
                                return GLib.SOURCE_REMOVE;
                            });
                    }
                });
        }

        _cancelConnectorRetry() {
            if (this._connectorRetryId) {
                GLib.source_remove(this._connectorRetryId);
                this._connectorRetryId = 0;
            }
        }

        _applyConnectorNames(names) {
            const monitors = Main.layoutManager.monitors || [];
            if (!Array.isArray(names) || names.length !== monitors.length)
                return;
            const connectors = names.map((name, i) => name || `monitor-${i}`);
            const changed = connectors.length !== this._connectors.length ||
                connectors.some((name, i) => name !== this._connectors[i]);
            this._connectors = connectors;
            if (!changed)
                return;
            this._rebuildViews();
            if (this._indicator && this._indicator.menu.isOpen)
                this._indicator.refreshMonitorMenu();
        }

        _makeView(index, connector, monitor) {
            const view = new SnowView(index, connector, monitor, this._settings, this._snapshot, this._atlas,
                this._seed++);
            view.onVisibilityChanged = () => this._updateTimeline();
            view.setOverFullscreen(this._settings.get_boolean('over-fullscreen'));
            view.setSuspended(this._overviewShown || this._shieldUp);
            view.setWantVisible(this._settings.get_boolean('enabled'));
            view.applySimSettings();
            view.scene.onStatsChanged = kind => this._onStatsChanged(kind);
            view.scene.onSound = name => this._audio && this._audio.playSound(name);
            return view;
        }

        _rebuildViews() {
            const layoutManager = Main.layoutManager;
            const monitors = layoutManager.monitors || [];
            const selection = MonitorSel.resolveByIndex(
                this.getMonitorsSetting(), monitors.length, name => this._indexOfConnector(name));
            const connectors = this.getMonitors().map(m => m.connector);
            const old = this._views;
            const views = [];
            let sceneSetChanged = false;

            try {
                for (let i = 0; i < monitors.length; i++) {
                    if (!selection[i])
                        continue;
                    const previous = old[i];
                    if (previous && previous.connector === connectors[i] && previous.matchesGeometry(monitors[i])) {
                        views[i] = previous;
                        continue;
                    }
                    views[i] = this._makeView(i, connectors[i], monitors[i]);
                    sceneSetChanged = true;
                }
            } catch (e) {
                for (let i = 0; i < views.length; i++) {
                    if (views[i] && views[i] !== old[i])
                        views[i].destroy();
                }
                throw e;
            }

            for (let i = 0; i < old.length; i++) {
                if (old[i] && old[i] !== views[i]) {
                    old[i].destroy();
                    sceneSetChanged = true;
                }
            }
            this._views = views;
            if (sceneSetChanged)
                this._crew.setScenes(this.liveScenes());
            this._updateTimeline();
            // One crew for the whole computer: it is split over the selected monitors again.
            this._crew.settleCrew('the monitors changed');
            this._syncVisitable();
        }

        _destroyViews() {
            for (let i = 0; i < this._views.length; i++) {
                if (this._views[i])
                    this._views[i].destroy();
            }
            this._views = [];
        }

        _eachView(callback) {
            for (let i = 0; i < this._views.length; i++) {
                if (this._views[i])
                    callback(this._views[i]);
            }
        }

        /** The scenes that run and are not under a fullscreen window — where things happen. */
        liveScenes() {
            const out = [];
            this._eachView(view => {
                if (view.actor && view.actor.visible && !view.scene.fullscreen && !view.scene.paused) {
                    view.scene.monitorIndex = view.index;
                    out.push(view.scene);
                }
            });
            return out;
        }

        // ----- settings ------------------------------------------------------------------

        _applySnapshot() {
            this._eachView(view => {
                view.scene.settings = this._snapshot;
                view.scene.applySettings();
                view.applySimSettings();
                view.redraw();
            });
            this._pacer.setFps(this.frameRate());
        }

        _reconfigure() {
            this._snapshot = readSnapshot(this._settings);
            this._applySnapshot();
        }

        _plowStyleChanged() {
            this._reconfigure();
            if (!this._snapshot.plowLivePreview)
                return;
            this._eachView(view => {
                if (view.actor && view.actor.visible) {
                    view.scene.festive.previewPlowStyle();
                    view.scene.festive.syncPlowSpeed();
                }
            });
        }

        _onMonitorsSettingChanged() {
            this._rebuildViews();
            if (this._indicator && this._indicator.menu.isOpen)
                this._indicator.refreshMonitorMenu();
        }

        _syncEnabled() {
            const enabled = this._settings.get_boolean('enabled');
            // ⏸ 暂停 empties everything; so does ▶ 继续, with a fresh start (MultiDisplay.swift:1286-1322).
            this._eachView(view => {
                view.scene.clearAll();
                view.scene.paused = !enabled;
                view.setWantVisible(enabled);
            });
            if (this._indicator)
                this._indicator.syncEnabled(enabled);
        }

        _setSuspended(suspended) {
            this._eachView(view => view.setSuspended(suspended));
        }

        _syncOverFullscreen() {
            const value = this._settings.get_boolean('over-fullscreen');
            this._eachView(view => view.setOverFullscreen(value));
        }

        _syncIndicator() {
            if (this._indicator)
                this._indicator.container.visible = this._settings.get_boolean('show-indicator');
        }

        _syncSoundEffects() {
            if (this._indicator)
                this._indicator.syncSoundEffects(this._settings.get_boolean('sound-effects'));
        }

        /** 全屏省电中: every selected monitor shows a fullscreen window and none gets snow over it. */
        _syncFullscreenHidden() {
            let all = true;
            let any = false;
            this._eachView(view => {
                any = true;
                if (view._overFullscreen || !view.isInFullscreen())
                    all = false;
            });
            const hidden = any && all && this._settings.get_boolean('enabled');
            if (hidden === this._fullscreenHidden)
                return;
            this._fullscreenHidden = hidden;
            this._settings.set_boolean('fullscreen-hidden', hidden);
        }

        _syncVisitable() {
            if (this._indicator)
                this._indicator.syncVisitable(this.liveScenes().length >= 2);
        }

        _setOverviewShown(shown) {
            if (this._overviewShown === shown)
                return;
            this._overviewShown = shown;
            this._setSuspended(shown || this._shieldUp);
        }

        _isShieldUp() {
            const shield = this._shield;
            return !!shield && (shield.active || shield.locked);
        }

        _syncShield() {
            const up = this._isShieldUp();
            if (this._shieldUp === up)
                return;
            this._shieldUp = up;
            // The layers are hidden (not only covered) while the screen is locked.
            this._setSuspended(up || this._overviewShown);
        }

        // ----- statistics and sound ------------------------------------------------------

        /** A new day starts the ❄️ counter at zero (ConfigAndStats.swift:93-95, 135). */
        _resetDailyCounters() {
            const today = GLib.DateTime.new_now_local().format('%Y-%m-%d');
            this._flakesToday = this._snapshot.statsDay === today ? this._snapshot.flakesToday : 0;
            this._lastFlakesSum = 0;
            if (this._snapshot.statsDay !== today) {
                this._settings.set_string('stats-day', today);
                this._settings.set_int('flakes-today', 0);
            }
        }

        _onStatsChanged(kind) {
            if (kind === 'snowman')
                this._snowmenBuilt++;
            else if (kind === 'plow')
                this._plowTrips++;
            // 'flakes' need no counting here: the scene's flakesToday moves with them and
            // _flushStats reads the per-scene totals.
            this._statDirty = true;
        }

        _flushStats(dt) {
            this._statElapsed += dt;
            if (this._statElapsed < STATS_FLUSH_S || !this._alive)
                return;
            this._statElapsed = 0;
            const settings = this._settings;
            let changed = false;
            // Flakes: the scenes count what landed since their creation; add the delta of the
            // sum (rebuilt scenes reset their count, so never subtract backwards).
            let sum = 0;
            this._eachView(view => { sum += view.scene.stats.flakesToday; });
            if (sum !== this._lastFlakesSum) {
                this._flakesToday += sum - this._lastFlakesSum;
                this._lastFlakesSum = sum;
            }
            if (this._flakesToday !== this._snapshot.flakesToday) {
                this._snapshot.flakesToday = this._flakesToday;
                settings.set_int('flakes-today', this._flakesToday);
                settings.set_string('stats-day', GLib.DateTime.new_now_local().format('%Y-%m-%d'));
                changed = true;
            }
            if (this._statDirty) {
                this._statDirty = false;
                settings.set_int('snowmen-built', this._snowmenBuilt);
                settings.set_int('plow-trips', this._plowTrips);
                changed = true;
            }
            if (changed)
                log(`[SnowTale] stats: ${this._flakesToday} flakes today, ${this._snowmenBuilt} snowmen, ${this._plowTrips} plow trips`);
        }

        _onMusicChanged(state) {
            // While the music plays the buddies dance and the garlands twinkle faster.
            this._snapshot.musicPlaying = state === 'playing';
        }

        // ----- commands from the preferences window ---------------------------------------

        /** The scene under the pointer — where the preferences window was clicked. */
        _sceneUnderPointer() {
            const [gx, gy] = global.get_pointer();
            let found = null;
            this._eachView(view => {
                const m = view.monitor;
                if (!found && gx >= m.x && gx < m.x + m.width && gy >= m.y && gy < m.y + m.height)
                    found = view.scene;
            });
            return found;
        }

        _eachLive(callback) {
            const scenes = this.liveScenes();
            for (let i = 0; i < scenes.length; i++)
                callback(scenes[i], scenes[i].monitorIndex);
        }

        /** 🦌 放飞 / 🎅 圣诞老人驾临: on every monitor at once (TimedEventScheduler.fly). */
        _fly(santa, forced) {
            this._eachLive(scene => scene.festive.fly(santa, forced));
        }

        _onCommand() {
            const settings = this._settings;
            const serial = settings.get_int('command-serial');
            if (serial === this._lastCommandSerial)
                return;
            this._lastCommandSerial = serial;
            const command = settings.get_string('command');
            if (!command)
                return;
            const music = this._audio && this._audio.music;
            if (command.startsWith('music-')) {
                if (!music)
                    return;
                if (command === 'music-toggle')
                    music.toggle();
                else if (command === 'music-next')
                    music.next();
                else if (command === 'music-prev')
                    music.prev();
                else if (command.startsWith('music-play:'))
                    music.play(parseInt(command.slice(11), 10) || 0);
                return;
            }
            switch (command) {
            case 'music':
                // The music keys themselves changed; the audio object watches them directly.
                break;
            case 'shake':
                this._eachLive(scene => scene.festive.shakeItOff());
                break;
            case 'burst':
                this._eachLive(scene => scene.festive.snowBurst());
                break;
            case 'snowman':
                this._eachLive(scene => scene.balls.buildRandomSnowman());
                break;
            case 'sweep':
                // 🚜 立即铲雪: every monitor that is not being cleared right now.
                this._eachLive(scene => {
                    if (!scene.festive.isCleaning())
                        scene.festive.sweep(true);
                });
                break;
            case 'plow-preview':
                // 预览涂装: one sweep across the primary monitor, enough to show the livery.
                this._eachLive((scene, index) => {
                    if (index === Main.layoutManager.primaryIndex && !scene.festive.isCleaning())
                        scene.festive.sweep(true);
                });
                break;
            case 'fly':
                this._fly(this._snapshot.santaWithReindeer, false);
                break;
            case 'santa':
                this._fly(true, true);
                break;
            case 'visit': {
                const here = this.liveScenes().indexOf(this._sceneUnderPointer());
                const visit = this._crew.sendVisitNow(here);
                let message;
                if (visit) {
                    const to = typeof visit.to === 'number' ? visit.to : (visit.to ? visit.to.index : -1);
                    const kind = typeof visit.kind === 'number' ? visit.kind : (visit.from ? visit.from.index : 0);
                    message = `${Buddies.TITLES[kind] || ''} 打伞飞往 ${_('Display')} ${to + 1}`;
                } else {
                    message = this.liveScenes().length < 2
                        ? _('Another display is taken by a fullscreen app')
                        : _('No buddy can leave right now, try again in a moment');
                }
                settings.set_int('visit-message-serial', settings.get_int('visit-message-serial') + 1);
                settings.set_string('visit-message', message);
                break;
            }
            case 'tree-add':
                this._eachLive(scene => scene.festive.addTree());
                break;
            case 'tree-clear':
                this._eachView(view => view.scene.festive.clearTrees());
                break;
            default:
                log(`[SnowTale] unknown command from the preferences window: ${command}`);
            }
        }

        sendVisitNow() {
            const settings = this._settings;
            settings.set_string('command', 'visit');
            settings.set_int('command-serial', settings.get_int('command-serial') + 1);
        }

        // ----- animation driver ----------------------------------------------------------

        _ensureTimeline() {
            if (this._timeline !== null)
                return this._timeline;
            let timeline = null;
            try {
                // Driven by the frame clock of the stage: one 'new-frame' per composited frame.
                timeline = new Clutter.Timeline({
                    duration: TIMELINE_DURATION_MS,
                    repeat_count: -1,
                    actor: global.stage,
                });
                timeline.connectObject('new-frame', () => this._onFrame(), this);
            } catch (e) {
                logError(e, '[SnowTale] cannot create a timeline, using a timer instead');
                timeline = null;
            }
            this._timeline = timeline;
            return timeline;
        }

        _startTimeout() {
            if (this._timeoutId)
                return;
            const interval = Math.max(1, Math.round(1000 / this._pacer.fps));
            this._timeoutId = GLib.timeout_add(GLib.PRIORITY_DEFAULT, interval, () => {
                this._onFrame();
                return GLib.SOURCE_CONTINUE;
            });
        }

        _stopTimeout() {
            if (this._timeoutId) {
                GLib.source_remove(this._timeoutId);
                this._timeoutId = 0;
            }
        }

        _startWatchdog() {
            this._stopWatchdog();
            // The stage does not animate until the shell has finished starting up.
            if (Main.layoutManager._startingUp) {
                this._startupWatch = () => {
                    this._startupWatch = null;
                    if (this._running)
                        this._startWatchdog();
                };
                Main.layoutManager.connectObject('startup-complete', this._startupWatch, this);
                return;
            }
            this._frames = 0;
            this._watchdogId = GLib.timeout_add(GLib.PRIORITY_DEFAULT, WATCHDOG_MS, () => {
                this._watchdogId = 0;
                if (this._running && this._timeline && this._frames === 0) {
                    log('[SnowTale] the timeline delivers no frames, using a timer instead');
                    this._releaseTimeline();
                    this._startTimeout();
                }
                return GLib.SOURCE_REMOVE;
            });
        }

        _stopWatchdog() {
            if (this._startupWatch) {
                Main.layoutManager.disconnectObject(this._startupWatch);
                this._startupWatch = null;
            }
            if (this._watchdogId) {
                GLib.source_remove(this._watchdogId);
                this._watchdogId = 0;
            }
        }

        _releaseTimeline() {
            if (!this._timeline)
                return;
            this._timeline.stop();
            this._timeline.disconnectObject(this);
            this._timeline = null;
        }

        _onFrame() {
            this._frames++;
            const dt = this._pacer.tick(GLib.get_monotonic_time());
            if (dt <= 0)
                return;
            // Only visible views are simulated (hidden ones simply freeze and resume later).
            let visitable = 0;
            this._eachView(view => {
                if (!view.actor.visible)
                    return;
                view.frame(dt);

                if (!view.scene.fullscreen)
                    visitable++;
            });
            // One clock for the whole computer: the crew's visits and the timed events
            // (meteors, plow trips, Santa's flights) are decided once for all monitors.
            const live = this.liveScenes();
            if (live.length > 0) {
                this._crew.tick(dt);
                this._scheduler.tick(dt);
            }
            if (this._indicator)
                this._indicator.syncVisitable(visitable >= 2);
            this._flushStats(dt);
        }

        _updateTimeline() {
            let running = !this._shieldUp;
            if (running) {
                running = false;
                this._eachView(view => {
                    if (view.actor.visible)
                        running = true;
                });
            }
            // The crew is placed when the views are built, but at that moment they are often
            // still hidden (the shell is starting up, the overview is open) — and then
            // liveScenes() is empty and nobody ever spawns. Re-place the crew whenever the
            // set of live scenes changes (a monitor comes back, the overview closes).
            const live = this.liveScenes();
            const prev = this._crewSceneSet || [];
            if (live.length !== prev.length || live.some((sc, i) => sc !== prev[i])) {
                this._crewSceneSet = live;
                this._crew.setScenes(live);
                this._crew.settleCrew('a display became visible');
                this._syncVisitable();
            }
            this._syncFullscreenHidden();
            if (running === this._running)
                return;
            this._running = running;
            if (running) {
                this._pacer.reset();
                const timeline = this._ensureTimeline();
                if (timeline) {
                    timeline.start();
                    this._startWatchdog();
                } else {
                    this._startTimeout();
                }
            } else {
                this._releaseTimeline();
                this._stopTimeout();
                this._stopWatchdog();
            }
        }

        destroy() {
            this._alive = false;
            this._running = false;
            this._cancelConnectorRetry();
            this._releaseTimeline();
            this._stopTimeout();
            this._stopWatchdog();

            this._settings.disconnectObject(this);
            Main.layoutManager.disconnectObject(this);
            Main.overview.disconnectObject(this);
            global.workspace_manager.disconnectObject(this);
            if (this._shield)
                this._shield.disconnectObject(this);
            this._shield = null;

            this._destroyViews();
            this._crew.setScenes([]);

            if (this._audio) {
                this._audio.destroy();
                this._audio = null;
            }

            const indicator = this._indicator;
            this._indicator = null;
            if (indicator) {
                indicator.destroy();
                if (Main.panel.statusArea && Main.panel.statusArea[ROLE] === indicator)
                    delete Main.panel.statusArea[ROLE];
            }
            this._atlas = null;
        }
    };

    defined = {SnowTale, SnowView, SnowToggleItem, SnowTaleIndicator, createLayer, createExtension};
    return defined;

    /**
     * The object the shell enables and disables: enable() starts the snow, disable() stops
     * it and removes everything it created. GNOME 42's entry file hands it to the shell from
     * init(); on 45 and later the Extension class calls the same two methods.
     */
    function createExtension() {
        let controller = null;
        return {
            // Read-only, for Looking Glass / org.gnome.Shell.Eval; null while disabled.
            get controller() {
                return controller;
            },
            enable() {
                if (controller !== null)
                    return;
                controller = new SnowTale();
                try {
                    controller.start();
                } catch (e) {
                    controller.destroy();
                    throw e;
                }
            },
            disable() {
                if (controller === null)
                    return;
                controller.destroy();
                controller = null;
            },
        };
    }
}
