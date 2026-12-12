import Cocoa
import SpriteKit

// MARK: - Transparent full-screen window + menu bar icon

/// Lets the very first click reach the scene even though this app is never the active app
final class OverlaySKView: SKView {
    override func acceptsFirstMouse(for event: NSEvent?) -> Bool { true }
}

final class OverlayWindow: NSPanel {
    // Stop macOS from pushing the window below the menu bar
    override func constrainFrameRect(_ frameRect: NSRect, to screen: NSScreen?) -> NSRect { frameRect }
}

/// 设置面板：非激活面板，不抢前台焦点；置于雪景之上（无原生弹出菜单层级冲突）
final class SettingsPanel: NSPanel {
    override var canBecomeKey: Bool { false }
    override var canBecomeMain: Bool { false }
}

// MARK: - 🎄 温馨圣诞木屋实景屏保（真实电影级壁炉圣诞树摄影 + 暖金彩灯虚化呼吸 + 炉火微光 + 景深飘雪 + 现代锁屏倒计时）

final class AuroraScreensaverScene: SKScene {
    private var t: CGFloat = 0
    private var lastT: TimeInterval = 0
    private var flakes: [(node: SKNode, vy: CGFloat, drift: CGFloat, phase: CGFloat, rotSpd: CGFloat)] = []
    private var bokehLights: [(node: SKSpriteNode, baseAlpha: CGFloat, speed: CGFloat, phase: CGFloat)] = []
    private var indoorMotes: [(node: SKSpriteNode, baseX: CGFloat, vy: CGFloat, phase: CGFloat)] = []
    private var fireGlow: SKSpriteNode?
    private var santaCooldown: CGFloat = 1.6
    private var santaDirection: CGFloat = 1
    private var sleighNode: SKNode?
    private var sleighTrailAcc: CGFloat = 0
    private var softTex: SKTexture?
    private var crystalTex: SKTexture?

    override func didMove(to view: SKView) {
        backgroundColor = NSColor(calibratedRed: 0.05, green: 0.04, blue: 0.03, alpha: 1)
        softTex = makeSoftRadialTexture()
        crystalTex = makeCrystalFlakeTexture()
        buildCozyHomeBackdrop()
        buildWarmBokehAndFireGlow()
        buildCozySnowAndMotes()
    }

    private func makeSoftRadialTexture() -> SKTexture {
        let s = 64
        let img = NSImage(size: NSSize(width: s, height: s), flipped: false) { rect in
            guard let ctx = NSGraphicsContext.current?.cgContext else { return false }
            let cols = [CGColor(red: 1, green: 1, blue: 1, alpha: 1),
                        CGColor(red: 1, green: 1, blue: 1, alpha: 0.44),
                        CGColor(red: 1, green: 1, blue: 1, alpha: 0)] as CFArray
            if let grad = CGGradient(colorsSpace: CGColorSpaceCreateDeviceRGB(), colors: cols, locations: [0, 0.36, 1]) {
                let c = CGPoint(x: rect.midX, y: rect.midY)
                ctx.drawRadialGradient(grad, startCenter: c, startRadius: 0, endCenter: c, endRadius: rect.width * 0.5, options: [])
            }
            return true
        }
        return SKTexture(image: img)
    }

    private func makeCrystalFlakeTexture() -> SKTexture {
        let s: CGFloat = 48
        let img = NSImage(size: NSSize(width: s, height: s), flipped: false) { _ in
            guard let ctx = NSGraphicsContext.current?.cgContext else { return false }
            ctx.translateBy(x: s * 0.5, y: s * 0.5)
            ctx.setStrokeColor(CGColor(red: 1.0, green: 0.98, blue: 0.94, alpha: 0.92))
            ctx.setLineCap(.round)
            for i in 0..<6 {
                ctx.saveGState()
                ctx.rotate(by: CGFloat(i) * (.pi / 3.0))
                ctx.setLineWidth(1.8)
                ctx.move(to: .zero); ctx.addLine(to: CGPoint(x: 0, y: 18)); ctx.strokePath()
                ctx.setLineWidth(1.3)
                ctx.move(to: CGPoint(x: 0, y: 10)); ctx.addLine(to: CGPoint(x: -5.5, y: 14.5))
                ctx.move(to: CGPoint(x: 0, y: 10)); ctx.addLine(to: CGPoint(x: 5.5, y: 14.5))
                ctx.strokePath()
                ctx.restoreGState()
            }
            return true
        }
        return SKTexture(image: img)
    }

