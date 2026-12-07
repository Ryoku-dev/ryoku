package local

import (
	"fmt"
	"net"
	"net/netip"
	"syscall"
)

// onlyPrivate refuses a connection to an address that is neither loopback nor
// on a private network, whatever name led there: a setting that points a
// local provider at the internet must not send it prompts.
func onlyPrivate(_, address string, _ syscall.RawConn) error {
	host, _, err := net.SplitHostPort(address)
	if err != nil {
		return err
	}
	ip, err := netip.ParseAddr(host)
	if err != nil {
		return err
	}
	ip = ip.Unmap()
	if !ip.IsLoopback() && !ip.IsPrivate() {
		return fmt.Errorf("%s is not on this computer or the local network", host)
	}
	return nil
}
