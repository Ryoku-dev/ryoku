.pragma library

// The Connections page's tab strip, shared with the Hub's global search so a
// search hit and the panel it opens can never name different tabs. `desc` and
// `keywords` are search vocabulary, not UI copy: they let "wireguard",
// "encrypted DNS" or "pair a device" reach the panel that owns them. The field
// names are quoted like the other schemas so the translation extractor reads
// the label, description and keywords instead of leaving them English-only.
var tabs = [
    { "key": "wifi", "label": "Wi-Fi", "desc": "Networks, saved connections, IP settings and the kill switch",
      "keywords": "wifi wi-fi wireless network ssid password saved hidden ip address mac random kill switch" },
    { "key": "ethernet", "label": "Ethernet", "desc": "Wired connections and their IP settings",
      "keywords": "ethernet cable wired lan link ip address dhcp" },
    { "key": "bluetooth", "label": "Bluetooth", "desc": "Adapter power, pairing and connected devices",
      "keywords": "bluetooth bt pair pairing device adapter discover connect" },
    { "key": "hotspot", "label": "Hotspot", "desc": "Share this connection over Wi-Fi",
      "keywords": "hotspot tether share ssid network name password wpa" },
    { "key": "vpn", "label": "VPN", "desc": "Add, edit and connect VPN profiles",
      "keywords": "vpn wireguard openvpn profile tunnel import connection" },
    { "key": "dns", "label": "DNS", "desc": "DNS servers, encrypted DNS and per-connection overrides",
      "keywords": "dns server resolver doh dot encrypted over tls override" },
    { "key": "phone", "label": "Phone", "desc": "Connect an Android phone for mirroring, clipboard and files",
      "keywords": "phone android scrcpy mirror clipboard usb wireless adb" }
];
