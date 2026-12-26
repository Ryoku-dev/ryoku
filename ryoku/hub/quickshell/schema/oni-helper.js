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

// The same row while something is missing. Neither installing Ryoni nor opening it
// brings Oni Helper: a button on Ryoni's own page does.
function state(ryoni, helper) {
    if (ryoni && helper)
        return {};
    if (ryoni)
        return { detail: "Oni Helper is not installed. Install it from Ryoni." };
    return { control: "link", link: "ryoku-apps", actionText: "Install Ryoni",
             detail: helper ? "Install Ryoni to open Oni Helper settings."
                 : "Oni Helper is not installed. Install Ryoni first, then Oni Helper from it." };
}

// The look itself failed. Ryoni says the rest, if it is there
var unknown = { detail: "Could not check for Oni Helper. Looking again." };

var related = ["ryoku-apps"];
