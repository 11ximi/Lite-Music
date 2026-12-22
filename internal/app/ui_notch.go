package app

import (
	"runtime"
	"time"

	"github.com/egoist/mygo"
	"github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"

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

	rev *ui.Signal[uint64]
}

func (n *notch) ensureRev() *ui.Signal[uint64] {
	if n.rev == nil {
		n.rev = ui.NewSignal(uint64(0))
	}
	return n.rev
}

func (n *notch) watchRev() uint64 {
	return n.ensureRev().Get()
}

func (n *notch) changed() {
	r := n.ensureRev()
	r.Set(r.Peek() + 1)
	if n.win != nil {
		n.win.Invalidate()
	}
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
	n.changed()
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
		n.changed()
		return // 如测试中
	}
	if on == n.win.IsVisible() {
		n.changed()
		n.watch()
		return
	}
	if on {
		n.win.ShowInactive()
		pinToTop(n.win.NativeHandle(), float64(n.winW), float64(n.winH))
		n.watch()
		n.poll()
		n.changed()
		return
	}
	n.open, n.hello = false, false
	n.changed()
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
	n.a.saveSettings()
	n.hello = true
	n.changed()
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
	n.changed()
	if n.a.settings.Notch {
		return
	}
	n.open = false
	n.passing = true
	n.changed()
	if n.win == nil {
		return
	}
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
	n.a.saveSettings()
	n.a.modelChanged()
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
		if changed {
			n.changed()
		}
		return // 如测试中
	}
	if pass != n.passing {
		n.passing = pass
		n.win.SetIgnoreMouseEvents(pass)
	}
	if changed {
		n.changed()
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

func (n *notch) view() {
	c := ui.Current()
	a := n.a
	c.Root().Style(style.Background(style.Transparent))

	openSpring := ui.Animation{Spring: ui.SpringOptions{Duration: 520 * time.Millisecond, Bounce: 0.28}}
	closeSpring := ui.Animation{Spring: ui.SpringOptions{Duration: 520 * time.Millisecond, Bounce: 0.12}}
	initW, initH := n.target()
	wAnim := ui.NewAnimated(initW, closeSpring)
	hAnim := ui.NewAnimated(initH, closeSpring)
	openAnim := ui.NewAnimated(b2f(n.open), closeSpring)
	helloAnim := ui.NewAnimated(b2f(n.hello), closeSpring)

	type notchTarget struct {
		w, h  float32
		open  bool
		hello bool
		rev   uint64
		model uint64
		play  uint64
	}
	ui.Watch(func() notchTarget {
		rev := n.watchRev()
		model := a.watchModel()
		play := a.watchPlay()
		tw, th := n.target()
		return notchTarget{w: tw, h: th, open: n.open, hello: n.hello, rev: rev, model: model, play: play}
	}, func(next, _ notchTarget) {
		sp := closeSpring
		if next.open {
			sp = openSpring
		}
		if wAnim.Target() != next.w {
			wAnim.Animate(next.w, sp)
		}
		if hAnim.Target() != next.h {
			hAnim.Animate(next.h, sp)
		}
		if opened := b2f(next.open); openAnim.Target() != opened {
			openAnim.Animate(opened, sp)
		}
		if hello := b2f(next.hello); helloAnim.Target() != hello {
			helloAnim.Animate(hello, sp)
		}
		a.syncWindows()
	})

	cx := n.winW / 2
	var stage ui.Element
	stage = ui.Box().Ref(&stage).Style(style.Width(style.Fill), style.Height(style.Fill)).Draw(func(p *ui.Painter, r ui.Rect) {
		// 弹簧可能越界，尺寸不能小于零。
		w := max(0, wAnim.Peek())
		h := max(0, hAnim.Peek())
		if w < 1 || h < 1 {
			return
		}
		open := openAnim.Peek()
		foot := 10 + 18*open
		flare := 6 + 8*open
		path := shape(r.X+cx, w, h, flare, foot)
		if open > 0.05 {
			p.Shadow(ui.Rect{X: r.X + cx - w/2, Y: r.Y + h - 40, W: w, H: 40}, foot, 0, 14, 30, -6, style.RGBA(0, 0, 0, 0.45*open))
		}
		p.FillPath(path, style.RGB(0, 0, 0))
	})
	ui.Effect(func() {
		wAnim.Get()
		hAnim.Get()
		openAnim.Get()
		stage.Repaint()
	})

	stage.Children(func() {
		body := ui.Box().Style(
			style.Position(style.Absolute), style.Top(0),
			style.Left(func() style.Length { return style.Px(cx - max(0, wAnim.Get())/2) }),
			style.Width(func() style.Length { return style.Px(max(0, wAnim.Get())) }),
			style.Height(func() style.Length { return style.Px(max(0, hAnim.Get())) }),
			style.Overflow(style.Clip), style.TextColor(white),
			style.Dynamic(func() style.Attr {
				foot := 10 + 18*openAnim.Get()
				return style.Radius(0, 0, foot, foot)
			}),
		)
		body.Children(func() {
			ui.DynamicOn(func() bool {
				a.watchPlay()
				a.watchModel()
				return a.pl.Current() != nil
			}, func(hasTrack bool) {
				if !hasTrack {
					ui.Show(func() bool { return openAnim.Get() >= 0.02 }, func() {
						n.idle(openAnim, wAnim)
					})
					return
				}
				ui.Show(func() bool {
					a.watchModel()
					return (a.settings.NotchActivity || !a.settings.Notch) && (1-openAnim.Get()) >= 0.02
				}, func() {
					n.compact(openAnim)
				})
				ui.Show(func() bool {
					return helloAnim.Get()*(1-openAnim.Get()) >= 0.02
				}, func() {
					n.helloRow(helloAnim, openAnim, wAnim)
				})
				ui.Show(func() bool {
					return openAnim.Get() > 0.02
				}, func() {
					n.expanded(openAnim, wAnim)
				})
			})
		})
	})
}

// notchArtFade 在封面加载完成后淡入，首次显示前已就绪则直接显示。
func notchArtFade(getBmp func() *ui.Bitmap) *ui.Animated {
	return ui.AnimateTo(func() float32 {
		if getBmp() != nil {
			return 1
		}
		return 0
	}, artFade)
}

func (n *notch) compact(openAnim *ui.Animated) {
	a := n.a
	getBmp := func() *ui.Bitmap {
		a.watchPlay()
		a.watchModel()
		tr := a.pl.Current()
		if tr == nil {
			return nil
		}
		return bitmap(a.art.get(sized(tr.Album.ImageURL, 96), false))
	}
	in := notchArtFade(getBmp)
	ui.Row().Style(
		style.Position(style.Absolute), style.Top(0), style.Left(0), style.Right(0),
		style.Height(func() style.Length { n.watchRev(); return style.Px(n.h0) }),
		style.Padding(0, 7, 0, 7), style.Align(style.Center),
		ui.LiveOpacity(func() float32 { return max(0, min(1, 1-openAnim.Get())) }),
	).Children(func() {
		cov := ui.Box().Style(
			style.Dynamic(func() style.Attr {
				n.watchRev()
				sz := max(0, n.h0-12)
				attrs := []style.Attr{style.Width(sz), style.Height(sz), style.Radius(sz * 0.28)}
				if in.Get() < 1 {
					attrs = append(attrs, style.Background(white.Alpha(0.12)))
				}
				return style.Of(attrs...)
			}),
		)
		cov.Children(func() {
			ui.DynamicOn(getBmp, func(bmp *ui.Bitmap) {
				if bmp == nil {
					return
				}
				ui.Image(bmp).Fit(ui.Cover).Style(
					style.Position(style.Absolute), style.Top(0), style.Left(0), style.Right(0), style.Bottom(0),
					style.Radius(func() float32 { n.watchRev(); return max(0, n.h0-12) * 0.28 }),
					ui.LiveOpacity(in),
				)
			})
		})
		ui.Spacer()
		n.levels(16, max(0, n.h0-12)*0.7, 4)
	})
}

func (n *notch) levels(w, h float32, count int) {
	a := n.a
	color := style.RGB(255, 255, 255)
	var el ui.Element
	el = ui.Box().Ref(&el).Style(style.Width(w), style.Height(h)).Draw(func(p *ui.Painter, r ui.Rect) {
		lv, live := a.pl.Levels()
		n.bars.step(p.Now(), lv, live)
		drawBars(p, r, &n.bars, count, color, 2.5)
		if live || n.bars.group(0, player.Bands) > 0.01 {
			p.AnimationFrame()
		}
	})
	ui.Effect(func() {
		a.watchPlay()
		a.watchModel()
		nextColor := style.RGB(255, 255, 255)
		if tr := a.pl.Current(); tr != nil {
			if art := a.art.get(sized(tr.Album.ImageURL, 96), false); art != nil && !art.failed {
				nextColor = art.tint.Mix(white, 0.35)
			}
		}
		color = nextColor
		el.Repaint()
	})
}

func (n *notch) expanded(openAnim, wAnim *ui.Animated) {
	c := ui.Current()
	a := n.a
	pl := a.pl
	timeTick := ui.NewSignal(uint64(0))
	var cancelTick func()
	ui.OnCleanup(func() {
		if cancelTick != nil {
			cancelTick()
			cancelTick = nil
		}
	})
	ui.Effect(func() {
		a.watchPlay()
		timeTick.Get()
		if cancelTick != nil {
			cancelTick()
			cancelTick = nil
		}
		if !pl.Playing() || !pl.Ready() {
			return
		}
		pos := pl.Position()
		cancelTick = c.After(time.Second-pos%time.Second+10*time.Millisecond, func() {
			timeTick.Set(timeTick.Peek() + 1)
		})
	})

	getBmp := func() *ui.Bitmap {
		a.watchPlay()
		a.watchModel()
		tr := pl.Current()
		if tr == nil {
			return nil
		}
		return bitmap(a.art.get(sized(tr.Album.ImageURL, 200), false))
	}
	in := notchArtFade(getBmp)

	col := ui.Column().Style(
		style.Position(style.Absolute),
		style.Top(func() style.Length { n.watchRev(); return style.Px(n.h0 + 6) }),
		style.Left(func() style.Length { return style.Px((max(0, wAnim.Get()) - notchOpenW) / 2) }),
		style.Width(notchOpenW), style.Padding(8, 22, 16, 22), style.Gap(12),
		ui.LiveOpacity(func() float32 { return max(0, min(1, openAnim.Get()*1.4-0.4)) }),
		ui.LivePose(func() style.Transform { return style.Transform{Y: (1 - openAnim.Get()) * -10} }),
	)
	col.Children(func() {
		ui.Row().Style(style.Gap(14), style.Align(style.Center)).Children(func() {
			cov := ui.ButtonBase().Key("cover").Style(
				style.Width(60), style.Height(60), style.Radius(12),
				ui.Animate(&ui.Transition{Animation: ui.Snappy, Pose: true}),
				style.Hover(style.Scale(1.05)),
				style.Dynamic(func() style.Attr {
					if in.Get() < 1 {
						return style.Background(white.Alpha(0.12))
					}
					return style.Attr{}
				}),
			).FocusRing(false).Label(T("Open Now Playing"))
			cov.Children(func() {
				ui.DynamicOn(getBmp, func(bmp *ui.Bitmap) {
					if bmp == nil {
						return
					}
					ui.Image(bmp).Fit(ui.Cover).Style(
						style.Position(style.Absolute), style.Top(0), style.Left(0), style.Right(0), style.Bottom(0),
						style.Radius(12), ui.LiveOpacity(in),
					)
				})
			})
			cov.OnClick(func() {
				a.nowPlaying = true
				a.modelChanged()
				a.showMain()
				if a.win != nil {
					a.win.Invalidate()
				}
			})
			ui.Column().Style(style.Grow(1), style.MinWidth(0), style.Gap(4)).Children(func() {
				ui.Text(func() string {
					a.watchPlay()
					if tr := pl.Current(); tr != nil {
						return tr.Name
					}
					return ""
				}).Style(style.FontSize(15), style.FontWeight(700), style.SingleLine(true))
				type subtitleKey struct {
					trackID string
					loading bool
					model   uint64
				}
				ui.DynamicOn(func() subtitleKey {
					a.watchPlay()
					model := a.watchModel()
					var id string
					if tr := pl.Current(); tr != nil {
						id = tr.Source + "\x00" + tr.ID
					}
					return subtitleKey{trackID: id, loading: pl.Loading(), model: model}
				}, func(k subtitleKey) {
					if k.loading {
						ui.Text(T("Buffering…")).Style(style.FontSize(12.5), style.TextColor(white.Alpha(0.55)), style.SingleLine(true))
						return
					}
					if tr := pl.Current(); tr != nil {
						a.artistLinks(tr, white.Alpha(0.55), white).Style(style.FontSize(12.5), style.SingleLine(true))
					}
				})
			})
			type likeKey struct {
				trackID string
				model   uint64
			}
			ui.DynamicOn(func() likeKey {
				a.watchPlay()
				model := a.watchModel()
				var id string
				if tr := pl.Current(); tr != nil {
					id = tr.Source + "\x00" + tr.ID
				}
				return likeKey{trackID: id, model: model}
			}, func(likeKey) {
				if tr := pl.Current(); tr != nil {
					a.likeButton(tr, 17, white.Alpha(0.6))
				}
			})
			n.levels(26, 22, 5)
		})
		ui.Row().Style(style.Gap(10), style.Align(style.Center)).Children(func() {
			ui.Text(func() string {
				a.watchPlay()
				timeTick.Get()
				return clock(pl.Position())
			}).Style(style.FontSize(10.5), style.FontFeatures("tnum"), style.TextColor(white.Alpha(0.5)), style.Width(30))
			a.scrubber(&n.scrub, white.Alpha(0.18), white.Alpha(0.9), 14, style.Color{}).Style(style.Grow(1))
			ui.Text(func() string {
				a.watchPlay()
				timeTick.Get()
				return "-" + clock(pl.Duration()-pl.Position())
			}).Style(style.FontSize(10.5), style.FontFeatures("tnum"), style.TextColor(white.Alpha(0.5)), style.Width(34), style.TextAlign(style.End))
		})
		ui.Box().Style(style.Margin(-6, 0, 0, 0)).Children(func() {
			type transportKey struct {
				model uint64
				play  uint64
			}
			ui.DynamicOn(func() transportKey {
				return transportKey{model: a.watchModel(), play: a.watchPlay()}
			}, func(transportKey) {
				a.transport(white, white.Alpha(0.4), a.pal.accent, 20)
			})
		})
	})
}

func (n *notch) helloRow(helloAnim, openAnim, wAnim *ui.Animated) {
	a := n.a
	shownFn := func() float32 { return helloAnim.Get() * (1 - openAnim.Get()) }
	row := ui.Row().Style(
		style.Position(style.Absolute),
		style.Top(func() style.Length { n.watchRev(); return style.Px(n.h0 + 2) }),
		style.Left(func() style.Length { return style.Px((max(0, wAnim.Get()) - notchHelloW) / 2) }),
		style.Width(notchHelloW), style.Padding(6, 14, 14, 20), style.Gap(12), style.Align(style.Center),
		ui.LiveOpacity(func() float32 { return max(0, min(1, shownFn()*1.4-0.4)) }),
		ui.LivePose(func() style.Transform { return style.Transform{Y: (1 - shownFn()) * -8} }),
	)
	row.Children(func() {
		ui.Column().Style(style.Grow(1), style.MinWidth(0), style.Gap(2)).Children(func() {
			ui.Text(func() string {
				n.watchRev()
				a.watchModel()
				if !n.real {
					return T("Control playback from the top of the screen")
				}
				return T("Control playback from the notch")
			}).Style(style.FontSize(13.5), style.FontWeight(700), style.SingleLine(true))
			ui.Text(func() string {
				n.watchRev()
				a.watchModel()
				if !n.real {
					return T("Move the pointer to the top center to pause or skip")
				}
				return T("Rest the pointer here to pause or skip")
			}).Style(style.FontSize(11.5), style.TextColor(white.Alpha(0.55)), style.SingleLine(true))
		})
		b := ui.ButtonBase().Key("keep").Style(
			style.Padding(6, 14), style.Radius(999),
			style.Background(func() style.Color { a.watchModel(); return a.pal.accent }),
		).FocusRing(false).Label(T("Turn On the Notch Player"))
		b.Children(func() { ui.Text(T("Turn On")).Style(style.FontSize(12.5), style.FontWeight(600)) })
		b.OnClick(func() {
			n.keep()
		})
	})
}

// idle 在无歌曲时提供打开应用的入口。
func (n *notch) idle(openAnim, wAnim *ui.Animated) {
	a := n.a
	ui.Row().Style(
		style.Position(style.Absolute),
		style.Top(func() style.Length { n.watchRev(); return style.Px(n.h0 + 4) }),
		style.Left(func() style.Length { return style.Px((max(0, wAnim.Get()) - notchIdleW) / 2) }),
		style.Width(notchIdleW), style.Padding(10, 20, 14, 20), style.Gap(12), style.Align(style.Center),
		ui.LiveOpacity(func() float32 { return max(0, min(1, openAnim.Get()*1.4-0.4)) }),
	).Children(func() {
		ui.Box().Style(
			style.Width(36), style.Height(36), style.Radius(10),
			style.Background(func() style.Color { a.watchModel(); return a.pal.accent }),
			style.Align(style.Center), style.Justify(style.Center),
		).Children(func() {
			ui.Icon(iconNote).Style(style.Width(18), style.Height(18), style.TextColor(white))
		})
		ui.Column().Style(style.Grow(1), style.Gap(2)).Children(func() {
			ui.Text(mygo.App.Name()).Style(style.FontSize(14), style.FontWeight(700))
			ui.Text(T("Not Playing")).Style(style.FontSize(12), style.TextColor(white.Alpha(0.5)))
		})
		b := ui.ButtonBase().Key("open").Style(style.Padding(6, 14), style.Radius(999), style.Background(white.Alpha(0.14))).FocusRing(false)
		b.Children(func() { ui.Text(T("Open")).Style(style.FontSize(12.5), style.FontWeight(600)) })
		b.OnClick(func() {
			a.showMain()
		})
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
