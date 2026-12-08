package app

import (
	"slices"
	"time"

	"github.com/egoist/mygo/ui"

	"github.com/YisuCoder/Lite-Music/internal/i18n"
	"github.com/YisuCoder/Lite-Music/internal/music"
)

// commentState 保存当前歌曲或节目的分页评论。
type commentState struct {
	track   string // 评论所属音源和 ID
	lib     *library
	id      string // 曲目 ID
	list    []music.Comment
	total   int
	more    bool
	loaded  bool
	loading bool
	err     string
	scroll  ui.ScrollState
}

// commentsFor 在曲目变化后加载首批评论，播放页显示时调用以获取标签计数。
func (a *app) commentsFor(tr *music.Track) *commentState {
	cs := &a.comments
	if key := tr.Source + "\x00" + tr.ID; cs.track != key {
		*cs = commentState{track: key, lib: a.trackLib(tr), id: tr.ID}
		if cs.lib.can("comments") {
			a.loadComments()
		}
	}
	return cs
}

func (a *app) loadComments() {
	cs := &a.comments
	if cs.loading || cs.lib == nil {
		return
	}
	lib, track, id, offset := cs.lib, cs.track, cs.id, len(cs.list)
	cs.loading, cs.err = true, ""
	go func() {
		page, err := answered(lib.src.Comments(id, offset))
		a.post(func() {
			if cs.track != track {
				return
			}
			cs.loading = false
			if err != nil {
				cs.err = a.problem(lib, err, T("Couldn't load the comments"))
				return
			}
			cs.loaded = true
			// 新评论会使分页偏移，过滤已显示过的条目。
			seen := make(map[string]bool, len(cs.list))
			for _, cm := range cs.list {
				seen[cm.ID] = true
			}
			for _, cm := range page.Comments {
				if !seen[cm.ID] {
					cs.list = append(cs.list, cm)
				}
			}
			cs.total, cs.more = page.Total, page.More && len(page.Comments) > 0
			if cs.total < len(cs.list) {
				cs.total = len(cs.list)
			}
		})
	}()
}

// topComments 为歌曲间奏提供热评。
func (cs *commentState) topComments() []*music.Comment {
	var top []*music.Comment
	for i := range cs.list {
		if cs.list[i].Likes > 0 {
			top = append(top, &cs.list[i])
		}
	}
	slices.SortStableFunc(top, func(x, y *music.Comment) int { return y.Likes - x.Likes })
	return top[:min(len(top), 10)]
}

// commentCount 在新歌加载期间保留旧计数，使数字能连续滚动过渡。
func (a *app) commentCount() int {
	switch cs := &a.comments; {
	case cs.loaded:
		return cs.total
	case cs.err != "":
		return 0
	}
	return a.tabCount.n
}

// rollState 保存数字滚动前后的值。
type rollState struct {
	n    int
	up   bool       // 上次变化时是否增大
	exit *ui.Motion // 变化时显示字符的退出方向
}

// rollLine 是单字符滚动距离，约等于标签行高。
const rollLine = 16

// rollCount 按位滚动变化的数字，增大向上、减小向下，未变化的位保持不动。
func rollCount(c *ui.Context, st *rollState, n int, text string, fg ui.Color) {
	if n != st.n {
		st.up = n > st.n
		dir := float32(1)
		if !st.up {
			dir = -1
		}
		if st.exit != nil {
			// 本帧首次确定方向，从当前显示字符开始退出。
			st.exit.Y = -dir * rollLine
		}
		st.n, st.exit = n, &ui.Motion{}
	}
	dir := float32(1)
	if !st.up {
		dir = -1
	}
	chars := []rune(text)
	// 按行裁剪，使滚出的字符不可见。
	ui.Row(c).ClipY().Children(func() {
		for i, ch := range chars {
			// 按从右向左的位置标识字符槽，保持个位始终在末尾。
			k := len(chars) - 1 - i
			roll := ui.Animation{Spring: ui.SpringOptions{Duration: 420 * time.Millisecond, Bounce: 0.15}, Delay: time.Duration(k) * 30 * time.Millisecond}
			slot := ui.Box(c.Key(k)).Transition(ui.ElementTransition{
				Animation: &roll, Size: true,
				Enter: &ui.Motion{Y: dir * rollLine, Collapse: true},
				Exit:  &ui.Motion{Collapse: true},
			})
			slot.Children(func() {
				ui.Text(c.Key(ch), string(ch)).FontSize(13).FontWeight(600).FontFeatures("tnum").TextColor(fg).
					Transition(ui.ElementTransition{Animation: &roll, Colors: true, Enter: &ui.Motion{Y: dir * rollLine}, Exit: st.exit})
			})
		}
	})
}

// count 按当前语言缩写计数。
func count(n int) string { return i18n.Count(n) }

