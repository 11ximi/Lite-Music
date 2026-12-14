package app

import (
	"fmt"
	"runtime"
	"strings"
	"time"

	"github.com/egoist/mygo"
	"github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"

	"github.com/YisuCoder/Lite-Music/internal/music"
	"rsc.io/qr"
)

// mygoOpenFolders 通过原生对话框选择音乐文件夹。
func mygoOpenFolders(a *app) ([]string, error) {
	return mygo.Dialog.Open(mygo.OpenDialogOptions{
		Title:             T("Add a Music Folder"),
		ButtonLabel:       T("Add"),
		Directory:         true,
		Multiple:          true,
		CreateDirectories: false,
	})
}

// signInDialog 记录登录状态；音源可通过浏览器等方式登录，可能耗时数分钟。
type signInDialog struct {
	open       bool
	inSettings bool // 登录框留在发起登录的设置窗口，避免依赖系统将主窗口前置。
	lib        *library
	waiting    bool
	gen        int // 已发起的登录数，用于识别最后一次
	err        string
	prompt     music.SignInPrompt // 音源要求显示的内容
	qr         *qr.Code           // 已编码的登录二维码

	// asked 使用视图时钟记录请求起点，last 保留上次错误；signInSettle 内沿用原内容，
	// 避免立即失败的重试闪现等待提示，并因单行等待与多行错误切换而跳动。
	asked time.Time
	last  string
}

const signInSettle = 250 * time.Millisecond

func (a *app) loadAccount(lib *library) {
	if !lib.can("account") || lib.accountBusy {
		return
	}
	lib.accountBusy = true
	go func() {
		acc, err := lib.src.Account()
		a.post(func() {
			lib.accountBusy = false
			first := !lib.accountAsked
			lib.accountAsked = true
			if err != nil {
				a.problem(lib, err, T("Couldn't reach this source"))
				return
			}
			was := lib.account
			lib.account = acc
			switch {
			case first && was == nil && acc != nil && lib.homeErr == "" && !lib.needsSignIn:
				// 启动内容已属于当前账号，不必重载；账号确认前查询的喜欢状态已被丢弃，需重查。
				lib.liked = nil
			case (was == nil) != (acc == nil) || was != nil && acc != nil && was.ID != acc.ID:
				a.afterAccount(lib)
			}
		})
	}()
}

// afterAccount 刷新账号相关内容。
func (a *app) afterAccount(lib *library) {
	lib.accountAsked = true
	lib.forget()
	lib.needsSignIn, lib.askedSignIn = false, false
	a.loadMine(lib)
	a.loadHome(lib)
	if a.route.src == lib.id {
		a.reload(a.route)
	}
	a.bumpLib()
}

// promptSignIn 在发起操作的窗口提示登录，不支持账号的音源不处理。
func (a *app) promptSignIn(lib *library) {
	a.promptSignInAt(lib, false)
}

// promptSettingsSignIn 让设置页发起的登录在原窗口内继续。
func (a *app) promptSettingsSignIn(lib *library) {
	a.promptSignInAt(lib, true)
}

func (a *app) promptSignInAt(lib *library, inSettings bool) {
	if !lib.can("signIn") {
		a.showToast(Tf("%s isn't available right now", lib.name()), true)
		return
	}
	if !inSettings {
		a.showMain()
	}
	a.signIn = signInDialog{open: true, inSettings: inSettings, lib: lib, gen: a.signIn.gen + 1}
	a.redraw()
}

// startSignIn 在后台等待音源登录，关闭对话框后成功的结果仍然生效。
func (a *app) startSignIn() {
	d := &a.signIn
	lib := d.lib
	if lib == nil || d.waiting {
		return
	}
	d.waiting, d.err, d.last = true, "", d.err
	d.prompt, d.qr = music.SignInPrompt{}, nil
	d.asked = time.Time{}
	a.bumpDialog()
	gen := d.gen
	if a.signInOver != nil {
		owner := a.win
		if d.inSettings {
			owner = a.settingsWin
		}
		a.signInOver.Store(owner)
	}
	if p, ok := lib.src.(music.Prompter); ok {
		p.OnSignInPrompt(func(prompt music.SignInPrompt) {
			a.post(func() {
				if a.signIn.gen == gen {
					a.signInPrompted(prompt)
				}
			})
		})
	}
	go func() {
		acc, err := lib.src.SignIn()
		a.post(func() {
			current := a.signIn.gen == gen
			if current {
				a.signIn.waiting = false
			}
			if err != nil {
				log := err.Error()
				if current {
					a.signIn.err = log
				}
				return
			}
			if current {
				a.signIn.open = false
			}
			lib.account = acc
			a.afterAccount(lib)
			// 从设置登录其他音源后切换过去；若完成前关闭对话框，则不改变当前页面。
			if current && a.library != lib {
				a.switchSource(lib.id)
			}
		})
	}()
}

