package app

import (
	"bytes"
	"encoding/json"
	"errors"
	"os"
	"path/filepath"
	"reflect"
	"runtime"
	"testing"
)

// 保存设置后能从磁盘读回同样的值，并覆盖已有文件。
func TestSettingsSaveRoundTrip(t *testing.T) {
	dir := t.TempDir()
	path := filepath.Join(dir, "settings.json")
	if err := os.WriteFile(path, []byte(`{"volume":0.1}`), 0o600); err != nil {
		t.Fatal(err)
	}
	want := defaultSettings()
	want.path = path
	want.Volume = 0.35
	want.KeepQueue = true
	want.WindowMaterial = "glass"
	want.DisabledSources = []string{"qqmusic"}
	want.Shortcuts = map[string]keyBinding{"play": {Key: "P"}}
	if err := want.save(); err != nil {
		t.Fatal(err)
	}
	b, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	var got settings
	if err := json.Unmarshal(b, &got); err != nil {
		t.Fatal(err)
	}
	got.path = path
	if !reflect.DeepEqual(got, want) {
		t.Fatalf("settings did not round trip: got %+v, want %+v", got, want)
	}
	if runtime.GOOS != "windows" {
		info, err := os.Stat(path)
		if err != nil {
			t.Fatal(err)
		}
		if perm := info.Mode().Perm(); perm != 0o600 {
			t.Fatalf("settings file mode = %o, want 600", perm)
		}
	}
}

// 重命名失败时旧设置保持原样，临时文件也不会留下。
func TestSettingsSaveKeepsOldFileOnRenameFailure(t *testing.T) {
	dir := t.TempDir()
	path := filepath.Join(dir, "settings.json")
	old := []byte(`{"volume":0.1}`)
	if err := os.WriteFile(path, old, 0o600); err != nil {
		t.Fatal(err)
	}
	restore := renameSettings
	renameSettings = func(string, string) error { return errors.New("rename failed") }
	defer func() { renameSettings = restore }()

	s := defaultSettings()
	s.path = path
	s.Volume = 0.9
	if err := s.save(); err == nil {
		t.Fatal("save succeeded despite rename failure")
	}
	b, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	if !bytes.Equal(b, old) {
		t.Fatalf("old settings changed to %q", b)
	}
	entries, err := os.ReadDir(dir)
	if err != nil {
		t.Fatal(err)
	}
	if len(entries) != 1 || entries[0].Name() != "settings.json" {
		t.Fatalf("temporary file left behind: %v", entries)
	}
}
