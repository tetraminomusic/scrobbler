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
    property string clockDirectory: Qt.resolvedUrl("file:///tmp/walkman-stats-v20/clock/")
    property string clockPreference: "file:///contents/.walkman-clock-mode"
    property string clockText: ""
    property real dayStamp: new Date().setUTCHours(0, 0, 0, 0)
    property int clockViews: 0
    property int dateViews: 0
    property int timerViews: 0
    property real deadline: 0
    property int sleepMinutes: 30
    property bool sleepActive: false
    property int sleepGeneration: 0
    property real uptimeDeadline: -1
    property bool uptimeReading: false
    property string uptimeSource: "file:///proc/uptime"
    property int remaining: 0
    property bool pausePending: false
    property string tapeMode: "tape-off"
    property string savedTapeMode: "tape-off"
    property string pendingTapeMode: ""
    property int tapeGeneration: 0
    property int tapeAttempts: 0
    property string tapePreference: "file:///contents/.walkman-cassette-mode"
    property string tapeDirectory: "file:///contents/cassette-skins/"
    readonly property var tapeModes: ["tape-off", "tape-silver", "tape-charcoal", "tape-amber", "tape-custom-1", "tape-custom-2", "tape-custom-3"]
    readonly property string tapeName: ["Выключено", "Серебро", "Графит", "Янтарь", "Wampy 1", "Wampy 2", "Wampy 3"][Math.max(0, tapeModes.indexOf(tapeMode))]
    property bool playbackPlaying: false
    signal playbackInteraction()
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

    function restoreTape() {
        var generation = tapeGeneration;
        readFile(tapePreference, function(value) {
            if (generation === tapeGeneration && tapeModes.indexOf(value) >= 0) {
                tapeMode = value;
                savedTapeMode = value;
            }
        });
    }

    function selectTape() {
        var next = tapeModes[(tapeModes.indexOf(tapeMode) + 1) % tapeModes.length];
        tapeGeneration++;
        tapeRetry.stop();
        pendingTapeMode = next;
        tapeMode = next;
        tapeAttempts = 0;
        requestTape();
    }

    function requestTape() {
        var generation = tapeGeneration;
        if (!pendingTapeMode) return;
        readFile(clockDirectory + pendingTapeMode, function() {
            if (generation === tapeGeneration) tapeRetry.restart();
        });
    }

    function checkTape() {
        var generation = tapeGeneration;
        readFile(clockDirectory + "tape-current", function(value) {
            if (generation !== tapeGeneration || !pendingTapeMode) return;
            if (value === pendingTapeMode) {
                savedTapeMode = value;
                pendingTapeMode = "";
            } else if (++tapeAttempts < 5) requestTape();
            else { tapeMode = savedTapeMode; pendingTapeMode = ""; }
        });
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
        sleepGeneration++;
        sleep.stop();
        uptimeDeadline = -1;
        uptimeReading = false;
        sleepMinutes = minutes;
        remaining = minutes;
        pausePending = false;
        deadline = currentTime().getTime() + minutes * 60000;
        sleep.interval = minutes * 60000;
        sleep.start();
        sleepProgress.restart();
        sleepActive = true;
        checkSleep(true);
        updateClock();
    }

    function cancelSleep() {
        sleepGeneration++;
        sleep.stop();
        sleepProgress.stop();
        sleepActive = false;
        uptimeDeadline = -1;
        uptimeReading = false;
        deadline = 0;
        remaining = 0;
        pausePending = false;
    }

    function expire() {
        if (!sleepActive) return;
        cancelSleep();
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

    function checkSleep(force) {
        if (!sleepActive || uptimeReading || (!force && timerViews === 0)) return;
        var generation = sleepGeneration;
        uptimeReading = true;
        readFile(uptimeSource, function(value) {
            if (generation !== sleepGeneration || !sleepActive) return;
            uptimeReading = false;
            var uptime = Number(value.split(/\s+/)[0]) * 1000;
            if (!value || !isFinite(uptime) || uptime <= 0) return;
            if (uptimeDeadline < 0) uptimeDeadline = uptime + sleepMinutes * 60000;
            var left = uptimeDeadline - uptime;
            if (left <= 0) { expire(); return; }
            remaining = Math.ceil(left / 60000);
            var stop = currentTime().getTime() + left;
            if (Math.floor(deadline / 60000) !== Math.floor(stop / 60000)) deadline = stop;
        });
    }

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
        if (sleepActive) checkSleep(false);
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
        onActiveChanged: if (Qt.application.active) { extras.updateClock(); extras.checkSleep(true); }
        onStateChanged: if (extras.applicationAwake) { extras.updateClock(); extras.checkSleep(true); }
    }
    property Timer retry: Timer { interval: Math.min(2000, 200 * (1 + extras.clockAttempts)); onTriggered: extras.requestMode(extras.modeRequest) }
    property Timer restoreRetry: Timer { interval: 500 * (1 + extras.restoreAttempts); onTriggered: extras.restoreMode() }
    property Timer acknowledge: Timer { interval: 200; onTriggered: extras.readMode(extras.modeRequest) }
    property Timer minute: Timer { onTriggered: extras.updateClock(true) }
    property Timer sleep: Timer { onTriggered: extras.expire() }
    property Timer sleepProgress: Timer {
        interval: 60000; repeat: true
        onTriggered: {
            if (extras.uptimeDeadline < 0 && extras.remaining > 1) extras.remaining--;
            extras.checkSleep(true);
        }
    }
    property Timer tapeRetry: Timer { interval: 500; onTriggered: extras.checkTape() }
    Component.onCompleted: {
        restoreMode();
        restoreTape();
        updateClock();
    }
}
