package app

import (
	"fmt"
	"image"
	"image/color"
	"math"
	"reflect"
	"strings"
	"testing"
	"time"

	"github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"

	"github.com/11ximi/lite-music/internal/music"
)

// cardActionsView isolates two card actions so keyboard ordering and accidental propagation can be counted.
func cardActionsView(a *app, opened, played *int) func() {
	return func() {
		theme := ui.LightTheme()
		applyTheme(theme, a.pal)
		ui.Themed(theme).Style(style.Width(style.Fill), style.Height(style.Fill), style.Background(a.pal.bg)).Children(func() {
			ui.Row().Style(style.Padding(24), style.Gap(20), style.Align(style.Start)).Children(func() {
				for i, title := range []string{"Evening", "Morning"} {
					ui.Box().Key(i).Style(style.Width(180)).Children(func() {
						a.mediaCard(mediaCardSpec{
							key: mediaCardKey{"test", fmt.Sprint(i)}, title: title, meta: "Artist · 12 songs", icon: iconNote,
							onOpen: func() { *opened++ }, onPlay: func() { *played++ },
						})
					})
				}
			})
		})
	}
}

func TestArcMediaCardIndependentActions(t *testing.T) {
	a := newTestApp()
	a.pal = paletteFor(ui.LightTheme())
	opened, played := 0, 0
	tt := newTester(t, cardActionsView(a, &opened, &played), 500, 500)
	settled(tt)
	open, ok := tt.AccessByRole(ui.RoleButton, "Evening")
	play, playOK := tt.AccessByRole(ui.RoleButton, "Play Evening")
	if !ok || !playOK || !open.Focusable || !play.Focusable || play.Bounds.W != 32 || play.Bounds.H != 32 {
		t.Fatalf("independent accessible actions: open=%+v play=%+v", open, play)
	}
	// Opacity alone must not take the button out of accessibility or activate it.
	before := tt.Image()
	px, py := int(play.Bounds.X+8), int(play.Bounds.Y+play.Bounds.H/2)
	if before.RGBAAt(px, py).R == a.pal.accent.R && before.RGBAAt(px, py).G == a.pal.accent.G {
		t.Fatal("idle play button is visible")
	}
	if err := tt.Focus("Evening"); err != nil {
		t.Fatal(err)
	}
	settled(tt)
	if changedPixels(before, tt.Image(), play.Bounds) < 30 {
		t.Fatal("focusing card did not reveal play")
	}
	tt.Key(0, ui.KeyTab)
	if !tt.Focused("Play Evening") {
		t.Fatal("Tab did not move from open to play")
	}
	tt.Key(0, ui.KeyEnter)
	if played != 1 || opened != 0 {
		t.Fatalf("Enter played=%d opened=%d", played, opened)
	}
	tt.Key(0, ui.KeySpace)
	if played != 2 || opened != 0 {
		t.Fatalf("Space played=%d opened=%d", played, opened)
	}
	tt.Key(0, ui.KeyTab)
	if !tt.Focused("Morning") {
		t.Fatal("Tab did not move to next card")
	}
	tt.Key(ui.Shift, ui.KeyTab)
	if !tt.Focused("Play Evening") {
		t.Fatal("Shift+Tab did not return to play")
	}
	tt.Key(ui.Shift, ui.KeyTab)
	if !tt.Focused("Evening") {
		t.Fatal("Shift+Tab did not return to open")
	}
	tt.Key(0, ui.KeyEnter)
	if opened != 1 || played != 2 {
		t.Fatalf("open triggered another action: opened=%d played=%d", opened, played)
	}
	// A user hovering the cover can still play directly without opening it.
	if err := tt.Hover("Morning"); err != nil {
		t.Fatal(err)
	}
	if err := tt.Click("Play Morning"); err != nil {
		t.Fatal(err)
	}
	if opened != 1 || played != 3 {
		t.Fatalf("mouse play propagated: opened=%d played=%d", opened, played)
	}
}

func TestArcMediaCardPointerOnTitleOpensOnce(t *testing.T) {
	a := newTestApp()
	a.pal = paletteFor(ui.LightTheme())
	opened, played := 0, 0
	tt := newTester(t, cardActionsView(a, &opened, &played), 500, 500)
	settled(tt)
	title, ok := tt.AccessByRole(ui.RoleText, "Evening")
	if !ok {
		t.Fatal("card title missing")
	}
	tt.ClickAt(title.Bounds.Center())
	settled(tt)
	if opened != 1 || played != 0 {
		t.Fatalf("clicking title did not open once: opened=%d played=%d", opened, played)
	}
}

