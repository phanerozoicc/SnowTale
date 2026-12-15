# 交接与开发计划

> 2026-12-14，v1.7.0 发布后的第二天。给接下来接手的人（或 AI 助手）：读完这一页就能接着干。过时的内容直接改，做完的事从这里删掉。

## 现在在哪

- `main` 在 `ef0645d` 之后（Linux 真机验证修复已提交）。v1.7.0 发布于 2026-12-13；v1.7.1 **未发**，macOS 侧的修复（多屏全屏判定、伙伴团、串门）都在等它。
- **Linux 版经历了一次大改和一次真机事故，目前的状态**：
  - GNOME 扩展**功能已全**（伙伴团、串门、雪人、礼物、窗口积雪、macOS 风格菜单、偏好设置），192 项单元测试通过；
  - 但在**真机（Xorg + NVIDIA 专有驱动）上不可用**：原版渲染（单块全屏 cairo 画布）让 gnome-shell 占掉一个核的 95%；重写成“场景小 actor + 雪花 Clutter.Content 批量绘制 + 逐雪花裁剪损伤”后 CPU 降了，却出现**屏幕闪烁**和**一次 native 段错误**（`add_rectangles` 栈帧，嵌套 shell 里无法复现）。结论：Xorg+NVIDIA 下，shell 合成器路径对全屏透明动画叠加层没有优化空间。
  - **决策（用户拍板）：Xorg 走 X11 独立程序路线**。X11 程序架构本来就对（XShape 精确覆盖雪的范围、SHM 只推脏矩形，合成成本与雪的面积成正比）；把已移植完成的 Go 场景库（`linux/x11/internal/scene/`，测试全绿、**尚未接线**）接进去。GNOME 扩展留给 Wayland 会话，Xorg 用户文档要写明用 X11 程序。
  - 用户机器上扩展现在处于禁用状态。

### 真机验证确认过的（GNOME 扩展，崩溃发生前）

- 雪花、伙伴、雪人、圣诞树、花环在两屏（上下排列 1920x1080 + 1920x1200）都正常渲染；降落伞串门可见；
- 修复有效：礼物落在积雪表面后不再跳起；雪人沉进雪的深度符合 macOS 原样；
- 之前怀疑的“雪人悬空”有一半是设计行为——雪人/礼物会停在**窗口顶部的积雪**上，窗口关闭后才落地；另一半（礼物在深雪上被弹起）是真 bug，已修（`a803541`）。

### 真机事故的教训（别再犯）

1. 先确认 GPU 合成是否真的在工作（`glxinfo`、shell 进程 maps 里的 NVIDIA/llvmpipe），再谈优化。
2. `Clutter.TextureNode` 的 filter 参数是 `Clutter.ScalingFilter` 不是 `Cogl.PipelineFilter`，传后者抛 “not a valid value”。
3. Clutter 14 里 actor 的 `vfunc_paint` 收到的是 `PaintContext` 不是 PaintNode；往节点树里加东西必须实现 `Clutter.Content` 的 `vfunc_paint_content`。
4. `killall gnome-shell` 次数多了触发 gnome-session 崩溃保护，**直接结束用户会话**（窗口全没）。嵌套 shell（`gnome-shell --headless`）只够验证 API 形状，验证不了真实渲染。

### X11 路线的关键实测（2026-12-14 傍晚，NVIDIA+Xorg 真机）