// commentsPane 滚动加载评论，音源支持时提供输入框。
func (a *app) commentsPane(c *ui.Context, tr *music.Track) {
	cs := a.commentsFor(tr)
	if len(cs.list) == 0 {
		if cs.loading || !cs.loaded && cs.err == "" {
			ui.Column(c).Grow(1).Padding(4, 8, 0, 0).Gap(2).Children(func() {
				s := npShimmer(c)
				s.text(c, 13, 1.3).Width(56).Margin(18, 12, 6, 12)
				commentSkeleton(c, s, 6)
			})
			return
		}
		ui.Column(c).Grow(1).Center().Gap(14).Children(func() {
			switch {
			case cs.err != "":
				ui.Text(c, cs.err).FontSize(15).TextColor(white.Alpha(0.5))
				if pillButton(c.Key("retry"), iconComment, T("Retry"), white.Alpha(0.14), white).Clicked() {
					a.loadComments()
				}
			default:
				ui.Icon(c, iconComment).Size(40, 40).TextColor(white.Alpha(0.3))
				ui.Text(c, T("No comments yet")).FontSize(17).FontWeight(600).TextColor(white.Alpha(0.45))
			}
		})
		return
	}
	now := c.Now()
	scroll := ui.Scroll(c.Key("comments")).Grow(1).TrackScroll(&cs.scroll).Padding(4, 8, 48, 0)
	var end ui.Rect
	scroll.Children(func() {
		ui.Column(c).Gap(2).Children(func() {
			for i := range cs.list {
				a.commentRow(c.Key(cs.list[i].ID), &cs.list[i], now)
			}
			if cs.loading {
				commentSkeleton(c.Key("more"), npShimmer(c), 2)
			}
			ui.Row(c.Key("foot")).Height(56).Center().Children(func() {
				switch {
				case cs.loading:
				case cs.err != "":
					retry := ui.ButtonBase(c.Key("retry")).Padding(6, 14).Radius(999).Background(white.Alpha(0.1)).Label(T("Retry"))
					retry.Children(func() {
						ui.Text(c, T("Couldn't load. Click to try again.")).FontSize(12.5).TextColor(white.Alpha(0.7))
					})
					if retry.Clicked() {
						a.loadComments()
					}
				case !cs.more:
					ui.Text(c, T("That's all the comments")).FontSize(12).TextColor(white.Alpha(0.35))
				}
			})
			end = ui.Box(c.Key("end")).Height(0).Bounds()
		})
	})
	// 列表底部距视口一屏以内时预载下一页。
	if box := scroll.Bounds(); cs.more && !cs.loading && cs.err == "" && end.W > 0 && end.Y < box.Y+box.H*2 {
		a.loadComments()
	}
}

func (a *app) commentRow(c *ui.Context, cm *music.Comment, now time.Time) {
	ui.Row(c).Padding(12).Gap(12).Radius(12).AlignItems(ui.Start).Children(func() {
		a.avatar(c, cm.AvatarURL, 34, white.Alpha(0.1))
		ui.Column(c).Grow(1).Shrink(1).MinWidth(0).Gap(6).Children(func() {
			ui.Row(c).Gap(8).AlignItems(ui.Center).Children(func() {
				ui.Text(c, cm.Author).FontSize(13).FontWeight(600).TextColor(white.Alpha(0.6)).SingleLine().Shrink(1).MinWidth(0)
				ui.Spacer(c)
				a.commentLike(c.Key("like"), cm)
			})
			ui.Text(c, cm.Text).FontSize(15).LineHeight(1.55).TextColor(white.Alpha(0.92))
			if cm.Time > 0 {
				ui.Text(c, i18n.Ago(time.UnixMilli(cm.Time), now)).FontSize(11.5).TextColor(white.Alpha(0.38))
			}
		})
	})
}

// commentLike 按音源能力显示点赞按钮与计数，已点赞显示红色。
func (a *app) commentLike(c *ui.Context, cm *music.Comment) {
	can := a.comments.lib.can("likeComment")
	if !can && cm.Likes == 0 {
		return
	}
	label, fg := T("Like"), white.Alpha(0.42)
	if cm.Liked {
		label, fg = T("Unlike"), a.pal.accent
	}
	b := ui.ButtonBase(c).Gap(4).Padding(3, 6).Margin(-3, -6).Radius(999).AlignItems(ui.Center).FocusRing(false).Label(label).Disabled(!can)
	if b.Hovered() && !cm.Liked && can {
		fg = white.Alpha(0.75)
	}
	b.TextColor(b.AnimateColor("fg", fg, ui.Animation{Duration: 120 * time.Millisecond}))
	b.Children(func() {
		icon := iconThumb
		if cm.Liked {
			icon = iconThumbFill
		}
		ui.Icon(c, icon).Size(13, 13)
		if cm.Likes > 0 {
			ui.Text(c, count(cm.Likes)).FontSize(12).FontFeatures("tnum")
		}
	})
	if b.Clicked() {
		a.toggleCommentLike(cm.ID)
	}
}

// toggleCommentLike 立即切换点赞和计数，失败回滚，未登录则提示登录。
func (a *app) toggleCommentLike(id string) {
	cs := &a.comments
	lib := cs.lib
	if lib.signedOut() {
		a.promptSignIn(lib)
		return
	}
	track, trackID, like := cs.track, cs.id, true
	if cm := cs.find(id); cm != nil {
		like = !cm.Liked
	}
	cs.setLiked(id, like)
	go func() {
		err := lib.src.LikeComment(trackID, id, like)
		a.post(func() {
			if err != nil && cs.track == track {
				cs.setLiked(id, !like)
				a.actionFailed(lib, err, T("That didn't work. Try again later."))
			}
		})
	}()
}

// find 按评论 ID 查找，找不到返回 nil。
func (cs *commentState) find(id string) *music.Comment {
	for i := range cs.list {
		if cs.list[i].ID == id {
			return &cs.list[i]
		}
	}
	return nil
}

// setLiked 同步点赞状态与计数。
func (cs *commentState) setLiked(id string, like bool) {
	if cm := cs.find(id); cm != nil && cm.Liked != like {
		cm.Liked = like
		if like {
			cm.Likes++
		} else {
			cm.Likes = max(cm.Likes-1, 0)
		}
	}
}
