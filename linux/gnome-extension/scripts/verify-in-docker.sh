#!/usr/bin/env bash
# Loads the SnowTale extension in a REAL GNOME Shell 42 (Ubuntu 22.04) running on Xvfb inside a
# docker container, and captures screenshots as evidence. Nothing is installed on the host and
# the repository is only mounted read-only.
#
#   linux/gnome-extension/scripts/verify-in-docker.sh [--keep] [--no-build] [--out DIR]
#
#     --out DIR   screenshots and logs (default /tmp/snowtale-verify/gnome)
#     --no-build  reuse the existing image snowtale-gnome-verify:22.04
#     --keep      leave the container running for manual inspection
#     CPUS=N      environment variable: CPU limit of the containers (default 4), so that a
#                 machine in use stays responsive
#
# Needs docker. The image is built from scripts/Dockerfile.verify on first use (about 1 GB,
# Ubuntu 22.04 + GNOME Shell 42 + Xvfb). The containers are named snowtale-gnome-test and
# snowtale-gnome-shell; they are removed at the end unless --keep is given.
#
# What is verified, and how:
#   1. gjs unit tests, settings schema check, zip build (no display needed), a preview frame.
#   2. One monitor 1920x1080: the snow layer sits directly above the windows and below the
#      overview / lock screen / top bar; a real click on the snowflake opens the menu; the
#      switch pauses and resumes the snow (measured between two screenshots); overview;
#      fullscreen windows; the 显示器 submenu; the preferences window; disable/enable without
#      leftovers; the lock screen; CPU usage of the shell.
#   3. Two monitors are NOT verified end to end: neither Xvfb nor Xorg with the dummy driver of
#      this image (xserver-xorg-video-dummy 0.3.8, option VirtualHeads) gives two outputs that the
#      shell counts as two monitors, so a one-output 2560x1024 screen is all there is. The monitor
#      selection (which monitors get snow, what is persisted) is covered by the unit tests only;
#      with a single monitor the menu and the setting 'monitors' are checked here.
#   4. The translation packed into the zip is complete (a separate gjs process).
#
# The menu items are found by what they are (the switch item, the submenu item, the n-th entry
# of the submenu), never by their label: inside this container's shell process the translations
# do not load, so the menu is in English there although the zh_CN catalog itself is complete.
# The shell is queried and driven through real XTest input events (xdotool) and through
# org.gnome.Shell.Eval. GNOME Shell 42 answers Eval only in its unsafe mode, which has no command
# line switch there, so this script writes a two-file helper extension into OUT/ (it only turns
# the unsafe mode on) and installs it in the container next to SnowTale. The helper exists only
# in OUT/ and in the throwaway container: it is not part of the extension, of its zip or of this
# repository, and it must not be installed on a real desktop.
#
# Two things cannot be tested as on a desktop and are simulated instead, which is also written
# next to the results: the container has no logind, so the shell creates no lock screen by itself
# (the script creates it inside the shell, the extension is then re-enabled and the screen is
# locked; the shell refuses org.gnome.Shell.Eval while the screen is locked, so the state is
# sampled inside the shell and written to a file); and everything is rendered in software, so the
# CPU numbers are only indicative.

set -uo pipefail

HERE="$(cd "$(dirname "$(readlink -f "$0")")" && pwd)"
EXT_DIR="$(dirname "$HERE")"
IMAGE="${IMAGE:-snowtale-gnome-verify:22.04}"
SHELL_BOX="snowtale-gnome-shell"
TEST_BOX="snowtale-gnome-test"
UUID="SnowTale@phanerozoicc"
HELPER_UUID="SnowTaleVerifyHelper@phanerozoicc"
SCHEMA="org.gnome.shell.extensions.snowtale"
KEEP=0
BUILD=1
OUT="/tmp/snowtale-verify/gnome"
CPUS="${CPUS:-4}"

while [ $# -gt 0 ]; do
    case "$1" in
        --keep) KEEP=1 ;;
        --no-build) BUILD=0 ;;
        --out) OUT="$2"; shift ;;
        -h|--help) sed -n '2,/^# Needs docker/p' "$0" | sed '$d' | sed 's/^# \{0,1\}//'; exit 0 ;;
        *) echo "unknown argument: $1" >&2; exit 2 ;;
    esac
    shift
done

command -v docker >/dev/null 2>&1 || { echo "docker is required" >&2; exit 1; }
# The menu items are compared in Chinese: grep needs a UTF-8 locale for that.
case "${LC_ALL:-${LC_CTYPE:-${LANG:-}}}" in
    *[Uu][Tt][Ff]*) ;;
    *) export LC_ALL=en_US.UTF-8 ;;
esac
mkdir -p "$OUT"

FAILS=0
step()   { printf '\n==> %s\n' "$*"; }
note()   { printf '    %s\n' "$*"; }
ok()     { printf '    PASS  %s\n' "$*"; }
failed() { printf '    FAIL  %s\n' "$*"; FAILS=$((FAILS + 1)); }
check()  { if [ "$1" = 1 ]; then ok "$2"; else failed "$2"; fi; }
is()     { [ "${2:-}" = "$3" ] && echo 1 || echo 0; }   # is NAME ACTUAL EXPECTED

cx()    { docker exec "$SHELL_BOX" "$@"; }
cxi()   { docker exec -i "$SHELL_BOX" "$@"; }
nsh()   { cx bash /tmp/nested-shell.sh "$@"; }
ev()    { nsh ev "$1"; }
run()   { nsh run "$@"; }
bg()    { docker exec -d "$SHELL_BOX" bash /tmp/nested-shell.sh run "$@"; }
shot()  { nsh shot "/out/$1" >/dev/null; }
# jget FIELD JSON -> value of a boolean / null / number / string field
jget()  { grep -oE "\"$1\":(\"[^\"]*\"|true|false|null|-?[0-9]+)" <<<"${2:-}" | head -n 1 \
            | cut -d: -f2- | sed -E 's/^"(.*)"$/\1/'; }
