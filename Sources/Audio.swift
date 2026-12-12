import Cocoa
import AVFoundation

/// The synthesized sound effects: the reindeer's bells and Santa's chime. Both stay silent until
/// the user switches on 「🔔 音效」, so no flyby, gift or easter egg can make a sound on its own.
@MainActor final class Jingle {
    static let shared = Jingle()
    private var engine: AVAudioEngine?
    private var player: AVAudioPlayerNode?

    private init() {}

    /// 驯鹿飞过时的铃铛
    func play() {
        let sound = "reindeer bells"
        guard soundEffectsAllowed(sound) else { return }
        let sampleRate = 44_100.0
        let length = 2.1
        guard let format = AVAudioFormat(standardFormatWithSampleRate: sampleRate, channels: 1) else { return }
        let frameCount = AVAudioFrameCount(sampleRate * length)
        guard let buffer = AVAudioPCMBuffer(pcmFormat: format, frameCapacity: frameCount),
              let samples = buffer.floatChannelData?[0] else { return }
        buffer.frameLength = frameCount

        let notes: [(start: Double, duration: Double)] = [
            (0.00, 0.24), (0.30, 0.24), (0.60, 0.36),
            (1.08, 0.24), (1.38, 0.24), (1.68, 0.36),
        ]
        let frequency = 659.25
        for i in 0..<Int(frameCount) {
            let time = Double(i) / sampleRate
            var value = 0.0
            for note in notes {
                let age = time - note.start
                guard age >= 0, age < note.duration else { continue }
                let attack = min(1, age / 0.008)
                let decay = exp(-7 * age / note.duration)
                let phase = 2 * Double.pi * frequency * age
                let bell = sin(phase) + 0.38 * sin(phase * 2.03) + 0.18 * sin(phase * 3.91)
                value += 0.11 * attack * decay * bell
            }
            samples[i] = Float(value)
        }

        let audioEngine: AVAudioEngine
        let audioPlayer: AVAudioPlayerNode
        if let engine = engine, let player = player {
            audioEngine = engine
            audioPlayer = player
        } else {
            audioEngine = AVAudioEngine()
            audioPlayer = AVAudioPlayerNode()
            audioEngine.attach(audioPlayer)
            audioEngine.connect(audioPlayer, to: audioEngine.mainMixerNode, format: format)
            engine = audioEngine
            player = audioPlayer
        }
        do {
            if !audioEngine.isRunning { try audioEngine.start() }
            audioPlayer.stop()
            audioPlayer.scheduleBuffer(buffer, at: nil, options: .interrupts, completionHandler: nil)
            audioPlayer.play()
            audioEngine.mainMixerNode.outputVolume = LaunchOptions.testMuted ? 0 : 1
            DebugLog.log("sound: \(sound) playing\(LaunchOptions.testMuted ? " (muted by SNOWTALE_TEST_MUTE)" : ""), audio engine running=\(audioEngine.isRunning), player playing=\(audioPlayer.isPlaying)")
        } catch {
            // Audio is optional; unavailable output stays silent.
            DebugLog.log("sound: \(sound) could not start, audio engine error: \(error)")
        }
    }

    /// The one gate for every synthesized sound. Off until the user opts in through 「🔔 音效」.
    private func soundEffectsAllowed(_ sound: String) -> Bool {
        guard Persisted.soundEffectsEnabled else {
            DebugLog.log("sound: \(sound) skipped (🔔 音效 is off)")
            return false
        }
        return true
    }

