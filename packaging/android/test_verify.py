"""Exercise unified Android ARM64 package and manifest checks with small synthetic packages."""

import os
from pathlib import Path
import struct
import tempfile
import unittest
from unittest.mock import patch
import zipfile

from verify import check_manifest_tree, verify


SAMPLE_MANIFEST_TREE = """\
N: android=http://schemas.android.com/apk/res/android
  E: manifest (line=2)
    A: package="com.yuanzhe.momomygo" (Raw: "com.yuanzhe.momomygo")
    E: queries (line=10)
      E: package (line=11)
        A: android:name(0x01010003)="com.yuanzhe.easytiermygo" (Raw: "com.yuanzhe.easytiermygo")
      E: intent (line=12)
        E: action (line=13)
          A: android:name(0x01010003)="android.intent.action.MAIN" (Raw: "android.intent.action.MAIN")
        E: category (line=14)
          A: android:name(0x01010003)="android.intent.category.LAUNCHER" (Raw: "android.intent.category.LAUNCHER")
      E: intent (line=16)
        E: action (line=17)
          A: android:name(0x01010003)="com.yuanzhe.mygo.action.IDENTITY_PROVIDER" (Raw: "com.yuanzhe.mygo.action.IDENTITY_PROVIDER")
      E: intent (line=19)
        E: action (line=20)
          A: android:name(0x01010003)="com.yuanzhe.easytiermygo.action.MYGO_NETBRIDGE" (Raw: "com.yuanzhe.easytiermygo.action.MYGO_NETBRIDGE")
    E: application (line=25)
      E: provider (line=30)
        A: android:name(0x01010003)="com.github.yuanzhe_99.mygo_mediacore.androidhost.MyGoIdentityProvider" (Raw: "com.github.yuanzhe_99.mygo_mediacore.androidhost.MyGoIdentityProvider")
        A: android:exported(0x01010010)=(type 0x12)0xffffffff
        A: android:authorities(0x01010018)="com.yuanzhe.momomygo.mygo.netid" (Raw: "com.yuanzhe.momomygo.mygo.netid")
        E: intent-filter (line=34)
          E: action (line=35)
            A: android:name(0x01010003)="com.yuanzhe.mygo.action.IDENTITY_PROVIDER" (Raw: "com.yuanzhe.mygo.action.IDENTITY_PROVIDER")
"""


def _make_elf(executable=False, align=16384):
    ph_count = 2 if executable else 1
    elf = bytearray(64 + ph_count * 56)
    elf[:6] = b"\x7fELF\x02\x01"
    struct.pack_into("<HH", elf, 16, 3, 183)
    struct.pack_into("<Q", elf, 32, 64)
    struct.pack_into("<HH", elf, 54, 56, ph_count)
    struct.pack_into("<II6Q", elf, 64, 1, 5, 0, 0, 0, 0, 0, align)
    if executable:
        struct.pack_into("<I", elf, 120, 3)
    return bytes(elf)


class UnifiedAndroidPackageTest(unittest.TestCase):
    """Guard unified Android builds against missing, stale, or misaligned native libraries."""

    def test_unified_native_inputs(self):
        """Unified APK and AAB must bundle aligned libmygoapp.so, libaria2c.so, and libeasytier_ffi.so matching JNI inputs."""
        app_elf = _make_elf(executable=False, align=16384)
        aria_elf = _make_elf(executable=True, align=16384)
        et_elf = _make_elf(executable=False, align=16384)
        bad_align_et = _make_elf(executable=False, align=4096)

        with tempfile.TemporaryDirectory() as tmp, patch.dict(os.environ, MEDIA_JNI_LIBS=tmp, MEDIA_ARIA_JNI=tmp):
            abi_dir = Path(tmp, "arm64-v8a")
            abi_dir.mkdir()
            aria_file = abi_dir / "libaria2c.so"
            et_file = abi_dir / "libeasytier_ffi.so"

            for suffix, base in [(".apk", "lib/"), (".aab", "base/lib/")]:
                with self.subTest(suffix=suffix):
                    package = Path(tmp, "unified" + suffix)
                    aria_file.write_bytes(aria_elf + b"aria-v1")
                    et_file.write_bytes(et_elf + b"et-v2.7.2")

                    # Missing libaria2c.so and libeasytier_ffi.so must fail.
                    with zipfile.ZipFile(package, "w") as archive:
                        archive.writestr(base + "arm64-v8a/libmygoapp.so", app_elf)
                    with self.assertRaises(ValueError):
                        verify(package)

                    # Missing libeasytier_ffi.so must fail.
                    with zipfile.ZipFile(package, "a") as archive:
                        archive.write(aria_file, base + "arm64-v8a/libaria2c.so")
                    with self.assertRaises(ValueError):
                        verify(package)

                    # All three aligned & matching native inputs must succeed.
                    with zipfile.ZipFile(package, "a") as archive:
                        archive.write(et_file, base + "arm64-v8a/libeasytier_ffi.so")
                    verify(package)

                    # Stale libeasytier_ffi.so vs build input must fail.
                    et_file.write_bytes(et_elf + b"et-different")
                    with self.assertRaises(ValueError):
                        verify(package)

                    # Restore et_file; stale libaria2c.so must fail.
                    et_file.write_bytes(et_elf + b"et-v2.7.2")
                    aria_file.write_bytes(aria_elf + b"aria-other")
                    with self.assertRaises(ValueError):
                        verify(package)

                    # 4 KB misaligned libeasytier_ffi.so must fail.
                    aria_file.write_bytes(aria_elf + b"aria-v1")
                    et_file.write_bytes(bad_align_et)
                    with zipfile.ZipFile(package, "w") as archive:
                        archive.writestr(base + "arm64-v8a/libmygoapp.so", app_elf)
                        archive.write(aria_file, base + "arm64-v8a/libaria2c.so")
                        archive.write(et_file, base + "arm64-v8a/libeasytier_ffi.so")
                    with self.assertRaises(ValueError):
                        verify(package)

    def test_merged_manifest_provider_and_queries(self):
        """Merged AndroidManifest.xml must export MyGoIdentityProvider and declare sibling queries."""
        check_manifest_tree(SAMPLE_MANIFEST_TREE, "com.yuanzhe.momomygo")
        with self.assertRaises(ValueError):
            check_manifest_tree(SAMPLE_MANIFEST_TREE.replace("com.yuanzhe.momomygo.mygo.netid", "other.netid"), "com.yuanzhe.momomygo")
        with self.assertRaises(ValueError):
            check_manifest_tree(SAMPLE_MANIFEST_TREE.replace("0xffffffff", "0x0"), "com.yuanzhe.momomygo")
        with self.assertRaises(ValueError):
            check_manifest_tree(SAMPLE_MANIFEST_TREE.replace("com.yuanzhe.easytiermygo.action.MYGO_NETBRIDGE", "other.action"), "com.yuanzhe.momomygo")
        with self.assertRaises(ValueError):
            check_manifest_tree(SAMPLE_MANIFEST_TREE.replace("E: queries", "E: other"), "com.yuanzhe.momomygo")
