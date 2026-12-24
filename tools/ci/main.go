// Command ci delegates release metadata checks, NSIS installer packaging,
// and artifact collection to github.com/11ximi/lite-kit/packaging.
package main

import (
	"context"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"slices"
	"strings"

	"github.com/11ximi/lite-kit/packaging"
)

const (
	modulePath = "github.com/11ximi/lite-music"
	mygoPkg    = packaging.MyGoPkg
)

var semverRe = regexp.MustCompile(`^(0|[1-9]\d*)\.(0|[1-9]\d*)\.(0|[1-9]\d*)(?:-(?:0|[1-9]\d*|\d*[A-Za-z-][0-9A-Za-z-]*)(?:\.(?:0|[1-9]\d*|\d*[A-Za-z-][0-9A-Za-z-]*))*)?$`)

var supportedPlatforms = packaging.SupportedPlatforms

type config = packaging.Config

func repoRoot() (string, error) {
	return packaging.FindRepoRoot()
}

func metadata(root string, getenv func(string) string) (config, error) {
	return packaging.LoadMetadata(root, getenv, packaging.MetadataOptions{RequireChangelog: true})
}

func releaseNotes(changelogPath, version string) (string, error) {
	return packaging.ReleaseNotes(changelogPath, version)
}

func checkBackend(imports []string, target string) error {
	return packaging.CheckBackend(imports, target)
}

func collect(root string, c config, platform string) ([]string, error) {
	return packaging.Collect(root, c, platform)
}

func mygoBuildArgs(outDir, target string, extra []string) []string {
	return packaging.MyGoBuildArgs(outDir, target, extra)
}

func main() {
	if err := run(os.Args[1:]); err != nil {
		fmt.Fprintln(os.Stderr, err)
		os.Exit(1)
	}
}

func run(args []string) error {
	if len(args) == 0 || args[0] == "-h" || args[0] == "--help" {
		fmt.Println("Usage: go run ./tools/ci version | notes [version] | build <os/arch> [mygo-build-flags...] | collect <os/arch>")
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
	case "package", "build":
		if len(args) < 2 {
			return fmt.Errorf("usage: go run ./tools/ci %s <os/arch> [mygo build flags...]", args[0])
		}
		return packageTarget(root, c, args[1], args[2:])
	case "collect":
		if len(args) != 2 {
			return fmt.Errorf("usage: go run ./tools/ci collect <os/arch>")
		}
		names, err := collect(root, c, args[1])
		if err != nil {
			return err
		}
		for _, n := range names {
			fmt.Println(n)
		}
		return nil
	default:
		return fmt.Errorf("unknown subcommand %q", args[0])
	}
}

// buildOutputBase 是传给 `mygo build -o` 的基准目录；MyGo 会自己在其下创建
// <goos>-<goarch> 子目录，因此不能再预先拼上 target。
func buildOutputBase(root string, c config) string {
	return filepath.Join(root, c.OutDir())
}

func packageTarget(root string, c config, target string, extra []string) error {
	if !slices.Contains(supportedPlatforms, target) {
		return fmt.Errorf("unsupported platform %q", target)
	}
	goos, goarch, _ := strings.Cut(target, "/")
	env := withEnv(os.Environ(), map[string]string{
		"CGO_ENABLED": "0",
		"GOOS":        goos,
		"GOARCH":      goarch,
	})
	out, err := cmdOutput(root, env, "go", "list", "-f", `{{join .Deps "\n"}}`, ".")
	if err != nil {
		return err
	}
	if err := checkBackend(strings.Split(out, "\n"), target); err != nil {
		return err
	}
	outDir := filepath.Join(root, c.OutDir(), goos+"-"+goarch)
	if err := os.RemoveAll(outDir); err != nil {
		return err
	}
	if err := os.MkdirAll(outDir, 0o755); err != nil {
		return err
	}
	buildEnv := withEnv(os.Environ(), map[string]string{"GOOS": "", "GOARCH": "", "CGO_ENABLED": "0"})
	if goos == "windows" {
		if goflags := strings.TrimSpace(os.Getenv("GOFLAGS")); !strings.Contains(goflags, "-gcflags=") {
			// 关闭跨包内联以缩小 Windows 发布二进制；-gcflags 不会关闭边界检查。
			buildEnv = withEnv(buildEnv, map[string]string{"GOFLAGS": strings.TrimSpace(goflags + " -gcflags=all=-l")})
		}
	}
	if err := runCmd(context.Background(), root, buildEnv, "go", mygoBuildArgs(buildOutputBase(root, c), target, extra)...); err != nil {
		return err
	}
	if goos == "windows" {
		if _, err := buildWindowsInstaller(context.Background(), c, outDir, goarch); err != nil {
			return err
		}
	}
	names, err := collect(root, c, target)
	if err != nil {
		return err
	}
	for _, n := range names {
		fmt.Println(n)
	}
	return nil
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
