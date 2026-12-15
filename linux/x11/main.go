// Command snowtale draws falling snow over the desktop of an X11 session.
//
// It is the Linux/X11 edition of SnowTale: one transparent, click-through
// window per selected monitor, layered snow like the macOS app. Sound
// effects and the bundled Christmas music are off by default; the `sound`,
// `music` and `soundVolume` config keys switch them on, played through
// pw-play, paplay or aplay, whichever the system has.
// Settings come from the command line and a JSON config file; at runtime
// the process is controlled by signals (SIGUSR1 pause/resume, SIGHUP reload,
// SIGINT/SIGTERM exit).
package main

import (
	"errors"
	"flag"
	"fmt"
	"io"
	"log"
	"os"
	"strings"

	"github.com/zeyu-snowtale/SnowTale/linux/x11/internal/app"
	"github.com/zeyu-snowtale/SnowTale/linux/x11/internal/config"
)

// Version of the X11 edition.
const Version = "1.7.1"

// Program is the name used in messages.
const Program = "snowtale"

// cli holds the command line as the user wrote it.
type cli struct {
	display      string
	displays     string
	listOnly     bool
	intensity    string
	flakeSize    float64
	wind         float64
	fps          int
	style        string
	idle         int
	transparency string
	scale        string
	configPath   string
	save         bool
	noSave       bool
	noTray       bool
	force        bool
	verbose      bool
	version      bool
	set          map[string]bool // flags that were given explicitly
}

func main() {
	log.SetFlags(log.Ltime)
	os.Exit(run(os.Args[1:], os.Stdout, os.Stderr))
}

// run is main without the process-wide side effects; it returns the exit
// code.
func run(args []string, stdout, stderr io.Writer) int {
	c, err := parseFlags(args, stdout, stderr)
	if err != nil {
		if errors.Is(err, flag.ErrHelp) {
			return 0
		}
		return 2
	}
	log.SetOutput(stderr)
	if c.version {
		fmt.Fprintf(stdout, "SnowTale %s (linux/x11)\n", Version)
		return 0
	}
	path := c.configPath
	if path == "" {
		path = config.DefaultPath()
	}

	// The file provides the base; the command line wins over it.
	cfg, _, err := config.Load(path)
	if err != nil {
		log.Printf("%v", err)
		return 1
	}
	fileCfg := cfg
	c.apply(&cfg)
	for _, n := range cfg.Normalize() {
		log.Printf("配置：%s", n)
	}

	// Remember the monitor selection, or everything with --save.
	if c.shouldSave() {
		toSave := cfg
		if !c.save {
			// Only the selection becomes permanent; other flags stay
			// command-line only.
			toSave = fileCfg
			toSave.Displays = cfg.Displays
			toSave.Normalize()
		}
		if err := config.Save(path, toSave); err != nil {
			log.Printf("无法保存配置文件 %s：%v", path, err)
		} else {
			log.Printf("已保存显示器选择：%s", path)
		}
	}

	opt := app.Options{
		Display:    c.display,
		ConfigPath: path,
		Apply:      c.apply,
		Force:      c.force,
		ListOnly:   c.listOnly,
		Verbose:    c.verbose,
	}
	if err := app.Run(opt, cfg); err != nil {
		log.Printf("%v", err)
		return 1
	}
	return 0
}

// shouldSave reports whether settings go into the config file: with
// --displays (unless --no-save), or with --save.
func (c *cli) shouldSave() bool {
	if c.listOnly || c.noSave {
		return false
	}
	return c.save || c.set["displays"]
}

// apply copies the explicitly given flags onto a loaded config.
func (c *cli) apply(cfg *config.Config) {
	if c.set["displays"] {
		cfg.Displays = splitList(c.displays)
	}
	if c.set["intensity"] {
		if n, ok := config.ResolveIntensity(c.intensity); ok {
			cfg.Intensity = n
		}
	}
	if c.set["flake-size"] {
		cfg.FlakeSize = c.flakeSize
	}
	if c.set["wind"] {
		cfg.Wind = c.wind
	}
	if c.set["fps"] {
		cfg.FPS = c.fps
	}
	if c.set["style"] {
		cfg.Style = strings.ToLower(strings.TrimSpace(c.style))
	}
	if c.set["idle"] {
		cfg.IdleSeconds = c.idle
	}
	if c.set["transparency"] {
		cfg.Transparency = strings.ToLower(strings.TrimSpace(c.transparency))
	}
	if c.set["scale"] {
		cfg.Scale = strings.TrimSpace(c.scale)
	}
	if c.noTray {
		cfg.Tray = false
	}
}

// splitList splits a --displays value on commas and spaces.
func splitList(s string) []string {
	return strings.FieldsFunc(s, func(r rune) bool {
		return r == ',' || r == ';' || r == ' ' || r == '，' || r == '、'
	})
}

var allowedValues = map[string][]string{
	"style":        {config.StyleMixed, config.StyleSoft, config.StyleCrystal},
	"transparency": {config.TransparencyAuto, config.TransparencyARGB, config.TransparencyShape},
}

