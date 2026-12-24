package app

import (
	"fmt"
	"reflect"
	"runtime"
	"slices"
	"strings"
	"time"

	"github.com/egoist/mygo"
	"github.com/egoist/mygo/plugins/glass"
	"github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"

	"github.com/11ximi/lite-music/internal/i18n"
	"github.com/11ximi/lite-music/internal/local"
)

// openSettings 在主窗口内打开居中设置弹窗；重复调用只刷新缓存与当前页状态。
func (a *app) openSettings() {
	a.measureCache()
	a.showMain()
	if a.settingsOpen {
		a.dialogsChanged()
		a.redraw()
		return
	}
	a.settingsOpen = true
	if a.settingsPage == "shortcuts" && len(a.globalShortcutFailed) > 0 && !a.shortcutRecording() {
		a.applyGlobalShortcuts()
		a.settingsShortcutSeen = false
	}
	a.dialogsChanged()
	a.redraw()
}

// closeSettings 关闭设置弹窗并清理只在设置视口内有效的临时状态。
func (a *app) closeSettings() {
	if !a.settingsOpen {
		return
	}
	a.settingsOpen = false
	a.settingsToastH = 0
	if a.settingsQuery != "" {
		a.settingsQuery = ""
		if a.settingsQuerySig != nil && a.settingsQuerySig.Peek() != "" {
			a.settingsQuerySig.Set("")
		}
	}
	if a.signIn.inSettings {
		a.signIn.open = false
	}
	a.endShortcutRecording(true)
	a.settingsToast, a.settingsToastErr = "", false
	a.dialogsChanged()
	a.modelChanged()
	a.redraw()
}

// openSourceSettings 打开设置中的内置音源页。
func (a *app) openSourceSettings() {
	a.settingsPage = "sources"
	a.setSettingsQuery("")
	a.openSettings()
	a.redraw()
}

// saveSettings 保存设置并在失败时通过当前界面的 Toast 反馈，避免只改内存
// 而用户不知道重启后会丢失。成功时清除之前的保存错误。
func (a *app) saveSettings() bool {
	if err := a.settings.save(); err != nil {
		a.settingsSaveErr = err.Error()
		msg := Tf("Couldn't save settings: %s", err)
		if a.settingsOpen {
			a.showSettingsToast(msg, true)
		} else {
			a.showToast(msg, true)
		}
		return false
	}
	a.settingsSaveErr = ""
	return true
}

// changed 应用并保存设置。
func (a *app) changed() {
	if err := a.settings.save(); err != nil {
		a.settingsSaveErr = err.Error()
		a.showSettingsToast(Tf("Couldn't save settings: %s", err), true)
	} else {
		a.settingsSaveErr = ""
	}
	a.settings.applyAppearance()
	if a.notch != nil {
		a.notch.setEnabled(a.settings.Notch)
	}
	// 主题预设的 Opaque 标记也会改变窗口材质，设置变化时统一重新应用。
	a.applyWindowMaterial()
	if a.lyricsWin != nil {
		// 置顶和全屏避让在歌词窗口打开时立即生效。
		a.desktopApplyTop()
		a.desktopForegroundChanged()
	}
	a.redraw()
}

// settingsFooterStatus summarizes persisted settings and unresolved shortcut
// conflicts so the footer never claims success while a global shortcut failed.
func (a *app) settingsFooterStatus() string {
	a.watchModel()
	if a.settingsSaveErr != "" {
		return T("Couldn't save settings")
	}
	if n := len(a.globalShortcutFailed); n > 0 {
		if n == 1 {
			return T("1 shortcut not applied")
		}
		return Tf("%d shortcuts not applied", n)
	}
	return ""
}

// systemLanguages 可由测试替换。
var systemLanguages = func() []string { return mygo.App.PreferredLanguages() }

// setLanguage 更新后续视图，并重建菜单及音源生成的本地化内容。
func (a *app) setLanguage(code string) {
	a.settings.Language = code
	i18n.SetLanguage(i18n.Resolve(code, systemLanguages()))
	a.changed()
	if a.win != nil {
		a.setMenu()
		a.refreshTray()
	}
	if lib := a.libOf(local.ID); lib != nil {
		a.libraryChanged(lib)
	}
	// 内置在线音源也会生成翻译后的标题，切换语言后重新加载。
	for _, lib := range a.allLibs {
		if lib.id == local.ID {
			continue
		}
		if lib == a.library {
			a.libraryChanged(lib)
		} else {
			lib.started = false
		}
	}
}

// settingsSelectBase keeps MyGo's native select trigger, keyboard and
// accessibility behavior while giving the option popup the shared glass
// panel: a frosted backdrop under the theme raised tint, or the opaque
// raised surface when glass is off.
func (a *app) settingsSelectBase(c *ui.Context, key, label string, names []string, chosen *ui.Signal[string], width style.Attr, onPick func(int)) {
	sel := ui.SelectBase(chosen)
	sel.Trigger.Key(key).Label(label).BaseStyle(style.Of(
		style.Direction(style.Horizontal), style.Align(style.Center), style.Justify(style.SpaceBetween),
		style.Gap(6), style.NoShrink(true), style.MinWidth(140),
		style.Padding(6, 14), style.Radius(uiControlRadius),
		style.Background(style.Palette.Surface), style.BorderWidth(1), style.BorderColor(style.Palette.Border),
		style.Hover(style.Background(style.Palette.SurfaceHover)),
		style.Pressed(style.Background(style.Palette.SurfacePressed)),
	)).Style(width, style.FontSize(libraryTextSize(13)),
		ui.Animate(hoverColorTransition))
	sel.Trigger.Children(func() {
		ui.Text(func() string { return chosen.Get() }).Style(style.SingleLine(true))
		ui.Icon(iconDown).Style(style.Width(13), style.Height(13), style.NoShrink(true),
			style.TextColor(func() style.Color { return a.uiPalette(c).muted }))
	})
	if onPick != nil {
		sel.Trigger.OnChange(func() {
			v := chosen.Peek()
			for i, name := range names {
				if name == v {
					onPick(i)
					return
				}
			}
		})
	}
	popupScroll := ui.NewScrollState()
	sel.Popup(func(panel ui.Element) {
		p := ui.Untrack(func() palette { return a.uiPalette(c) })
		panel.Label(label).TrackScroll(popupScroll).KeepScrollbars(true).ScrollbarAxes(false, true).Style(
			style.Padding(5), style.Gap(1), style.MinWidth(150),
			style.MaxHeight(popoverFont(c, 280)), style.Overflow(style.Scroll),
			style.Radius(uiPanelRadius), style.BorderWidth(1), style.BorderColor(p.controlBorder),
			style.Background(p.raised), style.Shadow(popoverShadow(p)),
		)
		panel.MaterialFunc(a.floatingGlassMaterial(c, func() palette { return a.uiPalette(c) }))
		for _, name := range names {
			name := name
			item := sel.Item(name).Label(name).FocusRing(false).Style(
				style.MinHeight(30), style.Padding(0, 8), style.Gap(8), style.Radius(8), style.Align(style.Center),
				ui.Animate(hoverColorTransition),
				style.Dynamic(func() style.Attr {
					q := a.uiPalette(c)
					return style.Of(
						style.Hover(style.Background(q.hover)),
						style.Pressed(style.Background(q.press)),
						style.Focused(style.Background(q.selected)),
						style.FocusVisible(style.Background(q.selected)),
						style.Checked(style.Background(q.selected)),
						style.TextColor(q.text),
					)
				}),
			)
			item.Children(func() {
				ui.Text(func() string {
					if chosen.Get() == name {
						return "✓"
					}
					return ""
				}).Style(style.Width(12), style.NoShrink(true), style.FontSize(libraryTextSize(12)),
					style.TextColor(func() style.Color { return a.uiPalette(c).muted }))
				ui.Text(name).Style(style.FontSize(libraryTextSize(13)), style.SingleLine(true), style.Shrink(1), style.MinWidth(0))
			})
		}
	})
}

