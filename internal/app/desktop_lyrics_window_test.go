package app

import (
	"testing"

	"github.com/egoist/mygo"
)

// 歌词窗口只在距工作区边缘 16 像素内吸附，越界时放回屏幕。
func TestDesktopLyricsSnap(t *testing.T) {
	work := mygo.Rectangle{X: 100, Y: 100, Width: 1400, Height: 800}
	for _, c := range []struct {
		name string
		rect mygo.Rectangle
		want mygo.Rectangle
	}{
		{"inside", mygo.Rectangle{X: 300, Y: 200, Width: 900, Height: 220}, mygo.Rectangle{X: 300, Y: 200, Width: 900, Height: 220}},
		{"near the left and top", mygo.Rectangle{X: 112, Y: 108, Width: 900, Height: 220}, mygo.Rectangle{X: 100, Y: 100, Width: 900, Height: 220}},
		{"near the right", mygo.Rectangle{X: 592, Y: 300, Width: 900, Height: 220}, mygo.Rectangle{X: 600, Y: 300, Width: 900, Height: 220}},
		{"past the bottom", mygo.Rectangle{X: 300, Y: 900, Width: 900, Height: 220}, mygo.Rectangle{X: 300, Y: 680, Width: 900, Height: 220}},
	} {
		if got := desktopLyricsSnap(c.rect, work); got != c.want {
			t.Errorf("%s: %+v, want %+v", c.name, got, c.want)
		}
	}
}

// 每个显示器记住自己的位置；显示器拔掉后使用主屏的记录，越界坐标会收回工作区。
func TestDesktopLyricsRestore(t *testing.T) {
	primary := mygo.Display{ID: 1, WorkArea: mygo.Rectangle{X: 0, Y: 0, Width: 1920, Height: 1080}}
	second := mygo.Display{ID: 2, WorkArea: mygo.Rectangle{X: 1920, Y: 0, Width: 1280, Height: 720}}
	positions := map[string]desktopLyricsPosition{
		desktopDisplayKey(primary): {X: 100, Y: 200},
		desktopDisplayKey(second):  {X: 300, Y: 100},
	}
	s := settings{DesktopLyricsPositions: positions}
	s.DesktopLyricsDisplay = desktopDisplayKey(second)
	if r := desktopLyricsRestore(s, []mygo.Display{primary, second}); r.X != 2220 || r.Y != 100 {
		t.Errorf("second display: %+v", r)
	}
	// 第二台显示器被拔掉，使用主屏自己的位置。
	if r := desktopLyricsRestore(s, []mygo.Display{primary}); r.X != 100 || r.Y != 200 {
		t.Errorf("display removed: %+v", r)
	}
	// 主屏记录越界时放回工作区。
	s.DesktopLyricsDisplay = desktopDisplayKey(primary)
	s.DesktopLyricsPositions[desktopDisplayKey(primary)] = desktopLyricsPosition{X: 5000, Y: 5000}
	r := desktopLyricsRestore(s, []mygo.Display{primary})
	if r.X != 1920-desktopLyricsWidth || r.Y != 1080-desktopLyricsHeight {
		t.Errorf("off screen: %+v", r)
	}
	// 没有记录时出现在主屏靠下居中。
	if r := desktopLyricsRestore(settings{}, []mygo.Display{primary}); r.X != (1920-desktopLyricsWidth)/2 || r.Y != 1080-desktopLyricsHeight-96 {
		t.Errorf("no record: %+v", r)
	}
}

// 快捷键解锁后注销按键并清理提示计时器，避免提前解锁后仍保留延迟任务。
func TestDesktopLyricsLockShortcut(t *testing.T) {
	watch, clear := desktopLyricsWatchNoticeClick, desktopLyricsClearNoticeClick
	desktopLyricsWatchNoticeClick = func(func()) {}
	desktopLyricsClearNoticeClick = func() {}
	t.Cleanup(func() {
		desktopLyricsWatchNoticeClick, desktopLyricsClearNoticeClick = watch, clear
	})
	registered, unregistered := fakeGlobalShortcuts(t)
	a := newTestApp()
	a.setDesktopLyricsLocked(true)
	if !a.settings.DesktopLyricsLocked || registered[desktopLyricsRecoveryKey] == nil {
		t.Fatalf("locking registered %v", registered)
	}
	if a.desktop.notice == "" {
		t.Error("locking showed no hint")
	}
	registered[desktopLyricsRecoveryKey]()
	if a.settings.DesktopLyricsLocked || len(*unregistered) == 0 {
		t.Fatalf("unlocked %t, unregistered %v", a.settings.DesktopLyricsLocked, *unregistered)
	}
	if a.desktop.notice != "" || a.desktop.noticeTimer != nil {
		t.Fatal("解锁后仍保留锁定提示或延迟任务")
	}
}
