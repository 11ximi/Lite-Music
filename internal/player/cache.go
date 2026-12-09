package player

import (
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"sync"
	"time"

	"github.com/YisuCoder/Lite-Music/internal/music"
)

// Cache 保存播放过的歌曲，便于下次立即播放且无需联网。
// 文件按“音源-ID-音质”命名，同名的 .json 保存流信息。
// 超过容量上限时，优先删除最久未播放的歌曲。
type Cache struct {
	dir string

	mu    sync.Mutex
	limit int64 // 字节数；0 表示不保留
}

// NewCache 返回使用 dir 目录、上限为 limit 字节的缓存。
func NewCache(dir string, limit int64) *Cache {
	return &Cache{dir: dir, limit: limit}
}

// SetLimit 修改缓存上限，并删除超出部分。
func (c *Cache) SetLimit(limit int64) {
	c.mu.Lock()
	c.limit = limit
	c.mu.Unlock()
	c.prune("")
}

// cacheKey 生成歌曲文件名；哈希后只保留安全字符。
func cacheKey(source, id, quality string) string {
	sum := sha256.Sum256([]byte(source + "\x00" + id))
	return hex.EncodeToString(sum[:16]) + "-" + quality
}

// keepable 判断音质和扩展名能否用于文件名，避免写出缓存目录之外。
func keepable(quality, ext string) bool {
	return slices.Contains(music.Qualities, quality) && slices.Contains(songTypes, ext)
}

// lookup 返回音质不低于 quality 的缓存歌曲及其流信息。
func (c *Cache) lookup(source, id, quality string) (*download, *music.Stream, bool) {
	f, st, ok := c.find(source, id, quality)
	if !ok {
		return nil, nil, false
	}
	// 现在播放过，最后再删除。
	now := time.Now()
	os.Chtimes(f.Name(), now, now)
	return opened(f, st.Size), st, true
}

// has 判断是否缓存了音质不低于 quality 的歌曲。
func (c *Cache) has(source, id, quality string) bool {
	f, _, ok := c.find(source, id, quality)
	if ok {
		f.Close()
	}
	return ok
}

// find 打开音质不低于 quality、文件完整的缓存歌曲及其流信息。
func (c *Cache) find(source, id, quality string) (*os.File, *music.Stream, bool) {
	if c == nil {
		return nil, nil, false
	}
	at := max(slices.Index(music.Qualities, quality), 0)
	for _, q := range music.Qualities[at:] {
		key := cacheKey(source, id, q)
		meta, err := os.ReadFile(filepath.Join(c.dir, key+".json"))
		if err != nil {
			continue
		}
		var st music.Stream
		if json.Unmarshal(meta, &st) != nil || !keepable(q, st.Type) {
			continue
		}
		f, err := os.Open(filepath.Join(c.dir, key+"."+st.Type))
		if err != nil {
			continue
		}
		if info, err := f.Stat(); err != nil || info.Size() != st.Size {
			f.Close()
			continue
		}
		return f, &st, true
	}
	return nil, nil, false
}

// download 按 quality 把流 st 的歌曲下载到文件，全部到达后保留；
// 缓存无法保留时则下载到内存。
func (c *Cache) download(source, id, quality string, st *music.Stream) *download {
	part := c.part(st)
	if part == nil {
		return startDownload(st.URL, st.Size, st.Headers, nil, nil)
	}
	return startDownload(st.URL, st.Size, st.Headers, part, func(path string, n int64) (string, bool) {
		return c.keep(source, id, quality, st, path, n)
	})
}

// part 为流 st 创建临时文件；缓存不会保留时返回 nil。
// 同名歌曲再次下载会得到不同文件。
func (c *Cache) part(st *music.Stream) *os.File {
	if c == nil {
		return nil
	}
	c.mu.Lock()
	limit := c.limit
	c.mu.Unlock()
	// 单曲超过缓存上限的一半会挤掉太多歌曲；一半以内的小上限仍能保留一首。
	if limit <= 0 || st.Size > limit/2 {
		return nil
	}
	if os.MkdirAll(c.dir, 0o700) != nil {
		return nil
	}
	f, err := os.CreateTemp(c.dir, "*.part")
	if err != nil {
		return nil
	}
	return f
}

// keep 把已关闭的临时文件 part 中的 n 字节歌曲保留到缓存，
// 并按音源声明的音质修正文件名，然后清理超出上限的部分。
// 返回歌曲位置，以及是否已保留。
func (c *Cache) keep(source, id, quality string, st *music.Stream, part string, n int64) (string, bool) {
	c.mu.Lock()
	limit := c.limit
	c.mu.Unlock()
	if n > limit/2 {
		return part, false
	}
	kept := *st
	if kept.Type == "" {
		kept.Type = "mp3"
	}
	kept.Size = n
	// 文件已落盘，URL 和请求头不再需要，且可能带有签名。
	kept.URL, kept.Headers = "", nil
	if slices.Contains(music.Qualities, kept.Quality) {
		quality = kept.Quality
	}
	if !keepable(quality, kept.Type) {
		return part, false
	}
	key := cacheKey(source, id, quality)
	meta, _ := json.Marshal(kept)
	path := filepath.Join(c.dir, key+"."+kept.Type)
	if os.Rename(part, path) != nil {
		return part, false
	}
	os.WriteFile(filepath.Join(c.dir, key+".json"), meta, 0o600)
	c.prune(path)
	return path, true
}

// Size 返回缓存歌曲占用的字节数。
func (c *Cache) Size() int64 {
	var n int64
	for _, f := range c.songs() {
		n += f.size
	}
	return n
}

// Clear 删除全部缓存歌曲。
func (c *Cache) Clear() {
	for _, f := range c.songs() {
		c.remove(f.path)
	}
}

type cachedSong struct {
	path string
	size int64
	used time.Time
}

// songs 返回缓存目录中的歌曲文件。
func (c *Cache) songs() []cachedSong {
	entries, _ := os.ReadDir(c.dir)
	var out []cachedSong
	for _, e := range entries {
		ext := filepath.Ext(e.Name())
		if ext == "" || !slices.Contains(songTypes, ext[1:]) {
			continue
		}
		info, err := e.Info()
		if err != nil {
			continue
		}
		out = append(out, cachedSong{filepath.Join(c.dir, e.Name()), info.Size(), info.ModTime()})
	}
	return out
}

func (c *Cache) remove(path string) {
	os.Remove(path)
	os.Remove(strings.TrimSuffix(path, filepath.Ext(path)) + ".json")
}

// prune 删除最久未播放的歌曲，直到不超过上限；keep 指定的歌曲保留。
func (c *Cache) prune(keep string) {
	c.mu.Lock()
	defer c.mu.Unlock()
	c.dropParts()
	songs := c.songs()
	var total int64
	for _, f := range songs {
		total += f.size
	}
	// 容量未超限时无需排序，减少下载完成后的锁占用。
	if total <= c.limit {
		return
	}
	slices.SortFunc(songs, func(a, b cachedSong) int { return a.used.Compare(b.used) })
	for _, f := range songs {
		if total <= c.limit {
			return
		}
		if f.path != keep {
			c.remove(f.path)
			total -= f.size
		}
	}
}

// dropParts 删除一小时前未下载完成的临时文件。
func (c *Cache) dropParts() {
	parts, _ := filepath.Glob(filepath.Join(c.dir, "*.part"))
	for _, path := range parts {
		if info, err := os.Stat(path); err == nil && time.Since(info.ModTime()) > time.Hour {
			os.Remove(path)
		}
	}
}
