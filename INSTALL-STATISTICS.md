# Install Native Statistics on the Sony NW-A55

Native Statistics adds a listening-history screen to the Walkman music library. Scrobbler records plays and skips to `.scrobbler.log` on internal storage, including tracks played from microSD. Statistics reads that history on the player.

## Before you start

- **Player.** Use an NW-A55 running Sony stock firmware **1.02**. Find the model and system software version under **Settings → Unit Information**. [Sony Settings guide](https://helpguide.sony.net/dmp/nwa50/v1/en/contents/TP0002342897.html)
- **Computer.** Use a Windows PC, a USB data cable and an account that can approve the installer's Windows administrator prompt.
- **Backup.** Charge the Walkman and save a full backup with **Walkman Backup/Restore Tool (WBRT)** before updating. Keep it on your computer. WBRT recovery requires a backup from your own player and access to MediaTek mode. [WBRT instructions and download](https://github.com/unknown321/wbrt)
- **Compatibility.** This package is built for stock 1.02. Walkman One and other firmware builds are outside its supported configuration. The update modifies the boot image.

## 1. Install Scrobbler if needed

Skip this step if you already have Scrobbler or an earlier release of Native Statistics installed.

1. Download the Windows `.exe` from the upstream Scrobbler release assets. [Upstream Scrobbler v1.0.6.4](https://github.com/unknown321/scrobbler/releases/tag/v1.0.6.4)
2. Run the installer and select **stock firmware** when prompted. Connect your Walkman in USB Mass Storage mode and confirm the target is the **WALKMAN** drive with the `MUSIC` folder. Choose **Install** and wait for the player to finish updating and boot normally. [Upstream installation instructions](INSTALL.md)
3. Keep Scrobbler installed for the next step. The current Statistics package updates the existing service and supports logging with Beep Settings enabled.

## 2. Install or update Native Statistics

1. In **Assets**, choose **Summary** for standard charts, the clock and sleep timer, or **Wrapped** for the same features plus a year in review and playlist export. Extract one ZIP to your PC. Each includes the installer, a short guide, checksums and a recovery marker. [Download the installers](https://github.com/tetraminomusic/scrobbler/releases/tag/statistics-r18)
2. Connect the player in **USB Mass Storage** mode. In File Explorer, identify the internal **WALKMAN** volume by its label and `MUSIC` folder. The microSD may be listed as another drive. [Sony USB Mass Storage guide](https://helpguide.sony.net/dmp/nwa50/v1/en/contents/TP0002342924.html)
3. Run the extracted `.exe`. Accept the installer license, choose **Install**, then click **Next** through the backup reminder and connection screens.
4. On the review screen, verify the displayed drive letter and **WALKMAN** label. Proceed when the installer shows the internal drive.
5. Keep the player connected until the update and reboot finish. Wait for the normal Walkman interface to return before using the library.

For an existing Statistics installation, follow step 2 directly and choose **Install** to update in place. If the installer reports a pending update file, use the troubleshooting section before retrying.

You can switch editions with the same procedure. The most recently installed edition opens from the library tile. Both read the same listening history.

### Optional download verification

Run this in PowerShell from the extracted folder. Compare the displayed hash with the line in `SHA256SUMS.txt` for the installer.

```powershell
Get-FileHash -LiteralPath '.\NW-A55-Stock-Statistics-Summary-r18.exe' -Algorithm SHA256
```

## 3. Check that it works

1. Open the **music library** and look after the last category. Swipe left to the next page if needed. Tap **Статистика** (Statistics), marked with a three-bar icon.
2. Select **Даты → Всё время → Применить** (Dates → All time → Apply) to check existing history. Use **День**, **Неделя**, **Месяц**, **Год** or **Даты** for day, week, month, year or a custom range. The audio output filter lets you view wired, Bluetooth or unknown playback separately.
3. For a fresh install, play a song for at least half its duration. Reopen Statistics and look for the entry under **Треки** (Tracks). You can also reconnect in USB Mass Storage mode and open `.scrobbler.log` next to `MUSIC`. A row marked `L` adds one play.
4. Try an album from microSD after the Walkman has finished scanning the card. Artwork loads for visible rows after scrolling stops. A music-note icon appears where artwork is unavailable.
5. In **Wrapped**, tap **Итоги года**, select a year and tap **Применить**. To create playlists, tap **Сохранить плейлист топ-25**. Wait for the per-drive counts, then check **Playlists** after the next library scan. You can also find the generated `Walkman Wrapped YYYY - … .m3u` files in each drive’s `MUSIC` folder over USB.
6. In the clock settings, enable the status-bar clock and choose its position. Open **Таймер сна** (Sleep timer) from the music library to set hours and minutes, then tap **Запустить**. The green button indicates an active timer. To cancel, tap **Выключить**.

The duration displayed in Statistics is the sum of the **full track lengths** for counted plays. It can differ from the time the music actually played.

## Troubleshooting

| What you see | What to check |
| --- | --- |
| The installer keeps asking to connect the player | Confirm Windows shows **WALKMAN** and the unit is in USB Mass Storage mode. Try the supplied USB data cable and a direct USB port. |
| “An update file is already present on WALKMAN” | If the previous update has finished and the player boots normally, move leftover `NW_WM_FW.UPG` and `userdata.tar.gz` from the root of **WALKMAN** to your computer. Then run the installer again. A pending update should finish before you move its files. |
| The update finishes but the **Статистика** tile is missing | Check the next library page. Reconnect in USB Mass Storage mode and open `walkman-stats-boot.log`. It reports whether Statistics was enabled or why the stock UI was selected. Check `upgrade.log` for earlier installer messages. |
| The chart is empty | Select **Даты → Всё время → Применить**, check the Walkman's date and time, and confirm `.scrobbler.log` contains an `L` entry. With an empty history, play a track past halfway and reopen Statistics. |
| The clock overlaps other indicators | Check `walkman-stats-boot.log` for `r18`, and include the clock position and a screenshot when reporting the issue. |
| The tile disappeared after the history grew | The stock interface is used when `.scrobbler.log` exceeds 8 MiB. Keep a complete backup of the history on your PC before archiving old entries into a separate file. |
| Some microSD covers are missing | Let the library scan complete, reopen Statistics, then stop scrolling for a moment. Cover matching uses artist, album and track tags in the Sony library. |
| The player starts but the library has a problem | Use the temporary disable procedure below. If the volume no longer mounts and normal boot fails, consult the WBRT recovery instructions for your own backup. [WBRT recovery](https://github.com/unknown321/wbrt#faq) |

If you open a GitHub issue, include the model, stock firmware version, Statistics release and relevant lines from `walkman-stats-boot.log` or `upgrade.log`. Remove personal file paths, library names and device identifiers before sharing logs.

## Disable or remove Statistics

**Temporarily disable it.** Copy the supplied `WALKMAN-STATS-OFF` file to the root of **WALKMAN**, beside `MUSIC`. Safely eject, disconnect and restart the player. To enable Statistics again, remove the marker and restart.

**Return to the previous release.** Save a copy of `.scrobbler.log` on the PC. Download the earlier edition's ZIP and run its installer with **Install**. The update replaces the boot helper and Scrobbler, and the earlier Statistics payload is selected at the next boot. [r17 installers](https://github.com/tetraminomusic/scrobbler/releases/tag/statistics-r17) · [r16 installers](https://github.com/tetraminomusic/scrobbler/releases/tag/statistics-r16)

**Remove the screen.** Run the same release's Windows installer and choose **Uninstall**. Confirm the internal drive and let the update complete. Scrobbler can continue writing to `.scrobbler.log` after the screen is removed. To export your history, copy the log to your computer.