    private func buildCozyHomeBackdrop() {
        var bgImg: NSImage? = nil
        if let resURL = Bundle.main.resourceURL?.appendingPathComponent("screensaver_bg.jpg"),
           FileManager.default.fileExists(atPath: resURL.path) {
            bgImg = NSImage(contentsOf: resURL)
        } else {
            let devPath = FileManager.default.currentDirectoryPath + "/assets/screensaver_bg.jpg"
            if FileManager.default.fileExists(atPath: devPath) { bgImg = NSImage(contentsOfFile: devPath) }
        }
        if let img = bgImg {
            let tex = SKTexture(image: img)
            let sp = SKSpriteNode(texture: tex)
            let imgAspect = img.size.width / max(1, img.size.height)
            let scrAspect = size.width / max(1, size.height)
            if scrAspect > imgAspect {
                sp.size = CGSize(width: size.width, height: size.width / imgAspect)
            } else {
                sp.size = CGSize(width: size.height * imgAspect, height: size.height)
            }
            sp.position = CGPoint(x: size.width * 0.5, y: size.height * 0.5)
            sp.zPosition = 0
            addChild(sp)
            // 极克制的缓慢电影级推拉感
            sp.run(.repeatForever(.sequence([
                .scale(to: 1.045, duration: 28),
                .scale(to: 1.000, duration: 28),
            ])))
        }
    }

    /// 贴合实拍木屋圣诞树彩灯与火炉微光的柔和虚化光斑呼吸
    private func buildWarmBokehAndFireGlow() {
        guard let st = softTex else { return }

        // 火炉玻璃门内暖橘火光呼吸（画面中左下方）
        let fg = SKSpriteNode(texture: st)
        fg.size = CGSize(width: size.width * 0.16, height: size.height * 0.18)
        fg.position = CGPoint(x: size.width * 0.44, y: size.height * 0.42)
        fg.color = NSColor(calibratedRed: 1.0, green: 0.48, blue: 0.14, alpha: 1)
        fg.colorBlendFactor = 1.0
        fg.blendMode = .add
        fg.alpha = 0.24
        fg.zPosition = 4
        addChild(fg)
        fireGlow = fg

        // 圣诞树区域散落的暖金虚化光斑呼吸（中右圣诞树轮廓 + 右侧窗边串灯）
        let spots: [(CGFloat, CGFloat, CGFloat, CGFloat)] = [
            (0.64, 0.82, 46, 0.26), (0.68, 0.72, 62, 0.28), (0.61, 0.66, 54, 0.24),
            (0.73, 0.62, 66, 0.28), (0.66, 0.54, 58, 0.26), (0.76, 0.50, 72, 0.24),
            (0.58, 0.52, 52, 0.22), (0.93, 0.42, 68, 0.24), (0.96, 0.34, 54, 0.22),
        ]
        for (idx, s) in spots.enumerated() {
            let orb = SKSpriteNode(texture: st)
            orb.size = CGSize(width: s.2, height: s.2)
            orb.position = CGPoint(x: size.width * s.0, y: size.height * s.1)
            orb.color = idx % 3 == 0 ? NSColor(calibratedRed: 1.0, green: 0.90, blue: 0.56, alpha: 1)
                                     : NSColor(calibratedRed: 1.0, green: 0.78, blue: 0.36, alpha: 1)
            orb.colorBlendFactor = 1.0
            orb.blendMode = .add
            orb.alpha = s.3
            orb.zPosition = 5
            addChild(orb)
            bokehLights.append((orb, s.3, 1.3 + CGFloat(idx % 4) * 0.4, CGFloat(idx) * 1.1))
        }
    }

