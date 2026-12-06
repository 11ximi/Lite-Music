package qqmusic

import (
	"net/http"
	"os"
	"testing"
)

type statusTransport struct {
	t    *testing.T
	base http.RoundTripper
}

func (r statusTransport) RoundTrip(req *http.Request) (*http.Response, error) {
	res, e := r.base.RoundTrip(req)
	if res != nil {
		r.t.Logf("HTTP status=%d", res.StatusCode)
	}
	return res, e
}
func TestLivePublicReadOnly(t *testing.T) {
	// The opt-in live check verifies public search, chart and LRC formats without logging credentials or URLs.
	if os.Getenv("QQ_LIVE") != "1" {
		t.Skip("set QQ_LIVE=1 to check public QQ Music endpoints")
	}
	s := New(t.TempDir())
	defer s.Close()
	s.client.Transport = statusTransport{t, http.DefaultTransport}
	o, e := s.begin(false)
	if e != nil {
		t.Fatal("initialization failed")
	}
	d, e := s.searchSongs(o, "Jay Chou", 1, 3)
	if e != nil {
		t.Fatal("public search failed")
	}
	tracks := s.tracks(o, rows(d["list"]))
	t.Logf("search count=%d format=tracks", len(tracks))
	if len(tracks) == 0 {
		t.Fatal("empty public search")
	}
	if s.mediaMid(o, tracks[0].ID) == "" {
		t.Fatal("search result has no media mid")
	}
	links, e := s.charts(o)
	if e != nil {
		t.Fatal("public charts failed")
	}
	t.Logf("charts count=%d format=links", len(links))
	if len(links) == 0 {
		t.Fatal("empty charts")
	}
	l, e := s.Lyrics(tracks[0].ID)
	if e != nil {
		t.Fatal("public lyrics failed")
	}
	t.Logf("lyrics bytes=%d translation_bytes=%d format=LRC", len(l.LRC), len(l.Translation))
	if l.LRC == "" {
		t.Fatal("empty lyrics")
	}
}
