package main

import (
	"archive/zip"
	"bytes"
	"context"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"net/http"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strings"

	"github.com/11ximi/lite-music/internal/setup"
)

const (
	nsisVersion  = "3.13"
	nsisSHA256   = "ba63dffc4410ee89193e1cb5a41989991bd77c61068da17e3156d136b7b0b3d8"
	nsisMaxBytes = 64 << 20
)

var nsisURLs = []string{
	"https://github.com/egoist/mygo/releases/download/nsis-3.13/nsis-3.13.zip",
	"https://downloads.sourceforge.net/project/nsis/NSIS%203/3.13/nsis-3.13.zip",
}

type installerEntry struct {
	path string
	dir  bool
}

func windowsInstallerName(c config, goarch string) string {
	return fmt.Sprintf("%s-setup-%s-%s.exe", c.Slug, c.Version, goarch)
}

// nsisString quotes a value for an NSIS instruction, escaping its variable
// sigil and embedded quotes.
func nsisString(s string) string {
	s = strings.ReplaceAll(s, "$", "$$")
	s = strings.ReplaceAll(s, `"`, `$\"`)
	return `"` + s + `"`
}

func (c config) identifier() string {
	if strings.TrimSpace(c.Identifier) != "" {
		return strings.TrimSpace(c.Identifier)
	}
	return "io.lite-music.desktop"
}

func (c config) installDirName() string {
	if strings.TrimSpace(c.Windows.InstallDirName) != "" {
		return strings.TrimSpace(c.Windows.InstallDirName)
	}
	return "LiteMusic"
}

func (c config) displayName() string {
	if strings.TrimSpace(c.Windows.DisplayName) != "" {
		return strings.TrimSpace(c.Windows.DisplayName)
	}
	return "Lite Music"
}

