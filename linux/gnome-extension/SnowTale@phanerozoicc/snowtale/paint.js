// SnowTale — drawing helpers for the scene modules (only the cairo context passed in; no GNOME
// imports).
//
// Classic GJS module: only top-level `var` is visible to importers.
//
// Every function takes the cairo context FIRST and draws in scene coordinates: x grows to the
// right, y grows upwards, the origin is the bottom-left corner of the monitor (the caller has
// already flipped the context). Colours are arrays [r, g, b] or [r, g, b, a] with every value
// in 0...1 — the numbers of the macOS app's NSColor(calibratedRed:...) can be used as they are.
//
// Shapes that are centred (ellipse, circle, roundRect) build their path under a temporary
// transform and restore it before returning, so a later stroke() uses the caller's line width.
// Negative y scaling mirrors glyphs: text() turns them upright again.

var Paint = (function () {
    'use strict';

    var cairo = imports.cairo;

    function source(cr, color, alpha) {
        var a = color.length > 3 ? color[3] : 1;
        if (alpha !== undefined)
            a *= alpha;
        cr.setSourceRGBA(color[0], color[1], color[2], a);
    }

    /** Fills the current path with color. */
    function fill(cr, color, alpha) {
        source(cr, color, alpha);
        cr.fill();
    }

    /** Strokes the current path with color and the given width. */
    function stroke(cr, color, width, alpha) {
        source(cr, color, alpha);
        cr.setLineWidth(width);
        cr.setLineCap(1 /* CAIRO_LINE_CAP_ROUND */);
        cr.setLineJoin(1 /* CAIRO_LINE_JOIN_ROUND */);
        cr.stroke();
    }

    /** Adds a filled-ellipse path centred at (cx, cy), w wide and h tall. */
    function ellipse(cr, cx, cy, w, h) {
        cr.save();
        cr.newPath();
        cr.translate(cx, cy);
        cr.scale(w / 2, h / 2);
        cr.arc(0, 0, 1, 0, 2 * Math.PI);
        cr.restore();
    }

    /** Adds a circular path of radius r centred at (cx, cy). */
    function circle(cr, cx, cy, r) {
        cr.newPath();
        cr.arc(cx, cy, r, 0, 2 * Math.PI);
    }

    /** Adds a rounded-rectangle path centred at (cx, cy). */
    function roundRect(cr, cx, cy, w, h, radius) {
        var x = cx - w / 2;
        var y = cy - h / 2;
        var r = Math.max(0, Math.min(radius === undefined ? 0 : radius, Math.min(w, h) / 2));
        cr.newPath();
        if (r === 0) {
            cr.rectangle(x, y, w, h);
            return;
        }
        cr.moveTo(x + r, y);
        cr.lineTo(x + w - r, y);
        cr.arc(x + w - r, y + r, r, -Math.PI / 2, 0);
        cr.lineTo(x + w, y + h - r);
        cr.arc(x + w - r, y + h - r, r, 0, Math.PI / 2);
        cr.lineTo(x + r, y + h);
        cr.arc(x + r, y + h - r, r, Math.PI / 2, Math.PI);
        cr.lineTo(x, y + r);
        cr.arc(x + r, y + r, r, Math.PI, 1.5 * Math.PI);
        cr.closePath();
    }

    /** Adds an axis-aligned rectangle with its lower-left corner at (x, y). */
    function rect(cr, x, y, w, h) {
        cr.newPath();
        cr.rectangle(x, y, w, h);
    }

    /** Adds a closed polygon through [[x, y], ...]. */
    function polygon(cr, points) {
        cr.newPath();
        cr.moveTo(points[0][0], points[0][1]);
        for (var i = 1; i < points.length; i++)
            cr.lineTo(points[i][0], points[i][1]);
        cr.closePath();
    }

    /** Adds an open polyline through [[x, y], ...]. */
    function polyline(cr, points) {
        cr.newPath();
        cr.moveTo(points[0][0], points[0][1]);
        for (var i = 1; i < points.length; i++)
            cr.lineTo(points[i][0], points[i][1]);
    }

    /** Quadratic bezier to (x, y) with control point (cx, cy) — cairo only has cubics. */
    function quadTo(cr, cx, cy, x, y) {
        var p = cr.getCurrentPoint();
        cr.curveTo(
            p[0] + (cx - p[0]) * 2 / 3, p[1] + (cy - p[1]) * 2 / 3,
            x + (cx - x) * 2 / 3, y + (cy - y) * 2 / 3,
            x, y);
    }

    /**
     * Adds a path made of straight and quadratic segments and closes it.
     * segments: [['m', x, y] start, ['l', x, y] line, ['q', cx, cy, x, y] quadratic curve]
     */
    function path(cr, segments, close) {
        cr.newPath();
        for (var i = 0; i < segments.length; i++) {
            var s = segments[i];
            if (s[0] === 'm')
                cr.moveTo(s[1], s[2]);
            else if (s[0] === 'l')
                cr.lineTo(s[1], s[2]);
            else
                quadTo(cr, s[1], s[2], s[3], s[4]);
        }
        if (close !== false)
            cr.closePath();
    }

    /** A stroked line through points with round caps and joins. */
    function line(cr, points, width, color, alpha) {
        polyline(cr, points);
        stroke(cr, color, width, alpha);
    }

    /**
     * Draws text with its centre at (x, y), upright whatever the context's y direction is.
     * font is a cairo toy font family ('sans-serif' when omitted).
     */
    function text(cr, str, x, y, size, color, font, alpha) {
        cr.save();
        cr.newPath();
        cr.translate(x, y);
        // Undo the caller's y flip: glyphs would come out mirrored. gjs exposes neither
        // getMatrix() nor userToDeviceDistance(), but every group painter in SnowTale draws
        // in the bottom-up scene coordinates (one y flip), so the mirror is unconditional.
        cr.scale(1, -1);
        cr.selectFontFace(font || 'sans-serif', 0, 0);
        cr.setFontSize(size);
        var extents = cr.textExtents(str);
        // gjs returns camelCase (xBearing, yBearing) — the cairo headers' snake_case is undefined.
        var xb = extents.xBearing !== undefined ? extents.xBearing : extents.x_bearing || 0;
        cr.moveTo(-extents.width / 2 - xb, extents.height / 2);
        source(cr, color, alpha);
        cr.showText(str);
        cr.restore();
    }

    /** A soft radial glow (colour at the centre, transparent at radius r). */
    function glow(cr, x, y, r, color, alpha) {
        var a = alpha === undefined ? 1 : alpha;
        var g = new cairo.RadialGradient(x, y, 0, x, y, r);
        g.addColorStopRGBA(0, color[0], color[1], color[2], a);
        g.addColorStopRGBA(1, color[0], color[1], color[2], 0);
        cr.save();
        cr.setSource(g);
        circle(cr, x, y, r);
        cr.fill();
        cr.restore();
    }

    /**
     * Runs draw() with the origin moved to (x, y), rotated by rot (radians, positive =
     * counter-clockwise on screen) and scaled — the equivalent of an SKNode transform.
     */
    function node(cr, x, y, rot, sx, sy, draw) {
        cr.save();
        cr.translate(x, y);
        if (rot)
            cr.rotate(rot);
        if (sx !== 1 || sy !== 1)
            cr.scale(sx, sy);
        draw();
        cr.restore();
    }

    // gjs namespaces the cairo enums: cairo.Operator.ADD (the bare cairo.OPERATOR_ADD is undefined).
    const OPERATOR_ADD = cairo.Operator.ADD;      // additive blending (the pile rim glows)
    const OPERATOR_OVER = cairo.Operator.OVER;

    /** Sets the compositing operator (Paint.OPERATOR_ADD or Paint.OPERATOR_OVER); stays until restored. */
    function setOperator(cr, op) {
        cr.setOperator(op);
    }

    /** A radial gradient between two circles; stops are [offset, color]. */
    function radialGradient(cr, x0, y0, r0, x1, y1, r1, stops) {
        var g = new cairo.RadialGradient(x0, y0, r0, x1, y1, r1);
        for (var i = 0; i < stops.length; i++) {
            var c = stops[i][1];
            g.addColorStopRGBA(stops[i][0], c[0], c[1], c[2], c.length > 3 ? c[3] : 1);
        }
        return g;
    }

    /** Linear gradient from (x0, y0) to (x1, y1) between two colours; stops are [offset, color]. */
    function linearGradient(cr, x0, y0, x1, y1, stops) {
        var g = new cairo.LinearGradient(x0, y0, x1, y1);
        for (var i = 0; i < stops.length; i++) {
            var c = stops[i][1];
            g.addColorStopRGBA(stops[i][0], c[0], c[1], c[2], c.length > 3 ? c[3] : 1);
        }
        return g;
    }

    return {
        source: source,
        fill: fill,
        stroke: stroke,
        ellipse: ellipse,
        circle: circle,
        roundRect: roundRect,
        rect: rect,
        polygon: polygon,
        polyline: polyline,
        quadTo: quadTo,
        path: path,
        line: line,
        text: text,
        glow: glow,
        node: node,
        linearGradient: linearGradient,
        radialGradient: radialGradient,
        setOperator: setOperator,
        OPERATOR_ADD: OPERATOR_ADD,
        OPERATOR_OVER: OPERATOR_OVER,
    };
})();