    private func buildCozySnowAndMotes() {
        guard let st = softTex else { return }
        // 梦幻微光尘粒 + 轻柔前景漂浮雪花
        for i in 0..<24 {
            let m = SKSpriteNode(texture: st)
            let sz = CGFloat.random(in: 4.5...11.0)
            m.size = CGSize(width: sz, height: sz)
            m.color = i % 2 == 0 ? NSColor(calibratedRed: 1.0, green: 0.90, blue: 0.58, alpha: 1)
                                 : NSColor(calibratedRed: 1.0, green: 0.76, blue: 0.38, alpha: 1)
            m.colorBlendFactor = 1.0; m.blendMode = .add
            m.alpha = CGFloat.random(in: 0.16...0.40)
            let bx = CGFloat.random(in: size.width * 0.05...size.width * 0.95)
            m.position = CGPoint(x: bx, y: CGFloat.random(in: size.height * 0.08...size.height * 0.88))
            m.zPosition = 12
            addChild(m)
            indoorMotes.append((m, bx, CGFloat.random(in: 6...15), CGFloat.random(in: 0...6.28)))
        }
        // 柔和飘雪与六瓣晶花点缀
        for i in 0..<64 {
            let layer = i % 3
            let sz: CGFloat = layer == 0 ? CGFloat.random(in: 2.5...4.5) : (layer == 1 ? CGFloat.random(in: 5.0...8.0) : CGFloat.random(in: 10...16))
            let sp = SKSpriteNode(texture: st)
            sp.size = CGSize(width: sz, height: sz)
            sp.alpha = layer == 0 ? CGFloat.random(in: 0.18...0.36) : (layer == 1 ? CGFloat.random(in: 0.28...0.52) : CGFloat.random(in: 0.10...0.20))
            sp.position = CGPoint(x: CGFloat.random(in: 0...size.width), y: CGFloat.random(in: 0...size.height))
            sp.zPosition = 15 + CGFloat(layer)
            addChild(sp)
            flakes.append((sp, CGFloat.random(in: 16...44), CGFloat.random(in: 8...20), CGFloat.random(in: 0...6.28), 0))
        }
        if let ct = crystalTex {
            for _ in 0..<14 {
                let sz = CGFloat.random(in: 11...18)
                let sp = SKSpriteNode(texture: ct)
                sp.size = CGSize(width: sz, height: sz)
                sp.alpha = CGFloat.random(in: 0.24...0.46)
                sp.position = CGPoint(x: CGFloat.random(in: 0...size.width), y: CGFloat.random(in: 0...size.height))
                sp.zPosition = 18
                addChild(sp)
                flakes.append((sp, CGFloat.random(in: 20...34), CGFloat.random(in: 10...22), CGFloat.random(in: 0...6.28), CGFloat.random(in: -0.8...0.8)))
            }
        }
    }

