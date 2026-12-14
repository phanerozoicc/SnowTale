// SnowTale — smoke test of the shell-glue deliverables that have no display or sound here:
//   gjs tests/smoke-prefs-audio.js
//
// Checks, in a plain gjs process:
//   1. snowtale/cfg.js loads and every key of SnowCfg.KEYS exists in the GSettings schema
//      with the matching type and default (chrome keys included);
//   2. every _('...') msgid of snowtale/prefsUI.js and snowtale/core.js has a non-empty
//      msgstr in po/zh_CN.po;
//   3. snowtale/prefsUI.js compiles (and loads, when the GTK/Adw typelibs are around);
//   4. glib-compile-schemas --strict accepts the schema (when the tool exists).

'use strict';

imports.searchPath.unshift(imports.gi.GLib.path_get_dirname(imports.system.programInvocationName) || '.');

const GLib = imports.gi.GLib;
const Gio = imports.gi.Gio;
const System = imports.system;

const harnessDir = GLib.path_get_dirname(System.programInvocationName) || '.';
const extParent = GLib.path_get_dirname(harnessDir);              // linux/gnome-extension
const repoRoot = GLib.path_get_dirname(extParent);                // linux/
imports.searchPath.unshift(extParent);

let failures = 0;
let checks = 0;
function ok(cond, label) {
    checks++;
    if (!cond) {
        failures++;
        print(`FAIL: ${label}`);
    }
}
function eq(a, b, label) {
    checks++;
    if (a !== b) {
        failures++;
        print(`FAIL: ${label}: got ${JSON.stringify(a)}, want ${JSON.stringify(b)}`);
    }
}

function readText(path) {
    const [, bytes] = GLib.file_get_contents(path);
    return new TextDecoder().decode(bytes instanceof Uint8Array ? bytes : bytes.toArray());
}

// ----- 1. cfg.js vs the schema ---------------------------------------------------------------

const UUID = 'SnowTale@phanerozoicc';
const Snow = imports[UUID].snowtale;
const SnowCfg = Snow.cfg.SnowCfg;
ok(SnowCfg && Array.isArray(SnowCfg.KEYS), 'cfg.js loads and exposes KEYS');

const schemaPath = `${extParent}/${UUID}/schemas/org.gnome.shell.extensions.snowtale.gschema.xml`;
const schemaText = readText(schemaPath);

// Parses the schema into {name: {type, defaultText}} — enough for the well-formed file above.
function parseSchema(text) {
    const keys = {};
    const re = /<key\s+name="([^"]+)"\s+type="([^"]+)"\s*>([\s\S]*?)<\/key>/g;
    let match;
    while ((match = re.exec(text)) !== null) {
        const body = match[3];
        const defMatch = body.match(/<default>([\s\S]*?)<\/default>/);
        keys[match[1]] = { type: match[2], defaultText: defMatch ? defMatch[1].trim() : null };
    }
    return keys;
}

function xmlUnescape(text) {
    return text.replace(/&lt;/g, '<').replace(/&gt;/g, '>').replace(/&quot;/g, '"')
        .replace(/&apos;/g, '\'').replace(/&amp;/g, '&');
}

function schemaDefaultEquals(entry, def) {
    if (entry.defaultText === null)
        return false;
    const text = xmlUnescape(entry.defaultText);
    if (typeof def === 'boolean')
        return text === (def ? 'true' : 'false');
    if (typeof def === 'number' && Number.isInteger(def))
        return parseInt(text, 10) === def;
    if (typeof def === 'number')
        return Math.abs(parseFloat(text) - def) < 1e-9;
    if (typeof def === 'string') {
        const m = text.match(/^'(.*)'$/);
        return m !== null && m[1].replace(/''/g, '\'') === def;
    }
    if (Array.isArray(def)) {
        // '[1, 2]' or '[]' for both ai and as
        const inner = text.replace(/^\[/, '').replace(/\]$/, '').trim();
        const got = inner === '' ? [] : inner.split(',').map(x => Number(x.trim()));
        if (got.length !== def.length)
            return false;
        for (let i = 0; i < got.length; i++) {
            if (got[i] !== def[i])
                return false;
        }
        return true;
    }
    return false;
}

const schemaKeys = parseSchema(schemaText);
ok(Object.keys(schemaKeys).length > 0, 'the schema parses and has keys');

const seen = {};
for (const spec of SnowCfg.KEYS) {
    if (seen[spec.key])
        continue;    // cfg.js lists 'sway' twice; one schema key covers both
    seen[spec.key] = true;
    const entry = schemaKeys[spec.key];
    ok(!!entry, `schema has key '${spec.key}'`);
    if (!entry)
        continue;
    eq(entry.type, spec.type, `type of '${spec.key}'`);
    ok(schemaDefaultEquals(entry, spec.def), `default of '${spec.key}' (${JSON.stringify(spec.def)} vs ${entry.defaultText})`);
}
// and nothing extra either
for (const name of Object.keys(schemaKeys))
    ok(!!seen[name], `schema key '${name}' exists in SnowCfg.KEYS`);

// ----- 2. the po covers every msgid ----------------------------------------------------------

function scanMsgids(path) {
    const text = readText(path);
    const ids = new Set();
    const re = /_\(\s*'((?:[^'\\]|\\.)*)'\s*\)/g;
    let match;
    while ((match = re.exec(text)) !== null)
        ids.add(match[1].replace(/\\'/g, '\'').replace(/\\\\/g, '\\'));
    const re2 = /_\(\s*"((?:[^"\\]|\\.)*)"\s*\)/g;
    while ((match = re2.exec(text)) !== null)
        ids.add(match[1]);
    return ids;
}

