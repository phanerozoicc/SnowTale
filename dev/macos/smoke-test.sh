#!/bin/bash
# Smoke test for the multi-display overlay. Run it from anywhere:
#
#   dev/macos/smoke-test.sh [path-to-WinterIsComing] [seconds-per-step]
#
# Without a binary it builds Sources/*.swift with the upstream compiler flags into
# SNOWTALE_TEST_WORK (default /tmp/snowtale-verify). Nothing here touches the installed app:
# every run gets its own lock file (SNOWTALE_LOCK_PATH), keeps its settings in memory
# (SNOWTALE_TEST_* switches), never takes mouse events (SNOWTALE_TEST_NO_INTERACT), puts no ❄︎ in
# the menu bar (SNOWTALE_TEST_NO_STATUS_ITEM, so no click meant for a neighbour lands on it), stays
# silent (SNOWTALE_TEST_MUTE), draws nothing (SNOWTALE_TEST_INVISIBLE: its overlays are transparent,
# the scenes behind them still run) and is terminated by its own pid — never by process name.
#
# What it checks, from the Window Server's window list (dev/macos/overlay-windows.swift):
#   * exactly one overlay window per selected display, bounds == that display's frame,
#     for the selections {all}, {main}, {everything but main}, {unknown id -> all};
#   * that Dock snow goes to the display the Dock is on;
#   * switching displays off/on at runtime, rebuilding overlays, pause and resume;
#   * the sound gate: a forced Santa flyby stays silent unless SNOWTALE_TEST_SOUND=1 is set,
#     and the music player never starts by itself.
#
# Set SNOWTALE_TEST_SCREENSHOT=1 to also save a picture of the desktop (screencapture -x); it shows
# no snow, the overlays being transparent.

set -u

ROOT="$(cd "$(dirname "$0")/../.." && pwd)"
WORK="${SNOWTALE_TEST_WORK:-/tmp/snowtale-verify}"
APP="${1:-$WORK/WinterIsComing}"
STEP="${2:-4}"
PROBE="$WORK/overlay-windows"
COMMANDS="$WORK/smoke-command.txt"
LOG="$WORK/smoke-test.log"
LOG_START=0
PID=""

mkdir -p "$WORK"
: > "$LOG"

# ---------------------------------------------------------------- build & probes

if [ ! -x "$APP" ]; then
    echo "== building $APP"
    mkdir -p "$WORK/module-cache"
    swiftc -O -target "$(uname -m)-apple-macos13.0" -module-cache-path "$WORK/module-cache" \
        -Xlinker -dead_strip "$ROOT"/Sources/*.swift -o "$APP" || { echo "BUILD FAILED"; exit 1; }
fi

if [ ! -x "$PROBE" ] || [ "$ROOT/dev/macos/overlay-windows.swift" -nt "$PROBE" ]; then
    mkdir -p "$WORK/module-cache"
    swiftc -O -module-cache-path "$WORK/module-cache" "$ROOT/dev/macos/overlay-windows.swift" -o "$PROBE" \
        || { echo "BUILDING THE WINDOW PROBE FAILED"; exit 1; }
fi

# The display lines contain "id=<n>", "main=true|false" and "bounds=x,y,w,h"; names may hold spaces.
display_bounds() { "$PROBE" --displays | grep " id=$1 " | grep -o 'bounds=[0-9,-]*' | cut -d= -f2; }
display_name()   { "$PROBE" --displays | grep " id=$1 " | sed -E 's/^display id=[0-9]+ name=(.*) main=.*/\1/'; }
main_id()        { "$PROBE" --displays | grep ' main=true ' | grep -o 'id=[0-9]*' | cut -d= -f2; }
all_ids()        { "$PROBE" --displays | grep -o 'id=[0-9]*' | cut -d= -f2; }

# ---------------------------------------------------------------- running the app

stop_app() {
    if [ -n "$PID" ]; then
        kill "$PID" 2>/dev/null
        wait "$PID" 2>/dev/null
        if kill -0 "$PID" 2>/dev/null; then bad "pid $PID did not terminate"; else ok "pid $PID terminated"; fi
        PID=""
    fi
}
trap stop_app EXIT INT TERM

