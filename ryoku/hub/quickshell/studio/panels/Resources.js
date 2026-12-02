.pragma library

// the outside sites the Resources section brings designs from. Names are the sites' own and
// stay as they are; what each is for and how to bring it in are worded by the panel, by key

var sources = [
    { id: "emblemsbf", name: "Emblems BF", url: "https://en.emblemsbf.com", kind: "layers", howTo: "copy" },
    { id: "gtalogo", name: "GTA Logo", url: "https://en.gtalogo.com", kind: "picture", howTo: "copy" },
    { id: "iconify", name: "Iconify", url: "https://icon-sets.iconify.design", kind: "vector", howTo: "svg" },
    { id: "any", name: "", url: "", kind: "vector", howTo: "markup" }
];

// pasted text is never run: these only look at it to decide what to offer. The backend takes
// at most 4 MiB, and text longer than this many characters is over that in any encoding
var MAX_LENGTH = 4 * 1024 * 1024;

function hasLink(text) {
    return /https:\/\/(?:[a-z]{2}\.)?(?:emblemsbf|gtalogo)\.com\/emblem-\d+\.html/.test(String(text || ""));
}

function looksBattlefield(text) {
    var t = String(text || "");
    if (/https:\/\/(?:[a-z]{2}\.)?emblemsbf\.com\//.test(t))
        return true;
    return /data\s*:\s*'\s*\[/.test(t) || /"objects"\s*:\s*\[/.test(t);
}
