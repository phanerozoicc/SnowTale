import AppKit
import CoreGraphics
import QuartzCore
import SpriteKit

// MARK: - Development diagnostics and test switches

/// Opt-in stderr logging used by the smoke tests in `dev/macos/`; silent in normal runs.
/// Enable with `SNOWTALE_DEBUG=1`.
enum DebugLog {
    private static let enabled = ProcessInfo.processInfo.environment["SNOWTALE_DEBUG"] == "1"

    static func log(_ message: @autoclosure () -> String) {
        guard enabled else { return }
        let uptime = String(format: "%.2f", ProcessInfo.processInfo.systemUptime)
        try? FileHandle.standardError.write(contentsOf: Data("[wic +\(uptime)s] \(message())\n".utf8))
    }
}

/// Environment switches for development and smoke tests. None of them changes a normal launch.
enum LaunchOptions {
    private static var env: [String: String] { ProcessInfo.processInfo.environment }

    /// Single-instance lock file. `SNOWTALE_LOCK_PATH` lets a freshly built test binary run
    /// next to the installed app (which owns the default lock).
    static var lockPath: String {
        env["SNOWTALE_LOCK_PATH"] ?? "/tmp/winter-is-coming.\(getuid()).lock"
    }

    /// `SNOWTALE_TEST_SELECT="id1,id2"`: start with this display selection instead of the saved one.
    static var testDisplaySelection: [CGDirectDisplayID]? {
        guard let raw = env["SNOWTALE_TEST_SELECT"], !raw.isEmpty else { return nil }
        let ids = raw.split(separator: ",").compactMap { UInt32($0.trimmingCharacters(in: .whitespaces)) }
        return ids.isEmpty ? nil : ids
    }

    /// `SNOWTALE_TEST_SOUND=1`: start with sound effects switched on, for this run only.
    static var testSoundEnabled: Bool { env["SNOWTALE_TEST_SOUND"] == "1" }

    /// `SNOWTALE_TEST_NO_INTERACT=1`: overlays never take mouse events, so a test run that sits on
    /// top of somebody's desktop cannot swallow their clicks.
    static var testNoInteraction: Bool { env["SNOWTALE_TEST_NO_INTERACT"] == "1" }

    /// `SNOWTALE_TEST_FAST_MIGRATE=1`: buddy parachute visits come 4–7 s apart instead of
    /// 45–200 s, so the smoke test can actually watch one happen. Never used in normal runs.
    static var testFastMigration: Bool { env["SNOWTALE_TEST_FAST_MIGRATE"] == "1" }

    /// `SNOWTALE_TEST_NO_STATUS_ITEM=1`: a test run puts no ❄︎ in the menu bar. A status item of a
    /// short-lived test copy would sit next to the installed app's own and take the clicks meant
    /// for its neighbours; the smoke tests drive the copy through `SNOWTALE_TEST_COMMAND_FILE`.
    static var testNoStatusItem: Bool { env["SNOWTALE_TEST_NO_STATUS_ITEM"] == "1" }

    /// `SNOWTALE_TEST_INVISIBLE=1`: the overlays are fully transparent, so a test run that checks
    /// what the scenes would draw (`dump=`, `snapshot=`) draws nothing on somebody's desktop.
    static var testInvisible: Bool { env["SNOWTALE_TEST_INVISIBLE"] == "1" }

    /// `SNOWTALE_TEST_SNAPSHOT=<dir>`: that many seconds after launch (`SNOWTALE_TEST_SNAPSHOT_DELAY`,
    /// a list such as "6,25"; default 8) every overlay writes what it renders — its scene, without
    /// the desktop under it — to `<dir>/scene-<seconds>s-<display id>.png`. It shows a smoke test what
    /// the displays show without the screen-recording permission `screencapture` needs.
    static var testSnapshotDirectory: String? {
        guard let raw = env["SNOWTALE_TEST_SNAPSHOT"], !raw.isEmpty else { return nil }
        return (raw as NSString).expandingTildeInPath
    }

    static var testSnapshotDelays: [TimeInterval] {
        let raw = env["SNOWTALE_TEST_SNAPSHOT_DELAY"] ?? "8"
        let list = raw.split(separator: ",").compactMap { seconds(String($0).trimmingCharacters(in: .whitespaces)) }
        return list.isEmpty ? [8] : list.sorted()
    }

    /// `SNOWTALE_TEST_FORCE_SANTA=<seconds>` / `SNOWTALE_TEST_FORCE_DEER=<seconds>`: start a Santa
    /// (chime) or deer-only (bells) flyby that many seconds after launch instead of waiting for the timer.
    static var testSantaDelay: TimeInterval? { seconds(env["SNOWTALE_TEST_FORCE_SANTA"]) }
    static var testDeerDelay: TimeInterval? { seconds(env["SNOWTALE_TEST_FORCE_DEER"]) }

    /// `SNOWTALE_TEST_MUTE=1`: sound effects run through a silent mixer and music through a silent
    /// player, so a smoke test proves the sound gate without making noise on somebody's desk.
    static var testMuted: Bool { env["SNOWTALE_TEST_MUTE"] == "1" }

    /// `SNOWTALE_TEST_COMMAND_FILE=<path>`: lets a smoke test drive the running app through a file
    /// instead of clicking its UI (which would need the user's mouse). See `TestCommand`.
    static var testCommandFile: String? { env["SNOWTALE_TEST_COMMAND_FILE"] }

    /// True whenever any `SNOWTALE_TEST_*` switch is set: such a run must not leave anything behind.
    static var isTestRun: Bool { env.keys.contains { $0.hasPrefix("SNOWTALE_TEST_") } }

    private static func seconds(_ raw: String?) -> TimeInterval? {
        guard let raw, let value = TimeInterval(raw), value >= 0 else { return nil }
        return value
    }
}

/// Settings that survive a relaunch. Everything else in `Cfg` keeps its upstream per-launch defaults.
@MainActor
enum Persisted {
    /// "🔔 音效" — synthesized Santa chime and reindeer bells. Off until the user opts in.
    static let soundEffectsKey = "wic_sound_effects_enabled"
    /// `[Int]` of `CGDirectDisplayID`s that should get snow; missing or unmatched = every display.
    static let selectedDisplayIDsKey = "wic_selected_display_ids"
    /// "🪂 自动串门" and its pace (0 少 / 1 中 / 2 多). On and "中" until the user picks otherwise.
    static let buddyVisitingKey = "wic_buddy_visiting_enabled"
    static let buddyVisitFrequencyKey = "wic_buddy_visit_frequency"
    /// The crew: its switch and how many of each kind there are on the whole computer.
    static let dockBuddyEnabledKey = "wic_dock_buddy_enabled"
    static let buddyCountsKey = "wic_buddy_counts"

    private static let defaults: UserDefaults = .standard
    /// Where a test run keeps its settings instead of the user's preferences (see `write`).
    private static var testOverrides: [String: Any] = [:]

    /// False whenever the key is missing: no sound until the user switches it on.
    static var soundEffectsEnabled: Bool {
        get { (read(soundEffectsKey) as? Bool) ?? false }
        set { write(newValue, to: soundEffectsKey) }
    }

    static func selectedDisplayIDs() -> [CGDirectDisplayID] {
        (read(selectedDisplayIDsKey) as? [Int] ?? []).compactMap { $0 >= 0 ? CGDirectDisplayID($0) : nil }
    }

    static func setSelectedDisplayIDs(_ ids: [CGDirectDisplayID]) {
        write(ids.map(Int.init), to: selectedDisplayIDsKey)
    }

    static var buddyVisitingEnabled: Bool {
        get { (read(buddyVisitingKey) as? Bool) ?? true }
        set { write(newValue, to: buddyVisitingKey) }
    }

    /// Anything but 0, 1 or 2 counts as "中".
    static var buddyVisitFrequency: Int {
        get {
            let saved = (read(buddyVisitFrequencyKey) as? Int) ?? 1
            return (0...2).contains(saved) ? saved : 1
        }
        set { write(newValue, to: buddyVisitFrequencyKey) }
    }

    static var dockBuddyEnabled: Bool {
        get { (read(dockBuddyEnabledKey) as? Bool) ?? true }
        set { write(newValue, to: dockBuddyEnabledKey) }
    }