# start_app [VAR=value ...]: launches the binary in the background and remembers the log position.
start_app() {
    stop_app
    rm -f "$COMMANDS"
    LOG_START=$(wc -l < "$LOG" | tr -d ' ')
    env SNOWTALE_LOCK_PATH="$WORK/smoke-test.lock" SNOWTALE_DEBUG=1 SNOWTALE_TEST_NO_INTERACT=1 \
        SNOWTALE_TEST_NO_STATUS_ITEM=1 SNOWTALE_TEST_INVISIBLE=1 \
        SNOWTALE_TEST_MUTE=1 SNOWTALE_TEST_COMMAND_FILE="$COMMANDS" "$@" "$APP" >> "$LOG" 2>&1 &
    PID=$!
    sleep "$STEP"
}

run_log() { tail -n +"$((LOG_START + 1))" "$LOG"; }

# wait_for_log <text> <seconds>: returns once this run's log holds the text, or when the time is up
# (the checks that follow say which). For a line the app writes on its own schedule, such as a
# forced flyby ten seconds after launch.
wait_for_log() {
    local waited=0
    while [ "$waited" -lt $(($2 * 2)) ] && ! run_log | grep -qF -- "$1"; do sleep 0.5; waited=$((waited + 1)); done
    sleep 1
}

# Every on-screen window of our process, as "x,y,w,h" lines.
onscreen_windows() {
    "$PROBE" "$PID" | awk '/^window / && / onscreen=true / {
        for (i = 1; i <= NF; i++) if ($i ~ /^bounds=/) { sub("bounds=", "", $i); print $i } }'
}

send() { echo "$1" > "$COMMANDS"; sleep "$STEP"; }

PASSED=0
FAILED=0
ok()   { PASSED=$((PASSED + 1)); echo "  ok    $1"; }
bad()  { FAILED=$((FAILED + 1)); echo "  FAIL  $1"; }

# expect_overlays <label> <display id>...: the process owns exactly one on-screen window per id,
# each with the bounds of that display, and nothing else.
expect_overlays() {
    local label="$1"; shift
    local want got
    want="$(for id in "$@"; do display_bounds "$id"; done | sort)"
    got="$(onscreen_windows | sort)"
    if [ -n "$want" ] && [ "$want" = "$got" ]; then
        ok "$label: $(echo "$got" | wc -l | tr -d ' ') overlay window(s), bounds $(echo "$got" | tr '\n' ' ')"
    else
        bad "$label: want [$(echo "$want" | tr '\n' ' ')] got [$(echo "$got" | tr '\n' ' ')]"
    fi
}

expect_none() {
    local label="$1" got
    got="$(onscreen_windows)"
    if [ -z "$got" ]; then ok "$label: no on-screen window"; else bad "$label: still on screen [$(echo "$got" | tr '\n' ' ')]"; fi
}

expect_log() {   # expect_log <label> <fixed string>
    if run_log | grep -qF -- "$2"; then ok "$1"; else bad "$1 (no log line containing \"$2\")"; fi
}

expect_no_log() {
    if run_log | grep -qF -- "$2"; then bad "$1 (unexpected log line \"$2\")"; else ok "$1"; fi
}

# ---------------------------------------------------------------- displays

DISPLAYS="$("$PROBE" --displays)"
echo "== attached displays"
echo "$DISPLAYS" | sed 's/^/  /'
MAIN="$(main_id)"
ALL="$(all_ids | tr '\n' ' ')"
COUNT=$(echo "$DISPLAYS" | grep -c '^display ')
if [ -z "$MAIN" ] || [ "$COUNT" -lt 1 ]; then echo "no displays found"; exit 1; fi
OTHERS="$(echo "$DISPLAYS" | grep ' main=false ' | grep -o 'id=[0-9]*' | cut -d= -f2 | tr '\n' ' ')"
echo "== app: $APP (pid of each run is printed below; the installed app is never touched)"

# ---------------------------------------------------------------- 1. default selection + runtime changes

echo "== 1. default selection (every display) and runtime changes"
start_app
echo "  pid $PID"
expect_overlays "all displays by default" $ALL
for id in $ALL; do
    # The name itself is localized (English or 内建视网膜显示器 for the built-in display): match the id,
    # not the words.
    if run_log | grep "overlay: created on " | grep -qF " id=$id "; then
        ok "overlay created on $(display_name "$id")"
    else
        bad "overlay created on $(display_name "$id") (no overlay-created line for id=$id)"
    fi
done
expect_log "default selection saved as 'all'" "selection: saved display ids []"

