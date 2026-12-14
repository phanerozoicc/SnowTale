#!/usr/bin/env bash
# Loads the extension in this machine's own GNOME Shell (45 and later) and checks what a user
# would see — without anything appearing on the desktop and without touching one user setting:
# the shell runs headless (no window) with two virtual monitors, on a private D-Bus session, a
# private HOME and its own Wayland display. What is on the virtual monitors is read back through
# the shell's own screenshot interface.
#
#   linux/gnome-extension/scripts/verify-headless.sh [--keep] [--no-build] [--out DIR]
#
#     --out DIR   screenshots and the shell's log (default /tmp/snowtale-verify/gnome-headless)
#     --no-build  test _build/SnowTale@phanerozoicc.zip as it is
#     --keep      leave the shell running (its D-Bus address is in OUT/bus.address) to look at
#                 it with gnome-extensions or gsettings (those need HOME=OUT/home,
#                 DBUS_SESSION_BUS_ADDRESS from OUT/bus.address and
#                 GSETTINGS_SCHEMA_DIR=OUT/home/.local/share/gnome-shell/extensions/<uuid>/schemas)
#
# Needs GNOME Shell 45 or later (it is this machine's shell that is tested), gjs, make,
# glib-compile-schemas, msgfmt, zip, gdbus (libglib2.0-bin), dbus-run-session (dbus), python3.
#
# What is verified, and how:
#   1. unit tests and the zip build;
#   2. the shell enables the extension without an error; one snow layer per monitor, of the
#      monitor's size;
#   3. snow falls: two screenshots taken a moment apart differ on both monitors; with "Snowing"
#      switched off in the top bar menu they are identical;
#   4. the monitor menu lists both monitors; selecting none removes the layers;
#   5. the preferences window opens (inside the headless shell) and closes;
#   6. disabling and enabling the extension three times leaves exactly one layer per monitor;
#   7. the shell's log has no JavaScript error of the extension.
#
# The headless shell has no vblank: while something animates, its frame clock runs as fast as it
# can, so the extension keeps one core busy here. A real display paces the frames, which is why
# this script measures no CPU.
#
# The shell is queried through org.gnome.Shell.Eval, which it answers only in its unsafe mode
# (the --unsafe-mode it is started with); nothing of that is needed to run the extension itself.

set -uo pipefail

HERE="$(cd "$(dirname "$(readlink -f "$0")")" && pwd)"
EXT_DIR="$(dirname "$HERE")"
UUID="SnowTale@phanerozoicc"
SCHEMA="org.gnome.shell.extensions.snowtale"
DISPLAY_NAME="wayland-snowtale-verify"
KEEP=0
BUILD=1
OUT="/tmp/snowtale-verify/gnome-headless"

while [ $# -gt 0 ]; do
    case "$1" in
        --keep) KEEP=1 ;;
        --no-build) BUILD=0 ;;
        --out) OUT="$2"; shift ;;
        -h|--help) sed -n '2,/^# The headless shell/p' "$0" | sed '$d' | sed 's/^# \{0,1\}//'; exit 0 ;;
        *) echo "unknown argument: $1" >&2; exit 2 ;;
    esac
    shift
done

command -v gdbus >/dev/null 2>&1 || { echo "gdbus is required (package libglib2.0-bin)" >&2; exit 1; }
command -v dbus-run-session >/dev/null 2>&1 || { echo "dbus-run-session is required (package dbus)" >&2; exit 1; }
major="$(gnome-shell --version 2>/dev/null | sed -nE 's/^GNOME Shell ([0-9]+).*/\1/p')"
if [ -z "$major" ] || [ "$major" -lt 45 ]; then
    echo "this script tests the build for GNOME Shell 45 and later; this machine has: $(gnome-shell --version 2>&1)" >&2
    exit 1
fi
SHELL_VERSION="$(gnome-shell --version 2>/dev/null | sed -E 's/^GNOME Shell //')"

FAILS=0
step()   { printf '\n==> %s\n' "$*"; }
note()   { printf '    %s\n' "$*"; }
ok()     { printf '    PASS  %s\n' "$*"; }
failed() { printf '    FAIL  %s\n' "$*"; FAILS=$((FAILS + 1)); }
check()  { if [ "$1" = 1 ]; then ok "$2"; else failed "$2"; fi; }
jget()   { grep -oE "\"$1\":(\"[^\"]*\"|true|false|null|-?[0-9]+)" <<<"${2:-}" | head -n 1 \
              | cut -d: -f2- | sed -E 's/^"(.*)"$/\1/'; }
