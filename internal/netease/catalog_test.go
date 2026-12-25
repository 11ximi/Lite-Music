package netease

import (
	"encoding/json"
	"fmt"
	"net/http"
	"reflect"
	"strconv"
	"strings"
	"testing"
	"time"

	"github.com/11ximi/lite-music/internal/music"
)

func TestPlaylistOrderAndBatches(t *testing.T) {
	// 歌单详情按每批五百首读取，修复接口乱序、重复歌曲及下架歌曲造成的位置错乱。
	ids := make([]string, 503)
	for i := range ids {
		ids[i] = strconv.FormatInt(9007199254740993+int64(i), 10)
	}
	ids = append(ids, ids[0])
	requests := []int{}
	s := testSource(t, func(r *http.Request, path string, b object) (*http.Response, error) {
		switch path {
		case "/api/v6/playlist/detail":
			if str(b["id"]) != "99" || number(b["n"]) != 100000 {
				t.Error("歌单参数错误")
			}
			trackIDs := make([]object, len(ids))
			for i, id := range ids {
				trackIDs[i] = object{"id": json.Number(id)}
			}
			return response(jsonText(object{"code": 200, "playlist": object{"id": 99, "trackCount": len(ids), "trackIds": trackIDs, "creator": object{"userId": 1}}})), nil
		case "/api/v3/song/detail":
			var batch []struct {
				ID string `json:"id"`
			}
			if err := json.Unmarshal([]byte(str(b["c"])), &batch); err != nil {
				t.Error(err)
			}
			requests = append(requests, len(batch))
			songs := []object{}
			for i := len(batch) - 1; i >= 0; i-- {
				id := batch[i].ID
				if id == ids[1] {
					continue
				}
				songs = append(songs, object{"id": json.Number(id), "dt": 1200, "ar": []object{{"id": 3, "name": "艺人"}}, "al": object{"id": 4, "name": "专辑"}})
			}
			return response(jsonText(object{"code": 200, "songs": songs, "privileges": []object{{"id": json.Number(ids[2]), "st": -1}}})), nil
		}
		return nil, fmt.Errorf("意外接口 %s", path)
	})
	p, err := s.Playlist("99")
	if err != nil {
		t.Fatal(err)
	}
	if !reflect.DeepEqual(requests, []int{500, 3}) {
		t.Fatalf("批次 = %v", requests)
	}
	if p.TrackCount != 504 || len(p.Tracks) != 504 {
		t.Fatal("歌单歌曲丢失")
	}
	for i, track := range p.Tracks {
		if track.ID != ids[i] || track.Source != ID {
			t.Fatalf("位置 %d 歌曲或来源错误", i)
		}
	}
	if !p.Tracks[1].Unavailable || !p.Tracks[2].Unavailable || p.Tracks[0].Unavailable {
		t.Error("不可播放歌曲占位或权限转换错误")
	}
}

// 歌单详情已带完整歌曲时不再重复请求歌曲详情，只用权限接口标记不可播放。
func TestPlaylistUsesTheDetailsTracks(t *testing.T) {
	asked := []string{}
	s := testSource(t, func(r *http.Request, path string, b object) (*http.Response, error) {
		asked = append(asked, path)
		switch path {
		case "/api/v6/playlist/detail":
			return response(jsonText(object{"code": 200, "playlist": object{
				"id": 9, "trackCount": 2,
				"trackIds": []object{{"id": 1}, {"id": 2}},
				"tracks":   []object{{"id": 1, "name": "一", "ar": []object{{"id": 3}}, "al": object{"id": 4}, "dt": 1000}, {"id": 2, "name": "二", "ar": []object{{"id": 3}}, "al": object{"id": 4}, "dt": 2000}},
			}})), nil
		case "/api/song/enhance/privilege":
			if str(b["ids"]) != `["1","2"]` {
				t.Errorf("权限参数 = %v", b["ids"])
			}
			return response(`{"code":200,"data":[{"id":1,"st":0},{"id":2,"st":-1}]}`), nil
		}
		return nil, fmt.Errorf("意外接口 %s", path)
	})
	p, err := s.Playlist("9")
	if err != nil {
		t.Fatal(err)
	}
	if len(p.Tracks) != 2 || p.Tracks[0].Name != "一" || p.Tracks[1].Duration != 2000 {
		t.Fatalf("歌曲 = %+v", p.Tracks)
	}
	if p.Tracks[0].Unavailable || !p.Tracks[1].Unavailable {
		t.Error("不可播放标记错误")
	}
	if !reflect.DeepEqual(asked, []string{"/api/v6/playlist/detail", "/api/song/enhance/privilege"}) {
		t.Errorf("请求 = %v", asked)
	}
}

