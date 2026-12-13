import Cocoa
import SpriteKit

@MainActor final class AppDelegate: NSObject, NSApplicationDelegate {
    /// One snow overlay per selected display, plus everything that must exist once per app: the Dock
    /// observation, the shared window-list poll and the scheduler for timed events.
    let snow = SnowCoordinator()
    var statusItem: NSStatusItem!
    var statusIconView: RotatingSnowflakeView?
    var settingsPanel: SettingsPanel?
    var globalClickMonitor: Any?
    var localEventMonitor: Any?
    var statsTimer: Timer?
    var idleTimer: Timer?
    let auroraSaver = AuroraScreensaverController()
    private var lastStatusClickT: TimeInterval = 0
    private var speedPreviewTimer: Timer?
    nonisolated static let loginLabel = "com.snowtale.desktop"

    // Dashboard controls
    private var statusBadgeLabel: NSTextField?
    private var statusDot: NSView?
    private var pausePill: PillButton?
    private var flakesStatChip: NSTextField?
    private var snowmenStatChip: NSTextField?
    private var tripsStatChip: NSTextField?

    private var winToggle: StripTogglePill?
    private var dockToggle: StripTogglePill?
    private var plowToggle: StripTogglePill?
    private var ballsToggle: StripTogglePill?

    private var trackTitleLabel: NSTextField?
    private var trackSubLabel: NSTextField?
    private var trackListStack: NSStackView?
    private var trackRowViews: [PillButton] = []
    private var playPausePill: PillButton?
    private var shufflePill: PillButton?
    private var volumeSlider: FestiveSliderView?

    private var snowfallSlider: FestiveSliderView?
    private var snowfallBadge: NSTextField?
    private var flakeSizeSlider: FestiveSliderView?
    private var flakeSizeBadge: NSTextField?
    private var windSlider: FestiveSliderView?
    private var windBadge: NSTextField?
    private var driftSlider: FestiveSliderView?
    private var driftBadge: NSTextField?

    private var garlandSwitch: ToggleSwitchView?
    private var presetPills: [PresetPill] = []
    private var twinkleSlider: FestiveSliderView?
    private var twinkleBadge: NSTextField?

    private var jinglePill: PillButton?
    private var santaPill: PillButton?
    private var deerIntervalPills: [PillButton] = []
    private let reindeerOptions: [Int] = [1, 5, 10, 30]
    private var treeSwitch: ToggleSwitchView?
    private var treePlacementPills: [PillButton] = []
    private var buddySwitch: ToggleSwitchView?
    private var buddyHeaderLabel: NSTextField?
    private var buddyChips: [BuddyStepperChip] = []
    private var dockDropSwitch: ToggleSwitchView?
    private var visitPills: [PillButton] = []
    private var visitNowButton: PillButton?
    private var visitNowReset: DispatchWorkItem?
    private var visitBox: NSStackView?
    private let visitNowTitle = "🪂 来一次串门"

    private var plowStylePills: [PresetPill] = []
    private var plowPreviewPill: PillButton?
    private var plowSpeedSlider: FestiveSliderView?
    private var plowSpeedBadge: NSTextField?
    private var sweepIntervalPills: [PillButton] = []
    private let sweepOptions: [Int] = [1, 3, 5, 10]
    private var fullscreenSwitch: ToggleSwitchView?

    private var axPill: PillButton?
    private var tipLabel: NSTextField?
    private var batteryPill: PillButton?
    private var loginPill: PillButton?
    private var saverIdlePill: PillButton?

    // 🖥 显示器 and 🔔 音效
    private var displayCard: CardView?
    private var displayRowsStack: NSStackView?
    private var displayHintLabel: NSTextField?
    private var displayRowViews: [NSView] = []
    private var displaySwitches: [CGDirectDisplayID: ToggleSwitchView] = [:]
    private var displayHintResetWork: DispatchWorkItem?
    private var soundEffectsSwitch: ToggleSwitchView?
    /// Active only when a `SNOWTALE_TEST_*` variable is set.
    private var testCommands: TestCommandListener?

    nonisolated var loginPlistURL: URL {
        let dir = FileManager.default.homeDirectoryForCurrentUser
            .appendingPathComponent("Library/LaunchAgents", isDirectory: true)
        return dir.appendingPathComponent("\(AppDelegate.loginLabel).plist")
    }

    nonisolated func loginEnabled() -> Bool {
        FileManager.default.fileExists(atPath: loginPlistURL.path)
    }

    nonisolated func setLogin(_ on: Bool) {
        let fm = FileManager.default
        let plist = loginPlistURL
        if on {
            try? fm.createDirectory(at: plist.deletingLastPathComponent(), withIntermediateDirectories: true)
            var exe = Bundle.main.executablePath ?? ""
            if exe.hasPrefix("/Volumes/") {
                let sysAppExe = "/Applications/SnowTale.app/Contents/MacOS/WinterIsComing"
                let userAppExe = fm.homeDirectoryForCurrentUser.appendingPathComponent("Applications/SnowTale.app/Contents/MacOS/WinterIsComing").path
                if fm.isExecutableFile(atPath: sysAppExe) { exe = sysAppExe }
                else if fm.isExecutableFile(atPath: userAppExe) { exe = userAppExe }
            }
            let xml = """
            <?xml version="1.0" encoding="UTF-8"?>
            <!DOCTYPE plist PUBLIC "-//Apple//DTD PLIST 1.0//EN" "http://www.apple.com/DTDs/PropertyList-1.0.dtd">
            <plist version="1.0">
            <dict>
            	<key>Label</key>
            	<string>\(AppDelegate.loginLabel)</string>
            	<key>ProgramArguments</key>
            	<array>
            		<string>\(xmlEscaped(exe))</string>
            	</array>
            	<key>RunAtLoad</key>
            	<true/>
            	<key>KeepAlive</key>
            	<false/>
            	<key>LimitLoadToSessionType</key>
            	<string>Aqua</string>
            </dict>
            </plist>
            """
            try? xml.write(to: plist, atomically: true, encoding: .utf8)
            launchctl(["enable", "gui/\(getuid())/\(AppDelegate.loginLabel)"])
            launchctl(["bootstrap", "gui/\(getuid())", plist.path])
        } else {
            launchctl(["disable", "gui/\(getuid())/\(AppDelegate.loginLabel)"])
            try? fm.removeItem(at: plist)
        }
    }

    nonisolated func xmlEscaped(_ s: String) -> String {
        s.replacingOccurrences(of: "&", with: "&amp;")
            .replacingOccurrences(of: "<", with: "&lt;")
            .replacingOccurrences(of: ">", with: "&gt;")
    }

    nonisolated func launchctl(_ args: [String]) {
        let p = Process()
        p.executableURL = URL(fileURLWithPath: "/bin/launchctl")
        p.arguments = args
        p.standardOutput = FileHandle.nullDevice
        p.standardError = FileHandle.nullDevice
        do { try p.run(); p.waitUntilExit() } catch {}
    }

