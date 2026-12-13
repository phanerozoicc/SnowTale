#!/bin/bash
# Fullscreen test for several displays: a zoomed (maximized) window on a display that does not hold
# the Dock must not pass for a fullscreen app there. Run it from anywhere:
#
#   dev/macos/fullscreen-test.sh [path-to-WinterIsComing] [seconds-per-step]
#
# Without a binary it builds Sources/*.swift like smoke-test.sh, with the same guarantees for a
# machine in use (own lock file, settings kept in memory, no mouse events, no ❄︎ in the menu bar,
# silent, ended by its own pid). The test windows come from dev/macos/window-fixture.swift: they
# draw nothing and ignore the mouse, so the desktop is unchanged and no click is swallowed. Their
# only visible trace is the fixture's Dock icon.
#
# Over a fullscreen app only the snow falls: no ground, no trees, no strolling buddies. Upstream
# knows a fullscreen app by the Dock: where the Dock is showing it holds the bottom edge of the
# screen free, so a window that reaches the bottom edge has the Dock out of the way and must be
# fullscreen. That holds on the Dock's own display only — on any other display every zoomed window
# reaches the bottom edge, so with that rule they all stood still: no snow gathered, no buddy moved.
#
#   D  the display with the Dock, O another one
#   0  nothing open: neither display sees a fullscreen app
#   1  a zoomed window on O, from just under the menu bar down to the bottom edge: no fullscreen
#      app there — the snow gathers on the ground and the buddies move
#   2  a window covering all of O, menu bar included: a fullscreen app, as it should be
#   3  that window closed: O is back while the zoomed one is still open
#   4  a window reaching the bottom edge of D, under the Dock: a fullscreen app — the rule holds
#      where the Dock is
#   5  that window closed: D is back
#   6  the zoomed window closed: nothing open again
#
# After every stage the app writes what its scenes see (`dump=`). It needs two displays, the Dock
# showing on one of them and the menu bar showing on the other; otherwise it is skipped. No other
# application may be fullscreen on either display while it runs.
# Nothing of this shows: the overlays are transparent (`SNOWTALE_TEST_INVISIBLE=1`).

set -u

ROOT="$(cd "$(dirname "$0")/../.." && pwd)"
WORK="${SNOWTALE_TEST_WORK:-/tmp/snowtale-verify}"
APP="${1:-$WORK/WinterIsComing}"
STEP="${2:-2}"
PROBE="$WORK/overlay-windows"
FIXTURE="$WORK/window-fixture"
OUT="$WORK/fullscreen"
COMMANDS="$OUT/app-commands.txt"
FIXTURE_COMMANDS="$OUT/fixture-commands.txt"
LOG="$OUT/fullscreen-test.log"
PID=""
FIXTURE_PID=""

mkdir -p "$WORK"
rm -rf "$OUT"
mkdir -p "$OUT"
: > "$LOG"

# ---------------------------------------------------------------- build

build() {   # build <output> <source files...>
    mkdir -p "$WORK/module-cache"
    local out="$1"; shift
    swiftc -O -target "$(uname -m)-apple-macos13.0" -module-cache-path "$WORK/module-cache" \
        -Xlinker -dead_strip "$@" -o "$out"
}

if [ ! -x "$APP" ]; then
    echo "== building $APP"
    build "$APP" "$ROOT"/Sources/*.swift || { echo "BUILD FAILED"; exit 1; }
fi
if [ ! -x "$PROBE" ] || [ "$ROOT/dev/macos/overlay-windows.swift" -nt "$PROBE" ]; then
    build "$PROBE" "$ROOT/dev/macos/overlay-windows.swift" || { echo "BUILDING THE WINDOW PROBE FAILED"; exit 1; }
fi
if [ ! -x "$FIXTURE" ] || [ "$ROOT/dev/macos/window-fixture.swift" -nt "$FIXTURE" ]; then
    build "$FIXTURE" "$ROOT/dev/macos/window-fixture.swift" || { echo "BUILDING THE WINDOW FIXTURE FAILED"; exit 1; }
fi

# ---------------------------------------------------------------- displays

skip() { echo "fullscreen test: skipped — $1"; exit 0; }

# read_display <line of `overlay-windows --displays`> <prefix of the variables to set>
read_display() {
    local line="$1" p="$2"
    printf -v "${p}ID" '%s' "$(grep -o ' id=[0-9]*' <<< "$line" | cut -d= -f2)"
    printf -v "${p}NAME" '%s' "$(sed -E 's/^display id=[0-9]+ name=(.*) main=.*/\1/' <<< "$line")"
    IFS=, read -r "${p}X" "${p}Y" "${p}W" "${p}H" <<< "$(grep -o 'bounds=[0-9,-]*' <<< "$line" | cut -d= -f2)"
    IFS=, read -r "${p}VX" "${p}VY" "${p}VW" "${p}VH" <<< "$(grep -o 'visible=[0-9,-]*' <<< "$line" | cut -d= -f2)"
}