// 补缺完成后才发布完整有序歌单，辅助权限成功或失败均不得修改已发布快照。
func TestPlaylistProgressPublishesBeforePrivileges(t *testing.T) {
	for _, failPrivileges := range []bool{false, true} {
		t.Run(fmt.Sprintf("privilegeFailure=%t", failPrivileges), func(t *testing.T) {
			detailsEntered, releaseDetails := make(chan struct{}), make(chan struct{})
			privilegesEntered, releasePrivileges := make(chan struct{}), make(chan struct{})
			defer func() {
				for _, release := range []chan struct{}{releaseDetails, releasePrivileges} {
					select {
					case <-release:
					default:
						close(release)
					}
				}
			}()
			s := testSource(t, func(r *http.Request, path string, b object) (*http.Response, error) {
				switch path {
				case "/api/v6/playlist/detail":
					return response(`{"playlist":{"id":9,"name":"歌单","trackIds":[{"id":3},{"id":1},{"id":2},{"id":1}],"tracks":[{"id":1,"name":"一"}]}}`), nil
				case "/api/v3/song/detail":
					close(detailsEntered)
					<-releaseDetails
					return response(`{"songs":[{"id":2,"name":"二"},{"id":3,"name":"三"}],"privileges":[{"id":2,"st":-1}]}`), nil
				case "/api/song/enhance/privilege":
					close(privilegesEntered)
					<-releasePrivileges
					if failPrivileges {
						return response(`{"code":500,"message":"权限查询失败"}`), nil
					}
					return response(`{"data":[{"id":1,"st":-1},{"id":2,"st":0}]}`), nil
				}
				return nil, fmt.Errorf("意外接口 %s", path)
			})
			ready := make(chan *music.Playlist, 2)
			type result struct {
				playlist *music.Playlist
				err      error
			}
			done := make(chan result, 1)
			go func() {
				var progressive music.ProgressivePlaylist = s
				p, err := progressive.PlaylistProgress("9", func(p *music.Playlist) { ready <- p })
				done <- result{p, err}
			}()
			select {
			case <-detailsEntered:
			case <-time.After(5 * time.Second):
				t.Fatal("未开始补缺")
			}
			select {
			case <-ready:
				t.Fatal("补缺完成前发布了半歌单")
			default:
			}
			close(releaseDetails)
			select {
			case <-privilegesEntered:
			case <-time.After(5 * time.Second):
				t.Fatal("未开始辅助权限查询")
			}
			var preview *music.Playlist
			select {
			case preview = <-ready:
			default:
				t.Fatal("辅助权限查询前未发布歌单")
			}
			if !preview.PermissionsPending || preview.ID != "9" || preview.Name != "歌单" || preview.TrackCount != 4 || len(preview.Tracks) != 4 {
				t.Fatalf("预览状态或歌曲不完整：%+v", preview)
			}
			for i, id := range []string{"3", "1", "2", "1"} {
				if preview.Tracks[i].ID != id || preview.Tracks[i].Name == "" {
					t.Fatalf("预览位置 %d 未恢复完整歌曲及顺序：%+v", i, preview.Tracks)
				}
			}
			if preview.Tracks[1].Unavailable || !preview.Tracks[2].Unavailable {
				t.Fatal("预览未保留已知权限或提前标记未知权限")
			}
			before := *preview
			before.Tracks = append([]music.Track(nil), preview.Tracks...)
			close(releasePrivileges)
			select {
			case got := <-done:
				if got.err != nil || got.playlist == nil {
					t.Fatalf("辅助权限查询阻止了浏览：%v", got.err)
				}
				p := got.playlist
				if p.PermissionsPending || p.TrackCount != 4 || len(p.Tracks) != 4 {
					t.Fatalf("最终结果不完整或仍在等待权限：%+v", p)
				}
				want := append([]music.Track(nil), before.Tracks...)
				want[1].Unavailable, want[3].Unavailable = !failPrivileges, !failPrivileges
				if !reflect.DeepEqual(p.Tracks, want) {
					t.Fatalf("最终歌曲或权限错误：%+v", p.Tracks)
				}
				if !reflect.DeepEqual(*preview, before) {
					t.Fatal("最终权限更新修改了已发布快照")
				}
				p.Tracks[0].Name = "修改最终切片"
				if !reflect.DeepEqual(*preview, before) {
					t.Fatal("最终结果与预览共用了歌曲切片")
				}
			case <-time.After(5 * time.Second):
				t.Fatal("权限解除阻塞后歌单未完成")
			}
			select {
			case <-ready:
				t.Fatal("重复发布歌单快照")
			default:
			}
		})
	}
}

