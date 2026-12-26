//go:build windows && amd64

package player

import (
	"bytes"
	"math"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"syscall"
	"testing"
	"time"
	"unsafe"

	"github.com/egoist/mygo/audio"

	"github.com/11ximi/lite-music/internal/music"
)

// 用同一路径的独立进程验证 Windows 合成器恢复音量。只改变临时测试程序的
// 会话，既不依赖也不改动正在运行的 Lite Music。无音频设备的 CI 可跳过。
func TestWindowsMixerPersists(t *testing.T) {
	const key = "LITE_TEST_MIXER_PHASE"
	phase := os.Getenv(key)
	if phase == "" {
		self, err := os.Executable()
		if err != nil {
			t.Fatal(err)
		}
		exe := filepath.Join(t.TempDir(), "MixerTest.exe")
		if err := os.Link(self, exe); err != nil {
			t.Skipf("cannot isolate mixer test executable: %v", err)
		}
		for _, step := range []string{"set", "read"} {
			cmd := exec.Command(exe, "-test.run=^TestWindowsMixerPersists$", "-test.v")
			cmd.Env = append(os.Environ(), key+"="+step)
			out, err := cmd.CombinedOutput()
			if err != nil {
				t.Fatalf("%s: %v\n%s", step, err, out)
			}
			if bytes.Contains(out, []byte("--- SKIP:")) {
				t.Skipf("%s", out)
			}
			t.Logf("%s", out)
		}
		return
	}
	path := filepath.Join(t.TempDir(), "silence.wav")
	if err := os.WriteFile(path, wavFile(1, 2, 16, 48000, make([]byte, 48000*4*5)), 0600); err != nil {
		t.Fatal(err)
	}
	ch := make(chan func(), 16)
	p := New(func(fn func()) { ch <- fn })
	defer p.stop()
	p.Source = func(string) music.Source { return fileSource{path: path} }
	p.SetVolume(0.09)
	p.PlayQueue([]music.Track{{ID: "silent", Source: "disk", Duration: 5000}}, 0)
	settle(t, ch, p)
	if p.Err() != "" {
		t.Fatal(p.Err())
	}
	deadline := time.Now().Add(3 * time.Second)
	for audio.OutputRate() == 0 && time.Now().Before(deadline) {
		runtime.Gosched()
	}
	if err := audio.Err(); err != nil {
		t.Skipf("no Windows output: %v", err)
	}
	if audio.OutputRate() == 0 {
		t.Fatal("audio output did not start")
	}
	var got float32 = -1
	withMixerSession(func(v *mixerInterface) {
		if phase == "set" {
			hr, _, _ := syscall.SyscallN(v.vtbl[3], uintptr(unsafe.Pointer(v)), uintptr(math.Float32bits(0.25)), 0)
			if int32(hr) < 0 {
				t.Fatalf("SetMasterVolume: %#x", uint32(hr))
			}
		}
		syscall.SyscallN(v.vtbl[4], uintptr(unsafe.Pointer(v)), uintptr(unsafe.Pointer(&got)))
	})
	t.Logf("%s: mixer=%v player=%v", phase, got, p.volume)
	if math.Abs(float64(got)-0.25) > 0.001 || p.volume != 0.09 {
		t.Fatal("mixer volume was lost or changed the player's independent gain")
	}
}
