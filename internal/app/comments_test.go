package app

import (
	"errors"
	"testing"
	"time"

	"github.com/egoist/mygo/ui"

	"github.com/YisuCoder/Lite-Music/internal/music"
)

// commentsApp 创建含一条评论的播放页并收集主线程任务，避开心形动画对点赞按钮的遮挡。
func commentsApp(t *testing.T) (*app, *ui.Tester, chan func()) {
	a := newTestApp()
	ch := posts(a)
	without(a, "like", "isLiked")
	a.account = &music.Account{ID: "1"}
	a.pl.Cue([]music.Track{song("2", "二")})
	a.pl.SetLyrics(nil)
	a.comments = commentState{track: "\x002", lib: a.library, id: "2", loaded: true, total: 1, list: []music.Comment{{ID: "9", Text: "好听", Likes: 41}}}
	a.nowPlaying, a.npPane = true, paneComments
	tt := newTester(t, a.view, 1200, 800)
	tt.Advance(time.Second)
	tt.Frame()
	return a, tt, ch
}

// 新歌评论加载时保留旧计数用于滚动过渡，确认无评论后再移除。
func TestCommentCountHoldsWhileLoading(t *testing.T) {
	a, tt, _ := coverApp(t)
	a.comments = commentState{track: "\x002", lib: a.library, id: "2", loaded: true, total: 128}
	a.modelChanged()
	tt.Frame()
	a.pl.Next()
	a.comments = commentState{track: "\x003", lib: a.library, id: "3", loading: true}
	a.playChanged()
	a.modelChanged()
	tt.Frame()
	if a.tabCount.n != 128 {
		t.Fatalf("the count went to %d as the next song's loads", a.tabCount.n)
	}
	a.comments.loading, a.comments.loaded, a.comments.total = false, true, 96
	a.modelChanged()
	tt.Frame()
	if a.tabCount.n != 96 {
		t.Errorf("the count is %d once loaded", a.tabCount.n)
	}
	a.pl.Next()
	a.comments = commentState{track: "\x001", lib: a.library, id: "1", loaded: true}
	a.playChanged()
	a.modelChanged()
	tt.Advance(time.Second)
	tt.Frame()
	if a.tabCount.n != 0 {
		t.Errorf("a song without comments counts %d", a.tabCount.n)
	}
}

// 节目评论显示在简介旁的独立标签中，后续帧保留所选标签。
func TestEpisodeComments(t *testing.T) {
	asked := make(chan string, 4)
	a := newTestApp()
	fake(a).comments = func(track string, offset int) (*music.CommentPage, error) {
		asked <- track
		return &music.CommentPage{}, nil
	}
	a.pl.Cue([]music.Track{{ID: "13", Name: "第一期", ShowID: "5", Duration: 600000}})
	a.pl.SetLyrics(nil)
	a.nowPlaying = true
	tt := newTester(t, a.view, 1200, 800)
	tt.Advance(time.Second)
	tt.Frame()
	if track := wait(t, asked, "the comments"); track != "13" {
		t.Fatalf("asked for the comments of %s", track)
	}
	if a.npPane != paneShow {
		t.Fatalf("opened on pane %d", a.npPane)
	}
	if err := tt.Click("Comments"); err != nil {
		t.Fatal(err)
	}
	tt.Advance(time.Second)
	tt.Frame()
	if a.npPane != paneComments {
		t.Errorf("on pane %d", a.npPane)
	}
}

// 评论点赞立即更新计数并请求音源，再次点击取消点赞。
func TestLikeComment(t *testing.T) {
	type call struct {
		track, id string
		like      bool
	}
	calls := make(chan call, 4)
	a, tt, _ := commentsApp(t)
	fake(a).likeComment = func(track, id string, like bool) error { calls <- call{track, id, like}; return nil }
	if err := tt.Click("Like"); err != nil {
		t.Fatal(err)
	}
	if c := wait(t, calls, "the like"); c != (call{"2", "9", true}) {
		t.Errorf("asked the source for %+v", c)
	}
	if cm := a.comments.list[0]; !cm.Liked || cm.Likes != 42 {
		t.Fatalf("liked %v by %d", cm.Liked, cm.Likes)
	}
	tt.Frame()
	if err := tt.Click("Unlike"); err != nil {
		t.Fatal(err)
	}
	if c := wait(t, calls, "the unlike"); c.like {
		t.Error("liked again")
	}
	if cm := a.comments.list[0]; cm.Liked || cm.Likes != 41 {
		t.Errorf("unliked: liked %v by %d", cm.Liked, cm.Likes)
	}
}

// 音源拒绝点赞时回滚并提示。
func TestLikeCommentGoesBack(t *testing.T) {
	a, tt, ch := commentsApp(t)
	fake(a).likeComment = func(string, string, bool) error { return errors.New("offline") }
	if err := tt.Click("Like"); err != nil {
		t.Fatal(err)
	}
	if !a.comments.list[0].Liked {
		t.Fatal("not liked at once")
	}
	runPost(t, ch)
	if cm := a.comments.list[0]; cm.Liked || cm.Likes != 41 || a.toast == "" {
		t.Errorf("liked %v by %d, toast %q", cm.Liked, cm.Likes, a.toast)
	}
}

// 滚动到底部后续载评论，过滤因新评论插入导致的分页重复项。
func TestCommentPagesOverlap(t *testing.T) {
	asked := make(chan int, 4)
	a := newTestApp()
	ch := posts(a)
	without(a, "like", "isLiked")
	fake(a).comments = func(_ string, offset int) (*music.CommentPage, error) {
		asked <- offset
		if offset == 0 {
			return &music.CommentPage{Comments: []music.Comment{{ID: "1", Text: "一"}, {ID: "2", Text: "二"}}, More: true, Total: 3}, nil
		}
		return &music.CommentPage{Comments: []music.Comment{{ID: "2", Text: "二"}, {ID: "3", Text: "三"}}, Total: 3}, nil
	}
	a.pl.Cue([]music.Track{song("7", "宝船")})
	a.pl.SetLyrics(nil)
	a.nowPlaying, a.npPane = true, paneComments
	tt := newTester(t, a.view, 1200, 800)
	tt.Frame()
	if got := wait(t, asked, "the first page"); got != 0 {
		t.Fatalf("asked from %d", got)
	}
	runPost(t, ch)
	settled(tt)
	if got := wait(t, asked, "the next page"); got != 2 {
		t.Fatalf("asked from %d", got)
	}
	runPost(t, ch)
	settled(tt)
	var ids []string
	for _, cm := range a.comments.list {
		ids = append(ids, cm.ID)
	}
	if len(ids) != 3 || ids[0] != "1" || ids[1] != "2" || ids[2] != "3" || len(asked) > 0 {
		t.Errorf("listed %v, %d more asked", ids, len(asked))
	}
}

func TestArcCommentsStateReadOnly(t *testing.T) {
	note := T("Comments are read-only in this app.")
	empty := arcNPComments("empty")
	et := newTester(t, empty.view, 880, 580)
	settled(et)
	if !et.HasText(note) {
		t.Fatalf("empty comments lack read-only note: %q", et.Texts())
	}
	list := arcNPComments("list")
	list.comments.more = false
	list.comments.total = len(list.comments.list)
	lt := newTester(t, list.view, 1180, 780)
	settled(lt)
	if !lt.HasText(note) {
		t.Fatalf("comment list foot lacks read-only note: %q", lt.Texts())
	}
}
