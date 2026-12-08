package app

import (
	"runtime"
	"time"

	"github.com/egoist/mygo"
	"github.com/egoist/mygo/ui"

	"github.com/YisuCoder/Lite-Music/internal/music"
	"github.com/YisuCoder/Lite-Music/internal/player"
)

// notch 在屏幕顶部刘海周围显示快捷播放器，播放时两侧显示封面和音量，悬停后展开；无刘海屏幕也可从顶部展开。
type notch struct {
	a   *app
	win *mygo.Window

	w0, h0     float32 // 刘海尺寸
	real       bool    // 屏幕是否有刘海；否则隐藏灵动岛直到需要
	winW, winH float32
	screenX    float32 // 窗口在屏幕上的水平位置
	screenY    float32

	open       bool // 指针是否悬停；悬停时展开播放器
	hello      bool // 关闭时仍显示自身，并提供常驻入口
	enteredAt  time.Time
	lastInside time.Time
	passing    bool   // 点击穿透窗口下方内容
	watched    bool   // 指针移动时轮询
	unwatch    func() // 停止轮询，未轮询时为 nil
	active     bool   // 应用处于活动状态，但菜单栏上的指针移动不可见
	polling    bool   // 轮询即将到期

	bars  barState
	scrub scrubState
}

const (
	notchOpenW  = 468
	notchIdleW  = 330
	notchHelloW = 340
)

func newNotch(a *app) *notch {
	n := &notch{a: a}
	n.measure()
	n.winW, n.winH = notchOpenW+60, 240
	n.place()
	n.win = mygo.NewWindow(mygo.WindowOptions{
		Title:         Tf("%s Mini Player", mygo.App.Name()),
		Panel:         true,
		Hidden:        true,
		Frameless:     true,
		Transparent:   true,
		DisableShadow: true,
		DisableResize: true,
		X:             int(n.screenX),
		Y:             int(n.screenY),
		Width:         int(n.winW),
		Height:        int(n.winH),
		Content:       ui.View(n.view),
	})
	// 忽略 Escape 等关闭面板操作，保持窗口直到应用退出。
	n.win.OnClose(func(e *mygo.CloseEvent) {
		if !a.quitting {
			e.PreventDefault()
		}
	})
	raiseAboveMenuBar(n.win.NativeHandle())
	n.win.SetIgnoreMouseEvents(true)
	n.passing = true
	if a.settings.Notch {
		n.win.ShowInactive()
		pinToTop(n.win.NativeHandle(), float64(n.winW), float64(n.winH))
	}
	mygo.Screen.OnDisplaysChanged(func() {
		n.measure()
		n.place()
		pinToTop(n.win.NativeHandle(), float64(n.winW), float64(n.winH))
	})
	// 指针移动时唤醒，仅在可能即将展开或收起时轮询，静止时不消耗帧。
	n.active = true
	mygo.App.OnDidBecomeActive(func() { n.active = true; n.poll() })
	mygo.App.OnDidResignActive(func() { n.active = false })
	n.watch()
	n.poll()
	return n
}

// watch 仅在启用或欢迎提示期间监听指针，避免全屏移动都无谓唤醒应用。
func (n *notch) watch() {
	on := n.a.settings.Notch || n.hello
	switch {
	case on && n.unwatch == nil:
		n.unwatch, n.watched = watchPointer(n.poll)
	case !on && n.unwatch != nil:
		n.unwatch()
		n.unwatch, n.watched = nil, false
	}
}

// measure 查询菜单栏所在屏幕的刘海尺寸。
func (n *notch) measure() {
	n.w0, n.h0, n.real = 200, 32, false
	if w, h, ok := notchSize(); ok {
		n.w0, n.h0, n.real = float32(w), float32(h), true
	} else if h := menuBarHeight(); h > 0 {
		// 无物理刘海时使用菜单栏高度的虚拟刘海。
		n.h0 = float32(h)
	}
	if n.win != nil {
		n.win.Invalidate()
	}
}

