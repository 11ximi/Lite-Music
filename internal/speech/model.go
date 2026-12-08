package speech

import (
	"compress/gzip"
	"context"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"fmt"
	"hash"
	"io"
	"net/http"
	"os"
	"path/filepath"
	"slices"
	"strconv"
)

// modelFile 描述模型目录中的文件。
type modelFile struct {
	path   string
	size   int64
	sha256 string
	// from 是 ModelScope 仓库路径，与 Hugging Face 不同。
	from string
}

// sherpa-onnx 打包的 Qwen3-ASR-0.6B int8 模型。
var modelFiles = []modelFile{
	{"conv_frontend.onnx", 44148281, "d22dc4423e0940e49884e903d2ea2f7e5567c14fc1aed97e4e26d6b8f208ef9e", "model_0.6B/conv_frontend.onnx"},
	{"encoder.int8.onnx", 182491662, "60748d3e6744a57c9c91e1b17424a6c2990567e8adceb0783940c03ed98fa9d9", "model_0.6B/encoder.int8.onnx"},
	{"decoder.int8.onnx", 755914231, "4f6885be5959ae26af3089d38ee7972c5fafbeeb1cf8d5e76eab6d8b61ca5771", "model_0.6B/decoder.int8.onnx"},
	{"tokenizer/merges.txt", 1671853, "8831e4f1a044471340f7c0a83d7bd71306a5b867e95fd870f74d0c5308a904d5", "tokenizer/merges.txt"},
	{"tokenizer/tokenizer_config.json", 12487, "4942d005604266809309cabc9f4e9cb89ce855d59b14681fdc0e1cc62ea26c4c", "tokenizer/tokenizer_config.json"},
	{"tokenizer/vocab.json", 2776833, "ca10d7e9fb3ed18575dd1e277a2579c16d108e32f27439684afa0e10b1440910", "tokenizer/vocab.json"},
}

// ModelName 标识生成转写结果所用的模型。
const ModelName = "qwen3-asr-0.6b-int8"

// 优先使用国内可访问的 ModelScope，再尝试 Hugging Face；测试会替换下载源。
var modelSources = []func(f modelFile) string{
	func(f modelFile) string {
		return "https://www.modelscope.cn/models/zengshuishui/Qwen3-ASR-onnx/resolve/master/" + f.from
	},
	func(f modelFile) string {
		return "https://huggingface.co/csukuangfj2/sherpa-onnx-qwen3-asr-0.6B-int8-2026-03-25/resolve/68818b2313fe77bd06f6a7c5068ff3ef59d02b8a/" + f.path
	},
}

// nativeFile 描述 scripts/sherpa 发布的 gzip 库或 VAD 文件。
// macOS 库由应用所属团队签名，以满足强化运行时的加载要求。
type nativeFile struct {
	name, asset      string
	size, gzSize     int64
	sha256, gzSHA256 string
}

// natives 返回随模型下载的平台动态库和 VAD，测试可替换。
var natives = func() []nativeFile {
	return append(slices.Clone(libFiles[platform()]), vadFile)
}

var nativeURL = func(f nativeFile) string { return libBase + f.asset }

// ModelSize 返回下载总字节数，包含模型和压缩后的动态库、VAD。
func ModelSize() int64 {
	var n int64
	for _, f := range modelFiles {
		n += f.size
	}
	for _, f := range natives() {
		n += f.gzSize
	}
	return n
}

// Installed 按文件存在性和大小检查模型、动态库及 VAD 是否已安装。
func Installed(root string) bool {
	if !Available() {
		return false
	}
	for _, f := range modelFiles {
		info, err := os.Stat(filepath.Join(root, ModelName, filepath.FromSlash(f.path)))
		if err != nil || info.Size() != f.size {
			return false
		}
	}
	for _, f := range natives() {
		info, err := os.Stat(filepath.Join(libDir(root), f.name))
		if err != nil || info.Size() != f.size {
			return false
		}
	}
	return true
}

