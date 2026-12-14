// Lite 使用独立标识和安装目录。
export default () => ({
  name: "Lite",
  identifier: "app.suyu.lite",
  slug: "lite-music",
  version: "0.3.1",
  out: "build",
  // 图标已嵌入可执行文件，不再在安装目录重复一份；app.ico 随资源安装，供快捷方式与窗口使用。
  resourcesExclude: ["icon.png", "icon-dev.png"],
  // 自动更新的公开密钥；私钥只放在 GitHub Secrets（MYGO_UPDATER_PRIVATE_KEY）与本机备份里。
  updates: {
    publicKey: "qujpi2qTmn/SKe6asgHLqEhtlyCxZGfxTmkAPlG572I=",
    github: "11ximi/Lite-Music",
  },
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
