import QtQuick 2.3
import "qrc:/components"
import "." as Addons

Column {
    width: 480
    SettingItemCheckbox {
        title: "Часы в строке состояния"
        checked: Addons.Extras.clockEnabled
        onClicked: Addons.Extras.setClock(!Addons.Extras.clockEnabled, Addons.Extras.clockCentered)
    }
    SettingItemNormal {
        title: "Положение часов"
        description: Addons.Extras.clockCentered ? "По центру" : "Справа"
        onClicked: Addons.Extras.setClock(Addons.Extras.clockEnabled, !Addons.Extras.clockCentered)
    }
    Text {
        width: parent.width - 40; x: 20
        visible: text !== ""
        text: Addons.Extras.saveError
        color: "#ffb5b5"; font.pixelSize: 18
    }
}
