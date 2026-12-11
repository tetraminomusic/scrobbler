function parse(text) {
    var rows = [], lines = text.split(/\r?\n/);
    for (var i = 0; i < lines.length; i++) {
        if (!lines[i] || lines[i].charAt(0) === "#") continue;
        var f = lines[i].split("\t"), duration = Number(f[4]), time = Number(f[6]);
        if (f.length < 7 || f[5] !== "L" || !f[2] || !isFinite(duration) ||
            duration <= 0 || duration > 2147483647 || !isFinite(time) || time <= 0 || time > 253402300799) continue;
        rows.push({ artist: f[0] || "Неизвестный артист", album: f[1] || "Без альбома",
                    track: f[2], duration: duration, time: time });
    }
    return rows;
}

function dateOnly(value) {
    var parts = /^(\d{4})-(\d{2})-(\d{2})$/.exec(value);
    if (!parts) return NaN;
    var year = Number(parts[1]), month = Number(parts[2]), day = Number(parts[3]);
    if (year < 1970 || year > 2099) return NaN;
    var date = new Date(Date.UTC(year, month - 1, day));
    return date.getUTCMonth() === month - 1 && date.getUTCDate() === day ? date.getTime() / 1000 : NaN;
}

function dateParts(date) {
    return [date.getUTCFullYear(), date.getUTCMonth() + 1, date.getUTCDate()];
}

function daysInMonth(year, month) {
    return new Date(Date.UTC(year, month, 0)).getUTCDate();
}

function dateString(parts) {
    return parts[0] + "-" + pad(parts[1]) + "-" + pad(parts[2]);
}

function dateLabel(parts) {
    return pad(parts[2]) + "." + pad(parts[1]) + "." + parts[0];
}

function pad(value) {
    return value < 10 ? "0" + value : String(value);
}

function coverKey(artist, album, track) {
    return JSON.stringify([artist, album, track]);
}

function readCovers(text) {
    var data = JSON.parse(text), index = Object.create(null);
    for (var i = 0; i < data.tracks.length; i++) {
        var match = data.tracks[i], tags = match.tags;
        if (tags.length !== 3 || !(match.id > 0 && match.id <= 4294967295)) continue;
        var picture = data.pictures[match.picture - 1];
        var source = picture ? "data:image/jpeg;base64," + picture : "image://coverart/" + match.id + "?53?0";
        index[coverKey(tags[0] === "Unknown Artist" ? "Неизвестный артист" : tags[0], tags[1], tags[2])] = source;
        if (tags[0] === "Unknown Artist") index[coverKey(tags[0], tags[1], tags[2])] = source;
    }
    return index;
}

function period(mode, year, now, first, last) {
    if (mode === "custom") {
        var lo = dateOnly(first), hi = dateOnly(last);
        return (isFinite(lo) && isFinite(hi) && lo <= hi) ? [lo, hi + 86400] : [0, 0];
    }
    var y = now.getUTCFullYear(), m = now.getUTCMonth(), d = now.getUTCDate();
    if (mode === "week") {
        var offset = (now.getUTCDay() + 6) % 7;
        return [Date.UTC(y, m, d - offset) / 1000, Date.UTC(y, m, d - offset + 7) / 1000];
    }
    if (mode === "month") return [Date.UTC(y, m, 1) / 1000, Date.UTC(y, m + 1, 1) / 1000];
    if (mode === "year") return [Date.UTC(year, 0, 1) / 1000, Date.UTC(year + 1, 0, 1) / 1000];
    return [0, Infinity];
}

function totals(rows, range, artist, album, mode, timeFirst, covers) {
    var byKey = Object.create(null), plays = 0, seconds = 0;
    for (var i = 0; i < rows.length; i++) {
        var r = rows[i];
        if (r.time < range[0] || r.time >= range[1] ||
            (artist && artist !== r.artist) || (album && album !== r.album)) continue;
        var rowTitle = mode === "artists" ? r.artist : mode === "albums" ? r.album : r.track;
        var rowDetail = mode === "artists" ? "" : mode === "albums" ? r.artist : r.artist + " — " + r.album;
        var key = mode === "artists" ? JSON.stringify([r.artist]) :
                  mode === "albums" ? JSON.stringify([r.artist, r.album]) :
                  JSON.stringify([r.artist, r.album, r.track]);
        if (!byKey[key]) byKey[key] = { title: rowTitle, detail: rowDetail, plays: 0, seconds: 0,
                                       artist: r.artist, album: r.album, cover: "" };
        var group = byKey[key];
        if (!group.cover && covers) {
            group.cover = covers[coverKey(r.artist, r.album, r.track)] || "";
        }
        group.plays++;
        group.seconds += r.duration;
        plays++;
        seconds += r.duration;
    }
    var groups = Object.keys(byKey).map(function(key) { return byKey[key]; });
    groups.sort(function(a,b) {
        var primary = timeFirst ? b.seconds - a.seconds : b.plays - a.plays;
        var secondary = timeFirst ? b.plays - a.plays : b.seconds - a.seconds;
        return primary || secondary || a.title.localeCompare(b.title) || a.detail.localeCompare(b.detail);
    });
    return { groups: groups, plays: plays, seconds: seconds };
}

function durationLabel(seconds) {
    var m = Math.floor(seconds / 60), s = seconds % 60;
    if (m >= 60) return Math.floor(m / 60) + " ч " + (m % 60) + " мин";
    return m + " мин " + s + " с";
}
