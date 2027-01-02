# Third-party notices

Momo MyGo is licensed under AGPL-3.0-only. It uses the following third-party software. Details and
obligations: [doc/en-us/third-party.md](doc/en-us/third-party.md).

| Component | License | Use |
|---|---|---|
| [MyGo-MediaCore v0.7.2](https://github.com/YuanZhe-99/MyGo-MediaCore/tree/v0.7.2) | AGPL-3.0-only | Media services, storage, unified 3-way peer networking (including Android in-process `libeasytier_ffi.so` driver), website sessions, playback relay, FFmpeg manager, Android bridge and workflow views |
| [MyGo-Network v0.4.0](https://github.com/YuanZhe-99/MyGo-Network/tree/v0.4.0) | MIT | Shared 4×4 `NodeID` consensus, lifecycle-aware `bridge.Manager`, unified Channel 1/2/3 `peerdisc` & `_mygo._tcp.local.` `landisc` discovery, dynamic TCP port allocation, duplicate-mesh arbitration, `netaddr` filtering, and on-demand `easytier-core` downloader |
| [MyGo-UI v0.3.1](https://github.com/YuanZhe-99/MyGo-UI/tree/v0.3.1) | MIT | Window, mobile, reactive and theme components |
| [EasyTier v2.7.2](https://github.com/EasyTier/EasyTier/tree/v2.7.2) | LGPL-3.0-only | Bundled `libeasytier_ffi.so` in Android releases (with matching source archive in `-sources.tar`); optional on-demand desktop standalone `--no-tun` `easytier-core` binary downloaded on user join |
| [aria2 1.37.0](https://github.com/aria2/aria2/releases/tag/release-1.37.0) | GPL-2.0-or-later with source-specific OpenSSL exceptions | Bundled `libaria2c.so` in Android releases (with matching source archive in `-sources.tar`) and optional desktop [Motrix build](https://github.com/motrixapp/aria2/releases/tag/v1.37.0-motrix.30) installed on request |
| [OpenSSL 3.5.10](https://github.com/openssl/openssl/releases/tag/openssl-3.5.10) | Apache-2.0 | TLS in the bundled Android `libaria2c.so` executable |
| [zlib 1.3.1](https://github.com/madler/zlib/releases/tag/v1.3.1) | zlib | Compression in the bundled Android `libaria2c.so` executable |
| [MyGo](https://github.com/egoist/mygo) | MIT | Application framework, UI, i18n, and build tool (`go tool mygo`) |
| [golang.org/x/net](https://pkg.go.dev/golang.org/x/net) v0.65.0 | [BSD-3-Clause](https://github.com/golang/net/blob/v0.65.0/LICENSE) | HTML parsing and public suffix checks for online source sessions. Copyright 2009 The Go Authors. Retain the license, conditions and disclaimer. |
| [modernc.org/sqlite](https://gitlab.com/cznic/sqlite) v1.64.0 | BSD-3-Clause | Pure-Go SQLite + FTS5 storage (`CGO_ENABLED=0`) |
| [Lucide](https://lucide.dev) icons | ISC | Line icons drawn in `internal/momo/gui` |
| [AndroidX Media3](https://developer.android.com/media/media3) 1.11.2 | Apache-2.0 | Android ExoPlayer video playback and track selection (`MyGo-MediaCore/androidhost`) |
| [AndroidX Window](https://developer.android.com/jetpack/androidx/releases/window) 1.5.1 / 1.4.0 | Apache-2.0 | Android foldable hinge posture and window metrics (`1.5.1` in `MyGo-MediaCore/androidhost` and `1.4.0` via `MyGo-UI/mobile/androidstyle`) |
| [AndroidX WebKit](https://developer.android.com/jetpack/androidx/releases/webkit) 1.18.0 | Apache-2.0 | Android isolated website profiles and playback (`MyGo-MediaCore/androidhost`) |
| [Chromium](https://chromium.googlesource.com/chromium/src/+/main/LICENSE) | BSD-3-Clause and component-specific licenses | Separate headless browser. Docker uses Debian's `chromium` and `chromium-sandbox` packages. Preserve Debian copyright files, third-party notices and any required corresponding source when redistributing the image. |
| [zxing-android-embedded](https://github.com/journeyapps/zxing-android-embedded) 4.3.0 | Apache-2.0 | Android camera QR-code pairing without Google Play Services |
| [ZXing Core](https://github.com/zxing/zxing) 3.6.0 | Apache-2.0 | QR-code decoding engine |
| [github.com/ulikunitz/xz](https://github.com/ulikunitz/xz) v0.5.18 | BSD-3-Clause | Pure-Go `.tar.xz` decompression for optional Linux managed FFmpeg installation |

Optional external tools (`ffmpeg` and `ffprobe`) are discovered from custom paths, private
`<dataDir>/bin`, `PATH`, and OS package-manager directories at runtime for container enrichment,
live playback transcoding, and permanent AV1 optimization. On explicit desktop user request in
**AV1 Optimize**, Momo MyGo can download checksum-verified GPL-3.0 FFmpeg 9.1 binaries directly
from [FFmpeg-Builds](https://github.com/FFmpeg-Builds/FFmpeg-Builds) (Windows/Linux) or
[Martin Riedl FFmpeg Builds](https://ffmpeg.martin-riedl.de/) (macOS) into `<dataDir>/bin`; Momo
MyGo does not bundle FFmpeg binaries in release installers.

## MyGo-UI, MyGo-Network, and MyGo-Helper

MIT License

Copyright (c) 2026 YuanZhe-99

Permission is hereby granted, free of charge, to any person obtaining a copy
of this software and associated documentation files (the "Software"), to deal
in the Software without restriction, including without limitation the rights
to use, copy, modify, merge, publish, distribute, sublicense, and/or sell
copies of the Software, and to permit persons to whom the Software is
furnished to do so, subject to the following conditions:

The above copyright notice and this permission notice shall be included in all
copies or substantial portions of the Software.

THE SOFTWARE IS PROVIDED "AS IS", WITHOUT WARRANTY OF ANY KIND, EXPRESS OR
IMPLIED, INCLUDING BUT NOT LIMITED TO THE WARRANTIES OF MERCHANTABILITY,
FITNESS FOR A PARTICULAR PURPOSE AND NONINFRINGEMENT. IN NO EVENT SHALL THE
AUTHORS OR COPYRIGHT HOLDERS BE LIABLE FOR ANY CLAIM, DAMAGES OR OTHER
LIABILITY, WHETHER IN AN ACTION OF CONTRACT, TORT OR OTHERWISE, ARISING FROM,
OUT OF OR IN CONNECTION WITH THE SOFTWARE OR THE USE OR OTHER DEALINGS IN THE
SOFTWARE.

## Go libraries

Copyright 2009 The Go Authors.

Redistribution and use in source and binary forms, with or without
modification, are permitted provided that the following conditions are
met:

   * Redistributions of source code must retain the above copyright
notice, this list of conditions and the following disclaimer.
   * Redistributions in binary form must reproduce the above
copyright notice, this list of conditions and the following disclaimer
in the documentation and/or other materials provided with the
distribution.
   * Neither the name of Google LLC nor the names of its
contributors may be used to endorse or promote products derived from
this software without specific prior written permission.

THIS SOFTWARE IS PROVIDED BY THE COPYRIGHT HOLDERS AND CONTRIBUTORS
"AS IS" AND ANY EXPRESS OR IMPLIED WARRANTIES, INCLUDING, BUT NOT
LIMITED TO, THE IMPLIED WARRANTIES OF MERCHANTABILITY AND FITNESS FOR
A PARTICULAR PURPOSE ARE DISCLAIMED. IN NO EVENT SHALL THE COPYRIGHT
OWNER OR CONTRIBUTORS BE LIABLE FOR ANY DIRECT, INDIRECT, INCIDENTAL,
SPECIAL, EXEMPLARY, OR CONSEQUENTIAL DAMAGES (INCLUDING, BUT NOT
LIMITED TO, PROCUREMENT OF SUBSTITUTE GOODS OR SERVICES; LOSS OF USE,
DATA, OR PROFITS; OR BUSINESS INTERRUPTION) HOWEVER CAUSED AND ON ANY
THEORY OF LIABILITY, WHETHER IN CONTRACT, STRICT LIABILITY, OR TORT
(INCLUDING NEGLIGENCE OR OTHERWISE) ARISING IN ANY WAY OUT OF THE USE
OF THIS SOFTWARE, EVEN IF ADVISED OF THE POSSIBILITY OF SUCH DAMAGE.

## modernc.org/sqlite

Copyright (c) 2017 The Sqlite Authors. All rights reserved.

Redistribution and use in source and binary forms, with or without
modification, are permitted provided that the following conditions are met:

1. Redistributions of source code must retain the above copyright notice, this
list of conditions and the following disclaimer.

2. Redistributions in binary form must reproduce the above copyright notice,
this list of conditions and the following disclaimer in the documentation
and/or other materials provided with the distribution.

3. Neither the name of the copyright holder nor the names of its contributors
may be used to endorse or promote products derived from this software without
specific prior written permission.

THIS SOFTWARE IS PROVIDED BY THE COPYRIGHT HOLDERS AND CONTRIBUTORS "AS IS" AND
ANY EXPRESS OR IMPLIED WARRANTIES, INCLUDING, BUT NOT LIMITED TO, THE IMPLIED
WARRANTIES OF MERCHANTABILITY AND FITNESS FOR A PARTICULAR PURPOSE ARE
DISCLAIMED. IN NO EVENT SHALL THE COPYRIGHT HOLDER OR CONTRIBUTORS BE LIABLE
FOR ANY DIRECT, INDIRECT, INCIDENTAL, SPECIAL, EXEMPLARY, OR CONSEQUENTIAL
DAMAGES (INCLUDING, BUT NOT LIMITED TO, PROCUREMENT OF SUBSTITUTE GOODS OR
SERVICES; LOSS OF USE, DATA, OR PROFITS; OR BUSINESS INTERRUPTION) HOWEVER
CAUSED AND ON ANY THEORY OF LIABILITY, WHETHER IN CONTRACT, STRICT LIABILITY,
OR TORT (INCLUDING NEGLIGENCE OR OTHERWISE) ARISING IN ANY WAY OUT OF THE USE
OF THIS SOFTWARE, EVEN IF ADVISED OF THE POSSIBILITY OF SUCH DAMAGE.
