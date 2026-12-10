// Package local 扫描用户选择的音乐目录，以内存快照提供查询。
// 扫描时整体替换快照，查询无需等待；library.json 保存目录、收藏、歌单和播放记录，
// index.json 缓存文件标签，covers/ 保存内嵌封面。
package local

import (
	"cmp"
	"crypto/rand"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"log"
	"os"
	"path/filepath"
	"regexp"
	"slices"
	"strings"
	"sync"
	"sync/atomic"

	"github.com/YisuCoder/Lite-Music/internal/i18n"
	"github.com/YisuCoder/Lite-Music/internal/music"
)

const ID = "local"

const (
	pageSize = 200
	// 多保留一些播放记录，避免暂时离线的歌曲挤占展示名额。
	keepRecent = 200
	showRecent = 100
	homeRows   = 12
)

var can = map[string]bool{
	"search": true, "playlists": true, "playlist": true, "album": true, "artist": true,
	"liked": true, "recent": true, "isLiked": true, "like": true,
	"createPlaylist": true, "renamePlaylist": true, "deletePlaylist": true,
	"addToPlaylist": true, "removeFromPlaylist": true, "movePlaylistTrack": true,
	"lyrics": true, "stream": true, "home": true, "browse": true,
}

// Source 提供本地音乐，支持并发调用。
type Source struct {
	dir string

	// cat 构建后不再修改，只整体替换，读取无需加锁。
	cat atomic.Pointer[catalog]

	// mu 仅短暂持有，锁内不访问磁盘。
	mu         sync.RWMutex
	lib        library
	onChange   func()
	scanning   bool
	scanGen    int64 // 当前扫描代次，旧扫描不得发布结果
	cancelScan func()
	scanDone   chan struct{} // 最新扫描停止后关闭
	saves      int64         // 曲库修改序号，用于保存最新版本

	// saveMu 保证 library.json 按版本写入，不阻塞 mu。
	saveMu sync.Mutex
	saved  int64 // 已写入 library.json 的版本
}

// New 加载上次扫描结果；需调用 Rescan 才会扫描。
func New(dataDir string) *Source {
	s := &Source{dir: dataDir}
	if b, err := os.ReadFile(s.libraryPath()); err == nil {
		if err := json.Unmarshal(b, &s.lib); err != nil {
			log.Printf("local: reading library: %v", err)
		}
	}
	s.cat.Store(buildCatalog(s.loadIndex(s.lib.Folders)))
	return s
}

// OnChange 在目录、歌单、收藏、播放记录或扫描进度变化后回调，可在任意 goroutine 执行。
// 首次 Rescan 前设置一次。
func (s *Source) OnChange(fn func()) {
	s.mu.Lock()
	s.onChange = fn
	s.mu.Unlock()
}

func (s *Source) notify() {
	s.mu.RLock()
	fn := s.onChange
	s.mu.RUnlock()
	if fn != nil {
		fn()
	}
}

func (s *Source) Folders() []string {
	s.mu.RLock()
	defer s.mu.RUnlock()
	return slices.Clone(s.lib.Folders)
}

// AddFolders 添加目录并启动扫描。
func (s *Source) AddFolders(paths ...string) {
	s.changeFolders(func(folders []string) []string {
		for _, p := range paths {
			if p == "" {
				continue
			}
			if abs := cleanPath(p); !slices.Contains(folders, abs) {
				folders = append(folders, abs)
			}
		}
		return folders
	})
}

// RemoveFolder 移除目录并重新扫描，清除其中的歌曲。
func (s *Source) RemoveFolder(path string) {
	abs := cleanPath(path)
	s.changeFolders(func(folders []string) []string {
		return slices.DeleteFunc(folders, func(f string) bool { return f == abs })
	})
}

func (s *Source) changeFolders(fn func([]string) []string) {
	err := s.change(func() error {
		s.lib.Folders = fn(s.lib.Folders)
		return nil
	}, false)
	if err != nil {
		log.Printf("local: saving library: %v", err)
	}
	s.Rescan()
	s.notify()
}

func cleanPath(path string) string {
	if abs, err := filepath.Abs(path); err == nil {
		return abs
	}
	return filepath.Clean(path)
}

func (s *Source) Scanning() bool {
	s.mu.RLock()
	defer s.mu.RUnlock()
	return s.scanning
}

