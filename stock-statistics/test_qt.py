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
from build_package import DATA_FILES

SOURCE = Path(__file__).resolve().parent
AUDIT = Path(sys.argv[1])


class Controller(QObject):
    available = pyqtSignal()
    unavailable = pyqtSignal()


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

class StatusModel(LibraryModel):
    roles = ["QmlIntRole","ParamIntFrameSize","ParamAnimationImageRole","ParamQvariantRole"]

    def __init__(self):
        QAbstractListModel.__init__(self)
        self.items = [dict(zip(self.roles, row)) for row in [
            (1,148,"play",[]), (2,100,"",[0,83,False]), (1,126,"",[]),
            (1,60,"bluetooth",[]), (5,46,"",[0,80,False,False])
        ]]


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
    for name in (*DATA_FILES, "StatsWrapped.qml"):
        shutil.copyfile(SOURCE / name, root / name)
    original = (root / "Extras.qml").read_text(encoding="utf-8")
    (root / "Extras.qml").write_text(original.replace("file:///tmp/walkman-stats-v20/clock/", module + "clock/")
        .replace("file:///contents/.walkman-clock-mode", module + "clock/preference")
        .replace("file:///contents/cassette-skins/", module + "cassette-skins/")
        .replace("file:///proc/uptime", module + "uptime")
        .replace("function currentTime() { return new Date(); }",
                 "property real testTime: -1\n    function currentTime() { return testTime < 0 ? new Date() : new Date(testTime); }"),
        encoding="utf-8")
    (root / "clock").mkdir()
    (root / "clock/current").write_text("off-center")
    (root / "clock/preference").write_text("off-center")
    (root / "uptime").write_text("120.00 30.00")
    skin = root / "cassette-skins/custom-1"
    skin.mkdir(parents=True)
    tape_image = QImage(800, 480, QImage.Format_RGB32)
    tape_image.fill(0x224466)
    assert tape_image.save(str(skin / "tape.jpg"))
    reel_atlas = QImage(40, 20, QImage.Format_RGB32)
    reel_atlas.fill(0x336699)
    for x in range(20,40):
        for y in range(20):
            reel_atlas.setPixel(x,y,0xff884400)
    assert reel_atlas.save(str(skin / "reels.jpg"))
    (skin / "skin.json").write_text(json.dumps({
        "version": 1, "frameCount": 2, "columns": 2, "frameWidth": 20, "frameHeight": 20,
        "reelX": 134, "reelY": 160, "reelWidth": 300, "reelHeight": 150, "delayMS": 60,
        "titleWidth": 600, "textColor": "#ffffff", "durationFormat": "%1$02d:%2$02d",
        "artist": {"x":83,"y":82,"format":"$ARTIST"}, "title":{"x":83,"y":117,"format":"$TITLE"},
        "album":{"x":-1,"y":-1,"format":"$ALBUM"},
    }))
    (root / "clock/center").touch()
    (root / "clock/off-center").touch()
    (root / "clock/right").touch()
    controls = chunks["controls"][2].decode()
    for resource in ('"qrc:/parts"', '"qrc:/components"'):
        controls = controls.replace("import " + resource, 'import "."')
    (root / "BasicPlayerControls.qml").write_text(controls.replace("file://" + RUNTIME + "/", module), encoding="utf-8")
    cassette_player = chunks["cassette"][2].decode()
    for resource in ('"qrc:/"', '"qrc:/components"'):
        cassette_player = cassette_player.replace("import " + resource, 'import "."')
    (root / "MusicPlayerDefault.qml").write_text(cassette_player.replace("file://" + RUNTIME + "/", module), encoding="utf-8")
    date_settings = chunks["date"][2].decode()
    date_settings = "\n".join(line for line in date_settings.splitlines()
                               if not line.startswith("import QtQuick.Controls"))
    for resource in ('"qrc:/parts"', '"qrc:/components"'):
        date_settings = date_settings.replace("import " + resource, 'import "."')
    (root / "DateSettingTop.qml").write_text(date_settings.replace("file://" + RUNTIME + "/", module), encoding="utf-8")
    clock_settings = (root / "ClockSettings.qml").read_text(encoding="utf-8")
    (root / "ClockSettings.qml").write_text(clock_settings.replace('import "qrc:/components"', 'import "."'), encoding="utf-8")
    status_qml = chunks["status"][2].decode().replace('import "qrc:/parts"', 'import "."')
    (root / "StatusBar.qml").write_text(status_qml.replace("file://" + RUNTIME + "/", module), encoding="utf-8")
    native = AUDIT / "qrc-groups/5e0346"
    stock_status = (native / "components/StatusBar.qml").read_text(encoding="utf-8")
    (root / "StockStatusBar.qml").write_text(stock_status.replace('import "qrc:/parts"', 'import "."'), encoding="utf-8")
    native_label = (native / "parts/SCmnMonospaceLabel.qml").read_text(encoding="utf-8")
    (root / "SCmnMonospaceLabel.qml").write_text(native_label.replace('import "qrc:/parts"', 'import "."'), encoding="utf-8")
    overlay = (root / "ClockOverlay.qml").read_text(encoding="utf-8")
    (root / "ClockOverlay.qml").write_text(overlay.replace('import "qrc:/parts"', 'import "."'), encoding="utf-8")
    (root / "icon").mkdir()
    for name, body in {
        "StatusIcon": '''Item { property var animationImage; property string currentImage: animationImage || ""
            Rectangle { width: parent.currentImage ? 24 : 0; height: 24; color: "#cccccc" } }''',
        "VolumeIcon": '''Item { property var animationImage; property var param
            Rectangle { width: 58; height: 24; color: "#cccccc" } }''',
        "BatteryRemainingImageIcon": '''Item { property var animationImage; property var param
            Rectangle { width: 46; height: 24; color: "#cccccc" } }''',
    }.items():
        (root / "icon" / (name+".qml")).write_text("import QtQuick 2.3\n"+body, encoding="utf-8")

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
           .replace("file:///tmp/walkman-stats-v20/index.json", module + "covers.json")
           .replace("file:///tmp/walkman-stats-v20/request", module + "request"), encoding="utf-8")

    stubs = {
        "ScreenBase": 'Item { clip: true }',
        "CoverArt": 'Item { property string loading_image_path; property var contents_id; property var update_db_counter }',
        "SwipeSelectorViewJudge": 'Item {}',
        "PlayerMetaDataArea": '''Item {
            property var playTitle; property var artistName; property var albumName
            property var totalPlaybackTime; property var currentlyPlayingTime; property var modeHiRes; property var lyrics_status
            property var totalPlayTrackNum; property var currentryPlayTrackNum; property var swipeSelector; property bool isTitleMarquee
            signal pressed(); signal released(int time); signal playEnded(); function resetScrubBarValue() {}
        }''',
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
        "SCmnMarquee": '''Item {
            property int pixelSize; property color fontColor; property int fontWeight
            property bool isUseMarquee; property string left_mask_image_path; property string right_mask_image_path
            function setMainText(text) {}
        }''',
        "SwipeDetectionButton": '''Item {
            property bool enable; property bool isEnablePressAndHold
            property Component loadComponent; property Component pressedComponent; property Component disableComponent
            signal clicked(); signal pressAndHold(); signal released()
        }''',
        "ShuffleButton": 'Item { property bool enable; property bool is_shuffle; signal clicked() }',
        "RepeatButton": 'Item { property bool enable; property int repeat_mode; signal clicked() }',
        "SettingItemCheckbox": '''Item {
            width:480; height:84; property string title; property string description
            property bool checked; property bool useFixedFontSet; signal clicked()
            MouseArea { anchors.fill: parent; onClicked: parent.clicked() }
        }''',
        "SettingItemNormal": '''Item {
            width:480; height:84; property string title; property string description
            property bool useFixedFontSet; signal clicked()
            MouseArea { anchors.fill: parent; onClicked: parent.clicked() }
        }''',
        "ScreenTitleArea": 'Item { width:480; height:68; property string titleText; property bool visibleMusicLibraryTopicon; property int fontWeight }',
        "DisclaimerGuide": 'Item { property string guideText }',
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
import "." as Addons
Rectangle {
    id: screen
    color: "#000000"
    width: 480; height: 800
    property int selected: -1
    property bool modal: false
    property int plays: 0
    property int pauses: 0
    property bool playing: true
    property bool timerRunning: Addons.Extras.sleepActive
    property int timerMinutes: Addons.Extras.remaining
    property string clockMode: Addons.Extras.clockMode
    property string confirmedMode: Addons.Extras.confirmedMode
    property string clockLabel: Addons.Extras.clockText
    property int clockViews: Addons.Extras.clockViews
    property int dateViews: Addons.Extras.dateViews
    property int timerViews: Addons.Extras.timerViews
    property bool clockScheduled: Addons.Extras.minute.running
    property bool sleepScheduled: Addons.Extras.sleep.running
    property real uptimeDeadline: Addons.Extras.uptimeDeadline
    property bool progressScheduled: Addons.Extras.sleepProgress.running
    function setSystemTime(ms) { Addons.Extras.testTime = ms }
    function syncClock() { Addons.Extras.updateClock() }
    function checkSleep() { Addons.Extras.checkSleep(true) }
    property bool testDateSettings: false
    property bool cachedHeaderVisible: false
    property bool testCassetteVisible: false
    function setTape(mode) { Addons.Extras.tapeMode = mode }
    function chooseClock(enabled, centered) { Addons.Extras.setClock(enabled, centered) }
    function expireTimer() { Addons.Extras.expire() }
    function expireSoon() { Addons.Extras.sleep.interval = 40; Addons.Extras.sleep.restart() }
    function startTestTimer() { Addons.Extras.startSleep(1) }
    function cancelTestTimer() { Addons.Extras.cancelSleep() }
    Loader {
        active: screen.testDateSettings
        x: 0; y: 28; width: 480; height: 700; z: 50
        source: "DateSettingTop.qml"
    }
    BasicPlayerControls {
        visible: true
        properties: ({objectName:"testBasicPlayerControls",dispMode:9,playState:screen.playing,
                      playerButtonEnabled:true,playTitle:"",shuffleState:false,shuffleVisible:false,repeatModeState:0,repeatModeVisible:false})
        onPlayButtonClicked: { screen.pauses++; screen.playing = false }
    }
    BasicPlayerControls {
        visible: false
        properties: ({objectName:"staleControls",dispMode:9,playState:true,playerButtonEnabled:true,playTitle:"",shuffleState:false,shuffleVisible:false,repeatModeState:0,repeatModeVisible:false})
        onPlayButtonClicked: { screen.pauses++; screen.playing = !screen.playing }
    }
    QtObject {
        id: screenController
        property string screenID: "sid_0901_library"
        signal updateScreen()
    }
    StatusBar {
        objectName: "systemChrome"
        stateIconList: stockStatus
        isEnableStatusBarMouseArea: false
    }
    StockStatusBar {
        objectName: "referenceChrome"
        y: -30
        stateIconList: stockStatus
        isEnableStatusBarMouseArea: false
    }
    StatusBar {
        objectName: "cachedChrome"
        y: -30
        visible: screen.cachedHeaderVisible
        stateIconList: stockStatus
        isEnableStatusBarMouseArea: false
    }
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
    Loader {
        x: 0; y: 28; width: 480; height: 542; z: 40
        active: screen.testCassetteVisible
        sourceComponent: MusicPlayerDefault {
            is_activated: true
            meta_data: ({play_title:"Example Song",artist_name:"Example Artist",album_name:"Example Album",is_high_resolution:false,lyrics_status:0})
            total_playback_time: 200
            currently_playing_time: 60
        }
    }
}""", encoding="utf-8")
    view = QQuickView()
    controller = Controller()
    library = LibraryModel()
    status = StatusModel()
    provider = CoverProvider()
    view.engine().rootContext().setContextProperty("controller", controller)
    view.engine().rootContext().setContextProperty("stockLibrary", library)
    view.engine().rootContext().setContextProperty("stockStatus", status)
    view.engine().rootContext().setContextProperty("viewstyle", {
        "bgcolor": {"D1": "#000000"}, "textcolor": {"L1": "#ffffff", "L3": "#666666"}, "textsize": {"M": 25,"L": 28,"SS": 20,"SSS": 18},
        "empty_string": ""
    })
    view.engine().addImageProvider("coverart", provider)
    view.setSource(QUrl.fromLocalFile(str(harness)))
    assert view.status() == QQuickView.Ready, [error.toString() for error in view.errors()]
    view.show()
    controller.available.emit()
    QTest.qWait(180)
    screen = view.rootObject()
    wait_until(lambda: screen.property("clockMode") == "off-center", "Saved clock preference did not restore on startup")
    wait_until(lambda: visible_item(screen, "walkmanClockOverlay") is None and not screen.property("clockScheduled"),
               "Disabled clock still owns a timer or overlay")
    (root / "clock/current").write_text("right")
    screen.chooseClock(True, False)
    wait_until(lambda: screen.property("confirmedMode") == "right" and visible_item(screen, "walkmanClockOverlay"),
               "Clock did not start after restoring preference")
    clock_view = visible_item(screen, "walkmanClockOverlay")
    assert clock_view.property("shown")
    wait_until(lambda: clock_view.property("labelX") > 280, "Right-hand clock not laid out")
    right_pos = clock_view.property("labelX")
    clock_text = visible_item(screen, "walkmanClockText")
    assert clock_text and len(clock_text.property("text")) == 5
    assert clock_text.property("text")[2] == ":"
    assert screen.property("clockViews") == 1, "Hidden cached header started its clock overlay"
    screen.setProperty("cachedHeaderVisible", True)
    wait_until(lambda: screen.property("clockViews") == 2, "Visible cached header missed its clock overlay")
    screen.setProperty("cachedHeaderVisible", False)
    wait_until(lambda: screen.property("clockViews") == 1, "Hidden cached header retained its clock overlay")
    # A clock change on a stationary screen must be visible without navigating.
    fake = QDateTime.fromString("2026-12-19T13:42:00", Qt.ISODate).toMSecsSinceEpoch()
    screen.setSystemTime(fake)
    wait_until(lambda: screen.property("clockLabel") == "13:42", "Stationary status clock did not refresh", 6500)
    screen.setSystemTime(fake + 60000)
    wait_until(lambda: screen.property("clockLabel") == "13:43", "Shared clock stopped after one update", 6500)
    screen.setSystemTime(-1)
    screen.syncClock()
    assert right_pos + clock_view.property("labelWidth") <= 374
    system_chrome = screen.findChild(QQuickItem, "systemChrome")
    reference_chrome = screen.findChild(QQuickItem, "referenceChrome")

    def slots(chrome):
        return [x for x in scene_items(chrome) if x.property("qmlNum") is not None]

    def drawn_width(slot):
        icon = slot.property("item")
        role = slot.property("qmlNum")
        if not icon or not role or (role == 1 and not icon.property("currentImage")):
            return 0
        bounds = icon.property("childrenRect")
        return min(slot.width(), max(0, bounds.right())) if role <= 2 and bounds.width() > 0 else slot.width()

    def check_native_geometry():
        def geometry(chrome):
            return [(s.property("qmlNum"), s.mapToScene(QPointF()).x(), s.width(), s.scale()) for s in slots(chrome)]
        assert geometry(system_chrome) == geometry(reference_chrome), "Modified header moved or resized stock indicators"

    status_slots = slots(system_chrome)
    for x in (148,374,434):
        slot = next(s for s in status_slots if s.property("x") == x)
        assert slot.mapToScene(QPointF()).x() == x and slot.scale() == 1
    assert sorted(drawn_width(s) for s in status_slots) == [0,24,24,46,58]
    check_native_geometry()
    assert clock_text.property("font").family() == "SST_Fixed"
    assert clock_text.property("font").pixelSize() == 20
    original_slots = status.items
    status.beginResetModel()
    status.items = [dict(zip(status.roles, (1,60,"icon",[]))) for _ in range(8)]
    status.endResetModel()
    wait_until(lambda: len(slots(system_chrome)) == 8,
               "Dense status model did not load")
    QTest.qWait(120)
    check_native_geometry()
    assert not clock_view.property("fits"), "No room for clock in fully occupied header"
    assert visible_item(screen, "walkmanClockText") is None
    # Free a middle slot and verify the clock returns at full size without moving any native icon.
    status.items[4]["ParamAnimationImageRole"] = ""
    status.items[4]["ParamIntFrameSize"] = 48
    status.items[5]["ParamIntFrameSize"] = 72
    status.dataChanged.emit(status.index(4, 0), status.index(5, 0), [Qt.UserRole + 1, Qt.UserRole + 2])
    wait_until(lambda: clock_view.property("fits"), "Clock did not return after an indicator disappeared")
    check_native_geometry()
    clock_left = clock_view.property("labelX")
    clock_right = clock_left + clock_view.property("labelWidth")
    assert all(s.x()+drawn_width(s) <= clock_left or s.x() >= clock_right or not drawn_width(s)
               for s in slots(system_chrome)), "Clock overlaps a crowded status slot"
    screen.startTestTimer()
    QTest.qWait(120)
    assert clock_view.property("fits") and not clock_view.property("timerFits")
    check_native_geometry()
    screen.cancelTestTimer()
    status.beginResetModel()
    status.items = original_slots
    status.endResetModel()
    QTest.qWait(120)
    check_native_geometry()
    right_pos = clock_view.property("labelX")
    (root / "clock/current").write_text("center")
    screen.chooseClock(True, True)
    wait_until(lambda: screen.property("clockMode") == "center", "Clock did not move to center")
    wait_until(lambda: clock_view.property("labelX") < right_pos, "Clock did not move to center")
    assert abs(clock_view.property("labelX") + clock_view.property("labelWidth")/2 - 240) < 4
    check_native_geometry()
    (root / "clock/current").write_text("off-center")
    screen.chooseClock(False, True)
    wait_until(lambda: visible_item(screen, "walkmanClockOverlay") is None and screen.property("clockViews") == 0,
               "Clock could not be unloaded")
    assert not screen.property("clockScheduled")
    (root / "clock/current").write_text("right")
    screen.chooseClock(True, False)
    wait_until(lambda: screen.property("confirmedMode") == "right" and visible_item(screen, "walkmanClockOverlay"),
               "Clock could not be re-enabled")
    clock_view = visible_item(screen, "walkmanClockOverlay")
    screen.setProperty("testDateSettings", True)
    QTest.qWait(120)
    position_setting = next(x for x in scene_items(screen) if x.isVisible() and x.property("title") == "Положение часов")
    stock_rows = [next(x for x in scene_items(screen) if x.isVisible() and str(x.property("title")).startswith(code))
                  for code in ("010006","010007","010062")]
    toggle_setting = next(x for x in scene_items(screen) if x.isVisible() and x.property("title") == "Часы в строке состояния")
    settings_rows = stock_rows + [toggle_setting, position_setting]
    for before, after in zip(settings_rows, settings_rows[1:]):
        assert before.mapToScene(QPointF(0,before.height())).y() <= after.mapToScene(QPointF()).y()+1, "Overlapping clock settings"
    (root / "clock/current").write_text("center")
    scene_click(view, position_setting)
    wait_until(lambda: screen.property("clockMode") == "center", "Native date settings did not move the clock")
    (root / "clock/current").write_text("off-center")
    scene_click(view, toggle_setting)
    wait_until(lambda: visible_item(screen, "walkmanClockOverlay") is None, "Native date settings did not hide the clock")
    screen.setProperty("testDateSettings", False)
    (root / "clock/current").write_text("right")
    screen.chooseClock(True, False)
    wait_until(lambda: screen.property("clockMode") == "right", "Clock failed to restore position")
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
    assert screen.property("dateViews") == 1
    # The open day/week filters must pick up a new system day as well.
    day = QDateTime.fromString("2026-12-11T12:00:00Z", Qt.ISODate).toMSecsSinceEpoch()
    screen.setSystemTime(day)
    screen.syncClock()
    expected_week = QDateTime.fromString("2026-12-07T00:00:00Z", Qt.ISODate).toSecsSinceEpoch()
    wait_until(lambda: page.property("selectedRange").toVariant()[0] == expected_week, "Open statistics kept an old calendar date")
    assert page.setProperty("today", QDateTime.fromString("2026-12-11T12:00:00Z", Qt.ISODate))
    wait_until(lambda: not page.property("loading") and page.property("summary").toVariant()["plays"] == 3,
               "Statistics worker did not load the new day's history")
    wait_until(lambda: any(x.objectName() == "walkmanStatsRankTitle" and x.property("text") == "Enjoy the Silence"
                           for x in scene_items(page)), "Ranked rows not ready")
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
    click(view, 60, 137)
    assert page.property("periodMode") == "day" and summary()["plays"] == 1
    click(view, 150, 137)
    assert page.property("periodMode") == "week" and summary()["plays"] == 3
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
    assert page.property("draft").toVariant()[0][2] > 1, (position, page.property("draft").toVariant())
    QTest.keyClick(view, Qt.Key_Escape)
    assert page.property("dateMode") == ""
    click(view, 422, 137)
    all_time = next(item for item in scene_items(page) if item.property("label") == "Всё время")
    scene_click(view, all_time)
    assert page.property("draft").toVariant() == [[2025, 12, 9], [2026, 12, 11]]
    assert summary()["plays"] == 3, "The preset must wait for Apply"
    apply = next(item for item in scene_items(page) if item.isVisible() and item.property("label") == "Применить")
    all_right = all_time.mapToScene(QPointF(all_time.width(), 0))
    apply_left = apply.mapToScene(QPointF(0, 0))
    assert abs(all_right.y() - apply_left.y()) < 1 and abs(apply_left.x() - all_right.x() - 8) < 1
    scene_click(view, apply)
    assert summary()["plays"] == 4 and page.property("periodMode") == "all"
    click(view, 330, 137)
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
    click(view, 330, 137)
    click(view, 300, 764)
    assert visible_item(screen, "walkmanStatsPage") is None, "Library should exit even from year picker"
    screen.setSystemTime(-1)
    screen.syncClock()
    # The second extra tile may wrap onto the next library page.
    timer_tile = visible_item(screen, "walkmanTimerTile")
    assert timer_tile is not None
    if timer_tile.mapToScene(QPointF()).x() >= 480:
        drag(view, (411, 275), (73, 275))
    scene_click(view, timer_tile)
    timer_page = visible_item(screen, "walkmanTimerPage")
    assert timer_page is not None and timer_page.height() == 700
    hour_list = visible_item(timer_page, "sleepHoursList")
    minute_list = visible_item(timer_page, "sleepMinutesList")
    assert hour_list and minute_list
    assert screen.property("timerViews") == 1 and screen.property("dateViews") == 0
    for wheel, button in ((hour_list, visible_item(timer_page, "walkmanTimerCancel")),
                          (minute_list, visible_item(timer_page, "walkmanTimerStart"))):
        assert wheel.width() == button.width()
        assert abs(wheel.mapToScene(QPointF()).x() - button.mapToScene(QPointF()).x()) < 1
    preset = next(x for x in scene_items(timer_page) if x.property("label") == "90 мин")
    scene_click(view, preset)
    assert timer_page.property("duration") == 90
    assert hour_list.property("currentIndex") == 1 and minute_list.property("currentIndex") == 30
    timer_page.setProperty("hours", 0)
    timer_page.setProperty("minutes", 0)
    start = visible_item(timer_page, "walkmanTimerStart")
    assert not start.isEnabled()
    scene_click(view, start)
    assert not screen.property("timerRunning")
    timer_page.setProperty("hours", 1)
    timer_page.setProperty("minutes", 16)
    QTest.qWait(120)
    # Tap the next visible row in the minute wheel.
    next_minute = minute_list.mapToScene(QPointF(minute_list.width()/2, minute_list.height()*5/6)).toPoint()
    click(view, next_minute.x(), next_minute.y())
    assert timer_page.property("duration") == 77
    assert visible_item(timer_page, "walkmanTimerReadout").property("text") == "01:17"
    scene_click(view, start)
    assert screen.property("timerRunning") and screen.property("timerMinutes") == 77
    active_start = visible_item(timer_page, "walkmanTimerStart")
    assert active_start.property("label") == "Перезапустить" and active_start.property("selectedColor").name() == "#315f40"
    assert visible_item(timer_page, "walkmanTimerReadout").property("text") == "01:17"
    scene_click(view, preset)
    assert timer_page.property("duration") == 90 and screen.property("timerMinutes") == 77
    assert screen.property("pauses") == 0
    scene_click(view, active_start)
    assert screen.property("timerRunning") and screen.property("timerMinutes") == 90
    assert screen.property("pauses") == 0
    click(view, 300, 764)
    assert visible_item(screen, "walkmanTimerPage") is None and screen.property("timerRunning")
    (root / "clock/current").write_text("off-right")
    screen.chooseClock(False, False)
    wait_until(lambda: screen.property("confirmedMode") == "off-right", "Could not turn off clock for idle timer test")
    assert screen.property("timerViews") == 0 and not screen.property("clockScheduled") and screen.property("sleepScheduled")
    screen.expireSoon()
    wait_until(lambda: not screen.property("timerRunning"), "Timer did not expire after closing its screen")
    assert screen.property("pauses") == 1
    screen.expireTimer()
    assert screen.property("pauses") == 1
    screen.startTestTimer()
    screen.expireSoon()
    wait_until(lambda: not screen.property("timerRunning"), "Paused-track timer did not expire")
    assert screen.property("pauses") == 1, "Timer resumed a paused track"
    screen.startTestTimer()
    screen.cancelTestTimer()
    screen.expireTimer()
    assert screen.property("pauses") == 1 and not screen.property("timerRunning")
    # Moving wall time forwards or backwards must never end the sleep timer.
    # Only elapsed uptime (or the one-shot Qt timer) may expire it.
    screen.setProperty("playing", True)
    screen.startTestTimer()
    wait_until(lambda: screen.property("uptimeDeadline") > 0, "Monotonic sleep deadline not initialized")
    screen.setSystemTime(QDateTime.currentMSecsSinceEpoch() + 3600000)
    screen.syncClock()
    assert screen.property("timerRunning") and screen.property("pauses") == 1
    screen.setSystemTime(QDateTime.currentMSecsSinceEpoch() - 3600000)
    screen.syncClock()
    assert screen.property("timerRunning") and screen.property("pauses") == 1
    (root / "uptime").write_text("185.00 40.00")
    screen.checkSleep()
    wait_until(lambda: not screen.property("timerRunning"), "Expired elapsed-time deadline was not honored")
    assert screen.property("pauses") == 2 and not screen.property("progressScheduled")
    screen.syncClock()
    assert screen.property("pauses") == 2
    screen.setSystemTime(-1)
    (root / "clock/current").write_text("right")
    screen.chooseClock(True, False)
    if tile.mapToScene(QPointF()).x() < 0:
        drag(view, (73, 275), (411, 275))
    print("Timer: library tile, custom hours/minutes, expiry with closed page, one-shot pause passed")
    scene_click(view, tile)
    click(view, 185, 764)
    assert visible_item(screen, "walkmanStatsPage") is None and screen.property("plays") == 1
    screen.setProperty("playing", True)
    screen.setProperty("testCassetteVisible", True)
    QTest.qWait(120)
    assert visible_item(screen, "walkmanCassetteScreen") is None, "Cassette loaded when disabled"
    screen.setTape("tape-silver")
    cassette = visible_item(screen, "walkmanCassetteScreen")
    assert cassette is not None and not cassette.property("revealed")
    wait_until(lambda: cassette.property("revealed"), "Cassette idle switch failed", 7500)
    stage = next(item for item in scene_items(screen) if item.objectName() == "walkmanCassetteStage" and item.isVisible())
    assert stage.rotation() == 90 and stage.scale() == 1, "Cassette is not rotated at native size"
    first, last = stage.mapToScene(QPointF()), stage.mapToScene(QPointF(800, 480))
    assert abs(first.x()-480) < 1 and abs(first.y()) < 1 and abs(last.x()) < 1 and abs(last.y()-800) < 1
    reels = [item for item in scene_items(stage) if item.objectName() == "walkmanCassetteReel" and item.isVisible()]
    assert len(reels) == 2
    assert abs(reels[0].mapToScene(QPointF()).y()-reels[1].mapToScene(QPointF()).y()) > 200
    reel = reels[0]
    assert reel is not None
    angle = reel.rotation()
    QTest.qWait(260)
    assert reel.rotation() != angle, "Reel does not animate"
    if "--capture-cassette" in sys.argv:
        capture = view.contentItem().grabToImage()
        QTest.qWait(250)
        assert capture.image().save(sys.argv[sys.argv.index("--capture-cassette") + 1])
    screen.setProperty("playing", False)
    QTest.qWait(100)
    angle = reel.rotation()
    QTest.qWait(260)
    assert reel.rotation() == angle, "Reel animation continued while paused"
    screen.setTape("tape-charcoal")
    assert cassette.property("style") == "tape-charcoal"
    screen.setTape("tape-custom-1")
    loader = next(item for item in scene_items(stage) if item.objectName() == "walkmanWampyTapeLoader")
    wait_until(lambda: loader.property("ready"), "Wampy atlas did not load")
    imported = loader.property("item")
    assert imported.property("ready")
    screen.setProperty("playing", True)
    before = imported.property("frameIndex")
    wait_until(lambda: before != imported.property("frameIndex"), "Imported atlas stopped animating")
    screen.setProperty("playing", False)
    QTest.qWait(90)
    before = imported.property("frameIndex")
    QTest.qWait(200)
    assert imported.property("frameIndex") == before
    screen.setTape("tape-custom-2")
    wait_until(lambda: not loader.property("ready"), "Missing skin did not fall back")
    click(view, 240, 260)
    assert not cassette.property("revealed"), "Cassette tap did not return to normal playback"
    screen.setTape("tape-silver")
    screen.setProperty("playing", True)
    wait_until(lambda: cassette.property("revealed"), "Cassette did not return after resuming playback", 7500)
    screen.setTape("tape-off")
    wait_until(lambda: visible_item(screen, "walkmanCassetteScreen") is None, "Cassette retained after disabling")
    wait_until(lambda: not any(item.objectName() == "walkmanCassetteOverlay" for item in scene_items(screen)),
               "Full-screen cassette overlay survived unloading")
    print("Cassette: native 90-degree rotation, full-screen overlay, imported atlas, fallback, paused animation and return passed")
    print("Qt: native navigation, modal stacking, long and short lists, both edge flashes, separator, centered year passed")
    print("Qt: built-in library tap, statistics tile, top chrome geometry, cover lookup, category swipe, date wheel, year and L duration passed")