    func applicationDidFinishLaunching(_ notification: Notification) {

        snow.onFullscreenChange = { [weak self] _, _ in
            guard let self = self else { return }
            self.refreshStatusTitle()
            if self.settingsShown { self.refreshSettingsView() }
        }
        snow.onDockStatusChange = { [weak self] in
            if self?.settingsShown == true { self?.refreshSettingsView() }
        }
        snow.onOverlaysChanged = { [weak self] in self?.overlaysChanged() }
        // One overlay for every selected display; a single-display Mac gets exactly the one it always had.
        snow.start()

        if LaunchOptions.testMuted { HolidayPlayer.shared.volume = 0 }
        HolidayPlayer.shared.onStateChange = { [weak self] in
            if self?.settingsShown == true { self?.refreshMusicUI() }
        }

        setupStatusItem()
        NotificationCenter.default.addObserver(self, selector: #selector(screensChanged),
                                               name: NSApplication.didChangeScreenParametersNotification, object: nil)

        let ws = NSWorkspace.shared.notificationCenter
        for name in [NSWorkspace.screensDidSleepNotification, NSWorkspace.sessionDidResignActiveNotification] {
            ws.addObserver(self, selector: #selector(suspendRendering), name: name, object: nil)
        }
        for name in [NSWorkspace.screensDidWakeNotification, NSWorkspace.sessionDidBecomeActiveNotification] {
            ws.addObserver(self, selector: #selector(resumeRendering), name: name, object: nil)
        }
        ws.addObserver(self, selector: #selector(spaceChanged),
                       name: NSWorkspace.activeSpaceDidChangeNotification, object: nil)
        idleTimer = Timer.scheduledTimer(timeInterval: 5.0, target: self, selector: #selector(checkIdleScreensaver), userInfo: nil, repeats: true)

        startTestHooksIfNeeded()
    }

    @objc func checkIdleScreensaver() {
        guard Cfg.screensaverIdleSeconds > 0, !auroraSaver.isActive else { return }
        let idle = CGEventSource.secondsSinceLastEventType(.combinedSessionState, eventType: CGEventType(rawValue: ~0)!)
        if idle >= Double(Cfg.screensaverIdleSeconds) {
            closeSettings()
            auroraSaver.start()
        }
    }

    func applicationWillTerminate(_ notification: Notification) {
        auroraSaver.stop()
        Stats.shared.flush()
    }

    @objc func spaceChanged() {
        snow.handleSpaceChange()
        refreshStatusTitle()
    }

    @objc func suspendRendering() {
        snow.setSuspended(true)
    }

    @objc func resumeRendering() {
        snow.setSuspended(false)
        refreshStatusTitle()
    }

    // MARK: - 菜单栏图标与设置面板

    func setupStatusItem() {
        // Only a smoke-test copy goes without a status item (see LaunchOptions.testNoStatusItem);
        // every use below reads it optionally, so nothing depends on it existing.
        guard !LaunchOptions.testNoStatusItem else {
            DebugLog.log("status item skipped (SNOWTALE_TEST_NO_STATUS_ITEM)")
            refreshStatusTitle()
            return
        }
        statusItem = NSStatusBar.system.statusItem(withLength: 26)
        if let btn = statusItem.button {
            btn.title = ""
            btn.target = self
            btn.action = #selector(statusClicked)
            btn.sendAction(on: [.leftMouseDown, .rightMouseDown])
            let icon = RotatingSnowflakeView(frame: btn.bounds)
            icon.autoresizingMask = [.width, .height]
            btn.addSubview(icon)
            statusIconView = icon
        }
        refreshStatusTitle()

        let content = buildSettingsView()
        content.layoutSubtreeIfNeeded()
        let size = content.fittingSize

        let p = SettingsPanel(contentRect: NSRect(origin: .zero, size: size),
                              styleMask: [.borderless, .nonactivatingPanel],
                              backing: .buffered, defer: false)
        p.isFloatingPanel = true
        p.becomesKeyOnlyIfNeeded = true
        p.level = NSWindow.Level(rawValue: NSWindow.Level.screenSaver.rawValue + 1)
        p.hidesOnDeactivate = false
        p.isOpaque = false
        p.backgroundColor = .clear
        p.hasShadow = true
        p.isReleasedWhenClosed = false
        p.animationBehavior = .none
        p.collectionBehavior = [.canJoinAllSpaces, .fullScreenAuxiliary, .ignoresCycle, .transient]
        p.contentView = content
        settingsPanel = p
        installDismissMonitors()
    }

    var settingsShown: Bool { settingsPanel?.isVisible == true }

    func isPointOverSettings(_ pt: NSPoint) -> Bool {
        guard let p = settingsPanel, p.isVisible else { return false }
        return p.frame.contains(pt)
    }

    @objc func statusClicked() {
        let now = CACurrentMediaTime()
        let event = NSApp.currentEvent
        let isRightClick = event?.type == .rightMouseDown
        let isDoubleClick = (event?.clickCount ?? 1) >= 2 || (now - lastStatusClickT) < max(0.48, NSEvent.doubleClickInterval)
        if isRightClick || isDoubleClick {
            lastStatusClickT = 0
            closeSettings()
            showStatusQuickMenu()
            return
        }
        lastStatusClickT = now
        if settingsShown { closeSettings() } else { openSettings() }
    }

    func showStatusQuickMenu() {
        let menu = NSMenu()
        let pauseItem = NSMenuItem(title: snow.isStopped ? "▶ 继续下雪" : "⏸ 暂停下雪", action: #selector(togglePause), keyEquivalent: "")
        pauseItem.target = self
        menu.addItem(pauseItem)

        // 🖥 显示器: the same switches as in the panel, one per attached display.
        let displays = DisplayInfo.current()
        if displays.count >= 2 {
            menu.addItem(.separator())
            let heading = menu.addItem(withTitle: "🖥 显示器", action: nil, keyEquivalent: "")
            heading.isEnabled = false
            for display in displays {
                let item = NSMenuItem(title: "\(display.displayName) · \(display.pixelSizeLabel)",
                                      action: #selector(toggleDisplayFromMenu(_:)), keyEquivalent: "")
                item.target = self
                item.state = snow.isSelected(display.id) ? .on : .off
                item.isEnabled = !snow.isLastActiveDisplay(display.id)
                item.representedObject = NSNumber(value: display.id)
                menu.addItem(item)
            }
        }

        menu.addItem(.separator())
        let soundItem = NSMenuItem(title: "🔔 音效", action: #selector(toggleSoundEffects), keyEquivalent: "")
        soundItem.target = self
        soundItem.state = Persisted.soundEffectsEnabled ? .on : .off
        menu.addItem(soundItem)
        menu.addItem(.separator())
        let quitItem = NSMenuItem(title: "退出 SnowTale", action: #selector(quitApp), keyEquivalent: "q")
        quitItem.target = self
        menu.addItem(quitItem)
        DispatchQueue.main.async { [weak self] in
            guard let self = self, let btn = self.statusItem?.button else { return }
            self.statusItem?.menu = menu
            btn.performClick(nil)
            self.statusItem?.menu = nil
        }
    }

    func openSettings() {
        guard let p = settingsPanel, let button = statusItem?.button, let bw = button.window else { return }
        refreshSettingsView()
        p.contentView?.layoutSubtreeIfNeeded()
        if let fit = p.contentView?.fittingSize {
            p.setContentSize(fit)
        }
        let b = bw.convertToScreen(button.convert(button.bounds, to: nil))
        let screen = bw.screen ?? NSScreen.main
        let vis = screen?.visibleFrame ?? .zero
        let size = p.frame.size
        var x = b.midX - size.width / 2
        if vis.width > 0 { x = max(vis.minX + 6, min(x, vis.maxX - size.width - 6)) }
        var y = b.minY - 6 - size.height
        if vis.height > 0 { y = max(vis.minY + 6, y) }
        p.setFrameOrigin(NSPoint(x: round(x), y: round(y)))

        p.alphaValue = 1
        p.orderFrontRegardless()
        DispatchQueue.main.async { [weak self] in
            guard let self = self else { return }
            self.statusItem?.button?.highlight(self.settingsShown)
        }
        statsTimer?.invalidate()
        statsTimer = Timer.scheduledTimer(withTimeInterval: 0.5, repeats: true) { [weak self] _ in
            Task { @MainActor [weak self] in
                self?.refreshStatsLabels()
            }
        }
    }

    func closeSettings() {
        statsTimer?.invalidate()
        statsTimer = nil
        statusItem?.button?.highlight(false)
        DispatchQueue.main.async { [weak self] in
            guard let self = self else { return }
            self.statusItem?.button?.highlight(self.settingsShown)
        }
        guard let p = settingsPanel, p.isVisible else { return }
        p.orderOut(nil)
    }

    func installDismissMonitors() {
        removeDismissMonitors()
        let mouseDown: NSEvent.EventTypeMask = [.leftMouseDown, .rightMouseDown, .otherMouseDown]
        globalClickMonitor = NSEvent.addGlobalMonitorForEvents(matching: mouseDown) { [weak self] _ in
            guard let self = self, self.settingsShown else { return }
            self.closeSettings()
        }
        localEventMonitor = NSEvent.addLocalMonitorForEvents(matching: mouseDown) { [weak self] event in
            if let self = self, self.settingsShown, let w = event.window, self.snow.owns(window: w) {
                self.closeSettings()
            }
            return event
        }
    }

    func removeDismissMonitors() {
        if let m = globalClickMonitor { NSEvent.removeMonitor(m); globalClickMonitor = nil }
        if let m = localEventMonitor { NSEvent.removeMonitor(m); localEventMonitor = nil }
    }

    // MARK: - 原创「暖夜圣诞」Bento 面板构建

    private func sliderRow(title: String, min: Double, max: Double, value: Double,
                           leftHint: String, rightHint: String,
                           symbol: String, colors: [NSColor], iconTint: NSColor,
                           centered: Bool = false, hasSnow: Bool = false,
                           onChange: @escaping (Double) -> Void) -> (NSView, FestiveSliderView, NSTextField) {
        let wrap = NSStackView()
        wrap.orientation = .vertical
        wrap.alignment = .leading
        wrap.spacing = 2.5
        wrap.translatesAutoresizingMaskIntoConstraints = false

        let top = NSStackView()
        top.orientation = .horizontal
        top.alignment = .centerY
        top.translatesAutoresizingMaskIntoConstraints = false
        let name = makeLabel(title, size: 11, weight: .semibold)
        let badge = makeLabel("", size: 9.5, weight: .semibold, color: colors.last ?? PanelTheme.accentGold)
        badge.alignment = .right
        badge.wantsLayer = true
        badge.layer?.backgroundColor = (colors.last ?? PanelTheme.accentGold).withAlphaComponent(0.18).cgColor
        badge.layer?.cornerRadius = 5
        let spacer = NSView()
        spacer.setContentHuggingPriority(.defaultLow, for: .horizontal)
        top.addArrangedSubview(name)
        top.addArrangedSubview(spacer)
        top.addArrangedSubview(badge)

        let slider = FestiveSliderView(min: min, max: max, value: value, symbol: symbol,
                                       colors: colors, iconTint: iconTint,
                                       centered: centered, hasSnowInTrack: hasSnow)
        slider.onChange = onChange

        let hints = NSStackView()
        hints.orientation = .horizontal
        hints.translatesAutoresizingMaskIntoConstraints = false
        let lh = makeLabel(leftHint, size: 8.5, color: PanelTheme.subText)
        let rh = makeLabel(rightHint, size: 8.5, color: PanelTheme.subText)
        let hSpacer = NSView()
        hSpacer.setContentHuggingPriority(.defaultLow, for: .horizontal)
        hints.addArrangedSubview(lh)
        hints.addArrangedSubview(hSpacer)
        hints.addArrangedSubview(rh)

        wrap.addArrangedSubview(top)
        wrap.addArrangedSubview(slider)
        wrap.addArrangedSubview(hints)
        NSLayoutConstraint.activate([
            top.widthAnchor.constraint(equalTo: wrap.widthAnchor),
            slider.widthAnchor.constraint(equalTo: wrap.widthAnchor),
            hints.widthAnchor.constraint(equalTo: wrap.widthAnchor),
        ])
        return (wrap, slider, badge)
    }

    private func inlineStatChip(icon: String) -> (CardView, NSTextField) {
        let chip = CardView(radius: 9, bg: NSColor(calibratedWhite: 1, alpha: 0.06),
                            border: PanelTheme.accentGold.withAlphaComponent(0.18))
        let ic = makeLabel(icon, size: 10)
        let num = makeLabel("0", size: 10, weight: .bold)
        let row = NSStackView(views: [ic, num])
        row.orientation = .horizontal
        row.alignment = .centerY
        row.spacing = 4
        row.edgeInsets = NSEdgeInsets(top: 3, left: 6.5, bottom: 3, right: 7.5)
        row.translatesAutoresizingMaskIntoConstraints = false
        chip.addSubview(row)
        NSLayoutConstraint.activate([
            row.topAnchor.constraint(equalTo: chip.topAnchor),
            row.bottomAnchor.constraint(equalTo: chip.bottomAnchor),
            row.leadingAnchor.constraint(equalTo: chip.leadingAnchor),
            row.trailingAnchor.constraint(equalTo: chip.trailingAnchor),
        ])
        return (chip, num)
    }

    func buildSettingsView() -> NSView {
        let outer = PanelBackdropView(frame: .zero)

        let root = NSStackView()
        root.orientation = .vertical
        root.alignment = .leading
        root.spacing = 8
        root.edgeInsets = NSEdgeInsets(top: 24, left: 13, bottom: 11, right: 13)
        root.translatesAutoresizingMaskIntoConstraints = false
        outer.addSubview(root)
        NSLayoutConstraint.activate([
            outer.widthAnchor.constraint(equalToConstant: 538),
            root.topAnchor.constraint(equalTo: outer.topAnchor),
            root.bottomAnchor.constraint(equalTo: outer.bottomAnchor),
            root.leadingAnchor.constraint(equalTo: outer.leadingAnchor),
            root.trailingAnchor.constraint(equalTo: outer.trailingAnchor),
        ])

        // 1. 顶部圣诞贺卡标题栏（标题 + 统计 + 暂停/继续 + 退出）
        let heroCard = CardView(radius: 12,
                                bg: NSColor(calibratedRed: 0.16, green: 0.20, blue: 0.38, alpha: 0.88),
                                border: PanelTheme.accentGold.withAlphaComponent(0.42))
        let heroRow = NSStackView()
        heroRow.orientation = .horizontal
        heroRow.alignment = .centerY
        heroRow.spacing = 8
        heroRow.edgeInsets = NSEdgeInsets(top: 8.5, left: 11, bottom: 8.5, right: 10)
        heroRow.translatesAutoresizingMaskIntoConstraints = false
        heroCard.addSubview(heroRow)
        NSLayoutConstraint.activate([
            heroRow.topAnchor.constraint(equalTo: heroCard.topAnchor),
            heroRow.bottomAnchor.constraint(equalTo: heroCard.bottomAnchor),
            heroRow.leadingAnchor.constraint(equalTo: heroCard.leadingAnchor),
            heroRow.trailingAnchor.constraint(equalTo: heroCard.trailingAnchor),
        ])

        let titleTf = makeLabel("🎄 SnowTale", size: 15.5, weight: .bold)
        let sDot = NSView()
        sDot.wantsLayer = true
        sDot.layer?.cornerRadius = 3.5
        sDot.translatesAutoresizingMaskIntoConstraints = false
        NSLayoutConstraint.activate([sDot.widthAnchor.constraint(equalToConstant: 7), sDot.heightAnchor.constraint(equalToConstant: 7)])
        statusDot = sDot
        let sLbl = makeLabel("正在飘雪", size: 10, weight: .medium, color: PanelTheme.subText)
        statusBadgeLabel = sLbl
        let statusLine = NSStackView(views: [sDot, sLbl])
        statusLine.orientation = .horizontal
        statusLine.alignment = .centerY
        statusLine.spacing = 5
        let titleCol = NSStackView(views: [titleTf, statusLine])
        titleCol.orientation = .vertical
        titleCol.alignment = .leading
        titleCol.spacing = 1.5

        let (c1, n1) = inlineStatChip(icon: "❄️")
        let (c2, n2) = inlineStatChip(icon: "⛄")
        let (c3, n3) = inlineStatChip(icon: "🚜")
        flakesStatChip = n1; snowmenStatChip = n2; tripsStatChip = n3
        let chipRow = NSStackView(views: [c1, c2, c3])
        chipRow.orientation = .horizontal
        chipRow.spacing = 5

        let pauseBtn = PillButton(title: "⏸ 暂停", size: 11, weight: .semibold,
                                  textColor: .white,
                                  bg: PanelTheme.accentRed.withAlphaComponent(0.92),
                                  activeBg: PanelTheme.accentMint.withAlphaComponent(0.92),
                                  radius: 13, height: 26)
        pauseBtn.onTap = { [weak self] in self?.togglePause() }
        pausePill = pauseBtn

        let quitBtn = PillButton(title: "✖", size: 11, weight: .bold,
                                 bg: NSColor(calibratedWhite: 1, alpha: 0.09),
                                 radius: 13, height: 26)
        quitBtn.onTap = { [weak self] in self?.quitApp() }

        let hSpacer = NSView()
        hSpacer.setContentHuggingPriority(.defaultLow, for: .horizontal)
        heroRow.addArrangedSubview(titleCol)
        heroRow.addArrangedSubview(chipRow)
        heroRow.addArrangedSubview(hSpacer)
        heroRow.addArrangedSubview(pauseBtn)
        heroRow.addArrangedSubview(quitBtn)
        root.addArrangedSubview(heroCard)
        heroCard.widthAnchor.constraint(equalTo: root.widthAnchor, constant: -26).isActive = true

        // 2. 四列垂直对齐开关+动作条：每列上方是开关，正下方是对应动作
        let pairGrid = NSStackView()
        pairGrid.orientation = .horizontal
        pairGrid.distribution = .fillEqually
        pairGrid.spacing = 7

        func makePairColumn(_ toggle: StripTogglePill, _ actionBtn: ActionStripButton) -> NSStackView {
            let col = NSStackView(views: [toggle, actionBtn])
            col.orientation = .vertical
            col.alignment = .centerX
            col.spacing = 5
            toggle.widthAnchor.constraint(equalTo: col.widthAnchor).isActive = true
            actionBtn.widthAnchor.constraint(equalTo: col.widthAnchor).isActive = true
            return col
        }

        let wTog = StripTogglePill(icon: "🏠", title: "窗口积雪", accent: PanelTheme.accentCyan)
        wTog.onTap = { [weak self] in self?.toggleSnowOnWindows() }
        let wAct = ActionStripButton(icon: "💨", title: "摇落积雪", accent: PanelTheme.accentCyan)
        wAct.onTap = { [weak self] in self?.shakeItOffNow() }

        let dTog = StripTogglePill(icon: "🏔️", title: "Dock 积雪", accent: PanelTheme.accentRed)
        dTog.onTap = { [weak self] in self?.toggleSnowOnDock() }
        let dAct = ActionStripButton(icon: "🌨️", title: "暴雪爆发", accent: PanelTheme.accentRed)
        dAct.onTap = { [weak self] in self?.snowBurstNow() }

        let pTog = StripTogglePill(icon: "🚜", title: "自动铲雪", accent: PanelTheme.accentGold)
        pTog.onTap = { [weak self] in self?.toggleAutoClear() }
        let pAct = ActionStripButton(icon: "🚜", title: "立即铲雪", accent: PanelTheme.accentGold)
        pAct.onTap = { [weak self] in self?.sweepNow() }

        let bTog = StripTogglePill(icon: "⛄", title: "雪球雪人", accent: PanelTheme.accentMint)
        bTog.onTap = { [weak self] in self?.toggleSnowballs() }
        let bAct = ActionStripButton(icon: "⛄", title: "堆个雪人", accent: PanelTheme.accentMint)
        bAct.onTap = { [weak self] in self?.buildSnowmanNow() }

        winToggle = wTog; dockToggle = dTog; plowToggle = pTog; ballsToggle = bTog
        for col in [makePairColumn(wTog, wAct),
                    makePairColumn(dTog, dAct),
                    makePairColumn(pTog, pAct),
                    makePairColumn(bTog, bAct)] {
            pairGrid.addArrangedSubview(col)
        }
        root.addArrangedSubview(pairGrid)
        pairGrid.widthAnchor.constraint(equalTo: root.widthAnchor, constant: -26).isActive = true

        // 3. 双栏主体（左 248pt：圣诞八音盒 + 圣诞派对伙伴；右 253pt：天气微调 + 铲雪车 + 彩灯全屏）
        let columns = NSStackView()
        columns.orientation = .horizontal
        columns.alignment = .top
        columns.spacing = 9
        columns.translatesAutoresizingMaskIntoConstraints = false

        // --- 左栏 (248pt) ---
        let leftCol = NSStackView()
        leftCol.orientation = .vertical
        leftCol.alignment = .leading
        leftCol.spacing = 8
        leftCol.translatesAutoresizingMaskIntoConstraints = false
        leftCol.widthAnchor.constraint(equalToConstant: 248).isActive = true

        // 3A. 圣诞八音盒卡片（正版 CC-BY 圣诞音乐 + 鸣谢 + 本地导入）
        let musicCard = CardView()
        let musicStack = NSStackView()
        musicStack.orientation = .vertical
        musicStack.alignment = .leading
        musicStack.spacing = 7
        musicStack.edgeInsets = NSEdgeInsets(top: 9, left: 10, bottom: 9, right: 10)
        musicStack.translatesAutoresizingMaskIntoConstraints = false
        musicCard.addSubview(musicStack)
        NSLayoutConstraint.activate([
            musicStack.topAnchor.constraint(equalTo: musicCard.topAnchor),
            musicStack.bottomAnchor.constraint(equalTo: musicCard.bottomAnchor),
            musicStack.leadingAnchor.constraint(equalTo: musicCard.leadingAnchor),
            musicStack.trailingAnchor.constraint(equalTo: musicCard.trailingAnchor),
        ])

        let mHeader = NSStackView()
        mHeader.orientation = .horizontal
        mHeader.alignment = .centerY
        mHeader.spacing = 5
        let mTag = makeLabel("🎵 圣诞八音盒", size: 11, weight: .bold, color: PanelTheme.accentGold)
        let creditsBtn = PillButton(title: "鸣谢", size: 9.5, weight: .medium,
                                    bg: NSColor(calibratedWhite: 1, alpha: 0.06),
                                    radius: 8, height: 19)
        creditsBtn.onTap = { [weak self] in self?.showMusicCredits() }
        let addBtn = PillButton(title: "+ 本地", size: 9.5, weight: .semibold,
                                bg: PanelTheme.accentMint.withAlphaComponent(0.24),
                                radius: 8, height: 19)
        addBtn.onTap = { [weak self] in self?.importLocalMusic() }
        let mSp = NSView()
        mSp.setContentHuggingPriority(.defaultLow, for: .horizontal)
        mHeader.addArrangedSubview(mTag)
        mHeader.addArrangedSubview(mSp)
        mHeader.addArrangedSubview(creditsBtn)
        mHeader.addArrangedSubview(addBtn)
        musicStack.addArrangedSubview(mHeader)
        mHeader.widthAnchor.constraint(equalTo: musicStack.widthAnchor, constant: -20).isActive = true

        let tTitle = makeLabel("", size: 12, weight: .bold)
        let tSub = makeLabel("", size: 9.5, color: PanelTheme.subText)
        trackTitleLabel = tTitle
        trackSubLabel = tSub
        let tBox = NSStackView(views: [tTitle, tSub])
        tBox.orientation = .vertical
        tBox.alignment = .leading
        tBox.spacing = 1
        musicStack.addArrangedSubview(tBox)
        tTitle.widthAnchor.constraint(equalTo: musicStack.widthAnchor, constant: -20).isActive = true

        let listStack = NSStackView()
        listStack.orientation = .vertical
        listStack.alignment = .leading
        listStack.spacing = 3.5
        listStack.translatesAutoresizingMaskIntoConstraints = false
        trackListStack = listStack
        musicStack.addArrangedSubview(listStack)
        listStack.widthAnchor.constraint(equalTo: musicStack.widthAnchor, constant: -20).isActive = true
        rebuildTrackList()

        let controlsRow = NSStackView()
        controlsRow.orientation = .horizontal
        controlsRow.alignment = .centerY
        controlsRow.spacing = 7
        let prevBtn = PillButton(title: "⏮", size: 10.5, weight: .bold, radius: 12, height: 24)
        prevBtn.onTap = { HolidayPlayer.shared.prevTrack() }
        let playBtn = PillButton(title: "▶", size: 11.5, weight: .bold,
                                 textColor: NSColor(calibratedWhite: 0.08, alpha: 1.0),
                                 bg: PanelTheme.accentGold,
                                 activeBg: PanelTheme.accentMint,
                                 radius: 14, height: 28)
        playBtn.onTap = { HolidayPlayer.shared.userInitiatedTogglePlay() }
        playPausePill = playBtn
        let nextBtn = PillButton(title: "⏭", size: 10.5, weight: .bold, radius: 12, height: 24)
        nextBtn.onTap = { HolidayPlayer.shared.nextTrack() }
        let shufBtn = PillButton(title: "🔀", size: 10.5, weight: .medium,
                                 activeBg: PanelTheme.accentMint.withAlphaComponent(0.35),
                                 radius: 12, height: 24)
        shufBtn.onTap = { [weak self] in self?.toggleShuffle() }
        shufflePill = shufBtn
        let cSpL = NSView()
        cSpL.setContentHuggingPriority(.defaultLow, for: .horizontal)
        let cSpR = NSView()
        cSpR.setContentHuggingPriority(.defaultLow, for: .horizontal)
        controlsRow.addArrangedSubview(cSpL)
        controlsRow.addArrangedSubview(prevBtn)
        controlsRow.addArrangedSubview(playBtn)
        controlsRow.addArrangedSubview(nextBtn)
        controlsRow.addArrangedSubview(shufBtn)
        controlsRow.addArrangedSubview(cSpR)
        musicStack.addArrangedSubview(controlsRow)
        controlsRow.widthAnchor.constraint(equalTo: musicStack.widthAnchor, constant: -20).isActive = true

        let volRow = NSStackView()
        volRow.orientation = .horizontal
        volRow.alignment = .centerY
        volRow.spacing = 6
        let volLo = makeLabel("🔈", size: 10, color: PanelTheme.subText)
        let volS = FestiveSliderView(min: 0, max: 1, value: Double(HolidayPlayer.shared.volume),
                                     symbol: "music.note",
                                     colors: [PanelTheme.accentAmber, PanelTheme.accentGold],
                                     iconTint: NSColor(calibratedRed: 0.25, green: 0.16, blue: 0.04, alpha: 1))
        volS.onChange = { v in HolidayPlayer.shared.volume = Float(v) }
        volumeSlider = volS
        let volHi = makeLabel("🔊", size: 10, color: PanelTheme.subText)
        volRow.addArrangedSubview(volLo)
        volRow.addArrangedSubview(volS)
        volRow.addArrangedSubview(volHi)
        musicStack.addArrangedSubview(volRow)
        volRow.widthAnchor.constraint(equalTo: musicStack.widthAnchor, constant: -20).isActive = true

        leftCol.addArrangedSubview(musicCard)
        musicCard.widthAnchor.constraint(equalTo: leftCol.widthAnchor).isActive = true

        // 3B. 圣诞伙伴与场景装饰卡片（驯鹿 + 圣诞老人驾车 + 圣诞树 + 6 位桌面宠伙伴）
        let partyCard = CardView()
        let partyStack = NSStackView()
        partyStack.orientation = .vertical
        partyStack.alignment = .leading
        partyStack.spacing = 6.0
        partyStack.edgeInsets = NSEdgeInsets(top: 8, left: 10, bottom: 8, right: 10)
        partyStack.translatesAutoresizingMaskIntoConstraints = false
        partyCard.addSubview(partyStack)
        NSLayoutConstraint.activate([
            partyStack.topAnchor.constraint(equalTo: partyCard.topAnchor),
            partyStack.bottomAnchor.constraint(equalTo: partyCard.bottomAnchor),
            partyStack.leadingAnchor.constraint(equalTo: partyCard.leadingAnchor),
            partyStack.trailingAnchor.constraint(equalTo: partyCard.trailingAnchor),
        ])
        let partyHeader = NSStackView()
        partyHeader.orientation = .horizontal
        partyHeader.alignment = .centerY
        let partyTag = makeLabel("🎅 圣诞伙伴与装饰", size: 11, weight: .bold, color: PanelTheme.accentGold)
        let santaAutoBtn = PillButton(title: "定时附带圣诞老人", size: 9.2, weight: .medium,
                                      activeBg: PanelTheme.accentRed.withAlphaComponent(0.38),
                                      showDot: true, radius: 8, height: 19)
        santaAutoBtn.onTap = { [weak self] in self?.toggleSantaWithReindeer() }
        santaPill = santaAutoBtn
        let phSp = NSView()
        phSp.setContentHuggingPriority(.defaultLow, for: .horizontal)
        partyHeader.addArrangedSubview(partyTag)
        partyHeader.addArrangedSubview(phSp)
        partyHeader.addArrangedSubview(santaAutoBtn)
        partyStack.addArrangedSubview(partyHeader)
        partyHeader.widthAnchor.constraint(equalTo: partyStack.widthAnchor, constant: -20).isActive = true

        let deerTop = NSStackView()
        deerTop.orientation = .horizontal
        deerTop.spacing = 4.5
        deerTop.alignment = .centerY
        let summonSantaBtn = PillButton(title: "🎅 圣诞老人驾临", size: 10, weight: .semibold,
                                        bg: PanelTheme.accentRed.withAlphaComponent(0.85),
                                        radius: 10, height: 23)
        summonSantaBtn.onTap = { [weak self] in self?.summonSantaNow() }
        let flyBtn = PillButton(title: "🦌 放飞", size: 10, weight: .semibold,
                                bg: NSColor(calibratedWhite: 1, alpha: 0.10),
                                radius: 10, height: 23)
        flyBtn.onTap = { [weak self] in self?.flyNow() }
        let jingleBtn = PillButton(title: "🔔 铃", size: 10, weight: .medium,
                                   activeBg: PanelTheme.accentGold.withAlphaComponent(0.35),
                                   showDot: true, radius: 10, height: 23)
        jingleBtn.onTap = { [weak self] in self?.toggleJingle() }
        jinglePill = jingleBtn
        let dSpacer = NSView()
        dSpacer.setContentHuggingPriority(.defaultLow, for: .horizontal)
        deerTop.addArrangedSubview(summonSantaBtn)
        deerTop.addArrangedSubview(flyBtn)
        deerTop.addArrangedSubview(dSpacer)
        deerTop.addArrangedSubview(jingleBtn)
        partyStack.addArrangedSubview(deerTop)
        deerTop.widthAnchor.constraint(equalTo: partyStack.widthAnchor, constant: -20).isActive = true

        // 🔔 音效：圣诞老人钟琴与驯鹿铃铛，默认关闭，用户打开后才会响
        let soundRow = NSStackView()
        soundRow.orientation = .horizontal
        soundRow.alignment = .centerY
        soundRow.spacing = 6
        let soundT1 = makeLabel("🔔 音效", size: 10.5, weight: .semibold)
        let soundT2 = makeLabel("圣诞老人钟琴与驯鹿铃铛", size: 8.5, color: PanelTheme.subText)
        let soundCol = NSStackView(views: [soundT1, soundT2])
        soundCol.orientation = .vertical
        soundCol.alignment = .leading
        soundCol.spacing = 0.5
        let soundSw = ToggleSwitchView()
        soundSw.onTint = PanelTheme.accentGold
        soundSw.isOn = Persisted.soundEffectsEnabled
        soundSw.onTap = { [weak self] in self?.toggleSoundEffects() }
        soundEffectsSwitch = soundSw
        let soundSp = NSView()
        soundSp.setContentHuggingPriority(.defaultLow, for: .horizontal)
        soundRow.addArrangedSubview(soundCol)
        soundRow.addArrangedSubview(soundSp)
        soundRow.addArrangedSubview(soundSw)
        partyStack.addArrangedSubview(soundRow)
        soundRow.widthAnchor.constraint(equalTo: partyStack.widthAnchor, constant: -20).isActive = true

        let intervalRow = NSStackView()
        intervalRow.orientation = .horizontal
        intervalRow.spacing = 4
        intervalRow.alignment = .centerY
        let intLbl = makeLabel("飞过间隔", size: 9.5, color: PanelTheme.subText)
        intLbl.setContentHuggingPriority(.required, for: .horizontal)
        intervalRow.addArrangedSubview(intLbl)
        let intPillsRow = NSStackView()
        intPillsRow.orientation = .horizontal
        intPillsRow.distribution = .fillEqually
        intPillsRow.spacing = 4
        deerIntervalPills.removeAll()
        for (idx, mins) in reindeerOptions.enumerated() {
            let p = PillButton(title: "\(mins)分", size: 9.5, weight: .medium,
                               bg: NSColor(calibratedWhite: 1, alpha: 0.05),
                               activeBg: PanelTheme.accentCyan.withAlphaComponent(0.42),
                               radius: 7, height: 19)
            p.onTap = { [weak self] in self?.selectReindeerInterval(idx) }
            intPillsRow.addArrangedSubview(p)
            deerIntervalPills.append(p)
        }
        intervalRow.addArrangedSubview(intPillsRow)
        partyStack.addArrangedSubview(intervalRow)
        intervalRow.widthAnchor.constraint(equalTo: partyStack.widthAnchor, constant: -20).isActive = true

        // 圣诞树开关 + 增加/逐一清除按钮 + 位置选项（Dock / 底部 / 全部）
        let treeTopRow = NSStackView()
        treeTopRow.orientation = .horizontal
        treeTopRow.alignment = .centerY
        treeTopRow.spacing = 4
        let treeLbl = makeLabel("🎄 圣诞树", size: 10.5, weight: .semibold)
        let addTreeBtn = PillButton(title: "+ 加树", size: 9, weight: .semibold,
                                    bg: PanelTheme.accentMint.withAlphaComponent(0.28),
                                    radius: 7, height: 19)
        addTreeBtn.onTap = { [weak self] in self?.addTreeNow() }
        let clearTreeBtn = PillButton(title: "清除", size: 9, weight: .medium,
                                      bg: PanelTheme.accentRed.withAlphaComponent(0.26),
                                      radius: 7, height: 19)
        clearTreeBtn.onTap = { [weak self] in self?.clearTreesNow() }
        let tSp = NSView()
        tSp.setContentHuggingPriority(.defaultLow, for: .horizontal)
        let tSw = ToggleSwitchView()
        tSw.onTint = PanelTheme.accentMint
        tSw.isOn = Cfg.christmasTreesEnabled
        tSw.onTap = { [weak self] in self?.toggleChristmasTrees() }
        treeSwitch = tSw
        treeTopRow.addArrangedSubview(treeLbl)
        treeTopRow.addArrangedSubview(tSp)
        treeTopRow.addArrangedSubview(addTreeBtn)
        treeTopRow.addArrangedSubview(clearTreeBtn)
        treeTopRow.addArrangedSubview(tSw)
        partyStack.addArrangedSubview(treeTopRow)
        treeTopRow.widthAnchor.constraint(equalTo: partyStack.widthAnchor, constant: -20).isActive = true

        let treePosRow = NSStackView()
        treePosRow.orientation = .horizontal
        treePosRow.spacing = 4
        treePosRow.alignment = .centerY
        let posLbl = makeLabel("摆放位置", size: 9.5, color: PanelTheme.subText)
        posLbl.setContentHuggingPriority(.required, for: .horizontal)
        treePosRow.addArrangedSubview(posLbl)
        let treePillsRow = NSStackView()
        treePillsRow.orientation = .horizontal
        treePillsRow.distribution = .fillEqually
        treePillsRow.spacing = 4
        treePlacementPills.removeAll()
        for (idx, label) in ["Dock", "底部", "全部"].enumerated() {
            let p = PillButton(title: label, size: 9.5, weight: .medium,
                               bg: NSColor(calibratedWhite: 1, alpha: 0.05),
                               activeBg: PanelTheme.accentMint.withAlphaComponent(0.45),
                               radius: 7, height: 19)
            p.onTap = { [weak self] in self?.selectChristmasTreePlacement(idx) }
            treePillsRow.addArrangedSubview(p)
            treePlacementPills.append(p)
        }
        treePosRow.addArrangedSubview(treePillsRow)
        partyStack.addArrangedSubview(treePosRow)
        treePosRow.widthAnchor.constraint(equalTo: partyStack.widthAnchor, constant: -20).isActive = true

        // 圣诞伙伴团总开关 + 6 位角色自由留/加增减胶囊（点 − 移出 / 点中切留去 / 点 + 增员）
        let pupRow = NSStackView()
        pupRow.orientation = .horizontal
        pupRow.alignment = .centerY
        pupRow.spacing = 6
        let totalB = Cfg.buddyCounts.reduce(0, +)
        let pupT1 = makeLabel("🐾 圣诞伙伴团（\(totalB)位）", size: 10.5, weight: .semibold)
        buddyHeaderLabel = pupT1
        let pupT2 = makeLabel("点 −/+ 选留加，拖拽甩飞开伞/吸侧壁", size: 8.5, color: PanelTheme.subText)
        let pupTextCol = NSStackView(views: [pupT1, pupT2])
        pupTextCol.orientation = .vertical
        pupTextCol.alignment = .leading
        pupTextCol.spacing = 1
        let pupSw = ToggleSwitchView()
        pupSw.onTint = PanelTheme.accentGold
        pupSw.isOn = Cfg.dockBuddyEnabled
        pupSw.onTap = { [weak self] in self?.toggleDockBuddy() }
        buddySwitch = pupSw
        let pupSp = NSView()
        pupSp.setContentHuggingPriority(.defaultLow, for: .horizontal)
        pupRow.addArrangedSubview(pupTextCol)
        pupRow.addArrangedSubview(pupSp)
        pupRow.addArrangedSubview(pupSw)
        partyStack.addArrangedSubview(pupRow)
        pupRow.widthAnchor.constraint(equalTo: partyStack.widthAnchor, constant: -20).isActive = true

        let buddyRowsStack = NSStackView()
        buddyRowsStack.orientation = .vertical
        buddyRowsStack.spacing = 4
        buddyRowsStack.alignment = .leading
        buddyChips.removeAll()
        let buddyGroups: [[(SnowScene.BuddyKind, String)]] = [
            [(.puppy, "🐶"), (.penguin, "🐧"), (.reindeer, "🦌")],
            [(.gingerbread, "🧁"), (.polarBear, "🐻‍❄️"), (.elf, "🧝")],
        ]
        for group in buddyGroups {
            let row = NSStackView()
            row.orientation = .horizontal
            row.distribution = .fillEqually
            row.spacing = 4
            for (kind, emoji) in group {
                let cnt = Cfg.buddyCounts.indices.contains(kind.rawValue) ? Cfg.buddyCounts[kind.rawValue] : 1
                let chip = BuddyStepperChip(icon: emoji, count: cnt)
                chip.onDelta = { [weak self] delta in self?.adjustBuddy(kind, delta: delta) }
                row.addArrangedSubview(chip)
                buddyChips.append(chip)
            }
            buddyRowsStack.addArrangedSubview(row)
            row.widthAnchor.constraint(equalTo: buddyRowsStack.widthAnchor).isActive = true
        }
        partyStack.addArrangedSubview(buddyRowsStack)
        buddyRowsStack.widthAnchor.constraint(equalTo: partyStack.widthAnchor, constant: -20).isActive = true

        leftCol.addArrangedSubview(partyCard)
        partyCard.widthAnchor.constraint(equalTo: leftCol.widthAnchor).isActive = true

        // 3C. 🖥 显示器：每个显示器一个开关，只在一台电脑接着两个及以上显示器时显示
        let displaysCard = CardView()
        let displaysStack = NSStackView()
        displaysStack.orientation = .vertical
        displaysStack.alignment = .leading
        displaysStack.spacing = 6.5
        // 1 pt tighter at the top and bottom than the other cards: with two displays attached the
        // left column then stays exactly as tall as the right one, and the panel keeps the height
        // it has on a single-display machine.
        displaysStack.edgeInsets = NSEdgeInsets(top: 8, left: 10, bottom: 8, right: 10)
        displaysStack.translatesAutoresizingMaskIntoConstraints = false
        displaysCard.addSubview(displaysStack)
        NSLayoutConstraint.activate([
            displaysStack.topAnchor.constraint(equalTo: displaysCard.topAnchor),
            displaysStack.bottomAnchor.constraint(equalTo: displaysCard.bottomAnchor),
            displaysStack.leadingAnchor.constraint(equalTo: displaysCard.leadingAnchor),
            displaysStack.trailingAnchor.constraint(equalTo: displaysCard.trailingAnchor),
        ])
        let dHeader = NSStackView()
        dHeader.orientation = .horizontal
        dHeader.alignment = .centerY
        let dTitle = makeLabel("🖥 显示器", size: 11, weight: .bold, color: PanelTheme.accentCyan)
        let displayHeaderSpacer = NSView()
        displayHeaderSpacer.setContentHuggingPriority(.defaultLow, for: .horizontal)
        let dHint = makeLabel("选择要下雪的显示器", size: 8.5, color: PanelTheme.subText)
        dHeader.addArrangedSubview(dTitle)
        dHeader.addArrangedSubview(displayHeaderSpacer)
        dHeader.addArrangedSubview(dHint)
        displaysStack.addArrangedSubview(dHeader)
        dHeader.widthAnchor.constraint(equalTo: displaysStack.widthAnchor, constant: -20).isActive = true

        // 🪂 自动串门：一档一粒胶囊（关 / 少 / 中 / 多），下面是"来一次串门"。
        // 和显示器各行放在同一张卡片里：只有一台显示器时整张卡片都不显示。
        let visitBox = NSStackView()
        visitBox.orientation = .vertical
        visitBox.alignment = .leading
        visitBox.spacing = 6.5
        visitPills.removeAll()
        let visitRow = NSStackView()
        visitRow.orientation = .horizontal
        visitRow.spacing = 4
        visitRow.alignment = .centerY
        let visitLbl = makeLabel("🪂 自动串门", size: 9.5, color: PanelTheme.subText)
        visitLbl.setContentHuggingPriority(.required, for: .horizontal)
        visitRow.addArrangedSubview(visitLbl)
        let visitPillsRow = NSStackView()
        visitPillsRow.orientation = .horizontal
        visitPillsRow.distribution = .fillEqually
        visitPillsRow.spacing = 4
        visitPillsRow.setContentHuggingPriority(.defaultLow, for: .horizontal)
        let visitTooltips = [
            "伙伴各自留在自己的显示器上",
            "伙伴偶尔自己走到别的显示器",
            "伙伴隔一阵就自己去别的显示器转一圈",
            "伙伴经常在显示器之间串门",
        ]
        for (idx, label) in ["关", "少", "中", "多"].enumerated() {
            let p = PillButton(title: label, size: 9.5, weight: .medium,
                               bg: NSColor(calibratedWhite: 1, alpha: 0.05),
                               activeBg: PanelTheme.accentGold.withAlphaComponent(0.45),
                               radius: 7, height: 19)
            p.toolTip = visitTooltips[idx]
            p.onTap = { [weak self] in self?.selectVisitMode(idx) }
            visitPillsRow.addArrangedSubview(p)
            visitPills.append(p)
        }
        visitRow.addArrangedSubview(visitPillsRow)
        visitBox.addArrangedSubview(visitRow)
        visitRow.widthAnchor.constraint(equalTo: visitBox.widthAnchor).isActive = true
        let visitBtn = PillButton(title: visitNowTitle, size: 9.5, weight: .medium, radius: 7, height: 19)
        visitBtn.toolTip = "马上让一位伙伴打降落伞去别的显示器"
        visitBtn.onTap = { [weak self] in self?.visitNow() }
        visitNowButton = visitBtn
        visitBox.addArrangedSubview(visitBtn)
        visitBtn.widthAnchor.constraint(equalTo: visitBox.widthAnchor).isActive = true
        displaysStack.addArrangedSubview(visitBox)
        visitBox.widthAnchor.constraint(equalTo: displaysStack.widthAnchor, constant: -20).isActive = true
        self.visitBox = visitBox
        refreshVisitUI()
        leftCol.addArrangedSubview(displaysCard)
        displaysCard.widthAnchor.constraint(equalTo: leftCol.widthAnchor).isActive = true
        displayCard = displaysCard
        displayRowsStack = displaysStack
        displayHintLabel = dHint
        rebuildDisplayRows()

        // --- 右栏 (253pt)：天气微调 + 铲雪车样式速度 + 顶部彩灯/全屏 ---
        let rightCol = NSStackView()
        rightCol.orientation = .vertical
        rightCol.alignment = .leading
        rightCol.spacing = 8
        rightCol.translatesAutoresizingMaskIntoConstraints = false
        rightCol.widthAnchor.constraint(equalToConstant: 253).isActive = true

        let weatherCard = CardView()
        let weatherStack = NSStackView()
        weatherStack.orientation = .vertical
        weatherStack.alignment = .leading
        weatherStack.spacing = 6.5
        weatherStack.edgeInsets = NSEdgeInsets(top: 9, left: 10, bottom: 9, right: 10)
        weatherStack.translatesAutoresizingMaskIntoConstraints = false
        weatherCard.addSubview(weatherStack)
        NSLayoutConstraint.activate([
            weatherStack.topAnchor.constraint(equalTo: weatherCard.topAnchor),
            weatherStack.bottomAnchor.constraint(equalTo: weatherCard.bottomAnchor),
            weatherStack.leadingAnchor.constraint(equalTo: weatherCard.leadingAnchor),
            weatherStack.trailingAnchor.constraint(equalTo: weatherCard.trailingAnchor),
        ])
        weatherStack.addArrangedSubview(makeLabel("🌨️ 天气微调", size: 11, weight: .bold, color: PanelTheme.accentGold))

        let (sfRow, sfSlider, sfBadge) = sliderRow(
            title: "下雪强度", min: 40, max: 950, value: Double(Cfg.targetFlakes),
            leftHint: "微雪", rightHint: "暴雪",
            symbol: "snowflake",
            colors: [NSColor(calibratedRed: 0.36, green: 0.68, blue: 0.90, alpha: 1),
                     NSColor(calibratedRed: 0.78, green: 0.90, blue: 0.98, alpha: 1)],
            iconTint: NSColor(calibratedRed: 0.14, green: 0.34, blue: 0.68, alpha: 1),
            hasSnow: true
        ) { [weak self] v in self?.applySnowfall(v) }
        snowfallSlider = sfSlider; snowfallBadge = sfBadge
        weatherStack.addArrangedSubview(sfRow)

        let (fszRow, fszSlider, fszBadge) = sliderRow(
            title: "雪花大小", min: 0.55, max: 1.65, value: Double(Cfg.flakeSizeScale),
            leftHint: "细雪", rightHint: "鹅毛",
            symbol: "circle.hexagongrid.fill",
            colors: [PanelTheme.accentViolet, PanelTheme.accentCyan],
            iconTint: NSColor(calibratedRed: 0.22, green: 0.26, blue: 0.64, alpha: 1)
        ) { [weak self] v in self?.applyFlakeSize(v) }
        flakeSizeSlider = fszSlider; flakeSizeBadge = fszBadge
        weatherStack.addArrangedSubview(fszRow)

        let (wdRow, wdSlider, wdBadge) = sliderRow(
            title: "风力风向", min: -1.0, max: 1.0, value: Double(Cfg.windBias),
            leftHint: "← 左风", rightHint: "右风 →",
            symbol: "wind",
            colors: [PanelTheme.accentMint, PanelTheme.accentCyan],
            iconTint: NSColor(calibratedRed: 0.08, green: 0.42, blue: 0.52, alpha: 1),
            centered: true
        ) { [weak self] v in self?.applyWind(v) }
        windSlider = wdSlider; windBadge = wdBadge
        weatherStack.addArrangedSubview(wdRow)

        let (ddRow, ddSlider, ddBadge) = sliderRow(
            title: "积雪厚度", min: 10, max: 48, value: Double(Cfg.driftDepth),
            leftHint: "薄霜", rightHint: "深雪",
            symbol: "mountain.2.fill",
            colors: [NSColor(calibratedRed: 0.62, green: 0.80, blue: 0.96, alpha: 1), .white],
            iconTint: NSColor(calibratedRed: 0.14, green: 0.30, blue: 0.60, alpha: 1)
        ) { [weak self] v in self?.applyDrift(v) }
        driftSlider = ddSlider; driftBadge = ddBadge
        weatherStack.addArrangedSubview(ddRow)

        for r in [sfRow, fszRow, wdRow, ddRow] {
            r.widthAnchor.constraint(equalTo: weatherStack.widthAnchor, constant: -20).isActive = true
        }
        rightCol.addArrangedSubview(weatherCard)
        weatherCard.widthAnchor.constraint(equalTo: rightCol.widthAnchor).isActive = true

        // 铲雪小推车自定义卡片（4 款圣诞涂装 + 推车速度 + 清扫间隔）
        let plowCard = CardView()
        let plowStack = NSStackView()
        plowStack.orientation = .vertical
        plowStack.alignment = .leading
        plowStack.spacing = 6.5
        plowStack.edgeInsets = NSEdgeInsets(top: 9, left: 10, bottom: 9, right: 10)
        plowStack.translatesAutoresizingMaskIntoConstraints = false
        plowCard.addSubview(plowStack)
        NSLayoutConstraint.activate([
            plowStack.topAnchor.constraint(equalTo: plowCard.topAnchor),
            plowStack.bottomAnchor.constraint(equalTo: plowCard.bottomAnchor),
            plowStack.leadingAnchor.constraint(equalTo: plowCard.leadingAnchor),
            plowStack.trailingAnchor.constraint(equalTo: plowCard.trailingAnchor),
        ])
        let plowHeader = NSStackView()
        plowHeader.orientation = .horizontal
        plowHeader.alignment = .centerY
        let plowTitle = makeLabel("🚜 铲雪车涂装与速度", size: 11, weight: .bold, color: PanelTheme.accentGold)
        let previewBtn = PillButton(title: "调配实时出车", size: 9.2, weight: .medium,
                                    activeBg: PanelTheme.accentMint.withAlphaComponent(0.28),
                                    showDot: true, radius: 8, height: 19)
        previewBtn.onTap = { [weak self] in self?.togglePlowLivePreview() }
        plowPreviewPill = previewBtn
        let plSp = NSView()
        plSp.setContentHuggingPriority(.defaultLow, for: .horizontal)
        plowHeader.addArrangedSubview(plowTitle)
        plowHeader.addArrangedSubview(plSp)
        plowHeader.addArrangedSubview(previewBtn)
        plowStack.addArrangedSubview(plowHeader)
        plowHeader.widthAnchor.constraint(equalTo: plowStack.widthAnchor, constant: -20).isActive = true

        let plowStylesRow = NSStackView()
        plowStylesRow.orientation = .horizontal
        plowStylesRow.distribution = .fillEqually
        plowStylesRow.spacing = 5
        let plowDefs: [(String, [NSColor], NSColor)] = [
            ("经典黄", [NSColor(calibratedRed: 0.96, green: 0.72, blue: 0.14, alpha: 1), .black], PanelTheme.accentGold),
            ("圣诞红", [NSColor(calibratedRed: 0.84, green: 0.14, blue: 0.18, alpha: 1), .white], PanelTheme.accentRed),
            ("姜饼糖", [NSColor(calibratedRed: 0.64, green: 0.36, blue: 0.18, alpha: 1), NSColor(calibratedRed: 0.95, green: 0.25, blue: 0.30, alpha: 1), .white], PanelTheme.accentMint),
            ("冰晶雪", [NSColor(calibratedRed: 0.38, green: 0.74, blue: 0.98, alpha: 1), .white], PanelTheme.accentCyan),
        ]
        plowStylePills.removeAll()
        for (idx, item) in plowDefs.enumerated() {
            let p = PresetPill(title: item.0, dots: item.1, activeColor: item.2)
            p.onTap = { [weak self] in self?.selectPlowStyle(idx) }
            plowStylesRow.addArrangedSubview(p)
            plowStylePills.append(p)
        }
        plowStack.addArrangedSubview(plowStylesRow)
        plowStylesRow.widthAnchor.constraint(equalTo: plowStack.widthAnchor, constant: -20).isActive = true

        let (psRow, psSlider, psBadge) = sliderRow(
            title: "推车速度", min: 0.5, max: 2.2, value: Double(Cfg.plowSpeedScale),
            leftHint: "悠闲", rightHint: "疾风",
            symbol: {
                if #available(macOS 14.0, *) { return "gauge.with.dots.needle.67percent" }
                return "speedometer"
            }(),
            colors: [PanelTheme.accentRed, PanelTheme.accentGold],
            iconTint: NSColor(calibratedRed: 0.55, green: 0.16, blue: 0.10, alpha: 1)
        ) { [weak self] v in self?.applyPlowSpeed(v) }
        plowSpeedSlider = psSlider; plowSpeedBadge = psBadge
        plowStack.addArrangedSubview(psRow)
        psRow.widthAnchor.constraint(equalTo: plowStack.widthAnchor, constant: -20).isActive = true

        let sweepRow = NSStackView()
        sweepRow.orientation = .horizontal
        sweepRow.spacing = 4
        sweepRow.alignment = .centerY
        let swLbl = makeLabel("自动间隔", size: 9.5, color: PanelTheme.subText)
        swLbl.setContentHuggingPriority(.required, for: .horizontal)
        sweepRow.addArrangedSubview(swLbl)
        let swPillsRow = NSStackView()
        swPillsRow.orientation = .horizontal
        swPillsRow.distribution = .fillEqually
        swPillsRow.spacing = 4
        sweepIntervalPills.removeAll()
        for (idx, mins) in sweepOptions.enumerated() {
            let p = PillButton(title: "\(mins)分", size: 9.5, weight: .medium,
                               bg: NSColor(calibratedWhite: 1, alpha: 0.05),
                               activeBg: PanelTheme.accentGold.withAlphaComponent(0.45),
                               radius: 7, height: 19)
            p.onTap = { [weak self] in self?.selectSweepInterval(idx) }
            swPillsRow.addArrangedSubview(p)
            sweepIntervalPills.append(p)
        }
        sweepRow.addArrangedSubview(swPillsRow)
        plowStack.addArrangedSubview(sweepRow)
        sweepRow.widthAnchor.constraint(equalTo: plowStack.widthAnchor, constant: -20).isActive = true

        rightCol.addArrangedSubview(plowCard)
        plowCard.widthAnchor.constraint(equalTo: rightCol.widthAnchor).isActive = true

        // 顶部彩灯 + 全屏设置卡片
        let garlandCard = CardView()
        let garlandStack = NSStackView()
        garlandStack.orientation = .vertical
        garlandStack.alignment = .leading
        garlandStack.spacing = 6.5
        garlandStack.edgeInsets = NSEdgeInsets(top: 9, left: 10, bottom: 9, right: 10)
        garlandStack.translatesAutoresizingMaskIntoConstraints = false
        garlandCard.addSubview(garlandStack)
        NSLayoutConstraint.activate([
            garlandStack.topAnchor.constraint(equalTo: garlandCard.topAnchor),
            garlandStack.bottomAnchor.constraint(equalTo: garlandCard.bottomAnchor),
            garlandStack.leadingAnchor.constraint(equalTo: garlandCard.leadingAnchor),
            garlandStack.trailingAnchor.constraint(equalTo: garlandCard.trailingAnchor),
        ])

        let gHeader = NSStackView()
        gHeader.orientation = .horizontal
        gHeader.alignment = .centerY
        let gTitle = makeLabel("✨ 顶部彩灯", size: 11, weight: .bold, color: PanelTheme.accentGold)
        let gSpacer = NSView()
        gSpacer.setContentHuggingPriority(.defaultLow, for: .horizontal)
        let gSwitch = ToggleSwitchView()
        gSwitch.onTint = PanelTheme.accentGold
        gSwitch.isOn = Cfg.garlandsEnabled
        gSwitch.onTap = { [weak self] in self?.toggleGarlands() }
        garlandSwitch = gSwitch
        gHeader.addArrangedSubview(gTitle)
        gHeader.addArrangedSubview(gSpacer)
        gHeader.addArrangedSubview(gSwitch)
        garlandStack.addArrangedSubview(gHeader)
        gHeader.widthAnchor.constraint(equalTo: garlandStack.widthAnchor, constant: -20).isActive = true

        let presetsRow = NSStackView()
        presetsRow.orientation = .horizontal
        presetsRow.distribution = .fillEqually
        presetsRow.spacing = 5
        let presetDefs: [(String, [NSColor])] = [
            ("经典", [.systemRed, .systemYellow, .systemGreen, .systemBlue]),
            ("暖光", [NSColor(calibratedRed: 1, green: 0.85, blue: 0.5, alpha: 1),
                    NSColor(calibratedRed: 1, green: 0.72, blue: 0.3, alpha: 1),
                    NSColor(calibratedRed: 1, green: 0.92, blue: 0.7, alpha: 1)]),
            ("冰晶", [NSColor(calibratedRed: 0.6, green: 0.86, blue: 1, alpha: 1),
                    NSColor(calibratedRed: 0.35, green: 0.68, blue: 1, alpha: 1),
                    .white]),
            ("糖果", [.systemPink, .systemMint, .systemRed, .white]),
        ]
        presetPills.removeAll()
        for (idx, item) in presetDefs.enumerated() {
            let pill = PresetPill(title: item.0, dots: item.1, activeColor: PanelTheme.accentCyan)
            pill.onTap = { [weak self] in self?.selectGarlandPreset(idx) }
            presetsRow.addArrangedSubview(pill)
            presetPills.append(pill)
        }
        garlandStack.addArrangedSubview(presetsRow)
        presetsRow.widthAnchor.constraint(equalTo: garlandStack.widthAnchor, constant: -20).isActive = true

        let (twRow, twSlider, twBadge) = sliderRow(
            title: "闪烁频率", min: 0.0, max: 1.0, value: Double(Cfg.garlandTwinkle),
            leftHint: "慢呼吸", rightHint: "派对",
            symbol: "sparkles",
            colors: [NSColor(calibratedRed: 0.98, green: 0.52, blue: 0.24, alpha: 1), PanelTheme.accentGold],
            iconTint: NSColor(calibratedRed: 0.55, green: 0.24, blue: 0.04, alpha: 1)
        ) { [weak self] v in self?.applyTwinkle(v) }
        twinkleSlider = twSlider; twinkleBadge = twBadge
        garlandStack.addArrangedSubview(twRow)
        twRow.widthAnchor.constraint(equalTo: garlandStack.widthAnchor, constant: -20).isActive = true

        let fsRow = NSStackView()
        fsRow.orientation = .horizontal
        fsRow.alignment = .centerY
        fsRow.spacing = 6
        let fsT1 = makeLabel("🎬 全屏上方下雪", size: 10.5, weight: .semibold)
        let fsT2 = makeLabel("关掉看视频更省电", size: 8.5, color: PanelTheme.subText)
        let fsTextCol = NSStackView(views: [fsT1, fsT2])
        fsTextCol.orientation = .vertical
        fsTextCol.alignment = .leading
        fsTextCol.spacing = 0.5
        let fsSw = ToggleSwitchView()
        fsSw.onTint = PanelTheme.accentCyan
        fsSw.isOn = Cfg.showOverFullscreen
        fsSw.onTap = { [weak self] in self?.toggleShowOverFullscreen() }
        fullscreenSwitch = fsSw
        let fsSp = NSView()
        fsSp.setContentHuggingPriority(.defaultLow, for: .horizontal)
        fsRow.addArrangedSubview(fsTextCol)
        fsRow.addArrangedSubview(fsSp)
        fsRow.addArrangedSubview(fsSw)
        garlandStack.addArrangedSubview(fsRow)
        fsRow.widthAnchor.constraint(equalTo: garlandStack.widthAnchor, constant: -20).isActive = true

        // Dock 放大是否震落积雪与雪球开关（默认关闭，防止鼠标轻触 Dock 误震落雪球）
        let ddDockRow = NSStackView()
        ddDockRow.orientation = .horizontal
        ddDockRow.alignment = .centerY
        ddDockRow.spacing = 6
        let ddt1 = makeLabel("🧲 Dock 放大震落积雪", size: 10.5, weight: .semibold)
        let ddt2 = makeLabel("关闭后触碰 Dock 不掉雪球", size: 8.5, color: PanelTheme.subText)
        let ddCol = NSStackView(views: [ddt1, ddt2])
        ddCol.orientation = .vertical
        ddCol.alignment = .leading
        ddCol.spacing = 0.5
        let ddSw = ToggleSwitchView()
        ddSw.onTint = PanelTheme.accentViolet
        ddSw.isOn = Cfg.dockHoverDropSnow
        ddSw.onTap = { [weak self] in self?.toggleDockHoverDropSnow() }
        dockDropSwitch = ddSw
        let ddSp = NSView()
        ddSp.setContentHuggingPriority(.defaultLow, for: .horizontal)
        ddDockRow.addArrangedSubview(ddCol)
        ddDockRow.addArrangedSubview(ddSp)
        ddDockRow.addArrangedSubview(ddSw)
        garlandStack.addArrangedSubview(ddDockRow)
        ddDockRow.widthAnchor.constraint(equalTo: garlandStack.widthAnchor, constant: -20).isActive = true

        rightCol.addArrangedSubview(garlandCard)
        garlandCard.widthAnchor.constraint(equalTo: rightCol.widthAnchor).isActive = true

        columns.addArrangedSubview(leftCol)
        columns.addArrangedSubview(rightCol)
        root.addArrangedSubview(columns)

        // 4. 底栏（省电模式 + 开机自启 + 辅助功能精确贴合 Dock 提示）
        let footer = NSStackView()
        footer.orientation = .horizontal
        footer.alignment = .centerY
        footer.spacing = 7
        let batBtn = PillButton(title: "🍃 省电模式", size: 10, weight: .medium,
                                activeBg: PanelTheme.accentMint.withAlphaComponent(0.32),
                                showDot: true, radius: 12, height: 23)
        batBtn.onTap = { [weak self] in self?.toggleSaveBattery() }
        batteryPill = batBtn

        let logBtn = PillButton(title: "⏻ 开机自启", size: 10, weight: .medium,
                                activeBg: PanelTheme.accentMint.withAlphaComponent(0.32),
                                showDot: true, radius: 12, height: 23)
        logBtn.onTap = { [weak self] in self?.toggleLogin() }
        loginPill = logBtn

        let saverBtn = PillButton(title: "🎄 圣诞屏保", size: 10, weight: .semibold,
                                  bg: PanelTheme.accentViolet.withAlphaComponent(0.34),
                                  radius: 12, height: 23)
        saverBtn.onTap = { [weak self] in self?.startAuroraScreensaverNow() }

        let idleBtn = PillButton(title: "⏱ 关", size: 9.5, weight: .medium,
                                 activeBg: PanelTheme.accentCyan.withAlphaComponent(0.32),
                                 showDot: true, radius: 12, height: 23)
        idleBtn.onTap = { [weak self] in self?.cycleScreensaverIdle() }
        saverIdlePill = idleBtn

        let axBtn = PillButton(title: "🎯 精确贴合 Dock（去授权）", size: 10, weight: .semibold,
                               textColor: NSColor(calibratedWhite: 0.08, alpha: 1.0),
                               bg: PanelTheme.accentGold.withAlphaComponent(0.95),
                               activeBg: PanelTheme.accentMint.withAlphaComponent(0.26),
                               showDot: true, radius: 12, height: 23)
        axBtn.onTap = { [weak self] in
            guard let self = self else { return }
            if self.snow.dockTracker.refreshTrust() {
                self.snow.pollDock()
                self.refreshSettingsView()
            } else {
                self.snow.dockTracker.requestTrustAndOpenSettings()
                self.closeSettings()
            }
        }
        axPill = axBtn

        let tipTf = makeLabel("拖动雪球叠三层可成雪人 · 点击小狗互动", size: 9.5, color: PanelTheme.subText)
        tipLabel = tipTf

        let fSp = NSView()
        fSp.setContentHuggingPriority(.defaultLow, for: .horizontal)
        footer.addArrangedSubview(batBtn)
        footer.addArrangedSubview(logBtn)
        footer.addArrangedSubview(saverBtn)
        footer.addArrangedSubview(idleBtn)
        footer.addArrangedSubview(fSp)
        footer.addArrangedSubview(tipTf)
        footer.addArrangedSubview(axBtn)
        root.addArrangedSubview(footer)
        footer.widthAnchor.constraint(equalTo: root.widthAnchor, constant: -26).isActive = true

        // 覆盖全屏面板的透明雪点星尘与飘雪层（透传鼠标，不遮挡点击，让整张面板充满冬日氛围）
        let snowOverlay = PanelSnowOverlayView(frame: .zero)
        outer.addSubview(snowOverlay)
        NSLayoutConstraint.activate([
            snowOverlay.topAnchor.constraint(equalTo: outer.topAnchor),
            snowOverlay.bottomAnchor.constraint(equalTo: outer.bottomAnchor),
            snowOverlay.leadingAnchor.constraint(equalTo: outer.leadingAnchor),
            snowOverlay.trailingAnchor.constraint(equalTo: outer.trailingAnchor),
        ])

        refreshSettingsView()
        return outer
    }

    // MARK: - 控件状态同步

    func refreshSettingsView() {
        if snow.isStopped {
            statusBadgeLabel?.stringValue = "已暂停"
            statusDot?.layer?.backgroundColor = NSColor.systemGray.cgColor
            pausePill?.setTitle("▶ 继续")
            pausePill?.isSelectedState = true
        } else if snow.isHiddenForFullscreenEverywhere {
            statusBadgeLabel?.stringValue = "全屏省电中"
            statusDot?.layer?.backgroundColor = PanelTheme.accentGold.cgColor
            pausePill?.setTitle("⏸ 暂停")
            pausePill?.isSelectedState = false
        } else {
            statusBadgeLabel?.stringValue = "正在飘雪"
            statusDot?.layer?.backgroundColor = PanelTheme.accentMint.cgColor
            pausePill?.setTitle("⏸ 暂停")
            pausePill?.isSelectedState = false
        }

        winToggle?.isOn = Cfg.snowOnWindows
        dockToggle?.isOn = Cfg.snowOnDock
        plowToggle?.isOn = Cfg.autoClear
        ballsToggle?.isOn = Cfg.snowballsEnabled

        snowfallSlider?.doubleValue = Double(Cfg.targetFlakes)
        snowfallBadge?.stringValue = " \(snowfallLabel(Cfg.targetFlakes)) "

        flakeSizeSlider?.doubleValue = Double(Cfg.flakeSizeScale)
        flakeSizeBadge?.stringValue = " \(flakeSizeLabel(Cfg.flakeSizeScale)) "

        windSlider?.doubleValue = Double(Cfg.windBias)
        windBadge?.stringValue = " \(windLabel(Cfg.windBias)) "

        driftSlider?.doubleValue = Double(Cfg.driftDepth)
        driftBadge?.stringValue = " \(Int(round(Cfg.driftDepth))) pt "

        for (idx, pill) in plowStylePills.enumerated() {
            pill.isSelectedState = (idx == Cfg.plowStyle)
        }
        plowPreviewPill?.isSelectedState = Cfg.plowLivePreview
        plowSpeedSlider?.doubleValue = Double(Cfg.plowSpeedScale)
        plowSpeedBadge?.stringValue = String(format: " %.1fx ", Cfg.plowSpeedScale)

        garlandSwitch?.isOn = Cfg.garlandsEnabled
        for (idx, pill) in presetPills.enumerated() {
            pill.isSelectedState = (idx == Cfg.garlandPreset)
        }
        twinkleSlider?.doubleValue = Double(Cfg.garlandTwinkle)
        twinkleBadge?.stringValue = " \(twinkleLabel(Cfg.garlandTwinkle)) "

        jinglePill?.isSelectedState = Cfg.jingle
        santaPill?.isSelectedState = Cfg.santaWithReindeer
        for (idx, pill) in sweepIntervalPills.enumerated() {
            pill.isSelectedState = (CGFloat(sweepOptions[idx] * 60) == Cfg.sweepInterval)
        }
        for (idx, pill) in deerIntervalPills.enumerated() {
            pill.isSelectedState = (CGFloat(reindeerOptions[idx] * 60) == Cfg.reindeerInterval)
        }
        treeSwitch?.isOn = Cfg.christmasTreesEnabled
        for (idx, pill) in treePlacementPills.enumerated() {
            pill.isSelectedState = (idx == Cfg.christmasTreePlacement)
        }
        buddySwitch?.isOn = Cfg.dockBuddyEnabled
        refreshBuddyUI()
        dockDropSwitch?.isOn = Cfg.dockHoverDropSnow
        fullscreenSwitch?.isOn = Cfg.showOverFullscreen

        let trusted = snow.dockTracker.refreshTrust()
        let needDockAX = (Cfg.snowOnDock || Cfg.christmasTreesEnabled || Cfg.dockBuddyEnabled)
        axPill?.isHidden = !needDockAX
        tipLabel?.isHidden = needDockAX
        // Without a scene (the offscreen PNG render) show what a launch would show.
        let estimated = snow.dockScene?.dockIsEstimated ?? !trusted
        if trusted || !estimated {
            axPill?.setTitle("✅ 精确贴合 Dock 已开启")
            axPill?.setTextColor(PanelTheme.titleText)
            axPill?.isSelectedState = true
        } else {
            axPill?.setTitle("🎯 精确贴合 Dock（去授权）")
            axPill?.setTextColor(NSColor(calibratedWhite: 0.08, alpha: 1.0))
            axPill?.isSelectedState = false
        }

        batteryPill?.isSelectedState = Cfg.saveBattery
        loginPill?.isSelectedState = loginEnabled()
        saverIdlePill?.setTitle(idleLabel(Cfg.screensaverIdleSeconds))
        saverIdlePill?.isSelectedState = Cfg.screensaverIdleSeconds > 0
        refreshDisplaySwitches()
        refreshMusicUI()
        refreshStatsLabels()
    }

    func rebuildTrackList() {
        guard let stack = trackListStack else { return }
        for v in stack.arrangedSubviews {
            stack.removeArrangedSubview(v)
            v.removeFromSuperview()
        }
        trackRowViews.removeAll()
        let tracks = HolidayPlayer.shared.tracks
        // 最多展示 5 首（优先展示当前播放附近），紧凑排列
        let start = max(0, min(HolidayPlayer.shared.currentIndex - 2, max(0, tracks.count - 5)))
        let end = min(tracks.count, start + 5)
        for idx in start..<end {
            let t = tracks[idx]
            let row = PillButton(title: "\(idx + 1). \(t.title)", size: 10.5, weight: .medium,
                                 bg: NSColor(calibratedWhite: 1, alpha: 0.04),
                                 activeBg: PanelTheme.accentCyan.withAlphaComponent(0.24),
                                 showDot: true, radius: 7, height: 22)
            row.onTap = { HolidayPlayer.shared.userInitiatedPlayTrack(at: idx) }
            stack.addArrangedSubview(row)
            row.widthAnchor.constraint(equalTo: stack.widthAnchor).isActive = true
            trackRowViews.append(row)
        }
    }

    func refreshMusicUI() {
        let p = HolidayPlayer.shared
        let track = p.currentTrack
        trackTitleLabel?.stringValue = track.title
        trackSubLabel?.stringValue = p.isPlaying ? "正在播放 · \(track.subtitle)" : track.subtitle
        playPausePill?.setTitle(p.isPlaying ? "⏸" : "▶")
        playPausePill?.isSelectedState = p.isPlaying
        shufflePill?.isSelectedState = p.isShuffle
        volumeSlider?.doubleValue = Double(p.volume)
        let start = max(0, min(p.currentIndex - 2, max(0, p.tracks.count - 5)))
        if trackRowViews.count != min(5, p.tracks.count) {
            rebuildTrackList()
        }
        for (offset, row) in trackRowViews.enumerated() {
            let idx = start + offset
            if p.tracks.indices.contains(idx) {
                row.setTitle("\(idx + 1). \(p.tracks[idx].title)")
                row.isSelectedState = (idx == p.currentIndex)
            }
        }
    }

    func refreshStatsLabels() {
        let fmt = NumberFormatter()
        fmt.numberStyle = .decimal
        flakesStatChip?.stringValue = fmt.string(from: NSNumber(value: Stats.shared.flakesToday)) ?? "\(Stats.shared.flakesToday)"
        snowmenStatChip?.stringValue = fmt.string(from: NSNumber(value: Stats.shared.snowmenBuilt)) ?? "\(Stats.shared.snowmenBuilt)"
        tripsStatChip?.stringValue = fmt.string(from: NSNumber(value: Stats.shared.plowTrips)) ?? "\(Stats.shared.plowTrips)"
    }

    private func snowfallLabel(_ n: Int) -> String {
        switch n {
        case ..<140: return "微雪"
        case ..<280: return "小雪"
        case ..<460: return "中雪"
        case ..<700: return "大雪"
        default: return "暴雪"
        }
    }

    private func flakeSizeLabel(_ s: CGFloat) -> String {
        switch s {
        case ..<0.75: return "细雪"
        case ..<0.95: return "轻盈"
        case ..<1.18: return "适中"
        case ..<1.42: return "蓬松"
        default: return "鹅毛"
        }
    }

    private func windLabel(_ w: CGFloat) -> String {
        if abs(w) < 0.08 { return "无风" }
        let dir = w < 0 ? "左风" : "右风"
        return abs(w) > 0.55 ? "强\(dir)" : dir
    }

    private func twinkleLabel(_ t: CGFloat) -> String {
        switch t {
        case ..<0.25: return "慢呼吸"
        case ..<0.55: return "微暖"
        case ..<0.80: return "欢快"
        default: return "派对"
        }
    }

    // MARK: - 交互动作

    func applySnowfall(_ v: Double) {
        let oldSpeed = Cfg.fallSpeed
        Cfg.targetFlakes = Int(round(v))
        snowfallBadge?.stringValue = " \(snowfallLabel(Cfg.targetFlakes)) "
        for scene in snow.scenes { scene.rescaleFlakeSpeeds(from: oldSpeed, to: Cfg.fallSpeed) }
    }

    func applyFlakeSize(_ v: Double) {
        Cfg.flakeSizeScale = CGFloat(v)
        flakeSizeBadge?.stringValue = " \(flakeSizeLabel(Cfg.flakeSizeScale)) "
    }

    func applyWind(_ raw: Double) {
        var v = CGFloat(raw)
        if abs(v) < 0.05 { v = 0; windSlider?.doubleValue = 0 }
        Cfg.windBias = v
        windBadge?.stringValue = " \(windLabel(v)) "
    }

    func applyDrift(_ v: Double) {
        Cfg.driftDepth = CGFloat(round(v))
        driftBadge?.stringValue = " \(Int(Cfg.driftDepth)) pt "
        for scene in snow.scenes { scene.syncDriftDepth() }
    }

    func applyTwinkle(_ v: Double) {
        Cfg.garlandTwinkle = CGFloat(v)
        twinkleBadge?.stringValue = " \(twinkleLabel(Cfg.garlandTwinkle)) "
    }

    func applyPlowSpeed(_ v: Double) {
        Cfg.plowSpeedScale = CGFloat(v)
        plowSpeedBadge?.stringValue = String(format: " %.1fx ", Cfg.plowSpeedScale)
        let live = snow.scenes.filter { !$0.isPaused }
        if Cfg.plowLivePreview, !live.isEmpty {
            for scene in live { scene.updatePlowSpeedLive(spawnIfIdle: false) }
            speedPreviewTimer?.invalidate()
            speedPreviewTimer = Timer.scheduledTimer(withTimeInterval: 0.32, repeats: false) { [weak self] _ in
                Task { @MainActor [weak self] in
                    guard let self = self, Cfg.plowLivePreview else { return }
                    for scene in self.snow.scenes where !scene.isPaused { scene.updatePlowSpeedLive(spawnIfIdle: true) }
                    self.refreshStatsLabels()
                }
            }
        }
    }

    func addTreeNow() {
        // One tree on every display that is snowing right now.
        let live = snow.scenes.filter { !$0.isPaused }
        guard !live.isEmpty else { return }
        for scene in live { scene.addExtraTree() }
        treeSwitch?.isOn = true
    }

    func clearTreesNow() {
        for scene in snow.scenes { scene.clearTreesOneByOne() }
    }

    func toggleDockHoverDropSnow() {
        Cfg.dockHoverDropSnow.toggle()
        dockDropSwitch?.isOn = Cfg.dockHoverDropSnow
    }

    func startAuroraScreensaverNow() {
        closeSettings()
        auroraSaver.start()
    }

    private func idleLabel(_ sec: Int) -> String {
        if sec <= 0 { return "⏱ 关" }
        return sec < 60 ? "⏱ \(sec)秒" : "⏱ \(sec / 60)分"
    }

    func cycleScreensaverIdle() {
        let options = [0, 30, 60, 180, 300, 600]
        let idx = options.firstIndex(of: Cfg.screensaverIdleSeconds) ?? 0
        Cfg.screensaverIdleSeconds = options[(idx + 1) % options.count]
        saverIdlePill?.setTitle(idleLabel(Cfg.screensaverIdleSeconds))
        saverIdlePill?.isSelectedState = Cfg.screensaverIdleSeconds > 0
    }

    func selectPlowStyle(_ idx: Int) {
        Cfg.plowStyle = max(0, min(3, idx))
        for (i, pill) in plowStylePills.enumerated() { pill.isSelectedState = (i == Cfg.plowStyle) }
        let live = snow.scenes.filter { !$0.isPaused }
        if Cfg.plowLivePreview, !live.isEmpty {
            for scene in live { scene.previewPlowStyle() }
            refreshStatsLabels()
        }
    }

    func togglePlowLivePreview() {
        Cfg.plowLivePreview.toggle()
        plowPreviewPill?.isSelectedState = Cfg.plowLivePreview
    }

    func toggleSantaWithReindeer() {
        Cfg.santaWithReindeer.toggle()
        santaPill?.isSelectedState = Cfg.santaWithReindeer
    }

    func toggleChristmasTrees() {
        Cfg.christmasTreesEnabled.toggle()
        treeSwitch?.isOn = Cfg.christmasTreesEnabled
        for scene in snow.scenes { scene.setChristmasTrees(Cfg.christmasTreesEnabled, placement: Cfg.christmasTreePlacement) }
    }

    func selectChristmasTreePlacement(_ idx: Int) {
        Cfg.christmasTreePlacement = max(0, min(2, idx))
        if !Cfg.christmasTreesEnabled {
            Cfg.christmasTreesEnabled = true
            treeSwitch?.isOn = true
        }
        for (i, pill) in treePlacementPills.enumerated() {
            pill.isSelectedState = (i == Cfg.christmasTreePlacement)
        }
        for scene in snow.scenes { scene.setChristmasTrees(Cfg.christmasTreesEnabled, placement: Cfg.christmasTreePlacement) }
    }

    func refreshBuddyUI() {
        buddyHeaderLabel?.stringValue = "🐾 圣诞伙伴团（\(Cfg.buddyCounts.reduce(0, +))位）"
        buddySwitch?.isOn = Cfg.dockBuddyEnabled
        for (idx, chip) in buddyChips.enumerated() where Cfg.buddyCounts.indices.contains(idx) {
            chip.count = Cfg.buddyCounts[idx]
        }
    }

    func adjustBuddy(_ kind: SnowScene.BuddyKind, delta: Int) {
        // 伙伴团是整台电脑的一队：这个数是这种伙伴在各块显示器上的总数，落在哪块屏由
        // SnowCoordinator.adjustCrew 决定。− 送走一位，点中间（步长更大）送走这一种，+ 加一位；
        // 总开关关着时按 + 会重新打开，整队伙伴一起回来。
        let idx = kind.rawValue
        while Cfg.buddyCounts.count < SnowScene.BuddyKind.allCases.count { Cfg.buddyCounts.append(1) }
        guard Cfg.buddyCounts.indices.contains(idx) else { return }
        if delta > 0 {
            guard Cfg.buddyCounts[idx] < 3, Cfg.buddyCounts.reduce(0, +) < 14 else { return }
            Cfg.buddyCounts[idx] += 1
            if Cfg.dockBuddyEnabled {
                // 多出来的那一位落在人手最缺的屏上；加不上去就不留这个数。
                if !snow.adjustCrew(kind: kind, by: 1) { Cfg.buddyCounts[idx] -= 1 }
            } else {
                setDockBuddyEnabled(true)
            }
        } else if delta < 0, Cfg.buddyCounts[idx] > 0 {
            for _ in 0..<(delta < -1 ? Cfg.buddyCounts[idx] : 1) where Cfg.buddyCounts[idx] > 0 {
                Cfg.buddyCounts[idx] -= 1
                _ = snow.adjustCrew(kind: kind, by: -1)
            }
            if Cfg.buddyCounts.reduce(0, +) == 0 { setDockBuddyEnabled(false) }
        }
        Persisted.buddyCounts = Cfg.buddyCounts
        refreshBuddyUI()
    }

    func toggleDockBuddy() {
        setDockBuddyEnabled(!Cfg.dockBuddyEnabled)
    }

    /// 伙伴团总开关。关：各块屏上的伙伴一起退场；开：伙伴团回来（一位不剩时回到默认阵容）。
    func setDockBuddyEnabled(_ on: Bool) {
        guard Cfg.dockBuddyEnabled != on else { return }
        Cfg.dockBuddyEnabled = on
        if on, Cfg.buddyCounts.reduce(0, +) == 0 {
            Cfg.buddyCounts = Array(repeating: 1, count: SnowScene.BuddyKind.allCases.count)
        }
        snow.settleCrew(reason: "the crew's switch")
        Persisted.dockBuddyEnabled = on
        Persisted.buddyCounts = Cfg.buddyCounts
        refreshBuddyUI()
    }

    // MARK: - 🪂 自动串门

    /// 自动串门的四粒胶囊：0 关掉，1...3 选节奏 少 / 中 / 多（关着时顺便打开）。
    /// 和音效开关一样记下来，重启后还是这个设置。
    func selectVisitMode(_ index: Int) {
        Cfg.buddyVisitingEnabled = index > 0
        if index > 0 { Cfg.buddyVisitFrequency = min(2, index - 1) }
        Persisted.buddyVisitingEnabled = Cfg.buddyVisitingEnabled
        Persisted.buddyVisitFrequency = Cfg.buddyVisitFrequency
        snow.visitPaceChanged()
        DebugLog.log("visiting: automatic visiting \(Cfg.buddyVisitingEnabled ? "on, pace \(["少", "中", "多"][Cfg.buddyVisitFrequency])" : "off")")
        refreshVisitUI()
    }

    private func refreshVisitUI() {
        let selected = Cfg.buddyVisitingEnabled ? Cfg.buddyVisitFrequency + 1 : 0
        for (idx, pill) in visitPills.enumerated() { pill.isSelectedState = idx == selected }
    }

    /// 🪂 来一次串门：不管自动串门开没开，马上让一位伙伴去别的显示器。按钮上会显示谁去了哪块屏，
    /// 几秒后复原——降落伞从屏幕顶上飘下来要十几秒。
    private func visitNow() {
        let message: String
        if let visit = snow.sendBuddyVisitingNow() {
            message = "\(visit.kind.title) 打伞飞往 \(visit.to.display.displayName)"
        } else if snow.scenes.filter({ !$0.hasFullscreenApp }).count < 2 {
            message = "别的显示器正被全屏应用占着"
        } else {
            message = "这会儿没有能出发的伙伴，稍后再点"
        }
        DebugLog.log("visiting: \(message)")
        visitNowButton?.setTitle(message)
        visitNowReset?.cancel()
        let reset = DispatchWorkItem { [weak self] in self?.visitNowButton?.setTitle(self?.visitNowTitle ?? "") }
        visitNowReset = reset
        DispatchQueue.main.asyncAfter(deadline: .now() + 7, execute: reset)
    }

    private func activateApp() {
        if #available(macOS 14.0, *) {
            NSApp.activate()
        } else {
            NSApp.activate(ignoringOtherApps: true)
        }
    }

    func showMusicCredits() {
        closeSettings()
        let alert = NSAlert()
        alert.messageText = "内置圣诞配乐与开源鸣谢"
        alert.informativeText = HolidayPlayer.creditsText
        alert.addButton(withTitle: "好的")
        activateApp()
        alert.runModal()
    }

    func toggleShuffle() {
        HolidayPlayer.shared.isShuffle.toggle()
        shufflePill?.isSelectedState = HolidayPlayer.shared.isShuffle
    }

    func importLocalMusic() {
        closeSettings()
        let panel = NSOpenPanel()
        panel.title = "选择本地圣诞歌曲（MP3 / M4A / WAV）"
        panel.allowsMultipleSelection = true
        panel.canChooseDirectories = false
        panel.canChooseFiles = true
        panel.allowedContentTypes = [.mp3, .mpeg4Audio, .wav, .aiff, .audio]
        activateApp()
        panel.begin { res in
            if res == .OK && !panel.urls.isEmpty {
                HolidayPlayer.shared.addLocalFiles(panel.urls)
            }
        }
    }

    func toggleGarlands() {
        Cfg.garlandsEnabled.toggle()
        garlandSwitch?.isOn = Cfg.garlandsEnabled
        for scene in snow.scenes { scene.rebuildGarlands() }
    }

    func selectGarlandPreset(_ idx: Int) {
        Cfg.garlandPreset = idx
        if !Cfg.garlandsEnabled {
            Cfg.garlandsEnabled = true
            garlandSwitch?.isOn = true
        }
        for (i, pill) in presetPills.enumerated() { pill.isSelectedState = (i == idx) }
        for scene in snow.scenes { scene.rebuildGarlands() }
    }

    func toggleSnowOnWindows() {
        let next = !Cfg.snowOnWindows
        for scene in snow.scenes { scene.setSnowOnWindows(next) }
        winToggle?.isOn = next
    }

    func toggleSnowOnDock() {
        let next = !Cfg.snowOnDock
        for scene in snow.scenes { scene.setSnowOnDock(next) }
        // Snow switched back on asks for the Dock's frame right away instead of waiting for the
        // next poll.
        if next { snow.pollDock() }
        dockToggle?.isOn = next
        refreshSettingsView()
    }

    func toggleAutoClear() {
        Cfg.autoClear.toggle()
        plowToggle?.isOn = Cfg.autoClear
    }

    func toggleSnowballs() {
        Cfg.snowballsEnabled.toggle()
        ballsToggle?.isOn = Cfg.snowballsEnabled
    }

    func buildSnowmanNow() {
        for scene in snow.scenes where !scene.isPaused { scene.buildRandomSnowman() }
        refreshStatsLabels()
    }

    func shakeItOffNow() {
        for scene in snow.scenes where !scene.isPaused { scene.shakeItOff() }
    }

    func snowBurstNow() {
        for scene in snow.scenes where !scene.isPaused { scene.snowBurst() }
    }

    func selectSweepInterval(_ idx: Int) {
        guard sweepOptions.indices.contains(idx) else { return }
        Cfg.sweepInterval = CGFloat(sweepOptions[idx] * 60)
        for (i, pill) in sweepIntervalPills.enumerated() { pill.isSelectedState = (i == idx) }
    }

    func selectReindeerInterval(_ idx: Int) {
        guard reindeerOptions.indices.contains(idx) else { return }
        Cfg.reindeerInterval = CGFloat(reindeerOptions[idx] * 60)
        for (i, pill) in deerIntervalPills.enumerated() { pill.isSelectedState = (i == idx) }
    }

    func toggleShowOverFullscreen() {
        Cfg.showOverFullscreen.toggle()
        fullscreenSwitch?.isOn = Cfg.showOverFullscreen
        snow.reapplyFullscreenRule()
    }

    func toggleSaveBattery() {
        Cfg.saveBattery.toggle()
        batteryPill?.isSelectedState = Cfg.saveBattery
        snow.applyFrameRate()
    }

    @objc func quitApp() {
        Stats.shared.flush()
        closeSettings()
        NSApp.terminate(nil)
    }

    @objc func toggleLogin() {
        let on = !loginEnabled()
        loginPill?.isSelectedState = on
        DispatchQueue.global(qos: .userInitiated).async { [weak self] in
            guard let self = self else { return }
            self.setLogin(on)
            DispatchQueue.main.async {
                self.loginPill?.isSelectedState = self.loginEnabled()
            }
        }
    }

    func refreshStatusTitle() {
        let spinning = !snow.isStopped && !snow.isHiddenForFullscreenEverywhere
        statusIconView?.setSpinning(spinning, dimmed: snow.isStopped)
    }

    @objc func togglePause() {
        snow.setStopped(!snow.isStopped)
        refreshStatusTitle()
        refreshSettingsView()
    }

    @objc func sweepNow() {
        let live = snow.scenes.filter { !$0.isPaused && !$0.cleanupActive }
        guard !live.isEmpty else { return }
        snow.events.sweep(force: true, on: live)
        refreshStatsLabels()
    }

    /// 🦌 放飞: like an automatic flight, it follows the 「定时附带圣诞老人」 setting and waits for
    /// a sweep or a flyby that is still running.
    @objc func flyNow() {
        snow.flyReindeer(reason: "🦌 放飞")
    }

    /// 🎅 圣诞老人驾临: Santa himself, replacing a deer-only flight that is still crossing.
    @objc func summonSantaNow() {
        guard snow.scenes.contains(where: { !$0.isPaused }) else { return }
        snow.flyReindeer(santa: true, reason: "🎅 圣诞老人驾临")
    }

    @objc func toggleJingle() {
        Cfg.jingle.toggle()
        jinglePill?.isSelectedState = Cfg.jingle
    }

    @objc func screensChanged() {
        // A display was plugged in or out, moved, mirrored or re-modeled: match the overlays to it.
        snow.scheduleRebuild(reason: "screen parameters changed")
        snow.applyFrameRate()
    }

    // MARK: - 🖥 显示器 / 🔔 音效

    /// One row per attached display, rebuilt whenever the overlay set or the attached displays change.
    private func rebuildDisplayRows() {
        guard let stack = displayRowsStack else { return }
        for row in displayRowViews {
            stack.removeArrangedSubview(row)
            row.removeFromSuperview()
        }
        displayRowViews.removeAll()
        displaySwitches.removeAll()

        let displays = DisplayInfo.current()
        // 🪂 自动串门那两行留在卡片底部，各显示器的行插在它们上面。
        let visitAt = visitBox.flatMap { box in stack.arrangedSubviews.firstIndex { $0 === box } } ?? stack.arrangedSubviews.count
        for display in displays {
            let row = NSStackView()
            row.orientation = .horizontal
            row.alignment = .centerY
            row.spacing = 6
            let title = makeLabel(display.displayName, size: 10.5, weight: .semibold)
            title.lineBreakMode = .byTruncatingTail
            title.setContentCompressionResistancePriority(.defaultLow, for: .horizontal)
            let detail = makeLabel(display.pixelSizeLabel, size: 8.5, color: PanelTheme.subText)
            let labels = NSStackView(views: [title, detail])
            labels.orientation = .vertical
            labels.alignment = .leading
            labels.spacing = 0.5
            let toggle = ToggleSwitchView()
            toggle.onTint = PanelTheme.accentCyan
            toggle.isOn = snow.isSelected(display.id)
            toggle.onTap = { [weak self] in self?.toggleDisplay(display.id) }
            let spacer = NSView()
            spacer.setContentHuggingPriority(.defaultLow, for: .horizontal)
            row.addArrangedSubview(labels)
            row.addArrangedSubview(spacer)
            row.addArrangedSubview(toggle)
            stack.insertArrangedSubview(row, at: visitAt)
            row.widthAnchor.constraint(equalTo: stack.widthAnchor, constant: -20).isActive = true
            displayRowViews.append(row)
            displaySwitches[display.id] = toggle
        }
        // One display: nothing to choose, no card.
        displayCard?.isHidden = displays.count < 2
    }

    /// The 显示器 and 音效 switches show the current state again (a refused change stays as it was).
    private func refreshDisplaySwitches() {
        for (id, toggle) in displaySwitches { toggle.isOn = snow.isSelected(id) }
        soundEffectsSwitch?.isOn = Persisted.soundEffectsEnabled
    }

    /// 🖥 显示器 switch: snow on this display on or off, at once and for the next launch. The last
    /// remaining display stays on — there is always snow somewhere.
    private func toggleDisplay(_ displayID: CGDirectDisplayID) {
        if !snow.setDisplay(displayID, selected: !snow.isSelected(displayID)) {
            if snow.isLastActiveDisplay(displayID) { showDisplayHint("至少保留一个显示器下雪") }
        }
        refreshDisplaySwitches()
    }

    @objc private func toggleDisplayFromMenu(_ sender: NSMenuItem) {
        guard let number = sender.representedObject as? NSNumber else { return }
        toggleDisplay(number.uint32Value)
    }

    /// Says why a change was refused for a moment, then brings the plain description back.
    private func showDisplayHint(_ text: String) {
        displayHintResetWork?.cancel()
        displayHintLabel?.stringValue = text
        let work = DispatchWorkItem { [weak self] in self?.displayHintLabel?.stringValue = "选择要下雪的显示器" }
        displayHintResetWork = work
        DispatchQueue.main.asyncAfter(deadline: .now() + 2.5, execute: work)
    }

    /// 🔔 音效 switch (panel and quick menu).
    @objc private func toggleSoundEffects() {
        setSoundEffectsEnabled(!Persisted.soundEffectsEnabled)
    }

    private func setSoundEffectsEnabled(_ on: Bool) {
        Persisted.soundEffectsEnabled = on
        soundEffectsSwitch?.isOn = on
        DebugLog.log("sound: 🔔 音效 switched \(on ? "on" : "off")")
    }

    /// The overlay set changed: keep the 显示器 card — and the panel's height — up to date.
    private func overlaysChanged() {
        rebuildDisplayRows()
        guard settingsShown, let content = settingsPanel?.contentView else { return }
        refreshSettingsView()
        content.layoutSubtreeIfNeeded()
        settingsPanel?.setContentSize(content.fittingSize)
    }

    // MARK: - 开发与冒烟测试入口（只在设置 SNOWTALE_TEST_* 环境变量时生效）

    /// Test hooks exist only when a `SNOWTALE_TEST_*` variable is set; a normal launch gets none of them.
    private func startTestHooksIfNeeded() {
        testCommands = TestCommandListener { [weak self] command in self?.handleTestCommand(command) }
        // A forced flyby shortly after launch, so the log shows whether the sound gate holds.
        if let delay = LaunchOptions.testSantaDelay {
            DispatchQueue.main.asyncAfter(deadline: .now() + delay) { [weak self] in
                self?.snow.flyReindeer(santa: true, reason: "SNOWTALE_TEST_FORCE_SANTA")
            }
        }
        if let delay = LaunchOptions.testDeerDelay {
            DispatchQueue.main.asyncAfter(deadline: .now() + delay) { [weak self] in
                self?.snow.flyReindeer(santa: false, reason: "SNOWTALE_TEST_FORCE_DEER")
            }
        }
        // Pictures of what each display renders, for machines where `screencapture` is not allowed.
        if let directory = LaunchOptions.testSnapshotDirectory {
            for delay in LaunchOptions.testSnapshotDelays {
                DispatchQueue.main.asyncAfter(deadline: .now() + delay) { [weak self] in
                    self?.writeSceneSnapshots(to: directory, label: "scene-\(Int(delay))s")
                }
            }
        }
    }

    /// Writes what every overlay renders to `<directory>/<label>-<display id>.png`. It is
    /// the scene alone: the desktop under the transparent overlay is not part of it.
    private func writeSceneSnapshots(to directory: String, label: String) {
        let dir = URL(fileURLWithPath: directory, isDirectory: true)
        do {
            try FileManager.default.createDirectory(at: dir, withIntermediateDirectories: true)
        } catch {
            DebugLog.log("snapshot: could not create \(directory): \(error)")
            return
        }
        for overlay in snow.overlays {
            // Sprite Kit renders the scene into a texture on request; drawing the view itself would
            // not reach what its layer shows.
            guard let cgImage = overlay.view.texture(from: overlay.scene)?.cgImage() else {
                DebugLog.log("snapshot: no image from the scene on \(overlay.display.name)")
                continue
            }
            let rep = NSBitmapImageRep(cgImage: cgImage)
            guard let png = rep.representation(using: .png, properties: [:]) else {
                DebugLog.log("snapshot: no PNG from the scene on \(overlay.display.name)")
                continue
            }
            let file = dir.appendingPathComponent("\(label)-\(overlay.display.id).png")
            do {
                try png.write(to: file)
                DebugLog.log("snapshot: \(overlay.display.name) id=\(overlay.display.id) "
                             + "\(rep.pixelsWide)×\(rep.pixelsHigh) px, hidden=\(overlay.isHiddenForFullscreen) -> \(file.path)")
            } catch {
                DebugLog.log("snapshot: could not write \(file.path): \(error)")
            }
        }
    }

    /// Carries out a command from the smoke-test script exactly as the matching control would.
    private func handleTestCommand(_ command: TestCommand) {
        switch command {
        case .select(let ids):
            let attached = DisplayInfo.current().map(\.id)
            for id in ids where attached.contains(id) { snow.setDisplay(id, selected: true) }
            for id in attached where !ids.contains(id) { snow.setDisplay(id, selected: false) }
        case .toggle(let id):
            toggleDisplay(id)
        case .rebuild:
            snow.scheduleRebuild(reason: "test command")
        case .pause:
            snow.setStopped(true)
            refreshStatusTitle()
        case .resume:
            snow.setStopped(false)
            refreshStatusTitle()
        case .santa:
            summonSantaNow()
        case .deer:
            flyNow()
        case .sweep:
            sweepNow()
        case .sound(let on):
            setSoundEffectsEnabled(on)
        case .jingle(let on):
            Cfg.jingle = on
            jinglePill?.isSelectedState = on
        case .aurora:
            auroraSaver.start()
        case .dump(let path):
            for overlay in snow.overlays { overlay.scene.writeWindowSnowState(to: path) }
        case .snapshot(let directory):
            writeSceneSnapshots(to: directory, label: (directory as NSString).lastPathComponent)
        case .visit:
            DebugLog.log(snow.forceBuddyVisitForTest())
        case .autoVisit(let on):
            selectVisitMode(on ? Cfg.buddyVisitFrequency + 1 : 0)
        case .crew(let changes):
            // 一次一粒胶囊地加减，和面板上的操作完全一样。
            for kind in SnowScene.BuddyKind.allCases {
                guard let count = changes[kind.rawValue] else { continue }
                let step = count > Cfg.buddyCounts[kind.rawValue] ? 1 : -1
                for _ in 0..<abs(count - Cfg.buddyCounts[kind.rawValue]) { adjustBuddy(kind, delta: step) }
            }
            DebugLog.log("test: crew=\(Cfg.buddyCounts.map(String.init).joined(separator: ",")) switch=\(Cfg.dockBuddyEnabled ? "on" : "off")")
        }
        if settingsShown { refreshSettingsView() }
    }

    // MARK: - 面板截图（`WinterIsComing --render-settings-png <文件>`，仅供开发检查）

    /// Draws the settings panel into a PNG without showing any window, so the layout can be checked
    /// without touching the screen somebody is working on.
    func renderSettingsPNG(to url: URL) {
        let content = buildSettingsView()
        content.frame = NSRect(origin: .zero, size: content.fittingSize)
        content.layoutSubtreeIfNeeded()
        let size = content.bounds.size
        guard let bitmap = content.bitmapImageRepForCachingDisplay(in: content.bounds) else {
            print("settings panel: could not create a bitmap for \(size)")
            return
        }
        content.cacheDisplay(in: content.bounds, to: bitmap)
        guard let png = bitmap.representation(using: .png, properties: [:]) else {
            print("settings panel: could not encode the PNG")
            return
        }
        do {
            try png.write(to: url)
            print("settings panel: \(Int(size.width)) × \(Int(size.height)) pt -> \(url.path)")
        } catch {
            print("settings panel: could not write \(url.path): \(error)")
        }
    }
}
