#!/usr/bin/env bash
# s81 — build the iOS control into a runnable simulator .app WITHOUT an
# .xcodeproj. Keeps the measurement path scriptable and reproducible: swiftc
# straight to an executable, then hand-assemble the bundle.
#
#   ./build-sim.sh            # build only
#   ./build-sim.sh run 1000   # build, install, launch with 1000 rows
set -euo pipefail

cd "$(dirname "$0")"
APP_NAME=S81Control
BUNDLE_ID=dev.cljgo.s81
OUT=.build
SDK=$(xcrun --sdk iphonesimulator --show-sdk-path)
TARGET=arm64-apple-ios18.0-simulator

rm -rf "$OUT/$APP_NAME.app"
mkdir -p "$OUT/$APP_NAME.app"

# -O so the measurement reflects release codegen, not debug.
swiftc -target "$TARGET" -sdk "$SDK" -O \
  -swift-version 6 -strict-concurrency=complete \
  -emit-executable -o "$OUT/$APP_NAME.app/$APP_NAME" \
  Sources/*.swift

cat > "$OUT/$APP_NAME.app/Info.plist" <<PLIST
<?xml version="1.0" encoding="UTF-8"?>
<!DOCTYPE plist PUBLIC "-//Apple//DTD PLIST 1.0//EN" "http://www.apple.com/DTDs/PropertyList-1.0.dtd">
<plist version="1.0">
<dict>
  <key>CFBundleExecutable</key><string>$APP_NAME</string>
  <key>CFBundleIdentifier</key><string>$BUNDLE_ID</string>
  <key>CFBundleName</key><string>$APP_NAME</string>
  <key>CFBundleVersion</key><string>1</string>
  <key>CFBundleShortVersionString</key><string>1.0</string>
  <key>CFBundlePackageType</key><string>APPL</string>
  <key>LSRequiresIPhoneOS</key><true/>
  <key>UILaunchScreen</key><dict/>
  <key>MinimumOSVersion</key><string>18.0</string>
  <key>CFBundleSupportedPlatforms</key><array><string>iPhoneSimulator</string></array>
</dict>
</plist>
PLIST

BYTES=$(stat -f%z "$OUT/$APP_NAME.app/$APP_NAME")
echo "built: $OUT/$APP_NAME.app  (executable ${BYTES} bytes)"

if [ "${1:-}" = "run" ]; then
  ROWS=${2:-100}
  DEVICE=${S81_DEVICE:-"iPhone 17 Pro"}
  xcrun simctl boot "$DEVICE" 2>/dev/null || true
  xcrun simctl bootstatus "$DEVICE" -b >/dev/null 2>&1 || true
  xcrun simctl install "$DEVICE" "$OUT/$APP_NAME.app"
  # simctl reports the launched pid; cold-start timing is measured separately
  # from the log stream, not from this call.
  xcrun simctl launch --console-pty \
    --setenv S81_ROWS="$ROWS" "$DEVICE" "$BUNDLE_ID"
fi
