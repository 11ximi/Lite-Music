// Lite 使用独立标识、安装目录和协议，与 MyGo Music 并存。
export default ({ command }: { command: string }) => ({
  name: "Lite",
  identifier: "app.suyu.lite",
  slug: "lite-music",
  version: "0.1",
  out: "build",
  urlSchemes: [command === "dev" ? "lite-music-dev" : "lite-music"],
  // 尚未配置 Lite 自己的发布源，不使用上游的签名密钥或自动更新。
  windows: {
    displayName: "Lite",
    installDirName: "Lite",
  },
  macos: {
    icon: "icon/AppIcon.icon",
    minimumSystemVersion: "13.0",
    signingIdentity: "-",
  },
  linux: {
    comment: "Lite music player",
    categories: ["AudioVideo", "Audio", "Player"],
    webview: false,
  },
});
