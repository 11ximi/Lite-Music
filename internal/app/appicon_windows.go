//go:build windows

package app

import (
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"fmt"
	"io"
	"log"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"syscall"
	"unsafe"

	"github.com/egoist/mygo"
	"golang.org/x/sys/windows"

	"github.com/YisuCoder/Lite-Music/internal/appicon"
)

// 安装器和旧版本创建的开始菜单、桌面与任务栏快捷方式都指向可执行文件，而资源管理器
// 按路径缓存它的图标，新旧版本用同一路径就会一直显示旧图标，重启应用也没用。这里把
// 图标写到以内容命名的 .ico，并把指向本程序的快捷方式改指向它：路径一变，系统只能重新
// 读取图标，不必清空图标缓存或重启资源管理器。

var (
	iconShell32 = windows.NewLazySystemDLL("shell32.dll")
	iconOle32   = windows.NewLazySystemDLL("ole32.dll")

	procSHChangeNotify   = iconShell32.NewProc("SHChangeNotify")
	procCoInitializeEx   = iconOle32.NewProc("CoInitializeEx")
	procCoUninitialize   = iconOle32.NewProc("CoUninitialize")
	procCoCreateInstance = iconOle32.NewProc("CoCreateInstance")
)

var (
	clsidShellLink  = windows.GUID{Data1: 0x00021401, Data4: [8]byte{0xc0, 0x00, 0x00, 0x00, 0x00, 0x00, 0x00, 0x46}}
	iidIShellLinkW  = windows.GUID{Data1: 0x000214f9, Data4: [8]byte{0xc0, 0x00, 0x00, 0x00, 0x00, 0x00, 0x00, 0x46}}
	iidIPersistFile = windows.GUID{Data1: 0x0000010b, Data4: [8]byte{0xc0, 0x00, 0x00, 0x00, 0x00, 0x00, 0x00, 0x46}}
)

const (
	clsctxInProcServer = 1
	coinitApartment    = 2
	stgmReadWrite      = 0x00000002

	shcneUpdateItem = 0x00002000
	shcnfPathW      = 0x0005

	// IShellLinkW 的虚表下标。
	slGetPath         = 3
	slGetIconLocation = 16
	slSetIconLocation = 17
	// IPersistFile 的虚表下标。
	pfLoad = 5
	pfSave = 6
)

var (
	appIconOnce  sync.Once
	appIconFrame []byte // 最大的一帧 PNG，供窗口图标使用
	appIconPath  string // 快捷方式应指向的 .ico
)

// syncAppIcon 在启动时把快捷方式和窗口图标同步到当前安装的图标；失败只记日志，
// 不影响使用。
func (a *app) syncAppIcon() {
	appIconOnce.Do(func() {
		frame, err := applyAppIcon()
		if err != nil {
			log.Printf("syncing the app icon: %v", err)
		}
		if frame == nil {
			return
		}
		appIconFrame = frame
		a.post(func() {
			if a.win != nil {
				if err := a.win.SetIcon(frame); err != nil {
					log.Printf("setting the window icon: %v", err)
				}
			}
		})
	})
}

// applyAppIcon 写好按内容命名的 .ico、改指向本程序的快捷方式并让资源管理器重读它们，
// 返回窗口图标应使用的 PNG 帧。
func applyAppIcon() ([]byte, error) {
	exe, err := os.Executable()
	if err != nil {
		return nil, err
	}
	exe = strings.TrimSuffix(exe, ".exe") + ".exe"
	ico, err := os.ReadFile(filepath.Join(filepath.Dir(exe), "app.ico"))
	if err != nil {
		return nil, err
	}
	frame, err := appicon.Largest(ico)
	if err != nil {
		return nil, err
	}
	dest, err := writeVersionedIcon(ico)
	if err != nil {
		return nil, err
	}
	appIconPath = dest

	// COM 只在启动时用一次，放在自己的 goroutine 里初始化，不占主线程。
	go func() {
		uninit, err := initCOM()
		if err != nil {
			log.Printf("syncing shortcut icons: %v", err)
			return
		}
		defer uninit()
		changed := rewriteShortcuts(shortcutPaths(mygo.App.Name()), exe, dest)
		for _, path := range append(changed, exe) {
			notifyShell(path)
		}
	}()
	return frame, nil
}

