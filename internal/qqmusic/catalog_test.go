package qqmusic

import (
	"fmt"
	"net/http"
	"strings"
	"testing"
	"time"

	"github.com/YisuCoder/Lite-Music/internal/music"
)

func TestCatalogFallbackAndBrowsePages(t *testing.T) {
	// 专辑和歌手结果按 mid 筛选，榜单和新专辑保留翻页偏移。
	s := testSource(t, func(w http.ResponseWriter, r *http.Request) {
		if strings.Contains(r.URL.Path, "songlist") {
			reply(w, object{"data": object{"list": []any{object{"dissid": 123, "dissname": "List"}}}})
			return
		}
		if strings.Contains(r.URL.Path, "smartbox") {
			reply(w, object{"data": object{"song": object{"itemlist": []any{object{"name": "Song"}}}, "singer": object{"itemlist": []any{object{"name": "Song"}, object{"name": "Singer"}}}}})
			return
		}
		k, m := moduleRequest(t, r)
		p := obj(m["param"])
		switch str(m["method"]) {
		case "DoSearchForQQMusicDesktop":
			song := object{"list": []any{object{"mid": "songA", "name": "Song", "album": object{"mid": "albumA", "name": "Album"}, "singer": []any{object{"mid": "artistA", "name": "Singer"}}}, object{"mid": "songB", "album": object{"mid": "albumB", "name": "Album"}, "singer": []any{object{"mid": "artistB", "name": "Singer"}}}}}
			moduleReply(w, k, object{"body": object{"song": song}, "meta": object{"sum": 2}})
		case "GetAlbumDetail":
			moduleReply(w, k, object{"basicInfo": object{"albumName": "Album"}, "singer": object{"singerList": []any{object{"mid": "artistA", "name": "Singer"}}}})
		case "GetAll":
			moduleReply(w, k, object{"group": []any{object{"toplist": []any{object{"topId": 26, "title": "Chart"}}}}})
		case "GetDetail":
			if str(p["period"]) == "" {
				moduleReply(w, k, object{"data": object{"period": "2026-01"}})
				return
			}
			moduleReply(w, k, object{"data": object{"period": "2026-01", "title": "Chart", "totalNum": 100}, "songInfoList": []any{object{"mid": "songA"}}})
		case "get_new_album_info":
			list := []any{}
			for i := 0; i < int(number(p["num"])); i++ {
				list = append(list, object{"mid": fmt.Sprintf("album%d", i), "name": "Album"})
			}
			moduleReply(w, k, object{"albums": list})
		default:
			t.Error("unexpected module")
			w.WriteHeader(500)
		}
	})
	album, e := s.Album("albumA")
	if e != nil || len(album.Tracks) != 1 || album.Tracks[0].ID != "songA" {
		t.Fatal("album included another mid", e)
	}
	artist, e := s.Artist("ar:artistA:Singer")
	if e != nil || len(artist.Tracks) != 1 || len(artist.Albums) != 1 {
		t.Fatal("artist included unrelated singer", e)
	}
	for _, kind := range []music.SearchKind{music.SearchAlbums, music.SearchArtists} {
		result, e := s.Search("q", kind, 0)
		if e != nil || result.Len() != 2 {
			t.Fatal("derived search mapping failed", e)
		}
	}
	suggestions, e := s.Suggest("q")
	if e != nil || len(suggestions) != 2 {
		t.Fatal("suggestion deduplication failed", e)
	}
	chart, e := s.Browse("top:26")
	if e != nil || chart.Sections[0].MorePage != "top:26|2026-01|30" || len(chart.Sections[0].Tracks) != 1 {
		t.Fatal("chart continuation failed", e)
	}
	albums, e := s.Browse("newalbums|20")
	if e != nil || len(albums.Sections[0].Albums) != 20 || albums.Sections[0].MorePage != "newalbums|40" {
		t.Fatal("release continuation failed", e)
	}
	for _, page := range []string{"charts", "playlists"} {
		if _, e = s.Browse(page); e != nil {
			t.Fatal("browse failed", e)
		}
	}
	home, e := s.Home()
	if e != nil || len(home.Sections) != 4 || len(home.Sections[0].Tracks) != 1 {
		t.Fatal("home mapping failed", e)
	}
}

