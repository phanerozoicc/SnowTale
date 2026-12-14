# 交接与开发计划

> 2026-12-14，v1.7.0 发布后的第二天。给接下来接手的人（或 AI 助手）：读完这一页就能接着干。过时的内容直接改，做完的事从这里删掉。

## 现在在哪

- `main` 在 `079e0ae`，CI 全绿（macOS、Linux 两个工作流）。v1.7.0 发布于 2026-12-13，标签指向 `c3e5313`。
- **v1.7.0 有一个影响多屏用户的问题**：没有 Dock 的那块显示器上，只要开着一个最大化的窗口，就会被当成“全屏应用”——伙伴站着不动，地面的积雪消失。已经修好，还没发版。
- 之后又加了“伙伴团全机一队”和“自动串门”设置，见下表。
- 这些都只动了 macOS 的代码；Linux 版没有变化，也没有桌面伙伴。

| 提交 | 内容 |
| --- | --- |
| `c86c38e` | 修复：没有 Dock 的显示器上，最大化窗口不再被当成全屏应用；全屏的显示器不再接收串门 |
| `7ce1bb1` | 伙伴团全机一队（面板里的数字是整机总数，按显示器大小分到各屏）；「🪂 自动串门」关 / 少 / 中 / 多 和「🪂 来一次串门」；伙伴数量、总开关、串门档位重启后保留 |
| `bee89ff` | 伙伴团等测到 Dock 在哪块屏之后再安置，启动时不再先落错屏再挪动 |
| `079e0ae` | 降落伞从伙伴多的屏飞往伙伴少的屏，不再把某块屏飞空 |

在 Mac 上验证过（`079e0ae` 的代码，两块上下排列的显示器）：冒烟 30、全屏 16、伙伴团 23、串门 9、遮挡 80 项，全部通过。串门测试里“从侧边走到另一块屏”一项因屏幕排列跳过。

## 没做完的事

### 1. 发 v1.7.1 —— 在 Linux 上就能做

macOS 安装包由 GitHub 的 macOS 机器编译，本机只需要 git 和登录过的 `gh`。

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
- **Linux 版没有桌面伙伴。** 伙伴、串门都只在 macOS 版里；要让 Linux 也有，是一个需要先设计的新功能。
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
