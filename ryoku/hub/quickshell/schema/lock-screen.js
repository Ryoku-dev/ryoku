.pragma library

var title = "Lock screen";
var lead = "The design your lock screen and sign-in screen wear. A design changes the look, never how you unlock.";

var sections = [
    { id: "design", title: "Lock screen design" },
    { id: "this-design", title: "This design" },
    { id: "password-prompt", title: "Password prompt" },
    { id: "unlocking", title: "Unlocking" }
];

var designBind = { store: "lockdesign", key: "active" };

// shell.json designs.lockscreen: a subshell's lock screen, when set, draws instead of the built-in designs
var partBind = { store: "settings", key: "designs.lockscreen", fallback: "ryoku" };

function subshellLock(selected) {
    var id = String(selected || "");
    return id !== "" && id !== partBind.fallback;
}

// template rows feed search only; the page draws them itself
var rows = [
    { id: "design-gallery", section: "design", label: "Lock screen design", template: true,
      detail: "Choose the design of the lock screen and the sign-in screen",
      keywords: ["skin", "theme", "look", "style", "greeter", "sddm", "qylock", "orbital", "tape", "clockwork", "lockscreen"] },
    { id: "browse-store", section: "design", label: "Get more designs",
      detail: "Subshells in Ryostore bring their own; each shows up here once you have it",
      keywords: ["store", "download", "ryostore", "skins", "subshells"], control: "handoff",
      command: ["ryostore", "open", "subshells"], actionText: "Open Ryostore" },

    { id: "preview", section: "this-design", label: "Preview", template: true,
      detail: "Try the design on the real lock screen, then unlock to come back",
      keywords: ["test", "try", "lock now", "see"] },
    { id: "key-prompts", section: "this-design", label: "Security key prompts", template: true,
      detail: "Whether this design can ask for a security key's PIN",
      keywords: ["yubikey", "fido", "pin", "passkey"] },
    { id: "clock", section: "this-design", label: "Clock", template: true,
      detail: "The lock screen's clock follows your 24-hour time setting",
      keywords: ["24-hour", "12-hour", "time format", "am", "pm"] },

    { id: "retry-prompt", section: "password-prompt", label: "Retry a waiting password prompt",
      detail: "An empty Enter, a click or moving the mouse restarts a prompt that is stuck waiting. Applies from the next lock.",
      keywords: ["auth retry", "stuck", "waiting", "pam", "prompt", "restart prompt", "fingerprint wait", "password"],
      control: "toggle", bind: { store: "lockprompt", key: "retry" }, "default": false },

    { id: "face-unlock", section: "unlocking", label: "Unlock with your face",
      detail: "The infrared camera looks for you first, and a typed password is checked once it finishes. Less secure than a password. Applies from the next lock.",
      keywords: ["face", "howdy", "facelock", "camera", "infrared", "biometric", "windows hello"],
      control: "toggle", bind: { store: "lockprompt", key: "face" }, "default": false,
      when: { bind: { store: "lockprompt", key: "faceReady" }, is: [true] } },
    { id: "unlocking", section: "unlocking", label: "Unlocking", template: true,
      detail: "Password, fingerprint and security keys, in Sign-in & security",
      keywords: ["password", "fingerprint", "security key", "unlock", "pam"] }
];

// A face row hidden by `when` is still found by search, so once the lock has said face unlock cannot
// run here (ready === false) the row stays, switched off, with the reason. Unknown shows nothing yet.
function adapt(rows, ready) {
    if (ready !== false)
        return rows;
    return rows.map(r => {
        if (r.id !== "face-unlock")
            return r;
        var open = Object.assign({}, r, { unavailable: "Needs Howdy or FaceLock set up with an infrared camera, which this PC does not have yet" });
        delete open.when;
        return open;
    });
}

var related = ["power", "time-language", "wallpaper-colours"];
