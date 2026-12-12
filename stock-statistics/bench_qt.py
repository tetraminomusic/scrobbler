"""Compare two StatsWorker.js revisions in desktop Qt with the same 120,000 plays."""
import argparse
from pathlib import Path
from statistics import median
from time import perf_counter

from PyQt5.QtCore import QCoreApplication, QT_VERSION_STR
from PyQt5.QtQml import QJSEngine

parser = argparse.ArgumentParser(description=__doc__)
parser.add_argument("baseline", type=Path)
parser.add_argument("candidate", type=Path, nargs="?", default=Path(__file__).with_name("StatsWorker.js"))
args = parser.parse_args()
app = QCoreApplication([])
rows = []
for i in range(120000):
    song = i % 1500
    rows.append(f"Artist {song % 201}\tAlbum {song % 57}\tSong {song}\t1\t{180+i%41}\tL\t{1700000000+i}\t")
history = "\n".join(rows)
paths = [args.baseline, args.candidate]
samples = {path: [[], [], []] for path in paths}

def evaluate(engine, code):
    start = perf_counter()
    result = engine.evaluate(code)
    assert not result.isError(), result.toString()
    return (perf_counter() - start) * 1000

for run in range(7):
    for path in (paths if run % 2 == 0 else reversed(paths)):
        engine = QJSEngine()
        engine.globalObject().setProperty("input", history)
        evaluate(engine, "var WorkerScript={sendMessage:function(){}};" + path.read_text(encoding="utf-8"))
        evaluate(engine, """function visit(category, artist, album) {
            WorkerScript.onMessage({type:"chart", id:1, query:{lo:0, hi:null, category:category,
                artist:artist, album:album, timeFirst:false}});
        }""")
        samples[path][0].append(evaluate(engine, "history=parse(input); if(history.times.length!==120000)throw Error()"))
        samples[path][1].append(evaluate(engine, 'visit("tracks","","")'))
        samples[path][2].append(evaluate(engine, '''
            visit("artists","",""); visit("albums","","");
            visit("tracks","Artist 17",""); visit("tracks","Artist 17","Album 17");
            if (!order.length) throw Error()
        '''))
        del engine

print("Qt", QT_VERSION_STR, "— seven alternating runs, median milliseconds for parsing, first chart and navigation")
for path, series in samples.items():
    print(path, [round(median(values), 2) for values in series])
