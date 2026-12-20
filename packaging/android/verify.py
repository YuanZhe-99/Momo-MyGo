"""Check the exact channel, ABI, PIE and ELF page alignment in an Android APK or bundle."""

import argparse
import os
from pathlib import Path
import struct
import zipfile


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


def verify(path, full):
    """Check the channel and compare the packaged engine with the build's JNI input when supplied."""
    base = "base/" if path.suffix == ".aab" else ""
    jni = os.environ.get("MEDIA_ARIA_JNI")
    expected = [base + "lib/arm64-v8a/libmygoapp.so"]
    if full:
        expected.append(base + "lib/arm64-v8a/libaria2c.so")
    with zipfile.ZipFile(path) as archive:
        native = [name for name in archive.namelist() if name.endswith(".so")]
        if sorted(native) != sorted(expected):
            raise ValueError(f"{path.name} unexpected native entries {native}")
        for name in native:
            data = archive.read(name)
            engine = name.endswith("libaria2c.so")
            loads = check_elf(data, engine)
            if engine and jni and data != Path(jni, "arm64-v8a", "libaria2c.so").read_bytes():
                raise ValueError(f"{path.name} libaria2c.so differs from the build input")
            print(path.name, name, loads, "aligned LOAD segments")


if __name__ == "__main__":
    parser = argparse.ArgumentParser(description=__doc__)
    parser.add_argument("channel", choices=["full", "store"])
    parser.add_argument("packages", nargs="+", type=Path)
    args = parser.parse_args()
    for package in args.packages:
        verify(package, args.channel == "full")
