import Cocoa

// MARK: - 参数设置（随便改）

enum Cfg {
    static var targetFlakes = 340            // 同时飘落的雪花数量（40...950）
    static var flakeSizeScale: CGFloat = 1.0 // 雪花大小倍率（0.55...1.65）
    static var windBias: CGFloat = 0         // 风力风向偏移（-1.0 左风 ... +1.0 右风）
    static var driftDepth: CGFloat = 24      // 底部最大积雪厚度（pt，10...48）
    static var windowPileMax: CGFloat { max(8, driftDepth * 0.68) }
    static var dockPileMax: CGFloat { max(10, driftDepth * 0.85) }
    static var groundPileMax: CGFloat { driftDepth }

    static let colW: CGFloat = 3             // 积雪高度图每一列的宽度（像素）
    static let gravity: CGFloat = 900        // 雪滑落时的重力
    static var pollInterval: Double { saveBattery ? 1.0 / 15.0 : 1.0 / 30.0 }
    static let maxClumps = 900               // 同时存在的下落雪团上限
    static let dockPad: CGFloat = 10         // 图标区域两侧延伸至 Dock 顶面圆角边缘
    static let dockTopOffset: CGFloat = -1   // 雪浮在程序坞上方就调小，陷进程序坞里就调大
    static var intensityFraction: CGFloat {  // 0.0 (微雪 40) ... 1.0 (暴雪 950)
        max(0, min(1, CGFloat(targetFlakes - 40) / 910.0))
    }
    static var fallSpeed: CGFloat {          // 下落速度随雪势联动（微雪 1.15x ... 暴雪 3.10x）
        1.15 + intensityFraction * 1.95
    }
    static var gustScale: CGFloat {          // 阵风起伏随雪势联动（微雪 0.75x ... 暴雪 1.85x）
        0.75 + intensityFraction * 1.10
    }
    static let flakesInFront = true          // 部分最小的雪花落在窗口前面，这样能落到程序坞上
    static let inFrontFraction: CGFloat = 0.45 // 最小那一层里落在最前面的比例（0...1）
    static let ballStartRadius: CGFloat = 3  // 新雪球的起始半径
    static let ballMaxRadius: CGFloat = 28   // 雪球长到这个尺寸就不再变大
    static let maxBalls = 20                 // 停放着的雪球超过这个数量时，被移除最旧的那些
    static let dockGain: CGFloat = 3.0       // 落到程序坞上的雪按这个倍数计算，好让它堆得起来

    static var snowOnWindows = true          // 窗口顶部积雪
    static var snowOnDock = true             // 程序坞积雪
    static var dockHoverDropSnow = false     // Dock 图标放大时是否震落 Dock 积雪与雪球（默认关闭，平滑跟随）
    static var autoClear = true              // 地面堆满时是否让铲雪车自动出动
    static var snowballsEnabled = true       // 雪球与雪人交互开关
    static var dockBuddyEnabled = true       // 圣诞伙伴团总开关
    // 伙伴团是整台电脑的一队：这里是每种伙伴在各块显示器上的总数（不是每块屏各一份）。
    // 0小狗 / 1企鹅 / 2麋鹿 / 3姜饼人 / 4北极熊 / 5小精灵（各自 0...3），由 SnowCoordinator 分配到各块屏。
    static var buddyCounts: [Int] = [1, 1, 1, 1, 1, 1]
    static var buddyVisitingEnabled = true   // 自动串门：伙伴自己走过相邻屏边、或打降落伞去别的显示器
    static var buddyVisitFrequency = 1       // 自动串门的节奏：0 少 / 1 中 / 2 多
    static var plowStyle = 0                 // 0 经典黄 / 1 圣诞红 / 2 姜饼糖 / 3 冰晶雪
    static var plowSpeedScale: CGFloat = 1.0 // 铲雪小推车速度倍率（0.5...2.2）
    static var plowLivePreview = true        // 调配模式：点击涂装配色时实时预览推车效果
    static let cleanupThreshold: CGFloat = 0.8  // 触发铲雪车的地面堆积程度（0...1）
    static let sweepDuration: CGFloat = 7.0  // 铲雪车走完整个屏幕需要的基准秒数
    static var sweepInterval: CGFloat = 180  // 距上次清扫这么多秒后铲雪车也会自己出来

    static var garlandsEnabled = true        // 顶部彩灯串开关
    static var garlandPreset = 0             // 0 经典 / 1 暖光 / 2 冰晶 / 3 糖果
    static var garlandTwinkle: CGFloat = 0.45 // 闪烁速度（0 慢呼吸 ... 1 派对快闪）

