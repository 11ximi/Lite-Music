package app

import (
	"fmt"
	"testing"
)

func TestArcToastActionFrames(t *testing.T) {
	dir := framesDir(t)
	const longAction = "Undo Change With A Very Long Label"
	for _, sample := range []struct {
		scene  string
		w, h   int
		dark   bool
		scale  float32
		action string
	}{
		{"normal", 880, 580, false, 0, "Undo"},
		{"normal", 880, 580, true, 0, "Undo"},
		{"long", 640, 420, false, 2, longAction},
		{"long", 640, 420, true, 2, longAction},
	} {
		tt, _ := arcToastActionTester(t, sample.w, sample.h, sample.dark, sample.scale, sample.action, 0, func() {})
		if err := tt.Focus(sample.action); err != nil {
			t.Fatal(err)
		}
		settled(tt)
		theme := "light"
		if sample.dark {
			theme = "dark"
		}
		name := fmt.Sprintf("arc-toast-action-%s-%dx%d-%s-%s.png", sample.scene, sample.w, sample.h, theme, settingsScaleSuffix(sample.scale))
		saveFrame(t, dir, name, tt.Image())
		tt.Close()
	}
	// A 150% sample of the wrapped action at minimum width.
	tt, _ := arcToastActionTester(t, 640, 420, false, 1.5, longAction, 0, func() {})
	if err := tt.Focus(longAction); err != nil {
		t.Fatal(err)
	}
	settled(tt)
	saveFrame(t, dir, "arc-toast-action-long-640x420-light-150.png", tt.Image())
	tt.Close()
}
