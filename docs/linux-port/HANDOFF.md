# SnowTale Linux 版完整实现 — 交接文档

> 2026-12-14。给接着干的 agent(或人):读完这一页 + `CONTRACT.md` 就能继续。
> 目标:把 macOS 版的全部功能(积雪、雪球雪人、圣诞伙伴团、串门、雪橇、铲雪车、花环、
> 圣诞树、音乐音效)移植到 Linux 版。**GNOME 扩展优先,X11 独立程序随后**。

## 0. 一句话现状

架构已定型并写好骨架;积雪/雪球/雪人三个模块**已完成且测试全绿**;伙伴、节日(雪橇/铲雪车/花环/树)、
设置面板/音频/schema/翻译**尚未开始**(原定的三个并行 agent 因模型限流挂掉,代码为零,需按
`prompt-*.md` 重新派发);shell 集成层 `core.js` 已写好但完全没跑过。

## 1. 规格文档(都在本目录,从 macOS Swift 源码逐行提取,11.7k 行)

| 文件 | 内容 |
| --- | --- |
| `CONTRACT.md` | **先读**。模块间精确 API 契约:scene.js 暴露什么、buddies/festive 互相调什么。契约与规格冲突时以契约为准 |
| `spec-snow.md` | 雪花模拟、积雪高度场、雪球、雪人、遮挡、全屏 |
| `spec-buddies.md` | 伙伴:6 种外观、行走、抓取抛掷、点击反应、大炮、串门/伙伴团调度(附录 C) |
| `spec-festive.md` | 雪橇/驯鹿/礼物、4 款铲雪车、花环、圣诞树、流星、摇落积雪、暴雪爆发 |
| `spec-panel-audio.md` | 设置面板每一项(标签/范围/默认值/联动)、音乐与音效合成、统计 |

## 2. 已确定的设计决策(不要再改)

1. **无 Dock:只做底部栏**(用户原话)。地面条 = 屏幕底边(y=0)。macOS 的 Dock 行走面、
   Dock 梯子、Dock 上的树/铲雪、推树下水等**不存在**;窗口顶积雪和窗台行走面**存在**。
   树 placement 为 'dock' 时落到地面条两端。
2. 坐标系与 macOS 一致:**x 向右、y 向上、原点显示器左下角**(绘制时翻转 cairo)。
3. 渲染:每个显示器一个全屏透明 `St.DrawingArea`(cairo),雪花照旧;伙伴等可交互对象是
   叠加的 reactive 子 actor(St.Widget,只盖住自己身体)。cairo 画一切,无图片资源。
4. **输入已实测验证**(headless GNOME Shell 46):插入 `uiGroup` 中 `global.window_group`
   之上、`panelBox`/键盘之下的容器,其 reactive 子 actor 能收到 button/motion 事件;
   容器自身 non-reactive 即可穿透雪花区域。证据见第 6 节。
5. 双 shell 版本:`esm/`(shell 45/46,ESM import)+ `legacy/`(shell 42,classic imports),
   共享 `snowtale/` classic 模块(单 var IIFE,**只有顶层 var 导出**;导入路径是
   `imports['SnowTale@phanerozoicc'].snowtale.<文件名>.<顶层var>`)。
6. 场景模块(pile/particles/snowballs/buddies/festive/festiveart/scene)**纯逻辑无 GNOME 依赖**,
   可在 plain gjs + Docker 里测。随机只用 `scene.rnd`,时间只用 `scene.t`/`dt`。
7. 音乐:`linux/music/*.opus`(已用 ffmpeg 从 `assets/music/*.mp3` 转好,11 MB,96k Opus,
   host 的 gstreamer `opusdec` 已验证存在),Makefile 已把 opus 拷进 zip/deb 的
   `<extdir>/music/`。音量/播放用 GStreamer(`imports.gi.Gst` 在 shell 里可用,已验证 `Gst.init`)。
8. 设置持久化:GSettings(schema 需要扩到 macOS 面板的全部项,见 spec-panel-audio §6)。
   shell↔prefs 进程间通信用 chrome keys:`command`/`command-serial`/`music-state`/
   `music-current`/`music-tracks`/`fullscreen-hidden`/`visit-message`/`visit-message-serial`
   (已在 cfg.js 里声明,schema 还没加)。
9. 统计(flake 计数/雪人/铲雪次数)全机汇总,由 core.js 存进 GSettings。

## 3. 文件状态(精确)

### 已完成、测试绿

| 文件 | 行数 | 状态 |
| --- | --- | --- |
| `snowtale/pile.js` | 346 | ✅ `tests/test-pile.js` 8/8 绿 |
| `snowtale/particles.js` | 257 | ✅ `tests/test-particles.js` 6/6 绿 |
| `snowtale/snowballs.js` | 952 | ✅ `tests/test-snowballs.js` 11/11 绿(含拖拽叠雪人) |
| `tests/scene-harness.js` | 240 | ✅ 测试基建(Stub 各模块、makeScene、fakeCr) |
| `snowtale/paint.js` | ~230 | ✅ cairo 助手,含 quadTo/radialGradient/OPERATOR_ADD |
| `snowtale/cfg.js` | ~300 | ✅ 全部设置 key 定义 + snapshot;**注意 chrome key 机制** |
| `linux/music/*.opus` | 5 首 | ✅ 已转换 |

测试命令(docker 镜像已建好,名为 `snowtale-gnome-headless:24.04`):
```bash
docker run --rm -v /home/unt/code/prod/SnowTale/linux/gnome-extension:/src:ro \
  snowtale-gnome-headless:24.04 gjs /src/tests/test-pile.js     # 或 test-particles / test-snowballs
```

### 已写好、未测试/未完成接线

