#!/bin/sh
# Builds build/mac-arm64/Libredive.app on a Mac with Go and Git on PATH
# (Node.js and npm too, unless SKIP_WEB=1 and web/dist is already built).
# The app is signed ad hoc unless SIGN_IDENTITY names a Developer ID, which
# also gets a secure timestamp (notarization requires one).
#
# NOTARIZE=1 (Developer ID only) then notarizes and staples the app, packs
# it with an Applications link into Libredive-<version>-arm64.dmg, signs,
# notarizes and staples the disk image, and checks both with Gatekeeper.
# Credentials: NOTARY_PROFILE (a notarytool keychain profile), or an App
# Store Connect API key as NOTARY_KEY (.p8 path), NOTARY_KEY_ID and
# NOTARY_ISSUER. Both submissions upload to Apple's notary service.
#
# macOS keeps Screen Recording, Accessibility and Input Monitoring per
# signed bundle: keep BUNDLE_ID (kr.co.imsvai.libredive) and the signing
# identity the same across builds, or the person has to grant them again.
# Grants made to an earlier ID (test builds used com.imsvai.libredive) do
# not carry over; remove that stale entry in System Settings.
set -eu
cd "$(dirname "$0")"

BUNDLE_ID=${BUNDLE_ID:-kr.co.imsvai.libredive}
SIGN_IDENTITY=${SIGN_IDENTITY:--}
out=build/mac-arm64
app=$out/Libredive.app

commit=$(git rev-parse HEAD)
short=$(git rev-parse --short HEAD)
stamp=$(date -u +%s)
version=$(TZ=Asia/Seoul date +%y%m%d)-$short

# SKIP_WEB=1 uses web/dist as it is (go build fails without it).
if [ "${SKIP_WEB:-}" != 1 ]; then
	(cd web && npm ci && npm run build)
fi

[ -f third_party/paddock/go.mod ] || git submodule update --init -- third_party/paddock
[ "$(git -C third_party/paddock rev-parse HEAD)" = 0dc5728a8091253fd4e15226eada10a547cd1694 ] || { echo "Unexpected paddock revision" >&2; exit 1; }
[ -z "$(git -C third_party/paddock status --porcelain)" ] || { echo "Dirty paddock checkout" >&2; exit 1; }

# A secure timestamp needs Apple's timestamp server; ad hoc builds skip it.
timestamp=--timestamp=none
[ "$SIGN_IDENTITY" = - ] || timestamp=--timestamp
if [ "${NOTARIZE:-}" = 1 ]; then
	[ "$SIGN_IDENTITY" != - ] || { echo "NOTARIZE=1 needs a Developer ID SIGN_IDENTITY" >&2; exit 1; }
	[ -n "${NOTARY_PROFILE:-}" ] || { [ -n "${NOTARY_KEY:-}" ] && [ -n "${NOTARY_KEY_ID:-}" ] && [ -n "${NOTARY_ISSUER:-}" ]; } ||
		{ echo "NOTARIZE=1 needs NOTARY_PROFILE, or NOTARY_KEY, NOTARY_KEY_ID and NOTARY_ISSUER" >&2; exit 1; }
fi

rm -rf "$app"
mkdir -p "$app/Contents/MacOS" "$app/Contents/Resources"
export GOOS=darwin GOARCH=arm64 CGO_ENABLED=0 GOWORK=off
go build -trimpath -buildvcs=false \
	-ldflags="-s -w -X github.com/IMSVAI/libredive/internal/updater.Version=$version -X github.com/IMSVAI/libredive/internal/updater.BuiltAt=$stamp" \
	-o "$app/Contents/MacOS/libredive" ./cmd/libredive
# Next to libredive: the GUI's -bin default is its own directory.
go -C third_party/paddock build -trimpath -buildvcs=false -ldflags="-s -w" -o "../../$app/Contents/MacOS/paddock" ./cmd/paddock
# Local Whisper: whisper.cpp's macOS framework (Metal + Accelerate), arm64 only.
framework=$(./third_party/whisper/fetch-mac.sh)
mkdir -p "$app/Contents/Frameworks"
cp -R "$framework" "$app/Contents/Frameworks/"
lipo -thin arm64 "$framework/whisper" -output "$app/Contents/Frameworks/whisper.framework/Versions/A/whisper"

cat > "$app/Contents/Info.plist" <<EOF
<?xml version="1.0" encoding="UTF-8"?>
<!DOCTYPE plist PUBLIC "-//Apple//DTD PLIST 1.0//EN" "http://www.apple.com/DTDs/PropertyList-1.0.dtd">
<plist version="1.0">
<dict>
	<key>CFBundleIdentifier</key><string>$BUNDLE_ID</string>
	<key>CFBundleName</key><string>Libredive</string>
	<key>CFBundleDisplayName</key><string>Libredive</string>
	<key>CFBundleExecutable</key><string>libredive</string>
	<key>CFBundlePackageType</key><string>APPL</string>
	<key>CFBundleShortVersionString</key><string>$version</string>
	<key>CFBundleVersion</key><string>$stamp</string>
	<key>LSMinimumSystemVersion</key><string>13.0</string>
	<key>LSApplicationCategoryType</key><string>public.app-category.productivity</string>
	<key>NSHighResolutionCapable</key><true/>
	<key>NSSupportsAutomaticGraphicsSwitching</key><true/>
	<key>NSMicrophoneUsageDescription</key><string>Libredive uses the microphone for voice conversations with your agent.</string>
	<key>NSAppTransportSecurity</key><dict><key>NSAllowsLocalNetworking</key><true/></dict>
