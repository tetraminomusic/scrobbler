import QtQuick 2.3

Column {
    id: control
    property string caption
    property int count
    property int value
    property int rowHeight: 55
    property int visibleRows: 5
    property int valueFontSize: 23
    readonly property bool moving: wheel.moving
    readonly property real selectionCenter: drum.y + drum.height / 2
    property var labelFor
    signal chosen(int index)
    spacing: 9

    function align() {
        if (!wheel.moving && value >= 0 && value < count) {
            wheel.currentIndex = value
            wheel.positionViewAtIndex(value, ListView.Center)
        }
    }
    onValueChanged: align()
    onCountChanged: align()
    Component.onCompleted: align()

    Text {
        width: parent.width
        horizontalAlignment: Text.AlignHCenter
        text: control.caption
        color: "#b1b1b1"
        font.pixelSize: 18
    }
    Item {
        id: drum
        width: parent.width
        height: wheel.height
        Rectangle {
            anchors.verticalCenter: parent.verticalCenter
            width: parent.width
            height: wheel.rowHeight
            color: "#1d1d1d"
            border.color: "#686868"
        }
        ListView {
            id: wheel
            objectName: control.objectName + "List"
            readonly property int rowHeight: control.rowHeight
            width: parent.width
            height: rowHeight * control.visibleRows
            clip: true
            model: control.count
            boundsBehavior: Flickable.StopAtBounds
            snapMode: ListView.SnapToItem
            preferredHighlightBegin: Math.floor(control.visibleRows / 2) * rowHeight
            preferredHighlightEnd: preferredHighlightBegin + rowHeight
            highlightRangeMode: ListView.StrictlyEnforceRange
            highlightMoveDuration: 0
            maximumFlickVelocity: 1100
            onMovementEnded: if (currentIndex >= 0) control.chosen(currentIndex)

            delegate: Item {
                id: option
                width: wheel.width
                height: wheel.rowHeight
                Text {
                    anchors.centerIn: parent
                    text: control.labelFor ? control.labelFor(index) : ""
                    color: option.ListView.isCurrentItem ? "#ffffff" : "#828282"
                    font { pixelSize: option.ListView.isCurrentItem ? control.valueFontSize : 23; weight: Font.Light }
                }
                MouseArea {
                    anchors.fill: parent
                    onClicked: {
                        wheel.currentIndex = index
                        control.chosen(index)
                        control.align()
                    }
                    onWheel: {
                        var next = Math.max(0, Math.min(control.count - 1, control.value + (wheel.angleDelta.y > 0 ? -1 : 1)))
                        control.chosen(next)
                        control.align()
                    }
                }
            }
        }
    }
}