func (s *Source) TrackCount() int { return len(s.cat.Load().items) }

func (s *Source) Info() music.Info {
	return music.Info{
		ID:   ID,
		Name: i18n.T("Local Files"),
		Navigation: []music.NavItem{
			{Builtin: "home"},
			{Title: i18n.T("Songs"), Page: "songs", Icon: "note"},
			{Title: i18n.T("Albums"), Page: "albums", Icon: "album"},
			{Title: i18n.T("Artists"), Page: "artists", Icon: "artist"},
			{Builtin: "liked"},
		},
	}
}

func (s *Source) Can(what string) bool { return can[what] }

func (s *Source) SignIn() (*music.Account, error)  { return nil, music.ErrUnsupported }
func (s *Source) SignOut() error                   { return music.ErrUnsupported }
func (s *Source) Account() (*music.Account, error) { return nil, nil }

func tokens(query string) []string { return strings.Fields(strings.ToLower(query)) }

func matches(text string, words []string) bool {
	for _, w := range words {
		if !strings.Contains(text, w) {
			return false
		}
	}
	return true
}

func pageOf[T any](all []T, offset int) ([]T, bool) {
	offset = min(max(offset, 0), len(all))
	end := min(offset+pageSize, len(all))
	return all[offset:end], end < len(all)
}

func (s *Source) Search(query string, kind music.SearchKind, offset int) (*music.SearchResult, error) {
	words := tokens(query)
	cat := s.cat.Load()
	res := &music.SearchResult{}
	switch kind {
	case music.SearchTracks:
		var found []*item
		for _, it := range cat.items {
			if matches(it.search, words) {
				found = append(found, it)
			}
		}
		page, more := pageOf(found, offset)
		res.Tracks, res.More = publicTracks(page), more
	case music.SearchAlbums:
		var found []*album
		for _, al := range cat.albums {
			if matches(strings.ToLower(al.Name), words) {
				found = append(found, al)
			}
		}
		page, more := pageOf(found, offset)
		res.Albums, res.More = publicAlbums(page), more
	case music.SearchArtists:
		var found []music.Artist
		for _, a := range cat.artists {
			if matches(strings.ToLower(a.Name), words) {
				found = append(found, a.Artist)
			}
		}
		res.Artists, res.More = pageOf(found, offset)
	case music.SearchPlaylists:
		var found []music.Playlist
		lists, _ := s.Playlists()
		for _, p := range lists {
			if matches(strings.ToLower(p.Name), words) {
				found = append(found, p)
			}
		}
		res.Playlists, res.More = pageOf(found, offset)
	}
	return res, nil
}

func (s *Source) Suggest(query string) ([]string, error) { return nil, music.ErrUnsupported }

// publicPlaylist 只统计仍在磁盘上的歌曲。
func publicPlaylist(p *playlist, cat *catalog) music.Playlist {
	out := music.Playlist{ID: p.ID, Name: p.Name, Mine: true}
	for _, id := range p.Tracks {
		it, ok := cat.byID[id]
		if !ok {
			continue
		}
		out.TrackCount++
		if out.ImageURL == "" {
			out.ImageURL = it.imageURL
		}
	}
	return out
}

func (s *Source) Playlists() ([]music.Playlist, error) {
	cat := s.cat.Load()
	s.mu.RLock()
	defer s.mu.RUnlock()
	lists := make([]music.Playlist, len(s.lib.Playlists))
	for i := range s.lib.Playlists {
		lists[i] = publicPlaylist(&s.lib.Playlists[i], cat)
	}
	return lists, nil
}

func (s *Source) Playlist(id string) (*music.Playlist, error) {
	cat := s.cat.Load()
	s.mu.RLock()
	defer s.mu.RUnlock()
	p := s.lib.playlist(id)
	if p == nil {
		return nil, noPlaylist(id)
	}
	out := publicPlaylist(p, cat)
	out.Tracks = cat.resolve(p.Tracks)
	return &out, nil
}

func (s *Source) Album(id string) (*music.AlbumPage, error) {
	al, ok := s.cat.Load().albumByID[id]
	if !ok {
		return nil, fmt.Errorf("no album %q", id)
	}
	return &music.AlbumPage{Album: al.public(), Tracks: publicTracks(al.items)}, nil
}

