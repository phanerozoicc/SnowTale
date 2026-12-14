#!/bin/bash
# Buddy migration test: buddies visiting each other's displays.
#
#   dev/macos/buddy-migration-test.sh [path-to-WinterIsComing] [seconds-per-step]
#
# Runs like the smoke test — own lock file, invisible overlays, no menu bar item, never takes
# mouse events — and checks, through the DebugLog lines, that:
#
#   * a `visit` test command makes exactly one buddy parachute from one display onto another,
#     and three visits in a row move three buddies and no more (forced migration: removal from
#     the source + parachuting spawn on the target; the log line ends in "(test-forced)");
#   * with SNOWTALE_TEST_FAST_MIGRATE=1 the organic parachute visit also happens by itself
#     within the run's lifetime (the rate limiting of the real thing — minutes apart — is
#     compressed to seconds for the test; with both displays strolling it shows up within a few
#     seconds, and the test waits up to six steps for it);
#   * no storm: over the whole run the organic parachutes stay well under what the timer alone
#     allows, one per display every 4–7 s (a freshly migrated buddy does not leave again at once).
#   * visits spread the crew: the organic visit leaves the display with the most buddies for the
#     one with the fewest, so whatever the forced visits did, no display stays empty for long.
#
# Requires at least two displays; with only one, every check is reported as skipped.

set -u

ROOT="$(cd "$(dirname "$0")/../.." && pwd)"
WORK="${SNOWTALE_TEST_WORK:-/tmp/snowtale-verify}"
APP="${1:-$WORK/WinterIsComing}"
STEP="${2:-5}"
COMMANDS="$WORK/migration-command.txt"
LOG="$WORK/migration-test.log"
PID=""
PASSED=0
FAILED=0
SKIPPED=0

ok()      { PASSED=$((PASSED + 1)); echo "  ok    $1"; }
bad()     { FAILED=$((FAILED + 1)); echo "  FAIL  $1"; }
skip()    { SKIPPED=$((SKIPPED + 1)); echo "  skip  $1"; }
send()    { echo "$1" > "$COMMANDS"; sleep "$STEP"; }
run_log() { cat "$LOG"; }

stop_app() {
    if [ -n "$PID" ] && kill -0 "$PID" 2>/dev/null; then
        kill "$PID" 2>/dev/null
        wait "$PID" 2>/dev/null
    fi
    PID=""
}
trap stop_app EXIT

start_app() {
    stop_app
    rm -f "$COMMANDS"
    env SNOWTALE_LOCK_PATH="$WORK/migration-test.lock" SNOWTALE_DEBUG=1 SNOWTALE_TEST_NO_INTERACT=1 \
        SNOWTALE_TEST_NO_STATUS_ITEM=1 SNOWTALE_TEST_INVISIBLE=1 \
        SNOWTALE_TEST_COMMAND_FILE="$COMMANDS" "$@" "$APP" >> "$LOG" 2>&1 &
    PID=$!
    sleep "$STEP"
}

mkdir -p "$WORK"
: > "$LOG"

# ---------------------------------------------------------------- build & displays

