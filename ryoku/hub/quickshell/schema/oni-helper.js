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

// The same row when Ryoni is not there. Ryoni installs Oni Helper itself,
// so Ryoni alone is enough to open the page.
var missing = { control: "link", link: "ryoku-apps", actionText: "Install Ryoni",
                detail: "Install Ryoni to open Oni Helper settings." };

var related = ["ryoku-apps"];
