// Lite 使用独立标识和安装目录。
export default () => ({
  name: "Lite",
  identifier: "app.suyu.lite",
  slug: "lite-music",
  version: "0.3.0-rc.1",
  out: "build",
  // 图标已嵌入可执行文件，不再在安装目录重复一份；更新源启用前无需运行时图标。
  resourcesExclude: ["icon.png", "icon-dev.png"],
  // 尚未配置 Lite 自己的发布源与签名密钥，暂不启用自动更新。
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
