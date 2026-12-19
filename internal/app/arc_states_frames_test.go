package app

import (
	"fmt"
	"os"
	"path/filepath"
	"runtime"
	"testing"

	"github.com/egoist/mygo/ui"

	"github.com/YisuCoder/Lite-Music/internal/music"
)

func stateFrameTracks() []music.Track {
	return sourced(
		music.Track{
			ID: "sf-1", Name: "First Light", Duration: 200000,
			Artists: []music.Artist{{ID: "ar-1", Name: "The Polar Lights"}},
			Album:   music.Album{ID: "al-1", Name: "Polar Night"},
		},
		music.Track{
			ID: "sf-2", Name: "Slow Harbor", Duration: 230000,
			Artists: []music.Artist{{ID: "ar-1", Name: "The Polar Lights"}},
			Album:   music.Album{ID: "al-1", Name: "Polar Night"},
		},
	)
}

func stateFrameApp(t *testing.T, scene, scanDir, emptyDir string) *app {
	t.Helper()
	switch scene {
	case "local-empty":
		return localApp(t)
	case "local-no-music":
		a := localApp(t)
		a.local.AddFolders(emptyDir)
		for a.local.Scanning() {
			runtime.Gosched()
		}
		a.modelChanged()
		return a
	case "local-scanning":
		a := localApp(t)
		a.local.AddFolders(scanDir)
		return a
	case "sign-in":
		a := newTestApp()
		fake(a).info.Name = "Long Music Service Name · 音乐服务"
		a.account = nil
		a.route = route{page: pageHome, src: "fake"}
		return a
	case "default-empty":
		a := newTestApp()
		a.account = &music.Account{ID: "1", Name: "Alex"}
		a.route = route{page: pageHome, src: "fake"}
		return a
	case "generic-error", "retry-loading":
		a := newTestApp()
		a.account = &music.Account{ID: "1", Name: "Alex"}
		a.route = route{page: pagePlaylist, src: "fake", id: "bad"}
		a.plErr["bad"] = "Couldn't load this playlist: offline. The remote service did not answer after several attempts"
		if scene == "retry-loading" {
			a.loadingPl["bad"] = true
		}
		return a
	case "signin-error":
		a := newTestApp()
		a.account = nil
		a.needsSignIn = true
		a.route = route{page: pagePlaylist, src: "fake", id: "bad"}
		a.plErr["bad"] = "Sign in to fake to see this"
		return a
	case "setup-error":
		a := newTestApp()
		a.account = &music.Account{ID: "1", Name: "Alex"}
		a.needsSetup = true
		a.route = route{page: pagePlaylist, src: "fake", id: "bad"}
		a.plErr["bad"] = "Install ffmpeg to play this source"
		return a
	case "unsupported":
		a := newTestApp()
		a.account = &music.Account{ID: "1"}
		without(a, "purchasedAlbums")
		a.route = route{page: pagePurchasedAlbums, src: "fake"}
		return a
	case "purchased-signin":
		a := newTestApp()
		a.account = nil
		a.needsSignIn = true
		a.route = route{page: pagePurchasedAlbums, src: "fake"}
		return a
	case "page-gone":
		a := newTestApp()
		a.route = route{page: pageSection, src: "fake", id: "missing", query: "0"}
		return a
	case "playlist-empty":
		a := newTestApp()
		a.account = &music.Account{ID: "1"}
		a.playlists["pl"] = &music.Playlist{ID: "pl", Name: "Evening Mix", Owner: "Alex", Tracks: nil}
		a.mine = []music.Playlist{{ID: "pl", Name: "Evening Mix", Mine: true}}
		a.route = route{page: pagePlaylist, src: "fake", id: "pl"}
		return a
	case "album-empty":
		a := newTestApp()
		a.account = &music.Account{ID: "1"}
		a.albums["al"] = &albumData{album: &music.AlbumPage{
			Album:  music.Album{ID: "al", Name: "Silent Album", Artists: []music.Artist{{ID: "ar", Name: "The Polar Lights"}}, Released: "2026-01-01"},
			Tracks: nil,
		}}
		a.route = route{page: pageAlbum, src: "fake", id: "al"}
		return a
	case "liked-empty":
		a := newTestApp()
		a.account = &music.Account{ID: "1", Name: "Alex"}
		a.route = route{page: pageLiked, src: "fake"}
		a.likedPaged = paged{loaded: true}
		return a
	case "show-empty":
		a := newTestApp()
		a.account = &music.Account{ID: "1"}
		a.shows["show"] = &showData{show: &music.Show{ID: "show", Name: "Night Harbor", Publisher: "Host", EpisodeCount: 0}, page: paged{loaded: true}}
		a.route = route{page: pageShow, src: "fake", id: "show"}
		return a
	case "artist-empty":
		a := newTestApp()
		a.account = &music.Account{ID: "1"}
		a.artists["ar"] = &artistData{page: &music.ArtistPage{Artist: music.Artist{ID: "ar", Name: "Quiet Artist"}}}
		a.route = route{page: pageArtist, src: "fake", id: "ar"}
		return a
	case "search-empty":
		a := newTestApp()
		a.account = &music.Account{ID: "1"}
		a.route = route{page: pageSearch, src: "fake", query: "NoResults", kind: music.SearchAlbums}
		a.searches[a.route] = &searchData{res: music.SearchResult{}, page: paged{loaded: true}}
		return a
	case "saved-empty":
		a := newTestApp()
		a.account = &music.Account{ID: "1"}
		a.savedAlbumsPaged = paged{loaded: true}
		a.route = route{page: pageSavedAlbums, src: "fake"}
		return a
	case "permissions":
		a := newTestApp()
		a.account = &music.Account{ID: "1"}
		tracks := stateFrameTracks()
		a.playlists["pl"] = &music.Playlist{ID: "pl", Name: "Pending Mix", Owner: "Alex", Tracks: tracks, PermissionsPending: true}
		a.mine = []music.Playlist{{ID: "pl", Name: "Pending Mix", Mine: true}}
		a.route = route{page: pagePlaylist, src: "fake", id: "pl"}
		return a
	}
	t.Fatalf("unknown state frame scene %q", scene)
	return nil
}

