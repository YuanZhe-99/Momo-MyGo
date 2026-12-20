"""Exercise native channel checks with small synthetic ARM64 packages."""

import os
from pathlib import Path
import struct
import tempfile
import unittest
from unittest.mock import patch
import zipfile

from verify import verify


class ChannelTest(unittest.TestCase):
    """Guard incremental builds against an old native input and channel leakage."""

    def test_channel_inputs(self):
        """Only the current full engine may be packaged, even when both builds share a directory."""
        elf = bytearray(64 + 2 * 56)
        elf[:6] = b"\x7fELF\x02\x01"
        struct.pack_into("<HH", elf, 16, 3, 183)
        struct.pack_into("<Q", elf, 32, 64)
        struct.pack_into("<HH", elf, 54, 56, 2)
        struct.pack_into("<II6Q", elf, 64, 1, 5, 0, 0, 0, 0, 0, 16384)
        struct.pack_into("<I", elf, 120, 3)
        with tempfile.TemporaryDirectory() as tmp, patch.dict(os.environ, MEDIA_ARIA_JNI=tmp):
            engine = Path(tmp, "arm64-v8a", "libaria2c.so")
            engine.parent.mkdir()
            for suffix, base in [(".apk", "lib/"), (".aab", "base/lib/")]:
                with self.subTest(suffix=suffix):
                    package = Path(tmp, "channel" + suffix)
                    engine.write_bytes(elf + b"first")
                    with zipfile.ZipFile(package, "w") as archive:
                        archive.writestr(base + "arm64-v8a/libmygoapp.so", elf)
                    verify(package, False)
                    with self.assertRaises(ValueError):
                        verify(package, True)
                    with zipfile.ZipFile(package, "a") as archive:
                        archive.write(engine, base + "arm64-v8a/libaria2c.so")
                    verify(package, True)
                    with self.assertRaises(ValueError):
                        verify(package, False)
                    engine.write_bytes(elf + b"other")
                    with self.assertRaises(ValueError):
                        verify(package, True)
