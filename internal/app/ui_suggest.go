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
	c := ui.Current()
	qSig := a.querySignal()
	ui.Watch(qSig.Get, func(next, _ string) {
		a.query = next
	})

	// 非空时提供清除按钮，同时清除关键词与侧栏结果入口。
	isClearable := func() bool {
		a.watchModel()
		return qSig.Get() != "" || (a.searched.query != "" && a.searched.src == a.id)
	}

	// 输入框延伸到图标下方，点击任意位置都能聚焦。
	field := ui.Row().Style(style.Height(32), style.Radius(9), style.Align(style.Stretch), style.Margin(0, 0, 14, 0))
	popupScroll := ui.NewScrollState()
	var in *ui.TextInputElement
	field.Children(func() {
		cb := ui.ComboboxBase(qSig)
		in = cb.Input
		in.OnKey(func(k ui.KeyEvent) bool {
			if k.Mods != 0 || !cb.Open() {
				return false
			}
			switch k.Key {
			case ui.KeyPageUp:
				popupScroll.ScrollTo(0, 0)
				return true
			case ui.KeyPageDown:
				popupScroll.ScrollTo(0, popupScroll.MaxY())
				return true
			}
			return false
		})
		in.Placeholder(T("Search")).OnSubmit(func() {
			if q := strings.TrimSpace(qSig.Peek()); q != "" {
				cb.SetOpen(false)
				a.search(q)
			}
		})
		in.Key("search").Ref(&a.searchBox).Label(T("Search")).Style(
			style.Grow(1), style.MinWidth(0), style.PaddingStart(31),
			style.MarginEnd(func() float32 {
				if isClearable() {
					return 30
				}
				return 0
			}),
			style.FontSize(13),
		)
		ui.Icon(iconSearch).Style(
			style.Width(14), style.Height(14),
			style.TextColor(func() style.Color {
				a.watchModel()
				c.Theme()
				return a.pal.muted
			}),
			style.Position(style.Absolute), style.Left(10), style.Top(8),
		).IgnoreInput(true)
		ui.Show(isClearable, func() {
			xHover := ui.NewSignal(false)
			x := ui.ButtonBase().Key("clear-search").Style(
				style.Width(22), style.Height(22),
				style.Align(style.Center), style.Justify(style.Center),
				style.Position(style.Absolute), style.Right(4), style.Top(4),
			).KeepFocus().FocusRing(false).Label(T("Clear Search"))
			x.OnHover(func(hovered bool) { xHover.Set(hovered) })
			x.Children(func() {
				ui.Box().Style(
					style.Width(14), style.Height(14), style.Radius(7),
					style.Align(style.Center), style.Justify(style.Center),
					style.Background(func() style.Color {
						a.watchModel()
						c.Theme()
						if xHover.Get() {
							return a.pal.muted
						}
						return a.pal.faint
					}),
				).Children(func() {
					ui.Icon(iconX).Style(
						style.Width(8), style.Height(8),
						style.TextColor(func() style.Color {
							a.watchModel()
							c.Theme()
							return a.pal.bg
						}),
					)
				})
			})
			x.OnClick(func() {
				cb.SetOpen(false)
				a.clearSearch()
			})
		})

		type suggestInput struct {
			rev     uint64
			q       string
			open    bool
			focused bool
		}
		ui.Watch(func() suggestInput {
			return suggestInput{
				rev:     a.watchModel(),
				q:       strings.TrimSpace(qSig.Get()),
				open:    cb.Open(),
				focused: in.Focused(),
			}
		}, func(k, _ suggestInput) {
			switch {
			case k.focused && k.open && k.q != "":
				a.suggest(k.q)
			case a.suggestions.query != "":
				a.dismissSuggestions()
			}
			// 空输入时列出已有历史。
			if k.open && k.q == "" && len(a.settings.SearchHistory) == 0 {
				cb.SetOpen(false)
			}
		})

		// 弹窗与侧栏菜单共用 Arc 浮层表面与行规格，依次显示标题、选项和清除历史。
		cb.Popup(func(panel ui.Element) {
			attrs := append(popoverPanelAttrs(a, c),
				style.MinWidth(sidebarWidth-28), style.MaxWidth(sidebarWidth+60),
				style.MaxHeight(func() float32 {
					return min(popoverFont(c, 400)(), max(float32(0), c.Size().Get().Height-180))
				}),
			)
			panel.Style(attrs...).TrackScroll(popupScroll).KeepScrollbars(true).ScrollbarAxes(false, true)
			ui.Dynamic(func() {
				a.watchModel()
				c.Theme()
				q := strings.TrimSpace(qSig.Get())
				s := &a.suggestions
				header := func(label string) {
					ui.Text(label).Style(popoverTitleAttrs(a, c)...)
				}
				divider := func() {
					ui.Box().Style(popoverDividerAttrs(a, c)...)
				}
				option := func(key, value, label string, weight int) {
					row := cb.Item(value).Key(key).Label(label).FocusRing(false).Style(popoverRowAttrs(a, c)...)
					row.Children(func() {
						ui.Text(label).Style(
							style.FontSize(popoverFont(c, 14)), style.FontWeight(style.Weight(weight)),
							style.TextColor(popoverInk(a, c, func(p palette) style.Color { return p.text })),
							style.SingleLine(true), style.MinWidth(0), style.Shrink(1),
						)
					})
					row.OnClick(func() {
						a.choose(key, q)
					})
				}
				if q == "" {
					if len(a.settings.SearchHistory) == 0 {
						return
					}
					panel.Label(T("Recent Searches"))
					header(T("Recent Searches"))
					history := a.settings.SearchHistory[:min(len(a.settings.SearchHistory), 10)]
					for _, h := range history {
						option("history:"+h, h, h, 400)
					}
					divider()
					option("clear", "", T("Clear Recent Searches"), 400)
					return
				}
				panel.Label(T("Suggestions"))
				// 原查询排在首位，Enter 按原文搜索。
				option("query", q, Tf("Search for “%s”", q), 500)
				if s.query == q && len(s.items) > 0 {
					divider()
					for _, item := range s.items {
						option("suggest:"+item, item, item, 400)
					}
				}
			})
		}, ui.Placement{Side: ui.SideBottom, Align: style.Start, Offset: 6, EdgeMargin: 8})
	})
	field.Style(style.Dynamic(func() style.Attr {
		a.watchModel()
		c.Theme()
		p := a.pal
		if in.Focused() {
			return style.Of(
				style.Background(p.bg),
				style.Shadow(style.BoxShadow{X: 0, Y: 0, Blur: 0, Spread: 3, Color: p.accent.Alpha(0.25)}),
				style.BorderWidth(1), style.BorderColor(p.accent.Alpha(0.6)),
			)
		}
		return style.Of(
			style.Background(p.hover),
			style.Shadow(style.BoxShadow{}),
			style.BorderWidth(1), style.BorderColor(p.hairline),
		)
	}))
}

// choose 执行搜索弹窗中所选项目的操作。
func (a *app) choose(key, q string) {
	if key == "clear" {
		a.clearSearchHistory()
		return
	}
	if h, ok := strings.CutPrefix(key, "history:"); ok {
		a.setQuery(h)
		a.search(h)
		return
	}
	if key == "query" {
		a.search(q)
		return
	}
	if item, ok := strings.CutPrefix(key, "suggest:"); ok {
		a.setQuery(item)
		a.search(item)
	}
}
