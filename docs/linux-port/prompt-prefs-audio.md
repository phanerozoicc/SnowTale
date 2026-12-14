# Your task: settings panel + schema + translations + audio

Read FIRST, in this order:
1. `docs/linux-port/prompt-common.md` — shared context (module system, testing). Note: your
   files are shell-glue, not pure-logic — prefsUI/audio MAY use imports.gi.
2. `docs/linux-port/spec-panel-audio.md` — the complete spec (65 KB, read ALL of it): every
   panel row with exact labels/ranges/defaults (§2), the reindeer/plow/visit rows, the music
   card with 5 built-in tracks and the custom-playlist import (§2.x/§3), the sound effects
   synthesis (§Audio: jingle bells, santa chime, etc.), the stats (§stats).
3. `linux/gnome-extension/SnowTale@phanerozoicc/snowtale/cfg.js` — the settings keys
   (SnowCfg.KEYS): what is a scene setting vs a `chrome: true` shell/prefs channel key.
   Keys marked chrome must ALSO go into the schema, but are never part of a scene snapshot.
4. `linux/gnome-extension/SnowTale@phanerozoicc/snowtale/prefsUI.js` (current, 270 lines) —
   the existing panel structure you are replacing: keep the same exported shape
   (`var PrefsUI` with `fill(window, deps)`) and the `deps` pattern.
5. `linux/gnome-extension/SnowTale@phanerozoicc/snowtale/core.js` — read `_runCommand` and the
   `SnowAudio.create({settings, dir, log, logError, onMusicChanged})` call site: those are
   your exact contracts.

## Deliverables (all four, all yours)

### 1. `linux/gnome-extension/SnowTale@phanerozoicc/schemas/org.gnome.shell.extensions.snowtale.gschema.xml`

Every key of `SnowCfg.KEYS` (including the chrome keys) with the right types/defaults/ranges.
Current schema has only 9 keys. int keys get `<range>` where sensible; `buddy-counts` is an
array of 6 ints `as` (or 6 separate int keys — check how core.js reads it, it uses
`settings.get_value('buddy-counts').deep_unpack()` or get_strv — READ core.js first and match);
`music-custom` is `as` of JSON strings or a single JSON string — match what you implement in
audio.js and document it in the schema summary. Chinese summaries, English descriptions.

### 2. `linux/gnome-extension/SnowTale@phanerozoicc/snowtale/prefsUI.js` — rewrite

The full panel of spec-panel-audio.md §2, built with GTK4/Adw widgets the existing file already
uses (read it first; the prefs window runs in its own process, both legacy GTK4-via-Gjs and ESM).
Organize as the macOS card layout, adapted to Adwaita preferences groups:
- 天气 card: snowfall intensity slider + badge labels (微雪/小雪/中雪/大雪/暴雪 per spec),
  flake size, wind, drift depth sliders with the spec's exact ranges/stepping
- 积雪 toggles: 🏠 窗口积雪, plus the snowballs row
- ⛄ 雪球雪人 toggle
- 🐾 圣诞伙伴团: master switch, the six buddy count steppers/chips (0-3 each, total ≤ 14),
  the 自动串门 box: 关/少/中/多 segmented control + 「🪂 来一次串门」button (writes
  command='visit' + bumps command-serial) + the visit result label (reads visit-message after
  visit-message-serial changes) — greyed out with a hint when the computer has ≤1 display
  (the shell reports through… check core.js `_syncVisitable`: it uses the monitors key; you may
  simply always enable it)
- 节日: garland switch + 4 palette pills + twinkle slider; tree switch + placement pills +
  「+ 加树」「清除」buttons (commands 'tree-add'/'tree-clear'); reindeer row: 铃 switch,
  老人 switch, interval pills (1/5/10/30 分钟); meteor if in spec
- 🚜 铲雪车: 4 livery style pills with preview button (command 'plow-preview'),
  speed slider, sweep interval pills (1/3/5/10 分钟), master switch
