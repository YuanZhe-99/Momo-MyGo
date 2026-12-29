#!/usr/bin/env bash
# Build the unified Android ARM64 package (libmygoapp.so + libaria2c.so + libeasytier_ffi.so).
# Optional arguments (for example -debug) are forwarded to `go tool mygo build`.
set -euo pipefail
cd "$(dirname "$0")/../.."
if (($#)) && [ "$1" = "full" ]; then shift; fi
if (($#)) && [ "$1" = "store" ]; then
  echo "error: the legacy 'store' Android channel has been removed; Momo MyGo ships one unified Android build." >&2
  exit 2
fi
sdk=${ANDROID_HOME:-${ANDROID_SDK_ROOT:?set ANDROID_HOME}}
export ANDROID_NDK_HOME=${ANDROID_NDK_HOME:-"$sdk/ndk/29.0.14206865"}
bt="$sdk/build-tools/36.0.0"
version=$(sed -n 's/^var Version = "\(.*\)"$/\1/p' internal/version/version.go)
test -n "$version"
out="$PWD/build/channels"
mkdir -p "$out"
name="Momo-MyGo-$version-android-arm64"
core=$(go list -f '{{.Module.Dir}}' github.com/YuanZhe-99/MyGo-MediaCore/download)
test -f "$core/tools/build_android_aria2.sh"
test -f "$core/tools/build_android_easytier.sh"
export MEDIA_JNI_LIBS="$PWD/build/full/jniLibs"
export MEDIA_ARIA_JNI="$MEDIA_JNI_LIBS"
export SOURCE_CACHE=${SOURCE_CACHE:-"$PWD/build/aria-sources"}
export EASYTIER_BUILD_CACHE=${EASYTIER_BUILD_CACHE:-"$PWD/build/easytier-build"}
# In CI the engines have independent inputs. Keep the local low-resource path.
if [[ ${GITHUB_ACTIONS:-} == true ]]; then
  stage=$(mktemp -d)
  trap 'rm -rf -- "$stage"' EXIT
  JOBS=2 bash "$core/tools/build_android_aria2.sh" "$stage/aria" arm64-v8a &
  aria=$!
  CARGO_BUILD_JOBS=2 bash "$core/tools/build_android_easytier.sh" "$stage/mesh" arm64-v8a &
  mesh=$!
  failed=0
  wait "$aria" || failed=1
  wait "$mesh" || failed=1
  ((failed == 0)) || exit 1
  mkdir -p "$MEDIA_JNI_LIBS/arm64-v8a"
  install -m 755 "$stage/aria/arm64-v8a/libaria2c.so" "$stage/mesh/arm64-v8a/libeasytier_ffi.so" "$MEDIA_JNI_LIBS/arm64-v8a/"
else
  bash "$core/tools/build_android_aria2.sh" "$MEDIA_JNI_LIBS" arm64-v8a
  bash "$core/tools/build_android_easytier.sh" "$MEDIA_JNI_LIBS" arm64-v8a
fi
bash packaging/android/sources.sh "$core" "$SOURCE_CACHE" "$EASYTIER_BUILD_CACHE" "$out/$name-sources.tar"
for attempt in 1 2 3; do
  if go tool mygo build -platform android/arm64 "$@" .; then break; fi
  if ((attempt == 3)); then exit 1; fi
  sleep $((attempt * 30))
done
prefix="build/android/momo-mygo-$version"
python3 packaging/android/verify.py "$prefix.apk" "$prefix.aab"
"$bt/aapt2" dump xmltree "$prefix.apk" --file AndroidManifest.xml | python3 packaging/android/verify.py --check-manifest com.yuanzhe.momomygo
"$bt/zipalign" -c -P 16 4 "$prefix.apk"
"$bt/apksigner" verify "$prefix.apk"
cp "$prefix.apk" "$out/$name.apk"
cp "$prefix.aab" "$out/$name.aab"
