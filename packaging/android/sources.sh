#!/usr/bin/env bash
# Bundle the exact native engine source archives verified by MediaCore (aria2 + EasyTier),
# their licenses/notices, and rebuild scripts for the unified Android ARM64 release.
set -euo pipefail
core=$1
cache=$2
et_cache=$3
output=$4
et_tag=${EASYTIER_TAG:-v2.7.2}
stage=$(mktemp -d)
trap 'rm -rf -- "$stage"' EXIT

cp "$core/tools/build_android_aria2.sh" "$stage/"
cp "$core/tools/build_android_easytier.sh" "$stage/"
cp "$core/THIRD_PARTY_NOTICES.md" "$stage/"

cp "$cache/aria2-1.37.0.tar.xz" "$cache/openssl-3.5.10.tar.gz" "$cache/zlib-1.3.1.tar.gz" "$stage/"
tar -xOf "$stage/aria2-1.37.0.tar.xz" aria2-1.37.0/COPYING > "$stage/aria2-COPYING"
tar -xOf "$stage/aria2-1.37.0.tar.xz" aria2-1.37.0/AUTHORS > "$stage/aria2-AUTHORS"
tar -xOf "$stage/openssl-3.5.10.tar.gz" openssl-3.5.10/LICENSE.txt > "$stage/OpenSSL-LICENSE"
tar -xOf "$stage/zlib-1.3.1.tar.gz" zlib-1.3.1/LICENSE > "$stage/zlib-LICENSE"

# Package pinned EasyTier source archive & LGPL-3.0 license matching bundled libeasytier_ffi.so.
et_tar="$stage/easytier-${et_tag}.tar.gz"
et_git=""
for cand in "$et_cache" "$et_cache/src" "$et_cache/easytier" "$et_cache/EasyTier" "$et_cache/easytier-${et_tag}"; do
  if [ -d "$cand/.git" ]; then
    et_git="$cand"
    break
  fi
done
if [ -n "$et_git" ]; then
  git -C "$et_git" archive --format=tar.gz --prefix="EasyTier-${et_tag#v}/" HEAD > "$et_tar"
  cp "$et_git/LICENSE" "$stage/EasyTier-LICENSE"
else
  cached_et="$cache/easytier-${et_tag}.tar.gz"
  if [ ! -f "$cached_et" ]; then
    mkdir -p "$cache"
    curl -fsSL "https://github.com/EasyTier/EasyTier/archive/refs/tags/${et_tag}.tar.gz" -o "$cached_et.tmp"
    mv "$cached_et.tmp" "$cached_et"
  fi
  cp "$cached_et" "$et_tar"
  tar -xOf "$et_tar" "EasyTier-${et_tag#v}/LICENSE" > "$stage/EasyTier-LICENSE"
fi

cat > "$stage/README.txt" <<'EOF'
Android ARM64 bundled native engines (aria2 + EasyTier FFI)

Use Linux, an Android NDK (CI uses 29.0.14206865), make, Perl, pkg-config, tar (xz/gzip),
Rust (stable toolchain with the aarch64-linux-android target), protobuf-compiler, and libclang.
Set ANDROID_NDK_HOME to the NDK directory, then run from this extracted directory:

  SOURCE_CACHE="$PWD" bash build_android_aria2.sh "$PWD/jniLibs" arm64-v8a
  bash build_android_easytier.sh "$PWD/jniLibs" arm64-v8a

build_android_aria2.sh verifies each aria2/OpenSSL/zlib source digest before extraction.
build_android_easytier.sh builds pinned EasyTier v2.7.2 (easytier-ffi) with 16 KB ELF page
alignment for arm64-v8a. See the upstream archives and THIRD_PARTY_NOTICES.md for full
copyright notices, GPL-2.0-or-later (with OpenSSL exception), and LGPL-3.0-only terms.
EOF
tar -cf "$output" -C "$stage" .
