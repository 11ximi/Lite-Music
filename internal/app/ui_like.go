package app

import (
	"math"
	"time"

	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"

	"github.com/YisuCoder/Lite-Music/internal/music"
)

// likes 保存歌曲喜欢状态；音源未必能列出全部，按帧批量查询可见歌曲，每首仅查一次。

// wantLike 标记本帧可能显示的心形按钮，供批量查询。
func (a *app) wantLike(tr *music.Track) {
	lib := a.trackLib(tr)
	if !lib.can("isLiked") {
		return
	}
	if _, known := lib.liked[tr.ID]; known {
		return
	}
	if lib.liked == nil {
		lib.liked = map[string]bool{}
	}
	lib.wantLikes = append(lib.wantLikes, tr.ID)
}

// askLikes 在帧末向各音源批量查询可见曲目的喜欢状态。
func (a *app) askLikes() {
	for _, lib := range a.libs {
		if len(lib.wantLikes) > 0 {
			a.askLiked(lib, lib.wantLikes)
			lib.wantLikes = nil
		}
	}
}

// askLiked 在音源返回前按未喜欢显示。
func (a *app) askLiked(lib *library, ids []string) {
	seen := make(map[string]bool, len(ids))
	var ask []string
	for _, id := range ids {
		if _, known := lib.liked[id]; !known && !seen[id] {
			seen[id] = true
			ask = append(ask, id)
		}
	}
	if len(ask) == 0 {
		return
	}
	if lib.liked == nil {
		lib.liked = map[string]bool{}
	}
	// 查询后标记为已请求，无论结果如何都不重复查询。
	for _, id := range ask {
		lib.liked[id] = false
	}
	who := lib.listener()
	go func() {
		liked, err := lib.src.IsLiked(ask)
		if err != nil {
			return
		}
		a.post(func() {
			// 账号退出后缓存可能已清空，需要重查；旧账号结果也不能应用到新账号。
			if lib.liked == nil || lib.listener() != who {
				return
			}
			for _, id := range ask {
				if liked[id] {
					lib.liked[id] = true
				}
			}
		})
	}()
}

// listener 返回音源当前账号 ID，未登录为空。
func (l *library) listener() string {
	if l.account == nil {
		return ""
	}
	return l.account.ID
}

func (a *app) isLiked(tr *music.Track) bool { return a.trackLib(tr).liked[tr.ID] }

// canLike 只允许歌曲点赞；播客单集没有点赞入口。
func (l *library) canLike(tr *music.Track) bool {
	return tr.ShowID == "" && l.can("like")
}

// toggleLike 立即切换喜欢状态，音源拒绝时回滚；未登录则提示登录。
func (a *app) toggleLike(tr *music.Track) {
	lib := a.trackLib(tr)
	if lib.signedOut() {
		a.promptSignIn(lib)
		return
	}
	if !lib.canLike(tr) {
		return
	}
	if lib.liked == nil {
		lib.liked = map[string]bool{}
	}
	id, like := tr.ID, !lib.liked[tr.ID]
	lib.liked[id] = like
	a.modelChanged()
	liked := *tr
	generation, who := lib.contentGeneration, lib.listener()
	go func() {
		err := lib.src.Like(id, like)
		a.post(func() {
			if lib.contentGeneration != generation || lib.listener() != who {
				return
			}
			if err != nil {
				if lib.liked != nil {
					lib.liked[id] = !like
				}
				a.actionFailed(lib, err, T("That didn't work. Try again later."))
				return
			}
			a.likedChanged(lib, liked, like)
		})
	}()
}

// likedChanged 同步喜欢列表中的增删。
func (a *app) likedChanged(lib *library, tr music.Track, like bool) {
	// 创建新列表，避免修改播放器仍在使用的旧列表。
	var list []music.Track
	if like {
		list = append(list, tr)
	}
	for _, t := range lib.likedList {
		if t.ID != tr.ID {
			list = append(list, t)
		}
	}
	lib.likedList = list
}

