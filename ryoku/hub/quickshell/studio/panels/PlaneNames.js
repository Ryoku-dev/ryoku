.pragma library

// the one set of names for the card's planes; tr is I18n.tr

function label(name, tr) {
    switch (name) {
    case "background":
        return tr("Background");
    case "art0":
        return tr("Art 1");
    case "art1":
        return tr("Art 2");
    case "art2":
        return tr("Art 3");
    case "art3":
        return tr("Art 4");
    case "frame":
        return tr("Frame");
    case "emblem":
        return tr("Emblem");
    }
    return String(name);
}

// a line under the plane's name, where it needs one
function hint(name, tr) {
    return name === "emblem" ? tr("Shows in the badge seal, which only badge holders' cards draw") : "";
}
