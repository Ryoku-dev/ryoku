package connect

import (
	"context"
	"errors"
	"net"
	"net/netip"
	"strconv"
	"strings"
)

// forbidden are the ranges a credential may not reach without allowPrivate
// beyond what netip already names (loopback, private, link-local, multicast,
// unspecified): carrier-grade NAT, the IETF, documentation and benchmark
// blocks, the reserved class E block, the IPv6 tunnelling blocks that carry
// an IPv4 address inside, and the cloud metadata addresses that are not
// link-local.
var forbidden = []netip.Prefix{
	netip.MustParsePrefix("0.0.0.0/8"),
	netip.MustParsePrefix("100.64.0.0/10"),
	netip.MustParsePrefix("192.0.0.0/24"),
	netip.MustParsePrefix("192.0.2.0/24"),
	netip.MustParsePrefix("198.18.0.0/15"),
	netip.MustParsePrefix("198.51.100.0/24"),
	netip.MustParsePrefix("203.0.113.0/24"),
	netip.MustParsePrefix("240.0.0.0/4"),
	netip.MustParsePrefix("168.63.129.16/32"),
	netip.MustParsePrefix("2001::/23"),
	netip.MustParsePrefix("2001:db8::/32"),
	netip.MustParsePrefix("2002::/16"),
}

// globalIPv6 is the only IPv6 block a credential may reach; it leaves out
// unique-local, link-local, multicast, NAT64 and the forms that embed an
// IPv4 address.
var globalIPv6 = netip.MustParsePrefix("2000::/3")

// public reports whether a credential may reach address without
// allowPrivate. An IPv4 address written inside IPv6 is judged as the IPv4
// address it is.
func public(address netip.Addr) bool {
	address = address.Unmap()
	if !address.IsGlobalUnicast() || address.IsPrivate() || address.IsLoopback() ||
		address.IsLinkLocalUnicast() || address.IsMulticast() || address.IsUnspecified() {
		return false
	}
	if address.Is6() && !globalIPv6.Contains(address) {
		return false
	}
	for _, prefix := range forbidden {
		if prefix.Contains(address) {
			return false
		}
	}
	return true
}

// numericHost reports whether host is made only of number-like labels
// (decimal, octal with a leading zero, or hex with 0x) without being a
// plain dotted IPv4 address. Some resolvers read such a host as an address,
// so 2130706433 or 0x7f.1 would reach 127.0.0.1 under a name the checks
// never saw as one.
func numericHost(host string) bool {
	for label := range strings.SplitSeq(strings.ToLower(host), ".") {
		if label == "" {
			continue
		}
		digits := "0123456789"
		if rest, ok := strings.CutPrefix(label, "0x"); ok {
			label, digits = rest, "0123456789abcdef"
		}
		if strings.Trim(label, digits) != "" {
			return false
		}
	}
	return true
}

// refusedError is a refusal of where a request would go, told as a sentence.
type refusedError struct{ message string }

func (e *refusedError) Error() string { return e.message }

// dialFunc returns the dial a transport uses. It resolves the host once,
// refuses the connection when any address is one the credential may not
// reach, and dials only the addresses it checked, so a second answer from
// the resolver never decides where the bytes go.
func (c *Client) dialFunc(allowPrivate bool) func(ctx context.Context, network, address string) (net.Conn, error) {
	return func(ctx context.Context, network, address string) (net.Conn, error) {
		host, portText, err := net.SplitHostPort(address)
		if err != nil {
			return nil, err
		}
		port, err := strconv.ParseUint(portText, 10, 16)
		if err != nil {
			return nil, &refusedError{"The port " + portText + " is not a port number."}
		}
		addresses, err := c.lookup(ctx, host)
		if err != nil {
			return nil, err
		}
		if len(addresses) == 0 {
			return nil, &refusedError{"No address was found for " + host + "."}
		}
		for i, a := range addresses {
			addresses[i] = a.Unmap()
			if !allowPrivate && !public(addresses[i]) {
				return nil, &refusedError{"The address of " + host + " is on this machine or a private network, which this credential may not reach."}
			}
		}
		var lastErr error
		for _, a := range addresses {
			conn, err := c.dial(ctx, network, netip.AddrPortFrom(a, uint16(port)).String())
			if err == nil {
				return conn, nil
			}
			lastErr = err
		}
		return nil, lastErr
	}
}

// lookup returns host as an address when it is one, and otherwise asks the
// resolver.
func (c *Client) lookup(ctx context.Context, host string) ([]netip.Addr, error) {
	if address, err := netip.ParseAddr(host); err == nil {
		return []netip.Addr{address}, nil
	}
	addresses, err := c.resolve(ctx, host)
	if err != nil {
		var dnsErr *net.DNSError
		if errors.As(err, &dnsErr) && dnsErr.IsNotFound {
			return nil, &refusedError{"No address was found for " + host + "."}
		}
		return nil, err
	}
	return addresses, nil
}
