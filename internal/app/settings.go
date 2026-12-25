package app

import (
	"encoding/json"
	"errors"
	"os"
	"path/filepath"

	"github.com/11ximi/lite-kit/atomicfile"
	"github.com/egoist/mygo"

	"github.com/11ximi/lite-music/internal/i18n"
)

// settings 是用户设置，保存在用户数据目录的 settings.json。
type settings struct {
	// Language 是界面语言：i18n.English、i18n.Chinese 或跟随系统。
	Language string `json:"language"`
	// CloseAction 是主窗口关闭时的操作：ask、quit 或 tray；空值也会询问。
	CloseAction string `json:"closeAction,omitempty"`
	// Source 是最后使用的音源 ID。
	Source string `json:"source,omitempty"`
	// Captions 在播放时于本机生成字幕，需要先下载模型。
	Captions bool `json:"captions"`
	// DisabledSources 是已停用的音源 ID。
	DisabledSources []string `json:"disabledSources,omitempty"`
	// Notch 显示刘海旁的快捷播放器。
	Notch bool `json:"notch"`
	// NotchActivity 在播放时于刘海旁显示封面和音量，并隐藏菜单栏。
	NotchActivity bool `json:"notchActivity"`
	// NotchVirtual 在没有刘海的屏幕上保留一个应用内刘海；
	// 关闭时只在指针靠近时显示。
	NotchVirtual bool `json:"notchVirtual"`
	// NotchGreeted 表示首次播放时已展示过刘海。
	NotchGreeted bool `json:"notchGreeted"`
	// Quality 是请求的音质：standard、high 或 lossless，音源可以忽略。
	Quality string `json:"quality"`
	// KeepQueue 点击单曲时保留队列并立即播放；关闭时用当前列表替换队列。
	KeepQueue bool `json:"keepQueue"`
	// Appearance 是 light、dark 或 system。
	Appearance string `json:"appearance"`
	// ThemePreset 仅用于读取旧版本设置并迁移；新版只保留浅色/深色外观。
	ThemePreset string `json:"themePreset,omitempty"`
	// AccentColor 是用户自定义强调色，规范化为 #rrggbb；空值使用预设默认。
	AccentColor string `json:"accentColor,omitempty"`
	// InterfaceFont 是应用界面字体族名；空值使用系统界面字体。
	InterfaceFont string `json:"interfaceFont,omitempty"`
	// WindowMaterial 是玻璃、透明或不透明；空按历史不透明语义处理。
	WindowMaterial string `json:"windowMaterial,omitempty"`
	// MaterialOpacity 控制透明玻璃与透明材质的背景不透明度（0.50 到 0.95）。
	MaterialOpacity float64 `json:"materialOpacity,omitempty"`
	// Wallpaper 是导入到用户数据目录中的壁纸文件。
	Wallpaper string `json:"wallpaper,omitempty"`
	// WallpaperOpacity 控制壁纸在主题背景上的可见度（0 到 1）。
	WallpaperOpacity float64 `json:"wallpaperOpacity"`
	// GrowFromCover 让正在播放从播放栏封面展开并收回；
	// 关闭时从窗口底部滑入。
	GrowFromCover bool `json:"growFromCover"`
	// Smoke 让进度条在播放时拖出烟雾。
	Smoke bool `json:"smoke"`
	// LyricsStage 在正在播放中用舞台样式显示歌词。
	LyricsStage bool `json:"lyricsStage"`
	// DesktopLyrics 在其他窗口上方单独显示当前两句歌词，首版仅 Windows。
	DesktopLyrics bool `json:"desktopLyrics,omitempty"`
	// DesktopLyricsSize 是桌面歌词当前行的字号。
	DesktopLyricsSize float64 `json:"desktopLyricsSize,omitempty"`
	// DesktopLyricsColor 是桌面歌词当前行的预设颜色 ID。
	DesktopLyricsColor string `json:"desktopLyricsColor,omitempty"`
	// DesktopLyricsSingle 只显示当前一句；关闭时同时显示下一句。
	DesktopLyricsSingle bool `json:"desktopLyricsSingle,omitempty"`
	// DesktopLyricsAppearance 是独立歌词窗口的 light 或 dark，空值使用 dark。
	DesktopLyricsAppearance string `json:"desktopLyricsAppearance,omitempty"`
	// DesktopLyricsMode 是 smooth、line 或 karaoke，空值使用平滑滚动。
	DesktopLyricsMode string `json:"desktopLyricsMode,omitempty"`
	// DesktopLyricsCustomColor 保存取色器或手动输入的十六进制颜色。
	DesktopLyricsCustomColor string `json:"desktopLyricsCustomColor,omitempty"`
	// DesktopLyricsBelow 关闭置顶；默认置顶，避免旧配置缺少字段时行为改变。
	DesktopLyricsBelow bool `json:"desktopLyricsBelow,omitempty"`
	// DesktopLyricsWindowedOnly 在其他应用全屏时隐藏歌词。
	DesktopLyricsWindowedOnly bool `json:"desktopLyricsWindowedOnly,omitempty"`
	// DesktopLyricsPositions 按显示器保存相对工作区的位置。
	DesktopLyricsPositions map[string]desktopLyricsPosition `json:"desktopLyricsPositions,omitempty"`
	// DesktopLyricsDisplay 是歌词最后所在的显示器。
	DesktopLyricsDisplay string `json:"desktopLyricsDisplay,omitempty"`
	// DesktopLyricsLocked 让指针穿过桌面歌词窗口，避免挡住桌面操作。
	DesktopLyricsLocked bool `json:"desktopLyricsLocked,omitempty"`
	// StageStyle 是舞台歌词样式（stageStyles）；空为 Folia 经典样式。
	StageStyle string `json:"stageStyle,omitempty"`
	// PlayerStyle 是正在播放的播放器样式（playerStyles）；空为封面样式。
	PlayerStyle string `json:"playerStyle,omitempty"`
	// StageSparks 在舞台歌词唱到每个词时迸出火花。
	StageSparks bool `json:"stageSparks,omitempty"`
	// Volume 是上次的音量，0 到 1。
	Volume float64 `json:"volume"`
	// Normalize 按音源提供的响度数据均衡歌曲音量。
	Normalize bool `json:"normalize"`
	// Version 是设置文件的版本，用来升级旧文件；0 为没有标记版本的旧设置。
	Version int `json:"version"`
	// HotComments 在歌曲间奏用热门评论替代歌词，需要音源支持评论。
	HotComments bool `json:"hotComments"`
	// Fog 用封面颜色的雾气填充正在播放的背景，并随低音起伏。
	Fog bool `json:"fog"`
	// AppIcon 是 macOS 上图标的位置（appIcons）；其他平台固定在通知区域。
	AppIcon string `json:"appIcon"`
	// CacheMB 是磁盘歌曲缓存上限（MB），0 表示不缓存。
	CacheMB int `json:"cacheMB"`
	// SearchHistory 保存搜索关键词，最近的在前。
	SearchHistory []string `json:"searchHistory,omitempty"`
	// SidebarHidden 按音源 ID 保存被隐藏的侧栏导航入口键；缺失表示全部显示。
	SidebarHidden map[string][]string `json:"sidebarHidden,omitempty"`
	// Shortcuts 保存用户修改的应用内快捷键，未设置的操作使用默认绑定。
	Shortcuts map[string]keyBinding `json:"shortcuts,omitempty"`
	// GlobalShortcuts 保存应用在后台也生效的快捷键；没有默认绑定。
	GlobalShortcuts map[string]keyBinding `json:"globalShortcuts,omitempty"`
	// NoAutoUpdate 关闭后台自动检查更新；默认开启。
	NoAutoUpdate bool `json:"noAutoUpdate,omitempty"`
	// NoAutoInstall 关闭发现新版本后的自动下载与安装；默认开启。
	NoAutoInstall bool `json:"noAutoInstall,omitempty"`
	// DesktopNotifications 在主窗口处于后台时以系统通知提示任务完成；默认开启。
	DesktopNotifications bool `json:"desktopNotifications"`

	path    string // 设置加载和保存的位置
	blocked string // 损坏或未来版本文件禁止覆写的原因，不序列化
}