# The rows of the menu come back as ["type", index, on, "label", X, Y]:
#   type    'switch' (the on/off item), 'monitors' (the submenu item), 'all' (the first entry of
#           the submenu), 'monitor' (one entry per monitor)
#   index   of the entry among those of its type (1-based); 'on' = 1 when the switch is on or the
#           entry has a check mark.
# trow TYPE N ROWS -> the Nth row of a type
trow()   { grep -oE "\[\"$1\",[0-9]+,[0-9]+,\"[^\"]*\",-?[0-9]+,-?[0-9]+\]" <<<"${3:-}" | sed -n "${2}p"; }
# txy ROW -> 'X Y'; ton ROW -> 'on'; tcount TYPE ROWS -> number of rows of that type
txy()    { sed -E 's/.*,(-?[0-9]+),(-?[0-9]+)\]$/\1 \2/' <<<"${1:-}"; }
ton()    { sed -E 's/^\["[^"]*",[0-9]+,([0-9]+),.*/\1/' <<<"${1:-}"; }
tlabel() { sed -E 's/^\["[^"]*",[0-9]+,[0-9]+,"(.*)",-?[0-9]+,-?[0-9]+\]$/\1/' <<<"${1:-}"; }
tcount() { grep -oE "\[\"$1\"," <<<"${2:-}" | wc -l | tr -d ' '; }
# xy '[X,Y]' -> 'X Y'
xy()     { grep -oE '[0-9]+' <<<"${1:-}" | head -n 2 | paste -sd ' ' -; }
field() { grep -oE "\"$1\":(\[[^]]*\](,\[[^]]*\])*)" <<<"${2:-}" | head -n 1; }

# --- JavaScript evaluated inside the shell ----------------------------------------------------

STATE_JS="$(cat <<'EOF'
(() => {
    const Main = imports.ui.main;
    const kids = Main.layoutManager.uiGroup.get_children();
    const snow = kids.filter(a => a.name === 'snowTaleSnow');
    const ind = Main.panel.statusArea['SnowTale'];
    const ext = Main.extensionManager.lookup('SnowTale@phanerozoicc');
    const so = ext && ext.stateObj;
    // While the extension is disabled the shell keeps stateObj, but its controller is null.
    const ctrl = so && so.controller ? so.controller : null;
    const settings = ctrl ? ctrl._settings : null;
    const at = a => kids.indexOf(a);
    const states = ['', 'ENABLED', 'DISABLED', 'ERROR', 'OUT_OF_DATE', 'DOWNLOADING',
        'INITIALIZED', 'DISABLING', 'ENABLING', 'UNINSTALLED'];
    return JSON.stringify({
        extension: ext ? (states[ext.state] || String(ext.state)) : 'not loaded',
        startingUp: Main.layoutManager._startingUp,
        enabled: settings ? settings.get_boolean('enabled') : null,
        running: ctrl ? ctrl._running : null,
        playing: ctrl && ctrl._timeline ? ctrl._timeline.is_playing() : null,
        // The timeline is released while nothing moves; a timer is only used when the stage
        // delivers no frames. animating = the extension drives the snow right now.
        animating: ctrl ? (ctrl._running || !!(ctrl._timeline && ctrl._timeline.is_playing()) ||
            ctrl._timeoutId > 0) : null,
        flakes: ctrl ? ctrl._views.filter(v => v).map(v => [v.sim.target, v.sim.count]) : null,
        frames: ctrl ? ctrl._frames : null,
        fps: settings ? settings.get_int('fps') : null,
        intensity: settings ? settings.get_int('intensity') : null,
        monitorsSetting: settings ? settings.get_string('monitors') : null,
        overFullscreen: settings ? settings.get_boolean('over-fullscreen') : null,
        showIndicator: settings ? settings.get_boolean('show-indicator') : null,
        overview: Main.overview.visible,
        locked: Main.screenShield ? Main.screenShield.active : null,
        snowCount: snow.length,
        visibleCount: snow.filter(a => a.visible).length,
        tracked: Main.layoutManager._trackedActors.filter(t => t.actor && t.actor.name === 'snowTaleSnow').length,
        snow: snow.map(a => [a.x, a.y, a.width, a.height, a.visible, a.reactive]),
        aboveWindows: snow.length > 0 && snow.every(a => at(a) > at(global.window_group)),
        belowOverview: snow.length > 0 && snow.every(a => at(a) < at(Main.layoutManager.overviewGroup)),
        belowShield: snow.length > 0 && snow.every(a => at(a) < at(Main.layoutManager.screenShieldGroup)),
        belowPanel: snow.length > 0 && snow.every(a => at(a) < at(Main.layoutManager.panelBox)),
        stack: kids.map(a => a.name || '-'),
        indicator: ind ? [
            Math.round(ind.get_transformed_position()[0] + ind.width / 2),
            Math.round(ind.get_transformed_position()[1] + ind.height / 2),
        ] : null,
        indicatorVisible: ind ? ind.container.visible : null,
        menuOpen: ind ? ind.menu.isOpen : null,
        submenuOpen: ind ? ind._monitorsItem.menu.isOpen : null,
        monitors: Main.layoutManager.monitors.map(m => [m.x, m.y, m.width, m.height, m.inFullscreen]),
    });
})()
EOF
)"

ROWS_JS="$(cat <<'EOF'
(() => {
    const ind = imports.ui.main.panel.statusArea['SnowTale'];
    if (!ind)
        return '[]';
    const Orn = imports.ui.popupMenu.Ornament;
    const center = r => {
        const p = r.get_transformed_position();
        return [Math.round(p[0] + r.width / 2), Math.round(p[1] + r.height / 2)];
    };
    const text = r => (r.label && r.label.text) || '';
    const rows = [];
    const main = ind.menu.isOpen ? ind.menu._getMenuItems() : [];
    main.forEach(r => {
        if (r === ind._switchItem)
            rows.push(['switch', 1, r._switch.state ? 1 : 0, text(r), ...center(r)]);
        else if (r === ind._monitorsItem)
            rows.push(['monitors', 1, 0, text(r), ...center(r)]);
    });
    // By construction (SnowTaleIndicator.refreshMonitorMenu): the first entry of the submenu is
    // "all monitors", entry n + 1 is monitor n, in the order of the layout manager.
    const sub = ind._monitorsItem.menu.isOpen ? ind._monitorsItem.menu._getMenuItems() : [];
    sub.forEach((r, i) => rows.push([i === 0 ? 'all' : 'monitor', i, r._ornament === Orn.CHECK ? 1 : 0,
        text(r), ...center(r)]));
    return JSON.stringify(rows);
})()
EOF
)"

