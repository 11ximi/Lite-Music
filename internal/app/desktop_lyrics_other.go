//go:build !windows

package app

import (
	"github.com/egoist/mygo"
	s "github.com/egoist/mygo/style"
)

// watchDesktopLyricsWindow 在其他平台没有吸附和全屏检测，返回空停止函数。
func watchDesktopLyricsWindow(win *mygo.Window, moved func(), foregroundChanged func()) (stop func()) {
	return func() {}
}

// desktopLyricsFullscreen 在其他平台没有桌面歌词窗口，始终返回 false。
func desktopLyricsFullscreen() bool { return false }

// desktopLyricsPickColorAsync 在其他平台没有屏幕取色，立即以取消结束。
func desktopLyricsPickColorAsync(done func(color s.Color, ok bool)) {
	if done != nil {
		done(s.Color{}, false)
	}
}

// desktopLyricsCancelPickColor 在其他平台没有需要释放的钩子。
func desktopLyricsCancelPickColor() {}

// desktopLyricsWatchNoticeClick 在其他平台没有全局鼠标钩子，提示只按时自动收起。
var desktopLyricsWatchNoticeClick = func(dismiss func()) {}

// desktopLyricsClearNoticeClick 在其他平台没有需要释放的钩子。
var desktopLyricsClearNoticeClick = func() {}
