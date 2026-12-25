package app

import (
	"os"
	"path/filepath"
	"reflect"
	"testing"

	"github.com/egoist/mygo/ui"

	"github.com/11ximi/lite-music/internal/music"
)

// 折叠歌单分区仅隐藏本区行，不改变页面和队列，Enter 可恢复导航。
func TestSidebarPlaylistCollapse(t *testing.T) {
	for _, tc := range []struct {
		name, header, row, other string
		playlist                 string
	}{
		{"mine", "My Playlists", "睡前", "飙升榜", "11"},
		{"saved", "Saved Playlists", "飙升榜", "睡前", "20"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			a := editTestApp()
			a.playlists[tc.playlist] = &music.Playlist{ID: tc.playlist, Name: tc.row}
			a.pl.Cue(a.playlists["10"].Tracks)
			before := a.route
			tt := newTester(t, a.view, 1200, 800)
			tt.Frame()

			if err := tt.Click(tc.header); err != nil {
				t.Fatal(err)
			}
			tt.Frame()
			if _, ok := tt.Find(tc.row); ok {
				t.Error("the collapsed section still builds its playlist rows")
			}
			if _, ok := tt.Find(tc.other); !ok {
				t.Error("collapsing one section hid the other section's rows")
			}
			if a.route != before || len(a.pl.Queue()) != 2 || len(a.mine) != 2 || len(a.saved) != 1 {
				t.Error("collapsing the section changed the page, queue or playlists")
			}

			tt.Key(0, ui.KeyEnter)
			tt.Frame()
			if err := tt.Click(tc.row); err != nil {
				t.Fatalf("the restored playlist cannot be opened: %v", err)
			}
			tt.Frame()
			if a.route != (route{page: pagePlaylist, src: "fake", id: tc.playlist}) {
				t.Errorf("opened %+v, want playlist %s", a.route, tc.playlist)
			}
		})
	}
}

// 侧栏自定义面板按入口切换显隐，隐藏不改路由与页面内容，恢复默认还原全部入口。
func TestSidebarCustomizeVisibility(t *testing.T) {
	a := newTestApp()
	tt := newTester(t, a.view, 1200, 800)
	settled(tt)
	if _, ok := tt.AccessByRole(ui.RoleButton, "Liked Songs"); !ok {
		t.Fatal("Liked Songs nav entry missing")
	}
	trigger, ok := tt.AccessByRole(ui.RoleButton, T("Customize Sidebar"))
	if !ok || trigger.Expanded {
		t.Fatalf("customize trigger=%+v ok=%t", trigger, ok)
	}
	if err := tt.Click(T("Customize Sidebar")); err != nil {
		t.Fatal(err)
	}
	settled(tt)
	row, ok := tt.AccessByRole(ui.RoleMenuItemCheckBox, "Liked Songs")
	if !ok || !row.Checked {
		t.Fatalf("sidebar checklist row=%+v ok=%t", row, ok)
	}
	tt.ClickAt(row.Bounds.Center())
	settled(tt)
	if got := a.settings.SidebarHidden["fake"]; !reflect.DeepEqual(got, []string{"builtin:liked"}) {
		t.Fatalf("hidden entries=%v", got)
	}
	if _, ok := tt.AccessByRole(ui.RoleButton, "Liked Songs"); ok {
		t.Fatal("hidden nav entry still shown")
	}
	if _, ok := tt.AccessByRole(ui.RoleButton, "Saved Albums"); !ok {
		t.Fatal("hiding one entry hid others")
	}
	row, ok = tt.AccessByRole(ui.RoleMenuItemCheckBox, "Liked Songs")
	if !ok || row.Checked {
		t.Fatalf("toggled row did not stay in place: %+v ok=%t", row, ok)
	}
	if a.route.page != pageHome {
		t.Fatalf("hiding a nav entry changed route: %+v", a.route)
	}
	// 隐藏当前页面入口也不把用户赶离当前页。
	home, ok := tt.AccessByRole(ui.RoleMenuItemCheckBox, "Home")
	if !ok {
		t.Fatal("Home row missing")
	}
	tt.ClickAt(home.Bounds.Center())
	settled(tt)
	if a.route.page != pageHome {
		t.Fatalf("hiding current page changed route: %+v", a.route)
	}
	if _, ok := tt.AccessByRole(ui.RoleButton, "Home"); ok {
		t.Fatal("hidden Home entry still shown")
	}
	reset, ok := tt.AccessByRole(ui.RoleMenuItem, T("Restore Defaults"))
	if !ok || reset.Disabled {
		t.Fatalf("reset action=%+v ok=%t", reset, ok)
	}
	tt.ClickAt(reset.Bounds.Center())
	settled(tt)
	if len(a.settings.SidebarHidden) != 0 {
		t.Fatalf("reset left hidden entries: %v", a.settings.SidebarHidden)
	}
	for _, label := range []string{"Home", "Liked Songs"} {
		if _, ok := tt.AccessByRole(ui.RoleButton, label); !ok {
			t.Fatalf("reset did not restore %s", label)
		}
	}
	if reset, ok := tt.AccessByRole(ui.RoleMenuItem, T("Restore Defaults")); !ok || !reset.Disabled {
		t.Fatalf("reset should disable with nothing hidden: %+v ok=%t", reset, ok)
	}
	tt.Key(0, ui.KeyEscape)
	settled(tt)
	if trigger, ok := tt.AccessByRole(ui.RoleButton, T("Customize Sidebar")); !ok || trigger.Expanded {
		t.Fatalf("popover did not close on Escape: %+v ok=%t", trigger, ok)
	}
	// 键盘可打开面板、Tab 进入勾选行并用空格切换。
	if err := tt.Focus(T("Customize Sidebar")); err != nil {
		t.Fatal(err)
	}
	tt.Key(0, ui.KeyEnter)
	settled(tt)
	if trigger, ok := tt.AccessByRole(ui.RoleButton, T("Customize Sidebar")); !ok || !trigger.Expanded {
		t.Fatalf("keyboard did not open customizer: %+v ok=%t", trigger, ok)
	}
	tt.Key(0, ui.KeyTab)
	settled(tt)
	if !tt.Focused("Home") {
		t.Fatal("Tab did not enter the checklist rows")
	}
	tt.Key(0, ui.KeySpace)
	settled(tt)
	if got := a.settings.SidebarHidden["fake"]; !reflect.DeepEqual(got, []string{"builtin:home"}) {
		t.Fatalf("Space did not toggle the focused row: %v", got)
	}
	if _, ok := tt.AccessByRole(ui.RoleButton, "Home"); ok {
		t.Fatal("hidden entry still shown after keyboard toggle")
	}
	reset, ok = tt.AccessByRole(ui.RoleMenuItem, T("Restore Defaults"))
	if !ok || reset.Disabled {
		t.Fatalf("reset action after keyboard toggle=%+v ok=%t", reset, ok)
	}
	tt.ClickAt(reset.Bounds.Center())
	settled(tt)
	if len(a.settings.SidebarHidden) != 0 {
		t.Fatalf("keyboard test reset left hidden entries: %v", a.settings.SidebarHidden)
	}
	tt.Key(0, ui.KeyEscape)
	settled(tt)
}

