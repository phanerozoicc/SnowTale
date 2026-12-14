// SnowTale — falling snow, snowballs, Christmas buddies and Santa for the GNOME Shell 42 desktop.
//
// Classic extension module for GNOME Shell 42 (GJS 1.72: `imports.*`, no ESM `import`): the
// entry file of the legacy build (SnowTale@phanerozoicc-gnome42.zip). GNOME Shell 45 and
// later load extensions as ES modules only and cannot use this file; they get
// esm/extension.js. Everything the two share is in ../snowtale/.

'use strict';

const {Clutter, GLib, Gio, GObject, Meta, Mtk, St} = imports.gi;
const Main = imports.ui.main;
const PanelMenu = imports.ui.panelMenu;
const PopupMenu = imports.ui.popupMenu;
const ExtensionUtils = imports.misc.extensionUtils;
const Gettext = imports.gettext;

const Me = ExtensionUtils.getCurrentExtension();
const Snow = Me.imports.snowtale;
const DOMAIN = Me.metadata['gettext-domain'];

function _(s) {
    return Gettext.dgettext(DOMAIN, s);
}

function init() {
    ExtensionUtils.initTranslations(DOMAIN);
    return Snow.core.define({
        Clutter, GLib, Gio, GObject, Meta, Mtk, St, Main, PanelMenu, PopupMenu,
        newSettings: () => ExtensionUtils.getSettings(),
        iconsDir: Me.dir.get_child('icons'),
        extDir: Me.dir,
        _, log, logError,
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
        openPrefs: () => ExtensionUtils.openPrefs(),
    }).createExtension();
}
