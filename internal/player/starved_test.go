package player

import (
	"net/http"
	"net/http/httptest"
	"os"
	"sync/atomic"
	"testing"
	"time"

	"github.com/YisuCoder/Lite-Music/internal/music"
)

// onServer 对每个曲目返回同一首歌；服务器先发送四分之一，其余在 rest 关闭后发送。
type onServer struct {
	nothing
	url string
}

func (s onServer) Stream(string, string) (*music.Stream, error) {
	return &music.Stream{URL: s.url, Type: "mp3"}, nil
}

// 跳转到尚未下载的位置后，在数据到达前会显示加载中
// （此前没有任何提示，只是声音停了）。
func TestSeekPastWhatsInLoads(t *testing.T) {
	b, err := os.ReadFile("testdata/seek.mp3")
	if err != nil {
		t.Fatal(err)
	}
	rest := make(chan struct{})
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Write(b[:len(b)/4])
		w.(http.Flusher).Flush()
		<-rest
		w.Write(b[len(b)/4:])
	}))
	defer srv.Close()
	released := false
	release := func() {
		if !released {
			released = true
			close(rest)
		}
	}
	defer release()

	ch := make(chan func(), 64)
	p := New(func(fn func()) { ch <- fn })
	p.SetVolume(0)
	var clock atomic.Int64
	clock.Store(time.Unix(1, 0).UnixNano())
	p.now = func() time.Time { return time.Unix(0, clock.Load()) }
	p.Source = func(string) music.Source { return onServer{url: srv.URL} }
	defer p.stop()
	p.PlayQueue([]music.Track{{ID: "a", Source: "s", Duration: 5000}}, 0)
	settle(t, ch, p)

	p.Seek(4 * time.Second)
	// 播放淡出且流开始等待后，跳转才完成。
	eventually(t, "the seek didn't land", func() bool {
		select {
		case fn := <-ch:
			fn()
		default:
		}
		return p.watch.since.Load() != 0 && !p.seeking
	})
	clock.Add(int64(starvedAfter))
	if !p.Loading() {
		t.Fatal("doesn't say it's loading")
	}
	release()
	eventually(t, "still says it's loading", func() bool { return !p.Loading() })
}