func TestArcMediaCardPointerRevealsPlayBeforePress(t *testing.T) {
	a := newTestApp()
	a.pal = paletteFor(ui.LightTheme())
	opened, played := 0, 0
	tt := newTester(t, cardActionsView(a, &opened, &played), 500, 500)
	settled(tt)
	play, ok := tt.AccessByRole(ui.RoleButton, "Play Evening")
	if !ok {
		t.Fatal("play action missing")
	}
	tt.ClickAt(play.Bounds.Center())
	settled(tt)
	if opened != 0 || played != 1 {
		t.Fatalf("pointer at the play position did not reveal and play it without opening: opened=%d played=%d", opened, played)
	}
}

// 悬停以整卡圆角软垫代替外框；软垫画在卡片几何之外，不推动卡片与邻近网格。
func TestArcMediaCardHoverPadReplacesOutline(t *testing.T) {
	a := newTestApp()
	a.pal = paletteFor(ui.LightTheme())
	opened, played := 0, 0
	tt := newTester(t, cardActionsView(a, &opened, &played), 500, 500)
	settled(tt)
	card, ok := tt.AccessByRole(ui.RoleButton, "Evening")
	if !ok {
		t.Fatal("card action missing")
	}
	base := tt.Image()
	probe := image.Pt(int(card.Bounds.X)-4, int(card.Bounds.Y+card.Bounds.H/2))
	if got := base.RGBAAt(probe.X, probe.Y); got == colorOf(t, a.pal.hover) {
		t.Fatal("hover pad visible before hover")
	}
	tt.MoveTo(card.Bounds.Center())
	settled(tt)
	hover := tt.Image()
	if got := hover.RGBAAt(probe.X, probe.Y); got != colorOf(t, a.pal.hover) {
		t.Fatalf("hover pad color=%v want=%v", got, a.pal.hover)
	}
	if after, _ := tt.AccessByRole(ui.RoleButton, "Evening"); after.Bounds != card.Bounds {
		t.Fatalf("hover moved the card: before=%+v after=%+v", card.Bounds, after.Bounds)
	}
	tt.MoveTo(ui.Point{X: 490, Y: 490})
	settled(tt)
	if got := tt.Image().RGBAAt(probe.X, probe.Y); got != base.RGBAAt(probe.X, probe.Y) {
		t.Fatalf("hover pad lingered after leaving: %v != %v", got, base.RGBAAt(probe.X, probe.Y))
	}
	if opened != 0 || played != 0 {
		t.Fatal("hover executed an action")
	}
}

func colorOf(t *testing.T, c style.Color) color.RGBA {
	t.Helper()
	return color.RGBA{R: c.R, G: c.G, B: c.B, A: c.A}
}

func TestArcMediaCardHiddenPointerAndIdle(t *testing.T) {
	a := newTestApp()
	a.pal = paletteFor(ui.LightTheme())
	opened, played := 0, 0
	tt := newTester(t, cardActionsView(a, &opened, &played), 500, 500)
	settled(tt)
	play, _ := tt.AccessByRole(ui.RoleButton, "Play Evening")
	base := tt.Image()
	tt.MoveTo(ui.Point{X: play.Bounds.X - 20, Y: play.Bounds.Y})
	settled(tt)
	if changedPixels(base, tt.Image(), play.Bounds) < 30 {
		t.Fatal("hover did not reveal play")
	}
	tt.MoveTo(ui.Point{X: 490, Y: 490})
	settled(tt)
	if changedPixels(base, tt.Image(), play.Bounds) != 0 {
		t.Fatal("play remained visible after leaving an unfocused card")
	}
	// Hover/focus changes stop scheduling frames; reduced motion has the same steady state.
	for _, reduce := range []bool{false, true} {
		tt.SetPreferences(ui.Preferences{ReduceMotion: reduce})
		tt.Focus("Play Evening")
		settled(tt)
		tt.Advance(time.Second)
		if tt.FrameRequested() {
			t.Fatalf("static focus requests frames reduce=%t", reduce)
		}
	}
	if opened != 0 || played != 0 {
		t.Fatal("hover or focus executed an action")
	}
}

func mediaCardAlignmentView(a *app) func() {
	return func() {
		theme := ui.LightTheme()
		applyTheme(theme, a.pal)
		ui.Themed(theme).Style(style.Width(style.Fill), style.Height(style.Fill), style.Background(a.pal.bg)).Children(func() {
			ui.Row().Style(style.Padding(24), style.Gap(20), style.Align(style.Start)).Children(func() {
				ui.Box().Style(style.Width(160)).Children(func() {
					a.mediaCard(mediaCardSpec{key: mediaCardKey{"align", "short"}, title: "Evening", meta: "A denser caption slot", onOpen: func() {}})
				})
				ui.Box().Style(style.Width(160)).Children(func() {
					a.mediaCard(mediaCardSpec{key: mediaCardKey{"align", "long"}, title: "在雨停后的站台听见远处的列车 · Distant Trains After the Rain", meta: "Another caption", onOpen: func() {}})
				})
			})
		})
	}
}

