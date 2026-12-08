//go:build darwin || linux

package speech

import "github.com/ebitengine/purego"

// openLibrary 加载动态库并公开符号，供后续加载的库链接。
func openLibrary(path string) (uintptr, error) {
	return purego.Dlopen(path, purego.RTLD_NOW|purego.RTLD_GLOBAL)
}

func librarySymbol(h uintptr, name string) (uintptr, error) { return purego.Dlsym(h, name) }
