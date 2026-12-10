Scrobbler
=========

Scrobbler for Linux-based NW Series WALKMAN® portable players.

Creates `.scrobbler.log` on internal storage.

### NW-A55 changes

This is a modified version of [unknown321/scrobbler](https://github.com/unknown321/scrobbler).
The changes dated 2026-12-10 include microSD metadata lookup, filtering of
Beep Settings playback events, and fixes for pause/resume, repeat, and gapless
transitions. The original license and attribution are in [LICENSE](./LICENSE).

Listened (`L`) and skipped (`S`) tracks from microSD were verified on an NW-A55
running stock firmware 1.02 with Beep Settings enabled. The repeat and
pause/resume changes were tested against playback logs. Automatic repeat and
manual restart were covered by tests. Seek-to-start with the progress slider
still needs an on-device check.

### Upstream device support

| Device          | Stock | Walkman One | Notes                          |
|-----------------|-------|-------------|--------------------------------|
| NW-A50          | ✅     | ✅           |                                |
| └──NW-A50Z      | ✅     | n/a         | mod is unavailable             |
| NW-A40          | ✅     | ✅           | community tested               |
| └──[A50 mod][1] | ✅     | n/a         |                                |
| NW-A30          | ?     | ✅           | build available, needs testing |
| NW-ZX300        | ?     | ?           | build available, needs testing |
| NW-WM1A/Z       | ?     | ?           | build available, needs testing |
| DMP-Z1          | ?     | n/a         | build available, needs testing |

[1]: https://www.mrwalkman.com/p/nw-a40-stock-update.html

### Build

#### Requirements
- make
- Go >= 1.22.1

```shell
make build
```

### Release

```shell
git submodule update --recursive --init
make release
```

Grab Windows installer/UPG files from `release` directory.

### Installation

See [INSTALL.md](./INSTALL.md)

### Usage
Play some tracks and check for `.scrobbler.log` in the root of the player's
internal storage. Count the rows marked `L` for listening statistics. Rows
marked `S` are skipped tracks.

### See also

https://github.com/unknown321/wampy
