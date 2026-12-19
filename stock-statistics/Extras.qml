pragma Singleton
import QtQuick 2.3

QtObject {
    id: extras
    property string clockMode: "right"
    property string confirmedMode: "right"
    property string requestedMode: ""
    property int modeRequest: 0
    property int clockAttempts: 0
    property int restoreAttempts: 0
    property string saveError: ""
    readonly property bool clockEnabled: clockMode === "right" || clockMode === "center"
    readonly property bool clockCentered: clockMode === "center" || clockMode === "off-center"
    property string clockDirectory: Qt.resolvedUrl("file:///tmp/walkman-stats-v17/clock/")
    property string clockPreference: "file:///contents/.walkman-clock-mode"
    property string clockText: ""
    property real dayStamp: new Date().setUTCHours(0, 0, 0, 0)
    property int clockViews: 0
    property int dateViews: 0
    property int timerViews: 0
    property real deadline: 0
    property int sleepMinutes: 30
    readonly property bool sleepActive: deadline > 0
    property int remaining: 0
    property bool pausePending: false
    readonly property bool applicationAwake: Qt.application.state === undefined ||
        (Qt.application.state !== Qt.ApplicationHidden && Qt.application.state !== Qt.ApplicationSuspended)
    readonly property bool needsUiClock: applicationAwake &&
        ((clockEnabled && clockViews > 0) || dateViews > 0 || (sleepActive && timerViews > 0))
    signal pauseRequested()

    function validMode(mode) {
        return mode === "right" || mode === "center" || mode === "off-right" || mode === "off-center";
    }

    function readFile(url, done) {
        var xhr = new XMLHttpRequest();
        xhr.onreadystatechange = function() {
            if (xhr.readyState !== XMLHttpRequest.DONE) return;
            xhr.onreadystatechange = null;
            done(xhr.status === 0 || xhr.status === 200 ? xhr.responseText.trim() : "");
        };
        try { xhr.open("GET", url); xhr.send(); }
        catch (e) { xhr.onreadystatechange = null; done(""); }
    }

    function restoreMode() {
        var generation = modeRequest;
        function apply(value) {
            if (generation !== modeRequest || requestedMode) return true;
            if (!validMode(value)) return false;
            confirmedMode = value;
            clockMode = value;
            return true;
        }
        readFile(clockPreference, function(value) {
            if (apply(value)) return;
            readFile(clockDirectory + "current", function(current) {
                if (!apply(current) && ++restoreAttempts < 5) restoreRetry.restart();
            });
        });
    }

    function readMode(generation) {
        readFile(clockDirectory + "current", function(value) {
            if (generation !== modeRequest || !requestedMode) return;
            if (value === requestedMode) {
                confirmedMode = value;
                requestedMode = "";
                saveError = "";
            } else if (++clockAttempts < 10) retry.restart();
            else {
                requestedMode = "";
                clockMode = confirmedMode;
                saveError = "Не удалось сохранить настройки";
            }
        });
    }

    function requestMode(generation) {
        if (!requestedMode || generation !== modeRequest) return;
        readFile(clockDirectory + requestedMode, function() {
            if (generation === modeRequest) acknowledge.restart();
        });
    }

    function setClock(enabled, centered) {
        var mode = (enabled ? "" : "off-") + (centered ? "center" : "right");
        modeRequest++;
        retry.stop(); acknowledge.stop(); restoreRetry.stop();
        requestedMode = mode;
        clockMode = mode;
        clockAttempts = 0;
        saveError = "";
        requestMode(modeRequest);
    }

    function startSleep(minutes) {
        if (minutes < 1 || minutes > 1439 || Math.floor(minutes) !== minutes) return;
        sleep.stop();
        sleepMinutes = minutes;
        remaining = minutes;
        pausePending = false;
        deadline = currentTime().getTime() + minutes * 60000;
        sleep.interval = minutes * 60000;
        sleep.start();
        updateClock();
    }

    function cancelSleep() {
        sleep.stop();
        deadline = 0;
        remaining = 0;
        pausePending = false;
    }

    function expire() {
        if (!sleepActive) return;
        sleep.stop();
        deadline = 0;
        remaining = 0;
        pausePending = true;
        pauseRequested();
        pausePending = false;
    }

    function claimPause() {
        if (!pausePending) return false;
        pausePending = false;
        return true;
    }

    function pad(value) { return ("0" + value).slice(-2); }
    function currentTime() { return new Date(); }

    function updateClock(reschedule) {
        // Read the Walkman's real-time clock on every synchronization. Only
        // changes to the displayed minute or day trigger QML bindings.
        var now = currentTime(), time = now.getTime();
        if (clockEnabled) {
            var label = pad(now.getHours()) + ":" + pad(now.getMinutes());
            if (clockText !== label) clockText = label;
        }
        if (dateViews > 0) {
            var day = now.setUTCHours(0, 0, 0, 0);
            if (dayStamp !== day) dayStamp = day;
        }
        if (sleepActive) {
            if (time >= deadline) expire();
            else if (timerViews > 0) {
                var left = Math.ceil((deadline - time) / 60000);
                if (remaining !== left) remaining = left;
            }
        }
        // A short, shared guard also recovers when the display was suspended
        // without an application-state notification. Never poll inactive UI.
        if (needsUiClock) {
            if (reschedule || !minute.running) {
                minute.interval = Math.max(100, Math.min(5000, 60000 - time % 60000));
                minute.restart();
            }
        } else minute.stop();
    }

    onNeedsUiClockChanged: updateClock()
    onClockEnabledChanged: updateClock()
    onApplicationAwakeChanged: updateClock()
    property Connections lifecycle: Connections {
        target: Qt.application
        ignoreUnknownSignals: true
        onActiveChanged: if (Qt.application.active) extras.updateClock()
        onStateChanged: if (extras.applicationAwake) extras.updateClock()
    }
    property Timer retry: Timer { interval: Math.min(2000, 200 * (1 + extras.clockAttempts)); onTriggered: extras.requestMode(extras.modeRequest) }
    property Timer restoreRetry: Timer { interval: 500 * (1 + extras.restoreAttempts); onTriggered: extras.restoreMode() }
    property Timer acknowledge: Timer { interval: 200; onTriggered: extras.readMode(extras.modeRequest) }
    property Timer minute: Timer { onTriggered: extras.updateClock(true) }
    property Timer sleep: Timer { onTriggered: extras.expire() }
    Component.onCompleted: {
        restoreMode();
        updateClock();
    }
}