DISPLAYS="$("$PROBE" --displays)"
OTHER_LINE="$(grep -E ' dockStrip=none$' <<< "$DISPLAYS" | head -1)"
DOCK_LINE="$(grep -E ' dockStrip=(bottom|side)$' <<< "$DISPLAYS" | head -1)"
[ "$(grep -c '^display ' <<< "$DISPLAYS")" -ge 2 ] || skip "it needs a display besides the Dock's own (one display attached)"
[ -n "$DOCK_LINE" ] || skip "the Dock is not showing on any display, so nothing tells a fullscreen app from a zoomed window"
read_display "$OTHER_LINE" O_
read_display "$DOCK_LINE" D_
[ "$O_VY" -gt "$O_Y" ] || skip "the menu bar is not showing on $O_NAME (a fullscreen Space is open there, or it hides automatically)"
[ "$D_VY" -gt "$D_Y" ] || skip "the menu bar is not showing on $D_NAME (a fullscreen Space is open there, or it hides automatically)"
echo "== $O_NAME without the Dock (id $O_ID, ${O_W}x${O_H} points) and $D_NAME with it (id $D_ID, ${D_W}x${D_H} points)"

# A zoomed window: the full width, from just under the menu bar down to the bottom edge.
Z="$O_X,$O_VY,$O_W,$((O_Y + O_H - O_VY))"
# One that covers the whole display, menu bar included, the way a fullscreen app does.
F="$O_X,$O_Y,$O_W,$O_H"
# One on the Dock's display that reaches the bottom edge under the Dock.
U="$D_X,$D_VY,$D_W,$((D_Y + D_H - D_VY))"

# ---------------------------------------------------------------- processes

stop() {
    for pid in "$FIXTURE_PID" "$PID"; do
        if [ -n "$pid" ]; then kill "$pid" 2>/dev/null; wait "$pid" 2>/dev/null; fi
    done
    PID=""; FIXTURE_PID=""
}
trap stop EXIT INT TERM

echo "== starting the app"
env SNOWTALE_LOCK_PATH="$OUT/test.lock" SNOWTALE_DEBUG=1 SNOWTALE_TEST_NO_INTERACT=1 \
    SNOWTALE_TEST_NO_STATUS_ITEM=1 SNOWTALE_TEST_MUTE=1 SNOWTALE_TEST_INVISIBLE=1 \
    SNOWTALE_TEST_SELECT="$O_ID,$D_ID" SNOWTALE_TEST_COMMAND_FILE="$COMMANDS" "$APP" >> "$LOG" 2>&1 &
PID=$!
for _ in $(seq 1 100); do
    if "$PROBE" "$PID" | grep -q " onscreen=true .*bounds=$O_X,$O_Y,$O_W,$O_H\$" \
        && "$PROBE" "$PID" | grep -q " onscreen=true .*bounds=$D_X,$D_Y,$D_W,$D_H\$"; then break; fi
    sleep 0.2
done

"$FIXTURE" "$FIXTURE_COMMANDS" >> "$LOG" 2>&1 &
FIXTURE_PID=$!

fixture() {   # fixture <command>
    echo "$1" > "$FIXTURE_COMMANDS"
    sleep 0.7
}

# fixture_has <frame>: the fixture really has an on-screen window with this frame.
fixture_has() {
    "$PROBE" "$FIXTURE_PID" | grep -q "onscreen=true alpha=[0-9.]* bounds=$1\$"
}

PASSED=0
FAILED=0
SKIPPED_STAGES=""

# state <tag>: every scene writes what it sees to "$OUT/state-<tag>.<display id>".
state() {
    rm -f "$OUT/state-$1".[0-9]*
    echo "dump=$OUT/state-$1" > "$COMMANDS"
    for _ in $(seq 1 50); do
        if [ -s "$OUT/state-$1.$O_ID" ] && [ -s "$OUT/state-$1.$D_ID" ]; then break; fi
        sleep 0.2
    done
}

# text <tag> <display id> <marker>: the scene's line that starts with the marker, "" when missing.
text() {
    grep "^$3 " "$OUT/state-$1.$2" 2>/dev/null | head -1
}

# value <tag> <display id> <line marker> <field>: one field of the scene's state, "" when missing.
value() {
    text "$1" "$2" "$3" | grep -o " $4=[^ ]*" | head -1 | cut -d= -f2-
}

check() {   # check <what> <expected> <actual>
    if [ "$2" = "$3" ]; then
        echo "  ok    $1: $3"; PASSED=$((PASSED + 1))
    else
        echo "  FAIL  $1: expected $2, got \"$3\""; FAILED=$((FAILED + 1))
    fi
}

