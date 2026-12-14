// SnowTale — the contents of the preferences window: the whole control panel of the macOS
// app (spec-panel-audio.md §2), adapted to libadwaita preferences groups.
//
// A classic GJS module that imports nothing from the shell. The entry file of each GNOME
// Shell generation (legacy/prefs.js for 42, esm/prefs.js for 45 and later) calls fill() with
// the window, the settings object, the translation function and the monitor selection
// logic. It runs in the shell's own preferences process: GTK 4 + libadwaita 1.
//
// The panel runs in its own process; the shell reads most keys live. One-shot actions
// (shake off the snow, build a snowman, the plow preview, the music transport, ...) travel
// through the command channel: the panel writes 'command' and bumps 'command-serial', the
// shell acts once per new serial (snowtale/core.js).

'use strict';

imports.gi.versions.Gdk = '4.0';
imports.gi.versions.Gtk = '4.0';
imports.gi.versions.Adw = '1';

const {Gdk, Gio, GLib, Gtk, Adw} = imports.gi;

let _ = null;            // translate a string
let MonitorSel = null;   // snowtale/monitorsel.js
let SnowCfg = null;      // snowtale/cfg.js

// The button at the bottom resets these: everything the macOS app itself does not persist
// either (spec-panel-audio.md §1.1) — the statistics, the imported music, the sound switch
// and the monitor-independent crew/visit settings survive.
const RESETTABLE_KEYS = ['enabled', 'intensity', 'flake-scale', 'wind', 'sway', 'fps',
    'drift-depth', 'snow-on-windows', 'snowballs', 'save-battery',
    'auto-plow', 'plow-style', 'plow-speed', 'plow-live-preview', 'sweep-interval',
    'garlands', 'garland-preset', 'garland-twinkle', 'trees', 'tree-placement',
    'reindeer-interval', 'santa-with-reindeer', 'jingle',
    'music-volume', 'music-shuffle',
    'monitors', 'over-fullscreen', 'show-indicator'];

// The six buddy kinds in their fixed order (spec-panel-audio.md §1.3): puppy, penguin,
// reindeer, gingerbread, polar bear, elf. The names are translated where the rows are built
// (xgettext needs the literal inside the _() call).
const BUDDY_KIND_EMOJI = ['🐶 ', '🐧 ', '🦌 ', '🧁 ', '🐻‍❄️ ', '🧝 '];
function buddyKindNames() {
    return [_('Puppy'), _('Penguin'), _('Reindeer'), _('Gingerbread man'), _('Polar bear'), _('Elf')];
}
const BUDDY_MAX_EACH = 3;

// ----- the command channel --------------------------------------------------------------

/** A one-shot action for the shell: the command word plus a bump of the serial. */
function sendCommand(settingsObj, command) {
    settingsObj.set_string('command', command);
    settingsObj.set_int('command-serial', settingsObj.get_int('command-serial') + 1);
}

// ----- rows ------------------------------------------------------------------------------

function addSwitch(group, settingsObj, key, title, subtitle) {
    const row = new Adw.ActionRow({ title, subtitle: subtitle || null });
    const widget = new Gtk.Switch({ valign: Gtk.Align.CENTER });
    settingsObj.bind(key, widget, 'active', Gio.SettingsBindFlags.DEFAULT);
    row.activatable_widget = widget;
    row.add_suffix(widget);
    group.add(row);
    return row;
}

/**
 * A slider row for an integer or double setting: the macOS sliderRow (spec §2.4) — title,
 * the badge (the slider's own value text) and the hint labels at the ends as scale marks.
 *   opts: {key, title, subtitle, min, max, double, step, format(value), hintLo, hintHi, snap}
 */
