// SnowTale — checks that the translation packed into the built extension is complete.
//
//   gjs tests/check-translations.js EXTENSION_DIR FILE.po
//
// Runs in a plain gjs process (no display, no shell): for every msgid of the .po file it
// looks the translation up in the catalog the extension ships
// (EXTENSION_DIR/locale/<lang>/LC_MESSAGES/snowtale-gnome.mo) and compares it with the
// msgstr of the .po file. The exit code is 1 when a string is missing or different.
// A msgstr that equals its msgid (a name, for instance) is accepted.
//
// The catalog is parsed directly instead of going through gettext because gettext depends
// on the locale of the process: in a C locale (a CI worker without LANG, for instance)
// Gettext.dgettext() returns every msgid untranslated and the check fails for the wrong
// reason. This script only cares about the bytes inside the .mo file.

const {GLib} = imports.gi;

const [dir, poPath] = [ARGV[0], ARGV[1]];
if (!dir || !poPath) {
    printErr('usage: check-translations.js EXTENSION_DIR FILE.po');
    imports.system.exit(2);
}

function readFile(path) {
    // file_get_contents throws for a missing file instead of returning [false, …], so the
    // existence has to be probed first.
    if (!GLib.file_test(path, GLib.FileTest.EXISTS))
        return null;
    const [, bytes] = GLib.file_get_contents(path);
    return bytes instanceof Uint8Array ? bytes : bytes.toArray();
}

// Parses a GNU gettext .mo catalog into a Map msgid -> msgstr. Handles both endiannesses;
// plural translations are ignored (the check only looks up singular msgids, like the
// extension's _() does).
function parseMo(data) {
    if (data.length < 28)
        throw new Error('too short for a .mo catalog');
    const view = new DataView(data.buffer, data.byteOffset, data.byteLength);
    const magicLE = view.getUint32(0, true);
    const little = magicLE === 0x950412de;
    if (!little && magicLE !== 0xde120495)
        throw new Error(`bad magic 0x${magicLE.toString(16)}`);
    const u32 = (off) => view.getUint32(off, little);
    const count = u32(8);
    const idsOff = u32(12);
    const strsOff = u32(16);
    const decoder = new TextDecoder('utf-8');
    const at = (tableOff, i) => {
        const len = u32(tableOff + i * 8);
        const off = u32(tableOff + i * 8 + 4);
        return decoder.decode(data.subarray(off, off + len));
    };
    const map = new Map();
    for (let i = 0; i < count; i++) {
        const id = at(idsOff, i);
        if (id !== '')
            map.set(id, at(strsOff, i));
    }
    return map;
}

const po = new TextDecoder().decode(readFile(poPath));
const lang = (po.match(/^"Language: (\S+)\\n"$/m) || [])[1];

if (!lang) {
    printErr('the .po file has no Language header');
    imports.system.exit(2);
}

const moPath = `${dir}/locale/${lang}/LC_MESSAGES/snowtale-gnome.mo`;
const moBytes = readFile(moPath);
if (moBytes === null) {
    print(`    translation ${lang}: the catalog ${moPath} is missing`);
    imports.system.exit(1);
}
let catalog;
try {
    catalog = parseMo(moBytes);
} catch (e) {
    print(`    translation ${lang}: the catalog ${moPath} is not a valid .mo file: ${e.message}`);
    imports.system.exit(1);
}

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
    const got = catalog.get(id);
    if (got !== expected)
        bad.push([id, got === undefined ? '<not in the catalog>' : got]);
}

print(`    translation ${lang}: ${total} strings checked, ${bad.length} missing or different`);
bad.forEach(([id, got]) => print(`      ${JSON.stringify(id)} -> ${JSON.stringify(got)}`));
imports.system.exit(bad.length ? 1 : 0);