// 没有详情自带曲目时直接返回完整歌曲，不发布等待辅助权限的快照。
func TestPlaylistProgressWithoutAuxiliaryPrivileges(t *testing.T) {
	s := testSource(t, func(r *http.Request, path string, b object) (*http.Response, error) {
		switch path {
		case "/api/v6/playlist/detail":
			return response(`{"playlist":{"id":9,"trackIds":[{"id":1}]}}`), nil
		case "/api/v3/song/detail":
			return response(`{"songs":[{"id":1}],"privileges":[{"id":1,"st":-1}]}`), nil
		}
		return nil, fmt.Errorf("意外接口 %s", path)
	})
	published := false
	p, err := s.PlaylistProgress("9", func(*music.Playlist) { published = true })
	if err != nil {
		t.Fatal(err)
	}
	if published || p.PermissionsPending || len(p.Tracks) != 1 || !p.Tracks[0].Unavailable {
		t.Fatalf("无辅助权限查询的结果错误：%+v，发布=%t", p, published)
	}
}

func TestLikedPagesAndUserPlaylists(t *testing.T) {
	// 喜欢列表按五十首分页，我的歌单逐页读取并保留归属与固定歌单标志。
	likes := make([]json.Number, 51)
	for i := range likes {
		likes[i] = json.Number(strconv.Itoa(i + 1))
	}
	offsets := []int64{}
	s := testSource(t, func(r *http.Request, path string, b object) (*http.Response, error) {
		switch path {
		case "/api/song/like/get":
			if str(b["uid"]) != "7" {
				t.Error("喜欢列表账号错误")
			}
			return response(jsonText(object{"code": 200, "ids": likes})), nil
		case "/api/v3/song/detail":
			var c []object
			_ = json.Unmarshal([]byte(str(b["c"])), &c)
			songs := make([]object, len(c))
			for i, v := range c {
				songs[i] = object{"id": v["id"], "name": "歌"}
			}
			return response(jsonText(object{"code": 200, "songs": songs})), nil
		case "/api/user/playlist":
			offsets = append(offsets, number(b["offset"]))
			if str(b["uid"]) != "7" || number(b["limit"]) != 1000 {
				t.Error("我的歌单参数错误")
			}
			list := []object{{"id": 42, "creator": object{"userId": 7}, "specialType": 5}}
			more := number(b["offset"]) == 0
			if more {
				for len(list) < 1000 {
					list = append(list, object{"id": len(list) + 100, "creator": object{"userId": 8}, "subscribed": true})
				}
			}
			return response(jsonText(object{"code": 200, "playlist": list, "more": more})), nil
		}
		return nil, fmt.Errorf("意外接口 %s", path)
	})
	installSession(t, s, "7")
	for _, offset := range []int{0, 50, 51} {
		p, err := s.Liked(offset)
		if err != nil {
			t.Fatal(err)
		}
		want := min(50, 51-offset)
		if len(p.Tracks) != want || p.More != (offset == 0) {
			t.Errorf("喜欢分页 %d 错误", offset)
		}
		if want > 0 && p.Tracks[0].ID != strconv.Itoa(offset+1) {
			t.Error("喜欢顺序错误")
		}
	}
	liked, err := s.IsLiked([]string{"1", "51", "100"})
	if err != nil || !liked["1"] || !liked["51"] || liked["100"] {
		t.Fatal("喜欢查询错误", err)
	}
	p, err := s.Playlists()
	if err != nil {
		t.Fatal(err)
	}
	if len(p) != 1001 || !p[0].Mine || !p[0].Fixed || !p[1].Saved || p[1].Mine || !reflect.DeepEqual(offsets, []int64{0, 1000}) {
		t.Error("我的歌单分页或归属错误")
	}
}