function addScaleRow(group, state, settingsObj, opts) {
    const row = new Adw.ActionRow({ title: opts.title, subtitle: opts.subtitle || null });
    const adjustment = new Gtk.Adjustment({
        lower: opts.min,
        upper: opts.max,
        step_increment: opts.step || 1,
        page_increment: (opts.max - opts.min) / 10,
        value: opts.double ? settingsObj.get_double(opts.key) : settingsObj.get_int(opts.key),
    });
    const scale = new Gtk.Scale({
        adjustment,
        draw_value: true,
        digits: opts.double ? 1 : 0,
        hexpand: true,
        valign: Gtk.Align.CENTER,
        width_request: 280,
    });
    if (opts.hintLo !== undefined)
        scale.add_mark(opts.min, Gtk.PositionType.BOTTOM, `<small>${opts.hintLo}</small>`);
    if (opts.hintHi !== undefined)
        scale.add_mark(opts.max, Gtk.PositionType.BOTTOM, `<small>${opts.hintHi}</small>`);

    // A slider spans the whole row. The mouse wheel over it scrolls the page, as over any
    // other row: GTK would change the setting by one page increment per tick instead, so
    // scrolling down past the sliders would silently change them. The value is changed by
    // dragging the slider or with the arrow keys.
    const scroll = Gtk.EventControllerScroll.new(Gtk.EventControllerScrollFlags.BOTH_AXES);
    scroll.set_propagation_phase(Gtk.PropagationPhase.CAPTURE);
    const scrollId = scroll.connect('scroll', (controller, dx, dy) => {
        const scrolled = scale.get_ancestor(Gtk.ScrolledWindow);
        if (scrolled === null)
            return false;
        const vertical = scrolled.get_vadjustment();
        const step = controller.get_unit() === Gdk.ScrollUnit.SMOOTH ? 60 : 20;
        vertical.set_value(vertical.value + dy * step);
        return true;
    });
    scale.add_controller(scroll);

    if (opts.format)
        scale.set_format_value_func((s, value) => opts.format(value));

    const write = () => {
        if (state.syncing)
            return;
        let value = adjustment.value;
        if (opts.snap)
            value = opts.snap(value);
        if (opts.double)
            settingsObj.set_double(opts.key, value);
        else
            settingsObj.set_int(opts.key, Math.round(value));
    };
    const valueChangedId = scale.connect('value-changed', write);
    state.cleanup.push(() => {
        scale.disconnect(valueChangedId);
        scroll.disconnect(scrollId);
        if (opts.format)
            scale.clear_format_value_func();
    });
    state.sync.push(() => {
        adjustment.value = opts.double ? settingsObj.get_double(opts.key) : settingsObj.get_int(opts.key);
    });

    row.add_suffix(scale);
    group.add(row);
    return row;
}

/**
 * A row of linked toggle pills (the macOS PresetPills / segmented controls): options is
 * [{label, value}], getValue()/setValue(value) read and write the setting. Selecting a pill
 * writes at once; the sync shows the current value.
 */
function addPillRow(group, state, title, options, getValue, setValue) {
    const row = new Adw.ActionRow({ title });
    const box = new Gtk.Box({
        spacing: 0,
        valign: Gtk.Align.CENTER,
    });
    box.add_css_class('linked');
    const buttons = [];
    options.forEach((option, i) => {
        const button = new Gtk.ToggleButton({ label: option.label });
        const toggledId = button.connect('toggled', () => {
            if (state.syncing || !button.active)
                return;
            setValue(option.value);
        });
        state.cleanup.push(() => button.disconnect(toggledId));
        buttons.push(button);
        box.append(button);
    });
    state.sync.push(() => {
        const value = getValue();
        options.forEach((option, i) => {
            buttons[i].active = option.value === value;
        });
    });
    row.add_suffix(box);
    group.add(row);
    return row;
}

