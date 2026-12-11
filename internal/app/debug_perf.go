package app

import (
	"encoding/json"
	"io"
	"net/http"
	"os"
	"path/filepath"
	"runtime"
	"runtime/pprof"
	"strconv"
	"sync"
	"time"

	"github.com/egoist/mygo"

	"github.com/YisuCoder/Lite-Music/internal/player"
)

// performanceTransport 只记录主机、接口路径及耗时，不写查询参数、请求头或响应内容。
type performanceTransport struct {
	http.RoundTripper
	mu   sync.Mutex
	file *os.File
}

type performanceBody struct {
	io.ReadCloser
	finish func(int64)
	n      int64
	once   sync.Once
}

func (b *performanceBody) Read(p []byte) (int, error) {
	n, err := b.ReadCloser.Read(p)
	b.n += int64(n)
	if err != nil {
		b.once.Do(func() { b.finish(b.n) })
	}
	return n, err
}

func (b *performanceBody) Close() error {
	err := b.ReadCloser.Close()
	b.once.Do(func() { b.finish(b.n) })
	return err
}

func (t *performanceTransport) RoundTrip(req *http.Request) (*http.Response, error) {
	start := time.Now()
	res, err := t.RoundTripper.RoundTrip(req)
	status := 0
	if res != nil {
		status = res.StatusCode
	}
	write := func(n int64) {
		t.mu.Lock()
		defer t.mu.Unlock()
		json.NewEncoder(t.file).Encode(map[string]any{
			"host": req.URL.Hostname(), "path": req.URL.Path, "status": status,
			"milliseconds": time.Since(start).Milliseconds(), "startedUnixMilli": start.UnixMilli(), "bytes": n, "failed": err != nil,
		})
	}
	if err != nil {
		write(0)
	} else {
		res.Body = &performanceBody{ReadCloser: res.Body, finish: write}
	}
	return res, err
}

// perfPeak 记录诊断期间的堆峰值，不影响普通启动。
type perfPeak struct {
	mu        sync.Mutex
	heap, sys uint64
}

func (p *perfPeak) observe(heap, sys uint64) {
	p.mu.Lock()
	p.heap, p.sys = max(p.heap, heap), max(p.sys, sys)
	p.mu.Unlock()
}

func (p *perfPeak) max() (heap, sys uint64) {
	p.mu.Lock()
	defer p.mu.Unlock()
	return p.heap, p.sys
}

var performanceEventSink chan map[string]any

// audioEventSink 收集播放链路诊断；只在 MM_PERF_DIR 开启时存在。
var audioEventSink chan map[string]any

// recordAudioEvent 把解码等待与输出停顿写入 audio.jsonl，不阻塞播放线程。
func recordAudioEvent(event string, fields map[string]any) {
	if audioEventSink == nil {
		return
	}
	e := map[string]any{"kind": event, "unixMilli": time.Now().UnixMilli()}
	for k, v := range fields {
		e[k] = v
	}
	select {
	case audioEventSink <- e:
	default:
	}
}

func audioLogging() bool { return audioEventSink != nil }

// recordPageLoad 记录请求到主线程发布的时间；日志在后台写入，不阻塞页面响应。
func recordPageLoad(kind, source, id, phase string, started time.Time) {
	if performanceEventSink == nil {
		return
	}
	select {
	case performanceEventSink <- map[string]any{"kind": kind, "source": source, "id": id, "phase": phase, "unixMilli": time.Now().UnixMilli(), "milliseconds": time.Since(started).Milliseconds()}:
	default:
	}
}

