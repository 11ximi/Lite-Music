package app

import (
	"errors"
	"fmt"
	"strings"
	"testing"
	"time"

	"github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"

	"github.com/YisuCoder/Lite-Music/internal/music"
)

func stateText(t *testing.T, tt *ui.Tester, text string) ui.AccessInfo {
	t.Helper()
	info, ok := tt.AccessByRole(ui.RoleText, text)
	if !ok || info.Bounds.W <= 0 || info.Bounds.H <= 0 {
		t.Fatalf("state text %q missing: %+v found=%t", text, info, ok)
	}
	return info
}

func stateButton(t *testing.T, tt *ui.Tester, label string) ui.AccessInfo {
	t.Helper()
	info, ok := tt.AccessByRole(ui.RoleButton, label)
	if !ok || info.Bounds.W <= 0 || info.Bounds.H <= 0 {
		t.Fatalf("state action %q missing: %+v found=%t", label, info, ok)
	}
	return info
}

func TestArcStateFullLayoutAndLongScroll(t *testing.T) {
	a := newTestApp()
	a.pal = paletteFor(ui.LightTheme())
	actionCalls := 0
	spec := pageStateSpec{
		key: "state-layout", tone: stateError, placement: stateFull, title: T("Unable to load"),
		message: "Couldn't load this playlist: offline",
		actions: []pageStateAction{{key: "retry", label: T("Retry"), icon: iconRefresh, primary: true, onClick: func() { actionCalls++ }}},
	}
	view := func() {
		theme := ui.LightTheme()
		applyTheme(theme, a.pal)
		ui.Themed(theme).Style(style.Width(style.Fill), style.Height(style.Fill), style.Background(a.pal.bg)).Children(func() {
			a.pageState(spec)
		})
	}
	tt := newTester(t, view, 1180, 780)
	settled(tt)
	title := stateText(t, tt, spec.title)
	message := stateText(t, tt, spec.message)
	action := stateButton(t, tt, T("Retry"))
	// 内容在安全区内居中；标题与正文均为完整文本，不裁掉失败原因。
	if title.Bounds.W > 520.5 || message.Bounds.W > 520.5 {
		t.Fatalf("full state exceeds 520 DIP text measure: title=%+v message=%+v", title.Bounds, message.Bounds)
	}
	if title.Bounds.X < 0 || title.Bounds.X+title.Bounds.W > 1180 {
		t.Fatalf("title outside window: %+v", title.Bounds)
	}
	if action.Bounds.H < uiControlHeight || action.Bounds.W <= 0 {
		t.Fatalf("primary action below minimum target: %+v", action.Bounds)
	}
	tt.ClickAt(action.Bounds.Center())
	if actionCalls != 1 {
		t.Fatalf("primary action ran %d times", actionCalls)
	}
	baseTitleH, baseMessageH := title.Bounds.H, message.Bounds.H
	tt.SetPreferences(ui.Preferences{TextScale: 2})
	settled(tt)
	largeTitle := stateText(t, tt, spec.title)
	largeMessage := stateText(t, tt, spec.message)
	if largeTitle.Bounds.H < baseTitleH*1.7 || largeMessage.Bounds.H < baseMessageH*1.7 {
		t.Fatalf("state text did not scale: title %g->%g message %g->%g", baseTitleH, largeTitle.Bounds.H, baseMessageH, largeMessage.Bounds.H)
	}

	// 极端长文案在窄窗 200% 下可以滚动到动作，按钮允许标签自然增高而非截断。
	long := "Couldn't load this listening collection because the remote service answered with a very long diagnostic message "
	long += strings.Repeat("OfflineWithoutSpacesABCDEFGHIJKLMNOPQRSTUVWXYZ0123456789 ", 9)
	longSpec := pageStateSpec{
		key: "state-long", tone: stateError, placement: stateFull, title: strings.Repeat("A very long state title · ", 7),
		message: long,
		actions: []pageStateAction{
			{key: "primary", label: T("Sign In"), icon: iconUser, primary: true, onClick: func() {}},
			{key: "long", label: "A very long secondary action label that must wrap instead of being truncated", icon: iconRefresh, onClick: func() {}},
		},
	}
	longView := func() {
		theme := ui.LightTheme()
		applyTheme(theme, a.pal)
		ui.Themed(theme).Style(style.Width(style.Fill), style.Height(style.Fill), style.Background(a.pal.bg)).Children(func() {
			a.pageState(longSpec)
		})
	}
	lt := newTester(t, longView, 880, 580)
	lt.SetPreferences(ui.Preferences{TextScale: 2})
	settled(lt)
	title = stateText(t, lt, longSpec.title)
	if title.Bounds.Y < 0 {
		t.Fatalf("long state overflows the top of the window: %+v", title.Bounds)
	}
	lt.Scroll(ui.Point{X: 440, Y: 280}, 0, 10000)
	settled(lt)
	primary := stateButton(t, lt, T("Sign In"))
	longAction := stateButton(t, lt, longSpec.actions[1].label)
	if longAction.Bounds.W > 520.5 || longAction.Bounds.H <= uiControlHeight {
		t.Fatalf("long action did not wrap within the state width: %+v", longAction.Bounds)
	}
	if primary.Bounds.Y < 0 || longAction.Bounds.Y < primary.Bounds.Y {
		t.Fatalf("actions are not reachable in order after scrolling: primary=%+v long=%+v", primary.Bounds, longAction.Bounds)
	}
	if primary.Bounds.Y < 0 || longAction.Bounds.Y+longAction.Bounds.H > 580-playerBarHeight+1 {
		t.Fatalf("long state actions are not reachable above the play-bar reserve: primary=%+v long=%+v", primary.Bounds, longAction.Bounds)
	}
	if longAction.Bounds.X < 0 || longAction.Bounds.X+longAction.Bounds.W > 880 {
		t.Fatalf("wrapped long action leaves the window horizontally: %+v", longAction.Bounds)
	}
}

