import QtQuick 2.3
import "Stats.js" as Stats

Rectangle {
    id: view
    objectName: "walkmanStatsPage"
    color: "#000000"
    focus: true
    signal backRequested()

    property url historySource: "file:///contents/.scrobbler.log"
    property url coverSource: "file:///tmp/walkman-stats-v5/index.json"
    property url coverRequest: "file:///tmp/walkman-stats-v5/request"
    property var today: new Date()
    property int year: today.getUTCFullYear()
    property string periodMode: "week"
    property string firstDate: ""
    property string lastDate: ""
    property string artistFilter: ""
    property string albumFilter: ""
    property bool timeFirst: false
    property var historyRows: []
    property var coverIndex: null
    property string readState: ""
    property int coverAttempts: 0
    property bool coverRequested: false
    property var selectedRange: Stats.period(periodMode, year, today, firstDate, lastDate)
    readonly property var categories: ["tracks", "artists", "albums"]
    readonly property string category: categories[Math.max(0, pager.currentIndex)]
    property var summary: Stats.totals(historyRows, selectedRange, artistFilter, albumFilter,
                                     category, timeFirst, coverIndex)
    property string dateMode: ""
    property int dateEdge: 0
    property var draft: [[2000, 1, 1], [2000, 1, 1]]
    property string dateError: ""
    readonly property var currentDate: draft[dateEdge]
    readonly property var months: ["Январь", "Февраль", "Март", "Апрель", "Май", "Июнь",
                                   "Июль", "Август", "Сентябрь", "Октябрь", "Ноябрь", "Декабрь"]

    function goBack() {
        if (dateMode) dateMode = ""
        else if (artistFilter || albumFilter) {
            pager.currentIndex = albumFilter ? 2 : 1
            artistFilter = ""
            albumFilter = ""
        } else backRequested()
    }

    function openGroup(entry, category) {
        var artist = entry.artist;
        var album = category === "albums" ? entry.album : "";
        artistFilter = artist;
        albumFilter = album;
        pager.currentIndex = 0;
    }

    Keys.onEscapePressed: goBack()
    Keys.onBackPressed: goBack()

    function loadText(source, limit, done) {
        var xhr = new XMLHttpRequest();
        try {
            xhr.open("GET", source);
            xhr.onreadystatechange = function() {
                if (xhr.readyState === XMLHttpRequest.HEADERS_RECEIVED &&
                    Number(xhr.getResponseHeader("Content-Length")) > limit) {
                    xhr.onreadystatechange = null;
                    xhr.abort();
                    done("", true);
                }
                if (xhr.readyState === XMLHttpRequest.DONE) {
                    var text = xhr.status === 0 || xhr.status === 200 ? xhr.responseText : "";
                    done(text.length <= limit ? text : "", text.length > limit);
                }
            };
            xhr.send();
        } catch (e) { done("", false); }
    }

    Component.onCompleted: {
        loadText(historySource, 8 * 1024 * 1024, function(text, tooLarge) {
            historyRows = Stats.parse(text);
            readState = tooLarge ? "Журнал больше 8 МиБ" : "";
        });
        requestCovers();
    }

    function requestCovers() {
        loadText(coverRequest, 32, function(text) {
            coverRequested = text === "ready";
            coverTimer.start();
        });
    }

    Timer {
        id: coverTimer
        interval: 600
        repeat: true
        onTriggered: {
            if (++view.coverAttempts >= 25) stop();
            if (view.coverAttempts === 6 && !view.coverRequested) view.requestCovers();
            view.loadText(view.coverSource, 4 * 1024 * 1024, function(text) {
                if (!text) return;
                try {
                    view.coverIndex = Stats.readCovers(text);
                    coverTimer.stop();
                } catch (e) {}
            });
        }
    }

    function openPeriod(mode) {
        if (mode !== "custom" && mode !== "year") {
            periodMode = mode;
            return;
        }
        var now = Stats.dateParts(today);
        dateEdge = 0;
        dateError = "";
        if (mode === "year") draft = [[year, 1, 1], now];
        else draft = [
            firstDate ? Stats.dateParts(new Date(Stats.dateOnly(firstDate) * 1000)) : [now[0], now[1], 1],
            lastDate ? Stats.dateParts(new Date(Stats.dateOnly(lastDate) * 1000)) : now
        ];
        dateMode = mode;
    }

    function setPart(part, value) {
        var date = currentDate.slice();
        date[part] = value;
        date[2] = Math.min(date[2], Stats.daysInMonth(date[0], date[1]));
        var next = draft.slice();
        next[dateEdge] = date;
        draft = next;
        dateError = "";
    }

    function applyPeriod() {
        if (dateMode === "year") year = currentDate[0];
        else {
            var start = Stats.dateString(draft[0]), end = Stats.dateString(draft[1]);
            if (start > end) {
                dateError = "Дата «По» раньше даты «С»";
                return;
            }
            firstDate = start;
            lastDate = end;
        }
        periodMode = dateMode;
        dateMode = "";
    }

    function rangeLabel() {
        if (periodMode === "all") return "Вся история";
        if (periodMode === "year") return year + " год";
        return Stats.dateLabel(Stats.dateParts(new Date(selectedRange[0] * 1000))) + " – " +
               Stats.dateLabel(Stats.dateParts(new Date((selectedRange[1] - 1) * 1000)));
    }

    MouseArea { anchors.fill: parent }

    // The library itself can have Back and Library disabled. Handle just those
    // two slots while this page exists. Sony still owns Now Playing and Options.
    MouseArea {
        x: 0; y: view.height; width: view.width / 4; height: 72
        onClicked: view.goBack()
    }
    MouseArea {
        x: view.width / 2; y: view.height; width: view.width / 4; height: 72
        onClicked: view.backRequested()
    }
    Rectangle {
        anchors.bottom: parent.bottom
        width: parent.width; height: 2; z: 2
        color: separator.status === Image.Ready ? "transparent" : "#999999"
        Image {
            id: separator
            anchors.fill: parent
            source: "qrc:/assets/images/separator_main.png"
        }
    }

    Item {
        id: titleBar
        anchors { top: parent.top; left: parent.left; right: parent.right }
        height: 68
        StatsButton {
            width: 62; height: parent.height
            label: "‹"; textSize: 41
            onClicked: view.goBack()
        }
        StatsGlyph {
            id: titleGlyph
            x: 65; width: 29; height: 29
            anchors.verticalCenter: parent.verticalCenter
            visible: !view.dateMode
        }
        Text {
            x: view.dateMode ? 63 : 108
            anchors.verticalCenter: parent.verticalCenter
            text: view.dateMode === "custom" ? "Период" : view.dateMode === "year" ? "Выбрать год" : "Статистика"
            color: "#f0f0f0"
            font { pixelSize: 29; weight: Font.Light }
        }
        Rectangle { anchors.bottom: parent.bottom; width: parent.width; height: 1; color: "#444444" }
    }

    Item {
        anchors { top: titleBar.bottom; bottom: parent.bottom; left: parent.left; right: parent.right }
        visible: !view.dateMode

        Column {
            id: controls
            anchors { top: parent.top; left: parent.left; right: parent.right; margins: 16 }
            spacing: 9

            Row {
                width: parent.width
                Repeater {
                    model: [{t: "Неделя", k: "week"}, {t: "Месяц", k: "month"},
                            {t: "Год", k: "year"}, {t: "Всё", k: "all"}, {t: "Даты", k: "custom"}]
                    StatsButton {
                        width: controls.width / 5
                        label: modelData.t
                        textSize: 19
                        outlined: true
                        selected: view.periodMode === modelData.k
                        onClicked: view.openPeriod(modelData.k)
                    }
                }
            }
            Text {
                x: 3
                text: view.rangeLabel()
                color: "#a9a9a9"
                font.pixelSize: 19
            }
            Rectangle {
                width: parent.width; height: 104
                color: "#121212"; border.color: "#353535"

                Row {
                    anchors { fill: parent; margins: 14 }
                    Repeater {
                        model: [
                            { value: Stats.durationLabel(view.summary.seconds), caption: "Длительность треков" },
                            { value: String(view.summary.plays), caption: "Прослушиваний" }
                        ]
                        Column {
                            width: index === 0 ? (controls.width - 28) * 0.59 : (controls.width - 28) * 0.41
                            spacing: 5
                            Text {
                                width: parent.width
                                text: modelData.value
                                color: "#f4f4f4"
                                font { pixelSize: 34; weight: Font.Light }
                                minimumPixelSize: 22
                                fontSizeMode: Text.HorizontalFit
                                elide: Text.ElideRight
                            }
                            Text {
                                width: parent.width
                                text: modelData.caption
                                color: "#aeaeae"
                                font.pixelSize: 16
                                elide: Text.ElideRight
                            }
                        }
                    }
                }
            }
            Row {
                width: parent.width
                Repeater {
                    model: ["Треки", "Артисты", "Альбомы"]
                    StatsButton {
                        width: controls.width / 3
                        label: modelData
                        underline: true
                        selected: pager.currentIndex === index
                        onClicked: pager.currentIndex = index
                    }
                }
            }
        }

        Item {
            id: sortBar
            anchors { left: parent.left; right: parent.right; top: controls.bottom; leftMargin: 16; rightMargin: 16 }
            height: 57
            StatsButton {
                anchors.right: parent.right
                width: 224; height: parent.height
                label: view.timeFirst ? "По длительности" : "По прослушиваниям"
                chevron: true
                textSize: 17
                onClicked: view.timeFirst = !view.timeFirst
            }
            StatsButton {
                width: 215; height: parent.height
                visible: view.artistFilter !== "" || view.albumFilter !== ""
                label: "‹  " + (view.albumFilter || view.artistFilter)
                textSize: 17
                onClicked: view.goBack()
            }
            Rectangle { anchors.bottom: parent.bottom; width: parent.width; height: 1; color: "#343434" }
        }

        ListView {
            id: pager
            objectName: "walkmanStatsCategoryPager"
            anchors { top: sortBar.bottom; bottom: parent.bottom; bottomMargin: 2; left: parent.left; right: parent.right }
            model: view.categories
            orientation: ListView.Horizontal
            flickableDirection: Flickable.HorizontalFlick
            boundsBehavior: Flickable.StopAtBounds
            snapMode: ListView.SnapOneItem
            highlightRangeMode: ListView.StrictlyEnforceRange
            highlightMoveDuration: 170
            clip: true

            delegate: Item {
                id: tab
                width: pager.width; height: pager.height
                property string category: modelData
                property var items: tab.category === view.category ? view.summary.groups : []
                property int edge: 0
                function flash(direction) {
                    if (!items.length || pager.moving) return;
                    edge = direction;
                    fadeDelay.restart();
                }
                Timer { id: fadeDelay; interval: 180; onTriggered: tab.edge = 0 }
                ListView {
                    id: results
                    objectName: "walkmanStatsResults"
                    anchors.fill: parent
                    clip: true
                    model: tab.items
                    flickableDirection: Flickable.VerticalFlick
                    boundsBehavior: Flickable.StopAtBounds
                    cacheBuffer: 0
                    onAtYBeginningChanged: if (movingVertically && atYBeginning) tab.flash(-1)
                    onAtYEndChanged: if (movingVertically && atYEnd) tab.flash(1)

                    MouseArea {
                        parent: results.contentItem
                        y: results.contentY
                        width: results.width; height: results.height; z: 3
                        property real startX
                        property real startY
                        property bool moved
                        onPressed: { startX = mouse.x; startY = mouse.y; moved = false }
                        onPositionChanged: {
                            var dx = Math.abs(mouse.x - startX), dy = mouse.y - startY;
                            if (dx > 6 || Math.abs(dy) > 6) moved = true;
                            if (Math.abs(dy) <= dx || Math.abs(dy) < 4) return;
                            if (dy > 0 && results.atYBeginning) tab.flash(-1);
                            if (dy < 0 && results.atYEnd) tab.flash(1);
                        }
                        onClicked: {
                            if (moved || tab.category === "tracks") return;
                            var row = results.indexAt(mouse.x, mouse.y + results.contentY);
                            if (row >= 0 && row < tab.items.length) view.openGroup(tab.items[row], tab.category);
                        }
                    }

                    delegate: Item {
                        width: results.width; height: 79
                        property var entry: modelData
                        Text {
                            x: 10; width: 32
                            anchors.verticalCenter: parent.verticalCenter
                            text: index + 1
                            horizontalAlignment: Text.AlignHCenter
                            color: "#a3a3a3"; font.pixelSize: 18
                        }
                        Rectangle {
                            x: 50; width: 53; height: 53
                            anchors.verticalCenter: parent.verticalCenter
                            color: "#171717"
                            Text {
                                anchors.centerIn: parent
                                visible: artwork.status !== Image.Ready
                                text: "♪"
                                color: "#7f7f7f"; font.pixelSize: 23
                            }
                            Image {
                                id: artwork
                                anchors.fill: parent
                                fillMode: Image.PreserveAspectFit
                                asynchronous: true
                                sourceSize { width: 53; height: 53 }
                                objectName: "walkmanStatsArtwork"
                                source: entry.cover
                            }
                        }
                        Column {
                            anchors {
                                left: parent.left; leftMargin: 115
                                right: numberColumn.left; rightMargin: 10
                                verticalCenter: parent.verticalCenter
                            }
                            spacing: 4
                            Text {
                                objectName: "walkmanStatsRankTitle"
                                width: parent.width
                                text: entry.title; textFormat: Text.PlainText
                                color: "#f0f0f0"; elide: Text.ElideRight
                                font { pixelSize: 23; weight: Font.Light }
                            }
                            Text {
                                visible: text !== ""
                                width: parent.width
                                text: entry.detail; textFormat: Text.PlainText
                                color: "#a5a5a5"; elide: Text.ElideRight
                                font { pixelSize: 17; weight: Font.Light }
                            }
                        }
                        Column {
                            id: numberColumn
                            width: 116
                            anchors { right: parent.right; rightMargin: 14; verticalCenter: parent.verticalCenter }
                            spacing: 4
                            Text {
                                width: parent.width; horizontalAlignment: Text.AlignRight
                                text: view.timeFirst ? Stats.durationLabel(entry.seconds) : entry.plays + " просл."
                                color: "#e5e5e5"; font.pixelSize: 18
                                fontSizeMode: Text.HorizontalFit; minimumPixelSize: 14
                            }
                            Text {
                                width: parent.width; horizontalAlignment: Text.AlignRight
                                text: view.timeFirst ? entry.plays + " просл." : Stats.durationLabel(entry.seconds)
                                color: "#a5a5a5"; font.pixelSize: 16
                                fontSizeMode: Text.HorizontalFit; minimumPixelSize: 13
                            }
                        }
                        Rectangle { anchors.bottom: parent.bottom; width: parent.width; height: 1; color: "#303030" }
                    }
                }
                Repeater {
                    model: 2
                    Item {
                        objectName: index === 0 ? "walkmanStatsUpper" : "walkmanStatsLower"
                        width: tab.width; height: mask.status === Image.Ready ? mask.implicitHeight : 32
                        y: index === 0 ? 0 : tab.height - height
                        opacity: tab.edge === (index === 0 ? -1 : 1) ? 1 : 0
                        enabled: false
                        Behavior on opacity { NumberAnimation { duration: 100 } }
                        Image {
                            id: mask
                            anchors.fill: parent
                            source: index === 0 ? "qrc:/ic_list_full_end_mask_upper.png" : "qrc:/ic_list_full_end_mask_lower.png"
                        }
                        Rectangle {
                            anchors.fill: parent
                            visible: mask.status !== Image.Ready
                            rotation: index === 0 ? 0 : 180
                            gradient: Gradient {
                                GradientStop { position: 0; color: "#99ffffff" }
                                GradientStop { position: 1; color: "#00ffffff" }
                            }
                        }
                    }
                }
                Text {
                    anchors { left: parent.left; right: parent.right; top: parent.top; margins: 22 }
                    visible: tab.category === view.category && tab.items.length === 0
                    text: view.readState || "За этот период записей нет"
                    horizontalAlignment: Text.AlignHCenter
                    wrapMode: Text.WordWrap
                    color: "#a5a5a5"; font.pixelSize: 20
                }
            }
        }
    }

    Loader {
        anchors { top: titleBar.bottom; bottom: parent.bottom; left: parent.left; right: parent.right; topMargin: 16 }
        active: view.dateMode !== ""
        sourceComponent: Component {
            Column {
                id: calendar
                spacing: 19
                Item {
                    visible: view.dateMode === "year"
                    width: 1
                    // Offset the caption so the selected number sits at screen centre.
                    height: Math.max(0, Math.round(400 - view.parent.y - titleBar.height - 16 -
                                                    calendar.spacing - yearWheel.selectionCenter))
                }
                Row {
                    width: parent.width - 32; x: 16
                    visible: view.dateMode === "custom"
                    spacing: 8
                    Repeater {
                        model: ["С", "По"]
                        StatsButton {
                            width: (calendar.width - 40) / 2
                            height: 57
                            label: modelData + "   " + Stats.dateLabel(view.draft[index])
                            outlined: true
                            selected: view.dateEdge === index
                            onClicked: { view.dateEdge = index; view.dateError = "" }
                        }
                    }
                }
                Row {
                    anchors.horizontalCenter: parent.horizontalCenter
                    spacing: 8
                    StatsWheel {
                        objectName: "walkmanStatsDay"
                        visible: view.dateMode === "custom"
                        width: 105; caption: "День"
                        count: Stats.daysInMonth(view.currentDate[0], view.currentDate[1])
                        value: view.currentDate[2] - 1
                        labelFor: function(index) { return Stats.pad(index + 1); }
                        onChosen: view.setPart(2, index + 1)
                    }
                    StatsWheel {
                        objectName: "walkmanStatsMonth"
                        visible: view.dateMode === "custom"
                        width: 173; caption: "Месяц"
                        count: 12; value: view.currentDate[1] - 1
                        labelFor: function(index) { return view.months[index]; }
                        onChosen: view.setPart(1, index + 1)
                    }
                    StatsWheel {
                        id: yearWheel
                        objectName: "walkmanStatsYear"
                        width: 125; caption: "Год"
                        count: 130; value: view.currentDate[0] - 1970
                        labelFor: function(index) { return String(index + 1970); }
                        onChosen: view.setPart(0, index + 1970)
                    }
                }
                Text {
                    width: parent.width - 32; x: 16
                    height: 26
                    horizontalAlignment: Text.AlignHCenter
                    text: view.dateError
                    color: "#ffb5b5"; font.pixelSize: 19
                }
                StatsButton {
                    x: 16; width: parent.width - 32; height: 55
                    label: "Применить"; selected: true
                    onClicked: view.applyPeriod()
                }
            }
        }
    }
}
