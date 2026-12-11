package app

import (
	"testing"
	"time"

	"github.com/egoist/mygo/ui"

	"github.com/YisuCoder/Lite-Music/internal/i18n"
)

// 时长按分秒显示，计数按用户语言使用简写。
func TestClockAndCount(t *testing.T) {
	defer i18n.SetLanguage(i18n.English)
	if s := clock(185 * time.Second); s != "3:05" {
		t.Error(s)
	}
	for _, c := range []struct {
		language string
		n        int
		want     string
	}{
		{i18n.English, 9999, "9999"},
		{i18n.English, 56789, "56.8K"},
		{i18n.English, 1234567, "1.2M"},
		{i18n.Chinese, 56789, "5.7万"},
		{i18n.Chinese, 123456789, "1.2亿"},
	} {
		i18n.SetLanguage(c.language)
		if s := count(c.n); s != c.want {
			t.Errorf("%s: count(%d) = %q, want %q", c.language, c.n, s, c.want)
		}
	}
}

// 设置 MM_FRAMES 后保存深浅主题及主窗口/设置窗口的 Toast 渲染，用于视觉验收。
func TestToastFrames(t *testing.T) {
	dir := framesDir(t)

	// 1. 设置窗口 · 深色主题 · 错误态 Toast
	a1 := newTestApp()
	a1.settingsPage = "shortcuts"
	a1.showSettingsToast("Use Ctrl, Alt or Command with a key, or use a function key", true)
	tt1 := ui.NewTesterWith(a1.settingsView, 780, 640, ui.TesterOptions{Dark: true})
	settled(tt1)
	saveFrame(t, dir, "toast-settings-dark-error.png", tt1.Image())

	// 2. 设置窗口 · 浅色主题 · 错误态 Toast
	a2 := newTestApp()
	a2.settingsPage = "shortcuts"
	a2.showSettingsToast("Use Ctrl, Alt or Command with a key, or use a function key", true)
	tt2 := ui.NewTesterWith(a2.settingsView, 780, 640, ui.TesterOptions{Dark: false})
	settled(tt2)
	saveFrame(t, dir, "toast-settings-light-error.png", tt2.Image())

	// 3. 设置窗口 · 深色主题 · 普通态 Toast（贴近用户反馈场景）
	defer i18n.SetLanguage(i18n.English)
	i18n.SetLanguage(i18n.Chinese)
	a3 := newTestApp()
	a3.settingsPage = "shortcuts"
	a3.showSettingsToast(T("Recording stopped because another window took focus"), false)
	tt3 := ui.NewTesterWith(a3.settingsView, 780, 640, ui.TesterOptions{Dark: true})
	settled(tt3)
	saveFrame(t, dir, "toast-settings-dark-info.png", tt3.Image())

	// 4. 主窗口 · 深色主题（避开底部播放栏与左侧栏分割线）
	a4 := newTestApp()
	a4.showToast(T("Added to the playlist"), false)
	tt4 := ui.NewTesterWith(a4.view, 1180, 780, ui.TesterOptions{Dark: true})
	settled(tt4)
	saveFrame(t, dir, "toast-main-dark-info.png", tt4.Image())
}
