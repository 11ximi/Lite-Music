package app

import (
	"time"

	"github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
)

var (
	easeStandard = ui.CubicBezier(0.2, 0.7, 0.2, 1)
	easeOut      = ui.CubicBezier(0.16, 1, 0.3, 1)
	hoverAnim    = ui.Animation{Duration: 150 * time.Millisecond, Ease: easeStandard, NonMotion: true}
	springSwitch = ui.Animation{Spring: ui.SpringOptions{Duration: 350 * time.Millisecond, Bounce: 0.15}}

	// 常用过渡只读共享，避免每次构建元素都重复分配。
	hoverTransition        = &ui.Transition{Animation: hoverAnim, Colors: true, Pose: true}
	hoverColorTransition   = &ui.Transition{Animation: hoverAnim, Colors: true}
	snappyPoseTransition   = &ui.Transition{Animation: ui.Snappy, Pose: true}
	snappyTransition       = &ui.Transition{Animation: ui.Snappy, Colors: true, Pose: true}
	springSwitchTransition = &ui.Transition{Animation: springSwitch, Pose: true, Colors: true}

	modalTransitionNormal = &ui.Transition{
		Animation:    ui.Animation{Duration: 260 * time.Millisecond, Ease: easeOut},
		ExitDuration: 130 * time.Millisecond, ExitEase: easeStandard,
		Colors: true, Pose: true, Opacity: true, Shadow: true,
	}
	modalTransitionReduced = &ui.Transition{
		Animation:    ui.Animation{Duration: 180 * time.Millisecond, Ease: easeStandard, NonMotion: true},
		ExitDuration: 120 * time.Millisecond, ExitEase: easeStandard,
		Colors: true, Opacity: true,
	}
	backdropTransitionShared = &ui.Transition{
		Animation:    ui.Animation{Duration: 180 * time.Millisecond, Ease: easeStandard, NonMotion: true},
		ExitDuration: 140 * time.Millisecond, ExitEase: easeStandard,
		Colors: true, Opacity: true,
	}
)

func modalAttrs() []style.Attr {
	if c := ui.Current(); c != nil && ui.Untrack(func() bool { return c.Preferences().ReduceMotion }) {
		return []style.Attr{
			ui.Animate(modalTransitionReduced),
			style.Enter(style.Opacity(0)),
			style.Exit(style.Opacity(0)),
		}
	}
	return []style.Attr{
		ui.Animate(modalTransitionNormal),
		style.Enter(style.Y(10), style.Scale(0.98), style.Opacity(0)),
		style.Exit(style.Opacity(0)),
	}
}

func backdropAttrs() []style.Attr {
	return []style.Attr{
		ui.Animate(backdropTransitionShared),
		style.Enter(style.Opacity(0)),
		style.Exit(style.Opacity(0)),
	}
}
