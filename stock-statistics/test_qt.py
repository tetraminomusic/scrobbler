"""Exercise the two patched library resources and the statistics page in desktop Qt."""

from datetime import datetime, timezone
import json
from pathlib import Path
import shutil
import sqlite3
import subprocess
import sys
import tempfile
from time import perf_counter

from PyQt5.QtCore import (
    QAbstractListModel, QCoreApplication, QDateTime, QEvent, QModelIndex,
    QObject, QPoint, QPointF, QUrl, Qt, pyqtSignal, pyqtSlot,
)
from PyQt5.QtGui import QGuiApplication, QImage, QMouseEvent
from PyQt5.QtQuick import QQuickImageProvider, QQuickItem, QQuickView
from PyQt5.QtTest import QTest

from build_resources import RUNTIME, build

SOURCE = Path(__file__).resolve().parent
AUDIT = Path(sys.argv[1])


class Controller(QObject):
    available = pyqtSignal()


class LibraryModel(QAbstractListModel):
    roles = ["id", "file_name", "selected_file_name", "pressed_file_name", "back_color", "icon_name"]

    def __init__(self):
        super().__init__()
        count = 8 if "--full-page" in sys.argv else 7
        self.items = [dict(zip(self.roles, (i, "", "", "", "#000000", f"Музыка {i}"))) for i in range(count)]

    def roleNames(self):
        return {Qt.UserRole + i: name.encode() for i, name in enumerate(self.roles)}

    def rowCount(self, parent=QModelIndex()):
        return 0 if parent.isValid() else len(self.items)

    def data(self, index, role):
        if index.isValid() and role in self.roleNames():
            return self.items[index.row()][self.roles[role - Qt.UserRole]]
        return None

    @pyqtSlot(result=int)
    def count(self):
        return len(self.items)

    @pyqtSlot(int, result="QVariantMap")
    def get(self, index):
        return self.items[index] if 0 <= index < len(self.items) else {}


class CoverProvider(QQuickImageProvider):
    def __init__(self):
        super().__init__(QQuickImageProvider.Image)
        self.ids = []

    def requestImage(self, identifier, requested):
        self.ids.append(identifier)
        image = QImage(53, 53, QImage.Format_RGB32)
        image.fill(0x456789)
        return image, image.size()


def click(view, x, y):
    QTest.mouseClick(view, Qt.LeftButton, Qt.NoModifier, QPoint(x, y))
    QTest.qWait(170)


def drag(view, start, end, during=None):
    QTest.mousePress(view, Qt.LeftButton, Qt.NoModifier, QPoint(*start))
    for step in range(1, 13):
        point = QPointF(*(lo + step * (hi - lo) / 12 for lo, hi in zip(start, end)))
        event = QMouseEvent(QEvent.MouseMove, point, Qt.NoButton, Qt.LeftButton, Qt.NoModifier)
        QCoreApplication.sendEvent(view, event)
        QTest.qWait(21)
        if during:
            during()
    QTest.mouseRelease(view, Qt.LeftButton, Qt.NoModifier, QPoint(*end))
    QTest.qWait(650)


def visible_item(parent, name):
    return next((item for item in parent.findChildren(QQuickItem, name) if item.isVisible()), None)


def wait_until(predicate, message, timeout=5000):
    deadline = perf_counter() + timeout / 1000
    while not predicate():
        assert perf_counter() < deadline, message
        QTest.qWait(20)


def scene_items(item):
    yield item
    for child in item.childItems():
        yield from scene_items(child)


def scene_click(view, item):
    point = item.mapToScene(QPointF(item.width() / 2, item.height() / 2)).toPoint()
    click(view, point.x(), point.y())


def sample_row(artist, album, title, seconds, mark, stamp):
    unix = int(datetime.fromisoformat(stamp).replace(tzinfo=timezone.utc).timestamp())
    return f"{artist}\t{album}\t{title}\t1\t{seconds}\t{mark}\t{unix}\t\n"