func TestArcStateFrames(t *testing.T) {
	dir := framesDir(t)
	emptyDir := t.TempDir()
	scanDir := t.TempDir()
	// 足够的文件让本地扫描在首帧构建期间仍处于“正在查找音乐”状态。
	for i := range 4000 {
		if err := os.WriteFile(filepath.Join(scanDir, fmt.Sprintf("track-%05d.mp3", i)), []byte("ID3short"), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	full := []string{"local-scanning", "local-empty", "local-no-music", "sign-in", "default-empty", "generic-error", "signin-error", "setup-error", "unsupported", "purchased-signin", "page-gone"}
	for _, dark := range []bool{false, true} {
		theme := "light"
		if dark {
			theme = "dark"
		}
		for _, scene := range full {
			for _, width := range []float32{880, 1180} {
				height := float32(580)
				if width == 1180 {
					height = 780
				}
				for _, scale := range []float32{1, 2} {
					a := stateFrameApp(t, scene, scanDir, emptyDir)
					tt := newTesterWith(t, a.view, width, height, ui.TesterOptions{Dark: dark})
					tt.SetPreferences(ui.Preferences{TextScale: scale})
					settled(tt)
					saveFrame(t, dir, fmt.Sprintf("states-%s-%g-s%g-%s.png", scene, width, scale, theme), tt.Image())
				}
			}
		}
		for _, scene := range []string{"local-empty", "generic-error", "unsupported", "sign-in", "local-scanning"} {
			for _, width := range []float32{880, 1180} {
				height := float32(580)
				if width == 1180 {
					height = 780
				}
				for _, scale := range []float32{1.25, 1.5} {
					a := stateFrameApp(t, scene, scanDir, emptyDir)
					tt := newTesterWith(t, a.view, width, height, ui.TesterOptions{Dark: dark})
					tt.SetPreferences(ui.Preferences{TextScale: scale})
					settled(tt)
					saveFrame(t, dir, fmt.Sprintf("states-%s-%g-s%g-%s.png", scene, width, scale, theme), tt.Image())
				}
			}
		}
		for _, scene := range []string{"playlist-empty", "album-empty", "liked-empty", "show-empty"} {
			for _, width := range []float32{880, 1180} {
				height := float32(580)
				if width == 1180 {
					height = 780
				}
				for _, scale := range []float32{1, 2} {
					a := stateFrameApp(t, scene, scanDir, emptyDir)
					tt := newTesterWith(t, a.view, width, height, ui.TesterOptions{Dark: dark})
					tt.SetPreferences(ui.Preferences{TextScale: scale})
					settled(tt)
					saveFrame(t, dir, fmt.Sprintf("states-%s-%g-s%g-%s.png", scene, width, scale, theme), tt.Image())
				}
			}
		}
		for _, scene := range []string{"artist-empty", "search-empty", "saved-empty", "permissions"} {
			for _, width := range []float32{880, 1180} {
				height := float32(580)
				if width == 1180 {
					height = 780
				}
				for _, scale := range []float32{1, 2} {
					a := stateFrameApp(t, scene, scanDir, emptyDir)
					tt := newTesterWith(t, a.view, width, height, ui.TesterOptions{Dark: dark})
					tt.SetPreferences(ui.Preferences{TextScale: scale})
					settled(tt)
					saveFrame(t, dir, fmt.Sprintf("states-%s-%g-s%g-%s.png", scene, width, scale, theme), tt.Image())
				}
			}
		}

		// Retry, Sign In, Music Sources and Add Folder focus; retry in progress; wrapped actions.
		for _, focus := range []struct{ scene, label string }{
			{"generic-error", "Retry"},
			{"signin-error", "Sign In"},
			{"setup-error", "Music Sources"},
			{"local-empty", "Add a Music Folder"},
		} {
			a := stateFrameApp(t, focus.scene, scanDir, emptyDir)
			tt := newTesterWith(t, a.view, 1180, 780, ui.TesterOptions{Dark: dark})
			settled(tt)
			if err := tt.Focus(focus.label); err != nil {
				t.Fatalf("%s focus: %v", focus.scene, err)
			}
			settled(tt)
			saveFrame(t, dir, fmt.Sprintf("states-%s-focus-%s.png", focus.scene, theme), tt.Image())
		}
		a := stateFrameApp(t, "retry-loading", scanDir, emptyDir)
		tt := newTesterWith(t, a.view, 1180, 780, ui.TesterOptions{Dark: dark})
		settled(tt)
		saveFrame(t, dir, "states-retry-loading-"+theme+".png", tt.Image())

		for _, scene := range []string{"signin-error", "setup-error"} {
			a := stateFrameApp(t, scene, scanDir, emptyDir)
			tt := newTesterWith(t, a.view, 640, 420, ui.TesterOptions{Dark: dark})
			tt.SetPreferences(ui.Preferences{TextScale: 2})
			settled(tt)
			saveFrame(t, dir, fmt.Sprintf("states-%s-wrap-640-s2-%s.png", scene, theme), tt.Image())
			tt.Scroll(ui.Point{X: 320, Y: 210}, 0, 10000)
			settled(tt)
			saveFrame(t, dir, fmt.Sprintf("states-%s-wrap-640-s2-%s-bottom.png", scene, theme), tt.Image())
		}
	}
}