// windowsInstallerScript renders the thin NSIS self-extractor. It extracts the
// payload to $PLUGINSDIR and hands installation, shortcuts, registry and the
// uninstaller over to LiteMusic.exe --setup; silent installs (/S, /D=) pass
// --silent through so existing silent upgrade scripts keep working.
func windowsInstallerScript(c config, outFile string, entries []installerEntry) string {
	var files strings.Builder
	for _, e := range entries {
		if e.dir {
			fmt.Fprintf(&files, "  File /r %s\n", nsisString(e.path))
		} else {
			fmt.Fprintf(&files, "  File %s\n", nsisString(e.path))
		}
	}
	exe := c.Name + ".exe"
	uninstallKey := `Software\Microsoft\Windows\CurrentVersion\Uninstall\` + c.identifier()
	d := c.displayName()
	return `Unicode true
ManifestDPIAware true
SilentInstall silent
SetCompressor /SOLID lzma
SetCompressorDictSize 8
Name ` + nsisString(d) + `
OutFile ` + nsisString(outFile) + `
InstallDir "$LOCALAPPDATA\Programs\` + c.installDirName() + `"
InstallDirRegKey HKCU ` + nsisString(uninstallKey) + ` "InstallLocation"
RequestExecutionLevel user
BrandingText " "
!include "FileFunc.nsh"
Var IsSilentFlag
Var PayloadArgs
Var ExitCode

Section
  Call DetectSilentFlag
  InitPluginsDir
  SetOutPath "$PLUGINSDIR\payload"
` + files.String() + `  StrCpy $PayloadArgs ""
  StrCmp $IsSilentFlag 1 is_silent
  Goto run_payload
is_silent:
  StrCpy $PayloadArgs "--silent"
run_payload:
  ClearErrors
  ExecWait '"$PLUGINSDIR\payload\` + exe + `" --setup --source "$PLUGINSDIR\payload" --dir "$INSTDIR" $PayloadArgs' $ExitCode
  IfErrors exec_failed
  Goto after_exec
exec_failed:
  StrCpy $ExitCode 1
after_exec:
  RMDir /r "$PLUGINSDIR"
  SetErrorLevel $ExitCode
SectionEnd

; SilentInstall silent suppresses the shell's own UI, so detect the /S switch
; from the raw parameter list instead of relying on IfSilent.
Function DetectSilentFlag
  Push $0
  Push $1
  Push $2
  StrCpy $IsSilentFlag 0
  ${GetParameters} $0
top:
  StrCpy $1 $0 1
  StrCmp $1 " " 0 +3
  StrCpy $0 $0 "" 1
  Goto top
  StrCmp $0 "" done
  StrCpy $1 $0 1
  StrCmp $1 '"' 0 unquoted
  StrCpy $0 $0 "" 1
quoted:
  StrCpy $1 $0 1
  StrCmp $1 "" done
  StrCpy $0 $0 "" 1
  StrCmp $1 '"' 0 quoted
  Goto top
unquoted:
  StrCpy $2 ""
token:
  StrCpy $1 $0 1
  StrCmp $1 "" token_done
  StrCmp $1 " " token_done
  StrCpy $2 $2$1
  StrCpy $0 $0 "" 1
  Goto token
token_done:
  StrCmp $2 "/S" 0 top
  StrCpy $IsSilentFlag 1
done:
  Pop $2
  Pop $1
  Pop $0
FunctionEnd
`
}

func installerEntries(buildDir, exeName string) ([]installerEntry, error) {
	manifest, err := setup.ReadManifest(buildDir)
	if err != nil {
		return nil, err
	}
	if len(manifest) == 0 {
		manifest = []string{exeName, "licenses"}
	}
	var entries []installerEntry
	seen := make(map[string]bool)
	add := func(name string, required bool) error {
		rel := filepath.FromSlash(name)
		if rel == "" || rel == setup.ManifestName || filepath.IsAbs(rel) || strings.HasPrefix(rel, ".."+string(filepath.Separator)) {
			return nil
		}
		if seen[rel] {
			return nil
		}
		full := filepath.Join(buildDir, rel)
		info, err := os.Stat(full)
		if err != nil {
			if required {
				return fmt.Errorf("payload file %s: %w", rel, err)
			}
			return nil
		}
		if !info.IsDir() && !info.Mode().IsRegular() {
			return fmt.Errorf("payload entry is not a regular file or directory: %s", rel)
		}
		seen[rel] = true
		entries = append(entries, installerEntry{path: full, dir: info.IsDir()})
		return nil
	}
	for _, name := range manifest {
		if err := add(name, false); err != nil {
			return nil, err
		}
	}
	if err := add(exeName, true); err != nil {
		return nil, err
	}
	_ = add("README.md", false)
	if _, err := os.Stat(filepath.Join(buildDir, setup.ManifestName)); err != nil {
		return nil, fmt.Errorf("payload is missing %s: %w", setup.ManifestName, err)
	}
	return entries, nil
}

func nsisCacheDir() string {
	cache, err := os.UserCacheDir()
	if err != nil || cache == "" {
		return ""
	}
	return filepath.Join(cache, "mygo", "nsis-"+nsisVersion)
}

func nsisExecutable(dir string) string {
	for _, p := range []string{filepath.Join(dir, "Bin", "makensis.exe"), filepath.Join(dir, "makensis.exe")} {
		if info, err := os.Stat(p); err == nil && info.Mode().IsRegular() {
			return p
		}
	}
	return ""
}

func findMakensis() (string, error) {
	if override := strings.TrimSpace(os.Getenv("MAKENSIS")); override != "" {
		if info, err := os.Stat(override); err == nil && !info.IsDir() {
			return override, nil
		}
		return "", fmt.Errorf("MAKENSIS %q is not executable", override)
	}
	if p, err := exec.LookPath("makensis"); err == nil {
		return p, nil
	}
	if runtime.GOOS == "windows" {
		for _, env := range []string{"ProgramFiles(x86)", "ProgramFiles"} {
			if dir := os.Getenv(env); dir != "" {
				p := filepath.Join(dir, "NSIS", "makensis.exe")
				if info, err := os.Stat(p); err == nil && !info.IsDir() {
					return p, nil
				}
			}
		}
		if dir := nsisCacheDir(); dir != "" {
			if p := nsisExecutable(dir); p != "" {
				return p, nil
			}
		}
		return "", errors.New("NSIS not found: install NSIS or let the Windows build download version " + nsisVersion)
	}
	return "", errors.New("NSIS (makensis) is required to build the Windows installer")
}

// ensureMakensis downloads the pinned NSIS archive on Windows when neither an
// installed toolchain nor MyGo's cache is present.
func ensureMakensis(ctx context.Context) (string, error) {
	if p, err := findMakensis(); err == nil {
		return p, nil
	} else if runtime.GOOS != "windows" {
		return "", err
	}
	dir := nsisCacheDir()
	if dir == "" {
		return "", errors.New("no user cache directory to download NSIS into")
	}
	if err := os.MkdirAll(filepath.Dir(dir), 0o755); err != nil {
		return "", err
	}
	work, err := os.MkdirTemp(filepath.Dir(dir), ".nsis-")
	if err != nil {
		return "", err
	}
	defer os.RemoveAll(work)
	var lastErr error
	for _, url := range nsisURLs {
		req, err := http.NewRequestWithContext(ctx, http.MethodGet, url, nil)
		if err != nil {
			lastErr = err
			continue
		}
		req.Header.Set("User-Agent", "lite-music-ci")
		resp, err := http.DefaultClient.Do(req)
		if err != nil {
			lastErr = err
			continue
		}
		data, readErr := io.ReadAll(io.LimitReader(resp.Body, nsisMaxBytes+1))
		resp.Body.Close()
		if readErr != nil {
			lastErr = readErr
			continue
		}
		if resp.StatusCode != http.StatusOK {
			lastErr = fmt.Errorf("GET %s: %s", url, resp.Status)
			continue
		}
		if len(data) > nsisMaxBytes {
			lastErr = fmt.Errorf("NSIS archive from %s is too large", url)
			continue
		}
		sum := sha256.Sum256(data)
		if got := hex.EncodeToString(sum[:]); got != nsisSHA256 {
			lastErr = fmt.Errorf("NSIS archive checksum mismatch: got %s", got)
			continue
		}
		archive := filepath.Join(work, "nsis.zip")
		if err := os.WriteFile(archive, data, 0o644); err != nil {
			return "", err
		}
		unpacked := filepath.Join(work, "unpacked")
		if err := unzipNSIS(archive, unpacked); err != nil {
			lastErr = err
			continue
		}
		exe := nsisExecutable(unpacked)
		if exe == "" {
			lastErr = errors.New("NSIS archive contains no makensis.exe")
			continue
		}
		if err := os.Rename(unpacked, dir); err != nil {
			_ = os.RemoveAll(dir)
			if err := os.Rename(unpacked, dir); err != nil {
				return "", err
			}
		}
		return nsisExecutable(dir), nil
	}
	if lastErr == nil {
		lastErr = errors.New("no NSIS download URL available")
	}
	return "", fmt.Errorf("downloading NSIS %s: %w", nsisVersion, lastErr)
}

func unzipNSIS(archive, dst string) error {
	r, err := zip.OpenReader(archive)
	if err != nil {
		return err
	}
	defer r.Close()
	top := ""
	for _, f := range r.File {
		first, rest, ok := strings.Cut(f.Name, "/")
		if top == "" {
			top = first
		}
		if !ok || first != top {
			return fmt.Errorf("%q is not in the top directory %q", f.Name, top)
		}
		if rest == "" {
			continue
		}
		name := strings.TrimSuffix(rest, "/")
		if !fs.ValidPath(name) || !filepath.IsLocal(filepath.FromSlash(name)) || strings.Contains(name, `\`) {
			return fmt.Errorf("invalid NSIS archive path %q", f.Name)
		}
		target := filepath.Join(dst, filepath.FromSlash(name))
		if f.FileInfo().IsDir() {
			if err := os.MkdirAll(target, 0o755); err != nil {
				return err
			}
			continue
		}
		if err := os.MkdirAll(filepath.Dir(target), 0o755); err != nil {
			return err
		}
		src, err := f.Open()
		if err != nil {
			return err
		}
		out, err := os.Create(target)
		if err != nil {
			src.Close()
			return err
		}
		_, copyErr := io.Copy(out, src)
		closeErr := out.Close()
		src.Close()
		if copyErr != nil {
			return copyErr
		}
		if closeErr != nil {
			return closeErr
		}
	}
	return nil
}

// buildWindowsInstaller writes the thin NSIS shell around the already-built
// payload in buildDir, producing the setup executable collect() expects.
func buildWindowsInstaller(ctx context.Context, c config, buildDir, goarch string) (string, error) {
	exeName := c.Name + ".exe"
	exeInfo, err := os.Stat(filepath.Join(buildDir, exeName))
	if err != nil || !exeInfo.Mode().IsRegular() || exeInfo.Size() == 0 {
		return "", fmt.Errorf("missing payload executable: %s", filepath.Join(buildDir, exeName))
	}
	entries, err := installerEntries(buildDir, exeName)
	if err != nil {
		return "", err
	}
	outPath := filepath.Join(buildDir, windowsInstallerName(c, goarch))
	script := windowsInstallerScript(c, outPath, entries)
	work, err := os.MkdirTemp("", "lite-music-nsis-*")
	if err != nil {
		return "", err
	}
	defer os.RemoveAll(work)
	nsi := filepath.Join(work, "installer.nsi")
	if err := os.WriteFile(nsi, []byte(script), 0o644); err != nil {
		return "", err
	}
	tool, err := ensureMakensis(ctx)
	if err != nil {
		return "", err
	}
	var stderr bytes.Buffer
	cmd := exec.CommandContext(ctx, tool, "-V2", nsi)
	cmd.Stdout, cmd.Stderr = io.Discard, &stderr
	if err := cmd.Run(); err != nil {
		return "", fmt.Errorf("makensis: %w\n%s", err, stderr.String())
	}
	info, err := os.Stat(outPath)
	if err != nil || !info.Mode().IsRegular() || info.Size() == 0 {
		return "", fmt.Errorf("makensis did not create %s", outPath)
	}
	return outPath, nil
}