- **XShape 逐帧更新是全部成本的元凶，不是像素传输、不是合成**。雪花版 app（60fps、normal、单屏）ARGB + 逐帧 ShapeRectangles（约 1000 矩形/帧）：Xorg 38.7% + shell 16.5% + app 6.8% ≈ 62%；**同一场景只是不更新 bounding shape：Xorg 3.3%、shell 5.3%（都回到空闲基线）**。
- 推论：mutter 对全屏 ARGB 窗口的损伤合成在这台机器上是便宜的；X server 侧 SHAPE 区域校验算术才是 CPU 黑洞。**接线时的铁律：ARGB 模式永不逐帧更新 bounding shape（1000+ 矩形/帧的规模）**。
- input shape 放宽：实测每帧（60fps）更新 32 个矩形，Xorg 额外开销 ≈0。成本按 矩形数×频率 线性缩放。合并后的命中矩形（≤64）可以按帧率更新；拖拽期间仍建议 XGrabPointer（为的是指针拖出窗口后事件不断，不是成本）。
- shape 模式（无合成器兜底）没有别的选择，维持原状，但那是罕见路径。
- 真机成本必须用真机量：Xvfb 没有合成器，测不出这条。
- **接线期注意**（离线渲染验证发现）：`scene.Scene` 只是纯世界模型——flake 视口/目标（`Flakes.Resize`+`SimConfig`）、伙伴阵容 spawn、跨屏串门仲裁、输入命中更新，**全部是宿主 app 的责任**（和 JS 侧 core.js 的分工一致）。`scene.Draw` 用 y-up 场景坐标，宿主必须先 `Translate(0,h); Scale(1,-1)`；**falling flakes 不在 Draw 里**，要单独从 `scene.Flakes` 的数组画。2026-12-14 离线渲染验证：雪人/驯鹿/精灵/企鹅/圣诞树/花环/地面积雪/月亮全部正确，与 macOS 一致。
5. `org.gnome.Shell.Eval` 在 Ubuntu 会话里被加固禁用（返回 `(false, '')`）；排查“扩展没跑”先查 `disable-user-extensions`（崩溃保护会置 true）。
6. 这台机器两屏上下叠放（HDMI 1920x1080 在上 y∈[0,1080)，eDP 1920x1200 在下 y∈[1080,2280)，全局坐标 y 向下）。
7. 测 gnome-shell CPU：`/proc/<pid>/stat` 的 utime+stime（jiffies），每秒增量 ÷ 100 即单核占比；**扩展没跑起来时读数毫无价值**——先确认扩展真的在跑再信数字。

## 没做完的事

### 1. 发 v1.7.1 —— 在 Linux 上就能做（**暂缓**：等 X11 真机验证通过后一起发）

macOS 安装包由 GitHub 的 macOS 机器编译，本机只需要 git 和登录过的 `gh`。**2026-12-14 决定**：X11 完整场景（`fc1a6e6`）正在做 CPU 优化与实机验证，1.7.1 推迟到验证通过后发布，发版说明要同时写 macOS 修复和 Linux 完整场景。注意 `linux/x11/main.go` 的 `const Version` 已经是 1.7.1（检查 `git log` 确认是哪次提的）。

1. **改发版说明。** `.github/workflows/release.yml` 的「写 Release 说明」一步里还是 1.7.0 的文案，换成 1.7.1 的：修了什么，伙伴团和自动串门怎么用。
2. **改版本号**：`package.json` 的 `"version"` 和 `linux/x11/main.go` 的 `const Version`，然后运行 `bash dev/check-versions.sh 1.7.1`。
3. **先推 `main`**，等 macOS 和 Linux 两个工作流都通过。
4. **再单独推标签**（和 `main` 一起推的话，两个工作流会各多跑一遍）：

   ```bash
   git tag -a v1.7.1 -m "SnowTale v1.7.1"
   git push origin v1.7.1
   gh run watch          # 等 Release 工作流跑完
   gh release view v1.7.1
   ```

5. **注意**：仓库变量 `RELEASE_DRAFT` 现在是 `false`，Release 一建好就是公开的。想先看草稿再发布，先执行 `gh variable set RELEASE_DRAFT --body true`。

### 2. 发版之后回 Mac 上确认

下载 DMG 装上，开两块显示器看三件事：两块屏上都有伙伴；一分钟内有一次降落伞串门；最大化的窗口旁边伙伴照常走动、地面有雪。

### 3. 已知的缺口