// 网易云对短时间内重复请求喜欢列表返回 405，同一账号共享一次结果，喜欢切换直接改缓存。
func TestLikedRequestsAreShared(t *testing.T) {
	gets, liked := 0, []json.Number{"1", "2"}
	s := testSource(t, func(r *http.Request, path string, b object) (*http.Response, error) {
		switch path {
		case "/api/song/like/get":
			gets++
			return response(jsonText(object{"code": 200, "ids": liked})), nil
		case "/api/radio/like":
			if str(b["trackId"]) != "3" || !flag(b["like"]) {
				t.Errorf("喜欢参数 = %v", b)
			}
			liked = append(liked, "3")
			return response(`{"code":200}`), nil
		}
		return nil, fmt.Errorf("意外接口 %s", path)
	})
	installSession(t, s, "7")
	for range 3 {
		if result, err := s.IsLiked([]string{"1", "3"}); err != nil || !result["1"] || result["3"] {
			t.Fatalf("喜欢查询错误：%v %v", result, err)
		}
	}
	if gets != 1 {
		t.Fatalf("同一账号的喜欢列表请求了 %d 次", gets)
	}
	if err := s.Like("3", true); err != nil {
		t.Fatal(err)
	}
	if result, err := s.IsLiked([]string{"3"}); err != nil || !result["3"] {
		t.Fatalf("喜欢切换未写入缓存：%v %v", result, err)
	}
	if gets != 1 {
		t.Fatalf("喜欢切换后又请求了喜欢列表，共 %d 次", gets)
	}
	// 超过共用时长后重新读取，站外新增的喜欢才会出现。
	s.mu.Lock()
	s.likedAt = time.Now().Add(-likedFresh)
	s.mu.Unlock()
	if _, err := s.IsLiked([]string{"1"}); err != nil {
		t.Fatal(err)
	}
	if gets != 2 {
		t.Fatalf("共用时长结束后没有重新请求，共 %d 次", gets)
	}
}