// writeVersionedIcon 把图标写到以内容命名的文件，返回它的路径；同名文件已存在时复用，
// 并删掉上一版留下的文件。
func writeVersionedIcon(ico []byte) (string, error) {
	dir, err := mygo.App.Path(mygo.PathUserData)
	if err != nil {
		return "", err
	}
	dir = filepath.Join(dir, "icons")
	if err := os.MkdirAll(dir, 0o755); err != nil {
		return "", err
	}
	sum := sha256.Sum256(ico)
	dest := filepath.Join(dir, "app-"+hex.EncodeToString(sum[:8])+".ico")
	if _, err := os.Stat(dest); err != nil {
		tmp := dest + ".tmp"
		if err := os.WriteFile(tmp, ico, 0o644); err != nil {
			return "", err
		}
		if err := os.Rename(tmp, dest); err != nil {
			os.Remove(tmp)
			return "", err
		}
	}
	entries, err := os.ReadDir(dir)
	if err != nil {
		return dest, nil
	}
	for _, entry := range entries {
		path := filepath.Join(dir, entry.Name())
		if path != dest {
			os.Remove(path) // 旧图标；资源管理器已缓存的条目会自行过期
		}
	}
	return dest, nil
}

// shortcutPaths 返回本程序可能存在的快捷方式：开始菜单、桌面和任务栏固定项。
func shortcutPaths(name string) []string {
	lnk := name + ".lnk"
	var paths []string
	if dir := os.Getenv("APPDATA"); dir != "" {
		paths = append(paths,
			filepath.Join(dir, `Microsoft\Windows\Start Menu\Programs`, lnk),
			filepath.Join(dir, `Microsoft\Internet Explorer\Quick Launch\User Pinned\TaskBar`, lnk),
		)
	}
	if dir := os.Getenv("USERPROFILE"); dir != "" {
		paths = append(paths, filepath.Join(dir, "Desktop", lnk))
	}
	if dir := os.Getenv("PROGRAMDATA"); dir != "" {
		paths = append(paths, filepath.Join(dir, `Microsoft\Windows\Start Menu\Programs`, lnk))
	}
	return paths
}

// rewriteShortcuts 改指向 exe 的快捷方式的图标，返回改过的路径。
func rewriteShortcuts(paths []string, exe, icon string) []string {
	var changed []string
	for _, path := range paths {
		if _, err := os.Lstat(path); err != nil {
			continue
		}
		ok, err := rewriteShortcut(path, exe, icon)
		if err != nil {
			log.Printf("rewriting %s: %v", path, err)
			continue
		}
		if ok {
			changed = append(changed, path)
		}
	}
	return changed
}

// rewriteShortcut 在副本上改图标、回读确认后替换原文件，任何一步失败都保留原快捷方式。
func rewriteShortcut(path, exe, icon string) (bool, error) {
	dir := filepath.Dir(path)
	tmp, err := os.CreateTemp(dir, ".mygo-icon-*.lnk")
	if err != nil {
		return false, err
	}
	tmpPath := tmp.Name()
	tmp.Close()
	defer os.Remove(tmpPath)
	if err := copyFile(path, tmpPath); err != nil {
		return false, err
	}

	link, persist, err := newShellLink()
	if err != nil {
		return false, err
	}
	defer link.release()
	defer persist.release()

	wtmp, err := windows.UTF16PtrFromString(tmpPath)
	if err != nil {
		return false, err
	}
	if hr := comCall(persist.iface, pfLoad, uintptr(unsafe.Pointer(wtmp)), stgmReadWrite); failed(hr) {
		return false, fmt.Errorf("IPersistFile::Load: %#x", uintptr(hr))
	}
	if target := getLinkPath(link); !samePath(target, exe) {
		return false, nil // 别的程序留下的同名快捷方式，不动它
	}
	if samePath(getLinkIcon(link), icon) {
		return false, nil
	}
	wicon, err := windows.UTF16PtrFromString(icon)
	if err != nil {
		return false, err
	}
	if hr := comCall(link.iface, slSetIconLocation, uintptr(unsafe.Pointer(wicon)), 0); failed(hr) {
		return false, fmt.Errorf("IShellLinkW::SetIconLocation: %#x", uintptr(hr))
	}
	if hr := comCall(persist.iface, pfSave, uintptr(unsafe.Pointer(wtmp)), 1); failed(hr) {
		return false, fmt.Errorf("IPersistFile::Save: %#x", uintptr(hr))
	}
	// 回读副本，确认目标没变、图标已写上，再替换原文件。
	check, checkPersist, err := newShellLink()
	if err != nil {
		return false, err
	}
	defer check.release()
	defer checkPersist.release()
	if hr := comCall(checkPersist.iface, pfLoad, uintptr(unsafe.Pointer(wtmp)), 0); failed(hr) {
		return false, fmt.Errorf("reloading the shortcut: %#x", uintptr(hr))
	}
	if !samePath(getLinkPath(check), exe) || !samePath(getLinkIcon(check), icon) {
		return false, errors.New("the rewritten shortcut does not point where expected")
	}
	if err := os.Rename(tmpPath, path); err != nil {
		return false, err
	}
	return true, nil
}

