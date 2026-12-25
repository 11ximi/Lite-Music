package app

import (
	"errors"
	"fmt"
	"log"
	"time"

	"github.com/egoist/mygo"
	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"

	"github.com/11ximi/lite-music/internal/i18n"
)

// noticeKind 决定通知的图标；错误状态另用主题危险色强调。
type noticeKind uint8

const (
	noticeDownload noticeKind = iota
	noticeCaptions
	noticeUpdate
)

const maxNotices = 50

// appNotice 是一条当前会话的任务结果通知；Action 在点击后聚焦窗口之后执行。
type appNotice struct {
	ID     string
	Kind   noticeKind
	Err    bool
	Title  string
	Body   string
	At     time.Time
	Read   bool
	Action func()
}

// 系统通知相关入口可由测试替换，避免测试触摸真实桌面通知服务。
var (
	notificationsAvailable = func() bool { return mygo.NotificationsSupported() }
	mainWindowBackground   = func(a *app) bool {
		w := a.win
		if w == nil || w.IsDestroyed() {
			return false
		}
		return !w.IsVisible() || w.IsMinimized() || !w.IsFocused()
	}
	deliverDesktopNotice = func(id, title, body string, onClick func()) error {
		n := mygo.NewNotification(mygo.NotificationOptions{ID: id, Title: title, Body: body})
		if onClick != nil {
			n.OnClick(onClick)
		}
		return n.Show()
	}
)

// notifyNotice 记录一条任务通知并刷新徽标；主窗口在后台且开启桌面通知时
// 另发系统通知，前台只由通知中心与调用方既有 Toast 反馈。
func (a *app) notifyNotice(n appNotice) {
	if n.At.IsZero() {
		n.At = time.Now()
	}
	if n.ID == "" {
		a.noticeSeq++
		n.ID = fmt.Sprintf("notice:%d:%d", n.At.UnixNano(), a.noticeSeq)
	} else {
		for i := range a.notices {
			if a.notices[i].ID == n.ID {
				a.notices = append(a.notices[:i], a.notices[i+1:]...)
				break
			}
		}
	}
	n.Read = false
	a.notices = append([]appNotice{n}, a.notices...)
	if len(a.notices) > maxNotices {
		a.notices = a.notices[:maxNotices]
	}
	a.noticeRev++
	a.modelChanged()
	if !a.settings.DesktopNotifications || !mainWindowBackground(a) || !notificationsAvailable() {
		return
	}
	id, title, body, action := "lite-music-"+n.ID, n.Title, n.Body, n.Action
	go func() {
		err := deliverDesktopNotice(id, title, body, func() {
			a.showMain()
			if action != nil {
				action()
			}
		})
		if err != nil && !errors.Is(err, mygo.ErrNotificationsDenied) {
			log.Printf("desktop notification: %v", err)
		}
	}()
}

func (a *app) unreadNotices() int {
	count := 0
	for i := range a.notices {
		if !a.notices[i].Read {
			count++
		}
	}
	return count
}

func (a *app) markNoticesRead() {
	changed := false
	for i := range a.notices {
		if !a.notices[i].Read {
			a.notices[i].Read = true
			changed = true
		}
	}
	if changed {
		a.modelChanged()
	}
}

func (a *app) clearNotices() {
	if len(a.notices) == 0 {
		return
	}
	a.notices = nil
	a.noticeRev++
	a.modelChanged()
}

func noticeIcon(n appNotice) func() *ui.SVG {
	switch n.Kind {
	case noticeDownload:
		return iconDownload
	case noticeCaptions:
		return iconPodcast
	case noticeUpdate:
		return iconRefresh
	}
	return iconBell
}

