package netease

import (
	"errors"
	"fmt"
	"net/http"
	"reflect"
	"testing"

	"github.com/YisuCoder/Lite-Music/internal/music"
)

func TestStreamQualityAndPermissions(t *testing.T) {
	// 音质按协议映射并报告实际返回等级，拒绝试听、付费受限、错误格式和危险地址。
	cases := []struct {
		name, quality, expectedLevel, item string
		unavailable                        bool
		actual                             string
	}{
		{"标准", "standard", "standard", `{"code":200,"url":"https://audio.test/a","type":"mp3","level":"standard","br":128000,"size":9007199254740993,"gain":"-3.5","peak":0.9}`, false, "standard"},
		{"高音质", "high", "exhigh", `{"code":200,"url":"https://audio.test/a","type":"mp3","level":"exhigh"}`, false, "high"},
		{"无损", "lossless", "lossless", `{"code":200,"url":"https://audio.test/a","type":"FLAC","level":"lossless"}`, false, "lossless"},
		{"实际降级", "lossless", "lossless", `{"code":200,"url":"https://audio.test/a","type":"mp3","level":"standard"}`, false, "standard"},
		{"未知质量回退", "other", "standard", `{"code":200,"url":"https://audio.test/a","type":"ogg"}`, false, "standard"},
		{"试听详情", "standard", "standard", `{"code":200,"url":"https://audio.test/a","type":"mp3","freeTrialInfo":{"start":0,"end":30}}`, true, ""},
		{"试听权限", "standard", "standard", `{"code":200,"url":"https://audio.test/a","type":"mp3","freeTrialPrivilege":{"listenType":1}}`, true, ""},
		{"无权限", "standard", "standard", `{"code":404,"url":null}`, true, ""},
		{"空链接", "standard", "standard", `{"code":200,"url":""}`, true, ""},
		{"格式", "standard", "standard", `{"code":200,"url":"https://audio.test/a","type":"unknown"}`, true, ""},
		{"地址", "standard", "standard", `{"code":200,"url":"file:///etc/passwd","type":"mp3"}`, true, ""},
		{"地址凭据", "standard", "standard", `{"code":200,"url":"https://user:secret@audio.test/a","type":"mp3"}`, true, ""},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			s := testSource(t, func(r *http.Request, path string, b object) (*http.Response, error) {
				expectPath(t, path, "/api/song/enhance/player/url/v1")
				if str(b["ids"]) != `["9007199254740993"]` || str(b["level"]) != c.expectedLevel || str(b["encodeType"]) != "flac" {
					t.Error("音质请求参数错误")
				}
				item := c.item[:len(c.item)-1] + `,"id":9007199254740993}`
				return response(`{"code":200,"data":[{"id":1,"code":200,"url":"https://wrong.test/a","type":"mp3"},` + item + `]}`), nil
			})
			stream, err := s.Stream("9007199254740993", c.quality)
			if c.unavailable {
				if !errors.Is(err, music.ErrUnavailable) || stream != nil {
					t.Fatal("受限音频未被拒绝", err)
				}
				return
			}
			if err != nil {
				t.Fatal(err)
			}
			if stream.URL != "https://audio.test/a" || stream.Quality != c.actual || stream.Headers["Cookie"] != "" || stream.Headers["Referer"] != origin+"/" {
				t.Error("流地址、等级或请求头错误")
			}
			if c.name == "标准" && (stream.Size != 9007199254740993 || stream.BitRate != 128000 || stream.Gain != -3.5 || stream.Peak != 0.9) {
				t.Error("音频元数据精度丢失")
			}
		})
	}
}