    private func spawnGoldenSantaSleigh() {
        guard sleighNode == nil else { return }
        let dir = santaDirection
        santaDirection = -santaDirection

        let root = SKNode()
        root.zPosition = 14
        root.setScale(0.70)
        root.xScale = dir * 0.70

        let goldStroke = NSColor(calibratedRed: 1.0, green: 0.92, blue: 0.64, alpha: 0.85)
        let goldFill = NSColor(calibratedRed: 0.18, green: 0.13, blue: 0.08, alpha: 0.68)

        let sleighP = CGMutablePath()
        sleighP.move(to: CGPoint(x: -50, y: -5)); sleighP.addLine(to: CGPoint(x: -6, y: -5))
        sleighP.addQuadCurve(to: CGPoint(x: 4, y: 2), control: CGPoint(x: 4, y: -5))
        let runner = SKShapeNode(path: sleighP); runner.strokeColor = goldStroke; runner.lineWidth = 1.8; runner.glowWidth = 2.0
        root.addChild(runner)

        let bodyP = CGMutablePath()
        bodyP.move(to: CGPoint(x: -46, y: -1)); bodyP.addQuadCurve(to: CGPoint(x: -40, y: 15), control: CGPoint(x: -48, y: 10))
        bodyP.addLine(to: CGPoint(x: -22, y: 10)); bodyP.addQuadCurve(to: CGPoint(x: -4, y: 13), control: CGPoint(x: -10, y: 6))
        bodyP.addLine(to: CGPoint(x: -8, y: -1)); bodyP.closeSubpath()
        let sb = SKShapeNode(path: bodyP); sb.fillColor = goldFill; sb.strokeColor = goldStroke; sb.lineWidth = 1.5
        root.addChild(sb)

        let santaHd = SKShapeNode(circleOfRadius: 5.5); santaHd.position = CGPoint(x: -17, y: 18)
        santaHd.fillColor = goldStroke; santaHd.strokeColor = .clear; santaHd.glowWidth = 2.0
        root.addChild(santaHd)

        let rein = CGMutablePath(); rein.move(to: CGPoint(x: -12, y: 13))
        for i in 0..<4 {
            let rx = CGFloat(22 + i * 26), ry = CGFloat(4 + (i % 2) * 4)
            rein.addLine(to: CGPoint(x: rx - 2, y: ry + 4))
            let deer = SKNode(); deer.position = CGPoint(x: rx, y: ry)
            let torso = SKShapeNode(ellipseOf: CGSize(width: 16, height: 8))
            torso.fillColor = goldFill; torso.strokeColor = goldStroke; torso.lineWidth = 1.4
            deer.addChild(torso)
            let lp = CGMutablePath()
            lp.move(to: CGPoint(x: 5, y: 2)); lp.addLine(to: CGPoint(x: 10, y: 9)); lp.addLine(to: CGPoint(x: 14, y: 8))
            lp.move(to: CGPoint(x: 9, y: 9)); lp.addLine(to: CGPoint(x: 7, y: 15))
            lp.move(to: CGPoint(x: -6, y: -3)); lp.addLine(to: CGPoint(x: -11, y: -9))
            lp.move(to: CGPoint(x: 5, y: -3)); lp.addLine(to: CGPoint(x: 11, y: -8))
            let limbs = SKShapeNode(path: lp); limbs.strokeColor = goldStroke; limbs.lineWidth = 1.4; limbs.lineCap = .round
            deer.addChild(limbs)
            if i == 3 {
                let nose = SKShapeNode(circleOfRadius: 2.5); nose.position = CGPoint(x: 15, y: 8)
                nose.fillColor = NSColor(calibratedRed: 1.0, green: 0.24, blue: 0.24, alpha: 1); nose.strokeColor = .clear; nose.glowWidth = 5.0
                deer.addChild(nose)
            }
            deer.run(.repeatForever(.sequence([.moveBy(x: 0, y: 3, duration: 0.32), .moveBy(x: 0, y: -3, duration: 0.32)])))
            root.addChild(deer)
        }
        let rLine = SKShapeNode(path: rein); rLine.strokeColor = NSColor(calibratedRed: 1, green: 0.90, blue: 0.56, alpha: 0.55); rLine.lineWidth = 1.0
        root.addChild(rLine)

        let startX = dir > 0 ? -150 : size.width + 150
        let endX   = dir > 0 ? size.width + 150 : -150
        let baseY  = size.height * CGFloat.random(in: 0.58...0.68)
        root.position = CGPoint(x: startX, y: baseY)
        addChild(root)
        sleighNode = root

        let flight = SKAction.customAction(withDuration: 11.0) { node, elapsed in
            let p = elapsed / 11.0
            let x = startX + (endX - startX) * p
            let y = baseY + sin(p * .pi) * 44 + sin(p * .pi * 4) * 5
            node.position = CGPoint(x: x, y: y)
        }
        root.run(.sequence([flight, .run { [weak self] in self?.sleighNode = nil }, .removeFromParent()]))
    }