    /// 圣诞老人登场专属欢快钟琴与雪橇铃铛和弦音效
    func playSantaArrival() {
        let sound = "Santa chime"
        guard soundEffectsAllowed(sound) else { return }
        let sampleRate = 44100.0
        let duration = 2.4
        let frameCount = AVAudioFrameCount(sampleRate * duration)
        guard let format = AVAudioFormat(standardFormatWithSampleRate: sampleRate, channels: 1),
              let buffer = AVAudioPCMBuffer(pcmFormat: format, frameCapacity: frameCount),
              let samples = buffer.floatChannelData?[0] else { return }
        buffer.frameLength = frameCount

        // 欢快圣诞钟琴上行琶音 (C5-E5-G5-C6-E6) + 雪橇金铃轻响
        let chimeNotes: [(start: Double, dur: Double, freq: Double)] = [
            (0.00, 0.45, 523.25), (0.14, 0.45, 659.25), (0.28, 0.50, 783.99),
            (0.42, 0.65, 1046.50), (0.62, 0.85, 1318.51),
            (0.95, 0.35, 783.99), (1.12, 0.40, 1046.50), (1.30, 0.85, 1567.98),
        ]
        for i in 0..<Int(frameCount) {
            let time = Double(i) / sampleRate
            var v = 0.0
            for n in chimeNotes {
                let age = time - n.start
                guard age >= 0, age < n.dur else { continue }
                let att = min(1.0, age / 0.006)
                let dec = exp(-5.2 * age / n.dur)
                let p = 2 * Double.pi * n.freq * age
                let bell = sin(p) + 0.36 * sin(p * 2.01) + 0.16 * sin(p * 3.96)
                v += 0.10 * att * dec * bell
            }
            // 细碎清脆的雪橇银铃高频泛音
            let jingleEnv = exp(-1.2 * time) * (0.5 + 0.5 * sin(2 * Double.pi * 7.5 * time))
            let shimmer = sin(2 * Double.pi * 2637.0 * time) * 0.018 + sin(2 * Double.pi * 3136.0 * time) * 0.014
            samples[i] = Float(max(-0.85, min(0.85, v + shimmer * jingleEnv)))
        }

        let audioEngine: AVAudioEngine
        let audioPlayer: AVAudioPlayerNode
        if let engine = engine, let player = player {
            audioEngine = engine; audioPlayer = player
        } else {
            audioEngine = AVAudioEngine()
            audioPlayer = AVAudioPlayerNode()
            audioEngine.attach(audioPlayer)
            audioEngine.connect(audioPlayer, to: audioEngine.mainMixerNode, format: format)
            engine = audioEngine; player = audioPlayer
        }
        do {
            if !audioEngine.isRunning { try audioEngine.start() }
            audioPlayer.stop()
            audioPlayer.scheduleBuffer(buffer, at: nil, options: .interrupts, completionHandler: nil)
            audioPlayer.play()
            audioEngine.mainMixerNode.outputVolume = LaunchOptions.testMuted ? 0 : 1
            DebugLog.log("sound: \(sound) playing\(LaunchOptions.testMuted ? " (muted by SNOWTALE_TEST_MUTE)" : ""), audio engine running=\(audioEngine.isRunning), player playing=\(audioPlayer.isPlaying)")
        } catch {
            DebugLog.log("sound: \(sound) could not start, audio engine error: \(error)")
        }
    }
}

// MARK: - 圣诞音乐播放器（内置 CC-BY 4.0 原声录制曲目 + 本地音乐导入）

/// The music of the 🎵 card. Music begins only from a click in that card: the methods that can start
/// it are named `userInitiated…`, and the one that really starts the audio is private. Nothing else
/// in the app calls them — not the launch, a display change or a flyby. ⏮/⏭ and the end of a track
/// only continue what the user already started; adding files never plays them.
@MainActor final class HolidayPlayer: NSObject, AVAudioPlayerDelegate {
    static let shared = HolidayPlayer()

    struct Track {
        let title: String
        let subtitle: String
        let url: URL?
        let isBuiltIn: Bool
    }

    private(set) var tracks: [Track] = []
    private(set) var currentIndex = 0
    private(set) var isPlaying = false
    var isShuffle = false
    var volume: Float = 0.68 {
        didSet { filePlayer?.volume = volume }
    }
    var onStateChange: (() -> Void)?

    private var filePlayer: AVAudioPlayer?
    private let savedURLsKey = "wic_local_music_paths"

    private static let builtInDefs: [(file: String, title: String)] = [
        ("We Wish You.mp3", "We Wish You a Merry Christmas"),
        ("Jingle Bells.mp3", "Jingle Bells · 铃儿响叮当"),
        ("Deck the Halls B.mp3", "Deck the Halls · 装饰大厅"),
        ("Silent Night.mp3", "Silent Night · 平安夜"),
        ("Dance Of The Sugar Plum Fairies.mp3", "糖梅仙子舞曲"),
    ]

    static let creditsText = """
    内置圣诞音乐均为知识共享署名许可（Creative Commons: By Attribution 4.0 License）的免费商用原声曲目：

    • We Wish you a Merry Christmas
    • Jingle Bells
    • Deck the Halls B
    • Silent Night
    • Dance of the Sugar Plum Fairies

    作者：Kevin MacLeod (incompetech.com)
    许可协议：https://creativecommons.org/licenses/by/4.0/

    您也可以点击「+ 本地歌曲」导入自己电脑上的 MP3 / M4A / WAV 音频。
    """

