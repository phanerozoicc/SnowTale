#!/bin/bash
# Window occlusion test: the snow and the garlands drawn on a window must not be drawn over another
# window that lies in front of it. Run it from anywhere:
#
#   dev/macos/occlusion-test.sh [path-to-WinterIsComing] [seconds-per-step]
#
# Without a binary it builds Sources/*.swift like smoke-test.sh, with the same guarantees for a
# machine in use (own lock file, settings kept in memory, no mouse events, no ❄︎ in the menu bar,
# silent, ended by its own pid). Invisible test windows come from dev/macos/window-fixture.swift:
# they draw nothing and ignore the mouse, so the desktop is unchanged and no click is swallowed.
# Their only visible trace is the fixture's Dock icon.
#
# Window A (520×200 points, near the bottom-right corner of the display) is the one under test:
#   0  A alone
#   1  B, a normal window, over the left part of A's top edge
#   2  B moved over the middle of A's top edge
#   3  B moved down over A's body: A's top edge is in the open again
#   4  a floating window (layer 3) over the right part of A's top edge
#   5  a window as large as the display over everything
#   6  everything else closed: A alone again
#   7  A closed: no snow, no garland of it may remain
#
# After every stage the app writes what its scene sees and draws (`dump=`) and
# dev/macos/occlusion-check.py works out from the window rectangles what has to be exposed — snow
# columns, bulbs, wire samples — and compares. Stages 0, 1, 2 and 4 also leave a picture of the
# scene (`snapshot=`) in SNOWTALE_TEST_WORK/occlusion/.
#
# Nothing of this shows: the overlays are transparent (`SNOWTALE_TEST_INVISIBLE=1`) and the fixture
# windows draw nothing. Whenever a window of another application comes to lie in front of A — the
# desktop is in use — the stage is repeated with the test windows in front again, up to eight times.
# SNOWTALE_TEST_DISPLAY=<id> picks the display (default: the main one). It needs 700×464 points
# free of the menu bar and the Dock. Other windows may lie under the test windows, but none may
# fill the display like a fullscreen app (a zoomed window does): the app draws no snow on windows
# while it sees one.

set -u

ROOT="$(cd "$(dirname "$0")/../.." && pwd)"
WORK="${SNOWTALE_TEST_WORK:-/tmp/snowtale-verify}"
APP="${1:-$WORK/WinterIsComing}"
STEP="${2:-4}"
PROBE="$WORK/overlay-windows"
FIXTURE="$WORK/window-fixture"
OUT="$WORK/occlusion"
COMMANDS="$OUT/app-commands.txt"
FIXTURE_COMMANDS="$OUT/fixture-commands.txt"
LOG="$OUT/occlusion-test.log"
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

# ---------------------------------------------------------------- display

DISPLAY_LINE="$("$PROBE" --displays | grep ' main=true ')"
if [ -n "${SNOWTALE_TEST_DISPLAY:-}" ]; then
    DISPLAY_LINE="$("$PROBE" --displays | grep " id=$SNOWTALE_TEST_DISPLAY ")"
fi
if [ -z "$DISPLAY_LINE" ]; then echo "no such display"; exit 1; fi
ID="$(echo "$DISPLAY_LINE" | grep -o 'id=[0-9]*' | cut -d= -f2)"
NAME="$(echo "$DISPLAY_LINE" | sed -E 's/^display id=[0-9]+ name=(.*) main=.*/\1/')"
IFS=, read -r X Y W H <<< "$(echo "$DISPLAY_LINE" | grep -o 'bounds=[0-9,-]*' | cut -d= -f2)"
IFS=, read -r VX VY VW VH <<< "$(echo "$DISPLAY_LINE" | grep -o 'visible=[0-9,-]*' | cut -d= -f2)"
echo "== $NAME (id $ID, ${W}x${H} points at $X,$Y; clear of the menu bar and the Dock: ${VW}x${VH} at $VX,$VY)"

# A goes to the bottom-right corner of the part that is clear of the menu bar and the Dock.
PAD=24
AW=520; AH=200
if [ "$VW" -lt 700 ] || [ "$VH" -lt 464 ]; then
    echo "the display has too little room for the test windows (700x464 points free of the menu bar and the Dock needed)"
    exit 1
fi
AX=$((VX + VW - PAD - AW)); AY=$((VY + VH - PAD - AH))
BX=$((AX - 40)); BY=$((AY - 40))
FX=$((AX + 300)); FY=$((AY - 40))
MX=$((X + 20)); MY=$((Y + 40)); MW=$((W - 40)); MH=$((H - 60))
A="$AX,$AY,$AW,$AH"

# ---------------------------------------------------------------- processes

stop() {
    for pid in "$FIXTURE_PID" "$PID"; do
        if [ -n "$pid" ]; then kill "$pid" 2>/dev/null; wait "$pid" 2>/dev/null; fi
    done
    PID=""; FIXTURE_PID=""
}
trap stop EXIT INT TERM