    override func update(_ currentTime: TimeInterval) {
        if lastT == 0 { lastT = currentTime }
        let dt = CGFloat(min(currentTime - lastT, 1.0 / 20.0))
        lastT = currentTime
        t += dt

        fireGlow?.alpha = 0.20 + 0.10 * sin(t * 6.2) + 0.05 * cos(t * 10.4)
        for l in bokehLights {
            l.node.alpha = l.baseAlpha * (0.55 + 0.52 * sin(t * l.speed + l.phase))
        }
        for m in indoorMotes {
            var p = m.node.position
            p.y += m.vy * dt
            p.x = m.baseX + sin(t * 0.75 + m.phase) * 18
            if p.y > size.height * 0.92 { p.y = size.height * 0.08 }
            m.node.position = p
        }
        for f in flakes {
            var pos = f.node.position
            pos.y -= f.vy * dt
            pos.x += (sin(t * 0.75 + f.phase) * f.drift + 6) * dt
            if pos.y < -22 { pos.y = size.height + 22; pos.x = CGFloat.random(in: 0...size.width) }
            if pos.x > size.width + 22 { pos.x = -22 }
            f.node.position = pos
            if f.rotSpd != 0 { f.node.zRotation += f.rotSpd * dt }
        }
        if let sl = sleighNode, let st = softTex {
            sleighTrailAcc += dt
            if sleighTrailAcc >= 0.06 {
                sleighTrailAcc = 0
                let spark = SKSpriteNode(texture: st)
                let sz = CGFloat.random(in: 4...8)
                spark.size = CGSize(width: sz, height: sz)
                spark.color = NSColor(calibratedRed: 1.0, green: 0.88, blue: 0.48, alpha: 1)
                spark.colorBlendFactor = 1.0; spark.blendMode = .add; spark.alpha = 0.80
                spark.position = CGPoint(x: sl.position.x - (sl.xScale > 0 ? 32 : -32) + CGFloat.random(in: -8...8),
                                         y: sl.position.y + CGFloat.random(in: -6...8))
                spark.zPosition = 13.5
                addChild(spark)
                spark.run(.sequence([
                    .group([.moveBy(x: CGFloat.random(in: -18...18), y: CGFloat.random(in: -22...(-6)), duration: 1.1),
                            .fadeOut(withDuration: 1.1), .scale(to: 0.2, duration: 1.1)]),
                    .removeFromParent()
                ]))
            }
        } else {
            santaCooldown -= dt
            if santaCooldown <= 0 {
                santaCooldown = CGFloat.random(in: 15.0...22.0)
                spawnGoldenSantaSleigh()
            }
        }
    }
}

/// 现代 macOS Sonoma / Sequoia 锁屏风格大号圆润粗体时钟 + 磨砂琉璃圣诞倒计时胶囊
final class AuroraClockOverlayView: NSView {
    private let topVignette = CAGradientLayer()
    private let dateLabel = NSTextField(labelWithString: "")
    private let timeLabel = NSTextField(labelWithString: "")
    private let festivePill = NSView()
    private let festiveLabel = NSTextField(labelWithString: "")
    private let subLabel = NSTextField(labelWithString: "")
    private let hintLabel = NSTextField(labelWithString: "移动鼠标或按任意键返回桌面 · SnowTale")
    private let clockShadow: NSShadow = {
        let s = NSShadow()
        s.shadowColor = NSColor(calibratedRed: 0, green: 0, blue: 0, alpha: 0.48)
        s.shadowBlurRadius = 24
        s.shadowOffset = NSSize(width: 0, height: -5)
        return s
    }()

    private static let timeFmt: DateFormatter = {
        let f = DateFormatter(); f.dateFormat = "HH:mm"; return f
    }()
    private static let dateFmt: DateFormatter = {
        let f = DateFormatter(); f.locale = Locale(identifier: "zh_CN"); f.dateFormat = "M月d日 EEEE"; return f
    }()

