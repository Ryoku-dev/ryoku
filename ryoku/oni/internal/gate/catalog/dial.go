package catalog

import (
	"context"
	"fmt"
	"net/netip"
	"slices"
	"syscall"
)

// sharedAddressSpace is 100.64.0.0/10, the carrier-grade NAT range, which
// reaches other customers' machines rather than the internet.
var sharedAddressSpace = netip.MustParsePrefix("100.64.0.0/10")

// privateAddress is an address on this computer or a private network.
func privateAddress(ip netip.Addr) bool {
	ip = ip.Unmap()
	return ip.IsLoopback() || ip.IsPrivate() || sharedAddressSpace.Contains(ip)
}

// forbiddenAddress is an address no model provider is reached at: link-local
// (where cloud metadata services live), a known metadata service, or one
// that names no single machine.
func forbiddenAddress(ip netip.Addr) bool {
	ip = ip.Unmap()
	return ip.IsLinkLocalUnicast() || ip.IsLinkLocalMulticast() || ip.IsMulticast() ||
		ip.IsUnspecified() || slices.Contains(metadataAddresses, ip)
}

type allowPrivateKey struct{}

// ContextWithProvider marks ctx as a request to p, so DialControl knows
// whether p may be reached on this computer or a private network: only a
// custom provider saved with AllowPrivate may.
func ContextWithProvider(ctx context.Context, p Provider) context.Context {
	return context.WithValue(ctx, allowPrivateKey{}, p.Custom && p.AllowPrivate)
}

// DialControl checks the address a provider's name resolved to, just before
// the connection is made, for net.Dialer.ControlContext: a name that
// resolves somewhere other than where it did when it was saved (or to a
// metadata service) is caught here, where a check of the saved text is
// not. A link-local or metadata address is always refused; an address on
// this computer or a private network only when ctx says the provider may
// be reached there.
func DialControl(ctx context.Context, _, address string, _ syscall.RawConn) error {
	addrPort, err := netip.ParseAddrPort(address)
	if err != nil {
		return fmt.Errorf("Oni could not read the address %s it was about to connect to.", address)
	}
	ip := addrPort.Addr().Unmap()
	if forbiddenAddress(ip) {
		return fmt.Errorf("Oni will not connect to %s: it is a link-local or cloud metadata address, which no model provider uses.", ip)
	}
	if allowed, _ := ctx.Value(allowPrivateKey{}).(bool); privateAddress(ip) && !allowed {
		return fmt.Errorf("Oni will not connect to %s: it is on this computer or a private network, and the provider was not saved to reach one.", ip)
	}
	return nil
}
