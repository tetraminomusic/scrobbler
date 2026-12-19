pragma Singleton
import QtQuick 2.3

QtObject {
    id: extras
    property string clockMode: "right"
    property string requestedMode: ""
    readonly property bool clockEnabled: clockMode === "right" || clockMode === "center"
    readonly property bool clockCentered: clockMode === "center" || clockMode === "off-center"
    property string clockDirectory: Qt.resolvedUrl("file:///tmp/walkman-stats-v16/clock/")
    property int clockAttempts: 0
    property string saveError: ""
    property var now: new Date()
    readonly property string clockText: ("0" + now.getHours()).slice(-2) + ":" +
        ("0" + now.getMinutes()).slice(-2)
    property real deadline: 0
    property int sleepMinutes: 30
    readonly property bool sleepActive: deadline > 0
    readonly property int remaining: sleepActive ? Math.max(0, Math.ceil((deadline - now.getTime()) / 60000)) : 0
    property bool pausePending: false
    signal pauseRequested()

    function validMode(mode) {
        return mode === "right" || mode === "center" || mode === "off-right" || mode === "off-center";
    }

    function readMode() {
        var xhr = new XMLHttpRequest();
        xhr.open("GET", clockDirectory + "current");
        xhr.onreadystatechange = function() {
            if (xhr.readyState !== XMLHttpRequest.DONE) return;
            var value = xhr.responseText.trim();
            if (validMode(value) && (!requestedMode || requestedMode === value)) {
                clockMode = value;
                requestedMode = "";
                saveError = "";
            } else if (++clockAttempts < 15) retry.restart();
            else {
                requestedMode = "";
                saveError = "Не удалось сохранить настройки";
            }
        };
        xhr.send();
    }

    function setClock(enabled, centered) {
        var mode = (enabled ? "" : "off-") + (centered ? "center" : "right");
        requestedMode = mode;
        clockAttempts = 0;
        saveError = "";
        var xhr = new XMLHttpRequest();
        xhr.open("GET", clockDirectory + mode);
        xhr.onreadystatechange = function() {
            if (xhr.readyState === XMLHttpRequest.DONE) retry.restart();
        };
        xhr.send();
    }

    function startSleep(minutes) {
        if (minutes < 1 || minutes > 1439 || Math.floor(minutes) !== minutes) return;
        now = new Date();
        sleepMinutes = minutes;
        deadline = now.getTime() + minutes * 60000;
        pausePending = false;
        sleep.interval = minutes * 60000;
        sleep.restart();
    }

    function cancelSleep() {
        sleep.stop();
        deadline = 0;
        pausePending = false;
    }

    function expire() {
        if (!sleepActive) return;
        sleep.stop();
        deadline = 0;
        pausePending = true;
        pauseRequested();
        pausePending = false;
    }

    function claimPause() {
        if (!pausePending) return false;
        pausePending = false;
        return true;
    }

    function updateClock() {
        now = new Date();
        if (clockEnabled || sleepActive) {
            minute.interval = Math.max(1, 60000 - now.getTime() % 60000);
            minute.restart();
        } else minute.stop();
    }

    onClockEnabledChanged: updateClock()
    onSleepActiveChanged: updateClock()
    property Timer retry: Timer { interval: 200; onTriggered: extras.readMode() }
    property Timer minute: Timer { onTriggered: extras.updateClock() }
    property Timer sleep: Timer { onTriggered: extras.expire() }
    Component.onCompleted: {
        readMode();
        updateClock();
    }
}
