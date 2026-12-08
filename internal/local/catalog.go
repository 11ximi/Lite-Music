package local

import (
	"cmp"
	"crypto/sha256"
	"encoding/hex"
	"path/filepath"
	"regexp"
	"slices"
	"strconv"
	"strings"

	"github.com/YisuCoder/Lite-Music/internal/i18n"
	"github.com/YisuCoder/Lite-Music/internal/music"
)

// entry 是 index.json 缓存的文件信息。
type entry struct {
	Path string `json:"path"`
	Size int64  `json:"size"`
	Mod  int64  `json:"mod"` // Unix 时间，单位为纳秒

	Title       string `json:"title"`
	Artist      string `json:"artist,omitempty"` // 保留标签原文
	Album       string `json:"album,omitempty"`
	AlbumArtist string `json:"albumArtist,omitempty"`
	Year        int    `json:"year,omitempty"`
	Track       int    `json:"track,omitempty"`
	Disc        int    `json:"disc,omitempty"`
	Duration    int64  `json:"duration,omitempty"` // 毫秒

	Cover   string `json:"cover,omitempty"`   // 已缓存的内嵌封面
	Sidecar string `json:"sidecar,omitempty"` // 同目录封面

	Gain float64 `json:"gain,omitempty"`
	Peak float64 `json:"peak,omitempty"`
}

func (e *entry) image() string { return cmp.Or(e.Cover, e.Sidecar) }

// catalog 是排序后的目录快照，构建后不再修改，可并发无锁读取。
type catalog struct {
	items      []*item // 按名称排序
	byID       map[string]*item
	byPath     map[string]*item
	albums     []*album // 按名称排序
	albumByID  map[string]*album
	artists    []*artist // 按名称排序
	artistByID map[string]*artist
}

type item struct {
	entry
	id       string
	artists  []music.Artist
	album    *album // 无专辑标签时为 nil
	imageURL string
	sortName string
	search   string // 小写搜索文本
}

type album struct {
	music.Album
	// various 表示未指定专辑艺术家的合辑；名称查询时才翻译，不存入 Artists。
	various  bool
	items    []*item // 按碟号、曲号、名称排序
	sortName string
}

type artist struct {
	music.Artist
	items    []*item  // 按专辑、碟号、曲号、名称排序
	albums   []*album // 按名称排序
	sortName string
}

// makeID 跨扫描保持一致，使收藏和歌单始终指向同一歌曲。
func makeID(kind, key string) string {
	sum := sha256.Sum256([]byte(kind + "\x00" + key))
	return hex.EncodeToString(sum[:8])
}

// albumKey 优先按专辑艺术家分组，允许跨目录；否则按目录分组，避免同名专辑混在一起。
func albumKey(e *entry) string {
	name := strings.ToLower(e.Album)
	if e.AlbumArtist != "" {
		return name + "\x00" + strings.ToLower(e.AlbumArtist)
	}
	return name + "\x00" + filepath.Dir(e.Path)
}

// artistSplit 不按逗号拆分，以保留 Earth, Wind & Fire 这类名称。
var artistSplit = regexp.MustCompile(`(?i) / |;|、| feat\. | ft\. `)

func splitArtists(tag string) []string {
	var names []string
	seen := map[string]bool{}
	for _, name := range artistSplit.Split(tag, -1) {
		name = strings.TrimSpace(name)
		if key := strings.ToLower(name); name != "" && !seen[key] {
			seen[key] = true
			names = append(names, name)
		}
	}
	return names
}

func buildCatalog(entries []entry) *catalog {
	c := &catalog{
		byID:       make(map[string]*item, len(entries)),
		byPath:     make(map[string]*item, len(entries)),
		albumByID:  map[string]*album{},
		artistByID: map[string]*artist{},
	}
	// 先按路径排序，保证同名艺术家采用的拼写稳定。
	sorted := slices.Clone(entries)
	slices.SortFunc(sorted, func(a, b entry) int { return cmp.Compare(a.Path, b.Path) })

	for i := range sorted {
		it := &item{entry: sorted[i], id: makeID("track", sorted[i].Path)}
		if img := it.image(); img != "" {
			it.imageURL = music.FileURL(img)
		}
		it.sortName = strings.ToLower(it.Title)
		names := make([]string, 0, 1)
		for _, name := range splitArtists(it.Artist) {
			a := c.artistNamed(name)
			a.items = append(a.items, it)
			it.artists = append(it.artists, a.Artist)
			names = append(names, a.Name)
		}
		it.search = strings.ToLower(it.Title + "\n" + strings.Join(names, "\n") + "\n" + it.Album)
		if it.Album != "" {
			id := makeID("album", albumKey(&it.entry))
			al := c.albumByID[id]
			if al == nil {
				al = &album{Album: music.Album{ID: id, Name: it.Album}, sortName: strings.ToLower(it.Album)}
				c.albumByID[id] = al
				c.albums = append(c.albums, al)
			}
			al.items = append(al.items, it)
			it.album = al
		}
		c.items = append(c.items, it)
		c.byID[it.id] = it
		c.byPath[it.Path] = it
	}

	for _, al := range c.albums {
		c.finishAlbum(al)
	}
	slices.SortFunc(c.items, func(a, b *item) int {
		return cmp.Or(cmp.Compare(a.sortName, b.sortName), cmp.Compare(a.Path, b.Path))
	})
	byName := func(a, b *album) int {
		return cmp.Or(cmp.Compare(a.sortName, b.sortName), cmp.Compare(a.ID, b.ID))
	}
	slices.SortFunc(c.albums, byName)
	for _, a := range c.artistByID {
		c.artists = append(c.artists, a)
		slices.SortFunc(a.items, byAlbum)
		slices.SortFunc(a.albums, byName)
		for _, al := range a.albums {
			if al.ImageURL != "" {
				a.ImageURL = al.ImageURL
				break
			}
		}
	}
	slices.SortFunc(c.artists, func(a, b *artist) int {
		return cmp.Or(cmp.Compare(a.sortName, b.sortName), cmp.Compare(a.ID, b.ID))
	})
	return c
}

