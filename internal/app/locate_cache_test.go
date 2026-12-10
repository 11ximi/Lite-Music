package app

import (
	"testing"

	"github.com/YisuCoder/Lite-Music/internal/music"
)

// 定位缓存必须随切歌、追加歌曲和替换列表失效，不能继续滚到旧歌曲的位置。
func TestLocateCacheChanges(t *testing.T) {
	tracks := []music.Track{{ID: "1", Source: "a"}, {ID: "2", Source: "a"}}
	var cache locateCache
	check := func(want int) {
		t.Helper()
		if got := cache.track(tracks, &music.Track{ID: "2", Source: "a"}); got != want {
			t.Fatalf("位置 %d，期望 %d", got, want)
		}
	}
	check(1)
	check(1)
	tracks = []music.Track{{ID: "2", Source: "a"}, {ID: "1", Source: "a"}}
	check(0)
	if got := cache.track(tracks, &music.Track{ID: "1", Source: "a"}); got != 1 {
		t.Fatal("切歌没有失效")
	}
	if got := cache.track(tracks, &music.Track{ID: "2", Source: "b"}); got != -1 {
		t.Fatal("跨音源错误命中")
	}
	tracks = append(tracks, music.Track{ID: "3", Source: "a"})
	if got := cache.track(tracks, &tracks[2]); got != 2 {
		t.Fatal("加载更多没有失效")
	}
}

// 浏览页重新分行、刷新和从普通列表切入时，定位要使用新的可视行号。
func TestLocateBrowseCacheChanges(t *testing.T) {
	current := music.Track{ID: "1", Source: "a"}
	page := &music.Browse{Sections: []music.Section{{Tracks: []music.Track{current}}}}
	rows := []browseRow{{kind: rowTrack, section: 0, from: 0}}
	var cache locateCache
	if cache.browse(page, rows, &current) != 1 || cache.browse(page, rows, &current) != 1 {
		t.Fatal("初始行号错误")
	}
	rows = []browseRow{{kind: rowTitle}, {kind: rowTrack, section: 0, from: 0}}
	if cache.browse(page, rows, &current) != 2 {
		t.Fatal("重新分行未失效")
	}
	fresh := &music.Browse{Sections: []music.Section{{Tracks: []music.Track{{ID: "2", Source: "a"}}}}}
	if cache.browse(fresh, rows, &current) != -1 {
		t.Fatal("刷新页面未失效")
	}
	if cache.track([]music.Track{current}, &current) != 0 {
		t.Fatal("切回普通列表位置错误")
	}
}
