package app

import (
	"strings"

	"github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"

	"github.com/YisuCoder/Lite-Music/internal/i18n"
	"github.com/YisuCoder/Lite-Music/internal/music"
)

type albumData struct {
	album   *music.AlbumPage
	loading bool
	saving  bool
	err     string
}

func (a *app) loadAlbum(lib *library, id string) {
	d := lib.albums[id]
	if d == nil {
		d = &albumData{}
		lib.albums[id] = d
	}
	if d.album != nil || d.loading {
		return
	}
	d.loading, d.err = true, ""
	go func() {
		al, err := answered(lib.src.Album(id))
		a.post(func() {
			d.loading = false
			if err != nil {
				d.err = a.problem(lib, err, T("Couldn't load this album"))
				return
			}
			d.album = al
		})
	}()
}

func (a *app) albumPage() {
	id := a.route.id
	lib := a.library
	d := a.albums[id]
	if d == nil {
		a.loadAlbum(lib, id)
		d = a.albums[id]
	}
	if d.album == nil {
		if !d.loading {
			a.centered(d.err, func() {
				a.loadAlbum(lib, id)
				a.modelChanged()
			})
			return
		}
		s := a.pageShimmer()
		a.trackSkeleton(s, false, func() { a.playlistHeaderSkeleton(s) })
		return
	}
	a.trackRows(d.album.Tracks, false, func() { a.albumHeader(d) })
}

func (a *app) albumHeader(d *albumData) {
	p := a.pal
	al := &d.album.Album
	tracks := d.album.Tracks
	a.detailHeader(false, func(radius float32) {
		a.coverFill(al.ImageURL, 600, radius)
	}, func() {
		ui.Text(T("Album")).Style(style.FontSize(libraryTextSize(12)), style.FontWeight(600), style.TextColor(p.accent))
		detailTitle(al.Name)
		ui.RichText(func() {
			for i, ar := range al.Artists {
				if i > 0 {
					ui.Text(", ")
				}
				if ar.ID != "" && a.can("artist") {
					a.link(ar.Name, p.muted, p.text, route{page: pageArtist, id: ar.ID})
				} else {
					ui.Text(ar.Name)
				}
			}
			meta := []string{i18n.Songs(len(tracks))}
			if al.Released != "" {
				meta = append([]string{al.Released}, meta...)
			}
			sep := ""
			if len(al.Artists) > 0 {
				sep = " · "
			}
			ui.Text(sep + strings.Join(meta, " · "))
		}).TooltipTruncated().Style(style.FontSize(libraryTextSize(13)), style.TextColor(p.muted), style.MaxLines(2))
	}, func() {
		a.playButtons(tracks)
		if a.can("saveAlbum") {
			icon, label := iconPlus, TC("Save", "library")
			if al.Saved {
				icon, label = iconCheck, T("Saved")
			}
			detailButton(icon, label, p.hover.Over(p.bg), p.text).Key("save-album").OnClick(func() {
				a.toggleAlbumSaved(a.library, d)
			})
		}
	})
}

// toggleAlbumSaved 立即切换收藏状态，音源拒绝时回滚。
func (a *app) toggleAlbumSaved(lib *library, d *albumData) {
	if lib.signedOut() {
		a.promptSignIn(lib)
		return
	}
	if d.saving {
		return
	}
	al := &d.album.Album
	save := !al.Saved
	al.Saved, d.saving = save, true
	a.modelChanged()
	id := al.ID
	go func() {
		err := lib.src.SaveAlbum(id, save)
		a.post(func() {
			d.saving = false
			if err != nil {
				al.Saved = !save
				a.actionFailed(lib, err, T("That didn't work. Try again later."))
				return
			}
			// 刷新个人页时更新专辑列表。
			lib.savedAlbums, lib.savedAlbumsPaged = nil, paged{}
			if a.route.page == pageSavedAlbums && a.route.src == lib.id {
				a.loadSavedAlbums(lib)
			}
		})
	}()
}