// noticeCenter 在通知按钮下方展开通知列表；面板与菜单共用主题表面与行规格。
func (a *app) noticeCenter(c *ui.Context, anchor ui.Element, open *ui.Signal[bool]) {
	ui.PopoverBase(anchor, open, func(panel ui.Element) {
		panel.Key("notice-center").Role(ui.RoleMenu).FocusGroup(ui.Vertical).Label(T("Notifications")).
			Style(append(popoverPanelAttrs(a, c),
				s.MinWidth(300), s.MaxWidth(360),
				s.MaxHeight(func() float32 {
					return max(160, min(popoverFont(c, 400)(), c.Size().Get().Height-120))
				}),
			)...).KeepScrollbars(true).ScrollbarAxes(false, true)
		panel.MaterialFunc(a.floatingGlassMaterial(c, func() palette { return popoverPalette(a, c) }))
		ui.DynamicOn(func() uint64 {
			a.watchModel()
			return a.noticeRev
		}, func(uint64) {
			header := func() {
				ui.Row().Style(s.Padding(4, 8, 2, 8), s.Align(s.Center), s.Gap(8)).Children(func() {
					ui.Text(T("Notifications")).Style(
						s.FontSize(popoverFont(c, 10.5)), s.FontWeight(600),
						s.TextColor(popoverInk(a, c, func(p palette) s.Color { return p.muted })),
						s.SingleLine(true), s.Grow(1),
					)
					if len(a.notices) > 0 {
						clear := ui.ButtonBase().Key("clear-notices").Label(T("Clear All")).Style(
							s.MinHeight(popoverFont(c, 22)), s.Padding(0, 6), s.Radius(6),
							s.Background(s.Transparent), ui.Animate(hoverTransition),
							s.Dynamic(func() s.Attr {
								p := popoverPalette(a, c)
								return s.Of(
									s.Hover(s.Background(p.hover)),
									s.Pressed(s.Background(p.press), s.Scale(0.97)),
									s.FocusVisible(s.BorderColor(p.focus)),
								)
							}),
						)
						clear.Children(func() {
							ui.Text(T("Clear All")).Style(
								s.FontSize(popoverFont(c, 11.5)), s.FontWeight(500),
								s.TextColor(popoverInk(a, c, func(p palette) s.Color { return p.muted })),
								s.SingleLine(true),
							)
						})
						clear.OnClick(func() { a.clearNotices() })
					}
				})
			}
			header()
			if len(a.notices) == 0 {
				ui.Column().Style(s.Padding(20, 12, 22, 12), s.Gap(6), s.Align(s.Center)).Children(func() {
					ui.Icon(iconBell).Style(
						s.Width(22), s.Height(22),
						s.TextColor(popoverInk(a, c, func(p palette) s.Color { return p.muted })),
					)
					ui.Text(T("No notifications")).Style(
						s.FontSize(popoverFont(c, 13)), s.FontWeight(500),
						s.TextColor(popoverInk(a, c, func(p palette) s.Color { return p.text })),
						s.SingleLine(true),
					)
					ui.Text(T("Downloads, updates and captions appear here.")).Style(
						s.FontSize(popoverFont(c, 12)),
						s.TextColor(popoverInk(a, c, func(p palette) s.Color { return p.muted })),
						s.TextAlign(s.Center), s.MaxLines(2),
					)
				})
				return
			}
			for _, n := range a.notices {
				n := n
				row := ui.ButtonBase().Key("notice-" + n.ID).Role(ui.RoleMenuItem).Label(n.Title).
					Style(append(popoverRowAttrs(a, c),
						s.MinHeight(popoverFont(c, 48)), s.Padding(6, 8), s.Align(s.Start), s.Gap(8),
					)...).FocusRing(false)
				row.Children(func() {
					ui.Icon(noticeIcon(n)).Style(
						s.Width(popoverFont(c, 15)), s.Height(popoverFont(c, 15)), s.NoShrink(true),
						s.TextColor(popoverInk(a, c, func(p palette) s.Color {
							if n.Err {
								return p.danger
							}
							return p.muted
						})),
					)
					ui.Column().Style(s.Grow(1), s.Shrink(1), s.MinWidth(0), s.Gap(2)).Children(func() {
						ui.Text(n.Title).Style(
							s.FontSize(popoverFont(c, 13)), s.FontWeight(500),
							s.TextColor(popoverInk(a, c, func(p palette) s.Color { return p.text })),
							s.MaxLines(2), s.MinWidth(0),
						)
						if n.Body != "" {
							ui.Text(n.Body).Style(
								s.FontSize(popoverFont(c, 12)),
								s.TextColor(popoverInk(a, c, func(p palette) s.Color { return p.muted })),
								s.MaxLines(2), s.MinWidth(0),
							)
						}
						ui.Text(i18n.Ago(n.At, time.Now())).Style(
							s.FontSize(popoverFont(c, 11)),
							s.TextColor(popoverInk(a, c, func(p palette) s.Color { return p.muted })),
							s.SingleLine(true),
						)
					})
				})
				row.OnClick(func() {
					open.Set(false)
					a.showMain()
					if n.Action != nil {
						n.Action()
					}
				})
			}
		})
	}, ui.Placement{Side: ui.SideBottom, Align: s.End, Offset: 6, EdgeMargin: 8})
}
