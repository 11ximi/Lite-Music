package app

import (
	"testing"

	"github.com/egoist/mygo/ui"

	"github.com/YisuCoder/Lite-Music/internal/music"
)

// featureApp 创建以三首歌推荐卡片开头的首页。
func featureApp(more string) *app {
	a := newTestApp()
	a.home = &music.Browse{Sections: []music.Section{{
		Title:    "For You",
		Tracks:   sourced(song("1", "一", "甲"), song("2", "二", "乙"), song("3", "三", "丙")),
		MorePage: more,
	}}}
	return a
}

// 推荐卡片打开分区全部歌曲或音源指定的完整页面，返回后回到首页。
func TestFeatureCardOpens(t *testing.T) {
	clickCard := func(tt *ui.Tester) {
		t.Helper()
		title, ok := tt.Find("For You")
		if !ok {
			t.Fatalf("feature card title missing in %q", tt.Texts())
		}
		tt.ClickAt(title.Center())
		tt.Frame()
	}
	a := featureApp("")
	tt := newTester(t, a.view, 1200, 800)
	tt.Frame()
	clickCard(tt)
	if a.route != (route{page: pageSection, src: "fake", query: "0"}) {
		t.Fatalf("opened %+v", a.route)
	}
	if _, ok := tt.Find("三"); !ok {
		t.Error("its page doesn't list the songs")
	}
	tt.Key(0, ui.KeyBack)
	tt.Frame()
	if a.route.page != pageHome {
		t.Errorf("back went to %+v", a.route)
	}

	a = featureApp("more")
	tt = newTester(t, a.view, 1200, 800)
	tt.Frame()
	clickCard(tt)
	if a.route != (route{page: pageBrowse, src: "fake", id: "more"}) {
		t.Errorf("opened %+v", a.route)
	}
}

// 推荐卡片的播放按钮不打开页面，播放后再次点击会暂停。
func TestFeatureCardPlays(t *testing.T) {
	a := featureApp("")
	tt := newTester(t, a.view, 1200, 800)
	tt.Frame()
	if err := tt.Click("Play"); err != nil {
		t.Fatal(err)
	}
	tt.Frame()
	if cur := a.pl.Current(); cur == nil || cur.ID != "1" || len(a.pl.Queue()) != 3 || a.route.page != pageHome {
		t.Fatalf("playing %+v of %d on %+v", cur, len(a.pl.Queue()), a.route)
	}
	if err := tt.Click("Pause"); err != nil {
		t.Fatal(err)
	}
	if a.pl.Playing() || a.pl.Current().ID != "1" {
		t.Errorf("playing %v, %+v", a.pl.Playing(), a.pl.Current())
	}
}

// 宽页面中点击推荐歌曲从该曲开始播放。
func TestFeatureCardPicks(t *testing.T) {
	a := featureApp("")
	tt := newTester(t, a.view, 1500, 800)
	tt.Frame()
	if err := tt.Click("二"); err != nil {
		t.Fatal(err)
	}
	if cur := a.pl.Current(); cur == nil || cur.ID != "2" || len(a.pl.Queue()) != 3 {
		t.Fatalf("playing %+v of %d", cur, len(a.pl.Queue()))
	}
}

// 推荐卡片与同分区歌单保持间距；此前分区标题被卡片代替后，后续内容紧贴卡片。
func TestFeatureCardKeepsItsSectionOff(t *testing.T) {
	a := featureApp("")
	a.home.Sections[0].Playlists = []music.Playlist{{ID: "p1", Name: "Coding BGM"}}
	tt := newTester(t, a.view, 1200, 900)
	settled(tt)
	card, ok := tt.Find("For You")
	list, ok2 := tt.Find("Coding BGM")
	if !ok || !ok2 {
		t.Fatalf("shows %q", tt.Texts())
	}
	if gap := list.Y - (card.Y + card.H); gap < cardRowGap-0.5 {
		t.Errorf("the playlists are %.1f under the card", gap)
	}
}