// 推荐歌单在服务端按天固定且忽略分页；每次加载轮换一组，刷新按钮才能看到不同歌单。
func TestHomeRotatesRecommendations(t *testing.T) {
	list := make([]object, 72)
	for i := range list {
		list[i] = object{"id": 100 + i}
	}
	s := testSource(t, func(r *http.Request, path string, b object) (*http.Response, error) {
		if path != "/api/personalized/playlist" {
			return response(`{"code":200}`), nil
		}
		return response(jsonText(object{"code": 200, "result": list})), nil
	})
	want := [][]string{{"100", "101"}, {"124", "125"}, {"148", "149"}, {"100", "101"}}
	for i, ids := range want {
		b, err := s.Home()
		if err != nil {
			t.Fatal(err)
		}
		got := b.Sections[1].Playlists
		if len(got) != 24 || got[0].ID != ids[0] || got[1].ID != ids[1] {
			t.Fatalf("加载 %d：首两个歌单 %v，期望 %v", i, got[:2], ids)
		}
	}
}

// 入口封面响应被阻塞时推荐已可发布，补图不能修改已经交给 UI 的页面。
func TestHomePublishesRecommendationsBeforeEntryCovers(t *testing.T) {
	release := make(chan struct{})
	defer func() {
		select {
		case <-release:
		default:
			close(release)
		}
	}()
	s := testSource(t, func(r *http.Request, path string, b object) (*http.Response, error) {
		if path == "/api/personalized/playlist" {
			return response(`{"result":[{"id":4,"name":"推荐"}]}`), nil
		}
		<-release
		if path == "/api/v3/discovery/recommend/songs" {
			return response(`{"data":{"dailySongs":[{"id":2,"al":{"picUrl":"https://img.test/daily"}}]}}`), nil
		}
		if path == "/api/v6/playlist/detail" {
			return response(`{"playlist":{"tracks":[{"id":2,"al":{"picUrl":"https://img.test/chart"}}]}}`), nil
		}
		return nil, fmt.Errorf("意外接口 %s", path)
	})
	ready := make(chan *music.Browse, 1)
	type result struct {
		page *music.Browse
		err  error
	}
	done := make(chan result, 1)
	go func() { page, err := s.HomeProgress(func(b *music.Browse) { ready <- b }); done <- result{page, err} }()
	var preview *music.Browse
	select {
	case preview = <-ready:
		if len(preview.Sections[1].Playlists) != 1 || preview.Sections[1].Playlists[0].ID != "4" || len(preview.Sections[0].Links) != 1 || preview.Sections[0].Links[0].Page != "daily" {
			t.Fatal("提前发布的推荐或导航不完整")
		}
	case <-time.After(5 * time.Second):
		t.Fatal("推荐仍在等待辅助封面")
	}
	close(release)
	select {
	case got := <-done:
		if got.err != nil || got.page.Sections[0].Links[0].ImageURL != "https://img.test/daily" {
			t.Fatalf("最终入口封面未补齐：%v", got.err)
		}
		if preview.Sections[0].Links[0].ImageURL != "" {
			t.Fatal("补图修改了已发布页面")
		}
	case <-time.After(5 * time.Second):
		t.Fatal("封面解除阻塞后首页未完成")
	}
}

