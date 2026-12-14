package app

import (
	"time"
	"unicode/utf8"

	s "github.com/egoist/mygo/style"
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
	dim    float32
	dimAt  time.Time
	seen   string
	cardAt time.Time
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
func (a *app) quietShown(el ui.Element, tr *music.Track, lines []lyrics.Line, loaded bool) (float32, bool) {
	c := ui.Current()
	pl := a.pl
	cm, next := a.quietComment(tr, lines, loaded, pl.Position())
	if pl.Playing() && next > 0 {
		c.After(next+20*time.Millisecond, func() {
			a.bumpPlayback()
		})
	}
	to := float32(0)
	if cm != nil {
		to = 1
	}
	now := c.Now()
	if c.Preferences().ReduceMotion {
		a.quiet.dim = to
		a.quiet.dimAt = now
	} else {
		if a.quiet.dimAt.IsZero() {
			a.quiet.dim = to
			a.quiet.dimAt = now
		} else if dt := float32(now.Sub(a.quiet.dimAt).Seconds()); dt > 0 {
			step := dt / 0.6
			if a.quiet.dim < to {
				a.quiet.dim = min(to, a.quiet.dim+step)
			} else if a.quiet.dim > to {
				a.quiet.dim = max(to, a.quiet.dim-step)
			}
			a.quiet.dimAt = now
		}
		if a.quiet.dim != to {
			c.After(16*time.Millisecond, func() {
				a.bumpPlayback()
			})
		}
	}
	if cm != nil {
		a.quiet.cm = cm
	}
	return a.quiet.dim, cm != nil
}

// quietFaded 返回热评下方歌词的可见比例。
const quietFaded = 0.06

// quietUnder 随热评淡入降低歌词透明度，完全进入后隐藏歌词。
func quietUnder(e ui.Element, dim float32) ui.Element {
	if dim > 0.98 {
		e.Style(s.Invisible(true))
	} else if dim > 0.01 {
		e.Style(ui.LiveOpacity(1 - (1-quietFaded)*dim))
	}
	return e
}

// quietCard 在歌词面板中上部显示保留的热评。
func (a *app) quietCard(dim, top float32) {
	a.hotCard(dim, 22, func(card ui.Element) {
		card.Style(s.Position(s.Absolute), s.Top(top), s.Left(0), s.Right(24))
	})
}

// stageQuiet 在舞台中央显示保留的热评。
func (a *app) stageQuiet(dim, f, w float32) {
	if dim <= 0.01 || a.quiet.cm == nil {
		return
	}
	ui.Column().Key("quiet-stage").Style(s.Position(s.Absolute), s.Top(0), s.Left(0), s.Right(0), s.Bottom(0), s.Align(s.Center), s.Justify(s.Center)).PassThrough(true).Children(func() {
		a.hotCard(dim, min(34, max(24, f*0.55)), func(card ui.Element) {
			card.Style(s.Width(min(760, w*0.6)))
		})
	})
}

// hotCard 按指定字号和淡入进度绘制热评，由 place 决定位置。
func (a *app) hotCard(dim, size float32, place func(ui.Element)) {
	cm := a.quiet.cm
	if dim <= 0.01 || cm == nil {
		return
	}
	c := ui.Current()
	now := c.Now()
	// 每条热评替换上一条时单独上移淡入。
	if a.quiet.seen != cm.ID {
		a.quiet.seen = cm.ID
		a.quiet.cardAt = now
	}
	in := float32(1)
	if !ui.Untrack(func() bool { return c.Preferences().ReduceMotion }) {
		dt := float32(now.Sub(a.quiet.cardAt).Seconds())
		if dt < 0.7 {
			in = springStep(dt / 0.7 * 0.55)
			c.After(16*time.Millisecond, func() {
				a.bumpPlayback()
			})
		}
	}
	card := ui.ButtonBase().Key("quiet").Style(
		s.Direction(s.Vertical), s.Align(s.Start), s.Padding(16, 12), s.Gap(14), s.Radius(14),
		s.Background(s.Transparent),
		s.Hover(s.Background(white.Alpha(0.06))),
		ui.LiveOpacity(min(dim, max(0, in))),
		s.Translate(0, (1-in)*16),
		ui.Animate(&ui.Transition{Animation: ui.Animation{Duration: 120 * time.Millisecond}, Colors: true}),
	).FocusRing(false).Label(T("View Comments"))
	place(card)
	card.Children(func() {
		ui.Row().Style(s.Gap(6), s.Align(s.Center), s.TextColor(white.Alpha(0.5))).Children(func() {
			ui.Icon(iconComment).Style(s.Width(14), s.Height(14))
			ui.Text(T("Top Comment")).Style(s.FontSize(12.5), s.FontWeight(700), s.LetterSpacing(0.6))
		})
		ui.Text(cm.Text).Style(s.FontSize(size), s.FontWeight(600), s.LineHeight(1.5), s.TextColor(white.Alpha(0.92)), s.MaxLines(6))
		ui.Row().Style(s.Gap(8), s.Align(s.Center)).Children(func() {
			a.avatar(cm.AvatarURL, 22, white.Alpha(0.1))
			ui.Text(cm.Author).Style(s.FontSize(13), s.TextColor(white.Alpha(0.6)), s.SingleLine(true), s.Shrink(1), s.MinWidth(0))
			if cm.Likes > 0 {
				ui.Row().Style(s.Gap(4), s.Align(s.Center), s.Margin(0, 0, 0, 6), s.TextColor(white.Alpha(0.45))).Children(func() {
					ui.Icon(iconThumb).Style(s.Width(13), s.Height(13))
					ui.Text(count(cm.Likes)).Style(s.FontSize(12), s.FontFeatures("tnum"))
				})
			}
		})
	})
	card.OnClick(func() {
		a.npPane = paneComments
		a.syncSignals()
	})
}
