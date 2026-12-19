import QtQuick 2.3
import "." as Addons

Item {
    id: view
    objectName: "walkmanCassetteScreen"
    property var owner
    property bool revealed: false
    property real reelAngle: 0
    readonly property bool playing: Addons.Extras.playbackPlaying
    readonly property bool awake: Addons.Extras.applicationAwake
    readonly property string style: Addons.Extras.tapeMode
    readonly property var tags: owner && owner.meta_data ? owner.meta_data : ({})
    readonly property real progress: owner && owner.total_playback_time > 0 ?
        Math.max(0, Math.min(1, owner.currently_playing_time / owner.total_playback_time)) : 0

    function restartIdle() {
        revealed = false;
        if (playing && awake && visible) idle.restart(); else idle.stop();
    }
    onPlayingChanged: {
        if (playing && !revealed && awake) idle.restart();
        else idle.stop();
    }
    onAwakeChanged: restartIdle()
    onVisibleChanged: restartIdle()
    onOwnerChanged: restartIdle()
    Component.onCompleted: restartIdle()
    Timer { id: idle; interval: 6000; onTriggered: if (view.playing && view.awake && view.visible) view.revealed = true }
    Timer {
        interval: 55; repeat: true
        running: view.revealed && view.visible && view.awake && view.playing
        onTriggered: view.reelAngle = (view.reelAngle + 15) % 360
    }
    Connections {
        target: view.owner
        ignoreUnknownSignals: true
        onPressed: view.restartIdle()
        onReleased: view.restartIdle()
    }
    Connections {
        target: Addons.Extras
        onPlaybackInteraction: view.restartIdle()
    }

    Rectangle {
        id: overlay
        anchors.fill: parent
        visible: view.revealed
        color: "#090909"
        property color shell: view.style === "tape-charcoal" ? "#3b3d41" : view.style === "tape-amber" ? "#b67c39" : "#b9bec4"
        property color edge: view.style === "tape-charcoal" ? "#82868e" : "#dedede"
        property color label: view.style === "tape-amber" ? "#f2dfae" : view.style === "tape-charcoal" ? "#cdcfcf" : "#e5e6e5"
        Text {
            anchors.top: parent.top; anchors.topMargin: 30; anchors.horizontalCenter: parent.horizontalCenter
            text: "CASSETTE"; color: "#9c9c9c"; font.pixelSize: 17; font.letterSpacing: 4
        }
        Rectangle {
            id: tape
            width: Math.min(parent.width - 30, 440); height: width * 0.63
            anchors.centerIn: parent
            radius: 11; color: overlay.shell; border.color: overlay.edge; border.width: 2; antialiasing: true
            Rectangle {
                x: 19; y: 17; width: parent.width - 38; height: parent.height * 0.36
                color: overlay.label; radius: 4
                Rectangle { anchors.bottom: parent.bottom; height: 7; width: parent.width; color: view.style === "tape-amber" ? "#944e29" : "#44494b" }
                Text { x: 12; y: 8; width: parent.width - 73; elide: Text.ElideRight; textFormat: Text.PlainText; text: view.tags.artist_name || ""; color: "#333536"; font.pixelSize: 17 }
                Text { x: 12; y: 35; width: parent.width - 34; elide: Text.ElideRight; textFormat: Text.PlainText; text: view.tags.play_title || ""; color: "#151718"; font.pixelSize: 24; font.weight: Font.DemiBold }
                Text { anchors.right: parent.right; anchors.rightMargin: 10; y: 7; text: "A"; color: "#444444"; font.pixelSize: 20; font.weight: Font.Bold }
            }
            Rectangle {
                id: window
                anchors.horizontalCenter: parent.horizontalCenter
                y: parent.height * 0.42; width: parent.width - 92; height: parent.height * 0.31
                radius: 15; color: "#242320"; border.color: "#151515"; border.width: 2
                Rectangle {
                    anchors.centerIn: parent; width: parent.width * 0.79; height: parent.height * 0.46
                    radius: height/2; color: "#302b25"
                }
                Repeater {
                    model: 2
                    Item {
                        id: spool
                        width: window.height - 8; height: width
                        x: index === 0 ? 9 : window.width - width - 9
                        anchors.verticalCenter: parent.verticalCenter
                        Rectangle {
                            anchors.centerIn: parent; radius: width/2
                            width: spool.width * (0.66 + 0.30 * (index === 0 ? 1-view.progress : view.progress)); height: width
                            color: "#6e5038"; border.color: "#96775b"; border.width: 1; antialiasing: true
                        }
                        Item {
                            id: reel
                            objectName: "walkmanCassetteReel"
                            anchors.centerIn: parent; width: spool.width * 0.58; height: width
                            Rectangle { anchors.fill: parent; radius: width/2; color: "#c2c1b9"; border.color: "#88867d"; antialiasing: true }
                            Rectangle { anchors.centerIn: parent; width: parent.width*0.36; height: width; radius: width/2; color: "#282a2b"; antialiasing: true }
                            Repeater {
                                model: 6
                                Item {
                                    anchors.fill: parent; rotation: index*60
                                    Rectangle { anchors.horizontalCenter: parent.horizontalCenter; y: 3; width: 4; height: parent.height*0.22; radius: 1; color: "#555650" }
                                }
                            }
                            rotation: view.reelAngle
                        }
                    }
                }
            }
            Rectangle {
                anchors.horizontalCenter: parent.horizontalCenter; anchors.bottom: parent.bottom; anchors.bottomMargin: 9
                width: parent.width * 0.58; height: parent.height * 0.19
                radius: 6; color: Qt.darker(overlay.shell, 1.55); border.color: overlay.edge
                Row { anchors.centerIn: parent; spacing: 34
                    Repeater { model: 3; Rectangle { width: 11; height: 11; radius: 5.5; color: "#252525" } }
                }
            }
            Repeater {
                model: 4
                Rectangle {
                    x: index % 2 === 0 ? 7 : tape.width - 17; y: index < 2 ? 7 : tape.height - 17
                    width: 10; height: 10; radius: 5; color: "#828282"; border.color: "#6e6e6e"
                    Rectangle { anchors.centerIn: parent; width: 6; height: 1; color: "#404040"; rotation: 40 }
                }
            }
        }
        Column {
            anchors { top: tape.bottom; topMargin: 24; left: parent.left; right: parent.right; margins: 16 }
            spacing: 12
            Rectangle {
                width: parent.width; height: 3; color: "#444444"
                Rectangle { width: parent.width * view.progress; height: 3; color: overlay.shell }
            }
            Text { width: parent.width; text: "Коснитесь экрана для возврата"; horizontalAlignment: Text.AlignHCenter; color: "#a4a4a4"; font.pixelSize: 18 }
        }
        MouseArea { anchors.fill: parent; onClicked: view.restartIdle() }
    }
}