</dict>
</plist>
EOF
printf 'APPL????' > "$app/Contents/PkgInfo"

codesign --force --options runtime "$timestamp" --sign "$SIGN_IDENTITY" "$app/Contents/Frameworks/whisper.framework"
codesign --force --options runtime "$timestamp" --identifier "$BUNDLE_ID.paddock" --sign "$SIGN_IDENTITY" "$app/Contents/MacOS/paddock"
# An ad hoc signature has no team, so the hardened runtime's library
# validation would refuse whisper.framework; a Developer ID build signs both
# with one team and keeps validation on.
library=
[ "$SIGN_IDENTITY" != - ] || library='<key>com.apple.security.cs.disable-library-validation</key><true/>'
# The hardened runtime blocks the microphone without this entitlement.
cat > "$out/entitlements.plist" <<EOF
<?xml version="1.0" encoding="UTF-8"?>
<!DOCTYPE plist PUBLIC "-//Apple//DTD PLIST 1.0//EN" "http://www.apple.com/DTDs/PropertyList-1.0.dtd">
<plist version="1.0"><dict><key>com.apple.security.device.audio-input</key><true/>$library</dict></plist>
EOF
codesign --force --options runtime "$timestamp" --identifier "$BUNDLE_ID" --entitlements "$out/entitlements.plist" --sign "$SIGN_IDENTITY" "$app"
codesign --verify --strict "$app"

(cd "$out" && shasum -a 256 Libredive.app/Contents/MacOS/libredive Libredive.app/Contents/MacOS/paddock Libredive.app/Contents/Frameworks/whisper.framework/Versions/A/whisper > SHA256SUMS)
printf '{"version":"%s","commit":"%s","builtAt":%s}\n' "$version" "$commit" "$stamp" > "$out/VERSION"

# submit FILE NAME notarizes FILE and keeps the result (and on failure the
# notary log) as notary-NAME.json in $out. Arguments never echo the key.
submit() {
	if [ -n "${NOTARY_PROFILE:-}" ]; then
		xcrun notarytool submit "$1" --keychain-profile "$NOTARY_PROFILE" --wait --timeout 45m --output-format json
	else
		xcrun notarytool submit "$1" --key "$NOTARY_KEY" --key-id "$NOTARY_KEY_ID" --issuer "$NOTARY_ISSUER" --wait --timeout 45m --output-format json
	fi > "$out/notary-$2.json" || true
	if ! grep -q '"status" *: *"Accepted"' "$out/notary-$2.json"; then
		id=$(sed -n 's/.*"id" *: *"\([^"]*\)".*/\1/p' "$out/notary-$2.json" | head -1)
		if [ -n "$id" ] && [ -n "${NOTARY_PROFILE:-}" ]; then
			xcrun notarytool log "$id" --keychain-profile "$NOTARY_PROFILE" "$out/notary-$2-log.json" || true
		elif [ -n "$id" ]; then
			xcrun notarytool log "$id" --key "$NOTARY_KEY" --key-id "$NOTARY_KEY_ID" --issuer "$NOTARY_ISSUER" "$out/notary-$2-log.json" || true
		fi
		echo "Notarization of $1 was not accepted; see $out/notary-$2.json" >&2
		exit 1
	fi
}

if [ "${NOTARIZE:-}" = 1 ]; then
	# The app first, so its stapled ticket also works offline once copied out.
	zip=$out/Libredive-notarize.zip
	rm -f "$zip"
	ditto -c -k --keepParent "$app" "$zip"
	submit "$zip" app
	rm -f "$zip"
	xcrun stapler staple "$app"

	dmg=$out/Libredive-$version-arm64.dmg
	stage=$out/dmg-stage
	rm -rf "$stage" "$dmg"
	mkdir -p "$stage"
	ditto "$app" "$stage/Libredive.app"
	ln -s /Applications "$stage/Applications"
	hdiutil create -volname Libredive -srcfolder "$stage" -fs HFS+ -format UDZO -ov "$dmg"
	rm -rf "$stage"
	codesign --force --timestamp --sign "$SIGN_IDENTITY" "$dmg"
	submit "$dmg" dmg
	xcrun stapler staple "$dmg"

	xcrun stapler validate "$app"
	xcrun stapler validate "$dmg"
	spctl --assess --type execute -vv "$app"
	spctl --assess --type open --context context:primary-signature -vv "$dmg"
	(cd "$out" && shasum -a 256 "$(basename "$dmg")" > "$(basename "$dmg").sha256")
	echo "Notarized: $dmg"
fi
echo "Version $version: $app"