func TestArcMediaCardTitleSlotAlignsAndRevealsTooltip(t *testing.T) {
	a := newTestApp()
	a.pal = paletteFor(ui.LightTheme())
	tt := newTester(t, mediaCardAlignmentView(a), 420, 600)
	settled(tt)
	short, _ := tt.AccessByRole(ui.RoleText, "Evening")
	long, _ := tt.AccessByRole(ui.RoleText, "在雨停后的站台听见远处的列车 · Distant Trains After the Rain")
	if math.Abs(float64(short.Bounds.Y-long.Bounds.Y)) > .5 {
		t.Fatalf("titles do not share a top-aligned slot: short=%+v long=%+v", short.Bounds, long.Bounds)
	}
	shortMeta, _ := tt.AccessByRole(ui.RoleText, "A denser caption slot")
	longMeta, _ := tt.AccessByRole(ui.RoleText, "Another caption")
	if math.Abs(float64(shortMeta.Bounds.Y-longMeta.Bounds.Y)) > .5 {
		t.Fatalf("single-line title moved metadata: short=%+v long=%+v", shortMeta.Bounds, longMeta.Bounds)
	}
	// 截断 Tooltip 仍然从标题文字本身触发，不能因整卡背景层而丢失悬停。
	tt.MoveTo(ui.Point{X: long.Bounds.X + 20, Y: long.Bounds.Y + long.Bounds.H/2})
	settled(tt)
	tt.Advance(ui.LightTheme().TooltipDelay + 50*time.Millisecond)
	settled(tt)
	tip, ok := tt.AccessByRole(ui.RoleTooltip, "")
	if !ok || tip.Bounds.W <= 0 || tip.Bounds.Y+tip.Bounds.H > longMeta.Bounds.Y {
		t.Fatalf("truncated title tooltip missing or misplaced: %+v %t", tip, ok)
	}
}

// textInkHeight measures rendered glyphs, in addition to checking the reserved title slot.
func textInkHeight(tt *ui.Tester, r ui.Rect, ink style.Color) int {
	img := tt.Image()
	first, last := -1, -1
	for y := max(0, int(r.Y)); y < min(img.Bounds().Dy(), int(r.Y+r.H)); y++ {
		for x := max(0, int(r.X)); x < min(img.Bounds().Dx(), int(r.X+r.W)); x++ {
			p := img.RGBAAt(x, y)
			if absDiff(p.R, ink.R)+absDiff(p.G, ink.G)+absDiff(p.B, ink.B) < 40 {
				if first < 0 {
					first = y
				}
				last = y
				break
			}
		}
	}
	if first < 0 {
		return 0
	}
	return last - first + 1
}

func TestArcMediaCardTextScaleAndTitleSlot(t *testing.T) {
	a := newTestApp()
	a.pal = paletteFor(ui.LightTheme())
	opened, played := 0, 0
	tt := newTester(t, cardActionsView(a, &opened, &played), 500, 600)
	settled(tt)
	base, ok := tt.AccessByRole(ui.RoleText, "Evening")
	if !ok {
		t.Fatal("caption text missing")
	}
	baseInk := textInkHeight(tt, base.Bounds, a.pal.text)
	if baseInk < 7 {
		t.Fatalf("no measurable caption glyphs: %d", baseInk)
	}
	for _, scale := range []float32{1.25, 1.5, 2} {
		tt.SetPreferences(ui.Preferences{TextScale: scale})
		settled(tt)
		info, ok := tt.AccessByRole(ui.RoleText, "Evening")
		if !ok || math.Abs(float64(info.Bounds.H-base.Bounds.H*scale)) > 1 {
			t.Fatalf("title slot did not scale: scale=%g base=%+v got=%+v", scale, base.Bounds, info.Bounds)
		}
		ink := textInkHeight(tt, info.Bounds, a.pal.text)
		// 光栅化字形的边缘行受提示和抗锯齿影响，不按线性像素数断言；布局高度另行精确检查。
		minInk := baseInk + max(1, int((scale-1)*float32(baseInk)*0.5))
		if ink < minInk {
			t.Fatalf("glyphs did not enlarge: scale=%g ink=%d min=%d base=%d", scale, ink, minInk, baseInk)
		}
		meta, _ := tt.AccessByRole(ui.RoleText, "Artist · 12 songs")
		slot := mediaTitleSize * scale * mediaTitleLeading * 2
		if gap := meta.Bounds.Y - info.Bounds.Y; math.Abs(float64(gap-slot-mediaCaptionGap)) > 1 {
			t.Fatalf("caption slot=%g gap=%g want=%g", slot, gap, slot+mediaCaptionGap)
		}
		if info.Bounds.Y+info.Bounds.H > meta.Bounds.Y {
			t.Fatal("title crosses into metadata")
		}
	}
}

