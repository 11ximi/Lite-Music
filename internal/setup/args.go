package setup

import (
	"fmt"
	"strconv"
	"strings"
)

// Mode 区分正常启动、图形安装、图形卸载和后台卸载清理进程。
type Mode int

const (
	ModeNone Mode = iota
	ModeInstall
	ModeUninstall
	ModeUninstallWorker
)

// Options 是安装或卸载流程的参数。
type Options struct {
	Mode           Mode
	Source         string
	Dir            string
	Silent         bool
	Desktop        bool
	DesktopSet     bool
	StartMenu      bool
	StartMenuSet   bool
	RemoveUserData bool
	WaitPID        int
}

// Parse 解析安装器参数；没有安装器模式标记时 ok 为 false，主程序按正常方式启动。
func Parse(args []string) (opts Options, ok bool, err error) {
	for i := 0; i < len(args); i++ {
		arg := args[i]
		name, val, hasVal := strings.Cut(arg, "=")
		next := func() (string, error) {
			if hasVal {
				return val, nil
			}
			if i+1 >= len(args) {
				return "", fmt.Errorf("missing value for %s", name)
			}
			i++
			return args[i], nil
		}
		switch name {
		case "--setup":
			opts.Mode, ok = ModeInstall, true
		case "--uninstall":
			opts.Mode, ok = ModeUninstall, true
		case "--uninstall-worker":
			opts.Mode, ok = ModeUninstallWorker, true
		case "--source":
			v, err := next()
			if err != nil {
				return Options{}, true, err
			}
			opts.Source = v
		case "--dir":
			v, err := next()
			if err != nil {
				return Options{}, true, err
			}
			opts.Dir = v
		case "--silent":
			opts.Silent = true
		case "--desktop":
			opts.Desktop, opts.DesktopSet = true, true
		case "--no-desktop":
			opts.Desktop, opts.DesktopSet = false, true
		case "--start-menu":
			opts.StartMenu, opts.StartMenuSet = true, true
		case "--no-start-menu":
			opts.StartMenu, opts.StartMenuSet = false, true
		case "--remove-user-data":
			opts.RemoveUserData = true
		case "--wait-pid":
			v, err := next()
			if err != nil {
				return Options{}, true, err
			}
			pid, err := strconv.Atoi(v)
			if err != nil || pid <= 0 {
				return Options{}, true, fmt.Errorf("invalid --wait-pid %q", v)
			}
			opts.WaitPID = pid
		default:
			// 未识别参数留给主程序；安装器参数都由 NSIS 壳或注册表生成。
		}
	}
	if !ok {
		return Options{}, false, nil
	}
	if opts.Mode == ModeInstall {
		// 交互安装默认创建两个快捷方式；静默安装沿用旧行为，只创建开始菜单项。
		if !opts.StartMenuSet {
			opts.StartMenu = true
		}
		if !opts.DesktopSet {
			opts.Desktop = !opts.Silent
		}
	}
	return opts, true, nil
}
