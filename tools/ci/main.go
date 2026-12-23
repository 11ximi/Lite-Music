// Command ci validates release metadata, extracts changelog notes, and collects native packages.
package main

import (
	"archive/zip"
	"compress/flate"
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"slices"
	"strings"
	"time"
)

const (
	modulePath = "github.com/11ximi/lite-music"
	mygoPkg    = "github.com/egoist/mygo"
)

var semverRe = regexp.MustCompile(`^(0|[1-9]\d*)\.(0|[1-9]\d*)\.(0|[1-9]\d*)(?:-(?:0|[1-9]\d*|\d*[A-Za-z-][0-9A-Za-z-]*)(?:\.(?:0|[1-9]\d*|\d*[A-Za-z-][0-9A-Za-z-]*))*)?$`)

var supportedPlatforms = []string{
	"darwin/amd64",
	"darwin/arm64",
	"windows/amd64",
	"windows/arm64",
	"linux/amd64",
	"linux/arm64",
}

type config struct {
	Name       string `json:"name"`
	Slug       string `json:"slug"`
	Identifier string `json:"identifier"`
	Version    string `json:"version"`
	Out        string `json:"out"`
	Windows    struct {
		DisplayName    string `json:"displayName"`
		InstallDirName string `json:"installDirName"`
	} `json:"windows"`
}

func (c config) outDir() string {
	if c.Out != "" {
		return c.Out
	}
	return "dist"
}

func repoRoot() (string, error) {
	dir, err := os.Getwd()
	if err != nil {
		return "", err
	}
	for {
		data, err := os.ReadFile(filepath.Join(dir, "go.mod"))
		if err == nil && strings.Contains(string(data), "module "+modulePath) {
			return dir, nil
		}
		parent := filepath.Dir(dir)
		if parent == dir {
			return "", fmt.Errorf("run this command inside the %s repository", modulePath)
		}
		dir = parent
	}
}

