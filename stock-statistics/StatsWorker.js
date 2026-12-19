function parse(text) {
    // QV4 builds with typed arrays store numeric diary fields without one JS
    // value per element. Keep a plain-array fallback for older Qt engines.
    var packed = typeof Float64Array === "function" && typeof Uint32Array === "function" && typeof Uint8Array === "function";
    var times = packed ? new Float64Array(256) : [];
    var durations = packed ? new Float64Array(256) : [];
    var trackIds = packed ? new Uint32Array(256) : [];
    var outputs = packed ? new Uint8Array(256) : [];
    var songs = [], artists = Object.create(null), count = 0, routes = [0,0,0];
    function grow(array, capacity) {
        var next = new array.constructor(capacity);
        next.set(array);
        return next;
    }
    var albumCount = 0, artistCount = 0;
    var ordered = true, previousTime = 0;
    for (var start = 0; start < text.length; start = end + 1) {
        var end = text.indexOf("\n", start);
        if (end < 0) end = text.length;
        if (start === end || text.charAt(start) === "#") continue;
        var f = text.slice(start, end).split("\t"), duration = Number(f[4]), time = Number(f[6]);
        if (f.length < 7 || f[5] !== "L" || !f[2] || !isFinite(duration) ||
            duration <= 0 || duration > 2147483647 || !isFinite(time) || time <= 0 || time > 253402300799) continue;
        var artistName = f[0] || "Неизвестный артист", albumName = f[1] || "Без альбома";
        var artist = artists[artistName];
        if (!artist) artist = artists[artistName] = { id: artistCount++, albums: Object.create(null) };
        var album = artist.albums[albumName];
        if (!album) album = artist.albums[albumName] = { id: albumCount++, tracks: Object.create(null) };
        var song = album.tracks[f[2]];
        if (!song) {
            song = album.tracks[f[2]] = {
                id: songs.length, artistId: artist.id, albumId: album.id,
                artist: artistName, album: albumName, title: f[2],
                key: coverKey(artistName, albumName, f[2])
            };
            songs.push(song);
        }
        if (time < previousTime) ordered = false;
        previousTime = time;
        if (packed && count === times.length) {
            var capacity = Math.ceil(count * 1.5);
            times = grow(times, capacity);
            durations = grow(durations, capacity);
            trackIds = grow(trackIds, capacity);
            outputs = grow(outputs, capacity);
        }
        times[count] = time;
        durations[count] = duration;
        trackIds[count] = song.id;
        var output = f[8] ? f[8].trim() : "";
        var route = output === "bluetooth" ? 1 : output === "wired" ? 2 : 0;
        outputs[count++] = route;
        routes[route]++;
    }
    if (packed) {
        times = times.subarray(0, count);
        durations = durations.subarray(0, count);
        trackIds = trackIds.subarray(0, count);
        outputs = outputs.subarray(0, count);
    }
    return {times: times, durations: durations, trackIds: trackIds, outputs: outputs, songs: songs, ordered: ordered, routes: routes};
}

function coverKey(artist, album, track) {
    return JSON.stringify([artist, album, track]);
}

function readCovers(text, url) {
    var data = JSON.parse(text), index = Object.create(null);
    if (!/^covers-[0-9]+$/.test(data.directory)) throw new Error("Invalid artwork directory");
    var directory = url.slice(0, url.lastIndexOf("/") + 1) + data.directory + "/";
    for (var i = 0; i < data.tracks.length; i++) {
        var match = data.tracks[i], tags = match.tags;
        if (tags.length !== 3 || !(match.id > 0 && match.id <= 4294967295)) continue;
        var picture = match.picture;
        var artwork = {
            src: "image://coverart/" + match.id + "?53?0",
            ticket: picture > 0 && picture <= 384 && Math.floor(picture) === picture ? directory + picture : ""
        };
        index[coverKey(tags[0] === "Unknown Artist" ? "Неизвестный артист" : tags[0], tags[1], tags[2])] = artwork;
        if (tags[0] === "Unknown Artist") index[coverKey(tags[0], tags[1], tags[2])] = artwork;
    }
    return index;
}

function lowerBound(times, target) {
    var lo = 0, hi = times.length;
    while (lo < hi) {
        var mid = lo + Math.floor((hi - lo) / 2);
        if (times[mid] < target) lo = mid + 1;
        else hi = mid;
    }
    return lo;
}

