package app

import (
	"errors"
	"slices"
	"time"

	"github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"

	"github.com/YisuCoder/Lite-Music/internal/i18n"
	"github.com/YisuCoder/Lite-Music/internal/music"
)

// commentState 保存当前歌曲或节目的分页评论。
type commentState struct {
	track    string // 评论所属音源和 ID
	lib      *library
	id       string // 曲目 ID
	list     []music.Comment
	total    int
	more     bool
	loaded   bool
	loading  bool
	err      string
	reported string // 已通过视口 Toast 提示过的错误，避免重复
	scroll   *ui.ScrollState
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
	a.modelChanged()
	go func() {
		page, err := answered(lib.src.Comments(id, offset))
		a.post(func() {
			if cs.track != track {
				return
			}
			cs.loading = false
			if err != nil {
				cs.err = a.problem(lib, err, T("Couldn't load the comments"))
				if cs.err != "" && cs.err != cs.reported && !errors.Is(err, music.ErrSignIn) && !errors.Is(err, music.ErrSetup) {
					cs.reported = cs.err
					a.showToast(cs.err, true)
				}
				return
			}
			cs.loaded = true
			cs.reported = ""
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
	n  int
	up bool // 上次变化时是否增大
}

// rollLine 是单字符滚动距离，约等于标签行高。
const rollLine = 16

// rollCount 按位滚动变化的数字，增大向上、减小向下，未变化的位保持不动。
func rollCount(st *rollState, countFn func() int, fgFn func() style.Color, scale float32) {
	textMemo := ui.NewMemo(func() string {
		n := countFn()
		if n != st.n {
			st.up = n > st.n
			st.n = n
		}
		if n <= 0 {
			return ""
		}
		return " " + count(n)
	})
	slotsMemo := ui.NewMemoFunc(func() []int {
		n := len([]rune(textMemo.Get()))
		out := make([]int, n)
		for i := range n {
			// 按从右向左的位置标识字符槽，保持个位始终在末尾。
			out[i] = n - 1 - i
		}
		return out
	}, slices.Equal)
	line := rollLine * scale
	// 按行裁剪，使滚出的字符不可见。
	ui.Row().Style(style.Overflow(style.ClipY)).Children(func() {
		ui.For(slotsMemo, func(k int) int { return k }, func(k int) {
			roll := ui.Animation{Spring: ui.SpringOptions{Duration: 420 * time.Millisecond, Bounce: 0.15}, Delay: time.Duration(k) * 30 * time.Millisecond}
			dir := float32(1)
			if !st.up {
				dir = -1
			}
			slot := ui.Box().Key(k).Style(
				ui.Animate(&ui.Transition{Animation: roll, Size: true, Pose: true, Opacity: true}),
				style.Enter(style.Y(dir*line), style.Collapse(true), style.Opacity(0)),
				style.Exit(style.Collapse(true), style.Opacity(0)),
			).ChildExit(style.Dynamic(func() style.Attr {
				textMemo.Get()
				d := float32(1)
				if !st.up {
					d = -1
				}
				return style.Of(style.Y(-d*line), style.Opacity(0))
			}))
			slot.Children(func() {
				ui.DynamicOn(func() rune {
					chars := []rune(textMemo.Get())
					idx := len(chars) - 1 - k
					if idx < 0 || idx >= len(chars) {
						return 0
					}
					return chars[idx]
				}, func(ch rune) {
					if ch == 0 {
						return
					}
					d := float32(1)
					if !st.up {
						d = -1
					}
					ui.Text(string(ch)).Key(ch).Style(
						style.FontSize(libraryTextSize(13)), style.LineHeight(1.2), style.FontWeight(600), style.FontFeatures("tnum"),
						style.TextColor(fgFn),
						ui.Animate(&ui.Transition{Animation: roll, Colors: true, Pose: true, Opacity: true}),
						style.Enter(style.Y(d*line), style.Opacity(0)),
						style.Exit(style.Y(-d*line), style.Opacity(0)),
					)
				})
			})
		})
	})
}

// count 按当前语言缩写计数。
func count(n int) string { return i18n.Count(n) }

// commentsPane 滚动加载评论，音源支持时提供点赞。
func (a *app) commentsPane(tr *music.Track) {
	c := ui.Current()
	p := a.pal
	cs := a.commentsFor(tr)
	ui.DynamicOn(func() bool {
		a.watchModel()
		return len(cs.list) > 0
	}, func(hasList bool) {
		if !hasList {
			ui.DynamicOn(func() uint64 {
				return a.watchModel()
			}, func(uint64) {
				if cs.loading || !cs.loaded && cs.err == "" {
					ui.Column().Style(style.Grow(1), style.Padding(4, 8, 0, 0), style.Gap(2)).Children(func() {
						s := npShimmer()
						s.text(13, 1.3).Style(style.Width(56), style.Margin(18, 12, 6, 12))
						commentSkeleton(s, 6)
					})
					return
				}
				ui.Column().Style(style.Grow(1), style.Align(style.Center), style.Justify(style.Center), style.Padding(0, 16), style.Gap(14)).Children(func() {
					switch {
					case cs.err != "":
						ui.Text(cs.err).TooltipTruncated().Style(
							style.FontSize(libraryTextSize(15)), style.TextColor(p.accent),
							style.TextAlign(style.Center), style.MaxLines(3),
						)
						a.npActionButton(iconComment, T("Retry"), true, 14).Key("retry").OnClick(func() {
							a.loadComments()
						})
					default:
						ui.Icon(iconComment).Style(style.Width(40), style.Height(40), style.TextColor(p.muted))
						ui.Text(T("No comments yet")).Style(
							style.FontSize(libraryTextSize(17)), style.FontWeight(600), style.TextColor(p.muted),
						)
						ui.Text(T("Comments are read-only in this app.")).Style(
							style.FontSize(libraryTextSize(12.5)), style.TextColor(p.muted), style.TextAlign(style.Center),
						)
					}
				})
			})
			return
		}
		scrollState := ensureScroll(&cs.scroll)
		scroll := ui.ScrollView().Key("comments").Style(
			style.Grow(1), style.Padding(4, 8, 48, 0),
		).TrackScroll(scrollState)
		var endBox ui.Element
		scroll.Children(func() {
			ui.Column().Style(style.Gap(2)).Children(func() {
				ui.DynamicOn(func() uint64 {
					return a.watchModel()
				}, func(uint64) {
					now := c.Now()
					for i := range cs.list {
						a.commentRow(&cs.list[i], now)
					}
					if cs.loading {
						commentSkeleton(npShimmer(), 2)
					}
					ui.Row().Key("foot").Style(
						style.MinHeight(56), style.Padding(0, 4), style.Wrap(true),
						style.Align(style.Center), style.Justify(style.Center), style.Gap(8),
					).Children(func() {
						switch {
						case cs.loading:
						case cs.err != "":
							ui.Text(cs.err).TooltipTruncated().Style(
								style.MaxWidth(360), style.MaxLines(2), style.FontSize(libraryTextSize(12.5)),
								style.TextColor(p.accent),
							)
							a.npActionButton(iconComment, T("Retry"), false, 13).Key("retry").OnClick(func() {
								a.loadComments()
							})
						case !cs.more:
							ui.Row().Style(style.Gap(8), style.Justify(style.Center), style.Wrap(true), style.Align(style.Center)).Children(func() {
								ui.Text(T("That's all the comments")).Style(
									style.FontSize(libraryTextSize(12)), style.TextColor(p.muted),
								)
								ui.Text(T("Comments are read-only in this app.")).Style(
									style.FontSize(libraryTextSize(12)), style.TextColor(p.muted),
								)
							})
						}
					})
				})
				endBox = ui.Box().Key("end").Style(style.Width(style.Fill), style.Height(0))
			})
		})
		// 列表底部距视口一屏以内时预载下一页。
		var checkCancel func()
		ui.OnCleanup(func() {
			if checkCancel != nil {
				checkCancel()
				checkCancel = nil
			}
		})
		checkMore := func() {
			if !cs.more || cs.loading || cs.err != "" {
				return
			}
			box := scroll.Bounds()
			end := endBox.Bounds()
			if end.W > 0 && box.H > 0 && end.Y < box.Y+box.H*2 {
				a.loadComments()
			}
		}
		var scheduleCheck func(retries int)
		scheduleCheck = func(retries int) {
			if !cs.more || cs.loading || cs.err != "" {
				return
			}
			checkMore()
			if cs.more && !cs.loading && cs.err == "" && retries > 0 && (endBox.Bounds().W == 0 || scroll.Bounds().H == 0) {
				if checkCancel != nil {
					checkCancel()
				}
				checkCancel = c.After(time.Millisecond, func() {
					checkCancel = nil
					scheduleCheck(retries - 1)
				})
			}
		}
		untrack(func() { scheduleCheck(4) })
		type checkKey struct {
			rev uint64
			sz  ui.Size
			y   float32
		}
		ui.Watch(func() checkKey {
			return checkKey{rev: a.watchModel(), sz: c.Size().Get(), y: scrollState.Y()}
		}, func(_, _ checkKey) {
			scheduleCheck(4)
		})
	})
}

func (a *app) commentRow(cm *music.Comment, now time.Time) {
	p := a.pal
	ui.Row().Key(cm.ID).Style(style.Padding(12), style.Gap(12), style.Radius(12), style.Align(style.Start)).Children(func() {
		a.avatar(cm.AvatarURL, 34, p.surface)
		ui.Column().Style(style.Grow(1), style.Shrink(1), style.MinWidth(0), style.Gap(6)).Children(func() {
			ui.Row().Style(style.Gap(8), style.Align(style.Center)).Children(func() {
				ui.Text(cm.Author).TooltipTruncated().Style(
					style.FontSize(libraryTextSize(13)), style.FontWeight(600), style.TextColor(p.muted),
					style.SingleLine(true), style.Shrink(1), style.MinWidth(0),
				)
				ui.Spacer()
				a.commentLike(cm)
			})
			ui.Text(cm.Text).Style(
				style.FontSize(libraryTextSize(15)), style.LineHeight(1.55), style.TextColor(p.text),
			)
			if cm.Time > 0 {
				ui.Text(i18n.Ago(time.UnixMilli(cm.Time), now)).Style(
					style.FontSize(libraryTextSize(11.5)), style.TextColor(p.muted),
				)
			}
		})
	})
}

// commentLike 按音源能力显示点赞按钮与计数，已点赞显示强调色。
func (a *app) commentLike(cm *music.Comment) {
	p := a.pal
	can := a.comments.lib.can("likeComment")
	if !can && cm.Likes == 0 {
		return
	}
	label, fg := T("Like"), p.muted
	hoverFg := p.text
	if cm.Liked {
		label, fg, hoverFg = T("Unlike"), p.accent, p.accent
	} else if !can {
		hoverFg = fg
	}
	b := ui.ButtonBase().Key("like").Style(
		style.Gap(4), style.Padding(3, 6), style.Margin(-3, -6), style.Radius(6), style.Align(style.Center),
		style.TextColor(fg), style.Background(style.Transparent),
		style.Hover(style.Background(p.hover), style.TextColor(hoverFg)),
		style.Pressed(style.Background(p.press)),
		style.Disabled(style.Opacity(1)),
	).Label(label).Disabled(!can)
	b.Children(func() {
		icon := iconThumb
		if cm.Liked {
			icon = iconThumbFill
		}
		ui.Icon(icon).Style(style.Width(13), style.Height(13))
		if cm.Likes > 0 {
			ui.Text(count(cm.Likes)).Style(style.FontSize(libraryTextSize(12)), style.FontFeatures("tnum"))
		}
	})
	id := cm.ID
	b.OnClick(func() {
		a.toggleCommentLike(id)
	})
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
	a.modelChanged()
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
