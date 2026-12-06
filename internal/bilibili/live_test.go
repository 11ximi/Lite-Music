package bilibili

import (
	"net/http"
	"os"
	"testing"

	"github.com/YisuCoder/Lite-Music/internal/music"
)

type statusTransport struct {
	base http.RoundTripper
	t    *testing.T
}

func (s statusTransport) RoundTrip(r *http.Request) (*http.Response, error) {
	base := s.base
	if base == nil {
		base = http.DefaultTransport
	}
	res, err := base.RoundTrip(r)
	if res != nil {
		s.t.Logf("HTTP status=%d", res.StatusCode)
	}
	return res, err
}

func TestLivePublicReadOnly(t *testing.T) {
	// An explicitly enabled public smoke check reads search, popular videos and comments without an account.
	if os.Getenv("BILIBILI_LIVE") != "1" {
		t.Skip("set BILIBILI_LIVE=1 to check public Bilibili endpoints")
	}
	s := New(t.TempDir())
	defer s.Close()
	// Log only HTTP status and shapes/counts, never requests, cookies or response bodies.
	s.client.Transport = statusTransport{base: s.client.Transport, t: t}
	search, err := s.Search("music", music.SearchTracks, 0)
	if err != nil {
		t.Error("public search failed")
	} else {
		t.Logf("search count=%d format=tracks", len(search.Tracks))
		if len(search.Tracks) == 0 {
			t.Error("empty public search")
		}
		for _, track := range search.Tracks {
			if !bvPattern.MatchString(track.ID) {
				t.Error("invalid search ID format")
			}
		}
	}
	popular, err := s.Browse("popular")
	if err != nil {
		t.Fatal("public popular failed")
	}
	if len(popular.Sections) == 0 || len(popular.Sections[0].Tracks) == 0 {
		t.Fatal("empty public popular")
	}
	tracks := popular.Sections[0].Tracks
	t.Logf("popular count=%d format=tracks", len(tracks))
	comments, err := s.Comments(tracks[0].ID, 0)
	if err != nil {
		t.Error("public comments failed")
	} else {
		t.Logf("comments count=%d format=comments", len(comments.Comments))
		for _, c := range comments.Comments {
			if !validNumber(c.ID) {
				t.Error("invalid comment ID format")
			}
		}
	}
}