function historyDates(history) {
    var times = history.times;
    if (times.length === 0) return [];
    var first = times[0], last = times[times.length - 1];
    if (!history.ordered) {
        for (var i = 0; i < times.length; i++) {
            if (times[i] < first) first = times[i];
            if (times[i] > last) last = times[i];
        }
    }
    return [first, last];
}

function totals(history, range, artist, album, mode, output) {
    var byId = [], groups = [], included = [], plays = 0, seconds = 0;
    var byArtist = mode === "artists", byAlbum = mode === "albums";
    // Keep file order when the player's clock has been changed.
    var first = history.ordered ? lowerBound(history.times, range[0]) : 0;
    var last = history.ordered ? lowerBound(history.times, range[1]) : history.times.length;
    // Keep at most one date range. Only repeated, bounded libraries benefit
    // from a per-song rollup; narrow queries keep their direct binary slice.
    var rollup = null;
    if (history.songs.length <= 8192 && last - first >= Math.max(512, history.songs.length * 2)) {
        rollup = history.rollup;
        if (!rollup || rollup.lo !== range[0] || rollup.hi !== range[1] || rollup.output !== output) {
            var ids = [], counts = [], lengths = [];
            for (var pos = first; pos < last; pos++) {
                if (!history.ordered && (history.times[pos] < range[0] || history.times[pos] >= range[1])) continue;
                if (output >= 0 && history.outputs[pos] !== output) continue;
                var songId = history.trackIds[pos];
                if (!counts[songId]) {
                    ids.push(songId);
                    counts[songId] = 0;
                    lengths[songId] = 0;
                }
                counts[songId]++;
                lengths[songId] += history.durations[pos];
            }
            rollup = history.rollup = {lo: range[0], hi: range[1], output: output, ids: ids, counts: counts, lengths: lengths};
        }
        first = 0;
        last = rollup.ids.length;
    }
    for (var i = first; i < last; i++) {
        if (!rollup && !history.ordered && (history.times[i] < range[0] || history.times[i] >= range[1])) continue;
        if (!rollup && output >= 0 && history.outputs[i] !== output) continue;
        var song = history.songs[rollup ? rollup.ids[i] : history.trackIds[i]];
        if ((artist && artist !== song.artist) || (album && album !== song.album)) continue;
        var id = byArtist ? song.artistId : byAlbum ? song.albumId : song.id;
        var group = byId[id];
        if (!group) {
            group = byId[id] = {
                title: byArtist ? song.artist : byAlbum ? song.album : song.title,
                detail: byArtist ? "" : byAlbum ? song.artist : song.artist + " — " + song.album,
                artist: song.artist, album: song.album, plays: 0, seconds: 0, songs: []
            };
            groups.push(group);
        }
        if (!included[song.id]) {
            included[song.id] = true;
            group.songs.push(song);
        }
        var n = rollup ? rollup.counts[song.id] : 1;
        var length = rollup ? rollup.lengths[song.id] : history.durations[i];
        group.plays += n;
        group.seconds += length;
        plays += n;
        seconds += length;
    }
    return { groups: groups, plays: plays, seconds: seconds };
}

function ranked(groups, timeFirst) {
    return groups.slice().sort(function(a, b) {
        var primary = timeFirst ? b.seconds - a.seconds : b.plays - a.plays;
        var secondary = timeFirst ? b.plays - a.plays : b.seconds - a.seconds;
        return primary || secondary || a.title.localeCompare(b.title) || a.detail.localeCompare(b.detail);
    });
}

function artwork(group, covers) {
    if (!covers) return null;
    for (var i = 0; i < group.songs.length; i++) {
        var source = covers[group.songs[i].key];
        if (source) return source;
    }
    return null;
}

var history = null;
var covers = null;
var currentChart = null;
var recentCharts = [];
var order = [];
var chartId = -1;
var pageSize = 24;
var xhrs = [];

