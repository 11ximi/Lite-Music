package soda

import (
	"errors"
	"net/http"
	"strings"
	"sync/atomic"
	"testing"
	"time"

	"github.com/YisuCoder/Lite-Music/internal/music"
)

func TestResponseBoundaries(t *testing.T) {
	// Redirects, oversized documents, invalid JSON and business failures produce bounded sanitized errors.
	for _, mode := range []string{"redirect", "oversized", "invalid", "extra", "business", "http"} {
		t.Run(mode, func(t *testing.T) {
			var calls atomic.Int32
			s := testSource(t, func(w http.ResponseWriter, r *http.Request) {
				calls.Add(1)
				switch mode {
				case "redirect":
					w.Header().Set("Location", "/redirected")
					w.WriteHeader(302)
				case "oversized":
					_, _ = w.Write([]byte(strings.Repeat(" ", responseLimit+1)))
				case "invalid":
					_, _ = w.Write([]byte("not JSON private body"))
				case "extra":
					_, _ = w.Write([]byte(`{} {"secret":"private body"}`))
				case "business":
					_, _ = w.Write([]byte(`{"status_info":{"status_code":2046,"status_msg":"private body"}}`))
				case "http":
					w.WriteHeader(403)
					_, _ = w.Write([]byte("private body"))
				}
			})
			_, err := s.Lyrics("1")
			if !errors.Is(err, music.ErrUnavailable) || strings.Contains(err.Error(), "private body") {
				t.Fatal("missing sanitized error", err)
			}
			if calls.Load() != 1 {
				t.Fatal("request retried or redirected")
			}
		})
	}
}
func TestCloseCancelsAndAllowsReuse(t *testing.T) {
	// Closing a source cancels its current request while a later operation gets a fresh context.
	entered := make(chan struct{})
	canceled := make(chan struct{})
	var calls atomic.Int32
	s := testSource(t, func(w http.ResponseWriter, r *http.Request) {
		if calls.Add(1) == 1 {
			close(entered)
			<-r.Context().Done()
			close(canceled)
			return
		}
		sendJSON(t, w, object{"lyric": object{"content": "[00:01]Later"}})
	})
	done := make(chan error, 1)
	go func() { _, err := s.Lyrics("1"); done <- err }()
	select {
	case <-entered:
	case <-time.After(5 * time.Second):
		t.Fatal("request did not start")
	}
	if err := s.Close(); err != nil {
		t.Fatal(err)
	}
	select {
	case err := <-done:
		if !errors.Is(err, music.ErrUnavailable) {
			t.Fatal("request did not fail", err)
		}
	case <-time.After(5 * time.Second):
		t.Fatal("request did not cancel")
	}
	select {
	case <-canceled:
	case <-time.After(5 * time.Second):
		t.Fatal("server did not receive cancellation")
	}
	lyrics, err := s.Lyrics("1")
	if err != nil || lyrics.LRC != "[00:01]Later" {
		t.Fatal("source not reusable", err)
	}
}
func TestCloseCancelsPagination(t *testing.T) {
	// Closing during a playlist operation cancels the shared context so it cannot request another page.
	var s *Source
	var calls atomic.Int32
	s = testSource(t, func(w http.ResponseWriter, r *http.Request) {
		calls.Add(1)
		_ = s.Close()
		sendJSON(t, w, object{"playlist": object{"id": 1}, "media_resources": []any{trackResource("1")}, "next_cursor": "2", "has_more": true})
	})
	if _, err := s.Playlist("1"); !errors.Is(err, music.ErrUnavailable) {
		t.Fatal("canceled playlist succeeded", err)
	}
	if calls.Load() != 1 {
		t.Fatal("canceled pagination continued")
	}
}
func TestRejectHTTPAPIEndpoint(t *testing.T) {
	// An injected plaintext endpoint is rejected before any request is sent.
	s := New(t.TempDir())
	defer s.Close()
	s.endpoint = "http://example.test"
	if _, err := s.Lyrics("1"); !errors.Is(err, music.ErrUnavailable) {
		t.Fatal("plaintext API accepted", err)
	}
}
