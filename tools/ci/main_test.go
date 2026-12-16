package main

import (
	"archive/zip"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"
)

func TestMetadataAndReleaseNotes(t *testing.T) {
	root := t.TempDir()
	write := func(rel, content string) {
		t.Helper()
		p := filepath.Join(root, rel)
		if err := os.MkdirAll(filepath.Dir(p), 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(p, []byte(content), 0o644); err != nil {
			t.Fatal(err)
		}
	}

	write("mygo.json", `{"name":"Lite","slug":"lite-music","version":"0.4.0-rc.1","out":"dist"}`)
	write("CHANGELOG.md", "# Changelog\n\n## [0.4.0-rc.1] - 2026-12-20\n\n### Added\n\n- MyGo 1.0 engine.\n\n## [0.3.1] - 2026-12-13\n\n- Old note.\n")

	cfg, err := metadata(root, func(k string) string {
		switch k {
		case "GITHUB_REF_TYPE":
			return "tag"
		case "GITHUB_REF_NAME":
			return "v0.4.0-rc.1"
		default:
			return ""
		}
	})
	if err != nil {
		t.Fatalf("metadata failed: %v", err)
	}
	if cfg.Version != "0.4.0-rc.1" {
		t.Fatalf("got version %q, want 0.4.0-rc.1", cfg.Version)
	}

	notes, err := releaseNotes(filepath.Join(root, "CHANGELOG.md"), "0.4.0-rc.1")
	if err != nil {
		t.Fatalf("releaseNotes failed: %v", err)
	}
	if !strings.Contains(notes, "MyGo 1.0 engine.") || strings.Contains(notes, "Old note.") {
		t.Fatalf("unexpected notes:\n%s", notes)
	}

	if _, err := metadata(root, func(k string) string {
		switch k {
		case "GITHUB_REF_TYPE":
			return "tag"
		case "GITHUB_REF_NAME":
			return "v0.4.0"
		default:
			return ""
		}
	}); err == nil {
		t.Fatal("expected tag mismatch error")
	}
}

func TestCollectWindowsAndChecksums(t *testing.T) {
	root := t.TempDir()
	c := config{Name: "Lite", Slug: "lite-music", Version: "0.4.0", Out: "dist"}
	buildDir := filepath.Join(root, "dist", "windows-amd64")
	if err := os.MkdirAll(buildDir, 0o755); err != nil {
		t.Fatal(err)
	}

	writeFile := func(name, content string) {
		t.Helper()
		if err := os.WriteFile(filepath.Join(buildDir, name), []byte(content), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	writeFile("Lite.exe", "binary")
	writeFile("LICENSE", "agpl")
	writeFile("lite-music-setup-0.4.0-amd64.exe", "installer")
	writeFile("update-windows-amd64.json", `{"version":"0.4.0"}`)
	writeFile("lite-music-0.4.0-windows-amd64.tar.gz", "archive")

	names, err := collect(root, c, "windows/amd64")
	if err != nil {
		t.Fatalf("collect failed: %v", err)
	}
	want := []string{
		"lite-music-0.4.0-windows-amd64.tar.gz",
		"lite-music-0.4.0-windows-amd64.zip",
		"lite-music-setup-0.4.0-amd64.exe",
		"update-windows-amd64.json",
	}
	if !slices.Equal(names, want) {
		t.Fatalf("got names %v, want %v", names, want)
	}

	zr, err := zip.OpenReader(filepath.Join(root, "dist", "release", "lite-music-0.4.0-windows-amd64.zip"))
	if err != nil {
		t.Fatalf("open portable zip: %v", err)
	}
	defer zr.Close()
	var zipFiles []string
	for _, f := range zr.File {
		zipFiles = append(zipFiles, f.Name)
	}
	slices.Sort(zipFiles)
	if !slices.Equal(zipFiles, []string{"LICENSE", "Lite.exe"}) {
		t.Fatalf("unexpected portable zip contents: %v", zipFiles)
	}

	sums, err := os.ReadFile(filepath.Join(root, "dist", "release", "SHA256SUMS-windows-amd64.txt"))
	if err != nil {
		t.Fatalf("read checksums: %v", err)
	}
	if strings.Contains(string(sums), "\r") {
		t.Fatal("checksums file must use LF endings")
	}
	if got := len(strings.Split(strings.TrimSpace(string(sums)), "\n")); got != len(want) {
		t.Fatalf("got %d checksum lines, want %d", got, len(want))
	}
}

func TestCollectLinuxPrereleaseDebVersion(t *testing.T) {
	root := t.TempDir()
	c := config{Name: "Lite", Slug: "lite-music", Version: "0.4.0-rc.1", Out: "dist"}
	buildDir := filepath.Join(root, "dist", "linux-amd64")
	if err := os.MkdirAll(buildDir, 0o755); err != nil {
		t.Fatal(err)
	}
	for _, name := range []string{
		"lite-music_0.4.0~rc.1_amd64.deb",
		"lite-music-0.4.0-rc.1-linux-amd64.tar.gz",
	} {
		if err := os.WriteFile(filepath.Join(buildDir, name), []byte("pkg"), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	names, err := collect(root, c, "linux/amd64")
	if err != nil {
		t.Fatalf("collect linux failed: %v", err)
	}
	if len(names) != 2 {
		t.Fatalf("got %v, want 2 packages", names)
	}
}

func TestCheckBackendRejectsUnsupported(t *testing.T) {
	if err := checkBackend([]string{mygoPkg + "/internal/unsupported"}, "windows/386"); err == nil {
		t.Fatal("expected unsupported backend error")
	}
	if err := checkBackend([]string{"fmt"}, "windows/amd64"); err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
}