# jarr FIELD JSON -> an array field, either of scalars or of arrays: '[1,2]' or '[[0,0,800,600]]'
jarr()   { grep -oE "\"$1\":\[[^]]*\](,\[[^]]*\])*" <<<"${2:-}" | head -n 1 | cut -d: -f2-; }
# nlayers STATE -> number of snow layers ('[]' is none)
nlayers() { local a; a="$(jarr layers "${1:-}")"; [ "$a" = "[]" ] && { echo 0; return; }
    grep -o '\[' <<<"$a" | wc -l | tr -d ' ' | sed 's/^/echo $(( /; s/$/ - 1 ))/' | bash; }

WORK=""
SHELL_PID=""
cleanup() {
    if [ -n "$SHELL_PID" ]; then
        kill "$SHELL_PID" 2>/dev/null
        wait "$SHELL_PID" 2>/dev/null
    fi
    if [ "$KEEP" = 1 ]; then
        note "kept: the shell's D-Bus address is in $OUT/bus.address, its log in $OUT/shell.log"
    else
        rm -rf -- "$WORK"
    fi
}
trap cleanup EXIT

if [ "$BUILD" = 1 ]; then
    step "unit tests, schema check and the zip for GNOME Shell 45 and later (gjs, no display)"
    if ! make -C "$EXT_DIR" zip-gnome45 check; then
        echo "build failed"; exit 1
    fi
fi
ZIP="$EXT_DIR/_build/$UUID.zip"
[ -f "$ZIP" ] || { echo "not built: $ZIP (run without --no-build)" >&2; exit 1; }

step "a headless GNOME Shell $SHELL_VERSION: two virtual monitors, a private session bus and HOME"
WORK="$(mktemp -d "${TMPDIR:-/tmp}/snowtale-headless.XXXXXX")"
EXT="$WORK/home/.local/share/gnome-shell/extensions/$UUID"
mkdir -p "$EXT" "$WORK/run" "$OUT"
chmod 700 "$WORK/run"
unzip -q "$ZIP" -d "$WORK/home/.local/share/gnome-shell/extensions"
# What the shell process starts with. The settings are written before the shell exists: it
# enables the extension right at start-up. 20 fps keeps the headless shell's busy frame clock
# (no vblank there) within limits.
cat >"$WORK/start.sh" <<EOF
#!/usr/bin/env bash
echo "\$DBUS_SESSION_BUS_ADDRESS" > "$OUT/bus.address"
export GSETTINGS_SCHEMA_DIR="$EXT/schemas"
gsettings set org.gnome.shell enabled-extensions "['$UUID']"
gsettings set org.gnome.shell disable-user-extensions false
gsettings set $SCHEMA fps 20
exec gnome-shell --headless --no-x11 --unsafe-mode --wayland-display "$DISPLAY_NAME" \\
    --virtual-monitor 800x600 --virtual-monitor 640x480
EOF
chmod +x "$WORK/start.sh"
rm -f "$OUT/bus.address" "$OUT/shell.log"
nice -n 10 env -i HOME="$WORK/home" XDG_CONFIG_HOME="$WORK/home/.config" XDG_CACHE_HOME="$WORK/home/.cache" \
    XDG_DATA_HOME="$WORK/home/.local/share" XDG_RUNTIME_DIR="$WORK/run" XDG_SESSION_TYPE=wayland \
    WAYLAND_DISPLAY="$DISPLAY_NAME" LANG="${LANG:-C.UTF-8}" PATH="$PATH" \
    dbus-run-session -- bash "$WORK/start.sh" >"$OUT/shell.log" 2>&1 &
SHELL_PID=$!

# The shell logs "GNOME Shell started" once its start-up is over; the extension is started
# right before that.
for i in $(seq 1 180); do
    grep -q "GNOME Shell started" "$OUT/shell.log" 2>/dev/null && break
    kill -0 "$SHELL_PID" 2>/dev/null || break
    sleep 0.5
done
if ! grep -q "GNOME Shell started" "$OUT/shell.log" 2>/dev/null; then
    failed "the shell did not start"
    tail -n 30 "$OUT/shell.log" | sed 's/^/    /'
    exit 1
fi
note "started after $((i / 2)) s"
BUS="$(sed -n '1p' "$OUT/bus.address")"
[ -n "$BUS" ] || { failed "the shell did not write its D-Bus address"; exit 1; }
bus() { gdbus call --address "$BUS" "$@"; }
# gs KEY VALUE / gsget KEY: the extension's settings as the preferences window writes them.
gs()   { HOME="$WORK/home" XDG_CONFIG_HOME="$WORK/home/.config" DBUS_SESSION_BUS_ADDRESS="$BUS" \
         GSETTINGS_SCHEMA_DIR="$EXT/schemas" gsettings set "$SCHEMA" "$1" "$2"; }
