package app

import (
	"math"
	"time"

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
	liked := *tr
	go func() {
		err := lib.src.Like(id, like)
		a.post(func() {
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
	default:
		a.toast = T("Added to Liked Songs")
	}
}

// likeButton 按音源能力显示心形按钮，喜欢时弹跳并播放圆环和彩屑，取消时轻微收缩。
func (a *app) likeButton(c *ui.Context, tr *music.Track, size float32, color ui.Color) ui.Element {
	lib := a.trackLib(tr)
	if !lib.canLike(tr) {
		return ui.Element{}
	}
	a.wantLike(tr)
	liked := a.isLiked(tr)
	icon, label := iconHeart, T("Like")
	if liked {
		icon, color, label = iconHeartFill, a.pal.accent, T("Unlike")
	}
	// 爆发动画放在外层，避免随心形弹跳缩放。
	wrap := ui.Box(c).Center()
	var b ui.Element
	wrap.Children(func() { b = iconButton(c, icon, size, color, label) })
	scale := b.AnimateTo("pop", 1, ui.Animation{Spring: ui.SpringOptions{Duration: 550 * time.Millisecond, Bounce: 0.55}})
	b.Scale(scale, scale)
	burst := ui.Local(wrap, "burst", func() time.Time { return time.Time{} })
	if b.Clicked() {
		switch {
		case lib.signedOut():
		case liked:
			b.Jump("pop", 0.8)
		default:
			b.Jump("pop", 0.2)
			*burst = c.Now()
		}
		a.toggleLike(tr)
	}
	if !burst.IsZero() {
		start, accent := *burst, a.pal.accent
		wrap.DrawOver(func(p *ui.Painter, r ui.Rect) {
			if drawBurst(p, r, size, p.Now().Sub(start), accent) {
				p.AnimationFrame()
			}
		})
	}
	return wrap
}

var burstColors = []ui.Color{
	ui.Hex("#ff4d6d"), ui.Hex("#ff9f1c"), ui.Hex("#ffd166"),
	ui.Hex("#c77dff"), ui.Hex("#4cc9f0"), ui.Hex("#ff70a6"),
}

const burstTime = 750 * time.Millisecond

// drawBurst 绘制点击喜欢后的动画，返回是否仍在继续。
func drawBurst(p *ui.Painter, r ui.Rect, size float32, elapsed time.Duration, accent ui.Color) bool {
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
