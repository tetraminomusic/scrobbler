# Walkman Scrobbler

Keep a listening history on your Sony Walkman and browse it from the music library. See which tracks you played most this week, which albums you returned to all year, or how your favorite artists rank by total track duration.

**[Download Statistics for Windows](https://github.com/tetraminomusic/scrobbler/releases/latest)** · [Installation guide](INSTALL-STATISTICS.md) · [How plays count](#how-plays-count)

**Scrobbler** saves plays and skips to `.scrobbler.log`. **Native Statistics** is an optional screen that reads that history directly on the player. Install Scrobbler first. The current Statistics package updates the existing logging service as part of setup.

## Native Statistics

**Sony NW-A55 · Stock firmware 1.02 · Russian interface**

Open **Library → Статистика** to see your listening summary. The tile appears after the last library category, sometimes on the next page. It uses Sony’s existing interface and works without Wampy or Walkman One.

| Weekly track chart | Artists by duration | Custom date range |
| :---: | :---: | :---: |
| <img src="images/statistics/walkman-r5.png" width="240" alt="NW-A55 showing 76 plays, total track duration and album covers"> | <img src="images/statistics/artists-qt.png" width="240" alt="Artist rankings sorted by total track duration"> | <img src="images/statistics/dates-qt.png" width="240" alt="Day, month and year wheels for choosing a date range"> |

*The first screenshot comes from an NW-A55. The other two show the r5 interface running in desktop Qt with sample data.*

### Explore your history

- **Choose a period.** Pick the current week, current month, a calendar year, all time, or a date range. Weeks start on Monday. Custom ranges include both dates.
- **Swipe between charts.** Switch between tracks (`Треки`), artists (`Артисты`) and albums (`Альбомы`). Tap the sorting control to switch between play count and total track duration.
- **Open an artist or album.** To find your most played Depeche Mode song in 2026, choose `Год` → `2026` → `Применить`, open `Артисты`, select Depeche Mode and sort by `По прослушиваниям`.
- **Use the bottom bar.** Back moves up one level. Library returns to the category grid. Now Playing opens the current track. The toolbox opens Sony’s options menu over the current screen.

Artwork comes from the Walkman library. Statistics matches the artist, album and track title, so existing log entries can show covers even if they contain no file path. It prepares artwork for visible rows after scrolling stops and reuses thumbnails when available. After inserting a microSD card, wait for the library scan to finish, then reopen Statistics.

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

The [Statistics source](stock-statistics/) has a separate build. [build_resources.py](stock-statistics/build_resources.py) verifies the stock player executable before patching a copy. [build_package.py](stock-statistics/build_package.py) needs a local 1.02 firmware audit, reference updater files, ARMv7 binaries for the cover helper and Scrobbler, Node.js and NSIS. Pass the Scrobbler binary with `--scrobbler`.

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
