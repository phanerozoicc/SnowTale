#!/bin/zsh
# 将 SnowTale.app 编译打包为通用二进制（macOS 13.0+，Apple Silicon + Intel）到 ~/Applications（或 $1 指定的目录）。
# 双击 SnowTale.app 就开始下雪；菜单栏 ❄︎ 图标可打开控制面板。
set -euo pipefail
cd "$(dirname "$0")"

VERSION=$(sed -nE 's/^[[:space:]]*"version"[[:space:]]*:[[:space:]]*"([^"]+)".*/\1/p' package.json)
[ -n "$VERSION" ] || { echo "错误：读不到 package.json 里的版本号"; exit 1; }

DEST="${1:-$HOME/Applications}"
APP="$DEST/SnowTale.app"

rm -rf "$APP"
mkdir -p "$APP/Contents/MacOS" "$APP/Contents/Resources/Music"

swiftc -O -target arm64-apple-macos13.0 -Xlinker -dead_strip Sources/*.swift -o "$APP/Contents/MacOS/WinterIsComing_arm64"
swiftc -O -target x86_64-apple-macos13.0 -Xlinker -dead_strip Sources/*.swift -o "$APP/Contents/MacOS/WinterIsComing_x86_64"
lipo -create -output "$APP/Contents/MacOS/WinterIsComing" \
    "$APP/Contents/MacOS/WinterIsComing_arm64" \
    "$APP/Contents/MacOS/WinterIsComing_x86_64"
rm -f "$APP/Contents/MacOS/WinterIsComing_arm64" "$APP/Contents/MacOS/WinterIsComing_x86_64"
strip -x "$APP/Contents/MacOS/WinterIsComing"

if [ -d "assets/music" ]; then
    cp -f assets/music/*.mp3 "$APP/Contents/Resources/Music/"
fi
if [ -f "assets/AppIcon.icns" ]; then
    cp -f "assets/AppIcon.icns" "$APP/Contents/Resources/AppIcon.icns"
fi
if [ -f "assets/screensaver_bg.jpg" ]; then
    cp -f "assets/screensaver_bg.jpg" "$APP/Contents/Resources/screensaver_bg.jpg"
fi

cat > "$APP/Contents/Info.plist" <<PLIST
<?xml version="1.0" encoding="UTF-8"?>
<!DOCTYPE plist PUBLIC "-//Apple//DTD PLIST 1.0//EN" "http://www.apple.com/DTDs/PropertyList-1.0.dtd">
<plist version="1.0">
<dict>
	<key>CFBundleName</key>
	<string>SnowTale</string>
	<key>CFBundleDisplayName</key>
	<string>SnowTale</string>
	<key>CFBundleExecutable</key>
	<string>WinterIsComing</string>
	<key>CFBundleIdentifier</key>
	<string>com.snowtale.desktop</string>
	<key>CFBundleIconFile</key>
	<string>AppIcon</string>
	<key>CFBundleShortVersionString</key>
	<string>$VERSION</string>
	<key>CFBundleVersion</key>
	<string>$VERSION</string>
	<key>CFBundleDevelopmentRegion</key>
	<string>zh_CN</string>
	<key>CFBundleLocalizations</key>
	<array>
		<string>zh_CN</string>
	</array>
	<key>CFBundlePackageType</key>
	<string>APPL</string>
	<key>LSMinimumSystemVersion</key>
	<string>13.0</string>
	<key>LSUIElement</key>
	<true/>
	<key>NSHighResolutionCapable</key>
	<true/>
</dict>
</plist>
PLIST

xattr -cr "$APP" >/dev/null 2>&1 || true
codesign --force --deep --sign - --identifier "com.snowtale.desktop" "$APP" >/dev/null 2>&1 || true

echo "❄︎ 已生成通用安装包（macOS 13.0+ · Apple Silicon + Intel）：$APP"
echo "   双击它（或运行 open \"$APP\"）就可以下雪了。"
