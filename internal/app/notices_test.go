package app

import (
	"context"
	"errors"
	"fmt"
	"testing"
	"time"

	"github.com/11ximi/lite-kit/updater"
	"github.com/egoist/mygo/ui"

	"github.com/11ximi/lite-music/internal/i18n"
	"github.com/11ximi/lite-music/internal/music"
)

type deliveredNotice struct {
	id, title, body string
	onClick         func()
}

// fakeDesktopNotifications 截获系统通知投递并记录回调，测试结束自动恢复。
func fakeDesktopNotifications(t *testing.T) chan deliveredNotice {
	t.Helper()
	oldAvailable, oldBackground, oldDeliver := notificationsAvailable, mainWindowBackground, deliverDesktopNotice
	t.Cleanup(func() {
		notificationsAvailable, mainWindowBackground, deliverDesktopNotice = oldAvailable, oldBackground, oldDeliver
	})
	notificationsAvailable = func() bool { return true }
	mainWindowBackground = func(*app) bool { return true }
	ch := make(chan deliveredNotice, 8)
	deliverDesktopNotice = func(id, title, body string, onClick func()) error {
		ch <- deliveredNotice{id: id, title: title, body: body, onClick: onClick}
		return nil
	}
	return ch
}

// 顶栏右侧提供通知与设置按钮；设置打开现有弹窗，桌面通知开关可切换并保存。
func TestTopbarNotificationsAndSettings(t *testing.T) {
	a := newTestApp()
	tt := newTester(t, a.view, 1100, 700)
	settled(tt)
	bell, ok := tt.AccessByRole(ui.RoleButton, T("Notifications"))
	if !ok || bell.Bounds.W != 28 || bell.Bounds.H != 28 {
		t.Fatalf("notifications button=%+v ok=%t", bell, ok)
	}
	gear, ok := tt.AccessByRole(ui.RoleButton, T("Settings"))
	if !ok || gear.Bounds.W != 28 || gear.Bounds.H != 28 {
		t.Fatalf("settings button=%+v ok=%t", gear, ok)
	}
	if bell.Bounds.X >= gear.Bounds.X || gear.Bounds.Y >= 46 {
		t.Fatalf("topbar action geometry bell=%+v gear=%+v", bell, gear)
	}
	tt.ClickAt(gear.Bounds.Center())
	settled(tt)
	if !a.settingsOpen {
		t.Fatal("settings button did not open settings")
	}
	if _, ok := tt.AccessByRole(ui.RoleDialog, T("Settings")); !ok {
		t.Fatal("settings dialog missing")
	}
	if err := tt.Click(T("Search Settings")); err != nil {
		t.Fatal(err)
	}
	tt.Type(T("Desktop Notifications"))
	settled(tt)
	sw, ok := tt.AccessByRole(ui.RoleSwitch, T("Desktop Notifications"))
	if !ok {
		t.Fatalf("desktop notifications switch missing: %q", tt.Texts())
	}
	tt.ClickAt(sw.Bounds.Center())
	settled(tt)
	if a.settings.DesktopNotifications {
		t.Fatal("notification switch did not turn off")
	}
	sw, _ = tt.AccessByRole(ui.RoleSwitch, T("Desktop Notifications"))
	tt.ClickAt(sw.Bounds.Center())
	settled(tt)
	if !a.settings.DesktopNotifications {
		t.Fatal("notification switch did not turn back on")
	}
	a.closeSettings()
	settled(tt)
}

