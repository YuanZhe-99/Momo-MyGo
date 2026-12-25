#!/usr/bin/env bash
# Build a complete ARM64 channel. The optional second argument is -debug.
set -euo pipefail
cd "$(dirname "$0")/../.."
channel=${1:-full}
if (($#)); then shift; fi
sdk=${ANDROID_HOME:-${ANDROID_SDK_ROOT:?set ANDROID_HOME}}
export ANDROID_NDK_HOME=${ANDROID_NDK_HOME:-"$sdk/ndk/29.0.14206865"}
bt="$sdk/build-tools/36.0.0"
version=$(sed -n 's/^var Version = "\(.*\)"$/\1/p' internal/version/version.go)
test -n "$version"
out="$PWD/build/channels"
mkdir -p "$out"
name="Momo-MyGo-$version-android-arm64"
case "$channel" in
  full)
    core=$(go list -f '{{.Module.Dir}}' github.com/YuanZhe-99/MyGo-MediaCore/download)
    test -f "$core/tools/build_android_aria2.sh"
    export MEDIA_ARIA_JNI="$PWD/build/full/jniLibs"
    export SOURCE_CACHE=${SOURCE_CACHE:-"$PWD/build/aria-sources"}
    bash "$core/tools/build_android_aria2.sh" "$MEDIA_ARIA_JNI" arm64-v8a
    bash packaging/android/sources.sh "$core" "$SOURCE_CACHE" "$out/$name-sources.tar"
    ;;
  store)
    export GOFLAGS="${GOFLAGS:+$GOFLAGS }-tags=store"
    name+="-store"
    ;;
  *) echo 'usage: build.sh [full|store] [-debug]' >&2; exit 2 ;;
esac
for attempt in 1 2 3; do
  if go tool mygo build -platform android/arm64 "$@" .; then break; fi
  if ((attempt == 3)); then exit 1; fi
  sleep $((attempt * 30))
done
prefix="build/android/momo-mygo-$version"
python3 packaging/android/verify.py "$channel" "$prefix.apk" "$prefix.aab"
"$bt/aapt2" dump xmltree "$prefix.apk" --file AndroidManifest.xml | python3 packaging/android/verify.py --check-manifest com.yuanzhe.momomygo
"$bt/zipalign" -c -P 16 4 "$prefix.apk"
"$bt/apksigner" verify "$prefix.apk"
cp "$prefix.apk" "$out/$name.apk"
cp "$prefix.aab" "$out/$name.aab"
