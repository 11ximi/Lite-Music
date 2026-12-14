// Package aac 注册 Lite 使用的 AAC 解码器。
// Linux 延续纯 Go 解码，避免 MyGo 升级后新增 GStreamer 运行时要求。
package aac

import _ "github.com/egoist/mygo/audio/aac"
