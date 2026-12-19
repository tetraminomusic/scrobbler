import QtQuick 2.3

Item {
    id: control
    property string label
    property bool selected: false
    property bool outlined: false
    property bool underline: false
    property bool chevron: false
    property int textSize: 20
    property color selectedColor: "#e5e5e5"
    property color selectedTextColor: "#000000"
    signal clicked()
    height: 50

    Rectangle {
        anchors.fill: parent
        color: control.selected && !control.underline ? control.selectedColor : hit.pressed ? "#272727" : "transparent"
        border.width: control.outlined ? 1 : 0
        border.color: "#505050"
    }
    Rectangle {
        visible: control.underline && control.selected
        anchors { left: parent.left; right: parent.right; bottom: parent.bottom }
        height: 2
        color: "#e5e5e5"
    }
    Text {
        anchors { fill: parent; leftMargin: 3; rightMargin: control.chevron ? 26 : 3 }
        horizontalAlignment: Text.AlignHCenter
        verticalAlignment: Text.AlignVCenter
        elide: Text.ElideRight
        textFormat: Text.PlainText
        text: control.label
        color: control.selected && !control.underline ? control.selectedTextColor : control.selected ? "#f2f2f2" : "#bdbdbd"
        font { pixelSize: control.textSize; weight: Font.Light }
    }
    Item {
        visible: control.chevron
        anchors { right: parent.right; rightMargin: 9; verticalCenter: parent.verticalCenter }
        width: 14; height: 8
        Repeater {
            model: 2
            Rectangle {
                x: index * 6; y: 3
                width: 9; height: 2
                rotation: index === 0 ? 45 : -45
                color: "#bdbdbd"
                antialiasing: true
            }
        }
    }
    MouseArea { id: hit; anchors.fill: parent; onClicked: control.clicked() }
}
