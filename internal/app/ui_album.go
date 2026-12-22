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
	d.loading = true
	go func() {
		al, err := answered(lib.src.Album(id))
		a.post(func() {
			d.loading = false
			if err != nil {
				d.err = a.problem(lib, err, T("Couldn't load this album"))
				return
			}
			d.album, d.err = al, ""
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
		retry := func() {
			a.loadAlbum(lib, id)
			a.modelChanged()
		}
		if d.err != "" {
			a.centered(d.err, retry, d.loading)
			return
		}
		if !d.loading {
			a.centered(d.err, retry)
			return
		}
		s := a.pageShimmer()
		a.trackSkeleton(s, false, func() { a.playlistHeaderSkeleton(s) })
		return
	}
	if len(d.album.Tracks) == 0 {
		a.trackRows(d.album.Tracks, false, func() { a.albumHeader(d) }, func() { a.emptyState("album-empty", iconAlbum, T("No songs")) })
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
		ui.Text(T("Album")).Style(style.FontSize(libraryTextSize(12)), style.FontWeight(500), style.TextColor(p.muted))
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
		}).TooltipTruncated().Style(style.FontSize(libraryTextSize(12)), style.TextColor(p.muted), style.MaxLines(2))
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
	generation, who := lib.contentGeneration, lib.listener()
	go func() {
		err := lib.src.SaveAlbum(id, save)
		a.post(func() {
			if lib.contentGeneration != generation || lib.listener() != who {
				return
			}
			d.saving = false
			if err != nil {
				al.Saved = !save
				a.actionFailed(lib, err, T("That didn't work. Try again later."))
				return
			}
			// 刷新个人页时更新专辑列表。
			lib.savedAlbumsGeneration++
			lib.savedAlbums, lib.savedAlbumsPaged, lib.savedAlbumsOffset = nil, paged{}, 0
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
	offset := lib.savedAlbumsOffset
	generation, savedGeneration := lib.contentGeneration, lib.savedAlbumsGeneration
	go func() {
		page, err := answered(lib.src.SavedAlbums(offset))
		a.post(func() {
			if lib.contentGeneration != generation || lib.savedAlbumsGeneration != savedGeneration {
				return
			}
			lib.savedAlbumsPaged.loading = false
			if err != nil {
				lib.savedAlbumsPaged.err = a.problem(lib, err, T("Couldn't load your albums"))
				return
			}
			seen := make(map[string]bool, len(lib.savedAlbums)+len(page.Albums))
			for _, al := range lib.savedAlbums {
				seen[al.ID] = true
			}
			for _, al := range page.Albums {
				if !seen[al.ID] {
					lib.savedAlbums = append(lib.savedAlbums, al)
					seen[al.ID] = true
				}
			}
			lib.savedAlbumsOffset += len(page.Albums)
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

// albumCard 保留专辑名称、艺人与年份，打开动作沿用音源能力检查。
func (a *app) albumCard(al *music.Album) {
	id := al.ID
	var meta []string
	if a.route.page != pageArtist && len(al.Artists) > 0 {
		meta = append(meta, artistNames(al.Artists))
	}
	if len(al.Released) >= 4 {
		meta = append(meta, al.Released[:4])
	}
	a.mediaCard(mediaCardSpec{
		key: mediaCardKey{"album", id}, title: al.Name, cover: al.ImageURL, meta: strings.Join(meta, " · "),
		onOpen: func() {
			if a.can("album") {
				a.open(route{page: pageAlbum, id: id})
			}
		},
	})
}