// signInPrompted 显示音源提示；二维码编码失败时保留文字，供用户使用其他方式登录。
func (a *app) signInPrompted(prompt music.SignInPrompt) {
	d := &a.signIn
	d.prompt, d.qr = prompt, nil
	if prompt.QR != "" {
		code, err := qr.Encode(prompt.QR, qr.M)
		if err != nil {
			d.err = err.Error()
			return
		}
		d.qr = code
	}
}

func (a *app) signOut(lib *library) {
	lib.account = nil
	a.afterAccount(lib)
	go func() {
		if err := lib.src.SignOut(); err != nil {
			a.post(func() { a.actionFailed(lib, err, T("Couldn't sign out")) })
		}
	}()
}

// signInDialog 显示正在登录的音源及等待状态。
func (a *app) signInDialog(p palette) {
	a.ensureSignals()
	c := ui.Current()
	d := &a.signIn
	openSig := ui.NewSignal(d.open)
	tick := ui.NewSignal[uint64](0)
	ui.Watch(func() uint64 {
		return a.sigUI.dialogRev.Get() + a.sigUI.rev.Get()
	}, func(_, _ uint64) {
		if openSig.Peek() != d.open {
			openSig.Set(d.open)
		}
	})
	ui.Watch(openSig.Get, func(v, _ bool) {
		if d.open != v {
			d.open = v
			a.bumpDialog()
		}
	})
	ui.DialogBase(openSig, func(backdrop, panel ui.Element) {
		dl := dialogColors(p)
		backdrop.Style(
			style.Background(dl.scrim),
			style.Enter(style.Opacity(0)),
			style.Exit(style.Opacity(0)),
			ui.Animate(&ui.Transition{Animation: ui.Snappy, Opacity: true}),
		)
		// 内容高度变化立即跟随；此前弹簧动画会让错误文字持续半秒在亚像素位置移动。
		panel.Key("sign-in").Style(
			style.Width(360), style.Padding(24), style.Radius(18), style.Gap(10),
			style.Background(dl.bg), style.BorderWidth(1), style.BorderColor(dl.border),
			style.Shadow(dl.shadow),
			style.Enter(style.Opacity(0), style.Scale(0.95)),
			style.Exit(style.Opacity(0), style.Scale(0.97)),
			ui.Animate(&ui.Transition{Animation: ui.Snappy, Colors: true, Opacity: true, Pose: true}),
		)
		computeState := func() (waiting bool, title, text string, qrCode *qr.Code) {
			a.sigUI.dialogRev.Get()
			a.sigUI.rev.Get()
			tick.Get()
			name := ""
			if d.lib != nil {
				name = d.lib.name()
			}
			title = Tf("Sign in to %s", name)
			waiting = d.waiting
			if waiting && d.prompt.Text == "" && d.qr == nil {
				if d.asked.IsZero() {
					d.asked = c.Now()
				}
				if left := signInSettle - c.Now().Sub(d.asked); left > 0 {
					waiting = false
					cancel := c.After(left, func() {
						tick.Set(tick.Peek() + 1)
					})
					ui.OnCleanup(cancel)
				}
			}
			text = T("Use your music service's app to scan the sign-in QR code.")
			switch {
			case d.err != "":
				text = d.err
			case waiting && d.prompt.Text != "":
				text = d.prompt.Text
			case waiting && d.lib != nil && a.signInPages[d.lib.id] != nil:
				text = T("Continue in the window that opened.")
			case waiting:
				text = T("Waiting for you to finish signing in…")
			case d.last != "":
				text = d.last
			}
			if d.qr != nil && waiting && d.err == "" {
				qrCode = d.qr
			}
			return
		}
		ui.Text(func() string {
			_, title, _, _ := computeState()
			return title
		}).Style(style.FontSize(17), style.FontWeight(700))
		ui.Text(func() string {
			_, _, text, _ := computeState()
			return text
		}).Style(style.FontSize(13), style.TextColor(p.muted), style.LineHeight(1.45))
		ui.Show(func() bool {
			_, _, _, code := computeState()
			return code != nil
		}, func() {
			// 无论主题都使用白底，便于相机识别。
			ui.Row().Style(style.Justify(style.Center), style.Margin(6, 0, 2, 0)).Children(func() {
				ui.Box().Style(style.Width(208), style.Height(208), style.Radius(12), style.Background(style.Hex("#ffffff"))).
					Draw(func(pt *ui.Painter, r ui.Rect) {
						if d.qr != nil {
							drawQR(pt, r, d.qr, 14)
						}
					})
			})
		})
		ui.Row().Style(style.Gap(10), style.Justify(style.End), style.Margin(8, 0, 0, 0)).Children(func() {
			pillButton(nil, T("Cancel"), dl.cancelBg, p.text).Key("cancel").OnClick(func() {
				d.open = false
				openSig.Set(false)
				// 主动结束登录时也关闭网页；仅收起对话框时保留网页以完成登录。
				if d.lib != nil {
					a.closeSignInPage(d.lib.id)
				}
				a.bumpDialog()
			})
			ui.Show(func() bool {
				waiting, _, _, _ := computeState()
				return !waiting
			}, func() {
				pillButton(nil, T("Sign In"), p.accent, p.onAccent).Key("sign-in").OnClick(func() {
					a.startSignIn()
				})
			})
		})
	})
}