gsget() { HOME="$WORK/home" XDG_CONFIG_HOME="$WORK/home/.config" DBUS_SESSION_BUS_ADDRESS="$BUS" \
          GSETTINGS_SCHEMA_DIR="$EXT/schemas" gsettings get "$SCHEMA" "$1"; }

# ev 'JavaScript' -> the reply of org.gnome.Shell.Eval. The shell's own modules are ES modules
# there and are imported inside the evaluated code.
ev() {
    bus --dest org.gnome.Shell --object-path /org/gnome/Shell --method org.gnome.Shell.Eval "$1" 2>&1 | python3 -c '
import ast, json, re, sys
text = sys.stdin.read().strip()
text = re.sub(r"^\((true|false),", lambda m: "(True," if m.group(1) == "true" else "(False,", text)
try:
    ok, value = ast.literal_eval(text)
    if isinstance(value, str):
        value = json.loads(value)
except (ValueError, SyntaxError):
    print("EVAL-FAILED: " + text[:400]); sys.exit(1)
if ok is not True:
    print("EVAL-FAILED: " + str(value)); sys.exit(1)
print(value if isinstance(value, str) else json.dumps(value, ensure_ascii=False))
'
}

STATE_JS="$(cat <<'EOF'
(async () => {
    const Main = await import('resource:///org/gnome/shell/ui/main.js');
    if (Main.overview.visible)
        Main.overview.hide();
    await new Promise(r => GLib.timeout_add(GLib.PRIORITY_DEFAULT, 500, () => { r(); return GLib.SOURCE_REMOVE; }));
    const layers = [];
    const walk = a => {
        if (a.name === 'snowTaleSnow')
            layers.push([a.x, a.y, a.width, a.height, a.visible]);
        a.get_children().forEach(walk);
    };
    walk(global.stage);
    const ind = Main.panel.statusArea['SnowTale'];
    return JSON.stringify({
        overview: Main.overview.visible,
        layers,
        monitors: Main.layoutManager.monitors.map(m => [m.x, m.y, m.width, m.height]),
        indicator: !!ind,
        windows: global.get_window_actors().map(a => a.meta_window.get_title()),
    });
})()
EOF
)"
state() { ev "$STATE_JS"; }

# shot NAME X Y W H: that area of the stage (through the shell's screenshot interface).
# shot NAME 'X Y W H': that area of the stage, through the shell's screenshot interface
# (GNOME Shell 45 takes a "cursor" flag that 46 no longer has).
shot() {
    local x y w h
    read -r x y w h <<<"$2"
    bus --dest org.gnome.Shell.Screenshot --object-path /org/gnome/Shell/Screenshot \
        --method org.gnome.Shell.Screenshot.ScreenshotArea "$x" "$y" "$w" "$h" false "$OUT/$1.png" >/dev/null 2>&1 ||
    bus --dest org.gnome.Shell.Screenshot --object-path /org/gnome/Shell/Screenshot \
        --method org.gnome.Shell.Screenshot.ScreenshotArea "$x" "$y" "$w" "$h" false false "$OUT/$1.png" >/dev/null 2>&1
}
# pixels A B -> 'same' or 'changed N' (N pixels whose colour differs by more than 12/255 in a
# channel; the PNG files themselves may differ for identical pixels).
pixels() {
    gjs -c '
const [a, b] = ARGV;
const GdkPixbuf = imports.gi.GdkPixbuf;
const pa = GdkPixbuf.Pixbuf.new_from_file(a);
const pb = GdkPixbuf.Pixbuf.new_from_file(b);
if (pa.get_width() !== pb.get_width() || pa.get_height() !== pb.get_height()) {
    print("changed size");
} else {
    const da = new Uint8Array(pa.get_pixels());
    const db = new Uint8Array(pb.get_pixels());
    const n = pa.get_n_channels(), w = pa.get_width(), h = pa.get_height(), rs = pa.get_rowstride();
    let count = 0;
    for (let y = 0; y < h; y++) {
        for (let x = 0; x < w; x++) {
            const o = y * rs + x * n;
            if (Math.abs(da[o] - db[o]) > 12 || Math.abs(da[o + 1] - db[o + 1]) > 12 ||
                Math.abs(da[o + 2] - db[o + 2]) > 12)
                count++;
        }
    }
    print(count ? "changed " + count : "same");
}' "$1" "$2" 2>/dev/null
}
# moving NAME 'X Y W H' -> 'moving' when two screenshots of the area, 0.7 s apart, differ,
# 'still' when they show the same pixels, 'no-screenshot' when the shell gave none.
moving() {
    local r
    shot "$1-a" "$2"
    sleep 0.7
    shot "$1-b" "$2"
    [ -s "$OUT/$1-a.png" ] && [ -s "$OUT/$1-b.png" ] || { echo no-screenshot; return; }
    r="$(pixels "$OUT/$1-a.png" "$OUT/$1-b.png")"
    case "$r" in
        same) echo still ;;
        changed*) echo "moving ($r)" ;;
        *) echo "no-screenshot (${r:-no comparison})" ;;
    esac
}