function read(url, limit, done) {
    var xhr = new XMLHttpRequest();
    var finished = false;
    xhrs.push(xhr);
    function complete(text, tooLarge) {
        if (finished) return;
        finished = true;
        xhr.onreadystatechange = null;
        xhrs.splice(xhrs.indexOf(xhr), 1);
        done(text, tooLarge);
    }
    try {
        xhr.open("GET", url);
        xhr.onreadystatechange = function() {
            if (xhr.readyState === XMLHttpRequest.HEADERS_RECEIVED &&
                Number(xhr.getResponseHeader("Content-Length")) > limit) {
                complete("", true);
                xhr.abort();
            } else if (xhr.readyState === XMLHttpRequest.DONE) {
                var text = xhr.status === 0 || xhr.status === 200 ? xhr.responseText : "";
                complete(text.length <= limit ? text : "", text.length > limit);
            }
        };
        xhr.send();
    } catch (e) {
        complete("", false);
    }
}

function page(start) {
    return order.slice(start, start + pageSize).map(function(group) {
        var art = artwork(group, covers);
        return {
            title: group.title, detail: group.detail, artist: group.artist,
            album: group.album, plays: group.plays, seconds: group.seconds,
            cover: art ? art.src : "", ticket: art ? art.ticket : ""
        };
    });
}

function chartFor(query) {
    var key = JSON.stringify([query.lo, query.hi, query.artist, query.album, query.category, query.output]);
    if (currentChart && currentChart.key === key) return currentChart;
    for (var i = 0; i < recentCharts.length; i++) {
        if (recentCharts[i].key === key) {
            var cached = recentCharts.splice(i, 1)[0];
            recentCharts.unshift(cached);
            return cached;
        }
    }
    var result = totals(history, [query.lo, query.hi === null ? Infinity : query.hi],
                        query.artist, query.album, query.category, query.output);
    var cost = 0;
    for (var g = 0; g < result.groups.length; g++) cost += 3 + result.groups[g].songs.length;
    var chart = {key: key, result: result, rankings: [null, null], cost: cost};
    if (cost <= 6000) {
        recentCharts.unshift(chart);
        var budget = 6000;
        for (var j = 0; j < recentCharts.length; j++) {
            budget -= recentCharts[j].cost;
            if (j === 3 || budget < 0) {
                recentCharts.length = j;
                break;
            }
        }
    }
    return chart;
}

WorkerScript.onMessage = function(message) {
    switch (message.type) {
    case "history":
        read(message.url, 8 * 1024 * 1024, function(text, tooLarge) {
            history = parse(text);
            WorkerScript.sendMessage({type: "history", tooLarge: tooLarge, dates: historyDates(history), routes: history.routes});
        });
        break;
    case "marker":
        read(message.url, 32, function(text) {
            WorkerScript.sendMessage({type: "marker", ready: text === "ready"});
        });
        break;
    case "covers":
        read(message.url, 4 * 1024 * 1024, function(text) {
            var ready = false;
            if (text) {
                try {
                    covers = readCovers(text, message.url);
                    ready = true;
                } catch (e) {}
            }
            WorkerScript.sendMessage({type: "covers", ready: ready});
        });
        break;
    case "picture":
        var ticket = message.ticket;
        read(ticket + ".state", 8, function(text) {
            function respond(state) {
                WorkerScript.sendMessage({type: "picture", ticket: ticket, state: state});
            }
            if (text === "jpg" || text === "none") {
                respond(text);
            } else if (message.start) {
                var separator = ticket.lastIndexOf("/") + 1;
                var trigger = ticket.slice(0, separator) + "requests/" + ticket.slice(separator);
                // The native helper wakes when this zero-length file is closed.
                read(trigger, 8, function() { respond(""); });
            } else {
                respond("");
            }
        });
        break;
    case "chart":
        var q = message.query;
        currentChart = chartFor(q);
        var groups = currentChart.result, sortIndex = q.timeFirst ? 1 : 0;
        if (!currentChart.rankings[sortIndex])
            currentChart.rankings[sortIndex] = ranked(groups.groups, q.timeFirst);
        order = currentChart.rankings[sortIndex];
        chartId = message.id;
        WorkerScript.sendMessage({
            type: "chart", id: chartId, category: q.category, count: order.length,
            plays: groups.plays, seconds: groups.seconds, rows: page(0)
        });
        break;
    case "page":
        if (message.id !== chartId) break;
        WorkerScript.sendMessage({
            type: "page", id: chartId, start: message.start, rows: page(message.start)
        });
        break;
    }
};
