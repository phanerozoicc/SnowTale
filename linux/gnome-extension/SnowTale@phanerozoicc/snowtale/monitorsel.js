// SnowTale — monitor selection (pure logic, no GNOME imports). Testable with plain `gjs`.
//
// The persisted setting "monitors" is one of:
//   'all'                every monitor (default)
//   ''                   no monitor at all (snow is off everywhere)
//   'DP-1,HDMI-1'        an explicit list of connector names
//
// Monitors are identified by their connector name (eDP-1, DP-1, HDMI-A-1, ...), because
// the index of a monitor changes with the layout while the connector normally does not.
// If none of the listed connectors is currently connected (e.g. the list was made on a
// docking station that is unplugged), the selection falls back to all monitors so the
// snow never silently disappears.

var MonitorSel = (function () {
    'use strict';

    var ALL = 'all';

    /** Split a persisted value into connector names ('all' and '' both give an empty list). */
    function parse(value) {
        if (typeof value !== 'string' || value === ALL)
            return [];
        var out = [];
        var parts = value.split(',');
        for (var i = 0; i < parts.length; i++) {
            var part = parts[i].trim();
            if (part && part !== ALL && out.indexOf(part) < 0)
                out.push(part);
        }
        return out;
    }

    /** Build the persisted value from a list of connector names. */
    function fromList(list, connectors) {
        var names = [];
        for (var i = 0; i < list.length; i++) {
            if (list[i] && names.indexOf(list[i]) < 0)
                names.push(list[i]);
        }
        if (names.length === 0)
            return '';
        if (connectors && connectors.length > 0 && isCovering(names, connectors))
            return ALL;
        return names.join(',');
    }

    function isCovering(names, connectors) {
        for (var i = 0; i < connectors.length; i++) {
            if (names.indexOf(connectors[i]) < 0)
                return false;
        }
        return true;
    }

    /**
     * Effective selection: one boolean per entry of `connectors` (true = show snow there).
     * `connectors` are the names of the currently connected monitors, in index order.
     */
    function resolve(value, connectors) {
        return resolveByIndex(value, connectors.length, function (name) {
            return connectors.indexOf(name);
        });
    }

    /**
     * The same by monitor index: one boolean for each of `count` monitors.
     * `indexOf(name)` gives the index of the connected monitor with that connector name, or -1.
     */
    function resolveByIndex(value, count, indexOf) {
        var out = [];
        var names = parse(value);
        var anyMatch = false;
        var i;
        for (i = 0; i < count; i++)
            out.push(value === ALL);
        if (value === ALL)
            return out;
        for (i = 0; i < names.length; i++) {
            var at = indexOf(names[i]);
            if (at >= 0 && at < count) {
                out[at] = true;
                anyMatch = true;
            }
        }
        // Stale list: nothing matches the connected monitors -> fall back to all.
        if (names.length > 0 && !anyMatch) {
            for (i = 0; i < count; i++)
                out[i] = true;
        }
        return out;
    }

    /**
     * Connector names in monitor index order from the "logical monitors" part of the reply of
     * org.gnome.Mutter.DisplayConfig.GetCurrentState (already unpacked to plain JavaScript):
     * [[x, y, scale, transform, primary, [[connector, vendor, product, serial], ...], props], ...]
     * Entries are null when a monitor has no readable connector.
     */
    function connectorsFromDisplayState(logicalMonitors, count) {
        var out = [];
        var i;
        if (!Array.isArray(logicalMonitors))
            return null;
        for (i = 0; i < count; i++) {
            var specs = logicalMonitors[i] && logicalMonitors[i][5];
            var spec = Array.isArray(specs) && specs.length ? specs[0] : null;
            var name = Array.isArray(spec) ? spec[0] : null;
            out.push(typeof name === 'string' && name ? name : null);
        }
        return out;
    }

    /** New persisted value after the user toggles the monitor with the given connector. */
    function toggle(value, connector, connectors) {
        var current = resolve(value, connectors);
        var selected = [];
        for (var i = 0; i < connectors.length; i++) {
            if (current[i])
                selected.push(connectors[i]);
        }
        var at = selected.indexOf(connector);
        if (at >= 0)
            selected.splice(at, 1);
        else
            selected.push(connector);
        return fromList(selected, connectors);
    }

    function selectAll() {
        return ALL;
    }

    function selectNone() {
        return '';
    }

    return {
        ALL: ALL,
        parse: parse,
        fromList: fromList,
        resolve: resolve,
        resolveByIndex: resolveByIndex,
        connectorsFromDisplayState: connectorsFromDisplayState,
        toggle: toggle,
        selectAll: selectAll,
        selectNone: selectNone,
    };
})();