extension_state() { # -> 'ENABLED' or the error text
    bus --dest org.gnome.Shell.Extensions --object-path /org/gnome/Shell/Extensions \
        --method org.gnome.Shell.Extensions.GetExtensionInfo "$UUID" | tr ',' '\n' | grep -E "'(state|error)'" | tr -d " \n" | tr '\n' ' '
}
M1="0 40 800 560"      # monitor 1 without the top bar (its clock changes)
M2="800 0 640 480"

step "the shell enables the extension"
s="$(state)"
for i in $(seq 1 20); do
    [ "$(jget overview "${s:-}")" = false ] && [ "$(jget indicator "${s:-}")" = true ] && break
    sleep 0.5
    s="$(state)"
done
info="$(extension_state)"
check "$(grep -q "'state':<1.0>'error':<''>" <<<"$info" && echo 1 || echo 0)" "the extension is ENABLED with no error ($info)"
n="$(nlayers "${s:-}")"
check "$([ "$n" = 2 ] && echo 1 || echo 0)" "one snow layer per monitor: $n layers $(jarr layers "${s:-}")"
check "$([ "$(jget indicator "${s:-}")" = true ] && [ "$(jget overview "${s:-}")" = false ] && echo 1 || echo 0)" "the snowflake is in the top bar"

step "snow falls on both monitors"
m1="$(moving snow-m1 "$M1")"
m2="$(moving snow-m2 "$M2")"
check "$([[ "$m1" == moving* ]] && [[ "$m2" == moving* ]] && echo 1 || echo 0)" "two screenshots 0.7 s apart differ on monitor 1 ($m1) and monitor 2 ($m2)"
bus --dest org.gnome.Shell.Screenshot --object-path /org/gnome/Shell/Screenshot \
    --method org.gnome.Shell.Screenshot.Screenshot false false "$OUT/snow.png" >/dev/null 2>&1

