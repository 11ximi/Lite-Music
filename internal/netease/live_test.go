package netease

import (
	"errors"
	"net/http"
	"os"
	"testing"

	"github.com/YisuCoder/Lite-Music/internal/music"
)

func TestLiveReadOnly(t *testing.T) {
	// 仅显式启用时以游客读取公开接口，记录结果但不输出 Cookie 或音频临时地址。
	if os.Getenv("NETEASE_LIVE") != "1" {
		t.Skip("设置 NETEASE_LIVE=1 才执行公开接口检查")
	}
	s := New(t.TempDir())
	defer s.Close()
	base := http.DefaultTransport
	s.client.Transport = transportFunc(func(r *http.Request) (*http.Response, error) {
		res, err := base.RoundTrip(r)
		if res != nil {
			t.Logf("公开接口 %s HTTP %d", r.URL.Path, res.StatusCode)
		}
		return res, err
	})
	result, err := s.Search("MyGO", music.SearchTracks, 0)
	if err != nil {
		t.Errorf("公开搜索失败：%v", err)
	} else {
		t.Logf("公开搜索：歌曲 %d，下一页 %v", len(result.Tracks), result.More)
		if len(result.Tracks) == 0 {
			t.Error("公开搜索未返回歌曲")
		} else if result.Tracks[0].Album.ImageURL == "" {
			t.Error("公开搜索首曲缺少封面")
		}
		for _, track := range result.Tracks {
			if track.Source != ID {
				t.Error("公开搜索歌曲缺少音源标记")
			}
		}
	}
	if home, err := s.Home(); err != nil {
		t.Errorf("公开首页失败：%v", err)
	} else if len(home.Sections) > 0 {
		for _, l := range home.Sections[0].Links {
			t.Logf("首页入口 %s 封面：%q", l.Title, l.ImageURL)
			if l.ImageURL == "" {
				t.Errorf("首页入口 %s 缺少封面", l.Title)
			}
		}
	}
	playlist, err := s.Playlist("3778678")
	if err != nil {
		t.Errorf("公开歌单 3778678 失败：%v", err)
	} else {
		t.Logf("公开歌单 %s：声明 %d 首，完整详情 %d 首", playlist.ID, playlist.TrackCount, len(playlist.Tracks))
		if len(playlist.Tracks) == 0 {
			t.Error("公开歌单未返回歌曲")
		}
	}
	lyrics, err := s.Lyrics("186016")
	if err != nil {
		t.Errorf("公开歌词 186016 失败：%v", err)
	} else {
		t.Logf("公开歌词 186016：LRC %d 字节，翻译 %d 字节，逐字 %d 行", len(lyrics.LRC), len(lyrics.Translation), len(lyrics.Lines))
	}
	stream, err := s.Stream("186016", "standard")
	if errors.Is(err, music.ErrUnavailable) {
		t.Logf("游客音频 186016：服务未授予完整播放权限（已拒绝试看）")
	} else if err != nil {
		t.Errorf("公开音频 186016 失败：%v", err)
	} else {
		t.Logf("游客音频 186016：格式 %s，实际音质 %s，大小 %d", stream.Type, stream.Quality, stream.Size)
	}
}
