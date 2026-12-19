# Walkman Scrobbler

Browse your listening history from the music library on a **Sony NW-A55 running stock firmware 1.02**. Find your most-played album this week, revisit a favorite artist, or save the tracks that defined your year. Music on internal storage and microSD contributes to the same history.

| Choose your edition | What opens in the library | Windows installer |
| --- | --- | --- |
| **Native Statistics** | Track, artist and album charts with artwork, date and output filters, a status-bar clock and sleep timer. | [Download Summary r18](https://github.com/tetraminomusic/scrobbler/releases/download/statistics-r18/NW-A55-Stock-Statistics-Summary-r18.zip) |
| **Native Statistics + Wrapped** | The same features, plus an on-demand year in review and top-25 playlist export. | [Download Wrapped r18](https://github.com/tetraminomusic/scrobbler/releases/download/statistics-r18/NW-A55-Stock-Statistics-Wrapped-r18.zip) |

Install **one edition**. Both use your existing Scrobbler diary. First-time setup requires Scrobbler and a backup of your player. The on-player interface is in Russian. [Installation and recovery guide](INSTALL-STATISTICS.md) · [Release notes](https://github.com/tetraminomusic/scrobbler/releases/tag/statistics-r18)

## Native Statistics

**Sony NW-A55 · Stock firmware 1.02 · Russian interface**

Open **Library → Статистика** to see your listening summary. The tile appears after the last library category, sometimes on the next page. It uses Sony’s existing interface and works without Wampy or Walkman One.

| Weekly track chart | Artists by duration | Year in review |
| :---: | :---: | :---: |
| <img src="images/statistics/walkman-r5.png" width="230" alt="NW-A55 weekly chart with 76 plays and album artwork"> | <img src="images/statistics/artists-qt.png" width="230" alt="Artists ranked by full track duration"> | <img src="images/statistics/wrapped-qt.png" width="230" alt="Annual recap with favorite artist, track and album, and the playlist export button"> |

*The weekly chart was captured on an NW-A55. The artist and Wrapped screens were captured in desktop Qt with sample history.* [View the custom date picker](images/statistics/dates-qt.png)

### Explore your history

- **Choose a period.** Pick today, the current week, current month, a calendar year, or a date range. Weeks start on Monday. Custom ranges include both dates. In `Даты`, choose `Всё время` and apply to see the entire diary.
- **Filter by audio output.** Choose Bluetooth, wired headphones, unknown output or all plays. The output is recorded at the moment of counting; older entries without output information appear as unknown. Empty filtered charts now show the all-time count for that output.
- **Swipe between charts.** Switch between tracks (`Треки`), artists (`Артисты`) and albums (`Альбомы`). Tap the sorting control to switch between play count and total track duration.
- **Open an artist or album.** To find your most played Depeche Mode song in 2026, choose `Год` → `2026` → `Применить`, open `Артисты`, select Depeche Mode and sort by `По прослушиваниям`.
- **Use the bottom bar.** Back moves up one level. Library returns to the category grid. Now Playing opens the current track. The toolbox opens Sony’s options menu over the current screen.

Artwork comes from the Walkman library. Statistics matches the artist, album and track title and tries the medium thumbnail, original image and other tracks from the same album. It prepares bounded JPEG thumbnails for visible rows after scrolling stops and reuses them when available. After inserting a microSD card, wait for the library scan to finish, then reopen Statistics.

### Clock and sleep timer

- **Status-bar clock.** In the player's clock settings, enable the 24-hour clock and choose its center or right position. The preference is saved across restarts. It reads the player's system time, refreshes the displayed minute independently of screen navigation and uses Sony’s native numeric label style. Hidden cached windows release their clock overlays.
- **Sleep timer.** Open `Таймер сна` in the music library, choose a preset (15, 30, 60 or 90 minutes) or scroll the hour and minute wheels. The green restart button applies a changed interval. The timer uses elapsed uptime and ignores edits to the date and clock. Use `Выключить` to cancel.

The r18 implementation passed desktop Qt and simulated installer tests. Its status-bar placement and timer operation with the display off still require confirmation on the physical NW-A55.

### Performance

Hidden chart tabs no longer schedule artwork and page-loading work. Numeric history fields use packed arrays where the Qt JavaScript engine supports them. In seven alternating desktop Qt 5.15 runs over 120,000 plays, median parsing time fell from 311 to 275 ms, and the first chart from 16.6 to 14.4 ms compared with r16. These figures measure the desktop workload. Walkman memory consumption and battery life require measurement on the device.

r18 also stops retaining obsolete cover candidate lists and skips diagnostic-log parsing when the opt-in file is absent at startup. The existing music files and listening diary are kept intact during installation.

### Wrapped edition

1. Open **Статистика → Итоги года** (Year in review), turn the year wheel and tap **Применить**. The recap shows counted plays, distinct tracks, total track duration and your top artist, track and album. Ties use total track duration, then the earliest occurrence in the diary.
2. Tap **Сохранить плейлист топ-25** to export up to 25 tracks ranked across both drives. The recap itself only reads the diary. Export looks up the current files in the Sony library, skips missing or ambiguous matches and reports how many entries went to each drive.
3. Open **Playlists** after the next library scan. Each drive gets its own UTF-8 `.m3u` in `MUSIC` when it has matches. Exporting the same ordered paths reuses the file. A changed list gets a new filename, so you can keep both. Sony requires tracks and their playlist to share a storage volume. [Sony playlist guide](https://helpguide.sony.net/dmp/nwa50/v1/en/contents/TP0002342863.html)

## Install Statistics

You need a Windows PC, an **NW-A55 on stock firmware 1.02**, Scrobbler and a backup of your player. For first-time setup, updating an existing installation, troubleshooting and removal, see the [step-by-step installation guide](INSTALL-STATISTICS.md).

## Scrobbler

This fork of [unknown321/scrobbler](https://github.com/unknown321/scrobbler) adds microSD metadata lookup, filters system sounds with **Beep Settings** enabled, and improves handling of pauses, repeats and gapless transitions. It stores a single UTF-8 log on internal storage for music from both drives.

### How plays count

| Log entry | When it is recorded | Effect on Statistics |
| --- | --- | --- |
| `L` · Listened | Playback reaches half the track length, rounded down to whole seconds. | Adds one play and the full track duration. |
| `S` · Skipped | The track changes or finishes after more than two seconds but before the listening threshold. | Excluded from the charts and duration totals. |

For a four-minute track, two minutes of playback earn one `L`. The chart then adds **four minutes**. The duration total estimates the length of the tracks you played. Actual listening time may differ.

**Does rewinding count twice?** Automatic repeat or a fresh start that reopens the file can earn another `L` after the threshold is reached again. After a seek within an already counted track, Scrobbler can confirm a replay when the track reaches its end and the playback time since seeking indicates it started near the beginning. Pause and resume preserve progress.

After recording an `L`, Scrobbler waits for playback events. It resumes counting for the next track, an automatic repeat or an eligible seek.

### Read the log on Windows

Connect the Walkman and run [Show-WalkmanHistory.ps1](Show-WalkmanHistory.ps1) from PowerShell. It shows play and skip counts alongside timestamps, artists, albums and tracks. The default time zone is Moscow. To inspect a saved copy in another Windows time zone, use the second command.

```powershell
.\Show-WalkmanHistory.ps1
.\Show-WalkmanHistory.ps1 -LogPath ".\.scrobbler.log" -TimeZone "GMT Standard Time"
```

## Development

Build the background service with Go 1.22.1 or later and Make. The release target uses the [nw-installer](https://github.com/unknown321/nw-installer) submodule and writes packages to `release/`.

```sh
git submodule update --init --recursive
go test ./...
make build
make release
```

The [Statistics source](stock-statistics/) has a separate build. [build_resources.py](stock-statistics/build_resources.py) verifies the stock player executable before patching a copy. [build_package.py](stock-statistics/build_package.py) needs a local 1.02 firmware audit, reference updater files, ARMv7 binaries for the cover helper and Scrobbler, Node.js and NSIS. Pass the Scrobbler binary with `--scrobbler`. Add `--wrapped` for the edition with annual recaps.

To check chart calculations, run `node stock-statistics/test_worker.cjs`. With desktop PyQt5 installed, compare two worker revisions using `python3 stock-statistics/bench_qt.py path/to/older/StatsWorker.js`. For annual recap allocations, run `go test ./stock-statistics/coverindex -run '^$' -bench BenchmarkAnnual -benchmem`.

<details>
<summary>Upstream Scrobbler compatibility</summary>

These entries describe the upstream logging service. **Native Statistics supports only the NW-A55 on stock 1.02.**

| Device | Stock | Walkman One | Notes |
| --- | --- | --- | --- |
| NW-A50 | Yes | Yes | |
| NW-A50Z | Yes | N/A | Walkman One unavailable |
| NW-A40 | Yes | Yes | Community tested |
| [A50 mod for NW-A40](https://www.mrwalkman.com/p/nw-a40-stock-update.html) | Yes | N/A | |
| NW-A30 | Unconfirmed | Yes | Stock build needs testing |
| NW-ZX300 | Unconfirmed | Unconfirmed | Needs testing |
| NW-WM1A/Z | Unconfirmed | Unconfirmed | Needs testing |
| DMP-Z1 | Unconfirmed | N/A | Needs testing |

</details>

## Credits and license

Original Scrobbler by [unknown321](https://github.com/unknown321/scrobbler). NW-A55 changes and Native Statistics by [tetraminomusic](https://github.com/tetraminomusic).

The project retains the upstream [GNU GPLv3 with the Commons Clause v1.0 condition](LICENSE). This is an independent community project.
