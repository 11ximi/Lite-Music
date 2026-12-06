package soda

import (
	"net/http"
	"os"
	"testing"
)

type statusTransport struct {
	base http.RoundTripper
	t    *testing.T
}

func (rt statusTransport) RoundTrip(r *http.Request) (*http.Response, error) {
	response, err := rt.base.RoundTrip(r)
	if response != nil {
		rt.t.Logf("HTTP status=%d", response.StatusCode)
	}
	return response, err
}
func TestLivePublicCatalogue(t *testing.T) {
	// An explicitly enabled guest check reads discovery, one public playlist and its first track's lyrics.
	if os.Getenv("SODA_LIVE") != "1" {
		t.Skip("set SODA_LIVE=1 to check public endpoints")
	}
	s := New(t.TempDir())
	defer s.Close()
	s.client.Transport = statusTransport{base: http.DefaultTransport, t: t}
	home, err := s.Home()
	if err != nil {
		t.Fatal(err)
	}
	t.Logf("sections=%d", len(home.Sections))
	id := ""
	for _, section := range home.Sections {
		t.Logf("playlists=%d categories=%d", len(section.Playlists), len(section.Links))
		if id == "" && len(section.Playlists) > 0 {
			id = section.Playlists[0].ID
		}
	}
	if id == "" {
		t.Fatal("no public playlist returned")
	}
	playlist, err := s.Playlist(id)
	if err != nil {
		t.Fatal(err)
	}
	t.Logf("tracks=%d", len(playlist.Tracks))
	if len(playlist.Tracks) == 0 {
		t.Fatal("public playlist has no tracks")
	}
	lyrics, err := s.Lyrics(playlist.Tracks[0].ID)
	if err != nil {
		t.Fatal(err)
	}
	format := "empty"
	if len(lyrics.Lines) > 0 {
		format = "YRC"
	} else if lyrics.LRC != "" {
		format = "LRC"
	}
	words := 0
	for _, line := range lyrics.Lines {
		words += len(line.Words)
	}
	t.Logf("lyric_format=%s lines=%d words=%d", format, len(lyrics.Lines), words)
}
