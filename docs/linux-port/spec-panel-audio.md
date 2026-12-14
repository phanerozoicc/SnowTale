# SnowTale (macOS, Swift) — behavioural specification for the Linux port

Scope actually read: all of `Sources/AppDelegate.swift` (2199 lines), `Sources/PanelUI.swift` (830), `Sources/Audio.swift` (315), `Sources/Screensaver.swift` (612), `Sources/ConfigAndStats.swift` (≈250), `Sources/main.swift` (30), `Sources/MultiDisplay.swift` (1–1367), `README.md`, `docs/HANDOFF.md`, `dev/macos/smoke-test.sh`, `make-app.sh:1-70`; the parts of `SnowScene*.swift` needed for fullscreen detection, stats and the settings' effects.
Not read: the drawing code inside `SnowScene.swift` / `SnowScene+Festive.swift` / `SnowScene+Buddies.swift` / `SnowPhysics.swift` (other than the anchors cited) — that belongs to whoever specs the scene drawing.

---

## 0. Declaration inventory (so nothing is missed)

### 0.1 `AppDelegate.swift` — properties (lines 7–93)

| Line | Declaration | Meaning |
|---|---|---|
| 7 | `let snow = SnowCoordinator()` | one coordinator for the whole app (all overlays) |
| 8–9 | `statusItem`, `statusIconView: RotatingSnowflakeView?` | menu-bar item + its spinning flake |
| 10 | `settingsPanel: SettingsPanel?` | the control panel window |
| 11–12 | `globalClickMonitor`, `localEventMonitor` | dismiss-on-outside-click monitors |
| 13 | `statsTimer` | 0.5 s refresh of the stat chips while the panel is open |
| 14 | `idleTimer` | 5 s idle/screensaver check |
| 15 | `let auroraSaver = AuroraScreensaverController()` | the screensaver |
| 16 | `lastStatusClickT: TimeInterval = 0` | double-click detection |
| 17 | `speedPreviewTimer` | 0.32 s delayed plow spawn during speed preview |
| 18 | `nonisolated static let loginLabel = "com.snowtale.desktop"` | LaunchAgent label = bundle id |
| 21–26 | `statusBadgeLabel`, `statusDot`, `pausePill`, `flakesStatChip`, `snowmenStatChip`, `tripsStatChip` | hero card outlets |
| 28–31 | `winToggle`, `dockToggle`, `plowToggle`, `ballsToggle: StripTogglePill?` | the four strip toggles |
| 33–39 | `trackTitleLabel`, `trackSubLabel`, `trackListStack`, `trackRowViews`, `playPausePill`, `shufflePill`, `volumeSlider` | music card outlets |
| 41–48 | `snowfallSlider/Badge`, `flakeSizeSlider/Badge`, `windSlider/Badge`, `driftSlider/Badge` | weather sliders |
| 50–53 | `garlandSwitch`, `presetPills`, `twinkleSlider`, `twinkleBadge` | garland card outlets |
| 55–58 | `jinglePill`, `santaPill`, `deerIntervalPills`, `reindeerOptions = [1, 5, 10, 30]` (minutes) | reindeer row |
| 59–60 | `treeSwitch`, `treePlacementPills` | tree row |
| 60–62 | `buddySwitch`, `buddyHeaderLabel`, `buddyChips` | crew row |
| 63 | `dockDropSwitch` | 🧲 switch |
| 64–69 | `visitPills`, `visitNowButton`, `visitNowReset`, `visitBox`, `visitNowTitle = "🪂 来一次串门"` | 自动串门 box |
| 70–76 | `plowStylePills`, `plowPreviewPill`, `plowSpeedSlider/Badge`, `sweepIntervalPills`, `sweepOptions = [1, 3, 5, 10]` (minutes) | plow card |
| 76 | `fullscreenSwitch` | 🎬 switch |
| 78–82 | `axPill`, `tipLabel`, `batteryPill`, `loginPill`, `saverIdlePill` | footer |
| 85–92 | `displayCard`, `displayRowsStack`, `displayHintLabel`, `displayRowViews`, `displaySwitches`, `displayHintResetWork`, `soundEffectsSwitch` | display card / sound switch |
| 93 | `testCommands: TestCommandListener?` | only non-nil when `SNOWTALE_TEST_COMMAND_FILE` is set |

### 0.2 `AppDelegate.swift` — every function

| Line | Function | What it does |
|---|---|---|
| 96 | `var loginPlistURL: URL` | `~/Library/LaunchAgents/com.snowtale.desktop.plist` |
| 102 | `loginEnabled()` | plist file exists |
| 106 | `setLogin(_:)` | write/remove the LaunchAgent + `launchctl enable/bootstrap` or `disable` (§6) |
| 147 | `xmlEscaped(_:)` | `& < >` |
| 153 | `launchctl(_:)` | run `/bin/launchctl` with null stdout/stderr, wait |
| 162 | `applicationDidFinishLaunching` | wiring, `snow.start()`, status item, observers, 5 s idle timer, test hooks |
| 199 | `checkIdleScreensaver()` | idle → screensaver (§4) |
| 208 | `applicationWillTerminate` | `auroraSaver.stop()`, `Stats.shared.flush()` |
| 213 / 218 / 222 | `spaceChanged` / `suspendRendering` / `resumeRendering` | Space switch / sleep / wake (§4.4) |
| 229 | `setupStatusItem()` | menu-bar item, panel window, dismiss monitors (§2) |
| 272 | `settingsShown: Bool` | panel visible |
| 274 | `isPointOverSettings(_:)` | point inside the visible panel (scenes use it to not capture the mouse there) |
| 279 | `statusClicked()` | left = toggle panel; right/double = quick menu (§1.4) |
| 294 | `showStatusQuickMenu()` | the quick menu (§1.4) |
| 334 / 365 | `openSettings()` / `closeSettings()` | show under the status item, start/stop 0.5 s stats timer |
| 377 / 392 | `installDismissMonitors()` / `removeDismissMonitors()` | outside click closes |
| 399 | `sliderRow(...)` private | title + badge + slider + hints row (§2.4) |
| 453 | `inlineStatChip(icon:)` private | ❄️/⛄/🚜 number chip (§2.4) |
| 474 | `buildSettingsView()` | the whole panel (474–1398); nested `makePairColumn` at 565 |
| 1401 | `refreshSettingsView()` | sync every control from `Cfg`/`Persisted`/coordinator (§2.5) |
| 1492 / 1516 / 1538 | `rebuildTrackList`, `refreshMusicUI`, `refreshStatsLabels` | music list / music controls / stat chips |
| 1546 / 1556 / 1566 / 1572 | `snowfallLabel`, `flakeSizeLabel`, `windLabel`, `twinkleLabel` | badge texts (§1.2) |
| 1583 / 1590 / 1595 / 1602 / 1608 / 1613 | `applySnowfall`, `applyFlakeSize`, `applyWind`, `applyDrift`, `applyTwinkle`, `applyPlowSpeed` | slider handlers |
| 1630 / 1638 | `addTreeNow`, `clearTreesNow` | + 加树 / 清除 |
| 1642 | `toggleDockHoverDropSnow` | 🧲 switch |
| 1647 | `startAuroraScreensaverNow` | 🎄 圣诞屏保 |
| 1652 / 1657 | `idleLabel`, `cycleScreensaverIdle` | ⏱ pill (options `[0, 30, 60, 180, 300, 600]`) |
| 1665 / 1675 | `selectPlowStyle`, `togglePlowLivePreview` | plow style / 调配实时出车 |
| 1680 / 1685 / 1691 | `toggleSantaWithReindeer`, `toggleChristmasTrees`, `selectChristmasTreePlacement` | party card |
| 1703 / 1711 / 1738 / 1743 | `refreshBuddyUI`, `adjustBuddy(_:delta:)`, `toggleDockBuddy`, `setDockBuddyEnabled` | crew |
| 1759 / 1769 / 1776 | `selectVisitMode`, `refreshVisitUI`, `visitNow` | 自动串门 |
| 1793 | `activateApp` | needed for the modal alerts |
| 1801 / 1811 / 1816 | `showMusicCredits`, `toggleShuffle`, `importLocalMusic` | music card buttons |
| 1832 / 1838 | `toggleGarlands`, `selectGarlandPreset` | garlands |
| 1848 / 1854 | `toggleSnowOnWindows`, `toggleSnowOnDock` | strip toggles |
| 1864 / 1869 | `toggleAutoClear`, `toggleSnowballs` | strip toggles |
| 1874 / 1879 / 1883 | `buildSnowmanNow`, `shakeItOffNow`, `snowBurstNow` | strip actions |
| 1887 / 1893 | `selectSweepInterval`, `selectReindeerInterval` | minute pills |
| 1899 / 1905 | `toggleShowOverFullscreen`, `toggleSaveBattery` | 🎬 / 🍃 |
| 1911 / 1917 | `quitApp`, `toggleLogin` | 退出 / ⏻ |
| 1929 / 1934 | `refreshStatusTitle`, `togglePause` | status icon / ⏸ |
| 1940 / 1949 / 1954 / 1959 | `sweepNow`, `flyNow`, `summonSantaNow`, `toggleJingle` | plow/reindeer/Santa/🔔 铃 |
| 1964 | `screensChanged` | display set changed → rebuild |
| 1973 / 2017 / 2024 / 2031 / 2037 | `rebuildDisplayRows`, `refreshDisplaySwitches`, `toggleDisplay`, `toggleDisplayFromMenu`, `showDisplayHint` | display card |
| 2046 / 2050 | `toggleSoundEffects`, `setSoundEffectsEnabled` | 🔔 音效 |
| 2057 | `overlaysChanged` | rebuild display card, resize panel |
| 2068 / 2093 / 2125 | `startTestHooksIfNeeded`, `writeSceneSnapshots`, `handleTestCommand` | test hooks (§5) |
| 2178 | `renderSettingsPNG(to:)` | `--render-settings-png` developer check |