FULLSCREEN_JS="$(cat <<'EOF'
(() => {
    const w = global.get_window_actors().map(a => a.meta_window).find(m => m.get_title() === 'SnowTale verification');
    if (!w)
        return 'no-window';
    if (w.is_fullscreen())
        w.unmake_fullscreen();
    else
        w.make_fullscreen();
    return String(w.is_fullscreen());
})()
EOF
)"

STEPS_JS="$(cat <<'EOF'
(() => {
    const ctrl = imports.ui.main.extensionManager.lookup('SnowTale@phanerozoicc').stateObj.controller;
    const pacer = ctrl._pacer;
    if (!pacer.__verifyWrapped) {
        const tick = pacer.tick.bind(pacer);
        pacer.__verifySteps = 0;
        pacer.tick = now => {
            const dt = tick(now);
            if (dt > 0)
                pacer.__verifySteps++;
            return dt;
        };
        pacer.__verifyWrapped = true;
    }
    return String(pacer.__verifySteps);
})()
EOF
)"

# The container has no logind, so the shell did not create its ScreenShield (main.js creates it
# only when the session can lock). Creating it here gives the same object a desktop has.
SHIELD_JS="$(cat <<'EOF'
(() => {
    const Main = imports.ui.main;
    if (Main.screenShield)
        return 'exists';
    if (Main.modalCount > 0)
        return 'busy';
    Main.screenShield = new imports.ui.screenShield.ScreenShield();
    return 'created';
})()
EOF
)"

# The shell refuses org.gnome.Shell.Eval while the screen is locked (its unsafe mode is switched
# off while the screen is locked), so this samples the state inside the shell every 200 ms for 17 s,
# writes the samples to OUT/lock-samples.json after 7.8 s and 16.5 s, and unlocks the screen after
# 8 s by itself.
# Each sample: [ms since the lock, shield.active, id of the live controller (0 = the extension is
# disabled by the shell), running, animating, visible layers, frames of the live controller so far].
LOCK_JS="$(cat <<'EOF'
(() => {
    const GLib = imports.gi.GLib;
    const Gio = imports.gi.Gio;
    const Main = imports.ui.main;
    const shield = Main.screenShield;
    if (!shield)
        return 'no-shield';
    if (Main.modalCount > 0)
        return 'busy';
    const samples = [];
    let lastCtrl = null;
    let ctrlId = 0;
    const start = GLib.get_monotonic_time();
    const write = () => Gio.File.new_for_path('/out/lock-samples.json')
        .replace_contents(JSON.stringify(samples), null, false, 0, null);
    GLib.timeout_add(GLib.PRIORITY_DEFAULT, 200, () => {
        // The live controller: the shell disables the extension while the screen is locked
        // (its session mode is 'unlock-dialog', and the extension does not list that mode in
        // metadata.json) and enables it again afterwards, which creates a new controller. A
        // controller read once before the lock would be a dead object after the unlock.
        const ctrl = Main.extensionManager.lookup('SnowTale@phanerozoicc').stateObj.controller;
        if (ctrl && ctrl !== lastCtrl) {
            lastCtrl = ctrl;
            ctrlId++;
        }
        const snow = Main.layoutManager.uiGroup.get_children().filter(a => a.name === 'snowTaleSnow');
        samples.push([
            Math.round((GLib.get_monotonic_time() - start) / 1000),
            shield.active,
            ctrl ? ctrlId : 0,
            ctrl ? ctrl._running : false,
            ctrl ? (!!(ctrl._timeline && ctrl._timeline.is_playing()) || ctrl._timeoutId > 0) : false,
            snow.filter(a => a.visible).length,
            ctrl ? ctrl._frames : 0,
        ]);
        return samples.length < 85;
    });
    GLib.timeout_add(GLib.PRIORITY_DEFAULT, 7800, () => {
        write();
        return GLib.SOURCE_REMOVE;
    });
    GLib.timeout_add(GLib.PRIORITY_DEFAULT, 8000, () => {
        shield.deactivate(false);
        return GLib.SOURCE_REMOVE;
    });
    GLib.timeout_add(GLib.PRIORITY_DEFAULT, 16500, () => {
        write();
        return GLib.SOURCE_REMOVE;
    });
    shield.lock(false);
    return String(shield.active);
})()
EOF
)"

# --- helpers --------------------------------------------------------------------------------------

state() { ev "$STATE_JS"; }

close_overview() {
    local i
    for i in 1 2 3; do
        if [ "$(ev 'imports.ui.main.overview.visible' 2>/dev/null)" = true ]; then
            run xdotool key super
            sleep 2
        else
            return 0
        fi
    done
}

click() { run xdotool mousemove "$1" "$2" click 1; }

open_menu() { # -> prints the rows of the open main menu (the submenu stays closed)
    local x y rows
    if [ "$(jget menuOpen "$(state)")" != true ]; then
        close_overview
        read -r x y <<<"$(xy "$(field indicator "$(state)")")"
        if [ -z "${x:-}" ]; then
            echo '[]'
            return 1
        fi
        click "$x" "$y"
        sleep 1.5
    fi
    rows="$(ev "$ROWS_JS")"
    echo "$rows" > "$OUT/rows-last.json"
    echo "$rows"
}

open_submenu() { # -> prints the rows with the monitor submenu open
    local x y
    read -r x y <<<"$(txy "$(trow monitors 1 "$(open_menu)")")"
    [ -n "${x:-}" ] || return 1
    run xdotool mousemove "$x" "$y"
    sleep 1.5
    if [ "$(jget submenuOpen "$(state)")" != true ]; then
        click "$x" "$y"
        sleep 1.5
    fi
    ev "$ROWS_JS"
}

close_menu() { run xdotool key Escape; sleep 1; run xdotool key Escape; sleep 1; }

wait_state() { # wait_state FIELD EXPECT [SECONDS]: 0 when the state field has the expected value
    local i s
    for i in $(seq 1 $((2 * ${3:-10}))); do
        s="$(state)"
        if [ "$(jget "$1" "${s:-}")" = "$2" ]; then
            LAST_STATE="$s"
            return 0
        fi
        sleep 0.5
    done
    LAST_STATE="${s:-}"
    return 1
}