step "the top bar menu"
menu="$(ev "$(cat <<'EOF'
(async () => {
    const Main = await import('resource:///org/gnome/shell/ui/main.js');
    const ind = Main.panel.statusArea['SnowTale'];
    if (!ind)
        return JSON.stringify({error: 'no indicator'});
    ind.menu.open();
    await new Promise(r => GLib.timeout_add(GLib.PRIORITY_DEFAULT, 700, () => { r(); return GLib.SOURCE_REMOVE; }));
    ind.refreshMonitorMenu();
    const entries = ind._monitorsItem.menu._getMenuItems().map(r => (r.label && r.label.text) || '');
    const result = {open: ind.menu.isOpen, on: ind._switchItem._switch.state, entries};
    ind._switchItem.toggle();
    await new Promise(r => GLib.timeout_add(GLib.PRIORITY_DEFAULT, 300, () => { r(); return GLib.SOURCE_REMOVE; }));
    result.onAfterToggle = ind._switchItem._switch.state;
    ind.menu.close();
    return JSON.stringify(result);
})()
EOF
)")"
check "$([ "$(jget open "${menu:-}")" = true ] && [ "$(jget on "${menu:-}")" = true ] && echo 1 || echo 0)" "the menu opens with the switch on"
n="$(grep -o '"[^"]*"' <<<"$(jarr entries "${menu:-}")" | wc -l | tr -d ' ')"
check "$([ "$n" = 3 ] && echo 1 || echo 0)" "the monitor menu lists 'all monitors' and both monitors ($n entries: $(jarr entries "${menu:-}"))"
check "$([ "$(jget onAfterToggle "${menu:-}")" = false ] && echo 1 || echo 0)" "the switch turns the snow off"
sleep 1.5
check "$([ "$(gsget enabled)" = false ] && echo 1 || echo 0)" "the setting 'enabled' is false ($(gsget enabled))"
m1="$(moving paused-m1 "$M1")"
m2="$(moving paused-m2 "$M2")"
check "$([ "$m1" = still ] && [ "$m2" = still ] && echo 1 || echo 0)" "nothing moves any more: identical screenshots on monitor 1 ($m1) and monitor 2 ($m2)"
gs enabled true
sleep 1
r="$(moving again-m1 "$M1")"
check "$([[ "$r" == moving* ]] && echo 1 || echo 0)" "and it snows again once 'enabled' is true ($r)"

step "selecting no monitor removes the layers"
gs monitors "''"
for i in $(seq 1 10); do [ "$(nlayers "$(state)")" -gt 0 ] || break; sleep 0.5; done
s="$(state)"
check "$([ "$(nlayers "${s:-}")" = 0 ] && echo 1 || echo 0)" "monitors = '': no snow layer is left ($(jarr layers "${s:-}"))"
gs monitors "'all'"
for i in $(seq 1 10); do [ "$(nlayers "$(state)")" = 2 ] && break; sleep 0.5; done
check "$([ "$(nlayers "$(state)")" = 2 ] && echo 1 || echo 0)" "monitors = 'all': both layers are back"

step "the preferences window opens inside the headless shell"
env -i HOME="$WORK/home" XDG_CONFIG_HOME="$WORK/home/.config" XDG_RUNTIME_DIR="$WORK/run" \
    WAYLAND_DISPLAY="$DISPLAY_NAME" DBUS_SESSION_BUS_ADDRESS="$BUS" PATH="$PATH" \
    timeout 10 gnome-extensions prefs "$UUID" >/dev/null 2>&1
found=""
for i in $(seq 1 40); do
    if grep -q '"SnowTale"' <<<"$(jarr windows "$(state)")"; then
        found=1
        break
    fi
    sleep 0.5
done
check "$([ -n "$found" ] && echo 1 || echo 0)" "a window named SnowTale is on the stage (${i} half-seconds)"
bus --dest org.gnome.Shell.Screenshot --object-path /org/gnome/Shell/Screenshot \
    --method org.gnome.Shell.Screenshot.Screenshot false false "$OUT/prefs.png" >/dev/null 2>&1
closed="$(ev "$(cat <<'EOF'
(async () => {
    const w = global.get_window_actors().map(a => a.meta_window).find(m => m.get_title() === 'SnowTale');
    if (!w)
        return 'no-window';
    w.delete(0);
    await new Promise(r => GLib.timeout_add(GLib.PRIORITY_DEFAULT, 1500, () => { r(); return GLib.SOURCE_REMOVE; }));
    return global.get_window_actors().some(a => a.meta_window.get_title() === 'SnowTale') ? 'still-there' : 'closed';
})()
EOF
)")"
check "$([ "$closed" = closed ] && echo 1 || echo 0)" "it closes again ($closed)"

step "disable / enable three times"
for i in 1 2 3; do
    bus --dest org.gnome.Shell.Extensions --object-path /org/gnome/Shell/Extensions \
        --method org.gnome.Shell.Extensions.DisableExtension "$UUID" >/dev/null
    sleep 0.7
    [ "$(nlayers "$(state)")" = 0 ] || failed "cycle $i: a layer is left after disabling: $(jarr layers "$(state)")"
    bus --dest org.gnome.Shell.Extensions --object-path /org/gnome/Shell/Extensions \
        --method org.gnome.Shell.Extensions.EnableExtension "$UUID" >/dev/null
    sleep 0.7
    n="$(nlayers "$(state)")"
    [ "$n" = 2 ] || failed "cycle $i: $n layers after enabling"
done
info="$(extension_state)"
check "$(grep -q "'state':<1.0>'error':<''>" <<<"$info" && echo 1 || echo 0)" "after three cycles: two layers per round and the extension is ENABLED ($info)"
r="$(moving cycled-m1 "$M1")"
check "$([[ "$r" == moving* ]] && echo 1 || echo 0)" "and it snows ($r)"

step "the shell's log"
errors="$(grep -cE "JS ERROR|Extension $UUID: " "$OUT/shell.log")"
check "$([ "$errors" = 0 ] && echo 1 || echo 0)" "no JavaScript error of the extension ($errors lines)"
[ "$errors" = 0 ] || grep -nE -A8 "JS ERROR|Extension $UUID: " "$OUT/shell.log" | head -n 40 | sed 's/^/    /'

printf '\n%s\n' "$([ "$FAILS" = 0 ] && echo "all checks passed; screenshots in $OUT" || echo "$FAILS check(s) failed; see $OUT")"
[ "$FAILS" = 0 ]
