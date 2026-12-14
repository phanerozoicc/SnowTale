// SnowTale — preferences of the GNOME Shell extension, entry file of the legacy build
// (GNOME Shell 42).
//
// GNOME Shell 42 runs this file inside its own preferences process, which is GTK 4 +
// libadwaita 1 ("gnome-extensions prefs <uuid>" / org.gnome.Shell.Extensions). The window's
// contents come from ../snowtale/prefsUI.js; GNOME 45 and later get esm/prefs.js.

'use strict';

const ExtensionUtils = imports.misc.extensionUtils;
const Gettext = imports.gettext;

const Me = ExtensionUtils.getCurrentExtension();
const Snow = Me.imports.snowtale;
const DOMAIN = Me.metadata['gettext-domain'];

function init() {
    ExtensionUtils.initTranslations(DOMAIN);
}

function fillPreferencesWindow(window) {
    Snow.prefsUI.fill(window, {
        settings: ExtensionUtils.getSettings(),
        _: s => Gettext.dgettext(DOMAIN, s),
        MonitorSel: Snow.monitorsel.MonitorSel,
        SnowCfg: Snow.cfg.SnowCfg,
    });
}
