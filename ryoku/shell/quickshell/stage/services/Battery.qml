pragma Singleton

import QtQuick
import Quickshell
import shell.services as Shell

// Reference-shaped battery readout for the adopted ii faces, backed only by
// Ryoku's daemon battery topic. Warnings and sounds belong to BatteryAlerts;
// nothing here notifies, suspends or polls.
Singleton {
    id: root

    readonly property int statePendingCharge: 5

    readonly property bool available: Shell.Battery.present
    readonly property bool isCharging: Shell.Battery.charging
    // The AC line, not the battery state, says whether a charger is attached:
    // a pack held at its charge limit reads Discharging or PendingCharge.
    readonly property bool isPluggedIn: Shell.Battery.onAc
    readonly property real percentage: Shell.Battery.pct / 100

    readonly property real timeToEmpty: Shell.Battery.timeToEmpty
    readonly property real timeToFull: Shell.Battery.timeToFull

    // A firmware charge limit shows on the wire as a pack on AC that stops
    // short of full and draws no charge current.
    readonly property bool chargeLimitReached: available && isPluggedIn && !isCharging
        && !Shell.Battery.full
        && (Shell.Battery.state === root.statePendingCharge
            || (Shell.Battery.discharging && Shell.Battery.energyRate < 0.5))
    readonly property bool atChargeCeiling: available
        && (chargeLimitReached || (isPluggedIn && Shell.Battery.full))
    readonly property real timeToFullEffective: chargeLimitReached ? 0 : timeToFull
}
