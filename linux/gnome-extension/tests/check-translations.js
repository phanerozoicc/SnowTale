// SnowTale — checks that the translation packed into the built extension is complete.
//
//   gjs tests/check-translations.js EXTENSION_DIR FILE.po
//
// Runs in a plain gjs process (no display, no shell): for every msgid of the .po file it asks
// gettext for the translation of the built extension (EXTENSION_DIR/locale/<lang>/LC_MESSAGES)
// and compares it with the msgstr of the .po file. The exit code is 1 when a string is missing or
// different. A msgstr that equals its msgid (a name, for instance) is accepted.

const Gettext = imports.gettext;

const [dir, poPath] = [ARGV[0], ARGV[1]];
if (!dir || !poPath) {
    printErr('usage: check-translations.js EXTENSION_DIR FILE.po');
    imports.system.exit(2);
}

const bytes = imports.gi.GLib.file_get_contents(poPath)[1];
const po = new TextDecoder().decode(bytes);
const lang = (po.match(/^"Language: (\S+)\\n"$/m) || [])[1];

if (!lang) {
    printErr('the .po file has no Language header');
    imports.system.exit(2);
}

// The directory of the translation files, not LC_MESSAGES: the library appends
// <lang>/LC_MESSAGES/<domain>.mo itself (same path as ExtensionUtils.initTranslations()).
Gettext.bindtextdomain('snowtale-gnome', `${dir}/locale`);
Gettext.textdomain('snowtale-gnome');

let total = 0;
const bad = [];
const re = /^msgid "((?:[^"\\]|\\.)*)"\nmsgstr "((?:[^"\\]|\\.)*)"/gm;
let m;
while ((m = re.exec(po)) !== null) {
    const id = JSON.parse(`"${m[1]}"`);
    const expected = JSON.parse(`"${m[2]}"`);
    if (!id || m[2] === '')
        continue;                       // the header and untranslated entries
    total++;
    const got = Gettext.dgettext('snowtale-gnome', id);
    if (got !== expected)
        bad.push([id, got]);
}

print(`    translation ${lang}: ${total} strings checked, ${bad.length} missing or different`);
bad.forEach(([id, got]) => print(`      ${JSON.stringify(id)} -> ${JSON.stringify(got)}`));
imports.system.exit(bad.length ? 1 : 0);
