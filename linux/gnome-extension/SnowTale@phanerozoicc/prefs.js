// SnowTale — preferences of the GNOME Shell extension.
//
// GNOME Shell 42 runs this file inside its own preferences process, which is GTK 4 +
// libadwaita 1 ("gnome-extensions prefs <uuid>" / org.gnome.Shell.Extensions). A GTK 3
// preferences widget cannot be loaded there, so this file uses Gtk 4 and Adw.
//
// Classic GJS module (no ESM `import`).

'use strict';

imports.gi.versions.Gdk = '4.0';
imports.gi.versions.Gtk = '4.0';
imports.gi.versions.Adw = '1';

const { Gdk, Gio, Gtk, Adw } = imports.gi;
const ExtensionUtils = imports.misc.extensionUtils;
const Gettext = imports.gettext;

const Me = ExtensionUtils.getCurrentExtension();
const MonitorSel = Me.imports.monitorsel.MonitorSel;

const DOMAIN = Me.metadata['gettext-domain'];
const RESETTABLE_KEYS = ['intensity', 'flake-scale', 'wind', 'sway', 'fps', 'monitors',
    'over-fullscreen', 'show-indicator'];

let _settings = null;

function _(s) {
    return Gettext.dgettext(DOMAIN, s);
}

function getSettings() {
    if (_settings === null)
        _settings = ExtensionUtils.getSettings();
    return _settings;
}

function init() {
    ExtensionUtils.initTranslations(DOMAIN);
}

// ----- value formatting --------------------------------------------------------------

function formatPercent(value) {
    return `${Math.round(value)} %`;
}

function formatFps(value) {
    return `${Math.round(value)} fps`;
}

function formatWind(value) {
    const amount = Math.round(Math.abs(value));
    if (amount === 0)
        return _('None');
    const direction = value < 0 ? _(' %%, blowing left') : _(' %%, blowing right');
    return amount + direction.replace('%%', '%');
}

// ----- rows ---------------------------------------------------------------------------

function addSwitch(group, settingsObj, key, title, subtitle) {
    const row = new Adw.ActionRow({ title, subtitle: subtitle || null });
    const widget = new Gtk.Switch({ valign: Gtk.Align.CENTER });
    settingsObj.bind(key, widget, 'active', Gio.SettingsBindFlags.DEFAULT);
    row.activatable_widget = widget;
    row.add_suffix(widget);
    group.add(row);
}

/** A slider for an integer setting (0 .. 100, a size in percent, the fps, ...). */
function addScale(group, state, settingsObj, key, title, subtitle, min, max, format) {
    const row = new Adw.ActionRow({ title, subtitle: subtitle || null });
    const adjustment = new Gtk.Adjustment({
        lower: min,
        upper: max,
        step_increment: 1,
        page_increment: 10,
        value: settingsObj.get_int(key),
    });
    const scale = new Gtk.Scale({
        adjustment,
        draw_value: true,
        digits: 0,
        hexpand: true,
        valign: Gtk.Align.CENTER,
        width_request: 260,
    });
    scale.set_format_value_func((s, value) => format(value));

    const valueChangedId = scale.connect('value-changed', () => {
        if (state.syncing)
            return;
        settingsObj.set_int(key, Math.round(adjustment.value));
    });
    state.cleanup.push(() => {
        scale.disconnect(valueChangedId);
        scale.clear_format_value_func();
    });
    state.sync.push(() => {
        adjustment.value = settingsObj.get_int(key);
    });

    row.add_suffix(scale);
    group.add(row);
}

function addCheckRow(group, state, label, checked, onToggled) {
    const row = new Adw.ActionRow({ title: label });
    const check = new Gtk.CheckButton({ valign: Gtk.Align.CENTER });
    state.syncing = true;
    check.active = checked;
    state.syncing = false;
    const toggledId = check.connect('toggled', () => {
        if (state.syncing)
            return;
        onToggled(check.active);
    });
    state.cleanup.push(() => check.disconnect(toggledId));
    row.activatable_widget = check;
    row.add_suffix(check);
    group.add(row);
    return row;
}

// ----- monitors ------------------------------------------------------------------------

function listMonitors() {
    const out = [];
    const display = Gdk.Display.get_default();
    if (!display)
        return out;

    // GTK 4 lists the monitors in a list model. Gdk.Display.get_monitor() and
    // get_primary_monitor() do not exist in GTK 4.6 (GNOME 42): calling the latter made the
    // preferences window fail with "display.get_primary_monitor is not a function".
    const monitors = display.get_monitors();
    const primary = typeof display.get_primary_monitor === 'function' ? display.get_primary_monitor() : null;
    const primaryConnector = primary ? primary.get_connector() : null;
    const count = monitors.get_n_items();
    for (let i = 0; i < count; i++) {
        const monitor = monitors.get_item(i);
        let connector = monitor.get_connector();
        if (!connector)
            connector = `monitor-${i}`;
        let geometry = monitor.get_geometry();
        if (Array.isArray(geometry))
            geometry = geometry[0];
        let label = `${_('Display')} ${i + 1}`;
        if (!connector.startsWith('monitor-'))
            label += ` · ${connector}`;
        if (geometry)
            label += ` (${geometry.width}×${geometry.height})`;
        if (primaryConnector && connector === primaryConnector)
            label += ` ${_('(primary)')}`;
        out.push({ connector, label });
    }
    return out;
}

