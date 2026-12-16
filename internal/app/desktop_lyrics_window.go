package app

import (
	"fmt"
	"math"
	"time"

	"github.com/egoist/mygo"
)

// desktopLyricsPosition 以逻辑像素保存相对显示器工作区的位置，缩放变化后仍可恢复。
type desktopLyricsPosition struct {
	X int `json:"x"`
	Y int `json:"y"`
}

// desktopLyricsState 的资源只随歌词窗口存在，关闭窗口时全部释放。
type desktopLyricsState struct {
	stop, offDisplays func()
	placing           bool
	notice            string
	noticeUntil       time.Time
	noticeTimer       *time.Timer
	unlockHotkey      bool
	modeMenu          bool
	colors            bool
}

const (
	desktopLyricsRecoveryKey = "Ctrl+Alt+Shift+L"
	// 锁定提示短暂显示；点击任意位置也会立即收起。
	desktopLyricsNoticeDuration = 2500 * time.Millisecond
)

func desktopDisplayKey(d mygo.Display) string { return fmt.Sprintf("%d:%s", d.ID, d.Label) }

// desktopDisplayAt 使用窗口中心选择显示器，避免跨边界时来回切换。
func desktopDisplayAt(r mygo.Rectangle, displays []mygo.Display) int {
	x, y := r.X+r.Width/2, r.Y+r.Height/2
	for i, d := range displays {
		b := d.Bounds
		if x >= b.X && x < b.X+b.Width && y >= b.Y && y < b.Y+b.Height {
			return i
		}
	}
	return 0
}

// desktopLyricsSnap 只吸附到 16 逻辑像素以内的工作区边缘，并把越界窗口放回屏幕。
func desktopLyricsSnap(r, work mygo.Rectangle) mygo.Rectangle {
	maxX, maxY := work.X+max(0, work.Width-r.Width), work.Y+max(0, work.Height-r.Height)
	r.X = min(max(r.X, work.X), maxX)
	r.Y = min(max(r.Y, work.Y), maxY)
	if math.Abs(float64(r.X-work.X)) <= 16 {
		r.X = work.X
	} else if math.Abs(float64(r.X+r.Width-(work.X+work.Width))) <= 16 {
		r.X = maxX
	}
	if math.Abs(float64(r.Y-work.Y)) <= 16 {
		r.Y = work.Y
	} else if math.Abs(float64(r.Y+r.Height-(work.Y+work.Height))) <= 16 {
		r.Y = maxY
	}
	return r
}

// desktopLyricsRestore 找回目标显示器的位置；显示器消失时回到主屏的记录。
func desktopLyricsRestore(s settings, displays []mygo.Display) mygo.Rectangle {
	r := mygo.Rectangle{Width: desktopLyricsWidth, Height: desktopLyricsHeight}
	if len(displays) == 0 {
		return r
	}
	at := 0
	for i, d := range displays {
		if desktopDisplayKey(d) == s.DesktopLyricsDisplay {
			at = i
			break
		}
	}
	d := displays[at]
	pos, ok := s.DesktopLyricsPositions[desktopDisplayKey(d)]
	if !ok && at != 0 {
		// 记录所在的显示器已拔掉，回到主屏。
		d = displays[0]
		pos, ok = s.DesktopLyricsPositions[desktopDisplayKey(d)]
	}
	if ok {
		r.X, r.Y = d.WorkArea.X+pos.X, d.WorkArea.Y+pos.Y
	} else {
		r.X = d.WorkArea.X + (d.WorkArea.Width-desktopLyricsWidth)/2
		r.Y = d.WorkArea.Y + d.WorkArea.Height - desktopLyricsHeight - 96
	}
	return desktopLyricsSnap(r, d.WorkArea)
}

// desktopPlaceLyrics 把窗口放回记录的位置，不把它当成用户拖动保存。
func (a *app) desktopPlaceLyrics() {
	if a.lyricsWin == nil {
		return
	}
	r := desktopLyricsRestore(a.settings, mygo.Screen.Displays())
	a.desktop.placing = true
	a.lyricsWin.SetPosition(r.X, r.Y)
	a.desktop.placing = false
}

