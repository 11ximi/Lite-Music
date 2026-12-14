package app

import (
	"fmt"
	"testing"
	"time"

	"github.com/egoist/mygo/ui"

	"github.com/YisuCoder/Lite-Music/internal/music"
)

// 大量单集此前逐一构建；现在视口外不构建，滚到末尾点击仍从正确单集播放完整队列。
func TestPodcastVirtualEpisodes(t *testing.T) {
	a := newTestApp()
	d := &showData{show: &music.Show{ID: "show", Name: "Podcast"}, page: paged{loaded: true}}
	for i := range 400 {
		d.episodes = append(d.episodes, music.Track{ID: fmt.Sprint(i), Name: fmt.Sprintf("Episode %d", i), ShowID: "show"})
	}
	a.shows["show"] = d
	a.open(route{page: pageShow, id: "show"})
	tt := ui.NewTester(a.view, 1200, 800)
	tt.Frame()
	if _, ok := tt.Find("Episode 200"); ok {
		t.Fatal("built an episode far outside the viewport")
	}
	if a.underTop || !a.underBottom {
		t.Fatalf("initial edges: top %v bottom %v", a.underTop, a.underBottom)
	}
	tt.Scroll(ui.Point{X: 800, Y: 400}, 0, 100000)
	tt.Advance(time.Second)
	tt.Frame()
	tt.Frame()
	if err := tt.Click("Episode 399"); err != nil {
		t.Fatal(err)
	}
	if cur := a.pl.Current(); cur == nil || cur.ID != "399" || cur.ShowID != "show" || len(a.pl.Queue()) != 400 {
		t.Fatalf("playing %+v of %d", cur, len(a.pl.Queue()))
	}
	if !a.underTop || a.underBottom {
		t.Fatalf("end edges: top %v bottom %v", a.underTop, a.underBottom)
	}
	// 普通重绘保持当前位置，不能因播放状态更新回到页头。
	tt.Frame()
	if _, ok := tt.Find("Episode 399"); !ok {
		t.Fatal("lost scroll position after playing an episode")
	}
}

// 滚到分页 footer 才请求续页，追加后仍能滚动并点击新增单集。
func TestPodcastVirtualPagination(t *testing.T) {
	a := newTestApp()
	ch := posts(a)
	d := &showData{show: &music.Show{ID: "show", Name: "Podcast"}, page: paged{loaded: true, more: true}}
	for i := range 100 {
		d.episodes = append(d.episodes, music.Track{ID: fmt.Sprint(i), Name: fmt.Sprintf("Episode %d", i), ShowID: "show"})
	}
	a.shows["show"] = d
	type request struct {
		id     string
		offset int
	}
	asked := make(chan request, 8)
	fake(a).show = func(id string, offset int) (*music.ShowPage, error) {
		asked <- request{id, offset}
		return &music.ShowPage{Show: *d.show, Episodes: []music.Track{{ID: "next", Name: "Next episode", ShowID: "show"}}}, nil
	}
	a.open(route{page: pageShow, id: "show"})
	tt := ui.NewTester(a.view, 1200, 800)
	tt.Frame()
	if d.page.loading {
		t.Fatal("requested the next page while its footer was far outside the viewport")
	}
	tt.Scroll(ui.Point{X: 800, Y: 400}, 0, 100000)
	tt.Advance(time.Second)
	tt.Frame()
	tt.Frame()
	if got := wait(t, asked, "next episode page"); got != (request{"show", 100}) {
		t.Fatalf("requested %+v", got)
	}
	runPost(t, ch)
	tt.Frame()
	if len(d.episodes) != 101 || d.page.more || d.page.loading {
		t.Fatalf("episodes %d, page %+v", len(d.episodes), d.page)
	}
	tt.Scroll(ui.Point{X: 800, Y: 400}, 0, 100000)
	tt.Advance(time.Second)
	tt.Frame()
	tt.Frame()
	if err := tt.Click("Next episode"); err != nil {
		t.Fatal(err)
	}
	if cur := a.pl.Current(); cur == nil || cur.ID != "next" || len(a.pl.Queue()) != 101 {
		t.Fatalf("playing %+v of %d", cur, len(a.pl.Queue()))
	}
	select {
	case got := <-asked:
		t.Fatalf("unexpected additional page request %+v", got)
	default:
	}
}
