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
	// 悬停软垫外扩到卡片几何之外，小于 20 DIP 列距与 22 DIP 行距，
	// 不改变封面/文字几何与无障碍边界。
	mediaCardPad    = 8
	mediaCardRadius = 10
	// mediaCoverBasePx 是方形卡片的封面请求尺寸，与封面回退判断共用。
	mediaCoverBasePx = 400
)

type mediaCardKey struct{ kind, id string }

type mediaCardSpec struct {
	key                mediaCardKey
	title, cover, meta string
	icon               func() *ui.SVG
	round              bool
	aspect             float32 // 封面宽高比；零值保持方形
	// fallback 是歌单封面缺失或加载失败时使用的首曲专辑封面，不生成新图案。
	fallback string
	// preferCover 是榜单卡片优先使用的首曲封面；未加载好时继续显示原封面。
	preferCover    string
	onOpen, onPlay func()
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
		// 悬停时托起整张卡片的圆角软垫，代替只亮一圈的 1 DIP 外框。
		ui.Box().Key("pad").PassThrough(true).Style(
			style.Position(style.Absolute), style.Top(-mediaCardPad), style.Left(-mediaCardPad),
			style.Right(-mediaCardPad), style.Bottom(-mediaCardPad),
			style.Radius(uiPanelRadius),
			style.Dynamic(func() style.Attr {
				if hovered.Get() {
					return style.Background(p.hover)
				}
				return style.Background(style.Transparent)
			}),
		)
		ui.ButtonBase().Key("open").Label(spec.title).Style(
			style.Position(style.Absolute), style.Top(0), style.Left(0), style.Right(0), style.Bottom(0),
			style.Padding(0), style.Radius(uiControlRadius), style.Background(style.Transparent),
		).OnClick(spec.onOpen)
		ui.Column().PassThrough(true).Style(style.Gap(8), style.MinWidth(0), style.Align(style.Stretch)).Children(func() {
			radius := float32(mediaCardRadius)
			aspect := spec.aspect
			if aspect <= 0 {
				aspect = 1
			}
			if spec.round {
				radius = 999
			}
			coverPx, iconSize := mediaCoverBasePx, float32(40)
			if aspect >= 1.5 {
				coverPx, iconSize = 600, 48
			}
			coverURL := spec.cover
			if spec.preferCover != "" && a.coverReady(spec.preferCover, coverPx) {
				coverURL = spec.preferCover
			}
			useFallback := false
			if spec.fallback != "" && (coverURL == "" || a.coverFailed(coverURL, coverPx)) {
				coverURL, useFallback = spec.fallback, true
			}
			ui.Box().Key("art").PassThrough(true).Style(style.AspectRatio(aspect), style.Radius(radius), style.MinWidth(0)).Children(func() {
				a.coverFill(coverURL, coverPx, radius)
				// 悬停高光叠在封面之上、图标之下，让封面临时提亮而不动图像资源。
				ui.Box().Key("wash").PassThrough(true).Style(
					style.Position(style.Absolute), style.Top(0), style.Left(0), style.Right(0), style.Bottom(0),
					style.Radius(radius),
					style.Dynamic(func() style.Attr {
						if hovered.Get() {
							return style.Background(p.mediaHoverWash())
						}
						return style.Background(style.Transparent)
					}),
				)
				if !useFallback && coverURL == "" && spec.icon != nil {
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
						style.Shadow(style.BoxShadow{Y: 2, Blur: 8, Spread: -1, Color: p.cardShade}),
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