// drawQR 在 r 内绘制清晰方格，并保留 pad 大小的静区。
func drawQR(p *ui.Painter, r ui.Rect, code *qr.Code, pad float32) {
	n := code.Size
	cell := (min(r.W, r.H) - 2*pad) / float32(n)
	x0 := r.X + (r.W-cell*float32(n))/2
	y0 := r.Y + (r.H-cell*float32(n))/2
	ink := style.Hex("#141416")
	for y := range n {
		for x := range n {
			if code.Black(x, y) {
				// 略微扩大方格，避免相邻格间出现缝隙。
				p.Fill(ui.Rect{X: x0 + float32(x)*cell, Y: y0 + float32(y)*cell, W: cell + 0.3, H: cell + 0.3}, ink, 0)
			}
		}
	}
}

// accountRow 在侧栏底部显示账号菜单、登录入口或设置入口。
func (a *app) accountRow() {
	a.ensureSignals()
	ui.Dynamic(func() {
		a.sigUI.libRev.Get()
		a.sigUI.settingsRev.Get()
		a.sigUI.rev.Get()
		p := a.pal
		lib := a.library
		// 账号未确认时保持行高，避免向可能已登录的用户显示登录入口。
		if lib.account == nil && lib.accountUnknown() {
			s := a.pageShimmer()
			ui.Row().Key("account-unknown").Style(style.Height(40), style.Padding(0, 8, 0, 8), style.Gap(10), style.Align(style.Center)).Children(func() {
				s.bone(13).Style(style.Width(26), style.Height(26))
				s.text(13, 1.3).Style(style.Width(96))
			})
			return
		}
		if lib.account == nil {
			a.accountOpen = false
			b := ui.ButtonBase().Key("account").Style(
				style.Height(40), style.Padding(0, 8, 0, 8), style.Gap(10), style.Radius(10),
				style.Align(style.Center), style.Justify(style.Start),
				style.Hover(style.Background(p.hover)),
			).FocusRing(false)
			if lib.can("signIn") {
				label := Tf("Sign in to %s", lib.name())
				b.Label(label).Children(func() {
					ui.Box().Style(style.Width(26), style.Height(26), style.Radius(13), style.Background(p.press), style.Align(style.Center), style.Justify(style.Center)).Children(func() {
						ui.Icon(iconUser).Style(style.Width(14), style.Height(14), style.TextColor(p.muted))
					})
					ui.Text(label).Style(style.FontSize(13), style.FontWeight(500), style.TextColor(p.muted), style.SingleLine(true), style.Shrink(1), style.MinWidth(0))
				})
				b.OnClick(func() {
					a.promptSignIn(lib)
				})
				return
			}
			b.Label(T("Settings")).Children(func() {
				ui.Box().Style(style.Width(26), style.Height(26), style.Align(style.Center), style.Justify(style.Center)).Children(func() {
					ui.Icon(iconSettings).Style(style.Width(15), style.Height(15), style.TextColor(p.muted))
				})
				ui.Text(T("Settings")).Style(style.FontSize(13), style.FontWeight(500), style.TextColor(p.muted))
			})
			b.OnClick(func() {
				a.openSettings()
			})
			return
		}
		acc := lib.account
		openSig := ui.NewSignal(a.accountOpen)
		ui.Effect(func() {
			a.accountOpen = openSig.Get()
		})
		footerBg := style.RGBA(255, 255, 255, 0.038)
		chipBg := style.RGBA(255, 255, 255, 0.045)
		if !p.dark {
			footerBg = style.RGBA(28, 27, 25, 0.035)
			chipBg = style.RGBA(255, 255, 255, 0.48)
		}
		ui.Row().Style(
			style.Gap(4), style.Align(style.Center), style.Radius(12), style.Padding(4, 5),
			style.Background(footerBg), style.BorderWidth(1), style.BorderColor(p.hairline),
		).Children(func() {
			b := ui.ButtonBase().Key("account").Style(
				style.Grow(1), style.MinWidth(0),
				style.Height(36), style.Padding(0, 3), style.Gap(7), style.Radius(8),
				style.Align(style.Center), style.Justify(style.Start),
				style.Hover(style.Background(p.hover)),
				style.Dynamic(func() style.Attr {
					if openSig.Get() {
						return style.Background(p.hover)
					}
					return style.Of()
				}),
			).FocusRing(false)
			b.Label(acc.Name).Expanded(openSig).Children(func() {
				a.avatar(acc.ImageURL, 26, p.press, acc.Name)
				ui.Text(acc.Name).Style(style.FontSize(13), style.FontWeight(600), style.TextColor(p.text), style.SingleLine(true), style.Grow(1), style.Shrink(1), style.MinWidth(0))
				ui.Icon(iconUpDown).Style(style.Width(13), style.Height(13), style.TextColor(p.faint))
			})
			b.OnClick(func() {
				next := !openSig.Peek()
				a.accountOpen = next
				openSig.Set(next)
			})
			a.accountMenu(b, openSig)
			iconButton(iconSettings, 15, p.muted, T("Settings")).Key("sidebar-settings").
				Style(style.Width(28), style.Height(28), style.Radius(8), style.NoShrink(true),
					style.Background(chipBg), style.BorderWidth(1), style.BorderColor(p.hairline),
					style.Hover(style.Background(p.hover), style.TextColor(p.text))).
				Tooltip(T("Settings")).
				OnClick(func() { a.openSettings() })
		})
	})
}

