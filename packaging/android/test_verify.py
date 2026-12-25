"""Exercise native channel checks with small synthetic ARM64 packages."""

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
