package app

import (
	"fmt"
	"runtime"
	"time"

	"github.com/egoist/mygo"
	"github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"

	"github.com/11ximi/lite-music/internal/music"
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
	generation := lib.contentGeneration
	go func() {
		acc, err := lib.src.Account()
		a.post(func() {
			if lib.contentGeneration != generation {
				return
			}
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
			a.prefetchLiked(lib)
		})
	}()
}

// afterAccount 刷新账号相关内容。
func (a *app) afterAccount(lib *library) {
	lib.accountAsked = true
	lib.forget()
	// 账号私有数据必须立即清空，不能在新账号请求失败时继续显示旧账号内容。
	lib.mine, lib.saved, lib.mineAt = nil, nil, time.Time{}
	lib.recent = nil
	lib.home, lib.homeErr = nil, ""
	lib.needsSignIn, lib.askedSignIn = false, false
	a.loadMine(lib)
	a.loadHome(lib)
	if a.route.src == lib.id {
		a.reload(a.route)
	}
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
	a.dialogsChanged()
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
	a.dialogsChanged()
	gen := d.gen
	lib.signInGeneration++
	loginGen := lib.signInGeneration
	contentGen := lib.contentGeneration
	if a.signInOver != nil {
		a.signInOver.Store(a.win)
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
			// 同一音源重新发起登录或账号状态被清理后，迟到的结果必须丢弃。
			if lib.signInGeneration != loginGen || lib.contentGeneration != contentGen {
				return
			}
			current := a.signIn.gen == gen
			if current {
				a.signIn.waiting = false
			}
			if err != nil {
				if current {
					a.signIn.err = err.Error()
				}
				return
			}
			if current {
				a.signIn.open = false
			}
			lib.account = acc
			a.afterAccount(lib)
			// 从设置登录其他音源后切换过去；若完成前关闭对话框或切换到别的对话框，则不改变当前页面。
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
	a.modelChanged()
	go func() {
		if err := lib.src.SignOut(); err != nil {
			a.post(func() { a.actionFailed(lib, err, T("Couldn't sign out")) })
		}
	}()
}

// closeSignInWindow 关闭音源登录网页；测试可替换以验证 Cancel 与 Esc 的差异。
var closeSignInWindow = func(a *app, id string) {
	a.closeSignInPage(id)
}

// signInDialog 显示正在登录的音源及等待状态。
func (a *app) signInDialog(p palette) {
	c := ui.Current()
	open := ui.NewSignal(a.signIn.open)
	ui.Watch(func() bool {
		a.watchDialogs()
		return a.signIn.open
	}, func(next, _ bool) {
		if open.Peek() != next {
			open.Set(next)
		}
	})
	ui.Watch(open.Get, func(next, prev bool) {
		if next != prev && a.signIn.open != next {
			a.signIn.open = next
			a.dialogsChanged()
		}
	})
	ui.DialogBase(open, func(backdrop, panel ui.Element) {
		backdrop.Style(style.Background(dialogScrim(p)))
		title := func() string {
			a.watchDialogs()
			name := ""
			if a.signIn.lib != nil {
				name = a.signIn.lib.name()
			}
			return Tf("Sign in to %s", name)
		}
		panel.Key("sign-in").Label(title)

		var settleCancel func()
		cancelSettle := func() {
			if settleCancel != nil {
				settleCancel()
				settleCancel = nil
			}
		}
		ui.OnCleanup(cancelSettle)

		effWaiting := func() bool {
			a.watchDialogs()
			d := &a.signIn
			if !d.waiting {
				return false
			}
			if d.prompt.Text != "" || d.qr != nil {
				return true
			}
			if d.asked.IsZero() {
				d.asked = c.Now()
			}
			if signInSettle-c.Now().Sub(d.asked) > 0 {
				return false
			}
			return true
		}

		ui.Effect(func() {
			a.watchDialogs()
			d := &a.signIn
			if d.waiting && d.prompt.Text == "" && d.qr == nil {
				if d.asked.IsZero() {
					d.asked = c.Now()
				}
				if left := signInSettle - c.Now().Sub(d.asked); left > 0 {
					if settleCancel == nil {
						settleCancel = c.After(left, func() {
							settleCancel = nil
							a.dialogsChanged()
						})
					}
					return
				}
			}
			cancelSettle()
		})

		var cancel ui.Element
		a.dialogShell(c, p, panel, 360, "sign-in-body", func() {
			dialogTitleText(title)
			ui.ZStack().Style(style.Width(style.Fill), style.MinWidth(0), style.Align(style.Start)).Children(func() {
				// Reserve the help copy's height so waiting and short errors do
				// not shrink the centered modal and move its actions.
				ui.Text(T("Use your music service's app to scan the sign-in QR code.")).
					AccessHidden(true).
					Style(
						style.Width(style.Fill), style.MinWidth(0), style.Opacity(0),
						style.FontSize(libraryTextSize(13)), style.LineHeight(1.45),
					)
				ui.Text(func() string {
					a.watchDialogs()
					d := &a.signIn
					waiting := effWaiting()
					switch {
					case d.err != "":
						return d.err
					case waiting && d.prompt.Text != "":
						return d.prompt.Text
					case waiting && d.lib != nil && a.signInPages[d.lib.id] != nil:
						return T("Continue in the window that opened.")
					case waiting:
						return T("Waiting for you to finish signing in…")
					case d.last != "":
						return d.last
					default:
						return T("Use your music service's app to scan the sign-in QR code.")
					}
				}).Style(
					style.Width(style.Fill), style.MinWidth(0),
					style.FontSize(libraryTextSize(12.5)), style.LineHeight(1.45),
					style.TextColor(func() style.Color {
						a.watchDialogs()
						if a.signIn.err != "" {
							return p.accent
						}
						return p.muted
					}),
				)
			})

			ui.DynamicOn(func() *qr.Code {
				a.watchDialogs()
				d := &a.signIn
				if d.qr != nil && effWaiting() && d.err == "" {
					return d.qr
				}
				return nil
			}, func(code *qr.Code) {
				if code == nil {
					return
				}
				// 无论主题都使用白底，便于相机识别。
				ui.Row().Style(style.Justify(style.Center)).Children(func() {
					ui.Box().Role(ui.RoleImage).Label(T("Sign-in QR Code")).Style(
						style.Width(208), style.Height(208), style.NoShrink(true),
						style.Radius(12), style.Background(style.Hex("#ffffff")),
					).Draw(func(pt *ui.Painter, r ui.Rect) { drawQR(pt, r, code, 14) })
				})
			})
		}, nil, func() {
			cancel = dialogButton(p, "sign-in-cancel", dialogLabel(T("Cancel")), false, nil, func() {
				d := &a.signIn
				d.open = false
				open.Set(false)
				// 主动结束登录时也关闭网页；仅收起对话框时保留网页以完成登录。
				if d.lib != nil {
					closeSignInWindow(a, d.lib.id)
				}
				a.dialogsChanged()
			})
			cancel.AutoFocus(ui.FocusOptions{FocusVisible: true})
			// 等待时保留按钮的实际布局，避免手工测量文字的取整误差挪动取消按钮。
			dialogButton(p, "sign-in-submit", dialogLabel(T("Sign In")), true, nil, func() {
				a.startSignIn()
				cancel.Focus()
			}).Style(style.Invisible(effWaiting))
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
	p := a.pal
	lib := a.library
	// 账号未确认时保持行高，避免向可能已登录的用户显示登录入口。
	if lib.account == nil && lib.accountUnknown() {
		s := a.pageShimmer()
		ui.Row().Key("account-unknown").Style(style.Height(34), style.Padding(0, 8, 0, 8), style.Gap(8), style.Align(style.Center), style.Margin(2, 0, 0, 0)).Children(func() {
			s.bone(12).Style(style.Width(24), style.Height(24))
			s.text(12.5, 1.3).Style(style.Width(96))
		})
		return
	}
	if lib.account == nil {
		a.accountOpen = false
		b := ui.ButtonBase().Key("account").Style(
			style.Height(34), style.Padding(0, 8, 0, 8), style.Gap(8), style.Radius(uiControlRadius), style.Margin(2, 0, 0, 0),
			style.Align(style.Center), style.Justify(style.Start),
			ui.Animate(hoverTransition),
			style.Hover(style.Background(p.shellHover())),
			style.Pressed(style.Background(p.shellActive()), style.Scale(0.97)),
		)
		if lib.can("signIn") {
			label := Tf("Sign in to %s", lib.name())
			b.Label(label).Children(func() {
				ui.Box().Style(style.Width(24), style.Height(24), style.Radius(12), style.Background(p.press), style.Align(style.Center), style.Justify(style.Center)).Children(func() {
					ui.Icon(iconUser).Style(style.Width(13), style.Height(13), style.TextColor(p.muted))
				})
				ui.Text(label).TooltipTruncated().Style(style.FontSize(12.5), style.FontWeight(500), style.TextColor(p.muted), style.SingleLine(true), style.Shrink(1), style.MinWidth(0))
			})
			b.OnClick(func() {
				a.promptSignIn(lib)
			})
			return
		}
		b.Label(T("Settings")).Tooltip(T("Settings")).Children(func() {
			ui.Box().Style(style.Width(24), style.Height(24), style.Align(style.Center), style.Justify(style.Center)).Children(func() {
				ui.Icon(iconSettings).Style(style.Width(14), style.Height(14), style.TextColor(p.muted))
			})
			ui.Text(T("Settings")).Style(style.FontSize(12.5), style.FontWeight(500), style.TextColor(p.muted))
		})
		b.OnClick(func() {
			a.openSettings()
		})
		return
	}
	open := ui.NewSignal(a.accountOpen)
	ui.Watch(func() bool {
		a.watchDialogs()
		return a.accountOpen
	}, func(next, _ bool) {
		if open.Peek() != next {
			open.Set(next)
		}
	})
	ui.Watch(open.Get, func(next, prev bool) {
		if next != prev && a.accountOpen != next {
			a.accountOpen = next
			a.dialogsChanged()
		}
	})
	acc := lib.account
	b := ui.ButtonBase().Key("account").Style(
		style.Height(34), style.Padding(0, 8, 0, 8), style.Gap(8), style.Radius(uiControlRadius), style.Margin(2, 0, 0, 0),
		style.Align(style.Center), style.Justify(style.Start),
		ui.Animate(hoverTransition),
		style.Dynamic(func() style.Attr {
			if open.Get() {
				return style.Background(p.shellActive())
			}
			return style.Background(style.Transparent)
		}),
		style.Hover(style.Background(p.shellHover())),
		style.Pressed(style.Background(p.shellActive()), style.Scale(0.97)),
	)
	b.Label(acc.Name).Expanded(open).Children(func() {
		a.avatar(acc.ImageURL, 24, p.press)
		ui.Text(acc.Name).TooltipTruncated().Style(style.FontSize(12.5), style.FontWeight(600), style.SingleLine(true), style.Grow(1), style.Shrink(1), style.MinWidth(0))
		ui.Icon(iconUpDown).Style(style.Width(12), style.Height(12), style.TextColor(p.faint))
	})
	b.OnClick(func() {
		next := !a.accountOpen
		a.accountOpen = next
		open.Set(next)
		a.dialogsChanged()
	})
	a.accountMenu(b, open)
}

// accountMenu 从账号行向上展开，最小与账号行等宽，200% 时自然加宽避免快捷键截断。
func (a *app) accountMenu(row ui.Element, open *ui.Signal[bool]) {
	c := ui.Current()
	ui.PopoverBase(row, open, func(panel ui.Element) {
		attrs := append(popoverPanelAttrs(a, c), style.MinWidth(sidebarWidth-28))
		panel.Key("account-menu").Role(ui.RoleMenu).FocusGroup(ui.Vertical).Label(T("Account")).
			Style(attrs...).KeepScrollbars(true).ScrollbarAxes(false, true)
		panel.MaterialFunc(a.floatingGlassMaterial(c, func() palette { return popoverPalette(a, c) }))
		shortcut := "Ctrl+,"
		if runtime.GOOS == "darwin" {
			shortcut = "⌘,"
		}
		settings := a.menuItem(c, iconSettings, T("Settings…"), shortcut).AutoFocus(ui.FocusOptions{FocusVisible: true})
		settings.OnClick(func() {
			a.accountOpen = false
			open.Set(false)
			a.dialogsChanged()
			a.openSettings()
		})
		ui.Box().Style(popoverDividerAttrs(a, c)...)
		a.menuItem(c, iconSignOut, T("Sign Out"), "").OnClick(func() {
			a.accountOpen = false
			open.Set(false)
			a.dialogsChanged()
			a.signOut(a.library)
		})
	}, ui.Placement{Side: ui.SideTop, Align: style.Start, Offset: 6, EdgeMargin: 8})
}

func (a *app) menuItem(c *ui.Context, icon func() *ui.SVG, label, shortcut string) ui.Element {
	b := ui.ButtonBase().Key(label).Role(ui.RoleMenuItem).Label(label).
		Style(popoverRowAttrs(a, c)...).FocusRing(false)
	b.Children(func() {
		ui.Icon(icon).Style(
			style.Width(popoverFont(c, 13)), style.Height(popoverFont(c, 13)),
			style.TextColor(popoverInk(a, c, func(p palette) style.Color { return p.muted })),
		)
		ui.Text(label).Style(
			style.FontSize(popoverFont(c, 13)), style.SingleLine(true), style.MinWidth(0), style.Shrink(1), style.Grow(1),
			style.TextColor(popoverInk(a, c, func(p palette) style.Color { return p.text })),
		)
		if shortcut != "" {
			ui.Text(shortcut).Style(
				style.FontSize(popoverFont(c, 12)), style.SingleLine(true), style.NoShrink(true),
				style.TextColor(popoverInk(a, c, func(p palette) style.Color { return p.muted })),
			)
		}
	})
	return b
}

// avatar 显示圆形头像，加载与失败时显示用户占位图标；头像到达后局部重绘。
func (a *app) avatar(url string, size float32, empty style.Color) {
	key := sized(url, int(size*3))
	box := ui.Box().Style(
		style.Width(size), style.Height(size), style.Radius(size/2), style.NoShrink(true),
		style.Align(style.Center), style.Justify(style.Center),
		style.Dynamic(func() style.Attr {
			a.watchModel()
			if bitmap(a.art.get(key, false)) != nil {
				return style.Attr{}
			}
			return style.Background(empty)
		}),
	)
	box.Children(func() {
		ui.DynamicOn(func() *ui.Bitmap {
			a.watchModel()
			return bitmap(a.art.get(key, false))
		}, func(bmp *ui.Bitmap) {
			if bmp == nil {
				icon := max(float32(12), size*0.5)
				ui.Icon(iconUser).Style(style.Width(icon), style.Height(icon), style.TextColor(a.pal.muted))
				return
			}
			artImage(bmp, size/2, 1)
		})
	})
}

// myPlaylists 按折叠分区显示自建和收藏歌单，自建歌单提供创建、重命名和删除。
func (a *app) myPlaylists(title string, lists []music.Playlist, mine bool, collapsed *bool) {
	canCreate := mine && a.can("createPlaylist")
	if len(lists) == 0 && !canCreate {
		return
	}
	p := a.pal
	ui.Row().Key(fmt.Sprint("lists-", mine)).Style(style.Align(style.Center), style.Margin(12, 0, 4, 0)).Children(func() {
		b := ui.ButtonBase().Key("toggle").Style(
			style.Grow(1), style.Height(24), style.Padding(0, 4, 0, 4), style.Gap(6), style.Radius(6),
			style.Align(style.Center), style.Justify(style.Start),
			style.Hover(style.Background(p.shellHover())),
		).Role(ui.RoleDisclosure).Label(title).Tooltip(title).Expanded(func() bool { a.watchModel(); return !*collapsed })
		b.OnClick(func() {
			*collapsed = !*collapsed
			a.modelChanged()
		})
		b.Children(func() {
			ui.Text(title).Style(style.FontSize(10.5), style.FontWeight(600), style.TextColor(p.muted), style.SingleLine(true), style.Grow(1), style.Shrink(1), style.MinWidth(0))
			ui.DynamicOn(func() bool {
				a.watchModel()
				return *collapsed
			}, func(collapsed bool) {
				arrow := iconDown
				if collapsed {
					arrow = iconForward
				}
				ui.Icon(arrow).Style(style.Width(11), style.Height(11), style.NoShrink(true), style.TextColor(p.muted))
			})
		})
		if canCreate {
			iconButton(iconPlus, 11, p.muted, T("New Playlist")).Key("new-playlist").Tooltip(T("New Playlist")).Style(style.Width(24), style.Height(24), style.Radius(6)).OnClick(func() {
				a.newPlaylist(nil)
			})
		}
	})
	ui.DynamicOn(func() bool {
		a.watchModel()
		return *collapsed
	}, func(collapsed bool) {
		if collapsed {
			return
		}
		for i := range lists {
			pl := &lists[i]
			id := pl.ID
			selected := a.route.page == pagePlaylist && a.route.id == id && !a.nowPlaying
			attrs := []style.Attr{
				style.MinHeight(30), style.Padding(0, 8, 0, 8), style.Gap(8), style.Radius(uiControlRadius),
				style.Align(style.Center), style.Justify(style.Start),
				ui.Animate(hoverTransition),
			}
			if selected {
				attrs = append(attrs,
					style.Background(p.shellActive()),
					style.BorderWidth(1), style.BorderColor(p.hairline),
					style.Hover(style.Background(p.shellActive()), style.BorderColor(p.controlBorder)),
					style.Pressed(style.Background(p.shellActive()), style.Scale(0.97)),
					style.FocusVisible(style.BorderColor(p.focus)),
				)
			} else {
				attrs = append(attrs,
					style.Hover(style.Background(p.shellHover())),
					style.Pressed(style.Background(p.shellActive()), style.Scale(0.97)),
					style.FocusVisible(style.BorderColor(p.focus)),
				)
			}
			b := ui.ButtonBase().Key(id).Style(attrs...).AccessSelected(selected).Label(pl.Name)
			b.Children(func() {
				a.cover(pl.ImageURL, 80, 20, 4)
				ui.Text(pl.Name).TooltipTruncated().Style(style.FontSize(12.5), style.SingleLine(true), style.Shrink(1), style.MinWidth(0))
			})
			switch {
			case mine && pl.Fixed:
			case mine && (a.can("renamePlaylist") || a.can("deletePlaylist")):
				b.ContextMenu(func(m *ui.Menu) { a.playlistMenu(m, pl) })
			}
			b.OnClick(func() {
				a.open(route{page: pagePlaylist, id: id})
			})
		}
	})
}

// playlistMenu 按音源能力提供歌单操作。
func (a *app) playlistMenu(m *ui.Menu, pl *music.Playlist) {
	a.styleMenu(m)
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
