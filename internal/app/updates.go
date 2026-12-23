package app

import (
	"context"
	"fmt"
	"log"
	"strings"
	"time"

	"github.com/egoist/mygo"
)

// 自动更新：启动片刻后检查稳定版，之后每六小时一次；发现新版本就在后台下载并安装为
// 下次启动的版本。播放不中断，也不自动重启；健康时界面保持安静，只有下载中、等待重启
// 或手动检查失败才提示。更新包由 MyGo 校验签名后才替换应用文件。
const (
	updateFirstCheck = 15 * time.Second
	updateInterval   = 6 * time.Hour
	// 检查只需覆盖元数据请求与重试；下载可能要经过慢速代理，不能与检查共用短超时。
	// MyGo 更新器自身会对响应头和传输停滞设超时并重试，这里只留足够宽的总预算。
	updateCheckTimeout   = 90 * time.Second
	updateInstallTimeout = 30 * time.Minute
)

// updateState 是自动更新的界面状态；只在主线程读写。
type updateState struct {
	checking    bool         // 正在检查
	downloading bool         // 正在下载并安装
	progress    float64      // 下载进度 0 到 1
	version     string       // higher than the running version
	ready       bool         // 已安装，等待重启
	available   bool         // 已发现新版本，但自动安装关闭
	pending     *mygo.Update // 等待手动下载安装的新版本
	upToDate    bool         // 手动检查确认已是最新
	err         string       // 手动检查或安装失败的原因
	rolledBack  string       // 上个版本启动失败后回退自的版本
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

// startUpdates 在窗口就绪后启动后台检查；开发版和包管理器安装的版本不检查。
func (a *app) startUpdates() {
	a.upd.rolledBack = updateRolledBack()
	if !updateEnabled() {
		a.upd.unsupported = true
		a.bumpUpdate()
		return
	}
	mygo.Updater.SetPrereleases(false)
	go a.updateLoop()
}

// updateLoop 在首次检查后按固定间隔检查；自动更新被关闭时跳过本轮。
// 定时器回调不在主线程，必须通过 post 回到主线程读写 updateState 与设置。
func (a *app) updateLoop() {
	timer := time.NewTimer(updateFirstCheck)
	defer timer.Stop()
	for {
		<-timer.C
		a.post(a.backgroundCheck)
		timer.Reset(updateInterval)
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
	if a.upd.checking || a.upd.downloading || a.upd.ready || !a.upd.available || a.upd.pending == nil {
		return
	}
	up := a.upd.pending
	a.upd.available, a.upd.pending = false, nil
	a.upd.downloading, a.upd.progress, a.upd.err = true, 0, ""
	a.upd.upToDate = false
	a.bumpUpdate()
	a.updateMenu()
	go a.installUpdate(up, true)
}

// tryAutoRestart 在自动安装开启且没有播放任务时重启应用应用更新；播放中等待停止。
func (a *app) tryAutoRestart() {
	if a.settings.NoAutoInstall || !a.upd.ready || a.upd.relaunching || a.quitting {
		return
	}
	if a.pl.Playing() {
		return
	}
	a.restartForUpdate()
}

// checkUpdates 检查新版本，有则下载并安装。manual 表示用户亲自要求的检查：
// 只有它报告失败或已是最新，后台检查失败时保持安静。
func (a *app) checkUpdates(manual bool) {
	if a.upd.checking || a.upd.downloading || a.upd.ready || a.upd.available {
		return
	}
	if a.upd.unsupported {
		return
	}
	a.upd.checking, a.upd.err, a.upd.upToDate = true, "", false
	a.bumpUpdate()
	a.updateMenu()
	go func() {
		ctx, cancel := context.WithTimeout(context.Background(), updateCheckTimeout)
		defer cancel()
		up, err := updateCheck(ctx)
		a.post(func() {
			a.upd.checking = false
			if err != nil {
				log.Printf("checking for updates: %v", err)
				a.bumpUpdate()
				a.updateMenu()
				if manual {
					a.upd.err = T("Couldn't check for updates.")
					a.updateToast(a.upd.err, true)
				}
				return
			}
			a.upd.checkedAt = time.Now()
			if up == nil {
				if manual {
					a.upd.upToDate = true
				}
				a.bumpUpdate()
				a.updateMenu()
				return
			}
			a.upd.upToDate = false
			a.upd.version = up.Version
			if a.settings.NoAutoInstall {
				a.upd.available, a.upd.pending = true, up
				a.bumpUpdate()
				a.updateMenu()
				return
			}
			a.upd.downloading, a.upd.progress = true, 0
			a.bumpUpdate()
			a.updateMenu()
			go a.installUpdate(up, manual)
		})
	}()
}

// installUpdate 下载并安装 up；进度回到主线程刷新，等待用户重启后生效。
func (a *app) installUpdate(up *mygo.Update, manual bool) {
	ctx, cancel := context.WithTimeout(context.Background(), updateInstallTimeout)
	defer cancel()
	var lastPost time.Time
	err := updateInstall(ctx, up, func(done, total int64) {
		if total <= 0 {
			return
		}
		f := float64(done) / float64(total)
		if time.Since(lastPost) < 100*time.Millisecond && f < 1 {
			return
		}
		lastPost = time.Now()
		a.post(func() {
			a.upd.progress = f
			a.bumpUpdate()
		})
	})
	a.post(func() {
		a.upd.downloading, a.upd.progress = false, 0
		if err != nil {
			log.Printf("installing update %s: %v", up.Version, err)
			a.upd.err = Tf("Couldn't install the update to %s.", up.Version)
			a.bumpUpdate()
			a.updateMenu()
			if manual {
				a.updateToast(a.upd.err, true)
			}
			return
		}
		a.upd.ready, a.upd.version = true, up.Version
		a.upd.available, a.upd.pending, a.upd.upToDate = false, nil, false
		a.bumpUpdate()
		a.updateMenu()
		if manual {
			a.updateToast(Tf("Lite Music %s is installed. It starts when Lite Music restarts.", up.Version), false)
		}
		a.tryAutoRestart()
	})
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

// updateStatus 返回设置页状态行：文字、是否为错误、是否有进度。
func appVersion() string {
	if v := strings.TrimSpace(mygo.App.Version()); v != "" {
		return v
	}
	return "dev"
}

// Version 返回当前构建版本，安装器写入注册表时使用。
func Version() string { return appVersion() }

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
	}
	return "", false, false, 0
}

// updateMenu 在状态变化时重建菜单，让唯一的入口说当前能做什么。
func (a *app) updateMenu() {
	if a.win == nil { // 测试中没有原生菜单
		return
	}
	a.setMenu()
}

// updateProgressLabel 把当前进度格式化为百分比文字。
func (a *app) updateProgressLabel() string {
	return fmt.Sprintf("%d%%", int(a.upd.progress*100+0.5))
}