// place 将窗口放在菜单栏屏幕的顶部中央。
func (n *notch) place() {
	d := mygo.Screen.PrimaryDisplay()
	n.screenX = float32(d.Bounds.X) + (float32(d.Bounds.Width)-n.winW)/2
	n.screenY = float32(d.Bounds.Y)
}

// setEnabled 按设置显示或彻底隐藏灵动岛。
func (n *notch) setEnabled(on bool) {
	if n.win == nil {
		return // 如测试中
	}
	if on == n.win.IsVisible() {
		n.win.Invalidate()
		n.watch()
		return
	}
	if on {
		n.win.ShowInactive()
		pinToTop(n.win.NativeHandle(), float64(n.winW), float64(n.winH))
		n.watch()
		n.poll()
		return
	}
	n.open, n.hello = false, false
	n.win.Hide()
	n.watch()
}

// greet 仅在首次播放且从未启用时展示欢迎提示，提供常驻按钮，之后自动收回。
func (n *notch) greet() {
	s := &n.a.settings
	if runtime.GOOS != "darwin" || s.Notch || s.NotchGreeted {
		return
	}
	s.NotchGreeted = true
	s.save()
	n.hello = true
	if n.win == nil {
		return // 如测试中
	}
	n.win.ShowInactive()
	pinToTop(n.win.NativeHandle(), float64(n.winW), float64(n.winH))
	n.watch()
	n.poll()
	n.byeSoon(7 * time.Second)
}

// byeSoon 在 d 后结束欢迎提示，指针悬停时延后。
func (n *notch) byeSoon(d time.Duration) {
	time.AfterFunc(d, func() {
		mygo.RunOnMain(func() {
			switch {
			case !n.hello:
			case n.open || !n.passing:
				n.byeSoon(2 * time.Second)
			default:
				n.bye()
			}
		})
	})
}

// bye 收回欢迎提示，未启用时隐藏。
func (n *notch) bye() {
	n.hello = false
	n.win.Invalidate()
	if n.a.settings.Notch {
		return
	}
	n.open = false
	n.passing = true
	n.win.SetIgnoreMouseEvents(true)
	time.AfterFunc(time.Second, func() {
		mygo.RunOnMain(func() {
			if !n.hello && !n.a.settings.Notch {
				n.win.Hide()
				n.watch()
			}
		})
	})
}

// keep 从欢迎提示启用灵动岛。
func (n *notch) keep() {
	n.hello = false
	n.a.settings.Notch = true
	n.a.settings.save()
	n.setEnabled(true)
}

// target 返回目标外形尺寸。
func (n *notch) target() (w, h float32) {
	tr := n.a.pl.Current()
	s := n.a.settings
	switch {
	case n.open && tr == nil:
		return notchIdleW, n.h0 + 72
	case n.open:
		return notchOpenW, n.h0 + 178
	case n.hello && tr != nil:
		return notchHelloW, n.h0 + 58
	case !n.real && !s.NotchVirtual:
		// 无刘海屏幕默认不显示，避免挡住菜单和图标，靠近指针后再展开。
		return 0, 0
	case tr != nil && s.NotchActivity && s.Notch:
		// 两翼只留封面和均衡条所需宽度，尽量少遮挡菜单栏。
		return n.w0 + 2*max(0, n.h0-12) + 20, n.h0
	default:
		return n.w0, n.h0
	}
}

var cursorPoint = func() mygo.Point { return mygo.Screen.CursorScreenPoint() }

