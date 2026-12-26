//go:build windows

package player

import (
	"runtime"
	"syscall"
	"unsafe"

	"golang.org/x/sys/windows"
)

var (
	createMixerInstance   = windows.NewLazySystemDLL("ole32.dll").NewProc("CoCreateInstance")
	deviceEnumeratorClass = windows.GUID{Data1: 0xbcde0395, Data2: 0xe52f, Data3: 0x467c, Data4: [8]byte{0x8e, 0x3d, 0xc4, 0x57, 0x92, 0x91, 0x69, 0x2e}}
	deviceEnumeratorIID   = windows.GUID{Data1: 0xa95664d2, Data2: 0x9614, Data3: 0x4f35, Data4: [8]byte{0xa7, 0x46, 0xde, 0x8d, 0xb6, 0x36, 0x17, 0xe6}}
	sessionManagerIID     = windows.GUID{Data1: 0xbfa971f1, Data2: 0x4d5e, Data3: 0x40bb, Data4: [8]byte{0x93, 0x5e, 0x96, 0x70, 0x39, 0xbf, 0xbe, 0xe4}}
)

// 这里只使用 IUnknown、IMMDeviceEnumerator、IMMDevice 和 IAudioSessionManager 的前五个方法。
type mixerInterface struct {
	vtbl *[5]uintptr
}

func (m *mixerInterface) release() {
	syscall.SyscallN(m.vtbl[2], uintptr(unsafe.Pointer(m)))
}

// MyGo beta.15 的首条 WASAPI 流带 AUDCLNT_STREAMFLAGS_NOPERSIST。
// 在打开流之前先以默认标志取得当前进程的默认会话，让 Windows 按输出设备
// 保存合成器音量和静音。不读取或设置设备主音量，也不叠加播放器内音量。
// 无设备或 COM 不可用时仍由 MyGo 正常尝试播放。
func prepareMixerSession() {
	withMixerSession(nil)
}

func withMixerSession(visit func(*mixerInterface)) {
	runtime.LockOSThread()
	defer runtime.UnlockOSThread()
	if err := windows.CoInitializeEx(0, windows.COINIT_MULTITHREADED); err != nil && err != syscall.Errno(1) { // S_FALSE 也需配对释放。
		return
	}
	defer windows.CoUninitialize()

	const clsctxAll = 0x17
	var enumerator, device, manager, volume *mixerInterface
	hr, _, _ := createMixerInstance.Call(uintptr(unsafe.Pointer(&deviceEnumeratorClass)), 0, clsctxAll,
		uintptr(unsafe.Pointer(&deviceEnumeratorIID)), uintptr(unsafe.Pointer(&enumerator)))
	if int32(hr) < 0 || enumerator == nil {
		return
	}
	defer enumerator.release()
	// GetDefaultAudioEndpoint(eRender, eConsole) 与 MyGo 的输出选择一致。
	hr, _, _ = syscall.SyscallN(enumerator.vtbl[4], uintptr(unsafe.Pointer(enumerator)), 0, 0, uintptr(unsafe.Pointer(&device)))
	if int32(hr) < 0 || device == nil {
		return
	}
	defer device.release()
	hr, _, _ = syscall.SyscallN(device.vtbl[3], uintptr(unsafe.Pointer(device)), uintptr(unsafe.Pointer(&sessionManagerIID)), clsctxAll, 0, uintptr(unsafe.Pointer(&manager)))
	if int32(hr) < 0 || manager == nil {
		return
	}
	defer manager.release()
	// GetSimpleAudioVolume(NULL, 0) 只创建或复用本应用的会话，生命周期由系统管理。
	hr, _, _ = syscall.SyscallN(manager.vtbl[4], uintptr(unsafe.Pointer(manager)), 0, 0, uintptr(unsafe.Pointer(&volume)))
	if int32(hr) >= 0 && volume != nil {
		defer volume.release()
		if visit != nil {
			visit(volume)
		}
	}
}
