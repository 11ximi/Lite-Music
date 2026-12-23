# Lite Music

Lite Music（内部程序名 `LiteMusic`）是一个使用 Go 与 [MyGo](https://github.com/egoist/mygo) 构建的原生桌面音乐播放器。

- **音源**：本地文件、网易云音乐、QQ 音乐
- **功能**：歌单与收藏、搜索、专辑/歌手、播客字幕、桌面歌词（Windows）、歌词舞台与封面墙、托盘与快捷键、自动更新
- **界面**：Arc 风格主题、浅色/深色、透明材质、自定义壁纸

## 安装与数据

- 发布与更新：[GitHub Releases](https://github.com/11ximi/lite-music/releases)
- 应用 ID：`io.lite-music.desktop`
- Windows 主程序：`LiteMusic.exe`，安装目录 `%LOCALAPPDATA%\Programs\LiteMusic`
- 数据/缓存目录：各平台用户配置与缓存目录下的 `Lite Music`（Windows 为 `%APPDATA%\Lite Music`、`%LOCALAPPDATA%\Lite Music`）
- Windows 安装包未签名，macOS 未配置签名/公证时首次打开需手动放行；验证范围以各版本 Release 说明为准

## 开发

```sh
go tool mygo dev
make check
make build
```

## 许可

基于 [MyGo Music](https://github.com/egoist/mygo-music) 修改，以 AGPL-3.0 发布；详见 [LICENSE](LICENSE) 与 `resources/licenses/`。