# Simulation steps per second during SECONDS. A step is one simulated frame; they are counted by
# wrapping the frame pacer of the running extension in place (no file is changed).
steps() {
    local a b
    a="$(ev "$STEPS_JS")"
    sleep "$1"
    b="$(ev "$STEPS_JS")"
    echo $(( (b - a) / $1 ))
}

# gs KEY VALUE: changes a setting from outside the shell, exactly like the preferences window
# does. gsettings only knows the schema of an extension with GSETTINGS_SCHEMA_DIR.
gs() {
    run env "GSETTINGS_SCHEMA_DIR=/home/tester/.local/share/gnome-shell/extensions/$UUID/schemas" \
        gsettings set "$SCHEMA" "$1" "$2"
}

# gsget KEY -> the value read back with gsettings (proves that the write arrived).
gsget() {
    run env "GSETTINGS_SCHEMA_DIR=/home/tester/.local/share/gnome-shell/extensions/$UUID/schemas" \
        gsettings get "$SCHEMA" "$1"
}

# The next shell overwrites its log, so the log of each session is kept per session.
save_log() { nsh log > "$OUT/shell-$1.log" 2>/dev/null; }

# changed A B X Y W H -> number of pixels of the region that differ between two screenshots.
# Snow means: the two frames differ while the snow runs, and are identical while it is paused.
changed() {
    nsh run convert "/out/$1" "/out/$2" -compose difference -composite -crop "$5x$6+$3+$4" +repage \
        -colorspace Gray -threshold 9% -format '%[fx:int(mean*w*h)]' info:
}

# flakes_of STATE -> 'wanted alive' flakes of the first snow layer
flakes_of() { grep -oE '\[[0-9]+,[0-9]+\]' <<<"$(field flakes "${1:-}")" | head -n 1 | tr -d '[]' | tr ',' ' '; }

# two_frames NAME X Y W H -> changed pixels of the region between two screenshots 1.5 s apart
two_frames() {
    shot "a-$1"
    sleep 1.5
    shot "b-$1"
    changed "a-$1" "b-$1" "$2" "$3" "$4" "$5"
}

# cpu -> %CPU of the gnome-shell process (average over the last of three samples)
cpu() {
    local pid
    pid="$(nsh alive gnome-shell | head -n 1)"
    cx top -b -n 3 -d 2 -p "$pid" | awk -v p="$pid" '$1 == p {last = $9} END {print last + 0}'
}

start_session() { # start_session TITLE SCREEN [MONITORS]
    local title="$1" screen="$2" monitors="${3:-}" i
    step "$title: Xvfb $screen${monitors:+, virtual monitors $monitors}, session bus, extension"
    nsh stop >/dev/null 2>&1
    docker exec -e SCREEN="$screen" -e MONITORS="$monitors" "$SHELL_BOX" bash /tmp/nested-shell.sh start
    nsh install "$UUID" "/out/$UUID-gnome42.zip" "$SCHEMA" | grep -v '^    settings'
    nsh install "$HELPER_UUID" "/out/$HELPER_UUID.zip" | grep -v '^    settings'
    docker exec -d "$SHELL_BOX" bash /tmp/nested-shell.sh shell
    if ! nsh wait-shell; then
        failed "$title: the shell did not start"
        nsh log | tail -n 40 | sed 's/^/    /'
        return 1
    fi
    # Nothing animates before the shell has finished starting up; wait for it.
    for i in $(seq 1 40); do
        [ "$(ev 'imports.ui.main.layoutManager._startingUp' 2>/dev/null)" = false ] && break
        sleep 1
    done
    note "startup finished after ${i}s more"
    close_overview
    sleep 2
}

# --- stage 1: build + unit tests --------------------------------------------------------------------

if [ "$BUILD" = 1 ]; then
    step "building the image $IMAGE"
    docker build -t "$IMAGE" -f "$HERE/Dockerfile.verify" "$HERE" || { echo "docker build failed"; exit 1; }
fi

step "unit tests, schema check, zip build and a preview frame (gjs, no display)"
docker run --rm --cpus "$CPUS" --name "$TEST_BOX" -v "$EXT_DIR:/src:ro" -v "$EXT_DIR/../music:/src-music:ro" -v "$OUT:/out" "$IMAGE" bash -eu -c '
    # Without the zips of the host: copied without their timestamps, make would keep them.
    cd /tmp && rm -rf st music && cp -r /src st && cp -r /src-music music 2>/dev/null || true; cd st && rm -rf _build
    echo "    gjs $(gjs --version), $(gnome-shell --version), $(uname -m)"
    make check
    make zip
    cp "_build/'"$UUID"'-gnome42.zip" "_build/'"$UUID"'.zip" /out/
    unzip -l "_build/'"$UUID"'-gnome42.zip" | sed "s/^/    /"
    gjs tests/render-preview.js /out/preview-1080p.png 1920 1080 40
    echo "    translation packed into the zip:"
    rm -rf /tmp/zi && mkdir -p /tmp/zi && unzip -q "_build/'"$UUID"'-gnome42.zip" -d /tmp/zi
    gjs tests/check-translations.js "/tmp/zi/'"$UUID"'" po/zh_CN.po
    echo "    control, the same check with locale/ removed from a copy:"
    rm -rf /tmp/ctl && cp -r "/tmp/zi/'"$UUID"'" /tmp/ctl && rm -rf /tmp/ctl/locale
    gjs tests/check-translations.js /tmp/ctl po/zh_CN.po >/tmp/ctl.out 2>&1 \
        && { echo "the control did not fail"; exit 1; }
    head -n 1 /tmp/ctl.out
    rm -rf /tmp/ctl.out
' || { echo "stage 1 failed"; FAILS=$((FAILS + 1)); }

if [ ! -f "$OUT/$UUID-gnome42.zip" ]; then
    echo "no extension zip was built - stopping"
    exit 1
fi