// choiceNames binds a select to translated option names, sized to the longest
// option so a longer choice is not cut off and changing it does not move rows.
func (a *app) choiceNames(key, label string, names []string, atFn func() int, onChange func(int)) {
	c := ui.Current()
	chosen := ui.NewSignal(names[max(atFn(), 0)])
	ui.Watch(func() int {
		a.watchModel()
		return atFn()
	}, func(idx, _ int) {
		if idx >= 0 && idx < len(names) && chosen.Peek() != names[idx] {
			chosen.Set(names[idx])
		}
	})
	a.settingsSelectBase(c, key, label, names, chosen,
		a.settingsControlWidthAttr(c, settingsRowRegular, settingsChoiceWidthFn(names)), onChange)
}

// choice translates option labels and binds the select.
func (a *app) choice(key, label string, labels []string, atFn func() int, onChange func(int)) {
	names := make([]string, len(labels))
	for i, l := range labels {
		names[i] = T(l)
	}
	a.choiceNames(key, label, names, atFn, onChange)
}

func (a *app) choiceRow(row settingsRow, title, desc, key, label string, labels []string, atFn func() int, onChange func(int)) {
	names := make([]string, len(labels))
	for i, l := range labels {
		names[i] = T(l)
	}
	row(title, desc, func() { a.choiceNames(key, label, names, atFn, onChange) }, settingsRowPreferred(settingsChoiceWidthFn(names)))
}

// settingsSwitch 绑定一个独立开关，使用 lite-wsl 的弹簧滑块和轨道颜色过渡，
// 不重复渲染行左侧已有的文字标签。
func (a *app) settingsSwitch(pal *ui.Signal[palette], key, label string, get func() bool, disabled func() bool, onChange func(bool)) {
	on := ui.NewSignal(get())
	ui.Watch(func() bool {
		a.watchModel()
		return get()
	}, func(v, _ bool) {
		if on.Peek() != v {
			on.Set(v)
		}
	})
	b := ui.ButtonBase().Key(key).Role(ui.RoleSwitch).Label(label).Checked(on).Style(
		style.Width(36), style.Height(22), style.Radius(999), style.NoShrink(true),
		style.Align(style.Center), style.Justify(style.Start), style.Padding(0),
		ui.Animate(hoverTransition),
		style.Dynamic(func() style.Attr {
			p := pal.Get()
			track := p.controlBorder
			border := p.hairline
			if on.Get() {
				track = p.accent
				border = p.accent
			} else if p.dark {
				track = p.surface.Mix(p.text, 0.16)
				border = p.controlBorder
			}
			return style.Of(
				style.Background(track), style.BorderWidth(1), style.BorderColor(border),
				style.Hover(style.BorderColor(p.focus)), style.FocusVisible(style.BorderColor(p.focus)),
			)
		}),
	)
	if disabled != nil {
		b.Disabled(func() bool {
			a.watchModel()
			return disabled()
		}).AccessDisabled(func() bool {
			a.watchModel()
			return disabled()
		})
	}
	b.Children(func() {
		ui.Box().Style(
			style.Width(18), style.Height(18), style.Radius(999),
			style.Background(style.RGB(255, 255, 255)),
			style.Shadow(style.BoxShadow{X: 0, Y: 1, Blur: 3, Spread: 0, Color: style.RGBA(0, 0, 0, 0.25)}),
			style.X(func() float32 {
				if on.Get() {
					return 16
				}
				return 2
			}),
			ui.Animate(springSwitchTransition),
		)
	})
	b.OnClick(func() {
		if disabled != nil && disabled() {
			return
		}
		next := !on.Peek()
		on.Set(next)
		onChange(next)
		// 外部写入失败时立即回到实际状态，避免开关停在未生效的位置。
		if applied := get(); applied != next {
			on.Set(applied)
		}
	})
}

// settingsBlock 为其他设置内容提供搜索文本。
type settingsBlock func(text string, draw func())

// settingsSection 通过分组、设置行和自定义块描述页面，搜索时可遍历而不绘制。
type settingsSection struct {
	id, title string
	icon      func() *ui.SVG
	build     func(p *settingsPageBuilder)
	plain     bool // 内容本身是卡片列表，不再套一层分组
}

type settingsItemKind uint8

const (
	settingsItemRow settingsItemKind = iota
	settingsItemBlock
)

type settingsItem struct {
	kind    settingsItemKind
	label   string
	desc    string
	search  string
	control func()
	options []settingsRowOption
	draw    func()
}

type settingsPartKind uint8

const (
	settingsPartGroup settingsPartKind = iota
	settingsPartNote
)

type settingsPart struct {
	kind     settingsPartKind
	title    string
	implicit bool
	items    []settingsItem
}

type settingsSectionContent struct {
	parts []settingsPart
}

type settingsGroup struct {
	part *settingsPart
}

func (g settingsGroup) row(label, desc string, control func(), options ...settingsRowOption) {
	g.part.items = append(g.part.items, settingsItem{
		kind: settingsItemRow, label: label, desc: desc, control: control, options: options,
	})
}

func (g settingsGroup) block(text string, draw func()) {
	g.part.items = append(g.part.items, settingsItem{kind: settingsItemBlock, search: text, draw: draw})
}

type settingsPageBuilder struct {
	content  *settingsSectionContent
	implicit int
}

func newSettingsPageBuilder(content *settingsSectionContent) *settingsPageBuilder {
	return &settingsPageBuilder{content: content, implicit: -1}
}

func (p *settingsPageBuilder) activeGroup() *settingsPart {
	if p.implicit >= 0 && p.implicit < len(p.content.parts) {
		return &p.content.parts[p.implicit]
	}
	p.content.parts = append(p.content.parts, settingsPart{kind: settingsPartGroup, implicit: true})
	p.implicit = len(p.content.parts) - 1
	return &p.content.parts[p.implicit]
}

// group 追加一张带小标题的卡片；所有行和块在组内共享分隔线。
func (p *settingsPageBuilder) group(title string, build func(g settingsGroup)) {
	part := settingsPart{kind: settingsPartGroup, title: title}
	build(settingsGroup{part: &part})
	p.content.parts = append(p.content.parts, part)
	p.implicit = -1
}

func (p *settingsPageBuilder) row(label, desc string, control func(), options ...settingsRowOption) {
	settingsGroup{part: p.activeGroup()}.row(label, desc, control, options...)
}

