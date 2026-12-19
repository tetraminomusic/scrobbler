import QtQuick 2.3
import "qrc:/parts"
import "." as Addons

Item {
    id: overlay
    objectName: "walkmanClockOverlay"
    property var iconRow
    property real labelX: width / 2
    property bool fits: false
    property bool timerFits: true
    readonly property bool shown: Addons.Extras.clockEnabled || Addons.Extras.sleepActive
    readonly property real clockWidth: Addons.Extras.clockEnabled ? Math.max(60, Math.ceil(clockText.implicitWidth)) : 0
    readonly property real timerWidth: Addons.Extras.sleepActive ? 20 + (clockWidth > 0 ? 4 : 0) : 0
    readonly property real labelWidth: clockWidth + (timerFits ? timerWidth : 0)
    onClockWidthChanged: refresh()
    onTimerWidthChanged: refresh()
    function refresh() { if (visible && shown && !layoutDelay.running) layoutDelay.start(); }
    function findGap(occupied, needed) {
        var ideal = Addons.Extras.clockCentered ? (width-needed)/2 : width - 102 - needed;
        var best = -1, distance = Infinity, start = 0;
        for (var j = 0; j <= occupied.length; j++) {
            var end = j === occupied.length ? width : Math.min(width, occupied[j].x);
            if (end-start >= needed) {
                var pos = Math.max(start, Math.min(end-needed, ideal));
                if (Math.abs(pos-ideal) < distance) {
                    best = pos;
                    distance = Math.abs(pos-ideal);
                }
            }
            if (j < occupied.length)
                start = Math.max(start, occupied[j].x + occupied[j].width);
        }
        return best;
    }
    function place() {
        if (!shown || !iconRow) { fits = false; return; }
        var occupied = [];
        var slots = iconRow.children;
        for (var i = 0; i < slots.length; i++) {
            var slot = slots[i];
            if (!slot.item || !slot.qmlNum || (slot.qmlNum === 1 && !slot.item.currentImage)) continue;
            var bounds = slot.item.childrenRect;
            var drawn = slot.qmlNum <= 2 && bounds.width > 0 ? Math.min(slot.width, Math.max(0, bounds.x + bounds.width)) : slot.width;
            if (drawn > 0) occupied.push({x: slot.x, width: drawn});
        }
        occupied.sort(function(a,b) { return a.x-b.x; });
        var best = findGap(occupied, clockWidth + timerWidth + 8);
        timerFits = true;
        // Prefer the clock when both indicators cannot fit without touching stock icons.
        if (best < 0 && clockWidth > 0 && timerWidth > 0) {
            timerFits = false;
            best = findGap(occupied, clockWidth + 8);
        }
        fits = best >= 0;
        if (fits) labelX = best + 4;
    }
    onIconRowChanged: refresh()
    onShownChanged: refresh()
    onWidthChanged: refresh()
    onVisibleChanged: if (visible) refresh(); else layoutDelay.stop()
    Connections {
        target: Addons.Extras
        onClockModeChanged: overlay.refresh()
    }
    Connections {
        target: overlay.iconRow
        onChildrenChanged: overlay.refresh()
        onWidthChanged: overlay.refresh()
    }
    Timer { id: layoutDelay; interval: 0; onTriggered: overlay.place() }
    Row {
        id: label
        visible: overlay.shown && overlay.fits
        x: overlay.labelX
        width: overlay.labelWidth
        anchors.verticalCenter: parent.verticalCenter
        spacing: 4
        TimerGlyph { width: 20; height: 20; visible: Addons.Extras.sleepActive && overlay.timerFits; anchors.verticalCenter: parent.verticalCenter }
        SCmnMonospaceLabel {
            id: clockText
            objectName: "walkmanClockText"
            visible: Addons.Extras.clockEnabled
            anchors.verticalCenter: parent.verticalCenter
            width: overlay.clockWidth
            horizontalAlignment: Text.AlignHCenter
            verticalAlignment: Text.AlignVCenter
            font.pixelSize: viewstyle.textsize.SS
            text: Addons.Extras.clockText
        }
    }
    Component.onCompleted: {
        Addons.Extras.clockViews++;
        Addons.Extras.updateClock();
        refresh();
    }
    Component.onDestruction: Addons.Extras.clockViews = Math.max(0, Addons.Extras.clockViews - 1)
}
