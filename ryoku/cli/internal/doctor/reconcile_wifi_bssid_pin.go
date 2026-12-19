package doctor

import (
	"strings"

	"ryoku-cli/internal/sys"
	i18n "ryoku-i18n"
)

// ---- reconciler: Wi-Fi profiles pinned to one access point -------------------
//
// The Hub's Connections page used to join a band-picked network through
// `nmcli dev wifi connect <BSSID>`, which writes 802-11-wireless.bssid into
// the saved profile. A BSSID-pinned profile can never roam: on a multi-AP
// 5 GHz network the access points steer the client between themselves, the
// pinned profile forces it back, and the association cycles. The reports read
// as "the 5 GHz connection keeps reconnecting", and the same network works
// from nmtui, which joins by SSID with no pin. The Hub now pins only the band
// (802-11-wireless.band), which keeps the 5 GHz choice without freezing the
// AP. Profiles already written by the old join keep the stale pin across
// updates, so this check drops it: every Wi-Fi profile whose bssid is set
// loses the pin, and the client roams inside whatever band the profile names.
//
// Silent on a box with no Wi-Fi profiles, and on profiles with no pin, which
// is every profile a current Hub or nmtui joined.
//
// Under the iwd backend the band lock goes too. NetworkManager lists every
// network it is not joined to at a made-up 2417 MHz there, so the shell wrote
// band=bg for 5 GHz networks, and a band=a profile can fail a manual join.

// pinnedBssidProfile is one saved Wi-Fi profile and the AP it is stuck to.
type pinnedBssidProfile struct {
	name  string
	bssid string
	band  string // only read while the backend is iwd
}

// nmBackendIsIwd reports whether NetworkManager's merged config picks iwd. A
// var so a test picks the backend without NetworkManager on the box.
var nmBackendIsIwd = func() bool {
	out, err := sys.RunOut("NetworkManager", "--print-config")
	return err == nil && printConfigNamesIwd(out)
}

// printConfigNamesIwd reads `NetworkManager --print-config` output. An unset
// backend is NetworkManager's built-in default, wpa_supplicant. pure.
func printConfigNamesIwd(out string) bool {
	backend := ""
	for _, line := range strings.Split(out, "\n") {
		key, value, ok := strings.Cut(strings.TrimSpace(line), "=")
		if ok && strings.TrimSpace(key) == "wifi.backend" {
			backend = strings.ToLower(strings.TrimSpace(value))
		}
	}
	return backend == "iwd"
}

// listPinnedBssidProfiles reads the Wi-Fi profiles and their bssid pins. A var
// so a test drives the verdict without NetworkManager on the box.
var listPinnedBssidProfiles = func() ([]pinnedBssidProfile, error) {
	names, err := sys.RunOut("nmcli", "-t", "-f", "NAME,TYPE", "connection", "show")
	if err != nil {
		return nil, err
	}
	iwd := nmBackendIsIwd()
	var pinned []pinnedBssidProfile
	for _, line := range strings.Split(names, "\n") {
		fields := terseFields(line)
		if len(fields) < 2 || fields[1] != "802-11-wireless" || fields[0] == "" {
			continue
		}
		bssid, err := sys.RunOut("nmcli", "-g", "802-11-wireless.bssid", "connection", "show", fields[0])
		if err != nil {
			continue
		}
		band := ""
		if iwd {
			band, _ = sys.RunOut("nmcli", "-g", "802-11-wireless.band", "connection", "show", fields[0])
		}
		p := pinnedBssidProfile{name: fields[0], bssid: strings.TrimSpace(bssid), band: strings.TrimSpace(band)}
		if p.bssid != "" || p.band != "" {
			pinned = append(pinned, p)
		}
	}
	return pinned, nil
}

// terseFields splits one `-t` nmcli line on unescaped colons, undoing the
// `\\:` and `\\\\` escaping nmcli applies inside values, so a profile whose
// name contains a colon (or a backslash) survives the round trip.
func terseFields(line string) []string {
	var fields []string
	var cur strings.Builder
	for i := 0; i < len(line); i++ {
		switch c := line[i]; c {
		case '\\':
			if i+1 < len(line) && (line[i+1] == ':' || line[i+1] == '\\') {
				cur.WriteByte(line[i+1])
				i++
			} else {
				cur.WriteByte(c)
			}
		case ':':
			fields = append(fields, cur.String())
			cur.Reset()
		default:
			cur.WriteByte(c)
		}
	}
	fields = append(fields, cur.String())
	return fields
}

// unpinArgs is the nmcli modify that clears what p pins. nmcli's modify clears
// a string property with an empty value. The band is only listed under iwd,
// so under wpa_supplicant a profile keeps its band and roams inside it. pure.
func unpinArgs(p pinnedBssidProfile) []string {
	args := []string{"nmcli", "connection", "modify", p.name}
	if p.bssid != "" {
		args = append(args, "802-11-wireless.bssid", "")
	}
	if p.band != "" {
		args = append(args, "802-11-wireless.band", "")
	}
	return args
}

// unpinBssidProfile drops the pins from one profile. A var so a test records
// the repairs without touching a real profile store.
var unpinBssidProfile = func(p pinnedBssidProfile) error {
	return sys.Sudo(unpinArgs(p)...)
}

// planWifiBssidPins turns the observed pins into a result. pure.
func planWifiBssidPins(pinned []pinnedBssidProfile, err error, checkOnly bool, unpin func(pinnedBssidProfile) error) recResult {
	if err != nil {
		return warnRes(i18n.T("could not read the Wi-Fi profiles; leaving any access-point pin alone: %v"), err)
	}
	if len(pinned) == 0 {
		return okRes(i18n.T("no Wi-Fi profile is pinned to one access point or band"))
	}
	names := make([]string, len(pinned))
	for i, p := range pinned {
		names[i] = p.name
	}
	joined := strings.Join(names, ", ")
	if checkOnly {
		return wouldRes(i18n.T("%d Wi-Fi profile(s) are pinned to one access point or band: %s"),
			len(pinned), joined).
			withFix(i18n.T("ryoku doctor drops the pin so the network roams again"))
	}
	var failed []string
	for _, p := range pinned {
		if err := unpin(p); err != nil {
			failed = append(failed, p.name)
		}
	}
	if len(failed) > 0 {
		return failRes(i18n.T("could not unpin %d access-point-pinned profile(s): %s"),
			len(failed), strings.Join(failed, ", ")).
			withFix("ryoku doctor")
	}
	return fixedRes(i18n.T("dropped the access-point or band pin from %d Wi-Fi profile(s): %s"),
		len(pinned), joined)
}

func reconcileWifiBssidPin(checkOnly bool) recResult {
	pinned, err := listPinnedBssidProfiles()
	return planWifiBssidPins(pinned, err, checkOnly, unpinBssidProfile)
}