    private override init() {
        super.init()
        for def in Self.builtInDefs {
            if let u = Self.resolveBuiltInURL(fileName: def.file) {
                tracks.append(Track(title: def.title, subtitle: "Kevin MacLeod · CC-BY 4.0", url: u, isBuiltIn: true))
            }
        }
        if tracks.isEmpty {
            tracks.append(Track(title: "未找到内置音频资源", subtitle: "请运行 make-app.sh 或点击「+ 本地歌曲」", url: nil, isBuiltIn: true))
        }
        if let paths = UserDefaults.standard.stringArray(forKey: savedURLsKey) {
            for p in paths where FileManager.default.fileExists(atPath: p) {
                let u = URL(fileURLWithPath: p)
                tracks.append(Track(title: u.deletingPathExtension().lastPathComponent,
                                    subtitle: "本地音乐", url: u, isBuiltIn: false))
            }
        }
    }

    private static func resolveBuiltInURL(fileName: String) -> URL? {
        let fm = FileManager.default
        if let res = Bundle.main.resourceURL {
            let bundled = res.appendingPathComponent("Music").appendingPathComponent(fileName)
            if fm.fileExists(atPath: bundled.path) { return bundled }
        }
        if let exeDir = Bundle.main.executableURL?.deletingLastPathComponent() {
            let local1 = exeDir.appendingPathComponent("assets/music").appendingPathComponent(fileName)
            if fm.fileExists(atPath: local1.path) { return local1 }
        }
        let cwdLocal = URL(fileURLWithPath: fm.currentDirectoryPath).appendingPathComponent("assets/music").appendingPathComponent(fileName)
        if fm.fileExists(atPath: cwdLocal.path) { return cwdLocal }
        return nil
    }

    var currentTrack: Track { tracks[max(0, min(currentIndex, tracks.count - 1))] }

    /// The ▶ / ⏸ button of the music card.
    func userInitiatedTogglePlay() {
        if isPlaying { pause() } else { startPlayingCurrentTrack() }
    }

    /// A track row of the music card was tapped.
    func userInitiatedPlayTrack(at index: Int) {
        guard tracks.indices.contains(index) else { return }
        currentIndex = index
        startPlayingCurrentTrack()
    }

    func pause() {
        isPlaying = false
        filePlayer?.pause()
        onStateChange?()
    }

    func nextTrack() {
        guard !tracks.isEmpty else { return }
        if isShuffle && tracks.count > 1 {
            var next = Int.random(in: 0..<tracks.count)
            if next == currentIndex { next = (currentIndex + 1) % tracks.count }
            currentIndex = next
        } else {
            currentIndex = (currentIndex + 1) % tracks.count
        }
        if isPlaying { startPlayingCurrentTrack() } else { onStateChange?() }
    }

    func prevTrack() {
        guard !tracks.isEmpty else { return }
        currentIndex = (currentIndex - 1 + tracks.count) % tracks.count
        if isPlaying { startPlayingCurrentTrack() } else { onStateChange?() }
    }

    func addLocalFiles(_ urls: [URL]) {
        var existing = Set(tracks.compactMap { $0.url?.path })
        var addedFirst: Int?
        for u in urls where !existing.contains(u.path) {
            existing.insert(u.path)
            if addedFirst == nil { addedFirst = tracks.count }
            tracks.append(Track(title: u.deletingPathExtension().lastPathComponent,
                                subtitle: "本地音乐", url: u, isBuiltIn: false))
        }
        UserDefaults.standard.set(tracks.filter { !$0.isBuiltIn }.compactMap { $0.url?.path }, forKey: savedURLsKey)
        // Choosing files only queues them: the first new track is selected, and the user presses ▶.
        if let first = addedFirst { currentIndex = first }
        onStateChange?()
    }

    /// The only place music begins. Being private, it is reachable only from inside this class:
    /// the `userInitiated…` methods, and ⏮/⏭ or a finished track while music is already playing.
    private func startPlayingCurrentTrack() {
        guard !tracks.isEmpty, let url = currentTrack.url else {
            isPlaying = false
            onStateChange?()
            return
        }
        if let p = filePlayer, p.url == url, !p.isPlaying {
            p.volume = volume
            p.play()
            isPlaying = true
            onStateChange?()
            return
        }
        filePlayer?.stop()
        do {
            let p = try AVAudioPlayer(contentsOf: url)
            p.delegate = self
            p.volume = volume
            p.prepareToPlay()
            filePlayer = p
            p.play()
            isPlaying = true
            DebugLog.log("music: starting \(currentTrack.title) — always from a click in the music card")
        } catch {
            isPlaying = false
        }
        onStateChange?()
    }

    nonisolated func audioPlayerDidFinishPlaying(_ player: AVAudioPlayer, successfully flag: Bool) {
        Task { @MainActor [weak self] in
            guard let self = self, self.isPlaying else { return }
            self.nextTrack()
        }
    }
}