func (s *Source) Artist(id string) (*music.ArtistPage, error) {
	a, ok := s.cat.Load().artistByID[id]
	if !ok {
		return nil, fmt.Errorf("no artist %q", id)
	}
	return &music.ArtistPage{Artist: a.Artist, Tracks: publicTracks(a.items), Albums: publicAlbums(a.albums)}, nil
}

func (s *Source) Liked(offset int) (*music.Page, error) {
	s.mu.RLock()
	likes := slices.Clone(s.lib.Likes)
	s.mu.RUnlock()
	tracks, more := pageOf(s.cat.Load().resolve(likes), offset)
	return &music.Page{Tracks: tracks, More: more}, nil
}

func (s *Source) IsLiked(ids []string) (map[string]bool, error) {
	s.mu.RLock()
	defer s.mu.RUnlock()
	likes := make(map[string]bool, len(s.lib.Likes))
	for _, id := range s.lib.Likes {
		likes[id] = true
	}
	res := make(map[string]bool, len(ids))
	for _, id := range ids {
		res[id] = likes[id]
	}
	return res, nil
}

func (s *Source) Like(id string, on bool) error {
	return s.change(func() error {
		at := slices.Index(s.lib.Likes, id)
		switch {
		case on && at < 0:
			s.lib.Likes = slices.Insert(s.lib.Likes, 0, id)
		case !on && at >= 0:
			s.lib.Likes = slices.Delete(s.lib.Likes, at, at+1)
		}
		return nil
	}, true)
}

// Recent 返回最近播放且仍在磁盘上的歌曲。
func (s *Source) Recent() ([]music.Track, error) {
	s.mu.RLock()
	ids := slices.Clone(s.lib.Recent)
	s.mu.RUnlock()
	tracks := s.cat.Load().resolve(ids)
	return tracks[:min(len(tracks), showRecent)], nil
}

func (s *Source) Played(track music.Track) {
	if track.ID == "" {
		return
	}
	err := s.change(func() error {
		recent := slices.DeleteFunc(s.lib.Recent, func(id string) bool { return id == track.ID })
		recent = slices.Insert(recent, 0, track.ID)
		s.lib.Recent = recent[:min(len(recent), keepRecent)]
		return nil
	}, true)
	if err != nil {
		log.Printf("local: saving library: %v", err)
	}
}

func (s *Source) Home() (*music.Browse, error) {
	cat := s.cat.Load()
	playlists, _ := s.Playlists()
	if len(cat.items) == 0 && len(playlists) == 0 {
		return &music.Browse{}, nil
	}
	recent, _ := s.Recent()
	recent = recent[:min(len(recent), homeRows)]

	var sections []music.Section
	if len(recent) > 0 {
		sections = append(sections, music.Section{Title: i18n.T("Recently Played"), Tracks: recent})
	}
	if len(cat.albums) > 0 {
		albums := cat.albums[:min(len(cat.albums), homeRows)]
		sections = append(sections, music.Section{Title: i18n.T("Albums"), Albums: publicAlbums(albums), MorePage: "albums"})
	}
	if len(playlists) > 0 {
		sections = append(sections, music.Section{Title: i18n.T("Playlists"), Playlists: playlists})
	}
	if len(recent) == 0 && len(cat.items) > 0 {
		added := slices.Clone(cat.items)
		slices.SortStableFunc(added, func(a, b *item) int { return cmp.Compare(b.Mod, a.Mod) })
		added = added[:min(len(added), homeRows)]
		sections = append(sections, music.Section{Title: i18n.T("Songs"), Tracks: publicTracks(added), MorePage: "songs"})
	}
	return &music.Browse{Sections: sections}, nil
}

func (s *Source) Browse(page string) (*music.Browse, error) {
	cat := s.cat.Load()
	switch page {
	case "songs":
		return &music.Browse{
			Title:    i18n.T("Songs"),
			Subtitle: i18n.Songs(len(cat.items)),
			Sections: []music.Section{{Tracks: publicTracks(cat.items)}},
		}, nil
	case "albums":
		return &music.Browse{
			Title:    i18n.T("Albums"),
			Sections: []music.Section{{Albums: publicAlbums(cat.albums)}},
		}, nil
	case "artists":
		artists := make([]music.Artist, len(cat.artists))
		for i, a := range cat.artists {
			artists[i] = a.Artist
		}
		return &music.Browse{
			Title:    i18n.T("Artists"),
			Sections: []music.Section{{Artists: artists}},
		}, nil
	}
	return nil, fmt.Errorf("no page %q", page)
}

