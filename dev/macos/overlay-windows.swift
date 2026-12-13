// Window-list probe for the multi-display smoke test (not part of the app).
//
// Lists the windows of one process, or the attached displays, from the Window Server's point of
// view. It needs no screen-recording permission: bounds, layer and owner PID are public metadata.
//
//   swiftc -O dev/macos/overlay-windows.swift -o /tmp/overlay-windows
//   overlay-windows --displays            # one line per attached display (bounds= and the part
//                                          # clear of the menu bar and the Dock: visible=)
//   overlay-windows <pid>                 # one line per window of that process + count
//
// Bounds are printed as x,y,w,h in global top-left coordinates (same as CGDisplayBounds).

import Cocoa

func describe(_ rect: CGRect) -> String {
    "\(Int(rect.minX)),\(Int(rect.minY)),\(Int(rect.width)),\(Int(rect.height))"
}

let arguments = CommandLine.arguments

if arguments.contains("--displays") {
    for screen in NSScreen.screens {
        let number = (screen.deviceDescription[NSDeviceDescriptionKey("NSScreenNumber")] as? NSNumber)?.uint32Value ?? 0
        let width = Int(screen.frame.width * screen.backingScaleFactor)
        let height = Int(screen.frame.height * screen.backingScaleFactor)
        // Where the Dock is showing, from the strip it keeps out of the visible area (> 20 pt).
        let visible = screen.visibleFrame
        let bottom = visible.minY - screen.frame.minY
        let side = max(visible.minX - screen.frame.minX, screen.frame.maxX - visible.maxX)
        let dockStrip = bottom > 20 ? "bottom" : (side > 20 ? "side" : "none")
        let clear = NSRect(x: visible.minX, y: (NSScreen.screens.first?.frame.maxY ?? 0) - visible.maxY,
                           width: visible.width, height: visible.height)
        print("display id=\(number) name=\(screen.localizedName) main=\(number == CGMainDisplayID()) "
            + "points=\(Int(screen.frame.width))x\(Int(screen.frame.height)) pixels=\(width)x\(height) "
            + "scale=\(screen.backingScaleFactor) maxFPS=\(screen.maximumFramesPerSecond) bounds=\(describe(CGDisplayBounds(number))) "
            + "visible=\(describe(clear)) dockStrip=\(dockStrip)")
    }
    exit(0)
}

guard arguments.count == 2, let pid = Int32(arguments[1]), pid > 0 else {
    print("usage: overlay-windows --displays | <pid>")
    exit(2)
}

guard kill(pid, 0) == 0 else {
    print("error: no process with pid \(pid)")
    exit(1)
}

let windows = CGWindowListCopyWindowInfo([.optionAll], kCGNullWindowID) as? [[String: Any]] ?? []
var count = 0
for window in windows {
    guard (window[kCGWindowOwnerPID as String] as? NSNumber)?.int32Value == pid,
          let rawBounds = window[kCGWindowBounds as String] as? NSDictionary,
          let bounds = CGRect(dictionaryRepresentation: rawBounds as CFDictionary) else { continue }
    count += 1
    let layer = (window[kCGWindowLayer as String] as? NSNumber)?.intValue ?? 0
    let onscreen = (window[kCGWindowIsOnscreen as String] as? NSNumber)?.boolValue ?? false
    let alpha = (window[kCGWindowAlpha as String] as? NSNumber)?.floatValue ?? 1
    let number = (window[kCGWindowNumber as String] as? NSNumber)?.intValue ?? 0
    print("window number=\(number) layer=\(layer) onscreen=\(onscreen) alpha=\(alpha) bounds=\(describe(bounds))")
}
print("count=\(count)")