// loadSavedAlbums 分页加载收藏专辑。
func (a *app) loadSavedAlbums(lib *library) {
	if lib.savedAlbumsPaged.loading {
		return
	}
	lib.savedAlbumsPaged.loading, lib.savedAlbumsPaged.err = true, ""
	offset := len(lib.savedAlbums)
	go func() {
		page, err := answered(lib.src.SavedAlbums(offset))
		a.post(func() {
			lib.savedAlbumsPaged.loading = false
			if err != nil {
				lib.savedAlbumsPaged.err = a.problem(lib, err, T("Couldn't load your albums"))
				return
			}
			lib.savedAlbums = append(lib.savedAlbums, page.Albums...)
			lib.savedAlbumsPaged.loaded, lib.savedAlbumsPaged.more = true, page.More && len(page.Albums) > 0
		})
	}()
}

func (a *app) savedAlbumsPage() {
	lib := a.library
	header := func() { a.heading(a.builtinTitle("savedAlbums"), "") }
	if len(lib.savedAlbums) == 0 && !lib.savedAlbumsPaged.loaded && lib.savedAlbumsPaged.loading {
		a.collectionSkeleton(a.pageShimmer(), collectionSkeletonSpec{grid: true, minWidth: 156, header: header})
		return
	}
	albums := lib.savedAlbums
	empty := ""
	if lib.savedAlbumsPaged.loaded && len(albums) == 0 {
		empty = T("Albums you save will show here")
	}
	a.virtualCollection(collectionSpec{
		grid: true, minWidth: 156, count: len(albums),
		itemKey: func(i int) string { return albums[i].ID },
		header:  header,
		item:    func(i int) { a.albumCard(&albums[i]) },
		footer: func() {
			a.pageFoot(&lib.savedAlbumsPaged, func() {
				a.loadSavedAlbums(lib)
				a.modelChanged()
			}, empty)
		},
		paged: &lib.savedAlbumsPaged,
	})
}

func artistNames(artists []music.Artist) string {
	names := make([]string, len(artists))
	for i, ar := range artists {
		names[i] = ar.Name
	}
	return strings.Join(names, ", ")
}

// albumCard 显示封面、名称和年份，悬停时封面抬升。
func (a *app) albumCard(al *music.Album) {
	p := a.pal
	id := al.ID
	hovered := ui.NewSignal(false)
	card := ui.ButtonBase().Key(id).Style(style.Direction(style.Vertical), style.Gap(10), style.Align(style.Stretch)).Label(al.Name)
	card.OnHover(hovered.Set)
	card.Children(func() {
		art := ui.Box().Style(
			style.AspectRatio(1), style.Radius(10),
			ui.Animate(&ui.Transition{Animation: ui.Snappy, Pose: true, Shadow: true}),
			style.Dynamic(func() style.Attr {
				if hovered.Get() {
					return style.Of(
						style.Y(-3),
						style.Shadow(style.BoxShadow{X: 0, Y: 12, Blur: 28, Spread: -6, Color: p.cardShade}),
					)
				}
				return style.Of(
					style.Y(0),
					style.Shadow(style.BoxShadow{X: 0, Y: 2, Blur: 8, Spread: -2, Color: p.cardShade}),
				)
			}),
		)
		art.Children(func() { a.coverFill(al.ImageURL, 400, 10) })
		ui.Text(al.Name).TooltipTruncated().Style(style.FontSize(13), style.FontWeight(500), style.MaxLines(2), style.LineHeight(1.35))
		var meta []string
		if a.route.page != pageArtist && len(al.Artists) > 0 {
			meta = append(meta, artistNames(al.Artists))
		}
		if len(al.Released) >= 4 {
			meta = append(meta, al.Released[:4])
		}
		ui.Text(strings.Join(meta, " · ")).Style(style.FontSize(12), style.TextColor(p.muted), style.SingleLine(true), style.Margin(-6, 0, 0, 0))
	})
	card.OnClick(func() {
		if a.can("album") {
			a.open(route{page: pageAlbum, id: id})
		}
	})
}
