import Cocoa

MainActor.assumeIsolated {
    // Smoke-test overrides, before anything reads a setting.
    Persisted.applyTestOverrides()
    Persisted.loadCrew()
    let app = NSApplication.shared

    // Developer check: `WinterIsComing --render-settings-png <file>` writes the settings panel to a
    // PNG and quits — no lock, no status item, no overlay, no window on screen.
    let arguments = CommandLine.arguments
    if let index = arguments.firstIndex(of: "--render-settings-png"), index + 1 < arguments.count {
        AppDelegate().renderSettingsPNG(to: URL(fileURLWithPath: arguments[index + 1]))
        exit(0)
    }

    // Single-instance guard: launching the app again (e.g. double-clicking WinterIsComing.app
    // while it already snows) must not spawn a second overlay. SNOWTALE_LOCK_PATH lets a freshly
    // built copy run next to the installed app (developer smoke tests).
    let lockFD = open(LaunchOptions.lockPath, O_CREAT | O_RDWR, 0o644)
    if lockFD >= 0 && flock(lockFD, LOCK_EX | LOCK_NB) != 0 {
        print("❄︎ 冬雪已经在飘了 — 请查看菜单栏的 ❄︎ 图标。")
        exit(0)
    }

    let delegate = AppDelegate()
    app.delegate = delegate
    app.setActivationPolicy(.accessory)   // no Dock icon
    app.run()
}
