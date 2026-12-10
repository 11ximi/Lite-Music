package app

import (
	"testing"

	"github.com/YisuCoder/Lite-Music/internal/music"
)

// 页面刷新或列数变化后必须重新分行，避免复用旧布局导致新专辑消失或越界。
func TestBrowseLayoutRefreshAndResize(t *testing.T) {
	page := &music.Browse{Sections: []music.Section{{Albums: make([]music.Album, 5)}}}
	var cache browseRowsCache
	rows := cache.layout(page, "albums", 3)
	if len(rows) != 2 || rows[1].from != 3 || rows[1].to != 5 {
		t.Fatalf("initial rows: %+v", rows)
	}
	rows = cache.layout(page, "albums", 2)
	if len(rows) != 3 || rows[2].from != 4 || rows[2].to != 5 {
		t.Fatalf("resized rows: %+v", rows)
	}
	fresh := &music.Browse{Sections: []music.Section{{Albums: make([]music.Album, 7)}}}
	rows = cache.layout(fresh, "albums", 2)
	if len(rows) != 4 || rows[3].to != 7 {
		t.Fatalf("refreshed rows: %+v", rows)
	}
	tracks := &music.Browse{Sections: []music.Section{{Tracks: make([]music.Track, 4)}}}
	if rows := cache.layout(tracks, "", 2); len(rows) != 1 || rows[0].kind != rowFeature {
		t.Fatalf("home rows: %+v", rows)
	}
	if rows := cache.layout(tracks, "songs", 2); len(rows) != 4 || rows[0].kind != rowTrack {
		t.Fatalf("song page reused home layout: %+v", rows)
	}
}

// 大目录反复绘制时应复用分行结果，不随每一帧分配所有行的索引。
func BenchmarkBrowseLayoutCache(b *testing.B) {
	page := &music.Browse{Sections: []music.Section{{Albums: make([]music.Album, 5000)}}}
	b.Run("rebuild", func(b *testing.B) {
		b.ReportAllocs()
		for b.Loop() {
			browseLayout(page, "albums", 5)
		}
	})
	b.Run("reuse", func(b *testing.B) {
		var cache browseRowsCache
		cache.layout(page, "albums", 5)
		b.ReportAllocs()
		b.ResetTimer()
		for b.Loop() {
			cache.layout(page, "albums", 5)
		}
	})
}
