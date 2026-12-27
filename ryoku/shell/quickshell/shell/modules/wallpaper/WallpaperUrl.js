.pragma library

// A file path as a file:// address that Qt writes back unchanged. A literal
// # or ? cuts the address short and % starts an escape code, so those and the
// other characters Qt cannot carry plainly are percent-encoded. Nothing else
// is: Backdrop compares the address with what Qt gives back, and Qt writes a
// space or a letter beyond ASCII exactly as it arrived.
function file(path) {
    return "file://" + String(path || "")
        .replace(/[%#?"{}|<>^`\\\x00-\x1f\x7f]/g, c => encodeURIComponent(c));
}