### 0.3 `PanelUI.swift` — everything

| Line | Item | Contents |
|---|---|---|
| 5 | `enum PanelTheme` | colours, lines 7–17 (§2.1); `dotCG` line 19: 12×12 px white disc, inset 1 px (diameter 10) |
| 31 | `PanelBackdropView` | panel background: `init` 36, `layout` 69, `rebuildDecor` 80 (§2.2) |
| 140 | `makeLabel(_:size:weight:color:)` | label factory (system font, truncating tail) |
| 151 | `RotatingSnowflakeView` | `init` 156, `layout` 169, `setSpinning(_:dimmed:)` 182, `ensureAnimation` 192 |
| 206 | `CardView` | `init(radius: 12, bg: cardBg, border: cardBorder)` |
| 220 | `FestiveSliderView` | `minValue/maxValue/doubleValue/onChange`, `init(min:max:value:symbol:colors:iconTint:centered:hasSnowInTrack:)` 243, `layout`, `updateVisuals`, `applyMouse`, `mouseDown`, `mouseDragged`, `acceptsFirstMouse` (§2.4) |
| 404 | `TapView` | base of all tap controls: `onTap`, hover α 0.90, press α 0.76 (+ `onTap()`), release α 1.0 |
| 433 | `PanelSnowOverlayView` | decorative snow layer over the whole panel, `hitTest` = nil |
| 527 | `ToggleSwitchView` | `isOn`, `onTint` (default accentCyan), `refreshAppearance` |
| 571 | `PillButton` | `isSelectedState`, `init(title:size:11.5,weight:.medium,textColor:titleText,bg:white 0.08,activeBg:accentCyan 0.32,showDot:false,radius:12,height:24)`, `setTitle`, `setTextColor`, `refresh` |
| 637 | `StripTogglePill` | `isOn`, `init(icon:title:accent:)`, `refresh` |
| 680 | `ActionStripButton` | `init(icon:title:accent:)` |
| 703 | `PresetPill` | `isSelectedState`, `init(title:dots:activeColor: accentGold)`, `refresh` |
| 751 | `BuddyStepperChip` | `icon`, `count`, `onDelta`, `init(icon:count:)`, `refreshVisual`, `mouseUp` hit zones |

No `enum` other than `PanelTheme`; no other free constants.

---

## 1. User-facing settings

### 1.1 What survives a relaunch

Only these are persisted. Every other `Cfg` value resets to its default at launch (`README.md` “其余面板调节项…每次启动恢复默认”； `Persisted` doc comment `MultiDisplay.swift:96`). `Persisted` lives in `Sources/MultiDisplay.swift:96-190`; store = `UserDefaults.standard` (plist `~/Library/Preferences/com.snowtale.desktop.plist`).

| # | Control (exact text) | Type | Values | Default | Key | Read as | Effect |
|---|---|---|---|---|---|---|---|
| P1 | **🔔 音效** (subtitle “圣诞老人钟琴与驯鹿铃铛”) — also quick-menu item “🔔 音效” | switch (tint accentGold) | on/off | **off** | `wic_sound_effects_enabled` (`MultiDisplay.swift:98`) | Bool, missing = false | master gate for every synthesized sound (§3.1) |
| P2 | **🖥 显示器** rows: `<name>` (main display gets `（主显示器）` suffix, `MultiDisplay.swift:352`) + `<W> × <H> 像素` (`:354`) + switch (accentCyan) | one switch per display | set of display IDs | every display | `wic_selected_display_ids` (`:100`) | `[Int]`; missing/unmatched/empty = all displays | which displays get an overlay |
| P3 | **🪂 自动串门** — pills 关 / 少 / 中 / 多 | 4-segment | 0=off, 1..3 | **中** | `wic_buddy_visiting_enabled` (`:102`), `wic_buddy_visit_frequency` (`:103`) | Bool default true; Int 0…2, anything else = 1 | buddies migrate between displays (§6.5) |
| P4 | **🐾 圣诞伙伴团（N位）** switch (accentGold) | switch | on/off | **on** | `wic_dock_buddy_enabled` (`:105`) | Bool default true | crew master switch |
| P5 | six stepper chips 🐶 🐧 🦌 🧁 🐻‍❄️ 🧝 | − / centre / + | 0…3 each, ≤ 14 total | `[1,1,1,1,1,1]` | `wic_buddy_counts` (`:106`) | `[Int]`; anything but 6 entries = default; each clamped 0…3 | how many of each kind on the whole computer |

Also persisted outside `Persisted`:

| Key | Where | Content |
|---|---|---|
| `wic_local_music_paths` | `Audio.swift:166`, read `:201`, written `:272` | `[String]` absolute paths of imported local tracks |
| `wic_stats_day` | `ConfigAndStats.swift:134-137` | `"yyyy-MM-dd"` of the flake counter |
| `wic_flakes_today` | same | Int, reset when the day differs |
| `wic_snowmen_built` | same | Int, lifetime |
| `wic_plow_trips` | same | Int, lifetime |
| LaunchAgent plist | `AppDelegate.swift:96-144` | login item on/off (§6.2) |

### 1.2 Per-launch settings (not persisted)

| # | Control (exact text) | Type | Range / step | Default (`Cfg`, `ConfigAndStats.swift`) | Handler | Effect |
|---|---|---|---|---|---|---|
| S1 | **⏸ 暂停** / **▶ 继续** (hero) ; menu “⏸ 暂停下雪” / “▶ 继续下雪” | button | — | running | `togglePause` 1934 | stops/resumes everything (§4.5) |
| S2 | **🏠 窗口积雪** (accentCyan) | strip toggle | on/off | `snowOnWindows = true` (`:36`) | 1848 → `SnowScene.setSnowOnWindows` (Festive 1577) | piles + garlands on window tops |
| S3 | **🏔️ Dock 积雪** (accentRed) | strip toggle | on/off | `snowOnDock = true` (`:37`) | 1854 → Festive 1592, then `pollDock()` at once | snow on the Dock (Dock display only) |
| S4 | **🚜 自动铲雪** (accentGold) | strip toggle | on/off | `autoClear = true` (`:39`) | 1864 | plow leaves automatically (§1.3 T6) |
| S5 | **⛄ 雪球雪人** (accentMint) | strip toggle | on/off | `snowballsEnabled = true` (`:40`) | 1869 | snowballs / snowmen interaction |
| S6 | **下雪强度** (hints 微雪 / 暴雪) | slider | 40 … 950, continuous, stored `Int(round(v))` | `targetFlakes = 340` (`:6`) | 1583 | flake count; also rescales fall speed of live flakes |
| S7 | **雪花大小** (细雪 / 鹅毛) | slider | 0.55 … 1.65 | `flakeSizeScale = 1.0` (`:7`) | 1590 | flake size multiplier |
| S8 | **风力风向** (“← 左风” / “右风 →”), centred slider | slider | −1.0 … 1.0; snapped to 0 when \|v\| < 0.05 | `windBias = 0` (`:8`) | 1595 | horizontal wind bias (− = left) |
| S9 | **积雪厚度** (薄霜 / 深雪) | slider | 10 … 48 pt, rounded to integer | `driftDepth = 24` (`:9`) | 1602 → `syncDriftDepth` (Festive 1569) | ground pile max; derived `windowPileMax = max(8, 0.68·d)`, `dockPileMax = max(10, 0.85·d)`, `groundPileMax = d` (`:10-12`) |
| S10 | **调配实时出车** (dot pill) | toggle pill | on/off | `plowLivePreview = true` (`:49`) | 1675 | style/speed changes act on running plows or dispatch one |
| S11 | plow styles **经典黄 / 圣诞红 / 姜饼糖 / 冰晶雪** | 4 `PresetPill` | 0…3 | `plowStyle = 0` (`:47`) | 1665 | plow livery |
| S12 | **推车速度** (悠闲 / 疾风) | slider | 0.5 … 2.2 | `plowSpeedScale = 1.0` (`:48`) | 1613 | plow speed multiplier; live update when S10 on |
| S13 | **自动间隔** — pills `1分 / 3分 / 5分 / 10分` | 4 pills | minutes × 60 s | `sweepInterval = 180` (`:52`) | 1887 | max time between automatic plow trips |
| S14 | **✨ 顶部彩灯** switch (accentGold) | switch | on/off | `garlandsEnabled = true` (`:54`) | 1832 → `rebuildGarlands` (Festive 28) | garlands on menu bar + window tops |
| S15 | garland presets **经典 / 暖光 / 冰晶 / 糖果** | 4 `PresetPill` | 0…3 | `garlandPreset = 0` (`:55`) | 1838 (also turns garlands on) | bulb palette |
| S16 | **闪烁频率** (慢呼吸 / 派对) | slider | 0.0 … 1.0 | `garlandTwinkle = 0.45` (`:56`) | 1608 | twinkle speed (Festive 52-53: `freq = 1.2 + t·7.8`, `amp = 0.22 + t·0.65`) |
| S17 | **🎬 全屏上方下雪** (subtitle “关掉看视频更省电”， accentCyan) | switch | on/off | `showOverFullscreen = true` (`:61`) | 1899 → `reapplyFullscreenRule` | snow over fullscreen apps or hide there (§4.3) |
| S18 | **🧲 Dock 放大震落积雪** (subtitle “关闭后触碰 Dock 不掉雪球”， accentViolet) | switch | on/off | `dockHoverDropSnow = false` (`:38`) | 1642 | Dock magnification shakes snow/balls off |
| S19 | **🎵 圣诞八音盒**: volume slider between 🔈 / 🔊 | slider | 0.0 … 1.0 (Float) | `HolidayPlayer.volume = 0.68` (`Audio.swift:160`) | 717-721 | music volume (§3.2) |
| S20 | **🔀** shuffle pill | toggle pill | on/off | `isShuffle = false` (`Audio.swift:159`) | 1811 | shuffle order |
| S21 | **🔔 铃** (dot pill) | toggle pill | on/off | `jingle = false` (`:66`) | 1959 | bells on deer-only flights (+ tree easter-egg chime) |
| S22 | **定时附带圣诞老人** (dot pill, active accentRed 0.38) | toggle pill | on/off | `santaWithReindeer = true` (`:67`) | 1680 | Santa joins the *timed* flights |
| S23 | **飞过间隔** — pills `1分 / 5分 / 10分 / 30分` | 4 pills | minutes × 60 s | `reindeerInterval = 600` (`:65`) | 1893 | interval between timed reindeer flights |
| S24 | **🎄 圣诞树** switch (accentMint) | switch | on/off | `christmasTreesEnabled = true` (`:58`) | 1685 → Festive 465 | trees |
| S25 | **摆放位置** — pills `Dock / 底部 / 全部` | 3 pills | 0/1/2 | `christmasTreePlacement = 0` (`:59`) | 1691 (also turns trees on) | tree placement |
| S26 | **🍃 省电模式** (dot pill) | toggle pill | on/off | `saveBattery = false` (`:62`) | 1905 → `applyFrameRate` | 30 fps instead of 60 (`MultiDisplay.swift:436`); flakes capped at `min(targetFlakes, 140)` (`ConfigAndStats.swift:70`); window poll 1/15 s instead of 1/30 (`:16`); no meteors (`MultiDisplay.swift:580`) |
| S27 | **⏱ …** idle pill (title “⏱ 关”) | cycling pill | `[0, 30, 60, 180, 300, 600]` s, wraps | `screensaverIdleSeconds = 0` (`:63`) | 1657 | auto-start screensaver after idle (§4.1) |