// comPtr 是 COM 接口指针；第一项是它的虚表。
type comPtr struct{ iface unsafe.Pointer }

func (p comPtr) release() {
	if p.iface != nil {
		comCall(p.iface, 2) // IUnknown::Release
	}
}

// comCall 调用 COM 接口虚表里的第 index 个方法。
func comCall(this unsafe.Pointer, index int, args ...uintptr) uintptr {
	vtbl := *(*unsafe.Pointer)(this)
	fn := *(*uintptr)(unsafe.Add(vtbl, uintptr(index)*unsafe.Sizeof(uintptr(0))))
	ret, _, _ := syscall.SyscallN(fn, append([]uintptr{uintptr(this)}, args...)...)
	return ret
}

func failed(hr uintptr) bool { return int32(hr) < 0 }

// newShellLink 创建指向空路径的 IShellLinkW 及其 IPersistFile。
func newShellLink() (comPtr, comPtr, error) {
	var link unsafe.Pointer
	hr, _, _ := procCoCreateInstance.Call(
		uintptr(unsafe.Pointer(&clsidShellLink)), 0, clsctxInProcServer,
		uintptr(unsafe.Pointer(&iidIShellLinkW)), uintptr(unsafe.Pointer(&link)))
	if failed(hr) || link == nil {
		return comPtr{}, comPtr{}, fmt.Errorf("CoCreateInstance(ShellLink): %#x", uintptr(hr))
	}
	var persist unsafe.Pointer
	hr = comCall(link, 0, uintptr(unsafe.Pointer(&iidIPersistFile)), uintptr(unsafe.Pointer(&persist))) // QueryInterface
	if failed(hr) || persist == nil {
		comPtr{link}.release()
		return comPtr{}, comPtr{}, fmt.Errorf("IShellLinkW is no IPersistFile: %#x", uintptr(hr))
	}
	return comPtr{link}, comPtr{persist}, nil
}

func getLinkPath(link comPtr) string {
	var buf [windows.MAX_PATH]uint16
	comCall(link.iface, slGetPath, uintptr(unsafe.Pointer(&buf[0])), windows.MAX_PATH, 0)
	return windows.UTF16ToString(buf[:])
}

func getLinkIcon(link comPtr) string {
	var buf [windows.MAX_PATH]uint16
	var index int32
	comCall(link.iface, slGetIconLocation, uintptr(unsafe.Pointer(&buf[0])), windows.MAX_PATH, uintptr(unsafe.Pointer(&index)))
	return windows.UTF16ToString(buf[:])
}

// initCOM 让本 goroutine 使用 COM；返回的函数负责成对的 CoUninitialize。
func initCOM() (func(), error) {
	hr, _, _ := procCoInitializeEx.Call(0, coinitApartment)
	switch uint32(hr) {
	case 0, 1: // S_OK, S_FALSE：这一线程需要我们配对释放
		return func() { procCoUninitialize.Call() }, nil
	case 0x80010106: // RPC_E_CHANGED_MODE：已经是别的模式，照样能改用例
		return func() {}, nil
	}
	return func() {}, fmt.Errorf("CoInitializeEx: %#x", uintptr(hr))
}

// notifyShell 让资源管理器重读这一个文件，不重启它、也不清空全局图标缓存。
func notifyShell(path string) {
	w, err := windows.UTF16PtrFromString(path)
	if err != nil {
		return
	}
	procSHChangeNotify.Call(shcneUpdateItem, shcnfPathW, uintptr(unsafe.Pointer(w)), 0)
}

func samePath(a, b string) bool {
	return a != "" && strings.EqualFold(filepath.Clean(a), filepath.Clean(b))
}

func copyFile(src, dst string) error {
	in, err := os.Open(src)
	if err != nil {
		return err
	}
	defer in.Close()
	out, err := os.Create(dst)
	if err != nil {
		return err
	}
	if _, err := io.Copy(out, in); err != nil {
		out.Close()
		return err
	}
	return out.Close()
}