    /// Six counts of 0...3. Anything else that was saved counts as never set: the default crew.
    static var buddyCounts: [Int] {
        get {
            guard let saved = read(buddyCountsKey) as? [Int], saved.count == 6 else { return [1, 1, 1, 1, 1, 1] }
            return saved.map { max(0, min(3, $0)) }
        }
        set { write(newValue, to: buddyCountsKey) }
    }

    /// The crew as it was left, read once at launch (main.swift, right after `applyTestOverrides()`).
    static func loadCrew() {
        Cfg.dockBuddyEnabled = dockBuddyEnabled
        Cfg.buddyCounts = buddyCounts
        Cfg.buddyVisitingEnabled = buddyVisitingEnabled
        Cfg.buddyVisitFrequency = buddyVisitFrequency
    }

    /// Applies the `SNOWTALE_TEST_*` overrides for this process only.
    static func applyTestOverrides() {
        if LaunchOptions.testSoundEnabled { testOverrides[soundEffectsKey] = true }
        if let ids = LaunchOptions.testDisplaySelection { testOverrides[selectedDisplayIDsKey] = ids.map(Int.init) }
        if LaunchOptions.isTestRun {
            // The crew and 自动串门 as a fresh install has them, whatever this Mac's own settings are.
            testOverrides[dockBuddyEnabledKey] = true
            testOverrides[buddyCountsKey] = [1, 1, 1, 1, 1, 1]
            testOverrides[buddyVisitingKey] = true
            testOverrides[buddyVisitFrequencyKey] = 1
        }
        if !testOverrides.isEmpty {
            DebugLog.log("test overrides active: \(testOverrides.keys.sorted().joined(separator: ", "))")
        }
    }

    private static func read(_ key: String) -> Any? {
        testOverrides[key] ?? defaults.object(forKey: key)
    }

    /// A test run keeps its settings in memory, so it never writes to the user's preferences.
    private static func write(_ value: Any?, to key: String) {
        guard !LaunchOptions.isTestRun else {
            testOverrides[key] = value
            return
        }
        defaults.set(value, forKey: key)
    }
}

/// Commands a smoke test can send to a running copy through `SNOWTALE_TEST_COMMAND_FILE`: the last
/// non-empty line of the file is carried out whenever the file changes.
enum TestCommand: Equatable {
    /// `select=<id,id>`: exactly these displays get snow.
    case select([CGDirectDisplayID])
    /// `toggle=<id>`: check or uncheck one display, like the card's switch does.
    case toggle(CGDirectDisplayID)
    /// `rebuild`: act as if the screen parameters had changed.
    case rebuild
    /// `pause` / `resume`: ⏸ 暂停.
    case pause, resume
    /// `santa` / `deer`: 🎅 圣诞老人驾临 / 🦌 放飞.
    case santa, deer
    /// `sweep`: 🚜 立即铲雪.
    case sweep
    /// `sound=on` / `sound=off`: 🔔 音效.
    case sound(Bool)
    /// `aurora`: 🎄 圣诞屏保.
    /// `jingle=on` / `jingle=off`: 🔔 铃 (bells on deer-only flights).
    case jingle(Bool)
    case aurora
    /// `dump=<path>`: write what each scene sees — the windows, what lies in front of them, their
    /// snow and garlands — to `<path>.<display id>`, for the window-occlusion test.
    case dump(String)
    /// `snapshot=<directory>`: pictures of what each scene renders, as at launch, named after the
    /// directory: `<directory>/<name>-<display id>.png`.
    case snapshot(String)
    /// `visit`: one random strolling ground buddy parachutes onto another display, right now —
    /// what the timer would do, so nothing happens while 自动串门 is off. Only the smoke tests
    /// send this.
    case visit
    /// `autovisit=on` / `autovisit=off`: the 🪂 自动串门 pills, as one switch.
    case autoVisit(Bool)
    /// `crew=<kind>:<count>[,<kind>:<count>]`: how many of each kind (0小狗 … 5小精灵) there are
    /// on the whole computer, set exactly as the chips set it; the crew is then put where it belongs.
    case crew([Int: Int])

    init?(line: String) {
        let parts = line.split(separator: "=", maxSplits: 1).map { $0.trimmingCharacters(in: .whitespaces) }
        let word = parts.first?.lowercased()
        let argument = parts.count > 1 ? parts[1] : nil
        switch (word, argument) {
        case ("dump", let path?): guard !path.isEmpty else { return nil }; self = .dump(path)
        case ("snapshot", let path?): guard !path.isEmpty else { return nil }; self = .snapshot(path)
        case ("visit", nil): self = .visit
        case ("autovisit", "on"): self = .autoVisit(true)
        case ("autovisit", "off"): self = .autoVisit(false)
        case ("crew", let arg?):
            var changes: [Int: Int] = [:]
            for pair in arg.split(separator: ",") {
                let parts = pair.split(separator: ":").compactMap { Int($0.trimmingCharacters(in: .whitespaces)) }
                guard parts.count == 2, (0..<6).contains(parts[0]), (0...3).contains(parts[1]) else { return nil }
                changes[parts[0]] = parts[1]
            }
            guard !changes.isEmpty else { return nil }
            self = .crew(changes)
        case ("select", let arg?): self = .select(arg.split(separator: ",").compactMap { UInt32($0) })
        case ("toggle", let arg?): guard let id = UInt32(arg) else { return nil }; self = .toggle(id)
        case ("rebuild", nil): self = .rebuild
        case ("pause", nil): self = .pause
        case ("resume", nil): self = .resume
        case ("santa", nil): self = .santa
        case ("deer", nil): self = .deer
        case ("sweep", nil): self = .sweep
        case ("sound", "on"): self = .sound(true)
        case ("sound", "off"): self = .sound(false)
        case ("aurora", nil): self = .aurora
        case ("jingle", "on"): self = .jingle(true)
        case ("jingle", "off"): self = .jingle(false)
        default: return nil
        }
    }
}

/// Watches the `SNOWTALE_TEST_COMMAND_FILE` and reports each new command once. Inactive unless the
/// variable is set, so a normal launch has no timer for this at all.
@MainActor
final class TestCommandListener {
    private let path: String
    private let handler: (TestCommand) -> Void
    private var timer: Timer?
    private var lastStamp = ""

    init?(handler: @escaping (TestCommand) -> Void) {
        guard let path = LaunchOptions.testCommandFile else { return nil }
        self.path = path
        self.handler = handler
        let timer = Timer(timeInterval: 0.4, repeats: true) { [weak self] _ in
            Task { @MainActor [weak self] in self?.poll() }
        }
        RunLoop.main.add(timer, forMode: .common)
        self.timer = timer
        DebugLog.log("test command file: \(path)")
    }

    deinit {
        timer?.invalidate()
    }

    func stop() {
        timer?.invalidate()
        timer = nil
    }

    private func poll() {
        guard let attrs = try? FileManager.default.attributesOfItem(atPath: path),
              let text = try? String(contentsOfFile: path, encoding: .utf8) else { return }
        let stamp = "\(attrs[.modificationDate] as? Date ?? .distantPast) \(text.hashValue)"
        guard stamp != lastStamp else { return }
        lastStamp = stamp
        guard let line = text.split(whereSeparator: \.isNewline).last, let command = TestCommand(line: String(line)) else { return }
        DebugLog.log("test command: \(line)")
        handler(command)
    }
}

// MARK: - Displays and coordinates

/// One attached display, and the single place that converts between the three coordinate spaces in play:
/// scene-local (origin = bottom-left of THIS display — all SnowScene math), global AppKit
/// (origin = bottom-left of the main display — NSEvent.mouseLocation, window frames) and global
/// Core Graphics (origin = TOP-left of the main display — CGWindowList bounds, CoreDockGetRect).
struct DisplayInfo: Equatable, CustomStringConvertible {
    let id: CGDirectDisplayID
    let name: String
    /// Global AppKit coordinates.
    let frame: CGRect
    /// `frame` minus the menu bar and the Dock.
    let visibleFrame: CGRect
    let backingScaleFactor: CGFloat
    let isMain: Bool

