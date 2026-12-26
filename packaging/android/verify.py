"""Check native libraries, ABI, PIE, 16 KB ELF page alignment, and merged manifest in the unified Android APK or AAB."""

import argparse
import os
from pathlib import Path
import re
import struct
import sys
import zipfile


EXPECTED_LIBS = (
    ("libmygoapp.so", False, False),
    ("libaria2c.so", True, True),
    ("libeasytier_ffi.so", False, True),
)


def check_elf(data, executable):
    """Check uncompressed ELF64 program headers, including compressed APK entries."""
    if data[:6] != b"\x7fELF\x02\x01" or struct.unpack_from("<HH", data, 16) != (3, 183):
        raise ValueError("expected a little-endian AArch64 ET_DYN file")
    offset = struct.unpack_from("<Q", data, 32)[0]
    stride, count = struct.unpack_from("<HH", data, 54)
    if stride < 56 or offset + count * stride > len(data):
        raise ValueError("invalid ELF program headers")
    loads = 0
    interpreter = False
    for index in range(count):
        kind, _, pos, address, _, _, _, align = struct.unpack_from("<II6Q", data, offset + index * stride)
        interpreter |= kind == 3
        if kind == 1:
            if align < 16384 or (address - pos) % 16384:
                raise ValueError("misaligned ELF LOAD segment")
            loads += 1
    if not loads or (executable and not interpreter):
        raise ValueError("missing ELF LOAD or executable interpreter")
    return loads


def check_manifest_tree(xmltree, app_id):
    """Verify merged aapt2 dump xmltree output exports MyGoIdentityProvider and declares sibling <queries>."""
    if not app_id:
        raise ValueError("app_id is required")
    want_authority = f"{app_id}.mygo.netid"
    if f'"{want_authority}"' not in xmltree:
        raise ValueError(f"merged AndroidManifest.xml missing provider authority {want_authority}")
    if "MyGoIdentityProvider" not in xmltree:
        raise ValueError("merged AndroidManifest.xml missing MyGoIdentityProvider")

    # Verify the provider element hosting MyGoIdentityProvider is exported=true
    # (scoping strictly to that <provider> subtree so sibling elements never bleed in).
    lines = xmltree.splitlines()
    matched_provider = None
    for idx, line in enumerate(lines):
        m = re.match(r"^(\s*)E:\s+provider\b", line)
        if not m:
            continue
        indent = len(m.group(1))
        end = idx + 1
        while end < len(lines):
            nxt = re.match(r"^(\s*)E:\s+", lines[end])
            if nxt and len(nxt.group(1)) <= indent:
                break
            end += 1
        block = "\n".join(lines[idx:end])
        if "MyGoIdentityProvider" in block and f'"{want_authority}"' in block:
            matched_provider = block
            break
    if matched_provider is None:
        raise ValueError(f"provider block for MyGoIdentityProvider with authority {want_authority} not found")
    if not re.search(r":exported\([^)]*\)\s*=\s*(?:true|\(type 0x12\)0xffffffff)", matched_provider, re.IGNORECASE):
        raise ValueError('MyGoIdentityProvider must have android:exported="true"')

    # Verify <queries> contains EasyTier MyGo package, LAUNCHER fallback, and MyGo actions.
    if not re.search(r"(?m)^\s*E:\s+queries\b", xmltree):
        raise ValueError("merged AndroidManifest.xml missing <queries> block")
    required_tokens = [
        "com.yuanzhe.easytiermygo",
        "android.intent.action.MAIN",
        "android.intent.category.LAUNCHER",
        "com.yuanzhe.mygo.action.IDENTITY_PROVIDER",
        "com.yuanzhe.easytiermygo.action.MYGO_NETBRIDGE",
    ]
    for token in required_tokens:
        if f'"{token}"' not in xmltree:
            raise ValueError(f"merged AndroidManifest.xml missing required query/action token {token}")


def verify(path):
    """Verify the unified Android APK/AAB bundles libmygoapp.so, libaria2c.so, and libeasytier_ffi.so with 16 KB ELF alignment."""
    base = "base/" if path.suffix == ".aab" else ""
    jni = os.environ.get("MEDIA_JNI_LIBS") or os.environ.get("MEDIA_ARIA_JNI")
    expected = {base + "lib/arm64-v8a/" + lib: (exe, match_jni) for lib, exe, match_jni in EXPECTED_LIBS}
    with zipfile.ZipFile(path) as archive:
        native = [name for name in archive.namelist() if name.endswith(".so")]
        if sorted(native) != sorted(expected.keys()):
            raise ValueError(f"{path.name} unexpected native entries {native} (expected {sorted(expected.keys())})")
        for name in sorted(native):
            data = archive.read(name)
            executable, match_jni = expected[name]
            loads = check_elf(data, executable)
            if match_jni and jni:
                lib_name = Path(name).name
                expected_bytes = Path(jni, "arm64-v8a", lib_name).read_bytes()
                if data != expected_bytes:
                    raise ValueError(f"{path.name} {lib_name} differs from the build input")
            print(path.name, name, loads, "aligned LOAD segments")


if __name__ == "__main__":
    parser = argparse.ArgumentParser(description=__doc__)
    parser.add_argument("--check-manifest", metavar="APP_ID", help="verify aapt2 dump xmltree AndroidManifest output from stdin")
    parser.add_argument("packages", nargs="*", type=Path)
    args = parser.parse_args()
    if args.check_manifest:
        check_manifest_tree(sys.stdin.read(), args.check_manifest)
        print("AndroidManifest.xml verified for", args.check_manifest)
        sys.exit(0)
    if not args.packages:
        parser.error("at least one package is required unless --check-manifest is passed")
    for package in args.packages:
        verify(package)
