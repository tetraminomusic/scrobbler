import QtQuick 2.3

// Wampy-compatible 800x480 composition. The parent rotates the entire stage
// 90 degrees, so tape, reels and text retain the same coordinate system.
Item {
    id: view
    objectName: "walkmanImportedCassette"
    property string directory: ""
    property var tags: ({})
    property real duration: 0
    property bool playing: false
    property var manifest: null
    property int frameIndex: 0
    property int generation: 0
    property var request: null
    readonly property bool ready: manifest !== null && tapeImage.status === Image.Ready && atlasImage.status === Image.Ready

    function boundedInt(value, minimum, maximum) {
        return typeof value === "number" && isFinite(value) && value === Math.floor(value) && value >= minimum && value <= maximum;
    }
    function validLabel(label) {
        return label && boundedInt(label.x, -1, 800) && boundedInt(label.y, -1, 480) &&
            typeof label.format === "string" && label.format.length <= 160;
    }
    function valid(data) {
        if (!data || data.version !== 1 || !boundedInt(data.delayMS, 40, 1000) ||
            !boundedInt(data.frameCount, 1, 120) || !boundedInt(data.columns, 1, data.frameCount) ||
            !boundedInt(data.frameWidth, 1, 800) || !boundedInt(data.frameHeight, 1, 480) ||
            !boundedInt(data.reelX, 0, 799) || !boundedInt(data.reelY, 0, 479) ||
            !boundedInt(data.reelWidth, 1, 800 - data.reelX) || !boundedInt(data.reelHeight, 1, 480 - data.reelY) ||
            !boundedInt(data.titleWidth, 1, 800) || typeof data.durationFormat !== "string" || data.durationFormat.length > 40 ||
            typeof data.textColor !== "string" ||
            !/^#[0-9a-fA-F]{6}$/.test(data.textColor) || !validLabel(data.artist) || !validLabel(data.title) || !validLabel(data.album)) return false;
        var width = data.columns * data.frameWidth, height = Math.ceil(data.frameCount / data.columns) * data.frameHeight;
        return width <= 2048 && height <= 2048 && width * height <= 1000000;
    }
    function load() {
        generation++;
        if (request) { request.onreadystatechange = null; request.abort(); request = null; }
        manifest = null; frameIndex = 0;
        if (!directory) return;
        var version = generation, xhr = new XMLHttpRequest();
        request = xhr;
        xhr.onreadystatechange = function() {
            if (version !== generation || xhr.readyState !== XMLHttpRequest.DONE) return;
            request = null;
            if (xhr.responseText.length > 4096) return;
            try {
                var parsed = JSON.parse(xhr.responseText);
                if (valid(parsed)) manifest = parsed;
            } catch (e) {}
        };
        try { xhr.open("GET", directory + "skin.json"); xhr.send(); }
        catch (e) { request = null; }
    }
    onDirectoryChanged: load()
    Component.onDestruction: if (request) { request.onreadystatechange = null; request.abort(); }

    function textFor(format) {
        var seconds = Math.max(0, Math.floor(duration / 1000));
        var minutes = Math.floor(seconds/60), second = seconds % 60, hour = Math.floor(minutes/60);
        var fields = [minutes % 60, second, hour];
        var durationLabel = manifest.durationFormat.replace(/%([123])\$(0?)([1-4]?)d/g, function(match,index,zero,width) {
            var value = String(fields[Number(index)-1]);
            while (value.length < Number(width)) value = (zero ? "0" : " ") + value;
            return value;
        });
        var values = {artist: tags.artist_name || "", title: tags.play_title || "", album: tags.album_name || "",
                      track: tags.track_number || "", year: tags.release_year || "", duration: durationLabel};
        return format.replace(/\$(artist|title|album|track|year|duration)/gi, function(match,key) {
            var value = String(values[key.toLowerCase()] || "");
            return key === key.toUpperCase() ? value.toUpperCase() : value;
        });
    }
    Image {
        id: tapeImage
        anchors.fill: parent
        source: view.manifest !== null ? view.directory + "tape.jpg" : ""
        sourceSize.width: 800; sourceSize.height: 480
        cache: false; asynchronous: true; smooth: true; fillMode: Image.Stretch
        visible: view.ready
    }
    Item {
        id: reelWindow
        objectName: "walkmanImportedReelWindow"
        clip: true; visible: view.ready
        x: view.manifest ? view.manifest.reelX : 0
        y: view.manifest ? view.manifest.reelY : 0
        width: view.manifest ? view.manifest.reelWidth : 0
        height: view.manifest ? view.manifest.reelHeight : 0
        Image {
            id: atlasImage
            source: view.manifest !== null ? view.directory + "reels.jpg" : ""
            sourceSize.width: view.manifest ? view.manifest.columns * view.manifest.frameWidth : 0
            sourceSize.height: view.manifest ? Math.ceil(view.manifest.frameCount / view.manifest.columns) * view.manifest.frameHeight : 0
            width: view.manifest ? reelWindow.width * view.manifest.columns : 0
            height: view.manifest ? reelWindow.height * Math.ceil(view.manifest.frameCount / view.manifest.columns) : 0
            x: view.manifest ? -(view.frameIndex % view.manifest.columns) * reelWindow.width : 0
            y: view.manifest ? -Math.floor(view.frameIndex / view.manifest.columns) * reelWindow.height : 0
            cache: false; asynchronous: true; smooth: true; fillMode: Image.Stretch
        }
    }
    Repeater {
        model: view.manifest ? [view.manifest.artist, view.manifest.title, view.manifest.album] : []
        Text {
            x: modelData.x; y: modelData.y
            visible: view.ready && x >= 0 && y >= 0
            width: Math.min(view.manifest.titleWidth, 800 - x)
            text: view.textFor(modelData.format)
            textFormat: Text.PlainText; elide: Text.ElideRight
            color: view.manifest.textColor
            font.pixelSize: 34
        }
    }
    Timer {
        interval: view.manifest ? view.manifest.delayMS : 55; repeat: true
        running: view.ready && view.visible && view.playing && view.manifest.frameCount > 1
        onTriggered: view.frameIndex = (view.frameIndex + 1) % view.manifest.frameCount
    }
}