    @MainActor
    static func current() -> [DisplayInfo] {
        let screens = NSScreen.screens
        return screens.compactMap { DisplayInfo(screen: $0, isMain: $0 === screens.first) }
    }

    @MainActor
    init(screen: NSScreen, isMain: Bool) {
        // A screen always carries its CGDirectDisplayID; 0 (which is no display) if a future macOS drops it.
        let number = screen.deviceDescription[NSDeviceDescriptionKey("NSScreenNumber")] as? NSNumber
        id = number?.uint32Value ?? 0
        name = screen.localizedName
        frame = screen.frame
        visibleFrame = screen.visibleFrame
        backingScaleFactor = screen.backingScaleFactor
        self.isMain = isMain
    }

    var description: String {
        "\(name) (id \(id)) frame=\(frame) scale=\(backingScaleFactor)"
    }

    /// Pixels the display is rendered at (points × backing scale).
    var pixelSize: CGSize {
        CGSize(width: (frame.width * backingScaleFactor).rounded(),
               height: (frame.height * backingScaleFactor).rounded())
    }

    var displayName: String { isMain ? "\(name)（主显示器）" : name }

    var pixelSizeLabel: String { "\(Int(pixelSize.width)) × \(Int(pixelSize.height)) 像素" }

    /// The Dock keeps a strip of this display's visible area free (at the bottom, its usual place).
    /// That tells where the Dock is without its exact frame, which needs the Accessibility
    /// permission. An auto-hidden Dock leaves no trace.
    var hasDockAtItsBottom: Bool { visibleFrame.minY - frame.minY > 20 }

    /// Same for a Dock parked at the left or right edge.
    var hasDockAtItsSide: Bool {
        max(visibleFrame.minX - frame.minX, frame.maxX - visibleFrame.maxX) > 20
    }

    // MARK: coordinate conversion

    /// The main display starts at (0, 0) in both global spaces, with y up in AppKit and y down in
    /// Core Graphics — so this height is the flip distance between the two.
    private static var mainDisplayHeight: CGFloat { CGDisplayBounds(CGMainDisplayID()).height }

    /// Global AppKit point → scene-local point.
    func localPoint(fromGlobal p: CGPoint) -> CGPoint {
        CGPoint(x: p.x - frame.minX, y: p.y - frame.minY)
    }

    /// Scene-local point → global AppKit point.
    func globalPoint(fromLocal p: CGPoint) -> CGPoint {
        CGPoint(x: p.x + frame.minX, y: p.y + frame.minY)
    }

    /// Global AppKit rect → scene-local rect.
    func localRect(fromGlobal r: CGRect) -> CGRect {
        CGRect(origin: localPoint(fromGlobal: r.origin), size: r.size)
    }

    /// Scene-local rect → global AppKit rect.
    func globalRect(fromLocal r: CGRect) -> CGRect {
        CGRect(origin: globalPoint(fromLocal: r.origin), size: r.size)
    }

    /// Global Core Graphics rect (top-left origin) → global AppKit rect (bottom-left origin).
    static func appKitRect(fromCoreGraphics r: CGRect) -> CGRect {
        CGRect(x: r.minX, y: mainDisplayHeight - r.maxY, width: r.width, height: r.height)
    }

    /// Global Core Graphics rect (top-left origin) → scene-local rect.
    func localRect(fromCoreGraphics r: CGRect) -> CGRect {
        localRect(fromGlobal: Self.appKitRect(fromCoreGraphics: r))
    }

    /// This display's bounds in global Core Graphics coordinates, for intersecting CGWindowList bounds.
    var coreGraphicsBounds: CGRect { CGDisplayBounds(id) }

    /// Area of `r` (global AppKit) that lies on this display.
    func overlap(withGlobal r: CGRect) -> CGFloat {
        let shared = r.intersection(frame)
        return shared.isNull ? 0 : shared.width * shared.height
    }
}

/// Which displays get snow. Persisted as display IDs; the default is every display.
enum DisplaySelection {
    /// The saved selection restricted to attached displays, or every attached display when none of
    /// the saved IDs is attached any more (unplugged, different machine, never saved).
    static func resolve(attached: [DisplayInfo], wanted: [CGDirectDisplayID]) -> [DisplayInfo] {
        let matched = attached.filter { wanted.contains($0.id) }
        return matched.isEmpty ? attached : matched
    }
}

// MARK: - One display's overlay

/// One display's snow: a transparent window, the SpriteKit view and the scene. Every display gets its
/// own so backing scale, fullscreen hiding and the coordinate space stay per display.
@MainActor
final class DisplayOverlay {
    private(set) var display: DisplayInfo
    let window: OverlayWindow
    let view: OverlaySKView
    let scene: SnowScene
    /// Hidden while a fullscreen app is on this display and 「全屏上方下雪」 is off.
    private(set) var isHiddenForFullscreen = false

    /// 60 fps even on ProMotion hardware; battery mode halves it.
    static var targetFrameRate: Int { Cfg.saveBattery ? 30 : 60 }

    init(display: DisplayInfo, coordinator: SnowCoordinator) {
        self.display = display
        window = OverlayWindow(contentRect: display.frame,
                               styleMask: [.borderless, .nonactivatingPanel],
                               backing: .buffered, defer: false)
        window.hidesOnDeactivate = false
        window.becomesKeyOnlyIfNeeded = true
        window.isOpaque = false
        window.backgroundColor = .clear
        window.hasShadow = false
        window.ignoresMouseEvents = true
        window.sharingType = .none
        window.isReleasedWhenClosed = false
        window.level = NSWindow.Level(rawValue: Int(CGWindowLevelForKey(.statusWindow)) + 1)
        window.collectionBehavior = [.canJoinAllSpaces, .stationary, .fullScreenAuxiliary, .ignoresCycle]
        window.alphaValue = LaunchOptions.testInvisible ? 0 : 1

        view = OverlaySKView(frame: NSRect(origin: .zero, size: display.frame.size))
        view.allowsTransparency = true
        view.preferredFramesPerSecond = Self.targetFrameRate
        view.ignoresSiblingOrder = true

        scene = SnowScene(display: display, coordinator: coordinator)
        scene.onFullscreenChange = { [weak coordinator, weak scene] isFullscreen in
            guard let coordinator, let scene else { return }
            coordinator.fullscreenChanged(isFullscreen, on: scene)
        }
        scene.onDockStatusChange = { [weak coordinator] in
            coordinator?.onDockStatusChange?()
        }

        window.contentView = view
        // Presenting runs the scene's first window poll, so a display that already sits under a
        // fullscreen app is known before the window would be shown.
        view.presentScene(scene)
        window.setFrame(display.frame, display: false)
    }

    func applyFrameRate() {
        view.preferredFramesPerSecond = Self.targetFrameRate
    }

    /// Stops the SpriteKit render loop without touching the scene's own pause state.
    func setRenderingPaused(_ paused: Bool) {
        view.isPaused = paused
    }

    func orderFront() {
        window.orderFrontRegardless()
    }

    func orderOut() {
        window.orderOut(nil)
    }

    /// Same display, new geometry (resolution, arrangement): keep the snow that is already there and
    /// move the window. The scene follows the view's new size.
    func move(to display: DisplayInfo) {
        // The garland hangs right under the menu bar, which may have appeared, hidden or changed
        // its height while the display itself kept its size.
        let menuBarInsetBefore = self.display.frame.maxY - self.display.visibleFrame.maxY
        let menuBarInsetAfter = display.frame.maxY - display.visibleFrame.maxY
        self.display = display
        scene.display = display
        window.setFrame(display.frame, display: true)
        // A new size re-lays out the scene (ground, garlands, trees) as a resolution change should.
        let localSize = NSSize(width: display.frame.width, height: display.frame.height)
        if scene.size != localSize {
            scene.size = localSize
        } else if menuBarInsetBefore != menuBarInsetAfter {
            scene.rebuildGarlands()
        }
    }

    func setHiddenForFullscreen(_ hidden: Bool) {
        isHiddenForFullscreen = hidden
    }

    /// Releases the display for good: no window, scene or render loop survives this.
    func tearDown() {
        scene.onFullscreenChange = nil
        scene.onDockStatusChange = nil
        scene.isPaused = true
        view.isPaused = true
        view.presentScene(nil)
        window.orderOut(nil)
        window.close()
    }
}

