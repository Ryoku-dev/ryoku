package catalog

import (
	"fmt"
	"net/netip"
	"net/url"
	"slices"
	"strings"
)

// metadataNames are the names cloud instances reach their metadata service
// by; a provider address naming one would hand prompts, and the key Kura
// attaches, to whatever answers there.
var metadataNames = []string{
	"metadata", "metadata.google.internal", "metadata.goog", "metadata.azure.com",
	"instance-data", "instance-data.ec2.internal",
}

// metadataAddresses are metadata services outside the link-local ranges.
var metadataAddresses = []netip.Addr{
	netip.MustParseAddr("fd00:ec2::254"),   // AWS over IPv6
	netip.MustParseAddr("100.100.100.200"), // Alibaba Cloud
}

// forbiddenHost says a custom provider's host is link-local or a cloud
// metadata service.
func forbiddenHost(host string) bool {
	host = strings.TrimSuffix(strings.ToLower(host), ".")
	if slices.Contains(metadataNames, host) {
		return true
	}
	ip, err := netip.ParseAddr(host)
	return err == nil && forbiddenAddress(ip)
}

// privateHost says a custom provider's host as typed names this computer
// or a private network. A name that resolves there is caught when it is
// dialled, by DialControl.
func privateHost(host string) bool {
	host = strings.TrimSuffix(strings.ToLower(host), ".")
	if host == "localhost" || strings.HasSuffix(host, ".localhost") {
		return true
	}
	ip, err := netip.ParseAddr(host)
	return err == nil && privateAddress(ip)
}

// origin is an address's host and port, the scheme's default port when it
// names none.
func origin(u *url.URL) string {
	port := u.Port()
	if port == "" {
		port = map[string]string{"http": "80", "https": "443"}[u.Scheme]
	}
	return strings.ToLower(u.Hostname()) + ":" + port
}

// reservedHeaders are headers the connection, the credential or the request
// body own; an extra header must not set them.
var reservedHeaders = []string{
	"host", "authorization", "proxy-authorization", "cookie", "x-api-key",
	"content-length", "transfer-encoding", "connection", "upgrade",
}

// checkHeaders refuses extra headers that would set what Oni or Kura owns,
// or that are not valid header text.
func checkHeaders(provider string, headers map[string]string) error {
	for name, value := range headers {
		lower := strings.ToLower(name)
		if !headerName(name) {
			return fmt.Errorf("The extra header %q of %s is not a valid header name.", name, provider)
		}
		if slices.Contains(reservedHeaders, lower) || strings.HasPrefix(lower, "sec-") || strings.HasPrefix(lower, "proxy-") {
			return fmt.Errorf("The extra header %s of %s is one Oni sets itself; leave it out.", name, provider)
		}
		if strings.ContainsFunc(value, func(r rune) bool { return r < ' ' && r != '\t' || r == 0x7f }) {
			return fmt.Errorf("The value of the extra header %s of %s holds a control character.", name, provider)
		}
	}
	return nil
}

// PrivateHost says host, as typed, names this computer or a private
// network.
func PrivateHost(host string) bool { return privateHost(host) }

// LoopbackHost says host, as typed, names this computer itself.
func LoopbackHost(host string) bool {
	host = strings.TrimSuffix(strings.ToLower(host), ".")
	if host == "localhost" || strings.HasSuffix(host, ".localhost") {
		return true
	}
	ip, err := netip.ParseAddr(host)
	return err == nil && ip.Unmap().IsLoopback()
}