// Download 支持断点续传，将模型及运行库保存到 root，并报告字节进度。
// ctx 可取消下载；新下载文件均校验摘要。
func Download(ctx context.Context, root string, progress func(done, total int64)) error {
	if !Available() {
		return ErrUnavailable
	}
	total := ModelSize()
	var before int64 // 已完成文件的下载字节数
	libs := libDir(root)
	if err := os.MkdirAll(libs, 0o755); err != nil {
		return err
	}
	for _, f := range natives() {
		path := filepath.Join(libs, f.name)
		if info, err := os.Stat(path); err == nil && info.Size() == f.size && digest(path) == f.sha256 {
			before += f.gzSize
			progress(before, total)
			continue
		}
		gz := modelFile{path: f.name + ".gz", size: f.gzSize, sha256: f.gzSHA256}
		err := fetch(ctx, nativeURL(f), path+".gz", gz, func(n int64) { progress(before+n, total) })
		if err == nil {
			err = gunzip(path+".gz", path, f)
		}
		if err != nil {
			return err
		}
		before += f.gzSize
		progress(before, total)
	}
	dir := filepath.Join(root, ModelName)
	for _, f := range modelFiles {
		path := filepath.Join(dir, filepath.FromSlash(f.path))
		if info, err := os.Stat(path); err == nil && info.Size() == f.size {
			before += f.size
			progress(before, total)
			continue
		}
		if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
			return err
		}
		var err error
		for _, src := range modelSources {
			err = fetch(ctx, src(f), path, f, func(n int64) { progress(before+n, total) })
			if err == nil || ctx.Err() != nil {
				break
			}
		}
		if err != nil {
			return err
		}
		before += f.size
		progress(before, total)
	}
	return nil
}

var errDigest = errors.New("speech: the download does not match the model")

// fetch 通过 path.part 断点续传，校验后重命名为 path；got 报告已下载字节数。
func fetch(ctx context.Context, url, path string, f modelFile, got func(int64)) error {
	part := path + ".part"
	out, err := os.OpenFile(part, os.O_CREATE|os.O_RDWR, 0o644)
	if err != nil {
		return err
	}
	defer out.Close()
	h := sha256.New()
	// 已有内容也参与摘要计算。
	have, err := io.Copy(h, out)
	if err != nil {
		return err
	}
	if have > f.size {
		have, h = 0, sha256.New()
		out.Truncate(0)
		out.Seek(0, io.SeekStart)
	}
	if have < f.size {
		if err := get(ctx, url, out, h, have, f.size, got); err != nil {
			return err
		}
	}
	if hex.EncodeToString(h.Sum(nil)) != f.sha256 {
		// 摘要错误的文件不可续传，下次从头下载。
		out.Close()
		os.Remove(part)
		return errDigest
	}
	if err := out.Close(); err != nil {
		return err
	}
	return os.Rename(part, path)
}

// get 从 have 处续传至 out，并更新摘要和进度。
func get(ctx context.Context, url string, out *os.File, h hash.Hash, have, size int64, got func(int64)) error {
	req, err := http.NewRequestWithContext(ctx, "GET", url, nil)
	if err != nil {
		return err
	}
	if have > 0 {
		req.Header.Set("Range", "bytes="+strconv.FormatInt(have, 10)+"-")
	}
	res, err := http.DefaultClient.Do(req)
	if err != nil {
		return err
	}
	defer res.Body.Close()
	switch {
	case res.StatusCode == http.StatusPartialContent && have > 0:
	case res.StatusCode == http.StatusOK:
		// 服务器返回完整文件时，清除已有内容并从头写入。
		if have > 0 {
			have = 0
			h.Reset()
			if err := out.Truncate(0); err != nil {
				return err
			}
		}
		if _, err := out.Seek(0, io.SeekStart); err != nil {
			return err
		}
	default:
		return fmt.Errorf("speech: %s: %s", url, res.Status)
	}
	buf := make([]byte, 256<<10)
	for have < size {
		n, err := res.Body.Read(buf)
		if n > 0 {
			if _, err := out.Write(buf[:n]); err != nil {
				return err
			}
			h.Write(buf[:n])
			have += int64(n)
			got(have)
		}
		if err == io.EOF {
			break
		}
		if err != nil {
			return err
		}
	}
	return nil
}

// gunzip 解压并校验摘要，成功后删除压缩文件。
func gunzip(gz, path string, f nativeFile) error {
	in, err := os.Open(gz)
	if err != nil {
		return err
	}
	defer in.Close()
	r, err := gzip.NewReader(in)
	if err != nil {
		return err
	}
	tmp := path + ".tmp"
	out, err := os.OpenFile(tmp, os.O_CREATE|os.O_TRUNC|os.O_WRONLY, 0o755)
	if err != nil {
		return err
	}
	h := sha256.New()
	_, err = io.Copy(io.MultiWriter(out, h), r)
	if cerr := out.Close(); err == nil {
		err = cerr
	}
	if err == nil && hex.EncodeToString(h.Sum(nil)) != f.sha256 {
		err = errDigest
	}
	if err != nil {
		os.Remove(tmp)
		return err
	}
	in.Close()
	os.Remove(gz)
	return os.Rename(tmp, path)
}

// digest 返回文件的 SHA-256，读取失败则返回空字符串。
func digest(path string) string {
	f, err := os.Open(path)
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

func Remove(root string) error {
	err := os.RemoveAll(filepath.Join(root, ModelName))
	if e := os.RemoveAll(libDir(root)); err == nil {
		err = e
	}
	return err
}
