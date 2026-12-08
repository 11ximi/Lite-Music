package local

import (
	"bytes"
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"io"
	"io/fs"
	"log"
	"maps"
	"math"
	"net/http"
	"os"
	"path/filepath"
	"runtime"
	"slices"
	"strconv"
	"strings"
	"sync"
	"time"
	"unicode"
	"unicode/utf8"

	"github.com/dhowden/tag"
	"github.com/egoist/mygo/audio/mp4"
	"golang.org/x/text/encoding/simplifiedchinese"
)

const (
	// 缓存字段变化时递增版本，强制重读所有文件。
	indexVersion = 2
	// scanBatch 控制每读取多少个新文件发布一次进度。
	scanBatch = 300
	// 长扫描定期保存索引，减少退出时丢失的进度。
	indexEvery = 5 * time.Second
)

type indexFile struct {
	Version int     `json:"version"`
	Tracks  []entry `json:"tracks"`
}

func (s *Source) indexPath() string { return filepath.Join(s.dir, "index.json") }
func (s *Source) coverDir() string  { return filepath.Join(s.dir, "covers") }

// loadIndex 读取指定目录上次的扫描结果。
func (s *Source) loadIndex(folders []string) []entry {
	b, err := os.ReadFile(s.indexPath())
	if err != nil {
		return nil
	}
	var index indexFile
	if err := json.Unmarshal(b, &index); err != nil || index.Version != indexVersion {
		return nil
	}
	return slices.DeleteFunc(index.Tracks, func(e entry) bool {
		return !slices.ContainsFunc(folders, func(f string) bool { return within(e.Path, f) })
	})
}

func within(path, folder string) bool {
	rel, err := filepath.Rel(folder, path)
	return err == nil && rel != ".." && !strings.HasPrefix(rel, ".."+string(filepath.Separator))
}

func (s *Source) saveIndex(entries map[string]entry) {
	tracks := slices.Collect(maps.Values(entries))
	slices.SortFunc(tracks, func(a, b entry) int { return strings.Compare(a.Path, b.Path) })
	b, err := json.Marshal(indexFile{Version: indexVersion, Tracks: tracks})
	if err == nil {
		err = writeAtomic(s.indexPath(), b)
	}
	if err != nil {
		log.Printf("local: saving index: %v", err)
	}
}

// Rescan 在新 goroutine 中启动扫描，取消上一次扫描。
func (s *Source) Rescan() {
	ctx, cancel := context.WithCancel(context.Background())
	done := make(chan struct{})
	s.mu.Lock()
	if s.cancelScan != nil {
		s.cancelScan()
	}
	prev := s.scanDone
	s.cancelScan, s.scanDone = cancel, done
	s.scanGen++
	gen := s.scanGen
	s.scanning = true
	folders := slices.Clone(s.lib.Folders)
	s.mu.Unlock()

	go func() {
		defer close(done)
		defer cancel()
		// 等待上次扫描结束，保证最终由最新扫描写入 index.json。
		if prev != nil {
			<-prev
		}
		s.scan(ctx, gen, folders)
	}()
}

type found struct {
	path    string
	size    int64
	mod     int64
	sidecar string
}

func (s *Source) scan(ctx context.Context, gen int64, folders []string) {
	files := walk(ctx, folders)
	if ctx.Err() != nil {
		return
	}

	// 未变化的文件复用缓存；有变化的文件读完前保留旧信息，避免列表闪烁。
	prev := s.cat.Load()
	current := make(map[string]entry, len(files))
	var fresh []found
	sidecarMoved := false
	covers := map[string]bool{}
	for _, f := range files {
		old := prev.byPath[f.path]
		if old != nil {
			current[f.path] = old.entry
		}
		if old == nil || old.Size != f.size || old.Mod != f.mod || !coverKept(old.Cover, covers) {
			fresh = append(fresh, f)
			continue
		}
		if old.Sidecar != f.sidecar {
			e := old.entry
			e.Sidecar = f.sidecar
			current[f.path] = e
			sidecarMoved = true
		}
	}
	gone := len(current) < len(prev.items)
	if gone || sidecarMoved {
		s.publish(gen, current, false)
	}

	lastSave := time.Now()
	read := 0
	for e := range s.readFiles(ctx, fresh) {
		current[e.Path] = e
		read++
		if read%scanBatch != 0 || ctx.Err() != nil {
			continue
		}
		s.publish(gen, current, false)
		if time.Since(lastSave) >= indexEvery {
			s.saveIndex(current)
			lastSave = time.Now()
		}
	}
	if ctx.Err() != nil {
		return
	}
	if gone || sidecarMoved || len(fresh) > 0 {
		s.saveIndex(current)
	}
	s.publish(gen, current, true)
}

