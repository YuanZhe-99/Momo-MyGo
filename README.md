# Momo MyGo

**A local-first private media manager whose PCs share one library**

Momo MyGo manages media you own or are licensed to use: libraries on local disks, external drives
and mounted NAS paths; titles, codes, studios, people, tags, series, favorites, ratings and watch
history; automatic metadata (Fetch) and file organization. Every PC runs the same complete node —
client and server in one app — so your computers browse and play each other's libraries as one
deduplicated global library, back up selected libraries to each other, and can optimize storage
with verified AV1 encoding. There is no separate server and no central node.

> Development and acceptance testing are in progress for the combined PC and Android release v0.1.0. See
> [PLAN.md](PLAN.md) and [ROADMAP.md](ROADMAP.md) (in Chinese) and the interface drafts in
> [design/](design/).

## Planned features

| Feature | Phase |
|---|---|
| Libraries on local folders, external drives and NAS paths; index-only or organizing mode | v0.1.0 |
| Code-based identity with separate works, editions and files | v0.1.0 |
| Fetch from the metadata sources Peach supports, with review, field locks and undo | v0.1.0 |
| Path templates with preview, Dry Run, safe cross-volume moves and undo | v0.1.0 |
| Import from Peach and Jellyfin, matched to the same works automatically | v0.1.0 |
| Paired PCs: one global library from a lightweight index, metadata on demand | v0.1.0 |
| Playback from the best source (local, LAN, remote) with direct play first | v0.1.0 |
| Selective backup between nodes, user data sync, restore | v0.1.0 |
| AV1 optimization per library, verified before any replacement | v0.1.0 |
| Windows, macOS and Linux on x64 and ARM64; headless Linux / Docker | v0.1.0 |
| Android client for phones, foldables and tablets | v0.1.0 |

## Documentation

- [English documentation](doc/en-us/README.md) · [中文文档](doc/zh-cn/README.md)
- [Interface design](design/README.md)

## Acknowledgements

- **[MyGo](https://github.com/egoist/mygo)** — for its cross-platform application framework.
- **[Peach](https://github.com/peach-mitao/peach)** and **[Jellyfin](https://github.com/jellyfin/jellyfin)**
  — reference for metadata management and media serving; Momo MyGo imports their data read-only.

## License

Momo MyGo is licensed under [AGPL-3.0-only](LICENSE). Third-party components and their licenses
are listed in [THIRD_PARTY_NOTICES.md](THIRD_PARTY_NOTICES.md) and
[doc/en-us/third-party.md](doc/en-us/third-party.md).
