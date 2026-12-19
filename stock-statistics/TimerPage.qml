import QtQuick 2.3
import "." as Addons

Rectangle {
    id: view
    objectName: "walkmanTimerPage"
    color: "#000000"
    focus: true
    signal backRequested()
    property int hours: Math.floor(Addons.Extras.sleepMinutes / 60)
    property int minutes: Addons.Extras.sleepMinutes % 60
    readonly property int duration: hours * 60 + minutes
    readonly property bool running: Addons.Extras.sleepActive
    readonly property bool selecting: hourWheel.moving || minuteWheel.moving

    function setDuration(value) {
        hours = Math.floor(value / 60);
        minutes = value % 60;
    }
    function pad(value) { return ("0" + value).slice(-2); }
    function formatDuration(value) { return pad(Math.floor(value / 60)) + ":" + pad(value % 60); }
    function stopTime() {
        var date = new Date(Addons.Extras.deadline);
        return pad(date.getHours()) + ":" + pad(date.getMinutes());
    }
    function start() {
        if (duration > 0 && !selecting) Addons.Extras.startSleep(duration);
    }
    Component.onCompleted: {
        Addons.Extras.timerViews++;
        Addons.Extras.updateClock();
    }
    Component.onDestruction: Addons.Extras.timerViews = Math.max(0, Addons.Extras.timerViews - 1)

    Keys.onEscapePressed: backRequested()
    Keys.onBackPressed: backRequested()
    MouseArea { anchors.fill: parent }
    MouseArea { y: view.height; width: view.width / 4; height: 72; onClicked: view.backRequested() }
    MouseArea { x: view.width / 2; y: view.height; width: view.width / 4; height: 72; onClicked: view.backRequested() }
    Rectangle { anchors.bottom: parent.bottom; width: parent.width; height: 2; color: "#999999"; z: 2 }

    Item {
        id: titleBar
        width: parent.width; height: 68
        StatsButton { width: 62; height: parent.height; label: "‹"; textSize: 41; onClicked: view.backRequested() }
        Row {
            anchors.centerIn: parent; spacing: 10
            TimerGlyph { width: 30; height: 30; anchors.verticalCenter: parent.verticalCenter }
            Text {
                anchors.verticalCenter: parent.verticalCenter
                text: "Таймер сна"; color: "#f0f0f0"
                font { pixelSize: 29; weight: Font.Light }
            }
        }
        Rectangle { anchors.bottom: parent.bottom; width: parent.width; height: 1; color: "#555555" }
    }

    Column {
        id: readout
        anchors { top: titleBar.bottom; topMargin: 15; left: parent.left; right: parent.right }
        spacing: 2
        Text {
            width: parent.width; horizontalAlignment: Text.AlignHCenter
            color: view.running ? "#a0d4ad" : "#aaaaaa"; font.pixelSize: 20
            text: view.running ? "Таймер запущен" : "Таймер выключен"
        }
        Text {
            objectName: "walkmanTimerReadout"
            width: parent.width; horizontalAlignment: Text.AlignHCenter
            text: view.formatDuration(view.running ? Addons.Extras.remaining : view.duration)
            color: "#f0f0f0"; font { pixelSize: 65; weight: Font.Light }
        }
        Text {
            width: parent.width; horizontalAlignment: Text.AlignHCenter
            text: view.running ? (view.duration !== Addons.Extras.sleepMinutes ?
                "Новый интервал: " + view.formatDuration(view.duration) : "Остановка в " + view.stopTime()) : "часы и минуты"
            color: "#999999"; font.pixelSize: 20
        }
    }
    Row {
        id: presets
        anchors { top: readout.bottom; topMargin: 16; left: parent.left; right: parent.right; leftMargin: 16; rightMargin: 16 }
        spacing: 6
        Repeater {
            model: [15, 30, 60, 90]
            StatsButton {
                width: (presets.width - 3 * presets.spacing) / 4; height: 58
                label: modelData + " мин"; outlined: true; selected: view.duration === modelData
                enabled: !view.selecting
                onClicked: view.setDuration(modelData)
            }
        }
    }
    Item {
        id: wheelArea
        anchors { top: presets.bottom; bottom: actions.top; left: parent.left; right: parent.right; margins: 8 }
        Row {
            id: wheels
            anchors.centerIn: parent; spacing: 18
            StatsWheel {
                id: hourWheel
                objectName: "sleepHours"; width: 166; caption: "Часы"; count: 24; value: view.hours
                rowHeight: Math.max(32, Math.min(64, Math.floor((wheelArea.height - 42) / 3)))
                visibleRows: 3; valueFontSize: 42
                labelFor: function(i) { return view.pad(i); }
                onChosen: view.hours = index
            }
            StatsWheel {
                id: minuteWheel
                objectName: "sleepMinutes"; width: 166; caption: "Минуты"; count: 60; value: view.minutes
                rowHeight: hourWheel.rowHeight; visibleRows: 3; valueFontSize: 42
                labelFor: function(i) { return view.pad(i); }
                onChosen: view.minutes = index
            }
        }
    }
    Row {
        id: actions
        anchors { bottom: parent.bottom; bottomMargin: 18; horizontalCenter: parent.horizontalCenter }
        spacing: wheels.spacing
        StatsButton {
            objectName: "walkmanTimerCancel"
            width: hourWheel.width; height: 63
            label: "Выключить"; outlined: true; enabled: view.running
            opacity: enabled ? 1 : 0.5
            onClicked: Addons.Extras.cancelSleep()
        }
        StatsButton {
            objectName: "walkmanTimerStart"
            width: minuteWheel.width; height: 63
            textSize: 19
            label: view.running ? "Перезапустить" : "Запустить"; selected: true
            enabled: view.duration > 0 && !view.selecting
            opacity: enabled ? 1 : 0.5
            selectedColor: view.running ? "#315f40" : "#e5e5e5"
            selectedTextColor: view.running ? "#ffffff" : "#000000"
            onClicked: view.start()
        }
    }
}