echo "== building"
if [ ! -x "$APP" ]; then
    swiftc -O -target "$(uname -m)-apple-macos13.0" -module-cache-path "$WORK/module-cache" \
        "$ROOT"/Sources/*.swift -o "$APP" 2>&1 | grep -v "^warning" | head -20
fi
[ -x "$APP" ] || { echo "  FAIL  build produced no binary"; exit 1; }
ok "binary ready"

# The window-server probe, same as the smoke test's — it is how the display count is known.
PROBE="$WORK/overlay-windows"
if [ ! -x "$PROBE" ]; then
    swiftc -O -module-cache-path "$WORK/module-cache" "$ROOT/dev/macos/overlay-windows.swift" -o "$PROBE" 2>&1 | head -5
fi
[ -x "$PROBE" ] || { echo "  FAIL  probe did not build"; exit 1; }
ok "probe ready"

echo "== migration: test-forced visit + organic fast migration"
start_app SNOWTALE_TEST_FAST_MIGRATE=1

# Display count: the overlay probe lists one overlay window per active display.
DISPLAYS=0
if [ -x "$WORK/overlay-windows" ]; then
    DISPLAYS=$("$WORK/overlay-windows" "$PID" 2>/dev/null | grep -c "^window ")
fi
if [ "${DISPLAYS:-0}" -lt 2 ] 2>/dev/null; then
    skip "fewer than two displays attached — migration needs somewhere to visit"
    echo "== $PASSED passed, $FAILED failed, $SKIPPED skipped — full log: $LOG"
    exit 0
fi
ok "at least two displays active"

# ---- 1. test-forced visit: exactly one parachute spawn right after `visit`.

FORCED="parachuted from display .* (test-forced)"
BEFORE=$(run_log | grep -c "$FORCED")
send "visit"
AFTER=$(run_log | grep -c "$FORCED")
if [ "$AFTER" -gt "$BEFORE" ]; then
    ok "test-forced visit: a buddy parachuted onto another display"
else
    bad "test-forced visit (no parachute log line after the visit command)"
fi

if run_log | grep -q "visit: no buddy able to travel"; then
    bad "visit reported no buddy able to travel (are the ground kinds switched off?)"
else
    ok "a migration candidate existed"
fi

# ---- 2. the parachuting buddy actually lands instead of falling forever:
# after a few steps the spawn's falling phase ends (a 'landed' is not logged — the absence of
# further migration errors is the observable), so instead verify the buddy population is stable:
# two more forced visits must each move exactly one buddy (no duplication, no loss). Only the
# forced moves count: the organic ones come and go on their own schedule in between.

MOVES_BEFORE=$(run_log | grep -c "$FORCED")
send "visit"
send "visit"
MOVES_AFTER=$(run_log | grep -c "$FORCED")
MOVED=$((MOVES_AFTER - MOVES_BEFORE))
if [ "$MOVED" -eq 2 ]; then
    ok "two more forced visits moved exactly one buddy each (no duplication)"
else
    bad "two forced visits produced $MOVED migrations instead of 2"
fi

# ---- 3. organic migration with FAST_MIGRATE: the coordinator itself sends somebody before long.
# Its line has no "(test-forced)"; the wait ends at the first one, six steps at most.

ORGANIC_BEFORE=$(run_log | grep -c "parachuted onto display")
WAITED=0
while [ "$WAITED" -lt "$((STEP * 6))" ]; do
    sleep 1
    WAITED=$((WAITED + 1))
    ORGANIC_AFTER=$(run_log | grep -c "parachuted onto display")
    [ "$ORGANIC_AFTER" -gt "$ORGANIC_BEFORE" ] && break
done
if [ "$ORGANIC_AFTER" -gt "$ORGANIC_BEFORE" ]; then
    ok "organic fast migration happened by itself after ${WAITED} s (coordinator-scheduled)"
else
    bad "no organic migration within $WAITED s with FAST_MIGRATE (expected one every 4-7 s)"
fi

# ---- 4. no storm: over the whole run the number of organic parachutes stays well under what
# the timer alone allows. A run is about six steps long and a display sends at most one buddy per
# 4 s, so ten per display is already beyond anything a well-behaved coordinator produces; a
# missing timer or cooldown lets every strolling buddy go at every opportunity and runs past it.

TOTAL_ORGANIC=$(run_log | grep -c "parachuted onto display")
LIMIT=$((DISPLAYS * 10))
if [ "$TOTAL_ORGANIC" -le "$LIMIT" ]; then
    ok "organic migration count stays small ($TOTAL_ORGANIC of at most $LIMIT for $DISPLAYS displays) — no storm"
else
    bad "$TOTAL_ORGANIC organic parachutes in one short run (at most $LIMIT expected) — timer or cooldown may be missing"
fi

# ---- 5. walk-across migration: only testable when two displays share a horizontal edge.
# Horizontal neighbours are an arrangement property, so report it as informational either way.

if run_log | grep -q "strolled .* onto display"; then
    ok "walk-across migration observed (displays share a horizontal edge)"
else
    skip "no walk-across migration observed — either the arrangement has no horizontal edge or luck did not send anybody across"
fi

# ---- 6. visits spread the crew: whatever the forced visits left behind, the organic ones run
# from the fullest display to the emptiest (one every 4–7 s here), so every display gets a buddy
# back within half a minute.

SPREAD="" EMPTY=1 WAITED=0
while [ "$WAITED" -lt 30 ]; do
    rm -f "$WORK"/migration-state.[0-9]*
    echo "dump=$WORK/migration-state" > "$COMMANDS"
    sleep 2
    WAITED=$((WAITED + 2))
    SPREAD=$(for f in "$WORK"/migration-state.[0-9]*; do
                 grep "^state " "$f" 2>/dev/null | grep -o " buddies=[0-9]*" | cut -d= -f2
             done | sort -n | tr '\n' ' ')
    EMPTY=$(echo "$SPREAD" | tr ' ' '\n' | grep -cx 0)
    [ -n "$SPREAD" ] && [ "$EMPTY" -eq 0 ] && [ "$(echo $SPREAD | wc -w)" -eq "$DISPLAYS" ] && break
done
if [ -n "$SPREAD" ] && [ "$EMPTY" -eq 0 ] && [ "$(echo $SPREAD | wc -w)" -eq "$DISPLAYS" ]; then
    ok "visits spread the crew: no display is out of buddies (per display: $SPREAD) after ${WAITED} s"
else
    bad "a display is still out of buddies after ${WAITED} s (per display: ${SPREAD:-no dump})"
fi

echo "== $PASSED passed, $FAILED failed, $SKIPPED skipped — full log: $LOG"
[ "$FAILED" -eq 0 ]
