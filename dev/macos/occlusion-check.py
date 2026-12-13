#!/usr/bin/env python3
"""Checks one state dump of the macOS snow against the windows the test put on screen.

    occlusion-check.py <dump> <stage> display=<x>,<y>,<w>,<h> [<name>=<x>,<y>,<w>,<h> ...]

The dump is what the app wrote for `dump=<path>`: the windows its scene found from front to back,
what lies in front of them, and the snow and garlands it draws on them. The display line and the
name=value frames (A, B, F, M) are the test windows in global top-left points, as the script placed
them. Prints one "ok" or "FAIL" line per check and exits with 1 when one failed.

What counts as covered is computed here again from the window rectangles, independently of how the
app hides things: a column of snow is exposed when its sample point is outside every window in
front, a bulb when the room it needs is, a stretch of wire when its sample points are.
"""
import math
import sys

COL_W = 3          # width of one snow column (Cfg.colW)
GARLAND_INSET = 14 # the wire starts this far from each end of the window's top edge
BULBS_PER_SWAG = 4
SAMPLES_PER_SWAG = 13


def rect(text):
    """"x,y,w,h" -> (x, y, w, h)."""
    return tuple(float(v) for v in text.split(","))


def edges(r):
    return r[0], r[0] + r[2], r[1], r[1] + r[3]


def intersects(a, b):
    return a[0] < b[0] + b[2] and b[0] < a[0] + a[2] and a[1] < b[1] + b[3] and b[1] < a[1] + a[3]


def contains(r, x, y):
    return r[0] <= x < r[0] + r[2] and r[1] <= y < r[1] + r[3]   # like CGRect.contains: the far edges are outside


def inflated(r, by):
    return (r[0] - by, r[1] - by, r[2] + 2 * by, r[3] + 2 * by)


def to_scene(frame, display):
    """A frame in global top-left points -> the same rectangle in the scene's coordinates, whose
    origin is the display's bottom-left corner."""
    dx, dy, _, dh = display
    x, y, w, h = frame
    return (x - dx, dh - (y - dy) - h, w, h)


def ranges(columns):
    """[0, 1, 2, 5, 7, 8] -> "0-3,5-6,7-9"."""
    out, start, end = [], None, None
    for c in sorted(columns) + [None]:
        if start is not None and c == end:
            end += 1
            continue
        if start is not None:
            out.append(f"{start}-{end}")
        start, end = c, None if c is None else c + 1
    return ",".join(out) or "-"


def parse(path):
    state = {"order": [], "occluders": [], "piles": {}, "garlands": {}}
    for line in open(path, encoding="utf-8"):
        words = line.split()
        if not words:
            continue
        fields = dict(w.split("=", 1) for w in words[1:] if "=" in w)
        if words[0] == "display":
            state["size"] = tuple(float(v) for v in fields["size"].split("x"))
        elif words[0] == "order":
            state["order"].append({"id": int(fields["id"]), "rect": rect(fields["rect"]), "raw": int(fields["raw"])})
        elif words[0] == "occluder":
            state["occluders"].append({"raw": int(fields["raw"]), "rect": rect(fields["rect"])})
        elif words[0] == "pile":
            state["piles"][int(fields["id"])] = {
                "x": float(fields["x"]), "top": float(fields["top"]), "cols": int(fields["cols"]),
                "visible": fields["visible"], "snow": float(fields["snow"])}
        elif words[0] == "garland":
            state["garlands"][int(fields["id"])] = {
                "hidden": fields["hidden"] == "true", "width": float(fields["width"]),
                "bulbs": int(fields["bulbs"]), "drawn": int(fields["drawn"]), "exposed": int(fields["exposed"]),
                "over": int(fields["overCovered"]), "wireDrawn": int(fields["wireDrawn"].split("/")[0]),
                "wireTotal": int(fields["wireDrawn"].split("/")[1])}
    return state


def garland_points(width):
    """Where the bulbs and the wire samples of a garland of this width sit, from its left end."""
    span = max(40.0, width - GARLAND_INSET * 2)
    swags = max(2, int(math.floor(span / 112 + 0.5)))
    step = span / swags

    def point(i, u):
        return (GARLAND_INSET + (i + u) * step, -1 - 4 * u * (1 - u) * 11)

    bulbs = [point(i, (k + 0.5) / BULBS_PER_SWAG) for i in range(swags) for k in range(BULBS_PER_SWAG)]
    wire = [point(i, k / (SAMPLES_PER_SWAG - 1)) for i in range(swags) for k in range(SAMPLES_PER_SWAG)]
    return bulbs, wire