# The helper is generated here, in OUT/, so that no installable copy of it is kept in the tree.
step "verification helper (unsafe mode of the shell in the container only)"
HELPER_DIR="$OUT/$HELPER_UUID"
rm -rf "$HELPER_DIR" "$OUT/$HELPER_UUID.zip"
mkdir -p "$HELPER_DIR"
cat >"$HELPER_DIR/extension.js" <<'EOF'
// Test helper of linux/gnome-extension/scripts/verify-in-docker.sh. Not part of SnowTale.
//
// GNOME Shell 42 has no --unsafe-mode command line switch (it was added in GNOME 43), so
// org.gnome.Shell.Eval refuses every request until something inside the shell turns the unsafe
// mode on. This extension does exactly that and nothing else, which lets the verification script
// read the state of the shell and of SnowTale while it takes its screenshots.
// Never install it on a desktop you work on.

function enable() {
    global.context.unsafe_mode = true;
}

function disable() {
    global.context.unsafe_mode = false;
}
EOF
cat >"$HELPER_DIR/metadata.json" <<EOF
{
    "uuid": "$HELPER_UUID",
    "name": "SnowTale verification helper",
    "description": "Test helper of verify-in-docker.sh: turns on the unsafe mode of GNOME Shell so that scripts can use org.gnome.Shell.Eval. Do not install.",
    "version": 1,
    "shell-version": ["42"]
}
EOF
(cd "$OUT" && rm -f "$HELPER_UUID.zip" && zip -qr "$HELPER_UUID.zip" "$HELPER_UUID") \
    || { echo "cannot pack the verification helper"; exit 1; }
ok "helper packed into $OUT/$HELPER_UUID.zip"

# --- stage 2: the nested shell ----------------------------------------------------------------------

step "starting the container $SHELL_BOX"
docker rm -f "$SHELL_BOX" >/dev/null 2>&1
# --init: the built-in init process reaps exited children, so nothing lingers as a zombie.
docker run -d --init --cpus "$CPUS" --name "$SHELL_BOX" -v "$OUT:/out" "$IMAGE" sleep infinity >/dev/null || exit 1
docker cp "$HERE/nested-shell.sh" "$SHELL_BOX:/tmp/nested-shell.sh" >/dev/null

finish() {
    step "shell log (all sessions)"
    if ! cat "$OUT"/shell-session-*.log > "$OUT/shell.log" 2>/dev/null; then
        nsh log > "$OUT/shell.log" 2>/dev/null
    fi
    # A "JS ERROR" line does not name the file; the stack lines below it do.
    if grep -A6 -E 'JS ERROR' "$OUT/shell.log" | grep -q "extensions/$UUID/"; then
        failed "the shell log has JavaScript errors of the extension:"
        grep -nE 'JS ERROR' -A 6 "$OUT/shell.log" | grep -B4 -A2 "extensions/$UUID/" | sed 's/^/    /' | head -n 60
    else
        ok "no JavaScript error of the extension in the shell log"
    fi
    grep -nE 'SnowTale|\[SnowTale\]' "$OUT/shell.log" | head -n 30 | sed 's/^/    /'
    note "full log: $OUT/shell.log"
    rm -f "$OUT"/a-*.png "$OUT"/b-*.png
    if [ "$KEEP" = 1 ]; then
        note "keeping $SHELL_BOX (remove it with: docker rm -f $SHELL_BOX)"
    else
        docker rm -f "$SHELL_BOX" >/dev/null 2>&1
    fi
    printf '\n%d checks failed\n' "$FAILS"
    exit "$FAILS"
}

# A dark terminal whose window is larger than the measured region.
TERM=(xterm -bg '#101418' -fg '#e6e6e6' -fa 'Noto Sans CJK SC' -fs 16 -title 'SnowTale verification'
      -e sh -c 'sleep 100000')
REGION=(250 260 700 440)