    static var christmasTreesEnabled = true  // Dock / 屏幕底部圣诞树装饰开关
    static var christmasTreePlacement = 0    // 0 仅 Dock 两侧 / 1 仅屏幕底部 / 2 Dock + 底部

    static var showOverFullscreen = true     // 在全屏应用上方下雪
    static var saveBattery = false           // 省电模式（降帧并减少雪花数）
    static var screensaverIdleSeconds = 0    // 圣诞屏保空闲自动触发秒数（0=仅手动，30/60/180/300/600）

    static var reindeerInterval: CGFloat = 600  // 驯鹿多久飞过一次
    static var jingle = false                // 驯鹿飞过时是否响铃儿响叮当
    static var santaWithReindeer = true      // 圣诞老人驾驭驯鹿雪橇开关
    static let reindeerFlightDuration: CGFloat = 9.0  // 驯鹿一次飞过的秒数

    static var effectiveTargetFlakes: Int {
        saveBattery ? min(targetFlakes, 140) : targetFlakes
    }
}

@MainActor final class Stats {
    static let shared = Stats()
    var flakesToday: Int = 0
    var snowmenBuilt: Int = 0
    var plowTrips: Int = 0
    private var dayKey: String = ""
    private var dirty = false
    private var lastFlush = CACurrentMediaTime()

    private static let dayFmt: DateFormatter = {
        let f = DateFormatter()
        f.dateFormat = "yyyy-MM-dd"
        return f
    }()

    private init() {
        let ud = UserDefaults.standard
        let today = Self.dayFmt.string(from: Date())
        let savedDay = ud.string(forKey: "wic_stats_day") ?? today
        dayKey = today
        flakesToday = (savedDay == today) ? ud.integer(forKey: "wic_flakes_today") : 0
        snowmenBuilt = ud.integer(forKey: "wic_snowmen_built")
        plowTrips = ud.integer(forKey: "wic_plow_trips")
    }

    func rollDayIfNeeded() {
        let today = Self.dayFmt.string(from: Date())
        if today != dayKey {
            dayKey = today
            flakesToday = 0
            dirty = true
        }
    }

    func addFlakeLanded() {
        rollDayIfNeeded()
        flakesToday += 1
        dirty = true
        if CACurrentMediaTime() - lastFlush > 2.5 { flush() }
    }

    func addSnowman() {
        snowmenBuilt += 1
        dirty = true
        flush()
    }

    func addPlowTrip() {
        plowTrips += 1
        dirty = true
        flush()
    }

    func flush() {
        guard dirty else { return }
        // A smoke-test run (`SNOWTALE_TEST_*`) keeps its numbers to itself.
        guard !LaunchOptions.isTestRun else { return }
        dirty = false
        lastFlush = CACurrentMediaTime()
        let ud = UserDefaults.standard
        ud.set(dayKey, forKey: "wic_stats_day")
        ud.set(flakesToday, forKey: "wic_flakes_today")
        ud.set(snowmenBuilt, forKey: "wic_snowmen_built")
        ud.set(plowTrips, forKey: "wic_plow_trips")
    }
}

// MARK: - Find the Dock (uses macOS CoreDock live geometry, with Accessibility fallback)

private typealias CoreDockGetRectFn = @convention(c) (UnsafeMutablePointer<CGRect>) -> Void
private typealias CoreDockGetOrientationFn = @convention(c) (UnsafeMutablePointer<Int32>, UnsafeMutablePointer<Int32>) -> Void

private let dynamicCoreDockGetRect: CoreDockGetRectFn? = {
    let rtldDefault = UnsafeMutableRawPointer(bitPattern: -2)
    guard let sym = dlsym(rtldDefault, "CoreDockGetRect") else { return nil }
    return unsafeBitCast(sym, to: CoreDockGetRectFn.self)
}()

private let dynamicCoreDockGetOrientation: CoreDockGetOrientationFn? = {
    let rtldDefault = UnsafeMutableRawPointer(bitPattern: -2)
    guard let sym = dlsym(rtldDefault, "CoreDockGetOrientationAndPinning") else { return nil }
    return unsafeBitCast(sym, to: CoreDockGetOrientationFn.self)
}()

@MainActor final class DockTracker {
    private(set) var isTrusted = false
    private var warned = false
    private var fetching = false
    private let queue = DispatchQueue(label: "winter.dock-tracker", qos: .utility)

    init() {
        isTrusted = AXIsProcessTrusted()
    }

    @discardableResult
    func refreshTrust() -> Bool {
        isTrusted = AXIsProcessTrusted()
        return isTrusted
    }

