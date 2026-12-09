package player

import (
	"reflect"
	"slices"
	"testing"
	"time"

	"github.com/YisuCoder/Lite-Music/internal/music"
)

// 插入单曲后下一首继续原来的后续队列，并复用已提前请求的音频。
func TestPlayQueuedTrackContinuesQueue(t *testing.T) {
	p, ch, src, q := servedQueue(t, "a", "b", "c")
	p.PlayQueue(q, 0)
	settle(t, ch, p)
	ahead := p.ahead
	if ahead == nil || ahead.id != "b" {
		t.Fatal("b was not requested ahead")
	}
	<-ahead.done
	picked := music.Track{ID: "picked", Source: "s"}
	p.PlayQueuedTrack(picked)
	settle(t, ch, p)
	if !reflect.DeepEqual(p.queue, append(q, picked)) || !slices.Equal(p.order, []int{0, 3, 1, 2}) || p.at != 1 {
		t.Fatalf("queue %v, order %v, at %d", p.queue, p.order, p.at)
	}
	if p.Current().ID != "picked" || !p.Playing() || p.Err() != "" {
		t.Fatalf("current %v, playing %v, err %q", p.Current(), p.Playing(), p.Err())
	}
	if p.ahead != ahead {
		t.Fatal("discarded the original next song's audio")
	}
	p.Next()
	settle(t, ch, p)
	if p.Current().ID != "b" || !p.Playing() || p.Err() != "" {
		t.Fatalf("next %v, playing %v, err %q", p.Current(), p.Playing(), p.Err())
	}
	if n := src.count(src.asked, "b"); n != 1 {
		t.Fatalf("requested b %d times", n)
	}
}

// 点选已有歌曲复用原曲目和位置，不重复追加或重排队列。
func TestPlayQueuedTrackReusesExisting(t *testing.T) {
	p, ch, q := pickyQueue()
	defer p.stop()
	p.Cue(q)
	p.Hold(30 * time.Second)
	p.PlayQueuedTrack(music.Track{ID: "c", Source: "s", Name: "replacement"})
	settle(t, ch, p)
	if !reflect.DeepEqual(p.queue, q) || !slices.Equal(p.order, []int{0, 1, 2}) || p.at != 2 {
		t.Fatalf("queue %v, order %v, at %d", p.queue, p.order, p.at)
	}
	if !reflect.DeepEqual(*p.Current(), q[2]) || !p.Playing() || p.Err() != "" {
		t.Fatalf("current %v, playing %v, err %q", p.Current(), p.Playing(), p.Err())
	}
}

// 点击当前歌曲保留正在加载或已暂停音频的进度，不重新加载或跳回开头。
func TestPlayQueuedTrackKeepsCurrentPosition(t *testing.T) {
	p, ch, q := pickyQueue()
	defer p.stop()
	p.PlayQueuedTrack(q[0])
	p.Seek(2 * time.Second)
	gen := p.gen
	p.PlayQueuedTrack(q[0])
	if p.gen != gen || p.Position() != 2*time.Second || !p.Loading() {
		t.Fatalf("loading click: gen %d, position %v, loading %v", p.gen, p.Position(), p.Loading())
	}
	settle(t, ch, p)
	p.out.Pause()
	p.playing = false
	p.Seek(time.Second)
	out := p.out
	p.PlayQueuedTrack(q[0])
	if p.gen != gen || p.out != out || p.Position() < time.Second || !p.Playing() {
		t.Fatalf("paused click: gen %d, same audio %v, position %v, playing %v", p.gen, p.out == out, p.Position(), p.Playing())
	}
	p.PlayQueuedTrack(q[0])
	if p.gen != gen || p.out != out || p.Position() < time.Second {
		t.Fatal("playing click reloaded or reset the current song")
	}
	// TogglePlay 会在临近结尾时从头播放，点选当前曲目必须保留此处的进度。
	p.out.Pause()
	p.playing = false
	from := p.out.Duration() - time.Second
	p.Seek(from)
	p.PlayQueuedTrack(q[0])
	if p.gen != gen || p.out != out || p.Position() < from || !p.Playing() {
		t.Fatalf("near-end click: gen %d, position %v, expected at least %v", p.gen, p.Position(), from)
	}
}

// 不同音源的相同 ID 是两首歌曲，点选时不会错误复用另一音源。
func TestPlayQueuedTrackSeparatesSources(t *testing.T) {
	p, ch, q := pickyQueue()
	defer p.stop()
	p.Cue(q)
	picked := music.Track{ID: "a", Source: "other"}
	p.PlayQueuedTrack(picked)
	settle(t, ch, p)
	if len(p.queue) != 4 || !reflect.DeepEqual(p.queue[3], picked) || !reflect.DeepEqual(*p.Current(), picked) || p.at != 1 || p.order[1] != 3 {
		t.Fatalf("queue %v, order %v, current %v", p.queue, p.order, p.Current())
	}
	if !p.Playing() || p.Err() != "" {
		t.Fatalf("playing %v, err %q", p.Playing(), p.Err())
	}
}

// 空队列点选单曲会建立有效的队列和播放位置，包括零值播放器的初始位置。
func TestPlayQueuedTrackEmpty(t *testing.T) {
	for _, at := range []int{-1, 0} {
		t.Run(map[int]string{-1: "new", 0: "zero"}[at], func(t *testing.T) {
			p, ch, q := pickyQueue()
			defer p.stop()
			p.at = at
			p.PlayQueuedTrack(q[0])
			settle(t, ch, p)
			if !reflect.DeepEqual(p.queue, q[:1]) || !slices.Equal(p.order, []int{0}) || p.at != 0 || !reflect.DeepEqual(*p.Current(), q[0]) || !p.Playing() {
				t.Fatalf("queue %v, order %v, at %d, current %v", p.queue, p.order, p.at, p.Current())
			}
		})
	}
}

