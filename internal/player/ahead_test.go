package player

import (
	"net/http"
	"net/http/httptest"
	"os"
	"sync"
	"testing"
	"time"

	"github.com/YisuCoder/Lite-Music/internal/music"
)

// served 把每首曲目当作服务器上各自地址的歌曲返回（类似插件），
// 并统计音源与服务器的请求次数。
type served struct {
	nothing
	url string

	mu      sync.Mutex
	asked   map[string]int // 各曲目的 Stream 请求数
	fetched map[string]int // 各路径的请求数
}

func (s *served) Stream(id, _ string) (*music.Stream, error) {
	s.mu.Lock()
	s.asked[id]++
	s.mu.Unlock()
	return &music.Stream{URL: s.url + "/" + id, Type: "mp3"}, nil
}

func (s *served) count(of map[string]int, key string) int {
	s.mu.Lock()
	defer s.mu.Unlock()
	return of[key]
}

func servedQueue(t *testing.T, ids ...string) (*Player, chan func(), *served, []music.Track) {
	t.Helper()
	b, err := os.ReadFile("testdata/seek.mp3")
	if err != nil {
		t.Fatal(err)
	}
	src := &served{asked: map[string]int{}, fetched: map[string]int{}}
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		src.mu.Lock()
		src.fetched[r.URL.Path]++
		src.mu.Unlock()
		w.Write(b)
	}))
	t.Cleanup(srv.Close)
	src.url = srv.URL
	ch := make(chan func(), 64)
	p := New(func(fn func()) { ch <- fn })
	p.SetVolume(0)
	p.Source = func(string) music.Source { return src }
	t.Cleanup(p.stop)
	var q []music.Track
	for _, id := range ids {
		q = append(q, music.Track{ID: id, Source: "s"})
	}
	return p, ch, src, q
}

func eventually(t *testing.T, what string, cond func() bool) {
	t.Helper()
	for deadline := time.Now().Add(2 * time.Second); !cond(); time.Sleep(5 * time.Millisecond) {
		if time.Now().After(deadline) {
			t.Fatal(what)
		}
	}
}

// 当前歌曲开始播放后即请求下一首并在此期间下载；轮到它时直接播放，
// 音源只请求一次、地址只获取一次（插件的地址可能只允许请求一次）。
func TestNextSongComesInAhead(t *testing.T) {
	p, ch, src, q := servedQueue(t, "a", "b")
	p.PlayQueue(q, 0)
	settle(t, ch, p)
	eventually(t, "the next song didn't come in ahead", func() bool { return src.count(src.fetched, "/b") == 1 })
	p.Next()
	settle(t, ch, p)
	if p.Current().ID != "b" || p.Err() != "" || !p.Playing() {
		t.Fatalf("on %s, playing %v, err %q", p.Current().ID, p.Playing(), p.Err())
	}
	if asked, fetched := src.count(src.asked, "b"), src.count(src.fetched, "/b"); asked != 1 || fetched != 1 {
		t.Errorf("b asked for %d times, fetched %d", asked, fetched)
	}
}

// 提前请求的音频在不再是下一曲时释放：最后一首之后没有下一曲；
// 只有列表循环时最后一首的下一曲才是第一首。
func TestAheadFollowsWhatsNext(t *testing.T) {
	p, ch, src, q := servedQueue(t, "a", "b", "c")
	p.PlayQueue(q, 0)
	settle(t, ch, p)
	p.Jump(2)
	settle(t, ch, p)
	if p.ahead != nil {
		t.Errorf("still has %s ahead, after the last song", p.ahead.id)
	}
	p.CycleRepeat() // 切换到 RepeatAll
	p.Jump(1)
	settle(t, ch, p)
	p.Jump(2)
	settle(t, ch, p)
	if p.ahead == nil || p.ahead.id != "a" {
		t.Errorf("repeating, has %+v ahead", p.ahead)
	}
	// 一次是点选 c 时，另一次是 b 播放后提前请求 c。
	if src.count(src.asked, "c") != 2 {
		t.Errorf("c was asked for %d times", src.count(src.asked, "c"))
	}
}