def expected(state, window):
    """The exposed snow columns, bulbs and wire samples of `window`, counted from the rectangles."""
    front = [o["rect"] for o in state["occluders"] if o["raw"] < window["raw"]]
    found = {}
    pile = state["piles"].get(window["id"])
    if pile:
        size = state["size"]
        columns = [c for c in range(pile["cols"])
                   if 0 <= (px := pile["x"] + (c + 0.5) * COL_W) <= size[0] and pile["top"] + 1 <= size[1]
                   and not any(contains(r, px, pile["top"] + 1) for r in front)]
        found["columns"] = ranges(columns)
    garland = state["garlands"].get(window["id"])
    if garland:
        ox, oy, _, height = window["rect"]
        oy += height   # the garland hangs from the window's top-left corner
        bulbs, wire = garland_points(garland["width"])
        found["bulbs"] = sum(1 for (bx, by) in bulbs
                             if not any(intersects(r, (ox + bx - 5.5, oy + by - 11, 11, 12)) for r in front))
        found["wire"] = sum(1 for (wx, wy) in wire
                            if not any(contains(inflated(r, 1), ox + wx, oy + wy) for r in front))
    return found, front


def main():
    dump, stage = sys.argv[1], int(sys.argv[2])
    frames = {n: rect(v) for n, v in (a.split("=", 1) for a in sys.argv[3:])}
    state = parse(dump)
    failures = 0

    def ok(text):
        print(f"  ok    {text}")

    def bad(text):
        nonlocal failures
        failures += 1
        print(f"  FAIL  {text}")

    def check(condition, good, wrong):
        ok(good) if condition else bad(wrong)

    # `gone=<frame>` is a window the stage closed; it must not be there any more.
    local = {name: to_scene(frame, frames["display"]) for name, frame in frames.items() if name != "display"}
    by_rect = {w["rect"]: w for w in state["order"]}
    names = [n for n in ("A", "B", "F", "M") if n in local]
    seen, swallowed = {}, []
    for name in names:
        window = by_rect.get(local[name])
        seen[name] = window
        if window is None:
            if any(o["rect"] == local[name] for o in state["occluders"]):
                if name in "FM":
                    ok(f"{name} is in front of everything and gets neither snow nor garland")
                else:
                    swallowed.append(name)
            else:
                bad(f"{name} is not on screen for the app")
        else:
            ok(f"{name} is a window with snow (id {window['id']}, position {window['raw']})")
    # The snow that is drawn: nothing of it over a window in front, nothing missing outside one.
    for window in state["order"]:
        label = next((n for n in names if seen.get(n) is window), f"window {window['id']}")
        want, front = expected(state, window)
        pile = state["piles"].get(window["id"])
        if pile:
            near_edge = lambda c: any(  # a column whose sample point is within a hair of an edge
                abs(pile["x"] + (c + 0.5) * COL_W - ex) <= 1.01 or abs(pile["top"] + 1 - ex) <= 1.01
                for r in front for ex in edges(r))
            got = columns_of(pile["visible"])
            wanted = columns_of(want["columns"])
            check(got == wanted or all(near_edge(c) for c in got ^ wanted),
                  f"{label}: exposed snow columns {pile['visible']} (expected {want['columns']})",
                  f"{label}: exposed snow columns {pile['visible']}, expected {want['columns']}")
        garland = state["garlands"].get(window["id"])
        if garland:
            check(garland["over"] == 0, f"{label}: no bulb is drawn over a window in front",
                  f"{label}: {garland['over']} bulb(s) drawn over a window in front")
            check(garland["drawn"] == garland["exposed"],
                  f"{label}: garland shows {garland['drawn']} of {garland['bulbs']} bulbs, as many as are exposed",
                  f"{label}: garland shows {garland['drawn']} bulbs, {garland['exposed']} are exposed")
            check(garland["drawn"] == want["bulbs"],
                  f"{label}: {want['bulbs']} of {garland['bulbs']} bulbs are uncovered (counted again here)",
                  f"{label}: {want['bulbs']} bulbs uncovered, the garland shows {garland['drawn']}")
            check(garland["wireDrawn"] == want["wire"],
                  f"{label}: wire drawn on {garland['wireDrawn']} of {garland['wireTotal']} samples (expected {want['wire']})",
                  f"{label}: wire drawn on {garland['wireDrawn']} of {garland['wireTotal']} samples, expected {want['wire']}")

    # What the stage set out to prove.
    if "gone" in local:
        left = [w for w in state["order"] if w["rect"] == local["gone"]]
        left += [o for o in state["occluders"] if o["rect"] == local["gone"]]
        check(not left, "the closed window is gone, with its snow and garland", "the closed window is still there")
        sys.exit(1 if failures else 0)
    a = seen["A"]
    if a is None:
        if swallowed:
            # Not ours: the test windows fill no display. A window of another application does.
            print("  DISTURBED  another window fills the display as a fullscreen app does and hides A")
            sys.exit(2)
        sys.exit(1 if failures else 0)
    # Another application's window in front of A's top edge: somebody is using the desktop, and the
    # stage proved nothing (the script brings the test windows to the front and repeats the stage).
    ours = set(local.values())
    ax, ay, aw, ah = a["rect"]
    band = (ax, ay + ah - 26, aw, 27)   # A's top edge, where its snow and garland are
    blockers = [o["rect"] for o in state["occluders"]
                if o["rect"] not in ours and o["raw"] < a["raw"] and intersects(o["rect"], band)]
    if blockers:
        print("  DISTURBED  another window lies in front of A: "
              + ",".join(f"{v:g}" for v in blockers[0]))
        sys.exit(2)
    garland = state["garlands"][a["id"]]
    pile = state["piles"][a["id"]]
    bulbs = garland["bulbs"]
    exposed = expected(state, a)[0]["bulbs"]
    shown = garland["drawn"]
    if stage == 0:
        check(shown == bulbs, f"A alone: garland complete ({shown} bulbs)", f"A alone: garland shows {shown} of {bulbs} bulbs")
        check(pile["snow"] > 0 and not pile["visible"].startswith("-"), "A alone: snow on A's top edge", "A alone: no snow on A")
    elif stage == 1:   # B over the left part of A's top edge
        check(seen.get("B") is not None and seen["B"]["raw"] < a["raw"], "B is in front of A", "B is not in front of A")
        check(0 < exposed < bulbs and not garland["hidden"] and shown > 0,
              f"A's garland is cut where B covers it: {shown} of {bulbs} bulbs left",
              f"A's garland: {shown} of {bulbs} bulbs drawn, {exposed} exposed, hidden={garland['hidden']}")
        check(pile["visible"] not in ("-", f"0-{pile['cols']}"), f"snow only on the uncovered part of A's top edge: {pile['visible']}",
              f"snow columns on A: {pile['visible']}")
    elif stage == 2:   # B over the middle of A's top edge
        check(seen.get("B") is not None and seen["B"]["raw"] < a["raw"], "B is in front of A", "B is not in front of A")
        check(0 < exposed < bulbs and not garland["hidden"] and shown > 0,
              f"A's garland stays on both sides of B: {shown} of {bulbs} bulbs left",
              f"A's garland: {shown} of {bulbs} bulbs drawn, {exposed} exposed, hidden={garland['hidden']}")
    elif stage == 3:   # B covers A's body only; A's top edge is in the open again
        check(shown == bulbs and not garland["hidden"], f"A's top edge uncovered again: garland complete ({shown} bulbs)",
              f"A's garland after B moved down: {shown} of {bulbs} bulbs, hidden={garland['hidden']}")
        check(pile["visible"] == f"0-{pile['cols']}", f"snow on all of A's top edge again: {pile['visible']}",
              f"snow columns on A after B moved down: {pile['visible']}")
    elif stage == 4:   # a floating window over the right part of A
        check(seen.get("F") is None, "the floating window is no window with snow", "the floating window got snow")
        check(0 < exposed < bulbs and not garland["hidden"] and shown > 0,
              f"A's garland is cut where the floating window covers it: {shown} of {bulbs} bulbs left",
              f"A's garland under the floating window: {shown} of {bulbs} bulbs drawn, {exposed} exposed, hidden={garland['hidden']}")
        check(pile["visible"] not in ("-", f"0-{pile['cols']}"), f"snow only on the uncovered part of A's top edge: {pile['visible']}",
              f"snow columns on A: {pile['visible']}")
    elif stage == 5:   # a maximized window over everything
        check(seen.get("M") is None, "the maximized window is no window with snow", "the maximized window got snow")
        check(exposed == 0 and shown == 0 and garland["hidden"], "A's garland is gone under the maximized window",
              f"A's garland under the maximized window: {shown} bulbs drawn, {exposed} exposed, hidden={garland['hidden']}")
        check(pile["visible"] == "-", "no snow on A under the maximized window", f"snow columns on A: {pile['visible']}")
    elif stage == 6:
        check(shown == bulbs, f"A alone again: garland complete ({shown} bulbs)", f"A alone again: {shown} of {bulbs} bulbs")
        check(pile["visible"] == f"0-{pile['cols']}", "snow on all of A's top edge again", f"snow columns on A: {pile['visible']}")
    sys.exit(1 if failures else 0)


def columns_of(text):
    """"0-30,123-167" -> {0, ..., 29, 123, ..., 166}."""
    found = set()
    for part in text.split(","):
        if part != "-":
            a, b = part.split("-")
            found.update(range(int(a), int(b)))
    return found


if __name__ == "__main__":
    main()
