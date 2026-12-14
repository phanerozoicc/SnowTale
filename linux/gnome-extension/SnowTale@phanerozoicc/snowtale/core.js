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

    const {Clutter, GLib, Gio, GObject, Meta, St, Main, PanelMenu, PopupMenu} = deps;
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
     * The drawable of one scene: an actor of the given size (props) that calls
     * onDraw(cairo context, device pixels per logical pixel) whenever the shell repaints it,
     * plus redraw() to ask for that. This is the part that changed between shells: up to
     * GNOME Shell 45 an actor's content is a Clutter.Canvas, drawn at `scale` times the
     * monitor's size; since 46 that class no longer exists and the actor itself is an
     * St.DrawingArea whose cairo surface has the size the shell chooses for it.
     */
    function createLayer(owner, props, scale, onDraw) {
        if (typeof Clutter.Canvas === 'function') {
            const canvas = new Clutter.Canvas();
            canvas.connectObject('draw', (canvas, cr) => onDraw(cr, scale), owner);
            canvas.set_scale_factor(scale);
            canvas.set_size(props.width, props.height);
            const actor = new Clutter.Actor(props);
            actor.content = canvas;
            return {
                actor,
                redraw: () => canvas.invalidate(),
                disconnect: () => canvas.disconnectObject(owner),
            };
        }
        const area = new St.DrawingArea(props);
        area.connectObject('repaint', () => {
            const [w, h] = area.get_surface_size();
            const surfaceScale = w / props.width;
            const cr = area.get_context();
            cr.save();
            cr.scale(surfaceScale, h / props.height);   // the simulation runs in monitor coordinates
            onDraw(cr, surfaceScale);
            cr.restore();
        }, owner);
        return {
            actor: area,
            redraw: () => area.queue_repaint(),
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

            // Everything of this monitor in one actor directly above the windows: the layer
            // with the drawing, and the pointer targets above it.
            this.actor = new Clutter.Actor({
                name: 'snowTaleSnow',
                reactive: false,
                x: monitor.x,
                y: monitor.y,
                width,
                height,
            });
            this._layer = createLayer(this, {reactive: false, x: 0, y: 0, width, height},
                canvasScale(index, width, height), (cr, scale) => this._onDraw(cr, scale));
            this.actor.add_child(this._layer.actor);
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

        _onDraw(cr, scale) {
            try {
                // The scene draws with y upwards from the monitor's bottom edge.
                cr.save();
                cr.translate(0, this.scene.height);
                cr.scale(1, -1);
                this.scene.draw(cr);
                cr.restore();
                // The falling flakes have their own (y downwards) simulation.
                SnowRender.draw(cr, this._atlas, this.sim, scale);
            } catch (e) {
                logError(e, '[SnowTale] drawing a frame failed');
            }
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

        redraw() {
            this._layer.redraw();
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

        /** One step of this monitor: pointer, windows, the scene, its pointer targets, a redraw. */
        frame(dt) {
            this._updatePointer();
            this._pollWindows();
            this._syncFullscreen();
            this.scene.step(dt);
            this._syncHits(this.scene.hitRegions());
            this.redraw();
        }

        destroy() {
            this.onVisibilityChanged = null;
            this.scene.destroy();
            this.actor.disconnectObject(this);
            this._layer.disconnect();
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
