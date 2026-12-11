#!/bin/sh
BB=/xbin/busybox
payload=/system/vendor/unknown321/walkman-stats-v11
stock=/system/vendor/sony/bin/HgrmMediaPlayerApp
hook='    exec /bin/sh /init.walkman-stats.sh'
sha_matches() {
    [ -f "$1" ] && [ ! -L "$1" ] || return 1
    result=$("$BB" sha256sum "$1") || return 1
    [ "$(printf '%s\n' "$result" | "$BB" cut -d ' ' -f 1)" = "$2" ]
}
verify_payload() {
    @VERIFY_PAYLOAD@
}

data_files='StatsPage.qml StatsButton.qml StatsGlyph.qml StatsTile.qml StatsWheel.qml Stats.js StatsWorker.js'

fail() { printf '%s\n' "Walkman Stats: $*" >&2; exit 1; }
log() { printf '%s\n' "Walkman Stats: $*"; }
[ -n "$INITRD_UNPACKED" ] && [ -f "$INITRD_UNPACKED/init.rc" ] || fail 'missing boot ramdisk'
[ ! -e /opt2/stock/conf_bk ] || fail 'Walkman One is not supported'
model=$(nvpflag -x mid) || fail 'could not read model'
model=$(printf '%s\n' "$model" | "$BB" awk '{print tolower($1); exit}')
[ "$model" = '0x25000004' ] || fail "expected NW-A55, got $model"
[ -f contents.block ] && [ -f library.block ] && [ -f init.walkman-stats.sh ] || fail 'incomplete installer'
scrobbler=/system/vendor/unknown321/bin/scrobbler
scrobbler_new="/system/vendor/unknown321/bin/.scrobbler-new.$$"
sha_matches scrobbler @SCROBBLER_HASH@ || fail 'Scrobbler archive failed verification'
init="$INITRD_UNPACKED/init.rc"
init_new="$INITRD_UNPACKED/init.rc.walkman-stats-new"
boot_new="$INITRD_UNPACKED/init.walkman-stats.sh.new"
boot="$INITRD_UNPACKED/init.walkman-stats.sh"
stage="/system/vendor/unknown321/.walkman-stats-new.$$"
mounted=0
cleanup() {
    "$BB" rm -f "$init_new" "$boot_new"
    if [ "$mounted" -eq 1 ]; then
        "$BB" rm -f "$scrobbler_new"
        for file in HgrmMediaPlayerApp coverindex $data_files; do "$BB" rm -f "$stage/$file"; done
        [ ! -d "$stage" ] || "$BB" rmdir "$stage"
        "$BB" umount /system
    fi
}
trap cleanup EXIT
"$BB" awk -v hook="$hook" '
    /^on / { normal = ($0 == "on property:sys.sony.bootmode=1"); if (normal) blocks++ }
    $0 == hook { if (!normal) bad++; hooks++; next }
    normal && $0 == "    class_start hagoromo" { starts++; print hook }
    { print }
    END { if (blocks != 1 || starts != 1 || hooks > 1 || bad) exit 12 }
' "$init" > "$init_new" || fail 'unexpected normal boot action'
"$BB" grep -Fxq 'import init.scrobbler.rc' "$init" && [ -f "$INITRD_UNPACKED/init.scrobbler.rc" ] ||
    fail 'Scrobbler service is not installed'
"$BB" mount -t ext4 -o rw /emmc@android /system || fail 'could not open system partition'
mounted=1
"$BB" grep -Fxq 'ro.sony.version=1.02' /system/build.prop || fail 'requires Sony firmware 1.02'
sha_matches "$stock" 060113187ae47c839af6b2388d286bae46f411ffe8721f15a48424cf204725dc || fail 'Sony player binary does not match the stock 1.02 reference'
[ -f "$scrobbler" ] && [ ! -L "$scrobbler" ] && [ -x "$scrobbler" ] ||
    fail 'Scrobbler executable is absent'
if [ -d "$payload" ]; then
    [ ! -L "$payload" ] && verify_payload "$payload" || fail 'an existing installation did not pass verification'
else
    "$BB" mkdir -m 0755 "$stage" || fail 'cannot create staging directory'
    "$BB" cp "$stock" "$stage/HgrmMediaPlayerApp" || fail 'could not stage the Sony executable'
    "$BB" cp coverindex $data_files "$stage/" || fail 'could not stage statistics files'
    "$BB" dd if=contents.block of="$stage/HgrmMediaPlayerApp" bs=1 seek=@CONTENTS_OFFSET@ conv=notrunc ||
        fail 'could not write library screen resource to the copy'
    "$BB" dd if=library.block of="$stage/HgrmMediaPlayerApp" bs=1 seek=@LIBRARY_OFFSET@ conv=notrunc ||
        fail 'could not write library grid resource to the copy'
    verify_payload "$stage" || fail 'patched copy did not pass verification'
    "$BB" chmod 0755 "$stage/HgrmMediaPlayerApp" "$stage/coverindex" || fail 'could not set executable permissions'
    for file in $data_files; do
        "$BB" chmod 0644 "$stage/$file" || fail 'could not set data permissions'
    done
    "$BB" mv "$stage" "$payload" || fail 'could not commit staged files'
fi
"$BB" cp scrobbler "$scrobbler_new" || fail 'could not stage the Scrobbler executable'
sha_matches "$scrobbler_new" @SCROBBLER_HASH@ || fail 'staged Scrobbler failed verification'
"$BB" chmod 0755 "$scrobbler_new" || fail 'could not set Scrobbler permissions'
"$BB" mv "$scrobbler_new" "$scrobbler" || fail 'could not replace Scrobbler'
"$BB" sync || fail 'could not sync staged files'
"$BB" umount /system || fail 'could not close system partition'
mounted=0
"$BB" cp init.walkman-stats.sh "$boot_new" || fail 'could not stage the statistics boot helper'
"$BB" chmod 0644 "$boot_new" "$init_new" || fail 'could not set ramdisk file permissions'
"$BB" mv "$boot_new" "$boot" || fail 'could not install the statistics boot helper'
"$BB" mv "$init_new" "$init" || fail 'could not install the boot action'
log 'updated playback tracking; library statistics starts automatically on normal boots'
