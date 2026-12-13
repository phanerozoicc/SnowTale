// SnowTale — silent falling snow for the GNOME Shell 42 desktop.
//
// Classic GNOME 42 extension module (GJS 1.72: `imports.*`, no ESM `import`).
//
//  - One Clutter.Actor with a Clutter.Canvas per selected monitor, added to the layout
//    manager just above the window layer: snow is painted over every normal window, but
//    below the top bar, the overview, the lock screen, app pop-up menus and dialogs.
//    The actor is not reactive, so clicks fall through to the windows underneath.
//  - A small snowflake in the top bar with a menu (snow on/off, monitors, preferences).
//
// The simulation (simulation.js), the monitor selection (monitorsel.js) and the cairo
// renderer (renderer.js) have no shell dependencies and are unit-tested with plain gjs.

'use strict';

const { Clutter, GLib, Gio, GObject, St } = imports.gi;
const Main = imports.ui.main;
const PanelMenu = imports.ui.panelMenu;
const PopupMenu = imports.ui.popupMenu;
const ExtensionUtils = imports.misc.extensionUtils;
const Gettext = imports.gettext;

const Me = ExtensionUtils.getCurrentExtension();
const SnowSim = Me.imports.simulation.SnowSim;
const SnowRender = Me.imports.renderer.SnowRender;
const MonitorSel = Me.imports.monitorsel.MonitorSel;

const DOMAIN = Me.metadata['gettext-domain'];
const ROLE = 'SnowTale';
// GNOME Shell 42 exports the ornament values on the module (PopupMenu.Ornament);
// PopupMenuBase.Ornament, which older shells had, is undefined there.
const Ornament = PopupMenu.PopupMenuBase.Ornament || PopupMenu.Ornament;

// At most this many device pixels are pushed per monitor and frame (a 4K monitor at scale 2
// is drawn at a lower resolution instead and let the shell scale it up).
const MAX_DEVICE_PIXELS = 6.5e6;
const TIMELINE_DURATION_MS = 3600000;   // ms; repeated forever (a whole hour fits easily)
const CONNECTOR_ATTEMPTS = 6;           // tries to read the monitor connector names after start-up
const CONNECTOR_RETRY_MS = 1000;       // first retry delay; grows with every failed attempt
const WATCHDOG_MS = 800;                 // no timeline frame within this time -> use a timer instead

let _settings = null;

function _(s) {
    return Gettext.dgettext(DOMAIN, s);
}