func (p *settingsPageBuilder) block(text string, draw func()) {
	settingsGroup{part: p.activeGroup()}.block(text, draw)
}

// note 在卡片外放说明文字，不占用设置卡片的分隔线。
func (p *settingsPageBuilder) note(text string, draw func()) {
	p.content.parts = append(p.content.parts, settingsPart{
		kind: settingsPartNote, items: []settingsItem{{kind: settingsItemBlock, search: text, draw: draw}},
	})
	p.implicit = -1
}

func collectSettingsContent(sec settingsSection) *settingsSectionContent {
	content := &settingsSectionContent{}
	if sec.build != nil {
		sec.build(newSettingsPageBuilder(content))
	}
	return content
}

func settingsItemMatches(query string, item settingsItem) bool {
	if item.kind == settingsItemRow {
		return settingsMatch(query, item.label, item.desc)
	}
	return settingsMatch(query, item.search)
}

// settingsMatch 使用已转小写的查询匹配任一文本。
func settingsMatch(query string, texts ...string) bool {
	for _, t := range texts {
		if strings.Contains(strings.ToLower(t), query) {
			return true
		}
	}
	return false
}

func (a *app) settingsView() {
	a.settingsBody(true)
}

// settingsModal 把设置面板作为主窗口内的居中模态打开；遮罩、圆角与阴影
// 参考 lite-wsl 的双栏设置弹窗，关闭时回到原来的播放页面。

func (a *app) settingsPanelHeight(c *ui.Context) float32 {
	h := c.Size().Get().Height
	if a.settingsOpen {
		return max(0, min(float32(600), max(float32(420), h-60), h*0.88))
	}
	return max(0, h)
}

// settingsToastAnchors 让设置 Toast 始终落在模态右侧内容区内；
// 独立渲染设置视图时画布本身就是面板，因此直接按画布边缘定位。
func (a *app) settingsToastAnchors(c *ui.Context) (left, right, bottom float32) {
	size := c.Size().Get()
	if !a.settingsOpen {
		return a.settingsSidebarWidth(c) + 16, 16, 34 + 16
	}
	w, h := a.settingsPanelWidth(c), a.settingsPanelHeight(c)
	x := max(0, (size.Width-w)/2)
	y := max(0, (size.Height-h)/2)
	return x + a.settingsSidebarWidth(c) + 16, (size.Width - x - w) + 16, (size.Height - y - h) + 34 + 16
}

func (a *app) settingsModal() {
	c := ui.Current()
	open := ui.NewSignal(a.settingsOpen)
	ui.Watch(func() bool {
		a.watchDialogs()
		return a.settingsOpen
	}, func(next, _ bool) {
		if open.Peek() != next {
			open.Set(next)
		}
	})
	ui.Watch(open.Get, func(next, prev bool) {
		if next == prev {
			return
		}
		if next {
			if !a.settingsOpen {
				a.openSettings()
			}
			return
		}
		if a.settingsOpen {
			if a.shortcutRecording() {
				a.endShortcutRecording(true)
				a.modelChanged()
				open.Set(true)
				return
			}
			a.closeSettings()
		}
	})
	ui.DialogBase(open, func(backdrop, panel ui.Element) {
		attrs := append([]style.Attr{}, backdropAttrs()...)
		attrs = append(attrs, style.Dynamic(func() style.Attr {
			a.watchModel()
			return style.Background(a.settingsModalScrim(a.pal))
		}))
		backdrop.Style(attrs...)
		panel.Key("settings-modal").Label(func() string {
			a.watchModel()
			return T("Settings")
		})
		panelAttrs := append([]style.Attr{}, modalAttrs()...)
		panelAttrs = append(panelAttrs,
			style.Width(func() style.Length {
				return style.Px(min(settingsModalWidth, c.Size().Get().Width*0.92))
			}),
			style.Height(func() style.Length {
				return style.Px(a.settingsPanelHeight(c))
			}),
			style.Radius(settingsModalRadius), style.Overflow(style.Clip),
			style.Dynamic(func() style.Attr {
				a.watchModel()
				p := a.pal
				return style.Of(
					style.Background(p.raised),
					style.BorderWidth(1), style.BorderColor(p.hairline),
					style.Shadow(style.BoxShadow{X: 0, Y: 20, Blur: 52, Spread: -8, Color: p.cardShade}),
				)
			}),
		)
		panel.Style(panelAttrs...)
		panel.MaterialFunc(func() ui.Material {
			a.watchModel()
			if !a.settingsModalGlass(c) {
				return nil
			}
			p := a.uiPalette(c)
			if a.wallpaperSettingsGlass(c) {
				return glass.Blur{Radius: 20}
			}
			return glass.Glass{Tint: p.raised.Alpha(panelTintAlpha(p.dark))}
		})
		panel.Children(func() {
			a.settingsBody(false)
		})
	})
}