// 随机播放中插入歌曲保留实际顺序及循环设置，保存后可恢复并继续原后续曲目。
func TestPlayQueuedTrackShuffleSession(t *testing.T) {
	p, ch, q := pickyQueue()
	defer p.stop()
	p.Cue(q)
	p.order, p.at = []int{2, 0, 1}, 1
	p.track = &p.queue[0]
	p.shuffle, p.repeat = true, RepeatAll
	picked := music.Track{ID: "c", Source: "other"}
	p.PlayQueuedTrack(picked)
	settle(t, ch, p)
	if !slices.Equal(p.order, []int{2, 0, 3, 1}) || p.at != 2 || !p.Shuffle() || p.Repeat() != RepeatAll {
		t.Fatalf("order %v, at %d, shuffle %v, repeat %v", p.order, p.at, p.Shuffle(), p.Repeat())
	}
	session, ok := p.Session()
	if !ok {
		t.Fatal("no session")
	}
	restored, posts, _ := pickyQueue()
	defer restored.stop()
	restored.Restore(session)
	settle(t, posts, restored)
	if restored.Current() == nil || !reflect.DeepEqual(*restored.Current(), picked) || restored.Playing() || !restored.Shuffle() || restored.Repeat() != RepeatAll || !slices.Equal(restored.order, p.order) {
		t.Fatalf("restored current %v, order %v, playing %v", restored.Current(), restored.order, restored.Playing())
	}
	// b 不可用；将其换成可播放的音源，以验证下一首确实定位到原来的 b。
	restored.Source = func(string) music.Source { return picky{ok: map[string]bool{"b": true}} }
	restored.Next()
	settle(t, posts, restored)
	if restored.Current().ID != "b" || restored.at != 3 || !restored.Playing() {
		t.Fatalf("next %v at %d, playing %v", restored.Current(), restored.at, restored.Playing())
	}
}

// 手动选歌结束电台但保留后续队列，正在等待的旧 feed 不能再补歌或切歌。
func TestPlayQueuedTrackInvalidatesRadioFeed(t *testing.T) {
	for _, existing := range []bool{false, true} {
		name := "insert"
		if existing {
			name = "current"
		}
		t.Run(name, func(t *testing.T) {
			p, ch, q := pickyQueue()
			defer p.stop()
			p.Cue(q[:2])
			p.Hold(12 * time.Second)
			var deliver func([]music.Track)
			asked := 0
			p.AttachRadio("station", func(got func([]music.Track)) { asked++; deliver = got })
			if deliver == nil {
				t.Fatal("no pending feed")
			}
			p.awaiting = true
			picked := q[2]
			if existing {
				picked = q[0]
			}
			p.PlayQueuedTrack(picked)
			if !existing {
				settle(t, ch, p)
			}
			before := slices.Clone(p.queue)
			gen, at := p.gen, p.at
			deliver([]music.Track{{ID: "late", Source: "s"}})
			p.refill()
			if p.Radio() != "" || p.feed != nil || p.feeding || p.awaiting || asked != 1 || !reflect.DeepEqual(before, p.queue) || p.gen != gen || p.at != at {
				t.Fatalf("old radio changed playback: queue %v, at %d, gen %d, asked %d", p.queue, p.at, p.gen, asked)
			}
			if len(p.queue) < 2 || !reflect.DeepEqual(p.queue[1], q[1]) || !reflect.DeepEqual(*p.Current(), picked) {
				t.Fatalf("lost queued songs: %v, current %v", p.queue, p.Current())
			}
		})
	}
}

// 点选不可用歌曲时停留说明原因，旧加载失败的回调也不能覆盖新选的歌曲。
func TestPlayQueuedTrackUnavailableAndStaleLoad(t *testing.T) {
	p, ch, q := pickyQueue()
	defer p.stop()
	p.Cue(q[:1])
	p.PlayQueuedTrack(q[1])
	settle(t, ch, p)
	if !reflect.DeepEqual(*p.Current(), q[1]) || p.Playing() || p.Err() == "" || p.at != 1 {
		t.Fatalf("unavailable current %v, playing %v, err %q", p.Current(), p.Playing(), p.Err())
	}
	// 等待此前的歌词回调，确保接下来的两个任务属于本次 b 的加载。
	for !p.lyricsLoaded {
		next(t, ch)
	}
	p.PlayQueuedTrack(q[1])
	old := make([]func(), 0, 2)
	for range 2 {
		select {
		case fn := <-ch:
			old = append(old, fn)
		case <-time.After(2 * time.Second):
			t.Fatal("old load did not post its results")
		}
	}
	p.PlayQueuedTrack(q[0])
	for _, fn := range old {
		fn()
	}
	if !reflect.DeepEqual(*p.Current(), q[0]) || !p.Loading() || p.Err() != "" {
		t.Fatalf("stale load changed current %v, loading %v, err %q", p.Current(), p.Loading(), p.Err())
	}
	settle(t, ch, p)
	if !reflect.DeepEqual(*p.Current(), q[0]) || !p.Playing() || p.Err() != "" {
		t.Fatalf("current %v, playing %v, err %q", p.Current(), p.Playing(), p.Err())
	}
}