    override init(frame frameRect: NSRect) {
        super.init(frame: frameRect)
        wantsLayer = true
        translatesAutoresizingMaskIntoConstraints = false

        topVignette.colors = [
            NSColor(calibratedRed: 0.02, green: 0.02, blue: 0.03, alpha: 0.46).cgColor,
            NSColor(calibratedRed: 0.02, green: 0.02, blue: 0.03, alpha: 0.14).cgColor,
            NSColor.clear.cgColor,
        ]
        topVignette.locations = [0.0, 0.55, 1.0]
        topVignette.startPoint = CGPoint(x: 0.5, y: 1.0)
        topVignette.endPoint = CGPoint(x: 0.5, y: 0.0)
        layer?.addSublayer(topVignette)

        let dateDesc = NSFont.systemFont(ofSize: 25, weight: .semibold).fontDescriptor.withDesign(.rounded)
        dateLabel.font = dateDesc.flatMap { NSFont(descriptor: $0, size: 25) } ?? .systemFont(ofSize: 25, weight: .semibold)
        dateLabel.alignment = .center
        dateLabel.translatesAutoresizingMaskIntoConstraints = false

        let timeDesc = NSFont.systemFont(ofSize: 138, weight: .bold).fontDescriptor.withDesign(.rounded)
        let timeFont = timeDesc.flatMap { NSFont(descriptor: $0, size: 138) } ?? .systemFont(ofSize: 138, weight: .bold)
        timeLabel.font = timeFont
        timeLabel.alignment = .center
        timeLabel.translatesAutoresizingMaskIntoConstraints = false

        festivePill.wantsLayer = true
        festivePill.layer?.backgroundColor = NSColor(calibratedRed: 0.08, green: 0.06, blue: 0.05, alpha: 0.48).cgColor
        festivePill.layer?.borderColor = NSColor(calibratedRed: 1.0, green: 0.86, blue: 0.54, alpha: 0.38).cgColor
        festivePill.layer?.borderWidth = 1.0
        festivePill.layer?.cornerRadius = 15
        festivePill.translatesAutoresizingMaskIntoConstraints = false

        let pillFontDesc = NSFont.systemFont(ofSize: 13.5, weight: .medium).fontDescriptor.withDesign(.rounded)
        festiveLabel.font = pillFontDesc.flatMap { NSFont(descriptor: $0, size: 13.5) } ?? .systemFont(ofSize: 13.5, weight: .medium)
        festiveLabel.alignment = .center
        festiveLabel.translatesAutoresizingMaskIntoConstraints = false
        festivePill.addSubview(festiveLabel)
        NSLayoutConstraint.activate([
            festiveLabel.leadingAnchor.constraint(equalTo: festivePill.leadingAnchor, constant: 16),
            festiveLabel.trailingAnchor.constraint(equalTo: festivePill.trailingAnchor, constant: -16),
            festiveLabel.topAnchor.constraint(equalTo: festivePill.topAnchor, constant: 6),
            festiveLabel.bottomAnchor.constraint(equalTo: festivePill.bottomAnchor, constant: -6),
        ])

        subLabel.font = .systemFont(ofSize: 13.5, weight: .medium)
        subLabel.alignment = .center
        subLabel.translatesAutoresizingMaskIntoConstraints = false

        hintLabel.font = .systemFont(ofSize: 12, weight: .regular)
        hintLabel.textColor = NSColor(calibratedWhite: 1.0, alpha: 0.46)
        hintLabel.alignment = .center
        hintLabel.translatesAutoresizingMaskIntoConstraints = false

        let topStack = NSStackView(views: [dateLabel, timeLabel, festivePill, subLabel])
        topStack.orientation = .vertical
        topStack.alignment = .centerX
        topStack.spacing = -4
        topStack.setCustomSpacing(8, after: timeLabel)
        topStack.setCustomSpacing(8, after: festivePill)
        topStack.translatesAutoresizingMaskIntoConstraints = false
        addSubview(topStack)
        addSubview(hintLabel)

        NSLayoutConstraint.activate([
            topStack.centerXAnchor.constraint(equalTo: centerXAnchor),
            topStack.topAnchor.constraint(equalTo: topAnchor, constant: 72),
            hintLabel.centerXAnchor.constraint(equalTo: centerXAnchor),
            hintLabel.bottomAnchor.constraint(equalTo: bottomAnchor, constant: -24),
        ])
        refresh()
    }
    required init?(coder: NSCoder) { fatalError() }