// publish 仅发布当前扫描的结果并通知；最后一批同时标记扫描结束。
func (s *Source) publish(gen int64, entries map[string]entry, last bool) {
	cat := buildCatalog(slices.Collect(maps.Values(entries)))
	s.mu.Lock()
	ok := gen == s.scanGen
	if ok {
		s.cat.Store(cat)
		if last {
			s.scanning = false
		}
	}
	s.mu.Unlock()
	if ok {
		s.notify()
	}
}

// coverKept 检查缓存封面是否存在，同一路径只访问磁盘一次。
func coverKept(path string, seen map[string]bool) bool {
	if path == "" {
		return true
	}
	kept, ok := seen[path]
	if !ok {
		_, err := os.Stat(path)
		kept = err == nil
		seen[path] = kept
	}
	return kept
}

// walk 查找音乐及同目录封面，跳过隐藏项和子目录符号链接以免循环。
// 用户选中的根目录可以隐藏或为符号链接。
func walk(ctx context.Context, folders []string) []found {
	var files []found
	seen := map[string]bool{}
	sidecars := map[string]string{}
	ranks := map[string]int{}
	for _, root := range folders {
		start := root
		if !strings.HasSuffix(start, string(filepath.Separator)) {
			start += string(filepath.Separator) // 末尾分隔符使 WalkDir 跟随根目录链接
		}
		filepath.WalkDir(start, func(path string, d fs.DirEntry, err error) error {
			if ctx.Err() != nil {
				return filepath.SkipAll
			}
			if err != nil {
				return nil // 无法读取的文件按已移除处理
			}
			name := d.Name()
			if d.IsDir() {
				if path != start && strings.HasPrefix(name, ".") {
					return filepath.SkipDir
				}
				return nil
			}
			if strings.HasPrefix(name, ".") {
				return nil // 例如 macOS 的 ._song.mp3
			}
			if rank := sidecarRank(name); rank >= 0 {
				dir := filepath.Dir(path)
				if have, ok := ranks[dir]; !ok || rank < have {
					ranks[dir] = rank
					sidecars[dir] = path
				}
				return nil
			}
			switch strings.ToLower(filepath.Ext(name)) {
			case ".mp3", ".flac", ".ogg", ".wav", ".m4a", ".aac":
			default:
				return nil
			}
			if seen[path] {
				return nil // 避免重复扫描嵌套的已选目录
			}
			seen[path] = true
			info, err := os.Stat(path) // 跟随文件符号链接
			if err != nil || !info.Mode().IsRegular() || info.Size() == 0 {
				return nil
			}
			files = append(files, found{path: path, size: info.Size(), mod: info.ModTime().UnixNano()})
			return nil
		})
	}
	for i := range files {
		files[i].sidecar = sidecars[filepath.Dir(files[i].path)]
	}
	return files
}

// sidecarRank 返回封面文件名的优先级，越小越优先；不匹配返回 -1。
func sidecarRank(name string) int {
	name = strings.ToLower(name)
	ext := filepath.Ext(name)
	e := slices.Index([]string{".jpg", ".jpeg", ".png"}, ext)
	if e < 0 {
		return -1
	}
	n := slices.Index([]string{"cover", "folder", "front", "album"}, strings.TrimSuffix(name, ext))
	if n < 0 {
		return -1
	}
	return n*3 + e
}

// readFiles 并发读取文件，完成一个便发送一个。
// 全部完成或取消后，等待正在读取的文件结束再关闭通道。
func (s *Source) readFiles(ctx context.Context, files []found) <-chan entry {
	jobs := make(chan found)
	out := make(chan entry)
	go func() {
		defer close(jobs)
		for _, f := range files {
			select {
			case jobs <- f:
			case <-ctx.Done():
				return
			}
		}
	}()
	var workers sync.WaitGroup
	for range min(runtime.NumCPU(), 4) {
		workers.Go(func() {
			for f := range jobs {
				if e, ok := s.readFile(f); ok {
					out <- e
				}
			}
		})
	}
	go func() {
		workers.Wait()
		close(out)
	}()
	return out
}