# stage <n> <label> <fixture command>: carry out the command, let the app settle, read the state.
# `report <tag>` after the checks of a stage prints what the scenes went by when one of them failed.
stage() {
    local n="$1" label="$2" command="${3:-}"
    if [ -n "${command//;/}" ]; then fixture "$command"; fi
    echo "== stage $n: $label"
    sleep "$STEP"
    state "$n"
    FAILED_AT_STAGE_START=$FAILED
}

report() {   # report <tag>
    [ "$FAILED" -eq "$FAILED_AT_STAGE_START" ] && return
    for id in "$O_ID" "$D_ID"; do
        for marker in state polls; do
            line="$(text "$1" "$id" "$marker")"
            [ -n "$line" ] && echo "         [$(basename "$OUT")/state-$1.$id] $line"
        done
    done
}

fullscreen() { value "$1" "$2" state fullscreen; }

echo "== waiting until both scenes have been round the windows once"
for i in $(seq 0 20); do
    state "warm$i"
    a="$(text "warm$i" "$O_ID" polls | cut -d' ' -f2)"
    b="$(text "warm$i" "$D_ID" polls | cut -d' ' -f2)"
    if [ -n "$a" ] && [ -n "$b" ]; then break; fi
    sleep 0.5
done

stage 0 "nothing open"
check "0 $O_NAME sees no fullscreen app" false "$(fullscreen 0 "$O_ID")"
check "0 $D_NAME sees no fullscreen app" false "$(fullscreen 0 "$D_ID")"
report 0

stage 1 "a zoomed window on $O_NAME" "add=Z:$Z"
if fixture_has "$Z"; then
    check "1 $O_NAME sees no fullscreen app" false "$(fullscreen 1 "$O_ID")"
    check "1 the snow gathers on its ground" false "$(value 1 "$O_ID" state groundHidden)"
    check "1 its buddies are showing" "0" "$(value 1 "$O_ID" state buddiesHidden)"
    before="$(text 1 "$O_ID" buddies | cut -d' ' -f2-)"
    sleep 2
    state 1b
    after="$(text 1b "$O_ID" buddies | cut -d' ' -f2-)"
    if [ -z "$before" ]; then
        echo "  note  no buddy on $O_NAME to watch"
    elif [ "$before" != "$after" ]; then
        echo "  ok    1 its buddies move"; PASSED=$((PASSED + 1))
    else
        echo "  FAIL  1 its buddies move: none of them moved for 2 s"; FAILED=$((FAILED + 1))
    fi
else
    echo "  note  the fixture could not put a window at $Z — stage 1 not checked"
    SKIPPED_STAGES="$SKIPPED_STAGES 1"
fi
check "1 $D_NAME still sees no fullscreen app" false "$(fullscreen 1 "$D_ID")"
report 1

stage 2 "a window covering all of $O_NAME, menu bar included" "add=F:$F"
if fixture_has "$F"; then
    check "2 $O_NAME sees a fullscreen app" true "$(fullscreen 2 "$O_ID")"
    check "2 its ground is hidden" true "$(value 2 "$O_ID" state groundHidden)"
    check "2 its buddies are hidden" "$(value 2 "$O_ID" state buddies)" "$(value 2 "$O_ID" state buddiesHidden)"
    check "2 $D_NAME still sees no fullscreen app" false "$(fullscreen 2 "$D_ID")"
else
    echo "  note  the fixture could not put a window at $F — stage 2 not checked"
    SKIPPED_STAGES="$SKIPPED_STAGES 2"
fi
report 2

stage 3 "that window closed, the zoomed one still open" "close=F"
check "3 $O_NAME sees no fullscreen app again" false "$(fullscreen 3 "$O_ID")"
check "3 its ground is back" false "$(value 3 "$O_ID" state groundHidden)"
report 3

stage 4 "a window reaching the bottom edge of $D_NAME, under the Dock" "add=U:$U"
if fixture_has "$U"; then
    check "4 $D_NAME sees a fullscreen app: the Dock holds its bottom edge free" true "$(fullscreen 4 "$D_ID")"
else
    echo "  note  the fixture could not put a window at $U — stage 4 not checked"
    SKIPPED_STAGES="$SKIPPED_STAGES 4"
fi
report 4

stage 5 "that window closed" "close=U"
check "5 $D_NAME sees no fullscreen app again" false "$(fullscreen 5 "$D_ID")"
report 5

stage 6 "the zoomed window closed" "close=Z"
check "6 $O_NAME sees no fullscreen app" false "$(fullscreen 6 "$O_ID")"
report 6

echo "== app log: $(grep -c . "$LOG") lines in $LOG"
[ -z "$SKIPPED_STAGES" ] || echo "fullscreen test: stages$SKIPPED_STAGES could not be laid out on this machine"
echo "fullscreen test: $PASSED passed, $FAILED failed"
[ "$FAILED" -eq 0 ]
