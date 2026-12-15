# SnowTale for Linux

Ubuntu 22.04 有两个版本，按登录的会话选一个：

| | GNOME Shell 扩展 | X11 独立程序 |
| :--- | :--- | :--- |
| 适用 | GNOME 42 桌面（Ubuntu 22.04 的默认桌面），Wayland 和 Xorg 会话 | Xorg 会话（登录界面选 “Ubuntu on Xorg”）以及其他 X11 桌面 |
| 场景 | 只有雪花与窗顶积雪 | **完整场景**（与 macOS 版对齐）：伙伴团、雪人雪球、铲雪车、圣诞老人、圣诞树彩灯、串门 |
| 界面 | 顶栏菜单 + 偏好设置窗口 | 顶栏托盘菜单 + 图形设置面板（强度/大小/风力滑块、全套开关、统计） |
| 选择显示器 | 顶栏菜单或偏好设置里逐个勾选 | 托盘「设置…」面板里逐屏开关，或 `--displays` 参数 |
| 声音 | 音效与内置圣诞音乐（GStreamer） | 音效与内置圣诞音乐（pw-play/paplay/aplay，默认关闭，设置面板或配置里的 `sound`、`music`、`soundVolume`） |
| 真机建议 | **只建议 Wayland 会话用**；Xorg+NVIDIA 下不可用（见下文） | **Xorg 会话用这个** |
| 安装 | `.deb` 安装包（见下一节），或 `linux/gnome-extension/install.sh` 从源码安装 | `.deb` 安装包（见下一节），或 `go build` |

X11 程序在真机验证过（2026-12-14/15，Ubuntu 24.04、Xorg + NVIDIA 专有驱动、双显示器）：完整场景、托盘、设置面板、拖拽交互、跨屏串门全部实机验证；性能实测 60fps 双屏时程序约占一个核的 12–18%（Xorg 与合成器另有各 5–10%，是合成器路径的固有成本）。GNOME 扩展只在容器里验证过（GNOME Shell 42.9）。真机结论：

- **Xorg 会话请用 X11 独立程序。** GNOME 扩展在 Xorg + NVIDIA 下不可用：gnome-shell 的合成路径对全屏透明动画叠加层没有优化空间，实测单核占用 95%（原版渲染）或屏幕闪烁 + 崩溃（优化渲染）。这不是暂时的 bug，是这条技术路线的结构性限制。
- KDE 等其他桌面的 Wayland 会话不支持。

## 安装包

