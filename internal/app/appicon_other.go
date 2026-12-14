//go:build !windows

package app

// syncAppIcon 只对 Windows 有意义：macOS 的图标在应用包里，Linux 由桌面条目提供，
// 两者都不经过资源管理器的图标缓存。
func (a *app) syncAppIcon() {}
