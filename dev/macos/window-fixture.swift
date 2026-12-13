// Invisible windows for the window-occlusion test (not part of the app).
//
//   swiftc -O dev/macos/window-fixture.swift -o /tmp/window-fixture
//   window-fixture <command-file>
//
// Carries out each new last non-empty line of <command-file>, the rule the app follows for
// SNOWTALE_TEST_COMMAND_FILE:
//
//   add=<name>:<x>,<y>,<w>,<h>[,:<level>]   a window with this frame, in global top-left points
//   move=<name>:<x>,<y>
//   front=<name>                          to the front again, above every window made before it
//   close=<name>
//   quit
//
// The windows draw nothing and ignore the mouse, so the desktop looks the same and no click is
// swallowed. The Window Server lists them like any window of a regular application — bounds, layer,
// owner — which is all the snow decides by. None of them ever becomes key and the process never
// activates, so the app in front stays in front. Its only visible trace is its Dock icon.

import Cocoa

final class ClearView: NSView {
    override func draw(_ dirtyRect: NSRect) {
        // Commit a fully transparent backing store, so the window counts as drawn.
        NSColor.clear.setFill()
        dirtyRect.fill()
    }
}

final class Fixture: NSObject, NSApplicationDelegate {
    private var windows: [String: NSWindow] = [:]
    private var timer: Timer?
    private var lastCommand = ""

    func run(_ commandFile: String) {
        let timer = Timer(timeInterval: 0.2, repeats: true) { [weak self] _ in self?.poll(commandFile) }
        RunLoop.main.add(timer, forMode: .common)
        self.timer = timer
        withExtendedLifetime(self) { NSApp.run() }
    }

    private func poll(_ commandFile: String) {
        guard let text = try? String(contentsOfFile: commandFile, encoding: .utf8),
              let command = text.split(whereSeparator: \.isNewline).map({ $0.trimmingCharacters(in: .whitespaces) }).last,
              !command.isEmpty, command != lastCommand else { return }
        lastCommand = command
        print("fixture: \(command)")
        fflush(stdout)
        let parts = command.split(separator: "=", maxSplits: 1).map { $0.trimmingCharacters(in: .whitespaces) }
        guard parts.count == 2 else { return }
        let target = parts[1].split(separator: ":").map { $0.trimmingCharacters(in: .whitespaces) }
        switch (parts[0], target.count) {
        case ("quit", 0):
            for window in windows.values { window.orderOut(nil) }
            exit(0)
        case ("close", 1):
            close(String(target[0]))
        case ("front", 1):
            windows[String(target[0])]?.orderFrontRegardless()
        case ("add", 2...3):
            let numbers = target[1].split(separator: ",").compactMap { Double($0) }
            guard numbers.count == 4 else { return }
            add(String(target[0]), rect: CGRect(x: numbers[0], y: numbers[1], width: numbers[2], height: numbers[3]),
                level: target.count == 3 ? Int(target[2]) ?? 0 : 0)
        case ("move", 2):
            let numbers = target[1].split(separator: ",").compactMap { Double($0) }
            guard numbers.count == 2, let window = windows[String(target[0])] else { return }
            setFrame(window, x: numbers[0], y: numbers[1], width: window.frame.width, height: window.frame.height)
        default:
            break
        }
    }

    private func add(_ name: String, rect: CGRect, level: Int) {
        close(name)
        let window = NSWindow(contentRect: .zero, styleMask: .borderless, backing: .buffered, defer: false)
        window.isReleasedWhenClosed = false
        window.isOpaque = false
        window.backgroundColor = .clear
        window.hasShadow = false
        window.ignoresMouseEvents = true
        window.level = NSWindow.Level(rawValue: level)
        window.contentView = ClearView()
        setFrame(window, x: rect.minX, y: rect.minY, width: rect.width, height: rect.height)
        window.orderFrontRegardless()
        windows[name] = window
        print("fixture: \(name) on screen at \(window.frame) level \(level)")
        fflush(stdout)
    }

    private func close(_ name: String) {
        if let window = windows.removeValue(forKey: name) {
            window.orderOut(nil)
            print("fixture: \(name) closed")
            fflush(stdout)
        }
    }

    // The command gives global top-left points, the coordinates of CGWindowListCopyWindowInfo.
    private func setFrame(_ window: NSWindow, x: CGFloat, y: CGFloat, width: CGFloat, height: CGFloat) {
        let base = NSScreen.screens.first?.frame.height ?? 0
        window.setFrame(NSRect(x: x, y: base - y - height, width: width, height: height), display: true)
    }
}

let app = NSApplication.shared
// Only windows of regular applications get snow and garlands.
app.setActivationPolicy(.regular)
let fixture = Fixture()
app.delegate = fixture
guard CommandLine.arguments.count == 2 else {
    FileHandle.standardError.write(Data("usage: window-fixture <command-file>\n".utf8))
    exit(2)
}
fixture.run(CommandLine.arguments[1])