# Dock snow, the trees on the Dock and the buddies belong to the display the Dock is on. The app
# tells it from the Dock frame (Accessibility permission) or, without that, from the strip the Dock
# keeps free; the probe derives the expected display the same way from NSScreen.visibleFrame.
expected_dock="$(echo "$DISPLAYS" | awk '/ dockStrip=bottom/{print; exit}')"
[ -z "$expected_dock" ] && expected_dock="$(echo "$DISPLAYS" | awk '/ dockStrip=side/{print; exit}')"
[ -z "$expected_dock" ] && expected_dock="$(echo "$DISPLAYS" | awk '/ main=true /{print; exit}')"
expected_dock_id="$(echo "$expected_dock" | grep -o 'id=[0-9]*' | cut -d= -f2)"
got_dock_id="$(run_log | grep -o 'dock: on .* id=[0-9]* — ' | sed -E 's/^dock: on .* id=([0-9]+) — $/\1/' | tail -1)"
if [ -n "$got_dock_id" ] && [ "$got_dock_id" = "$expected_dock_id" ]; then
    ok "Dock snow goes to the display with the Dock (id $got_dock_id)"
else
    bad "Dock display: want id $expected_dock_id got \"$got_dock_id\""
fi

if [ "$COUNT" -ge 2 ]; then
    for id in $OTHERS; do
        send "toggle=$id"
        expect_overlays "display $id switched off" $MAIN
    done
fi
send "toggle=$MAIN"
expect_overlays "the last display cannot be switched off" $MAIN
expect_log "refusal is logged" "selection: ignoring the request to switch off the last display $MAIN"

SELECT="$(echo "$MAIN $OTHERS" | tr ' ' ',')"
send "select=$SELECT"
expect_overlays "selection restored to every display" $ALL

if [ -n "${SNOWTALE_TEST_SCREENSHOT:-}" ]; then
    screencapture -x "$WORK/smoke-screen.png" 2>/dev/null && echo "  screenshot: $WORK/smoke-screen.png"
fi

send "rebuild"
expect_overlays "overlays rebuilt (no leaked windows)" $ALL
expect_log "rebuild is logged" "overlays: $COUNT active after test command"

send "pause"
expect_none "paused: overlays hidden"
send "resume"
expect_overlays "resumed: overlays back" $ALL

expect_no_log "music never started by itself" "music: starting"
stop_app

# ---------------------------------------------------------------- 2. other selections

echo "== 2. saved selection = main display only"
start_app SNOWTALE_TEST_SELECT="$MAIN"
echo "  pid $PID"
expect_overlays "snow on the main display only" $MAIN

if [ "$COUNT" -ge 2 ]; then
    echo "== 3. saved selection = every display but the main one"
    start_app SNOWTALE_TEST_SELECT="$(echo "$OTHERS" | tr ' ' ',')"
    echo "  pid $PID"
    expect_overlays "snow on the other display(s) only" $OTHERS
fi

echo "== 4. saved selection that matches no attached display"
start_app SNOWTALE_TEST_SELECT="999999"
echo "  pid $PID"
expect_overlays "falls back to every display" $ALL

# ---------------------------------------------------------------- 5. sound gate

echo "== 5. sound off (the default): forced Santa + reindeer flybys must stay silent"
start_app SNOWTALE_TEST_FORCE_SANTA=2 SNOWTALE_TEST_FORCE_DEER=10
echo "  pid $PID"
send "jingle=on"   # 🔔 铃 on: only then does a deer-only flight ask for its bells at all
wait_for_log "scheduler: reindeer flight" 30   # …and wait for the deer flight (it starts 10 s after launch)
expect_log "Santa chime skipped" "sound: Santa chime skipped"
expect_log "reindeer bells skipped" "sound: reindeer bells skipped"
expect_no_log "nothing reached the audio engine" "audio engine running"
expect_log "the scheduler fired the Santa flight" "scheduler: Santa + reindeer flight #1"

echo "== 6. sound on (SNOWTALE_TEST_SOUND=1, muted through SNOWTALE_TEST_MUTE)"
start_app SNOWTALE_TEST_SOUND=1 SNOWTALE_TEST_FORCE_SANTA=2 SNOWTALE_TEST_FORCE_DEER=10
echo "  pid $PID"
send "jingle=on"
wait_for_log "scheduler: reindeer flight" 30
expect_log "Santa chime reaches the audio engine, muted" "sound: Santa chime playing (muted by SNOWTALE_TEST_MUTE), audio engine running=true"
expect_log "reindeer bells reach the audio engine, muted" "sound: reindeer bells playing (muted by SNOWTALE_TEST_MUTE), audio engine running=true"
expect_no_log "music still never started" "music: starting"
stop_app

# ---------------------------------------------------------------- result

echo "== $PASSED passed, $FAILED failed — full log: $LOG"
[ "$FAILED" -eq 0 ]
