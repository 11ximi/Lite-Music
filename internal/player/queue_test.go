package player

import (
	"reflect"
	"slices"
	"testing"
	"time"

	"github.com/YisuCoder/Lite-Music/internal/music"
)

func queuedIDs(p *Player) []string {
	ids := make([]string, len(p.order))
	for row, i := range p.order {
		ids[row] = p.queue[i].ID
	}
	return ids
}

func validQueue(t *testing.T, p *Player) {
	t.Helper()
	if len(p.queue) != len(p.order) {
		t.Fatalf("queue has %d tracks, order has %d", len(p.queue), len(p.order))
	}
	seen := make([]bool, len(p.queue))
	for _, i := range p.order {
		if i < 0 || i >= len(seen) || seen[i] {
			t.Fatalf("invalid permutation %v", p.order)
		}
		seen[i] = true
	}
	if p.at < 0 || p.at >= len(p.order) || !reflect.DeepEqual(*p.Current(), p.queue[p.order[p.at]]) {
		t.Fatalf("current %v, at %d, order %v", p.Current(), p.at, p.order)
	}
}

// 随机顺序中的插入、调序和移除按可见行生效，下一首播放编辑后的歌曲。
func TestQueueEditsFollowPlayOrder(t *testing.T) {
	p, ch, _, q := servedQueue(t, "a", "b", "c", "d", "e")
	p.Cue(q)
	p.order, p.at, p.track = []int{4, 2, 0, 3, 1}, 1, &q[2]
	p.shuffle, p.repeat = true, RepeatAll
	if !p.Enqueue(music.Track{ID: "x", Source: "s"}, true) ||
		!p.MoveUpcoming(4, -1) || !p.RemoveUpcoming(2) {
		t.Fatal("valid edits rejected")
	}
	if got := queuedIDs(p); !slices.Equal(got, []string{"e", "c", "d", "a", "b"}) {
		t.Fatalf("play order %v", got)
	}
	validQueue(t, p)
	if !p.Shuffle() || p.Repeat() != RepeatAll {
		t.Fatal("changed playback modes")
	}
	p.Next()
	settle(t, ch, p)
	if p.Current().ID != "d" || p.Err() != "" {
		t.Fatalf("next %v, err %q", p.Current(), p.Err())
	}
}

// 排队按音源及 ID 去重，下一首请求可移动历史或待播歌曲，但不移动或重启当前曲目。
func TestQueueEnqueueDeduplicates(t *testing.T) {
	p := &Player{at: -1}
	q := []music.Track{{ID: "a", Source: "s"}, {ID: "b", Source: "s"}, {ID: "c", Source: "s"}, {ID: "d", Source: "s"}}
	p.Cue(q)
	p.at, p.track = 1, &q[1]
	if p.Enqueue(music.Track{ID: "c", Source: "s"}, true) || p.Enqueue(q[1], true) {
		t.Fatal("duplicate next edit succeeded")
	}
	if !p.Enqueue(q[3], true) {
		t.Fatal("existing upcoming song was not moved next")
	}
	if got := queuedIDs(p); !slices.Equal(got, []string{"a", "b", "d", "c"}) {
		t.Fatalf("moved order %v", got)
	}
	if !p.Enqueue(q[0], true) {
		t.Fatal("played song was not moved next")
	}
	if got := queuedIDs(p); !slices.Equal(got, []string{"b", "a", "d", "c"}) || p.at != 0 || p.track != &q[1] {
		t.Fatalf("history order %v, at %d, same current %v", got, p.at, p.track == &q[1])
	}
	if p.Enqueue(music.Track{ID: "a", Source: "s"}, false) {
		t.Fatal("appending a queued song succeeded")
	}
	if p.Enqueue(music.Track{ID: "z", Source: "s", Unavailable: true}, true) {
		t.Fatal("queued an unavailable song")
	}
	if !p.Enqueue(music.Track{ID: "a", Source: "other"}, false) || p.queue[len(p.queue)-1].Source != "other" {
		t.Fatal("treated another source's song as a duplicate")
	}
	if p.Enqueue(q[1], true) {
		t.Fatal("moved the current song")
	}
	validQueue(t, p)
}