app = QGuiApplication([])
with tempfile.TemporaryDirectory(prefix="walkman-summary-qt-") as directory:
    root = Path(directory)
    module = QUrl.fromLocalFile(str(root) + "/").toString()
    _, chunks = build((AUDIT / "system/vendor/sony/bin/HgrmMediaPlayerApp").read_bytes())
    for name, target in (("contents", "Contents.qml"), ("library", "LibraryIcon.qml")):
        qml = chunks[name][2].decode()
        for resource in ('"qrc:/"', '"qrc:/parts"', '"qrc:/framework"', '"qrc:/components"'):
            qml = qml.replace("import " + resource, 'import "."')
        (root / target).write_text(qml.replace("file://" + RUNTIME + "/", module), encoding="utf-8")
    for path in SOURCE.glob("Stats*"):
        shutil.copyfile(path, root / path.name)

    rows = [
        ("Depeche Mode", "Violator", "Enjoy the Silence", 256, "L", "2026-12-10"),
        ("Depeche Mode", "Violator", "Enjoy the Silence", 256, "L", "2026-12-09"),
        ("Depeche Mode", "Violator", "Policy of Truth", 295, "S", "2026-12-10"),
        ("Depeche Mode", "Construction Time Again", "Pipeline", 322, "L", "2025-12-09"),
        ("Ultravox", "Systems of Romance", "Quiet Men", 252, "L", "2026-12-11"),
    ]
    (root / "history.log").write_text("".join(sample_row(*row) for row in rows), encoding="utf-8")
    image = QImage(64, 64, QImage.Format_RGB32)
    image.fill(0x456789)
    (root / "covers-123").mkdir()
    (root / "covers-123/requests").mkdir()
    (root / "covers-123/requests/1").touch()
    assert image.save(str(root / "covers-123/1.jpg"))
    (root / "request").write_text("ready")
    cover_data = json.dumps({
        "tracks": [{"tags": rows[0][:3], "id": 123, "picture": 1},
                   {"tags": rows[-1][:3], "id": 124, "picture": 0}],
        "directory": "covers-123",
    })
    qml = (root / "StatsPage.qml").read_text(encoding="utf-8")
    wrapped_helper = Path(sys.argv[sys.argv.index("--wrapped-helper") + 1]).resolve() if "--wrapped-helper" in sys.argv else None
    if wrapped_helper:
        qml = qml.replace("wrappedEnabled: false", "wrappedEnabled: true")
    (root / "StatsPage.qml").write_text(
        qml.replace("file:///contents/.scrobbler.log", module + "history.log")
           .replace("file:///tmp/walkman-stats-v12/index.json", module + "covers.json")
           .replace("file:///tmp/walkman-stats-v12/request", module + "request"), encoding="utf-8")

    stubs = {
        "ScreenBase": 'Item { clip: true }',
        "PageControl": 'Item { property int markcount; property int nowIndex }',
        "SwipeSelectorForLibrary": 'Item { property QtObject target }',
        "DialogWrapper": '''Item {
            signal accepted()
            signal selected(string item_id)
            property string dialog: "NoneDialog"
            function dialogOpen(a,b,c,d) { screen.modal = true }
            function close() { screen.modal = false }
        }''',
        "SCmnLabel": 'Text {}',
        "FunctionIconArea": """Item {
            height: 88
            property alias function_icon: functions
            TestFunctionIcon { id: functions }
        }""",
        "TestFunctionIcon": """QtObject {
                property bool isAvailableFmRadio
                property bool isAvailableRecorder
                property bool isAvailableLangStudy
                property bool isAvailableDACMode
                property bool is_available_bt_receiver
                property var function_icon_info
                signal daIconClicked()
                signal recIconClicked()
                signal fmIconClicked()
                signal learningIconClicked()
                signal receiverIconClicked()
        }""",
    }
    for name, qml in stubs.items():
        (root / (name + ".qml")).write_text("import QtQuick 2.3\n" + qml, encoding="utf-8")
    for name in ("NavigationBar", "StateButton", "ClickArea"):
        qml = (AUDIT / "qrc-groups/5e0346/components" / (name + ".qml")).read_text()
        qml = "\n".join(line for line in qml.splitlines()
                        if not line.startswith(('import "qrc:', 'import QtQuick.Controls')))
        (root / (name + ".qml")).write_text(qml)
    harness = root / "Harness.qml"
    harness.write_text("""import QtQuick 2.3
Rectangle {
    id: screen
    color: "#000000"
    width: 480; height: 800
    property int selected: -1
    property bool modal: false
    property int plays: 0
    QtObject {
        id: screenController
        property string screenID: "sid_0901_library"
        signal updateScreen()
    }
    Rectangle { width: 480; height: 28; color: "#282828"; objectName: "systemChrome" }
    Rectangle { y: 570; width: 480; height: 158; color: "#cc0000"; z: 8 }
    NavigationBar {
        y: 728; width: 480; height: 72; color: "#333333"; z: 8
        function button(active) {
            return {Enabled:active, Visible:true, normalImage:"", pressedImage:"", disableImage:""}
        }
        properties: ({objectName:"NavigationBar", option:[], BackButton:button(false),
                      NowPlayingButton:button(true), FunctionTopButton:button(false), OptionButton:button(true)})
        onPlay: {
            screen.plays++
            screenController.screenID = "sid_0201_player"
            screenController.updateScreen()
        }
    }
    Item {
        parent: screen.parent
        width: 480; height: 800
        visible: screen.modal
        Rectangle { anchors.fill: parent; color: "black"; opacity: 0.8 }
        MouseArea { anchors.fill: parent; onClicked: screen.modal = false }
        Rectangle { x: 70; y: 300; width: 340; height: 200; color: "#cccccc" }
    }
    Contents {
        y: 28; width: 480; height: 542
        icon_list: stockLibrary
        onTouchListAt: screen.selected = index
    }
}""", encoding="utf-8")
    view = QQuickView()
    controller = Controller()
    library = LibraryModel()
    provider = CoverProvider()
    view.engine().rootContext().setContextProperty("controller", controller)
    view.engine().rootContext().setContextProperty("stockLibrary", library)
    view.engine().rootContext().setContextProperty("viewstyle", {
        "bgcolor": {"D1": "#000000"}, "textcolor": {"L1": "#ffffff"}, "textsize": {"M": 25}
    })
    view.engine().addImageProvider("coverart", provider)
    view.setSource(QUrl.fromLocalFile(str(harness)))
    assert view.status() == QQuickView.Ready, [error.toString() for error in view.errors()]
    view.show()
    controller.available.emit()
    QTest.qWait(180)
    screen = view.rootObject()
    click(view, 100, 145)
    assert screen.property("selected") == 0, "Stock category stopped routing taps"
    if "--full-page" in sys.argv:
        drag(view, (411, 275), (73, 275))
    tile = visible_item(screen, "walkmanStatsTile")
    assert tile is not None, "Tile missing from library grid"
    assert 0 <= tile.mapToScene(QPointF()).x() < 480, "Tile did not scroll into the viewport"
    scene_click(view, tile)
    page = visible_item(screen, "walkmanStatsPage")
    assert page is not None, "Tile did not open the statistics page"
    assert page.mapToScene(QPointF()).y() == 28
    assert visible_item(screen, "systemChrome") is not None
    assert page.setProperty("today", QDateTime.fromString("2026-12-11T12:00:00Z", Qt.ISODate))
    wait_until(lambda: not page.property("loading"), "Statistics worker did not load the history")
    top_row = next(x for x in scene_items(page) if x.objectName() == "walkmanStatsRankTitle"
                   and x.property("text") == "Enjoy the Silence")
    (root / "covers.json").write_text(cover_data, encoding="utf-8")
    wait_until(lambda: page.property("outstandingPictures") == 1, "Visible cover was not requested")
    (root / "covers-123/1.state").write_text("jpg")
    wait_until(lambda: page.property("outstandingPictures") == 0, "Cover request did not settle")
    QTest.qWait(200)
    summary = lambda: page.property("summary").toVariant()
    assert summary()["plays"] == 3 and summary()["seconds"] == 764, summary()
    assert page.height() == 700, "Statistics should extend over the mini-player to the navigation bar"
    assert top_row in tuple(scene_items(page)), "Loading artwork recreated the visible list"
    assert "124?53?0" in provider.ids, provider.ids
    assert any(item.objectName() == "walkmanStatsArtwork" and item.property("status") == 1
               and item.property("source").toString().endswith("/covers-123/1.jpg") for item in scene_items(page))
    capture = view.contentItem().grabToImage()
    QTest.qWait(200)
    assert capture.image().pixelColor(24, 672).red() < 190
    assert capture.image().pixelColor(24, 760).red() == 51
    assert [capture.image().pixelColor(24, y).red() for y in (726,727)] == [153,153]
    click(view, 419, 765)
    assert screen.property("modal")
    capture = view.contentItem().grabToImage()
    QTest.qWait(180)
    assert capture.image().pixelColor(200, 400).red() == 204, "Options behind statistics"
    assert capture.image().pixelColor(24, 727).red() < 45, "Background not dimmed"
    click(view, 300, 765)
    assert not screen.property("modal") and visible_item(screen, "walkmanStatsPage") is not None
    for direction, name in [(1, "walkmanStatsUpper"), (-1, "walkmanStatsLower")]:
        peak = []
        drag(view, (206, 553), (206, 553 + direction*107),
             lambda: peak.append(max(x.opacity() for x in scene_items(page) if x.objectName() == name)))
        assert max(peak) > .45 and all(x.opacity() == 0 for x in scene_items(page) if x.objectName() == name), (name,peak)
    click(view, 345, 394)
    assert page.property("timeFirst")
    click(view, 345, 394)
    assert not page.property("timeFirst")
    assert any(item.objectName() == "walkmanStatsRankTitle" and item.width() > 100
               and item.property("text") == "Enjoy the Silence" for item in scene_items(page))
    pager = visible_item(screen, "walkmanStatsCategoryPager")
    drag(view, (411, 482), (73, 479))
    assert pager.property("currentIndex") == 1, "Horizontal swipe did not select artists"
    assert any(item.objectName() == "walkmanStatsRankTitle" and item.property("text") == "Depeche Mode"
               for item in scene_items(page))
    click(view, 152, 482)
    QTest.qWait(200)
    assert page.property("artistFilter") == "Depeche Mode"
    assert summary()["plays"] == 2 and summary()["seconds"] == 512
    click(view, 58, 768)
    assert page.property("artistFilter") == ""
    drag(view, (411, 482), (73, 479))
    assert pager.property("currentIndex") == 2, "Horizontal swipe did not select albums"
    click(view, 152, 482)
    assert page.property("albumFilter") == "Violator" and summary()["seconds"] == 512
    click(view, 26, 62)
    click(view, 422, 137)
    assert page.property("dateMode") == "custom"
    day = visible_item(screen, "walkmanStatsDayList")
    assert day is not None
    position = day.mapToScene(QPointF(day.width() / 2, day.height() / 2)).toPoint()
    drag(view, (position.x(), position.y() + 90), (position.x(), position.y() - 112))
    assert page.property("draft").toVariant()[0][2] > 1, "Vertical swipe did not move the date wheel"
    QTest.keyClick(view, Qt.Key_Escape)
    assert page.property("dateMode") == ""
    click(view, 235, 137)
    assert page.property("dateMode") == "year"
    year = visible_item(screen, "walkmanStatsYearList")
    center = year.mapToScene(QPointF(year.width() / 2, year.height() / 2))
    assert abs(center.x() - 240) < 2 and abs(center.y() - 400) < 2, center
    position = year.mapToScene(QPointF(year.width() / 2, year.height() / 2 - 55)).toPoint()
    click(view, position.x(), position.y())
    assert page.property("draft").toVariant()[0][0] == 2025
    QTest.qWait(50)
    apply = next(item for item in page.findChildren(QQuickItem)
                 if item.isVisible() and item.property("label") == "Применить")
    scene_click(view, apply)
    assert page.property("year") == 2025 and summary()["plays"] == 1
    click(view, 27, 62)
    assert visible_item(screen, "walkmanStatsPage") is None
    capture = view.contentItem().grabToImage()
    QTest.qWait(200)
    assert capture.image().pixelColor(24, 672).red() == 204
    # A real scroll must not turn into a selection or flash the opposite edge.
    (root / "history.log").write_text("".join(
        sample_row(f"Artist {i:02}", "Album", f"Song {i:02}", 300-i, "L", "2026-12-10")
        for i in range(35)))
    scene_click(view, tile)
    page = visible_item(screen, "walkmanStatsPage")
    assert page.setProperty("today", QDateTime.fromString("2026-12-11T12:00:00Z", Qt.ISODate))
    click(view, 236, 344)
    QTest.qWait(900)
    assert summary()["count"] == 35 and page.property("category") == "artists"
    results = next(x for x in scene_items(page) if x.objectName() == "walkmanStatsResults"
                   and x.parentItem().property("category") == "artists" and x.property("count") == 35)
    def edge_peak(start, end):
        samples = []
        drag(view, start, end, lambda: samples.append(tuple(
            max(x.opacity() for x in scene_items(page) if x.objectName() == name)
            for name in ("walkmanStatsUpper", "walkmanStatsLower"))))
        return tuple(max(channel) for channel in zip(*samples))
    top, bottom = edge_peak((235, 484), (235, 629))
    assert top > .45 and bottom == 0 and not page.property("artistFilter"), (top, bottom)
    top, bottom = edge_peak((235, 651), (235, 488))
    assert results.property("contentY") - results.property("originY") > 50 and not page.property("artistFilter"), (
        results.property("contentY"), results.property("originY"), results.property("contentHeight"),
        results.property("interactive"), page.property("artistFilter")
    )
    assert top == bottom == 0, (top, bottom)
    results.setProperty("contentY", results.property("contentHeight") - results.height())
    QTest.qWait(350)
    top, bottom = edge_peak((235, 651), (235, 488))
    assert bottom > .45 and top == 0 and not page.property("artistFilter"), (top, bottom)
    click(view, 187, 690)
    assert page.property("artistFilter") == "Artist 34", page.property("artistFilter")
    click(view, 300, 764)
    assert visible_item(screen, "walkmanStatsPage") is None
    if "--stress" in sys.argv:
        # A long chart must remain complete without copying the whole ranking to QML.
        history = "".join(
            sample_row(f"Artist {i % 201:03}", "Album", f"Song {i:04}", 250, "L", "2026-12-10")
            for i in range(1500)
        )
        (root / "history.log").write_text(history * 80)
        tickets = root / "covers-124"
        (tickets / "requests").mkdir(parents=True)
        for i in range(1, 21):
            (tickets / "requests" / str(i)).touch()
        (root / "covers.json").write_text(json.dumps({
            "directory": "covers-124",
            "tracks": [{"tags": [f"Artist {i:03}", "Album", f"Song {i:04}"], "id": i + 1, "picture": i + 1}
                       for i in range(20)],
        }))
        scene_click(view, tile)
        page = visible_item(screen, "walkmanStatsPage")
        # Deliver consecutive filters faster than a large history can be read.
        for mode in ("week", "month", "all", "week", "all"):
            assert page.setProperty("periodMode", mode)
            QTest.qWait(10)
        wait_until(lambda: not page.property("loading"), "Latest filter never loaded")
        assert summary() == {"plays": 120000, "seconds": 30000000, "count": 1500}, summary()
        wait_until(lambda: page.property("outstandingPictures") == 2, "Visible artwork was not queued")
        requested = page.property("waitingPictures").toVariant()
        assert {key.rsplit("/", 1)[-1] for key in requested} == {"1", "2"}, requested
        QTest.qWait(550)
        assert page.property("outstandingPictures") == 2, "An off-screen picture was queued during an active batch"
        for i in range(1, 21):
            (tickets / f"{i}.state").write_text("none")
        results = next(x for x in scene_items(page) if x.objectName() == "walkmanStatsResults"
                       and x.property("count") == 1500)
        for y in (0, 79 * 550, 79 * 1496, 79 * 30, 0):
            assert results.setProperty("contentY", min(y, results.property("contentHeight") - results.height()))
            wait_until(lambda: any(
                item.objectName() == "walkmanStatsRankTitle" and item.isVisible() and item.property("text")
                for item in scene_items(results)
            ), f"Rows missing after jumping to offset {y}")
        # With one page boundary on screen, prefetch must settle instead of
        # repeatedly evicting and fetching opposite adjacent pages.
        assert results.setProperty("contentY", 79 * 47)
        tab = results.parentItem()
        wait_until(lambda: set(tab.property("pages").toVariant()) == {"24", "48", "72", "0"},
                   "The four pages around the visible boundary did not settle")
        QTest.qWait(300)
        assert tab.property("pendingPage") == -1
        assert page.setProperty("periodMode", "month")
        click(view, 300, 764)
        assert visible_item(screen, "walkmanStatsPage") is None, "A query blocked navigation"
        scene_click(view, tile)
        page = visible_item(screen, "walkmanStatsPage")
        wait_until(lambda: not page.property("loading"), "Worker did not reopen")
        click(view, 300, 764)
        print("Qt stress: 120,000 plays, 1,500 ranked rows, rapid filter changes and page jumps passed")
    if wrapped_helper:
        service = root / "wrap-service"
        database = root / "wrap.db"
        with sqlite3.connect(database) as db:
            db.executescript("CREATE TABLE object_body(object_id,parent_id,filename,title,artist_id,album_id,media_type);"
                             "CREATE TABLE artists(id,value); CREATE TABLE albums(id,value);")
        (root / "history.log").write_text("".join(sample_row(*row) for row in rows), encoding="utf-8")
        helper = subprocess.Popen([str(wrapped_helper), str(database), str(root / "history.log"), str(service), "--wrapped"])
        try:
            wait_until(lambda: (service / "actions/prepare").exists(), "Wrapped helper did not start")
            scene_click(view, tile)
            page = visible_item(screen, "walkmanStatsPage")
            page.setProperty("coverRequest", QUrl.fromLocalFile(str(service / "request")))
            page.setProperty("wrappedYear", 2026)
            def open_recap():
                scene_click(view, next(x for x in scene_items(page) if x.property("label") == "Итоги года"))
                assert page.property("dateMode") == "wrapYear"
                scene_click(view, next(x for x in scene_items(page) if x.isVisible() and x.property("label") == "Применить"))
                w = visible_item(page, "walkmanWrapped")
                wait_until(lambda: not w.property("phase"), "Annual recap timed out", 10000)
                return w
            wrap = open_recap()
            report = wrap.property("summary").toVariant()
            assert report["Year"] == 2026 and report["Plays"] == 3 and report["Seconds"] == 764, report
            assert report["Track"]["Title"] == "Enjoy the Silence" and report["Songs"] == 2, report
            if "--capture-wrapped" in sys.argv:
                grab = page.grabToImage()
                QTest.qWait(250)
                assert grab.image().save(sys.argv[sys.argv.index("--capture-wrapped") + 1])
            scene_click(view, visible_item(wrap, "walkmanExportWrapped"))
            wait_until(lambda: "Пропущено: 2" in wrap.property("status"), "Export did not consume the current year")
            click(view, 27, 62)
            (root / "history.log").write_text(sample_row("A", "B", "New", 180, "L", "2026-01-01"))
            wrap = open_recap()
            assert wrap.property("summary").toVariant()["Track"]["Title"] == "New", "A stale annual reply was displayed"
            click(view, 300, 764)
            assert visible_item(screen, "walkmanStatsPage") is None
        finally:
            helper.terminate()
            helper.wait(timeout=3)
        print("Wrapped: native year picker, real inotify service, annual totals, export response and cache invalidation passed")
    scene_click(view, tile)
    click(view, 235, 137)
    click(view, 300, 764)
    assert visible_item(screen, "walkmanStatsPage") is None, "Library should exit even from year picker"
    scene_click(view, tile)
    click(view, 185, 764)
    assert visible_item(screen, "walkmanStatsPage") is None and screen.property("plays") == 1
    print("Qt: native navigation, modal stacking, long and short lists, both edge flashes, separator, centered year passed")
    print("Qt: built-in library tap, statistics tile, top chrome geometry, cover lookup, category swipe, date wheel, year and L duration passed")