[Releases](https://github.com/phanerozoicc/SnowTale/releases) 里有 GitHub Actions 构建的安装包，两个版本装在同一个包里：

| 文件 | 内容 |
| :--- | :--- |
| `snowtale_<版本>_amd64.deb`、`snowtale_<版本>_arm64.deb` | `/usr/bin/snowtale`（X11 独立程序）和系统级的 GNOME 扩展 `/usr/share/gnome-shell/extensions/SnowTale@phanerozoicc` |
| `SnowTale@phanerozoicc.zip` | 只装 GNOME 扩展时用：`gnome-extensions install SnowTale@phanerozoicc.zip` |

```bash
sudo apt install ./snowtale_<版本>_amd64.deb
```

- **GNOME 会话**：注销并重新登录，然后执行 `gnome-extensions enable SnowTale@phanerozoicc`（见下面「安装」一节的说明）。
- **X11 会话**：直接运行 `snowtale`；想登录后自动开始，把它加进桌面的自启动项。
- 卸载：`sudo apt remove snowtale`；X11 版的用户设置 `~/.config/snowtale/config.json` 不在包里，需要的话手动删除。

自己构建安装包：`bash linux/scripts/build-deb.sh`（需要 Go、`make`、`zip`、`libglib2.0-bin`、`gettext` 和 `dpkg-deb`），产物在 `dist/`。

## GNOME Shell 扩展

### 安装

```bash
cd linux/gnome-extension
./install.sh                # 构建、安装并启用
./install.sh --uninstall    # 禁用并删除
```

需要 `make`、`zip`、`glib-compile-schemas`（软件包 `libglib2.0-bin`）、`msgfmt`（`gettext`）和 `gnome-extensions`（`gnome-shell`），Ubuntu 桌面默认都有，缺哪个脚本会提示。

- **Wayland 会话**：安装或升级后必须注销并重新登录才生效。重新登录后顶栏还没有雪花图标的话，执行 `gnome-extensions enable SnowTale@phanerozoicc`。
- **Xorg 会话**：按 `Alt+F2`，输入 `r` 回车（或重新登录）。

### 使用

点击顶栏的雪花图标：

- **正在下雪**：开关。
- **显示器**：「全部显示器」，或逐个勾选。选择会被记住；列出的接口一个都没有接上时（比如换了扩展坞）自动改回全部显示器。
- **偏好设置…**：雪量、雪花大小、风力、飘摆、帧率、是否显示顶栏图标、是否盖在全屏窗口上，以及显示器勾选。快捷键 `gsettings` 也可以改，键都在 `org.gnome.shell.extensions.snowtale` 下：

```bash
gsettings --schemadir ~/.local/share/gnome-shell/extensions/SnowTale@phanerozoicc/schemas \
    set org.gnome.shell.extensions.snowtale intensity 60
```

| 键 | 取值 | 默认 |
| :--- | :--- | :--- |
| `enabled` | 开关 | `true` |
| `intensity` | 0–100（雪量） | 40 |
| `flake-scale` | 55–165（雪花大小，%） | 100 |
| `wind` | −100–100 | 0 |
| `sway` | 0–200（飘摆，%） | 100 |
| `fps` | 10–120 | 60 |
| `monitors` | `all`（全部）、`''`（都不选）或逗号分隔的接口名（如 `'DP-1,HDMI-A-1'`） | `'all'` |
| `over-fullscreen` | 是否盖在全屏窗口上 | `false` |
| `show-indicator` | 是否在顶栏显示雪花图标 | `true` |

雪花盖在普通窗口上，在全屏窗口、概览（Activities）和锁屏界面下方；顶栏图标可以在偏好设置里隐藏。

### 开发与验证

```bash
cd linux/gnome-extension
make check                              # 设置 schema 检查 + gjs 单元测试
make zip                                # 构建 _build/SnowTale@phanerozoicc.zip
make preview                            # 渲染一张预览图到 /tmp/snowtale-preview.png
scripts/verify-in-docker.sh             # 在 Ubuntu 22.04 容器里起一个嵌套的 GNOME Shell 做端到端验证
```

只支持 GNOME Shell 42（`metadata.json` 的 `shell-version`）。端到端验证是在 X11 会话的嵌套 Shell 里做的，Wayland 会话没有验证过。容器里造不出两块显示器，所以逐个勾选显示器（哪些显示器下雪、选择怎么保存）只有单元测试覆盖；端到端验证的是单显示器下的菜单和设置。

## X11 版

一个不依赖任何库的静态可执行文件，在每个选中的显示器上放一层置顶、不挡鼠标的窗口，在上面画出与 macOS 版功能对齐的完整桌面场景：雪花在窗口顶边与桌面堆积、桌面伙伴走动串门打雪仗堆雪人、铲雪车定期清扫、圣诞老人雪橇撒礼物、圣诞树彩灯。有合成器时雪花带透明边缘；没有合成器时自动改用 XShape 轮廓模式（雪花不透明，其余完全透明）。托盘菜单点开「设置…」有完整的图形设置面板（自绘 X11 窗口）：滑块调雪量/雪片/风力，开关控制铲雪车、伙伴、串门、音效、音乐、开机自启，动作按钮立即铲雪/摇落积雪/暴雪爆发/堆个雪人，底部实时统计显示。

### 构建与运行

需要 Go 1.18 或更新版本，没有第三方依赖，构建不需要联网。

```bash
cd linux/x11
CGO_ENABLED=0 go build -o snowtale .                                      # 当前平台
CGO_ENABLED=0 GOOS=linux GOARCH=amd64 go build -o snowtale-linux-amd64 .  # 交叉编译
CGO_ENABLED=0 GOOS=linux GOARCH=arm64 go build -o snowtale-linux-arm64 .

./snowtale                  # 在所有显示器上下雪
./snowtale --displays 0     # 只在第 0 号显示器
./snowtale --list-displays  # 列出显示器后退出
```

| 参数 | 默认 | 含义 |
| :--- | :--- | :--- |
| `--displays` | 全部 | 逗号分隔的显示器序号、输出名（如 `eDP-1`）或 `primary` |
| `--intensity` | 340 | 40–950，或 `light` / `normal` / `heavy` / `blizzard` |
| `--flake-size` | 1.0 | 0.5–3.0 |
| `--wind` | 0 | −1–1 |
| `--fps` | 60 | 帧率上限，10–120；机器忙时自动下调 |
| `--style` | `mixed` | `mixed` / `soft` / `crystal` |
| `--idle` | 300 | 键鼠空闲多少秒后暂停，`0` 表示不暂停 |
| `--transparency` | `auto` | `auto` / `argb` / `shape` |
| `--scale` | `auto` | 雪花缩放倍数；`auto` 按显示器 DPI 估算 |
| `--config` | 见下文 | 配置文件路径 |
| `--save` | | 把当前全部设置写进配置文件，然后照常运行 |
| `--no-tray` | | 不在桌面顶栏显示托盘图标 |
| `--verbose` | | 每 5 秒打印一行统计 |

有会话总线时程序会在桌面顶栏放一个雪花托盘图标（StatusNotifierItem）：点开可以暂停/继续下雪，调整密度、显示器、帧率（改动会写回配置文件并立即生效），查看今日统计或退出。桌面没有提供 StatusNotifierWatcher 时图标不出现，程序照常运行。暂停时图标会变暗。

```bash
kill -USR1 <PID>   # 暂停 / 继续
kill -HUP  <PID>   # 重新读取配置文件
kill -TERM <PID>   # 退出
```

设置保存在 `$XDG_CONFIG_HOME/snowtale/config.json`（没有 `XDG_CONFIG_HOME` 时是 `~/.config/snowtale/config.json`）。启动时给出的参数优先于文件里的值；`--displays` 会把显示器选择写回文件（不想写回就加 `--no-save`）。文件里的键：`displays`、`intensity`、`flakeSize`、`wind`、`fps`、`style`、`idleSeconds`、`transparency`、`scale`、`tray`、`sound`、`music`、`soundVolume`。`--save` 可以生成一份完整的文件作为模板。

音效和音乐默认都是关的（和 macOS 版一样，要在配置里明确打开）：`sound` 打开合成音效——圣诞老人雪橇飞行时的铃铛循环、雪球落地的闷响、雪人完工和礼物落地的铃声；`music` 循环播放包里的五首圣诞曲（Kevin MacLeod，CC-BY 4.0，Opus 格式，装在 `/usr/share/snowtale/audio/`）；`soundVolume`（0–100，默认 40）同时控制两者。播放是调用系统的命令行播放器，按 `pw-play`、`paplay`、`aplay` 的顺序挑第一个可用的；都没有就保持安静。只有 `aplay` 时音乐放不出来（它解不了 Opus），音效不受影响。音乐在下雪暂停（SIGUSR1）或空闲暂停时一起停。

### 注意

- **不支持 Wayland。** 在 Wayland 会话里会直接退出并说明原因，请改用上面的 GNOME Shell 扩展，或登录 Xorg 会话。加上 `--force` 可以强行运行，但雪花只能盖住 Xwayland 窗口。
- 显示器选择按**序号**保存；显示器的顺序变了，可能选到另一块，用 `--displays` 重新指定一次即可。
- 同一时间只运行一个实例，第二个会直接退出。
- 合成效果只在 xcompmgr 1.1.8 + Xvfb 上验证过。

### 开发与验证

```bash
cd linux/x11
go vet ./... && go test ./...                                 # 单元测试
SNOWTALE_LIVE_X=:99 go test ./...                             # 连接 Xvfb :99 的实机测试
scripts/verify-in-docker.sh                                   # 在 Ubuntu 22.04 容器里构建并跑完整的验证
RUN=contention scripts/verify-in-docker.sh                    # CPU 被抢光时雪花会不会消失（容器里做，限 2 核）
```

`verify-in-docker.sh` 第一次运行会构建镜像 `snowtale-x11-verify:22.04`；`--help` 列出 `CPUS`、`OUT`、`RUN` 等变量。

## 目录

```
linux/
├── README.md
├── scripts/
│   └── build-deb.sh            构建 .deb 安装包（CI 也用它）
├── gnome-extension/          GNOME Shell 扩展
│   ├── SnowTale@phanerozoicc/   extension.js、prefs.js、simulation.js、renderer.js、monitorsel.js、schemas/、icons/
│   ├── po/                       中文翻译
│   ├── tests/                    gjs 单元测试和预览渲染
│   ├── install.sh
│   ├── Makefile
│   └── scripts/                  verify-in-docker.sh（端到端验证）
└── x11/                      X11 版
    ├── main.go                命令行入口
    ├── internal/app/          主循环、每个显示器的覆盖窗口、背景快照、像素传输
    ├── internal/audio/        音效合成与音乐播放（调用 pw-play/paplay/aplay）
    ├── internal/x11/          X 协议连接与所需扩展（Shape、MIT-SHM、RANDR、Composite）
    ├── internal/snow/         雪花模拟与渲染
    ├── internal/config/       配置文件
    ├── internal/display/      显示器枚举与选择
    └── scripts/               verify-in-docker.sh、verify/（容器内验证程序）
```
