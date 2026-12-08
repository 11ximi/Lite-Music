// Command sherpa 打包各平台的语音库与 Silero 语音活动检测模型，生成下载清单及摘要。
// macOS 库使用应用的 Developer ID 签名，以满足强化运行时要求。
//
//	go run ./scripts/sherpa -sign "Developer ID Application: …" -out build/sherpa
//	gh release create sherpa-onnx-2.0.1 --prerelease --latest=false build/sherpa/*
//
// 上游压缩包校验摘要后保存在用户缓存中。
package main

import (
	"archive/tar"
	"bytes"
	"compress/bzip2"
	"compress/gzip"
	"crypto/sha256"
	"encoding/hex"
	"flag"
	"fmt"
	"go/format"
	"io"
	"net/http"
	"os"
	"os/exec"
	"path"
	"path/filepath"
	"slices"
	"strings"
)

// version 须与 internal/speech 中的 C API 结构体布局一致。
const version = "2.0.1"

// release 是语音资源发布所用的标签。
const release = "sherpa-onnx-" + version

const repo = "YisuCoder/Lite-Music"

// 各平台压缩包及所需库，C API 库排在首位。
type archive struct {
	name, sha256 string
	files        []string
}

var archives = map[string]archive{
	"darwin-arm64": {"osx-arm64-shared-no-tts-lib", "ac5594ad237db56ec4a6c4b3fc48700441b33a07bb71c235f35530a52a93f2e3",
		[]string{"libsherpa-onnx-c-api.dylib", "libonnxruntime.dylib"}},
	"darwin-amd64": {"osx-x64-shared-no-tts-lib", "b0107b8166c4131245380bc9b984345c4ea8637c65807f09ca5f501c72926be5",
		[]string{"libsherpa-onnx-c-api.dylib", "libonnxruntime.dylib"}},
	"linux-amd64": {"linux-x64-shared-no-tts-lib", "ce437357915491e6f2754b52bec7dcf62ff6fc6aaed9cdcd66f17807bbaef374",
		[]string{"libsherpa-onnx-c-api.so", "libonnxruntime.so"}},
	"linux-arm64": {"linux-aarch64-shared-cpu-lib", "15bd737eae467da32ec97e3740a329a535fd21e33caca4f327b0081451d11533",
		[]string{"libsherpa-onnx-c-api.so", "libonnxruntime.so"}},
	// 静态链接 C 运行时，无需安装 Visual C++ 运行库。
	"windows-amd64": {"win-x64-shared-MT-Release-no-tts-lib", "21da6a8b92d63ca02ad41dbfc120012343aaaec2e5e02b14819c6b4f38004509",
		[]string{"sherpa-onnx-c-api.dll", "onnxruntime.dll", "onnxruntime_providers_shared.dll"}},
	"windows-arm64": {"win-arm64-shared-MT-Release-no-tts-lib", "b3099bec60e6c3958275e90d0803d837cfe3ad6ed08528f29505d713b3a3e1bb",
		[]string{"sherpa-onnx-c-api.dll", "onnxruntime.dll", "onnxruntime_providers_shared.dll"}},
}

// sherpa-onnx 发布的 Silero 语音活动检测模型。
const (
	vadURL    = "https://github.com/k2-fsa/sherpa-onnx/releases/download/asr-models/silero_vad.onnx"
	vadSHA256 = "9e2449e1087496d8d4caba907f23e0bd3f78d91fa552479bb9c23ac09cbb1fd6"
)

func main() {
	sign := flag.String("sign", "", "the Developer ID that signs the macOS libraries")
	out := flag.String("out", "build/sherpa", "where to write the files to upload")
	flag.Parse()
	if *sign == "" {
		fmt.Fprintln(os.Stderr, "sherpa: -sign is required: the app's hardened runtime loads no library signed by another team")
		os.Exit(2)
	}
	if err := run(*sign, *out); err != nil {
		fmt.Fprintln(os.Stderr, "sherpa:", err)
		os.Exit(1)
	}
}

// 压缩资源及其解压后的文件名。
type packed struct {
	name, asset      string
	size, gzSize     int64
	sha256, gzSHA256 string
}

func run(identity, out string) error {
	if err := os.RemoveAll(out); err != nil {
		return err
	}
	if err := os.MkdirAll(out, 0o755); err != nil {
		return err
	}
	vad, err := fetch(vadURL, vadSHA256)
	if err != nil {
		return err
	}
	b, err := os.ReadFile(vad)
	if err != nil {
		return err
	}
	vadFile, err := pack(out, "silero_vad.onnx", "silero_vad.onnx.gz", b)
	if err != nil {
		return err
	}
	libs := map[string][]packed{}
	platforms := make([]string, 0, len(archives))
	for p := range archives {
		platforms = append(platforms, p)
	}
	slices.Sort(platforms)
	for _, p := range platforms {
		a := archives[p]
		url := fmt.Sprintf("https://github.com/k2-fsa/sherpa-onnx/releases/download/v%s/sherpa-onnx-v%s-%s.tar.bz2", version, version, a.name)
		file, err := fetch(url, a.sha256)
		if err != nil {
			return err
		}
		tmp, err := os.MkdirTemp("", "sherpa-"+p)
		if err != nil {
			return err
		}
		defer os.RemoveAll(tmp)
		if err := extract(file, tmp, a.files); err != nil {
			return err
		}
		for _, name := range a.files {
			lib := filepath.Join(tmp, name)
			if strings.HasPrefix(p, "darwin-") {
				cmd := exec.Command("codesign", "--force", "--sign", identity, "--options", "runtime", "--timestamp", lib)
				if b, err := cmd.CombinedOutput(); err != nil {
					return fmt.Errorf("codesign %s/%s: %v\n%s", p, name, err, b)
				}
			}
			b, err := os.ReadFile(lib)
			if err != nil {
				return err
			}
			f, err := pack(out, name, p+"-"+name+".gz", b)
			if err != nil {
				return err
			}
			libs[p] = append(libs[p], f)
		}
		fmt.Printf("packed sherpa-onnx %s for %s\n", version, p)
	}
	return writeManifest(filepath.Join("internal", "speech", "natives.go"), platforms, libs, vadFile)
}

