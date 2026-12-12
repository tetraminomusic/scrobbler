"""Patch two Qt resource slots from the owner's verified NW-A55 executable."""

import hashlib
import re
import struct
import zlib

STOCK_HASH = "060113187ae47c839af6b2388d286bae46f411ffe8721f15a48424cf204725dc"
RUNTIME = "/system/vendor/unknown321/walkman-stats-v12"
CONTENTS_AT = 6501641
LIBRARY_AT = 6258049


def substitute(text, before, after):
    if text.count(before) != 1:
        raise ValueError(f"Expected a single match for {before!r}")
    return text.replace(before, after)


def compact(text):
    return "\n".join(
        line.strip()
        for line in re.sub(r"/\*.*?\*/", "", text, flags=re.DOTALL).splitlines()
        if line.strip() and (not line.lstrip().startswith("//") or line.lstrip().startswith("// Copyright"))
    )


def patch_contents(text, runtime):
    text = substitute(text, "id: root", """id: root
        onVisibleChanged: if (!visible) statistics.active = false
        function showStatistics() {
            var surface = root
            while (surface.parent && surface.parent.parent) surface = surface.parent
            var top = root.mapToItem(surface, 0, 0).y
            if (surface.width === 480 && surface.height === 800 && top >= 0 && top <= 72) {
                statistics.parent = surface
                statistics.y = Math.max(28, top)
                statistics.height = 728 - statistics.y
            }
            statistics.originID = screenController.screenID
            statistics.active = true
        }
        Loader {
            id: statistics
            property string originID
            width: root.width
            height: root.height
            z: 20
            visible: active && root.visible
            active: false
            focus: active
            source: "file://%s/StatsPage.qml"
            onLoaded: item.forceActiveFocus()
            onStatusChanged: if (status === Loader.Error) active = false
        }
        Connections {
            target: statistics.active ? screenController : null
            onUpdateScreen: if (screenController.screenID !== statistics.originID) statistics.active = false
        }
        Connections {
            target: statistics.item
            ignoreUnknownSignals: true
            onBackRequested: statistics.active = false
        }""" % runtime)
    text = substitute(text, "id: libraryIcon", """id: libraryIcon
        enabled: !statistics.active
        statisticsEnabled: true
        onStatisticsClicked: root.showStatistics()""")
    return substitute(text, "enabled: !libraryIcon.iconAnimation",
                      "enabled: !libraryIcon.iconAnimation && !statistics.active")


def patch_library(text, runtime):
    text = substitute(text, "id: base\n", """id: base
    property bool statisticsEnabled: false
    readonly property int stockPageCount: Math.ceil(p.iconCount / iconCountPerPage)
    signal statisticsClicked()
    Loader {
        parent: base.contentItem
        active: base.statisticsEnabled && p.is_loaded && !!base.list
        source: "file://%s/StatsTile.qml"
        z: 3
        x: Math.floor(p.iconCount / base.iconCountPerPage) * base.width +
           (p.iconCount %% base.columnCount) * base.cellWidth
        y: Math.floor((p.iconCount %% base.iconCountPerPage) / base.columnCount) * base.cellHeight
        width: base.cellWidth
        height: base.cellHeight
        onLoaded: {
            item.iconTopMargin = Qt.binding(function() { return base.icon_image_top_margin })
            item.clicked.connect(base.statisticsClicked)
        }
    }
""" % runtime)
    text = substitute(text, "Math.ceil(p.iconCount / iconCountPerPage)\n\n    /** type:int library icon grid",
                      "Math.ceil((p.iconCount + (statisticsEnabled && p.is_loaded && list ? 1 : 0)) / iconCountPerPage)\n\n    /** type:int library icon grid")
    text = substitute(text, "p.is_loaded === true && base.list.count() !== 0",
                      "p.is_loaded === true && base.list && base.list.count() !== 0")
    # An empty page added for the tile cannot accept a stock drag-and-drop.
    before = "i !== pageIndex && 0 <= i && i < pageCount"
    if text.count(before) != 2:
        raise ValueError("Unexpected library drag guard")
    text = text.replace(before, "i !== pageIndex && 0 <= i && i < (currentId === -1 ? pageCount : stockPageCount)")
    return text


def build(stock, runtime=RUNTIME):
    if hashlib.sha256(stock).hexdigest() != STOCK_HASH:
        raise ValueError("Sony executable differs from the NW-A55 1.02 reference")
    result = bytearray(stock)
    chunks = {}
    for name, offset, expected_size, compressed, patch in (
        ("contents", CONTENTS_AT, 5749, False, patch_contents),
        ("library", LIBRARY_AT, 4218, True, patch_library),
    ):
        size = struct.unpack_from(">I", stock, offset)[0]
        if size != expected_size:
            raise ValueError(f"Unexpected {name} resource size")
        original = stock[offset + 4:offset + 4 + size]
        source = zlib.decompress(original[4:]) if compressed else original
        modified = compact(patch(source.decode("utf-8").replace("\r\n", "\n"), runtime)).encode("utf-8")
        record = struct.pack(">I", len(modified)) + zlib.compress(modified, 9) if compressed else modified
        if len(record) > size:
            raise ValueError(f"{name} resource needs {len(record)} bytes, slot has {size}")
        chunk = struct.pack(">I", len(record)) + record
        result[offset:offset + len(chunk)] = chunk
        round_trip = zlib.decompress(result[offset + 8:offset + len(chunk)]) if compressed else result[offset + 4:offset + len(chunk)]
        if bytes(round_trip) != modified:
            raise ValueError(f"Incorrect {name} resource round trip")
        chunks[name] = (offset, chunk, modified)
    return bytes(result), chunks