// settingsBody 绘制 lite-wsl 风格的双栏设置面板：左侧为设置标题、搜索、
// 导航与版本脚注，右侧为固定页头、滚动内容和吸底状态条。真实窗口通过
// 居中模态调用它，测试可直接把同一套面板铺满画布进行交互验证。
func (a *app) settingsBody(standalone bool) {
	c := ui.Current()
	type themePair struct {
		t *ui.Theme
		p palette
	}
	initPair := ui.Untrack(func() themePair {
		t, p := a.computeTheme(c.Theme(), !standalone && a.wallpaper.bmp != nil)
		return themePair{t: t, p: p}
	})
	chrome := ui.NewSignalFunc(initPair.t, func(x, y *ui.Theme) bool { return reflect.DeepEqual(x, y) })
	palSig := ui.NewSignal(initPair.p)
	qSig := a.settingsQuerySignal()

	if a.win == nil {
		// 测试可能直接改写 a.settingsQuery 而不经输入框；仅在无窗口的 headless 视图下定期同步。
		var cancel func()
		var syncTestState func()
		syncTestState = func() {
			if qSig.Peek() != a.settingsQuery {
				qSig.Set(a.settingsQuery)
				a.modelChanged()
			}
			cancel = c.After(200*time.Millisecond, syncTestState)
		}
		cancel = c.After(200*time.Millisecond, syncTestState)
		ui.OnCleanup(func() {
			if cancel != nil {
				cancel()
			}
		})
	}

	type settingsChromeKey struct {
		rev                uint64
		dark               bool
		vibrancy           bool
		highContrast       bool
		reduceTransparency bool
		textScale          float32
	}
	ui.Watch(func() settingsChromeKey {
		return settingsChromeKey{
			rev:                a.watchModel(),
			dark:               c.Theme().Dark,
			vibrancy:           c.Vibrancy().Get(),
			highContrast:       c.Preferences().HighContrast,
			reduceTransparency: c.Preferences().ReduceTransparency,
			textScale:          c.Preferences().TextScale,
		}
	}, func(_, _ settingsChromeKey) {
		nextTheme, p := a.computeThemeOf(c, c.Theme(), !standalone && a.wallpaper.bmp != nil)
		palSig.Set(p)
		chrome.Set(nextTheme)
		if qSig.Peek() != a.settingsQuery {
			qSig.Set(a.settingsQuery)
		}
		if a.settingsToast != "" {
			c.Post(func() {
				if a.settingsToast == "" {
					return
				}
				kind := toastTypeInfo
				if a.settingsToastErr {
					kind = toastTypeError
				}
				msg := a.settingsToast
				a.settingsToast, a.settingsToastErr = "", false
				c.AddToast(ui.Toast{ID: msg, Title: msg, Type: kind})
			})
		}
		q := strings.ToLower(strings.TrimSpace(a.settingsQuery))
		if a.settingsPage == "shortcuts" && q == "" && !a.settingsShortcutSeen {
			a.settingsShortcutSeen = true
			if a.globalShortcutProblem() {
				a.settingsShortcutTab = 1
				a.modelChanged()
			}
		}
	})

	currentSection := func(sections []settingsSection) settingsSection {
		cur := sections[0]
		for _, sec := range sections {
			if sec.id == a.settingsPage {
				cur = sec
			}
		}
		return cur
	}
	shortcutTabsFn := func() bool {
		a.watchModel()
		return a.settingsPage == "shortcuts" && strings.TrimSpace(a.settingsQuery) == ""
	}
	type tabKey struct {
		tab       int
		hasGlobal bool
		hasFailed bool
		hasErr    bool
		lang      string
		dark      bool
	}

	ui.Themed(chrome).Style(style.Width(style.Fill), style.Height(style.Fill), style.Background(style.Transparent)).Children(func() {
		ui.DynamicOn(func() bool {
			a.watchModel()
			return a.shortcutRecording()
		}, func(recording bool) {
			if recording {
				// 即使焦点离开录入按钮（如点到空白处），Esc 与退格/删除仍能立即退出或清除。
				ui.Shortcut(0, ui.KeyEscape, func() {
					a.endShortcutRecording(true)
					a.modelChanged()
				})
				ui.Shortcut(0, ui.KeyBackspace, func() {
					a.clearRecordingShortcut()
					a.modelChanged()
				})
				ui.Shortcut(0, ui.KeyDelete, func() {
					a.clearRecordingShortcut()
					a.modelChanged()
				})
			} else {
				ui.Shortcut(ui.Cmd, ui.KeyW, func() {
					a.closeSettings()
				})
				ui.Shortcut(ui.Cmd, ui.KeyComma, func() {
					a.closeSettings()
				})
				ui.Shortcut(ui.Cmd, ui.KeyF, func() {
					if a.settingsSearchBox.Valid() {
						a.settingsSearchBox.Focus()
					}
				})
			}
		})

		ui.Row().Key("settings-shell").Style(
			style.Width(style.Fill), style.Height(style.Fill), style.Align(style.Stretch),
			style.Background(style.Transparent),
		).Children(func() {
			ui.Column().Key("settings-sidebar").Style(
				style.Width(func() style.Length { return style.Px(a.settingsSidebarWidth(c)) }),
				style.NoShrink(true), style.Height(style.Fill), style.Padding(12, 10, 0, 10), style.Gap(8),
				ui.Animate(hoverColorTransition),
				style.Background(func() style.Color {
					p := palSig.Get()
					if !a.settingsOpen || !a.settingsModalGlass(c) {
						return p.solidShell()
					}
					if a.wallpaperSettingsGlass(c) {
						return p.paper().Alpha(0.80)
					}
					return p.sidebar.Alpha(0.92)
				}),
			).Children(func() {
				ui.Text(func() string {
					a.watchModel()
					return T("Settings")
				}).Style(
					style.FontSize(libraryTextSize(14)), style.FontWeight(600),
					style.Padding(2, 6), style.SingleLine(true),
				)
				a.settingsSearch(palSig)
				navScroll := ensureScroll(&a.settingsNavScroll)
				ui.ScrollView().Key("settings-nav").Role(ui.RoleNavigation).Label(func() string {
					a.watchModel()
					return T("Settings")
				}).TrackScroll(navScroll).Style(
					style.Grow(1), style.Width(style.Fill), style.Padding(2, 4), style.Gap(4),
				).Children(func() {
					type navKey struct {
						page        string
						searching   bool
						lang        string
						hasNotch    bool
						hasDesktop  bool
						hasPodcasts bool
						hasMaterial bool
					}
					ui.DynamicOn(func() navKey {
						a.watchModel()
						return navKey{
							page:        a.settingsPage,
							searching:   strings.TrimSpace(a.settingsQuery) != "",
							lang:        a.settings.Language,
							hasNotch:    a.notch != nil,
							hasDesktop:  desktopLyricsAvailable(),
							hasPodcasts: a.captionsShown() && a.anyCan("shows"),
							hasMaterial: windowMaterialAvailable,
						}
					}, func(nk navKey) {
						sections := a.settingsSections(palSig)
						cur := currentSection(sections)
						for gi, grp := range settingsNavGroups(sections) {
							if gi > 0 {
								ui.Box().Key("nav-sep-"+grp.key).Style(
									style.Height(1), style.Margin(4, 8),
									style.Background(func() style.Color { return palSig.Get().hairline }),
								)
							}
							ui.Text(T(grp.label)).Style(
								style.FontSize(libraryTextSize(10.5)), style.FontWeight(600),
								style.TextColor(func() style.Color { return palSig.Get().muted }),
								style.Padding(4, 8, 2, 8), style.SingleLine(true),
							)
							for _, sec := range grp.sections {
								a.settingsNavItem(palSig, sec, !nk.searching && sec.id == cur.id)
							}
						}
					})
				})
			})
			ui.Box().Style(style.Width(1), style.Height(style.Fill), style.Background(func() style.Color { return palSig.Get().hairline }))
			ui.Column().Key("settings-panel").Style(
				style.Grow(1), style.MinWidth(0), style.Height(style.Fill),
				ui.Animate(hoverColorTransition),
				style.Background(func() style.Color {
					p := palSig.Get()
					if !a.settingsOpen || !a.settingsModalGlass(c) {
						return p.paper()
					}
					if a.wallpaperSettingsGlass(c) {
						return p.paper().Alpha(settingsSurfaceAlpha(p.dark))
					}
					return p.paper().Alpha(0.92)
				}),
			).Children(func() {
				ui.Row().Key("settings-header").Style(
					style.Width(style.Fill), style.Shrink(0), style.Padding(14, 22), style.Gap(8), style.Align(style.Center),
				).Children(func() {
					ui.Text(func() string {
						a.watchModel()
						if strings.TrimSpace(a.settingsQuery) != "" {
							return T("Search Results")
						}
						sections := a.settingsSections(palSig)
						return currentSection(sections).title
					}).Role(ui.RoleHeading).Level(1).Style(
						style.FontSize(libraryTextSize(15)), style.FontWeight(600),
						style.LineHeight(1.25), style.SingleLine(true), style.Grow(1), style.MinWidth(0),
					)
					closeBtn := ui.ButtonBase().Key("settings-close").Label(func() string {
						a.watchModel()
						return T("Close")
					}).Style(
						style.Width(30), style.Height(30), style.Radius(uiControlRadius),
						style.Align(style.Center), style.Justify(style.Center),
						ui.Animate(hoverTransition),
						style.Dynamic(func() style.Attr {
							p := palSig.Get()
							return style.Of(
								style.TextColor(p.muted),
								style.Hover(style.Background(p.hover), style.TextColor(p.text)),
								style.Pressed(style.Background(p.press), style.Scale(0.94)),
								style.FocusVisible(style.Background(p.hover)),
							)
						}),
					)
					closeBtn.Children(func() {
						ui.Icon(iconX).Style(style.Width(15), style.Height(15))
					})
					closeBtn.OnClick(func() {
						a.closeSettings()
					})
				})
				ui.Show(shortcutTabsFn, func() {
					ui.DynamicOn(func() tabKey {
						a.watchModel()
						return tabKey{
							tab:       a.settingsShortcutTab,
							hasGlobal: len(a.settings.GlobalShortcuts) > 0,
							hasFailed: len(a.globalShortcutFailed) > 0,
							hasErr:    a.globalShortcutError != "",
							lang:      a.settings.Language,
							dark:      palSig.Get().dark,
						}
					}, func(k tabKey) {
						ui.Column().Key("shortcut-toolbar").Style(
							style.Width(style.Fill), style.Shrink(0), style.Gap(6), style.Padding(0, 0, 8, 0),
						).Children(func() {
							ui.Box().Style(
								style.Width(style.Fill),
								style.Dynamic(func() style.Attr {
									side := a.settingsPagePad(c)
									return style.Padding(0, side, 0, side)
								}),
							).Children(func() {
								a.shortcutTabBar(palSig, k.tab)
							})
							ui.Box().Style(
								style.Width(style.Fill),
								style.Dynamic(func() style.Attr {
									side := a.settingsPagePad(c)
									return style.Padding(0, side, 0, side)
								}),
							).Children(func() {
								a.shortcutFeedbackSlot(palSig, k.tab == 1)
							})
						})
					})
				})
				scroll := ensureScroll(&a.settingsScroll)
				scrollKeyFn := func() string {
					a.watchModel()
					q := strings.ToLower(strings.TrimSpace(a.settingsQuery))
					k := a.settingsPage + "\x00" + q
					if a.settingsPage == "shortcuts" && q == "" {
						k += fmt.Sprint(a.settingsShortcutTab)
					}
					return k
				}
				ui.Watch(scrollKeyFn, func(next, prev string) {
					if prev != "" && next != prev {
						scroll.ScrollTo(0, 0)
					}
				})
				ui.ScrollView().Key("settings-scroll").TrackScroll(scroll).Style(
					style.Width(style.Fill), style.Grow(1), style.MinHeight(0), style.Gap(16),
					style.Dynamic(func() style.Attr {
						side := a.settingsPagePad(c)
						// 滚到底时最后一张卡片要留在提示上方；长错误会折成多行，
						// 因此至少为当前提示的可见高度让出空间。
						bottom := float32(24)
						a.watchModel()
						if h := a.settingsToastH; h > 0 {
							// Leave the final card's bottom padding and
							// rounded border clear of the toast too.
							bottom = max(bottom, h+16)
						}
						return style.Padding(4, side, bottom, side)
					}),
				).Children(func() {
					type pageKey struct {
						page, lang string
					}
					ui.DynamicOn(func() pageKey {
						a.watchModel()
						return pageKey{page: a.settingsPage, lang: a.settings.Language}
					}, func(pk pageKey) {
						ui.Column().Key("settings-page").Style(
							style.Width(style.Fill), style.Gap(16),
							ui.Animate(&ui.Transition{
								Animation:    ui.Animation{Duration: 220 * time.Millisecond, Ease: easeOut},
								ExitDuration: 120 * time.Millisecond, ExitEase: easeStandard,
								Pose: true, Opacity: true,
							}),
							style.Enter(style.Y(6), style.Opacity(0)),
							style.Exit(style.Opacity(0)),
						).Children(func() {
							type bodyKey struct {
								query         string
								accent        string
								theme         string
								font          string
								tab           int
								customColor   bool
								hasNotch      bool
								hasDesktop    bool
								hasPodcasts   bool
								hasComments   bool
								hasMaterial   bool
								dark          bool
								contrast      bool
								shortcutState string
								cacheUsed     int64
								rev           uint64
							}
							ui.DynamicOn(func() bodyKey {
								rev := a.watchModel()
								p := palSig.Get()
								q := strings.ToLower(strings.TrimSpace(a.settingsQuery))
								k := bodyKey{
									query:       q,
									accent:      a.settings.AccentColor,
									theme:       a.settings.ThemePreset,
									font:        a.settings.InterfaceFont,
									tab:         a.settingsShortcutTab,
									customColor: a.settings.DesktopLyricsColor == "custom",
									hasNotch:    a.notch != nil,
									hasDesktop:  desktopLyricsAvailable(),
									hasPodcasts: a.captionsShown() && a.anyCan("shows"),
									hasComments: a.anyCan("comments"),
									hasMaterial: windowMaterialAvailable,
									dark:        p.dark,
									contrast:    c.Preferences().HighContrast,
								}
								if q != "" || a.settingsPage == "shortcuts" {
									k.shortcutState = a.shortcutsStateKey()
								}
								if q != "" || a.settingsPage == "cache" {
									k.cacheUsed = a.cacheUsed
								}
								if a.settingsPage == "sources" || a.settingsPage == "podcasts" {
									k.rev = rev
								} else if q != "" {
									for _, sec := range a.settingsSections(palSig) {
										if (sec.id == "sources" || sec.id == "podcasts") && a.settingsFinds(sec, q) {
											k.rev = rev
											break
										}
									}
								}
								return k
							}, func(k bodyKey) {
								sections := a.settingsSections(palSig)
								cur := currentSection(sections)
								if k.query == "" {
									a.settingsContent(palSig, cur, "", "")
									return
								}
								found := false
								for _, sec := range sections {
									if a.settingsFinds(sec, k.query) {
										found = true
										a.settingsContent(palSig, sec, sec.title, k.query)
									}
								}
								if !found {
									ui.Text(T("No settings found")).Style(
										style.FontSize(libraryTextSize(13.5)),
										style.TextColor(func() style.Color { return palSig.Get().muted }),
										style.Margin(8, 4, 0, 4),
									)
								}
							})
						})
					})
				})
				ui.Box().Style(style.Width(style.Fill), style.Height(1), style.Shrink(0), style.Background(func() style.Color { return palSig.Get().hairline }))
				ui.Row().Key("settings-status-bar").Style(
					style.Width(style.Fill), style.Height(34), style.Shrink(0), style.Padding(0, 18),
					style.Gap(8), style.Align(style.Center),
					style.Background(func() style.Color {
						p := palSig.Get()
						if !a.settingsOpen || !a.settingsModalGlass(c) {
							return p.solidShell()
						}
						if a.wallpaperSettingsGlass(c) {
							return p.paper().Alpha(0.80)
						}
						return p.sidebar.Alpha(0.92)
					}),
				).Children(func() {
					ui.Show(func() bool {
						a.watchModel()
						return a.settingsFooterStatus() != ""
					}, func() {
						ui.Text(a.settingsFooterStatus).Role(ui.RoleStatus).Description(func() string {
							a.watchModel()
							return a.settingsSaveErr
						}).Style(
							style.FontSize(libraryTextSize(12)),
							style.TextColor(func() style.Color {
								a.watchModel()
								if a.settingsSaveErr != "" {
									return palSig.Get().accent
								}
								return palSig.Get().muted
							}),
							style.SingleLine(true),
						)
					})
				})
			})
		})

		type signInKey struct {
			inSettings bool
			p          palette
		}
		ui.DynamicOn(func() signInKey {
			a.watchDialogs()
			return signInKey{inSettings: a.signIn.inSettings, p: palSig.Get()}
		}, func(k signInKey) {
			if k.inSettings {
				a.signInDialog(k.p)
			}
		})

		if standalone {
			appToastViewport(
				func() palette { return palSig.Get() },
				func() float32 { left, _, _ := a.settingsToastAnchors(c); return left },
				func() float32 { _, right, _ := a.settingsToastAnchors(c); return right },
				func() float32 { _, _, bottom := a.settingsToastAnchors(c); return bottom },
				420,
				func(h float32) {
					a.settingsToastH = h
					a.modelChanged()
				},
			)
		}
	})
}

