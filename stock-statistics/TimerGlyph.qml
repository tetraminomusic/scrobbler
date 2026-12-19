import QtQuick 2.3

Item {
    id: glyph
    property color ink: "#d8d8d8"
    Item {
        id: face
        width: Math.min(glyph.width, glyph.height) - 2
        height: width
        anchors.centerIn: parent
        readonly property real stroke: Math.max(1.5, width * 0.086)
        Rectangle {
            anchors.fill: parent
            radius: width / 2; color: "transparent"; border.color: glyph.ink
            border.width: face.stroke; antialiasing: true
        }
        Rectangle {
            width: face.stroke; height: face.height * 0.29
            x: (face.width-width)/2; y: face.height/2-height+width/2
            radius: width/2; color: glyph.ink; antialiasing: true
        }
        Rectangle {
            width: face.width*0.25; height: face.stroke
            x: face.width/2; y: (face.height-height)/2
            radius: height/2; color: glyph.ink; antialiasing: true
            transformOrigin: Item.Left; rotation: 45
        }
        Rectangle {
            width: face.stroke; height: width
            anchors.centerIn: parent
            radius: width/2; color: glyph.ink; antialiasing: true
        }
    }
}
