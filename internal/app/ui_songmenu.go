package app

import (
	"github.com/egoist/mygo"
	"github.com/egoist/mygo/transfer"
	"github.com/egoist/mygo/ui"

	"github.com/YisuCoder/Lite-Music/internal/music"
)

// copyText 可由测试替换。
var copyText = func(text string) error { return mygo.Clipboard.Write(transfer.TextData(text)) }

func (a *app) songMenu(c *ui.Context, tr *music.Track, size float32, color ui.Color) ui.Element {
	b := iconButton(c, iconMore, size, color, T("More"))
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
			if m.Item(T("Play Next")).Chosen() {
				a.queueEdit(func() bool { return a.pl.Enqueue(t, true) })
			}
			if m.Item(T("Add to Queue")).Chosen() {
				a.queueEdit(func() bool { return a.pl.Enqueue(t, false) })
			}
			m.Separator()
		}
		if m.Item(T("Copy Title")).Chosen() {
			copyText(tr.Name)
		}
		if names := tr.ArtistNames(); names != "" && m.Item(T("Copy Title and Artists")).Chosen() {
			copyText(tr.Name + " - " + names)
		}
		if tr.URL != "" {
			m.Separator()
			if m.Item(T("Copy Link")).Chosen() {
				copyText(tr.URL)
			}
		}
		if a.canDownload(tr) {
			m.Separator()
			if m.Item(T("Download…")).Chosen() {
				a.download(*tr)
			}
		}
		// 仅提供音源已返回的歌手、专辑和节目页面。
		linked := tr.Album.ID != "" && lib.can("album") || tr.ShowID != "" && lib.can("show")
		for _, ar := range tr.Artists {
			linked = linked || ar.ID != "" && lib.can("artist")
		}
		if linked {
			m.Separator()
		}
		if tr.ShowID != "" && lib.can("show") && m.Item(T("Go to Podcast")).Chosen() {
			a.openPage(route{page: pageShow, src: lib.id, id: tr.ShowID})
		}
		for _, ar := range tr.Artists {
			if ar.ID != "" && lib.can("artist") && m.Item(Tf("Go to Artist: %s", ar.Name)).Chosen() {
				a.openArtist(lib.id, ar.ID)
			}
		}
		if tr.Album.ID != "" && lib.can("album") && m.Item(Tf("Go to Album: %s", tr.Album.Name)).Chosen() {
			a.openPage(route{page: pageAlbum, src: lib.id, id: tr.Album.ID})
		}
		a.playlistItems(m, tr, pid)
	}
}