/** A row whose suffix is a button firing a shell command (💨 摇落积雪, + 加树, ...). */
function addCommandRow(group, settingsObj, title, subtitle, buttonLabel, command) {
    const row = new Adw.ActionRow({ title, subtitle: subtitle || null });
    const button = new Gtk.Button({ label: buttonLabel, valign: Gtk.Align.CENTER });
    button.connect('clicked', () => sendCommand(settingsObj, command));
    row.activatable_widget = button;
    row.add_suffix(button);
    group.add(row);
    return row;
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

// ----- monitors (unchanged from the first Linux release) ------------------------------------

function listMonitors() {
    const out = [];
    const display = Gdk.Display.get_default();
    if (!display)
        return out;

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

// ----- weather badges (spec-panel-audio.md §1.2, labels as on the macOS panel) ---------------

function intensityToFlakes(intensity) {
    // the same curve as snowtale/cfg.js: 0..100 -> 40..950 concurrent flakes
    const t = Math.max(0, Math.min(100, intensity)) / 100;
    return Math.round(40 + (950 - 40) * Math.pow(t, 1.2));
}

function formatSnowfall(value) {
    return SnowCfg.snowfallLabel(intensityToFlakes(value));
}

function formatFlakeSize(value) {
    return `${SnowCfg.flakeSizeLabel(value / 100)} · ${Math.round(value)} %`;
}

function formatWindValue(value) {
    return SnowCfg.windLabel(value / 100);
}

function formatDrift(value) {
    return ` ${Math.round(value)} pt `;
}

function formatTwinkle(value) {
    return SnowCfg.twinkleLabel(value);
}

function formatPlowSpeed(value) {
    return ` ${value.toFixed(1)}x `;
}

function formatPercent(value) {
    return `${Math.round(value)} %`;
}

function formatFps(value) {
    return `${Math.round(value)} fps`;
}

function formatVolume(value) {
    return `${Math.round(value * 100)} %`;
}

// ----- the buddy crew ------------------------------------------------------------------------

function readCounts(settingsObj) {
    let raw = [];
    try {
        raw = settingsObj.get_value('buddy-counts').deep_unpack();
    } catch (e) {
        raw = [];
    }
    return SnowCfg.normalizeBuddyCounts(raw);
}

function writeCounts(settingsObj, counts) {
    settingsObj.set_value('buddy-counts', new GLib.Variant('ai', counts));
}

/**
 * One stepper chip row per kind (spec §1.3): − and + buttons and the count in the middle.
 * + is refused at 3 of the kind or 14 in total; + while the crew switch is off turns it on;
 * when the total reaches 0 the switch turns off; clicking the count itself removes that
 * kind (or brings back one when it is already 0).
 */
function addBuddyRows(group, state, settingsObj) {
    const rows = [];
    const names = buddyKindNames();
    for (let kind = 0; kind < 6; kind++) {
        const row = new Adw.ActionRow({ title: `${BUDDY_KIND_EMOJI[kind]}${names[kind]}` });
        const box = new Gtk.Box({ spacing: 6, valign: Gtk.Align.CENTER });

        const minus = new Gtk.Button({ label: '−', width_request: 30 });
        minus.add_css_class('flat');
        const countLabel = new Gtk.Button({ label: '1', width_request: 30 });
        countLabel.add_css_class('flat');
        const plus = new Gtk.Button({ label: '+', width_request: 30 });
        plus.add_css_class('flat');

        const adjust = delta => {
            if (state.syncing)
                return;
            const counts = readCounts(settingsObj);
            if (delta > 0) {
                if (counts[kind] >= BUDDY_MAX_EACH)
                    return;
                if (SnowCfg.buddyTotal(counts) >= SnowCfg.MAX_BUDDIES)
                    return;
                // '+' while the crew switch is off turns it on (spec §1.3).
                if (!settingsObj.get_boolean('buddies-enabled'))
                    settingsObj.set_boolean('buddies-enabled', true);
                counts[kind]++;
                writeCounts(settingsObj, counts);
            } else if (delta < 0) {
                if (counts[kind] <= 0)
                    return;
                counts[kind]--;
                writeCounts(settingsObj, counts);
                if (SnowCfg.buddyTotal(counts) === 0)
                    settingsObj.set_boolean('buddies-enabled', false);
            } else {
                // the middle tap of the macOS chip: empty the kind, or restore one
                counts[kind] = counts[kind] > 0 ? 0 : 1;
                writeCounts(settingsObj, counts);
                if (SnowCfg.buddyTotal(counts) === 0)
                    settingsObj.set_boolean('buddies-enabled', false);
                else if (!settingsObj.get_boolean('buddies-enabled'))
                    settingsObj.set_boolean('buddies-enabled', true);
            }
        };
        minus.connect('clicked', () => adjust(-1));
        plus.connect('clicked', () => adjust(1));
        countLabel.connect('clicked', () => adjust(0));

        box.append(minus);
        box.append(countLabel);
        box.append(plus);
        row.add_suffix(box);
        group.add(row);
        rows.push({ kind, minus, countLabel, plus });
    }

    state.sync.push(() => {
        const counts = readCounts(settingsObj);
        const total = SnowCfg.buddyTotal(counts);
        for (const chip of rows) {
            const count = counts[chip.kind];
            chip.countLabel.label = `${count}`;
            chip.minus.sensitive = count > 0;
            chip.plus.sensitive = count < BUDDY_MAX_EACH && total < SnowCfg.MAX_BUDDIES;
        }
    });
    return rows;
}

// ----- the music card ------------------------------------------------------------------------

const MUSIC_DIR_CONFIG = '.config/snowtale/music';
const AUDIO_EXTENSIONS = ['mp3', 'flac', 'ogg', 'opus', 'wav', 'm4a'];

function readTrackList(settingsObj) {
    // The shell writes the combined list (built-in tracks first, then the custom ones) as
    // JSON once at startup: [{"title", "subtitle", "builtIn"}]. Before the shell has written
    // it the card simply shows nothing — there is nothing to play anyway.
    let tracks = null;
    try {
        tracks = JSON.parse(settingsObj.get_string('music-tracks'));
    } catch (e) {
        tracks = null;
    }
    if (!Array.isArray(tracks))
        return [];
    return tracks;
}

function musicConfigDir() {
    return GLib.build_filenamev([GLib.get_home_dir(), MUSIC_DIR_CONFIG]);
}

/**
 * Converts one audio file to opus inside ~/.config/snowtale/music/ with ffmpeg (an opus
 * source is copied as it is) and hands the target path to done(path, error).
 */
function convertToOpus(sourcePath, done) {
    let dir;
    try {
        dir = musicConfigDir();
        GLib.mkdir_with_parents(dir, 0o755);
    } catch (e) {
        done(null, e);
        return;
    }
    let base = GLib.path_get_basename(sourcePath).replace(/\.[^.]*$/, '');
    if (!base)
        base = 'track';
    let target = GLib.build_filenamev([dir, `${base}.opus`]);
    for (let n = 1; GLib.file_test(target, GLib.FileTest.EXISTS); n++)
        target = GLib.build_filenamev([dir, `${base}-${n}.opus`]);

    const finish = (success, error) => {
        if (success && GLib.file_test(target, GLib.FileTest.EXISTS))
            done(target, null);
        else
            done(null, error || new Error('ffmpeg produced no file'));
    };

    if (/\.opus$/i.test(sourcePath)) {
        try {
            Gio.File.new_for_path(sourcePath).copy(
                Gio.File.new_for_path(target), Gio.FileCopyFlags.NONE, null, null);
            finish(true, null);
        } catch (e) {
            finish(false, e);
        }
        return;
    }
    let proc;
    try {
        proc = new Gio.Subprocess({
            argv: ['ffmpeg', '-y', '-hide_banner', '-loglevel', 'error',
                '-i', sourcePath, '-vn', '-c:a', 'libopus', '-b:a', '96k', target],
            flags: Gio.SubprocessFlags.STDERR_PIPE,
        });
    } catch (e) {
        done(null, e);
        return;
    }
    proc.communicate_async(null, null, (p, result) => {
        try {
            const [, , stderr] = p.communicate_finish(result);
            const ok = p.get_successful();
            const text = stderr ? new TextDecoder().decode(stderr instanceof Uint8Array ? stderr : stderr.toArray()) : '';
            finish(ok, ok ? null : new Error(text.trim() || 'ffmpeg failed'));
        } catch (e) {
            finish(false, e);
        }
    });
}

/** The 🎵 music card: track list, transport, shuffle, volume, the local import. */
function buildMusicGroup(page, state, settingsObj) {
    const group = new Adw.PreferencesGroup({ title: _('🎵 Music box') });
    page.add(group);

    // The playlist rows: at most 5, scrolled around the current track (spec §2.5:
    // start = max(0, min(current − 2, count − 5))).
    const listRows = [];
    function rebuildTrackRows() {
        for (const row of listRows)
            group.remove(row);
        listRows.length = 0;
        const tracks = readTrackList(settingsObj);
        const count = tracks.length;
        let current = 0;
        try {
            current = settingsObj.get_int('music-current');
        } catch (e) {
            current = 0;
        }
        const start = Math.max(0, Math.min(current - 2, count - 5));
        const end = Math.min(count, start + 5);
        for (let i = start; i < end; i++) {
            const track = tracks[i];
            const row = new Adw.ActionRow({
                title: `${i + 1}. ${track.title}`,
                subtitle: track.subtitle || null,
            });
            if (track.missing)
                row.subtitle = track.subtitle ? `${track.subtitle} · ${_('missing file')}` : _('missing file');
            const index = i;
            const play = new Gtk.Button({
                icon_name: 'media-playback-start-symbolic',
                valign: Gtk.Align.CENTER,
                sensitive: !track.missing,
            });
            play.add_css_class('flat');
            play.connect('clicked', () => sendCommand(settingsObj, `music-play:${index}`));
            row.add_suffix(play);
            row.activatable_widget = play;
            row._trackIndex = index;   // for the highlight sync below
            group.add(row);
            listRows.push(row);
        }
        syncMusicUi();
    }

    // The transport row: ⏮ ▶/⏸ ⏭ and the shuffle pill (spec §3.2).
    const transport = new Adw.ActionRow({ title: _('Playback') });
    const transportBox = new Gtk.Box({ spacing: 4, valign: Gtk.Align.CENTER });
    const prev = new Gtk.Button({ icon_name: 'media-skip-backward-symbolic' });
    const playPause = new Gtk.Button({ icon_name: 'media-playback-start-symbolic', width_request: 42 });
    const next = new Gtk.Button({ icon_name: 'media-skip-forward-symbolic' });
    prev.add_css_class('flat');
    playPause.add_css_class('flat');
    next.add_css_class('flat');
    prev.connect('clicked', () => sendCommand(settingsObj, 'music-prev'));
    playPause.connect('clicked', () => sendCommand(settingsObj, 'music-toggle'));
    next.connect('clicked', () => sendCommand(settingsObj, 'music-next'));
    const shuffle = new Gtk.ToggleButton({ label: '🔀' });
    shuffle.add_css_class('flat');
    const shuffleId = shuffle.connect('toggled', () => {
        if (state.syncing)
            return;
        settingsObj.set_boolean('music-shuffle', shuffle.active);
    });
    state.cleanup.push(() => shuffle.disconnect(shuffleId));
    transportBox.append(prev);
    transportBox.append(playPause);
    transportBox.append(next);
    transportBox.append(shuffle);
    transport.add_suffix(transportBox);
    group.add(transport);

    // The state line under the transport: what the shell reports through music-state.
    const stateRow = new Adw.ActionRow({ title: _('State'), subtitle: _('stopped') });
    group.add(stateRow);

    // Volume (spec S19: the slider sits between 🔈 and 🔊).
    addScaleRow(group, state, settingsObj, {
        key: 'music-volume',
        title: _('Volume'),
        min: 0,
        max: 1,
        double: true,
        step: 0.01,
        format: formatVolume,
        hintLo: '🔈',
        hintHi: '🔊',
    });

    // + 本地: the custom playlist import (spec T12). mp3/flac/ogg/opus/wav/m4a are converted
    // with ffmpeg to opus inside ~/.config/snowtale/music/ and appended to music-paths.
    const importRow = new Adw.ActionRow({
        title: _('Custom playlist'),
        subtitle: _('Import mp3 / flac / ogg / opus / wav / m4a — converted to opus'),
    });
    const importButton = new Gtk.Button({ label: _('+ Local songs'), valign: Gtk.Align.CENTER });
    importRow.add_suffix(importButton);
    importRow.activatable_widget = importButton;
    group.add(importRow);

    let importing = false;
    importButton.connect('clicked', () => {
        if (importing)
            return;
        const dialog = new Gtk.FileChooserNative({
            title: _('Choose local Christmas songs'),
            action: Gtk.FileChooserAction.OPEN,
            accept_label: _('Import'),
            cancel_label: _('Cancel'),
            select_multiple: true,
        });
        const filter = new Gtk.FileFilter();
        filter.set_name(_('Audio files'));
        for (const ext of AUDIO_EXTENSIONS)
            filter.add_pattern(`*.${ext}`);
        for (const ext of AUDIO_EXTENSIONS)
            filter.add_pattern(`*.${ext.toUpperCase()}`);
        dialog.add_filter(filter);
        dialog.connect('response', (d, response) => {
            if (response !== Gtk.ResponseType.ACCEPT) {
                d.destroy();
                return;
            }
            const files = [];
            const list = d.get_files();
            for (let i = 0; i < list.get_n_items(); i++) {
                const path = list.get_item(i).get_path();
                if (path)
                    files.push(path);
            }
            d.destroy();
            if (files.length === 0)
                return;
            importing = true;
            importButton.sensitive = false;
            const added = [];
            const failures = [];
            const step = () => {
                if (files.length === 0) {
                    importing = false;
                    importButton.sensitive = true;
                    if (added.length > 0) {
                        const current = settingsObj.get_strv('music-paths');
                        settingsObj.set_strv('music-paths', current.concat(added));
                    }
                    importRow.subtitle = failures.length === 0
                        ? _('Imported N songs').replace('N', `${added.length}`)
                        : _('N songs could not be converted (is ffmpeg installed?)').replace('N', `${failures.length}`);
                    return;
                }
                const source = files.shift();
                importRow.subtitle = `${_('Converting')} ${GLib.path_get_basename(source)} …`;
                convertToOpus(source, (path, error) => {
                    if (path)
                        added.push(path);
                    else
                        failures.push(source);
                    step();
                });
            };
            step();
        });
        dialog.show();
    });

    function syncMusicUi() {
        let musicState = 'stopped';
        let current = 0;
        try {
            musicState = settingsObj.get_string('music-state');
            current = settingsObj.get_int('music-current');
        } catch (e) {
            // defaults
        }
        const playing = musicState === 'playing';
        playPause.icon_name = playing ? 'media-playback-pause-symbolic' : 'media-playback-start-symbolic';
        stateRow.subtitle = musicState === 'playing' ? _('playing')
            : musicState === 'unavailable' ? _('unavailable — no playable track') : _('stopped');
        const tracks = readTrackList(settingsObj);
        const track = tracks[current];
        if (playing && track)
            stateRow.subtitle = `${_('playing')} · ${track.title}`;
        shuffle.active = settingsObj.get_boolean('music-shuffle');
        for (const row of listRows) {
            const index = row._trackIndex;
            if (index === current && playing)
                row.add_css_class('snowtale-current-track');
            else
                row.remove_css_class('snowtale-current-track');
        }
    }
    state.sync.push(syncMusicUi);
    rebuildTrackRows();
    return { rebuildTrackRows, syncMusicUi };
}

// ----- the visit box -------------------------------------------------------------------------

function buildVisitRows(group, state, settingsObj) {
    // 关/少/中/多 (spec P3): off, or the pace 0/1/2 with visiting on.
    const VISIT_OPTIONS = [
        { label: _('Off'), value: 0 },
        { label: _('Rare'), value: 1 },
        { label: _('Sometimes'), value: 2 },
        { label: _('Often'), value: 3 },
    ];
    addPillRow(group, state, _('🪂 Automatic visiting'), VISIT_OPTIONS,
        () => {
            if (!settingsObj.get_boolean('buddy-visiting'))
                return 0;
            const pace = settingsObj.get_int('buddy-visit-pace');
            return pace === 0 ? 1 : pace === 2 ? 3 : 2;
        },
        value => {
            if (value === 0) {
                settingsObj.set_boolean('buddy-visiting', false);
            } else {
                settingsObj.set_boolean('buddy-visiting', true);
                settingsObj.set_int('buddy-visit-pace', value === 1 ? 0 : value === 3 ? 2 : 1);
            }
        });

    // 「🪂 来一次串门」: the shell answers through visit-message (+ its serial) and the button
    // shows what happened for seven seconds (spec T10).
    const row = new Adw.ActionRow({
        title: _('Pay a visit now'),
        subtitle: _('One buddy parachutes over to another display'),
    });
    const button = new Gtk.Button({ label: _('🪂 Pay one visit'), valign: Gtk.Align.CENTER });
    row.add_suffix(button);
    row.activatable_widget = button;
    group.add(row);

    const defaultLabel = _('🪂 Pay one visit');
    let resetId = 0;
    button.connect('clicked', () => sendCommand(settingsObj, 'visit'));
    const showMessage = () => {
        const message = settingsObj.get_string('visit-message');
        if (!message)
            return;
        button.label = message;
        if (resetId) {
            GLib.source_remove(resetId);
            resetId = 0;
        }
        resetId = GLib.timeout_add(GLib.PRIORITY_DEFAULT, 7000, () => {
            resetId = 0;
            button.label = defaultLabel;
            return GLib.SOURCE_REMOVE;
        });
    };
    const id = settingsObj.connect('changed::visit-message-serial', showMessage);
    state.cleanup.push(() => {
        settingsObj.disconnect(id);
        if (resetId) {
            GLib.source_remove(resetId);
            resetId = 0;
        }
    });
}

// ----- statistics ------------------------------------------------------------------------------

function buildStatsRow(group, state, settingsObj) {
    const row = new Adw.ActionRow({ title: _('Statistics') });
    const label = new Gtk.Label({ valign: Gtk.Align.CENTER });
    label.add_css_class('dim-label');
    row.add_suffix(label);
    group.add(row);
    state.sync.push(() => {
        const flakes = settingsObj.get_int('flakes-today');
        const snowmen = settingsObj.get_int('snowmen-built');
        const trips = settingsObj.get_int('plow-trips');
        label.label = `❄️ ${flakes.toLocaleString('zh-CN')} · ⛄ ${snowmen.toLocaleString('zh-CN')} · 🚜 ${trips.toLocaleString('zh-CN')}`;
    });
}

// ----- entry point ------------------------------------------------------------------------------

function fill(window, deps) {
    ({_, MonitorSel, SnowCfg} = deps);
    const settingsObj = deps.settings;
    const state = {
        syncing: false,
        monitorRows: [],
        sync: [],
        cleanup: [],
    };

    window.search_enabled = false;
    window.default_width = 640;
    window.default_height = 760;

    const page = new Adw.PreferencesPage({
        title: _('SnowTale'),
        icon_name: 'weather-snow-symbolic',
    });
    window.add(page);

    // ----- 常规: the master switches -------------------------------------------------------
    const general = new Adw.PreferencesGroup({ title: _('General') });
    page.add(general);
    addSwitch(general, settingsObj, 'enabled', _('Snowing'),
        _('Pause the snow here or with the snowflake menu in the top bar.'));
    addSwitch(general, settingsObj, 'show-indicator', _('Show the snowflake in the top bar'),
        _('Keep the top bar clean; every setting stays reachable in this window.'));

    // ----- 天气 (spec S6-S9) ---------------------------------------------------------------
    const weather = new Adw.PreferencesGroup({ title: _('Weather') });
    page.add(weather);
    addScaleRow(weather, state, settingsObj, {
        key: 'intensity',
        title: _('Snowfall'),
        min: 0, max: 100,
        format: formatSnowfall,
        hintLo: '微雪', hintHi: '暴雪',
    });
    addScaleRow(weather, state, settingsObj, {
        key: 'flake-scale',
        title: _('Flake size'),
        min: 55, max: 165,
        format: formatFlakeSize,
        hintLo: '细雪', hintHi: '鹅毛',
    });
    addScaleRow(weather, state, settingsObj, {
        key: 'wind',
        title: _('Wind'),
        min: -100, max: 100,
        format: formatWindValue,
        hintLo: '← 左风', hintHi: '右风 →',
        // the centred macOS slider snaps to calm (spec S8: |v| < 0.05 -> 0)
        snap: value => Math.abs(value) < 5 ? 0 : value,
    });
    addScaleRow(weather, state, settingsObj, {
        key: 'drift-depth',
        title: _('Drift depth'),
        min: 10, max: 48,
        format: formatDrift,
        hintLo: '薄霜', hintHi: '深雪',
    });

    // ----- 积雪与雪球: the strip toggles and their one-shot actions (spec S2/S5, T1/T2/T4) --
    const snow = new Adw.PreferencesGroup({ title: _('Snow accumulation and snowballs') });
    page.add(snow);
    addSwitch(snow, settingsObj, 'snow-on-windows', _('🏠 Snow on windows'),
        _('Piles and garlands grow on the top edge of windows.'));
    addSwitch(snow, settingsObj, 'snowballs', _('⛄ Snowballs and snowmen'),
        _('Roll the pointer through the snow to roll a ball; stack three for a snowman.'));
    addCommandRow(snow, settingsObj, _('Shake the snow off'), null, _('💨 Shake off'), 'shake');
    addCommandRow(snow, settingsObj, _('Snow burst'), null, _('🌨️ Burst'), 'burst');
    addCommandRow(snow, settingsObj, _('Build a snowman'), null, _('⛄ Build one'), 'snowman');

    // ----- 🐾 圣诞伙伴团 (spec P3-P5) -------------------------------------------------------
    const buddies = new Adw.PreferencesGroup({ title: _('🐾 Christmas buddies') });
    page.add(buddies);
    const crewSwitch = addSwitch(buddies, settingsObj, 'buddies-enabled', _('🐾 Christmas buddy crew'),
        _('The crew is dealt over the monitors; the chips below count each kind.'));
    addBuddyRows(buddies, state, settingsObj);
    buildVisitRows(buddies, state, settingsObj);

    // ----- 节日: garlands, trees, reindeer (spec S14-S16, S21-S25, T6-T9) -------------------
    const festive = new Adw.PreferencesGroup({ title: _('Festive') });
    page.add(festive);
    addSwitch(festive, settingsObj, 'garlands', _('✨ Garlands'),
        _('Christmas lights along the top of the screen and the windows.'));
    addPillRow(festive, state, _('Palette'), [
        { label: _('Classic'), value: 0 },
        { label: _('Warm'), value: 1 },
        { label: _('Ice'), value: 2 },
        { label: _('Candy'), value: 3 },
    ],
        () => settingsObj.get_int('garland-preset'),
        value => {
            settingsObj.set_int('garland-preset', value);
            // picking a palette turns the garlands on (spec §1.2 S15)
            settingsObj.set_boolean('garlands', true);
        });
    addScaleRow(festive, state, settingsObj, {
        key: 'garland-twinkle',
        title: _('Twinkle'),
        min: 0, max: 1,
        double: true,
        step: 0.01,
        format: formatTwinkle,
        hintLo: '慢呼吸', hintHi: '派对',
    });
    addSwitch(festive, settingsObj, 'trees', _('🎄 Christmas trees'), null);
    addPillRow(festive, state, _('Placement'), [
        { label: _('Corners'), value: 0 },
        { label: _('Bottom'), value: 1 },
        { label: _('Both'), value: 2 },
    ],
        () => settingsObj.get_int('tree-placement'),
        value => {
            settingsObj.set_int('tree-placement', value);
            // picking a placement turns the trees on (spec §1.2 S25)
            settingsObj.set_boolean('trees', true);
        });
    addCommandRow(festive, settingsObj, _('Extra trees'), null, _('+ Add a tree'), 'tree-add');
    addCommandRow(festive, settingsObj, _('Remove the trees'), null, _('Clear'), 'tree-clear');

    addSwitch(festive, settingsObj, 'jingle', _('🔔 Bells'),
        _('Reindeer bells on the deer-only flights; needs the sound effects switch too.'));
    addSwitch(festive, settingsObj, 'santa-with-reindeer', _('Santa joins the timed flights'), null);
    addPillRow(festive, state, _('Flight interval'), [
        { label: _('1 min'), value: 60 },
        { label: _('5 min'), value: 300 },
        { label: _('10 min'), value: 600 },
        { label: _('30 min'), value: 1800 },
    ],
        () => settingsObj.get_int('reindeer-interval'),
        value => settingsObj.set_int('reindeer-interval', value));
    addCommandRow(festive, settingsObj, _('Release the reindeer'), null, _('🦌 Fly'), 'fly');
    addCommandRow(festive, settingsObj, _('Santa arrives'), null, _('🎅 Summon Santa'), 'santa');

    // ----- 🚜 铲雪车 (spec S4, S10-S13, T3) -------------------------------------------------
    const plow = new Adw.PreferencesGroup({ title: _('🚜 Snowplows') });
    page.add(plow);
    addSwitch(plow, settingsObj, 'auto-plow', _('🚜 Automatic sweeping'),
        _('A plow leaves on its own when the snow is deep or the interval passes.'));
    addPillRow(plow, state, _('Livery'), [
        { label: _('Classic yellow'), value: 0 },
        { label: _('Christmas red'), value: 1 },
        { label: _('Gingerbread'), value: 2 },
        { label: _('Ice crystal'), value: 3 },
    ],
        () => settingsObj.get_int('plow-style'),
        value => settingsObj.set_int('plow-style', value));
    addSwitch(plow, settingsObj, 'plow-live-preview', _('Live preview'),
        _('Style and speed changes act on running plows at once.'));
    addCommandRow(plow, settingsObj, _('Preview the livery'), null, _('👀 Preview'), 'plow-preview');
    addScaleRow(plow, state, settingsObj, {
        key: 'plow-speed',
        title: _('Plow speed'),
        min: 0.5, max: 2.2,
        double: true,
        step: 0.1,
        format: formatPlowSpeed,
        hintLo: '悠闲', hintHi: '疾风',
    });
    addPillRow(plow, state, _('Sweep interval'), [
        { label: _('1 min'), value: 60 },
        { label: _('3 min'), value: 180 },
        { label: _('5 min'), value: 300 },
        { label: _('10 min'), value: 600 },
    ],
        () => settingsObj.get_int('sweep-interval'),
        value => settingsObj.set_int('sweep-interval', value));
    addCommandRow(plow, settingsObj, _('Sweep now'), null, _('🚜 Sweep'), 'sweep');

    // ----- 🎵 音乐 (spec §3.2) ---------------------------------------------------------------
    const music = buildMusicGroup(page, state, settingsObj);

    // ----- 系统: fullscreen, battery, sound, performance --------------------------------------
    const system = new Adw.PreferencesGroup({ title: _('System') });
    page.add(system);
    addSwitch(system, settingsObj, 'over-fullscreen', _('🎬 Snow over fullscreen'),
        _('Turn it off while watching videos — saves power.'));
    addSwitch(system, settingsObj, 'save-battery', _('🍃 Battery saver'),
        _('Half the frame rate, fewer flakes, no meteors.'));
    addSwitch(system, settingsObj, 'sound-effects', _('🔔 Sound effects'),
        _('The Santa chime and the reindeer bells.'));
    addScaleRow(system, state, settingsObj, {
        key: 'fps',
        title: _('Frame rate'),
        subtitle: _('Lower it on slow computers or to save power.'),
        min: 10, max: 120,
        format: formatFps,
    });
    addScaleRow(system, state, settingsObj, {
        key: 'sway',
        title: _('Sway'),
        min: 0, max: 200,
        format: formatPercent,
    });

    // ----- 统计: the stat chips of the macOS hero card (spec §1.5) -----------------------------
    const stats = new Adw.PreferencesGroup({ title: _('Statistics') });
    page.add(stats);
    buildStatsRow(stats, state, settingsObj);

    // ----- 显示器: the monitor selection rows -------------------------------------------------
    const monitors = new Adw.PreferencesGroup({ title: _('Monitors') });
    page.add(monitors);
    rebuildMonitors(monitors, state, settingsObj);

    // ----- reset ------------------------------------------------------------------------------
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

    // Keep the window in step with changes made in the top-bar menu, by the shell (the music
    // state) or by the reset button.
    const sources = [];
    sources.push([settingsObj, settingsObj.connect('changed', () => {
        state.syncing = true;
        state.sync.forEach(sync => sync());
        state.syncing = false;
    })]);
    const rebuild = () => rebuildMonitors(monitors, state, settingsObj);
    sources.push([settingsObj, settingsObj.connect('changed::monitors', rebuild)]);
    sources.push([settingsObj, settingsObj.connect('changed::music-tracks', () => music.rebuildTrackRows())]);
    sources.push([settingsObj, settingsObj.connect('changed::music-paths', () => music.rebuildTrackRows())]);
    const display = Gdk.Display.get_default();
    if (display) {
        const monitorList = display.get_monitors();
        sources.push([monitorList, monitorList.connect('items-changed', rebuild)]);
    }

    window.connect('destroy', () => {
        sources.forEach(([obj, id]) => obj.disconnect(id));
        state.cleanup.forEach(cleanup => cleanup());
    });

    // the first fill of every control that does not bind itself
    state.syncing = true;
    state.sync.forEach(sync => sync());
    state.syncing = false;
}

// Classic GJS exports: only top-level `var` is visible to the importers — but `fill` is a
// function declaration, which the two entry files (legacy/prefs.js, esm/prefs.js) reach as
// `Snow.prefsUI.fill`. Both shapes are kept: the function itself and the namespace object.
var PrefsUI = {
    fill,
};
