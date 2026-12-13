function deviceFrom(d) {
    if (!d || typeof d.address !== "string" || d.address.length === 0)
        return null;
    return {
        address: d.address,
        name: typeof d.name === "string" ? d.name : "",
        deviceName: typeof d.deviceName === "string" ? d.deviceName : "",
        icon: typeof d.icon === "string" ? d.icon : "",
        paired: d.paired === true,
        bonded: d.bonded === true,
        trusted: d.trusted === true,
        blocked: d.blocked === true,
        connected: d.connected === true,
        battery: typeof d.battery === "number" ? d.battery : 0,
        batteryAvailable: d.batteryAvailable === true
    };
}

function frameFrom(f) {
    if (!f || typeof f !== "object" || typeof f.running !== "boolean")
        return null;
    var adapters = Array.isArray(f.adapters) ? f.adapters.filter(function (a) {
        return a && typeof a.path === "string";
    }) : [];
    var devices = Array.isArray(f.devices) ? f.devices.map(deviceFrom).filter(Boolean) : [];
    return { running: f.running, adapters: adapters, devices: devices };
}

function resolve(qsAdapter, qsEnabled, feed) {
    var gone = feed !== null && !feed.running;
    if (qsAdapter && !gone)
        return { useQuickshell: true, present: true, enabled: qsEnabled };
    var fallback = feed !== null && feed.running && feed.adapters.length > 0 ? feed.adapters[0] : null;
    return { useQuickshell: false, present: fallback !== null, enabled: fallback !== null && fallback.powered === true };
}

// A daemon snapshot is read-only. Only a live device can act directly.
function deviceAction(device, action) {
    if (!device || !/^(disconnect|remove|trust|untrust|block|unblock)$/.test(action))
        return null;
    if (typeof device.forget !== "function") {
        if (!/^([0-9a-f]{2}:){5}[0-9a-f]{2}$/i.test(device.address))
            return null;
        return ["bluetoothctl", action, device.address];
    }
    switch (action) {
    case "disconnect": device.disconnect(); break;
    case "remove": device.forget(); break;
    case "trust": case "untrust": device.trusted = action === "trust"; break;
    case "block": case "unblock": device.blocked = action === "block"; break;
    }
    return null;
}

if (typeof module !== "undefined" && module && module.exports)
    module.exports = { frameFrom, resolve, deviceAction };