// 通知中心显示未读徽标、打开即已读、点击行执行动作，并支持清空与空状态。
func TestNotificationCenterBadgePanelAndActions(t *testing.T) {
	a := newTestApp()
	tt := newTester(t, a.view, 1100, 700)
	settled(tt)
	bell, _ := tt.AccessByRole(ui.RoleButton, T("Notifications"))
	base := tt.Image()
	title := Tf("Downloaded %s", "Northern Lights")
	acted := 0
	a.notifyNotice(appNotice{
		Kind: noticeDownload, Title: title, Body: "The Polar Lights",
		Action: func() { acted++ },
	})
	settled(tt)
	if a.unreadNotices() != 1 {
		t.Fatalf("unread=%d", a.unreadNotices())
	}
	if changedPixels(base, tt.Image(), bell.Bounds) == 0 {
		t.Fatal("unread badge did not show on the bell")
	}
	tt.ClickAt(bell.Bounds.Center())
	settled(tt)
	if a.unreadNotices() != 0 {
		t.Fatal("opening notifications did not mark them read")
	}
	if !tt.HasText(title) || !tt.HasText("The Polar Lights") {
		t.Fatalf("panel rows missing: %q", tt.Texts())
	}
	row, ok := tt.AccessByRole(ui.RoleMenuItem, title)
	if !ok || row.Bounds.W <= 0 {
		t.Fatalf("notice row=%+v ok=%t", row, ok)
	}
	tt.ClickAt(row.Bounds.Center())
	settled(tt)
	if acted != 1 {
		t.Fatalf("notice action called %d times", acted)
	}
	if _, ok := tt.AccessByRole(ui.RoleMenuItem, title); ok {
		t.Fatal("clicking a notice left the panel open")
	}

	a.notifyNotice(appNotice{Kind: noticeCaptions, Title: T("Captions ready"), Body: "Episode 1"})
	a.notifyNotice(appNotice{Kind: noticeUpdate, Title: T("Update Ready"), Body: "0.6.6"})
	settled(tt)
	tt.ClickAt(bell.Bounds.Center())
	settled(tt)
	clear, ok := tt.AccessByRole(ui.RoleButton, T("Clear All"))
	if !ok {
		t.Fatal("clear action missing")
	}
	tt.ClickAt(clear.Bounds.Center())
	settled(tt)
	if len(a.notices) != 0 {
		t.Fatalf("clear left %d notices", len(a.notices))
	}
	if !tt.HasText(T("No notifications")) {
		t.Fatalf("empty state missing: %q", tt.Texts())
	}
	if _, ok := tt.AccessByRole(ui.RoleButton, T("Clear All")); ok {
		t.Fatal("clear action stayed with no notices")
	}
	tt.Key(0, ui.KeyEscape)
	settled(tt)
	if _, ok := tt.AccessByRole(ui.RoleButton, T("Clear All")); ok {
		t.Fatal("Escape left the notification panel open")
	}
}

// 通知列表只保留最近 50 条；固定 ID 的新通知替换旧条目并移到最前。
func TestNotificationListLimitAndReplace(t *testing.T) {
	a := newTestApp()
	for i := range 55 {
		a.notifyNotice(appNotice{Kind: noticeDownload, Title: fmt.Sprintf("Notice %d", i)})
	}
	if len(a.notices) != maxNotices || a.notices[0].Title != "Notice 54" || a.notices[len(a.notices)-1].Title != "Notice 5" {
		t.Fatalf("limit list: len=%d first=%q last=%q", len(a.notices), a.notices[0].Title, a.notices[len(a.notices)-1].Title)
	}
	a.notifyNotice(appNotice{ID: "same-task", Kind: noticeUpdate, Title: "first"})
	a.notifyNotice(appNotice{ID: "same-task", Kind: noticeUpdate, Title: "second"})
	count := 0
	for _, n := range a.notices {
		if n.ID == "same-task" {
			count++
		}
	}
	if count != 1 || a.notices[0].Title != "second" {
		t.Fatalf("replace same id: count=%d first=%+v", count, a.notices[0])
	}
}

// 系统通知只在开启桌面通知且主窗口位于后台时投递，点击执行对应动作。
func TestNotificationDesktopDelivery(t *testing.T) {
	ch := fakeDesktopNotifications(t)
	acted := 0
	a := newTestApp()
	a.notifyNotice(appNotice{
		ID: "n1", Kind: noticeDownload, Title: "Downloaded A", Body: "Artist",
		Action: func() { acted++ },
	})
	got := wait(t, ch, "desktop notification")
	if got.id != "lite-music-n1" || got.title != "Downloaded A" || got.body != "Artist" {
		t.Fatalf("delivered %+v", got)
	}
	got.onClick()
	if acted != 1 {
		t.Fatalf("click action called %d times", acted)
	}

	mainWindowBackground = func(*app) bool { return false }
	a.notifyNotice(appNotice{Kind: noticeUpdate, Title: "Foreground"})
	select {
	case extra := <-ch:
		t.Fatalf("foreground task delivered a desktop notification: %+v", extra)
	default:
	}

	mainWindowBackground = func(*app) bool { return true }
	a.settings.DesktopNotifications = false
	a.notifyNotice(appNotice{Kind: noticeUpdate, Title: "Disabled"})
	select {
	case extra := <-ch:
		t.Fatalf("disabled setting delivered a desktop notification: %+v", extra)
	default:
	}

	a.settings.DesktopNotifications = true
	notificationsAvailable = func() bool { return false }
	a.notifyNotice(appNotice{Kind: noticeUpdate, Title: "Unsupported"})
	select {
	case extra := <-ch:
		t.Fatalf("unsupported platform delivered a desktop notification: %+v", extra)
	default:
	}
}

