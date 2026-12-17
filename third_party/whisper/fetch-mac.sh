#!/bin/sh
# Prints the path of whisper.framework (macOS slice) from whisper.cpp b5907,
# the release the Windows DLLs come from. The xcframework zip is cached in
# build/ and checked against its SHA-256 before use.
set -eu
cd "$(dirname "$0")/../.."
zip=build/whisper-b5907-xcframework.zip
sum=2482ad38f3c8f25a0521d284c9ad3e5838aaa812f57c936f32624b9b7b1bc36c
mkdir -p build
if [ ! -f "$zip" ]; then
	curl -fsSL -o "$zip.part" https://github.com/ggml-org/whisper.cpp/releases/download/b5907/whisper-b5907-xcframework.zip
	mv "$zip.part" "$zip"
fi
echo "$sum  $zip" | shasum -a 256 -c - >/dev/null || { echo "Whisper SHA-256 mismatch" >&2; exit 1; }
out=build/whisper-b5907-macos
if [ ! -f "$out/whisper.framework/whisper" ]; then
	rm -rf "$out" "$out.tmp"
	mkdir -p "$out.tmp"
	unzip -q "$zip" 'build-apple/whisper.xcframework/macos-arm64_x86_64/whisper.framework/*' -d "$out.tmp"
	mv "$out.tmp/build-apple/whisper.xcframework/macos-arm64_x86_64/whisper.framework" "$out.tmp/"
	rm -rf "$out.tmp/build-apple"
	mv "$out.tmp" "$out"
fi
echo "$PWD/$out/whisper.framework"
