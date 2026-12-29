#!/bin/bash
set -euo pipefail
cd "$(dirname "$0")/.."
export DEVELOPER_DIR="${DEVELOPER_DIR:-/Applications/Xcode.app/Contents/Developer}"
export SDKROOT="${SDKROOT:-$DEVELOPER_DIR/Platforms/MacOSX.platform/Developer/SDKs/MacOSX.sdk}"
config="${1:-release}"
case "$config" in debug|release) ;; *) echo "Usage: $0 [debug|release] [output directory]" >&2; exit 2;; esac
output="${2:-${TMPDIR:-.build}}"
mkdir -p .build "$output"
app="$output/Noctua.app"
stage="$(mktemp -d "$output/.noctua.XXXXXXXX")"
trap 'rm -rf "$stage"' EXIT

export CGO_ENABLED=0
go build -mod=readonly -trimpath -ldflags="-s -w" -o .build/noctua-core ../server
go build -mod=readonly -trimpath -ldflags="-s -w" -o .build/noctua-tools ./Tools
# Swift Build can otherwise stamp the deployment target as the linked SDK,
# which opts the window out of the system's current toolbar appearance.
sdk_version="$(xcrun --show-sdk-version)"
swift build --configuration "$config" --sdk "$SDKROOT" \
    -Xlinker -platform_version -Xlinker macos -Xlinker 15.0 -Xlinker "$sdk_version"
bin="$(swift build --configuration "$config" --show-bin-path)"
contents="$stage/Noctua.app/Contents"
resources="$contents/Resources"
mkdir -p "$contents/MacOS" "$resources" "$stage/AppIcon.iconset"
cp "$bin/Noctua" "$contents/MacOS/"
cp .build/noctua-core .build/noctua-tools "$resources/"
cp -R Sources/Noctua/Books "$resources/"
for bundle in "$bin"/*.bundle; do
    [[ -d "$bundle" ]] && cp -R "$bundle" "$resources/"
done
swift scripts/Icon.swift "$stage/AppIcon.iconset"
iconutil --convert icns -o "$resources/AppIcon.icns" "$stage/AppIcon.iconset"
cat > "$contents/Info.plist" <<'PLIST'
<?xml version="1.0" encoding="UTF-8"?>
<plist version="1.0"><dict>
<key>CFBundleName</key><string>Noctua</string>
<key>CFBundleDisplayName</key><string>Noctua</string>
<key>CFBundleIdentifier</key><string>app.noctua.reader</string>
<key>CFBundleExecutable</key><string>Noctua</string>
<key>CFBundleIconFile</key><string>AppIcon</string>
<key>CFBundlePackageType</key><string>APPL</string>
<key>CFBundleShortVersionString</key><string>1.0</string>
<key>CFBundleVersion</key><string>1</string>
<key>LSMinimumSystemVersion</key><string>15.0</string>
<key>CFBundleDevelopmentRegion</key><string>zh-Hans</string>
<key>CFBundleLocalizations</key><array><string>zh-Hans</string></array>
<key>NSPrincipalClass</key><string>NSApplication</string>
<key>NSHighResolutionCapable</key><true/>
<key>NSAppTransportSecurity</key><dict><key>NSAllowsLocalNetworking</key><true/></dict>
</dict></plist>
PLIST
plutil -lint "$contents/Info.plist"
codesign --force --sign - "$resources/noctua-core" "$resources/noctua-tools"
codesign --force --sign - "$stage/Noctua.app"
codesign --verify --deep --strict "$stage/Noctua.app"
if [[ -e "$app" ]]; then
    [[ ! -L "$app" && "$(plutil -extract CFBundleIdentifier raw "$app/Contents/Info.plist")" == app.noctua.reader ]] || exit 1
    mv "$app" "$stage/previous.app"
fi
mv "$stage/Noctua.app" "$app"
echo "Built $app"