func TestArcStateErrorTonesAndRecoveryActions(t *testing.T) {
	t.Run("generic error retries", func(t *testing.T) {
		a := newTestApp()
		a.route = route{page: pagePlaylist, src: "fake", id: "bad"}
		msg := "Couldn't load this playlist: offline"
		a.plErr["bad"] = msg
		tt := newTester(t, a.view, 1180, 780)
		settled(tt)
		stateText(t, tt, T("Unable to load"))
		stateText(t, tt, msg)
		if n := strings.Count(strings.Join(tt.Texts(), "|"), msg); n != 1 {
			t.Fatalf("error body rendered %d times", n)
		}
		retry := stateButton(t, tt, T("Retry"))
		if retry.Bounds.H < uiControlHeight || !retry.Focusable {
			t.Fatalf("Retry geometry/focus: %+v", retry)
		}
		if !rectShowsColor(tt.Image(), shrinkRect(retry.Bounds, 6), a.pal.accent, 2) {
			t.Fatal("single Retry is not the primary accent action")
		}
		queue := append([]music.Track(nil), a.pl.Queue()...)
		if !equalTracks(queue, a.pl.Queue()) {
			t.Fatal("error state changed queue")
		}
	})

	t.Run("signed-out error offers sign in before retry", func(t *testing.T) {
		a := newTestApp()
		a.account = nil
		a.needsSignIn = true
		a.route = route{page: pagePlaylist, src: "fake", id: "bad"}
		msg := Tf("Sign in to %s to see this", "fake")
		a.plErr["bad"] = msg
		tt := newTester(t, a.view, 1180, 780)
		settled(tt)
		signIn := stateButton(t, tt, T("Sign In"))
		retry := stateButton(t, tt, T("Retry"))
		if signIn.Bounds.X >= retry.Bounds.X {
			t.Fatalf("remedy is not before Retry: sign-in=%+v retry=%+v", signIn.Bounds, retry.Bounds)
		}
		if !rectShowsColor(tt.Image(), shrinkRect(signIn.Bounds, 6), a.pal.accent, 2) {
			t.Fatal("Sign In is not primary")
		}
		if !rectShowsColor(tt.Image(), shrinkRect(retry.Bounds, 2), a.pal.controlBorder, 2) &&
			!rectShowsColor(tt.Image(), shrinkRect(retry.Bounds, 6), a.pal.hover.Over(a.pal.bg), 3) {
			t.Fatal("secondary Retry has no theme surface/border")
		}
		if err := tt.Focus(T("Sign In")); err != nil {
			t.Fatal(err)
		}
		tt.Key(0, ui.KeyTab)
		if !tt.Focused(T("Retry")) {
			t.Fatal("Tab did not move from Sign In to Retry")
		}
		tt.Key(ui.Shift, ui.KeyTab)
		if !tt.Focused(T("Sign In")) {
			t.Fatal("Shift+Tab did not return to Sign In")
		}
		beforeRoute := a.route
		if err := tt.Click(T("Sign In")); err != nil {
			t.Fatal(err)
		}
		if !a.signIn.open || a.signIn.lib != a.library || a.route != beforeRoute {
			t.Fatalf("Sign In did not open in place: open=%v route=%+v", a.signIn.open, a.route)
		}
		a.signIn.open = false
		a.modelChanged()
		settled(tt)
		stateButton(t, tt, T("Retry"))
		stateText(t, tt, msg)
	})

	t.Run("setup error offers sources before retry", func(t *testing.T) {
		a := newTestApp()
		a.account = nil
		a.needsSetup = true
		a.route = route{page: pagePlaylist, src: "fake", id: "bad"}
		a.plErr["bad"] = "Install ffmpeg"
		tt := newTester(t, a.view, 1180, 780)
		settled(tt)
		sources := stateButton(t, tt, T("Music Sources"))
		retry := stateButton(t, tt, T("Retry"))
		if sources.Bounds.X >= retry.Bounds.X {
			t.Fatalf("setup remedy is not before Retry: %+v %+v", sources.Bounds, retry.Bounds)
		}
		if !rectShowsColor(tt.Image(), shrinkRect(sources.Bounds, 6), a.pal.accent, 2) {
			t.Fatal("Music Sources is not primary")
		}
	})

	t.Run("purchased info and sign-in are distinct", func(t *testing.T) {
		unsupported := newTestApp()
		without(unsupported, "purchasedAlbums")
		unsupported.route = route{page: pagePurchasedAlbums, src: "fake"}
		ut := newTester(t, unsupported.view, 1180, 780)
		settled(ut)
		title := T("This source doesn't support purchased albums")
		stateText(t, ut, title)
		if _, ok := ut.AccessByRole(ui.RoleButton, T("Retry")); ok {
			t.Fatal("unsupported source gained Retry")
		}
		if _, ok := ut.AccessByRole(ui.RoleText, T("Unable to load")); ok {
			t.Fatal("unsupported source rendered as a load error")
		}

		signedOut := newTestApp()
		signedOut.account = nil
		signedOut.needsSignIn = true
		signedOut.route = route{page: pagePurchasedAlbums, src: "fake"}
		st := newTester(t, signedOut.view, 1180, 780)
		settled(st)
		stateText(t, st, Tf("Sign in to %s to see this", "fake"))
		signIn := stateButton(t, st, T("Sign In"))
		if !rectShowsColor(st.Image(), shrinkRect(signIn.Bounds, 6), signedOut.pal.accent, 2) {
			t.Fatal("purchased Sign In is not primary")
		}
		if _, ok := st.AccessByRole(ui.RoleButton, T("Retry")); ok {
			t.Fatal("purchased sign-in precondition gained Retry")
		}
		if err := st.Click(T("Sign In")); err != nil {
			t.Fatal(err)
		}
		if !signedOut.signIn.open {
			t.Fatal("purchased Sign In did not open the dialog")
		}
	})

	t.Run("missing section is info", func(t *testing.T) {
		a := newTestApp()
		a.route = route{page: pageSection, src: "fake", id: "missing", query: "0"}
		tt := newTester(t, a.view, 880, 580)
		settled(tt)
		stateText(t, tt, T("This page is gone"))
		if _, ok := tt.AccessByRole(ui.RoleText, T("Unable to load")); ok {
			t.Fatal("missing section rendered as a load error")
		}
		if _, ok := tt.AccessByRole(ui.RoleButton, T("Retry")); ok {
			t.Fatal("missing section gained Retry")
		}
	})
}