// accountMenu 从账号行向上展开，保留快捷键所需的最小宽度，提供设置和退出登录。
func (a *app) accountMenu(row ui.Element, openSig *ui.Signal[bool]) {
	pop := popoverColors(a.pal.dark)
	ui.PopoverBase(row, openSig, func(panel ui.Element) {
		panel.Key("account-menu").Style(
			style.MinWidth(180), style.Padding(5), style.Gap(1), style.Radius(12),
			style.Background(pop.fill), style.BorderWidth(0.5), style.BorderColor(pop.edge),
			style.Shadow(style.BoxShadow{X: 0, Y: 8, Blur: 24, Spread: -4, Color: style.RGBA(0, 0, 0, 0.2)}),
		).Role(ui.RoleMenu).FocusGroup(ui.Vertical).Label(T("Account"))
		shortcut := "Ctrl+,"
		if runtime.GOOS == "darwin" {
			shortcut = "⌘,"
		}
		settings := a.menuItem(iconSettings, T("Settings…"), shortcut).AutoFocus()
		settings.OnClick(func() {
			a.accountOpen = false
			openSig.Set(false)
			a.openSettings()
		})
		ui.Box().Style(style.Height(0.5), style.Margin(4, 8), style.Background(pop.edge))
		a.menuItem(iconSignOut, T("Sign Out"), "").OnClick(func() {
			a.accountOpen = false
			openSig.Set(false)
			a.signOut(a.library)
		})
	}, ui.Placement{Side: ui.SideTop, Align: style.Start, Offset: 6})
}