const (
	settingsModalWidth          float32 = 780
	settingsModalRadius         float32 = 18
	settingsSidebarWidth        float32 = 192
	settingsSidebarCompactWidth float32 = 160
)

// settingsSearch 跨全部设置页面搜索。
func (a *app) settingsSearch(pal *ui.Signal[palette]) {
	qSig := a.settingsQuerySignal()
	var field ui.Element
	field = ui.Row().Key("settings-search-field").Ref(&field).Style(
		style.Width(style.Fill), style.Height(28), style.Radius(uiControlRadius),
		style.Align(style.Center), style.Gap(6), style.Padding(0, 5, 0, 8),
		ui.Animate(hoverColorTransition),
		style.Dynamic(func() style.Attr {
			p := pal.Get()
			if field.Valid() && field.FocusWithin() {
				return style.Of(
					style.Background(p.raised),
					style.BorderWidth(1),
					style.BorderColor(p.controlBorder),
				)
			}
			return style.Of(
				style.Background(p.surface),
				style.BorderWidth(1),
				style.BorderColor(p.hairline),
			)
		}),
	).OnClick(func() {
		if a.settingsSearchBox.Valid() {
			a.settingsSearchBox.Focus()
		}
	})
	field.Children(func() {
		ui.Icon(iconSearch).Style(
			style.Width(13), style.Height(13), style.NoShrink(true),
			style.TextColor(func() style.Color { return pal.Get().muted }),
		).IgnoreInput(true)
		ui.TextInputBase(qSig).
			Placeholder(func() string {
				a.watchModel()
				return T("Search")
			}).
			OnChange(func() {
				a.settingsQuery = qSig.Peek()
				a.modelChanged()
			}).
			Key("search").Ref(&a.settingsSearchBox).
			Style(
				style.Grow(1), style.MinWidth(0), style.Padding(0), style.MinHeight(0),
				style.Background(style.Transparent), style.BorderWidth(0),
				style.FontSize(libraryTextSize(13)),
			).
			Label(func() string {
				a.watchModel()
				return T("Search Settings")
			})
		ui.Show(func() bool {
			a.watchModel()
			return strings.TrimSpace(a.settingsQuery) != ""
		}, func() {
			clear := ui.ButtonBase().Key("settings-search-clear").Label(T("Clear Search")).Style(
				style.Width(18), style.Height(18), style.Radius(4), style.NoShrink(true),
				style.Align(style.Center), style.Justify(style.Center),
				ui.Animate(hoverTransition),
				style.Dynamic(func() style.Attr {
					p := pal.Get()
					return style.Of(
						style.TextColor(p.muted),
						style.Hover(style.Background(p.hover), style.TextColor(p.text)),
						style.Pressed(style.Background(p.press), style.Scale(0.9)),
					)
				}),
			)
			clear.Children(func() {
				ui.Icon(iconX).Style(style.Width(10), style.Height(10))
			})
			clear.OnClick(func() {
				a.setSettingsQuery("")
				if a.settingsSearchBox.Valid() {
					a.settingsSearchBox.Focus()
				}
			})
		})
	})
}

