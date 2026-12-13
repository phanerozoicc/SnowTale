#!/bin/bash
# Buddy crew test: the buddies are one crew for the whole computer, and 自动串门 is a setting.
#
#   dev/macos/buddy-crew-test.sh [path-to-WinterIsComing] [seconds-per-step]
#
# Runs like the smoke test — own lock file, invisible overlays, no menu bar item, never takes
# mouse events — and reads what each scene has (`dump=`: one line "buddies x,y,kind;…", kinds
# numbered 0小狗 1企鹅 2麋鹿 3姜饼人 4北极熊 5小精灵) and what the app logged. It checks that:
#
#   * the default crew is six buddies on the whole computer — one of each kind, not six per
#     display — with the three that love the Dock all on the Dock's display and the others
#     shared out by display area;
#   * `crew=<kind>:<count>,…`, the panel's chips as a command, changes exactly that kind, on
#     the whole computer, and deals three of a kind by display area as well;
#   * a display switched off takes only its share with it, and gets it back when switched on;
#   * 自动串门 off: no buddy parachutes anywhere, not even to a `visit` command — and with it
#     back on the visits come back (SNOWTALE_TEST_FAST_MIGRATE=1 makes them show within seconds).
#
# Requires two displays; with one, every check is reported as skipped. The Dock-lover checks
# need the Dock showing on one of the two, else they are skipped.
# Nothing of this shows: the overlays are transparent (`SNOWTALE_TEST_INVISIBLE=1`).

set -u

ROOT="$(cd "$(dirname "$0")/../.." && pwd)"
WORK="${SNOWTALE_TEST_WORK:-/tmp/snowtale-verify}"
APP="${1:-$WORK/WinterIsComing}"
STEP="${2:-2}"
PROBE="$WORK/overlay-windows"
OUT="$WORK/crew"
COMMANDS="$OUT/app-commands.txt"
LOG="$OUT/crew-test.log"
PID=""
PASSED=0
FAILED=0
SKIPPED=0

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

# ---------------------------------------------------------------- displays

ok()   { PASSED=$((PASSED + 1)); echo "  ok    $1"; }
bad()  { FAILED=$((FAILED + 1)); echo "  FAIL  $1"; }
skip() { SKIPPED=$((SKIPPED + 1)); echo "  skip  $1"; }

check() {   # check <what> <expected> <actual>
    if [ "$2" = "$3" ]; then ok "$1: $3"; else bad "$1: expected $2, got \"$3\""; fi
}

skip_all() {   # skip_all <reason>
    for what in "the default crew" "crew= changes one kind" "a display switched off and on" \
                "自动串门 off stops every visit" "自动串门 on lets them come back"; do
        skip "$what ($1)"
    done
    echo "buddy crew test: $PASSED passed, $FAILED failed, $SKIPPED skipped"
    exit 0
}

# read_display <line of `overlay-windows --displays`> <prefix of the variables to set>
read_display() {
    local line="$1" p="$2"
    printf -v "${p}ID" '%s' "$(grep -o ' id=[0-9]*' <<< "$line" | cut -d= -f2)"
    printf -v "${p}NAME" '%s' "$(sed -E 's/^display id=[0-9]+ name=(.*) main=.*/\1/' <<< "$line")"
    IFS=, read -r "${p}X" "${p}Y" "${p}W" "${p}H" <<< "$(grep -o 'bounds=[0-9,-]*' <<< "$line" | cut -d= -f2)"
}

DISPLAYS="$("$PROBE" --displays)"
DOCK_LINE="$(grep -E ' dockStrip=(bottom|side)$' <<< "$DISPLAYS" | head -1)"
OTHER_LINE="$(grep -E ' dockStrip=none$' <<< "$DISPLAYS" | head -1)"
[ "$(grep -c '^display ' <<< "$DISPLAYS")" -ge 2 ] || skip_all "one display attached"
if [ -n "$DOCK_LINE" ] && [ -n "$OTHER_LINE" ]; then
    read_display "$OTHER_LINE" O_
    read_display "$DOCK_LINE" D_
else
    read_display "$(grep '^display ' <<< "$DISPLAYS" | head -1)" O_
    read_display "$(grep '^display ' <<< "$DISPLAYS" | sed -n 2p)" D_