func (a *app) menuItem(icon *ui.SVG, label, shortcut string) ui.Element {
	p := a.pal
	b := ui.ButtonBase().Key(label).Role(ui.RoleMenuItem).Label(label).Style(
		style.Height(30), style.Padding(0, 8, 0, 8), style.Gap(9), style.Radius(7),
		style.Align(style.Center), style.Justify(style.Start),
		style.Hover(style.Background(p.press)),
		style.FocusVisible(style.Background(p.press)),
	).FocusRing(false)
	b.Children(func() {
		ui.Icon(icon).Style(style.Width(15), style.Height(15), style.TextColor(p.muted))
		ui.Text(label).Style(style.FontSize(13), style.Grow(1))
		if shortcut != "" {
			ui.Text(shortcut).Style(style.FontSize(12), style.TextColor(p.faint))
		}
	})
	return b
}

// avatar 显示圆形头像；无图片的账号使用强调色首字母，加载期间保留占位。
func (a *app) avatar(url string, size float32, empty style.Color, name ...string) {
	a.ensureSignals()
	if url == "" && len(name) > 0 {
		initial := ""
		for _, r := range strings.TrimSpace(name[0]) {
			initial = strings.ToUpper(string(r))
			break
		}
		p := a.pal
		ui.Box().Style(
			style.Width(size), style.Height(size), style.Radius(size/2), style.NoShrink(true),
			style.Align(style.Center), style.Justify(style.Center),
			style.Background(p.accent.Alpha(0.85)),
			style.BorderWidth(1), style.BorderColor(style.RGBA(255, 255, 255, 0.2)),
			style.Shadow(style.BoxShadow{Y: 2, Blur: 6, Spread: -2, Color: p.accent.Alpha(0.3)}),
		).Children(func() {
			if initial == "" {
				ui.Icon(iconUser).Style(style.Width(14), style.Height(14), style.TextColor(style.Hex("#ffffff")))
			} else {
				ui.Text(initial).Style(style.FontSize(12), style.FontWeight(700), style.TextColor(style.Hex("#ffffff")))
			}
		})
		return
	}
	keyURL := sized(url, int(size*3))
	getBmp := func() *ui.Bitmap {
		a.sigUI.artRev.Get()
		return bitmap(a.art.get(keyURL, false))
	}
	in := artFadeIn(getBmp)
	box := ui.Box().Style(
		style.Width(size), style.Height(size), style.Radius(size/2), style.NoShrink(true),
		style.Dynamic(func() style.Attr {
			if in.Get() < 1 {
				return style.Background(empty)
			}
			return style.Of()
		}),
	)
	box.Children(func() { artImageReactive(getBmp, size/2, in) })
}