func TestPagesAndEpisodes(t *testing.T) {
	// 专辑、歌手、首页、推荐、播客和最近播放都将真实接口结构转成带来源的歌曲。
	toplist := 0
	s := testSource(t, func(r *http.Request, path string, b object) (*http.Response, error) {
		if path == "/api/toplist" {
			toplist++
		}
		fixtures := map[string]string{
			"/api/v1/album/1":                      `{"album":{"id":1,"name":"专辑"},"songs":[{"id":2,"duration":88,"artists":[{"id":3}],"album":{"id":1}}]}`,
			"/api/v1/artist/3":                     `{"artist":{"id":3,"followed":true},"hotSongs":[{"id":2}]}`,
			"/api/artist/albums/3":                 `{"hotAlbums":[{"id":1}]}`,
			"/api/personalized/playlist":           `{"result":[{"id":4,"tracks":[{"id":2}]}]}`,
			"/api/toplist":                         `{"list":[{"id":4,"coverImgUrl":"http://img.test/chart"}]}`,
			"/api/v6/playlist/detail":              `{"playlist":{"id":19723756,"tracks":[{"id":2,"al":{"picUrl":"http://img.test/chart-song"}}]}}`,
			"/api/v3/discovery/recommend/songs":    `{"data":{"dailySongs":[{"id":2,"al":{"picUrl":"http://img.test/daily"}}]}}`,
			"/api/v1/discovery/recommend/resource": `{"recommend":[{"id":4,"tracks":[{"id":2}]}]}`,
			"/api/djradio/v2/get":                  `{"data":{"id":5,"programCount":100}}`,
			"/api/dj/program/byradio":              `{"programs":[{"id":6,"name":"节目","mainSong":{"id":9007199254740993},"radio":{"id":5,"name":"播客"},"dj":{"nickname":"主播"},"createTime":1704067200000}],"count":52}`,
			"/api/play-record/song/list":           `{"data":{"list":[{"data":{"id":2}},{}]}}`,
			"/api/v1/radio/get":                    `{"data":[{"id":2}]}`,
		}
		if path == "/api/dj/program/byradio" && (str(b["radioId"]) != "5" || number(b["offset"]) != 50 || b["asc"] != false) {
			t.Error("节目分页参数错误")
		}
		if path == "/api/v6/playlist/detail" && (str(b["id"]) != "19723756" || number(b["n"]) != 1) {
			t.Error("排行榜入口应只取飙升榜首曲")
		}
		raw, ok := fixtures[path]
		if !ok {
			return nil, fmt.Errorf("意外接口 %s", path)
		}
		return response(raw), nil
	})
	installSession(t, s, "7")
	album, err := s.Album("1")
	if err != nil || album.Tracks[0].Source != ID || album.Tracks[0].Duration != 88 {
		t.Fatal("专辑转换错误", err)
	}
	artist, err := s.Artist("3")
	if err != nil || len(artist.Albums) != 1 || artist.Tracks[0].Source != ID || !artist.Artist.Following {
		t.Fatal("艺人转换错误", err)
	}
	home, err := s.Home()
	if err != nil || home.Sections[1].Playlists[0].Tracks[0].Source != ID || len(home.Sections[0].Links) != 1 || home.Sections[0].Links[0].ImageURL != "https://img.test/daily" {
		t.Fatal("首页转换错误", err)
	}
	if toplist != 0 {
		t.Error("首页为排行榜入口请求了榜单列表")
	}
	charts, err := s.Browse("charts")
	if err != nil || charts.Sections[0].Playlists[0].ID != "4" || toplist != 1 {
		t.Fatal("排行榜转换错误", err)
	}
	daily, err := s.Browse("daily")
	if err != nil || daily.Sections[0].Tracks[0].Source != ID || daily.Sections[1].Playlists[0].Tracks[0].Source != ID {
		t.Fatal("每日推荐转换错误", err)
	}
	show, err := s.Show("5", 50)
	if err != nil {
		t.Fatal(err)
	}
	ep := show.Episodes[0]
	if !show.More || ep.Source != ID || ep.ID != "9007199254740993" || ep.ShowID != "5" || ep.Published != "2024-01-01" || !strings.HasSuffix(ep.URL, "program?id=6") {
		t.Error("节目转换错误")
	}
	recent, err := s.Recent()
	if err != nil || len(recent) != 1 || recent[0].Source != ID {
		t.Fatal("最近播放转换错误", err)
	}
	fm, err := s.StationNext("personal-fm")
	if err != nil || fm[0].Source != ID {
		t.Fatal("私人 FM 转换错误", err)
	}
}