fi
echo "== $O_NAME (id $O_ID, ${O_W}x${O_H} points) and $D_NAME (id $D_ID, ${D_W}x${D_H} points)"
[ -z "$DOCK_LINE" ] && echo "   (the Dock is not showing on any display: where its lovers sit is not checked)"

# How the coordinator deals a kind that does not love the Dock: every display gets the whole
# buddies of its quota (total x area share), the rest go by largest remainder, ties to the larger
# display. Printed as "<on O> <on D>".
dealt() {   # dealt <total>
    awk -v t="$1" -v a="$((O_W * O_H))" -v b="$((D_W * D_H))" 'BEGIN {
        s = a + b; qa = t * a / s; qb = t * b / s; xa = int(qa); xb = int(qb)
        if (t - xa - xb == 1) { if (qa - xa > qb - xb || (qa - xa == qb - xb && a > b)) xa++; else xb++ }
        print xa, xb }'
}

# ---------------------------------------------------------------- processes

stop() {
    if [ -n "$PID" ]; then kill "$PID" 2>/dev/null; wait "$PID" 2>/dev/null; fi
    PID=""
}
trap stop EXIT INT TERM

start_app() {   # start_app <extra env...>
    stop
    rm -f "$COMMANDS"
    env SNOWTALE_LOCK_PATH="$OUT/test.lock" SNOWTALE_DEBUG=1 SNOWTALE_TEST_NO_INTERACT=1 \
        SNOWTALE_TEST_NO_STATUS_ITEM=1 SNOWTALE_TEST_MUTE=1 SNOWTALE_TEST_INVISIBLE=1 \
        SNOWTALE_TEST_SELECT="$O_ID,$D_ID" SNOWTALE_TEST_COMMAND_FILE="$COMMANDS" "$@" "$APP" >> "$LOG" 2>&1 &
    PID=$!
    for _ in $(seq 1 100); do
        if "$PROBE" "$PID" | grep -q " onscreen=true .*bounds=$O_X,$O_Y,$O_W,$O_H\$" \
            && "$PROBE" "$PID" | grep -q " onscreen=true .*bounds=$D_X,$D_Y,$D_W,$D_H\$"; then break; fi
        sleep 0.2
    done
}

send() {   # send <command>
    echo "$1" > "$COMMANDS"
    sleep "$STEP"
}