session_single() {
    local s rows x y n_snow n_paused f1 f2 r60 r30 r10 i wid n_blue n_dark hi hi_alive lo lo_alive mid mid_alive
    local shield c60 c30 coff
    start_session "One monitor" 1920x1080x24 || { save_log session-1; return 1; }

    s="$(state)"; echo "$s" > "$OUT/state-01-started.json"
    note "extension: $(jget extension "$s"), stack (bottom to top): $(sed 's/"stack"://' <<<"$(field stack "$s")")"
    check "$(is extension "$(jget extension "$s")" ENABLED)" "the extension is enabled by the shell"
    check "$([ "$(jget snowCount "${s:-}")" -ge 1 ] && echo 1 || echo 0)" "a snow layer exists ($(jget snowCount "$s") actor, $(jget tracked "$s") tracked by the layout manager)"
    check "$([ "$(jget visibleCount "${s:-}")" -ge 1 ] && echo 1 || echo 0)" "the snow layer is visible"
    check "$(is aboveWindows "$(jget aboveWindows "${s:-}")" true)" "the snow layer is directly above the windows (window_group)"
    check "$(is belowOverview "$(jget belowOverview "${s:-}")" true)" "below the overview"
    check "$(is belowShield "$(jget belowShield "${s:-}")" true)" "below the lock screen"
    check "$(is belowPanel "$(jget belowPanel "${s:-}")" true)" "below the top bar"
    check "$(grep -qE '"snow":\[\[[0-9]+,[0-9]+,1920,1080,true,false\]' <<<"$s" && echo 1 || echo 0)" "it covers the whole monitor and is not reactive (clicks pass through)"
    check "$(is animating "$(jget animating "${s:-}")" true)" "the animation is running (setting: $(jget fps "$s") fps, $(flakes_of "$s" | awk '{print $2}') flakes)"
    # The menu takes the ornament values (check marks) from PopupMenu.Ornament; PopupMenuBase.Ornament
    # does not exist in GNOME Shell 42.
    check "$(is orn "$(ev 'JSON.stringify(imports.ui.popupMenu.Ornament)' 2>/dev/null)" '{"NONE":0,"DOT":1,"CHECK":2,"HIDDEN":3}')" "PopupMenu.Ornament exists in this shell (PopupMenuBase.Ornament: $(ev 'String(imports.ui.popupMenu.PopupMenuBase.Ornament)' 2>/dev/null))"

    step "test windows on the desktop"
    bg "${TERM[@]}" -geometry 120x40+120+100
    bg zenity --info --title "SnowTale" --text "雪花应当绘制在这个窗口之上"
    sleep 6
    n_snow="$(two_frames 01-snow-over-windows.png "${REGION[@]}")"
    note "pixels that changed inside the terminal between two frames 1.5 s apart: $n_snow"
    check "$([ "${n_snow:-0}" -gt 150 ] && echo 1 || echo 0)" "snow is drawn over the terminal window"
    shot 01-snow-over-windows.png

    step "a real click on the snowflake opens the menu; the switch pauses the snow"
    rows="$(open_menu)"
    shot 02-menu.png
    check "$([ "$(tcount switch "${rows:-}")" = 1 ] && [ "$(ton "$(trow switch 1 "${rows:-}")")" = 1 ] &&
             [ "$(tcount monitors "${rows:-}")" = 1 ] && echo 1 || echo 0)" \
          "the menu opened: one switch item (on) and one monitor submenu item; labels as shown in this shell: $(tlabel "$(trow switch 1 "${rows:-}")") / $(tlabel "$(trow monitors 1 "${rows:-}")")"
    read -r x y <<<"$(txy "$(trow switch 1 "${rows:-}")")"
    click "$x" "$y"
    sleep 3
    s="$(state)"
    check "$(is enabled "$(jget enabled "${s:-}")" false)" "the switch turned the snow off (enabled = $(jget enabled "$s"))"
    check "$(is visibleCount "$(jget visibleCount "${s:-}")" 0)" "no snow layer is visible"
    check "$(is animating "$(jget animating "${s:-}")" false)" "the animation is stopped"
    f1="$(jget frames "$(state)")"
    sleep 1.5
    f2="$(jget frames "$(state)")"
    check "$(is frames "$f1" "$f2")" "no frame is simulated while paused ($f1 -> $f2 in 1.5 s)"
    n_paused="$(two_frames 03-paused.png "${REGION[@]}")"
    shot 03-paused.png
    note "pixels that changed inside the terminal while paused: $n_paused"
    check "$([ "${n_paused:-999}" -lt 12 ] && echo 1 || echo 0)" "the terminal is unchanged while paused"

    rows="$(open_menu)"
    read -r x y <<<"$(txy "$(trow switch 1 "${rows:-}")")"
    click "$x" "$y"
    sleep 3
    s="$(state)"
    check "$([ "$(jget enabled "${s:-}")" = true ] && [ "$(jget visibleCount "${s:-}")" -ge 1 ] &&
             [ "$(jget animating "${s:-}")" = true ] && echo 1 || echo 0)" "the switch turned the snow on again"

    step "the monitor submenu"
    rows="$(open_submenu)"
    s="$(state)"
    check "$([ "$(jget submenuOpen "${s:-}")" = true ] && [ "$(tcount all "${rows:-}")" = 1 ] &&
             [ "$(ton "$(trow all 1 "${rows:-}")")" = 1 ] && [ "$(tcount monitor "${rows:-}")" = 1 ] &&
             [ "$(ton "$(trow monitor 1 "${rows:-}")")" = 1 ] && echo 1 || echo 0)" \
          "the submenu lists 'all monitors' (checked) and one monitor (checked): $(tlabel "$(trow all 1 "${rows:-}")") / $(tlabel "$(trow monitor 1 "${rows:-}")")"
    shot 04-menu-monitors.png
    close_menu
    s="$(state)"
    check "$(is menuOpen "$(jget menuOpen "${s:-}")" false)" "Escape closes the menu"

    step "overview"
    run xdotool key super
    sleep 3
    s="$(state)"
    check "$([ "$(jget overview "${s:-}")" = true ] && [ "$(jget visibleCount "${s:-}")" = 0 ] && echo 1 || echo 0)" "no snow layer is shown in the overview"
    check "$(is animating "$(jget animating "${s:-}")" false)" "the animation is stopped in the overview"
    f1="$(jget frames "$(state)")"
    sleep 1.5
    f2="$(jget frames "$(state)")"
    check "$(is frames "$f1" "$f2")" "no frame is simulated in the overview ($f1 -> $f2 in 1.5 s)"
    shot 05-overview.png
    run xdotool key super
    sleep 3
    s="$(state)"
    check "$([ "$(jget overview "${s:-}")" = false ] && [ "$(jget visibleCount "${s:-}")" -ge 1 ] &&
             [ "$(jget animating "${s:-}")" = true ] && echo 1 || echo 0)" "snow and animation are back after the overview"

    step "fullscreen window"
    ev "$FULLSCREEN_JS" >/dev/null
    sleep 3
    s="$(state)"
    check "$(grep -qE '"monitors":\[\[[0-9]+,[0-9]+,[0-9]+,[0-9]+,true\]' <<<"$s" && echo 1 || echo 0)" "the terminal is fullscreen"
    check "$(is visibleCount "$(jget visibleCount "${s:-}")" 0)" "by default a fullscreen monitor gets no snow"
    check "$(is animating "$(jget animating "${s:-}")" false)" "and nothing is animated on it"
    shot 06-fullscreen-paused.png
    gs over-fullscreen true
    if wait_state overFullscreen true 10 && wait_state visibleCount 1 5; then
        ok "the setting over-fullscreen = true arrives in the shell and snow covers the fullscreen window"
    else
        failed "with the setting on, snow does not cover the fullscreen window (visible = $(jget visibleCount "${LAST_STATE:-}"))"
    fi
    shot 07-fullscreen-snow.png
    gs over-fullscreen false
    wait_state visibleCount 0 10 && ok "over-fullscreen = false hides it again" \
        || failed "the snow is still drawn over the fullscreen window after over-fullscreen = false"
    ev "$FULLSCREEN_JS" >/dev/null
    sleep 2

    step "preferences window"
    rm -f "$OUT/prefs.log"
    bg sh -c "gnome-extensions prefs $UUID >/out/prefs.log 2>&1"
    # The window is opened by the shell's extensions service, which takes longer on a loaded
    # machine: wait for it instead of guessing a delay. The newest window whose title is exactly
    # "SnowTale" (the test terminal is "SnowTale verification").
    wid=""
    for i in $(seq 1 60); do
        wid="$(run xdotool search --name '^SnowTale$' 2>/dev/null | tail -n 1)"
        [ -n "$wid" ] && break
        sleep 0.5
    done
    note "preferences window found after about $((i / 2)) s"
    sleep 2
    check "$([ -n "$wid" ] && echo 1 || echo 0)" "a window named SnowTale opened (X window id ${wid:-none})"
    shot 08-prefs.png
    n_blue=''; n_dark=''
    if [ -n "$wid" ]; then
        # The rectangle of the window itself (client area with the header bar), not a guessed one.
        eval "$(run xdotool getwindowgeometry --shell "$wid" 2>/dev/null | tr -d '\r')"
        if [ "${WIDTH:-0}" -gt 0 ] && [ "${HEIGHT:-0}" -gt 0 ]; then
            # Page "Something's gone wrong" (shown when the preferences cannot be built) against the
            # settings page: the settings page has the accent colour (switches that are on, slider
            # fills) and rows of dark text down to its bottom; the error page has neither.
            # The X window is larger than the visible window (GTK 4 shadows): measure the inner
            # 76 % of it, which lies inside the visible window whatever its margins are.
            ix=$((X + WIDTH * 12 / 100)); iy=$((Y + HEIGHT * 12 / 100))
            iw=$((WIDTH * 76 / 100)); ih=$((HEIGHT * 76 / 100))
            n_blue="$(nsh run convert /out/08-prefs.png -crop "${iw}x${ih}+${ix}+${iy}" +repage \
                -fuzz 20% -fill black +opaque '#3584e4' -fill white -opaque '#3584e4' \
                -colorspace Gray -threshold 50% -format '%[fx:int(mean*w*h)]' info: 2>/dev/null | tail -n 1)"
            n_dark="$(nsh run convert /out/08-prefs.png -crop "${iw}x$((ih / 2))+${ix}+$((iy + ih / 2))" +repage \
                -colorspace Gray -threshold 30% -format '%[fx:int(mean*w*h)]' info: 2>/dev/null | tail -n 1)"
            note "window ${WIDTH}x${HEIGHT} at ${X},${Y}: accent-coloured pixels ${n_blue:-?}, dark pixels in its lower half ${n_dark:-?} (the error page has 0 / almost 0)"
        fi
    fi
    check "$([ "${n_blue:-0}" -ge 300 ] && [ "${n_dark:-0}" -ge 300 ] && echo 1 || echo 0)" "it shows the settings page, not an error page (accent-coloured pixels ${n_blue:-?}, dark pixels in the lower half ${n_dark:-?})"
    note "the 'gnome-extensions prefs' process printed $(wc -l < "$OUT/prefs.log" 2>/dev/null || echo '?') lines (it only asks the D-Bus service org.gnome.Shell.Extensions to open the window; that service prints a 'Failed to open preferences' JS error to its own stderr, which is not this file)"
    head -n 14 "$OUT/prefs.log" 2>/dev/null | cut -c1-220 | sed 's/^/      /'
    if [ -n "$wid" ]; then
        run xdotool windowactivate --sync "$wid" key alt+F4
        sleep 2
    fi
    check "$([ -z "$(run xdotool search --name '^SnowTale$' 2>/dev/null)" ] && echo 1 || echo 0)" "the preferences window closes with Alt+F4"

    step "settings written with gsettings (as the preferences window writes them) take effect at once"
    note "gsettings get show-indicator before: $(gsget show-indicator)"
    gs show-indicator false
    wait_state indicatorVisible false 10 && ok "show-indicator = false hides the snowflake in the top bar" \
        || failed "show-indicator = false: the snowflake is still shown"
    shot 09-prefs-indicator-off.png
    gs show-indicator true
    wait_state indicatorVisible true 10 && ok "show-indicator = true shows the snowflake again" \
        || failed "show-indicator = true: the snowflake does not come back"

    gs fps 30
    wait_state fps 30 10 && ok "fps = 30 reaches the running extension" || failed "fps = 30 did not arrive"
    gs fps 60
    wait_state fps 60 10
    sleep 1
    r60="$(steps 3)"
    gs fps 10
    wait_state fps 10 10
    sleep 1
    r10="$(steps 3)"
    note "simulated steps per second, measured: 60 fps -> ${r60}, 10 fps -> ${r10} (software rendering in the container limits the rate at 60 fps)"
    check "$([ "${r10:-0}" -ge 7 ] && [ "${r10:-0}" -le 13 ] && echo 1 || echo 0)" "at 10 fps the extension simulates about 10 steps per second, not more (${r10})"
    check "$([ "${r60:-0}" -gt "${r10:-99}" ] && echo 1 || echo 0)" "a higher setting gives more steps (${r60} at 60 fps)"
    gs fps 60
    wait_state fps 60 10

    read -r mid mid_alive <<<"$(flakes_of "$(state)")"
    gs intensity 90
    wait_state intensity 90 10 && ok "intensity = 90 reaches the running extension" || failed "intensity = 90 did not arrive"
    sleep 4
    read -r hi hi_alive <<<"$(flakes_of "$(state)")"
    gs intensity 10
    wait_state intensity 10 10
    sleep 4
    read -r lo lo_alive <<<"$(flakes_of "$(state)")"
    note "flakes (wanted / alive after 4 s): intensity 40 -> ${mid} / ${mid_alive}, 90 -> ${hi} / ${hi_alive}, 10 -> ${lo} / ${lo_alive}"
    check "$([ "${hi:-0}" -gt "${mid:-0}" ] && [ "${lo:-0}" -lt "${mid:-0}" ] && \
             [ "${lo_alive:-0}" -lt "${hi_alive:-0}" ] && echo 1 || echo 0)" \
          "more snowfall means more flakes (grows at once, shrinks gradually)"
    gs intensity 40
    wait_state intensity 40 10

    gs monitors "''"
    wait_state snowCount 0 10 && ok "monitors = '' (nothing selected): the snow layer is removed" \
        || failed "monitors = '': a snow layer is still there"
    gs monitors "'all'"
    wait_state snowCount 1 10 && ok "monitors = 'all': the snow layer is back" \
        || failed "monitors = 'all': the snow layer does not come back"
    s="$(state)"
    check "$(is enabled "$(jget enabled "${s:-}")" true)" "snow is still switched on"

    step "disable / enable without leftovers"
    run gnome-extensions disable "$UUID"
    wait_state extension DISABLED 6 || true
    s="$(state)"
    echo "$s" > "$OUT/state-02-disabled.json"
    check "$([ "$(jget snowCount "${s:-}")" = 0 ] && [ "$(jget tracked "${s:-}")" = 0 ] && grep -q '"indicator":null' <<<"$s" && echo 1 || echo 0)" "after disable: no snow layer, nothing tracked, no indicator ($(jget extension "$s"))"
    run gnome-extensions enable "$UUID"
    sleep 3
    s="$(state)"
    check "$([ "$(jget snowCount "${s:-}")" -ge 1 ] && [ "$(jget visibleCount "${s:-}")" -ge 1 ] && ! grep -q '"indicator":null' <<<"$s" && echo 1 || echo 0)" "after enable: snow and indicator are back"
    run gnome-extensions disable "$UUID"; sleep 1
    run gnome-extensions enable "$UUID"; sleep 1
    run gnome-extensions disable "$UUID"; sleep 1
    run gnome-extensions enable "$UUID"; sleep 3
    s="$(state)"
    check "$([ "$(jget snowCount "${s:-}")" = 1 ] && [ "$(jget tracked "${s:-}")" = 1 ] && echo 1 || echo 0)" "three disable/enable cycles: still exactly one snow layer ($(jget snowCount "$s")) and one indicator"
    shot 10-after-reenable.png

    step "CPU usage of gnome-shell (software rendering in a container, no GPU - only indicative)"
    c60="$(cpu)"
    gs fps 30; wait_state fps 30 10; sleep 2
    c30="$(cpu)"
    gs enabled false; wait_state enabled false 10; sleep 2
    coff="$(cpu)"
    gs enabled true; wait_state enabled true 10
    gs fps 60; wait_state fps 60 10
    note "60 fps: ${c60}%   30 fps: ${c30}%   paused: ${coff}%"

    step "lock screen (simulated: the container has no logind, so the shell has no screen shield)"
    shield="$(ev "$SHIELD_JS")"
    note "screen shield inside the shell: $shield"
    if [ "$shield" = created ] || [ "$shield" = exists ]; then
        # The extension connects to the shield when it starts, so it is started once more.
        run gnome-extensions disable "$UUID"; sleep 1
        run gnome-extensions enable "$UUID"; sleep 3
        rm -f "$OUT/lock-samples.json"
        note "lock: $(ev "$LOCK_JS")"
        sleep 4
        shot 11-locked.png
        sleep 12
        # Eval is refused while locked and the shell does not switch its unsafe mode back on by
        # itself: the helper is restarted, which only turns that mode on again.
        run gnome-extensions disable "$HELPER_UUID"; sleep 1
        run gnome-extensions enable "$HELPER_UUID"; sleep 1
        eval "$(cxi python3 - <<'PY'
