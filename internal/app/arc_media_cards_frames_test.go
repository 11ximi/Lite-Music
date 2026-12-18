package app

import (
	"fmt"
	"testing"

	"github.com/YisuCoder/Lite-Music/internal/music"
	"github.com/egoist/mygo/ui"
)

func mediaCardPage(scene string, long bool) *app {
	var a *app
	switch scene {
	case "playlist":
		a = collectionApp("search-playlists", 6)
	case "album":
		a = collectionApp("search-albums", 6)
	case "artist":
		a = collectionApp("search-artists", 6)
	case "podcast":
		a = collectionApp("podcasts", 6)
	case "station":
		a = collectionApp("radio", 6)
	case "show-row":
		a = collectionApp("search-shows", 6)
	case "link":
		a = newTestApp()
		var links []music.Link
		for i := range 6 {
			links = append(links, music.Link{Page: fmt.Sprint(i), Title: fmt.Sprintf("Collection %04d", i), Subtitle: "Browse music", Icon: "music"})
		}
		a.home = &music.Browse{Sections: []music.Section{{Title: "Discover", Links: links}}}
	}
	if long {
		if a.route.page == pageSearch {
			decorateLongCollection(a, "search")
		} else if scene == "podcast" {
			decorateLongCollection(a, "podcasts")
		}
		if scene == "station" {
			a.stations[0].Name = "Long station name · 海边的深夜音乐"
			a.stations[0].Description = "A long station description · 海边深夜音乐与长谈"
		}
		if scene == "link" {
			a.home.Sections[0].Links[0].Title = "NoSpacesABCDEFGHIJKLMNOPQRSTUVWXYZabcdefghijklmnopqrstuvwxyz1234567890"
			a.home.Sections[0].Links[1].Title = "漫长旅途里海岸线旁的音乐 · Along the Coast"
		}
	}
	return a
}

func TestArcMediaCardFrames(t *testing.T) {
	dir := framesDir(t)
	for _, dark := range []bool{false, true} {
		theme := "light"
		if dark {
			theme = "dark"
		}
		for _, scene := range []string{"playlist", "album", "artist", "podcast", "station", "link", "show-row"} {
			for _, width := range []float32{880, 1180} {
				height := float32(580)
				if width == 1180 {
					height = 780
				}
				for _, scale := range []float32{1, 1.25, 1.5, 2} {
					a := mediaCardPage(scene, true)
					tt := newTesterWith(t, a.view, width, height, ui.TesterOptions{Dark: dark})
					tt.SetPreferences(ui.Preferences{TextScale: scale})
					settled(tt)
					if scene == "station" {
						tt.Scroll(ui.Point{X: 700, Y: 350}, 0, 400)
						settled(tt)
					}
					saveFrame(t, dir, fmt.Sprintf("media-%s-%g-s%g-%s.png", scene, width, scale, theme), tt.Image())
				}
			}
			a := mediaCardPage(scene, false)
			tt := newTesterWith(t, a.view, 1180, 780, ui.TesterOptions{Dark: dark})
			settled(tt)
			card := "Collection 0000"
			if scene == "station" {
				card = a.stations[0].Name
			}
			if scene == "link" {
				card = a.home.Sections[0].Links[0].Title
			}
			if scene == "show-row" {
				card = a.searches[a.route].res.Shows[0].Name
				tt.Scroll(ui.Point{X: 760, Y: 400}, 0, 180)
				settled(tt)
			}
			if scene == "station" {
				tt.Scroll(ui.Point{X: 800, Y: 400}, 0, 120)
				settled(tt)
			}
			if scene == "station" {
				// The banner repeats the station name; focus the uniquely named play action and walk back to the card.
				if err := tt.Focus("Play " + card); err != nil {
					t.Fatalf("%s dark=%t focus play: %v", scene, dark, err)
				}
				tt.Key(ui.Shift, ui.KeyTab)
				settled(tt)
			} else if err := tt.Focus(card); err != nil {
				t.Fatalf("%s dark=%t: %v (card %s)", scene, dark, err, card)
			}
			settled(tt)
			saveFrame(t, dir, "media-"+scene+"-open-focus-"+theme+".png", tt.Image())
			if scene == "playlist" || scene == "podcast" || scene == "station" {
				// Tab is deliberately used: the old card does not expose this focus visibly.
				play := "Play Collection 0000"
				if scene == "station" {
					play = "Play " + a.stations[0].Name
				}
				tt.Key(0, ui.KeyTab)
				settled(tt)
				if !tt.Focused(play) {
					t.Fatalf("%s dark=%t play focus missed (%s)", scene, dark, play)
				}
				saveFrame(t, dir, "media-"+scene+"-play-focus-"+theme+".png", tt.Image())
			}
			a = mediaCardPage(scene, false)
			tt = newTesterWith(t, a.view, 1180, 780, ui.TesterOptions{Dark: dark})
			settled(tt)
			if scene == "show-row" {
				tt.Scroll(ui.Point{X: 760, Y: 400}, 0, 180)
				settled(tt)
			}
			if scene == "station" {
				tt.Scroll(ui.Point{X: 800, Y: 400}, 0, 120)
				settled(tt)
			}
			hover, ok := tt.AccessByRole(ui.RoleButton, card)
			if !ok {
				t.Fatalf("%s dark=%t hover card missing: %s", scene, dark, card)
			}
			tt.MoveTo(hover.Bounds.Center())
			settled(tt)
			saveFrame(t, dir, "media-"+scene+"-hover-"+theme+".png", tt.Image())
		}
		for _, scene := range []string{"playlist", "album", "artist", "podcast", "station", "show-row"} {
			a := mediaCardPage(scene, false)
			if a.route.page == pageSearch {
				a.searches[a.route].res = music.SearchResult{}
				a.searches[a.route].page = paged{loading: true}
			}
			if scene == "podcast" {
				a.subscribed = nil
				a.subscribedOnce = false
				a.subscribedBusy = true
			}
			if scene == "station" {
				a.stations = nil
				a.stationsOnce = false
				a.stationsBusy = true
			}
			tt := newTesterWith(t, a.view, 880, 580, ui.TesterOptions{Dark: dark})
			tt.SetPreferences(ui.Preferences{TextScale: 2, ReduceMotion: true})
			settled(tt)
			saveFrame(t, dir, "media-"+scene+"-skeleton-200-"+theme+".png", tt.Image())
		}
	}
}