func (s *Source) readFile(file found) (entry, bool) {
	f, err := os.Open(file.path)
	if err != nil {
		return entry{}, false
	}
	defer f.Close()

	typ := fileType(f, file.path)
	var track *mp4.Track
	switch typ {
	case "m4a":
		var ok bool
		if track, ok = m4aTrack(f, file.size); !ok {
			return entry{}, false // 例如播放器不支持的 HE-AAC
		}
	case "aac":
		if !adtsPlayable(f) {
			return entry{}, false
		}
	}
	t := readTags(f, typ, file.size)
	e := entry{
		Path: file.path, Size: file.size, Mod: file.mod,
		Title: t.title, Artist: t.artist, Album: t.album, AlbumArtist: t.albumArtist,
		Year: t.year, Track: t.track, Disc: t.disc,
		Sidecar: file.sidecar,
		Gain:    t.gain, Peak: t.peak,
	}
	if e.Title == "" {
		title, artist := nameOfFile(file.path)
		e.Title = title
		if e.Artist == "" {
			e.Artist = artist
		}
	}
	switch typ {
	case "flac":
		e.Duration = flacDuration(f)
	case "ogg":
		e.Duration = oggDuration(f, file.size)
	case "wav":
		e.Duration = wavDuration(f, file.size)
	case "m4a":
		e.Duration = track.Duration.Milliseconds()
	case "aac":
		e.Duration = adtsDuration(f, file.size)
	default:
		e.Duration = mp3Duration(f, file.size)
	}
	if t.picture != nil {
		e.Cover = s.keepCover(t.picture)
	}
	return e, true
}

// nameOfFile 从“Artist - Title”提取艺术家和标题；“01 - Title”不视为艺术家。
func nameOfFile(path string) (title, artist string) {
	name := strings.TrimSuffix(filepath.Base(path), filepath.Ext(path))
	before, after, ok := strings.Cut(name, " - ")
	before, after = strings.TrimSpace(before), strings.TrimSpace(after)
	if !ok || before == "" || after == "" {
		return name, ""
	}
	if strings.TrimFunc(before, func(r rune) bool { return unicode.IsDigit(r) || r == '.' }) == "" {
		return name, ""
	}
	return after, before
}

type tags struct {
	title, artist, album, albumArtist string
	year, track, disc                 int
	gain, peak                        float64
	lyrics                            string
	picture                           *tag.Picture
}

// readTags 保留已读到的标签；无法解析或遇到库的 panic 时返回已有结果。
func readTags(f *os.File, typ string, size int64) (t tags) {
	defer func() {
		if r := recover(); r != nil {
			log.Printf("local: reading tags of %s: %v", f.Name(), r)
		}
	}()
	var src io.ReadSeeker = f
	// 跳过 ID3 标签，避免库将后面的 FLAC 误认成 MP3。
	start := int64(0)
	switch typ {
	case "flac":
		start = id3v2Size(f)
	case "wav":
		// 库不支持 WAV，需提取 ID3 块或读取 RIFF 标签。
		id3 := wavID3(f, size)
		if id3 == nil {
			return wavInfo(f, size)
		}
		src = id3
	}
	if _, err := src.Seek(start, io.SeekStart); err != nil {
		return t
	}
	m, err := tag.ReadFrom(src)
	if err != nil {
		return t
	}
	t.title = cleanTag(m.Title())
	t.artist = cleanTag(m.Artist())
	t.album = cleanTag(m.Album())
	t.albumArtist = cleanTag(m.AlbumArtist())
	t.track, _ = m.Track()
	t.disc, _ = m.Disc()
	raw := m.Raw()
	t.year = yearOf(m.Year(), raw)
	t.gain, t.peak = replayGain(raw)
	t.lyrics = m.Lyrics()
	if t.lyrics == "" {
		t.lyrics, _ = raw["unsyncedlyrics"].(string)
	}
	t.lyrics = decodeLegacy(t.lyrics)
	t.picture = m.Picture()
	return t
}

func cleanTag(s string) string {
	return strings.Trim(decodeLegacy(s), " \t\r\n\x00")
}

// decodeLegacy 修复被当作 Latin-1 或原始字节读取的 GBK、UTF-8 标签。
// ID3 无法声明 GBK，部分工具却将其写入 ISO-8859-1 字段。
// 仅对高位字节成对的文本尝试 GBK，避免误转 Motörhead 等 Latin-1 文本。
func decodeLegacy(s string) string {
	var b []byte
	if utf8.ValidString(s) {
		high := false
		for _, r := range s {
			if r > 0xff {
				return s
			}
			high = high || r >= 0x80
		}
		if !high {
			return s
		}
		b = make([]byte, 0, len(s))
		for _, r := range s {
			b = append(b, byte(r))
		}
	} else {
		b = []byte(s)
	}
	if utf8.Valid(b) {
		return string(b)
	}
	if gbkPairs(b) {
		if out, err := simplifiedchinese.GBK.NewDecoder().Bytes(b); err == nil && utf8.Valid(out) && !bytes.ContainsRune(out, utf8.RuneError) {
			return string(out)
		}
	}
	// 按 Latin-1 还原。
	r := make([]rune, len(b))
	for i, c := range b {
		r[i] = rune(c)
	}
	return string(r)
}

