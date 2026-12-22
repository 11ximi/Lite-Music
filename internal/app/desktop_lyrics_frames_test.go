package app

import (
	"fmt"
	"testing"
	"time"

	"github.com/YisuCoder/Lite-Music/internal/lyrics"
	"github.com/YisuCoder/Lite-Music/internal/music"
	"github.com/egoist/mygo/ui"
)

// 设置 MM_FRAMES 后检查首句预览、无歌词提示、长短句、最大字号及展开控件；此前占位提示没有沿用所选字号和颜色。
func TestDesktopLyricsFrames(t *testing.T) {
	dir := framesDir(t)
	for _, single := range []bool{false, true} {
		a := newTestApp()
		a.settings.DesktopLyricsSingle = single
		a.settings.DesktopLyricsSize = 48
		a.settings.DesktopLyricsColor = "moon"
		a.pl.Cue([]music.Track{song("7", "宝船", "DOUDOU")})
		a.pl.SetLyrics(lyrics.Build("[00:10.00]你不该 Roll the dice 不该 save my soul 让所有声音都留在这里\n[00:20.00]等你\n[00:30.00]下一句歌词也会很长很长，保持中心和背景位置不变\n", ""))
		tt := newTester(t, a.desktopLyricsView, desktopLyricsWidth, desktopLyricsHeight)
		settled(tt)
		name := fmt.Sprintf("desktop-single-%t", single)
		saveFrame(t, dir, name+"-intro.png", tt.Image())
		a.pl.Seek(12 * time.Second)
		a.playChanged()
		settled(tt)
		saveFrame(t, dir, name+"-long.png", tt.Image())
		a.pl.Seek(22 * time.Second)
		a.playChanged()
		settled(tt)
		if !tt.HasExactText("等你") || tt.HasExactText("你不该 Roll the dice 不该 save my soul 让所有声音都留在这里") {
			t.Fatal("short lyric fixture did not reach its intended line")
		}
		saveFrame(t, dir, name+"-short.png", tt.Image())
		a.pl.SetLyrics(nil)
		a.redraw()
		settled(tt)
		saveFrame(t, dir, name+"-no-lyrics.png", tt.Image())
		tt.MoveTo(ui.Point{X: desktopLyricsWidth / 2, Y: desktopLyricsHeight / 2})
		tt.Frame()
		saveFrame(t, dir, name+"-toolbar.png", tt.Image())
		if err := tt.Click("Lyrics Scroll Mode"); err != nil {
			t.Fatal(err)
		}
		saveFrame(t, dir, name+"-menu.png", tt.Image())
	}
}