function getSettings() {
    // The extension module stays loaded while the extension is disabled, so the GSettings
    // object (and its change subscriptions) is created once and re-used.
    if (_settings === null)
        _settings = ExtensionUtils.getSettings();
    return _settings;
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

/** Snow on one monitor. */
var SnowView = class SnowView {
    constructor(index, connector, monitor, settings, atlas, seed) {
        this.index = index;
        this.connector = connector;
        this._settings = settings;
        this._atlas = atlas;
        this.onVisibilityChanged = null;
        this._wantVisible = false;     // the user wants snow on this monitor
        this._suspended = false;       // ... but the overview or the lock screen is up
        this._overFullscreen = false;

        const { x, y, width, height } = monitor;
        this.scale = canvasScale(index, width, height);

        this.sim = new SnowSim.Sim(seed);
        this.sim.resize(width, height);
        this._applySettings();

        this._canvas = new Clutter.Canvas();
        this._canvas.connectObject('draw', (canvas, cr, w, h) => this._onDraw(cr), this);
        this._canvas.set_scale_factor(this.scale);
        this._canvas.set_size(width, height);

        this.actor = new Clutter.Actor({
            name: 'snowTaleSnow',
            reactive: false,
            x,
            y,
            width,
            height,
        });
        this.actor.content = this._canvas;
        this.actor.connectObject('notify::visible', () => this._onNotifyVisible(), this);

        const layoutManager = Main.layoutManager;
        layoutManager.addChrome(this.actor, this._chromeParams());
        // Directly above the windows: under the overview, the screen shield, the top bar,
        // override-redirect app menus and modal dialogs.
        layoutManager.uiGroup.set_child_above_sibling(this.actor, global.window_group);
        this.actor.visible = false;
    }

    matchesGeometry(monitor) {
        return this.actor.x === monitor.x && this.actor.y === monitor.y &&
            this.actor.width === monitor.width && this.actor.height === monitor.height;
    }

    _chromeParams() {
        // trackFullscreen: the layout manager hides the actor while a window is fullscreen on
        // its monitor — exactly what we want unless the user wants snow over fullscreen windows.
        return {
            affectsInputRegion: false,
            affectsStruts: false,
            trackFullscreen: !this._overFullscreen,
        };
    }

    _applySettings() {
        const settings = this._settings;
        const intensity = settings.get_int('intensity');
        const count = Math.round(SnowSim.flakeTarget(intensity) *
            SnowSim.scaleForArea(this.sim.width, this.sim.height));
        this.sim.configure({
            count,
            intensity,
            flakeScale: settings.get_int('flake-scale') / 100,
            wind: settings.get_int('wind') / 100,
            sway: settings.get_int('sway') / 100,
            prefill: true,
        });
    }

    _onDraw(cr) {
        try {
            SnowRender.draw(cr, this._atlas, this.sim, this.scale);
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
    }

    setOverFullscreen(overFullscreen) {
        if (overFullscreen === this._overFullscreen)
            return;
        this._overFullscreen = overFullscreen;
        const layoutManager = Main.layoutManager;
        layoutManager.untrackChrome(this.actor);
        layoutManager.trackChrome(this.actor, this._chromeParams());
        this._applyVisibility();
    }

    redraw() {
        this._canvas.invalidate();
    }

    destroy() {
        this.onVisibilityChanged = null;
        this.actor.disconnectObject(this);
        this._canvas.disconnectObject(this);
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

        const iconFile = Me.dir.get_child('icons').get_child('snowflake-symbolic.svg');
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

        this._monitorsItem = new PopupMenu.PopupSubMenuMenuItem(_('Monitors'));
        this.menu.addMenuItem(this._monitorsItem);
        this.menu.addMenuItem(new PopupMenu.PopupSeparatorMenuItem());

        this.menu.addAction(_('Preferences…'), () => this._controller.openPrefs());
        this.menu.addMenuItem(new PopupMenu.PopupMenuItem(_('SnowTale · silent falling snow'), {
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

/** Owns the views, the animation driver and the indicator. */
var SnowTale = class SnowTale {
    constructor() {
        // Field initialisation only — destroy() must be safe even if start() fails half-way.
        this._settings = getSettings();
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
        this._pacer = new SnowSim.FramePacer(this._settings.get_int('fps'));
    }

    start() {
        const settings = this._settings;
        const reconfigure = () => this._reconfigure();
        settings.connectObject(
            'changed::intensity', reconfigure,
            'changed::flake-scale', reconfigure,
            'changed::wind', reconfigure,
            'changed::sway', reconfigure,
            'changed::fps', () => this._pacer.setFps(settings.get_int('fps')),
            'changed::monitors', () => this._onMonitorsSettingChanged(),
            'changed::enabled', () => this._syncEnabled(),
            'changed::over-fullscreen', () => this._syncOverFullscreen(),
            'changed::show-indicator', () => this._syncIndicator(),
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

        this._rebuildViews();
        this._fetchConnectorNames();

        const stale = Main.panel.statusArea && Main.panel.statusArea[ROLE];
        if (stale)
            stale.destroy();
        this._indicator = new SnowTaleIndicator(this);
        Main.panel.addToStatusArea(ROLE, this._indicator);
        this._indicator.syncEnabled(settings.get_boolean('enabled'));

        this._syncOverFullscreen();
        this._syncEnabled();
        this._syncIndicator();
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

    openPrefs() {
        ExtensionUtils.openPrefs();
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

    _rebuildViews() {
        const layoutManager = Main.layoutManager;
        const monitors = layoutManager.monitors || [];
        const selection = MonitorSel.resolveByIndex(
            this.getMonitorsSetting(), monitors.length, name => this._indexOfConnector(name));
        const connectors = this.getMonitors().map(m => m.connector);
        const old = this._views;
        const views = [];

        try {
            for (let i = 0; i < monitors.length; i++) {
                if (!selection[i])
                    continue;
                const previous = old[i];
                if (previous && previous.connector === connectors[i] && previous.matchesGeometry(monitors[i])) {
                    views[i] = previous;
                    continue;
                }
                const view = new SnowView(i, connectors[i], monitors[i], this._settings, this._atlas,
                    this._seed++);
                views[i] = view;
                view.onVisibilityChanged = () => this._updateTimeline();
                view.setOverFullscreen(this._settings.get_boolean('over-fullscreen'));
                view.setSuspended(this._overviewShown || this._shieldUp);
                view.setWantVisible(this._settings.get_boolean('enabled'));
            }
        } catch (e) {
            for (let i = 0; i < views.length; i++) {
                if (views[i] && views[i] !== old[i])
                    views[i].destroy();
            }
            throw e;
        }

        for (let i = 0; i < old.length; i++) {
            if (old[i] && old[i] !== views[i])
                old[i].destroy();
        }
        this._views = views;
        this._updateTimeline();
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

    _reconfigure() {
        this._eachView(view => {
            view._applySettings();
            view.redraw();
        });
    }

    _onMonitorsSettingChanged() {
        this._rebuildViews();
        if (this._indicator && this._indicator.menu.isOpen)
            this._indicator.refreshMonitorMenu();
    }

    _syncEnabled() {
        const enabled = this._settings.get_boolean('enabled');
        this._eachView(view => view.setWantVisible(enabled));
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
        this._eachView(view => {
            if (!view.actor.visible)
                return;
            view.sim.step(dt);
            view.redraw();
        });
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
        if (this._shield)
            this._shield.disconnectObject(this);
        this._shield = null;

        this._destroyViews();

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

/**
 * The extension object that init() hands to the shell (the usual GNOME Shell 42 pattern):
 * the shell calls enable() and disable() on it and keeps it as `extension.stateObj`.
 */
var SnowTaleExtension = class SnowTaleExtension {
    constructor() {
        this._controller = null;
    }

    enable() {
        if (this._controller !== null)
            return;
        const controller = new SnowTale();
        try {
            controller.start();
        } catch (e) {
            controller.destroy();
            throw e;
        }
        this._controller = controller;
    }

    disable() {
        const controller = this._controller;
        if (controller === null)
            return;
        this._controller = null;
        controller.destroy();
    }
};

function init() {
    ExtensionUtils.initTranslations(DOMAIN);
    return new SnowTaleExtension();
}