// MARK: - Timed events

/// What one coordinated reindeer flyby looks like. Built once by the scheduler, handed to every scene.
struct ReindeerFlight {
    let leftToRight: Bool
    let withSanta: Bool
    /// Whether Santa drops presents on this flight (decided once per flight).
    let santaDropsGifts: Bool
    /// 1-based number of this Santa flight; identifies the present wave on every display.
    let santaFlightNumber: Int
}

/// The one clock for everything that used to run on each scene's own update loop but must happen
/// once per app: the shared window-list refresh, the Dock poll and the timed events (sweeps,
/// reindeer, Santa, meteors). Scenes call `tick()` from their `update(_:)`.
@MainActor
final class TimedEventScheduler {
    private weak var coordinator: SnowCoordinator?
    /// Time during which at least one scene was animating; like a scene's own `t`, it does not advance
    /// while the snow is paused, so pausing never makes an event fire the instant the snow resumes.
    private var activeTime: TimeInterval = 0
    private var lastTickAt: TimeInterval = CACurrentMediaTime()
    private var lastCheckAt: TimeInterval = 0
    private var lastSweepAt: TimeInterval = 0
    private var lastFlightAt: TimeInterval = 0
    private var meteorCountdown: CGFloat = 18.0
    private(set) var santaFlightCount = 0

    init() {}

    /// Called by the coordinator once it is fully initialized (it cannot hand out `self` earlier).
    func attach(to coordinator: SnowCoordinator) {
        self.coordinator = coordinator
    }

    /// Called on every frame by whichever scene updates first; the others in the same frame add ~0.
    func tick() {
        let now = CACurrentMediaTime()
        let running = coordinator?.animatingScenes ?? []
        guard !running.isEmpty else {
            lastTickAt = now
            return
        }
        let dt = CGFloat(min(max(now - lastTickAt, 0), 0.2))
        lastTickAt = now
        activeTime += dt

        coordinator?.refreshWindowList()
        coordinator?.advanceDockPoll(by: dt)

        // 偶遇圣诞流星划过夜空 — on every display at once.
        meteorCountdown -= dt
        if meteorCountdown <= 0, !Cfg.saveBattery {
            meteorCountdown = rnd(20, 36)
            let leftToRight = Bool.random()
            DebugLog.log("scheduler: meteor on \(running.count) display(s), leftToRight=\(leftToRight)")
            for scene in running { scene.launchMeteor(leftToRight: leftToRight) }
        }

        // The once-a-second checks, as before.
        guard activeTime - lastCheckAt >= 1.0 else { return }
        lastCheckAt = activeTime
        let live = running.filter { !$0.hasFullscreenApp }
        guard !live.isEmpty, !live.contains(where: { $0.cleanupActive }) else { return }

        if Cfg.autoClear,
           live.contains(where: { $0.groundFullness() >= Cfg.cleanupThreshold }) || activeTime - lastSweepAt >= Cfg.sweepInterval {
            sweep(force: false, on: live)
        }
        if activeTime - lastFlightAt >= Cfg.reindeerInterval,
           !live.contains(where: { $0.reindeer != nil }) {
            fly(santa: Cfg.santaWithReindeer, forced: false, on: live, reason: "interval reached")
        }
    }

    /// 铲雪: the plow sets out on every display together.
    func sweep(force: Bool, on targets: [SnowScene]? = nil) {
        let scenes = targets ?? coordinator?.scenes.filter { !$0.isPaused } ?? []
        guard !scenes.isEmpty else { return }
        lastSweepAt = activeTime
        DebugLog.log("scheduler: snowplow sweep (force=\(force)) on \(scenes.count) display(s)")
        for scene in scenes { scene.startCleanup(force: force) }
    }

    /// 驯鹿 / 圣诞老人. `santa` nil follows the user's "定时附带圣诞老人" setting; a forced flight
    /// replaces one that is already crossing the sky. Returns whether anything took off.
    @discardableResult
    func fly(santa forcedSanta: Bool? = nil, forced: Bool, on targets: [SnowScene]? = nil, reason: String) -> Bool {
        let scenes = targets ?? coordinator?.scenes.filter { !$0.isPaused } ?? []
        guard !scenes.isEmpty else { return false }
        let withSanta = forcedSanta ?? Cfg.santaWithReindeer

        var flight = ReindeerFlight(leftToRight: Bool.random(), withSanta: withSanta,
                                    santaDropsGifts: false, santaFlightNumber: santaFlightCount)
        if withSanta {
            santaFlightCount += 1
            // 前五次登场掉礼概率较高，之后平滑递减并无限趋近于 50%
            let dropChance = 0.50 + 0.48 * pow(0.74, Double(santaFlightCount - 1))
            flight = ReindeerFlight(leftToRight: flight.leftToRight, withSanta: true,
                                    santaDropsGifts: Double.random(in: 0..<1) < dropChance,
                                    santaFlightNumber: santaFlightCount)
        }
        var launched = 0
        for scene in scenes where scene.startReindeer(flight, forced: forced) { launched += 1 }
        guard launched > 0 else { return false }
        lastFlightAt = activeTime

        // One flight, one sound. `Jingle` itself checks the 🔔 音效 switch, so nothing plays unless
        // the user opted in.
        if withSanta {
            Jingle.shared.playSantaArrival()
        } else if Cfg.jingle {
            Jingle.shared.play()
        }
        DebugLog.log("scheduler: \(withSanta ? "Santa + reindeer" : "reindeer") flight #\(santaFlightCount) \(reason), leftToRight=\(flight.leftToRight), santaDropsGifts=\(flight.santaDropsGifts), launched on \(launched) display(s)")
        return true
    }
}

// MARK: - Per-display overlays + the services that must exist once per process

/// Owns one `DisplayOverlay` per selected display and the things that must not be duplicated when
/// several scenes run: the window-list snapshot, the Dock observation and the scheduler for timed events.
@MainActor
final class SnowCoordinator {
    /// In `NSScreen.screens` order (main display first).
    private(set) var overlays: [DisplayOverlay] = []
    /// The one Dock observer; every scene used to own one.
    let dockTracker = DockTracker()
    let events: TimedEventScheduler
    /// 「全屏上方下雪」 switched off: fullscreen apps get their display to themselves.
    var hidesOverFullscreen: () -> Bool = { !Cfg.showOverFullscreen }
    /// A display entered (`true`) or left fullscreen-mode hiding.
    var onFullscreenChange: ((DisplayOverlay, Bool) -> Void)?
    var onDockStatusChange: (() -> Void)?
    /// The set of overlays was rebuilt (launch, selection change, screen parameters changed).
    var onOverlaysChanged: (() -> Void)?

    private var selectedIDs: [CGDirectDisplayID]
    private(set) var isStopped = false
    private var suspended = false
    private var stopGeneration = 0
    private var rebuildWorkItem: DispatchWorkItem?
    private var fullscreenMonitor: Timer?
    private var dockPollAccumulator: CGFloat = 0
    private var loggedDockHostID: CGDirectDisplayID?
    private var loggedDockHost = false
    private var windowList: [[String: Any]] = []
    /// Bumped whenever `windowList` is replaced: a scene re-reads it whenever the number changed.
    private(set) var windowListGeneration = 0
    private var windowListTakenAt: CFTimeInterval?

    init() {
        // Read after `Persisted.applyTestOverrides()`, which main.swift runs before the delegate exists.
        selectedIDs = Persisted.selectedDisplayIDs()
        let scheduler = TimedEventScheduler()
        events = scheduler
        scheduler.attach(to: self)
        DebugLog.log("selection: saved display ids \(selectedIDs.map(Int.init))")
    }

    // MARK: overlays

    var scenes: [SnowScene] { overlays.map(\.scene) }

    /// The scenes whose render loop is running — not paused with ⏸, not asleep and not hidden for a
    /// fullscreen app. Timed events only happen while at least one of them is animating.
    var animatingScenes: [SnowScene] { scenes.filter { !$0.isPaused && $0.view?.isPaused == false } }

    /// The scene on the display that shows the Dock; Dock-related settings are read from it.
    var dockScene: SnowScene? { scenes.first { $0.hostsDock } ?? scenes.first }