func TestArcMediaCardPageSemanticsAndQueue(t *testing.T) {
	for _, scene := range []string{"playlist", "album", "artist", "podcast", "station", "link"} {
		t.Run(scene, func(t *testing.T) {
			a := mediaCardPage(scene, false)
			writes := 0
			stationAsked := make(chan string, 1)
			f := fake(a)
			f.stationNext = func(id string) ([]music.Track, error) { stationAsked <- id; return nil, nil }
			f.like = func(string, bool) error { writes++; return nil }
			f.create = func(string) (*music.Playlist, error) { writes++; return nil, nil }
			f.rename = func(string, string) error { writes++; return nil }
			f.remove = func(string) error { writes++; return nil }
			f.saveAlbum = func(string, bool) error { writes++; return nil }
			f.subscribe = func(string, bool) error { writes++; return nil }
			without(a, "like", "createPlaylist", "renamePlaylist", "deletePlaylist", "saveAlbum", "subscribeShow")
			if scene == "playlist" {
				tracks := sourced(song("played", "From this playlist"))
				a.playlists["col-0000"] = &music.Playlist{ID: "col-0000", Name: "Collection 0000", Tracks: tracks}
				a.freshPl["col-0000"] = true
			}
			tt := newTester(t, a.view, 1180, 900)
			settled(tt)
			if scene == "station" {
				tt.Scroll(ui.Point{X: 800, Y: 420}, 0, 180)
				settled(tt)
			}
			if _, ok := tt.AccessByRole(ui.RoleButton, "Collection 0000"); !ok {
				t.Fatal("open action missing")
			}
			play, hasPlay := tt.AccessByRole(ui.RoleButton, "Play Collection 0000")
			wantPlay := scene == "playlist" || scene == "podcast" || scene == "station"
			if hasPlay != wantPlay {
				t.Fatalf("play=%t want=%t", hasPlay, wantPlay)
			}
			if wantPlay && (math.Abs(float64(play.Bounds.W-32)) > 0.5 || math.Abs(float64(play.Bounds.H-32)) > 0.5) {
				t.Fatalf("play target=%+v", play.Bounds)
			}
			before := append([]music.Track(nil), a.pl.Queue()...)
			if scene == "playlist" {
				tt.Focus("Play Collection 0000")
				tt.Key(0, ui.KeyEnter)
				settled(tt)
				if a.route.page != pageSearch || a.pl.Current() == nil || a.pl.Current().ID != "played" {
					t.Fatalf("play opened route or failed: %+v %+v", a.route, a.pl.Current())
				}
			} else if scene == "station" {
				if err := tt.Focus("Play Collection 0000"); err != nil {
					t.Fatal(err)
				}
				tt.Key(0, ui.KeyEnter)
				if id := wait(t, stationAsked, "station callback"); id != "col-0000" {
					t.Fatalf("station callback asked %q", id)
				}
				settled(tt)
				if a.route.page != pageStations || !reflect.DeepEqual(before, a.pl.Queue()) {
					t.Fatalf("station play navigated or changed queue: route=%+v", a.route)
				}
			} else {
				tt.Focus("Collection 0000")
				tt.Key(0, ui.KeyEnter)
				settled(tt)
				if !reflect.DeepEqual(before, a.pl.Queue()) {
					t.Fatal("navigation changed queue")
				}
				switch scene {
				case "album":
					if a.route.page != pageAlbum || a.route.id != "col-0000" {
						t.Fatalf("album did not open: %+v", a.route)
					}
				case "artist":
					if a.route.page != pageArtist || a.route.id != "col-0000" {
						t.Fatalf("artist did not open: %+v", a.route)
					}
				case "podcast":
					if a.route.page != pageShow || a.route.id != "col-0000" {
						t.Fatalf("podcast did not open: %+v", a.route)
					}
				case "link":
					if a.route.page != pageBrowse || a.route.id != "0" {
						t.Fatalf("browse link did not open: %+v", a.route)
					}
				}
			}
			if writes != 0 {
				t.Fatalf("read-only card invoked %d write APIs", writes)
			}
		})
	}
}

