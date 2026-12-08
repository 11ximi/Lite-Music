package player

import (
	"errors"
	"io"
	"net/http"
	"os"
	"path/filepath"
	"slices"
	"strings"

	"github.com/YisuCoder/Lite-Music/internal/music"
)

// Song 是供听众另存一份的曲目音频：可能来自缓存、磁盘文件或音源。
type Song struct {
	// Type 是文件类型，取自音源声明的 songTypes 之一。
	Type string
	file *os.File      // 缓存中或磁盘上的文件
	st   *music.Stream // 否则为流来源
}

// FindSong 按播放器的方式找到 src 中 t 在 quality 下的音频以便保存：优先缓存，
// 否则使用 src 的流。它会阻塞（需要询问 src），应在主线程外运行，并关闭返回值或保存它。
func (p *Player) FindSong(src music.Source, t music.Track, quality string) (*Song, error) {
	if f, st, ok := p.Cache.find(t.Source, t.ID, quality); ok {
		return &Song{Type: st.Type, file: f}, nil
	}
	if src == nil {
		return nil, errNoSource
	}
	st, err := src.Stream(t.ID, quality)
	if err != nil {
		return nil, err
	}
	if st == nil || st.URL == "" {
		return nil, music.ErrUnavailable
	}
	s := &Song{Type: songType(st.Type), st: st}
	if path, ok := music.PathOf(st.URL); ok {
		if s.file, err = os.Open(path); err != nil {
			return nil, err
		}
	}
	return s, nil
}

// songTypes 是应用认识的歌曲类型，用于命名文件。
var songTypes = []string{"mp3", "flac", "ogg", "wav", "m4a", "aac"}

// songType 返回用于命名文件的类型：应用认识的类型，否则按缓存约定用 mp3。
// 音源发送的值可能任意。
func songType(typ string) string {
	if typ = strings.ToLower(typ); slices.Contains(songTypes, typ) {
		return typ
	}
	return "mp3"
}

// Close 释放歌曲，不保存。
func (s *Song) Close() {
	if s.file != nil {
		s.file.Close()
	}
}

// SaveTo 把歌曲写入 path（覆盖原内容）并关闭。先写入 path 旁的临时文件，
// 中断时 path 保持原样。
func (s *Song) SaveTo(path string) error {
	defer s.Close()
	tmp, err := os.CreateTemp(filepath.Dir(path), "."+filepath.Base(path)+"-*.part")
	if err != nil {
		return err
	}
	err = s.copy(tmp)
	if cerr := tmp.Close(); err == nil {
		err = cerr
	}
	if err == nil {
		err = os.Rename(tmp.Name(), path)
	}
	if err != nil {
		os.Remove(tmp.Name())
	}
	return err
}

// copy 把整首歌曲写入 w。
func (s *Song) copy(w io.Writer) error {
	if s.file != nil {
		_, err := io.Copy(w, s.file)
		return err
	}
	req, err := http.NewRequest("GET", s.st.URL, nil)
	if err != nil {
		return err
	}
	req.Header.Set("User-Agent", music.Agent)
	for k, v := range s.st.Headers {
		req.Header.Set(k, v)
	}
	res, err := music.HeadersStay(http.DefaultClient, req.URL.Hostname(), s.st.Headers).Do(req)
	if err != nil {
		return err
	}
	defer res.Body.Close()
	if res.StatusCode != http.StatusOK {
		return errors.New(res.Status)
	}
	_, err = io.Copy(w, res.Body)
	return err
}