    override func layout() {
        super.layout()
        let h = bounds.height * 0.42
        topVignette.frame = CGRect(x: 0, y: bounds.height - h, width: bounds.width, height: h)
    }

    private static func christmasCountdownText(for now: Date) -> String {
        let cal = Calendar.current
        let comps = cal.dateComponents([.year, .month, .day], from: now)
        let month = comps.month ?? 12
        let day = comps.day ?? 1
        if month == 12 && day == 24 { return "🎄 平安夜快乐 · Silent Night" }
        if month == 12 && day == 25 { return "🎄 圣诞快乐 · Merry Christmas" }
        let year = comps.year ?? 2026
        let targetYear = (month == 12 && day > 25) ? year + 1 : year
        var target = DateComponents(); target.year = targetYear; target.month = 12; target.day = 25
        let startToday = cal.startOfDay(for: now)
        if let xmas = cal.date(from: target),
           let days = cal.dateComponents([.day], from: startToday, to: xmas).day, days > 0 {
            return "🎄 距离圣诞节还有 \(days) 天  ·  Merry Christmas"
        }
        return "🎄 温馨圣诞木屋 · SnowTale"
    }

    func refresh() {
        let now = Date()
        let dateStr = Self.dateFmt.string(from: now)
        dateLabel.attributedStringValue = NSAttributedString(string: dateStr, attributes: [
            .font: dateLabel.font as Any,
            .foregroundColor: NSColor(calibratedWhite: 0.99, alpha: 0.94),
            .shadow: clockShadow,
            .kern: 0.6,
        ])
        let timeStr = Self.timeFmt.string(from: now)
        timeLabel.attributedStringValue = NSAttributedString(string: timeStr, attributes: [
            .font: timeLabel.font as Any,
            .foregroundColor: NSColor(calibratedWhite: 0.99, alpha: 0.96),
            .shadow: clockShadow,
            .kern: -4.0,
        ])
        let pillStr = Self.christmasCountdownText(for: now)
        festiveLabel.attributedStringValue = NSAttributedString(string: pillStr, attributes: [
            .font: festiveLabel.font as Any,
            .foregroundColor: NSColor(calibratedRed: 1.0, green: 0.93, blue: 0.74, alpha: 0.96),
            .kern: 0.4,
        ])
        let musicText = HolidayPlayer.shared.isPlaying ? "♫  \(HolidayPlayer.shared.currentTrack.title)" : ""
        subLabel.attributedStringValue = NSAttributedString(string: musicText, attributes: [
            .font: subLabel.font as Any,
            .foregroundColor: NSColor(calibratedRed: 0.88, green: 0.96, blue: 1.0, alpha: 0.90),
            .shadow: clockShadow,
        ])
    }
}

/// The aurora screensaver: one window per attached display, so no desktop stays visible next to it.
/// The clock is shown on the main display only, as before.
@MainActor final class AuroraScreensaverController {
    private struct AuroraLayer {
        let panel: NSPanel
        let clock: AuroraClockOverlayView?
    }

    private var layers: [AuroraLayer] = []
    private var clockOverlay: AuroraClockOverlayView?
    private var clockTimer: Timer?
    private var eventMonitors: [Any] = []
    private var startMouse = CGPoint.zero
    private var openTime: TimeInterval = 0
    private var cursorHidden = false
    var isActive: Bool { !layers.isEmpty }

