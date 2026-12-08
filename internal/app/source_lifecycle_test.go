package app

import "testing"

type closingSource struct {
	*fakeSource
	closed chan struct{}
}

func (s *closingSource) Close() error {
	s.closed <- struct{}{}
	return nil
}

// 停用音源和退出应用都要关闭音源，以取消未完成的网络请求。
func TestBuiltInSourcesCloseOnDisableAndExit(t *testing.T) {
	a := newTestApp()
	src := &closingSource{fakeSource: newFakeSource("closing"), closed: make(chan struct{}, 2)}
	lib := addFake(a, src)
	a.setSourceEnabled(lib, false)
	wait(t, src.closed, "closing disabled source")
	a.closeSources()
	select {
	case <-src.closed:
	default:
		t.Fatal("exit did not close the disabled source")
	}
}
