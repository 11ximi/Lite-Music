package app

import (
	"strings"
	"time"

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
func (a *app) searchField(c *ui.Context) {
	p := a.pal
	// 输入框延伸到图标下方，点击任意位置都能聚焦。
	field := ui.Row(c).Height(32).Radius(9).AlignItems(ui.Stretch).Margin(0, 0, 14, 0)
	if c.Focused(a.searchBox) {
		field.Background(p.bg).Shadow(0, 0, 0, 3, p.accent.Alpha(0.25)).Border(1, p.accent.Alpha(0.6))
	} else {
		field.Background(p.hover).Border(1, p.hairline)
	}
	field.Children(func() {
		// 非空时提供清除按钮，同时清除关键词与侧栏结果入口。
		clearable := a.query != "" || a.searched.query != "" && a.searched.src == a.id
		end := float32(10)
		if clearable {
			end = 28
		}
		cb := ui.ComboboxBase(c.Key("search"), &a.query)
		in := cb.Input.Bind(&a.searchBox).Grow(1).MinWidth(0).PaddingStart(31).PaddingEnd(end).
			Placeholder(T("Search")).FontSize(13).Label(T("Search"))
		ui.Icon(c, iconSearch).Size(14, 14).TextColor(p.muted).Absolute().Left(10).Top(8).IgnoreInput(true)
		if clearable {
			x := ui.ButtonBase(c.Key("clear-search")).Size(22, 22).Center().Absolute().Right(4).Top(4).
				KeepFocus().FocusRing(false).Label(T("Clear Search"))
			fill := p.faint
			if x.Hovered() {
				fill = p.muted
			}
			x.Children(func() {
				ui.Box(c).Size(14, 14).Radius(7).Center().Background(fill).Children(func() {
					ui.Icon(c, iconX).Size(8, 8).TextColor(p.bg)
				})
			})
			if x.Clicked() {
				cb.SetOpen(false)
				a.clearSearch()
			}
		}
		q := strings.TrimSpace(a.query)
		s := &a.suggestions
		switch {
		case in.Focused() && cb.Open() && q != "":
			a.suggest(q)
		case s.query != "":
			a.dismissSuggestions()
		}
		// 空输入时列出已有历史。
		if q == "" && len(a.settings.SearchHistory) == 0 {
			cb.SetOpen(false)
		}
		// 弹窗与侧栏菜单配色一致，依次显示标题、选项和清除历史。
		pop := popoverColors(p.dark)
		cb.Popup(func(panel ui.Element) {
			panel.AttachTo(field, ui.AnchorBottomStart, ui.AnchorTopStart).
				Margin(6, 0, 0, 0).Padding(5).Gap(1).MaxWidth(sidebarWidth+60).
				Radius(12).Background(pop.fill).Border(0.5, pop.edge).
				Shadow(0, 8, 24, -4, ui.RGBA(0, 0, 0, 0.2))
			if w := field.Bounds().W; w > 0 {
				panel.MinWidth(w)
			}
			header := func(label string) {
				ui.Text(c, label).FontSize(11).FontWeight(600).TextColor(p.faint).SingleLine().Padding(4, 8, 2, 8)
			}
			option := func(key, label string, weight int) {
				row := cb.Item(key).Height(26).PaddingX(8).Radius(6).AlignItems(ui.Center).Label(label)
				if row.Highlighted() {
					row.Background(p.press)
				}
				row.Children(func() {
					ui.Text(c, label).FontSize(13).FontWeight(weight).TextColor(p.text).SingleLine().Shrink(1).MinWidth(0)
				})
			}
			if q == "" {
				panel.Label(T("Recent Searches"))
				header(T("Recent Searches"))
				for _, h := range a.settings.SearchHistory {
					option("history:"+h, h, 400)
				}
				ui.Box(c).Height(0.5).Margin(4, 8).Background(pop.edge)
				option("clear", T("Clear Recent Searches"), 400)
				return
			}
			panel.Label(T("Suggestions"))
			// 原查询排在首位，Enter 按原文搜索。
			option("query", Tf("Search for “%s”", q), 500)
			if s.query == q && len(s.items) > 0 {
				ui.Box(c).Height(0.5).Margin(4, 8).Background(pop.edge)
				for _, item := range s.items {
					option("suggest:"+item, item, 400)
				}
			}
		})
		if key, ok := cb.Chosen(); ok {
			cb.SetOpen(false)
			a.choose(key, q)
		} else if in.Submitted() && q != "" {
			cb.SetOpen(false)
			a.search(q)
		}
	})
}

// choose 执行搜索弹窗中所选项目的操作。
func (a *app) choose(key, q string) {
	if key == "clear" {
		a.clearSearchHistory()
		return
	}
	if h, ok := strings.CutPrefix(key, "history:"); ok {
		a.query = h
		a.search(h)
		return
	}
	if key == "query" {
		a.search(q)
		return
	}
	if item, ok := strings.CutPrefix(key, "suggest:"); ok {
		a.query = item
		a.search(item)
	}
}