Badge texts (`AppDelegate.swift`): snowfall `<140 微雪, <280 小雪, <460 中雪, <700 大雪, else 暴雪` (1546); size `<0.75 细雪, <0.95 轻盈, <1.18 适中, <1.42 蓬松, else 鹅毛` (1556); wind `|w|<0.08 无风`, else `左风/右风`, prefixed 强 when `|w|>0.55` (1566); twinkle `<0.25 慢呼吸, <0.55 微暖, <0.80 欢快, else 派对` (1572); drift `" N pt "`; plow speed `" %.1fx "`; idle `⏱ 关` / `⏱ N秒` (<60) / `⏱ N分` (1652).

### 1.3 One-shot actions (no state of their own)

| # | Control | Handler | Behaviour |
|---|---|---|---|
| T1 | **💨 摇落积雪** (accentCyan) | 1879 | `shakeItOff()` on every non-paused scene (Festive 1543) |
| T2 | **🌨️ 暴雪爆发** (accentRed) | 1883 | `snowBurst()` (Festive 1562) |
| T3 | **🚜 立即铲雪** (accentGold) | 1940 | forced sweep on scenes that are not paused and have no cleanup running; `events.sweep(force: true)` (MultiDisplay 604) |
| T4 | **⛄ 堆个雪人** (accentMint) | 1874 | `buildRandomSnowman()` (Festive 1478) on live scenes; counts in ⛅ stat |
| T5 | **✖** (hero) | 1911 | flush stats, close panel, terminate |
| T6 | **🎅 圣诞老人驾临** (accentRed 0.85) | 1954 | forced **Santa** flight now (`forced = true`, replaces a deer-only flight that is crossing) |
| T7 | **🦌 放飞** | 1949 | flight following S22, `forced = false` → only joins where the sky is free |
| T8 | **+ 加树** (accentMint 0.28) | 1630 | `addExtraTree()` (Festive 519) on every live scene; switch shown as on |
| T9 | **清除** (accentRed 0.26) | 1638 | `clearTreesOneByOne()` (Festive 554) on all scenes |
| T10 | **🪂 来一次串门** | 1776 | one parachute visit now (§6.5); button text becomes `"<kind> 打伞飞往 <display>"`, or `"别的显示器正被全屏应用占着"`, or `"这会儿没有能出发的伙伴，稍后再点"`, restored after **7 s** (1790) |
| T11 | **鸣谢** | 1801 | modal alert “内置圣诞配乐与开源鸣谢” with `HolidayPlayer.creditsText` (Audio 176), button “好的” |
| T12 | **+ 本地** | 1816 | open panel “选择本地圣诞歌曲（MP3 / M4A / WAV）”, multi-select, types mp3/m4a/wav/aiff/audio → `addLocalFiles` (queues, does not play) |
| T13 | **⏮ ▶/⏸ ⏭** | 683-694 | prev / play-pause / next (§3.2); track rows `"N. <title>"` play that track |
| T14 | **🎄 圣诞屏保** (accentViolet 0.34) | 1647 | close panel, start screensaver |
| T15 | **⏻ 开机自启** (dot pill) | 1917 | toggle LaunchAgent (§6.2); dot reflects plist presence |
| T16 | **🎯 精确贴合 Dock（去授权）** / **✅ 精确贴合 Dock 已开启** | 1353-1364, state at 1467-1480 | macOS Accessibility permission; shown only when S3/S24/P4 needs the Dock (`needDockAX`, 1468); otherwise the tip “拖动雪球叠三层可成雪人 · 点击小狗互动” is shown instead (mutually exclusive) |
| T17 | display switch | 2024 | toggle that display; refused for the last one → hint “至少保留一个显示器下雪” for **2.5 s** (2042), then back to “选择要下雪的显示器” |

Crew chip rules (`BuddyStepperChip.mouseUp`, PanelUI 820-826; `adjustBuddy` 1711-1736): click x < 30 % → `−1`; x > 70 % → `+1`; middle → `count > 0 ? −count : +1`. `+` refused when that kind is already 3 or the total is ≥ 14 (1719); `+` while the crew switch is off turns it on. Any `−` pads `buddyCounts` to 6 entries first; when the total reaches 0 the crew switch is turned off. Every change writes P4 and P5 (1734-1735, 1750-1751). Turning the switch on with an empty crew restores `[1,1,1,1,1,1]` (1746). Kind order = `BuddyKind` raw values 0 puppy 🐶, 1 penguin 🐧, 2 reindeer 🦌, 3 gingerbread 🧁, 4 polarBear 🐻‍❄️, 5 elf 🧝; `lovesDock` = puppy, penguin, elf (`SnowScene.swift:192-208`).

### 1.4 Status-bar item and quick menu

* Item length **26 pt** (`AppDelegate.swift:237`), template SF Symbol `snowflake` 15.5 pt medium drawn in an 18×18 box (PanelUI 158, 171). Rotates `transform.rotation.z` 0 → −2π over **6.5 s**, repeat forever, while snow is running and not hidden-for-fullscreen everywhere; stopped = no rotation and alpha **0.42** (PanelUI 182-203, `refreshStatusTitle` 1929).
* **Left click** toggles the panel. **Right click** or **double click** (`clickCount ≥ 2` or within `max(0.48, NSEvent.doubleClickInterval)` s, 283) closes the panel and opens the quick menu.
* Quick menu order (294-331):
  1. `snow.isStopped ? "▶ 继续下雪" : "⏸ 暂停下雪"` → `togglePause`
  2. *only if ≥ 2 displays:* separator, disabled heading **“🖥 显示器”**， then one checkable item per display `"<displayName> · <pixelSizeLabel>"` (`.on` when selected; **disabled** when it is the last active display)
  3. separator, checkable **“🔔 音效”** (`toggleSoundEffects`)
  4. separator, **“退出 SnowTale”** with key equivalent `q` (`quitApp`)

### 1.5 Hero status line (`refreshSettingsView` 1403-1420)

| State | Badge text | Dot colour | Pause button |
|---|---|---|---|
| `snow.isStopped` | 已暂停 | `NSColor.systemGray` | “▶ 继续”， selected style (accentMint 0.92) |
| all overlays hidden for fullscreen (`isHiddenForFullscreenEverywhere`, MultiDisplay 1364) | 全屏省电中 | accentGold | “⏸ 暂停” |
| otherwise | 正在飘雪 | accentMint | “⏸ 暂停” (accentRed 0.92) |

Stat chips (refreshed every **0.5 s** while open, 358): ❄️ = `flakesToday`, ⛄ = `snowmenBuilt`, 🚜 = `plowTrips`, locale decimal grouping.

---

## 2. Panel layout

### 2.1 Theme constants (`PanelUI.swift:7-17`, `NSColor(calibratedRed:green:blue:alpha:)`)

| Name | RGBA | Line |
|---|---|---|
| panelBorder | 0.98, 0.80, 0.38, 0.36 | 7 |
| cardBg | 0.13, 0.17, 0.33, 0.82 | 8 |
| cardBorder | 0.72, 0.82, 1.00, 0.16 | 9 |
| accentCyan | 0.36, 0.84, 1.00, 1 | 10 |
| accentMint | 0.22, 0.82, 0.54, 1 | 11 |
| accentAmber | 1.00, 0.76, 0.26, 1 | 12 |
| accentRed | 0.95, 0.30, 0.36, 1 | 13 |
| accentGold | 1.00, 0.84, 0.36, 1 | 14 |
| accentViolet | 0.68, 0.48, 1.00, 1 | 15 |
| subText | 0.80, 0.86, 0.98, 0.78 | 16 |
| titleText | white 0.99, 1 | 17 |

Notation below: `white@a` = `NSColor(calibratedWhite: 1, alpha: a)`; `accent@a` = that accent with alpha a.

### 2.2 Window and backdrop (`PanelBackdropView`, PanelUI 31-137)

