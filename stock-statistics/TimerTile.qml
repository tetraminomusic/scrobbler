import QtQuick 2.3

Item {
    id: tile
    objectName: "walkmanTimerTile"
    property int iconTopMargin: 0
    signal clicked()
    Rectangle {
        width: 234; height: 88; x: 4; y: tile.iconTopMargin
        color: hit.pressed ? "#232323" : "transparent"
        TimerGlyph { x: 13; anchors.verticalCenter: parent.verticalCenter; width: 39; height: 39 }
        Text {
            x: 72
            anchors.verticalCenter: parent.verticalCenter
            anchors.verticalCenterOffset: -2
            text: "Таймер сна"; color: "#ebebeb"
            font { pixelSize: 25; weight: Font.Light }
        }
    }
    MouseArea { id: hit; anchors.fill: parent; onClicked: tile.clicked() }
}