// parseFlags reads the command line. --help prints the help to stdout and
// returns flag.ErrHelp; other errors are reported on stderr.
func parseFlags(args []string, stdout, stderr io.Writer) (*cli, error) {
	c := &cli{set: map[string]bool{}}
	fs := flag.NewFlagSet(Program, flag.ContinueOnError)
	fs.SetOutput(stderr)
	fs.Usage = func() { printUsage(stdout) }
	fs.StringVar(&c.display, "display", "", "X 显示")
	fs.StringVar(&c.displays, "displays", "", "显示器")
	fs.BoolVar(&c.listOnly, "list-displays", false, "列出显示器")
	fs.StringVar(&c.intensity, "intensity", "", "密度")
	fs.Float64Var(&c.flakeSize, "flake-size", config.Default().FlakeSize, "大小")
	fs.Float64Var(&c.wind, "wind", 0, "风")
	fs.IntVar(&c.fps, "fps", config.Default().FPS, "帧率")
	fs.StringVar(&c.style, "style", "", "样式")
	fs.IntVar(&c.idle, "idle", config.Default().IdleSeconds, "空闲")
	fs.StringVar(&c.transparency, "transparency", "", "透明")
	fs.StringVar(&c.scale, "scale", "", "缩放")
	fs.StringVar(&c.configPath, "config", "", "配置文件")
	fs.BoolVar(&c.save, "save", false, "保存")
	fs.BoolVar(&c.noSave, "no-save", false, "不保存")
	fs.BoolVar(&c.noTray, "no-tray", false, "不显示托盘图标")
	fs.BoolVar(&c.force, "force", false, "强制")
	fs.BoolVar(&c.verbose, "verbose", false, "统计")
	fs.BoolVar(&c.version, "version", false, "版本")
	if err := fs.Parse(args); err != nil {
		if errors.Is(err, flag.ErrHelp) {
			return nil, err
		}
		fmt.Fprintln(stderr, "用 --help 查看全部选项")
		return nil, err
	}
	if fs.NArg() > 0 {
		fmt.Fprintf(stderr, "%s：无法识别的参数 %q（用 --help 查看全部选项）\n", Program, fs.Arg(0))
		return nil, errUsage
	}
	fs.Visit(func(f *flag.Flag) { c.set[f.Name] = true })
	if c.save && c.noSave {
		return nil, errors.New("--save 和 --no-save 不能同时使用")
	}
	if c.set["intensity"] {
		if _, ok := config.ResolveIntensity(c.intensity); !ok {
			return nil, fmt.Errorf("--intensity 的值 %q 无效：请用 %d–%d 的数字，或 light / normal / heavy / blizzard",
				c.intensity, config.MinIntensity, config.MaxIntensity)
		}
	}
	for name, v := range map[string]string{"style": c.style, "transparency": c.transparency} {
		if !c.set[name] {
			continue
		}
		v = strings.ToLower(strings.TrimSpace(v))
		ok := false
		for _, allowed := range allowedValues[name] {
			ok = ok || v == allowed
		}
		if !ok {
			return nil, fmt.Errorf("--%s 的值 %q 无效：可选 %s", name, v, strings.Join(allowedValues[name], " / "))
		}
	}
	return c, nil
}

// errUsage marks a command-line error that was already reported.
var errUsage = errors.New("用法错误")

// printUsage writes the help text (zh-CN).
func printUsage(w io.Writer) {
	fmt.Fprintf(w, `SnowTale（X11 版）%s —— 在 Linux 桌面上下雪（仅 X11 会话，无声音）

用法：snowtale [选项]

显示器：
  --displays "HDMI-1,eDP-1"   只在列出的显示器上下雪。可用名称（--list-displays 查看）、
                              序号（"0,1"）或 "primary"；"all" 表示全部（默认）。
                              这个选择会记到配置文件里，下次不用再写。
  --list-displays             列出显示器后退出
  --display :0                指定 X 显示（默认取环境变量 DISPLAY）
  --force                     当前是 Wayland 会话时也运行（只能盖住 X11 窗口）

外观：
  --intensity N               雪花密度：%d–%d 的数字，或 light / normal / heavy / blizzard
                              （默认 340，按 1920×1080 计算，大屏幕自动增多）
  --flake-size X              雪花大小倍数（默认 1.0）
  --wind X                    风向：-1 向左 … 1 向右（默认 0，只有偶尔的阵风）
  --style STYLE               雪花样式：mixed（默认）/ soft（柔和圆点）/ crystal（❄ 晶体）
  --scale auto|X              雪花缩放，auto 按显示器 DPI（默认）
  --transparency MODE         透明方式：auto（默认，有合成器用 ARGB，没有用 XShape 轮廓）、
                              argb、shape

性能：
  --fps N                     帧率上限（默认 60；机器忙时会自动降低）
  --idle N                    用户空闲 N 秒后暂停下雪，0 = 不暂停（默认 300）

配置与运行：
  --config PATH               配置文件（默认 ~/.config/snowtale/config.json）
  --save                      把当前所有设置写入配置文件
  --no-save                   不把 --displays 的选择写入配置文件
  --no-tray                   不在桌面顶栏显示托盘图标
  --verbose                   每 5 秒输出一行运行统计
  --version                   显示版本
  --help, -h                  显示本帮助

信号：
  SIGUSR1            暂停 / 继续下雪
  SIGHUP             重新加载配置文件
  SIGINT, SIGTERM    退出

示例：
  snowtale                              # 所有显示器，默认设置
  snowtale --displays eDP-1             # 只在 eDP-1 上下雪，并记住这个选择
  snowtale --intensity blizzard --wind 0.5
  snowtale --list-displays
  pkill -USR1 snowtale                  # 暂停 / 继续

Wayland（Ubuntu 22.04 的默认会话）下这个程序盖不住原生窗口：请使用 GNOME Shell
扩展 SnowTale@phanerozoicc（*.deb 已装到系统目录，重新登录后 gnome-extensions enable；
zip 装到用户目录的见 linux/README.md），或在登录界面选择 "Ubuntu on Xorg"。
`, Version, config.MinIntensity, config.MaxIntensity)
}
