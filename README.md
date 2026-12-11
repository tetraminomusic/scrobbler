# Walkman Scrobbler

Keep a listening history on your Sony Walkman and browse it from the music library. See which tracks you played most this week, which albums you returned to all year, or how your favorite artists rank by total track duration.

**[Download Statistics r5 for Windows](https://github.com/tetraminomusic/scrobbler/releases/download/statistics-r5/NW-A55-Stock-Statistics-Summary-r5.zip)** · [Release notes](https://github.com/tetraminomusic/scrobbler/releases/tag/statistics-r5) · [Installation](#install-statistics-r5) · [How plays count](#how-plays-count)

Two components work together. **Scrobbler** runs in the background and saves plays and skips to `.scrobbler.log`. **Native Statistics** is an optional screen that reads that history directly on the player. The r5 download contains the Statistics add-on and requires Scrobbler to be installed first.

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

Artwork comes from the Walkman library. Statistics matches the artist, album and track title, so existing log entries can show covers even if they contain no file path. After inserting a microSD card, wait for the library scan to finish, then reopen Statistics. Allow up to 15 seconds for covers to load.

## Install Statistics r5

> [!WARNING]
> The installer modifies the boot image. Use it only on an **NW-A55 running stock Sony firmware 1.02** with Scrobbler already installed. Charge the player and keep a full WBRT backup on your computer. Recovery depends on access to MediaTek mode.

1. If you are starting from scratch, follow the [Scrobbler installation guide](INSTALL.md) first. Play a track and check for `.scrobbler.log` beside `MUSIC` on internal storage.
2. Extract the [r5 ZIP](https://github.com/tetraminomusic/scrobbler/releases/download/statistics-r5/NW-A55-Stock-Statistics-Summary-r5.zip) on Windows. You can install over r4 directly.
3. Connect the player in USB mass storage mode. Run the extracted installer, choose **Install** and verify that the target is the internal **WALKMAN** drive. Leave the cable connected throughout the update.
4. After the player restarts, open the music library. Statistics starts automatically on subsequent boots.

<details>
<summary>Update conflicts, troubleshooting and removal</summary>

- **An update file is already present.** Confirm the previous update finished successfully. Move leftover `NW_WM_FW.UPG` or `userdata.tar.gz` files to your computer before retrying. Never interrupt a pending update.
- **The tile is missing.** Check the next library page and read `walkman-stats-boot.log` on internal storage. If the history exceeds 8 MiB, r5 leaves the stock interface active. Back up your log before archiving older entries.
- **Temporarily disable Statistics.** Copy `WALKMAN-STATS-OFF` from the ZIP to the root of **WALKMAN** and restart the player. Remove the marker and restart to enable Statistics again.
- **Remove Statistics.** Run the same installer and choose **Uninstall**. The Scrobbler service and listening history stay on the player.

</details>

## Scrobbler

This fork of [unknown321/scrobbler](https://github.com/unknown321/scrobbler) adds microSD metadata lookup, filters system sounds with **Beep Settings** enabled, and improves handling of pauses, repeats and gapless transitions. It stores a single UTF-8 log on internal storage for music from both drives.

### How plays count

| Log entry | When it is recorded | Effect on Statistics |
| --- | --- | --- |
| `L` · Listened | Playback reaches half the track length, rounded down to whole seconds. | Adds one play and the full track duration. |
| `S` · Skipped | You change tracks after more than two seconds but before the listening threshold. | Excluded from the charts and duration totals. |

For a four-minute track, two minutes of playback earn one `L`. The chart then adds **four minutes**. The duration total estimates the length of the tracks you played. Actual listening time may differ.

**Does rewinding count twice?** Dragging the progress slider back during the same playback session does not reset the counter. Automatic repeat or a fresh start that reopens the file can earn another `L` after the threshold is reached again. Pause and resume preserve progress.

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

The [Statistics source](stock-statistics/) has a separate build. [build_resources.py](stock-statistics/build_resources.py) verifies the stock player executable before patching a copy. [build_package.py](stock-statistics/build_package.py) needs a local 1.02 firmware audit, reference updater files, the ARMv7 [cover helper](stock-statistics/coverindex/), Node.js and NSIS. The repository excludes device backups, media databases and personal playback logs.

<details>
<summary>Upstream Scrobbler compatibility</summary>

These entries describe the upstream logging service. **Statistics r5 supports only the NW-A55 on stock 1.02.**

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
