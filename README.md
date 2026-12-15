# ❄︎ SnowTale

![macOS](https://img.shields.io/badge/macOS-13.0%2B-blue?logo=apple)
![Architecture](https://img.shields.io/badge/Arch-Universal%20(Apple%20Silicon%20%2B%20Intel)-brightgreen)
![Tech](https://img.shields.io/badge/Built%20With-Swift%20%2B%20SpriteKit-orange?logo=swift)
![Linux](https://img.shields.io/badge/Linux-Ubuntu%2022.04%20%7C%2024.04-yellowgreen?logo=linux)
![License](https://img.shields.io/badge/License-MIT-lightgrey)
![macOS 构建](https://github.com/phanerozoicc/SnowTale/actions/workflows/macos.yml/badge.svg)
![Linux 构建](https://github.com/phanerozoicc/SnowTale/actions/workflows/linux.yml/badge.svg)

为你的桌面带来一场温暖、可交互、全年无休的冬日圣诞大雪——**macOS 13+ 和 Linux（Ubuntu 22.04 / 24.04）双平台**。

无需复杂配置——雪花在所有应用与全屏窗口上方轻盈飘落、在窗口顶部与程序坞（Dock）上缓缓堆积；你可以用手滚雪球、堆雪人、抛甩可爱的圣诞桌面伙伴，看圣诞老人乘驯鹿雪橇飞过夜空撒下礼物，再看 4 款不同涂装的铲雪车驶过屏幕将积雪与悬崖边缘清理干净。macOS 版与 Linux 版（X11 程序）的桌面场景功能完全对齐。

本仓库是 [zeyu-snowtale/SnowTale](https://github.com/zeyu-snowtale/SnowTale) 的 fork，在上游基础上增加了 **macOS 多显示器支持**（可选择在哪些显示器上下雪）并新增 **Linux 版（Ubuntu 22.04 / 24.04）**——含与 macOS 版功能对齐的完整桌面场景（X11 独立程序）和 GNOME Shell 扩展。Linux 版的详细安装与使用见 [linux/README.md](linux/README.md)。

---

## ⚠️ 测试说明

安装包由 GitHub Actions 从源码构建（`.github/workflows/`），不依赖某台个人电脑：macOS 版在 GitHub 的 macOS 15 runner 上构建并跑多显示器冒烟测试，Linux 版在 Ubuntu 22.04 的容器里验证，并在 Ubuntu 24.04 的 GNOME Shell 46 里加载扩展检查。

多显示器支持另在 macOS 27.2（Apple Silicon，内置显示器 + 外接显示器）上测试。Linux 的 X11 程序除容器验证外在**真实机器**上测试过（Ubuntu 24.04、Xorg + NVIDIA 专有驱动、双显示器）：完整场景、托盘菜单、设置面板、性能占用均实机验证（60fps 双屏时程序约占一个核的 12–18%）；GNOME 扩展**只建议 Wayland 会话使用**（Xorg+NVIDIA 下合成路径的结构性限制，见 [linux/README.md](linux/README.md)）。其他机型 / 系统版本未经过测试。

---

## ✨ 核心特性

- **多显示器（每个显示器各自下雪）**
  - 每个选中的显示器各有一层独立的雪；在面板底部的「🖥 显示器」卡片或 `❄︎` 快捷菜单里逐个勾选，支持多选，默认全部，选择会被记住（至少保留一个）。
  - 接入或拔掉显示器、修改分辨率或排列后自动重建；全屏避让按显示器各自判断。
  - 程序坞（Dock）积雪只出现在 Dock 所在的显示器上，摆放在 Dock 两侧的圣诞树同理；桌面伙伴则是**整个电脑共用一队**，分到各台显示器上，还会彼此串门（见下）。
- **三层景深暖夜飘雪**
  - 柔光圆雪粒与六角冰晶雪花混飞，带高空透视缩放与落地暖金微闪。
  - 下雪强度（`40` ~ `950`）、雪花大小、左右风向、积雪厚度均可实时调节。
- **真实物理积雪与多窗口交互**
  - 自动贴合应用窗口顶部、程序坞（Dock）以及桌面最底部（含 Dock 底部物理缝隙），**无需授予辅助功能权限**即可精准定位 Dock 外轮廓，并对 macOS 13–15 磨砂 Dock 与 macOS 26 液态玻璃（Liquid Glass）圆角分别适配。
  - 鼠标横向划过积雪即可滚出雪球，长按拖拽抛起；**三颗雪球叠放即可自动合成戴胡萝卜鼻子与红围巾的小雪人**。
  - 雪球与完整雪人可以从上层窗口滑落并安稳掉落在下方窗口上；跌落至地面或从高处重重砸落 Dock 时会逼真碎裂成散雪。
  - 快速拖动窗口会将顶部积雪与摆件震飞散落。
  - 窗口顶部的积雪与彩灯只画在没被前方窗口挡住的部分，窗口移动或切换前后时实时更新。
- **6 位圣诞桌面伙伴（Desktop Pets）**
  - 小狗、企鹅、麋鹿、姜饼人、北极熊、小精灵——自由增减数量（每位 0–3 只，全队最多 14 只）。伙伴是整个电脑共用的一队：面板里的数字就是全机的总数，由 App 按各台显示器的大小分到每台屏幕上（爱待在 Dock 上的小狗、企鹅、小精灵留在 Dock 所在的那台）；增减数量、开关某台显示器或 Dock 挪了位置都会重新分配。
  - 伙伴会在显示器之间**串门**：两台显示器水平相邻（哪怕上下错开）时，地面伙伴走到屏幕边缘常常直接溜达过去；没有相邻通路时，偶尔打起降落伞飘去另一台看看。降落伞总是从伙伴多的那台飞往伙伴少的那台，总数守恒，不会复制、不会丢，也不会把哪台屏幕飞空。串门是可调的：「🖥 显示器」卡片里的「🪂 自动串门」有 关 / 少 / 中 / 多 四档，旁边的「🪂 来一次串门」随时点一下就飞一次。
  - 支持 Q 弹果冻拖拽、高抛自动撑开降落伞、90° 吸附在窗口侧壁攀爬、圣诞蝴蝶结云梯以及发射雪球大炮互动。
- **4 款涂装铲雪车与液态玻璃遮挡**
  - 提供经典黄、圣诞红、姜饼糖、冰晶雪 4 种涂装，可调速度与定时（1 / 3 / 5 / 10 分钟）或积雪满载自动出车。
  - 底部铲雪车经过 Dock 后方时呈现穿透玻璃的朦胧磨砂质感，轮底在 Dock 与屏幕底边缝隙间依然清晰可见；驶出窗口或 Dock 边缘时会立即伴随瀑布级散雪俯冲坠落。
- **驯鹿雪橇、圣诞树、彩灯与壁炉屏保**
  - 顶部桌面与窗口顶边可悬挂 4 种配色的呼吸闪烁圣诞彩灯串。
  - Dock 两侧 / 屏幕底部可摆放会随礼物越挂越多而长大的圣诞树，挂满后华丽抖落礼盒。
  - 高空飞过的圣诞老人与 4 只驯鹿雪橇伴随钟琴与雪橇金铃和弦音效，沿途抛撒圣诞礼物。**音效默认关闭**，可在「圣诞伙伴与装饰」卡片的「🔔 音效」开关里打开。
  - 内置**圣诞八音盒**（5 首正版 CC-BY 4.0 原声圣诞曲目，支持导入本地 MP3 / M4A / WAV）与**温馨圣诞木屋实景屏保**。音乐**默认不播放**，只在音乐盒里点击时才播放。

- **Linux：X11 独立程序（功能与 macOS 版对齐）**
  - 同样的完整桌面场景：三层景深飘雪、窗顶/地面积雪、6 位圣诞伙伴团（全机一队、跨屏串门、果冻拖拽、雪球大炮）、滚雪球堆雪人、4 款涂装铲雪车、圣诞老人雪橇与礼物、圣诞树彩灯、暴雪爆发。
  - **顶栏托盘图标 + 图形设置面板**（纯 Go 自绘 X11 窗口，无任何系统依赖）：暂停/恢复、显示器逐屏开关、雪量/雪片/风力滑块、铲雪车与伙伴全套参数、音效音乐、开机自启、今日统计，全部即改即生效。
  - 音效与 5 首 Opus 圣诞配乐（默认关闭，面板或配置里打开）；多显示器逐屏独立下雪；点击穿透；键鼠空闲自动暂停；单实例。
  - 静态编译零依赖单文件，Xorg 会话直接用；不支持 Wayland（Wayland 请用 GNOME 扩展）。

---

## 📦 下载与安装

### Linux（Ubuntu 22.04 / 24.04）

从 [Releases](https://github.com/phanerozoicc/SnowTale/releases) 下载 `snowtale_<版本>_amd64.deb`（或 arm64）：

```bash
sudo apt install ./snowtale_<版本>_amd64.deb
```

- **Xorg 会话**（推荐完整体验）：运行 `snowtale`，或在应用菜单/启动台里点「SnowTale 雪花」。顶栏出现雪花托盘图标，点开可暂停/恢复、开关显示器、查看统计；「设置…」打开完整的图形设置面板。登录自启在面板里一键开关。
- **GNOME Wayland 会话**：用包内的 GNOME Shell 扩展，注销重登后 `gnome-extensions enable SnowTale@phanerozoicc`（只有雪花和窗顶积雪，没有桌面场景）。
- 卸载：`sudo apt remove snowtale`；用户设置 `~/.config/snowtale/config.json` 需要的话手动删除。详见 [linux/README.md](linux/README.md)。

### macOS 方式一：直接下载 DMG 安装包

适用系统：**macOS 13.0 (Ventura) 及以上**（原生支持 **Apple Silicon M 系列**与 **Intel Mac** 通用二进制）。

从本仓库的 [Releases](https://github.com/phanerozoicc/SnowTale/releases) 下载 `SnowTale-<版本>.dmg`（GitHub Actions 从本仓库源码构建，支持多显示器）。上游 [Releases](https://github.com/zeyu-snowtale/SnowTale/releases) 里的 `SnowTale.dmg` 是原版，只支持单个显示器。Linux 版的安装包也在本仓库的 Releases 里，见 [linux/README.md](linux/README.md)。

1. 如果 SnowTale 正在运行，先点菜单栏的 `❄︎` →「退出」（或在终端执行 `osascript -e 'quit app "SnowTale"'`）。
2. 双击打开 `SnowTale-<版本>.dmg`，将左侧 **`SnowTale.app`** 拖入右侧 **`Applications（应用程序）`** 文件夹。
3. 首次打开若被系统拦截，按下面的说明处理。

> **首次打开安全提示说明（因个人开源应用未支付苹果开发者公证年费）：**
> - 若双击时系统提示“无法验证开发者”或“无法打开”，请**右键点击 `SnowTale` → 选择「打开」**；
> - 若在较新 macOS 上仍被拦截，请前往 **系统设置 → 隐私与安全性**，滑到底部点击 **「仍要打开」**；
> - 也可直接在终端执行以下命令移除隔离属性后正常打开：
>   ```sh
>   xattr -cr /Applications/SnowTale.app && open /Applications/SnowTale.app
>   ```

#### 从上游版本或旧版本升级

直接按上面的步骤拖入替换即可（Finder 提示"已存在"时选「替换」）。本版与上游的 bundle id 相同（`com.snowtale.desktop`），所以升级时不会多出一个应用；跨启动保存的设置——音效开关、显示器勾选、导入的本地音乐、下雪统计、桌面伙伴的数量与总开关、自动串门的档位——都会原样保留。其余面板调节项（雪量、风向等）上游设计为每次启动恢复默认。

#### 完全卸载

```sh
osascript -e 'quit app "SnowTale"' 2>/dev/null   # 退出正在运行的实例
rm -rf /Applications/SnowTale.app                # 装在 ~/Applications 的改成对应路径
# 以下两项按需删除：用户设置、开机自启动项
rm -f ~/Library/Preferences/com.snowtale.desktop.plist
rm -f ~/Library/LaunchAgents/com.snowtale.desktop.plist
```

### macOS 方式二：从源码编译构建

需要先安装 Apple 官方命令行工具（`xcode-select --install`）：

```sh
# 1. 编译 Apple Silicon + Intel 通用 SnowTale.app（最低支持 macOS 13.0）到 ~/Applications
zsh make-app.sh

# 2. 打包为带安装引导背景与 Gatekeeper 提示卡的 SnowTale-<版本>.dmg
bash make-dmg.sh

# 或者仅在本地快速编译并直接运行测试
zsh build.sh
```

---

## 🕹️ 使用说明

运行后屏幕右上角菜单栏会出现常驻雪花图标 **`❄︎`**：

- **点击 `❄︎` 图标**：打开不抢前台焦点的悬浮控制面板（可随时调节天气、雪球、铲雪车、彩灯、圣诞树、桌面伙伴、音乐与屏保，点击面板外任意位置或再按 `Esc` 收起）。
- **多显示器**：面板底部的「🖥 显示器」卡片里每个显示器一个开关（接入两个及以上显示器时才出现）；右键点击或双击 `❄︎` 打开快捷菜单，里面也有同样的开关。至少保留一个显示器下雪。
- **声音默认关闭**：「🔔 音效」（圣诞老人钟琴、驯鹿铃铛）默认关闭，可在面板或快捷菜单里打开；圣诞八音盒只在音乐盒里点击时才播放。
- **开机自启**：面板底部一键开关，通过用户级 LaunchAgent 实现免签名稳定开机自启。
- **全屏避让 / 省电模式**：支持自动检测全屏视频隐藏覆盖层，也可开启省电模式降低帧率（正常 60 fps，省电模式 30 fps）。
- **完全离线、零隐私采集**：整套应用无任何联网请求或遥测代码。

---

## 📁 目录结构

```text
.
├── Sources/
│   ├── main.swift               # 单实例进程锁与 App 入口
│   ├── ConfigAndStats.swift     # 全局可调参数、统计数据、零权限 Dock 轨迹追踪
│   ├── Audio.swift              # 铃声合成器与内置/本地圣诞八音盒播放器
│   ├── SnowPhysics.swift        # 雪花/雪球/雪堆高度图与程序化纹理生成
│   ├── SnowScene.swift          # 核心 SpriteKit 物理循环、窗口与 Dock 碰撞、雪球/雪人逻辑
│   ├── SnowScene+Festive.swift  # 彩灯串、流星、圣诞树、4 款铲雪车、圣诞老人与驯鹿雪橇
│   ├── SnowScene+Buddies.swift  # 6 位圣诞桌面伙伴 AI、果冻拖拽、降落伞与雪球大炮
│   ├── Screensaver.swift        # 透明穿透全屏窗口、设置面板壳体与木屋实景屏保
│   ├── PanelUI.swift            # 深色磨砂 Bento 卡片、自定义滑块与开关控件
│   ├── AppDelegate.swift        # 菜单栏控制中心、UI 状态同步与开机自启管理
│   └── MultiDisplay.swift       # 显示器信息与坐标换算、每屏覆盖窗口、跨屏共用的定时事件调度
├── assets/
│   ├── AppIcon.icns             # 应用图标
│   ├── screensaver_bg.jpg       # 圣诞木屋屏保背景摄影图
│   └── music/                   # 5 首 CC-BY 4.0 内置圣诞原声 MP3
├── dev/
│   ├── check-versions.sh        # 核对 package.json 与 Linux X11 程序的版本号一致
│   └── macos/
│       ├── smoke-test.sh        # 多显示器冒烟测试（测试实例与真实偏好、菜单栏互不相干）
│       ├── occlusion-test.sh    # 窗口遮挡测试：被前方窗口挡住的积雪和彩灯不再画出来
│       ├── fullscreen-test.sh   # 全屏判定测试：没有 Dock 的显示器上，最大化窗口不算全屏应用
│       ├── buddy-migration-test.sh # 伙伴串门测试：跨屏降落伞访问、冷却与有机串门
│       ├── buddy-crew-test.sh    # 伙伴团测试：全机一队、按屏分配、自动串门开关
│       ├── occlusion-check.py   # 核对遮挡测试导出的状态
│       ├── window-fixture.swift # 遮挡 / 全屏测试用的不可见窗口
│       └── overlay-windows.swift # 列出显示器与覆盖窗口的小探针
├── docs/
│   └── HANDOFF.md               # 交接与开发计划：现在在哪、没做完的事、怎么验证
├── linux/                       # Linux 版（Ubuntu 22.04 / 24.04）
│   ├── README.md
│   ├── scripts/build-deb.sh     # 构建 .deb 安装包
│   ├── x11/                     # X11 版：Go 编写的独立应用
│   └── gnome-extension/         # GNOME Shell 扩展（42、45+；Wayland / Xorg）
├── bin/cli.js                   # Node CLI 启动与缓存编译入口
├── build.sh                     # 源码快速编译运行脚本
├── make-app.sh                  # Universal (arm64 + x86_64, macOS 13.0+) .app 构建脚本
├── make-dmg.sh                  # DMG 安装包生成脚本（含高分引导背景与 Finder 布局）
├── .github/workflows/           # CI：构建 macOS / Linux 安装包，推送 v* 标签自动出 Release
├── package.json
├── LICENSE
└── README.md
```

---

## 📜 开源协议与鸣谢

- 本项目基于 [MIT License](LICENSE) 开源。
- 本仓库 fork 自 [zeyu-snowtale/SnowTale](https://github.com/zeyu-snowtale/SnowTale)。**特别感谢原作者 Shi Yike** 创建并开源了 SnowTale——本仓库的全部工作都建立在这个项目之上；原创意为上游作者所有，本仓库新增的多显示器支持与 Linux 版同样以 MIT 协议开源。
- 桌面飘雪创意与基础物理灵感源自开源项目 [yike-shi/WINTER_IS_COMING](https://github.com/yike-shi/WINTER_IS_COMING)。
- 内置 5 首圣诞原声曲目（*We Wish You a Merry Christmas*、*Jingle Bells*、*Deck the Halls B*、*Silent Night*、*Dance of the Sugar Plum Fairies*）由 **Kevin MacLeod** ([incompetech.com](https://incompetech.com/)) 创作，基于 **Creative Commons: By Attribution 4.0 (CC BY 4.0)** 许可免费使用。