func (s *Source) CreatePlaylist(name string) (*music.Playlist, error) {
	var b [8]byte
	if _, err := rand.Read(b[:]); err != nil {
		return nil, err
	}
	id := hex.EncodeToString(b[:])
	err := s.change(func() error {
		s.lib.Playlists = append(s.lib.Playlists, playlist{ID: id, Name: name})
		return nil
	}, true)
	if err != nil {
		return nil, err
	}
	return &music.Playlist{ID: id, Name: name, Mine: true}, nil
}

func (s *Source) RenamePlaylist(id, name string) error {
	return s.changePlaylist(id, func(p *playlist) error {
		p.Name = name
		return nil
	})
}

func (s *Source) DeletePlaylist(id string) error {
	return s.change(func() error {
		at := slices.IndexFunc(s.lib.Playlists, func(p playlist) bool { return p.ID == id })
		if at < 0 {
			return noPlaylist(id)
		}
		s.lib.Playlists = slices.Delete(s.lib.Playlists, at, at+1)
		return nil
	}, true)
}

func (s *Source) AddToPlaylist(id string, trackIDs []string) error {
	return s.changePlaylist(id, func(p *playlist) error {
		for _, t := range trackIDs {
			if !slices.Contains(p.Tracks, t) {
				p.Tracks = append(p.Tracks, t)
			}
		}
		return nil
	})
}

func (s *Source) RemoveFromPlaylist(id string, trackIDs []string) error {
	return s.changePlaylist(id, func(p *playlist) error {
		p.Tracks = slices.DeleteFunc(p.Tracks, func(t string) bool { return slices.Contains(trackIDs, t) })
		return nil
	})
}

// MovePlaylistTrack 按可见歌曲的位置移动；暂时离线的歌曲仍保留在存储列表中。
func (s *Source) MovePlaylistTrack(id string, from, to int) error {
	cat := s.cat.Load()
	return s.changePlaylist(id, func(p *playlist) error {
		var listed []int
		for i, t := range p.Tracks {
			if _, ok := cat.byID[t]; ok {
				listed = append(listed, i)
			}
		}
		n := len(listed)
		if from < 0 || from >= n || to < 0 || to >= n {
			return fmt.Errorf("no track at %d or %d of %d", from, to, n)
		}
		from, to = listed[from], listed[to]
		t := p.Tracks[from]
		p.Tracks = slices.Insert(slices.Delete(p.Tracks, from, from+1), to, t)
		return nil
	})
}

func (s *Source) FollowArtist(id string, on bool) error { return music.ErrUnsupported }
func (s *Source) SaveAlbum(id string, on bool) error    { return music.ErrUnsupported }
func (s *Source) SavedAlbums(offset int) (*music.AlbumList, error) {
	return nil, music.ErrUnsupported
}

func (s *Source) PurchasedAlbums(int) (*music.AlbumList, error) {
	return nil, music.ErrUnsupported
}

func (s *Source) Shows() ([]music.Show, error) { return nil, music.ErrUnsupported }
func (s *Source) Show(id string, offset int) (*music.ShowPage, error) {
	return nil, music.ErrUnsupported
}
func (s *Source) SubscribeShow(id string, on bool) error { return music.ErrUnsupported }

func (s *Source) Stations() ([]music.Station, error)           { return nil, music.ErrUnsupported }
func (s *Source) StationNext(id string) ([]music.Track, error) { return nil, music.ErrUnsupported }

func (s *Source) Comments(trackID string, offset int) (*music.CommentPage, error) {
	return nil, music.ErrUnsupported
}
func (s *Source) LikeComment(trackID, commentID string, on bool) error {
	return music.ErrUnsupported
}

// lrcTime 用时间标签区分 LRC 和纯文本歌词。
var lrcTime = regexp.MustCompile(`\[\d+:\d{2}`)