function rebuildMonitors(group, state, settingsObj) {
    for (const row of state.monitorRows)
        group.remove(row);
    state.monitorRows = [];

    const monitors = listMonitors();
    const connectors = monitors.map(m => m.connector);
    const selection = MonitorSel.resolve(settingsObj.get_string('monitors'), connectors);
    let all = monitors.length > 0;
    for (const selected of selection) {
        if (!selected)
            all = false;
    }

    state.monitorRows.push(addCheckRow(group, state, _('All monitors'), all, active => {
        settingsObj.set_string('monitors', active ? MonitorSel.selectAll() : MonitorSel.selectNone());
    }));
    monitors.forEach((monitor, i) => {
        state.monitorRows.push(addCheckRow(group, state, monitor.label, selection[i], () => {
            settingsObj.set_string('monitors',
                MonitorSel.toggle(settingsObj.get_string('monitors'), monitor.connector, connectors));
        }));
    });
}

// ----- entry point -----------------------------------------------------------------------

function fillPreferencesWindow(window) {
    const settingsObj = getSettings();
    const state = {
        syncing: false,
        monitorRows: [],
        sync: [],
        cleanup: [],
    };

    window.search_enabled = false;
    window.default_width = 640;
    window.default_height = 720;

    const page = new Adw.PreferencesPage({
        title: _('SnowTale'),
        icon_name: 'weather-snow-symbolic',
    });
    window.add(page);

    const general = new Adw.PreferencesGroup({ title: _('General') });
    page.add(general);
    addSwitch(general, settingsObj, 'enabled', _('Snowing'),
        _('Pause the snow here or with the snowflake menu in the top bar.'));
    addSwitch(general, settingsObj, 'show-indicator', _('Show the snowflake in the top bar'),
        _('Keep the top bar clean; every setting stays reachable in this window.'));
    addSwitch(general, settingsObj, 'over-fullscreen', _('Snow over fullscreen windows'),
        _('By default fullscreen videos and games are not covered by snow.'));

    const effects = new Adw.PreferencesGroup({ title: _('Effects') });
    page.add(effects);
    addScale(effects, state, settingsObj, 'intensity', _('Snowfall'), null, 0, 100, formatPercent);
    addScale(effects, state, settingsObj, 'flake-scale', _('Flake size'), null, 55, 165, formatPercent);
    addScale(effects, state, settingsObj, 'wind', _('Wind'), null, -100, 100, formatWind);
    addScale(effects, state, settingsObj, 'sway', _('Sway'), null, 0, 200, formatPercent);

    const performance = new Adw.PreferencesGroup({ title: _('Performance') });
    page.add(performance);
    addScale(performance, state, settingsObj, 'fps', _('Frame rate'),
        _('Lower it on slow computers or to save power.'), 10, 120, formatFps);

    const monitors = new Adw.PreferencesGroup({ title: _('Monitors') });
    page.add(monitors);
    rebuildMonitors(monitors, state, settingsObj);

    const actions = new Adw.PreferencesGroup();
    page.add(actions);
    const reset = new Gtk.Button({
        label: _('Reset to defaults'),
        halign: Gtk.Align.CENTER,
        margin_top: 12,
        margin_bottom: 12,
    });
    reset.connect('clicked', () => {
        RESETTABLE_KEYS.forEach(key => settingsObj.reset(key));
    });
    actions.add(reset);

    // Keep the window in step with changes made in the top-bar menu or by the reset button.
    const sources = [];
    sources.push([settingsObj, settingsObj.connect('changed', () => {
        state.syncing = true;
        state.sync.forEach(sync => sync());
        state.syncing = false;
    })]);
    const rebuild = () => rebuildMonitors(monitors, state, settingsObj);
    sources.push([settingsObj, settingsObj.connect('changed::monitors', rebuild)]);
    const display = Gdk.Display.get_default();
    if (display) {
        // GTK 4 has no 'monitor-added' / 'monitor-removed' signal on the display (GTK 3 had): the
        // monitors are a list model, which announces every change of the list itself. Connecting
        // the GTK 3 names made the preferences window fail.
        const monitorList = display.get_monitors();
        sources.push([monitorList, monitorList.connect('items-changed', rebuild)]);
    }

    window.connect('destroy', () => {
        sources.forEach(([obj, id]) => obj.disconnect(id));
        state.cleanup.forEach(cleanup => cleanup());
    });
}
