import QtQuick 2.3
import "Stats.js" as Stats

Item {
    id: wrap
    objectName: "walkmanWrapped"
    property int year
    property string base
    property string action
    property int serial: -1
    property int attempts: 0
    property string phase: ""
    property var request: null
    property var summary: null
    property string status: ""

    function open(value, url) {
        year = value
        base = url
        action = "year-" + year
        phase = "prepare"
        fetch("actions/prepare")
    }
    function fetch(path) {
        var xhr = new XMLHttpRequest()
        request = xhr
        xhr.onreadystatechange = function() {
            if (xhr.readyState !== XMLHttpRequest.DONE || wrap.request !== xhr) return
            var body = (xhr.status === 200 || xhr.status === 0) ? xhr.responseText : ""
            wrap.request = null
            wrap.advance(body)
        }
        try { xhr.open("GET", base + path); xhr.send() }
        catch (e) { request = null; advance("") }
    }
    function fail(message) { phase = ""; status = message }
    function advance(body) {
        if (phase === "prepare") {
            if (body !== "ready") { fail("Служба итогов недоступна. Откройте экран ещё раз."); return }
            phase = "ready"
        } else if (phase === "ready" && body === "ready") {
            start(action)
            return
        } else if (phase === "trigger") {
            if (!/^\d+$/.test(body)) { fail("Не удалось запустить операцию."); return }
            serial = Number(body)
            phase = "result"
        } else if (phase === "result" && body) {
            var reply
            try { reply = JSON.parse(body) } catch (e) {}
            if (reply && reply.Serial > serial) {
                phase = ""
                if (reply.Error) { status = reply.Error; return }
                if (reply.Summary) { summary = reply.Summary; status = summary.Plays ? "" : "За этот год прослушиваний нет." }
                if (reply.Playlist) {
                    var p = reply.Playlist
                    status = "В памяти: " + p.Internal + " · На карте: " + p.Card + " · Пропущено: " + p.Missing
                    if (p.Internal || p.Card) status += "\nОткройте «Плейлисты» после обновления медиатеки."
                }
                return
            }
        }
        if (++attempts > 40) { fail("Ответ пока не получен. Откройте итоги ещё раз."); return }
        retry.start()
    }
    function start(name) {
        action = name
        phase = "trigger"
        status = ""
        attempts = 0
        fetch("actions/" + action)
    }
    Component.onDestruction: {
        if (request) { var xhr = request; request = null; xhr.onreadystatechange = null; xhr.abort() }
    }
    Timer {
        id: retry
        interval: Math.min(1200, 100 + wrap.attempts * 80)
        onTriggered: wrap.fetch(wrap.phase === "ready" ? "wrap-ready" : wrap.action + ".json")
    }
    Flickable {
        anchors.fill: parent
        contentHeight: body.height + 32
        clip: true
        Column {
            id: body
            x: 16; y: 16; width: parent.width - 32; spacing: 10
            Text {
                visible: !!wrap.summary && wrap.summary.Plays > 0
                text: visible ? wrap.summary.Plays + " просл.  ·  Треков: " + wrap.summary.Songs : ""
                color: "white"; font.pixelSize: 29
            }
            Text {
                visible: !!wrap.summary && wrap.summary.Plays > 0
                text: visible ? "Длительность треков · " + Stats.durationLabel(wrap.summary.Seconds) : ""
                color: "#b0b0b0"; font.pixelSize: 20
            }
            Repeater {
                model: wrap.summary && wrap.summary.Plays ? [wrap.summary.Artist, wrap.summary.Track, wrap.summary.Album] : []
                Column {
                    width: body.width; spacing: 3
                    Rectangle { width: parent.width; height: 1; color: "#404040" }
                    Text { text: ["Артист года", "Трек года", "Альбом года"][index]; color: "#a9a9a9"; font.pixelSize: 18 }
                    Text {
                        width: parent.width; text: modelData.Title; textFormat: Text.PlainText
                        color: "white"; font.pixelSize: 26; elide: Text.ElideRight
                    }
                    Text {
                        width: parent.width
                        text: (modelData.Detail ? modelData.Detail + " · " : "") + modelData.Plays + " просл."
                        textFormat: Text.PlainText; color: "#aaaaaa"; font.pixelSize: 17; elide: Text.ElideRight
                    }
                }
            }
            StatsButton {
                objectName: "walkmanExportWrapped"
                width: body.width; height: 56; outlined: true
                visible: !!wrap.summary && wrap.summary.Plays > 0
                enabled: !wrap.phase
                label: "Сохранить плейлист топ-25"
                onClicked: wrap.start("save-" + wrap.year)
            }
            Text {
                width: parent.width; wrapMode: Text.WordWrap
                text: wrap.phase ? (wrap.action.indexOf("save-") === 0 ? "Сохраняем плейлист…" : "Собираем итоги…") : wrap.status
                color: "#c5c5c5"; font.pixelSize: 19
            }
        }
    }
}
