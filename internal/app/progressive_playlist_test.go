package app

import (
	"testing"

	"github.com/egoist/mygo/ui"

	"github.com/YisuCoder/Lite-Music/internal/music"
)

type progressivePlaylistSource struct {
	music.Source
	progress func(string, func(*music.Playlist)) (*music.Playlist, error)
}

func (s *progressivePlaylistSource) PlaylistProgress(id string, publish func(*music.Playlist)) (*music.Playlist, error) {
	return s.progress(id, publish)
}

func pendingPlaylistApp(t *testing.T) (*app, chan func(), chan struct{}, *music.Playlist) {
	t.Helper()
	a := newTestApp()
	ch := posts(a)
	ready := &music.Playlist{ID: "list", Name: "榜单", Tracks: []music.Track{song("1", "第一首"), song("2", "第二首")}, PermissionsPending: true}
	final := *ready
	final.Tracks = append([]music.Track(nil), ready.Tracks...)
	final.Tracks[1].Unavailable = true
	final.PermissionsPending = false
	release := make(chan struct{})
	t.Cleanup(func() {
		select {
		case <-release:
		default:
			close(release)
		}
	})
	a.src = &progressivePlaylistSource{Source: a.src, progress: func(_ string, publish func(*music.Playlist)) (*music.Playlist, error) {
		publish(ready)
		<-release
		return &final, nil
	}}
	a.route = route{page: pagePlaylist, src: a.id, id: "list"}
	a.liked = map[string]bool{"1": false, "2": false}
	return a, ch, release, &final
}

// 完整歌曲先出现；权限未知时单曲仍能点击，补回标记不得改写已经形成的播放队列。
func TestProgressivePlaylistAllowsTrackBeforePrivileges(t *testing.T) {
	a, ch, release, final := pendingPlaylistApp(t)
	defer func() {
		select {
		case <-release:
		default:
			close(release)
		}
	}()
	a.pl.Cue([]music.Track{song("old", "旧歌曲")})
	a.loadPlaylist(a.library, "list", false)
	runPost(t, ch)
	if got := a.playlists["list"]; got == nil || !got.PermissionsPending || len(got.Tracks) != 2 {
		t.Fatal("辅助请求未完成时没有完整歌曲")
	}
	tt := ui.NewTester(a.playlistPage, 880, 580)
	tt.Frame()
	before := a.pl.QueueGeneration()
	_ = tt.Click(T("Play"))
	if a.pl.QueueGeneration() != before {
		t.Fatal("权限未知时批量播放使用了提前结果")
	}
	if err := tt.Click("第一首"); err != nil {
		t.Fatal(err)
	}
	if a.pl.Current() == nil || a.pl.Current().ID != "1" {
		t.Fatal("权限未知的单曲点击没有正常发起播放")
	}
	generation, current := a.pl.QueueGeneration(), a.pl.Current()
	close(release)
	until(t, ch, func() bool { return a.playlists["list"] == final })
	if !final.Tracks[1].Unavailable || a.pl.QueueGeneration() != generation || a.pl.Current() != current {
		t.Fatal("辅助结果未合并标记或改变了用户已建立的播放队列")
	}
}

// 提前展示时请求整表播放要等权限结束；期间用户另换队列则取消旧播放意图。
func TestProgressivePlaylistDefersBulkPlay(t *testing.T) {
	for _, replace := range []bool{false, true} {
		t.Run(map[bool]string{false: "wait", true: "new-queue"}[replace], func(t *testing.T) {
			a, ch, release, final := pendingPlaylistApp(t)
			a.pl.Cue([]music.Track{song("old", "旧歌曲")})
			a.loadPlaylist(a.library, "list", false)
			runPost(t, ch)
			a.loadPlaylist(a.library, "list", true)
			if a.pl.Current().ID != "old" {
				t.Fatal("权限尚未完成就开始整表播放")
			}
			if replace {
				a.pl.Cue([]music.Track{song("new", "新安排")})
			}
			close(release)
			until(t, ch, func() bool { return a.playlists["list"] == final })
			want := "1"
			if replace {
				want = "new"
			}
			if a.pl.Current().ID != want {
				t.Fatalf("当前歌曲 %s，期望 %s", a.pl.Current().ID, want)
			}
		})
	}
}

// 账号清理后迟到的完整歌单和权限结果不能重新填回当前缓存。
func TestProgressivePlaylistRejectsInvalidatedResult(t *testing.T) {
	a, ch, release, _ := pendingPlaylistApp(t)
	a.loadPlaylist(a.library, "list", false)
	runPost(t, ch)
	a.library.forget()
	close(release)
	runPost(t, ch)
	if a.playlists["list"] != nil || a.loadingPl["list"] {
		t.Fatal("失效前的结果污染了新的库")
	}
}

// 提前展示期间的列表修改要保留，权限回调不能用旧快照覆盖用户的新内容。
func TestProgressivePlaylistKeepsEditedSnapshot(t *testing.T) {
	a, ch, release, _ := pendingPlaylistApp(t)
	a.loadPlaylist(a.library, "list", false)
	runPost(t, ch)
	edited := *a.playlists["list"]
	edited.Name = "用户的新名称"
	a.playlists["list"] = &edited
	close(release)
	runPost(t, ch)
	if got := a.playlists["list"]; got.Name != edited.Name || got.PermissionsPending || a.loadingPl["list"] {
		t.Fatal("用户修改丢失或辅助等待状态没有结束")
	}
}