# state <tag> [<display id>...]: every scene writes what it sees to "$OUT/state-<tag>.<display id>";
# without ids both displays are waited for.
state() {
    local tag="$1"; shift
    local ids=("$@")
    [ ${#ids[@]} -gt 0 ] || ids=("$O_ID" "$D_ID")
    rm -f "$OUT/state-$tag".[0-9]*
    echo "dump=$OUT/state-$tag" > "$COMMANDS"
    for _ in $(seq 1 50); do
        local missing=0 id
        for id in "${ids[@]}"; do [ -s "$OUT/state-$tag.$id" ] || missing=1; done
        [ "$missing" -eq 0 ] && break
        sleep 0.2
    done
}

text() {   # text <tag> <display id> <marker>: the scene's line that starts with the marker, "" when missing.
    grep "^$3 " "$OUT/state-$1.$2" 2>/dev/null | head -1
}

# on_display <tag> <display id> <kind>: how many of that kind that scene has.
on_display() {
    text "$1" "$2" buddies | cut -d' ' -f2- | tr ';' '\n' | awk -F, -v k="$3" '$3 == k { n++ } END { print n + 0 }'
}

# everywhere <tag> <kind>: how many of that kind there are on the whole computer.
everywhere() {   # everywhere <tag> <kind>
    local tag="$1" kind="$2"
    echo $(( $(on_display "$tag" "$O_ID" "$kind") + $(on_display "$tag" "$D_ID" "$kind") ))
}

# logged_since <line number>: the app's log lines added after that line.
logged_since() { tail -n +"$(( $1 + 1 ))" "$LOG"; }

# crew_is <tag> "a,b,c,d,e,f" — the crew, each kind counted over both displays, and its lovers of
# the Dock all on the Dock's display when there is one.
crew_is() {
    local tag="$1" found="" kind
    for kind in 0 1 2 3 4 5; do found="${found:+$found,}$(everywhere "$tag" "$kind")"; done
    check "the crew over both displays is $2" "$2" "$found"
    if [ -n "$DOCK_LINE" ]; then
        local off=0
        for kind in 0 1 5; do off=$((off + $(on_display "$tag" "$O_ID" "$kind"))); done
        check "no Dock lover sits away from the Dock" 0 "$off"
    fi
}

# ---------------------------------------------------------------- run 1: the crew

echo "== run 1: the crew"
start_app
sleep "$STEP"
state 0
crew_is 0 "1,1,1,1,1,1"
check "the crew was put in its place once, after the Dock's display was known" 1 \
      "$(grep -c 'crew: .* after startup (6 joined, 0 seen off)' "$LOG")"
check "nobody had to be moved right afterwards" 0 "$(grep -c 'crew: .* after the Dock moved' "$LOG")"

send "crew=2:3,5:0"
state 1
crew_is 1 "1,1,3,1,1,0"
check "3 reindeer are dealt by display area" "$(dealt 3)" "$(on_display 1 "$O_ID" 2) $(on_display 1 "$D_ID" 2)"
check "the app logged the crew the chips now show" "test: crew=1,1,3,1,1,0 switch=on" \
      "$(grep -F 'test: crew=' "$LOG" | tail -1 | grep -o 'test: crew=.*')"

send "crew=2:0"
state 2
crew_is 2 "1,1,0,1,1,0"

echo "== a display switched off, and on again"
send "toggle=$O_ID"
state 3 "$D_ID"
check "no overlay is left on the display switched off" 0 \
      "$("$PROBE" "$PID" | grep -c "bounds=$O_X,$O_Y,$O_W,$O_H\$")"
check "the whole crew is on the display that is left" 4 "$(text 3 "$D_ID" state | grep -o ' buddies=[0-9]*' | cut -d= -f2)"
send "select=$O_ID,$D_ID"
sleep "$STEP"
state 4
crew_is 4 "1,1,0,1,1,0"
check "a kind shared out by display area again" "$(dealt 1)" "$(on_display 4 "$O_ID" 3) $(on_display 4 "$D_ID" 3)"
stop

# ---------------------------------------------------------------- run 2: 自动串门

echo "== run 2: 自动串门 (visits come every few seconds in this run)"
start_app SNOWTALE_TEST_FAST_MIGRATE=1
mark="$(wc -l < "$LOG")"
send "autovisit=off"
check "the app logged it" "automatic visiting off" "$(grep -F 'visiting: ' "$LOG" | tail -1 | sed -E 's/^.*visiting: //')"
mark="$(wc -l < "$LOG")"
send "visit"
send "visit"
refused="$(logged_since "$mark" | grep -c 'visit: automatic visiting is switched off')"
if [ "$refused" -ge 1 ]; then ok "a visit command is refused ($refused times)"; else bad "a visit command was not refused"; fi
check "and no buddy parachuted" 0 "$(logged_since "$mark" | grep -c 'parachuted')"
check "nor walked across" 0 "$(logged_since "$mark" | grep -c 'strolled left\|strolled right')"
send ""
check "no visit comes by itself either" 0 "$(logged_since "$mark" | grep -c 'parachuted\|strolled left\|strolled right')"

mark="$(wc -l < "$LOG")"
send "autovisit=on"
check "the app logged the pace it came back at" "automatic visiting on, pace 中" \
      "$(grep -F 'visiting: automatic' "$LOG" | tail -1 | sed -E 's/^.*visiting: //')"
send "visit"
check "a visit command flies again" 1 "$(logged_since "$mark" | grep -c '(test-forced)')"
organic=0
for _ in 1 2 3 4 5 6; do
    sleep "$STEP"
    organic="$(logged_since "$mark" | grep -c 'parachuted onto display')"
    [ "$organic" -ge 1 ] && break
done
if [ "$organic" -ge 1 ]; then ok "a visit comes by itself again ($organic so far)"; else bad "no visit came by itself within $((STEP * 6 + STEP)) s of switching 自动串门 back on"; fi

echo "== app log: $(grep -c . "$LOG") lines in $LOG"
echo "buddy crew test: $PASSED passed, $FAILED failed, $SKIPPED skipped"
[ "$FAILED" -eq 0 ]
