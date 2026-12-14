package app

import (
	"github.com/egoist/mygo"
	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/transfer"
	"github.com/egoist/mygo/ui"

	"github.com/YisuCoder/Lite-Music/internal/music"
)

// copyText 可由测试替换。
var copyText = func(text string) error { return mygo.Clipboard.Write(transfer.TextData(text)) }

func (a *app) songMenu(tr *music.Track, size float32, color s.Color) ui.Element {
	b := iconButton(iconMore, size, color, T("More"))
	b.Menu(a.songItems(tr, ""))
	return b
}

// songItems 为更多按钮或右击菜单提供复制、下载、详情页和歌单操作，并按音源能力过滤。
func (a *app) songItems(tr *music.Track, pid string) func(m *ui.Menu) {
	return func(m *ui.Menu) {
		lib := a.trackLib(tr)
		if a.pl.Radio() == "" && !tr.Unavailable && !sameTrack(a.pl.Current(), tr) {
			// 菜单项在构建列表时执行，推迟到下一帧再加入队列。
			t := *tr
			m.Item(T("Play Next")).OnClick(func() {
				a.queueEdit(func() bool { return a.pl.Enqueue(t, true) })
			})
			m.Item(T("Add to Queue")).OnClick(func() {
				a.queueEdit(func() bool { return a.pl.Enqueue(t, false) })
			})
			m.Separator()
		}
		name := tr.Name
		m.Item(T("Copy Title")).OnClick(func() {
			copyText(name)
		})
		if names := tr.ArtistNames(); names != "" {
			full := name + " - " + names
			m.Item(T("Copy Title and Artists")).OnClick(func() {
				copyText(full)
			})
		}
		if tr.URL != "" {
			url := tr.URL
			m.Separator()
			m.Item(T("Copy Link")).OnClick(func() {
				copyText(url)
			})
		}
		if a.canDownload(tr) {
			t := *tr
			m.Separator()
			m.Item(T("Download…")).OnClick(func() {
				a.download(t)
			})
		}
		// 仅提供音源已返回的歌手、专辑和节目页面。
		linked := tr.Album.ID != "" && lib.can("album") || tr.ShowID != "" && lib.can("show")
		for _, ar := range tr.Artists {
			linked = linked || ar.ID != "" && lib.can("artist")
		}
		if linked {
			m.Separator()
		}
		if tr.ShowID != "" && lib.can("show") {
			showID := tr.ShowID
			m.Item(T("Go to Podcast")).OnClick(func() {
				a.openPage(route{page: pageShow, src: lib.id, id: showID})
			})
		}
		for _, ar := range tr.Artists {
			if ar.ID != "" && lib.can("artist") {
				artistID := ar.ID
				m.Item(Tf("Go to Artist: %s", ar.Name)).OnClick(func() {
					a.openArtist(lib.id, artistID)
				})
			}
		}
		if tr.Album.ID != "" && lib.can("album") {
			albumID := tr.Album.ID
			m.Item(Tf("Go to Album: %s", tr.Album.Name)).OnClick(func() {
				a.openPage(route{page: pageAlbum, src: lib.id, id: albumID})
			})
		}
		a.playlistItems(m, tr, pid)
	}
}