    // MARK: buddy migration between displays

    /// Two displays are walkable neighbours when their vertical edges touch (within 3 pt, the
    /// tolerance display arrangements round to) and their y spans overlap by at least 80 pt —
    /// enough room for a buddy to stroll across without ever leaving the desktop.
    struct DisplayNeighbor {
        let scene: SnowScene
        /// Global AppKit y range shared by the two displays, used to place the arriving buddy.
        let overlapMinY: CGFloat
        let overlapMaxY: CGFloat
    }

    /// The display on `scene`'s left or right that a buddy reaching that edge would step onto,
    /// or nil when nothing borders it there (the buddy turns around or climbs the wall instead).
    func horizontalNeighbor(of scene: SnowScene, side: Int) -> DisplayNeighbor? {
        for other in scenes where other !== scene {
            let a = scene.display.frame, b = other.display.frame
            let touching = side < 0
                ? abs(a.minX - b.maxX) <= 3
                : abs(a.maxX - b.minX) <= 3
            guard touching else { continue }
            let lo = max(a.minY, b.minY), hi = min(a.maxY, b.maxY)
            if hi - lo >= 80 {
                return DisplayNeighbor(scene: other, overlapMinY: lo, overlapMaxY: hi)
            }
        }
        return nil
    }

    /// Every other display, for the parachute visit — there is no walkable way onto a display
    /// stacked above or below, so the buddy drops in from the sky instead.
    func otherScenes(than scene: SnowScene) -> [SnowScene] {
        scenes.filter { $0 !== scene && !$0.isPaused && $0.view?.isPaused == false }
    }

    /// The displays a buddy may travel to: the other scenes that are showing their desktop. Nothing
    /// strolls over a fullscreen app, so a visitor would hang there frozen until the app left
    /// fullscreen — such displays are simply not visited.
    private func visitableScenes(than scene: SnowScene) -> [SnowScene] {
        otherScenes(than: scene).filter { !$0.hasFullscreenApp }
    }

    /// Where `scene`'s ground height lands inside `target`'s overlap, in the target's local
    /// coordinates. Displays rarely line up exactly, so the position within the shared span is
    /// mapped proportionally — a buddy halfway up the overlap arrives halfway up it.
    private func mapAcrossOverlap(fromY y: CGFloat, in scene: SnowScene,
                                  to target: SnowScene, overlap: DisplayNeighbor) -> (x: CGFloat?, y: CGFloat) {
        let global = scene.display.globalPoint(fromLocal: CGPoint(x: 0, y: y)).y
        let span = overlap.overlapMaxY - overlap.overlapMinY
        let frac = span > 1 ? (global - overlap.overlapMinY) / span : 0.5
        // Same fraction of the overlap measured from the target's own bottom edge.
        let overlapInTarget = target.display.localPoint(fromGlobal: CGPoint(x: 0, y: overlap.overlapMinY)).y
        let localY = overlapInTarget + frac * span
        return (nil, max(2, min(target.size.height - 120, localY)))
    }

    /// How often a buddy that reaches a walkable display edge crosses over instead of turning
    /// around (the rest of the time it climbs the wall or walks back, exactly as before).
    private let buddyWalkAcrossChance: Double = 0.72
    /// Per-edge cooldown already lives on the buddy; this schedules when ANY buddy of a display
    /// may next parachute off it, so the sky never rains crew members. Visits are rare but
    /// regular; how regular is the 🪂 自动串门 setting (see `visitPace`).
    private var nextParachuteVisitAt: [CGDirectDisplayID: TimeInterval] = [:]

    /// Seconds before a display's first parachute visit, and between later ones, for the three
    /// paces of the 🪂 自动串门 pills. "中" is the rhythm the app has always had.
    private var visitPace: (first: ClosedRange<TimeInterval>, then: ClosedRange<TimeInterval>) {
        if LaunchOptions.testFastMigration { return (2...4, 4...7) }
        switch Cfg.buddyVisitFrequency {
        case 0: return (150...240, 240...420)
        case 2: return (18...36, 36...80)
        default: return (45...80, 100...200)
        }
    }

    /// The panel switched 自动串门 off and on, or changed its pace: every display then waits a
    /// fresh first-visit interval, so a new setting never drops a buddy the instant it is chosen.
    func visitPaceChanged() {
        nextParachuteVisitAt.removeAll()
    }

    /// Called by every scene once per frame. Once in a while one of its buddies takes the sky road
    /// to another display — the parachute covers arrangements where no edge is walkable (displays
    /// stacked vertically, or offset diagonally). Rate-limited per display, so the sky never rains
    /// crew members. Does nothing while 自动串门 is off.
    func maybeSendBuddyVisiting(from scene: SnowScene) {
        guard Cfg.buddyVisitingEnabled else { return }
        let others = visitableScenes(than: scene)
        guard !others.isEmpty else { return }
        let now = CACurrentMediaTime()
        let id = scene.display.id
        let pace = visitPace
        if nextParachuteVisitAt[id] == nil {
            nextParachuteVisitAt[id] = now + TimeInterval(rnd(CGFloat(pace.first.lowerBound), CGFloat(pace.first.upperBound)))
            return
        }
        guard now >= nextParachuteVisitAt[id]! else { return }
        // A display visits one that has fewer buddies, so visits spread the crew instead of
        // emptying a display; only when all hold the same number may it pick any of them.
        // Otherwise the due visit waits here until the others have caught up.
        let fewer = others.filter { $0.buddies.count < scene.buddies.count }
        let targets = fewer.isEmpty && others.allSatisfy({ $0.buddies.count == scene.buddies.count }) ? others : fewer
        guard let target = targets.randomElement(), let buddy = travellers(from: scene, ignoreCooldown: false).randomElement()
        else { return }
        nextParachuteVisitAt[id] = now + TimeInterval(rnd(CGFloat(pace.then.lowerBound), CGFloat(pace.then.upperBound)))
        parachute(buddy, from: scene, to: target)
        DebugLog.log("buddy \(buddy.kind) parachuted onto display \(target.display.id)")
    }

    /// The buddies of `scene` that may travel: not falling, not dragged, not on a wall and —
    /// unless `ignoreCooldown` — past the cooldown a fresh arrival gets. One strolling the ground
    /// goes first; a buddy resting on a Dock or window pile is called away only when nobody is.
    private func travellers(from scene: SnowScene, ignoreCooldown: Bool) -> [SnowScene.SnowBuddy] {
        let able = scene.buddies.filter {
            !$0.falling && scene.draggedBuddy !== $0 && $0.wallSide == 0 && (ignoreCooldown || $0.migrateCooldown <= 0)
        }
        let strolling = able.filter { !$0.prefersDock && $0.windowPile == nil && $0.ladderProgress < 0 }
        return strolling.isEmpty ? able : strolling
    }

    /// One buddy leaves `scene` and comes down with its parachute somewhere along the top of `target`.
    private func parachute(_ buddy: SnowScene.SnowBuddy, from scene: SnowScene, to target: SnowScene) {
        let margin: CGFloat = 70
        let x = target.size.width > margin * 2 + 40 ? rnd(margin, target.size.width - margin) : target.size.width * 0.5
        removeBuddyForMigration(buddy, from: scene)
        target.spawnParachutingBuddy(kind: buddy.kind, droppingAtX: x)
    }

