package app

import (
	"testing"
	"time"
)

func TestWindowVisibilitySchedulesAndCancelsTrayTrim(t *testing.T) {
	var scheduled []func()
	origAfter := trayTrimAfter
	origTrim := trimProcessMemory
	trayTrimAfter = func(_ time.Duration, fn func()) *time.Timer {
		scheduled = append(scheduled, fn)
		return time.NewTimer(time.Hour)
	}
	called := make(chan struct{}, 1)
	trimProcessMemory = func() { called <- struct{}{} }
	defer func() {
		trayTrimAfter = origAfter
		trimProcessMemory = origTrim
	}()

	a := &app{}
	a.visible = a.ensureVisible()
	a.setWindowVisible(false)
	if len(scheduled) != 1 {
		t.Fatalf("hide should schedule one trim, got %d", len(scheduled))
	}
	if a.visible.Get() {
		t.Fatal("hide should clear the visibility signal")
	}
	scheduled[0]()
	select {
	case <-called:
	case <-time.After(time.Second):
		t.Fatal("scheduled trim did not run")
	}

	// 重新显示后，之前隐藏排队的回调即使迟到也不能再裁剪工作集。
	a.setWindowVisible(false)
	stale := scheduled[len(scheduled)-1]
	a.setWindowVisible(true)
	stale()
	select {
	case <-called:
		t.Fatal("cancelled trim should not run after the window is shown again")
	case <-time.After(50 * time.Millisecond):
	}
	if !a.visible.Get() {
		t.Fatal("show should restore the visibility signal")
	}
	a.cancelTrayTrim()
}