- 🎵 音乐: the 5 built-in tracks (read the track list from the `music-tracks` chrome key —
  the shell writes it as JSON `[{"title","builtIn"}]`; fall back to the hardcoded 5 opus
  filenames), play/pause/shuffle/volume, custom playlist import (file chooser for
  mp3/flac/ogg/opus/wav/m4a, converts with ffmpeg CLI to opus into
  `~/.config/snowtale/music/`, appends to `music-custom`; per spec). Writing any music key
  must ALSO bump command-serial with command='music' so the shell re-reads live.
- 🎬 全屏省电、🍃 省电模式、💤 睡眠冻结、sound effects switch, fps, sway
- footer: monitor selection rows (existing monitorsel UI — keep as-is), 开机自启 if spec has it
  (check — the Linux extension is autostarted by the shell itself, so probably SKIP and note why)

String convention: **English msgids with Chinese msgstrs** — `_('Snow on windows')` in the
code, `🏠 窗口积雪` in po/zh_CN.po. Emoji belong inside BOTH msgid and msgstr where the macOS
panel has them. Strings that are pure symbols/numbers don't go through `_()`.

### 3. `linux/gnome-extension/po/zh_CN.po` — regenerate

Run `make -C linux/gnome-extension pot` (there is a pot target — check the Makefile; if missing
or broken fix the xgettext invocation to cover snowtale/prefsUI.js + core.js), then fill every
msgstr. `msgfmt --check` clean.

### 4. `linux/gnome-extension/SnowTale@phanerozoicc/snowtale/audio.js` — new

`var SnowAudio` with `create({settings, dir, log, logError, onMusicChanged})` per core.js's
call site (read it). Uses `imports.gi.Gst` (available in the shell — verified) with playbin +
volume element. Implements per spec-panel-audio.md §Audio:
- music: the 5 built-in tracks from `<extdir>/music/*.opus` (dir is passed in), plus custom
  tracks from `~/.config/snowtale/music/` listed in `music-custom`; play/pause/stop, next
  (auto-advance), shuffle mode, volume 0-100 → linear or cubic per spec. Writes `music-state`
  ('stopped'/'playing'/'unavailable') and `music-current` (index) back into the same settings
  object, and calls `onMusicChanged(state)` on every change. Writes the `music-tracks` JSON
  once at startup.
- sound effects: `playSound(name)` for 'santa' and 'bells' — synthesize per the spec's exact
  synthesis recipes (Audio.swift: bells = FM/pure sines sequence, chime = …) into a PCM buffer,
  feed through an appsrc pipeline OR write a temp wav and use a playbin uri — choose the simpler
  robust one. No Gio file writes outside /tmp or ~/.config/snowtale.
- reacts live to settings keys: `music` (master toggle), `music-track`, `music-volume`,
  `music-shuffle`, `sound-effects`; connect to `changed::` signals of the settings object passed in.
- `dispose()` tears down pipelines.

## Tests

No docker test harness exists for these (they need Gio/Gst/Adw). Verify:
1. `gjs -c` syntax-check is NOT a thing — instead: `docker run --rm -v /home/unt/code/prod/SnowTale/linux/gnome-extension:/src:ro snowtale-gnome-headless:24.04 gjs -m /dev/null` won't import them; instead write a small smoke script `tests/smoke-prefs-audio.js` that at least imports cfg.js + parses the schema XML + checks every SnowCfg.KEYS key exists in the schema with matching type/default, and validates zh_CN.po coverage of every `_('...')` msgid in prefsUI.js and core.js (regex scan). Make it pass in docker.
2. `make -C linux/gnome-extension zip` must succeed (it compiles schemas + msgfmt).
3. Report exactly what you could NOT verify without a live shell.

## Acceptance

- smoke script green in docker, `make zip` green, report the file sizes and the exact list of
  settings keys in the schema (diff against SnowCfg.KEYS must be empty, including chrome keys).

## Hard rules

- NEVER edit core.js, scene.js, cfg.js or any file not listed above — they are owned elsewhere.
  If core.js contradicts your plan, implement to core.js's call sites and report the mismatch.
- NEVER run tests other than your own smoke script and make zip.