    /// Called every frame for a strolling buddy. Returns true — and performs the handoff — when the
    /// buddy's x means it has reached a walkable display edge and luck sends it across. The caller
    /// must not touch the buddy after a true return: it lives on another display now. While
    /// 自动串门 is off the edge behaves as if nothing bordered it: the buddy turns back or climbs.
    func buddy(_ buddy: SnowScene.SnowBuddy, of scene: SnowScene, reachedEdgeAtX x: CGFloat) -> Bool {
        guard Cfg.buddyVisitingEnabled, buddy.migrateCooldown <= 0 else { return false }
        // The ground strip never reaches the very corner of the screen: it stops 28 pt short
        // where the Dock sits and 40 pt short elsewhere, so a buddy pressed against the clamp
        // is at x == 28 or x == 40 (mirrored on the right). 44 pt of tolerance covers both.
        let hitLeft: Bool
        if x <= 44 {
            hitLeft = true
        } else if x >= scene.size.width - 44 {
            hitLeft = false
        } else {
            return false
        }
        let side = hitLeft ? -1 : 1
        guard let neighbor = horizontalNeighbor(of: scene, side: side),
              !neighbor.scene.hasFullscreenApp,
              Double.random(in: 0...1) < buddyWalkAcrossChance else { return false }
        let target = neighbor.scene
        let mapped = mapAcrossOverlap(fromY: buddy.y, in: scene, to: target, overlap: neighbor)
        // Walking left out of this display means entering the target through its RIGHT edge, and
        // vice versa; the stroll continues in the same compass direction.
        let enteringFromLeftEdgeOfTarget = side > 0
        let entryX: CGFloat = enteringFromLeftEdgeOfTarget ? 16 : target.size.width - 16
        removeBuddyForMigration(buddy, from: scene)
        target.spawnMigratedBuddy(kind: buddy.kind, enteringX: entryX, groundY: mapped.y,
                                  dir: buddy.dir, throughLeftEdge: enteringFromLeftEdgeOfTarget)
        DebugLog.log("buddy \(buddy.kind) strolled \(hitLeft ? "left" : "right") onto display \(target.display.id)")
        return true
    }

    private func removeBuddyForMigration(_ buddy: SnowScene.SnowBuddy, from scene: SnowScene) {
        scene.removeSingleBuddy(buddy, animated: false)
    }

    /// A visit somebody asked for: who went, and between which displays.
    struct BuddyVisit {
        let kind: SnowScene.BuddyKind
        let from: SnowScene
        let to: SnowScene
    }

    /// One visit right now, for the panel's 🪂 button. Strolling ground buddies go first; if not
    /// one is strolling anywhere, a buddy resting on a Dock or window pile is called away. The
    /// visitor comes down on the display under the mouse — the one whose panel was just clicked —
    /// when a buddy on another display can make it. Nil when nobody can travel: a single display,
    /// or every other display is under a fullscreen app.
    func sendBuddyVisitingNow() -> BuddyVisit? {
        let here = scenes.first { $0.display.frame.contains(NSEvent.mouseLocation) }
        for ignoreCooldown in [false, true] {
            let candidates = scenes.flatMap { scene in
                travellers(from: scene, ignoreCooldown: ignoreCooldown).shuffled().map { (scene, $0) }
            }
            for ontoHere in [true, false] {
                for (scene, buddy) in candidates {
                    let options = visitableScenes(than: scene)
                    let target = ontoHere ? options.first { $0 === here } : options.randomElement()
                    guard let target else { continue }
                    parachute(buddy, from: scene, to: target)
                    return BuddyVisit(kind: buddy.kind, from: scene, to: target)
                }
            }
        }
        return nil
    }

    /// The `visit` test command: what the parachute timer would do, done right now and ignoring
    /// cooldowns — so nothing at all while 自动串门 is off. Returns what happened for the log.
    func forceBuddyVisitForTest() -> String {
        guard Cfg.buddyVisitingEnabled else { return "visit: automatic visiting is switched off" }
        guard let visit = sendBuddyVisitingNow() else { return "visit: no buddy able to travel" }
        return "buddy \(visit.kind) parachuted from display \(visit.from.display.id) onto \(visit.to.display.id) (test-forced)"
    }

    // MARK: - The crew and its displays

    /// Set once the crew has been put on the displays. Until then the Dock frame arriving must not
    /// shuffle it (see `dockMovedToAnotherDisplay()`).
    private var crewSettled = false

    /// `pollDock`'s first answer: which display has the Dock. Until it arrives the Dock lovers
    /// have no known home, so the crew waits for it — up to a second, in case it never comes.
    private var dockKnown = false
    private let startedAt = CACurrentMediaTime()

    /// Called from every scene's `stepBuddies`: the scenes exist and are running, so the crew can
    /// be put on the displays. A display that sits under a fullscreen app never gets there; the
    /// first display that does run does it for all of them.
    func settleCrewIfNeeded() {
        guard !crewSettled else { return }
        guard dockKnown || CACurrentMediaTime() - startedAt > 1.0 else { return }
        settleCrew(reason: "startup")
    }

    /// `Cfg.buddyCounts` is the crew of the whole computer, one number per kind. This puts every
    /// buddy on the display it belongs to: those who love the Dock all sit on the display that has
    /// it, the rest get a share of each display proportional to its area. Only the difference to
    /// that picture is spawned or seen off, so buddies already in the right place stay put. Runs
    /// at startup, when a display joins or leaves, when the Dock moves, and at the crew's switch.
    func settleCrew(reason: String) {
        crewSettled = true
        while Cfg.buddyCounts.count < SnowScene.BuddyKind.allCases.count { Cfg.buddyCounts.append(1) }
        let scenes = self.scenes
        guard !scenes.isEmpty else { return }
        if !Cfg.dockBuddyEnabled {
            for scene in scenes where !scene.buddies.isEmpty { scene.removeAllBuddies() }
            return
        }
        let shares = crewShares(scenes)
        var joined = 0, seenOff = 0
        for kind in SnowScene.BuddyKind.allCases {
            let targets = crewTargets(kind: kind, total: Cfg.buddyCounts[kind.rawValue], scenes: scenes, shares: shares)
            var counts = scenes.map { $0.buddies.filter { $0.kind == kind }.count }
            // Seen off from the display that has the most above its share …
            while let i = furthest(counts, from: targets, over: true), counts[i] > targets[i],
                  let buddy = scenes[i].buddies.last(where: { $0.kind == kind }) {
                scenes[i].removeSingleBuddy(buddy, animated: true)
                counts[i] -= 1
                seenOff += 1
            }
            // … and new ones pop in where the most are missing.
            while let i = furthest(counts, from: targets, over: false), targets[i] > counts[i] {
                scenes[i].spawnSingleBuddy(kind: kind, nth: counts[i], animatePop: true)
                counts[i] += 1
                joined += 1
            }
        }
        if joined > 0 || seenOff > 0 {
            let perDisplay = scenes.map { "\($0.display.id)=\($0.buddies.count)" }.joined(separator: " ")
            DebugLog.log("crew: \(perDisplay) after \(reason) (\(joined) joined, \(seenOff) seen off)")
        }
    }

    /// The panel's − and + on one kind, with `Cfg.buddyCounts` already holding the new number:
    /// one buddy is seen off from the display that has the most above its share, or pops in on the
    /// one that is furthest below it. Nothing else moves. Returns whether a buddy went or came.
    @discardableResult
    func adjustCrew(kind: SnowScene.BuddyKind, by delta: Int) -> Bool {
        let scenes = self.scenes
        guard delta != 0, !scenes.isEmpty else { return false }
        let targets = crewTargets(kind: kind, total: max(0, Cfg.buddyCounts[kind.rawValue]), scenes: scenes, shares: crewShares(scenes))
        let counts = scenes.map { $0.buddies.filter { $0.kind == kind }.count }
        if delta < 0 {
            guard let i = furthest(counts, from: targets, over: true), counts[i] > targets[i],
                  let buddy = scenes[i].buddies.last(where: { $0.kind == kind }) else { return false }
            scenes[i].removeSingleBuddy(buddy, animated: true)
            return true
        }
        guard let i = furthest(counts, from: targets, over: false), targets[i] > counts[i] else { return false }
        scenes[i].spawnSingleBuddy(kind: kind, nth: counts[i], animatePop: true)
        return true
    }

    /// The Dock turned out to be on another display than this scene assumed: the Dock lovers
    /// belong there now. Before the crew is settled the usual paths already place it correctly.
    func dockMovedToAnotherDisplay() {
        guard crewSettled else { return }
        // Next turn, once the Dock's pile of snow is in place on its new display.
        DispatchQueue.main.async { [weak self] in self?.settleCrew(reason: "the Dock moved") }
    }

    /// How much of the crew each scene's display gets: its share of the total display area.
    private func crewShares(_ scenes: [SnowScene]) -> [CGFloat] {
        let areas = scenes.map { max(1, $0.display.frame.width * $0.display.frame.height) }
        let total = areas.reduce(0, +)
        return areas.map { $0 / total }
    }

