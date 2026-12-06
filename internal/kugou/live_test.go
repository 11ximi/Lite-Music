package kugou

import (
	"net/http"
	"os"
	"testing"
)

type statusTransport struct {
	base     http.RoundTripper
	statuses []int
}

func (t *statusTransport) RoundTrip(r *http.Request) (*http.Response, error) {
	res, e := t.base.RoundTrip(r)
	if res != nil {
		t.statuses = append(t.statuses, res.StatusCode)
	}
	return res, e
}
func TestLivePublic(t *testing.T) {
	// The opt-in live check reads only public search, charts and lyric data, logging counts and formats only.
	if os.Getenv("KUGOU_LIVE") != "1" {
		t.Skip("set KUGOU_LIVE=1 to check public KuGou endpoints")
	}
	s := New(t.TempDir())
	defer s.Close()
	tr := &statusTransport{base: http.DefaultTransport}
	s.client.Transport = tr
	search, e := s.Search("MyGO", "tracks", 0)
	t.Logf("search HTTP statuses: %v", tr.statuses)
	tr.statuses = nil
	if e != nil {
		t.Fatal("public search failed")
	}
	t.Logf("search count: %d; more: %t", len(search.Tracks), search.More)
	if len(search.Tracks) == 0 {
		t.Fatal("public search returned no tracks")
	}
	charts, e := s.Browse("charts")
	t.Logf("charts HTTP statuses: %v", tr.statuses)
	tr.statuses = nil
	if e != nil {
		t.Fatal("public charts failed")
	}
	count := 0
	for _, section := range charts.Sections {
		count += len(section.Links)
	}
	t.Logf("chart count: %d", count)
	if count == 0 {
		t.Fatal("no public charts")
	}
	lyrics, e := s.Lyrics(search.Tracks[0].ID)
	t.Logf("lyrics HTTP statuses: %v", tr.statuses)
	if e != nil {
		t.Fatal("public lyrics failed")
	}
	t.Logf("lyrics format: LRC; bytes: %d", len(lyrics.LRC))
}