* Window: borderless non-activating `NSPanel`, never key/main (Screensaver 17), floating, level `screenSaver + 1`, clear + shadow, `canJoinAllSpaces | fullScreenAuxiliary | ignoresCycle | transient` (`AppDelegate.swift:250-263`).
* Placement (334-351): centred under the status button (`x = button.midX − w/2`), clamped to the screen's visible frame with 6 pt margins; `y = button.minY − 6 − h`, clamped ≥ `vis.minY + 6`. Dismiss: any mouse-down outside (global monitor) or on one of our overlay windows (local monitor), 377-390. **No Esc handling exists** (see §8).
* Fixed width **538 pt** (485). Corner radius **17**, border **1.1 pt** panelBorder (39-40).
* Base gradient (44-52): stops `(0.12,0.15,0.32,0.97)` at 0.0, `(0.08,0.11,0.24,0.97)` at 0.45, `(0.06,0.08,0.19,0.98)` at 1.0; from (0.15, 1.0) to (0.85, 0.0) in unit coords (y up → top-left to bottom-right).
* Top glow band, 170 pt tall at the top (74): `(0.42,0.26,0.78,0.22)` → `(0.20,0.56,0.92,0.08)` → clear, top → bottom.
* Decorative light string in a 24 pt band at the top (75, 80-137): wire = 7 quadratic segments across the full width `w`, endpoints at y = 20, control points y = 9 (sag), stroke white 0.06 @ 0.65, width 1.5. **22** bulbs at `t = (i+0.5)/22`, `x = t·w`, `segT = frac(t·7)`, `y = 20 − 4·segT·(1−segT)·5.5 − 3.5`. Colours cycle over 5: `(1,0.28,0.34)`, `(1,0.80,0.24)`, `(0.24,0.88,0.54)`, `(0.36,0.78,1)`, `(1,0.44,0.78)`. Each bulb: halo 16×16 r 8 at colour @ 0.36; bulb 6.4×6.4 r 3.2 at colour blended 22 % toward white. Halo opacity animates 0.42 ↔ 1.0, autoreverse, repeat, duration `0.9 + 0.22·(i mod 4)` s, start offset `0.13·i` s (131-134).
* `PanelSnowOverlayView` (433-525), on top, click-through: two emitter cells over the whole panel — tiny: 9/s, life 8.5 s, speed 20±10 pt/s downward (angle −π/2 ± 0.26 rad), scale 0.14±0.06 of the 12 px dot, alpha range 0.25, alpha speed −0.05/s, colour white @ 0.42; medium: 4.2/s, 7.5 s, 30±12, ±0.30, 0.30±0.14, alpha speed −0.06, colour (0.88,0.95,1.0) @ 0.56. Plus **52** static specks placed by an LCG seeded **20261225** (`seed = seed·6364136223846793005 + 1442695040888963407 mod 2⁶⁴`, value `= ((seed >> 33) & 0xFFFF)/65535`, 496-499): `fx, fy = 0.03 + r·0.94`; every 5th: size 2.6 + r·1.4, alpha 0.34 + r·0.28; others 1.1 + r·1.2, 0.16 + r·0.24; colour (0.92,0.96,1.0); every 3rd twinkles 0.35 ↔ 1.0 with duration `1.6 + 0.45·(i mod 5)` s, offset `0.19·i` s.

### 2.3 Structure (`buildSettingsView` 474-1398)

Root = vertical stack, spacing **8**, insets top **24** (room for the string), left 13, bottom 11, right 13 (481) → content width 512 pt. Four rows:

1. **Hero card** (489-556): `CardView` radius 12, bg (0.16,0.20,0.38,0.88), border accentGold @ 0.42; inner row insets 8.5/11/8.5/10, spacing 8; width = root − 26. Left→right: title column (“🎄 SnowTale” 15.5 pt bold; status line = 7×7 dot r 3.5 + badge 10 pt medium subText, spacing 1.5) — chip row ❄️ ⛄ 🚜 (spacing 5) — spacer — pause pill (r 13, h 26) — “✖” pill (white @ 0.09, r 13, h 26).
2. **Pair grid** (558-606): 4 equal columns, spacing **7** (each ≈ 122.75 pt); column = `StripTogglePill` (h 32) over `ActionStripButton` (h 28), spacing 5: 🏠/💨 (cyan), 🏔️/🌨️ (red), 🚜/🚜 (gold), ⛄/⛄ (mint).
3. **Two columns**, spacing **9**: left **248 pt** (618), right **253 pt** (1042).
   * Left: **music card** (607-724), **party card** (726-923), **display card** (926-988, hidden when < 2 displays).
   * Right: **weather card** (1046-1104), **plow card** (1110-1200), **garland card** (1204-1318).
4. **Footer** (1326-1380): spacing 7, width root − 26: `🍃 省电模式` · `⏻ 开机自启` · `🎄 圣诞屏保` · `⏱ …` · spacer · tip text **or** AX pill.

Cards: `CardView()` defaults (radius 12, cardBg, 1 pt cardBorder); inner vertical stacks: music spacing 7 insets 9/10/9/10; party spacing 6 insets 8/10/8/10; display spacing 6.5 insets 8/10/8/10 (comment at 953-955: deliberately 1 pt tighter so the columns stay equal in height with two displays); weather, plow, garland spacing 6.5 insets 9/10/9/10. Every row inside a card is constrained to `stack.width − 20`.

### 2.4 Widgets (numbers needed to redraw them)

* **`sliderRow`** (399-450): vertical, spacing 2.5: [title 11 pt semibold — spacer — badge] / slider / [left hint 8.5 subText — spacer — right hint]. Badge: 9.5 semibold, colour = last slider colour, right aligned, bg = that colour @ 0.18, radius 5.
* **`FestiveSliderView`** (220-402): height 22. Track inset 2 pt each side, height **12** (snow variant) or **7**, radius h/2, bg white @ 0.12 (centred variant: (0.16,0.34,0.38,0.55) + horizontal gradient (0.28,0.66,0.94,0.42) → (0.34,0.86,0.74,0.24) → (0.28,0.66,0.94,0.42) + 12/s rightward cells), border 0.6 pt white @ 0.14. Fill = gradient left→right over the full width, clipped to a rounded rect from x = 2 to the thumb centre (min width = track height); centred variant: from the centre to the thumb. Snow track emitter: 18/s, life 2.6 s, 11±6 pt/s upward ± 0.3 rad, scale 0.24±0.14, white @ 0.88 (306-314). Thumb: circle **20**, fill (0.94,0.97,1.0), 1 pt white border, shadow = last gradient colour @ 0.65, radius 4.5 (322-328); icon 13×13, SF Symbol 10.5 pt semibold tinted `iconTint`. Mapping: `frac = clamp((x − 10)/(w − 20), 0, 1)`; fires on mouse-down and drag.
  Per-slider colours (AppDelegate): 下雪强度 (0.36,0.68,0.90)→(0.78,0.90,0.98), icon tint (0.14,0.34,0.68), snow track (1060); 雪花大小 accentViolet→accentCyan, tint (0.22,0.26,0.64) (1072); 风力风向 accentMint→accentCyan, tint (0.08,0.42,0.52), centred (1082); 积雪厚度 (0.62,0.80,0.96)→white, tint (0.14,0.30,0.60) (1093); 推车速度 accentRed→accentGold, tint (0.55,0.16,0.10) (1161); 闪烁频率 (0.98,0.52,0.24)→accentGold, tint (0.55,0.24,0.04) (1260); volume accentAmber→accentGold, tint (0.25,0.16,0.04) (717).
* **`ToggleSwitchView`** (527-569): 40×22, radius 11, off bg white @ 0.20, on bg = `onTint`. Knob 18×18 r 9 at x 2 (off) / 20 (on), y 2, fill (0.96,0.98,1.0), shadow black @ 0.25 r 2. Snowflake glyph 9.5 pt semibold in 12×12 at knob + (3, 5); tint on = `onTint` blended 35 % with black, off = (0.32,0.44,0.64,0.85). No animation.
* **`PillButton`** (571-635): h and radius per instance (defaults 24 / 12), border 1 pt white @ 0.13, horizontal padding 9, dot optional 6×6 r 3 (selected accentMint, else white @ 0.28), bg = selected ? `activeBg` : `bg`.
* **`StripTogglePill`** (637-678): h 32, r 10; on: bg accent @ 0.22, border 1 pt accent @ 0.68, dot accent; off: bg cardBg, border cardBorder, dot white @ 0.22. Emoji 13 pt + title 11 semibold, spacing 5, side padding ≥ 6.
* **`ActionStripButton`** (680-701): h 28, r 9, bg accent @ 0.20, border accent @ 0.55, text `"<icon> <title>"` 11 semibold in accent blended 65 % toward white.
* **`PresetPill`** (703-749): h 32, r 9, border 1.2 pt; selected bg `activeColor` @ 0.20, border `activeColor`; else bg white @ 0.04, border white @ 0.11. Dots 5.5×5.5 r 2.8 spacing 3; label 10 medium; vertical spacing 2.5.
  Pill dot colours — plow (1145): 经典黄 [(0.96,0.72,0.14), black] activeGold; 圣诞红 [(0.84,0.14,0.18), white] activeRed; 姜饼糖 [(0.64,0.36,0.18), (0.95,0.25,0.30), white] activeMint; 冰晶雪 [(0.38,0.74,0.98), white] activeCyan. Garlands (1240): 经典 [.systemRed, .systemYellow, .systemGreen, .systemBlue]; 暖光 [(1,0.85,0.5), (1,0.72,0.3), (1,0.92,0.7)]; 冰晶 [(0.6,0.86,1), (0.35,0.68,1), white]; 糖果 [.systemPink, .systemMint, .systemRed, white]; active colour accentCyan.