import json
try:
    samples = json.load(open('/out/lock-samples.json'))
except Exception as e:
    print('LS_ERROR="cannot read: %s"' % e)
    raise SystemExit
# [ms, shield.active, controller id (0 = disabled), running, animating, visible layers, frames]
locked = [x for x in samples if x[1]]
unlocked = [x for x in samples if not x[1]]
# Frames simulated while locked: growth between consecutive locked samples of one controller.
frames = 0
for a, b in zip(locked, locked[1:]):
    if a[2] and a[2] == b[2]:
        frames += max(0, b[6] - a[6])
# From 3 s after the shell reported the unlock: a visible layer, animating, frames growing.
late = unlocked[15:30]
ok_late = len(late) >= 10 and all(x[5] >= 1 and x[4] == 1 for x in late)
grew = ok_late and late[-1][6] > late[0][6]
first = next((x for x in unlocked if x[5] >= 1 and x[4] == 1), None)
print('LS_N=%d LS_LOCKED=%d LS_MS=%d LS_VIS=%d LS_ANIM=%d LS_FRAMES=%d LS_LATE=%d LS_GREW=%d LS_RESUME=%s' % (
    len(samples), len(locked), (locked[-1][0] - locked[0][0]) if locked else 0,
    max([x[5] for x in locked] or [0]),
    len([x for x in locked if x[3] or x[4]]),
    frames, 1 if ok_late else 0, 1 if grew else 0,
    (first[0] - unlocked[0][0]) if (first and unlocked) else -1))