// pack 将内容压缩为指定资源文件。
func pack(out, name, asset string, b []byte) (packed, error) {
	var gz bytes.Buffer
	w, _ := gzip.NewWriterLevel(&gz, gzip.BestCompression)
	w.Write(b)
	if err := w.Close(); err != nil {
		return packed{}, err
	}
	if err := os.WriteFile(filepath.Join(out, asset), gz.Bytes(), 0o644); err != nil {
		return packed{}, err
	}
	sum, gzSum := sha256.Sum256(b), sha256.Sum256(gz.Bytes())
	return packed{name: name, asset: asset, size: int64(len(b)), gzSize: int64(gz.Len()),
		sha256: hex.EncodeToString(sum[:]), gzSHA256: hex.EncodeToString(gzSum[:])}, nil
}

func writeManifest(file string, platforms []string, libs map[string][]packed, vad packed) error {
	var b strings.Builder
	lit := func(f packed) string {
		return fmt.Sprintf("{name: %q, asset: %q, size: %d, gzSize: %d, sha256: %q, gzSHA256: %q}", f.name, f.asset, f.size, f.gzSize, f.sha256, f.gzSHA256)
	}
	fmt.Fprintf(&b, "// Code generated by go run ./scripts/sherpa; DO NOT EDIT.\n\npackage speech\n\n")
	fmt.Fprintf(&b, "// libVersion is the sherpa-onnx whose libraries the app downloads.\nconst libVersion = %q\n\n", version)
	fmt.Fprintf(&b, "// libBase is where they download from: the assets of a release of the app.\nconst libBase = %q\n\n", "https://github.com/"+repo+"/releases/download/"+release+"/")
	fmt.Fprintf(&b, "// libFiles are the libraries of each platform, the C API's first.\nvar libFiles = map[string][]nativeFile{\n")
	for _, p := range platforms {
		fmt.Fprintf(&b, "\t%q: {\n", p)
		for _, f := range libs[p] {
			fmt.Fprintf(&b, "\t\t%s,\n", lit(f))
		}
		fmt.Fprintf(&b, "\t},\n")
	}
	fmt.Fprintf(&b, "}\n\n// vadFile is Silero's voice activity detector.\nvar vadFile = nativeFile%s\n", lit(vad)[0:])
	src, err := format.Source([]byte(b.String()))
	if err != nil {
		return err
	}
	return os.WriteFile(file, src, 0o644)
}

// fetch 复用或下载缓存文件，并校验 SHA256 摘要。
func fetch(url, sum string) (string, error) {
	cache, err := os.UserCacheDir()
	if err != nil {
		return "", err
	}
	file := filepath.Join(cache, "lite-music", "sherpa-onnx", sum, path.Base(url))
	if digest(file) == sum {
		return file, nil
	}
	fmt.Println("downloading", url)
	res, err := http.Get(url)
	if err != nil {
		return "", err
	}
	defer res.Body.Close()
	if res.StatusCode != http.StatusOK {
		return "", fmt.Errorf("%s: %s", url, res.Status)
	}
	if err := os.MkdirAll(filepath.Dir(file), 0o755); err != nil {
		return "", err
	}
	out, err := os.Create(file + ".part")
	if err != nil {
		return "", err
	}
	h := sha256.New()
	_, err = io.Copy(io.MultiWriter(out, h), res.Body)
	if cerr := out.Close(); err == nil {
		err = cerr
	}
	if err != nil {
		return "", err
	}
	if got := hex.EncodeToString(h.Sum(nil)); got != sum {
		os.Remove(file + ".part")
		return "", fmt.Errorf("%s: digest %s, want %s", url, got, sum)
	}
	return file, os.Rename(file+".part", file)
}

func digest(file string) string {
	f, err := os.Open(file)
	if err != nil {
		return ""
	}
	defer f.Close()
	h := sha256.New()
	if _, err := io.Copy(h, f); err != nil {
		return ""
	}
	return hex.EncodeToString(h.Sum(nil))
}

// extract 从压缩包任意目录中提取所需文件到 dir。
func extract(archive, dir string, names []string) error {
	f, err := os.Open(archive)
	if err != nil {
		return err
	}
	defer f.Close()
	want := map[string]bool{}
	for _, n := range names {
		want[n] = true
	}
	tr := tar.NewReader(bzip2.NewReader(f))
	for {
		h, err := tr.Next()
		if err == io.EOF {
			break
		}
		if err != nil {
			return err
		}
		name := path.Base(h.Name)
		if h.Typeflag != tar.TypeReg || !want[name] {
			continue
		}
		out, err := os.OpenFile(filepath.Join(dir, name), os.O_CREATE|os.O_TRUNC|os.O_WRONLY, 0o755)
		if err != nil {
			return err
		}
		_, err = io.Copy(out, tr)
		if cerr := out.Close(); err == nil {
			err = cerr
		}
		if err != nil {
			return err
		}
		delete(want, name)
	}
	if len(want) > 0 {
		return fmt.Errorf("%s has no %v", filepath.Base(archive), want)
	}
	return nil
}