// 首页四组请求应同时开始，避免此前串行等待；榜单周期校正仍须完成。
func TestHomeLoadsIndependentSectionsConcurrently(t *testing.T) {
	arrived := make(chan string, 4)
	release := make(chan struct{})
	s := testSource(t, func(w http.ResponseWriter, r *http.Request) {
		if strings.Contains(r.URL.Path, "songlist") {
			arrived <- "featured"
			select {
			case <-release:
			case <-r.Context().Done():
				return
			}
			reply(w, object{"data": object{"list": []any{object{"dissid": 123, "dissname": "List"}}}})
			return
		}
		k, m := moduleRequest(t, r)
		method := str(m["method"])
		if method != "GetDetail" || str(obj(m["param"])["period"]) == "" {
			arrived <- method
			select {
			case <-release:
			case <-r.Context().Done():
				return
			}
		}
		switch method {
		case "GetDetail":
			if str(obj(m["param"])["period"]) == "" {
				moduleReply(w, k, object{"data": object{"period": "2026-01"}})
			} else {
				moduleReply(w, k, object{"data": object{"period": "2026-01", "totalNum": 100}, "songInfoList": []any{object{"mid": "songA"}}})
			}
		case "GetAll":
			moduleReply(w, k, object{"group": []any{object{"toplist": []any{object{"topId": 26, "title": "Chart"}}}}})
		case "get_new_album_info":
			moduleReply(w, k, object{"albums": []any{object{"mid": "albumA", "name": "Album"}}})
		default:
			t.Errorf("unexpected method %s", method)
			w.WriteHeader(500)
		}
	})
	// 即使串行实现回归导致等待失败，也先解除服务端屏障，避免测试服务器挂起。
	t.Cleanup(func() {
		select {
		case <-release:
		default:
			close(release)
		}
	})
	type result struct {
		page *music.Browse
		err  error
	}
	done := make(chan result, 1)
	go func() { page, err := s.Home(); done <- result{page, err} }()
	seen := map[string]bool{}
	for len(seen) < 4 {
		select {
		case name := <-arrived:
			seen[name] = true
		case <-time.After(5 * time.Second):
			t.Fatalf("首页请求仍互相等待，已开始：%v", seen)
		}
	}
	close(release)
	select {
	case got := <-done:
		if got.err != nil {
			t.Fatal(got.err)
		}
		sections := got.page.Sections
		if len(sections) != 4 || len(sections[0].Tracks) != 1 || sections[0].MorePage != "top:26|2026-01|10" || len(sections[1].Albums) != 1 || len(sections[2].Links) != 1 || len(sections[3].Playlists) != 1 {
			t.Fatalf("首页分区数据或周期续页丢失：%+v", sections)
		}
	case <-time.After(5 * time.Second):
		t.Fatal("首页请求解除屏障后未完成")
	}
}

func TestResponseLimitsAndRedirects(t *testing.T) {
	// 拒绝无效 JSON、过大响应及重定向。
	for _, mode := range []string{"redirect", "large", "extra", "bad"} {
		t.Run(mode, func(t *testing.T) {
			s := testSource(t, func(w http.ResponseWriter, r *http.Request) {
				switch mode {
				case "redirect":
					http.Redirect(w, r, "https://example.invalid/", http.StatusFound)
				case "large":
					fmt.Fprint(w, strings.Repeat(" ", responseLimit+1))
				case "extra":
					fmt.Fprint(w, `{"code":0} {"code":0}`)
				default:
					fmt.Fprint(w, `not json`)
				}
			})
			if _, e := s.Suggest("q"); e == nil {
				t.Fatal("unsafe response accepted")
			}
		})
	}
}
