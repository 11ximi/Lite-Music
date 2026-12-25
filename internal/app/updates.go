package app

import (
	"context"
	"fmt"
	"log"
	"strings"
	"time"

	kitupdater "github.com/11ximi/lite-kit/updater"
	"github.com/egoist/mygo"
)

// 自动更新：底层复用 github.com/11ximi/lite-kit/updater 状态机。
// 启动片刻后检查稳定版，之后每六小时一次；发现新版本就在后台下载并安装为
// 下次启动的版本。播放不中断，也不自动重启；健康时界面保持安静。
const (
	updateFirstCheck     = kitupdater.DefaultFirstCheckDelay
	updateInterval       = kitupdater.DefaultCheckInterval
	updateCheckTimeout   = kitupdater.DefaultCheckTimeout
	updateInstallTimeout = kitupdater.DefaultInstallTimeout
)

// updateState 是自动更新的界面状态；只在主线程读写。
type updateState struct {
	checking    bool    // 正在检查
	downloading bool    // 正在下载并安装
	progress    float64 // 下载进度 0 到 1
	version     string  // higher than the running version
	ready       bool    // 已安装，等待重启
	available   bool    // 已发现新版本，但自动安装关闭
	upToDate    bool    // 手动检查确认已是最新
	err         string  // 手动检查或安装失败的原因
	rolledBack  string  // 上个版本启动失败后回退自的版本
	checkedAt   time.Time
	unsupported bool // 开发版或包管理器安装的版本不能自更新
	relaunching bool // 正在请求重启以应用更新
}

// 可在测试中替换，避免网络与重启。
var (
	updateEnabled = func() bool { return mygo.Updater.Enabled() }
	updateCheck   = func(ctx context.Context) (*mygo.Update, error) { return mygo.Updater.Check(ctx) }
	updateInstall = func(ctx context.Context, up *mygo.Update, progress func(downloaded, total int64)) error {
		return up.Install(ctx, progress)
	}
	updateRelaunch   = func() { mygo.App.Relaunch() }
	updateRolledBack = func() string { return mygo.Updater.RolledBack() }
)

type musicUpdateProvider struct{}

func (musicUpdateProvider) Enabled() bool      { return updateEnabled() }
func (musicUpdateProvider) RolledBack() string { return updateRolledBack() }

func (musicUpdateProvider) Check(ctx context.Context) (*kitupdater.Candidate, error) {
	up, err := updateCheck(ctx)
	if err != nil || up == nil {
		return nil, err
	}
	return &kitupdater.Candidate{
		Version: up.Version,
		Notes:   up.Notes,
		Install: func(ctx context.Context, progress func(done, total int64)) error {
			return updateInstall(ctx, up, progress)
		},
	}, nil
}

func (a *app) ensureUpdater() *kitupdater.Controller {
	if a.updCtrl != nil {
		return a.updCtrl
	}
	a.updCtrl = kitupdater.New(kitupdater.Options{
		Provider:         musicUpdateProvider{},
		AutoCheck:        !a.settings.NoAutoUpdate,
		AutoInstall:      !a.settings.NoAutoInstall,
		FirstCheckDelay:  updateFirstCheck,
		CheckInterval:    updateInterval,
		CheckTimeout:     updateCheckTimeout,
		InstallTimeout:   updateInstallTimeout,
		ProgressThrottle: kitupdater.DefaultProgressThrottle,
		Dispatch:         a.post,
		IsBusy:           func() bool { return a.quitting || (a.pl != nil && a.pl.Playing()) },
		OnChange:         a.applyUpdateSnapshot,
		OnError: func(s kitupdater.Snapshot) {
			if a.upd.err != "" {
				a.updateToast(a.upd.err, true)
			}
		},
		OnInstalled: func(s kitupdater.Snapshot) {
			a.updateToast(Tf("Lite Music %s is installed. It starts when Lite Music restarts.", s.Version), false)
		},
		OnRelaunch: a.restartForUpdate,
	})
	return a.updCtrl
}

func (a *app) applyUpdateSnapshot(s kitupdater.Snapshot) {
	wasReady, wasAvailable, wasErr := a.upd.ready, a.upd.available, a.upd.err
	a.upd.rolledBack = s.RolledBack
	a.upd.unsupported = s.State == kitupdater.StateUnsupported
	a.upd.checking = s.State == kitupdater.StateChecking
	a.upd.downloading = s.State == kitupdater.StateDownloading
	a.upd.available = s.State == kitupdater.StateAvailable
	a.upd.ready = s.State == kitupdater.StateReady || s.State == kitupdater.StateWaiting
	a.upd.upToDate = s.State == kitupdater.StateUpToDate
	if s.Version != "" {
		a.upd.version = s.Version
	}
	if !s.CheckedAt.IsZero() {
		a.upd.checkedAt = s.CheckedAt
	}
	if s.State == kitupdater.StateDownloading {
		if s.Progress >= 0 {
			a.upd.progress = s.Progress
		} else {
			a.upd.progress = 0
		}
	} else if a.upd.ready {
		a.upd.progress = 1
	} else {
		a.upd.progress = 0
	}
	if s.State == kitupdater.StateError && s.Err != nil {
		if s.Version != "" {
			log.Printf("installing update %s: %v", s.Version, s.Err)
			a.upd.err = Tf("Couldn't install the update to %s.", s.Version)
		} else {
			log.Printf("checking for updates: %v", s.Err)
			a.upd.err = T("Couldn't check for updates.")
		}
	} else {
		a.upd.err = ""
	}
	switch {
	case a.upd.ready && !wasReady && a.upd.version != "":
		a.notifyNotice(appNotice{
			ID: "update:ready:" + a.upd.version, Kind: noticeUpdate,
			Title:  T("Update Ready"),
			Body:   Tf("Lite Music %s is installed. It starts when Lite Music restarts.", a.upd.version),
			Action: func() { a.openSettingsAt("general") },
		})
	case a.upd.available && !wasAvailable && a.upd.version != "" && a.settings.NoAutoInstall:
		a.notifyNotice(appNotice{
			ID: "update:available:" + a.upd.version, Kind: noticeUpdate,
			Title:  T("Update Available"),
			Body:   Tf("Version %s is available.", a.upd.version),
			Action: func() { a.openSettingsAt("general") },
		})
	case a.upd.err != "" && a.upd.err != wasErr && s.Version != "":
		a.notifyNotice(appNotice{
			ID: "update:error:" + s.Version, Kind: noticeUpdate, Err: true,
			Title: T("Update Failed"), Body: a.upd.err,
			Action: func() { a.openSettingsAt("general") },
		})
	}
	a.bumpUpdate()
	a.updateMenu()
}