- **横排双屏没在真机上试过。**“从侧边走到另一块屏”只在两台显示器左右相邻时发生。手头这台 Mac 的两块屏上下排列，所以这条路径只经过代码审阅。
- **CI 覆盖不到多显示器。** GitHub 的 macOS 机器只有一块 1024×768 的显示器，CI 里也只跑冒烟测试；遮挡、全屏、串门、伙伴团四套只在 Mac 本地跑过。可以把其中不依赖真实双屏的部分接进 CI。
- **Linux 版正转向 X11 独立程序承载完整场景。** 场景库（buddies、snowballs、piles、festive、particles 的 Go 移植，`linux/x11/internal/scene/`，测试全绿）已完成但尚未接入 app；接入工作分三块：窗口枚举（winlist）、渲染接线、交互输入。GNOME 扩展保留给 Wayland；其在 Xorg+NVIDIA 的渲染事故见上面「教训」。
- **dbusmenu 的导线格式坑**（2026-12-15 实机踩过）：`ItemsPropertiesUpdated` 信号与 `GetGroupProperties` 返回的必须是 `a(ia{sv})`——**元组的数组**。最自然的错误是用 `[]dbus.Variant{dbus.MakeVariant(struct{...})}`（variant 的数组），gnome-shell 的 ubuntu-appindicators 在解包时抛 `TypeError: (destructured parameter) is not iterable` 并**整个菜单静默变空**——托盘图标还在，点开什么都没有，shell 日志里才有线索。同理 removed 数组必须是 `as`（空 `[]dbus.Variant` 会变 `av`）。排查顺序：journalctl --user | grep "not iterable" → gdbus 手动调 GetLayout/GetGroupProperties 对比 spec。
- **X11 程序的用户界面**：托盘菜单（StatusNotifierItem+dbusmenu）保留核心项（暂停/显示器/设置/统计/退出）；全部设置收进 X11 配置窗口（internal/panel，纯 Go immediate-mode，x/image/font 渲染 Noto CJK——TTC 集合格式注意：sfnt 对 .ttc 的支持是最大风险点）。教训：GNOME 弹出菜单不滚动，78 项塞进去底部永远够不着——**dbusmenu 只适合 ≤15 个核心项**。
- **X11 完整场景已接入并实机验证（2026-12-14 晚，`855f0a1`）**：双屏满 60fps，帧耗时 5-8ms，整机 CPU 增加约 +2.8%（16 核机器）；光栅经精灵缓存优化后 26ms→2.5ms/帧。剩余成本是 X 传输序列化（每帧约 730 个小 PutImage 请求），进一步压缩的方向是传输层合批或更粗的雪花推送粒度（注意：矩形合并会推高 Xorg 区域簿记成本，两得权衡，之前两次合并实验都变差了）。降到 30fps 可整体减半（`--fps` 已有）。
- **2026-12-15 午后实测（60fps、强度 130、双屏）**：app 自身约 32% 单核、Xorg 7%、gnome-shell 10%。热点构成：vec.rasterize 39%（疑似精灵缓存没有真正命中，perf 归因待仪表化验证）、copyConvert 20%（逐字节拷贝，应改 32 位字拷贝）、compositeSolid 10%。优化进行中。
- 日志里偶尔出现的 `SKView: no drawables available for rendering. Skipping this frame.` 是 SpriteKit 在窗口暂时画不出来时自己跳过的一帧，两块屏上都有，不影响运行。

## 动这块代码之前要知道的

- 面板上的伙伴数字是**全机的总数**，不是每块屏各一份。分配规则写在 `Sources/MultiDisplay.swift` 里管阵容（crew）那一段的注释里。
- 降落伞串门的规则是“从多的飞往少的”，各屏一样多时才随机。改回随机选目标会让某块屏被飞空（试过）。
- 全屏判定在 `Sources/SnowScene.swift` 的 `pollWindows`：“Dock 不在屏幕上”“Dock 没有自动隐藏”这两条放宽条件只对 Dock 所在的那块屏有效；别的屏上，只有窗口高度占满、或者菜单栏被藏起来，才算全屏。
- 会保留的设置都记在 `Sources/MultiDisplay.swift` 的 `Persisted`。测试实例由 `applyTestOverrides()` 固定住其中一部分，没有固定的会读到这台机器上真实的设置；新加一项会保留的设置时，记得在那里补上。

## 在 Mac 上怎么验证

需要登录着的桌面会话；全屏和串门两套需要两块显示器。

```bash
swiftc -O -target "$(uname -m)-apple-macos13.0" -module-cache-path /tmp/snowtale-dev/module-cache \
       -Xlinker -dead_strip Sources/*.swift -o /tmp/snowtale-dev/WinterIsComing
for t in smoke occlusion fullscreen buddy-migration buddy-crew; do
    dev/macos/$t-test.sh /tmp/snowtale-dev/WinterIsComing
done
```

- 遮挡测试的检查项数取决于当时屏幕上还开着哪些别的窗口，前后次数不同是正常的，看有没有 FAIL 就行。
- 排查问题时用 `SNOWTALE_DEBUG=1` 启动，日志里有每次串门（`buddy … parachuted onto display N`）、阵容安置（`crew: …`）和全屏判定（`fullscreen: …`）。

## 在 Linux 上

读代码、改代码、提交、发版都行；Linux 版的开发和验证见 [linux/README.md](../linux/README.md)。做不了的是：跑上面那几套 macOS 测试、打出 SnowTale.app、看实际画面。
