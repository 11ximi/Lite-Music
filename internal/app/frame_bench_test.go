package app

import (
	"fmt"
	"testing"
	"time"

	"github.com/YisuCoder/Lite-Music/internal/music"
	"github.com/egoist/mygo/ui"
)

// 固定窗口和可见行数，比较不同列表长度的稳定帧成本；包含无界面渲染器的 CPU 绘制。
func BenchmarkListFrame(b *testing.B) {
	for _, browse := range []bool{false, true} {
		for _, n := range []int{100, 10000} {
			b.Run(fmt.Sprintf("browse=%v/n=%d", browse, n), func(b *testing.B) {
				a := newTestApp()
				without(a, "isLiked")
				tracks := make([]music.Track, n)
				for i := range tracks {
					tracks[i] = song(fmt.Sprint(i+1), fmt.Sprintf("曲目%d", i))
					tracks[i].Source = a.id
				}
				if browse {
					a.library.browses["daily"] = &browseData{page: &music.Browse{Sections: []music.Section{{Title: "推荐", Tracks: tracks}}}, at: time.Now()}
					a.open(route{page: pageBrowse, id: "daily"})
				} else {
					a.library.playlists["bench"] = &music.Playlist{ID: "bench", Tracks: tracks}
					a.library.freshPl["bench"] = true
					a.open(route{page: pagePlaylist, id: "bench"})
				}
				a.pl.Cue(tracks)
				a.pl.Jump(n - 1)
				tt := ui.NewTester(a.view, 1180, 780)
				settled(tt)
				b.ReportAllocs()
				b.ResetTimer()
				for b.Loop() {
					tt.Frame()
				}
			})
		}
	}
}

// 逐格滚动的单帧成本，检查列表变长后滚动是否变慢；无界面渲染器只算 CPU 绘制。
func BenchmarkListScroll(b *testing.B) {
	for _, n := range []int{100, 10000} {
		b.Run(fmt.Sprintf("n=%d", n), func(b *testing.B) {
			a := newTestApp()
			without(a, "isLiked")
			tracks := make([]music.Track, n)
			for i := range tracks {
				tracks[i] = song(fmt.Sprint(i+1), fmt.Sprintf("曲目%d", i))
				tracks[i].Source = a.id
			}
			a.library.playlists["bench"] = &music.Playlist{ID: "bench", Tracks: tracks}
			a.library.freshPl["bench"] = true
			a.open(route{page: pagePlaylist, id: "bench"})
			a.pl.Cue(tracks)
			a.pl.Jump(n / 2)
			tt := ui.NewTester(a.view, 1180, 780)
			settled(tt)
			b.ReportAllocs()
			b.ResetTimer()
			// 来回滚动，避免滚到列表两端后不再改变可见行。
			for i := 0; b.Loop(); i++ {
				dy := float32(120)
				if i%2 == 1 {
					dy = -120
				}
				tt.Scroll(ui.Point{X: 700, Y: 430}, 0, dy)
				tt.Frame()
			}
		})
	}
}

// 单独测量每帧查找当前歌曲的成本，避免 CPU 绘图掩盖长列表上的线性扫描。
func BenchmarkLocateIndex(b *testing.B) {
	for _, n := range []int{100, 10000, 100000} {
		b.Run(fmt.Sprint(n), func(b *testing.B) {
			tracks := make([]music.Track, n)
			for i := range tracks {
				tracks[i].ID = fmt.Sprint(i)
				tracks[i].Source = "fake"
			}
			current := tracks[n-1]
			b.ReportAllocs()
			b.ResetTimer()
			for b.Loop() {
				if trackIndex(tracks, &current) != n-1 {
					b.Fatal("定位错误")
				}
			}
		})
	}
}

// 缓存命中时定位成本应与列表长度无关，避免进度刷新遍历整张列表。
func BenchmarkLocateCached(b *testing.B) {
	for _, n := range []int{100, 10000, 100000} {
		b.Run(fmt.Sprint(n), func(b *testing.B) {
			tracks := make([]music.Track, n)
			for i := range tracks {
				tracks[i].ID = fmt.Sprint(i)
				tracks[i].Source = "fake"
			}
			current := tracks[n-1]
			var cache locateCache
			cache.track(tracks, &current)
			b.ReportAllocs()
			b.ResetTimer()
			for b.Loop() {
				if cache.track(tracks, &current) != n-1 {
					b.Fatal("定位错误")
				}
			}
		})
	}
}