* **`BuddyStepperChip`** (751-830): h 24, r 8; active (count > 0): bg accentGold @ 0.18 (hover 0.28), border accentGold @ 0.50; inactive: bg white @ 0.04 (hover 0.09), border cardBorder. “−” 11 bold, width 12, colour active titleText @ 0.82 / inactive subText @ 0.30; “+” same size, accentGold while count < 3 else subText @ 0.35; middle 10.5 semibold = `"<emoji><count>"` (inactive: emoji only, subText, α 0.45); row insets 4.
* **`inlineStatChip`** (453-471): CardView r 9, bg white @ 0.06, border accentGold @ 0.18; icon 10 + number 10 bold, spacing 4, insets 3/6.5/3/7.5.

### 2.5 Sync rules (`refreshSettingsView` 1401-1490)

Called on open, on every fullscreen/Dock/overlay change, after each action, and from test commands. Reads only `Cfg`, `Persisted`, `HolidayPlayer` and the coordinator; never writes. Selected pills: plow style `idx == Cfg.plowStyle`; sweep `options[idx]·60 == Cfg.sweepInterval`; deer likewise; tree placement; garland preset; visit `selected = enabled ? frequency + 1 : 0` (1769-1772); music list shows at most 5 rows starting at `max(0, min(current − 2, count − 5))` (1501), current row selected; play button “⏸” when playing else “▶”; sub label `"正在播放 · <subtitle>"` when playing else `<subtitle>`.

---

## 3. Audio (`Sources/Audio.swift`)

### 3.1 Synthesized sound effects — `Jingle` (6-140)

Only **two** sounds exist. There is **no** sound for buddy bounce, gift drop, plow, UI clicks, snowman, etc. (`AVAudio*` appears only in Audio.swift; the only call sites are `MultiDisplay.swift:638, 640` and `SnowScene+Festive.swift:622`.)

Gate (`soundEffectsAllowed`, 72-78): `Persisted.soundEffectsEnabled` must be true, otherwise log `sound: <name> skipped (🔔 音效 is off)` and return.

| Event | Sound | Condition |
|---|---|---|
| Any flight with Santa (timed, or 🎅 圣诞老人驾临， or test-forced) | **Santa chime** (`playSantaArrival`, 81) | sound switch only (ignores 🔔 铃) |
| Deer-only flight (timed when 定时附带圣诞老人 is off, or 🦌 放飞) | **reindeer bells** (`play`, 14) | sound switch **and** `Cfg.jingle` |
| Triple-tap on a Christmas tree (easter egg, Festive 591-623) | Santa chime | sound switch **and** `Cfg.jingle` |

Synthesis (mono float32, 44 100 Hz, built on demand):

```swift
// reindeer bells, 2.1 s (Audio.swift:17-41)
let notes = [(0.00,0.24),(0.30,0.24),(0.60,0.36),(1.08,0.24),(1.38,0.24),(1.68,0.36)] // (start, duration) s
let frequency = 659.25
// per sample, for each note with age = time - start in [0, duration):
let attack = min(1, age / 0.008); let decay = exp(-7 * age / note.duration)
let phase = 2 * .pi * frequency * age
let bell = sin(phase) + 0.38 * sin(phase * 2.03) + 0.18 * sin(phase * 3.91)
value += 0.11 * attack * decay * bell          // notes simply add
```

```swift
// Santa chime, 2.4 s (Audio.swift:84-115)
let chimeNotes = [(0.00,0.45,523.25),(0.14,0.45,659.25),(0.28,0.50,783.99),(0.42,0.65,1046.50),
                  (0.62,0.85,1318.51),(0.95,0.35,783.99),(1.12,0.40,1046.50),(1.30,0.85,1567.98)] // (start, dur, Hz)
let att = min(1.0, age / 0.006); let dec = exp(-5.2 * age / n.dur)
let bell = sin(p) + 0.36 * sin(p * 2.01) + 0.16 * sin(p * 3.96); v += 0.10 * att * dec * bell
let jingleEnv = exp(-1.2 * time) * (0.5 + 0.5 * sin(2 * .pi * 7.5 * time))
let shimmer = sin(2 * .pi * 2637.0 * time) * 0.018 + sin(2 * .pi * 3136.0 * time) * 0.014
samples[i] = Float(max(-0.85, min(0.85, v + shimmer * jingleEnv)))
```

Playback: one shared engine + player node; `stop()` whatever plays, schedule with `.interrupts`, `play()`; mixer output volume `0` when `SNOWTALE_TEST_MUTE`, else `1`. Engine failure is logged, never fatal. Log on play: `sound: <name> playing[ (muted by SNOWTALE_TEST_MUTE)], audio engine running=<bool>, player playing=<bool>`.

### 3.2 Music — `HolidayPlayer` (146-315)

* Tracks in order (`builtInDefs` 168-174), files in `assets/music/` (copied to `Contents/Resources/Music/` by `make-app.sh:24-26`; dev fallback `<exe dir>/assets/music` or `./assets/music`, 210-225), subtitle `"Kevin MacLeod · CC-BY 4.0"`:
  1. `We Wish You.mp3` — “We Wish You a Merry Christmas”
  2. `Jingle Bells.mp3` — “Jingle Bells · 铃儿响叮当”
  3. `Deck the Halls B.mp3` — “Deck the Halls · 装饰大厅”
  4. `Silent Night.mp3` — “Silent Night · 平安夜”
  5. `Dance Of The Sugar Plum Fairies.mp3` — “糖梅仙子舞曲”
  If none resolves: one placeholder row “未找到内置音频资源” / “请运行 make-app.sh 或点击「+ 本地歌曲」”. Local tracks appended with subtitle “本地音乐”， title = file name without extension.
* **Default: not playing, volume 0.68, shuffle off, current index 0**; none of these is persisted. `SNOWTALE_TEST_MUTE` sets volume 0 at launch (`AppDelegate.swift:176`).
* Start only by user: `userInitiatedTogglePlay` (228) and `userInitiatedPlayTrack(at:)` (234) call the private `startPlayingCurrentTrack` (273). ⏮/⏭ only continue if already playing (otherwise they move the index and notify). End of track → `nextTrack()` while playing (309-314) → **endless repeat over the whole list**, no repeat-off mode. Shuffle (245-253): random index ≠ current (if > 1 track). Adding files never plays; first new track becomes current (266). Pause = `AVAudioPlayer.pause()`, resume = same player `play()`. New track = new `AVAudioPlayer`, `prepareToPlay()`, volume applied.
* Log: `music: starting <title> — always from a click in the music card` (302).
* Music state feeds other features: garlands and buddy dance speed get a ×1.45 boost while playing (Festive 53, Buddies 1478); the screensaver shows `"♫  <title>"`.

---

## 4. Screensaver / idle / fullscreen / sleep

### 4.1 Idle trigger (`AppDelegate.swift:194-206`)

Timer every **5.0 s**: if `Cfg.screensaverIdleSeconds > 0` and the saver is not active, read `CGEventSource.secondsSinceLastEventType(.combinedSessionState, eventType: ~0)` (seconds since the last input event of any kind); if `idle ≥ threshold` → `closeSettings()`, `auroraSaver.start()`. Manual start ignores the threshold (T14). Nothing pauses the snow underneath; the saver's own windows simply cover it.

### 4.2 `AuroraScreensaverController` (Screensaver 487-611) — state machine

States: **inactive** → **active**.

* `start()` (493): no-op if active or no displays. For **every attached display** (`DisplayInfo.current()`, regardless of the snow selection): borderless non-activating opaque black panel covering `display.frame`, level `screenSaver + 5` (538), `canJoinAllSpaces | fullScreenAuxiliary | ignoresCycle`, alpha 0 → **1.0 over 0.45 s** (518); `SKView` at **60 fps** (547) with `AuroraScreensaverScene(size: display.frame.size)`, `resizeFill`; on the **main display only** an `AuroraClockOverlayView`. Clock timer 1.0 s (508). Record mouse position and open time; hide the cursor. Log `aurora screensaver: covering N display(s)`.
* Exit: global + local monitors for `mouseMoved, leftMouseDown, rightMouseDown, keyDown`; ignore everything during the first **0.65 s**; a `mouseMoved` is ignored until the pointer is ≥ **16 pt** from the start position (577-581).
* `stop()` (585): unhide cursor, stop clock timer, remove monitors, each panel fades to 0 over **0.28 s** then SKView paused, `orderOut`, `close`. Also called on `applicationWillTerminate`.

