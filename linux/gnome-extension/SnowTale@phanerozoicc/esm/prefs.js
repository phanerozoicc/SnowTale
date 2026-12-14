// SnowTale — preferences of the GNOME Shell extension, entry file of the ES module build
// (GNOME Shell 45 and later).
//
// The shell's preferences process (GTK 4 + libadwaita 1) imports this file as an ES module
// and instantiates the default export; the window's contents come from
// ../snowtale/prefsUI.js. GNOME Shell 42 gets legacy/prefs.js.

import {ExtensionPreferences} from 'resource:///org/gnome/Shell/Extensions/js/extensions/prefs.js';

import {sharedModules} from './importer.js';

export default class SnowTalePreferences extends ExtensionPreferences {
    fillPreferencesWindow(window) {
        const Snow = sharedModules(this.dir);
        Snow.prefsUI.fill(window, {
            settings: this.getSettings(),
            _: s => this.gettext(s),
            MonitorSel: Snow.monitorsel.MonitorSel,
            SnowCfg: Snow.cfg.SnowCfg,
        });
    }
}
