package app

import (
	"strings"

	"github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"

	"github.com/YisuCoder/Lite-Music/internal/i18n"
	"github.com/YisuCoder/Lite-Music/internal/music"
)

var cardLiftTransition = &ui.Transition{Animation: ui.Snappy, Pose: true, Shadow: true}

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
	a.bumpLib()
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
	a.ensureSignals()
	id := a.route.id
	lib := a.library
	if lib.albums[id] == nil {
		a.loadAlbum(lib, id)
	}
	ui.Dynamic(func() {
		a.sigUI.libRev.Get()
		d := lib.albums[id]
		if d == nil {
			a.loadAlbum(lib, id)
			d = lib.albums[id]
		}
		if d.album == nil {
			if !d.loading {
				a.centered(d.err, func() { a.loadAlbum(lib, id) })
				return
			}
			s := a.pageShimmer()
			a.trackSkeleton(s, false, func() { a.detailHeaderSkeleton(s, 136) })
			return
		}
		a.trackRows(d.album.Tracks, false, func() { a.albumHeader(d) })
	})
}

// detailHero shares the Ambient Canvas surface and follows artwork updates without a frame loop.
func (a *app) detailHero(imageURL string) ui.Element {
	a.ensureSignals()
	p := a.pal
	surf := settingsCardSurface(p)
	return ui.Row().Style(
		style.Radius(20), style.Padding(18, 20), style.Margin(0, 0, 18, 0),
		style.Gap(20), style.Align(style.Center),
		style.Background(surf.bg), style.BorderWidth(1), style.BorderColor(surf.border), style.Shadow(surf.shadow),
		style.Dynamic(func() style.Attr {
			a.sigUI.artRev.Get()
			a.sigUI.settingsRev.Get()
			tint := p.accent
			if art := a.art.get(sized(imageURL, 600), false); art != nil && !art.failed {
				tint = art.tint
			}
			alpha := float32(0.10)
			if p.dark {
				alpha = 0.18
			}
			alpha *= a.settings.glowScale()
			return ui.GradientFill(ui.RadialGradient{
				Center: ui.Point{X: 0.15, Y: 0.45}, Radius: 260, Oklab: true,
				Stops: []ui.GradientStop{
					{Color: tint.Alpha(alpha), At: 0},
					{Color: tint.Alpha(0), At: 1},
				},
			})
		}),
	)
}

// detailPlayButtons keeps the standard play actions compact inside the hero.
func (a *app) detailPlayButtons(tracks []music.Track) {
	p := a.pal
	surf := settingsCardSurface(p)
	pillButton(iconPlay, T("Play"), p.accent, p.onAccent).Key("play-all").Style(
		style.Height(32), style.Padding(0, 12), style.NoShrink(true),
	).OnClick(func() {
		if a.pl.Shuffle() {
			a.pl.ToggleShuffle()
		}
		a.pl.PlayQueue(tracks, firstPlayable(tracks))
	})
	pillButton(iconShuffle, T("Shuffle"), surf.bg, p.text).Key("shuffle-all").Style(
		style.Height(32), style.Padding(0, 12), style.NoShrink(true), style.BorderWidth(1), style.BorderColor(surf.border),
	).OnClick(func() { a.pl.PlayShuffled(tracks) })
}

// detailHeaderSkeleton reserves the same cover and hero geometry while details load.
func (a *app) detailHeaderSkeleton(s shimmer, size float32) {
	a.detailHero("").Children(func() {
		radius := float32(14)
		if size == artistPhotoSize {
			radius = size / 2
		}
		s.bone(radius).Style(style.Width(size), style.Height(size), style.Shrink(0))
		ui.Column().Style(style.Grow(1), style.Shrink(1), style.MinWidth(0), style.Gap(4)).Children(func() {
			s.text(11.5, 1.2).Style(style.Width(50))
			s.text(24, 1.2).Style(style.Width(style.Percent(60)))
			s.text(13, 1.2).Style(style.Width(style.Percent(48)))
			ui.Row().Style(style.Gap(6), style.Margin(4, 0, 0, 0)).Children(func() {
				s.bone(16).Style(style.Width(76), style.Height(32))
				s.bone(16).Style(style.Width(96), style.Height(32))
			})
		})
	})
}