// desktopSaveLyricsPosition 在拖动结束后吸附并保存相对屏幕的位置。
func (a *app) desktopSaveLyricsPosition() {
	if a.lyricsWin == nil || a.desktop.placing {
		return
	}
	displays := mygo.Screen.Displays()
	if len(displays) == 0 {
		return
	}
	x, y := a.lyricsWin.Position()
	r := mygo.Rectangle{X: x, Y: y, Width: desktopLyricsWidth, Height: desktopLyricsHeight}
	d := displays[desktopDisplayAt(r, displays)]
	r = desktopLyricsSnap(r, d.WorkArea)
	if r.X != x || r.Y != y {
		a.desktop.placing = true
		a.lyricsWin.SetPosition(r.X, r.Y)
		a.desktop.placing = false
	}
	if a.settings.DesktopLyricsPositions == nil {
		a.settings.DesktopLyricsPositions = map[string]desktopLyricsPosition{}
	}
	key := desktopDisplayKey(d)
	a.settings.DesktopLyricsPositions[key] = desktopLyricsPosition{X: r.X - d.WorkArea.X, Y: r.Y - d.WorkArea.Y}
	a.settings.DesktopLyricsDisplay = key
	a.settings.save()
}

// desktopDisplaysChanged 在显示器增减或缩放变化后重新放置窗口并检查全屏状态。
func (a *app) desktopDisplaysChanged() {
	if a.lyricsWin == nil {
		return
	}
	a.desktopPlaceLyrics()
	a.desktopForegroundChanged()
}

// desktopForegroundChanged 按置顶与全屏设置显示或隐藏歌词窗口。
func (a *app) desktopForegroundChanged() {
	if a.lyricsWin == nil {
		return
	}
	hidden := a.settings.DesktopLyricsWindowedOnly && desktopLyricsFullscreen()
	if hidden {
		a.lyricsWin.Hide()
		return
	}
	a.lyricsWin.ShowInactive()
}

// desktopApplyTop 应用始终置顶设置。
func (a *app) desktopApplyTop() {
	if a.lyricsWin != nil {
		a.lyricsWin.SetAlwaysOnTop(!a.settings.DesktopLyricsBelow)
	}
}

// desktopLockNotice 让歌词窗口在锁定后短暂显示解锁方式。
func (a *app) desktopLockNotice() {
	a.desktopDismissNotice()
	var text string
	if a.registerDesktopLyricsUnlock() {
		text = Tf("Desktop lyrics locked. Press %s or use the tray menu to unlock.", desktopLyricsRecoveryKey)
	} else {
		text = T("Desktop lyrics locked. Use the tray menu to unlock.")
	}
	a.desktop.notice, a.desktop.noticeUntil = text, time.Now().Add(desktopLyricsNoticeDuration)
	desktopLyricsWatchNoticeClick(a.desktopDismissNotice)
	// 窗口可能被全屏应用遮住而不再绘制，仍需按时移除点击钩子。
	a.desktop.noticeTimer = time.AfterFunc(desktopLyricsNoticeDuration, func() {
		mygo.RunOnMain(func() {
			if a.desktop.notice != "" && !time.Now().Before(a.desktop.noticeUntil) {
				a.desktopDismissNotice()
			}
		})
	})
	a.modelChanged()
	if a.lyricsWin != nil {
		a.lyricsWin.Invalidate()
	}
}

// desktopDismissNotice 收起锁定提示，并停止等待一次点击。
func (a *app) desktopDismissNotice() {
	if a.desktop.noticeTimer != nil {
		a.desktop.noticeTimer.Stop()
		a.desktop.noticeTimer = nil
	}
	a.desktop.notice = ""
	desktopLyricsClearNoticeClick()
	a.modelChanged()
	if a.lyricsWin != nil {
		a.lyricsWin.Invalidate()
	}
}

// registerDesktopLyricsUnlock 注册固定的解锁快捷键，只在锁定时占用系统按键。
func (a *app) registerDesktopLyricsUnlock() bool {
	if a.desktopUnlockSuspended {
		return false
	}
	if a.desktop.unlockHotkey {
		return true
	}
	if err := registerGlobalShortcut(desktopLyricsRecoveryKey, func() { a.setDesktopLyricsLocked(false) }); err != nil {
		return false
	}
	a.desktop.unlockHotkey = true
	return true
}

func (a *app) releaseDesktopLyricsUnlock() {
	if !a.desktop.unlockHotkey {
		return
	}
	unregisterGlobalShortcut(desktopLyricsRecoveryKey)
	a.desktop.unlockHotkey = false
}
