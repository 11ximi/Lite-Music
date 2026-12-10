//go:build !windows

package app

import (
	"runtime"

	"github.com/egoist/mygo"
)

func mainWindowMaterial() mygo.Vibrancy {
	return windowMaterial(runtime.GOOS, 0)
}
