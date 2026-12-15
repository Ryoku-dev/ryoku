package mobile

import (
	"context"
	"errors"
	"net/netip"
	"strings"
	"time"
)

// Match only the LAN peer of an authenticated Hub request. ADB names and
// Android model labels alone can't tell two phones apart.
func mirrorLAN(address string) string {
	p, err := netip.ParseAddrPort(address)
	host := p.Addr().Unmap()
	if err != nil || p.Port() == 0 || !host.Is4() || !host.IsPrivate() {
		return ""
	}
	return host.String()
}

func (s Service) mirrorHost(id string) string {
	if !validID(id) {
		return ""
	}
	st, err := s.read()
	if err != nil || st.Keys[id] == "" {
		return ""
	}
	phone := s.phoneStatus(id)
	// Leave time for Android Settings to show the pairing code while Hub is in the background.
	if age := time.Now().Unix() - phone.At; age < 0 || age > 120 {
		return ""
	}
	return phone.LAN
}

type mirrorPeer struct {
	State   string        `json:"state"`
	Host    string        `json:"host,omitempty"`
	Connect string        `json:"connect,omitempty"`
	Pair    string        `json:"pair,omitempty"`
	Device  *mirrorDevice `json:"device,omitempty"`
}

func androidPeer(host, mdns string, devices []mirrorDevice) mirrorPeer {
	if host == "" {
		return mirrorPeer{State: "lan-required"}
	}
	p := mirrorPeer{Host: host, State: "unseen"}
	const connect = "_adb-tls-connect._tcp"
	var serial string
	instances := map[string]string{}
	for _, line := range strings.Split(mdns, "\n") {
		fields := strings.Fields(line)
		if len(fields) != 3 {
			continue
		}
		instance, kind, address := fields[0], strings.TrimSuffix(fields[1], "."), fields[2]
		if kind == connect {
			if previous, ok := instances[instance]; ok && previous != address {
				instances[instance] = ""
			} else {
				instances[instance] = address
			}
		}
		if mirrorLAN(address) != host {
			continue
		}
		switch kind {
		case connect:
			if p.Connect != "" && (p.Connect != address || instance != serial) {
				return mirrorPeer{Host: host, State: "ambiguous"}
			}
			p.Connect, serial = address, instance
		case "_adb-tls-pairing._tcp":
			if p.Pair != "" && p.Pair != address {
				return mirrorPeer{Host: host, State: "ambiguous"}
			}
			p.Pair = address
		}
	}
	if serial != "" && instances[serial] != p.Connect {
		return mirrorPeer{Host: host, State: "ambiguous"}
	}
	if p.Connect != "" {
		p.State = "available"
	}
	for _, device := range devices {
		named := serial != "" && strings.TrimSuffix(device.Serial, ".") == serial+"."+connect
		if !named && (mirrorLAN(device.Serial) != host || (p.Connect != "" && p.Connect != device.Serial)) {
			continue
		}
		if device.State == "device" {
			if p.Device != nil && p.Connect == "" && p.Device.Serial != device.Serial {
				return mirrorPeer{Host: host, State: "ambiguous"}
			}
			if p.Device == nil || !named {
				p.Device = &device
			}
		} else if device.State == "unauthorized" || device.State == "no" {
			p.State = "unauthorized"
		} else if p.Connect == "" && p.State != "unauthorized" {
			p.State = "offline"
		}
	}
	if p.Device != nil {
		p.State = "ready"
	} else if p.Pair != "" {
		p.State = "pairing"
	}
	return p
}

func discoverAndroid(parent context.Context, adb, host string) ([]mirrorDevice, mirrorPeer, error) {
	ctx, cancel := context.WithTimeout(parent, 4*time.Second)
	defer cancel()
	output, err := adbRun(ctx, adb, "", "devices", "-l")
	if err != nil {
		return nil, mirrorPeer{}, errors.New("could not read Android devices. Check the ADB connection")
	}
	all := adbList(output)
	var mdns string
	if host != "" {
		mdns, _ = adbRun(ctx, adb, "", "mdns", "services")
	}
	return all, androidPeer(host, mdns, all), nil
}

func connectPhone(parent context.Context, adb, host string) (mirrorDevice, error) {
	if host == "" {
		return mirrorDevice{}, errors.New("open Hub on this phone over the same Wi-Fi and try again")
	}
	ctx, cancel := context.WithTimeout(parent, 11*time.Second)
	defer cancel()
	_, p, err := discoverAndroid(ctx, adb, host)
	if err != nil {
		return mirrorDevice{}, err
	}
	if p.Device != nil {
		return *p.Device, nil
	}
	if p.State == "available" {
		if adbWireless(ctx, adb, "connect", p.Connect, nil) == nil {
			for range 4 {
				select {
				case <-ctx.Done():
					return mirrorDevice{}, errors.New("Android took too long to connect. Try again")
				case <-time.After(200 * time.Millisecond):
				}
				_, next, err := discoverAndroid(ctx, adb, host)
				if err != nil || next.Connect != p.Connect {
					break
				}
				if next.Device != nil {
					return *next.Device, nil
				}
			}
		}
		return mirrorDevice{}, errors.New("Android did not authorize the connection. Use Pair with code in Super + K → Phone → Mirror screen")
	}
	return mirrorDevice{}, errors.New("check this phone in Super + K → Phone → Mirror screen")
}