// poll 跟踪指针；窗口透明区穿透点击，不能总靠窗口自身事件获知悬停。
func (n *notch) poll() {
	if !n.a.settings.Notch && !n.hello {
		return
	}
	pt := cursorPoint()
	w, h := n.target()
	x := n.screenX + (n.winW-w)/2
	px, py := float32(pt.X), float32(pt.Y)
	slack := float32(6)
	inside := px >= x-slack && px <= x+w+slack && py >= n.screenY-slack && py <= n.screenY+h+slack
	if !n.real && !n.a.settings.NotchVirtual && !n.open && !n.hello {
		// 无刘海时指针抵住屏幕顶部中央即可展开。
		cx := n.screenX + n.winW/2
		inside = px >= cx-n.w0/2 && px <= cx+n.w0/2 && py <= n.screenY+1
	}
	now := time.Now()
	changed := false
	if inside {
		if n.lastInside.IsZero() || now.Sub(n.lastInside) > 100*time.Millisecond {
			n.enteredAt = now
		}
		n.lastInside = now
		// 短暂经过菜单栏不展开，停留才展开；欢迎期间保持按钮可点。
		if !n.open && !n.hello && now.Sub(n.enteredAt) >= 300*time.Millisecond {
			n.open, changed = true, true
		}
	} else if n.open && now.Sub(n.lastInside) > 300*time.Millisecond {
		n.open, changed = false, true
	}
	pass := !inside
	if n.win == nil {
		n.passing = pass
		return // 如测试中
	}
	if pass != n.passing {
		n.passing = pass
		n.win.SetIgnoreMouseEvents(pass)
	}
	if changed {
		n.win.Invalidate()
	}
	n.pollAgain(inside)
}

// pollAgain 在指针悬停或已展开时短间隔轮询；应用活动却看不到窗外移动时慢速轮询，其他情况等待移动事件。
func (n *notch) pollAgain(inside bool) {
	var d time.Duration
	switch {
	case inside || n.open:
		d = 33 * time.Millisecond
	case n.active || !n.watched:
		d = 100 * time.Millisecond
	}
	if d == 0 || n.polling {
		return
	}
	n.polling = true
	time.AfterFunc(d, func() {
		mygo.RunOnMain(func() {
			n.polling = false
			n.poll()
		})
	})
}

// shape 生成顶部外扩、底部圆角的刘海外形。
func shape(cx, w, h, flare, foot float32) *ui.Path {
	const k = 0.5523 // 四分之一圆的控制点
	l, r := cx-w/2, cx+w/2
	p := &ui.Path{}
	p.MoveTo(l-flare, 0)
	p.CubeTo(l-flare+flare*k, 0, l, flare-flare*k, l, flare)
	p.LineTo(l, h-foot)
	p.CubeTo(l, h-foot+foot*k, l+foot-foot*k, h, l+foot, h)
	p.LineTo(r-foot, h)
	p.CubeTo(r-foot+foot*k, h, r, h-foot+foot*k, r, h-foot)
	p.LineTo(r, flare)
	p.CubeTo(r, flare-flare*k, r+flare-flare*k, 0, r+flare, 0)
	p.Close()
	return p
}

func (n *notch) view(c *ui.Context) {
	a := n.a
	pl := a.pl
	tr := pl.Current()
	c.Root().Background(ui.Transparent)

	tw, th := n.target()
	spring := ui.Animation{Spring: ui.SpringOptions{Duration: 520 * time.Millisecond, Bounce: 0.28}}
	if !n.open {
		spring.Spring.Bounce = 0.12
	}
	stage := ui.Box(c).Fill()
	// 弹簧可能越界，尺寸不能小于零。
	w := max(0, stage.AnimateTo("w", tw, spring))
	h := max(0, stage.AnimateTo("h", th, spring))
	opened := float32(0)
	if n.open {
		opened = 1
	}
	open := stage.AnimateTo("open", opened, spring)
	hello := stage.AnimateTo("hello", b2f(n.hello), spring)
	foot := 10 + 18*open
	flare := 6 + 8*open
	cx := n.winW / 2

	stage.Draw(func(p *ui.Painter, r ui.Rect) {
		if w < 1 || h < 1 {
			return
		}
		path := shape(r.X+cx, w, h, flare, foot)
		if open > 0.05 {
			p.Shadow(ui.Rect{X: r.X + cx - w/2, Y: r.Y + h - 40, W: w, H: 40}, foot, 0, 14, 30, -6, ui.RGBA(0, 0, 0, 0.45*open))
		}
		p.FillPath(path, ui.RGB(0, 0, 0))
	})
	stage.Children(func() {
		body := ui.Box(c).Absolute().Top(0).Left(cx-w/2).Size(w, h).Radius(0, 0, foot, foot).Clip().TextColor(white)
		body.Children(func() {
			if tr == nil {
				n.idle(c, open, (w-notchIdleW)/2)
				return
			}
			if a.settings.NotchActivity || !a.settings.Notch {
				n.compact(c, tr, 1-open)
			}
			n.helloRow(c, hello*(1-open), (w-notchHelloW)/2)
			if open > 0.02 {
				n.expanded(c, tr, open, (w-notchOpenW)/2)
			}
		})
	})
	a.syncWindows()
}