func metadata(root string, getenv func(string) string) (config, error) {
	var c config
	data, err := os.ReadFile(filepath.Join(root, "mygo.json"))
	if err != nil {
		return c, err
	}
	if err := json.Unmarshal(data, &c); err != nil {
		return c, fmt.Errorf("mygo.json: %w", err)
	}
	if !semverRe.MatchString(c.Version) {
		return c, fmt.Errorf("mygo.json version %q must be X.Y.Z or X.Y.Z-prerelease", c.Version)
	}
	if c.Name == "" || c.Slug == "" || strings.ContainsAny(c.Name+c.Slug, `/\`) {
		return c, fmt.Errorf("mygo.json name and slug must be nonempty filenames")
	}
	notes, top, err := releaseSection(filepath.Join(root, "CHANGELOG.md"), c.Version)
	if err != nil {
		return c, err
	}
	if top != c.Version {
		return c, fmt.Errorf("mygo.json version %s must match the top CHANGELOG.md release heading %s", c.Version, top)
	}
	if strings.TrimSpace(notes) == "" {
		return c, fmt.Errorf("CHANGELOG.md has no release notes for version %s", c.Version)
	}
	if getenv("GITHUB_REF_TYPE") == "tag" && getenv("GITHUB_REF_NAME") != "v"+c.Version {
		return c, fmt.Errorf("release tag %q must match v%s", getenv("GITHUB_REF_NAME"), c.Version)
	}
	return c, nil
}

// releaseNotes extracts the body under "## [<version>] - YYYY-MM-DD" up to the
// next "## " heading.
func releaseNotes(changelogPath, version string) (string, error) {
	notes, _, err := releaseSection(changelogPath, version)
	return notes, err
}

// releaseSection also returns the first versioned heading (ignoring Unreleased)
// so metadata can reject a release whose configuration and changelog disagree.
func releaseSection(changelogPath, version string) (string, string, error) {
	data, err := os.ReadFile(changelogPath)
	if err != nil {
		return "", "", err
	}
	heading := regexp.MustCompile(`^## \[([^\]]+)\](?: - (.*))?$`)
	targetHeading := regexp.MustCompile(`^## \[` + regexp.QuoteMeta(version) + `\] - (\d{4}-\d{2}-\d{2})$`)
	target := version
	lines := strings.Split(strings.ReplaceAll(string(data), "\r\n", "\n"), "\n")
	var body []string
	found := false
	count := 0
	top := ""
	for _, line := range lines {
		if strings.HasPrefix(line, "## ") {
			match := heading.FindStringSubmatch(line)
			if match == nil {
				return "", "", fmt.Errorf("CHANGELOG.md heading %q must be '## [X.Y.Z] - YYYY-MM-DD' or '## [Unreleased]'", line)
			}
			name := match[1]
			if name != "Unreleased" {
				if top == "" {
					top = name
				}
			}
			if name == target {
				dated := targetHeading.FindStringSubmatch(line)
				if dated == nil {
					return "", "", fmt.Errorf("CHANGELOG.md release heading for %s must be '## [%s] - YYYY-MM-DD'", version, version)
				}
				if _, err := time.Parse("2006-01-02", dated[1]); err != nil {
					return "", "", fmt.Errorf("CHANGELOG.md heading %q has an invalid release date: %w", line, err)
				}
				count++
				found = true
			} else {
				found = false
			}
			continue
		}
		if found {
			body = append(body, line)
		}
	}
	if count > 1 {
		return "", "", fmt.Errorf("CHANGELOG.md has duplicate headings for [%s]", version)
	}
	if count == 0 {
		return "", "", fmt.Errorf("CHANGELOG.md is missing heading for [%s]", version)
	}
	return strings.TrimSpace(strings.Join(body, "\n")) + "\n", top, nil
}

func checkBackend(imports []string, target string) error {
	if slices.Contains(imports, mygoPkg+"/internal/unsupported") {
		return fmt.Errorf("%s has no MyGo native backend; refusing to package a stub binary", target)
	}
	return nil
}

type releaseFile struct {
	src string
	dst string
}

func collect(root string, c config, platform string) ([]string, error) {
	goos, goarch, ok := strings.Cut(platform, "/")
	if !ok {
		return nil, fmt.Errorf("invalid platform %q", platform)
	}
	target := goos + "-" + goarch
	outBase := filepath.Join(root, c.outDir())
	buildDir := filepath.Join(outBase, target)
	releaseDir := filepath.Join(outBase, "release")
	if err := os.MkdirAll(releaseDir, 0o755); err != nil {
		return nil, err
	}

	var files []releaseFile
	switch goos {
	case "darwin":
		name := fmt.Sprintf("%s-%s-%s.dmg", c.Slug, c.Version, goarch)
		files = append(files, releaseFile{src: name, dst: name})
	case "windows":
		name := fmt.Sprintf("%s-setup-%s-%s.exe", c.Slug, c.Version, goarch)
		files = append(files, releaseFile{src: name, dst: name})
	case "linux":
		debVer := c.Version
		if base, pre, ok := strings.Cut(debVer, "-"); ok {
			debVer = base + "~" + strings.ReplaceAll(pre, "-", ".")
		}
		deb := fmt.Sprintf("%s_%s_%s.deb", c.Slug, debVer, goarch)
		tarball := fmt.Sprintf("%s-%s-%s.tar.gz", c.Slug, c.Version, target)
		files = append(files,
			releaseFile{src: deb, dst: deb},
			releaseFile{src: tarball, dst: tarball},
		)
	default:
		return nil, fmt.Errorf("unsupported platform %q", platform)
	}

	for _, f := range files {
		info, err := os.Stat(filepath.Join(buildDir, f.src))
		if err != nil || !info.Mode().IsRegular() || info.Size() == 0 {
			return nil, fmt.Errorf("missing or empty package: %s", filepath.Join(buildDir, f.src))
		}
	}

	// Collect optional signed update manifests, archives, and deltas when present.
	updates, err := updateFiles(buildDir, c, target)
	if err != nil {
		return nil, err
	}
	for _, name := range updates {
		if !slices.ContainsFunc(files, func(f releaseFile) bool { return f.src == name }) {
			files = append(files, releaseFile{src: name, dst: name})
		}
	}

	// On Linux, also collect optional RPM packages produced by mygo build.
	if goos == "linux" {
		rpms, err := filepath.Glob(filepath.Join(buildDir, "*.rpm"))
		if err != nil {
			return nil, err
		}
		for _, p := range rpms {
			name := filepath.Base(p)
			if !slices.ContainsFunc(files, func(f releaseFile) bool { return f.src == name }) {
				files = append(files, releaseFile{src: name, dst: name})
			}
		}
	}

	var names []string
	for _, f := range files {
		names = append(names, f.dst)
	}

	portable := ""
	if goos == "windows" {
		exe := filepath.Join(buildDir, c.Name+".exe")
		info, err := os.Stat(exe)
		if err != nil || !info.Mode().IsRegular() || info.Size() == 0 {
			return nil, fmt.Errorf("missing executable: %s", exe)
		}
		portable = fmt.Sprintf("%s-%s-%s.zip", c.Slug, c.Version, target)
		if err := portableZIP(buildDir, filepath.Join(releaseDir, portable), names); err != nil {
			return nil, err
		}
	}

	for _, f := range files {
		if err := copyFile(filepath.Join(buildDir, f.src), filepath.Join(releaseDir, f.dst)); err != nil {
			return nil, err
		}
	}
	if portable != "" {
		names = append(names, portable)
	}
	slices.Sort(names)

	var checksums strings.Builder
	for _, name := range names {
		sum, err := hashFile(filepath.Join(releaseDir, name))
		if err != nil {
			return nil, err
		}
		fmt.Fprintf(&checksums, "%s  %s\n", sum, name)
	}
	// LF line endings are required even on Windows so the Linux release job can verify them.
	if err := os.WriteFile(filepath.Join(releaseDir, "SHA256SUMS-"+target+".txt"), []byte(checksums.String()), 0o644); err != nil {
		return nil, err
	}
	return names, nil
}

func updateFiles(dir string, c config, target string) ([]string, error) {
	manifest := "update-" + target + ".json"
	if _, err := os.Stat(filepath.Join(dir, manifest)); errors.Is(err, fs.ErrNotExist) {
		return nil, nil
	} else if err != nil {
		return nil, err
	}
	archive := fmt.Sprintf("%s-%s-%s.tar.gz", c.Slug, c.Version, target)
	if info, err := os.Stat(filepath.Join(dir, archive)); err != nil || !info.Mode().IsRegular() || info.Size() == 0 {
		return nil, fmt.Errorf("update manifest without its archive: %s", filepath.Join(dir, archive))
	}
	names := []string{manifest, archive}
	deltas, err := filepath.Glob(filepath.Join(dir, "*.delta"))
	if err != nil {
		return nil, err
	}
	for _, d := range deltas {
		names = append(names, filepath.Base(d))
	}
	return names, nil
}

func portableZIP(source, target string, excluded []string) (err error) {
	f, err := os.Create(target)
	if err != nil {
		return err
	}
	defer func() {
		if closeErr := f.Close(); err == nil {
			err = closeErr
		}
	}()
	archive := zip.NewWriter(f)
	// 便携包只分发一次，用最高压缩换取更小下载体积。
	archive.RegisterCompressor(zip.Deflate, func(out io.Writer) (io.WriteCloser, error) {
		return flate.NewWriter(out, flate.BestCompression)
	})
	err = filepath.WalkDir(source, func(path string, entry fs.DirEntry, walkErr error) error {
		if walkErr != nil {
			return walkErr
		}
		if entry.IsDir() || slices.Contains(excluded, entry.Name()) {
			return nil
		}
		info, err := entry.Info()
		if err != nil {
			return err
		}
		if !info.Mode().IsRegular() {
			return fmt.Errorf("not a regular file: %s", path)
		}
		header, err := zip.FileInfoHeader(info)
		if err != nil {
			return err
		}
		rel, err := filepath.Rel(source, path)
		if err != nil {
			return err
		}
		header.Name = filepath.ToSlash(rel)
		header.Method = zip.Deflate
		dest, err := archive.CreateHeader(header)
		if err != nil {
			return err
		}
		in, err := os.Open(path)
		if err != nil {
			return err
		}
		_, copyErr := io.Copy(dest, in)
		closeErr := in.Close()
		if copyErr != nil {
			return copyErr
		}
		return closeErr
	})
	closeErr := archive.Close()
	if err != nil {
		return err
	}
	return closeErr
}

func mygoBuildArgs(outDir, target string, extra []string) []string {
	if len(extra) > 0 && extra[0] == "--" {
		extra = extra[1:]
	}
	args := []string{"tool", "mygo", "build", "-platform", target, "-o", outDir}
	if strings.HasPrefix(target, "windows/") && !slices.Contains(extra, "-skip-installer") {
		// MyGo 自带的 MUI 安装器由更薄的 NSIS 自解压壳替代，避免同时生成两套安装器。
		args = append(args, "-skip-installer")
	}
	return append(args, extra...)
}

func withEnv(base []string, changes map[string]string) []string {
	out := make([]string, 0, len(base)+len(changes))
	for _, item := range base {
		k, _, _ := strings.Cut(item, "=")
		if _, ok := changes[k]; !ok {
			out = append(out, item)
		}
	}
	for k, v := range changes {
		if v != "" {
			out = append(out, k+"="+v)
		}
	}
	return out
}

func cmdOutput(dir string, env []string, name string, args ...string) (string, error) {
	cmd := exec.Command(name, args...)
	cmd.Dir, cmd.Env = dir, env
	var stderr strings.Builder
	cmd.Stderr = &stderr
	out, err := cmd.Output()
	if err != nil {
		return "", fmt.Errorf("%s %v: %w\n%s", name, args, err, stderr.String())
	}
	return strings.TrimSpace(string(out)), nil
}

func runCmd(ctx context.Context, dir string, env []string, name string, args ...string) error {
	cmd := exec.CommandContext(ctx, name, args...)
	cmd.Dir, cmd.Env, cmd.Stdout, cmd.Stderr = dir, env, os.Stdout, os.Stderr
	if err := cmd.Run(); err != nil {
		return fmt.Errorf("%s %v: %w", name, args, err)
	}
	return nil
}

func copyFile(src, dst string) error {
	in, err := os.Open(src)
	if err != nil {
		return err
	}
	defer in.Close()
	info, err := in.Stat()
	if err != nil {
		return err
	}
	if !info.Mode().IsRegular() {
		return fmt.Errorf("not a regular file: %s", src)
	}
	if err := os.MkdirAll(filepath.Dir(dst), 0o755); err != nil {
		return err
	}
	out, err := os.OpenFile(dst, os.O_CREATE|os.O_WRONLY|os.O_TRUNC, info.Mode().Perm())
	if err != nil {
		return err
	}
	_, copyErr := io.Copy(out, in)
	closeErr := out.Close()
	if copyErr != nil {
		return copyErr
	}
	return closeErr
}

func hashFile(path string) (string, error) {
	f, err := os.Open(path)
	if err != nil {
		return "", err
	}
	defer f.Close()
	h := sha256.New()
	if _, err := io.Copy(h, f); err != nil {
		return "", err
	}
	return hex.EncodeToString(h.Sum(nil)), nil
}

func run(args []string) error {
	if len(args) == 0 || args[0] == "-h" || args[0] == "--help" {
		fmt.Println("Usage: go run ./tools/ci version | notes [version] | build <platform> [mygo-build-flags...]")
		return nil
	}
	root, err := repoRoot()
	if err != nil {
		return err
	}
	c, err := metadata(root, os.Getenv)
	if err != nil {
		return err
	}
	switch args[0] {
	case "version":
		if len(args) != 1 {
			return fmt.Errorf("version takes no arguments")
		}
		fmt.Println(c.Version)
		return nil
	case "notes":
		ver := c.Version
		if len(args) == 2 {
			ver = strings.TrimPrefix(args[1], "v")
		} else if len(args) > 2 {
			return fmt.Errorf("notes takes at most one version argument")
		}
		notes, err := releaseNotes(filepath.Join(root, "CHANGELOG.md"), ver)
		if err != nil {
			return err
		}
		fmt.Print(notes)
		return nil
	case "build":
		if len(args) < 2 {
			return fmt.Errorf("expected build <platform> [flags...]")
		}
		target := args[1]
		if !slices.Contains(supportedPlatforms, target) {
			return fmt.Errorf("unsupported platform %q", target)
		}
		goos, arch, _ := strings.Cut(target, "/")
		env := withEnv(os.Environ(), map[string]string{"GOOS": goos, "GOARCH": arch, "CGO_ENABLED": "0"})
		raw, err := cmdOutput(root, env, "go", "list", "-json", mygoPkg)
		if err != nil {
			return err
		}
		var pkg struct{ Imports []string }
		if err := json.Unmarshal([]byte(raw), &pkg); err != nil {
			return err
		}
		if err := checkBackend(pkg.Imports, target); err != nil {
			return err
		}
		goflags := strings.TrimSpace(os.Getenv("GOFLAGS"))
		if goos == "windows" && !strings.Contains(goflags, "-gcflags=") {
			// 关闭跨包内联以缩小 Windows 发布二进制；-gcflags 不会关闭边界检查。
			goflags = strings.TrimSpace(goflags + " -gcflags=all=-l")
		}
		buildEnv := withEnv(os.Environ(), map[string]string{"GOOS": "", "GOARCH": "", "CGO_ENABLED": "0", "GOFLAGS": goflags})
		if err := runCmd(context.Background(), root, buildEnv, "go", mygoBuildArgs(c.outDir(), target, args[2:])...); err != nil {
			return err
		}
		if goos == "windows" {
			buildDir := filepath.Join(root, c.outDir(), goos+"-"+arch)
			if _, err := buildWindowsInstaller(context.Background(), c, buildDir, arch); err != nil {
				return err
			}
		}
		names, err := collect(root, c, target)
		if err != nil {
			return err
		}
		for _, name := range names {
			fmt.Println(filepath.Join(root, c.outDir(), "release", name))
		}
		return nil
	default:
		return fmt.Errorf("unknown subcommand %q (expected version, notes, or build)", args[0])
	}
}

func main() {
	if err := run(os.Args[1:]); err != nil {
		fmt.Fprintln(os.Stderr, "CI failed:", err)
		os.Exit(1)
	}
}
