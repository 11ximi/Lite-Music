package app

import (
	"path/filepath"
	"strings"
	"unicode"
	"unicode/utf8"

	"github.com/egoist/mygo"

	"github.com/11ximi/lite-music/internal/local"
	"github.com/11ximi/lite-music/internal/music"
)

// saveSongAs 用原生对话框选择保存位置，默认下载目录；取消返回空字符串。
// 对话框会阻塞，因此在协程运行，测试可替换。
var saveSongAs = func(a *app, name string) string {
	dir, _ := mygo.App.Path(mygo.PathDownloads)
	path, err := mygo.Dialog.Save(mygo.SaveDialogOptions{
		Parent:            a.win,
		Title:             T("Download"),
		DefaultPath:       filepath.Join(dir, name),
		ButtonLabel:       T("Download"),
		CreateDirectories: true,
	})
	if err != nil {
		return ""
	}
	return path
}

// 音源支持音频流且歌曲可用时允许下载，本地文件除外。
func (a *app) canDownload(tr *music.Track) bool {
	lib := a.trackLib(tr)
	return lib != nil && lib.id != local.ID && lib.can("stream") &&
		!tr.Unavailable
}

// download 按设置音质保存歌曲，优先使用缓存，并提示进度和结果。
func (a *app) download(tr music.Track) {
	lib := a.trackLib(&tr)
	quality := a.settings.Quality
	go func() {
		song, err := a.pl.FindSong(lib.src, tr, quality)
		if err != nil {
			a.post(func() {
				a.actionFailed(lib, err, T("Couldn't download this song"))
				a.notifyNotice(appNotice{Kind: noticeDownload, Err: true, Title: T("Download failed"), Body: tr.Name})
			})
			return
		}
		path := saveSongAs(a, songFileName(&tr, song.Type))
		if path == "" {
			song.Close()
			return
		}
		a.post(func() { a.toast = T("Downloading…") })
		err = song.SaveTo(path)
		a.post(func() {
			if err != nil {
				a.actionFailed(lib, err, T("Couldn't download this song"))
				a.notifyNotice(appNotice{Kind: noticeDownload, Err: true, Title: T("Download failed"), Body: tr.Name})
				return
			}
			msg := Tf("Downloaded %s", tr.Name)
			a.toast = msg
			a.notifyNotice(appNotice{Kind: noticeDownload, Title: msg, Body: tr.ArtistNames()})
		})
	}()
}

// songFileName 生成 Artists - Title.ext，移除非法文件名字符。
func songFileName(tr *music.Track, ext string) string {
	name := tr.Name
	if artists := tr.ArtistNames(); artists != "" {
		name = artists + " - " + name
	}
	name = strings.Map(func(r rune) rune {
		if unicode.IsControl(r) || strings.ContainsRune(`/\:*?"<>|`, r) {
			return '_'
		}
		return r
	}, name)
	// 多数系统限制 255 字节，为扩展名预留空间。
	for len(name) > 200 {
		_, size := utf8.DecodeLastRuneInString(name)
		name = name[:len(name)-size]
	}
	// Windows 会移除末尾点和空格，开头点会使文件隐藏。
	name = strings.Trim(name, ". ")
	if name == "" {
		name = T("Song")
	}
	return name + "." + ext
}
