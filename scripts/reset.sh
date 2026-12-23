#!/usr/bin/env bash
# 清理设置、播放进度、窗口与本地音源数据；先关闭应用，避免退出时重新写入。
# scripts/reset.sh            清理开发版数据
# scripts/reset.sh --release  清理安装版数据
# scripts/reset.sh --songs    同时清理歌曲缓存
set -euo pipefail

app="LiteMusic"
name="Lite Music"
id="io.lite-music.desktop"
release=0 songs=0
for arg in "$@"; do
	case "$arg" in
	--release) release=1 ;;
	--songs) songs=1 ;;
	-h | --help)
		sed -n '2,11p' "$0" | sed 's/^# \{0,1\}//'
		exit 0
		;;
	*)
		echo "unknown option: $arg" >&2
		exit 2
		;;
	esac
done
if [[ $release == 0 ]]; then
	app+=" Dev"
	name+=" Dev"
	id+=".dev"
fi

if [[ $(uname) != Darwin ]]; then
	echo "only macOS for now" >&2
	exit 1
fi
data="$HOME/Library/Application Support/$name"
cache="$HOME/Library/Caches/$name"

if pgrep -f "/$app.app/Contents/MacOS/" >/dev/null; then
	echo "quitting $app…"
	osascript -e "tell application id \"$id\" to quit" >/dev/null 2>&1 || true
	for _ in $(seq 50); do
		pgrep -f "/$app.app/Contents/MacOS/" >/dev/null || break
		sleep 0.1
	done
	if pgrep -f "/$app.app/Contents/MacOS/" >/dev/null; then
		echo "$app is still running: quit it and try again" >&2
		exit 1
	fi
fi

if [[ -d $data ]]; then
	for f in "$data"/* "$data"/.[!.]*; do
		[[ -e $f ]] || continue
		rm -rf "$f"
		echo "removed ${f/#$HOME/~}"
	done
fi

if [[ $songs == 1 && -d $cache ]]; then
	rm -rf "$cache"
	echo "removed ${cache/#$HOME/~}"
fi
echo "$app will open as on first use"
