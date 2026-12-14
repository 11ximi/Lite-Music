package app

import "log"

// setVolume 统一更新播放器和持久化设置，避免音量只在正常退出时才保存。
func (a *app) setVolume(v float64) {
	v = min(1, max(0, v))
	if a.volume > 0 {
		a.mutedFrom = a.volume
	}
	a.volume = v
	if a.sigUI.ready {
		a.sigUI.volumeSig.Set(a.volume)
	}
	// 滑杆绑定会先更新 volume；同时记住新的正值，降到零时仍能恢复。
	if a.volume > 0 {
		a.mutedFrom = a.volume
	}
	a.pl.SetVolume(a.volume)
	if a.settings.Volume != a.volume {
		a.settings.Volume = a.volume
		if err := a.settings.save(); err != nil {
			log.Print(Tf("Could not save volume: %s", err.Error()))
		}
	}
}

// toggleMute 在静音与静音前的音量之间切换。
func (a *app) toggleMute() {
	if a.volume > 0 {
		a.mutedFrom = a.volume
		a.setVolume(0)
	} else {
		v := a.mutedFrom
		if v <= 0 {
			v = 0.5
		}
		a.setVolume(v)
	}
}