// 空队列排队会建立暂停的队列和当前曲目，不开始播放。
func TestQueueEnqueueEmpty(t *testing.T) {
	for _, at := range []int{-1, 0} {
		p := &Player{at: at}
		if !p.Enqueue(music.Track{ID: "a", Source: "s"}, false) {
			t.Fatalf("at %d: empty enqueue rejected", at)
		}
		if !slices.Equal(p.order, []int{0}) || p.at != 0 || p.Playing() || p.Ready() || p.Current() == nil || p.Current().ID != "a" || p.Position() != 0 || p.Err() != "" {
			t.Fatalf("at %d: order %v, at %d, playing %v, ready %v", at, p.order, p.at, p.Playing(), p.Ready())
		}
		if !p.Enqueue(music.Track{ID: "b", Source: "s"}, false) || !slices.Equal(p.order, []int{0, 1}) {
			t.Fatalf("at %d: append left order %v", at, p.order)
		}
		validQueue(t, p)
	}
}

// 排队编辑保留正在加载或暂停歌曲的指针、进度、播放意图和加载代次。
func TestQueueEditsKeepCurrent(t *testing.T) {
	p, ch, q := pickyQueue()
	defer p.stop()
	p.PlayQueue(q, 0)
	gen := p.gen
	p.Seek(2 * time.Second)
	if !p.Enqueue(music.Track{ID: "x", Source: "s"}, true) || !p.RemoveUpcoming(1) {
		t.Fatal("loading edits rejected")
	}
	if p.gen != gen || p.Position() != 2*time.Second || !p.Loading() || !p.Playing() || !reflect.DeepEqual(*p.track, q[0]) {
		t.Fatalf("loading: gen %d, position %v, loading %v, playing %v, current %v", p.gen, p.Position(), p.Loading(), p.Playing(), p.Current())
	}
	settle(t, ch, p)
	out := p.out
	p.out.Pause()
	p.playing = false
	p.Seek(2 * time.Second)
	p.Enqueue(music.Track{ID: "x", Source: "s"}, true)
	p.RemoveUpcoming(1)
	if p.gen != gen || p.out != out || p.Position() < 2*time.Second || p.Playing() {
		t.Fatalf("paused: gen %d, position %v, playing %v, same audio %v", p.gen, p.Position(), p.Playing(), p.out == out)
	}
	if !reflect.DeepEqual(*p.Current(), q[0]) {
		t.Fatalf("current %v", p.Current())
	}
	validQueue(t, p)
}

// 清除只移除当前之后的歌曲并保留历史；电台和空待播队列拒绝编辑。
func TestQueueClearAndBounds(t *testing.T) {
	p := &Player{at: -1}
	q := []music.Track{{ID: "a", Source: "s"}, {ID: "b", Source: "s"}, {ID: "c", Source: "s"}, {ID: "d", Source: "s"}}
	p.Cue(q)
	p.at, p.track = 1, &q[1]
	if p.RemoveUpcoming(0) || p.RemoveUpcoming(1) || p.RemoveUpcoming(4) || p.MoveUpcoming(0, 1) || p.MoveUpcoming(1, 1) ||
		p.MoveUpcoming(2, 2) || p.MoveUpcoming(3, 1) {
		t.Fatal("edited current, history or outside the order")
	}
	if !p.ClearUpcoming() {
		t.Fatal("clear rejected")
	}
	if got := queuedIDs(p); !slices.Equal(got, []string{"a", "b"}) || p.Current().ID != "b" || p.ClearUpcoming() {
		t.Fatalf("cleared order %v, current %v", got, p.Current())
	}
	validQueue(t, p)

	empty := &Player{at: -1}
	if empty.ClearUpcoming() {
		t.Fatal("cleared an empty queue")
	}
	radio := &Player{at: -1}
	radio.Cue(q)
	radio.AttachRadio("station", func(func([]music.Track)) {})
	for _, edit := range []func() bool{
		func() bool { return radio.Enqueue(music.Track{ID: "x", Source: "s"}, true) },
		func() bool { return radio.RemoveUpcoming(1) },
		func() bool { return radio.MoveUpcoming(2, -1) },
		radio.ClearUpcoming,
	} {
		if edit() {
			t.Fatal("edited a radio queue")
		}
	}
	if got := queuedIDs(radio); !slices.Equal(got, []string{"a", "b", "c", "d"}) {
		t.Fatalf("radio order %v", got)
	}
}

