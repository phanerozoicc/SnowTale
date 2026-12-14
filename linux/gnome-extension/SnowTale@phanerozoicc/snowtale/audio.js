// SnowTale — music and sound effects: the five built-in Christmas tracks (Opus, in
// <extension>/music/, plus the user's own imports) through GStreamer, and the two synthesized
// chimes (Santa's arrival, the reindeer bells) whose recipes come from Sources/Audio.swift.
//
// Classic GJS module: only top-level `var` is visible to importers. This one is shell glue, not
// a scene module: it may use GLib/Gio/Gst, but it never touches actors or the scene.
//
// The object watches the settings keys `music-volume` / `music-shuffle` / `music-paths` itself;
// the preferences window steers it with the `music-*` commands (see core.js) and reads back
// `music-state` / `music-current` / `music-tracks` (chrome keys in cfg.js).

var SnowAudio = (function () {
    'use strict';

    const {GLib, Gio} = imports.gi;
    let Gst = null;
    try {
        Gst = imports.gi.Gst;
    } catch (e) {
        Gst = null;
    }

    const SAMPLE_RATE = 44100;

    // The built-in tracks in their panel order (Audio.swift:168-174; on Linux the mp3s are
    // Opus transcodes in <extension>/music/, converted from assets/music/*.mp3).
    const BUILT_INS = [
        ['We Wish You.opus', 'We Wish You a Merry Christmas'],
        ['Jingle Bells.opus', 'Jingle Bells · 铃儿响叮当'],
        ['Deck the Halls B.opus', 'Deck the Halls · 装饰大厅'],
        ['Silent Night.opus', 'Silent Night · 平安夜'],
        ['Dance Of The Sugar Plum Fairies.opus', '糖梅仙子舞曲'],
    ];
    const SUBTITLE_BUILTIN = 'Kevin MacLeod · CC-BY 4.0';
    const SUBTITLE_LOCAL = '本地音乐';

    /**
     * deps: {settings, dir (Gio.File of the extension), log, logError,
     *        onMusicChanged(state) — 'stopped' | 'playing' | 'unavailable'}.
     */
    function create(deps) {
        return new SnowAudio(deps);
    }

    function SnowAudio(deps) {
        this._settings = deps.settings;
        this._log = deps.log || function () {};
        this._logError = deps.logError || function (e, p) { this._log(`${p}: ${e.message}`); };
        this._onMusicChanged = deps.onMusicChanged || null;
        this._extDir = deps.dir;
        this._gstReady = false;
        this._pipeline = null;
        this._effectPipeline = null;
        this._busWatch = 0;
        this._destroyed = false;
        this._settingsSignals = [];

        this._tracks = this._scanTracks();
        this.music = {
            state: 'stopped',
            current: 0,
            volume: this._clampVolume(this._safeGet('music-volume', 'get_double', 0.68)),
            shuffle: this._safeGet('music-shuffle', 'get_boolean', false),
            tracks: this._tracks,
            toggle: () => this._toggle(),
            next: () => this._stepTrack(1),
            prev: () => this._stepTrack(-1),
            play: index => this._playTrack(index),
        };

        this._initGst();
        this._reportTracks();
        this._writeState();

        for (const key of ['music-volume', 'music-shuffle', 'music-paths']) {
            try {
                this._settingsSignals.push([
                    this._settings,
                    this._settings.connect(`changed::${key}`, () => this._onSetting(key)),
                ]);
            } catch (e) { /* an older schema without the key */ }
        }
    }

    SnowAudio.prototype._safeGet = function (key, getter, fallback) {
        try {
            return this._settings[getter](key);
        } catch (e) {
            return fallback;
        }
    };

    SnowAudio.prototype._clampVolume = function (v) {
        return Math.max(0, Math.min(1, v));
    };

    /** The track list: built-ins that exist on disk, then the user's imported files. */
    SnowAudio.prototype._scanTracks = function () {
        const out = [];
        try {
            const musicDir = this._extDir.get_child('music');
            for (let i = 0; i < BUILT_INS.length; i++) {
                const child = musicDir.get_child(BUILT_INS[i][0]);
                if (child.query_exists(null)) {
                    out.push({
                        title: BUILT_INS[i][1],
                        subtitle: SUBTITLE_BUILTIN,
                        builtIn: true,
                        uri: child.get_uri(),
                    });
                }
            }
        } catch (e) {
            this._log(`music: scanning the built-ins failed: ${e.message}`);
        }
        try {
            const paths = this._safeGet('music-paths', 'get_strv', null) ||
                this._safeGet('music-paths', 'get_value', null);
            let list = [];
            if (Array.isArray(paths))
                list = paths;
            else if (paths && typeof paths.deep_unpack === 'function')
                list = paths.deep_unpack();
            for (let i = 0; i < list.length; i++) {
                const path = list[i];
                if (!path)
                    continue;
                const file = Gio.File.new_for_path(path);
                const base = GLib.path_get_basename(path).replace(/\.[^.]+$/, '');
                out.push({title: base, subtitle: SUBTITLE_LOCAL, builtIn: false, uri: file.get_uri()});
            }
        } catch (e) {
            this._log(`music: reading the custom playlist failed: ${e.message}`);
        }
        return out;
    };

    SnowAudio.prototype._initGst = function () {
        if (!Gst) {
            this.music.state = 'unavailable';
            this._log('music: the Gst typelib is missing, no music on this machine');
            return;
        }
        try {
            Gst.init(null);
            this._gstReady = true;
            if (this.music.state === 'unavailable')
                this.music.state = 'stopped';
        } catch (e) {
            this.music.state = 'unavailable';
            this._log(`music: Gst.init failed: ${e.message}`);
        }
    };

    /** The preferences window lists what we have: JSON [{title, subtitle, builtIn}]. */
    SnowAudio.prototype._reportTracks = function () {
        try {
            const rows = this._tracks.map(t => ({title: t.title, subtitle: t.subtitle, builtIn: t.builtIn}));
            this._settings.set_string('music-tracks', JSON.stringify(rows));
        } catch (e) { /* older schema */ }
    };

    SnowAudio.prototype._writeState = function () {
        try {
            this._settings.set_string('music-state', this.music.state);
            this._settings.set_int('music-current', this.music.current);
        } catch (e) { /* older schema */ }
        if (this._onMusicChanged)
            this._onMusicChanged(this.music.state);
    };

    SnowAudio.prototype._onSetting = function (key) {
        if (key === 'music-volume') {
            this.music.volume = this._clampVolume(this._safeGet('music-volume', 'get_double', 0.68));
            this._applyVolume();
        } else if (key === 'music-shuffle') {
            this.music.shuffle = this._safeGet('music-shuffle', 'get_boolean', false);
        } else if (key === 'music-paths') {
            const wasPlaying = this.music.state === 'playing';
            this._tracks = this._scanTracks();
            this.music.tracks = this._tracks;
            if (this.music.current >= this._tracks.length)
                this.music.current = 0;
            this._reportTracks();
            if (!wasPlaying)
                this._writeState();
        }
    };

    // ----- playback ----------------------------------------------------------------------------

    SnowAudio.prototype._newPipeline = function (uri) {
        const pipeline = Gst.ElementFactory.make('playbin', null);
        if (!pipeline)
            return null;
        pipeline.set_property('uri', uri);
        return pipeline;
    };

    SnowAudio.prototype._applyVolume = function () {
        if (this._pipeline)
            this._pipeline.set_property('volume', this.music.volume);
    };

    SnowAudio.prototype._ensureBusWatch = function () {
        if (this._busWatch || !this._pipeline)
            return;
        const bus = this._pipeline.get_bus();
        this._busWatch = bus.add_watch(GLib.PRIORITY_DEFAULT, (bus, message) => {
            if (this._destroyed)
                return GLib.SOURCE_REMOVE;
            const type = message.type;
            if (type === Gst.MessageType.EOS) {
                // End of the track: the next one follows (Audio.swift:309-314, endless repeat).
                this._stepTrack(1, true);
            } else if (type === Gst.MessageType.ERROR) {
                const [, err] = message.parse_error();
                this._log(`music: playback error: ${err ? err.message : 'unknown'}`);
                this._stopPipeline();
                if (this.music.state === 'playing') {
                    this.music.state = 'stopped';
                    this._writeState();
                }
            }
            return GLib.SOURCE_CONTINUE;
        });
    };

    SnowAudio.prototype._stopPipeline = function () {
        if (this._pipeline) {
            this._pipeline.set_state(Gst.State.NULL);
            if (this._busWatch) {
                try {
                    this._pipeline.get_bus().remove_watch();
                } catch (e) {}
                this._busWatch = 0;
            }
            this._pipeline = null;
        }
    };

    SnowAudio.prototype._startUri = function (uri) {
        this._stopPipeline();
        this._pipeline = this._newPipeline(uri);
        if (!this._pipeline) {
            this._log('music: cannot create a playbin (missing gst plugins?)');
            this.music.state = 'unavailable';
            this._writeState();
            return false;
        }
        this._applyVolume();
        this._ensureBusWatch();
        this._pipeline.set_state(Gst.State.PLAYING);
        return true;
    };

    /** Audio.swift:302: `music: starting <title> — always from a click in the music card`. */
    SnowAudio.prototype._playTrack = function (index) {
        if (!this._gstReady || this._tracks.length === 0) {
            if (this.music.state !== 'unavailable' && this._tracks.length === 0)
                this._log('music: no tracks found');
            return;
        }
        index = ((index % this._tracks.length) + this._tracks.length) % this._tracks.length;
        this.music.current = index;
        const track = this._tracks[index];
        if (this._startUri(track.uri)) {
            this.music.state = 'playing';
            this._log(`music: starting ${track.title} — always from a click in the music card`);
        }
        this._writeState();
    };

    SnowAudio.prototype._toggle = function () {
        if (this.music.state === 'playing') {
            if (this._pipeline)
                this._pipeline.set_state(Gst.State.PAUSED);
            this.music.state = 'paused';
            this._writeState();
        } else if (this.music.state === 'paused') {
            if (this._pipeline)
                this._pipeline.set_state(Gst.State.PLAYING);
            this.music.state = 'playing';
            this._writeState();
        } else {
            // Audio.swift:228: the first click starts the current track.
            this._playTrack(this.music.current);
        }
    };

    /**
     * ⏮ / ⏭ (Audio.swift:245-257): shuffle picks a random different index; while stopped the
     * buttons only move the selection, while playing the new track starts at once.
     */
    SnowAudio.prototype._stepTrack = function (delta, autoAdvance) {
        const count = this._tracks.length;
        if (count === 0)
            return;
        let index;
        if (this.music.shuffle && count > 1) {
            do {
                index = Math.floor(Math.random() * count);
            } while (index === this.music.current);
        } else {
            index = ((this.music.current + delta) % count + count) % count;
        }
        if (this.music.state === 'playing' || autoAdvance) {
            this._playTrack(index);
        } else {
            this.music.current = index;
            this._writeState();
        }
    };

    // ----- the two synthesized sound effects ------------------------------------------------------

    /**
     * The reindeer bells, 2.1 s (Audio.swift:17-41) or the Santa chime, 2.4 s
     * (Audio.swift:84-115), synthesized exactly as on macOS into a mono float32 buffer.
     */
    function synthesize(name) {
        const sr = SAMPLE_RATE;
        const seconds = name === 'bells' ? 2.1 : 2.4;
        const n = Math.floor(seconds * sr);
        const out = new Float32Array(n);
        if (name === 'bells') {
            const notes = [[0.00, 0.24], [0.30, 0.24], [0.60, 0.36], [1.08, 0.24], [1.38, 0.24], [1.68, 0.36]];
            const frequency = 659.25;
            for (let i = 0; i < n; i++) {
                const t = i / sr;
                let v = 0;
                for (let k = 0; k < notes.length; k++) {
                    const age = t - notes[k][0];
                    if (age < 0 || age >= notes[k][1])
                        continue;
                    const dur = notes[k][1];
                    const attack = Math.min(1, age / 0.008);
                    const decay = Math.exp(-7 * age / dur);
                    const phase = 2 * Math.PI * frequency * age;
                    const bell = Math.sin(phase) + 0.38 * Math.sin(phase * 2.03) + 0.18 * Math.sin(phase * 3.91);
                    v += 0.11 * attack * decay * bell;
                }
                out[i] = Math.max(-0.85, Math.min(0.85, v));
            }
        } else {
            const notes = [
                [0.00, 0.45, 523.25], [0.14, 0.45, 659.25], [0.28, 0.50, 783.99], [0.42, 0.65, 1046.50],
                [0.62, 0.85, 1318.51], [0.95, 0.35, 783.99], [1.12, 0.40, 1046.50], [1.30, 0.85, 1567.98],
            ];
            for (let i = 0; i < n; i++) {
                const t = i / sr;
                let v = 0;
                for (let k = 0; k < notes.length; k++) {
                    const note = notes[k];
                    const age = t - note[0];
                    if (age < 0 || age >= note[1])
                        continue;
                    const att = Math.min(1, age / 0.006);
                    const dec = Math.exp(-5.2 * age / note[1]);
                    const p = 2 * Math.PI * note[2] * age;
                    const bell = Math.sin(p) + 0.36 * Math.sin(p * 2.01) + 0.16 * Math.sin(p * 3.96);
                    v += 0.10 * att * dec * bell;
                }
                const jingleEnv = Math.exp(-1.2 * t) * (0.5 + 0.5 * Math.sin(2 * Math.PI * 7.5 * t));
                const shimmer = Math.sin(2 * Math.PI * 2637.0 * t) * 0.018 + Math.sin(2 * Math.PI * 3136.0 * t) * 0.014;
                out[i] = Math.max(-0.85, Math.min(0.85, v + shimmer * jingleEnv));
            }
        }
        return out;
    }

    /** A 16-bit PCM wav in memory (the effect buffers are ~200 KB, built once). */
    function wavBytes(samples) {
        const sr = SAMPLE_RATE;
        const n = samples.length;
        const dataSize = n * 2;
        const bytes = new Uint8Array(44 + dataSize);
        const view = new DataView(bytes.buffer);
        const writeStr = (off, str) => {
            for (let i = 0; i < str.length; i++)
                bytes[off + i] = str.charCodeAt(i);
        };
        writeStr(0, 'RIFF');
        view.setUint32(4, 36 + dataSize, true);
        writeStr(8, 'WAVE');
        writeStr(12, 'fmt ');
        view.setUint32(16, 16, true);
        view.setUint16(20, 1, true);       // PCM
        view.setUint16(22, 1, true);       // mono
        view.setUint32(24, sr, true);
        view.setUint32(28, sr * 2, true);
        view.setUint16(32, 2, true);
        view.setUint16(34, 16, true);
        writeStr(36, 'data');
        view.setUint32(40, dataSize, true);
        for (let i = 0; i < n; i++) {
            const v = Math.max(-1, Math.min(1, samples[i]));
            view.setInt16(44 + i * 2, Math.round(v * 32767), true);
        }
        return bytes;
    }

    /**
     * playSound('santa' | 'bells'): the chime for any flight with Santa (and the tree's easter
     * egg), the bells for deer-only flights. The callers (scene.sound) already apply the
     * sound-effects / jingle gates (Audio.swift:72-78). Playback failures are logged, never
     * fatal (Audio.swift:76-78).
     */
    SnowAudio.prototype.playSound = function (name) {
        if (!this._gstReady)
            return;
        try {
            if (!this._effectFiles)
                this._effectFiles = {};
            if (!this._effectFiles[name]) {
                const samples = synthesize(name);
                const bytes = wavBytes(samples);
                const path = GLib.build_filenamev([GLib.get_tmp_dir(), `snowtale-${name}-${GLib.get_user_name()}.wav`]);
                GLib.file_set_contents(path, bytes);
                this._effectFiles[name] = path;
            }
            // Audio.swift: one shared player, whatever plays is stopped first.
            if (this._effectPipeline) {
                this._effectPipeline.set_state(Gst.State.NULL);
                this._effectPipeline = null;
            }
            this._effectPipeline = this._newPipeline(Gio.File.new_for_path(this._effectFiles[name]).get_uri());
            if (!this._effectPipeline)
                return;
            this._effectPipeline.set_property('volume', 1);
            this._effectPipeline.set_state(Gst.State.PLAYING);
            this._log(`sound: ${name} playing, audio engine running=true`);
        } catch (e) {
            this._logError(e, `[SnowTale] playing the ${name} sound failed`);
        }
    };

    SnowAudio.prototype.destroy = function () {
        if (this._destroyed)
            return;
        this._destroyed = true;
        for (const [obj, id] of this._settingsSignals) {
            try {
                obj.disconnect(id);
            } catch (e) {}
        }
        this._settingsSignals = [];
        this._stopPipeline();
        if (this._effectPipeline) {
            this._effectPipeline.set_state(Gst.State.NULL);
            this._effectPipeline = null;
        }
        // Music stops with the shell, but the state the preferences window reads must not
        // claim otherwise; it is written again when the extension comes back.
        try {
            this._settings.set_string('music-state', 'stopped');
        } catch (e) {}
    };

    return {
        create: create,
        synthesize: synthesize,      // exposed for tests
        wavBytes: wavBytes,
    };
})();
