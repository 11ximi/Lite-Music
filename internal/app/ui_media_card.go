package app

import (
	"github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
)

const (
	mediaCaptionGap   = 3
	mediaTitleSize    = 13.5
	mediaTitleLeading = 1.35
	mediaMetaSize     = 12
	mediaMetaLeading  = 1.3
)

type mediaCardKey struct{ kind, id string }

type mediaCardSpec struct {
	key                mediaCardKey
	title, cover, meta string
	icon               func() *ui.SVG
	round              bool
	aspect             float32 // 封面宽高比；零值保持方形
	onOpen, onPlay     func()
}

// mediaCard 以 MyGo beta.13 的 Group、ButtonBase、PassThrough 和分组状态组合媒体入口。
// 已核对 ButtonBase 与 PreviewCard：媒体卡需要打开和播放两个独立动作，不需要预览浮层；
// 按钮子树在无障碍树中为展示内容，两个按钮必须互为兄弟而不能嵌套。
func (a *app) mediaCard(spec mediaCardSpec) {
	p := a.pal
	root := ui.Box().Key(spec.key).Group().Style(style.MinWidth(0), style.Radius(uiControlRadius))
	hovered := ui.NewSignal(false)
	root.OnHover(hovered.Set)
	// 带有截断 Tooltip 的标题会接收指针；根节点承接它，使点击标题仍打开卡片且只触发一次。
	root.OnClick(spec.onOpen)
	root.Children(func() {
		ui.ButtonBase().Key("open").Label(spec.title).Style(
			style.Position(style.Absolute), style.Top(0), style.Left(0), style.Right(0), style.Bottom(0),
			style.Padding(0), style.Radius(uiControlRadius), style.Background(style.Transparent),
		).OnClick(spec.onOpen)
		ui.Column().PassThrough(true).Style(style.Gap(8), style.MinWidth(0), style.Align(style.Stretch)).Children(func() {
			radius := float32(10)
			aspect := spec.aspect
			if aspect <= 0 {
				aspect = 1
			}
			if spec.round {
				radius = 999
			}
			coverPx, iconSize := 400, float32(40)
			if aspect >= 1.5 {
				coverPx, iconSize = 600, 48
			}
			ui.Box().Key("art").PassThrough(true).Style(style.AspectRatio(aspect), style.Radius(radius), style.MinWidth(0)).Children(func() {
				a.coverFill(spec.cover, coverPx, radius)
				if spec.cover == "" && spec.icon != nil {
					ui.Box().PassThrough(true).Style(
						style.Position(style.Absolute), style.Top(0), style.Left(0), style.Right(0), style.Bottom(0),
						style.Align(style.Center), style.Justify(style.Center),
					).Children(func() {
						ui.Icon(spec.icon).PassThrough(true).Style(style.Width(iconSize), style.Height(iconSize), style.TextColor(p.faint))
					})
				}
				if spec.onPlay != nil {
					button := ui.ButtonBase().Key("play").Label(Tf("Play %s", spec.title)).Tooltip(T("Play")).Style(
						style.Position(style.Absolute), style.Bottom(8), style.Right(8),
						style.Width(32), style.Height(32), style.Radius(999),
						style.Align(style.Center), style.Justify(style.Center),
						style.Background(p.accent), style.TextColor(p.onAccent), style.Opacity(0),
						style.GroupHover(style.Opacity(1)), style.GroupFocusWithin(style.Opacity(1)),
						style.FocusVisible(style.Opacity(1)), style.Hover(style.Background(style.Palette.AccentHover)),
						style.Pressed(style.Background(style.Palette.AccentPressed)),
					).PassThrough(func() bool { return !hovered.Get() && !root.FocusWithin() })
					button.Children(func() {
						ui.Icon(iconPlay).PassThrough(true).Style(style.Width(13), style.Height(13), style.Margin(0, 0, 0, 1))
					})
					button.OnClick(spec.onPlay)
				}
			})
			a.mediaCaption(spec.title, spec.meta, spec.round)
		})
		// 悬停边框画在卡片几何之外，既与封面/标题留出间距，也不改变无障碍边界和网格间距。
		ui.Box().Key("outline").PassThrough(true).Style(
			style.Position(style.Absolute), style.Top(-2), style.Left(-2), style.Right(-2), style.Bottom(-2),
			style.Radius(uiControlRadius+2), style.BorderWidth(1),
			style.Dynamic(func() style.Attr {
				if hovered.Get() {
					return style.Of(style.BorderColor(p.controlBorder))
				}
				return style.Of(style.BorderColor(style.Transparent))
			}),
		)
	})
}

func mediaTitleHeight() func() float32 {
	size := libraryTextSize(mediaTitleSize)
	return func() float32 { return size() * mediaTitleLeading * 2 }
}

func (a *app) mediaCaption(title, meta string, centered bool) {
	ui.Column().Key("caption").PassThrough(true).Style(style.Gap(mediaCaptionGap), style.MinWidth(0)).Children(func() {
		// 固定标题槽而让文字自然高度：单行标题从槽顶开始，不因默认居中造成 meta 上下错位。
		ui.Box().Style(style.Height(mediaTitleHeight()), style.MinWidth(0)).Children(func() {
			text := ui.Text(title).TooltipTruncated().Style(
				style.FontSize(libraryTextSize(mediaTitleSize)), style.FontWeight(500),
				style.LineHeight(mediaTitleLeading), style.MaxLines(2), style.MinWidth(0),
			)
			if centered {
				text.Style(style.TextAlign(style.Center))
			}
		})
		if meta != "" {
			ui.Text(meta).TooltipTruncated().Style(
				style.FontSize(libraryTextSize(mediaMetaSize)), style.LineHeight(mediaMetaLeading),
				style.TextColor(a.pal.muted), style.SingleLine(true), style.MinWidth(0),
			)
		}
	})
}

// mediaCaptionSkeleton 沿用实卡的两行标题槽与字体缩放，避免加载完成时跳动。
func mediaCaptionSkeleton(s shimmer, meta, centered bool) {
	size := libraryTextSize(mediaTitleSize)
	ui.DynamicOn(func() float32 { return size() }, func(titleSize float32) {
		ui.Column().Style(style.Gap(mediaCaptionGap), style.MinWidth(0)).Children(func() {
			ui.Column().Style(style.Height(titleSize*mediaTitleLeading*2), style.MinWidth(0)).Children(func() {
				first := s.text(titleSize, mediaTitleLeading).Style(style.Width(style.Percent(92)))
				second := s.text(titleSize, mediaTitleLeading).Style(style.Width(style.Percent(60)))
				if centered {
					first.Style(style.AlignSelf(style.Center), style.Width(style.Percent(72)))
					second.Style(style.AlignSelf(style.Center), style.Width(style.Percent(46)))
				}
			})
			if meta {
				s.text(titleSize*mediaMetaSize/mediaTitleSize, mediaMetaLeading).Style(style.Width(style.Percent(45)))
			}
		})
	})
}