    func start() {
        guard layers.isEmpty else { return }
        let screens = DisplayInfo.current()
        guard !screens.isEmpty else { return }

        var opened: [AuroraLayer] = []
        for display in screens {
            let layer = makeLayer(on: display)
            opened.append(layer)
            if display.isMain { clockOverlay = layer.clock }
        }
        layers = opened
        DebugLog.log("aurora screensaver: covering \(layers.count) display(s)")

        clockTimer?.invalidate()
        clockTimer = Timer.scheduledTimer(timeInterval: 1.0, target: self, selector: #selector(tickClock), userInfo: nil, repeats: true)
        startMouse = NSEvent.mouseLocation
        openTime = CACurrentMediaTime()
        if !cursorHidden {
            NSCursor.hide()
            cursorHidden = true
        }

        for layer in layers {
            NSAnimationContext.runAnimationGroup { ctx in
                ctx.duration = 0.45
                layer.panel.animator().alphaValue = 1.0
            }
        }

        let mask: NSEvent.EventTypeMask = [.mouseMoved, .leftMouseDown, .rightMouseDown, .keyDown]
        if let gm = NSEvent.addGlobalMonitorForEvents(matching: mask, handler: { [weak self] ev in
            self?.handleExitEvent(ev)
        }) { eventMonitors.append(gm) }
        if let lm = NSEvent.addLocalMonitorForEvents(matching: mask, handler: { [weak self] ev in
            self?.handleExitEvent(ev)
            return nil
        }) { eventMonitors.append(lm) }
    }

    private func makeLayer(on display: DisplayInfo) -> AuroraLayer {
        let p = NSPanel(contentRect: display.frame, styleMask: [.borderless, .nonactivatingPanel],
                        backing: .buffered, defer: false)
        // Closed explicitly in `stop()`; under ARC a window must not release itself as well.
        p.isReleasedWhenClosed = false
        p.level = NSWindow.Level(rawValue: NSWindow.Level.screenSaver.rawValue + 5)
        p.collectionBehavior = [.canJoinAllSpaces, .fullScreenAuxiliary, .ignoresCycle]
        p.isOpaque = true
        p.backgroundColor = .black
        p.alphaValue = 0

        let container = NSView(frame: NSRect(origin: .zero, size: display.frame.size))
        let sk = SKView(frame: container.bounds)
        sk.autoresizingMask = [.width, .height]
        sk.preferredFramesPerSecond = 60
        let sc = AuroraScreensaverScene(size: display.frame.size)
        sc.scaleMode = .resizeFill
        sk.presentScene(sc)
        container.addSubview(sk)

        var clock: AuroraClockOverlayView? = nil
        if display.isMain {
            let overlay = AuroraClockOverlayView(frame: container.bounds)
            container.addSubview(overlay)
            NSLayoutConstraint.activate([
                overlay.topAnchor.constraint(equalTo: container.topAnchor),
                overlay.bottomAnchor.constraint(equalTo: container.bottomAnchor),
                overlay.leadingAnchor.constraint(equalTo: container.leadingAnchor),
                overlay.trailingAnchor.constraint(equalTo: container.trailingAnchor),
            ])
            clock = overlay
        }

        p.contentView = container
        p.setFrame(display.frame, display: true)
        p.orderFrontRegardless()
        return AuroraLayer(panel: p, clock: clock)
    }

    @objc private func tickClock() {
        clockOverlay?.refresh()
    }

    private func handleExitEvent(_ ev: NSEvent) {
        guard CACurrentMediaTime() - openTime > 0.65 else { return }
        if ev.type == .mouseMoved {
            let cur = NSEvent.mouseLocation
            if hypot(cur.x - startMouse.x, cur.y - startMouse.y) < 16 { return }
        }
        stop()
    }

    func stop() {
        if cursorHidden {
            NSCursor.unhide()
            cursorHidden = false
        }
        clockTimer?.invalidate()
        clockTimer = nil
        clockOverlay = nil
        for m in eventMonitors { NSEvent.removeMonitor(m) }
        eventMonitors.removeAll()
        let closing = layers
        layers = []
        // Each window fades out on its own and is then closed for good.
        for layer in closing {
            let p = layer.panel
            NSAnimationContext.runAnimationGroup({ ctx in
                ctx.duration = 0.28
                p.animator().alphaValue = 0
            }, completionHandler: {
                Task { @MainActor in
                    p.contentView?.subviews.compactMap { $0 as? SKView }.forEach { $0.isPaused = true }
                    p.orderOut(nil)
                    p.close()
                }
            })
        }
    }
}