// settingsVersion 是设置文件的版本；字段含义变化时加一，加载旧文件时据此升级。
const settingsVersion = 4

func defaultSettings() settings {
	return settings{Language: i18n.System, NotchActivity: true, Quality: "high", Appearance: "system", WindowMaterial: "glass", MaterialOpacity: materialDefaultOpacity, WallpaperOpacity: wallpaperDefaultOpacity, Volume: 0.8, Version: settingsVersion, AppIcon: "dock-and-menubar", CacheMB: 512, DesktopLyricsSize: 26, DesktopLyricsColor: "theme", DesktopNotifications: true}
}

func settingsPath() (string, error) {
	dir, err := mygo.App.Path(mygo.PathUserData)
	if err != nil {
		return "", err
	}
	return filepath.Join(dir, "settings.json"), nil
}

// loadSettings 读取设置，失败时返回默认值；损坏或更高版本的文件只读保护，不静默覆盖。
func loadSettings() settings {
	path, err := settingsPath()
	if err != nil {
		return defaultSettings()
	}
	return loadSettingsAt(path)
}

func loadSettingsAt(path string) settings {
	s := defaultSettings()
	s.path = path
	b, err := os.ReadFile(path)
	if err != nil {
		return s
	}
	// 先读出文件里的版本：直接解析进带默认值的设置会把版本填成当前版本。
	version := fileVersion(b)
	if version > settingsVersion {
		s.path = path
		s.blocked = Tf("Settings file version %d is newer than this app supports", version)
		return s
	}
	s.Version = version
	if version < 4 {
		// v3 及更早文件若没有 wallpaperOpacity 字段，旧版默认是 0.2，
		// 不能让新默认 0.6 直接进入旧范围映射。
		var raw map[string]json.RawMessage
		if json.Unmarshal(b, &raw) == nil {
			if _, ok := raw["wallpaperOpacity"]; !ok {
				s.WallpaperOpacity = 0.2
			}
		}
	}
	if err := json.Unmarshal(b, &s); err != nil {
		s = defaultSettings()
		s.path = path
		s.blocked = T("Settings file couldn't be read; saving is disabled to protect it")
		return s
	}
	s.upgrade()
	return s
}

