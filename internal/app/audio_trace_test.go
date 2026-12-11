package app

import (
	"testing"
	"time"
)

// 输出停顿诊断只报告明显落后于采样间隔的位置，跳转、循环和短暂间隔不算。
func TestAudioStalled(t *testing.T) {
	for _, tc := range []struct {
		name     string
		advanced time.Duration
		elapsed  time.Duration
		want     bool
	}{
		{"healthy second", time.Second, 1010 * time.Millisecond, false},
		{"missing 250ms", 750 * time.Millisecond, time.Second, true},
		{"missing 200ms", 800 * time.Millisecond, time.Second, false},
		{"seek forward", 5 * time.Second, time.Second, false},
		{"loop back", -time.Second, time.Second, false},
		{"short sample", 0, 100 * time.Millisecond, false},
		{"no elapsed", 0, 0, false},
	} {
		if got := audioStalled(tc.advanced, tc.elapsed); got != tc.want {
			t.Errorf("%s: audioStalled(%v, %v) = %v, want %v", tc.name, tc.advanced, tc.elapsed, got, tc.want)
		}
	}
}