// 隐藏偏好按音源隔离：在一个音源隐藏入口不影响其它音源的侧栏。
func TestSidebarCustomizePerSource(t *testing.T) {
	a := newTestApp()
	second := newFakeSource("second")
	second.info.Navigation = []music.NavItem{{Builtin: "home"}, {Builtin: "liked"}, {Builtin: "shows"}}
	addFake(a, second)
	tt := newTester(t, a.view, 1200, 800)
	settled(tt)
	if err := tt.Click(T("Customize Sidebar")); err != nil {
		t.Fatal(err)
	}
	settled(tt)
	row, ok := tt.AccessByRole(ui.RoleMenuItemCheckBox, "Liked Songs")
	if !ok {
		t.Fatal("Liked Songs row missing")
	}
	tt.ClickAt(row.Bounds.Center())
	settled(tt)
	tt.Key(0, ui.KeyEscape)
	settled(tt)
	if got := a.settings.SidebarHidden; !reflect.DeepEqual(got, map[string][]string{"fake": {"builtin:liked"}}) {
		t.Fatalf("hidden map=%v", got)
	}
	a.switchSource("second")
	settled(tt)
	if _, ok := tt.AccessByRole(ui.RoleButton, "Liked Songs"); !ok {
		t.Fatal("second source inherited the first source's hidden entry")
	}
	if _, ok := a.settings.SidebarHidden["second"]; ok {
		t.Fatalf("second source gained hidden entries: %v", a.settings.SidebarHidden)
	}
	a.switchSource("fake")
	settled(tt)
	if _, ok := tt.AccessByRole(ui.RoleButton, "Liked Songs"); ok {
		t.Fatal("first source's hidden entry was not restored on switch back")
	}
}

// 侧栏隐藏偏好写入设置文件后原样加载，旧文件缺失该字段时默认全部显示。
func TestSidebarHiddenSettingsPersist(t *testing.T) {
	path := filepath.Join(t.TempDir(), "settings.json")
	raw := `{"version":4,"sidebarHidden":{"netease":["browse:charts","builtin:liked"]}}`
	if err := os.WriteFile(path, []byte(raw), 0o600); err != nil {
		t.Fatal(err)
	}
	got := loadSettingsAt(path)
	want := map[string][]string{"netease": {"browse:charts", "builtin:liked"}}
	if !reflect.DeepEqual(got.SidebarHidden, want) {
		t.Fatalf("loaded hidden=%v want=%v", got.SidebarHidden, want)
	}
	if err := got.save(); err != nil {
		t.Fatal(err)
	}
	if reload := loadSettingsAt(path); !reflect.DeepEqual(reload.SidebarHidden, want) {
		t.Fatalf("reloaded hidden=%v want=%v", reload.SidebarHidden, want)
	}
	legacy := filepath.Join(t.TempDir(), "settings.json")
	if err := os.WriteFile(legacy, []byte(`{"version":3}`), 0o600); err != nil {
		t.Fatal(err)
	}
	if old := loadSettingsAt(legacy); len(old.SidebarHidden) != 0 {
		t.Fatalf("legacy settings hid entries: %v", old.SidebarHidden)
	}
}

// 两个分区均折叠时，加号仍打开命名框且不展开分区。
func TestNewPlaylistInCollapsedSidebar(t *testing.T) {
	a := editTestApp()
	tt := newTester(t, a.view, 1200, 800)
	tt.Frame()
	for _, header := range []string{"My Playlists", "Saved Playlists"} {
		if err := tt.Click(header); err != nil {
			t.Fatal(err)
		}
		tt.Frame()
	}
	if !a.mineCollapsed || !a.savedCollapsed {
		t.Fatal("the sections did not collapse independently")
	}
	if err := tt.Click("New Playlist"); err != nil {
		t.Fatal(err)
	}
	tt.Frame()
	if !a.naming.open {
		t.Error("the plus did not open the naming dialog")
	}
	if !a.mineCollapsed || !a.savedCollapsed {
		t.Error("the plus also toggled a playlist section")
	}
}
