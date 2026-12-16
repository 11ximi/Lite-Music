package app

import (
	"fmt"
	"testing"

	"github.com/egoist/mygo/ui"

	"github.com/YisuCoder/Lite-Music/internal/i18n"
	"github.com/YisuCoder/Lite-Music/internal/music"
)

// 设置 MM_FRAMES 后检查完整歌单先展示、权限补回及辅助请求失败后的稳定布局。
func TestProgressivePlaylistFrames(t *testing.T) {
	dir := framesDir(t)
	old := i18n.Language()
	i18n.SetLanguage(i18n.Chinese)
	defer i18n.SetLanguage(old)
	for _, size := range [][2]int{{1180, 780}, {880, 580}} {
		for _, dark := range []bool{false, true} {
			for _, state := range []string{"pending", "complete", "aux-failed"} {
				a := newTestApp()
				tracks := framesTracks(a)
				if state == "complete" {
					tracks[1].Unavailable = true
				}
				a.playlists["list"] = &music.Playlist{ID: "list", Name: "华语流行榜", Tracks: tracks, ImageURL: tracks[0].Album.ImageURL, PermissionsPending: state == "pending"}
				a.route = route{page: pagePlaylist, src: a.id, id: "list"}
				tt := newTester(t, a.view, float32(size[0]), float32(size[1]))
				tt.SetDark(dark)
				settled(tt)
				saveFrame(t, dir, fmt.Sprintf("playlist-%s-%dx%d-dark-%t.png", state, size[0], size[1], dark), tt.Image())
			}
		}
	}
}

// 设置 MM_FRAMES 后保存首页先显示内容、补图、后台刷新及辅助封面失败时的布局。
func TestProgressiveHomeFrames(t *testing.T) {
	dir := framesDir(t)
	old := i18n.Language()
	i18n.SetLanguage(i18n.Chinese)
	defer i18n.SetLanguage(old)
	for _, size := range [][2]int{{1180, 780}, {880, 580}} {
		for _, dark := range []bool{false, true} {
			for _, state := range []string{"ready", "complete", "refresh", "cover-failed"} {
				a := newTestApp()
				tracks := framesTracks(a)
				links := []music.Link{{Title: T("Daily Picks"), Page: "daily", Icon: "calendar", Subtitle: T("Recommendations for your taste")}, {Title: T("Charts"), Page: "charts", Icon: "chart", Subtitle: T("Discover trending music")}}
				if state == "complete" || state == "refresh" {
					links[0].ImageURL, links[1].ImageURL = tracks[0].Album.ImageURL, tracks[1].Album.ImageURL
				}
				var playlists []music.Playlist
				for i := range 24 {
					playlists = append(playlists, music.Playlist{ID: fmt.Sprint(i + 1), Name: fmt.Sprintf("听见生活里的第 %d 种声音", i+1), ImageURL: tracks[i%len(tracks)].Album.ImageURL})
				}
				a.home = &music.Browse{Title: T("Discover Music"), Subtitle: T("NetEase Cloud Music"), Sections: []music.Section{{Title: T("Discover"), Links: links}, {Title: T("Recommended Playlists"), Playlists: playlists}}}
				a.homeLoading = state == "ready" || state == "refresh"
				tt := newTester(t, a.view, float32(size[0]), float32(size[1]))
				tt.SetDark(dark)
				settled(tt)
				saveFrame(t, dir, fmt.Sprintf("home-%s-%dx%d-dark-%t.png", state, size[0], size[1], dark), tt.Image())
				if state == "ready" || state == "complete" {
					tt.Scroll(ui.Point{X: float32(size[0] - 100), Y: 300}, 0, 400)
					settled(tt)
					saveFrame(t, dir, fmt.Sprintf("home-%s-scrolled-%dx%d-dark-%t.png", state, size[0], size[1], dark), tt.Image())
				}
			}
		}
	}
}
