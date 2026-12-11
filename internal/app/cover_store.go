package app

import (
	"bytes"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"image"
	"io"
	"os"
	"path/filepath"
	"slices"
	"sync"
	"time"

	"github.com/YisuCoder/Lite-Music/internal/music"
)

// coverFileLimit 与 music.Fetch 的读取上限一致，达到上限的远程响应可能被截断，不落盘。
const coverFileLimit int64 = 64 << 20

// coverDiskMu 只保护磁盘操作，让同一进程内共享目录的实例也能安全淘汰；网络请求不持有此锁。
var coverDiskMu sync.Mutex

// coverStore 保存原始封面数据；容量由调用者指定，不改变内存封面缓存。
type coverStore struct {
	dir   string
	limit int64
	now   func() time.Time
	mu    sync.Mutex
	loads map[string]*coverFetch
	init  sync.Once
}

type coverFetch struct {
	done chan struct{}
	data []byte
	err  error
}

func newCoverStore(dir string, limit int64) *coverStore {
	c := &coverStore{dir: dir, limit: max(limit, 0), now: time.Now, loads: make(map[string]*coverFetch)}
	return c
}

// fetch 每次直读本地封面，远程封面优先读磁盘，同 URL 的并发下载共享一次结果。
func (c *coverStore) fetch(url string) ([]byte, error) {
	if path, ok := music.PathOf(url); ok {
		return readCoverFile(path, coverFileLimit)
	}
	c.mu.Lock()
	if load := c.loads[url]; load != nil {
		c.mu.Unlock()
		<-load.done
		return load.data, load.err
	}
	load := &coverFetch{done: make(chan struct{})}
	c.loads[url] = load
	c.mu.Unlock()

	load.data, load.err = c.remote(url)
	c.mu.Lock()
	delete(c.loads, url)
	close(load.done)
	c.mu.Unlock()
	return load.data, load.err
}

func (c *coverStore) remote(url string) ([]byte, error) {
	// 第一次取图的工作线程做目录维护，构造缓存不阻塞窗口首帧。
	c.init.Do(func() {
		if c.dir != "" {
			coverDiskMu.Lock()
			c.prune()
			coverDiskMu.Unlock()
		}
	})
	sum := sha256.Sum256([]byte(url))
	path := filepath.Join(c.dir, hex.EncodeToString(sum[:])+".cover")
	if c.dir != "" && c.limit > 0 {
		coverDiskMu.Lock()
		data, err := readCoverFile(path, min(c.limit, coverFileLimit))
		if err == nil && validStoredCover(data) {
			now := c.now()
			_ = os.Chtimes(path, now, now)
			coverDiskMu.Unlock()
			return data, nil
		}
		// 无效或过大的文件必须移除，否则后续请求会持续读到坏封面。
		_ = os.Remove(path)
		coverDiskMu.Unlock()
	}
	data, err := music.Fetch(url)
	if err != nil {
		return nil, err
	}
	if c.dir != "" && c.limit > 0 && int64(len(data)) <= c.limit && int64(len(data)) < coverFileLimit && validStoredCover(data) {
		coverDiskMu.Lock()
		c.keep(path, data)
		coverDiskMu.Unlock()
	}
	return data, nil
}

// invalidate 丢弃能读取图像头、但实际像素已损坏的缓存，让解码器可以重新取图。
func (c *coverStore) invalidate(url string) bool {
	if c.dir == "" {
		return false
	}
	sum := sha256.Sum256([]byte(url))
	path := filepath.Join(c.dir, hex.EncodeToString(sum[:])+".cover")
	coverDiskMu.Lock()
	defer coverDiskMu.Unlock()
	return os.Remove(path) == nil
}

func validStoredCover(data []byte) bool {
	if len(data) == 0 {
		return false
	}
	cfg, _, err := image.DecodeConfig(bytes.NewReader(stillCover(data)))
	return err == nil && cfg.Width > 0 && cfg.Height > 0
}

// readCoverFile 检查文件大小，并限制实际读取，防止检查后文件增长导致无界分配。
func readCoverFile(path string, limit int64) ([]byte, error) {
	f, err := os.Open(path)
	if err != nil {
		return nil, err
	}
	defer f.Close()
	info, err := f.Stat()
	if err != nil {
		return nil, err
	}
	if !info.Mode().IsRegular() || info.Size() <= 0 || info.Size() > limit {
		return nil, errors.New("cover file is empty, oversized or not regular")
	}
	data, err := io.ReadAll(io.LimitReader(f, limit+1))
	if err == nil && int64(len(data)) > limit {
		err = errors.New("cover file exceeds read limit")
	}
	if err != nil {
		return nil, err
	}
	return data, nil
}

// keep 在同目录写临时文件再替换，任何写入失败都不影响网络结果。
func (c *coverStore) keep(path string, data []byte) {
	if os.MkdirAll(c.dir, 0o700) != nil {
		return
	}
	f, err := os.CreateTemp(c.dir, ".cover-*")
	if err != nil {
		return
	}
	defer os.Remove(f.Name())
	_, err = f.Write(data)
	closeErr := f.Close()
	if err != nil || closeErr != nil {
		return
	}
	if os.Rename(f.Name(), path) != nil {
		return
	}
	now := c.now()
	_ = os.Chtimes(path, now, now)
	c.prune()
}

// prune 仅统计本缓存的正式文件，按磁盘 mtime 删除最久未使用的项。
func (c *coverStore) prune() {
	type entry struct {
		path string
		size int64
		used time.Time
	}
	entries, err := os.ReadDir(c.dir)
	if err != nil {
		return
	}
	var files []entry
	var total int64
	for _, e := range entries {
		name := e.Name()
		if len(name) != sha256.Size*2+len(".cover") || filepath.Ext(name) != ".cover" {
			continue
		}
		if _, err := hex.DecodeString(name[:sha256.Size*2]); err != nil {
			continue
		}
		info, err := e.Info()
		if err != nil || !info.Mode().IsRegular() {
			continue
		}
		files = append(files, entry{filepath.Join(c.dir, name), info.Size(), info.ModTime()})
		total += info.Size()
	}
	if total <= c.limit {
		return
	}
	slices.SortFunc(files, func(a, b entry) int {
		if cmp := a.used.Compare(b.used); cmp != 0 {
			return cmp
		}
		return bytes.Compare([]byte(a.path), []byte(b.path))
	})
	for _, f := range files {
		if total <= c.limit {
			break
		}
		if os.Remove(f.path) == nil {
			total -= f.size
		}
	}
}