Scene (`AuroraScreensaverScene`, 24-321) numbers: bg (0.05,0.04,0.03). Photo `assets/screensaver_bg.jpg` aspect-fill, slow scale 1.000 → 1.045 → 1.000, 28 s each way (103-112). Fire glow: soft radial sprite 0.16 w × 0.18 h at (0.44 w, 0.42 h), colour (1,0.48,0.14), additive, α = 0.20 + 0.10·sin(6.2t) + 0.05·cos(10.4t). 9 bokeh orbs `(x,y,size,alpha)` = (0.64,0.82,46,0.26), (0.68,0.72,62,0.28), (0.61,0.66,54,0.24), (0.73,0.62,66,0.28), (0.66,0.54,58,0.26), (0.76,0.50,72,0.24), (0.58,0.52,52,0.22), (0.93,0.42,68,0.24), (0.96,0.34,54,0.22); colour (1,0.90,0.56) for idx mod 3 == 0 else (1,0.78,0.36); α = base·(0.55 + 0.52·sin(t·speed + phase)), speed 1.3 + 0.4·(idx mod 4), phase 1.1·idx. 24 rising motes (4.5–11 pt, α 0.16–0.40, 6–15 pt/s, x = baseX + sin(0.75t + φ)·18, wrap at 0.92 h → 0.08 h). 64 soft flakes in 3 layers (sizes 2.5–4.5 / 5–8 / 10–16 pt, α 0.18–0.36 / 0.28–0.52 / 0.10–0.20, z 15+layer, fall 16–44 pt/s, x drift `sin(0.75t+φ)·(8…20) + 6`), 14 crystal flakes (11–18 pt, α 0.24–0.46, fall 20–34, drift 10–22, spin ±0.8 rad/s); wrap at y < −22 ↔ h + 22. Golden sleigh: first at **1.6 s**, then every **15–22 s**, 11 s crossing at `y = baseY + sin(πp)·44 + sin(4πp)·5`, baseY = h·(0.58…0.68), scale 0.70, spark every 0.06 s. Textures: soft radial 64×64 (white 1 → 0.44 at r 0.36 → 0); crystal 48×48, 6 arms length 18 lw 1.8, branches (0,10)→(±5.5,14.5) lw 1.3, colour (1,0.98,0.94,0.92). `dt` clamped to 1/20 s.
Clock overlay (324-483): top vignette over the top 42 % ((0.02,0.02,0.03) 0.46 → 0.14 → clear); date `"M月d日 EEEE"` (zh_CN) 25 pt rounded semibold; time `"HH:mm"` 138 pt rounded bold; countdown pill (bg (0.08,0.06,0.05,0.48), border (1,0.86,0.54,0.38) 1 pt, r 15, text 13.5 pt rounded medium (1,0.93,0.74,0.96), padding 16/6): Dec 24 → “🎄 平安夜快乐 · Silent Night”, Dec 25 → “🎄 圣诞快乐 · Merry Christmas”, else “🎄 距离圣诞节还有 N 天  ·  Merry Christmas” (N > 0, next Dec 25, target year + 1 when after Dec 25), fallback “🎄 温馨圣诞木屋 · SnowTale”; music line “♫ title” 13.5 medium (0.88,0.96,1.0,0.90); hint “移动鼠标或按任意键返回桌面 · SnowTale” 12 pt white @ 0.46 at bottom − 24; stack top at 72 pt; text shadow black @ 0.48, blur 24, offset (0, −5).

### 4.3 Fullscreen-app detection (per display) — `SnowScene.pollWindows` (`SnowScene.swift:1336-1503`)

Runs whenever the coordinator's shared window list gets a new generation (rate: every `Cfg.pollInterval`, 1/30 s normal / 1/15 s battery; hidden overlays poll every 0.5 s). Input: `CGWindowListCopyWindowInfo([.optionOnScreenOnly, .excludeDesktopElements])`.

1. First pass: `menuBarVisible` = an on-screen layer-24 window owned by "Window Server" with alpha ≥ 0.5 intersecting this display and `minY ≤ display.minY + 2`; Dock window = on-screen layer-20 window owned by "Dock"/“程序坞” → `dockWindowOnScreen`, `dockBounds` (counts for every scene).
2. Second pass per window (skip own pid, off-screen, storeType 0, alpha < 0.05, w < 80 or h < 40, not intersecting this display, hidden/terminated apps, system chrome by bundle id/owner name, QuickLook and layers 1…19 (those only become occluders), anything not layer 0, apps whose activation policy ≠ `.regular`).
3. Host display = display with the largest shared area. `notchSafeTop = max(56, host.h·0.055)`, `reachesBottom = b.maxY ≥ host.maxY − 2`, `reachesTop = b.minY − host.minY ≤ notchSafeTop`, `keepExistingFS = hasFullscreenApp && t ≥ spaceGraceUntil` (grace = 1.0 s after a Space switch, 285-287).
4. Verdict:

```swift
let dockIsOnHost = dockBounds.map { areaShared($0, host) >= $0.width * $0.height * 0.5 } ?? (hostsDock && host == myDisplay)
let dockHoldsBottom = dockIsOnHost && !autoHideDock
let dockHiddenHere = dockIsOnHost && !dockWindowOnScreen
let isNativeFullscreen = host == myDisplay
    && b.width >= host.width * 0.99 && reachesBottom && reachesTop
    && (b.height >= host.height * 0.99 || dockHoldsBottom || dockHiddenHere || !menuBarVisible || (keepExistingFS && dockIsOnHost))
```

Finder's desktop (menu bar and Dock both visible) is excluded. A verdict flips `hasFullscreenApp` → `onFullscreenChange` → `applyFullscreenSceneVisibility` → log `fullscreen: <name> id=<id> on (<evidence>; menuBar=… dockOnScreen=… dockAutoHide=…)` (1495). Windows ≥ 92 % wide and ≥ 85 % high that are not fullscreen are occluders only (no pile on top).

What "fullscreen" does inside the scene (499-571): Dock snow removed; drag cancelled; cannon hidden; buddies' ladders/parachutes removed, velocities zeroed, hidden; trees hidden; falling/thrown balls deleted, parked balls hidden; gifts hidden; running sweepers removed (cleanup cancelled); ground body/shade/rim hidden and mound growth off; clumps recycled; all window piles and garlands removed; reindeer removed; the overlay stops taking mouse events. `update()` (575-603) keeps flakes falling and `stepSantaGifts`/`stepCleanup` running but skips trees, buddies, Dock-hover shake and balls. Leaving fullscreen: ground, cannon, buddies, balls, gifts shown again, trees per setting, `updateDock()`, `syncTreeTargets()`.

Overlay level (`MultiDisplay.swift:1232-1283`): `hide = isFullscreen && !Cfg.showOverFullscreen`. Hidden overlay = render loop paused + window ordered out. While any overlay is hidden a **0.5 s** timer refreshes the window list and calls `pollWindows(dt: 0.5)` for those scenes; when they leave fullscreen they are un-hidden unless stopped/suspended. `reapplyFullscreenRule()` re-evaluates all overlays when S17 toggles. A new overlay created while its display is fullscreen gets the same treatment (1130-1145).

### 4.4 Sleep / wake / Space switch

`screensDidSleep` or `sessionDidResignActive` → `setSuspended(true)`: render loops paused (unless hidden for fullscreen), windows stay. `screensDidWake` / `sessionDidBecomeActive` → `setSuspended(false)`, order fronts, refresh icon. `activeSpaceDidChange` → `handleSpaceChange` (1340-1350): each scene `noteSpaceChange()` (1 s grace), un-pause + order front where not stopped/suspended/hidden, Dock poll at once. Logs `state: rendering suspended|resumed on N display(s)`.

### 4.5 Pause (⏸) — `setStopped` (`MultiDisplay.swift:1286-1326`)

Stop: `snowfallEnabled = false`, `clearAll()` on every scene, then after **0.08 s** (let the last clumps land; guarded by a generation counter) `clearAll()`, `isPaused`, render paused, windows ordered out. Resume: `clearAll()`, snowfall on, un-pause, re-apply the fullscreen rule, order front unless suspended. Timed events do not advance while nothing animates (`activeTime` only grows with a running scene, 564-572). Log `state: snow paused|resumed on N display(s)`.

---

## 5. Stats and diagnostics

### 5.1 Stats (`ConfigAndStats.swift:75-140`)

`flakesToday` (+1 per landed non-clump flake, `SnowScene.swift:1889/1901/1909`, flushed at most every **2.5 s**), `snowmenBuilt` (+1 per completed snowman, `SnowScene.swift:946`), `plowTrips` (+1 per sweep that actually created a sweeper, `SnowScene+Festive.swift:1063`; snowman and plow flush immediately). Day roll: `dayKey` ≠ today → `flakesToday = 0`. Keys as in §1.1. **Never written while any `SNOWTALE_TEST_*` variable is set** (`LaunchOptions.isTestRun`, `MultiDisplay.swift:86`). Flush on quit (`AppDelegate.swift:208-211`, 1911-1915).

### 5.2 Debug log (`MultiDisplay.swift:10-17`)

Enabled only when env `SNOWTALE_DEBUG=1`; written to **stderr** as `[wic +<systemUptime, %.2f>s] <message>`. Complete list of messages:

| Prefix | Format | Where |
|---|---|---|
| selection | `saved display ids [<ids>]` | MultiDisplay 686 |
| selection | `ignoring the request to switch off the last display <id>` | 1068 |
| selection | `display <id> switched on|off, saved ids are now [<ids>]` | 1079 |
| overlays | `no displays attached (<reason>) — keeping N existing overlay(s)` | 1107 |
| overlays | `N active after <reason>: <name>#<id>, …` | 1127 |
| overlay | `created on <name> id=<id> frame=(…—…) backingScaleFactor=<s> pixels=<W> × <H> 像素` | 1132 |
| overlay | `removed from <name> id=<id>` | 1150 |
| dock | `on <name> id=<id|- > — <how>` (how ∈ "Dock frame measured through Accessibility" / "the display keeps a strip free at its bottom|side for the Dock" / "no trace of the Dock (auto-hidden?); the main display is assumed" / "the measured Dock frame lies on no display; the main display is assumed") | 1198 |
| fullscreen | `<name> <entered|left> fullscreen, overlay <hidden|shown>` | 1251 |
| fullscreen | `<name> id=<id> on (<owner> <w>x<h>: <covers the display|the Dock holds the bottom edge|the Dock is hidden|the menu bar is hidden|kept from before>; menuBar=<b> dockOnScreen=<b> dockAutoHide=<b>)` / `… off` | SnowScene 1495 |
| state | `snow <paused|resumed> on N display(s)` | 1325 |
| state | `rendering <suspended|resumed> on N display(s)` | 1336 |
| scheduler | `meteor on N display(s), leftToRight=<b>` | 583 |
| scheduler | `snowplow sweep (force=<b>) on N display(s)` | 608 |
| scheduler | `<Santa + reindeer|reindeer> flight #<n> <reason>, leftToRight=<b>, santaDropsGifts=<b>, launched on N display(s)` | 642 |
| buddy | `<kind> parachuted onto display <id>` | 806 |
| buddy | `<kind> strolled <left|right> onto display <id>` | 858 |
| crew | `<id>=<n> <id>=<n> … after <reason> (<j> joined, <s> seen off)` | 960 |
| sound | `<reindeer bells|Santa chime> skipped (🔔 音效 is off)` | Audio 74 |
| sound | `<name> playing[ (muted by SNOWTALE_TEST_MUTE)], audio engine running=<b>, player playing=<b>` | 64, 133 |
| sound | `<name> could not start, audio engine error: <err>` | 67, 135 |
| sound | `🔔 音效 switched on|off` | AppDelegate 2053 |
| music | `starting <title> — always from a click in the music card` | Audio 302 |
| visiting | `automatic visiting on, pace <少|中|多>` / `automatic visiting off` | 1765 |
| visiting | `<message from 来一次串门>` | 1785 |
| aurora | `screensaver: covering N display(s)` | Screensaver 505 |
| test | `overrides active: <sorted keys>` | 174 |
| test | `command file: <path>` | 284 |
| test | `command: <line>` | 303 |
| test | `status item skipped (SNOWTALE_TEST_NO_STATUS_ITEM)` | 233 |
| test | `crew=<c,c,c,c,c,c> switch=on|off` | 2169 |
| visit | `visit: automatic visiting is switched off` / `visit: no buddy able to travel` / `buddy <kind> parachuted from display <a> onto display <b> (test-forced)` | 2159, 899-903 |
| snapshot | `could not create <dir>: <err>` / `no image from the scene on <name>` / `no PNG …` / `<name> id=<id> <w>×<h> px, hidden=<b> -> <path>` / `could not write <path>: <err>` | 2098-2119 |
| dump | `<n> lines -> <file>` / `could not write <file>: <err>` | Festive 382, 384 |