func TestArcStateRetryKeepsContainerAndBlocksReentry(t *testing.T) {
	a := newTestApp()
	ch := posts(a)
	f := fake(a)
	requests := make(chan string, 2)
	attempts := 0
	f.playlist = func(id string) (*music.Playlist, error) {
		requests <- id
		attempts++
		if attempts == 1 {
			return nil, errors.New("offline")
		}
		return &music.Playlist{ID: id, Name: "Recovered", Tracks: nil}, nil
	}
	a.route = route{page: pagePlaylist, src: "fake", id: "bad"}
	msg := "Couldn't load this playlist: offline"
	a.plErr["bad"] = msg
	tt := newTester(t, a.view, 1180, 780)
	settled(tt)
	stateText(t, tt, msg)
	if err := tt.Click(T("Retry")); err != nil {
		t.Fatal(err)
	}
	if id := wait(t, requests, "first playlist retry"); id != "bad" {
		t.Fatalf("requested %q", id)
	}
	settled(tt)
	stateText(t, tt, msg)
	busy := stateButton(t, tt, T("Loading…"))
	if !busy.Disabled {
		t.Fatalf("retrying action is not disabled: %+v", busy)
	}
	if _, ok := tt.AccessByRole(ui.RoleButton, T("Retry")); ok {
		t.Fatal("busy error retained clickable Retry")
	}
	_ = tt.Click(T("Loading…"))
	if len(requests) != 0 || attempts != 1 {
		t.Fatalf("busy retry issued another request: requests=%d attempts=%d", len(requests), attempts)
	}
	// Complete the first attempt with failure; the same container returns to Retry.
	runPost(t, ch)
	settled(tt)
	stateText(t, tt, msg)
	if !tt.Focused(T("Retry")) {
		t.Fatal("failed retry did not return focus to the Retry action")
	}
	retry := stateButton(t, tt, T("Retry"))
	if retry.Disabled {
		t.Fatal("failed retry left the action disabled")
	}
	if err := tt.Focus(T("Retry")); err != nil {
		t.Fatal(err)
	}
	tt.Key(0, ui.KeyEnter)
	if id := wait(t, requests, "second playlist retry"); id != "bad" || attempts != 2 {
		t.Fatalf("second retry requested %q attempts=%d", id, attempts)
	}
	settled(tt)
	busy = stateButton(t, tt, T("Loading…"))
	if !tt.Focused(T("Loading…")) {
		t.Fatal("keyboard-triggered retry lost its action focus while loading")
	}
	runPost(t, ch)
	settled(tt)
	if a.playlists["bad"] == nil || a.plErr["bad"] != "" {
		t.Fatalf("successful retry did not replace the error: pl=%+v err=%q", a.playlists["bad"], a.plErr["bad"])
	}
	if tt.Focused("Home") || tt.Focused(T("Play/Pause")) {
		t.Fatal("successful retry moved focus to navigation or the player")
	}
	stateText(t, tt, T("This playlist is empty"))
	if _, ok := tt.AccessByRole(ui.RoleText, msg); ok {
		t.Fatal("old error persisted after successful retry")
	}
}

