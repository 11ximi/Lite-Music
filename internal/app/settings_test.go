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
	want.MaterialOpacity = 0.65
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

// 旧设置文件默认打开着音量均衡，升级后关掉；已标记当前版本的设置保留用户的选择。
func TestSettingsUpgradeTurnsOffNormalize(t *testing.T) {
	old := settings{Normalize: true}
	old.upgrade()
	if old.Normalize || old.Version != settingsVersion || old.WindowMaterial != "glass" || old.MaterialOpacity != materialDefaultOpacity {
		t.Fatalf("old settings upgraded to %+v, want normalize off and glass material", old)
	}
	v1 := settings{Version: 1, WindowMaterial: "opaque", MaterialOpacity: 0.78}
	v1.upgrade()
	if v1.WindowMaterial != "opaque" || v1.MaterialOpacity != 0.78 {
		t.Fatalf("explicit v1 opaque preference was overwritten: %+v", v1)
	}
	unset := settings{Version: 1, MaterialOpacity: 0.78}
	unset.upgrade()
	if unset.WindowMaterial != "glass" || unset.MaterialOpacity != materialDefaultOpacity {
		t.Fatalf("unset v1 material did not adopt glass default: %+v", unset)
	}
	chosen := settings{Normalize: true, Version: settingsVersion}
	chosen.upgrade()
	if !chosen.Normalize {
		t.Fatal("upgrade turned off normalize a user had turned on")
	}
	// 旧版 0..0.5 可见度映射到 0..1：旧默认 0.2 直接达到新默认，上限映射为 1。
	for _, tc := range []struct{ old, want float64 }{
		{0, 0},
		{0.2, wallpaperDefaultOpacity},
		{0.5, wallpaperMaxOpacity},
		{0.25, wallpaperDefaultOpacity + (0.25-0.2)/(0.5-0.2)*(wallpaperMaxOpacity-wallpaperDefaultOpacity)},
	} {
		legacy := settings{Version: 3, WallpaperOpacity: tc.old}
		legacy.upgrade()
		if legacy.WallpaperOpacity != tc.want {
			t.Errorf("old wallpaper visibility %v upgraded to %v, want %v", tc.old, legacy.WallpaperOpacity, tc.want)
		}
	}
}

// 旧版本文件没有壁纸可见度字段时沿用旧默认 0.2，升级后直接达到新默认可见度。
func TestSettingsUpgradeLegacyWallpaperDefault(t *testing.T) {
	path := filepath.Join(t.TempDir(), "settings.json")
	if err := os.WriteFile(path, []byte(`{"version":3,"windowMaterial":"glass","materialOpacity":0.72}`), 0o600); err != nil {
		t.Fatal(err)
	}
	got := loadSettingsAt(path)
	if got.Version != settingsVersion || got.WallpaperOpacity != wallpaperDefaultOpacity {
		t.Fatalf("legacy settings upgraded to %+v, want wallpaper visibility %v", got, wallpaperDefaultOpacity)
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