    /// Of a kind's `total`, how many belong on each scene. Dock lovers all sit on the display that
    /// has the Dock when there is one. The others are dealt by largest remainder: every display
    /// gets the whole buddies of its quota, and those left over go to whoever came closest to
    /// the next full one (ties to the larger display) — so three buddies on two displays never
    /// end up three-and-none.
    private func crewTargets(kind: SnowScene.BuddyKind, total: Int, scenes: [SnowScene], shares: [CGFloat]) -> [Int] {
        guard total > 0 else { return shares.map { _ in 0 } }
        if kind.lovesDock, let dock = scenes.firstIndex(where: { $0.hostsDock }) {
            return scenes.indices.map { $0 == dock ? total : 0 }
        }
        let quotas = shares.map { CGFloat(total) * $0 }
        var result = quotas.map { Int($0.rounded(.down)) }
        let left = total - result.reduce(0, +)
        let byRemainder = quotas.indices.sorted { a, b in
            let ra = quotas[a] - CGFloat(result[a]), rb = quotas[b] - CGFloat(result[b])
            return ra != rb ? ra > rb : shares[a] > shares[b]
        }
        for i in byRemainder.prefix(left) { result[i] += 1 }
        return result
    }

    /// Which scene is furthest above (`over`) or below its target.
    private func furthest(_ counts: [Int], from targets: [Int], over: Bool) -> Int? {
        counts.indices.max { a, b in
            let da = over ? counts[a] - targets[a] : targets[a] - counts[a]
            let db = over ? counts[b] - targets[b] : targets[b] - counts[b]
            return da < db
        }
    }

    func owns(window: NSWindow) -> Bool {
        overlays.contains { $0.window === window }
    }

    /// Displays that get an overlay right now: the saved selection, or all of them when none is attached.
    var activeDisplays: [DisplayInfo] {
        DisplaySelection.resolve(attached: DisplayInfo.current(), wanted: selectedIDs)
    }

    func isSelected(_ displayID: CGDirectDisplayID) -> Bool {
        activeDisplays.contains { $0.id == displayID }
    }

    /// True when `displayID` is the only overlay left, so unchecking it would leave no snow at all.
    func isLastActiveDisplay(_ displayID: CGDirectDisplayID) -> Bool {
        let active = activeDisplays
        return active.count == 1 && active[0].id == displayID
    }

    func start() {
        reconcileOverlays(reason: "launch")
    }

    /// Checks a display on or off. The change applies at once and is persisted. Returns false when
    /// nothing changed — including the attempt to switch off the last remaining display, which is ignored.
    @discardableResult
    func setDisplay(_ displayID: CGDirectDisplayID, selected: Bool) -> Bool {
        let attached = DisplayInfo.current()
        guard attached.contains(where: { $0.id == displayID }) else { return false }
        let activeIDs = DisplaySelection.resolve(attached: attached, wanted: selectedIDs).map(\.id)

        var newActiveIDs: [CGDirectDisplayID]
        if selected {
            guard !activeIDs.contains(displayID) else { return false }
            newActiveIDs = activeIDs + [displayID]
        } else {
            guard activeIDs.contains(displayID) else { return false }
            newActiveIDs = activeIDs.filter { $0 != displayID }
            guard !newActiveIDs.isEmpty else {
                DebugLog.log("selection: ignoring the request to switch off the last display \(displayID)")
                return false
            }
        }

        // Displays that are unplugged right now keep their place in the saved selection.
        let attachedIDs = Set(attached.map(\.id))
        let kept = selectedIDs.filter { !attachedIDs.contains($0) }
        let ordered = attached.map(\.id).filter { newActiveIDs.contains($0) }
        selectedIDs = ordered + kept.filter { !ordered.contains($0) }
        Persisted.setSelectedDisplayIDs(selectedIDs)
        DebugLog.log("selection: display \(displayID) switched \(selected ? "on" : "off"), saved ids are now \(selectedIDs.map(Int.init))")
        reconcileOverlays(reason: "selection changed")
        onOverlaysChanged?()
        return true
    }

    /// Called when screens were connected, removed, re-arranged or re-modeled.
    func scheduleRebuild(reason: String) {
        rebuildWorkItem?.cancel()
        let work = DispatchWorkItem { [weak self] in
            guard let self else { return }
            self.rebuildOverlays(reason: reason)
        }
        rebuildWorkItem = work
        // The notification arrives in bursts; one rebuild per burst is enough.
        DispatchQueue.main.asyncAfter(deadline: .now() + 0.25, execute: work)
    }

    private func rebuildOverlays(reason: String) {
        reconcileOverlays(reason: reason)
        onOverlaysChanged?()
    }

