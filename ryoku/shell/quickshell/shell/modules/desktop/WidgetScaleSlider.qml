pragma ComponentBehavior: Bound
import QtQuick

// Keep the face at its committed layout until the host saves on release.
MenuSlider {
    id: size

    required property Item slot
    from: 0.5
    to: 2.5
    step: 0.02
    valueText: Math.round(size.displayValue * 100) + "%"

    Binding {
        target: size.slot
        property: "inspectorScale"
        when: size.slot !== null && size.pressed
        value: size.displayValue
    }
}
