#!/usr/bin/env bash
set -euo pipefail

ROOT_DIR="$(cd "$(dirname "$0")/.." && pwd)"
APP_NAME="Noctua"
VERSION="${VERSION:-0.1.3}"
ARCH="${ARCH:-universal}" # universal | arm64 | amd64
SKIP_FRONTEND="${SKIP_FRONTEND:-0}"
BIN_DIR="$ROOT_DIR/build/bin"
BIN_PATH="$BIN_DIR/noctua"
APP_DIR="$BIN_DIR/${APP_NAME}.app"
CONTENTS_DIR="$APP_DIR/Contents"
MACOS_DIR="$CONTENTS_DIR/MacOS"
RESOURCES_DIR="$CONTENTS_DIR/Resources"

if [ "$SKIP_FRONTEND" != "1" ]; then
  echo "==> Building frontend production bundle..."
  (cd "$ROOT_DIR/desktop/frontend" && pnpm run build)
fi

mkdir -p "$BIN_DIR"

if [ -f "$ROOT_DIR/docs/mirrors.json" ]; then
  cp "$ROOT_DIR/docs/mirrors.json" "$ROOT_DIR/desktop/assets/mirrors.json"
fi

echo "==> Building Go Wails binary (ARCH=${ARCH}, VERSION=${VERSION})..."
rm -f "$BIN_PATH"
LDFLAGS="-s -w -X main.appVersion=v${VERSION}"
case "$ARCH" in
  universal)
    (cd "$ROOT_DIR" && CGO_ENABLED=1 GOOS=darwin GOARCH=arm64 go build -ldflags="${LDFLAGS}" -o "$BIN_DIR/noctua-arm64" ./desktop)
    (cd "$ROOT_DIR" && CGO_ENABLED=1 GOOS=darwin GOARCH=amd64 go build -ldflags="${LDFLAGS}" -o "$BIN_DIR/noctua-amd64" ./desktop)
    lipo -create -output "$BIN_PATH" "$BIN_DIR/noctua-arm64" "$BIN_DIR/noctua-amd64"
    rm -f "$BIN_DIR/noctua-arm64" "$BIN_DIR/noctua-amd64"
    lipo -info "$BIN_PATH"
    ;;
  arm64|amd64)
    (cd "$ROOT_DIR" && CGO_ENABLED=1 GOOS=darwin GOARCH="$ARCH" go build -ldflags="${LDFLAGS}" -o "$BIN_PATH" ./desktop)
    ;;
  *)
    echo "Unsupported ARCH: $ARCH (expected universal, arm64, or amd64)" >&2
    exit 1
    ;;
esac

echo "==> Assembling macOS .app bundle at $APP_DIR..."
rm -rf "$APP_DIR"
mkdir -p "$MACOS_DIR" "$RESOURCES_DIR"
cp "$BIN_PATH" "$MACOS_DIR/noctua"
chmod +x "$MACOS_DIR/noctua"
if [ -f "$ROOT_DIR/desktop/assets/AppIcon.icns" ]; then
  cp "$ROOT_DIR/desktop/assets/AppIcon.icns" "$RESOURCES_DIR/AppIcon.icns"
fi

printf 'APPL????' > "$CONTENTS_DIR/PkgInfo"

cat > "$CONTENTS_DIR/Info.plist" <<EOF
<?xml version="1.0" encoding="UTF-8"?>
<!DOCTYPE plist PUBLIC "-//Apple//DTD PLIST 1.0//EN" "http://www.apple.com/DTDs/PropertyList-1.0.dtd">
<plist version="1.0">
<dict>
  <key>CFBundleDevelopmentRegion</key>
  <string>zh_CN</string>
  <key>CFBundleExecutable</key>
  <string>noctua</string>
  <key>CFBundleIconFile</key>
  <string>AppIcon</string>
  <key>CFBundleIdentifier</key>
  <string>dev.qingshanxu.noctua</string>
  <key>CFBundleInfoDictionaryVersion</key>
  <string>6.0</string>
  <key>CFBundleName</key>
  <string>${APP_NAME}</string>
  <key>CFBundleDisplayName</key>
  <string>${APP_NAME}</string>
  <key>CFBundlePackageType</key>
  <string>APPL</string>
  <key>CFBundleShortVersionString</key>
  <string>${VERSION}</string>
  <key>CFBundleVersion</key>
  <string>${VERSION}</string>
  <key>LSMinimumSystemVersion</key>
  <string>12.0</string>
  <key>NSHighResolutionCapable</key>
  <true/>
</dict>
</plist>
EOF

echo "==> Ad-hoc signing .app bundle..."
codesign --force --deep --sign - "$APP_DIR"
codesign --verify --verbose "$APP_DIR"

ZIP_PATH="$BIN_DIR/${APP_NAME}_${VERSION}_macos_${ARCH}.app.zip"
DMG_PATH="$BIN_DIR/${APP_NAME}_${VERSION}_macos_${ARCH}.dmg"
DMG_STAGE="$BIN_DIR/.dmg-stage"

echo "==> Packaging portable ZIP at $ZIP_PATH..."
rm -f "$ZIP_PATH"
ditto -c -k --sequesterRsrc --keepParent "$APP_DIR" "$ZIP_PATH"

echo "==> Packaging drag-to-Applications DMG at $DMG_PATH..."
rm -rf "$DMG_STAGE" "$DMG_PATH"
mkdir -p "$DMG_STAGE"
cp -R "$APP_DIR" "$DMG_STAGE/"
ln -s /Applications "$DMG_STAGE/Applications"
hdiutil create \
  -volname "${APP_NAME} ${VERSION}" \
  -srcfolder "$DMG_STAGE" \
  -ov \
  -format UDZO \
  "$DMG_PATH"
rm -rf "$DMG_STAGE"

echo "==> Writing SHA256SUMS.txt..."
(cd "$BIN_DIR" && shasum -a 256 "$(basename "$DMG_PATH")" "$(basename "$ZIP_PATH")" > SHA256SUMS.txt)

echo "==> Done:"
ls -lh "$APP_DIR" "$DMG_PATH" "$ZIP_PATH" "$BIN_DIR/SHA256SUMS.txt"
