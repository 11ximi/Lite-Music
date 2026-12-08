package app

import (
	"encoding/json"
	"os"
	"testing"
	"time"

	"github.com/egoist/mygo/audio"

	"github.com/YisuCoder/Lite-Music/internal/music"
	"github.com/YisuCoder/Lite-Music/internal/player"
)

// 播放变化后延迟保存，播放中定期保存，暂停后不再调度；此前定时器每半分钟唤醒并重绘静止窗口。
func TestSessionRestsWhilePaused(t *testing.T) {
	var due []func()
	defer func(after func(time.Duration, func())) { sessionAfter = after }(sessionAfter)
	sessionAfter = func(_ time.Duration, fn func()) { due = append(due, fn) }

	a := newTestApp()
	a.pl.Changed = a.keepSession
	a.pl.Cue([]music.Track{song("7", "宝船")})
	out := audio.NewPlayer(&silence{})
	out.SetVolume(0)
	out.Play()
	a.pl.Attach(out)
	defer out.Close()

	a.pl.TogglePlay()
	a.pl.TogglePlay()
	if len(due) != 1 {
		t.Fatalf("%d saves due after pausing and playing", len(due))
	}
	due[0]()
	if len(due) != 2 {
		t.Fatalf("playing, %d saves due after one, want another", len(due)-1)
	}

	a.pl.TogglePlay()
	due[1]()
	if len(due) != 2 {
		t.Errorf("paused, %d more saves due", len(due)-2)
	}
}

// keptSession 模拟退出时保存会话，并随测试清理。
func keptSession(t *testing.T, s player.Session) {
	t.Helper()
	path, err := sessionPath()
	if err != nil {
		t.Fatal(err)
	}
	b, err := json.Marshal(s)
	if err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(path, b, 0o600); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { os.Remove(path) })
}

// 重启后恢复电台并暂停在原位置，继续播放时音源仍可补充歌曲。
func TestRestoreSessionReattachesRadio(t *testing.T) {
	asked := make(chan string, 4)
	a := newTestApp()
	ch := posts(a)
	fake(a).stationNext = func(id string) ([]music.Track, error) {
		asked <- id
		tr := song("3", "三")
		tr.Source = "fake"
		return []music.Track{tr}, nil
	}
	name := radioName("fake", &music.Station{ID: "st", Name: "Night Drive"})
	tr := song("1", "一")
	tr.Source = "fake"
	keptSession(t, player.Session{Queue: []music.Track{tr}, Order: []int{0}, At: 0, Position: 5000, Radio: name})

	a.restoreSession()
	if a.pl.Radio() != name || a.pl.Playing() {
		t.Fatalf("radio %q, playing %v", a.pl.Radio(), a.pl.Playing())
	}
	if id := wait(t, asked, "the station's next songs"); id != "st" {
		t.Fatalf("asked station %q", id)
	}
	until(t, ch, func() bool { return len(a.pl.Queue()) == 2 })
	if radioLabel(a.pl.Radio()) != "Night Drive" {
		t.Errorf("the radio is called %q", radioLabel(a.pl.Radio()))
	}
}

// 电台音源消失时仍可恢复歌曲且不崩溃，但不再补充电台歌曲。
func TestRestoreSessionOfGoneSource(t *testing.T) {
	a := newTestApp()
	tr := song("1", "一")
	tr.Source = "gone"
	keptSession(t, player.Session{Queue: []music.Track{tr}, Order: []int{0}, At: 0, Radio: radioName("gone", &music.Station{ID: "st", Name: "Night Drive"})})

	a.restoreSession()
	if cur := a.pl.Current(); cur == nil || cur.ID != "1" || len(a.pl.Queue()) != 1 {
		t.Errorf("playing %+v of %d", cur, len(a.pl.Queue()))
	}
}
