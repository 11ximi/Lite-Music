package app

import (
	"errors"
	"testing"
	"time"

	"github.com/egoist/mygo/ui"

	"github.com/YisuCoder/Lite-Music/internal/music"
)

// sourced 将歌曲标为播放器使用的 fake 音源。
func sourced(tracks ...music.Track) []music.Track {
	for i := range tracks {
		tracks[i].Source = "fake"
	}
	return tracks
}

// radioApp 创建已登录电台页，含 Night Drive 电台并收集主线程任务。
func radioApp() (*app, chan func()) {
	a := newTestApp()
	ch := posts(a)
	without(a, "isLiked")
	a.account = &music.Account{ID: "1"}
	a.stations, a.stationsOnce = []music.Station{{ID: "st", Name: "Night Drive"}}, true
	a.route = route{page: pageStations, src: "fake"}
	return a, ch
}

// 开启电台播放音源歌曲，接近队尾时继续取歌并去重。
func TestStationPlaysAndGoesOn(t *testing.T) {
	asked := make(chan string, 4)
	a, ch := radioApp()
	batches := [][]music.Track{sourced(song("1", "一"), song("2", "二")), sourced(song("2", "二"), song("3", "三"))}
	fake(a).stationNext = func(id string) ([]music.Track, error) {
		asked <- id
		b := batches[0]
		if len(batches) > 1 {
			batches = batches[1:]
		}
		return b, nil
	}
	tt := ui.NewTester(a.view, 1200, 800)
	tt.Frame()
	if err := tt.Click("Start Listening"); err != nil {
		t.Fatal(err)
	}
	if id := wait(t, asked, "the first songs"); id != "st" {
		t.Fatalf("asked station %q", id)
	}
	until(t, ch, func() bool { return a.pl.Radio() != "" })
	if a.pl.Radio() != radioName("fake", &a.stations[0]) || a.pl.Current().ID != "1" || a.radioStarting != "" {
		t.Fatalf("radio %q, playing %+v, starting %q", a.pl.Radio(), a.pl.Current(), a.radioStarting)
	}
	wait(t, asked, "more songs")
	until(t, ch, func() bool { return len(a.pl.Queue()) > 2 })
	if q := a.pl.Queue(); len(q) != 3 || q[2].ID != "3" {
		t.Errorf("the queue is %+v", q)
	}
}

// 再次播放当前电台会继续，不从头开始。
func TestStationPlayingGoesOn(t *testing.T) {
	a, _ := radioApp()
	fake(a).stationNext = func(string) ([]music.Track, error) { t.Error("started it again"); return nil, nil }
	a.pl.Cue(sourced(song("1", "一"), song("2", "二"), song("3", "三")))
	a.pl.AttachRadio(radioName("fake", &a.stations[0]), func(func([]music.Track)) {})
	a.playStation(a.library, &a.stations[0])
	if a.radioStarting != "" {
		t.Errorf("starting %q", a.radioStarting)
	}
}

// 仅返回不可播歌曲时有限次重试后提示无法播放，请求失败也应提示。
func TestStationWithNothingToPlay(t *testing.T) {
	asked := 0
	a, ch := radioApp()
	unavailable := song("1", "一")
	unavailable.Unavailable = true
	fake(a).stationNext = func(string) ([]music.Track, error) { asked++; return []music.Track{unavailable}, nil }
	a.playStation(a.library, &a.stations[0])
	runPost(t, ch)
	if asked != 3 || a.pl.Radio() != "" || a.pl.Current() != nil || a.toast == "" || a.radioStarting != "" {
		t.Fatalf("asked %d times, radio %q, toast %q, starting %q", asked, a.pl.Radio(), a.toast, a.radioStarting)
	}

	a.toast = ""
	fake(a).stationNext = func(string) ([]music.Track, error) { return nil, errors.New("offline") }
	a.playStation(a.library, &a.stations[0])
	runPost(t, ch)
	if a.pl.Radio() != "" || a.toast == "" {
		t.Errorf("radio %q, toast %q", a.pl.Radio(), a.toast)
	}
}

// 未登录时开启电台提示登录，不请求电台歌曲。
func TestStationSignedOut(t *testing.T) {
	a, _ := radioApp()
	a.account = nil
	fake(a).stationNext = func(string) ([]music.Track, error) { t.Error("asked the station"); return nil, nil }
	a.playStation(a.library, &a.stations[0])
	if !a.signIn.open {
		t.Error("didn't ask to sign in")
	}
}

// 点击正在播放页的电台标签退出电台，当前曲继续，后续电台歌曲移除。
func TestLeaveRadio(t *testing.T) {
	a, _ := radioApp()
	a.pl.Cue(sourced(song("1", "晚风"), song("2", "推荐的歌"), song("3", "下一首")))
	a.pl.SetLyrics(nil)
	a.pl.AttachRadio(radioName("fake", &a.stations[0]), func(func([]music.Track)) {})
	a.nowPlaying = true
	tt := ui.NewTester(a.view, 1200, 800)
	tt.Frame()
	tt.Advance(time.Second)
	tt.Frame()
	if err := tt.Click("Leave Night Drive"); err != nil {
		t.Fatal(err)
	}
	tt.Frame()
	if a.pl.Radio() != "" || a.pl.Current().ID != "1" || len(a.pl.Queue()) != 1 {
		t.Fatalf("radio %q, current %+v, queue %d", a.pl.Radio(), a.pl.Current(), len(a.pl.Queue()))
	}
	if _, ok := tt.Find("Leave Night Drive"); ok {
		t.Error("the chip stayed")
	}
}

// 解析电台名得到音源、标识和名称，其他格式不识别为电台。
func TestRadioName(t *testing.T) {
	src, id, label := radioParts(radioName("fake", &music.Station{ID: "st", Name: "Night Drive"}))
	if src != "fake" || id != "st" || label != "Night Drive" {
		t.Errorf("source %q, station %q, called %q", src, id, label)
	}
	if src, _, _ := radioParts("heart"); src != "" {
		t.Errorf("source %q of something else", src)
	}
}

// 多个电台通过选择项决定开始收听的目标，播放中改选则立即切换。
func TestStationSwitch(t *testing.T) {
	asked := make(chan string, 4)
	a, ch := radioApp()
	a.stations = []music.Station{{ID: "a", Name: "First"}, {ID: "b", Name: "Second"}, {ID: "c", Name: "Third"}}
	fake(a).stationNext = func(id string) ([]music.Track, error) {
		asked <- id
		return sourced(song(id+"1", "一"), song(id+"2", "二"), song(id+"3", "三")), nil
	}
	tt := ui.NewTester(a.view, 1200, 800)
	tt.Frame()
	if err := tt.Click("Second"); err != nil {
		t.Fatal(err)
	}
	settled(tt)
	if a.pl.Radio() != "" {
		t.Fatal("choosing one started it")
	}
	if err := tt.Click("Start Listening"); err != nil {
		t.Fatal(err)
	}
	if id := wait(t, asked, "the first songs"); id != "b" {
		t.Fatalf("started %q", id)
	}
	until(t, ch, func() bool { return a.pl.Radio() != "" })
	settled(tt)
	if err := tt.Click("Third"); err != nil {
		t.Fatal(err)
	}
	for {
		if id := wait(t, asked, "the other station"); id == "c" {
			break
		}
	}
	until(t, ch, func() bool { return a.pl.Radio() == radioName("fake", &a.stations[2]) })
}
