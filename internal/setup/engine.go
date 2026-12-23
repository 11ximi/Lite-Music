// Package setup 实现安装与卸载引擎；核心流程不依赖 UI 或 MyGo，便于跨平台测试。
package setup

import (
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"runtime"
	"strconv"
	"strings"
	"time"
)

const (
	AppExeName     = "LiteMusic.exe"
	DisplayName    = "Lite Music"
	Identifier     = "io.lite-music.desktop"
	UninstallKey   = `Software\Microsoft\Windows\CurrentVersion\Uninstall\` + Identifier
	LegacyExeName  = "Lite.exe"
	LegacyUninstID = "app.suyu.lite"
)

// ShortcutKind 标识快捷方式位置。
type ShortcutKind int

const (
	ShortcutDesktop ShortcutKind = iota
	ShortcutStartMenu
)

// RunningProcess 是占用安装目录的进程。
type RunningProcess struct {
	PID  uint32
	Path string
}

// ErrProcessesRunning 表示安装目录中的程序仍在运行；绝不静默强杀用户进程。
type ErrProcessesRunning struct{ Processes []RunningProcess }

func (e *ErrProcessesRunning) Error() string {
	names := make([]string, 0, len(e.Processes))
	for _, p := range e.Processes {
		names = append(names, filepath.Base(p.Path))
	}
	return "running processes: " + strings.Join(names, ", ")
}

// ErrNotInstalled 表示目标目录没有 Lite Music 安装标记。
var ErrNotInstalled = errors.New("no Lite Music installation found in target directory")

// ErrInvalidDir 表示目标目录为空、相对路径或磁盘根目录。
var ErrInvalidDir = errors.New("invalid install directory")

// RegistryInfo 是写入卸载项的元数据。
type RegistryInfo struct {
	Dir     string
	Exe     string
	Version string
	SizeKB  uint64
}

// System 抽象平台相关操作，测试可注入内存实现。
type System interface {
	DefaultInstallDir() string
	ExistingInstallDir() string
	RunningProcesses(paths []string) ([]RunningProcess, error)
	InstallRegistry(info RegistryInfo) error
	RemoveRegistry() error
	ShortcutPath(kind ShortcutKind) (string, error)
	LegacyShortcutPaths() []string
	CreateShortcut(lnk, target, workDir, description string) error
	Launch(exe, dir string, args ...string) error
	CopySelfToTemp(tag string) (string, error)
	StartWorker(exe string, args []string) error
	WaitProcessExit(pid int, timeout time.Duration)
	ScheduleDelete(path string) error
	UserDataDirs() []string
}

// Engine 执行安装、卸载与升级计划。
type Engine struct {
	Sys System
}

// New 创建安装引擎；sys 为 nil 时使用当前平台实现。
func New(sys System) *Engine {
	if sys == nil {
		sys = defaultSystem()
	}
	return &Engine{Sys: sys}
}

// Progress 描述单步进度，Total 为 0 时 Fraction 为 0。
type Progress struct {
	Label    string
	Done     int64
	Total    int64
	Fraction float64
}

// ValidateInstallDir 拒绝空路径、相对路径、磁盘根目录和 UNC 根。
func ValidateInstallDir(dir string) (string, error) {
	dir = strings.TrimSpace(dir)
	if dir == "" || strings.ContainsRune(dir, 0) || !filepath.IsAbs(dir) {
		return "", fmt.Errorf("%w: %q", ErrInvalidDir, dir)
	}
	clean := filepath.Clean(dir)
	vol := filepath.VolumeName(clean)
	rest := strings.TrimPrefix(clean, vol)
	rest = strings.TrimLeft(rest, `\/`)
	if rest == "" || clean == string(filepath.Separator) {
		return "", fmt.Errorf("%w: %q", ErrInvalidDir, dir)
	}
	if runtime.GOOS != "windows" && (clean == "/" || clean == ".") {
		return "", fmt.Errorf("%w: %q", ErrInvalidDir, dir)
	}
	return clean, nil
}

// DefaultDir 返回已有安装位置，否则返回平台默认目录。
func (e *Engine) DefaultDir() string {
	if dir := strings.TrimSpace(e.Sys.ExistingInstallDir()); dir != "" {
		if clean, err := ValidateInstallDir(dir); err == nil {
			return clean
		}
	}
	return e.Sys.DefaultInstallDir()
}

// IsInstalled 判断目录中是否存在清单或可执行文件。
func IsInstalled(dir string) bool {
	if dir == "" {
		return false
	}
	if _, err := os.Stat(filepath.Join(dir, ManifestName)); err == nil {
		return true
	}
	for _, name := range []string{AppExeName, LegacyExeName} {
		if _, err := os.Stat(filepath.Join(dir, name)); err == nil {
			return true
		}
	}
	return false
}

// Install 安装或原地升级应用。非 exe 文件先写入，主 exe 最后原子替换。
func (e *Engine) Install(opts Options, progress func(Progress)) error {
	src, err := filepath.Abs(strings.TrimSpace(opts.Source))
	if err != nil {
		return err
	}
	if info, err := os.Stat(src); err != nil || !info.IsDir() {
		return fmt.Errorf("payload directory not found: %s", src)
	}
	dir, err := ValidateInstallDir(opts.Dir)
	if err != nil {
		return err
	}
	srcExe := filepath.Join(src, AppExeName)
	if info, err := os.Stat(srcExe); err != nil || !info.Mode().IsRegular() {
		return fmt.Errorf("payload is missing %s", AppExeName)
	}
	manifest, err := ReadManifest(src)
	if err != nil {
		return fmt.Errorf("invalid %s: %w", ManifestName, err)
	}
	if len(manifest) == 0 {
		manifest = []string{AppExeName, "licenses"}
	}
	entries := make([]string, 0, len(manifest)+2)
	hasExe, hasReadme := false, false
	for _, entry := range manifest {
		if strings.EqualFold(entry, AppExeName) {
			hasExe = true
			entries = append(entries, entry)
		} else if entry != ManifestName {
			entries = append(entries, entry)
		}
		if strings.EqualFold(entry, "README.md") {
			hasReadme = true
		}
	}
	if !hasExe {
		entries = append(entries, AppExeName)
	}
	if !hasReadme {
		if info, err := os.Stat(filepath.Join(src, "README.md")); err == nil && info.Mode().IsRegular() {
			entries = append(entries, "README.md")
		}
	}

	procs, err := e.Sys.RunningProcesses([]string{filepath.Join(dir, AppExeName), filepath.Join(dir, LegacyExeName)})
	if err != nil {
		return err
	}
	if len(procs) > 0 {
		return &ErrProcessesRunning{Processes: procs}
	}

	oldEntries, _ := ReadManifest(dir)
	newSet := make(map[string]bool, len(entries))
	for _, entry := range entries {
		newSet[entry] = true
	}
	// 升级时删除旧清单中已不再提供的文件与历史旧卸载器，保留新版本文件。
	for _, old := range oldEntries {
		if !newSet[old] {
			_ = removePath(dir, old)
		}
	}
	for _, legacy := range []string{LegacyExeName, "Uninstall.exe"} {
		if !newSet[legacy] {
			_ = removePath(dir, legacy)
		}
	}

	if err := os.MkdirAll(dir, 0o755); err != nil {
		return err
	}
	total := int64(0)
	for _, entry := range entries {
		total += treeSize(filepath.Join(src, filepath.FromSlash(entry)))
	}
	if total <= 0 {
		total = 1
	}
	report := func(label string, done, total int64) {
		if progress == nil {
			return
		}
		frac := float64(0)
		if total > 0 {
			frac = float64(done) / float64(total)
		}
		progress(Progress{Label: label, Done: done, Total: total, Fraction: frac})
	}
	progressAt := int64(0)
	for _, entry := range entries {
		if strings.EqualFold(entry, AppExeName) {
			continue
		}
		srcPath := filepath.Join(src, filepath.FromSlash(entry))
		if _, err := os.Stat(srcPath); os.IsNotExist(err) {
			continue
		}
		if err := copyEntry(srcPath, dir, func(label string, n int64) {
			progressAt += n
			report(label, progressAt, total)
		}); err != nil {
			return err
		}
	}
	// 主程序最后原子替换，避免中途失败留下半写入的 exe。
	if err := copyFileAtomic(srcExe, filepath.Join(dir, AppExeName), 0o755, func(n int64) {
		progressAt += n
		report(AppExeName, progressAt, total)
	}); err != nil {
		return err
	}
	tracked := append([]string{}, entries...)
	tracked = append(tracked, ManifestName)
	if err := WriteManifest(dir, tracked); err != nil {
		return err
	}

	info := RegistryInfo{Dir: dir, Exe: filepath.Join(dir, AppExeName), Version: appVersion, SizeKB: uint64(treeSize(dir) / 1024)}
	if err := e.Sys.InstallRegistry(info); err != nil {
		return err
	}
	// 历史安装目录中的旧卸载程序不应在新版本中留下。
	for _, legacy := range []string{LegacyExeName, "Uninstall.exe"} {
		if !newSet[legacy] {
			_ = removePath(dir, legacy)
		}
	}
	if opts.Desktop {
		if err := e.createShortcut(ShortcutDesktop, dir); err != nil {
			return err
		}
	}
	if opts.StartMenu {
		if err := e.createShortcut(ShortcutStartMenu, dir); err != nil {
			return err
		}
	}
	report("done", total, total)
	return nil
}

// appVersion 由 app 入口在启动安装流程前注入；空值回退为 0.0.0。
var appVersion = "0.0.0"

// SetVersion 设置写入注册表的版本号。
func SetVersion(v string) {
	if strings.TrimSpace(v) != "" {
		appVersion = strings.TrimSpace(v)
	}
}

func (e *Engine) createShortcut(kind ShortcutKind, dir string) error {
	lnk, err := e.Sys.ShortcutPath(kind)
	if err != nil {
		return err
	}
	if err := os.MkdirAll(filepath.Dir(lnk), 0o755); err != nil {
		return err
	}
	return e.Sys.CreateShortcut(lnk, filepath.Join(dir, AppExeName), dir, DisplayName)
}

// Uninstall 删除受管文件、快捷方式、注册表项，并按选项删除用户配置与缓存。
func (e *Engine) Uninstall(opts Options, progress func(Progress)) error {
	dir, err := ValidateInstallDir(opts.Dir)
	if err != nil {
		return err
	}
	if !IsInstalled(dir) {
		return fmt.Errorf("%w: %s", ErrNotInstalled, dir)
	}
	manifest, _ := ReadManifest(dir)
	known := []string{ManifestName, "README.md", AppExeName, LegacyExeName, "Uninstall.exe", "licenses"}
	entries := make([]string, 0, len(manifest)+len(known))
	seen := make(map[string]bool)
	add := func(entry string) {
		if entry != "" && !seen[entry] {
			seen[entry] = true
			entries = append(entries, entry)
		}
	}
	for _, k := range known {
		add(k)
	}
	for _, m := range manifest {
		add(m)
	}
	var firstErr error
	for i, entry := range entries {
		if progress != nil {
			progress(Progress{Label: entry, Done: int64(i), Total: int64(len(entries)), Fraction: float64(i) / float64(len(entries))})
		}
		if err := removePathRetry(dir, entry, 40, 50*time.Millisecond); err != nil && firstErr == nil && !os.IsNotExist(err) {
			firstErr = err
		}
	}
	removeEmptyTree(dir)

	// 快捷方式与注册表总是清理，即使某个受管文件被外部程序占用。
	e.removeShortcuts()
	if err := e.Sys.RemoveRegistry(); err != nil && firstErr == nil {
		firstErr = err
	}
	if opts.RemoveUserData {
		for _, d := range e.Sys.UserDataDirs() {
			clean, err := ValidateInstallDir(d)
			if err != nil || strings.EqualFold(clean, dir) {
				continue
			}
			if err := os.RemoveAll(clean); err != nil && firstErr == nil {
				firstErr = err
			}
		}
	}
	if progress != nil {
		progress(Progress{Label: "done", Done: int64(len(entries)), Total: int64(len(entries)), Fraction: 1})
	}
	return firstErr
}

func (e *Engine) removeShortcuts() {
	for _, kind := range []ShortcutKind{ShortcutDesktop, ShortcutStartMenu} {
		if lnk, err := e.Sys.ShortcutPath(kind); err == nil {
			_ = os.Remove(lnk)
		}
	}
	for _, lnk := range e.Sys.LegacyShortcutPaths() {
		_ = os.Remove(lnk)
	}
}

// executablePath 可在测试中替换，验证正在运行的安装目录内 exe 的快速卸载路径。
var executablePath = os.Executable

// withinDir 报告 exe 是否位于安装目录内；Windows 路径不区分大小写。
func withinDir(dir, exe string) bool {
	dir, exe = filepath.Clean(dir), filepath.Clean(exe)
	if runtime.GOOS == "windows" {
		dir, exe = strings.ToLower(dir), strings.ToLower(exe)
	}
	rel, err := filepath.Rel(dir, exe)
	if err != nil || rel == "." || rel == ".." || filepath.IsAbs(rel) {
		return false
	}
	return !strings.HasPrefix(rel, ".."+string(filepath.Separator))
}

// moveRunningSelf 把正在运行的 exe 移到同卷临时位置；Windows 允许重命名
// 运行中的映像，因此通常无需复制 20+ MB 的程序本体。先尝试系统临时目录，
// 跨卷时退到安装目录的父目录（用户安装位置通常可写），都失败则交给
// --uninstall-worker 回退路径。
func moveRunningSelf(self, dir string) (string, error) {
	dirs := []string{os.TempDir(), filepath.Dir(filepath.Clean(dir))}
	var lastErr error
	for _, tempDir := range dirs {
		f, err := os.CreateTemp(tempDir, "LiteMusic-uninstall-*.exe")
		if err != nil {
			lastErr = err
			continue
		}
		tmp := f.Name()
		f.Close()
		if err := os.Remove(tmp); err != nil {
			lastErr = err
			continue
		}
		if err := os.Rename(self, tmp); err != nil {
			_ = os.Remove(tmp)
			lastErr = err
			continue
		}
		return tmp, nil
	}
	if lastErr == nil {
		lastErr = errors.New("no temp directory available")
	}
	return "", lastErr
}

// HandOffUninstall 解除正在运行的 exe 文件锁并完成卸载。安装目录内的 exe
// 先尝试把自身移到 %TEMP%（不复制文件本体）后直接清理；跨卷或移动失败时
// 回退到复制自身并拉起 --uninstall-worker 的兼容路径。绝不强杀用户进程。
func (e *Engine) HandOffUninstall(opts Options) error {
	dir, err := ValidateInstallDir(opts.Dir)
	if err != nil {
		return err
	}
	if !IsInstalled(dir) {
		return fmt.Errorf("%w: %s", ErrNotInstalled, dir)
	}
	self := uint32(os.Getpid())
	procs, err := e.Sys.RunningProcesses([]string{filepath.Join(dir, AppExeName), filepath.Join(dir, LegacyExeName)})
	if err != nil {
		return err
	}
	var others []RunningProcess
	for _, p := range procs {
		if p.PID != self {
			others = append(others, p)
		}
	}
	if len(others) > 0 {
		return &ErrProcessesRunning{Processes: others}
	}
	if exe, err := executablePath(); err == nil && withinDir(dir, exe) {
		if tmp, err := moveRunningSelf(exe, dir); err == nil {
			// 卸载期间不占用安装目录作为工作目录，确保目录本身能被删除。
			_ = os.Chdir(os.TempDir())
			err := e.Uninstall(opts, nil)
			if err != nil {
				if restoreErr := os.Rename(tmp, exe); restoreErr != nil {
					_ = e.Sys.ScheduleDelete(tmp)
				}
				return err
			}
			return e.Sys.ScheduleDelete(tmp)
		}
	}
	worker, err := e.Sys.CopySelfToTemp("uninstall")
	if err != nil {
		return err
	}
	args := []string{"--uninstall-worker", "--dir", dir, "--wait-pid", strconv.Itoa(os.Getpid())}
	if opts.Silent {
		args = append(args, "--silent")
	}
	if opts.RemoveUserData {
		args = append(args, "--remove-user-data")
	}
	if err := e.Sys.StartWorker(worker, args); err != nil {
		_ = os.Remove(worker)
		return err
	}
	return nil
}

// RunWorker 执行后台卸载清理并安排删除临时副本。
func RunWorker(opts Options) error {
	eng := New(nil)
	if opts.WaitPID > 0 {
		eng.Sys.WaitProcessExit(opts.WaitPID, 15*time.Second)
	}
	err := eng.Uninstall(opts, nil)
	if self, exeErr := os.Executable(); exeErr == nil {
		_ = eng.Sys.ScheduleDelete(self)
	}
	return err
}

func copyEntry(src, dstDir string, onBytes func(string, int64)) error {
	info, err := os.Stat(src)
	if err != nil {
		return err
	}
	rel := filepath.Base(src)
	if info.IsDir() {
		return filepath.WalkDir(src, func(path string, entry os.DirEntry, walkErr error) error {
			if walkErr != nil {
				return walkErr
			}
			sub, err := filepath.Rel(src, path)
			if err != nil {
				return err
			}
			target := filepath.Join(dstDir, rel, sub)
			if entry.IsDir() {
				return os.MkdirAll(target, 0o755)
			}
			info, err := entry.Info()
			if err != nil {
				return err
			}
			if !info.Mode().IsRegular() {
				return fmt.Errorf("unsupported file type: %s", path)
			}
			return copyFileAtomic(path, target, info.Mode().Perm(), func(n int64) {
				onBytes(filepath.Base(path), n)
			})
		})
	}
	if !info.Mode().IsRegular() {
		return fmt.Errorf("unsupported file type: %s", src)
	}
	return copyFileAtomic(src, filepath.Join(dstDir, rel), info.Mode().Perm(), func(n int64) {
		onBytes(filepath.Base(src), n)
	})
}

func copyFileAtomic(src, dst string, mode os.FileMode, onBytes func(int64)) (err error) {
	in, err := os.Open(src)
	if err != nil {
		return err
	}
	defer in.Close()
	if err := os.MkdirAll(filepath.Dir(dst), 0o755); err != nil {
		return err
	}
	tmp, err := os.CreateTemp(filepath.Dir(dst), ".lite-copy-*")
	if err != nil {
		return err
	}
	tmpName := tmp.Name()
	defer func() {
		if err != nil {
			_ = os.Remove(tmpName)
		}
	}()
	buf := make([]byte, 256*1024)
	var written int64
	for {
		n, readErr := in.Read(buf)
		if n > 0 {
			if _, werr := tmp.Write(buf[:n]); werr != nil {
				tmp.Close()
				return werr
			}
			written += int64(n)
			if onBytes != nil {
				onBytes(int64(n))
			}
		}
		if readErr == io.EOF {
			break
		}
		if readErr != nil {
			tmp.Close()
			return readErr
		}
	}
	if err = tmp.Chmod(mode); err != nil {
		tmp.Close()
		return err
	}
	if err = tmp.Close(); err != nil {
		return err
	}
	err = os.Rename(tmpName, dst)
	return err
}

func treeSize(path string) int64 {
	info, err := os.Stat(path)
	if err != nil {
		return 0
	}
	if !info.IsDir() {
		if info.Mode().IsRegular() {
			return info.Size()
		}
		return 0
	}
	var total int64
	_ = filepath.WalkDir(path, func(p string, d os.DirEntry, err error) error {
		if err != nil || d.IsDir() {
			return nil
		}
		if info, err := d.Info(); err == nil && info.Mode().IsRegular() {
			total += info.Size()
		}
		return nil
	})
	return total
}

func safeJoin(dir, entry string) (string, error) {
	entry = strings.ReplaceAll(entry, "\\", "/")
	clean := filepath.Clean(filepath.FromSlash(entry))
	if clean == "." || clean == ".." || filepath.IsAbs(clean) || strings.HasPrefix(clean, ".."+string(filepath.Separator)) {
		return "", fmt.Errorf("invalid entry %q", entry)
	}
	joined := filepath.Join(dir, clean)
	rel, err := filepath.Rel(dir, joined)
	if err != nil || rel == ".." || strings.HasPrefix(rel, ".."+string(filepath.Separator)) {
		return "", fmt.Errorf("entry escapes install directory: %q", entry)
	}
	return joined, nil
}

func removePath(dir, entry string) error {
	path, err := safeJoin(dir, entry)
	if err != nil {
		return err
	}
	return os.RemoveAll(path)
}

func removePathRetry(dir, entry string, attempts int, delay time.Duration) error {
	var err error
	for i := 0; i < attempts; i++ {
		err = removePath(dir, entry)
		if err == nil || os.IsNotExist(err) {
			return nil
		}
		if i+1 < attempts {
			time.Sleep(delay)
		}
	}
	return err
}

func removeEmptyTree(dir string) {
	var dirs []string
	_ = filepath.WalkDir(dir, func(path string, d os.DirEntry, err error) error {
		if err == nil && d.IsDir() {
			dirs = append(dirs, path)
		}
		return nil
	})
	for i := len(dirs) - 1; i >= 0; i-- {
		_ = os.Remove(dirs[i])
	}
}