func init() {
	if dir := os.Getenv("MM_PERF_DIR"); dir != "" {
		if os.MkdirAll(dir, 0o755) != nil {
			return
		}
		if f, err := os.OpenFile(filepath.Join(dir, "pages.jsonl"), os.O_CREATE|os.O_APPEND|os.O_WRONLY, 0o600); err == nil {
			performanceEventSink = make(chan map[string]any, 256)
			go func() {
				encoder := json.NewEncoder(f)
				for event := range performanceEventSink {
					encoder.Encode(event)
				}
			}()
		}
		if f, err := os.OpenFile(filepath.Join(dir, "network.jsonl"), os.O_CREATE|os.O_APPEND|os.O_WRONLY, 0o600); err == nil {
			http.DefaultTransport = &performanceTransport{RoundTripper: http.DefaultTransport, file: f}
		}
		if f, err := os.OpenFile(filepath.Join(dir, "audio.jsonl"), os.O_CREATE|os.O_APPEND|os.O_WRONLY, 0o600); err == nil {
			audioEventSink = make(chan map[string]any, 64)
			player.Log = recordAudioEvent
			go func() {
				encoder := json.NewEncoder(f)
				for event := range audioEventSink {
					encoder.Encode(event)
				}
			}()
		}
	}
}

// recordPerformance 仅在显式设置 MM_PERF_DIR 时记录真实窗口的内存，不触发垃圾回收或清缓存。
func (a *app) recordPerformance() {
	dir := os.Getenv("MM_PERF_DIR")
	if dir == "" {
		return
	}
	if err := os.MkdirAll(dir, 0o755); err != nil {
		return
	}
	started := time.Now()
	// 固定秒数采样会漏掉翻页时的瞬时峰值，另按短间隔跟踪堆峰值，只用于诊断。
	peak := &perfPeak{}
	go func() {
		t := time.NewTicker(2 * time.Second)
		defer t.Stop()
		for range t.C {
			var m runtime.MemStats
			runtime.ReadMemStats(&m)
			peak.observe(m.HeapAlloc, m.Sys)
		}
	}()
	if os.Getenv("MM_PERF_BROWSE") == "1" {
		// 只驱动导航，不改账号、播放队列或持久设置。依次打开不同榜单，
		// 覆盖用户连开多个榜单的路径，而不是反复进同一个。
		next := 0
		for _, seconds := range []int{20, 35, 50, 65, 80, 95, 110, 125} {
			time.AfterFunc(time.Duration(seconds)*time.Second, func() {
				mygo.RunOnMain(func() {
					if seconds == 20 || seconds == 65 || seconds == 110 {
						a.open(route{page: pageBrowse, id: "charts"})
					} else if seconds == 50 || seconds == 95 || seconds == 125 {
						a.open(route{page: pageHome})
					} else if b := a.browses["charts"]; b != nil && b.page != nil {
						var lists []string
						for _, section := range b.page.Sections {
							for _, pl := range section.Playlists {
								lists = append(lists, pl.ID)
							}
						}
						if len(lists) > 0 {
							a.open(route{page: pagePlaylist, id: lists[next%len(lists)]})
							next++
						}
					}
					a.redraw()
				})
			})
		}
	}
	for _, seconds := range []int{2, 15, 30, 45, 60, 90, 120, 150, 180} {
		time.AfterFunc(time.Duration(seconds)*time.Second, func() {
			mygo.RunOnMain(func() {
				var mem runtime.MemStats
				runtime.ReadMemStats(&mem)
				snapshot := map[string]any{
					"elapsedSeconds": time.Since(started).Seconds(),
					"heapAlloc":      mem.HeapAlloc, "heapInuse": mem.HeapInuse,
					"heapIdle": mem.HeapIdle, "heapReleased": mem.HeapReleased,
					"sys": mem.Sys, "numGC": mem.NumGC, "goroutines": runtime.NumGoroutine(),
					"artBytes": a.art.size, "artEntries": len(a.art.art), "artLoads": len(a.art.loads),
				}
				if hi, hs := peak.max(); hi > 0 {
					snapshot["peakHeapAlloc"], snapshot["peakSys"] = hi, hs
				}
				data, _ := json.MarshalIndent(snapshot, "", "  ")
				prefix := filepath.Join(dir, strconv.Itoa(seconds))
				os.WriteFile(prefix+".json", data, 0o644)
				if f, err := os.Create(prefix + ".heap"); err == nil {
					pprof.WriteHeapProfile(f)
					f.Close()
				}
			})
			if os.Getenv("MM_PERF_SHOTS") == "1" {
				if png, err := a.win.CapturePage(); err == nil {
					os.WriteFile(filepath.Join(dir, strconv.Itoa(seconds)+".png"), png, 0o644)
				}
			}
		})
	}
}
