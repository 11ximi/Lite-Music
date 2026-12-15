package app

import (
	"strings"

	"github.com/egoist/mygo/ui"

	"github.com/YisuCoder/Lite-Music/internal/i18n"
	"github.com/YisuCoder/Lite-Music/internal/music"
)

// artistLinks 按署名显示歌手和专辑链接，无 ID 时只显示文字；节目中的主播和专辑位置均链接到节目页。
func (a *app) artistLinks(c *ui.Context, tr *music.Track, color, hover ui.Color, album ...bool) ui.Element {
	lib := a.trackLib(tr)
	show := route{page: pageShow, src: lib.id, id: tr.ShowID}
	links := tr.ShowID != "" && lib.can("show")
	return ui.RichText(c).TextColor(color).Children(func() {
		for i, ar := range tr.Artists {
			if i > 0 {
				ui.Text(c, ", ")
			}
			switch {
			case links:
				a.link(c.Key(i), ar.Name, color, hover, show)
			case ar.ID != "" && lib.can("artist"):
				a.link(c.Key(i), ar.Name, color, hover, route{page: pageArtist, src: lib.id, id: ar.ID})
			default:
				ui.Text(c, ar.Name)
			}
		}
		if len(album) > 0 && album[0] && tr.Album.Name != "" {
			if len(tr.Artists) > 0 {
				ui.Text(c, " — ")
			}
			switch {
			case links:
				a.link(c.Key("album"), tr.Album.Name, color, hover, show)
			case tr.Album.ID != "" && lib.can("album"):
				a.link(c.Key("album"), tr.Album.Name, color, hover, route{page: pageAlbum, src: lib.id, id: tr.Album.ID})
			default:
				ui.Text(c, tr.Album.Name)
			}
		}
	})
}

func (a *app) link(c *ui.Context, text string, color, hover ui.Color, r route) {
	link := ui.Link(c, text, "").TextColor(color)
	if link.Hovered() {
		link.TextColor(hover)
	}
	// 构建完成后再跳转，避免新页面重置当前歌曲列表。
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

func (a *app) artistPage(c *ui.Context) {
	id := a.route.id
	lib := a.library
	d := a.artists[id]
	if d == nil {
		a.loadArtist(lib, id)
		d = a.artists[id]
	}
	if d.page == nil {
		if !d.loading {
			a.centered(c, d.err, func() { a.loadArtist(lib, id) })
			return
		}
		s := a.pageShimmer(c)
		a.trackSkeleton(c, s, true, func(c *ui.Context) { a.artistHeaderSkeleton(c, s) })
		return
	}
	header := func(c *ui.Context) { a.artistHeader(c, d) }
	tab := d.tab
	switch {
	case len(d.page.Tracks) == 0:
		tab = artistAlbums
	case len(d.page.Albums) == 0:
		tab = artistSongs
	}
	if tab == artistAlbums {
		a.scrollPage(c, func() {
			header(c)
			a.albumGrid(c, d.page.Albums)
			if len(d.page.Albums) == 0 {
				a.empty(c, T("No albums"))
			}
		})
		return
	}
	a.trackRows(c, d.page.Tracks, true, header)
}

// scrollPage 使卡片页与歌曲列表使用相同内缩，切换标签后标题位置保持一致。
func (a *app) scrollPage(c *ui.Context, content func()) {
	top, bottom := a.insets(c)
	ui.Scroll(c.Key(a.route)).TrackScroll(&a.pageScroll).Grow(1).Padding(top+pageGap, pagePad-12, bottom+32, pagePad-12).ScrollbarInsets(top, 0, bottom, 0).Children(func() {
		a.startMark(c)
		defer a.endMark(c)
		content()
	})
}

func (a *app) empty(c *ui.Context, msg string) {
	ui.Text(c, msg).FontSize(13).TextColor(a.pal.muted).Padding(40, 0).AlignSelf(ui.Center)
}

const artistPhotoSize = 212

func (a *app) artistHeader(c *ui.Context, d *artistData) {
	p := a.pal
	ar := &d.page.Artist
	songs := d.page.Tracks
	lib := a.library
	ui.Row(c).Gap(28).AlignItems(ui.End).Padding(0, 0, 8, 0).Children(func() {
		ui.Box(c).Size(artistPhotoSize, artistPhotoSize).Radius(artistPhotoSize/2).Shadow(0, 18, 40, -10, p.cardShade).Children(func() {
			a.coverFill(c, ar.ImageURL, 600, artistPhotoSize/2)
		})
		ui.Column(c).Grow(1).Shrink(1).MinWidth(0).Gap(8).Children(func() {
			ui.Text(c, T("Artist")).FontSize(12).FontWeight(600).TextColor(p.accent)
			ui.Text(c, ar.Name).FontSize(30).FontWeight(800).LetterSpacing(-0.6).MaxLines(2).LineHeight(1.2)
			var meta []string
			if len(songs) > 0 {
				meta = append(meta, i18n.Songs(len(songs)))
			}
			if n := len(d.page.Albums); n == 1 {
				meta = append(meta, T("1 album"))
			} else if n > 1 {
				meta = append(meta, Tf("%d albums", n))
			}
			ui.Text(c, strings.Join(meta, " · ")).FontSize(13).TextColor(p.muted)
			ui.Row(c).Gap(10).Margin(10, 0, 0, 0).Children(func() {
				if len(songs) > 0 {
					a.playButtons(c, songs)
				}
				if a.can("followArtist") {
					icon, label := iconPlus, T("Follow")
					if ar.Following {
						icon, label = iconCheck, T("Following")
					}
					if pillButton(c.Key("follow"), icon, label, p.hover.Over(p.bg), p.text).Clicked() {
						a.toggleFollow(lib, d)
					}
				}
			})
		})
	})
	title := T("Songs")
	if d.tab == artistAlbums || len(songs) == 0 {
		title = T("Albums")
	}
	ui.Row(c).AlignItems(ui.Center).Margin(34, 0, 14, 0).Children(func() {
		ui.Text(c, title).FontSize(19).FontWeight(700).LetterSpacing(-0.3)
		ui.Spacer(c)
		if len(songs) > 0 && len(d.page.Albums) > 0 {
			segmented(c.Key("tab"), &d.tab, T("Songs"), T("Albums"))
		}
	})
}

func (a *app) artistHeaderSkeleton(c *ui.Context, s shimmer) {
	ui.Row(c).Gap(28).AlignItems(ui.End).Padding(0, 0, 8, 0).Children(func() {
		s.bone(c, artistPhotoSize/2).Size(artistPhotoSize, artistPhotoSize)
		ui.Column(c).Grow(1).Shrink(1).MinWidth(0).Gap(8).Children(func() {
			s.text(c, 12, 1.3).Width(24)
			s.text(c, 30, 1.2).WidthPercent(32)
			s.text(c, 13, 1.3).Width(160)
			ui.Column(c).Margin(2, 0, 0, 0).Children(func() {
				s.text(c, 12.5, 1.45).WidthPercent(78)
				s.text(c, 12.5, 1.45).WidthPercent(52)
			})
			ui.Row(c).Gap(10).Margin(10, 0, 0, 0).Children(func() {
				s.bone(c, 18).Size(92, 36)
				s.bone(c, 18).Size(120, 36)
			})
		})
	})
	a.section(c, T("Songs"))
}
