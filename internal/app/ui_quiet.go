package app

import (
	"time"
	"unicode/utf8"

	"github.com/egoist/mygo/ui"

	"github.com/YisuCoder/Lite-Music/internal/lyrics"
	"github.com/YisuCoder/Lite-Music/internal/music"
)

// 启用热评后，前奏、间奏和尾奏中歌词淡出，热评带作者和点赞数淡入，演唱恢复时让位。
// 长间奏轮播多条，无歌词歌曲持续显示；点击打开评论，仅对支持评论的音源生效。

const (
	quietLeast = 8 * time.Second         // 热评显示的最短静默时长
	quietLead  = 1200 * time.Millisecond // 显示前进入静默的时长
	quietTail  = 1000 * time.Millisecond // 演唱开始前提前消失的时长
	quietSlot  = 10 * time.Second        // 长静默中每条热评的大致时长
	quietRunes = 140                     // 单条热评最长显示时间
)

// quietState 保留静默区间及当前热评，直到淡出完成。
type quietState struct {
	track  string
	lines  int // 在多少行歌词中找到热评
	quiets []lyrics.Quiet
	cm     *music.Comment
}

// quietComment 返回 pos 对应的热评及下次变化前的时长；无热评为 nil，无后续变化时长为 0。
func (a *app) quietComment(tr *music.Track, lines []lyrics.Line, loaded bool, pos time.Duration) (*music.Comment, time.Duration) {
	if !a.settings.HotComments {
		return nil, 0
	}
	qs := &a.quiet
	if qs.track != tr.ID || qs.lines != len(lines) || qs.quiets == nil {
		qs.track, qs.lines = tr.ID, len(lines)
		qs.quiets = lyrics.Quiets(lines, tr.Length(), quietLeast)
		if len(lines) == 0 && loaded && tr.Length() >= quietLeast {
			qs.quiets = []lyrics.Quiet{{From: 0, To: tr.Length()}}
		}
		if qs.quiets == nil {
			qs.quiets = []lyrics.Quiet{}
		}
	}
	var hot []*music.Comment
	if cs := &a.comments; cs.track == tr.Source+"\x00"+tr.ID {
		for _, cm := range cs.topComments() {
			if n := utf8.RuneCountInString(cm.Text); n > 0 && n <= quietRunes {
				hot = append(hot, cm)
			}
		}
	}
	if len(hot) == 0 {
		return nil, 0
	}
	shown := 0 // 此前静默区间显示过的评论
	for _, q := range qs.quiets {
		from, to := q.From+quietLead, q.To-quietTail
		if pos < from {
			return nil, from - pos
		}
		// 按可容纳的时段数量选取热评，均分静默区间。
		slots := max(1, int((to-from+quietSlot/2)/quietSlot))
		each := (to - from) / time.Duration(slots)
		if pos < to {
			slot := min(int((pos-from)/each), slots-1)
			next := to
			if slot+1 < slots {
				next = from + time.Duration(slot+1)*each
			}
			return hot[(shown+slot)%len(hot)], next - pos
		}
		shown += slots
	}
	return nil, 0
}

// quietShown 返回热评淡入进度及是否仍显示，淡出期间保留原内容。
func (a *app) quietShown(c *ui.Context, el ui.Element, tr *music.Track, lines []lyrics.Line, loaded bool) (float32, bool) {
	pl := a.pl
	cm, next := a.quietComment(tr, lines, loaded, pl.Position())
	if pl.Playing() && next > 0 {
		c.After(next + 20*time.Millisecond)
	}
	to := float32(0)
	if cm != nil {
		to = 1
	}
	dim := el.AnimateTo("quiet", to, ui.Animation{Duration: 600 * time.Millisecond})
	if cm != nil {
		a.quiet.cm = cm
	}
	return dim, cm != nil
}

// quietFaded 返回热评下方歌词的可见比例。
const quietFaded = 0.06

// quietUnder 随热评淡入降低歌词透明度，完全进入后隐藏歌词。
func quietUnder(e ui.Element, dim float32) ui.Element {
	if dim > 0.98 {
		e.Invisible()
	} else if dim > 0.01 {
		e.Opacity(1 - (1-quietFaded)*dim)
	}
	return e
}

// quietCard 在歌词面板中上部显示保留的热评。
func (a *app) quietCard(c *ui.Context, dim, top float32) {
	a.hotCard(c, dim, 22, func(card ui.Element) { card.Absolute().Top(top).Left(0).Right(24) })
}

// stageQuiet 在舞台中央显示保留的热评。
func (a *app) stageQuiet(c *ui.Context, dim, f, w float32) {
	if dim <= 0.01 || a.quiet.cm == nil {
		return
	}
	ui.Column(c.Key("quiet-stage")).Absolute().Top(0).Left(0).Right(0).Bottom(0).Center().PassThrough().Children(func() {
		a.hotCard(c, dim, min(34, max(24, f*0.55)), func(card ui.Element) { card.Width(min(760, w*0.6)) })
	})
}

// hotCard 按指定字号和淡入进度绘制热评，由 place 决定位置。
func (a *app) hotCard(c *ui.Context, dim, size float32, place func(ui.Element)) {
	cm := a.quiet.cm
	if dim <= 0.01 || cm == nil {
		return
	}
	card := ui.ButtonBase(c.Key("quiet")).Column().AlignItems(ui.Start).
		Padding(16, 12).Gap(14).Radius(14).FocusRing(false).Label(T("View Comments"))
	place(card)
	// 每条热评替换上一条时单独上移淡入。
	seen := ui.Local(card, "seen", func() string { return "" })
	if *seen != cm.ID {
		*seen = cm.ID
		card.Jump("in", 0)
	}
	in := card.AnimateTo("in", 1, ui.Animation{Spring: ui.SpringOptions{Duration: 700 * time.Millisecond, Bounce: 0.1}})
	card.Opacity(min(dim, max(0, in))).Translate(0, (1-in)*16)
	if card.Hovered() {
		card.Background(white.Alpha(0.06))
	}
	card.Children(func() {
		ui.Row(c).Gap(6).AlignItems(ui.Center).TextColor(white.Alpha(0.5)).Children(func() {
			ui.Icon(c, iconComment).Size(14, 14)
			ui.Text(c, T("Top Comment")).FontSize(12.5).FontWeight(700).LetterSpacing(0.6)
		})
		ui.Text(c, cm.Text).FontSize(size).FontWeight(600).LineHeight(1.5).TextColor(white.Alpha(0.92)).MaxLines(6)
		ui.Row(c).Gap(8).AlignItems(ui.Center).Children(func() {
			a.avatar(c, cm.AvatarURL, 22, white.Alpha(0.1))
			ui.Text(c, cm.Author).FontSize(13).TextColor(white.Alpha(0.6)).SingleLine().Shrink(1).MinWidth(0)
			if cm.Likes > 0 {
				ui.Row(c).Gap(4).AlignItems(ui.Center).Margin(0, 0, 0, 6).TextColor(white.Alpha(0.45)).Children(func() {
					ui.Icon(c, iconThumb).Size(13, 13)
					ui.Text(c, count(cm.Likes)).FontSize(12).FontFeatures("tnum")
				})
			}
		})
	})
	if card.Clicked() {
		a.npPane = paneComments
	}
}
