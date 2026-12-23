package setup

import (
	"bufio"
	"bytes"
	"fmt"
	"os"
	"path/filepath"
	"strings"
)

// ManifestName 是安装器写入安装目录的受管文件清单。
const ManifestName = ".mygo-files"

// ParseManifest 解析清单，拒绝绝对路径与目录穿越。
func ParseManifest(data []byte) ([]string, error) {
	var entries []string
	seen := make(map[string]bool)
	sc := bufio.NewScanner(bytes.NewReader(data))
	for sc.Scan() {
		line := strings.TrimSpace(sc.Text())
		if line == "" {
			continue
		}
		line = strings.ReplaceAll(line, "\\", "/")
		if strings.HasPrefix(line, "/") || strings.Contains(line, ":") {
			return nil, fmt.Errorf("invalid manifest entry %q", line)
		}
		clean := filepath.ToSlash(filepath.Clean(filepath.FromSlash(line)))
		if clean == "." || clean == ".." || strings.HasPrefix(clean, "../") {
			return nil, fmt.Errorf("invalid manifest entry %q", line)
		}
		if seen[clean] {
			continue
		}
		seen[clean] = true
		entries = append(entries, clean)
	}
	if err := sc.Err(); err != nil {
		return nil, err
	}
	return entries, nil
}

// ReadManifest 读取目录中的清单；不存在时返回空列表。
func ReadManifest(dir string) ([]string, error) {
	data, err := os.ReadFile(filepath.Join(dir, ManifestName))
	if os.IsNotExist(err) {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	return ParseManifest(data)
}

// WriteManifest 原子写入清单，避免升级中断留下半截文件。
func WriteManifest(dir string, entries []string) error {
	var b strings.Builder
	seen := make(map[string]bool)
	for _, entry := range entries {
		if entry == "" || seen[entry] {
			continue
		}
		seen[entry] = true
		b.WriteString(entry)
		b.WriteByte('\n')
	}
	return writeFileAtomic(filepath.Join(dir, ManifestName), []byte(b.String()), 0o644)
}

func writeFileAtomic(path string, data []byte, mode os.FileMode) error {
	dir := filepath.Dir(path)
	if err := os.MkdirAll(dir, 0o755); err != nil {
		return err
	}
	f, err := os.CreateTemp(dir, ".lite-install-*")
	if err != nil {
		return err
	}
	tmp := f.Name()
	defer os.Remove(tmp)
	if _, err := f.Write(data); err != nil {
		f.Close()
		return err
	}
	if err := f.Chmod(mode); err != nil {
		f.Close()
		return err
	}
	if err := f.Close(); err != nil {
		return err
	}
	return os.Rename(tmp, path)
}
