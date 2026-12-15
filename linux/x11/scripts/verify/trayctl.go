package main

import (
	"flag"
	"fmt"
	"strconv"

	"github.com/godbus/dbus/v5"
	"github.com/zeyu-snowtale/SnowTale/linux/x11/internal/x11"
)

// trayctl.go holds the verify helper's dbusmenu and window-protocol
// driving:
//
//	verify trayclick -id 30 [-name org.kde.StatusNotifierItem-123-1]
//
// clicks one item of the running app's tray menu (30 is 设置…). Without
// -name the first org.kde.StatusNotifierItem-* service on the bus is used.
//
//	verify winclose -window 0x400001
//
// sends a WM_DELETE_WINDOW ClientMessage, exactly what a window manager's
// close button does.
func trayclick(args []string) error {
	fs := flag.NewFlagSet("trayclick", flag.ContinueOnError)
	id := fs.Int("id", 0, "dbusmenu item id to click")
	name := fs.String("name", "", "StatusNotifierItem service name (default: the first on the bus)")
	if err := fs.Parse(args); err != nil {
		return err
	}
	conn, err := dbus.SessionBus()
	if err != nil {
		return fmt.Errorf("会话总线：%w", err)
	}
	defer conn.Close()

	svc := *name
	if svc == "" {
		var names []string
		if err := conn.BusObject().Call("org.freedesktop.DBus.ListNames", 0).Store(&names); err != nil {
			return fmt.Errorf("ListNames: %w", err)
		}
		for _, n := range names {
			if len(n) > len("org.kde.StatusNotifierItem-") &&
				n[:len("org.kde.StatusNotifierItem-")] == "org.kde.StatusNotifierItem-" {
				svc = n
				break
			}
		}
		if svc == "" {
			return fmt.Errorf("总线上没有 StatusNotifierItem")
		}
	}
	obj := conn.Object(svc, "/MenuBar")
	call := obj.Call("com.canonical.dbusmenu.Event", 0, int32(*id), "clicked",
		dbus.MakeVariant(int32(0)), uint32(0))
	if call.Err != nil {
		return fmt.Errorf("点击菜单项 %d：%w", *id, call.Err)
	}
	fmt.Printf("已在 %s 上点击菜单项 %d\n", svc, *id)
	return nil
}

// menutree prints the root-level items of the running app's dbusmenu, one
// line per item: id, type, label. The panel verification uses it to check
// the tray menu was slimmed down to exactly the core items.
func menutree(args []string) error {
	fs := flag.NewFlagSet("menutree", flag.ContinueOnError)
	name := fs.String("name", "", "StatusNotifierItem service name (default: the first on the bus)")
	if err := fs.Parse(args); err != nil {
		return err
	}
	conn, err := dbus.SessionBus()
	if err != nil {
		return fmt.Errorf("会话总线：%w", err)
	}
	defer conn.Close()
	svc := *name
	if svc == "" {
		var names []string
		if err := conn.BusObject().Call("org.freedesktop.DBus.ListNames", 0).Store(&names); err != nil {
			return fmt.Errorf("ListNames: %w", err)
		}
		for _, n := range names {
			if len(n) > len("org.kde.StatusNotifierItem-") &&
				n[:len("org.kde.StatusNotifierItem-")] == "org.kde.StatusNotifierItem-" {
				svc = n
				break
			}
		}
		if svc == "" {
			return fmt.Errorf("总线上没有 StatusNotifierItem")
		}
	}
	obj := conn.Object(svc, "/MenuBar")
	var rev uint32
	var layout struct {
		ID       int32
		Props    map[string]dbus.Variant
		Children []dbus.Variant
	}
	if err := obj.Call("com.canonical.dbusmenu.GetLayout", 0, int32(0), int32(1), []string{}).Store(&rev, &layout); err != nil {
		return fmt.Errorf("GetLayout: %w", err)
	}
	for _, cv := range layout.Children {
		var child struct {
			ID       int32
			Props    map[string]dbus.Variant
			Children []dbus.Variant
		}
		if err := dbus.Store([]interface{}{cv.Value()}, &child); err != nil {
			return fmt.Errorf("解码子项：%w", err)
		}
		typ, _ := child.Props["type"].Value().(string)
		label, _ := child.Props["label"].Value().(string)
		fmt.Printf("%d\t%s\t%s\n", child.ID, typ, label)
	}
	return nil
}

func winclose(args []string) error {
	fs := flag.NewFlagSet("winclose", flag.ContinueOnError)
	window := fs.String("window", "", "window id, e.g. 0x400001")
	if err := fs.Parse(args); err != nil {
		return err
	}
	id, err := strconv.ParseUint(*window, 0, 32)
	if err != nil {
		return fmt.Errorf("-window 必须是窗口 id，例如 0x400001")
	}
	c, err := x11.Connect("")
	if err != nil {
		return err
	}
	defer c.Close()
	wmProtocols, err := c.InternAtom("WM_PROTOCOLS")
	if err != nil {
		return err
	}
	wmDelete, err := c.InternAtom("WM_DELETE_WINDOW")
	if err != nil {
		return err
	}
	ev := x11.NewClientMessage(uint32(id), wmProtocols, [5]uint32{wmDelete, x11.CurrentTime})
	if err := c.SendEvent(uint32(id), false, 0, ev); err != nil {
		return err
	}
	if err := c.Flush(); err != nil {
		return err
	}
	fmt.Printf("已向窗口 %#x 发送 WM_DELETE_WINDOW\n", id)
	return nil
}