// fileVersion 返回设置文件标记的版本；没有这个字段的旧文件为 0。
func fileVersion(b []byte) int {
	var v struct {
		Version int `json:"version"`
	}
	json.Unmarshal(b, &v)
	return v.Version
}

// upgrade 把旧版本的设置升级到当前版本。旧版本默认打开音量均衡，
// 但音源报告的响度并不都准确，会把一些歌压得比原声发闷，
// 所以升级时关掉它，想用的人可以再打开。
func (s *settings) upgrade() {
	if s.Version < 1 {
		s.Normalize = false
	}
	if s.Version < 2 && s.WindowMaterial == "" {
		// 只有未记录材质的旧配置才采用新默认；显式保存的 opaque 可能是用户主动选择，保留不动。
		if s.MaterialOpacity == 0 || s.MaterialOpacity == 0.78 {
			s.MaterialOpacity = materialDefaultOpacity
		}
		s.WindowMaterial = "glass"
	}
	if s.Version < 3 {
		migrateThemePreset(s)
	}
	if s.Version < 4 {
		// v3 及更早的壁纸可见度范围是 0..0.5，旧默认 0.2；映射到 0..1，
		// 保持滑杆相对位置并让遗留默认值直接达到可清楚看见整页壁纸的新默认。
		old := s.WallpaperOpacity
		switch {
		case old <= 0:
			s.WallpaperOpacity = 0
		case old <= 0.2:
			s.WallpaperOpacity = wallpaperDefaultOpacity * old / 0.2
		case old >= 0.5:
			s.WallpaperOpacity = wallpaperMaxOpacity
		default:
			s.WallpaperOpacity = wallpaperDefaultOpacity + (old-0.2)/(0.5-0.2)*(wallpaperMaxOpacity-wallpaperDefaultOpacity)
		}
	}
	s.WallpaperOpacity = min(max(s.WallpaperOpacity, 0), wallpaperMaxOpacity)
	s.MaterialOpacity = s.materialOpacityValue()
	s.Version = settingsVersion
}

// renameSettings 可由测试替换，用来模拟重命名失败。
var renameSettings = os.Rename

// save 把设置写回加载位置；测试中没有路径时不写。
// 先写同目录的临时文件，关掉后再重命名，失败时旧设置保持完整。
func (s settings) save() error {
	if s.blocked != "" {
		return errors.New(s.blocked)
	}
	path := s.path
	if path == "" {
		return nil
	}
	b, err := json.MarshalIndent(s, "", "  ")
	if err != nil {
		return err
	}
	if err := os.MkdirAll(filepath.Dir(path), 0o700); err != nil {
		return err
	}
	return writeFileAtomic(path, b)
}

// writeFileAtomic 写入并替换 path；任一步失败都会删掉临时文件。
func writeFileAtomic(path string, b []byte) error {
	return atomicfile.WriteFileWith(path, b, atomicfile.Options{
		DirPerm:  0o700,
		FilePerm: 0o600,
		Rename:   renameSettings,
	})
}

// applyAppearance 应用浅色、深色或跟随系统，仅在变化时重绘所有窗口。
func (s settings) applyAppearance() {
	src := mygo.ThemeSystem
	switch s.Appearance {
	case "light":
		src = mygo.ThemeLight
	case "dark":
		src = mygo.ThemeDark
	}
	if src != mygo.Theme.Source() {
		mygo.Theme.SetSource(src)
	}
}

var qualityLevels = []struct{ level, label string }{
	{"standard", N("Standard")},
	{"high", N("High")},
	{"lossless", N("Lossless")},
}

var cacheLimits = []struct {
	mb    int
	label string
}{
	{0, N("Off")},
	{50, N("50 MB")},
	{100, N("100 MB")},
	{256, N("256 MB")},
	{512, N("512 MB")},
	{1024, N("1 GB")},
	{2048, N("2 GB")},
	{5120, N("5 GB")},
	{10240, N("10 GB")},
}