// likeCurrent 由 ⌘D 切换当前曲目的喜欢状态，并用提示反馈。
func (a *app) likeCurrent() {
	tr := a.pl.Current()
	if tr == nil {
		return
	}
	lib := a.trackLib(tr)
	if !lib.canLike(tr) {
		return
	}
	a.toggleLike(tr)
	switch {
	case lib.signedOut():
		return // 已提示登录
	case !a.isLiked(tr):
		a.toast = T("Removed from Liked Songs")
		a.modelChanged()
	default:
		a.toast = T("Added to Liked Songs")
		a.modelChanged()
	}
}

// likeAnimMemo 在父视图因 modelChanged 重建按钮时保留刚触发的爆发和弹跳动画。
type likeAnimMemo struct {
	app     *app
	trackID string
	burstAt time.Time
	popAt   time.Time
	popFrom float32
	popDone bool
}

var recentLikeAnims [4]likeAnimMemo
var recentLikeAnimNext int

func recordLikeAnim(a *app, trackID string, now time.Time, burstAt time.Time, popFrom float32) {
	for i := range recentLikeAnims {
		if recentLikeAnims[i].app == a && recentLikeAnims[i].trackID == trackID {
			recentLikeAnims[i] = likeAnimMemo{app: a, trackID: trackID, burstAt: burstAt, popAt: now, popFrom: popFrom}
			return
		}
	}
	recentLikeAnims[recentLikeAnimNext%len(recentLikeAnims)] = likeAnimMemo{
		app: a, trackID: trackID, burstAt: burstAt, popAt: now, popFrom: popFrom,
	}
	recentLikeAnimNext++
}

func takeLikeAnim(a *app, trackID string, now time.Time) (burstAt time.Time, popFrom float32) {
	for i := range recentLikeAnims {
		m := &recentLikeAnims[i]
		if m.app == a && m.trackID == trackID {
			if !m.burstAt.IsZero() && now.Sub(m.burstAt) < burstTime && now.Sub(m.burstAt) >= 0 {
				burstAt = m.burstAt
			}
			if !m.popDone && now.Sub(m.popAt) < 100*time.Millisecond && now.Sub(m.popAt) >= 0 {
				m.popDone = true
				popFrom = m.popFrom
			}
			return burstAt, popFrom
		}
	}
	return time.Time{}, 0
}

// likeButtonListContext 为列表中的喜欢按钮提供唯一名称，并让未喜欢的心形静止时隐藏但保留键盘可达。
type likeButtonListContext struct {
	name   string
	hidden func() bool
}

