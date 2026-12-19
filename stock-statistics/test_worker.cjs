// Compare every ranking and page with a simple per-play reference, including clock changes.
const assert = require("node:assert/strict");
const fs = require("node:fs");
const vm = require("node:vm");
const worker = vm.createContext({WorkerScript: {}});
vm.runInContext(fs.readFileSync(__dirname + "/StatsWorker.js","utf8"),worker);
vm.runInContext(fs.readFileSync(__dirname + "/Stats.js","utf8"),worker);

const midnight = Date.UTC(2026, 11, 31) / 1000;
const daily = worker.period("day", 2026, new Date("2026-12-31T23:59:59Z"), "", "");
assert.deepEqual(Array.from(daily), [midnight, midnight + 86400]);
const boundaryRows = [midnight + 86400, midnight, midnight - 1].map(time =>
    ["Artist", "Album", "Song", 1, 120, "L", time, ""].join("\t"));
const boundaryHistory = worker.parse(boundaryRows.join("\n"));
assert.equal(boundaryHistory.times.BYTES_PER_ELEMENT, 8);
assert.equal(boundaryHistory.outputs.BYTES_PER_ELEMENT, 1);
assert.deepEqual(Array.from(worker.historyDates(boundaryHistory)), [midnight - 1, midnight + 86400]);
assert.deepEqual(Array.from(worker.historyDates(worker.parse("# empty"))), []);
assert.equal(worker.totals(boundaryHistory, daily, "", "", "tracks").plays, 1);
const tagged = worker.parse([
    ["A","B","C",1,100,"L",midnight,"","bluetooth"],
    ["A","B","C",1,120,"L",midnight,"","wired"],
    ["A","B","C",1,140,"L",midnight,""]
].map(row => row.join("\t")).join("\n"));
assert.equal(worker.totals(tagged,daily,"","","tracks",-1).seconds,360);
assert.equal(worker.totals(tagged,daily,"","","tracks",1).seconds,100);
assert.equal(worker.totals(tagged,daily,"","","tracks",2).seconds,120);
assert.equal(worker.totals(tagged,daily,"","","tracks",0).seconds,140);
assert.deepEqual(Array.from(tagged.routes), [1,1,1]);
const fallback = vm.createContext({WorkerScript: {}, Float64Array: undefined, Uint32Array: undefined, Uint8Array: undefined});
vm.runInContext(fs.readFileSync(__dirname + "/StatsWorker.js", "utf8"), fallback);
const fallbackHistory = fallback.parse(boundaryRows.join("\n"));
assert.deepEqual(Array.from(fallbackHistory.times), Array.from(boundaryHistory.times));
assert.equal(fallback.totals(fallbackHistory,daily,"","","tracks",-1).seconds,120);
const repeatedRoutes = worker.parse([
    ["A","B","C",1,100,"L",midnight,"","bluetooth"].join("\t"),
    ["A","B","C",1,120,"L",midnight,"","wired"].join("\t"),
    ["A","B","C",1,140,"L",midnight,""].join("\t"),
].join("\n").concat("\n").repeat(300));
for (const [mode, seconds] of [[1,30000],[2,36000],[-1,108000],[0,42000],[1,30000]]) {
    assert.equal(worker.totals(repeatedRoutes,daily,"","","tracks",mode).seconds,seconds);
}

function check(text) {
    const history = worker.parse(text);
    const rows = [];
    for (const line of text.split("\n")) {
        const [artist, album, title,, seconds, mark, stamp] = line.split("\t");
        if (line.startsWith("#") || !title || mark !== "L" || !(seconds > 0 && seconds <= 2147483647) ||
            !(stamp > 0 && stamp <= 253402300799)) continue;
        rows.push({artist:artist || "Неизвестный артист",album:album || "Без альбома",title,time:+stamp,seconds:+seconds});
    }
    assert.equal(history.times.length, rows.length);
    const selected = rows[Math.floor(rows.length/2)] || {};
    const pivot = selected.time || 1;
    for (const [lo,hi] of [[0,Infinity],[pivot,pivot+30],[pivot,pivot],[pivot,Infinity]]) {
        for (const filter of [{}, {artist:selected.artist}, {artist:selected.artist,album:selected.album}]) {
            const matches = rows.filter(r=>r.time>=lo && r.time<hi && (!filter.artist || filter.artist===r.artist) &&
                (!filter.album || filter.album===r.album));
            for (const mode of ["tracks","albums","artists"]) {
                const expected = new Map();
                for (const r of matches) {
                    const key = JSON.stringify(mode==="tracks"?[r.artist,r.album,r.title]:mode==="albums"?[r.artist,r.album]:[r.artist]);
                    const item=expected.get(key) || {plays:0,seconds:0}; item.plays++; item.seconds+=r.seconds; expected.set(key,item);
                }
                const actual = worker.totals(history,[lo,hi],filter.artist,filter.album,mode);
                assert.equal(actual.groups.length,expected.size);
                assert.equal(actual.plays,matches.length);
                assert.equal(actual.seconds,matches.reduce((n,r)=>n+r.seconds,0));
                for (const g of actual.groups) {
                    if (mode==="tracks") assert.equal(g.detail,g.artist+" — "+g.album);
                    const key=JSON.stringify(mode==="tracks"?[g.artist,g.album,g.title]:mode==="albums"?[g.artist,g.album]:[g.artist]);
                    assert.deepEqual({plays:g.plays,seconds:g.seconds},expected.get(key));
                }
            }
        }
    }
    return rows.length;
}
const entries=["#header","\t\t","","bad\trow","\t\tMissing\t1\tNaN\tL\t8"];
for (let i=0;i<1500;i++) entries.push([["__proto__","A","B",""][i%4],"Record"+i%3,
    "Song"+i%25,"",i%400+1,i%10?"L":"S",i+1,""].join("\t"));
check(entries.join("\n"));
[entries[19],entries[1300]]=[entries[1300],entries[19]];
check(entries.join("\n"));
console.log("Worker totals agree with the reference for sorted and unordered logs, all filters, and range boundaries.");
if (process.argv[2]) {
    const raw = fs.readFileSync(process.argv[2],"utf8");
    console.log("Archived diary:",check(raw),"counted plays verified. Routes:",Array.from(worker.parse(raw).routes));
}
