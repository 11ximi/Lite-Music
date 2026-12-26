package app

import (
	"fmt"
	"testing"
	"time"

	"github.com/egoist/mygo/ui"

	"github.com/11ximi/lite-music/internal/lyrics"
	"github.com/11ximi/lite-music/internal/music"
	"github.com/11ximi/lite-music/internal/netease"
)

func scrollingLyrics(n int) *app {
	a := arcNPBase()
	lines := make([]lyrics.Line, n)
	for i := range lines {
		at := time.Duration(i) * 5 * time.Second
		line := lyrics.Line{At: at, End: at + 5*time.Second, Text: fmt.Sprintf("Line %d", i)}
		line.Words = lyrics.SpreadWords(line.Text, line.At, line.End)
		lines[i] = line
	}
	a.pl.SetLyrics(lines)
	a.pl.Hold(0)
	return a
}

func TestScrollbarFromOutside(t *testing.T) {
	for _, name := range []string{"discover", "home", "playlist", "lyrics", "queue"} {
		t.Run(name, func(t *testing.T) {
			a := newTestApp()
			switch name {
			case "discover":
				a.library.id, a.route.src = netease.ID, netease.ID
				a.home = &music.Browse{Sections: []music.Section{{Playlists: arcHomeVirtualApp(60).mine}}}
			case "home":
				a = arcHomeVirtualApp(100)
			case "playlist":
				a.route = locatePlaylist(a, a.library, "Long playlist")
			case "lyrics":
				a = scrollingLyrics(100)
			case "queue":
				a = arcNPWall(100, 0, false)
				a.npPane = paneQueue
			}
			tt := newTester(t, a.view, 1180, 780)
			tt.MoveTo(ui.Point{X: 1181, Y: 100})
			settled(tt)
			s := a.trackListScroll
			p := ui.Point{X: 1180 - shellInset - shellBorder - 6, Y: mainHeaderHeight(ui.TitleBar{}) + 32}
			if a.nowPlaying {
				s = a.lyricScroll
				if name == "queue" {
					s = a.queueScroll
				}
				p = ui.Point{X: 1180 - 24 - 6, Y: 42 + npTopGap + npTabHeight + 16}
			}
			if s == nil || s.MaxY() < 500 {
				t.Fatal("expected a long scrollable view")
			}
			before := tt.Image().RGBAAt(int(p.X), int(p.Y))
			tt.MoveTo(ui.Point{X: p.X - 70, Y: p.Y + 120})
			if hovered := tt.Image().RGBAAt(int(p.X), int(p.Y)); hovered != before {
				t.Errorf("thumb hidden until hover: %v -> %v", before, hovered)
			}
			tt.MoveTo(ui.Point{X: 1181, Y: p.Y})
			settled(tt)
			end := ui.Point{X: p.X + 80, Y: p.Y + 180}
			tt.Drag(p, end)
			if tt.WindowDrags() != 0 || s.Y() <= 0 {
				t.Fatalf("drag did not scroll at %+v, max=%v", p, s.MaxY())
			}
		})
	}
}

func TestSongPickerScrollbar(t *testing.T) {
	a, tt := wallAppSized(t, 300, 0, 1180, 780, 1)
	first := a.pl.Current()
	tt.MoveTo(ui.Point{X: 1181, Y: 100})
	p := ui.Point{X: 1180 - 24 - 6, Y: 42 + npTopGap + npTabHeight + 16}
	tt.Drag(p, ui.Point{X: p.X + 40, Y: p.Y + 220})
	settled(tt)
	if a.pl.Current() != first {
		t.Fatal("dragging selected another track")
	}
	for _, item := range tt.AccessAll() {
		if item.Role == ui.RoleListItem && item.Bounds.Y > p.Y && item.Bounds.Y < 600 && item.Name > "歌030" {
			return
		}
	}
	t.Fatal("song picker did not scroll to later songs")
}