| 文件 | 说明 |
| --- | --- |
| `snowtale/scene.js` (628 行) | 场景核心:积雪沉积/遮挡/几何(surface 查询)、鼠标滚动雪球驱动、全屏。窗口生命周期 `_syncWindows` 已按 Swift 语义重写(topmost-first、resize 放雪、拖动抛雪) |
| `snowtale/buddyart.js` (406 行) | 6 种伙伴 + 降落伞 + 大炮 + 小礼物的 cairo 绘制,按 spec-buddies §1.3-1.9 |
| `snowtale/simulation.js` | 已加 `burst()` 与 `step(dt, landTest)` 着陆回调 |
| `snowtale/core.js` (1386 行) | shell 集成:每显示器 SnowView、输入子 actor、顶栏指示器、命令通道、统计汇总、全屏隐藏汇报。**完全没运行过,必有 bug** |
| `esm/extension.js` `legacy/extension.js` | 入口,deps 已接好 |
| `Makefile` | `make zip` 会带上 music;`make test` 跑 tests/test-*.js |

### 还没开始(= 要派发的活)

| 活 | prompt 文件 | 产出 |
| --- | --- | --- |
| 伙伴逻辑 | `prompt-buddies.md` | `snowtale/buddies.js` + `tests/test-buddies.js` |
| 节日场景 | `prompt-festive.md` | `snowtale/festive.js` + `snowtale/festiveart.js` + `tests/test-festive.js` |
| 设置+音频 | `prompt-prefs-audio.md` | `snowtale/prefsUI.js` 重写、schema、po、`snowtale/audio.js` |
| 集成验收 | `prompt-integration.md` | 修 run-tests.js、make zip、headless Shell 46 实测、真实会话实测 |
| X11 移植 | `prompt-x11.md` | Go 版全功能(Go 1.22+,纯 X11) |

## 4. 已踩过的坑(别再踩)

1. **GJS classic 模块只有顶层 `var` 导出**;`function`/`const`/`let` 不导出。
   scene-harness 末尾因此有一串 `var x = x` 再导出。
2. 模块命名空间两层:`snowtale.scene.SnowScene.Scene`(文件名.顶层var.属性)。
3. cairo 没有 quadratic curve:`Paint.quadTo` 已做转换(cairo 只有 cubic)。
   `cr.getCurrentPoint()` 返回数组 `[x, y]`。
4. headless GNOME Shell 46 启动时 overview 是开的,会吃掉全部输入;测试前必须
   `if (m.overview.visible) m.overview.hide()`。
5. **虚拟输入注入**:`vi.click/move` 走 `Clutter.VirtualInputDevice`(见
   `/tmp/snowtale-real/nested/vi.js` 和 `ev.sh`,headless shell 服务脚本在
   `/tmp/snowtale-real/nested/start.sh`,用法 `MONITORS="--virtual-monitor 1000x900 --virtual-monitor 640x480"`)。
6. 真实会话里 xdotool 的 **Return 被输入法(fcibus)吃掉**,无法用来按 Alt+F2 r 重启 shell;
   键盘注入的字母进 preedit。别让 agent 在真实会话乱按键盘。
7. Swift 语义细节(已核对源码,移植时照抄):
   - `Pile.relax` 是**单次从左到右**扫,流量不被 cap 限制,之后再 clamp 到 `[0, caps]`。
   - 雪球**落到地面一定碎**,只有落在窗台积雪上才能叠住;雪人的主要堆法是**拖拽释放**
     (`release()` 里 stackTarget);空中堆叠要求穿过瞬间球心仍高于目标球心(`dy > 0`)。
   - clump 生成后 0.35 s 内不落(ignoreUntil)。
   - 窗口列表 topmost-first;遮挡窗口队列是 z-order 里**更靠前**的窗口。
8. `Pile.release`/`dropOnPile` 等已按 spec 修正;`snowballs.js` 里 `stackFrom` 方向已修正
   (bottom-first 沿 above 链)。

## 5. v1.7.1 发版(与 Linux 版无关,独立的事)

- `package.json`/`linux/x11/main.go` 已是 1.7.1;`release.yml` 文案已改;README/linux 文档已改。
- **还没 commit、没 push、没打 tag**。发版步骤在 `docs/HANDOFF.md` 第 1 节,照做即可。
- 注意:Linux 版完整实现是大功能,完成后版本号应该往后走(比如 1.8.0),别混进 1.7.1。
- x11 Go 侧有一些已修改未提交的文件(display/ext/live_test 等,是之前修 X11 测试的),
  提交时注意 reviewer 过目。

## 6. 输入验证证据(Shell 46 headless,2026-12-14)

- 插入 `uiGroup`、位于 `window_group` 之上的 non-reactive 容器:其 reactive 子 actor
  (St.Widget)**能收到** press/motion/release;`get_actor_at_pos` 命中链 …kid < box < uiGroup。
- 容器放在 `panelBox` 之下会吃不到(被面板遮);正确位置:`set_child_above_sibling(box, global.window_group)` 之后再确认在键盘 actor 之下(headless 无键盘 actor,真机有)。
- `global.get_pointer()` 可用;`Clutter.DragAction/Gesture/ClickAction` 在 46 均存在。
- `imports.gi.Gst.init(null)` 在 shell 内成功。

## 7. 立刻要做的事(顺序)

1. 派发三个实现 agent(buddies / festive / prefs-audio),prompt 已备好,可同时跑。
2. 全部绿后跑集成 agent(prompt-integration):修 `run-tests.js` 的 schema/翻译检查、
   `make zip`、headless 46 加载实测、`install.sh` 到 `~/.local` 真实会话实测。
3. X11 移植(prompt-x11)。
4. 更新 `linux/README.md`/`README.md` 的“未在真机验证”说法与功能矩阵。
5. 发版。
