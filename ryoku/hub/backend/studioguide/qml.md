# Your own QML

On this machine a design may draw anything QML can: shaders, particles, a
canvas, live readings. It runs with your own rights, so only bring in QML you
wrote or have read.

    ryoku-hub studio import <id> Rain.qml               # answers {"qml":"Rain.qml",...}
    ryoku-hub studio add <id> qml src=Rain.qml plane=art1 w=1 h=1

Import it again after a change and an open card draws the new one. The file is
one Item, sized by its layer. Declare any of these and the card sets them:

    import QtQuick
    Item {
        property real time: 0        // seconds into the loop
        property real loop: 2        // the loop's length
        property bool playing: false // false while the card is at rest
        property var colors: ({})    // ink, accent, plate, rim
        Rectangle {
            width: parent.width * 0.1; height: width; radius: width / 2
            color: parent.colors.accent || "white"
            x: (parent.width - width) * (0.5 + 0.5 * Math.sin(2 * Math.PI * parent.time / parent.loop))
        }
    }

Draw from `time`, not from a Timer or an Animation: then the loop closes, and
the pictures and GIFs made of the card match it.

To draw the whole card yourself, import a file and make it the face:

    ryoku-hub studio import <id> MyCard.qml
    ryoku-hub studio set <id> face=MyCard.qml
    ryoku-hub studio unset <id> face                    # Ryoku's card again

The face is an Item of 630 by 880. Besides the four above it may declare
`property var planes`, the drawn planes by name, each an Item to put in a
`ShaderEffectSource { sourceItem: face.planes.art1 }`, and `property var card`,
the card it stands on: `card.name`, `card.tagline`, `card.power`, `card.tier.name`,
`card.threads`, `card.ramGb`, `card.typeLine`, `card.foil` for the tilt. Classic draws the
card code at 550, 608 and 666 from the top. Free canvas draws one movable
sticker above the face instead. See `studio guide share`. A face that fails to load
leaves Ryoku's card in its place. Card Studio shows what Qt said, and
`studio render` answers with it under `problems`.

What leaves this machine: `studio render` pictures and GIFs show your QML, and
anyone can look at them. A design pack holds QML layers as the pictures they draw
over one loop, and never a face. A card file is the one thing that carries your
QML: see `studio guide share`. The person who adds it runs it in a locked box
with no network and none of their files.