// myPlaylists 按折叠分区显示自建和收藏歌单，自建歌单提供创建、重命名和删除。
func (a *app) myPlaylists(title string, lists []music.Playlist, mine bool, collapsed *bool) {
	a.ensureSignals()
	canCreate := mine && a.can("createPlaylist")
	if len(lists) == 0 && !canCreate {
		return
	}
	p := a.pal
	chipBg := style.RGBA(255, 255, 255, 0.045)
	selectedBg := style.RGBA(255, 255, 255, 0.09)
	selectedRim := style.RGBA(255, 255, 255, 0.08)
	if !p.dark {
		chipBg = style.RGBA(255, 255, 255, 0.48)
		selectedBg = style.RGBA(28, 27, 25, 0.07)
		selectedRim = style.RGBA(28, 27, 25, 0.07)
	}
	collapsedSig := ui.NewSignal(*collapsed)
	ui.Row().Key(fmt.Sprint("lists-", mine)).Style(style.Align(style.Center), style.Gap(4), style.Margin(10, 2, 4, 2)).Children(func() {
		b := ui.ButtonBase().Key("toggle").Style(
			style.Grow(1), style.MinWidth(0), style.Height(26), style.Padding(0, 4), style.Gap(6), style.Radius(8),
			style.Align(style.Center), style.Justify(style.Start),
			style.Hover(style.Background(p.hover)),
		).Role(ui.RoleDisclosure).Label(title)
		b.OnClick(func() {
			next := !collapsedSig.Peek()
			*collapsed = next
			collapsedSig.Set(next)
		})
		b.Expanded(func() bool { return !collapsedSig.Get() })
		b.Children(func() {
			ui.Text(title).Style(style.FontSize(11), style.FontWeight(600), style.TextColor(p.muted), style.Grow(1), style.Shrink(1), style.MinWidth(0), style.SingleLine(true))
			ui.Box().Style(
				style.Height(16), style.Padding(0, 5), style.Radius(8), style.NoShrink(true),
				style.Align(style.Center), style.Justify(style.Center), style.Background(chipBg),
			).Children(func() {
				ui.Text(fmt.Sprint(len(lists))).Style(style.Font(monoFont), style.FontSize(10), style.FontWeight(600), style.TextColor(p.muted))
			})
			ui.Show(collapsedSig, func() {
				ui.Icon(iconForward).Style(style.Width(12), style.Height(12), style.TextColor(p.faint))
			}, func() {
				ui.Icon(iconDown).Style(style.Width(12), style.Height(12), style.TextColor(p.faint))
			})
		})
		if canCreate {
			iconButton(iconPlus, 12, p.muted, T("New Playlist")).Key("new-playlist").Style(
				style.Width(22), style.Height(22), style.Radius(11), style.NoShrink(true),
				style.Background(chipBg), style.BorderWidth(1), style.BorderColor(p.hairline),
				style.Hover(style.Background(p.hover), style.TextColor(p.text)),
			).OnClick(func() { a.newPlaylist(nil) })
		}
	})
	ui.Show(func() bool { return !collapsedSig.Get() }, func() {
		for i := range lists {
			pl := &lists[i]
			selectedFn := func() bool {
				r := a.sigUI.routeSig.Get()
				return r.page == pagePlaylist && r.id == pl.ID && !a.sigUI.nowPlayingSig.Get()
			}
			b := ui.ButtonBase().Key(pl.ID).Style(
				style.Height(36), style.Padding(0, 8, 0, 10), style.Gap(9), style.Radius(10),
				style.Align(style.Center), style.Justify(style.Start), style.BorderWidth(1),
				style.Dynamic(func() style.Attr {
					if selectedFn() {
						return style.Of(style.Background(selectedBg), style.BorderColor(selectedRim), style.TextColor(p.text), style.FontWeight(600),
							style.Hover(style.Background(selectedBg), style.TextColor(p.text)))
					}
					return style.Of(style.Background(style.Transparent), style.BorderColor(style.Transparent), style.TextColor(p.text.Alpha(0.84)), style.FontWeight(400),
						style.Hover(style.Background(p.hover), style.TextColor(p.text)))
				}),
			).FocusRing(false).Label(pl.Name)
			b.Children(func() {
				ui.Box().PassThrough(true).Style(
					style.Position(style.Absolute), style.Left(0), style.Top(10), style.Width(3), style.Height(16), style.Radius(2),
					style.Background(p.accent), style.Opacity(func() float32 {
						if selectedFn() {
							return 1
						}
						return 0
					}),
				)
				a.cover(pl.ImageURL, 80, 26, 7).Style(
					style.NoShrink(true), style.BorderWidth(1), style.BorderColor(style.RGBA(255, 255, 255, 0.12)),
				)
				ui.Text(pl.Name).Style(style.FontSize(13), style.SingleLine(true), style.Shrink(1), style.MinWidth(0))
			})
			if mine && !pl.Fixed {
				b.ContextMenu(func(m *ui.Menu) { a.playlistMenu(m, pl) })
			}
			b.OnClick(func() {
				a.open(route{page: pagePlaylist, id: pl.ID})
			})
		}
	})
}

// playlistMenu 按音源能力提供歌单操作。
func (a *app) playlistMenu(m *ui.Menu, pl *music.Playlist) {
	if a.can("renamePlaylist") {
		m.Item(T("Rename…")).OnClick(func() {
			a.startRename(pl)
		})
	}
	if a.can("deletePlaylist") {
		if a.can("renamePlaylist") {
			m.Separator()
		}
		m.Item(T("Delete Playlist…")).OnClick(func() {
			a.confirmDelete(pl)
		})
	}
}