# Every on-screen window of our process, as "x,y,w,h" lines.
onscreen_windows() {
    "$PROBE" "$PID" | awk '/^window / && / onscreen=true / {
        for (i = 1; i <= NF; i++) if ($i ~ /^bounds=/) { sub("bounds=", "", $i); print $i } }'
}

echo "== starting the app"
env SNOWTALE_LOCK_PATH="$OUT/test.lock" SNOWTALE_DEBUG=1 SNOWTALE_TEST_NO_INTERACT=1 \
    SNOWTALE_TEST_NO_STATUS_ITEM=1 SNOWTALE_TEST_MUTE=1 SNOWTALE_TEST_INVISIBLE=1 \
    SNOWTALE_TEST_SELECT="$ID" SNOWTALE_TEST_COMMAND_FILE="$COMMANDS" "$APP" >> "$LOG" 2>&1 &
PID=$!
for _ in $(seq 1 100); do
    if onscreen_windows | grep -qx "$X,$Y,$W,$H"; then break; fi
    sleep 0.2
done

"$FIXTURE" "$FIXTURE_COMMANDS" >> "$LOG" 2>&1 &
FIXTURE_PID=$!

fixture() {   # fixture <command>[;<command>...]
    local -a commands
    IFS=';' read -r -a commands <<< "$1"
    local command
    for command in "${commands[@]}"; do
        [ -n "$command" ] || continue
        echo "$command" > "$FIXTURE_COMMANDS"
        sleep 0.7
    done
}

PASSED=0
FAILED=0

# stage <n> <label> <fixture commands> <stack> -- <checker frames>: carry out the fixture commands,
# let the app settle, read its state and check it. "shot" among the commands also saves a picture
# of the scene. <stack> lists the test windows from back to front ("A;B"); when the checker finds
# another application's window in front of A, they are brought to the front in that order and the
# stage settles again.
stage() {
    local n="$1" label="$2" commands="${3:-}" stack="${4:-}" frames=("${@:6}") shot="" out dump attempt
    case "$commands" in *shot*) shot=1; commands="${commands//shot/}"; esac
    if [ -n "${commands//;/}" ]; then fixture "$commands"; fi
    echo "== stage $n: $label"
    for attempt in 1 2 3 4 5 6 7 8; do
        sleep "$STEP"
        dump="$OUT/state-$n.$attempt"
        echo "dump=$dump" > "$COMMANDS"
        for _ in $(seq 1 50); do [ -s "$dump.$ID" ] && break; sleep 0.2; done
        sleep 0.5
        out="$(python3 "$ROOT/dev/macos/occlusion-check.py" "$dump.$ID" "$n" "display=$X,$Y,$W,$H" "${frames[@]}" 2>&1)"
        if [ -z "$stack" ] || ! grep -q '^  DISTURBED' <<< "$out" || [ "$attempt" -eq 8 ]; then break; fi
        echo "$out"
        fixture "front=${stack//;/;front=}"
    done
    echo "$out"
    PASSED=$((PASSED + $(grep -c '^  ok    ' <<< "$out")))
    FAILED=$((FAILED + $(grep -c '^  FAIL  ' <<< "$out")))
    if grep -q '^  DISTURBED' <<< "$out"; then FAILED=$((FAILED + 1)); fi
    if [ -n "$shot" ] && ! grep -q '^  DISTURBED' <<< "$out"; then
        echo "snapshot=$OUT/stage-$n" > "$COMMANDS"; sleep 1
    fi
}

A_FRAME="A=$A"

stage 0 "A alone" "shot;add=A:$A" "A" -- "$A_FRAME"
if ! "$PROBE" "$FIXTURE_PID" | grep -q "onscreen=true alpha=[0-9.]* bounds=$A\$"; then
    echo "the fixture's window A never appeared"; FAILED=$((FAILED + 1))
fi

stage 1 "B over the left part of A's top edge" "shot;add=B:$BX,$BY,280,280" "A;B" -- "$A_FRAME" "B=$BX,$BY,280,280"
stage 2 "B over the middle of A's top edge" "shot;move=B:$((AX + 100)),$BY" "A;B" -- "$A_FRAME" "B=$((AX + 100)),$BY,280,280"
stage 3 "B over A's body, A's top edge in the open" "close=B;add=B:$((AX + 100)),$((AY + 60)),280,160" "A;B" \
    -- "$A_FRAME" "B=$((AX + 100)),$((AY + 60)),280,160"
stage 4 "a floating window over the right part of A's top edge" "shot;close=B;add=F:$FX,$FY,220,240:3" "A" \
    -- "$A_FRAME" "F=$FX,$FY,220,240"
stage 5 "a window as large as the display over everything" "close=F;add=M:$MX,$MY,$MW,$MH" "" \
    -- "$A_FRAME" "M=$MX,$MY,$MW,$MH"
stage 6 "everything else closed" "close=M" "A" -- "$A_FRAME"
stage 7 "A closed" "close=A" "" -- "gone=$A"

echo "== app log: $(grep -c . "$LOG") lines in $LOG"
echo "occlusion test: $PASSED passed, $FAILED failed"
[ "$FAILED" -eq 0 ]