func (c *catalog) artistNamed(name string) *artist {
	id := makeID("artist", strings.ToLower(name))
	a := c.artistByID[id]
	if a == nil {
		a = &artist{Artist: music.Artist{ID: id, Name: name}, sortName: strings.ToLower(name)}
		c.artistByID[id] = a
	}
	return a
}

func byTrack(a, b *item) int {
	return cmp.Or(
		cmp.Compare(a.Disc, b.Disc),
		cmp.Compare(a.Track, b.Track),
		cmp.Compare(a.sortName, b.sortName),
		cmp.Compare(a.Path, b.Path),
	)
}

// byAlbum 将无专辑的歌曲排在最后。
func byAlbum(a, b *item) int {
	if (a.album == nil) != (b.album == nil) {
		if a.album == nil {
			return 1
		}
		return -1
	}
	if a.album != nil && a.album != b.album {
		return cmp.Or(cmp.Compare(a.album.sortName, b.album.sortName), cmp.Compare(a.album.ID, b.album.ID))
	}
	return byTrack(a, b)
}

// finishAlbum 汇总专辑信息，并关联到艺术家。
func (c *catalog) finishAlbum(al *album) {
	slices.SortFunc(al.items, byTrack)
	first := al.items[0]
	// 专辑逐个处理，已关联的当前专辑只可能在末尾。
	credit := func(a *artist) {
		if n := len(a.albums); n == 0 || a.albums[n-1] != al {
			a.albums = append(a.albums, al)
		}
	}
	disagree := func(it *item) bool {
		return !slices.EqualFunc(it.artists, first.artists, func(a, b music.Artist) bool { return a.ID == b.ID })
	}
	switch {
	case first.AlbumArtist != "":
		for _, name := range splitArtists(first.AlbumArtist) {
			a := c.artistNamed(name)
			al.Artists = append(al.Artists, a.Artist)
			credit(a)
		}
	case slices.ContainsFunc(al.items, disagree):
		al.various = true
	default:
		al.Artists = first.artists
	}
	for _, it := range al.items {
		if al.ImageURL == "" {
			al.ImageURL = it.imageURL
		}
		if al.Released == "" && it.Year > 0 {
			al.Released = strconv.Itoa(it.Year)
		}
		for _, a := range it.artists {
			credit(c.artistByID[a.ID])
		}
	}
}

// public 按当前语言返回专辑信息。
func (al *album) public() music.Album {
	out := al.Album
	if al.various {
		out.Artists = []music.Artist{{Name: i18n.T("Various Artists")}}
	}
	return out
}

// public 优先使用歌曲自身封面，否则沿用专辑封面。
func (it *item) public() music.Track {
	t := music.Track{ID: it.id, Source: ID, Name: it.Title, Artists: it.artists, Duration: it.Duration}
	if it.album != nil {
		t.Album = it.album.public()
	}
	if it.imageURL != "" {
		t.Album.ImageURL = it.imageURL
	}
	return t
}

func publicTracks(items []*item) []music.Track {
	tracks := make([]music.Track, len(items))
	for i, it := range items {
		tracks[i] = it.public()
	}
	return tracks
}

func publicAlbums(albums []*album) []music.Album {
	out := make([]music.Album, len(albums))
	for i, al := range albums {
		out[i] = al.public()
	}
	return out
}

// resolve 按 ID 顺序返回仍在磁盘上的歌曲。
func (c *catalog) resolve(ids []string) []music.Track {
	tracks := make([]music.Track, 0, len(ids))
	for _, id := range ids {
		if it, ok := c.byID[id]; ok {
			tracks = append(tracks, it.public())
		}
	}
	return tracks
}