// Lyrics 优先读取同名 .lrc，否则读取标签中带时间的歌词。
func (s *Source) Lyrics(id string) (*music.Lyrics, error) {
	it, ok := s.cat.Load().byID[id]
	if !ok {
		return nil, music.ErrUnavailable
	}
	base := strings.TrimSuffix(it.Path, filepath.Ext(it.Path))
	for _, ext := range []string{".lrc", ".LRC"} {
		if b, err := os.ReadFile(base + ext); err == nil {
			return &music.Lyrics{LRC: strings.TrimPrefix(string(b), "\xef\xbb\xbf")}, nil
		}
	}
	f, err := os.Open(it.Path)
	if err != nil {
		return &music.Lyrics{}, nil
	}
	defer f.Close()
	var size int64
	if info, err := f.Stat(); err == nil {
		size = info.Size()
	}
	if t := readTags(f, fileType(f, it.Path), size); lrcTime.MatchString(t.lyrics) {
		return &music.Lyrics{LRC: t.lyrics}, nil
	}
	return &music.Lyrics{}, nil
}

// Stream 返回本地文件，忽略请求音质。
func (s *Source) Stream(id, quality string) (*music.Stream, error) {
	it, ok := s.cat.Load().byID[id]
	if !ok {
		return nil, music.ErrUnavailable
	}
	f, err := os.Open(it.Path)
	if err != nil {
		return nil, music.ErrUnavailable
	}
	defer f.Close()
	info, err := f.Stat()
	if err != nil || !info.Mode().IsRegular() {
		return nil, music.ErrUnavailable
	}
	st := &music.Stream{
		URL:     music.FileURL(it.Path),
		Type:    fileType(f, it.Path),
		Quality: "high",
		Size:    info.Size(),
		Gain:    it.Gain,
		Peak:    it.Peak,
	}
	switch st.Type {
	case "flac", "wav":
		st.Quality = "lossless"
	case "m4a":
		if t, ok := m4aTrack(f, info.Size()); ok && lossless(t) {
			st.Quality = "lossless"
		}
	}
	return st, nil
}

// library 保存歌曲 ID，目录暂时离线时仍保留收藏和歌单。
type library struct {
	Folders   []string   `json:"folders,omitempty"`
	Likes     []string   `json:"likes,omitempty"` // 最新收藏在前
	Playlists []playlist `json:"playlists,omitempty"`
	Recent    []string   `json:"recent,omitempty"` // 最近播放在前
}

type playlist struct {
	ID     string   `json:"id"`
	Name   string   `json:"name"`
	Tracks []string `json:"tracks,omitempty"`
}

func (l *library) playlist(id string) *playlist {
	for i := range l.Playlists {
		if l.Playlists[i].ID == id {
			return &l.Playlists[i]
		}
	}
	return nil
}

func noPlaylist(id string) error { return fmt.Errorf("no playlist %q", id) }

func (s *Source) libraryPath() string { return filepath.Join(s.dir, "library.json") }

func (s *Source) changePlaylist(id string, fn func(*playlist) error) error {
	return s.change(func() error {
		p := s.lib.playlist(id)
		if p == nil {
			return noPlaylist(id)
		}
		return fn(p)
	}, true)
}

// change 修改并保存曲库，按需通知。磁盘写入在 mu 外完成，避免阻塞读取；
// 并发修改只允许较新版本覆盖磁盘数据。
func (s *Source) change(fn func() error, notify bool) error {
	s.mu.Lock()
	if err := fn(); err != nil {
		s.mu.Unlock()
		return err
	}
	b, err := json.MarshalIndent(&s.lib, "", "  ")
	s.saves++
	seq := s.saves
	s.mu.Unlock()
	if err == nil {
		s.saveMu.Lock()
		if seq > s.saved {
			if err = writeAtomic(s.libraryPath(), b); err == nil {
				s.saved = seq
			}
		}
		s.saveMu.Unlock()
	}
	if notify {
		s.notify()
	}
	return err
}

// writeAtomic 先写同目录临时文件，再重命名替换，避免留下半个文件。
func writeAtomic(path string, data []byte) error {
	dir := filepath.Dir(path)
	if err := os.MkdirAll(dir, 0o755); err != nil {
		return err
	}
	f, err := os.CreateTemp(dir, filepath.Base(path)+".*.tmp")
	if err != nil {
		return err
	}
	defer os.Remove(f.Name())
	_, err = f.Write(data)
	err = errors.Join(err, f.Close())
	if err != nil {
		return err
	}
	return os.Rename(f.Name(), path)
}

var (
	_ music.Source   = (*Source)(nil)
	_ music.Recorder = (*Source)(nil)
)
