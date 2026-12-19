import QtQuick 2.3
import "Stats.js" as Stats
import "." as Addons

Rectangle {
    id: view
    objectName: "walkmanStatsPage"
    color: "#000000"
    focus: true
    signal backRequested()
    signal chartReady(var chart)
    signal pageReady(var page)

    property url historySource: "file:///contents/.scrobbler.log"
    property url coverSource: "file:///tmp/walkman-stats-v19/index.json"
    property url coverRequest: "file:///tmp/walkman-stats-v19/request"
    property var today: new Date(Addons.Extras.dayStamp)
    property int year: today.getUTCFullYear()
    property string periodMode: "week"
    property string firstDate: ""
    property string lastDate: ""
    property string artistFilter: ""
    property string albumFilter: ""
    property bool timeFirst: false
    property int outputFilter: -1
    property var routeCounts: [0,0,0]
    property bool historyReady: false
    property bool loading: true
    property bool chartBusy: false
    property int revision: 0
    property int activeChart: -1
    property int artworkRevision: 0
    readonly property int pageSize: 24
    property string readState: ""
    property int coverAttempts: 0
    property int markerAttempts: 0
    property bool coverStarted: false
    readonly property bool canLoadCovers: visible && dateMode === ""
    property var pictures: ({})
    property var waitingPictures: ({})
    property int pictureRevision: 0
    property int outstandingPictures: 0
    property var selectedRange: Stats.period(periodMode, year, today, firstDate, lastDate)
    readonly property var categories: ["tracks", "artists", "albums"]
    readonly property string category: categories[Math.max(0, pager.currentIndex)]
    property var summary: ({plays: 0, seconds: 0, count: 0})
    readonly property var query: ({
        lo: selectedRange[0], hi: isFinite(selectedRange[1]) ? selectedRange[1] : null,
        artist: artistFilter, album: albumFilter, category: category, timeFirst: timeFirst, output: outputFilter
    })
    property string dateMode: ""
    readonly property bool wrappedEnabled: false
    property int wrappedYear: today.getUTCFullYear()
    readonly property bool pickingYear: dateMode === "year" || dateMode === "wrapYear"
    property int dateEdge: 0
    property var draft: [[2000, 1, 1], [2000, 1, 1]]
    property string dateError: ""
    property var historyDates: []
    property bool draftAllTime: false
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

    function scheduleChart() {
        revision++;
        loading = true;
        if (historyReady && !chartBusy) queryTimer.restart();
    }
    onQueryChanged: scheduleChart()

    Component.onCompleted: {
        Addons.Extras.dateViews++;
        Addons.Extras.updateClock();
        worker.sendMessage({type: "history", url: historySource.toString()});
    }
    Component.onDestruction: Addons.Extras.dateViews = Math.max(0, Addons.Extras.dateViews - 1)

    WorkerScript {
        id: worker
        source: "StatsWorker.js"
        onMessage: {
            if (messageObject.type === "history") {
                view.readState = messageObject.tooLarge ? "Журнал больше 8 МиБ" : "";
                view.historyDates = messageObject.dates;
                view.routeCounts = messageObject.routes;
                view.historyReady = true;
                view.scheduleChart();
            } else if (messageObject.type === "chart") {
                view.chartBusy = false;
                if (messageObject.id !== view.revision) {
                    queryTimer.restart();
                    return;
                }
                view.activeChart = messageObject.id;
                view.summary = {plays: messageObject.plays, seconds: messageObject.seconds, count: messageObject.count};
                view.loading = false;
                view.chartReady(messageObject);
            } else if (messageObject.type === "marker") {
                if (messageObject.ready) {
                    if (view.canLoadCovers) coverTimer.start();
                } else if (view.markerAttempts < 2 && view.canLoadCovers) {
                    markerRetry.start();
                }
            } else if (messageObject.type === "covers") {
                if (messageObject.ready) {
                    view.artworkRevision++;
                } else if (view.coverAttempts < 7 && view.canLoadCovers) {
                    coverTimer.start();
                }
            } else if (messageObject.type === "picture") {
                var ticket = messageObject.ticket;
                var pending = view.waitingPictures[ticket];
                if (!pending) return;
                pending.reading = false;
                if (messageObject.state || pending.attempt >= 12) {
                    view.pictures[ticket] = messageObject.state || "none";
                    delete view.waitingPictures[ticket];
                    view.outstandingPictures--;
                    view.pictureRevision++;
                }
                if (view.outstandingPictures && view.canLoadCovers) pictureTimer.start();
            } else if (messageObject.type === "page" && messageObject.id === view.activeChart) {
                view.pageReady(messageObject);
            }
        }
    }

    Timer {
        id: queryTimer
        interval: 35
        onTriggered: {
            view.chartBusy = true;
            worker.sendMessage({type: "chart", id: view.revision, query: view.query});
        }
    }

    Timer {
        id: coverTimer
        interval: Math.min(300 * Math.pow(2, view.coverAttempts), 2400)
        onTriggered: {
            if (!view.canLoadCovers) return;
            view.coverAttempts++;
            worker.sendMessage({type: "covers", url: view.coverSource.toString()});
        }
    }

    function startCovers() {
        if (coverStarted) return;
        coverStarted = true;
        wakeCoverService();
    }

    function wakeCoverService() {
        markerAttempts++;
        worker.sendMessage({type: "marker", url: coverRequest.toString()});
    }

    Timer {
        id: markerRetry
        interval: 800
        onTriggered: if (view.canLoadCovers) view.wakeCoverService()
    }

    function coverFor(entry) {
        if (!entry) return "";
        if (!entry.ticket) return entry.cover;
        if (pictureRevision === 0) return "";
        var answer = pictures[entry.ticket];
        return answer === "jpg" ? entry.ticket + ".jpg" : answer === "none" ? entry.cover : "";
    }

    function requestPicture(ticket) {
        if (!ticket || view.outstandingPictures >= 2 || pictures[ticket] || waitingPictures[ticket]) return;
        waitingPictures[ticket] = {attempt: 0, reading: true};
        outstandingPictures++;
        worker.sendMessage({type: "picture", ticket: ticket, start: true});
    }

    Timer {
        id: pictureTimer
        interval: 360
        onTriggered: {
            if (!view.canLoadCovers) return;
            for (var ticket in view.waitingPictures) {
                var pending = view.waitingPictures[ticket];
                if (!pending.reading) {
                    pending.reading = true;
                    pending.attempt++;
                    worker.sendMessage({type: "picture", ticket: ticket, start: false});
                }
            }
        }
    }

    onCanLoadCoversChanged: {
        if (!canLoadCovers) {
            pictureTimer.stop();
            coverTimer.stop();
            markerRetry.stop();
        } else {
            if (outstandingPictures) pictureTimer.start();
            if (coverStarted && !artworkRevision && coverAttempts < 7) coverTimer.start();
        }
    }

    function openPeriod(mode) {
        if (mode !== "custom" && mode !== "year" && mode !== "wrapYear") {
            periodMode = mode;
            return;
        }
        var now = Stats.dateParts(today);
        dateEdge = 0;
        dateError = "";
        draftAllTime = false;
        if (mode === "year" || mode === "wrapYear") draft = [[mode === "year" ? year : wrappedYear, 1, 1], now];
        else draft = [
            firstDate ? Stats.dateParts(new Date(Stats.dateOnly(firstDate) * 1000)) : [now[0], now[1], 1],
            lastDate ? Stats.dateParts(new Date(Stats.dateOnly(lastDate) * 1000)) : now
        ];
        dateMode = mode;
        if (mode === "custom" && periodMode === "all") selectAllTime();
    }

    function selectAllTime() {
        var fallback = Stats.dateParts(today);
        var bounds = historyDates.length ? historyDates.map(function(value) {
            return Stats.dateParts(new Date(value * 1000));
        }) : [fallback, fallback];
        if (bounds[0][0] > 2099) bounds[0] = [2099, 12, 31];
        if (bounds[1][0] > 2099) bounds[1] = [2099, 12, 31];
        draft = bounds;
        draftAllTime = true;
        dateError = "";
    }

    function setPart(part, value) {
        var date = currentDate.slice();
        date[part] = value;
        date[2] = Math.min(date[2], Stats.daysInMonth(date[0], date[1]));
        var next = draft.slice();
        next[dateEdge] = date;
        if (Stats.dateString(currentDate) !== Stats.dateString(date)) draftAllTime = false;
        draft = next;
        dateError = "";
    }

    function applyPeriod() {
        if (dateMode === "wrapYear") {
            wrappedYear = currentDate[0];
            dateMode = "wrapped";
            return;
        }
        if (dateMode === "year") year = currentDate[0];
        else {
            if (draftAllTime) {
                periodMode = "all";
                dateMode = "";
                return;
            }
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
        if (periodMode === "day") return Stats.dateLabel(Stats.dateParts(today));
        return Stats.dateLabel(Stats.dateParts(new Date(selectedRange[0] * 1000))) + " – " +
               Stats.dateLabel(Stats.dateParts(new Date((selectedRange[1] - 1) * 1000)));
    }

    function emptyLabel() {
        if (loading) return "Загрузка…";
        if (readState) return readState;
        if (outputFilter < 0) return "За этот период записей нет";
        var caption = "В этом разделе за выбранный период записей нет";
        return caption + "\nЗа всё время: " + routeCounts[outputFilter] + "\nСтарые записи без метки выхода: " + routeCounts[0];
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
            text: view.dateMode === "custom" ? "Период" : view.pickingYear ? "Выбрать год" :
                  view.dateMode === "wrapped" ? "Итоги " + view.wrappedYear : "Статистика"
            color: "#f0f0f0"
            font { pixelSize: 29; weight: Font.Light }
        }
        Rectangle { anchors.bottom: parent.bottom; width: parent.width; height: 1; color: "#444444" }
        StatsButton {
            visible: view.wrappedEnabled && !view.dateMode
            anchors.right: parent.right; width: 143; height: parent.height
            label: "Итоги года"; textSize: 20
            onClicked: view.openPeriod("wrapYear")
        }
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
                    model: [{t: "День", k: "day"}, {t: "Неделя", k: "week"}, {t: "Месяц", k: "month"},
                            {t: "Год", k: "year"}, {t: "Даты", k: "custom"}]
                    StatsButton {
                        width: controls.width / 5
                        label: modelData.t
                        textSize: 19
                        outlined: true
                        selected: view.periodMode === modelData.k || (view.periodMode === "all" && modelData.k === "custom")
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
                width: 215; height: parent.height
                visible: !view.artistFilter && !view.albumFilter
                label: ["Выход: все", "Неизвестный", "Bluetooth", "Проводные"][view.outputFilter + 1]
                textSize: 17; chevron: true
                onClicked: view.outputFilter = view.outputFilter === -1 ? 1 :
                    view.outputFilter === 1 ? 2 : view.outputFilter === 2 ? 0 : -1
            }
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
                property int count: 0
                property int chartId: -1
                property int pendingPage: -1
                property var pages: ({})
                readonly property int rowHeight: 79
                readonly property bool activeTab: view.visible && !view.dateMode && tab.category === view.category
                readonly property int firstRow: Math.max(0, Math.floor((results.contentY - results.originY) / rowHeight))
                readonly property int firstBlock: firstRow - firstRow % view.pageSize
                readonly property int lastBlock: {
                    var bottom = firstRow + Math.ceil(results.height / rowHeight) + 1;
                    return bottom - bottom % view.pageSize;
                }
                property int edge: 0
                onFirstBlockChanged: schedulePage()
                onLastBlockChanged: schedulePage()
                onFirstRowChanged: if (!results.moving && !pager.moving) scheduleArtwork()
                onActiveTabChanged: {
                    if (activeTab) { schedulePage(); scheduleArtwork(); }
                    else { pageTimer.stop(); artworkTimer.stop(); }
                }

                function schedulePage() { if (activeTab && !pageTimer.running) pageTimer.start(); }
                function scheduleArtwork() { if (activeTab) artworkTimer.restart(); }

                function entryAt(index) {
                    var start = index - index % view.pageSize;
                    var block = pages[start];
                    return block ? block.rows[index - start] : null;
                }

                function requestPages() {
                    if (chartId !== view.activeChart || tab.category !== view.category ||
                        view.loading || view.dateMode || pendingPage !== -1 || count === 0) return;
                    var starts = [firstBlock, lastBlock, lastBlock + view.pageSize, firstBlock - view.pageSize];
                    for (var i = 0; i < starts.length; i++) {
                        var start = starts[i], block = pages[start];
                        if (start >= 0 && start < count && (!block || block.art !== view.artworkRevision)) {
                            pendingPage = start;
                            worker.sendMessage({type: "page", id: chartId, start: start});
                            return;
                        }
                    }
                }

                Timer { id: pageTimer; interval: 16; onTriggered: tab.requestPages() }
                Timer {
                    id: artworkTimer
                    interval: 180
                    onTriggered: {
                        if (!view.canLoadCovers || view.loading || view.activeChart !== tab.chartId ||
                            view.category !== tab.category || results.moving || pager.moving || !tab.count) return;
                        if (!view.artworkRevision) {
                            view.startCovers();
                            return;
                        }
                        var offset = Math.max(0, results.contentY - results.originY);
                        var last = Math.min(tab.count - 1, Math.ceil((offset + results.height) / tab.rowHeight) - 1);
                        for (var i = tab.firstRow; i <= last && view.outstandingPictures < 2; i++) {
                            var entry = tab.entryAt(i);
                            if (entry) view.requestPicture(entry.ticket);
                        }
                    }
                }
                Connections {
                    target: view
                    onChartReady: {
                        if (chart.category !== tab.category) return;
                        tab.chartId = chart.id;
                        tab.pendingPage = -1;
                        tab.pages = {0: {rows: chart.rows, art: view.artworkRevision}};
                        tab.count = chart.count;
                        results.positionViewAtBeginning();
                        tab.schedulePage();
                        tab.scheduleArtwork();
                    }
                    onPageReady: {
                        if (page.id !== tab.chartId) return;
                        // Keep nearby pages and only repaint the delegates whose data changed.
                        var next = {};
                        var min = tab.firstBlock - view.pageSize;
                        var max = tab.lastBlock + view.pageSize;
                        for (var start in tab.pages) {
                            if (Number(start) >= min && Number(start) <= max)
                                next[start] = tab.pages[start];
                        }
                        if (page.start >= min && page.start <= max)
                            next[page.start] = {rows: page.rows, art: view.artworkRevision};
                        tab.pages = next;
                        tab.pendingPage = -1;
                        tab.schedulePage();
                        tab.scheduleArtwork();
                    }
                    onArtworkRevisionChanged: tab.schedulePage()
                    onDateModeChanged: if (!view.dateMode) tab.schedulePage()
                    onCanLoadCoversChanged: if (view.canLoadCovers) tab.scheduleArtwork()
                    onOutstandingPicturesChanged: if (view.outstandingPictures < 2) tab.scheduleArtwork()
                }
                Connections {
                    target: pager
                    onMovementEnded: tab.scheduleArtwork()
                }

                function flash(direction) {
                    if (!tab.count || pager.moving) return;
                    edge = direction;
                    fadeDelay.restart();
                }
                Timer { id: fadeDelay; interval: 180; onTriggered: tab.edge = 0 }
                ListView {
                    id: results
                    objectName: "walkmanStatsResults"
                    anchors.fill: parent
                    clip: true
                    model: tab.count
                    flickableDirection: Flickable.VerticalFlick
                    boundsBehavior: Flickable.StopAtBounds
                    cacheBuffer: tab.rowHeight
                    onMovementEnded: tab.scheduleArtwork()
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
                            if (moved || view.loading || tab.category === "tracks") return;
                            var row = results.indexAt(mouse.x, mouse.y + results.contentY);
                            var entry = row >= 0 ? tab.entryAt(row) : null;
                            if (entry) view.openGroup(entry, tab.category);
                        }
                    }

                    delegate: Item {
                        width: results.width; height: tab.rowHeight
                        property var entry: tab.entryAt(index)
                        visible: entry !== null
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
                                visible: coverImage.status !== Image.Ready
                                text: "♪"
                                color: "#7f7f7f"; font.pixelSize: 23
                            }
                            Image {
                                id: coverImage
                                anchors.fill: parent
                                fillMode: Image.PreserveAspectFit
                                asynchronous: true
                                sourceSize { width: 53; height: 53 }
                                objectName: "walkmanStatsArtwork"
                                source: view.coverFor(entry)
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
                                text: entry ? entry.title : ""; textFormat: Text.PlainText
                                color: "#f0f0f0"; elide: Text.ElideRight
                                font { pixelSize: 23; weight: Font.Light }
                            }
                            Text {
                                visible: text !== ""
                                width: parent.width
                                text: entry ? entry.detail : ""; textFormat: Text.PlainText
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
                                text: !entry ? "" : view.timeFirst ? Stats.durationLabel(entry.seconds) : entry.plays + " просл."
                                color: "#e5e5e5"; font.pixelSize: 18
                                fontSizeMode: Text.HorizontalFit; minimumPixelSize: 14
                            }
                            Text {
                                width: parent.width; horizontalAlignment: Text.AlignRight
                                text: !entry ? "" : view.timeFirst ? entry.plays + " просл." : Stats.durationLabel(entry.seconds)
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
                    visible: tab.category === view.category && tab.count === 0
                    text: view.emptyLabel()
                    horizontalAlignment: Text.AlignHCenter
                    wrapMode: Text.WordWrap
                    color: "#a5a5a5"; font.pixelSize: 20
                }
            }
        }
    }

    Loader {
        anchors { top: titleBar.bottom; bottom: parent.bottom; left: parent.left; right: parent.right; topMargin: 16 }
        active: view.pickingYear || view.dateMode === "custom"
        sourceComponent: Component {
            Column {
                id: calendar
                spacing: 19
                Item {
                    visible: view.pickingYear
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
                    visible: view.dateError !== ""
                    horizontalAlignment: Text.AlignHCenter
                    wrapMode: Text.WordWrap
                    text: view.dateError
                    color: "#ffb5b5"; font.pixelSize: 19
                }
                Row {
                    x: 16; width: calendar.width - 32
                    spacing: 8
                    StatsButton {
                        width: (parent.width - parent.spacing) / 2; height: 55
                        visible: view.dateMode === "custom"
                        label: "Всё время"; outlined: true; selected: view.draftAllTime
                        enabled: view.historyReady
                        onClicked: view.selectAllTime()
                    }
                    StatsButton {
                        width: view.dateMode === "custom" ? (parent.width - parent.spacing) / 2 : parent.width
                        height: 55
                        label: "Применить"; selected: true
                        onClicked: view.applyPeriod()
                    }
                }
            }
        }
    }
    Loader {
        anchors { top: titleBar.bottom; bottom: parent.bottom; left: parent.left; right: parent.right; bottomMargin: 2 }
        active: view.wrappedEnabled && view.dateMode === "wrapped"
        source: active ? "StatsWrapped.qml" : ""
        onLoaded: item.open(view.wrappedYear, view.coverRequest.toString().replace(/request$/, ""))
    }
}