print('LS_OFF=%d' % len([x for x in locked if x[2] == 0]))
PY
)"
        note "samples inside the shell (every 200 ms): ${LS_N:-0}, locked: ${LS_LOCKED:-0}, for ${LS_MS:-0} ms; the extension was disabled by the shell in ${LS_OFF:-?} of them"
        note "after unlocking: snow layer visible and animating again after ${LS_RESUME:-?} ms; from 3 s on visible + animating = ${LS_LATE:-?}, frames growing = ${LS_GREW:-?}"
        check "$([ "${LS_LOCKED:-0}" -ge 10 ] && echo 1 || echo 0)" "the screen stayed locked (${LS_LOCKED:-0} samples, ${LS_MS:-0} ms)"
        check "$(is locked-visible "${LS_VIS:-9}" 0)" "no snow layer is shown while the screen is locked"
        check "$([ "${LS_ANIM:-9}" = 0 ] && echo 1 || echo 0)" "the animation is stopped while the screen is locked (${LS_ANIM:-?} samples animated)"
        check "$(is frames "${LS_FRAMES:-1}" 0)" "no frame was simulated while the screen is locked"
        check "$([ "${LS_RESUME:-9999}" -le 3000 ] && [ "${LS_LATE:-0}" = 1 ] && [ "${LS_GREW:-0}" = 1 ] && echo 1 || echo 0)" "after unlocking: the snow animates again within 3 s (${LS_RESUME:-?} ms) and keeps animating (frames growing = ${LS_GREW:-?})"
        s="$(state)"
        check "$([ "$(jget locked "${s:-}")" = false ] && [ "$(jget visibleCount "${s:-}")" -ge 1 ] && echo 1 || echo 0)" "the shell reports the screen as unlocked ($(jget locked "${s:-}"))"
        n_snow="$(two_frames 15-after-unlock.png "${REGION[@]}")"
        check "$([ "${n_snow:-0}" -gt 150 ] && echo 1 || echo 0)" "snow is drawn over the terminal again after unlocking ($n_snow changed pixels)"
    else
        failed "the screen shield could not be created ($shield)"
    fi
    save_log session-1
}

session_single
finish
