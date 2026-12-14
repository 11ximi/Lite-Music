package app

import (
	"strings"
	"time"

	"github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
)

// suggestDelay 是停止输入到请求建议的延迟。
const suggestDelay = 220 * time.Millisecond

type suggestState struct {
	query   string   // 用途
	items   []string // 音源返回的可能查询
	loading bool
	failed  bool
	timer   *time.Timer // 等待输入暂停
}

// suggest 在输入暂停后向支持建议的音源查询。
func (a *app) suggest(q string) {
	s := &a.suggestions
	if q == s.query {
		return
	}
	a.dismissSuggestions()
	s.query = q
	lib := a.library
	if !lib.can("suggest") {
		return
	}
	s.loading = true
	s.timer = time.AfterFunc(suggestDelay, func() {
		items, err := lib.src.Suggest(q)
		a.post(func() {
			// 输入或搜索已变化，丢弃旧结果。
			if q != s.query {
				return
			}
			s.timer, s.loading, s.failed = nil, false, err != nil
			s.items = items[:min(len(items), 10)]
		})
	})
}

func (a *app) dismissSuggestions() {
	s := &a.suggestions
	if s.timer != nil {
		s.timer.Stop()
	}
	*s = suggestState{}
}

// searchField 输入时显示建议，空输入时显示历史。
func (a *app) searchField() {
	a.ensureSignals()
	p := a.pal
	fieldBg := style.RGBA(255, 255, 255, 0.055)
	if !p.dark {
		fieldBg = style.RGBA(255, 255, 255, 0.6)
	}

	// 输入框延伸到图标下方，点击任意位置都能聚焦。
	field := ui.Row().Style(
		style.Height(30), style.Radius(10), style.Align(style.Stretch), style.Margin(0, 0, 14, 0),
		style.Background(fieldBg), style.BorderWidth(1), style.BorderColor(p.hairline),
		style.FocusWithin(
			style.Background(p.bg),
			style.BorderWidth(1), style.BorderColor(p.accent.Alpha(0.6)),
			style.Shadow(style.BoxShadow{X: 0, Y: 0, Blur: 0, Spread: 3, Color: p.accent.Alpha(0.25)}),
		),
	)
	field.Children(func() {
		// 非空时提供清除按钮，同时清除关键词与侧栏结果入口。
		clearable := func() bool {
			a.sigUI.rev.Get()
			q := a.sigUI.querySig.Get()
			return q != "" || a.searched.query != "" && a.searched.src == a.id
		}
		cb := ui.ComboboxBase(a.sigUI.querySig)
		in := cb.Input
		in.Placeholder(T("Search")).OnSubmit(func() {
			raw := a.sigUI.querySig.Peek()
			a.query = raw
			if q := strings.TrimSpace(raw); q != "" {
				cb.SetOpen(false)
				a.search(q)
			}
		})
		in.Key("search").Ref(&a.searchBox).Label(T("Search")).Style(
			style.Grow(1), style.MinWidth(0),
			style.PaddingStart(31),
			style.PaddingEnd(func() float32 {
				if clearable() {
					return 28
				}
				return 10
			}),
			style.FontSize(13),
		)
		ui.Icon(iconSearch).Style(style.Width(14), style.Height(14), style.TextColor(p.muted), style.Position(style.Absolute), style.Left(10), style.Top(7)).IgnoreInput(true)
		ui.Show(clearable, func() {
			x := ui.ButtonBase().Group().Key("clear-search").Style(
				style.Width(22), style.Height(22),
				style.Align(style.Center), style.Justify(style.Center),
				style.Position(style.Absolute), style.Right(4), style.Top(3),
			).KeepFocus().FocusRing(false).Label(T("Clear Search"))
			x.Children(func() {
				ui.Box().Style(
					style.Width(14), style.Height(14), style.Radius(7),
					style.Align(style.Center), style.Justify(style.Center),
					style.Background(p.faint),
					style.GroupHover(style.Background(p.muted)),
				).Children(func() {
					ui.Icon(iconX).Style(style.Width(8), style.Height(8), style.TextColor(p.bg))
				})
			})
			x.OnClick(func() {
				cb.SetOpen(false)
				a.clearSearch()
				a.syncSignals()
			})
		}, func() {
			ui.Box().Style(
				style.Position(style.Absolute), style.Right(6), style.Top(5),
				style.Height(18), style.Padding(0, 5), style.Radius(5),
				style.Align(style.Center), style.Justify(style.Center),
				style.Background(p.press), style.BorderWidth(1), style.BorderColor(p.hairline),
			).IgnoreInput(true).Children(func() {
				ui.Text(ui.ShortcutText(ui.Cmd, ui.KeyK)).Style(
					style.FontSize(10), style.Font(monoFont), style.FontWeight(600), style.TextColor(p.muted),
				)
			})
		})
		ui.Effect(func() {
			raw := a.sigUI.querySig.Get()
			a.query = raw
			a.sigUI.settingsRev.Get()
			focused := in.Focused()
			open := cb.Open()
			q := strings.TrimSpace(raw)
			// 空输入时列出已有历史。
			if q == "" && len(a.settings.SearchHistory) == 0 {
				if open {
					cb.SetOpen(false)
				}
			}
			s := &a.suggestions
			switch {
			case focused && open && q != "":
				a.suggest(q)
			case s.query != "":
				a.dismissSuggestions()
			}
		})
		// 弹窗与侧栏菜单配色一致，依次显示标题、选项和清除历史。
		cb.Popup(func(panel ui.Element) {
			curPal := a.pal
			pop := popoverColors(curPal.dark)
			panel.Style(
				style.Padding(5), style.Gap(1), style.MaxWidth(sidebarWidth+60),
				style.Radius(12), style.Background(pop.fill),
				style.BorderWidth(0.5), style.BorderColor(pop.edge),
				style.Shadow(style.BoxShadow{X: 0, Y: 8, Blur: 24, Spread: -4, Color: style.RGBA(0, 0, 0, 0.2)}),
			)
			header := func(label string) {
				ui.Text(label).Style(style.FontSize(11), style.FontWeight(600), style.TextColor(curPal.faint), style.SingleLine(true), style.Padding(4, 8, 2, 8))
			}
			option := func(value, key, label, q string, weight int) {
				row := cb.Item(value).Style(
					style.Height(26), style.Padding(0, 8), style.Radius(6), style.Align(style.Center),
					style.Checked(style.Background(curPal.press)),
				).Label(label).OnClick(func() {
					cb.SetOpen(false)
					a.choose(key, q)
				})
				row.Children(func() {
					ui.Text(label).Style(style.FontSize(13), style.FontWeight(style.Weight(weight)), style.TextColor(curPal.text), style.SingleLine(true), style.Shrink(1), style.MinWidth(0))
				})
			}
			ui.Dynamic(func() {
				a.sigUI.rev.Get()
				a.sigUI.settingsRev.Get()
				q := strings.TrimSpace(a.sigUI.querySig.Get())
				s := &a.suggestions
				if q == "" {
					panel.Label(T("Recent Searches"))
					header(T("Recent Searches"))
					for _, h := range a.settings.SearchHistory {
						option(h, "history:"+h, h, q, 400)
					}
					ui.Box().Style(style.Height(0.5), style.Margin(4, 8), style.Background(pop.edge))
					option("", "clear", T("Clear Recent Searches"), q, 400)
					return
				}
				panel.Label(T("Suggestions"))
				// 原查询排在首位，Enter 按原文搜索。
				option(q, "query", Tf("Search for “%s”", q), q, 500)
				if s.query == q && len(s.items) > 0 {
					ui.Box().Style(style.Height(0.5), style.Margin(4, 8), style.Background(pop.edge))
					for _, item := range s.items {
						option(item, "suggest:"+item, item, q, 400)
					}
				}
			})
		}, ui.Placement{Side: ui.SideBottom, Align: style.Start, Offset: 6, MatchWidth: true})
	})
}

// choose 执行搜索弹窗中所选项目的操作。
func (a *app) choose(key, q string) {
	a.ensureSignals()
	if key == "clear" {
		a.query = ""
		a.sigUI.querySig.Set("")
		a.clearSearchHistory()
		return
	}
	if h, ok := strings.CutPrefix(key, "history:"); ok {
		a.query = h
		a.sigUI.querySig.Set(h)
		a.search(h)
		return
	}
	if key == "query" {
		a.search(q)
		return
	}
	if item, ok := strings.CutPrefix(key, "suggest:"); ok {
		a.query = item
		a.sigUI.querySig.Set(item)
		a.search(item)
	}
}