func (n *notch) compact(c *ui.Context, tr *music.Track, shown float32) {
	if shown < 0.02 {
		return
	}
	art := n.a.art.get(sized(tr.Album.ImageURL, 96), false)
	s := n.h0 - 12
	ui.Row(c).Absolute().Top(0).Left(0).Right(0).Height(n.h0).PaddingX(7).AlignItems(ui.Center).Opacity(shown).Children(func() {
		cov := ui.Box(c).Size(s, s).Radius(s * 0.28)
		in := artIn(cov, bitmap(art))
		if in < 1 {
			cov.Background(white.Alpha(0.12))
		}
		cov.Children(func() { artImage(c, bitmap(art), s*0.28, in) })
		ui.Spacer(c)
		n.levels(c, tr, 16, s*0.7, 4)
	})
}

func (n *notch) levels(c *ui.Context, tr *music.Track, w, h float32, count int) {
	a := n.a
	color := ui.RGB(255, 255, 255)
	if art := a.art.get(sized(tr.Album.ImageURL, 96), false); art != nil && !art.failed {
		color = art.tint.Mix(white, 0.35)
	}
	ui.Box(c).Size(w, h).Draw(func(p *ui.Painter, r ui.Rect) {
		lv, live := a.pl.Levels()
		n.bars.step(p.Now(), lv, live)
		drawBars(p, r, &n.bars, count, color, 2.5)
		if live || n.bars.group(0, player.Bands) > 0.01 {
			p.AnimationFrame()
		}
	})
}

func (n *notch) expanded(c *ui.Context, tr *music.Track, open, left float32) {
	a := n.a
	pl := a.pl
	art := a.art.get(sized(tr.Album.ImageURL, 200), false)
	a.tickTimes(c)
	col := ui.Column(c).Absolute().Top(n.h0+6).Left(left).Width(notchOpenW).Padding(8, 22, 16, 22).Gap(12).Opacity(max(0, open*1.4-0.4))
	col.Translate(0, (1-open)*-10)
	col.Children(func() {
		ui.Row(c).Gap(14).AlignItems(ui.Center).Children(func() {
			cov := ui.ButtonBase(c.Key("cover")).Size(60, 60).Radius(12).FocusRing(false).Label(T("Open Now Playing"))
			lift := ui.Pose{}
			if cov.Hovered() {
				lift.Scale = 1.05
			}
			cov.AnimatePose(lift, ui.Snappy)
			in := artIn(cov, bitmap(art))
			if in < 1 {
				cov.Background(white.Alpha(0.12))
			}
			cov.Children(func() { artImage(c, bitmap(art), 12, in) })
			if cov.Clicked() {
				a.nowPlaying = true
				a.showMain()
				a.win.Invalidate()
			}
			ui.Column(c).Grow(1).MinWidth(0).Gap(4).Children(func() {
				ui.Text(c, tr.Name).FontSize(15).FontWeight(700).SingleLine()
				if pl.Loading() {
					ui.Text(c, T("Buffering…")).FontSize(12.5).TextColor(white.Alpha(0.55)).SingleLine()
				} else {
					a.artistLinks(c, tr, white.Alpha(0.55), white).FontSize(12.5).SingleLine()
				}
			})
			a.likeButton(c.Key("like"), tr, 17, white.Alpha(0.6))
			n.levels(c, tr, 26, 22, 5)
		})
		ui.Row(c).Gap(10).AlignItems(ui.Center).Children(func() {
			ui.Text(c, clock(pl.Position())).FontSize(10.5).FontFeatures("tnum").TextColor(white.Alpha(0.5)).Width(30)
			a.scrubber(c.Key("notch-scrub"), &n.scrub, white.Alpha(0.18), white.Alpha(0.9), 14, ui.Color{}).Grow(1)
			ui.Text(c, "-"+clock(pl.Duration()-pl.Position())).FontSize(10.5).FontFeatures("tnum").TextColor(white.Alpha(0.5)).Width(34).TextAlign(ui.End)
		})
		ui.Box(c).Margin(-6, 0, 0, 0).Children(func() {
			a.transport(c, white, white.Alpha(0.4), a.pal.accent, 20)
		})
	})
}

