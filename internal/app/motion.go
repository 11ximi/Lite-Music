package app

import (
	"time"

	"github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
)

var (
	easeStandard = ui.CubicBezier(0.2, 0.7, 0.2, 1)
	easeOut      = ui.CubicBezier(0.16, 1, 0.3, 1)
	hoverAnim    = ui.Animation{Duration: 150 * time.Millisecond, Ease: easeStandard}
	springSwitch = ui.Animation{Spring: ui.SpringOptions{Duration: 350 * time.Millisecond, Bounce: 0.15}}
)

func modalAttrs() []style.Attr {
	return []style.Attr{
		ui.Animate(&ui.Transition{
			Animation:    ui.Animation{Duration: 260 * time.Millisecond, Ease: easeOut},
			ExitDuration: 130 * time.Millisecond, ExitEase: easeStandard,
			Colors: true, Pose: true, Opacity: true, Shadow: true,
		}),
		style.Enter(style.Y(10), style.Scale(0.98), style.Opacity(0)),
		style.Exit(style.Opacity(0)),
	}
}

func backdropAttrs() []style.Attr {
	return []style.Attr{
		ui.Animate(&ui.Transition{
			Animation:    ui.Animation{Duration: 180 * time.Millisecond, Ease: easeStandard},
			ExitDuration: 140 * time.Millisecond, ExitEase: easeStandard,
			Colors: true, Opacity: true,
		}),
		style.Enter(style.Opacity(0)),
		style.Exit(style.Opacity(0)),
	}
}
