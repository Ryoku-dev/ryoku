.pragma library

var title = "Oni Helper";
var lead = "Oni Helper is set up in Ryoni.";

var sections = [
    { id: "helper", title: "Oni Helper" }
];

// The old keywords stay so a search for the switches, the model or the browser
// extension still lands here, now on the one row that opens Ryoni.
var keywords = ["browser extension", "model", "ember", "pi", "omp", "selection", "ryoni settings",
                "assistant", "provider", "chromium", "firefox", "install", "extension"];

var rows = [
    { id: "oni-settings", section: "helper", label: "Oni Helper settings", control: "action",
      command: ["ryoku-ryoni", "--oni-helper-settings"], actionText: "Open in Ryoni",
      detail: "Switches, model and browser extension are in Ryoni.",
      keywords: keywords }
];

// Ryoni has a package for pacman alone (ryoku-cli, internal/ryokuapps/list.go). From
// where the commands are: this system's name where there is none, "" where there is.
function without(out) {
    var has = function(name) { return new RegExp("/" + name + "$", "m").test(out); };
    if (has("pacman"))
        return "";
    if (has("xbps-install"))
        return "Void Linux";
    return has("rpm") && has("dnf5?") ? "Fedora" : "";
}

// The same row while something is missing. Neither installing Ryoni nor opening it
// brings Oni Helper: a button on Ryoni's own page does.
function state(ryoni, helper, system) {
    if (ryoni && helper)
        return {};
    if (ryoni)
        return { detail: "Oni Helper is not installed. Install it from Ryoni." };
    // no button: Ryoku apps does not offer it there
    if (system === "Fedora")
        return { control: "", detail: "Oni Helper needs Ryoni, and Ryoni is not available for Fedora yet." };
    if (system === "Void Linux")
        return { control: "", detail: "Oni Helper needs Ryoni, and Ryoni is not available for Void Linux yet." };
    return { control: "link", link: "ryoku-apps", actionText: "Install Ryoni",
             detail: helper ? "Install Ryoni to open Oni Helper settings."
                 : "Oni Helper is not installed. Install Ryoni first, then Oni Helper from it." };
}

// The look itself failed. Ryoni says the rest, if it is there
var unknown = { detail: "Could not check for Oni Helper. Looking again." };

var related = ["ryoku-apps"];
