# Lite

Lite 是一个原生桌面音乐播放器，使用 Go 与 [MyGo](https://github.com/egoist/mygo) 构建。内置本地文件、网易云音乐和 QQ 音乐音源，不需要插件或单独部署 API。

使用独立应用 ID `app.suyu.lite`，Windows 安装目录为 `%LOCALAPPDATA%\Programs\Lite`，数据目录为 `%APPDATA%\Lite`，可与其他播放器共存。

## 功能

- 本地文件：MP3、FLAC、Ogg Vorbis、WAV、M4A/AAC，支持标签、封面与 `.lrc` 歌词
- 歌单、喜欢、搜索、专辑与歌手
- 网易云已购专辑：独立于收藏专辑，按当前账号分页加载，可刷新并打开专辑播放
- 正在播放：歌词舞台、封面墙、队列、随机与循环
- 桌面歌词（Windows）：播放栏一键开关，透明置顶显示当前和下一句；支持单／双行、明暗外观，平滑、逐字、逐行三种滚动方式，主题色、六种预设或自定义颜色，可拖动、锁定穿透，并直接在歌词上调整样式
- 外观与提示：支持自定义壁纸、透明玻璃／透明材质及不透明度调节，以及贴合深浅主题的统一 Toast 提示
- 音频缓存、暂停与跳转淡入淡出、响度归一化
- 会话恢复、自定义应用内与全局快捷键、托盘与媒体键
- 播客字幕、中英文界面

## 平台支持与发布

- **当前发布版本**：`0.4.3`，详见 GitHub Releases；`CHANGELOG.md` 记录版本改动。
- **已实机验证范围**：Windows 11（单屏 96 DPI）上 `0.3.1` 本地构建的播放、音量、快捷键与语音转写并发场景。`0.4.3` 已通过 Linux 全量测试、六平台交叉编译、升级设置截图与产品经理复核、tag 流水线六平台打包与更新清单校验，并完成 Windows 11 安装包静默安装、可执行文件哈希核对与启动冒烟；**完整 Windows 实机核心路径与自动更新端到端验收仍待完成**。
- **CI 构建・实验性**：Windows 10、Windows arm64、macOS（未配置 Developer ID 与公证时为 ad-hoc，首次打开需手动放行）与 Linux 尚未完成全量实机验收；Windows 安装包暂无代码签名。
- 发版 tag 只生成 Draft Release，下载产物并完成真机冒烟后才由维护者手动公开；自动更新清单已启用，当前未配置 Apple 代码签名，macOS 为 ad-hoc 未公证构建、Windows 安装包未签名。版本规则、门禁与流程见 [RELEASING.md](RELEASING.md)。

## Arc 风格 2.0 开发

Arc-inspired 界面改造已在 [`dev/2.0`](https://github.com/11ximi/Lite-Music/tree/dev/2.0) 集成，并通过总 PR [#41](https://github.com/11ximi/Lite-Music/pull/41) 合入 `main`，已随 `0.4.0` 发布，并在 `0.4.1` 完成发布后审计修复、`0.4.2` 完成窗口拖动与外观/升级设置收口、`0.4.3` 完成升级设置内联状态与恢复入口修正；设计基准、分期和回归要求见 [Arc 2.0 开发计划](docs/arc-2.0.md)。“2.0”是改造代号，不表示已发布 `2.0.0`。

## 构建

```sh
go tool mygo dev
make check
CGO_ENABLED=0 go test -count=1 ./...
make build
```

## 音源

- **本地文件**：扫描本地音乐目录。
- **网易云音乐**：手机 App 扫码登录；支持搜索、推荐、排行榜、歌单、专辑、歌手、喜欢、播客、评论和歌词。
- **QQ 音乐**：应用内网页登录；支持搜索、排行榜、歌单、专辑、歌手、查看账号喜欢的歌曲和歌词，不支持喜欢切换、歌单编辑等写入操作。

登录状态保存在用户数据目录的音源子目录中，以 `0600` 权限的 JSON 文件保存，未额外加密。

各音源随应用一起编译，直接请求平台接口，统一交给播放器下载、缓存和解码。音乐播放不需要安装 FFmpeg；可选的播客字幕识别会另行下载模型及原生推理库。实现说明及后续演进方向见 [ARCHITECTURE.md](ARCHITECTURE.md)。

## 许可

Lite 基于 [MyGo Music](https://github.com/egoist/mygo-music) 修改，以 AGPL-3.0 发布，完整许可见 [LICENSE](LICENSE)。上游版权归其贡献者；第三方音源参考实现与字体的许可见 `internal/<音源>/LICENSE` 和 `resources/licenses/`。

## 致谢

- [folia-major](https://github.com/chthollyphile/folia-major)：歌词舞台动画
- [0xProto](https://github.com/0xType/0xProto) 与 [Nerd Fonts](https://www.nerdfonts.com/)：界面字体，SIL Open Font License 1.1