Unconditional stdout prints (not gated): `❄︎ 冬雪已经在飘了 — 请查看菜单栏的 ❄︎ 图标。` (second instance, `main.swift:22`); `❄︎ 程序坞：<status>` whenever the Dock status key changes (`SnowScene.swift:1666-1669`); the one-time Accessibility hint (`ConfigAndStats.swift:213`); the `--render-settings-png` lines (2184-2196).

### 5.3 Test overrides and command channel

Environment switches (`LaunchOptions`, `MultiDisplay.swift:21-93`), all "no effect on a normal launch":

| Variable | Effect |
|---|---|
| `SNOWTALE_LOCK_PATH` | other single-instance lock file (default `/tmp/winter-is-coming.<uid>.lock`) |
| `SNOWTALE_TEST_SELECT="id,id"` | display selection override for this run |
| `SNOWTALE_TEST_SOUND=1` | sound effects on for this run |
| `SNOWTALE_TEST_NO_INTERACT=1` | overlays never capture the mouse |
| `SNOWTALE_TEST_FAST_MIGRATE=1` | parachute pace (2…4 s first, 4…7 s then) |
| `SNOWTALE_TEST_NO_STATUS_ITEM=1` | no menu-bar item |
| `SNOWTALE_TEST_INVISIBLE=1` | overlays fully transparent |
| `SNOWTALE_TEST_SNAPSHOT=<dir>` + `SNOWTALE_TEST_SNAPSHOT_DELAY="6,25"` (default `8`) | write each scene as PNG at those seconds |
| `SNOWTALE_TEST_FORCE_SANTA=<s>` / `SNOWTALE_TEST_FORCE_DEER=<s>` | forced flight that many seconds after launch |
| `SNOWTALE_TEST_MUTE=1` | silent mixer / player |
| `SNOWTALE_TEST_COMMAND_FILE=<path>` | command channel (below) |
| any `SNOWTALE_TEST_*` | `isTestRun` = true |

`applyTestOverrides()` (163-172), run first thing in `main.swift`, pins for this process: `soundEffectsKey = true` (only with `SNOWTALE_TEST_SOUND`), `selectedDisplayIDsKey` (only with `SNOWTALE_TEST_SELECT`), and — for **any** test run — `dockBuddyEnabledKey = true`, `buddyCountsKey = [1,1,1,1,1,1]`, `buddyVisitingKey = true`, `buddyVisitFrequencyKey = 1`. Reading goes `testOverrides[key] ?? defaults` (179); in a test run every write goes to `testOverrides` only (183-187). `loadCrew()` (155) copies the four crew/visit keys into `Cfg` once at launch. Keys that are *not* pinned (none today beyond those above — all six `Persisted` keys are covered; the music-path and stats keys are simply never written in a test run) would read the real machine's settings — HANDOFF asks that every new persisted key be added here.

Commands (`TestCommand`, 194-266): the listener (269-306) polls the file every **0.4 s**, acts when `mtime + text hash` changes, on the **last non-empty line**: `select=<id,id>`, `toggle=<id>`, `rebuild`, `pause`, `resume`, `santa`, `deer`, `sweep`, `sound=on|off`, `jingle=on|off`, `aurora`, `dump=<path>` (writes `<path>.<display id>`, format in Festive 336-386), `snapshot=<dir>`, `visit`, `autovisit=on|off`, `crew=<kind>:<count>[,…]` (kinds 0…5, counts 0…3, applied one chip-step at a time, 2160-2169). Handlers mirror the UI (`handleTestCommand` 2125-2176).
`dump=` line format: `display id=… size=WxH`, `state fullscreen=… groundHidden=… buddies=… buddiesHidden=… hostsDock=…`, `buddies x,y,kind;…`, `polls <n> menuBar=… dockOnScreen=… dockAutoHide=… dockBounds=x,y,w,h|none fullscreenWhy=…|-`, `order i=… id=… rect=x,y,w,h raw=…`, `occluder i=… raw=… rect=…`, `pile id=… x=… top=… w=… cols=… visible=<a-b,c-d> snow=<sum>`, `garland id=… hidden=… width=… bulbs=… drawn=… exposed=… overCovered=… wireDrawn=n/m`.

Smoke test contract (`dev/macos/smoke-test.sh`): launches with `SNOWTALE_LOCK_PATH`, `SNOWTALE_DEBUG=1`, `NO_INTERACT`, `NO_STATUS_ITEM`, `INVISIBLE`, `MUTE`, `COMMAND_FILE`; asserts log substrings `selection: saved display ids []`, `overlay: created on … id=<n> `, `dock: on .* id=<n> — `, `selection: ignoring the request to switch off the last display <n>`, `overlays: <N> active after test command`, no `music: starting`, with sound off `sound: Santa chime skipped` + `sound: reindeer bells skipped` and no `audio engine running`, with `SNOWTALE_TEST_SOUND=1` `… playing (muted by SNOWTALE_TEST_MUTE), audio engine running=true`, plus `scheduler: Santa + reindeer flight #1`. Other suites (`buddy-crew-test.sh`: `crew=`, `autovisit=`, `visit`, `toggle=`, `select=`; `buddy-migration-test.sh`, `fullscreen-test.sh`, `occlusion-test.sh`) run only on a real Mac. HANDOFF: CI covers only the smoke test on one 1024×768 display; Linux has no buddies; horizontal side-by-side migration never ran on hardware.

---

## 6. Launch behaviour

### 6.1 Start-up (`main.swift:3-30`)

1. `Persisted.applyTestOverrides()`, `Persisted.loadCrew()`.
2. `--render-settings-png <file>` → draw the panel to PNG and `exit(0)` (no lock, no status item, no overlay).
3. **Single instance**: `open(lockPath, O_CREAT|O_RDWR, 0o644)` + `flock(LOCK_EX|LOCK_NB)`; failure prints the 冬雪已经在飘了 line and exits 0.
4. `app.setActivationPolicy(.accessory')` (no Dock icon; `LSUIElement` true in `make-app.sh:63`). Bundle id `com.snowtale.desktop`, executable `WinterIsComing`, min macOS 13.0.
5. `applicationDidFinishLaunching` (162-202): wire coordinator callbacks, `snow.start()`, music mute/notifications, status item + panel, observer for `didChangeScreenParametersNotification` → `screensChanged`, sleep/wake/Space observers, idle timer, test hooks. No window shows a splash; nothing is read from the network anywhere (no `URLSession`/`NSURLConnection` in Sources).

### 6.2 Login item (`AppDelegate.swift:96-144`)

On: create `~/Library/LaunchAgents/com.snowtale.desktop.plist` (Label `com.snowtale.desktop`, `ProgramArguments [exe]`, `RunAtLoad true`, `KeepAlive false`, `LimitLoadToSessionType Aqua`; exe taken from `/Applications/...` or `~/Applications/...` when launched from a DMG), then `launchctl enable gui/<uid>/<label>` and `launchctl bootstrap gui/<uid> <plist>`. Off: `launchctl disable …`, delete the file. State = file exists.

### 6.3 Overlays (`MultiDisplay.swift`)

Overlay window (427-470): borderless non-activating transparent panel at `display.frame`, level `statusWindow + 1`, `canJoinAllSpaces | stationary | fullScreenAuxiliary | ignoresCycle`, ignores mouse events until a ball/buddy/gift/tree is under the pointer and the pointer is not over the panel (`updateMouseCapture`, `SnowScene.swift:620-643`), 60/30 fps, scene size = frame in points.

### 6.4 Displays added / removed / re-arranged

`screensChanged` → `scheduleRebuild(reason)` (1086-1095): debounced **0.25 s** (bursts), then `reconcileOverlays` (1103-1128): wanted = saved selection ∩ attached, or all attached when none matches (`DisplaySelection.resolve`, 413-424); existing overlay with the same id but different geometry → `move(to:)` (495-510: keep the snow, move the window, re-layout the scene if the size changed, else rebuild garlands if the menu-bar inset changed); new displays → `makeOverlay` (1130-1145, respects pause/sleep/fullscreen); gone → `remove` (tearDown). No displays attached → keep what exists (1106-1109). If the set of display ids changed and the crew was already placed → `settleCrew(reason:)`. Then `onOverlaysChanged` → panel's display card rebuilt and the panel resized, and `applyFrameRate()`. Switching a display off keeps unplugged ids in the saved list (1071-1076).

