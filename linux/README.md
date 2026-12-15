# SnowTale for Linux

SnowTale 的 Linux 版是一个 X11 独立程序（Go 编写、静态编译、零依赖的单文件），功能与 macOS 版对齐的完整桌面场景：雪花在窗口顶边与桌面堆积、6 位圣诞桌面伙伴（全机一队、跨屏串门、果冻拖拽、雪球大炮）、滚雪球堆雪人、4 款涂装铲雪车、圣诞老人雪橇撒礼物、圣诞树彩灯、顶栏托盘图标与图形设置面板、音效与 5 首 Opus 圣诞配乐。

**只支持 Xorg 会话**（登录界面选 "Ubuntu on Xorg"，或其他 X11 桌面）。**Wayland 没有也不可能有对应版本**：Wayland 协议设计上不允许应用程序在其他窗口之上绘制覆盖层（GNOME 也不实现 layer-shell 协议），这不是"还没做"，是架构上做不到。曾经有一个 GNOME Shell 扩展版本（只有雪花，没有场景）：它在 Xorg+NVIDIA 下因合成器路径不可用（单核 95%），在 Wayland 上从未经过真机验证，且功能永远只能是残缺的子集（扩展运行在合成器进程内，重场景等于拖累整个桌面）——v1.7.1 之后已从项目中移除。

真机验证（2026-12-14/15，Ubuntu 24.04、Xorg + NVIDIA 专有驱动、双显示器）：完整场景、托盘、设置面板、拖拽交互、跨屏串门全部实机验证；性能实测 60fps 双屏时程序约占一个核的 12–18%（Xorg 与合成器另有各 5–10%，是合成器路径的固有成本）。

## 安装包

[Releases](https://github.com/phanerozoicc/SnowTale/releases) 里有 GitHub Actions 构建的安装包：`snowtale_<版本>_amd64.deb`、`snowtale_<版本>_arm64.deb`。

```bash
sudo apt install ./snowtale_<版本>_amd64.deb
```

- 运行 `snowtale`，或在应用菜单/启动台里点「SnowTale 雪花」；顶栏出现雪花托盘图标，「设置…」打开完整的图形设置面板，登录自启在面板里一键开关。
- 卸载：`sudo apt remove snowtale`；用户设置 `~/.config/snowtale/config.json` 不在包里，需要的话手动删除。

自己构建安装包：`bash linux/scripts/build-deb.sh`（需要 Go 和 `dpkg-deb`），产物在 `dist/`。

## 运行原理与构建

在每个选中的显示器上放一层置顶、不挡鼠标的 ARGB 窗口（无合成器时退回 XShape 轮廓模式），场景在其中绘制；输入区域动态裁剪，只有伙伴和雪球附近拦截鼠标（用于拖拽），其余位置点击穿透。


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

- **不支持 Wayland**（见页首的说明）。在 Wayland 会话里会直接退出并说明原因。加上 `--force` 可以强行运行，但雪花只能盖住 Xwayland 窗口。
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
├── music/                      5 首 CC-BY 4.0 圣诞曲的 Opus 转码
└── x11/                      X11 程序（全部功能所在）
    ├── main.go                命令行入口
    ├── internal/app/          主循环、每个显示器的覆盖窗口、背景快照、像素传输
    ├── internal/audio/        音效合成与音乐播放（调用 pw-play/paplay/aplay）
    ├── internal/x11/          X 协议连接与所需扩展（Shape、MIT-SHM、RANDR、Composite）
    ├── internal/scene/        场景库：伙伴、雪人雪球、积雪、铲雪车、圣诞老人、粒子、损伤追踪
    ├── internal/panel/        图形设置面板（自绘 X11 窗口，内嵌中文字体子集）
    ├── internal/tray/         StatusNotifierItem 托盘与 dbusmenu 菜单
    ├── internal/winlist/      窗口枚举（遮挡与窗顶积雪的输入）
    ├── internal/config/       配置文件
    ├── internal/display/      显示器枚举与选择
    └── scripts/               verify-in-docker.sh、verify/（容器内验证程序）
```
