package speech

import "syscall"

// openLibrary 加载 DLL；按名称依赖的 DLL（如 onnxruntime.dll）复用已加载的库。
func openLibrary(path string) (uintptr, error) {
	h, err := syscall.LoadLibrary(path)
	return uintptr(h), err
}

func librarySymbol(h uintptr, name string) (uintptr, error) {
	return syscall.GetProcAddress(syscall.Handle(h), name)
}
