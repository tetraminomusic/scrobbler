import QtQuick 2.3

Item {
    id: tile
    objectName: "walkmanStatsTile"
    property int iconTopMargin: 0
    signal clicked()

    Rectangle {
        width: 234
        height: 88
        x: 4
        y: tile.iconTopMargin
        color: hit.pressed ? "#232323" : "transparent"
        StatsGlyph { x: 14; anchors.verticalCenter: parent.verticalCenter; width: 37; height: 35 }
        Text {
            x: 68
            anchors.verticalCenter: parent.verticalCenter
            text: "Статистика"
            color: "#ebebeb"
            font { pixelSize: 25; weight: Font.Light }
        }
    }
    MouseArea { id: hit; anchors.fill: parent; onClicked: tile.clicked() }
}
