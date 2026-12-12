#!/bin/sh
BB=/xbin/busybox
payload=/system/vendor/unknown321/walkman-stats-v12
stock=/system/vendor/sony/bin/HgrmMediaPlayerApp
sha_matches() {
    [ -f "$1" ] && [ ! -L "$1" ] || return 1
    result=$("$BB" sha256sum "$1") || return 1
    [ "$(printf '%s\n' "$result" | "$BB" cut -d ' ' -f 1)" = "$2" ]
}
verify_payload() {
    @VERIFY_PAYLOAD@
}

disabled=/contents/WALKMAN-STATS-OFF
result_log=/contents/walkman-stats-boot.log
report() {
    printf '%s\n' "$1" > "$result_log"
}
if [ -e "$disabled" ] || [ -L "$disabled" ]; then
    report 'Stock UI: WALKMAN-STATS-OFF is present.'
    exit 0
fi
if ! sha_matches "$stock" 060113187ae47c839af6b2388d286bae46f411ffe8721f15a48424cf204725dc || ! verify_payload "$payload"; then
    report 'Stock UI: the executable or UI files did not pass verification.'
    exit 0
fi
history=/contents/.scrobbler.log
if [ -f "$history" ]; then
    bytes=$("$BB" stat -c %s "$history") || exit 0
    case "$bytes" in ''|*[!0-9]*) exit 0;; esac
    if [ "$bytes" -gt 8388608 ]; then
        report 'Stock UI: the history is larger than this test build can display.'
        exit 0
    fi
fi
if ! "$BB" mount -o bind "$payload/HgrmMediaPlayerApp" "$stock"; then
    report 'Stock UI: the temporary mount failed.'
    exit 0
fi

report 'Library statistics enabled automatically (@EDITION@ r12).'
GOMEMLIMIT=24MiB GOMAXPROCS=1 "$payload/coverindex" /db/MTPDB.dat "$history" /tmp/walkman-stats-v12 @COVER_OPTIONS@ </dev/null >/dev/null 2>&1 &
exit 0
