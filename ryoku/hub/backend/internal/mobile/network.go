package mobile

import (
	"context"
	"crypto/tls"
	"errors"
	"net"
	"net/http"
	"net/netip"
	"slices"
	"strings"
	"syscall"
	"time"
)

type networkAddress struct {
	Kind string `json:"kind"`
	Host string `json:"host"`
}

type route struct {
	networkAddress
	device string
	prefix netip.Prefix
}

var tailnet = netip.MustParsePrefix("100.64.0.0/10")

func classify(device string, addr netip.Addr) string {
	if !addr.Is4() {
		return ""
	}
	if device == "tailscale0" && tailnet.Contains(addr) {
		return "tailscale"
	}
	if addr.IsPrivate() && (strings.HasPrefix(device, "wl") || strings.HasPrefix(device, "en") ||
		strings.HasPrefix(device, "eth") || strings.HasPrefix(device, "usb")) {
		return "lan"
	}
	return ""
}

func routes() []route {
	var list []route
	devices, _ := net.Interfaces()
	for _, nic := range devices {
		if nic.Flags&net.FlagUp == 0 {
			continue
		}
		addrs, _ := nic.Addrs()
		for _, a := range addrs {
			prefix, err := netip.ParsePrefix(a.String())
			if err != nil {
				continue
			}
			if kind := classify(nic.Name, prefix.Addr()); kind != "" {
				list = append(list, route{networkAddress{kind, prefix.Addr().String()}, nic.Name, prefix})
			}
		}
	}
	slices.SortFunc(list, func(a, b route) int { return strings.Compare(a.Kind, b.Kind) })
	return list
}

func (n route) accepts(client netip.Addr) bool {
	if n.Kind == "tailscale" {
		return tailnet.Contains(client)
	}
	return n.Kind == "lan" && client.IsPrivate() && n.prefix.Contains(client)
}

func localPeer(r *http.Request) bool {
	client, err := netip.ParseAddrPort(r.RemoteAddr)
	server, ok := r.Context().Value(http.LocalAddrContextKey).(*net.TCPAddr)
	if !ok || err != nil {
		return false
	}
	src, dst := client.Addr().Unmap(), server.AddrPort().Addr().Unmap()
	if dst.IsLoopback() {
		return src.IsLoopback()
	}
	for _, n := range routes() {
		if n.prefix.Addr() == dst && n.accepts(src) {
			return true
		}
	}
	return false
}

func (n route) listen() (net.Listener, error) {
	var lc net.ListenConfig
	if n.Kind == "tailscale" {
		// A 100.x source address alone doesn't establish that the packet arrived over Tailscale.
		lc.Control = func(_, _ string, c syscall.RawConn) error {
			var err error
			if e := c.Control(func(fd uintptr) {
				err = syscall.SetsockoptString(int(fd), syscall.SOL_SOCKET, syscall.SO_BINDTODEVICE, n.device)
			}); e != nil {
				return e
			}
			return err
		}
	}
	return lc.Listen(context.Background(), "tcp4", net.JoinHostPort(n.Host, "47618"))
}

func (s Service) listenNetworks(srv *http.Server) error {
	active := make(map[route]net.Listener)
	defer srv.Close()
	closed := make(chan route, 32)
	ticker := time.NewTicker(4 * time.Second)
	defer ticker.Stop()
	for {
		wanted := routes()
		for n, l := range active {
			if !slices.Contains(wanted, n) {
				delete(active, n)
				l.Close()
			}
		}
		joined := []networkAddress{}
		for _, n := range wanted {
			if active[n] == nil {
				l, err := n.listen()
				if err != nil {
					continue
				}
				active[n] = l
				go func() {
					if err := srv.Serve(tls.NewListener(l, srv.TLSConfig)); !errors.Is(err, net.ErrClosed) && !errors.Is(err, http.ErrServerClosed) {
						closed <- n
					}
				}()
			}
			joined = append(joined, n.networkAddress)
		}
		st, err := s.read()
		if err != nil {
			return err
		}
		if !slices.Equal(joined, st.Networks) {
			if err = s.change(func(st *state) error { st.Networks = joined; return nil }); err != nil {
				return err
			}
		}
		select {
		case n := <-closed:
			delete(active, n)
		case <-ticker.C:
		}
	}
}
