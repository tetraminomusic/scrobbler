import QtQuick 2.3

Item {
    id: glyph
    width: 40
    height: 36
    property color ink: "#d7d7d7"

    Row {
        anchors.fill: parent
        spacing: glyph.width / 10
        Repeater {
            model: [0.42, 0.68, 0.95]
            Item {
                width: (glyph.width - 2 * parent.spacing) / 3
                height: glyph.height
                Rectangle {
                    anchors.bottom: parent.bottom
                    width: parent.width
                    height: Math.round(glyph.height * modelData)
                    color: glyph.ink
                    radius: 1
                }
            }
        }
    }
}