// settingsNavItem 打开设置页并退出搜索。
func (a *app) settingsNavItem(pal *ui.Signal[palette], sec settingsSection, selected bool) {
	b := ui.ButtonBase().Key(sec.id).AccessSelected(selected).Style(
		style.MinHeight(30), style.Padding(0, 8), style.Gap(7), style.Radius(uiControlRadius),
		style.Align(style.Center), style.Justify(style.Start),
		ui.Animate(hoverTransition),
		style.Dynamic(func() style.Attr {
			p := pal.Get()
			if selected {
				return style.Of(
					style.Background(p.shellActive()),
					style.BorderWidth(1), style.BorderColor(p.hairline),
					style.Hover(style.Background(p.shellActive()), style.BorderColor(p.controlBorder)),
					style.Pressed(style.Background(p.press), style.Scale(0.97)),
					style.FocusVisible(style.BorderColor(p.focus)),
				)
			}
			return style.Of(
				style.Hover(style.Background(p.shellHover())),
				style.Pressed(style.Background(p.press), style.Scale(0.97)),
				style.FocusVisible(style.BorderColor(p.focus)),
			)
		}),
	).Label(sec.title)
	b.Children(func() {
		ui.Icon(sec.icon).Style(
			style.Width(14), style.Height(14), style.NoShrink(true),
			style.TextColor(func() style.Color {
				p := pal.Get()
				if selected {
					return p.accent
				}
				return p.muted
			}),
		)
		ui.Text(sec.title).TooltipTruncated().Style(
			style.FontSize(libraryTextSize(12.5)), style.FontWeight(500), style.LineHeight(1.3),
			style.SingleLine(true), style.Shrink(1), style.MinWidth(0),
		)
	})
	secID := sec.id
	b.OnClick(func() {
		a.settingsPage = secID
		a.setSettingsQuery("")
		a.settingsShortcutSeen = false
		a.shortcutFocus = ""
		a.endShortcutRecording(true)
		if secID == "shortcuts" && len(a.globalShortcutFailed) > 0 {
			a.applyGlobalShortcuts()
		}
		a.modelChanged()
	})
}

// settingsNavGroup 按功能把导航项分成偏好、内容与高级三段；平台条件项仍按能力过滤。
type settingsNavGroup struct {
	key, label string
	sections   []settingsSection
}

func settingsNavGroups(sections []settingsSection) []settingsNavGroup {
	defs := []struct {
		key, label string
		ids        []string
	}{
		{"preferences", "Preferences", []string{"general", "appearance", "playback", "desktop-lyrics", "notch"}},
		{"content", "Content & Sources", []string{"sources", "podcasts", "cache"}},
		{"advanced", "Advanced", []string{"shortcuts", "experiments"}},
	}
	byID := make(map[string]settingsSection, len(sections))
	for _, sec := range sections {
		byID[sec.id] = sec
	}
	var groups []settingsNavGroup
	for _, def := range defs {
		var grp settingsNavGroup
		grp.key, grp.label = def.key, def.label
		for _, id := range def.ids {
			if sec, ok := byID[id]; ok {
				grp.sections = append(grp.sections, sec)
				delete(byID, id)
			}
		}
		if len(grp.sections) > 0 {
			groups = append(groups, grp)
		}
	}
	if len(byID) > 0 {
		grp := settingsNavGroup{key: "more", label: "More"}
		for _, sec := range sections {
			if _, ok := byID[sec.id]; ok {
				grp.sections = append(grp.sections, sec)
			}
		}
		if len(grp.sections) > 0 {
			groups = append(groups, grp)
		}
	}
	return groups
}