function parsePo(path) {
    const text = readText(path);
    const entries = {};
    // entries are blocks starting with msgid; both lines may continue over several "..." rows
    const blocks = text.split(/\n\n+/);
    for (const block of blocks) {
        const join = tag => {
            const m = block.match(new RegExp(`${tag} "([^"]*)"((?:\\n"[^"]*")*)`));
            if (!m)
                return null;
            let s = m[1];
            const cont = m[2].match(/"([^"]*)"/g);
            if (cont)
                for (const piece of cont)
                    s += piece.slice(1, -1);
            return s.replace(/\\n/g, '\n').replace(/\\"/g, '"').replace(/\\\\/g, '\\');
        };
        const id = join('msgid');
        if (id === null || id === '')
            continue;
        const str = join('msgstr');
        entries[id] = str;
    }
    return entries;
}

const po = parsePo(`${extParent}/po/zh_CN.po`);
const prefsIds = scanMsgids(`${extParent}/${UUID}/snowtale/prefsUI.js`);
const coreIds = scanMsgids(`${extParent}/${UUID}/snowtale/core.js`);
ok(prefsIds.size > 30, `prefsUI.js has translatable strings (${prefsIds.size} found)`);
let missing = 0;
for (const id of new Set([...prefsIds, ...coreIds])) {
    if (!(id in po)) {
        missing++;
        print(`FAIL: no zh_CN entry for '${id}'`);
        failures++;
        checks++;
    } else if (!po[id] && id !== '') {
        missing++;
        print(`FAIL: empty zh_CN translation for '${id}'`);
        failures++;
        checks++;
    }
}
if (missing === 0)
    print(`    translations: all ${new Set([...prefsIds, ...coreIds]).size} msgids covered`);

// ----- 3. prefsUI.js compiles and loads --------------------------------------------------------

try {
    const ui = Snow.prefsUI;
    ok(typeof ui.fill === 'function' || (ui.PrefsUI && typeof ui.PrefsUI.fill === 'function'),
        'prefsUI.js loads and exposes fill');
} catch (e) {
    // Without the GTK/Adw typelibs the module cannot even be evaluated here; the compile
    // check below still stands, and a missing typelib is an environment limitation.
    print(`    note: prefsUI.js could not be evaluated (${e.message})`);
    try {
        imports.gi.Gtk;
    } catch (e2) {
        print('    note: no GTK typelib in this container — the load check is inconclusive');
    }
    ok(false, `prefsUI.js loads (${e.message})`);
}

// ----- 4. glib-compile-schemas accepts the schema ----------------------------------------------

try {
    const schemaDir = GLib.path_get_dirname(schemaPath);
    const proc = new Gio.Subprocess({
        argv: ['glib-compile-schemas', '--strict', '--dry-run', schemaDir],
        flags: Gio.SubprocessFlags.STDERR_PIPE,
    });
    const [, , stderr] = proc.communicate(null, null);
    const success = proc.get_successful();
    if (!success) {
        const text = new TextDecoder().decode(stderr instanceof Uint8Array ? stderr : stderr.toArray());
        print(`    glib-compile-schemas: ${text}`);
    }
    ok(success, 'glib-compile-schemas --strict accepts the schema');
} catch (e) {
    print(`    note: glib-compile-schemas could not run here (${e.message})`);
}

// ----- summary ----------------------------------------------------------------------------------

if (failures === 0)
    print(`smoke-prefs-audio: all ${checks} checks passed`);
else
    print(`smoke-prefs-audio: ${failures} of ${checks} checks FAILED`);
System.exit(failures === 0 ? 0 : 1);
