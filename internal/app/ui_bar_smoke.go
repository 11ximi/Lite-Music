package app

import (
	"github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
	"math"
)

// drawBarSmoke is the bounded bottom-bar face of the saved Smoke preference.
// Other playback panes retain drawSmoke; this trail never leaves the slider.
func drawBarSmoke(p *ui.Painter, x, y float32, color style.Color, shown, volume float32) {
	const life = 0.6
	t := float64(p.Now().UnixMilli()) / 1000
	first := math.Floor(t / (life / 12))
	for j := range 12 {
		k := first - float64(j)
		age := float32(t - k*(life/12))
		if age < 0 || age > life {
			continue
		}
		f := age / life
		r := float32(1) + lineRandom(k, 1)*(1+volume)
		dx := 24 * f
		dy := (lineRandom(k, 2)*2 - 1) * (6 - r)
		alpha := float32(0.35) * (1 - f) * shown * (0.6 + 0.4*volume)
		p.Fill(ui.Rect{X: x - dx - r, Y: y + dy - r, W: 2 * r, H: 2 * r}, color.Alpha(alpha), r)
	}
}