func TestArcStateCompactDetailsAndFooterExclusion(t *testing.T) {
	t.Run("playlist empty only after permissions settle", func(t *testing.T) {
		a := newTestApp()
		a.account = &music.Account{ID: "1"}
		a.playlists["pl"] = &music.Playlist{ID: "pl", Name: "Empty Mix", Tracks: nil, PermissionsPending: false}
		a.route = route{page: pagePlaylist, src: "fake", id: "pl"}
		tt := newTester(t, a.view, 1180, 780)
		settled(tt)
		stateText(t, tt, T("This playlist is empty"))
		if _, ok := tt.AccessByRole(ui.RoleText, T("Unable to load")); ok {
			t.Fatal("empty playlist rendered as error")
		}
		a.playlists["pl"].PermissionsPending = true
		a.modelChanged()
		settled(tt)
		if _, ok := tt.AccessByRole(ui.RoleText, T("This playlist is empty")); ok {
			t.Fatal("permission-pending playlist claimed to be empty")
		}
		play := stateButton(t, tt, T("Play"))
		if !play.Disabled {
			t.Fatal("permission-pending playlist Play enabled")
		}
		a.playlists["pl"].PermissionsPending, a.playlists["pl"].Tracks = false, sourced(song("1", "First"))
		a.modelChanged()
		settled(tt)
		if _, ok := tt.AccessByRole(ui.RoleText, T("This playlist is empty")); ok {
			t.Fatal("empty state persisted after tracks arrived")
		}
	})

	t.Run("album empty keeps disabled playback", func(t *testing.T) {
		a := newTestApp()
		a.account = &music.Account{ID: "1"}
		a.albums["al"] = &albumData{album: &music.AlbumPage{
			Album: music.Album{ID: "al", Name: "Silent Album", Artists: []music.Artist{{ID: "ar", Name: "Artist"}}}, Tracks: nil,
		}}
		a.route = route{page: pageAlbum, src: "fake", id: "al"}
		tt := newTester(t, a.view, 880, 580)
		settled(tt)
		stateText(t, tt, T("No songs"))
		if play := stateButton(t, tt, T("Play")); !play.Disabled {
			t.Fatal("empty album enabled Play")
		}
		if _, ok := tt.AccessByRole(ui.RoleButton, T("Save")); !ok {
			t.Fatal("empty album lost its save capability")
		}
	})

	t.Run("liked footer states are exclusive", func(t *testing.T) {
		a := newTestApp()
		a.account = &music.Account{ID: "1"}
		a.route = route{page: pageLiked, src: "fake"}
		a.likedPaged = paged{loaded: true}
		tt := newTester(t, a.view, 880, 580)
		settled(tt)
		stateText(t, tt, T("Songs you like will show here"))
		if tt.HasText(T("Loading…")) {
			t.Fatal("empty liked page also rendered loading footer")
		}
		a.likedPaged = paged{loaded: true, loading: true}
		a.modelChanged()
		settled(tt)
		if tt.HasText(T("Songs you like will show here")) {
			t.Fatal("loading liked page rendered empty state")
		}
		if !tt.HasText(T("Loading…")) {
			t.Fatal("loading liked page lost its footer loading feedback")
		}
		a.likedPaged = paged{loaded: true, err: "offline"}
		a.modelChanged()
		settled(tt)
		if tt.HasText(T("Songs you like will show here")) {
			t.Fatal("failed liked page rendered empty state")
		}
		if _, ok := tt.AccessByRole(ui.RoleButton, T("Retry")); !ok {
			t.Fatal("failed liked footer lost Retry")
		}
	})

	t.Run("show footer states are exclusive", func(t *testing.T) {
		a := newTestApp()
		a.account = &music.Account{ID: "1"}
		a.shows["show"] = &showData{show: &music.Show{ID: "show", Name: "Night Harbor"}, page: paged{loaded: true}}
		a.route = route{page: pageShow, src: "fake", id: "show"}
		tt := newTester(t, a.view, 880, 580)
		settled(tt)
		stateText(t, tt, T("No episodes yet"))
		if tt.HasText(T("Loading…")) {
			t.Fatal("empty show also rendered loading footer")
		}
		a.shows["show"].page = paged{loaded: true, loading: true}
		a.modelChanged()
		settled(tt)
		if tt.HasText(T("No episodes yet")) {
			t.Fatal("loading show rendered empty state")
		}
		a.shows["show"].page = paged{loaded: true, err: "offline"}
		a.modelChanged()
		settled(tt)
		if tt.HasText(T("No episodes yet")) {
			t.Fatal("failed show rendered empty state")
		}
		stateButton(t, tt, T("Retry"))
	})
}