func (n *notch) helloRow(c *ui.Context, shown, left float32) {
	if shown < 0.02 {
		return
	}
	a := n.a
	row := ui.Row(c).Absolute().Top(n.h0+2).Left(left).Width(notchHelloW).Padding(6, 14, 14, 20).Gap(12).AlignItems(ui.Center).
		Opacity(max(0, shown*1.4-0.4))
	row.Translate(0, (1-shown)*-8)
	row.Children(func() {
		title, hint := T("Control playback from the notch"), T("Rest the pointer here to pause or skip")
		if !n.real {
			title, hint = T("Control playback from the top of the screen"), T("Move the pointer to the top center to pause or skip")
		}
		ui.Column(c).Grow(1).MinWidth(0).Gap(2).Children(func() {
			ui.Text(c, title).FontSize(13.5).FontWeight(700).SingleLine()
			ui.Text(c, hint).FontSize(11.5).TextColor(white.Alpha(0.55)).SingleLine()
		})
		b := ui.ButtonBase(c.Key("keep")).Padding(6, 14).Radius(999).Background(a.pal.accent).FocusRing(false).Label(T("Turn On the Notch Player"))
		b.Children(func() { ui.Text(c, T("Turn On")).FontSize(12.5).FontWeight(600) })
		if b.Clicked() {
			n.keep()
		}
	})
}

// idle 在无歌曲时提供打开应用的入口。
func (n *notch) idle(c *ui.Context, open, left float32) {
	if open < 0.02 {
		return
	}
	a := n.a
	ui.Row(c).Absolute().Top(n.h0+4).Left(left).Width(notchIdleW).Padding(10, 20, 14, 20).Gap(12).AlignItems(ui.Center).
		Opacity(max(0, open*1.4-0.4)).Children(func() {
		ui.Box(c).Size(36, 36).Radius(10).Background(a.pal.accent).Center().Children(func() {
			ui.Icon(c, iconNote).Size(18, 18).TextColor(white)
		})
		ui.Column(c).Grow(1).Gap(2).Children(func() {
			ui.Text(c, mygo.App.Name()).FontSize(14).FontWeight(700)
			ui.Text(c, T("Not Playing")).FontSize(12).TextColor(white.Alpha(0.5))
		})
		b := ui.ButtonBase(c.Key("open")).Padding(6, 14).Radius(999).Background(white.Alpha(0.14)).FocusRing(false)
		b.Children(func() { ui.Text(c, T("Open")).FontSize(12.5).FontWeight(600) })
		if b.Clicked() {
			a.showMain()
		}
	})
}

// syncWindows 在任一窗口播放变化后同步重绘两个窗口。
func (a *app) syncWindows() {
	pl := a.pl
	var id string
	if tr := pl.Current(); tr != nil {
		id = tr.Source + "\x00" + tr.ID
	}
	sig := playerSig{id, pl.Playing(), pl.Loading(), pl.Shuffle(), pl.Repeat(), a.volume, a.nowPlaying, pl.Err()}
	if sig != a.sig {
		a.sig = sig
		a.redraw()
		if sig.playing && !sig.loading && a.notch != nil {
			a.notch.greet()
		}
	}
}

type playerSig struct {
	track      string
	playing    bool
	loading    bool
	shuffle    bool
	repeat     player.RepeatMode
	volume     float64
	nowPlaying bool
	err        string
}
