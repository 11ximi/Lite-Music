package main

import (
	"context"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestWindowsInstallerScriptIsThinShell(t *testing.T) {
	c := config{Name: "LiteMusic", Slug: "lite-music", Identifier: "io.lite-music.desktop", Version: "0.5.1"}
	c.Windows.DisplayName = "Lite Music"
	c.Windows.InstallDirName = "LiteMusic"
	entries := []installerEntry{
		{Path: `C:\stage\licenses`, Dir: true},
		{Path: `C:\stage\LiteMusic.exe`},
	}
	script := windowsInstallerScript(c, `D:\out\lite-music-setup-0.5.1-amd64.exe`, entries)
	for _, want := range []string{
		"SilentInstall silent",
		"SetCompressor /SOLID lzma",
		"SetCompressorDictSize 8",
		"ManifestDPIAware true",
		"RequestExecutionLevel user",
		`Name "Lite Music"`,
		`InstallDir "$LOCALAPPDATA\Programs\LiteMusic"`,
		`InstallDirRegKey HKCU "Software\Microsoft\Windows\CurrentVersion\Uninstall\io.lite-music.desktop" "InstallLocation"`,
		`File /r "C:\stage\licenses"`,
		`File "C:\stage\LiteMusic.exe"`,
		`ExecWait '"$PLUGINSDIR\payload\LiteMusic.exe" --setup --source "$PLUGINSDIR\payload" --dir "$INSTDIR" $PayloadArgs'`,
		`StrCpy $PayloadArgs "--silent"`,
		`StrCmp $2 "/S"`,
		`SetErrorLevel $ExitCode`,
	} {
		if !strings.Contains(script, want) {
			t.Errorf("script missing %q\n%s", want, script)
		}
	}
	for _, banned := range []string{"MUI2", "nsExec", "tasklist", "SHChangeNotify", "WriteUninstaller", "Uninstall.exe"} {
		if strings.Contains(script, banned) {
			t.Errorf("thin shell must not include %q", banned)
		}
	}
}

func TestMygoBuildArgsSkipsMyGoInstallerOnWindows(t *testing.T) {
	got := mygoBuildArgs("dist/windows-amd64", "windows/amd64", nil)
	want := []string{"tool", "mygo", "build", "-platform", "windows/amd64", "-o", "dist/windows-amd64", "-skip-installer"}
	if strings.Join(got, " ") != strings.Join(want, " ") {
		t.Fatalf("got %v, want %v", got, want)
	}
	got = mygoBuildArgs("dist/windows-amd64", "windows/amd64", []string{"-skip-installer", "-v"})
	if strings.Count(strings.Join(got, " "), "-skip-installer") != 1 {
		t.Fatalf("duplicate skip-installer: %v", got)
	}
	got = mygoBuildArgs("dist/linux-amd64", "linux/amd64", nil)
	if strings.Contains(strings.Join(got, " "), "-skip-installer") {
		t.Fatalf("non-Windows build should not receive -skip-installer: %v", got)
	}
}

func TestInstallerEntriesFollowManifest(t *testing.T) {
	buildDir := t.TempDir()
	write := func(name, content string) {
		t.Helper()
		p := filepath.Join(buildDir, name)
		if err := os.MkdirAll(filepath.Dir(p), 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(p, []byte(content), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	write("LiteMusic.exe", "exe")
	write("licenses/LICENSE", "license")
	write("README.md", "readme")
	write("update-windows-amd64.json", "{}")
	write(".mygo-files", "LiteMusic.exe\nlicenses\n")

	entries, err := installerEntries(buildDir, "LiteMusic.exe")
	if err != nil {
		t.Fatal(err)
	}
	var rels []string
	for _, e := range entries {
		rel, err := filepath.Rel(buildDir, e.Path)
		if err != nil {
			t.Fatal(err)
		}
		rels = append(rels, filepath.ToSlash(rel))
	}
	got := strings.Join(rels, ",")
	if got != "LiteMusic.exe,licenses,README.md" {
		t.Fatalf("entries = %s", got)
	}
}

func TestWindowsInstallerCompilesWithSelectableMakensis(t *testing.T) {
	if _, err := findMakensis(); err != nil {
		t.Skip("makensis not available:", err)
	}
	buildDir := t.TempDir()
	if err := os.WriteFile(filepath.Join(buildDir, "LiteMusic.exe"), []byte("payload"), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := os.MkdirAll(filepath.Join(buildDir, "licenses"), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(buildDir, "licenses", "LICENSE"), []byte("license"), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(buildDir, ".mygo-files"), []byte("LiteMusic.exe\nlicenses\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	c := config{Name: "LiteMusic", Slug: "lite-music", Identifier: "io.lite-music.desktop", Version: "0.5.1"}
	c.Windows.DisplayName = "Lite Music"
	c.Windows.InstallDirName = "LiteMusic"
	out, err := buildWindowsInstaller(context.Background(), c, buildDir, "amd64")
	if err != nil {
		t.Fatal(err)
	}
	info, err := os.Stat(out)
	if err != nil || info.Size() == 0 {
		t.Fatalf("installer not created: %v", err)
	}
}