// 编辑后的随机顺序和队列在会话保存后仍为有效排列，恢复后下一首播放编辑后的歌曲。
func TestQueueSessionRestore(t *testing.T) {
	p, _, _, q := servedQueue(t, "a", "b", "c", "d")
	p.Cue(q)
	p.order, p.at, p.track = []int{2, 0, 3, 1}, 1, &q[0]
	p.shuffle, p.repeat = true, RepeatAll
	if !p.Enqueue(music.Track{ID: "x", Source: "s"}, true) || !p.RemoveUpcoming(3) || !p.MoveUpcoming(3, -1) {
		t.Fatal("session edits rejected")
	}
	if got := queuedIDs(p); !slices.Equal(got, []string{"c", "a", "b", "x"}) {
		t.Fatalf("order %v", got)
	}
	validQueue(t, p)
	session, ok := p.Session()
	if !ok {
		t.Fatal("no session")
	}
	for _, i := range session.Order {
		if i >= len(session.Queue) {
			t.Fatalf("session order %v points past queue %v", session.Order, session.Queue)
		}
	}
	restored, posts, _, _ := servedQueue(t, "a", "b", "c", "d")
	defer restored.stop()
	restored.Restore(session)
	settle(t, posts, restored)
	if restored.Playing() || !slices.Equal(restored.order, p.order) || !reflect.DeepEqual(restored.queue, p.queue) ||
		restored.Current().ID != "a" || !restored.Shuffle() || restored.Repeat() != RepeatAll {
		t.Fatalf("restored order %v, current %v, playing %v", restored.order, restored.Current(), restored.Playing())
	}
	restored.Next()
	settle(t, posts, restored)
	if restored.Current().ID != "b" {
		t.Fatalf("next after restore %v", restored.Current())
	}
	validQueue(t, restored)
}

// 队列编辑立即释放不再是下一曲的预取；过期预取不会让下一首切错歌或重复请求。
func TestQueueDropsStaleAhead(t *testing.T) {
	p, ch, src, q := servedQueue(t, "a", "b", "c", "d")
	p.PlayQueue(q, 0)
	settle(t, ch, p)
	old := p.ahead
	if old == nil || old.id != "b" {
		t.Fatalf("ahead %+v", old)
	}
	<-old.done
	if !p.Enqueue(q[2], true) {
		t.Fatal("moving c next rejected")
	}
	if p.ahead == old || p.ahead == nil || p.ahead.id != "c" {
		t.Fatalf("ahead %+v", p.ahead)
	}
	p.Next()
	settle(t, ch, p)
	if p.Current().ID != "c" || p.Err() != "" {
		t.Fatalf("next %v, err %q", p.Current(), p.Err())
	}
	if n := src.count(src.asked, "c"); n != 1 {
		t.Fatalf("requested c %d times instead of using its prefetch", n)
	}
}

// 成功编辑只在状态完整后通知一次；此前 Cue 的通知使首次入队重复回调并暴露旧播放状态。
func TestQueueChanged(t *testing.T) {
	p := &Player{at: -1, playing: true, loading: true, pending: time.Second, err: "offline"}
	changed := 0
	p.Changed = func() {
		changed++
		if p.Playing() || p.Loading() || p.Position() != 0 || p.Err() != "" {
			t.Errorf("notified before enqueue finished: playing=%v loading=%v pos=%v err=%q", p.Playing(), p.Loading(), p.Position(), p.Err())
		}
	}
	if !p.Enqueue(music.Track{ID: "a", Source: "s"}, false) || changed != 1 {
		t.Fatalf("enqueue: changed %d", changed)
	}
	if p.Enqueue(music.Track{ID: "a", Source: "s"}, false) || changed != 1 {
		t.Fatalf("duplicate: changed %d", changed)
	}
	if !p.Enqueue(music.Track{ID: "b", Source: "s"}, false) || changed != 2 {
		t.Fatalf("append: changed %d", changed)
	}
}
