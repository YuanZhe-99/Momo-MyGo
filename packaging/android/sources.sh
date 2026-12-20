#!/usr/bin/env bash
# Bundle only the exact source archives verified by MediaCore, their notices and rebuild instructions.
set -euo pipefail
core=$1
cache=$2
output=$3
stage=$(mktemp -d)
trap 'rm -rf -- "$stage"' EXIT
cp "$core/tools/build_android_aria2.sh" "$stage/"
cp "$core/THIRD_PARTY_NOTICES.md" "$stage/"
cp "$cache/aria2-1.37.0.tar.xz" "$cache/openssl-3.5.10.tar.gz" "$cache/zlib-1.3.1.tar.gz" "$stage/"
tar -xOf "$stage/aria2-1.37.0.tar.xz" aria2-1.37.0/COPYING > "$stage/aria2-COPYING"
tar -xOf "$stage/aria2-1.37.0.tar.xz" aria2-1.37.0/AUTHORS > "$stage/aria2-AUTHORS"
tar -xOf "$stage/openssl-3.5.10.tar.gz" openssl-3.5.10/LICENSE.txt > "$stage/OpenSSL-LICENSE"
tar -xOf "$stage/zlib-1.3.1.tar.gz" zlib-1.3.1/LICENSE > "$stage/zlib-LICENSE"
cat > "$stage/README.txt" <<'EOF'
Android ARM64 standalone download executable

Use Linux, an Android NDK (CI uses 29.0.14206865), make, Perl, pkg-config and tar with xz and gzip.
Set ANDROID_NDK_HOME to the NDK directory, then run from this extracted directory

SOURCE_CACHE="$PWD" bash build_android_aria2.sh "$PWD/jniLibs" arm64-v8a

The script verifies each source digest before extraction. See the upstream archives for all
copyright notices and applicable linking exceptions. The application uses the JSON-RPC interface.
EOF
tar -cf "$output" -C "$stage" .
