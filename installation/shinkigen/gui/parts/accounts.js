.pragma library

// the account rules of the text installer (installation/tui/accounts.go validateAccountName,
// validateUniqueAccountName, validateAccountFullName), shared by Account, People and Review.
// Each check returns "" or the sentence that says what is wrong, through the caller's `tr`

var reserved = ["root", "nobody", "nogroup", "bin", "daemon", "adm", "mail", "ftp",
    "http", "operator", "shutdown", "halt", "sync", "games", "man", "lp", "news", "uucp", "proxy",
    "backup", "list", "irc", "gnats", "dbus", "polkitd", "avahi", "cups", "sddm", "greeter"];

var nameRe = /^[a-z_][a-z0-9_-]{0,31}$/;

// a login name, unique among `taken`
function usernameError(name, taken, tr) {
    var n = String(name || "");
    if (n.length === 0)
        return tr("Choose a user name.");
    if (!nameRe.test(n))
        return tr("lowercase; start with a letter or _; 32 characters at most");
    if (reserved.indexOf(n) >= 0 || n.indexOf("systemd-") === 0)
        return tr("that name is reserved by the system");
    if ((taken || []).indexOf(n) >= 0)
        return tr("that account name is already in use");
    return "";
}

function fullNameError(name, tr) {
    var s = String(name || "");
    for (var i = 0; i < s.length; i++) {
        var c = s.charCodeAt(i);
        if (s[i] === ":" || c < 0x20 || c === 0x7f)
            return tr("full name contains an unsupported character");
    }
    return "";
}

// the bridge may publish a minimum (facts.limits.minPassword); the text installer asks only
// that a password is not empty
function passwordError(password, minimum, tr) {
    var p = String(password || "");
    if (p.length === 0)
        return tr("password cannot be empty");
    var min = Number(minimum) || 0;
    if (min > 1 && p.length < min)
        return tr("at least %1 characters").replace("%1", String(min));
    return "";
}

function confirmError(password, again, tr) {
    return String(password || "") === String(again || "") ? "" : tr("did not match, try again");
}

// "Ada María Lovelace" -> "ada": the first word, its accents dropped, only what an account
// name may hold
function suggest(fullName) {
    var first = String(fullName || "").trim().split(/\s+/)[0] || "";
    var out = first.normalize("NFD").replace(/[\u0300-\u036f]/g, "").toLowerCase()
        .replace(/[^a-z0-9_-]/g, "").replace(/^[^a-z_]+/, "");
    return out.slice(0, 32);
}

// up to two initials, in any script
function initials(fullName, username) {
    var w = String(fullName || "").trim().split(/\s+/).filter(function (x) { return x.length > 0; });
    if (w.length === 0) {
        var u = String(username || "");
        return u.length > 0 ? u.charAt(0).toUpperCase() : "";
    }
    var first = Array.from(w[0])[0] || "";
    var last = w.length > 1 ? (Array.from(w[w.length - 1])[0] || "") : "";
    return (first + last).toUpperCase();
}

// the extra accounts as a clean list
function people(answers) {
    var list = answers && answers.people ? Array.from(answers.people) : [];
    return list.filter(function (p) { return p && typeof p === "object"; });
}
