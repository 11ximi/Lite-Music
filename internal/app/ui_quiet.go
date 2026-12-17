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

// quietView 保存歌词页和舞台共享的热评响应式状态。
type quietView struct {
	dim   *ui.Animated
	shown *ui.Signal[bool]
	cm    *ui.Signal[*music.Comment]
}

// startQuiet 创建热评淡入与定时切换的响应式状态，淡出期间保留原内容。
func (a *app) startQuiet(trFn func() *music.Track, linesFn func() ([]lyrics.Line, bool)) *quietView {
	c := ui.Current()
	pl := a.pl
	shown := ui.NewSignal(false)
	cmSig := ui.NewSignal[*music.Comment](nil)
	tick := ui.NewSignal(uint64(0))

	var cancel func()
	ui.OnCleanup(func() {
		if cancel != nil {
			cancel()
			cancel = nil
		}
	})

	sync := func(init bool) {
		if cancel != nil {
			cancel()
			cancel = nil
		}
		tr := trFn()
		if tr == nil {
			if !init {
				shown.Set(false)
			}
			return
		}
		lines, loaded := linesFn()
		cm, next := a.quietComment(tr, lines, loaded, pl.Position())
		if cm != nil {
			a.quiet.cm = cm
			if init {
				cmSig = ui.NewSignal(cm)
				shown = ui.NewSignal(true)
			} else {
				cmSig.Set(cm)
				shown.Set(true)
			}
		} else if !init {
			shown.Set(false)
		}
		if pl.Playing() && next > 0 {
			cancel = c.After(next+20*time.Millisecond, func() {
				tick.Set(tick.Peek() + 1)
			})
		}
	}

	untrack(func() { sync(true) })

	ui.Watch(func() uint64 {
		return a.watchModel() ^ (a.watchPlay() << 1) ^ (tick.Get() << 2)
	}, func(_, _ uint64) {
		sync(false)
	})

	dim := ui.AnimateTo(func() float32 {
		if shown.Get() {
			return 1
		}
		return 0
	}, ui.Animation{Duration: 600 * time.Millisecond})

	return &quietView{dim: dim, shown: shown, cm: cmSig}
}

// quietFaded 返回热评下方歌词的可见比例。
const quietFaded = 0.06

// quietUnder 随热评淡入降低歌词透明度，完全进入后隐藏歌词。
func quietUnder(e ui.Element, q *quietView) ui.Element {
	return e.Style(
		s.Invisible(func() bool { return q.dim.Get() > 0.98 }),
		ui.LiveOpacity(func() float32 {
			d := q.dim.Get()
			if d <= 0.01 {
				return 1
			}
			return 1 - (1-quietFaded)*d
		}),
	)
}

// quietCard 在歌词面板中上部显示保留的热评。
func (a *app) quietCard(q *quietView, topFn func() float32) {
	a.hotCard(q, func() float32 { return 22 }, func(card ui.Element) {
		card.Style(
			s.Position(s.Absolute),
			s.Top(func() s.Length { return s.Px(topFn()) }),
			s.Left(0), s.Right(24),
		)
	})
}

// stageQuiet 在舞台中央显示保留的热评。
func (a *app) stageQuiet(q *quietView, fFn, wFn func() float32) {
	ui.Show(func() bool {
		return q.dim.Get() > 0.01 && q.cm.Get() != nil
	}, func() {
		ui.Column().Key("quiet-stage").Style(s.Position(s.Absolute), s.Top(0), s.Left(0), s.Right(0), s.Bottom(0), s.Align(s.Center), s.Justify(s.Center)).PassThrough(true).Children(func() {
			a.hotCard(q, func() float32 { return min(34, max(24, fFn()*0.55)) }, func(card ui.Element) {
				card.Style(s.Width(func() s.Length { return s.Px(min(760, wFn()*0.6)) }))
			})
		})
	})
}

// hotCard 按指定字号和淡入进度绘制热评，由 place 决定位置。
func (a *app) hotCard(q *quietView, sizeFn func() float32, place func(ui.Element)) {
	ui.Show(func() bool {
		return q.dim.Get() > 0.01 && q.cm.Get() != nil
	}, func() {
		// 每条热评替换上一条时单独上移淡入。
		inAnim := ui.NewAnimated(0, ui.Animation{Spring: ui.SpringOptions{Duration: 700 * time.Millisecond, Bounce: 0.1}})
		inAnim.Set(1)
		ui.Watch(q.cm.Get, func(next, prev *music.Comment) {
			if next != nil && (prev == nil || next.ID != prev.ID) {
				inAnim.Jump(0)
				inAnim.Set(1)
			}
		})
		card := ui.ButtonBase().Key("quiet").Style(
			s.Direction(s.Vertical), s.Align(s.Start), s.Padding(16, 12), s.Gap(14), s.Radius(14),
			s.Background(s.Transparent),
			s.Hover(s.Background(white.Alpha(0.06))),
			ui.LiveOpacity(func() float32 { return min(q.dim.Get(), max(0, inAnim.Get())) }),
			ui.LivePose(func() s.Transform { return s.Transform{Y: (1 - inAnim.Get()) * 16} }),
		).FocusRing(false).Label(T("View Comments"))
		place(card)
		card.Children(func() {
			ui.Row().Style(s.Gap(6), s.Align(s.Center), s.TextColor(white.Alpha(0.5))).Children(func() {
				ui.Icon(iconComment).Style(s.Width(14), s.Height(14))
				ui.Text(T("Top Comment")).Style(s.FontSize(12.5), s.FontWeight(700), s.LetterSpacing(0.6))
			})
			ui.DynamicOn(q.cm.Get, func(cm *music.Comment) {
				if cm == nil {
					return
				}
				ui.Text(cm.Text).Style(s.FontSize(sizeFn), s.FontWeight(600), s.LineHeight(1.5), s.TextColor(white.Alpha(0.92)), s.MaxLines(6))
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
		})
		card.OnClick(func() {
			a.npPane = paneComments
			a.modelChanged()
		})
	})
}