// gbkPairs 检查高位字节是否两两成对。
func gbkPairs(b []byte) bool {
	for i := 0; i < len(b); i++ {
		if b[i] < 0x80 {
			continue
		}
		if b[i] == 0x80 || b[i] == 0xff || i+1 == len(b) || b[i+1] < 0x80 || b[i+1] == 0xff {
			return false
		}
		i++
	}
	return true
}

// yearOf 优先采用库解析的年份，否则从原始日期提取，避开误报的年份 1。
func yearOf(year int, raw map[string]any) int {
	if year >= 1000 {
		return year
	}
	for _, key := range []string{"date", "year", "TDRC", "TYER", "TYE"} {
		if s, ok := raw[key].(string); ok && len(s) >= 4 {
			if y, err := strconv.Atoi(s[:4]); err == nil && y >= 1000 {
				return y
			}
		}
	}
	return 0
}

// replayGain 读取 Vorbis 标签或 ID3 TXXX 中的轨道增益（dB）和峰值。
func replayGain(raw map[string]any) (gain, peak float64) {
	for key, v := range raw {
		var text string
		switch v := v.(type) {
		case string:
			text = v
		case *tag.Comm:
			key, text = v.Description, v.Text
		default:
			continue
		}
		switch strings.ToLower(key) {
		case "replaygain_track_gain":
			gain = parseGain(text)
		case "replaygain_track_peak":
			peak = parseGain(text)
		}
	}
	return gain, peak
}

func parseGain(text string) float64 {
	text = strings.TrimRightFunc(strings.TrimSpace(text), func(r rune) bool { return unicode.IsLetter(r) || unicode.IsSpace(r) })
	v, err := strconv.ParseFloat(text, 64)
	if err != nil || math.IsNaN(v) || math.IsInf(v, 0) {
		return 0
	}
	return v
}

// keepCover 按内容哈希缓存封面以去重；不支持的图片返回空路径。
func (s *Source) keepCover(pic *tag.Picture) string {
	ext := coverExt(pic)
	if ext == "" {
		return ""
	}
	sum := sha256.Sum256(pic.Data)
	path := filepath.Join(s.coverDir(), hex.EncodeToString(sum[:8])+"."+ext)
	if _, err := os.Stat(path); err == nil {
		return path
	}
	if err := writeAtomic(path, pic.Data); err != nil {
		log.Printf("local: keeping cover: %v", err)
		return ""
	}
	return path
}

// coverExt 优先按内容判断图片格式，再回退到声明的 MIME 类型。
func coverExt(pic *tag.Picture) string {
	if len(pic.Data) == 0 {
		return ""
	}
	mime := http.DetectContentType(pic.Data)
	if !strings.HasPrefix(mime, "image/") {
		mime = pic.MIMEType
	}
	switch strings.ToLower(mime) {
	case "image/jpeg", "image/jpg":
		return "jpg"
	case "image/png":
		return "png"
	case "image/webp":
		return "webp"
	}
	return ""
}

// fileType 优先按内容识别音频格式，无法确定时使用扩展名。
func fileType(f io.ReaderAt, path string) string {
	var head [12]byte
	if _, err := f.ReadAt(head[:], 0); err == nil {
		if string(head[4:8]) == "ftyp" {
			return "m4a"
		}
		if (string(head[:4]) == "RIFF" || string(head[:4]) == "RF64") && string(head[8:12]) == "WAVE" {
			return "wav"
		}
	}
	clear(head[:])
	if _, err := f.ReadAt(head[:4], id3v2Size(f)); err == nil && string(head[:4]) == "fLaC" {
		return "flac"
	}
	if string(head[:4]) == "OggS" {
		return "ogg"
	}
	if head[0] == 0xff && head[1]&0xf6 == 0xf0 {
		return "aac" // ADTS；MP3 的层标志不会为 0
	}
	if _, ok := parseFrameHeader(head[:4]); ok {
		return "mp3"
	}
	switch ext := strings.ToLower(filepath.Ext(path)); ext {
	case ".flac", ".ogg", ".wav", ".m4a", ".aac":
		return ext[1:]
	}
	return "mp3"
}