func TestPlaylistMutations(t *testing.T) {
	// 歌单写操作发送原生参数，移动歌曲时按完整顺序写回且不对无效输入发请求。
	seen := []string{}
	s := testSource(t, func(r *http.Request, path string, b object) (*http.Response, error) {
		if str(obj(b["header"])["MUSIC_U"]) != "test-secret" || str(b["csrf_token"]) != "csrf-token" {
			t.Error("写操作缺少账号凭据")
		}
		seen = append(seen, path)
		switch path {
		case "/api/playlist/create":
			if str(b["name"]) != "新歌单" || str(b["privacy"]) != "0" {
				t.Error("创建参数错误")
			}
			return response(`{"code":200,"playlist":{"id":8}}`), nil
		case "/api/playlist/update/name":
			if str(b["id"]) != "8" || str(b["name"]) != "改名" {
				t.Error("改名参数错误")
			}
		case "/api/playlist/remove":
			if str(b["ids"]) != `["8"]` {
				t.Error("删除参数错误")
			}
		case "/api/playlist/manipulate/tracks":
			if str(b["pid"]) != "8" {
				t.Error("编辑歌单参数错误")
			}
			op := str(b["op"])
			if op == "update" {
				if str(b["trackIds"]) != `["2","3","1"]` {
					t.Error("移动歌曲顺序错误")
				}
			} else if (op != "add" && op != "del") || str(b["trackIds"]) != `["1","2"]` || str(b["imme"]) != "true" {
				t.Error("添加移除参数错误")
			}
		case "/api/v6/playlist/detail":
			return response(`{"code":200,"playlist":{"id":8,"trackIds":[{"id":1},{"id":2},{"id":3}]}}`), nil
		case "/api/radio/like":
			if str(b["trackId"]) != "1" || b["like"] != true {
				t.Error("喜欢参数错误")
			}
		default:
			return nil, fmt.Errorf("意外接口 %s", path)
		}
		return response(`{"code":200}`), nil
	})
	installSession(t, s, "7")
	p, err := s.CreatePlaylist(" 新歌单 ")
	if err != nil || p.ID != "8" || !p.Mine {
		t.Fatal("创建歌单失败", err)
	}
	actions := []func() error{func() error { return s.RenamePlaylist("8", "改名") }, func() error { return s.AddToPlaylist("8", []string{"1", "2"}) }, func() error { return s.RemoveFromPlaylist("8", []string{"1", "2"}) }, func() error { return s.MovePlaylistTrack("8", 0, 2) }, func() error { return s.Like("1", true) }, func() error { return s.DeletePlaylist("8") }}
	for _, action := range actions {
		if err := action(); err != nil {
			t.Fatal(err)
		}
	}
	n := len(seen)
	if err := s.AddToPlaylist("8", []string{"0"}); err == nil {
		t.Error("接受无效歌曲 ID")
	}
	if err := s.RenamePlaylist("8", " "); err == nil {
		t.Error("接受空名称")
	}
	if len(seen) != n {
		t.Error("无效输入发出写请求")
	}
}

// 榜单卡片只取歌单前 limit 首预览曲目及首曲专辑封面，不加载完整歌单。
func TestPreviewPlaylistFetchesLimitedTracks(t *testing.T) {
	calls := 0
	s := testSource(t, func(r *http.Request, path string, b object) (*http.Response, error) {
		if path != "/api/v6/playlist/detail" {
			return nil, fmt.Errorf("unexpected path %s", path)
		}
		if str(b["id"]) != "19723756" || number(b["n"]) != 1 || number(b["s"]) != 0 {
			t.Errorf("PreviewPlaylist request = %v", b)
		}
		calls++
		return response(`{"playlist":{"id":19723756,"tracks":[{"id":2,"name":"First","duration":1000,"al":{"name":"Album","picUrl":"https://img.test/first"}},{"id":3,"name":"Second"}]}}`), nil
	})
	tracks, err := s.PreviewPlaylist("19723756", 1)
	if err != nil || calls != 1 || len(tracks) != 1 || tracks[0].Name != "First" || tracks[0].Album.ImageURL != "https://img.test/first" {
		t.Fatalf("PreviewPlaylist: tracks=%+v err=%v calls=%d", tracks, err, calls)
	}
}