    func requestTrustAndOpenSettings() {
        if refreshTrust() { return }
        let opts = ["AXTrustedCheckOptionPrompt": true] as CFDictionary
        isTrusted = AXIsProcessTrustedWithOptions(opts)
        if isTrusted { return }
        if let url = URL(string: "x-apple.systempreferences:com.apple.preference.security?Privacy_Accessibility") {
            NSWorkspace.shared.open(url)
        }
    }

    private static var autoHideCheckedAt: CFTimeInterval = 0
    private static var autoHideEnabled = false

    /// 「自动隐藏程序坞」 in System Settings. The Dock then slides away until the pointer touches the
    /// bottom edge. Every Dock poll asks this, so the preference is read at most twice a second.
    static func isAutoHideEnabled() -> Bool {
        let now = CACurrentMediaTime()
        if now - autoHideCheckedAt > 0.5 {
            autoHideCheckedAt = now
            let value = CFPreferencesCopyAppValue("autohide" as CFString, "com.apple.dock" as CFString)
            autoHideEnabled = (value as? NSNumber)?.boolValue ?? false
        }
        return autoHideEnabled
    }

    /// Asynchronously query the Dock icon area frame so Accessibility IPC never blocks the 60fps main loop.
    func fetchFrame(_ completion: @escaping @MainActor (CGRect?, String, Bool) -> Void) {
        guard !fetching else { return }
        fetching = true
        let wasWarned = warned
        queue.async { [weak self] in
            let (rect, err, nowTrusted, shouldWarn) = Self.queryFrame(wasWarned: wasWarned)
            Task { @MainActor in
                guard let self = self else { return }
                self.fetching = false
                self.isTrusted = nowTrusted
                if shouldWarn {
                    self.warned = true
                    print("❄︎ 想精确贴合程序坞：请到「系统设置 → 隐私与安全性 → 辅助功能」勾选本应用（目前将按屏幕底部估算程序坞区域）。")
                }
                completion(rect, err, nowTrusted)
            }
        }
    }

    /// Frame of the outer Dock glass pill (global macOS coordinates, origin top-left); nil if unavailable or not bottom Dock
    nonisolated private static func queryFrame(wasWarned: Bool) -> (CGRect?, String, Bool, Bool) {
        if let getRect = dynamicCoreDockGetRect, let getOri = dynamicCoreDockGetOrientation {
            var cdRect = CGRect.zero
            var ori: Int32 = 0
            var pin: Int32 = 0
            getRect(&cdRect)
            getOri(&ori, &pin)
            // ori == 2 means bottom Dock; cdRect is the exact live outer Dock pill frame (no permissions needed)
            if ori == 2, cdRect.width > 60, cdRect.height > 16 {
                return (cdRect, "", true, false)
            }
        }

        let isTrusted = AXIsProcessTrusted()
        if !isTrusted {
            return (nil, "未获得辅助功能权限", false, !wasWarned)
        }
        guard let dock = NSRunningApplication.runningApplications(withBundleIdentifier: "com.apple.dock").first else {
            return (nil, "未找到程序坞进程", true, false)
        }
        let axApp = AXUIElementCreateApplication(dock.processIdentifier)
        var childrenRef: CFTypeRef?
        let err = AXUIElementCopyAttributeValue(axApp, kAXChildrenAttribute as CFString, &childrenRef)
        guard err == .success, let children = childrenRef as? [AXUIElement] else {
            return (nil, "无法读取程序坞子元素（AXError \(err.rawValue)）", true, false)
        }
        var roles: [String] = []
        for child in children {
            var roleRef: CFTypeRef?
            AXUIElementCopyAttributeValue(child, kAXRoleAttribute as CFString, &roleRef)
            let role = (roleRef as? String) ?? "?"
            roles.append(role)
            guard role == kAXListRole else { continue }
            var posRef: CFTypeRef?
            var sizeRef: CFTypeRef?
            guard AXUIElementCopyAttributeValue(child, kAXPositionAttribute as CFString, &posRef) == .success,
                  AXUIElementCopyAttributeValue(child, kAXSizeAttribute as CFString, &sizeRef) == .success,
                  let pv = posRef, let sv = sizeRef,
                  CFGetTypeID(pv) == AXValueGetTypeID(), CFGetTypeID(sv) == AXValueGetTypeID() else { continue }
            var pos = CGPoint.zero
            var sz = CGSize.zero
            AXValueGetValue(pv as! AXValue, .cgPoint, &pos)
            AXValueGetValue(sv as! AXValue, .cgSize, &sz)
            return (CGRect(x: pos.x - Cfg.dockPad, y: pos.y, width: sz.width + 2 * Cfg.dockPad, height: sz.height), "", true, false)
        }
        return (nil, "程序坞子元素中没有 AXList（角色：\(roles)）", true, false)
    }
}