func TestLyricsYRCAndFallback(t *testing.T) {
	// YRC 保留逐字绝对时间并对齐最近翻译，无逐字歌词时保留原 LRC。
	withYRC := true
	s := testSource(t, func(r *http.Request, path string, b object) (*http.Response, error) {
		expectPath(t, path, "/api/song/lyric/v1")
		if str(b["id"]) != "1" || b["cp"] != false || number(b["yv"]) != 0 || number(b["ytv"]) != 0 {
			t.Error("歌词请求参数错误")
		}
		if withYRC {
			return response(`{"code":200,"lrc":{"lyric":"[00:01.00]你好"},"yrc":{"lyric":"{\"t\":0}\n[1000,1000](1000,400,0)你(1400,600,0)好\r\n[3000,1000](3000,1000,0)世界"},"ytlyric":{"lyric":"[00:01.4]较远\n[00:01.05]Hello\n[00:03.000][00:04]World"},"tlyric":{"lyric":"旧翻译"}}`), nil
		}
		return response(`{"code":200,"lrc":{"lyric":"[00:01.00]你好"},"tlyric":{"lyric":"[00:01.00]Hello"}}`), nil
	})
	lyrics, err := s.Lyrics("1")
	if err != nil {
		t.Fatal(err)
	}
	want := []music.LyricLine{{Start: 1000, End: 2000, Text: "你好", Translation: "Hello", Words: []music.LyricWord{{Start: 1000, End: 1400, Text: "你"}, {Start: 1400, End: 2000, Text: "好"}}}, {Start: 3000, End: 4000, Text: "世界", Translation: "World", Words: []music.LyricWord{{Start: 3000, End: 4000, Text: "世界"}}}}
	if !reflect.DeepEqual(lyrics.Lines, want) || lyrics.LRC != "[00:01.00]你好" {
		t.Fatalf("歌词时间或翻译错误：%+v", lyrics)
	}
	withYRC = false
	lyrics, err = s.Lyrics("1")
	if err != nil || len(lyrics.Lines) != 0 || lyrics.LRC != "[00:01.00]你好" || lyrics.Translation != "[00:01.00]Hello" {
		t.Fatal("LRC 回退错误", err)
	}
}

func TestRemainingLibraryProtocols(t *testing.T) {
	// 收藏、关注、播客订阅和评论接口传递原生参数并转换分页及状态。
	seen := map[string]object{}
	s := testSource(t, func(r *http.Request, path string, b object) (*http.Response, error) {
		seen[path] = b
		switch path {
		case "/api/album/sublist":
			return response(`{"code":200,"data":[{"id":10,"name":"专辑"}],"count":52}`), nil
		case "/api/djradio/get/subed":
			return response(`{"code":200,"djRadios":[{"id":20}],"hasMore":false}`), nil
		case "/api/v1/resource/comments/R_SO_4_1":
			return response(`{"code":200,"comments":[{"commentId":9007199254740993,"content":"评论","time":1704067200000,"likedCount":3,"liked":true,"user":{"nickname":"用户","avatarUrl":"http://img.test/a"}}],"total":99,"more":true}`), nil
		case "/api/album/sub", "/api/album/unsub", "/api/artist/sub", "/api/artist/unsub", "/api/djradio/sub", "/api/djradio/unsub", "/api/v1/comment/like", "/api/v1/comment/unlike":
			return response(`{"code":200}`), nil
		}
		return nil, fmt.Errorf("意外接口 %s", path)
	})
	installSession(t, s, "7")
	for _, on := range []bool{true, false} {
		for _, f := range []func() error{func() error { return s.SaveAlbum("10", on) }, func() error { return s.FollowArtist("11", on) }, func() error { return s.SubscribeShow("20", on) }, func() error { return s.LikeComment("1", "12", on) }} {
			if err := f(); err != nil {
				t.Fatal(err)
			}
		}
	}
	if str(seen["/api/artist/sub"]["artistIds"]) != `["11"]` || str(seen["/api/artist/unsub"]["artistId"]) != "11" || str(seen["/api/album/sub"]["id"]) != "10" || str(seen["/api/djradio/unsub"]["id"]) != "20" || str(seen["/api/v1/comment/like"]["threadId"]) != "R_SO_4_1" || str(seen["/api/v1/comment/unlike"]["commentId"]) != "12" {
		t.Error("收藏或评论参数错误")
	}
	albums, err := s.SavedAlbums(50)
	if err != nil || !albums.More || !albums.Albums[0].Saved || number(seen["/api/album/sublist"]["offset"]) != 50 {
		t.Fatal("收藏专辑分页错误", err)
	}
	shows, err := s.Shows()
	if err != nil || !shows[0].Subscribed {
		t.Fatal("订阅播客状态错误", err)
	}
	comments, err := s.Comments("1", 50)
	if err != nil {
		t.Fatal(err)
	}
	c := comments.Comments[0]
	if c.ID != "9007199254740993" || c.Time != 1704067200000 || c.Likes != 3 || !c.Liked || !comments.More || comments.Total != 99 || number(seen["/api/v1/resource/comments/R_SO_4_1"]["offset"]) != 50 {
		t.Error("评论转换错误")
	}
	for _, cap := range []string{"savePlaylist", "likeEpisode", "postComment", "remotePlay", "unknown"} {
		if s.Can(cap) {
			t.Errorf("宣称支持未实现能力 %s", cap)
		}
	}
	if err := s.SavePlaylist("1", true); !errors.Is(err, music.ErrUnsupported) {
		t.Error("收藏第三方歌单未明确拒绝")
	}
}
