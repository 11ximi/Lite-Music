//go:build windows

package setup

import (
	"errors"
	"fmt"
	"io"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strings"
	"syscall"
	"time"
	"unsafe"

	"golang.org/x/sys/windows"
	"golang.org/x/sys/windows/registry"
)

type windowsSystem struct{}

func defaultSystem() System { return windowsSystem{} }

func (windowsSystem) DefaultInstallDir() string {
	base, err := windows.KnownFolderPath(windows.FOLDERID_LocalAppData, windows.KF_FLAG_DEFAULT)
	if err != nil || base == "" {
		base = os.Getenv("LOCALAPPDATA")
	}
	if base == "" {
		base = os.TempDir()
	}
	return filepath.Join(base, "Programs", "LiteMusic")
}

func (windowsSystem) ExistingInstallDir() string {
	for _, key := range []string{UninstallKey, `Software\Microsoft\Windows\CurrentVersion\Uninstall\` + LegacyUninstID} {
		k, err := registry.OpenKey(registry.CURRENT_USER, key, registry.QUERY_VALUE)
		if err != nil {
			continue
		}
		dir, _, err := k.GetStringValue("InstallLocation")
		k.Close()
		if err == nil && strings.TrimSpace(dir) != "" {
			return dir
		}
	}
	return ""
}

func (windowsSystem) UserDataDirs() []string {
	var dirs []string
	if base, err := os.UserConfigDir(); err == nil && base != "" {
		dirs = append(dirs, filepath.Join(base, DisplayName))
	}
	if base, err := os.UserCacheDir(); err == nil && base != "" {
		dirs = append(dirs, filepath.Join(base, DisplayName))
	}
	return dirs
}

func (windowsSystem) ShortcutPath(kind ShortcutKind) (string, error) {
	var folder *windows.KNOWNFOLDERID
	if kind == ShortcutStartMenu {
		folder = windows.FOLDERID_Programs
	} else {
		folder = windows.FOLDERID_Desktop
	}
	dir, err := windows.KnownFolderPath(folder, windows.KF_FLAG_DEFAULT)
	if err != nil {
		return "", err
	}
	return filepath.Join(dir, DisplayName+".lnk"), nil
}

func (windowsSystem) LegacyShortcutPaths() []string {
	var paths []string
	for _, folder := range []*windows.KNOWNFOLDERID{windows.FOLDERID_Desktop, windows.FOLDERID_Programs} {
		if dir, err := windows.KnownFolderPath(folder, windows.KF_FLAG_DEFAULT); err == nil {
			paths = append(paths, filepath.Join(dir, "Lite.lnk"))
		}
	}
	return paths
}

func (windowsSystem) RunningProcesses(paths []string) ([]RunningProcess, error) {
	want := make(map[string]bool, len(paths))
	names := make(map[string]bool, len(paths))
	for _, p := range paths {
		clean := strings.ToLower(filepath.Clean(p))
		want[clean] = true
		names[strings.ToLower(filepath.Base(clean))] = true
	}
	snap, err := windows.CreateToolhelp32Snapshot(windows.TH32CS_SNAPPROCESS, 0)
	if err != nil {
		return nil, err
	}
	defer windows.CloseHandle(snap)
	self := windows.GetCurrentProcessId()
	var entry windows.ProcessEntry32
	entry.Size = uint32(unsafe.Sizeof(entry))
	var found []RunningProcess
	err = windows.Process32First(snap, &entry)
	for err == nil {
		pid := entry.ProcessID
		name := strings.ToLower(windows.UTF16ToString(entry.ExeFile[:]))
		if pid != self && names[name] {
			if full, ok := processImagePath(pid); ok && want[strings.ToLower(filepath.Clean(full))] {
				found = append(found, RunningProcess{PID: pid, Path: full})
			}
		}
		err = windows.Process32Next(snap, &entry)
	}
	if err != nil && !errors.Is(err, windows.ERROR_NO_MORE_FILES) {
		return found, nil
	}
	return found, nil
}

func processImagePath(pid uint32) (string, bool) {
	h, err := windows.OpenProcess(windows.PROCESS_QUERY_LIMITED_INFORMATION, false, pid)
	if err != nil {
		return "", false
	}
	defer windows.CloseHandle(h)
	buf := make([]uint16, windows.MAX_PATH)
	size := uint32(len(buf))
	if err := windows.QueryFullProcessImageName(h, 0, &buf[0], &size); err != nil {
		return "", false
	}
	return windows.UTF16ToString(buf[:size]), true
}

func (windowsSystem) InstallRegistry(info RegistryInfo) error {
	k, _, err := registry.CreateKey(registry.CURRENT_USER, UninstallKey, registry.WRITE)
	if err != nil {
		return err
	}
	defer k.Close()
	values := map[string]string{
		"DisplayName":          DisplayName,
		"DisplayVersion":       info.Version,
		"Publisher":            DisplayName,
		"InstallLocation":      info.Dir,
		"DisplayIcon":          info.Exe,
		"UninstallString":      `"` + info.Exe + `" --uninstall`,
		"QuietUninstallString": `"` + info.Exe + `" --uninstall --silent`,
	}
	for name, value := range values {
		if err := k.SetStringValue(name, value); err != nil {
			return err
		}
	}
	size := info.SizeKB
	if size > uint64(^uint32(0)) {
		size = uint64(^uint32(0))
	}
	_ = k.SetDWordValue("EstimatedSize", uint32(size))
	_ = k.SetDWordValue("NoModify", 1)
	_ = k.SetDWordValue("NoRepair", 1)
	_ = registry.DeleteKey(registry.CURRENT_USER, `Software\Microsoft\Windows\CurrentVersion\Uninstall\`+LegacyUninstID)
	return nil
}

func (windowsSystem) RemoveRegistry() error {
	for _, key := range []string{UninstallKey, `Software\Microsoft\Windows\CurrentVersion\Uninstall\` + LegacyUninstID} {
		err := registry.DeleteKey(registry.CURRENT_USER, key)
		if err != nil && !errors.Is(err, registry.ErrNotExist) {
			return err
		}
	}
	return nil
}

var (
	ole32            = windows.NewLazySystemDLL("ole32.dll")
	procCoCreateInst = ole32.NewProc("CoCreateInstance")
)

var (
	clsidShellLink = windows.GUID{Data1: 0x00021401, Data2: 0, Data3: 0, Data4: [8]byte{0xC0, 0, 0, 0, 0, 0, 0, 0x46}}
	iidShellLinkW  = windows.GUID{Data1: 0x000214F9, Data2: 0, Data3: 0, Data4: [8]byte{0xC0, 0, 0, 0, 0, 0, 0, 0x46}}
	iidPersistFile = windows.GUID{Data1: 0x0000010b, Data2: 0, Data3: 0, Data4: [8]byte{0xC0, 0, 0, 0, 0, 0, 0, 0x46}}
)

func comVtable(obj unsafe.Pointer, index int, args ...uintptr) uintptr {
	vtbl := *(*unsafe.Pointer)(obj)
	fn := *(*uintptr)(unsafe.Add(vtbl, uintptr(index)*unsafe.Sizeof(uintptr(0))))
	r, _, _ := syscall.SyscallN(fn, append([]uintptr{uintptr(obj)}, args...)...)
	return r
}

func (windowsSystem) CreateShortcut(lnk, target, workDir, description string) error {
	runtime.LockOSThread()
	defer runtime.UnlockOSThread()
	initErr := windows.CoInitializeEx(0, windows.COINIT_APARTMENTTHREADED)
	if initErr == nil || initErr == syscall.Errno(1) { // S_OK 或 S_FALSE
		defer windows.CoUninitialize()
	} else if initErr != syscall.Errno(0x80010106) { // RPC_E_CHANGED_MODE 仍可使用已初始化套间
		return initErr
	}
	var link unsafe.Pointer
	hr, _, _ := procCoCreateInst.Call(
		uintptr(unsafe.Pointer(&clsidShellLink)), 0, 1,
		uintptr(unsafe.Pointer(&iidShellLinkW)), uintptr(unsafe.Pointer(&link)),
	)
	if int32(hr) < 0 || link == nil {
		return fmt.Errorf("CoCreateInstance(ShellLink): 0x%08x", uint32(hr))
	}
	release := func(obj unsafe.Pointer) {
		if obj != nil {
			comVtable(obj, 2)
		}
	}
	defer release(link)
	str := func(s string) (*uint16, error) { return windows.UTF16PtrFromString(s) }
	targetPtr, err := str(target)
	if err != nil {
		return err
	}
	if hr := comVtable(link, 20, uintptr(unsafe.Pointer(targetPtr))); int32(hr) < 0 { // SetPath
		return fmt.Errorf("IShellLink.SetPath: 0x%08x", uint32(hr))
	}
	if workPtr, err := str(workDir); err == nil {
		_ = comVtable(link, 9, uintptr(unsafe.Pointer(workPtr))) // SetWorkingDirectory
	}
	if descPtr, err := str(description); err == nil {
		_ = comVtable(link, 7, uintptr(unsafe.Pointer(descPtr))) // SetDescription
	}
	if iconPtr, err := str(target); err == nil {
		_ = comVtable(link, 17, uintptr(unsafe.Pointer(iconPtr)), 0) // SetIconLocation
	}
	var persist unsafe.Pointer
	hr = comVtable(link, 0, uintptr(unsafe.Pointer(&iidPersistFile)), uintptr(unsafe.Pointer(&persist))) // QueryInterface
	if int32(hr) < 0 || persist == nil {
		return fmt.Errorf("QueryInterface(IPersistFile): 0x%08x", uint32(hr))
	}
	defer release(persist)
	lnkPtr, err := str(lnk)
	if err != nil {
		return err
	}
	if hr := comVtable(persist, 6, uintptr(unsafe.Pointer(lnkPtr)), 1); int32(hr) < 0 { // Save
		return fmt.Errorf("IPersistFile.Save: 0x%08x", uint32(hr))
	}
	return nil
}

func (windowsSystem) Launch(exe, dir string, args ...string) error {
	cmd := exec.Command(exe, args...)
	cmd.Dir = dir
	// 新启动的是带窗口的主程序，不能继承 SW_HIDE，否则首帧可能被隐藏。
	return cmd.Start()
}

func (windowsSystem) CopySelfToTemp(tag string) (string, error) {
	self, err := os.Executable()
	if err != nil {
		return "", err
	}
	in, err := os.Open(self)
	if err != nil {
		return "", err
	}
	defer in.Close()
	f, err := os.CreateTemp(os.TempDir(), "LiteMusic-"+tag+"-*.exe")
	if err != nil {
		return "", err
	}
	name := f.Name()
	if _, err := io.Copy(f, in); err != nil {
		f.Close()
		os.Remove(name)
		return "", err
	}
	if err := f.Close(); err != nil {
		os.Remove(name)
		return "", err
	}
	return name, nil
}

func (windowsSystem) StartWorker(exe string, args []string) error {
	cmd := exec.Command(exe, args...)
	cmd.Dir = os.TempDir()
	cmd.SysProcAttr = &syscall.SysProcAttr{HideWindow: true, CreationFlags: 0x08000000} // CREATE_NO_WINDOW
	if err := cmd.Start(); err != nil {
		return err
	}
	_ = cmd.Process.Release()
	return nil
}

func (windowsSystem) WaitProcessExit(pid int, timeout time.Duration) {
	h, err := windows.OpenProcess(windows.SYNCHRONIZE, false, uint32(pid))
	if err != nil {
		return
	}
	defer windows.CloseHandle(h)
	_, _ = windows.WaitForSingleObject(h, uint32(timeout/time.Millisecond))
}

func (windowsSystem) ScheduleDelete(path string) error {
	if p, err := windows.UTF16PtrFromString(path); err == nil {
		_ = windows.MoveFileEx(p, nil, 4) // MOVEFILE_DELAY_UNTIL_REBOOT
	}
	// cmd.exe 不按 CreateProcess 的引号规则解析，内嵌引号交给 os/exec
	// 自动转义会变成 \"，导致 del 失败；这里直接提供原始命令行。
	clean := strings.ReplaceAll(path, `"`, "")
	script := `ping -n 3 127.0.0.1 >nul & del /f /q "` + clean + `"`
	cmd := exec.Command("cmd.exe")
	cmd.SysProcAttr = &syscall.SysProcAttr{
		HideWindow:    true,
		CreationFlags: 0x08000000, // CREATE_NO_WINDOW
		CmdLine:       `cmd.exe /d /s /c "` + script + `"`,
	}
	if err := cmd.Start(); err != nil {
		return err
	}
	_ = cmd.Process.Release()
	return nil
}