func podcastRowApp(description string) (*app, music.Show) {
	a := collectionSearchApp(music.SearchShows, 1)
	show := music.Show{
		ID: "show-row", Name: "在雨停后的站台听见远处的列车 · Distant Trains After the Rain",
		Publisher: "The Northbound Ensemble · 北行乐团", EpisodeCount: 12, Description: description,
	}
	a.searches[a.route].res.Shows = []music.Show{show}
	return a, show
}

func inkRows(img *image.RGBA, left, right, top, bottom int, bg style.Color) (int, int) {
	first, last := -1, -1
	for y := max(0, top); y < min(img.Bounds().Dy(), bottom); y++ {
		for x := max(0, left); x < min(img.Bounds().Dx(), right); x++ {
			p := img.RGBAAt(x, y)
			if absDiff(p.R, bg.R)+absDiff(p.G, bg.G)+absDiff(p.B, bg.B) > 60 {
				if first < 0 {
					first = y
				}
				last = y
				break
			}
		}
	}
	return first, last
}

func TestArcMediaPodcastRowsScale(t *testing.T) {
	desc := "Late night conversations from the northern coast · 来自北海岸的深夜对谈，在雨停后的站台继续。"
	a, show := podcastRowApp(desc)
	tt := newTester(t, a.view, 600, 700)
	settled(tt)
	row, ok := tt.AccessByRole(ui.RoleButton, show.Name)
	if !ok {
		t.Fatal("podcast row action missing")
	}
	base := row.Bounds.H
	for _, scale := range []float32{1.25, 1.5, 2} {
		tt.SetPreferences(ui.Preferences{TextScale: scale})
		settled(tt)
		row, _ = tt.AccessByRole(ui.RoleButton, show.Name)
		if row.Bounds.H <= base || row.Bounds.H < 84 {
			t.Fatalf("row height did not grow: scale=%g base=%g now=%g", scale, base, row.Bounds.H)
		}
		// 子文本不暴露独立无障碍节点；扫描行文本列的像素，确认放大后的字形没有进入裁切区。
		left := int(row.Bounds.X + 12 + 64 + 14)
		right := int(row.Bounds.X + row.Bounds.W - 12)
		top, bottom := inkRows(tt.Image(), left, right, int(row.Bounds.Y), int(row.Bounds.Y+row.Bounds.H), a.pal.bg)
		if top < 0 || float32(top-int(row.Bounds.Y)) < 8 || float32(int(row.Bounds.Y+row.Bounds.H)-1-bottom) < 8 {
			t.Fatalf("scale=%g glyphs clipped by row padding: top=%d bottom=%d row=%+v", scale, top, bottom, row.Bounds)
		}
		if float32(bottom-top+1) < 45*scale {
			t.Fatalf("scale=%g scaled glyph block too short: %d pixels", scale, bottom-top+1)
		}
	}
	noDesc, show := podcastRowApp("")
	nt := newTester(t, noDesc.view, 600, 700)
	settled(nt)
	shortRow, _ := nt.AccessByRole(ui.RoleButton, show.Name)
	if shortRow.Bounds.H >= row.Bounds.H || shortRow.Bounds.H < 84 {
		t.Fatalf("description-less row did not collapse to natural height: with=%g without=%g", row.Bounds.H, shortRow.Bounds.H)
	}
}

func TestArcMediaCardLongNamesAndVirtualization(t *testing.T) {
	for _, scene := range []string{"playlist", "album", "artist", "podcast", "link"} {
		a := mediaCardPage(scene, true)
		tt := newTester(t, a.view, 880, 900)
		tt.SetPreferences(ui.Preferences{TextScale: 2})
		settled(tt)
		for _, info := range tt.AccessAll() {
			if info.Role == ui.RoleText && !info.Offscreen && info.Bounds.X >= mainContentLeft() && info.Bounds.X+info.Bounds.W > 880 {
				t.Fatalf("%s text overflow: %+v", scene, info)
			}
		}
	}
	a := collectionApp("search-playlists", 1000)
	tt := newTester(t, a.view, 880, 580)
	tt.SetPreferences(ui.Preferences{TextScale: 2})
	settled(tt)
	count := 0
	for _, s := range tt.Texts() {
		if strings.HasPrefix(s, "Collection ") {
			count++
		}
	}
	if count == 0 || count > 100 {
		t.Fatalf("built %d card labels", count)
	}
	if _, ok := tt.Find("Collection 0999"); ok {
		t.Fatal("virtual list built last card before scroll")
	}
}