// 字幕模型下载完成与失败都会记录通知，点击打开字幕设置。
func TestNotificationFromCaptionModelDownload(t *testing.T) {
	oldDownload := downloadModel
	defer func() { downloadModel = oldDownload }()
	for _, tc := range []struct {
		name string
		err  error
	}{{"success", nil}, {"failure", errors.New("offline")}} {
		t.Run(tc.name, func(t *testing.T) {
			a := captionsTestApp(t, false)
			downloadModel = func(ctx context.Context, dir string, progress func(int64, int64)) error {
				return tc.err
			}
			ch := posts(a)
			a.startModelDownload()
			until(t, ch, func() bool { return len(a.notices) > 0 })
			n := a.notices[0]
			if n.Kind != noticeCaptions || n.Err != (tc.err != nil) || n.Title != T("Speech Recognition Model") {
				t.Fatalf("notice=%+v", n)
			}
			if tc.err != nil && n.Body != T("The download failed. Check your network and try again.") {
				t.Fatalf("failure body=%q", n.Body)
			}
			if n.Action == nil {
				t.Fatal("caption notice lacks settings action")
			}
			n.Action()
			if !a.settingsOpen || a.settingsPage != "podcasts" {
				t.Fatalf("action opened settings=%t page=%q", a.settingsOpen, a.settingsPage)
			}
		})
	}
}

// 自动更新就绪、发现新版本与安装失败会生成对应通知。
func TestNotificationFromUpdates(t *testing.T) {
	a := newTestApp()
	a.settings.NoAutoInstall = true
	a.applyUpdateSnapshot(updater.Snapshot{State: updater.StateAvailable, Version: "0.9.0"})
	if len(a.notices) != 1 || a.notices[0].Title != T("Update Available") || a.notices[0].Err {
		t.Fatalf("available notices=%+v", a.notices)
	}
	a.applyUpdateSnapshot(updater.Snapshot{State: updater.StateReady, Version: "0.9.0"})
	if a.notices[0].Title != T("Update Ready") || a.notices[0].Err {
		t.Fatalf("ready notices=%+v", a.notices)
	}
	a.applyUpdateSnapshot(updater.Snapshot{State: updater.StateError, Version: "0.9.0", Err: errors.New("disk full")})
	if a.notices[0].Title != T("Update Failed") || !a.notices[0].Err {
		t.Fatalf("error notices=%+v", a.notices)
	}
}

// 下载完成记录通知但不改动播放器或队列。
func TestNotificationFromDownload(t *testing.T) {
	a := newTestApp()
	tr := music.Track{ID: "1", Source: "fake", Name: "Back in Black", Artists: []music.Artist{{Name: "AC/DC"}}}
	a.notifyNotice(appNotice{Kind: noticeDownload, Title: Tf("Downloaded %s", tr.Name), Body: tr.ArtistNames()})
	if len(a.notices) != 1 || a.notices[0].Body != "AC/DC" {
		t.Fatalf("notices=%+v", a.notices)
	}
	if len(a.pl.Queue()) != 0 {
		t.Fatal("notification changed the queue")
	}
}

// 通知中心在明暗主题下使用浮层面板并与右上方锚点对齐（中文真实数据场景）。
func TestNotificationCenterFrames(t *testing.T) {
	dir := framesDir(t)
	oldLang := i18n.Language()
	i18n.SetLanguage(i18n.Chinese)
	defer i18n.SetLanguage(oldLang)
	for _, dark := range []bool{false, true} {
		theme := "light"
		if dark {
			theme = "dark"
		}
		a := sidebarShowcaseApp()
		a.settings.Language = i18n.Chinese
		now := time.Now()
		a.notices = []appNotice{
			{ID: "n1", Kind: noticeDownload, Title: Tf("Downloaded %s", "夜航"), Body: "北行乐队", At: now.Add(-time.Minute)},
			{ID: "n2", Kind: noticeCaptions, Err: true, Title: T("Couldn't make captions"), Body: "晚间电台 · 第 12 期", At: now.Add(-5 * time.Minute)},
			{ID: "n3", Kind: noticeUpdate, Title: T("Update Ready"), Body: Tf("Lite Music %s is installed. It starts when Lite Music restarts.", "0.6.6"), At: now.Add(-2 * time.Hour)},
		}
		a.noticeRev = 1
		tt := newTesterWith(t, a.view, 1180, 780, ui.TesterOptions{Dark: dark})
		settled(tt)
		bell, _ := tt.AccessByRole(ui.RoleButton, T("Notifications"))
		saveFrame(t, dir, "notifications-badge-"+theme+".png", tt.Image())
		tt.ClickAt(bell.Bounds.Center())
		settled(tt)
		saveFrame(t, dir, "notifications-"+theme+".png", tt.Image())
	}
}