// settingsFinds 在页面名称匹配时选择整页，否则匹配分组标题、设置行和自定义内容。
func (a *app) settingsFinds(sec settingsSection, query string) bool {
	if settingsMatch(query, sec.title) {
		return true
	}
	content := collectSettingsContent(sec)
	for _, part := range content.parts {
		if part.kind == settingsPartGroup && part.title != "" && settingsMatch(query, part.title) {
			return true
		}
		for _, item := range part.items {
			if settingsItemMatches(query, item) {
				return true
			}
		}
	}
	return false
}

func (a *app) drawSettingsItem(pal *ui.Signal[palette], item settingsItem) {
	if item.kind == settingsItemRow {
		a.settingsRowView(pal, item.label, item.desc, item.control, item.options...)
		return
	}
	item.draw()
}

// settingsContent 逐组绘制页面并按搜索词过滤行；组标题匹配时整组保留。
func (a *app) settingsContent(pal *ui.Signal[palette], sec settingsSection, heading, query string) {
	content := collectSettingsContent(sec)
	q := strings.TrimSpace(query)
	if heading != "" {
		ui.Text(heading).Style(
			style.FontSize(libraryTextSize(13)), style.FontWeight(600), style.LineHeight(1.3),
			style.TextColor(func() style.Color { return pal.Get().text }),
			style.Margin(10, 4, 2, 4),
		)
	}
	if sec.plain {
		ui.Column().Key(sec.id).Style(style.Gap(10)).Children(func() {
			for _, part := range content.parts {
				all := q == "" || settingsMatch(q, sec.title) || part.title != "" && settingsMatch(q, part.title)
				for _, item := range part.items {
					if all || settingsItemMatches(q, item) {
						a.drawSettingsItem(pal, item)
					}
				}
			}
		})
		return
	}
	for gi, part := range content.parts {
		all := q == "" || settingsMatch(q, sec.title) || part.title != "" && settingsMatch(q, part.title)
		visible := make([]bool, len(part.items))
		shown := 0
		for i, item := range part.items {
			visible[i] = all || settingsItemMatches(q, item)
			if visible[i] {
				shown++
			}
		}
		if shown == 0 {
			continue
		}
		if part.kind == settingsPartNote {
			for i, item := range part.items {
				if visible[i] {
					a.drawSettingsItem(pal, item)
				}
			}
			continue
		}
		groupKey := fmt.Sprintf("%s-group-%d", sec.id, gi)
		ui.Column().Key(groupKey).Style(style.Gap(6)).Children(func() {
			if part.title != "" {
				ui.Text(part.title).Style(
					style.FontSize(libraryTextSize(12)), style.FontWeight(600), style.LineHeight(1.3),
					style.Padding(0, 4),
					style.TextColor(func() style.Color { return pal.Get().muted }),
				)
			}
			ui.Column().Key(groupKey+"-card").Style(
				style.Radius(uiPanelRadius),
				ui.Animate(hoverColorTransition),
				style.Background(func() style.Color { return pal.Get().surface }),
				style.BorderWidth(1),
				style.BorderColor(func() style.Color { return pal.Get().hairline }),
			).Children(func() {
				first := true
				for i, item := range part.items {
					if !visible[i] {
						continue
					}
					if !first {
						ui.Box().Style(style.Width(style.Fill), style.Height(1), style.NoShrink(true),
							style.Background(func() style.Color { return pal.Get().hairline }))
					}
					first = false
					a.drawSettingsItem(pal, item)
				}
			})
		})
	}
}