### 6.5 Crew placement and Dock moves

* Dock host (`pollDock` 1189-1208, `dockHost` 1210-1230): from the measured Dock rect = display with the largest overlap; without it: first display whose visible frame leaves > 20 pt free at the bottom, then at a side, else the main display. Poll interval 0.45 s, or 0.09 s while the pointer on the Dock display is within 150 pt of the bottom (`advanceDockPoll` 1176-1187). First answer sets `dockKnown`.
* `settleCrewIfNeeded` (919-925): on the first buddy step, once `dockKnown` or **1.0 s** after start → `settleCrew("startup")`.
* `settleCrew(reason)` (930-966): switch off → remove all buddies everywhere. Else per kind compute `crewTargets` (≈1006-1022): Dock lovers (🐶 🐧 🧝) all go to the scene with `hostsDock`; others by largest remainder on each display's **area share** (`crewShares`, ≈995-1000; ties to the larger display). Then, per kind, see off (animated) from the scene furthest above its target (last buddy of that kind) and pop in (animated, `nth:` placement) on the scene furthest below, until every scene matches. Runs at startup, display join/leave, Dock display change (`dockMovedToAnotherDisplay` 986-990 → next main-loop turn, "the Dock moved"), the crew switch, and chip changes via `adjustCrew` (968-984: exactly one buddy moved for ±1).
* Visiting (P3): walk-across when a ground buddy reaches x ≤ 44 or ≥ w − 44 (`buddy(_:of:reachedEdgeAtX:)` 832-861) and a horizontally touching display exists (edges within 3 pt, ≥ 80 pt vertical overlap, `horizontalNeighbor` 714-729) with chance **0.72** (`buddyWalkAcrossChance`, 758); parachute visits per display on a timer — pace (766-772): 少 (150…240 s first, 240…420 s then), 中 (45…80, 100…200), 多 (18…36, 36…80); target = a visitable scene with fewer buddies, else any when all equal (`maybeSendBuddyVisiting` 785-808); drop x between 70 pt and w − 70. Off: edges behave as if nothing bordered them and no parachute visits. Changing the pace clears all pending visit times (`visitPaceChanged` 777). `visitNow` (878-897): prefers landing on the display under the mouse, then any; strolling buddies first, then resting ones ignoring cooldown.

### 6.6 Timed events (one clock for all displays, `TimedEventScheduler` 544-646)

`activeTime` advances only while ≥ 1 scene animates; dt clamped to 0.2 s. Meteors: first after **18 s**, then every **20…36 s** random, direction random, all displays at once, not in battery mode. Once per second (588-601): targets = running scenes without a fullscreen app; if none, or any cleanup is running → nothing this second. **Sweep** when `autoClear && (any ground fullness ≥ 0.8 || activeTime − lastSweepAt ≥ sweepInterval)` — so with 自动铲雪 off the interval never fires either; `lastSweepAt` starts at 0 (first interval sweep 180 s after launch). **Flight** when `activeTime − lastFlightAt ≥ reindeerInterval` (first at 600 s) and no target has a reindeer: `fly(santa: Cfg.santaWithReindeer, forced: false)`; direction random; Santa flights drop gifts with probability `0.50 + 0.48·0.74^(n−1)` for Santa flight n (625); flight duration 9.0 s (`Cfg.reindeerFlightDuration`); plow base sweep 7.0 s (`Cfg.sweepDuration`).

---

## 7. README feature list vs. implementation

| README promise (“✨ 核心特性”) | Found? | Where |
|---|---|---|
| 多显示器： one snow layer per selected display, per-display switches in card and ❄︎ menu, multi-select, default all, remembered, at least one kept | ✅ | `MultiDisplay.swift:1055-1083` (`setDisplay`), 1103-1128; `AppDelegate.swift:1973-2035`, 301-316; keys §1.1 |
| Rebuild after plug/unplug/resolution/arrangement; fullscreen judged per display | ✅ | 1086-1128; `SnowScene.swift:1336-1503` |
| Dock snow and Dock trees only on the Dock display; crew shared across the computer and re-dealt | ✅ | 1189-1230; 930-984 |
| 三层景深： soft round grains + hex crystals, perspective scale, warm glint on landing | ✅ (anchors only) | `SnowScene.swift` flake spawn 418-419 (`inFront`, layers), `stepFlakes` 1846; textures in `SnowPhysics.swift` |
| 下雪强度 40…950, flake size, wind direction, drift depth live | ✅ | §1.2 S6-S9 |
| Snow on window tops, Dock and screen bottom (incl. the gap under the Dock); Dock outline without Accessibility | ✅ | `CoreDockGetRect` dlsym `ConfigAndStats.swift:147-157`, `queryFrame` ≈220-262, `estimateFullDockWidth` `SnowScene.swift:1748-1773`, `applyDockFrame` 1599-1700 |
| macOS 26 Liquid Glass corner adaptation | ✅ (macOS-only) | `#available(macOS 26.0, *)` at `SnowScene.swift:1517-1521`, 1608-1635 |
| Swipe to roll snowballs, drag/throw; three stacked → snowman with carrot + scarf | ✅ (anchors) | `mouseDown/Dragged/Up` 671-752, `updateRolling` 1001, `makeSnowman` 882 |
| Balls/snowmen slide to lower windows, shatter on ground/Dock | ✅ (anchors) | `stepBalls` 1142, `release` 471 |
| Fast window drag shakes snow off; piles/garlands only on uncovered parts | ✅ (anchors) | `computeOcclusion` 1775-1793; `syncWindowGarlands` Festive 286-333 |
| 6 buddies, 0–3 each, ≤ 14; dealt by display size; Dock lovers on the Dock display; re-dealt on change | ✅ | §1.3, §6.5; `SnowScene+Buddies.swift` |
| Buddy visiting: walk across horizontally adjacent displays, parachute otherwise, from fuller to empter; 关/少/中/多； 来一次串门 | ✅ | §6.5 |
| Jelly drag, parachute on high throws, 90° wall climbing, bow ladder, snowball cannon | ✅ (anchors) | Buddies 642, 790, 897, 974, 993 |
| 4 plow liveries, speed, 1/3/5/10 min or auto at 80 % | ✅ | S10-S13, §6.6; Festive 951-1066, `makeSnowplow` 1294 |
| Frosted look behind Dock glass; wheels visible in the gap; waterfall of snow when leaving a surface | ✅ (anchors) | Festive 955-1011 (`setupGroundDockOcclusion`), 1124, 1200 |
| Garlands on menu bar and window tops, 4 palettes, breathing twinkle | ✅ (anchors) | Festive 28-100, 155-260 |
| Trees that grow with gifts and shed them when full (9 gifts, 3 per wave) | ✅ (anchors) | Festive 465-811, `canTreeAcceptGift` 627 |
| Santa + 4 reindeer with chime/bells, dropping gifts; sound **off by default**, switched in 「🔔 音效」 | ✅ | §3.1; Festive 1619-1660 (`startReindeer`, `makeReindeer`) |
| 圣诞八音盒： 5 CC-BY tracks, local MP3/M4A/WAV import, **not playing by default** | ✅ | §3.2 |
| Cozy-cabin screensaver | ✅ | §4.2 (uses the photo `assets/screensaver_bg.jpg`) |
| 使用说明： panel opens without stealing focus; closes on outside click **or Esc** | ⚠️ outside click ✅ (377-390); **Esc not implemented** | §8 |
| 开机自启 via user LaunchAgent | ✅ | §6.2 |
| 全屏避让 + 省电模式 (60 → 30 fps) | ✅ | §4.3, S26 |
| 完全离线、零隐私采集 | ✅ (no networking symbols in Sources) | — |
| Météors ("偶遇圣诞流星") | ✅ | Festive 409; §6.6 |

---

## 8. Not determinable from the source / discrepancies

1. **Esc to close the panel** (README “再按 `Esc` 收起”) has no implementation: no `keyDown`/`keyCode`/`cancelOperation` handler outside the screensaver's exit monitor (`Screensaver.swift:523`). [INFERENCE] the panel can never become key (`SettingsPanel.canBecomeKey = false`), so it could not receive the key anyway.
2. `.systemRed/.systemYellow/.systemGreen/.systemBlue/.systemPink/.systemMint` and `NSColor.systemGray` are macOS system colours without fixed RGB in the source; a Linux port must pick approximations.
3. `NSEvent.doubleClickInterval` is system-defined (the code's floor is 0.48 s).
4. Particle-emitter looks (CAEmitterLayer in the sliders, wind track and panel overlay) are GPU-approximated; only the cell parameters above are exact.
5. The screensaver depends on the image `assets/screensaver_bg.jpg` (not procedural); it must ship with any port, and its composition (where the fireplace and tree are) is only implied by the hard-coded bokeh/glow positions.
6. The drawing of flakes, piles, balls, snowmen, buddies, trees, plow, sleigh, garlands, meteors was not read here (out of the assigned files); only anchors are given. HANDOFF notes the fullscreen logic location (`SnowScene.swift` `pollWindows`) and that the buddy rules live in `MultiDisplay.swift`.
7. Mac-only concepts with no Linux counterpart in this spec: Accessibility trust (`DockTracker`, ConfigAndStats 159-262), `CoreDockGetRect`, LaunchAgent/launchctl, Spaces/Mission Control, `CGEventSource` idle time (Linux will need its own idle API and Dock equivalent — e.g. the GNOME dash/panel — before "hostsDock" features can be mapped).
8. `print("❄︎ 程序坞：…")` goes to stdout in normal runs (not behind `SNOWTALE_DEBUG`); a Linux port should probably route it through the debug log.