    /// Makes the overlay set match the selection among the attached displays.
    func reconcileOverlays(reason: String) {
        let attached = DisplayInfo.current()
        let wanted = DisplaySelection.resolve(attached: attached, wanted: selectedIDs)
        if wanted.isEmpty {
            DebugLog.log("overlays: no displays attached (\(reason)) — keeping \(overlays.count) existing overlay(s)")
            return
        }

        var next: [DisplayOverlay] = []
        for display in wanted {
            if let existing = overlays.first(where: { $0.display.id == display.id }) {
                if existing.display != display { existing.move(to: display) }
                next.append(existing)
            } else {
                next.append(makeOverlay(display))
            }
        }
        let before = Set(overlays.map(\.display.id))
        for overlay in overlays where !next.contains(where: { $0 === overlay }) { remove(overlay) }
        overlays = next
        // A display joined or left, and its share of the crew goes with it. (At startup the crew
        // is not placed yet; the first strolling frame does that for all displays at once.)
        if crewSettled, before != Set(overlays.map(\.display.id)) { settleCrew(reason: reason) }
        updateFullscreenMonitor()
        DebugLog.log("overlays: \(overlays.count) active after \(reason): \(overlays.map { "\($0.display.name)#\($0.display.id)" }.joined(separator: ", "))")
    }

    private func makeOverlay(_ display: DisplayInfo) -> DisplayOverlay {
        let overlay = DisplayOverlay(display: display, coordinator: self)
        DebugLog.log("overlay: created on \(display.name) id=\(display.id) frame=\(display.frame) backingScaleFactor=\(display.backingScaleFactor) pixels=\(display.pixelSizeLabel)")
        // Joining late (display plugged in, selection changed) must not bypass pause, sleep or fullscreen hiding.
        let scene = overlay.scene
        if scene.hasFullscreenApp, hidesOverFullscreen() {
            applyFullscreenState(true, on: overlay)
        } else if isStopped {
            overlay.scene.isPaused = true
            overlay.setRenderingPaused(true)
        } else {
            if suspended { overlay.setRenderingPaused(true) }
            overlay.orderFront()
        }
        return overlay
    }

    private func remove(_ overlay: DisplayOverlay) {
        overlay.tearDown()
        if overlay.isHiddenForFullscreen { updateFullscreenMonitor() }
        DebugLog.log("overlay: removed from \(overlay.display.name) id=\(overlay.display.id)")
    }

    // MARK: shared window list

    /// Brings the shared window list up to date once the poll interval has passed. Runs on the
    /// scheduler's frame clock, so `CGWindowListCopyWindowInfo` is called once per interval for the
    /// whole app however many displays are in use. A failed call keeps the previous list, which the
    /// scenes have already read: that poll is simply skipped, as before.
    func refreshWindowList() {
        let now = CACurrentMediaTime()
        if let takenAt = windowListTakenAt, now - takenAt < Cfg.pollInterval { return }
        windowListTakenAt = now
        guard let windows = CGWindowListCopyWindowInfo([.optionOnScreenOnly, .excludeDesktopElements],
                                                       kCGNullWindowID) as? [[String: Any]] else { return }
        windowList = windows
        windowListGeneration += 1
    }

    /// The latest shared window list; nil until the first refresh. Scenes without a coordinator
    /// (no longer owned by one) get nil too, the same as a failed `CGWindowListCopyWindowInfo`.
    var sharedWindowList: [[String: Any]]? { windowListTakenAt == nil ? nil : windowList }

    // MARK: shared Dock observation

    /// 鼠标靠近底部程序坞时加密轮询（~11Hz），让 Dock 放大时圣诞树与积雪丝滑跟随
    func advanceDockPoll(by dt: CGFloat) {
        guard Cfg.snowOnDock || Cfg.christmasTreesEnabled || Cfg.dockBuddyEnabled else { return }
        dockPollAccumulator += dt
        // Only the pointer on the display with the Dock can magnify it.
        let pointerNearDock = dockScene.map { $0.mouseLocation.y < 150 } ?? false
        let dockPollInterval: CGFloat = pointerNearDock ? 0.09 : 0.45
        guard dockPollAccumulator >= dockPollInterval else { return }
        dockPollAccumulator = 0
        pollDock()
    }

    /// One Dock query for all scenes. The scene on the display that holds the Dock adopts the frame;
    /// the others learn that the Dock is not theirs.
    func pollDock() {
        dockTracker.fetchFrame { [weak self] dockRect, error, trusted in
            guard let self else { return }
            let attached = DisplayInfo.current()
            let host = self.dockHost(for: dockRect, attached: attached)
            if !self.loggedDockHost || self.loggedDockHostID != host.id {
                self.loggedDockHost = true
                self.loggedDockHostID = host.id
                let name = attached.first { $0.id == host.id }?.name ?? "no display"
                DebugLog.log("dock: on \(name) id=\(host.id.map(String.init) ?? "-") — \(host.how)")
            }
            for overlay in self.overlays {
                overlay.scene.applyDockFrame(dockRect, error: error, trusted: trusted,
                                             hostsDock: overlay.display.id == host.id)
            }
            self.dockKnown = true
            self.settleCrewIfNeeded()
        }
    }

    /// Which display the Dock (global Core Graphics rect) is on, and how that was told.
    private func dockHost(for dockRect: CGRect?, attached: [DisplayInfo]) -> (id: CGDirectDisplayID?, how: String) {
        guard let dockRect else {
            // Without the Accessibility permission there is no frame to measure, but the Dock still
            // keeps a strip of its display free.
            if let atBottom = attached.first(where: { $0.hasDockAtItsBottom }) {
                return (atBottom.id, "the display keeps a strip free at its bottom for the Dock")
            }
            if let atSide = attached.first(where: { $0.hasDockAtItsSide }) {
                return (atSide.id, "the display keeps a strip free at its side for the Dock")
            }
            return (attached.first?.id, "no trace of the Dock (auto-hidden?); the main display is assumed")
        }
        let rect = DisplayInfo.appKitRect(fromCoreGraphics: dockRect)
        let host = attached.max { $0.overlap(withGlobal: rect) < $1.overlap(withGlobal: rect) }
        guard let host, host.overlap(withGlobal: rect) > 0 else {
            return (attached.first?.id, "the measured Dock frame lies on no display; the main display is assumed")
        }
        return (host.id, "Dock frame measured through Accessibility")
    }

    // MARK: fullscreen apps, per display

    func fullscreenChanged(_ isFullscreen: Bool, on scene: SnowScene) {
        guard let overlay = overlays.first(where: { $0.scene === scene }) else { return }
        applyFullscreenState(isFullscreen, on: overlay)
    }

    private func applyFullscreenState(_ isFullscreen: Bool, on overlay: DisplayOverlay) {
        let hide = isFullscreen && hidesOverFullscreen()
        guard hide != overlay.isHiddenForFullscreen else { return }
        overlay.setHiddenForFullscreen(hide)
        if hide {
            overlay.setRenderingPaused(true)
            overlay.orderOut()
        } else if !isStopped {
            overlay.scene.isPaused = false
            overlay.setRenderingPaused(suspended)
            if !suspended { overlay.orderFront() }
        }
        updateFullscreenMonitor()
        onFullscreenChange?(overlay, hide)
        DebugLog.log("fullscreen: \(overlay.display.name) \(isFullscreen ? "entered" : "left") fullscreen, overlay \(hide ? "hidden" : "shown")")
    }

    /// 「全屏上方下雪」 was toggled or the snow resumed: apply the rule to every display again.
    func reapplyFullscreenRule() {
        for overlay in overlays { applyFullscreenState(overlay.scene.hasFullscreenApp, on: overlay) }
    }

    /// A hidden overlay's view is paused, so its scene no longer polls for itself: ask it twice a
    /// second whether the fullscreen app is still there.
    private func updateFullscreenMonitor() {
        let needed = overlays.contains { $0.isHiddenForFullscreen }
        if needed, fullscreenMonitor == nil {
            let timer = Timer(timeInterval: 0.5, repeats: true) { [weak self] _ in
                Task { @MainActor [weak self] in self?.pollHiddenDisplays() }
            }
            RunLoop.main.add(timer, forMode: .common)
            fullscreenMonitor = timer
        } else if !needed, let timer = fullscreenMonitor {
            timer.invalidate()
            fullscreenMonitor = nil
        }
    }

    private func pollHiddenDisplays() {
        // Nobody else may be ticking (every display can be hidden), so refresh the shared window list here.
        refreshWindowList()
        for overlay in overlays where overlay.isHiddenForFullscreen {
            overlay.scene.pollWindows(dt: 0.5)
        }
    }

    // MARK: app state, applied to every display

    /// ⏸ 暂停: snow stops, windows go away.
    func setStopped(_ stopped: Bool) {
        guard stopped != isStopped else { return }
        isStopped = stopped
        stopGeneration += 1
        let generation = stopGeneration

        if stopped {
            for overlay in overlays {
                overlay.scene.snowfallEnabled = false
                overlay.scene.clearAll()
            }
            // Let the last clumps finish their fall before the windows go away.
            DispatchQueue.main.asyncAfter(deadline: .now() + 0.08) { [weak self] in
                guard let self, self.isStopped, self.stopGeneration == generation else { return }
                for overlay in self.overlays {
                    overlay.scene.clearAll()
                    overlay.scene.isPaused = true
                    overlay.setRenderingPaused(true)
                    overlay.orderOut()
                }
            }
        } else {
            for overlay in overlays {
                let scene = overlay.scene
                scene.clearAll()
                scene.snowfallEnabled = true
                scene.isPaused = false
                overlay.setHiddenForFullscreen(false)
                if scene.hasFullscreenApp, hidesOverFullscreen() {
                    overlay.setHiddenForFullscreen(true)
                    overlay.setRenderingPaused(true)
                } else {
                    overlay.setRenderingPaused(suspended)
                    if !suspended { overlay.orderFront() }
                }
                onFullscreenChange?(overlay, overlay.isHiddenForFullscreen)
            }
            updateFullscreenMonitor()
        }
        DebugLog.log("state: snow \(stopped ? "paused" : "resumed") on \(overlays.count) display(s)")
    }

    /// Display sleep / fast user switching: the render loops stop, windows stay where they are.
    func setSuspended(_ suspended: Bool) {
        guard suspended != self.suspended else { return }
        self.suspended = suspended
        for overlay in overlays where !overlay.isHiddenForFullscreen {
            overlay.setRenderingPaused(suspended || isStopped)
            if !suspended, !isStopped { overlay.orderFront() }
        }
        DebugLog.log("state: rendering \(suspended ? "suspended" : "resumed") on \(overlays.count) display(s)")
    }

    /// Mission Control space switch: windows may have been reordered, the Dock may have moved.
    func handleSpaceChange() {
        for overlay in overlays {
            overlay.scene.noteSpaceChange()
            guard !isStopped, !suspended, !overlay.isHiddenForFullscreen else { continue }
            overlay.setRenderingPaused(false)
            overlay.orderFront()
        }
        dockPollAccumulator = 0
        pollDock()
    }

    /// A flyby asked for by a button or a test: `santa` nil follows the 「定时附带圣诞老人」
    /// setting and joins in only where the sky is free; `true` or `false` forces that kind of flight.
    @discardableResult
    func flyReindeer(santa: Bool? = nil, reason: String) -> Bool {
        events.fly(santa: santa, forced: santa != nil, reason: reason)
    }

    func applyFrameRate() {
        for overlay in overlays { overlay.applyFrameRate() }
    }

    /// Snow is held back on every display because a fullscreen app is showing there. While some other
    /// display still snows, the app counts as snowing (status icon, status badge).
    var isHiddenForFullscreenEverywhere: Bool {
        !overlays.isEmpty && overlays.allSatisfy { $0.isHiddenForFullscreen }
    }
}
