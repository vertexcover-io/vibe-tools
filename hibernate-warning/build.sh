#!/usr/bin/env bash
# AI-generated. See PROMPT.md for the prompts and model used.
set -euo pipefail

cd "$(dirname "$0")"
version="${1:-0.0.0}"
min_macos="13.0"
name="Hibernate Warning"
stage="build/stage"
contents="$stage/$name.app/Contents"

rm -rf build
mkdir -p "$contents/MacOS"

for arch in arm64 x86_64; do
  swiftc -swift-version 6 -parse-as-library -O -target "$arch-apple-macos$min_macos" \
    hibernate-warning.swift -o "build/$arch" &
  pids+=("$!")
done
for pid in "${pids[@]}"; do wait "$pid"; done
lipo -create build/arm64 build/x86_64 -output "$contents/MacOS/hibernate-warning"

cat > "$contents/Info.plist" <<PLIST
<?xml version="1.0" encoding="UTF-8"?>
<!DOCTYPE plist PUBLIC "-//Apple//DTD PLIST 1.0//EN" "http://www.apple.com/DTDs/PropertyList-1.0.dtd">
<plist version="1.0">
<dict>
  <key>CFBundleIdentifier</key><string>io.vertexcover.hibernate-warning</string>
  <key>CFBundleName</key><string>$name</string>
  <key>CFBundleExecutable</key><string>hibernate-warning</string>
  <key>CFBundlePackageType</key><string>APPL</string>
  <key>CFBundleShortVersionString</key><string>$version</string>
  <key>CFBundleVersion</key><string>$version</string>
  <key>LSMinimumSystemVersion</key><string>$min_macos</string>
  <key>LSUIElement</key><true/>
</dict>
</plist>
PLIST

codesign --force --sign - "$stage/$name.app"
codesign --verify --strict "$stage/$name.app"
ln -s /Applications "$stage/Applications"
hdiutil create -quiet -volname "$name" -srcfolder "$stage" -format UDZO "build/hibernate-warning.dmg"
echo "built $PWD/build/hibernate-warning.dmg"
