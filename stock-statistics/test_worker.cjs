// Compare every ranking and page with a simple per-play reference, including clock changes.
const assert = require("node:assert/strict");
const fs = require("node:fs");
const vm = require("node:vm");
const worker = vm.createContext({WorkerScript: {}});
vm.runInContext(fs.readFileSync(__dirname + "/StatsWorker.js","utf8"),worker);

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
if (process.argv[2]) console.log("Archived diary:",check(fs.readFileSync(process.argv[2],"utf8")),"counted plays verified.");
