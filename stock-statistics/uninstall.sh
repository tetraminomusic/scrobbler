#!/bin/sh
BB=/xbin/busybox
payload=/system/vendor/unknown321/walkman-stats-v10
hook='    exec /bin/sh /init.walkman-stats.sh'

fail() { printf '%s\n' "Walkman Stats: $*" >&2; exit 1; }
[ -n "$INITRD_UNPACKED" ] && [ -f "$INITRD_UNPACKED/init.rc" ] || fail 'missing boot ramdisk'
[ ! -e /opt2/stock/conf_bk ] || fail 'Walkman One is not supported'
model=$(nvpflag -x mid) || fail 'could not read model'
model=$(printf '%s\n' "$model" | "$BB" awk '{print tolower($1); exit}')
[ "$model" = 0x25000004 ] || fail "expected NW-A55, got $model"
init="$INITRD_UNPACKED/init.rc"
next="$INITRD_UNPACKED/init.rc.walkman-stats-new"
trap '"$BB" rm -f "$next"' EXIT
"$BB" awk -v hook="$hook" '$0 != hook' "$init" > "$next" || fail 'could not remove the boot action'
"$BB" chmod 0644 "$next" && "$BB" mv "$next" "$init" || fail 'could not install the patched ramdisk'
"$BB" rm -f "$INITRD_UNPACKED/init.walkman-stats.sh" /contents/WALKMAN-STATS-ONCE /contents/WALKMAN-STATS-OFF
if "$BB" mount -t ext4 -o rw /emmc@android /system; then
    if [ -d "$payload" ] && [ ! -L "$payload" ]; then
        for file in HgrmMediaPlayerApp coverindex StatsPage.qml StatsButton.qml StatsGlyph.qml StatsTile.qml StatsWheel.qml Stats.js StatsWorker.js; do
            "$BB" rm -f "$payload/$file"
        done
        "$BB" rmdir "$payload"
    fi
    "$BB" sync
    "$BB" umount /system
fi
printf '%s\n' 'Walkman Stats: boot action removed; playback history and scrobbler service retained'
