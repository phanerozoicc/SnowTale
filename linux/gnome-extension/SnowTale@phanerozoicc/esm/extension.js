// SnowTale — falling snow, snowballs, Christmas buddies and Santa for the GNOME Shell 45+ desktop.
//
// ES module extension: GNOME Shell 45 and later load extension.js only as an ES module
// (this is the entry file of the zip for GNOME Shell 45 and later), and the shell's own
// modules are ES modules too, imported by their resource URI. GNOME Shell 42 gets
// legacy/extension.js instead. Everything the two share is in ../snowtale/ as classic GJS
// modules, loaded here through a scoped importer (./importer.js).

import Clutter from 'gi://Clutter';
import Gio from 'gi://Gio';
import GLib from 'gi://GLib';
import GObject from 'gi://GObject';
import St from 'gi://St';

import * as Main from 'resource:///org/gnome/shell/ui/main.js';
import * as PanelMenu from 'resource:///org/gnome/shell/ui/panelMenu.js';
import * as PopupMenu from 'resource:///org/gnome/shell/ui/popupMenu.js';
import Meta from 'gi://Meta';
import Mtk from 'gi://Mtk';

import {Extension} from 'resource:///org/gnome/shell/extensions/extension.js';

import {sharedModules} from './importer.js';

export default class SnowTaleExtension extends Extension {
    constructor(metadata) {
        super(metadata); // also binds the translation domain
        const Snow = sharedModules(this.dir);
        this._extension = Snow.core.define({
            Clutter, GLib, Gio, GObject, Meta, Mtk, St, Main, PanelMenu, PopupMenu,
            newSettings: () => this.getSettings(),
            iconsDir: this.dir.get_child('icons'),
            _: s => this.gettext(s),
            log: message => console.log(message),
            logError: (error, message) => console.error(message, error),
            SnowSim: Snow.simulation.SnowSim,
            SnowRender: Snow.renderer.SnowRender,
            MonitorSel: Snow.monitorsel.MonitorSel,
            SnowCfg: Snow.cfg.SnowCfg,
            SnowScene: Snow.scene.SnowScene,
            Paint: Snow.paint.Paint,
            SnowPile: Snow.pile.SnowPile,
            SnowParticles: Snow.particles.SnowParticles,
            Snowballs: Snow.snowballs.Snowballs,
            Buddies: Snow.buddies.Buddies,
            BuddyArt: Snow.buddyart.BuddyArt,
            Festive: Snow.festive.Festive,
            FestiveArt: Snow.festiveart.FestiveArt,
            SnowAudio: Snow.audio.SnowAudio,
            extDir: this.dir,
            openPrefs: () => this.openPreferences(),
        }).createExtension();
    }

    enable() {
        this._extension.enable();
    }

    disable() {
        this._extension.disable();
    }
}