// updateRow 按 lite-wsl 的版本检查行展示当前版本、内联状态与「检查更新」按钮；
// 发现新版本、就绪或失败时在下方保留操作行。
func (a *app) updateRow(pal *ui.Signal[palette]) {
	c := ui.Current()
	type statusKey struct {
		rev         uint64
		available   bool
		downloading bool
		checking    bool
		upToDate    bool
		ready       bool
		version     string
		err         string
		rolledBack  string
	}
	label := func(grow bool) {
		attrs := []style.Attr{style.Shrink(1), style.MinWidth(0), style.Gap(2)}
		if grow {
			attrs = append(attrs, style.Grow(1))
		}
		ui.Column().Style(attrs...).Children(func() {
			ui.Text(T("Version Checks")).Style(style.FontSize(libraryTextSize(13.5)), style.FontWeight(500), style.LineHeight(1.3))
			ui.Text(func() string {
				a.watchModel()
				return fmt.Sprintf("%s %s · %s", T("Current version"), appVersion(), runtime.GOARCH)
			}).Style(style.FontSize(libraryTextSize(12)), style.LineHeight(1.35),
				style.TextColor(func() style.Color { return pal.Get().muted }))
		})
	}
	statusCell := func(fill bool) {
		ui.DynamicOn(func() statusKey {
			rev := a.watchUpdate()
			return statusKey{
				rev: rev, available: a.upd.available, downloading: a.upd.downloading,
				checking: a.upd.checking, upToDate: a.upd.upToDate, ready: a.upd.ready,
				version: a.upd.version, err: a.upd.err, rolledBack: a.upd.rolledBack,
			}
		}, func(k statusKey) {
			p := ui.Untrack(func() palette { return pal.Get() })
			cellStyle := []style.Attr{
				style.MinWidth(0), style.Align(style.Start),
				style.Height(func() style.Length { return style.Px(max(float32(24), 24*textScaleNow(c))) }),
			}
			if fill {
				cellStyle = append(cellStyle, style.Width(style.Fill))
			} else {
				cellStyle = append(cellStyle, style.Grow(1))
			}
			cell := ui.Box().Style(cellStyle...)
			cell.Children(func() {
				switch {
				case k.available:
					ui.Row().Style(style.Width(style.Fill), style.MinWidth(0), style.Gap(6), style.Align(style.Center)).Children(func() {
						ui.Icon(iconDownload).Style(style.Width(14), style.Height(14), style.TextColor(p.accent), style.NoShrink(true))
						ui.Text(Tf("Version %s available", k.version)).Tooltip(Tf("Version %s available", k.version)).Style(
							style.FontSize(libraryTextSize(12)), style.TextColor(p.accent), style.Grow(1), style.MinWidth(0), style.SingleLine(true),
						)
					})
				case k.downloading:
					ui.Column().Style(style.Width(style.Fill), style.MinWidth(0), style.Gap(4)).Children(func() {
						ui.Row().Style(style.Width(style.Fill), style.MinWidth(0), style.Gap(6), style.Align(style.Center)).Children(func() {
							ui.Icon(iconDownload).Style(style.Width(14), style.Height(14), style.TextColor(p.accent), style.NoShrink(true))
							text := Tf("Downloading %s…", k.version)
							ui.Text(text).Tooltip(text).Style(style.FontSize(libraryTextSize(12)), style.TextColor(p.text), style.Grow(1), style.MinWidth(0), style.SingleLine(true))
							ui.Text(func() string {
								a.watchUpdate()
								return a.updateProgressLabel()
							}).Style(style.FontSize(libraryTextSize(11.5)), style.FontFeatures("tnum"), style.TextColor(p.muted), style.NoShrink(true))
						})
						ui.Box().Style(style.Height(4), style.Radius(2), style.Width(style.Fill), style.Overflow(style.Clip), style.Background(p.hairline)).Children(func() {
							ui.Box().Style(style.Height(4), style.Radius(2), style.Background(p.accent),
								style.Width(func() style.Length {
									a.watchUpdate()
									return style.Percent(float32(a.upd.progress * 100))
								}))
						})
					})
				case k.checking:
					ui.Row().Style(style.Width(style.Fill), style.MinWidth(0), style.Gap(6), style.Align(style.Center)).Children(func() {
						ui.Spinner().Label(T("Checking for updates…")).Style(style.Width(14), style.Height(14), style.TextColor(p.muted))
						ui.Text(T("Checking for updates…")).Style(style.FontSize(libraryTextSize(12)), style.TextColor(p.muted), style.SingleLine(true))
					})
				case k.upToDate:
					text := Tf("Up to date (current %s)", appVersion())
					ui.Row().Style(style.Width(style.Fill), style.MinWidth(0), style.Gap(6), style.Align(style.Center)).Children(func() {
						ui.Icon(iconCheck).Style(style.Width(14), style.Height(14), style.TextColor(p.success), style.NoShrink(true))
						ui.Text(text).Tooltip(text).Style(style.FontSize(libraryTextSize(12)), style.TextColor(p.success), style.Grow(1), style.MinWidth(0), style.SingleLine(true))
					})
				case k.ready:
					text := Tf("Update %s installed · restart", k.version)
					ui.Row().Style(style.Width(style.Fill), style.MinWidth(0), style.Gap(6), style.Align(style.Center)).Children(func() {
						ui.Icon(iconCheck).Style(style.Width(14), style.Height(14), style.TextColor(p.success), style.NoShrink(true))
						ui.Text(text).Tooltip(text).Style(style.FontSize(libraryTextSize(12)), style.TextColor(p.text), style.Grow(1), style.MinWidth(0), style.SingleLine(true))
					})
				case k.err != "":
					ui.Row().Style(style.Width(style.Fill), style.MinWidth(0), style.Gap(6), style.Align(style.Center)).Children(func() {
						ui.Icon(iconX).Style(style.Width(14), style.Height(14), style.TextColor(p.accent), style.NoShrink(true))
						ui.Text(k.err).Tooltip(k.err).Style(style.FontSize(libraryTextSize(12)), style.TextColor(p.accent), style.Grow(1), style.MinWidth(0), style.SingleLine(true))
					})
				case k.rolledBack != "":
					text := Tf("Version %s couldn't start, so Lite Music went back to %s.", k.rolledBack, appVersion())
					ui.Row().Style(style.Width(style.Fill), style.MinWidth(0), style.Gap(6), style.Align(style.Center)).Children(func() {
						ui.Icon(iconX).Style(style.Width(14), style.Height(14), style.TextColor(p.accent), style.NoShrink(true))
						ui.Text(text).Tooltip(text).Style(style.FontSize(libraryTextSize(12)), style.TextColor(p.accent), style.Grow(1), style.MinWidth(0), style.SingleLine(true))
					})
				}
			})
		})
	}
	checkButton := func() ui.Element {
		return a.settingsCompactActionButton(pal, settingsButtonGhost, "check-updates", T("Check for Updates"), iconRefresh,
			func() bool {
				a.watchUpdate()
				return a.upd.checking || a.upd.downloading || a.upd.ready || a.upd.available || a.upd.err != ""
			}, func() { a.checkUpdates(true) })
	}
	actionRow := func() {
		ui.DynamicOn(func() statusKey {
			rev := a.watchUpdate()
			return statusKey{
				rev: rev, available: a.upd.available, downloading: a.upd.downloading,
				checking: a.upd.checking, upToDate: a.upd.upToDate, ready: a.upd.ready,
				version: a.upd.version, err: a.upd.err, rolledBack: a.upd.rolledBack,
			}
		}, func(k statusKey) {
			showRetry := k.err != "" && !k.checking && !k.downloading && !k.ready && !k.available
			if !k.available && !k.ready && !showRetry {
				return
			}
			p := ui.Untrack(func() palette { return pal.Get() })
			ui.Column().Style(style.Width(style.Fill)).Children(func() {
				ui.Box().Style(style.Width(style.Fill), style.Height(1), style.Background(p.hairline))
				ui.Row().Style(style.Width(style.Fill), style.Padding(9, 16), style.Gap(8), style.Align(style.Center), style.Justify(style.End), style.Wrap(true)).Children(func() {
					switch {
					case k.available:
						a.settingsActionButton(pal, settingsButtonPrimary, "download-update", T("Download & Install"), iconDownload, nil, a.downloadUpdate)
					case k.ready:
						a.settingsActionButton(pal, settingsButtonPrimary, "restart-update", T("Restart"), iconRefresh, nil, a.restartForUpdate)
					default:
						a.settingsActionButton(pal, settingsButtonPrimary, "retry-update", T("Retry"), iconRefresh, nil, func() { a.checkUpdates(true) })
					}
				})
			})
		})
	}
	ui.DynamicOn(func() bool {
		return a.settingsRowInnerWidth(c) >= 480*textScaleNow(c)
	}, func(inline bool) {
		ui.Column().Style(style.Width(style.Fill)).Children(func() {
			if inline {
				ui.Row().Key("update-check-row").Style(style.Padding(10, 14), style.Gap(10), style.Align(style.Center), style.MinHeight(44)).Children(func() {
					label(false)
					statusCell(false)
					checkButton()
				})
			} else {
				ui.Column().Key("update-check-row").Style(style.Padding(10, 14), style.Gap(6), style.Align(style.Start), style.MinHeight(44)).Children(func() {
					ui.Row().Style(style.Width(style.Fill), style.Gap(8), style.Align(style.Center), style.Wrap(true)).Children(func() {
						label(true)
						checkButton()
					})
					statusCell(true)
				})
			}
			actionRow()
		})
	})
}

// anyCan 检查是否任一音源支持指定能力。
func (a *app) anyCan(what string) bool {
	for _, lib := range a.libs {
		if lib.can(what) {
			return true
		}
	}
	return false
}

// setupNotice 返回音源需要完成的设置：优先使用音源给出的原因。
func setupNotice(lib *library) string {
	if lib.setupReason != "" {
		return lib.setupReason
	}
	return Tf("%s needs setting up first", lib.name())
}

func (a *app) sourceEnabled(lib *library) bool { return slices.Contains(a.libs, lib) }

// sourceSwitch 启停音源，但不能停用最后一个。
func (a *app) sourceSwitch(pal *ui.Signal[palette], lib *library) {
	a.settingsSwitch(pal, "enabled", Tf("Enable %s", lib.name()), func() bool {
		return a.sourceEnabled(lib)
	}, func() bool {
		return a.sourceEnabled(lib) && len(a.libs) == 1
	}, func(on bool) {
		a.setSourceEnabled(lib, on)
		a.modelChanged()
	})
}