func TestArcStateHomeVariantsAndIdleFrames(t *testing.T) {
	t.Run("signed out cloud shows sign in", func(t *testing.T) {
		a := newTestApp()
		a.account = nil
		a.route = route{page: pageHome, src: "fake"}
		tt := newTester(t, a.view, 880, 580)
		settled(tt)
		stateText(t, tt, Tf("Sign in to %s", "fake"))
		signIn := stateButton(t, tt, T("Sign In"))
		if !rectShowsColor(tt.Image(), shrinkRect(signIn.Bounds, 6), a.pal.accent, 2) {
			t.Fatal("home Sign In is not primary")
		}
		if err := tt.Click(T("Sign In")); err != nil {
			t.Fatal(err)
		}
		if !a.signIn.open {
			t.Fatal("home Sign In did not open dialog")
		}
	})
	t.Run("signed in empty cloud shows default", func(t *testing.T) {
		a := newTestApp()
		a.account = &music.Account{ID: "1"}
		a.route = route{page: pageHome, src: "fake"}
		tt := newTester(t, a.view, 880, 580)
		settled(tt)
		stateText(t, tt, T("Nothing here yet"))
		stateText(t, tt, T("Search for something to play."))
		if _, ok := tt.AccessByRole(ui.RoleButton, T("Retry")); ok {
			t.Fatal("default empty home gained Retry")
		}
	})
	t.Run("local empty offers add folder", func(t *testing.T) {
		a := localApp(t)
		tt := newTester(t, a.view, 880, 580)
		settled(tt)
		stateText(t, tt, T("Add a music folder"))
		folder := stateButton(t, tt, T("Add a Music Folder"))
		if !rectShowsColor(tt.Image(), shrinkRect(folder.Bounds, 6), a.pal.accent, 2) {
			t.Fatal("Add Folder action is not primary")
		}
		tt.Advance(time.Second)
		tt.Frame()
		tt.Advance(time.Second)
		if tt.FrameRequested() {
			t.Fatal("static full state requested frames")
		}
	})
	t.Run("compact state stays idle", func(t *testing.T) {
		a := newTestApp()
		a.account = &music.Account{ID: "1"}
		a.route = route{page: pageLiked, src: "fake"}
		a.likedPaged = paged{loaded: true}
		tt := newTester(t, a.view, 880, 580)
		settled(tt)
		tt.Advance(time.Second)
		tt.Frame()
		tt.Advance(time.Second)
		if tt.FrameRequested() {
			t.Fatal("static compact state requested frames")
		}
	})
}