// startUpdates 在窗口就绪后启动后台检查；开发版和包管理器安装的版本不检查。
func (a *app) startUpdates() {
	ctrl := a.ensureUpdater()
	snap := ctrl.Snapshot()
	a.applyUpdateSnapshot(snap)
	if snap.State == kitupdater.StateUnsupported {
		return
	}
	mygo.Updater.SetPrereleases(false)
	ctx, cancel := context.WithCancel(context.Background())
	a.updCancel = cancel
	ctrl.Start(ctx)
}

func (a *app) stopUpdates() {
	if a.updCancel != nil {
		a.updCancel()
		a.updCancel = nil
	}
	if a.updCtrl != nil {
		a.updCtrl.Close()
	}
}

// backgroundCheck 在主线程响应一次后台检查；自动更新关闭或应用退出时跳过。
func (a *app) backgroundCheck() {
	if a.quitting || a.settings.NoAutoUpdate {
		return
	}
	a.checkUpdates(false)
}

// downloadUpdate 开始下载并安装已发现的新版本；自动安装关闭时由按钮触发。
func (a *app) downloadUpdate() {
	if a.upd.checking || a.upd.downloading || a.upd.ready || !a.upd.available {
		return
	}
	ctrl := a.ensureUpdater()
	ctrl.SetAutoInstall(!a.settings.NoAutoInstall)
	ctrl.Download()
}

// tryAutoRestart 在自动安装开启且没有播放任务时重启应用应用更新；播放中等待停止。
func (a *app) tryAutoRestart() {
	if a.settings.NoAutoInstall || !a.upd.ready || a.upd.relaunching || a.quitting {
		return
	}
	if a.pl != nil && a.pl.Playing() {
		return
	}
	if a.updCtrl != nil {
		a.updCtrl.SetAutoInstall(true)
		a.updCtrl.ResumeAuto()
		return
	}
	a.restartForUpdate()
}

// checkUpdates 检查新版本，有则下载并安装。manual 表示用户亲自要求的检查：
// 只有它报告失败或已是最新，后台检查失败时保持安静。
func (a *app) checkUpdates(manual bool) {
	if a.upd.checking || a.upd.downloading || a.upd.ready || a.upd.available || a.upd.unsupported {
		return
	}
	ctrl := a.ensureUpdater()
	ctrl.SetAutoCheck(!a.settings.NoAutoUpdate)
	ctrl.SetAutoInstall(!a.settings.NoAutoInstall)
	ctrl.Check(manual)
}

// restartForUpdate 保存会话后重启进入已安装的新版本。
func (a *app) restartForUpdate() {
	if a.upd.relaunching {
		return
	}
	a.upd.relaunching = true
	a.settings.Volume = a.volume
	a.settings.save()
	a.saveSession()
	updateRelaunch()
}

// updateToast 在打开设置时把提示放进设置窗口，否则放进主窗口。
func (a *app) updateToast(msg string, isErr bool) {
	if a.settingsOpen {
		a.showSettingsToast(msg, isErr)
		return
	}
	a.showToast(msg, isErr)
}

func appVersion() string {
	if v := strings.TrimSpace(mygo.App.Version()); v != "" {
		return v
	}
	return "dev"
}

// Version 返回当前构建版本，安装器写入注册表时使用。
func Version() string { return appVersion() }

// updateStatus 返回设置页状态行：文字、是否为错误、是否有进度。
func (a *app) updateStatus() (text string, bad, busy bool, progress float64) {
	switch {
	case a.upd.unsupported:
		return T("Development builds don't check for updates."), false, false, 0
	case a.upd.ready:
		return Tf("Version %s is installed. It starts when Lite Music restarts.", a.upd.version), false, false, 1
	case a.upd.downloading:
		return Tf("Downloading version %s…", a.upd.version), false, true, a.upd.progress
	case a.upd.available:
		return Tf("Version %s is available.", a.upd.version), false, false, 0
	case a.upd.checking:
		return T("Checking for updates…"), false, true, 0
	case a.upd.upToDate:
		return Tf("You are up to date (current %s)", appVersion()), false, false, 0
	case a.upd.err != "":
		return a.upd.err, true, false, 0
	case a.upd.rolledBack != "":
		return Tf("Version %s couldn't start, so Lite Music went back to %s.", a.upd.rolledBack, appVersion()), true, false, 0
	default:
		return "", false, false, 0
	}
}

// updateMenu 在状态变化时重建菜单，让唯一的入口说当前能做什么。
func (a *app) updateMenu() {
	if a.win != nil {
		a.setMenu()
	}
}

// updateProgressLabel 把当前进度格式化为百分比文字。
func (a *app) updateProgressLabel() string {
	return fmt.Sprintf("%d%%", int(a.upd.progress*100+0.5))
}