// likeButton 按音源能力显示心形按钮，喜欢时弹跳并播放圆环和彩屑，取消时轻微收缩。
func (a *app) likeButton(tr *music.Track, size float32, color s.Color, contexts ...likeButtonListContext) ui.Element {
	c := ui.Current()
	var context likeButtonListContext
	if len(contexts) > 0 {
		context = contexts[0]
	}
	lib := a.trackLib(tr)
	if !lib.canLike(tr) {
		return ui.Element{}
	}
	track := *tr
	a.wantLike(&track)
	isLiked := func() bool {
		a.watchModel()
		return a.isLiked(&track)
	}
	initBurst, initPop := takeLikeAnim(a, track.ID, c.Now())
	scale := ui.NewAnimated(1, ui.Animation{Spring: ui.SpringOptions{Duration: 550 * time.Millisecond, Bounce: 0.55}})
	if initPop > 0 {
		scale.Jump(initPop)
		scale.Set(1)
	}
	burst := ui.NewSignal(initBurst)

	// 爆发动画放在外层，避免随心形弹跳缩放。
	wrapAttrs := []s.Attr{s.Align(s.Center), s.Justify(s.Center)}
	if context.hidden != nil {
		wrapAttrs = append(wrapAttrs, s.Opacity(func() float32 {
			if context.hidden() {
				return 0
			}
			return 1
		}))
	}
	wrap := ui.Box().Style(wrapAttrs...)
	var b ui.Element
	wrap.Children(func() {
		b = roundButton(size, color, T("Like")).Label(func() string {
			if isLiked() {
				if context.name != "" {
					return Tf("Unlike %s", context.name)
				}
				return T("Unlike")
			}
			if context.name != "" {
				return Tf("Like %s", context.name)
			}
			return T("Like")
		}).Style(
			s.TextColor(func() s.Color {
				if isLiked() {
					return a.pal.accent
				}
				return color
			}),
			ui.LivePose(ui.AnimatedPose{Scale: scale}),
		)
		b.Children(func() {
			ui.Show(isLiked, func() {
				ui.Icon(iconHeartFill).Style(s.Width(size), s.Height(size))
			}, func() {
				ui.Icon(iconHeart).Style(s.Width(size), s.Height(size))
			})
		})
		if context.hidden != nil {
			b.PassThrough(context.hidden)
		}
	})
	b.OnClick(func() {
		liked := a.isLiked(&track)
		now := c.Now()
		switch {
		case lib.signedOut():
		case liked:
			scale.Jump(0.8)
			scale.Set(1)
			recordLikeAnim(a, track.ID, now, time.Time{}, 0.8)
		default:
			scale.Jump(0.2)
			scale.Set(1)
			burst.Set(now)
			recordLikeAnim(a, track.ID, now, now, 0.2)
		}
		a.toggleLike(&track)
	})
	ui.Effect(func() {
		if !burst.Get().IsZero() {
			wrap.Repaint()
		}
	})
	wrap.DrawOver(func(p *ui.Painter, r ui.Rect) {
		start := burst.Peek()
		if !start.IsZero() && drawBurst(p, r, size, p.Now().Sub(start), a.pal.accent) {
			p.AnimationFrame()
		}
	})
	return wrap
}

var burstColors = []s.Color{
	s.Hex("#ff4d6d"), s.Hex("#ff9f1c"), s.Hex("#ffd166"),
	s.Hex("#c77dff"), s.Hex("#4cc9f0"), s.Hex("#ff70a6"),
}

const burstTime = 750 * time.Millisecond

// drawBurst 绘制点击喜欢后的动画，返回是否仍在继续。
func drawBurst(p *ui.Painter, r ui.Rect, size float32, elapsed time.Duration, accent s.Color) bool {
	t := float32(elapsed) / float32(burstTime)
	if t >= 1 || t < 0 {
		return false
	}
	cx, cy := r.X+r.W/2, r.Y+r.H/2
	out := func(x float32) float32 { return 1 - (1-x)*(1-x)*(1-x) } // 缓出

	// 前半程圆环扩张并逐渐变细。
	if rt := t * 2; rt < 1 {
		radius := size * (0.35 + 0.65*out(rt))
		width := size * 0.22 * (1 - rt)
		ring := (&ui.Path{}).Circle(cx, cy, radius)
		p.StrokePath(ring, width, accent.Alpha(0.9*(1-rt)))
	}

	// 两圈彩屑减速、缩小和淡出，内圈稍晚并错开角度。
	for ring := range 2 {
		lag := float32(ring) * 0.08
		pt := (t - 0.12 - lag) / (0.88 - lag)
		if pt <= 0 {
			continue
		}
		pt = min(pt, 1)
		const n = 7
		dist := size * (0.55 + (1.15-0.25*float32(ring))*out(pt))
		dot := size * (0.16 - 0.04*float32(ring)) * (1 - pt*pt)
		alpha := 1 - pt*pt
		for i := range n {
			angle := (float64(i)/n + float64(ring)*0.5/n - 0.25) * 2 * math.Pi
			x := cx + dist*float32(math.Cos(angle))
			y := cy + dist*float32(math.Sin(angle))
			color := burstColors[(i+ring*3)%len(burstColors)].Alpha(alpha)
			p.Fill(ui.Rect{X: x - dot, Y: y - dot, W: 2 * dot, H: 2 * dot}, color, dot)
		}
	}
	return true
}