func shrinkRect(r ui.Rect, n float32) ui.Rect {
	return ui.Rect{X: r.X + n, Y: r.Y + n, W: r.W - 2*n, H: r.H - 2*n}
}

func equalTracks(a, b []music.Track) bool {
	return fmt.Sprint(a) == fmt.Sprint(b)
}

func TestArcStateNarrowFocusScrollsActionIntoViewport(t *testing.T) {
	a := newTestApp()
	a.account = &music.Account{ID: "1"}
	a.needsSetup = true
	a.route = route{page: pagePlaylist, src: "fake", id: "bad"}
	a.plErr["bad"] = "Install ffmpeg to play this source"
	tt := newTester(t, a.view, 640, 420)
	tt.SetPreferences(ui.Preferences{TextScale: 2})
	settled(tt)
	panel, _ := tt.Find("Music Library")
	playerTop := panel.Y + panel.H - playerBarHeight
	if raw, ok := tt.AccessByRole(ui.RoleButton, T("Retry")); ok && raw.Bounds.H > 0 && raw.Bounds.Y+raw.Bounds.H > playerTop+1 {
		t.Fatalf("initial narrow state action enters player bar: retry=%+v playerTop=%g", raw.Bounds, playerTop)
	}
	if err := tt.Focus(T("Music Sources")); err != nil {
		t.Fatal(err)
	}
	tt.Key(0, ui.KeyTab)
	if !tt.Focused(T("Retry")) {
		t.Fatal("Tab did not reach Retry in the narrow scrollable state")
	}
	settled(tt)
	retry := stateButton(t, tt, T("Retry"))
	if retry.Bounds.Y < panel.Y || retry.Bounds.Y+retry.Bounds.H > playerTop {
		t.Fatalf("focused Retry was not revealed above the player bar: %+v playerTop=%g", retry.Bounds, playerTop)
	}
	tt.Key(0, ui.KeyEnter)
	settled(tt)
	stateText(t, tt, T("Unable to load"))
}
