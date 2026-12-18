package app

import (
	"strings"

	"github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"

	"github.com/YisuCoder/Lite-Music/internal/i18n"
	"github.com/YisuCoder/Lite-Music/internal/music"
)

// artistLinks 按署名显示歌手和专辑链接，无 ID 时只显示文字；节目中的主播和专辑位置均链接到节目页。
func (a *app) artistLinks(tr *music.Track, color, hover style.Color, album ...bool) ui.Element {
	lib := a.trackLib(tr)
	show := route{page: pageShow, src: lib.id, id: tr.ShowID}
	links := tr.ShowID != "" && lib.can("show")
	return ui.RichText(func() {
		for i, ar := range tr.Artists {
			if i > 0 {
				ui.Text(", ")
			}
			switch {
			case links:
				a.link(ar.Name, color, hover, show)
			case ar.ID != "" && lib.can("artist"):
				a.link(ar.Name, color, hover, route{page: pageArtist, src: lib.id, id: ar.ID})
			default:
				ui.Text(ar.Name)
			}
		}
		if len(album) > 0 && album[0] && tr.Album.Name != "" {
			if len(tr.Artists) > 0 {
				ui.Text(" — ")
			}
			switch {
			case links:
				a.link(tr.Album.Name, color, hover, show)
			case tr.Album.ID != "" && lib.can("album"):
				a.link(tr.Album.Name, color, hover, route{page: pageAlbum, src: lib.id, id: tr.Album.ID})
			default:
				ui.Text(tr.Album.Name)
			}
		}
	}).Style(style.TextColor(color))
}

func (a *app) link(text string, color, hover style.Color, r route) {
	link := ui.Link(text, "").Style(
		style.TextColor(color),
		style.Hover(style.TextColor(hover)),
	)
	link.OnClick(func() { a.openPage(r) })
}

// openPage 在主窗口打开链接页面，并关闭正在播放页，也适用于灵动岛中的链接。
func (a *app) openPage(r route) {
	a.open(r)
	a.showMain()
	a.redraw()
}

func (a *app) openArtist(src, id string) { a.openPage(route{page: pageArtist, src: src, id: id}) }

// artistData 保存歌手信息、歌曲和专辑。
type artistData struct {
	page      *music.ArtistPage
	loading   bool
	err       string
	following bool // 关注或取消关注正在进行
	tab       int  // 页面列表类型：artistSongs 或 artistAlbums
}

const (
	artistSongs = iota
	artistAlbums
)

func (a *app) loadArtist(lib *library, id string) {
	d := lib.artists[id]
	if d == nil {
		d = &artistData{}
		lib.artists[id] = d
	}
	if d.page != nil || d.loading {
		return
	}
	d.loading, d.err = true, ""
	go func() {
		ar, err := answered(lib.src.Artist(id))
		a.post(func() {
			d.loading = false
			if err != nil {
				d.err = a.problem(lib, err, T("Couldn't load this artist"))
				return
			}
			d.page = ar
		})
	}()
}

// toggleFollow 立即切换关注，音源拒绝时回滚，未登录则提示登录。
func (a *app) toggleFollow(lib *library, d *artistData) {
	if d.page == nil || d.following {
		return
	}
	if lib.signedOut() {
		a.promptSignIn(lib)
		return
	}
	ar := &d.page.Artist
	follow := !ar.Following
	ar.Following, d.following = follow, true
	a.modelChanged()
	id := ar.ID
	go func() {
		err := lib.src.FollowArtist(id, follow)
		a.post(func() {
			d.following = false
			switch {
			case err != nil:
				ar.Following = !follow
				a.actionFailed(lib, err, T("That didn't work. Try again later."))
			case follow:
				a.toast = T("Following")
			default:
				a.toast = T("Unfollowed")
			}
		})
	}()
}