func (a *app) albumHeader(d *albumData) {
	p := a.pal
	surf := settingsCardSurface(p)
	al := &d.album.Album
	tracks := d.album.Tracks
	a.detailHero(al.ImageURL).Children(func() {
		ui.Box().Style(style.Width(136), style.Height(136), style.Shrink(0), style.Radius(14), style.Shadow(style.BoxShadow{X: 0, Y: 18, Blur: 40, Spread: -10, Color: p.cardShade})).Children(func() {
			a.coverFill(al.ImageURL, 600, 14)
		})
		ui.Column().Style(style.Grow(1), style.Shrink(1), style.MinWidth(0), style.Gap(0)).Children(func() {
			ui.Text(T("Album")).Style(style.FontSize(11.5), style.Font(monoFont), style.FontWeight(600), style.LetterSpacing(0.8), style.LineHeight(1.2), style.TextColor(p.accent))
			ui.Text(al.Name).Tooltip(al.Name).Style(style.FontSize(24), style.FontWeight(800), style.LetterSpacing(-0.5), style.SingleLine(true), style.LineHeight(1.2))
			ui.RichText(func() {
				for i, ar := range al.Artists {
					if i > 0 {
						ui.Text(", ")
					}
					if ar.ID != "" && a.can("artist") {
						a.link(ar.Name, p.muted, p.text, route{page: pageArtist, id: ar.ID}).Key(ar.ID)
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
			}).Style(style.FontSize(13), style.LineHeight(1.2), style.TextColor(p.muted), style.SingleLine(true))
			ui.Row().Style(style.Gap(4), style.Wrap(true)).Children(func() {
				a.detailPlayButtons(tracks)
				if a.can("saveAlbum") {
					icon, label := iconPlus, TC("Save", "library")
					if al.Saved {
						icon, label = iconCheck, T("Saved")
					}
					pillButton(icon, label, surf.bg, p.text).Key("save").Style(
						style.Height(32), style.Padding(0, 12), style.NoShrink(true), style.BorderWidth(1), style.BorderColor(surf.border),
					).OnClick(func() {
						a.toggleAlbumSaved(a.library, d)
					})
				}
			})
		})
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
	a.bumpLib()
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
	a.bumpLib()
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
	a.ensureSignals()
	lib := a.library
	a.scrollPage(func() {
		ui.Box().Style(style.Padding(0, 12, 0, 12)).Children(func() { a.heading(a.builtinTitle("savedAlbums"), "") })
		ui.Dynamic(func() {
			a.sigUI.libRev.Get()
			ui.Box().Style(style.Padding(0, 12, 0, 12)).Children(func() { a.albumGrid(lib.savedAlbums) })
		})
		a.pageFoot(&lib.savedAlbumsPaged, func() { a.loadSavedAlbums(lib) })
		ui.Show(func() bool {
			a.sigUI.libRev.Get()
			return lib.savedAlbumsPaged.loaded && len(lib.savedAlbums) == 0
		}, func() {
			a.empty(T("Albums you save will show here"))
		})
	})
}

func (a *app) albumGrid(albums []music.Album) {
	ui.Box().Style(
		style.Columns(func() style.TrackList { return style.Repeat(a.columns(156), style.Fr(1)) }),
		style.GapX(20), style.GapY(28), style.PaddingTop(4),
	).Children(func() {
		for i := range albums {
			a.albumCard(&albums[i]).Key(i)
		}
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
func (a *app) albumCard(al *music.Album) ui.Element {
	p := a.pal
	surf := settingsCardSurface(p)
	id := al.ID
	card := ui.ButtonBase().Group().
		Style(
			style.Direction(style.Vertical), style.Gap(10), style.Align(style.Stretch),
			style.Padding(12, 10), style.Radius(16), style.Background(surf.bg),
			style.BorderWidth(1), style.BorderColor(surf.border), style.Shadow(surf.shadow),
			style.Hover(style.Y(-3), style.BorderColor(p.accent.Alpha(0.28))),
			ui.Animate(cardLiftTransition),
		).
		FocusRing(false).Label(al.Name).
		OnClick(func() {
			if a.can("album") {
				a.open(route{page: pageAlbum, id: id})
			}
		})
	card.Children(func() {
		ui.Box().Style(
			style.AspectRatio(1), style.Radius(10),
			style.Shadow(style.BoxShadow{X: 0, Y: 2, Blur: 8, Spread: -2, Color: p.cardShade}),
			style.GroupHover(
				style.Shadow(style.BoxShadow{X: 0, Y: 12, Blur: 28, Spread: -6, Color: p.cardShade}),
			),
			ui.Animate(cardLiftTransition),
		).Children(func() { a.coverFill(al.ImageURL, 400, 10) })
		ui.Text(al.Name).Style(style.FontSize(13), style.FontWeight(500), style.MaxLines(2), style.LineHeight(1.35))
		var meta []string
		if a.route.page != pageArtist && len(al.Artists) > 0 {
			meta = append(meta, artistNames(al.Artists))
		}
		if len(al.Released) >= 4 {
			meta = append(meta, al.Released[:4])
		}
		ui.Text(strings.Join(meta, " · ")).Style(style.FontSize(12), style.TextColor(p.muted), style.SingleLine(true), style.Margin(-6, 0, 0, 0))
	})
	return card
}