func (a *app) artistPage() {
	id := a.route.id
	lib := a.library
	d := a.artists[id]
	if d == nil {
		a.loadArtist(lib, id)
		d = a.artists[id]
	}
	if d.page == nil {
		if !d.loading {
			a.centered(d.err, func() {
				a.loadArtist(lib, id)
				a.modelChanged()
			})
			return
		}
		s := a.pageShimmer()
		a.trackSkeleton(s, true, func() { a.artistHeaderSkeleton(s) })
		return
	}
	header := func() { a.artistHeader(d) }
	tab := d.tab
	switch {
	case len(d.page.Tracks) == 0:
		tab = artistAlbums
	case len(d.page.Albums) == 0:
		tab = artistSongs
	}
	if tab == artistAlbums {
		a.scrollPage(func() {
			header()
			a.albumGrid(d.page.Albums)
			if len(d.page.Albums) == 0 {
				a.empty(T("No albums"))
			}
		})
		return
	}
	a.trackRows(d.page.Tracks, true, header)
}

// scrollPage 使卡片页与歌曲列表使用相同内缩，切换标签后标题位置保持一致。
func (a *app) scrollPage(content func()) {
	c := ui.Current()
	top, bottom := a.insets()
	a.underTop, a.underBottom = false, false
	ui.ScrollView().Key(a.route).TrackScroll(ensureScroll(&a.pageScroll)).Style(
		style.Grow(1), style.Padding(func() style.Edges {
			return style.Pad(top+pageGap, pagePadding(c)-12, bottom+32, pagePadding(c)-12)
		}),
	).ScrollbarInsets(style.Pad(top, 0, bottom, 0)).Children(func() {
		a.startMark()
		defer a.endMark()
		ui.Column().Style(style.Padding(0, 12)).Children(content)
	})
}

func (a *app) empty(msg string) {
	ui.Text(msg).Style(style.FontSize(13), style.TextColor(a.pal.muted), style.Padding(40, 0), style.AlignSelf(style.Center))
}

func (a *app) artistHeader(d *artistData) {
	p := a.pal
	ar := &d.page.Artist
	songs := d.page.Tracks
	lib := a.library
	a.detailHeader(true, func(radius float32) {
		a.coverFill(ar.ImageURL, 600, radius)
	}, func() {
		ui.Text(T("Artist")).Style(style.FontSize(libraryTextSize(12)), style.FontWeight(600), style.TextColor(p.accent))
		detailTitle(ar.Name)
		var meta []string
		if len(songs) > 0 {
			meta = append(meta, i18n.Songs(len(songs)))
		}
		if n := len(d.page.Albums); n == 1 {
			meta = append(meta, T("1 album"))
		} else if n > 1 {
			meta = append(meta, Tf("%d albums", n))
		}
		ui.Text(strings.Join(meta, " · ")).TooltipTruncated().Style(style.FontSize(libraryTextSize(13)), style.TextColor(p.muted), style.MaxLines(2))
	}, func() {
		if len(songs) > 0 {
			a.playButtons(songs)
		}
		if a.can("followArtist") {
			icon, label := iconPlus, T("Follow")
			if ar.Following {
				icon, label = iconCheck, T("Following")
			}
			detailButton(icon, label, p.hover.Over(p.bg), p.text).Key("follow-artist").OnClick(func() {
				a.toggleFollow(lib, d)
			})
		}
	})
	title := T("Songs")
	if d.tab == artistAlbums || len(songs) == 0 {
		title = T("Albums")
	}
	ui.Row().Style(style.Align(style.Center), style.Margin(0, 0, 14, 0), style.Gap(12), style.Wrap(true)).Children(func() {
		ui.Text(title).Style(style.FontSize(uiSectionSize), style.FontWeight(600))
		ui.Spacer()
		if len(songs) > 0 && len(d.page.Albums) > 0 {
			segmented(d.tab, func(next int) {
				d.tab = next
				a.modelChanged()
			}, T("Songs"), T("Albums"))
		}
	})
}

func (a *app) artistHeaderSkeleton(s shimmer) {
	a.detailHeaderSkeleton(s, true)
	ui.Text(T("Songs")).Style(style.FontSize(uiSectionSize), style.FontWeight(600), style.Margin(0, 0, 14, 0))
}
