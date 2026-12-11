// SPDX-License-Identifier: ISC

package awgconf

import (
	"net/netip"
	"strconv"
	"strings"
)

// Endpoint is a parsed Endpoint value (spec §3.2, §4.2).
//
// Family is 4 or 6 for a literal address and 0 for a host name, which is what
// the Python function returns and what spec §5's family matching reads.
type Endpoint struct {
	Host    string
	Port    int
	Literal bool
	Family  int
}

// ParseEndpoint parses "IP:port", "[v6]:port" or "host:port" (spec §3.2,
// §4.2). The port is mandatory: §4.2 requires a bare host name to be refused
// with "port required".
func ParseEndpoint(value string, line int, source string) (Endpoint, error) {
	var (
		host     string
		portText string
		isLit    bool
		family   int
	)

	if strings.HasPrefix(value, "[") {
		end := strings.IndexByte(value, ']')
		if end < 0 {
			return Endpoint{}, syntax(source, line, "Endpoint",
				"%s: invalid endpoint (unterminated '[')", value)
		}
		host = value[1:end]
		rest := value[end+1:]
		if !strings.HasPrefix(rest, ":") {
			return Endpoint{}, syntax(source, line, "Endpoint",
				"%s: port required", value)
		}
		portText = rest[1:]
		address, ok := literalAddress(host)
		if !ok || !address.Is6() {
			return Endpoint{}, syntax(source, line, "Endpoint",
				"%s: brackets are only valid around an IPv6 address", value)
		}
		isLit = true
		family = 6
	} else {
		if strings.Count(value, ":") == 0 {
			return Endpoint{}, syntax(source, line, "Endpoint",
				"%s: port required", value)
		}
		if strings.Count(value, ":") > 1 {
			return Endpoint{}, syntax(source, line, "Endpoint",
				"%s: IPv6 endpoints must be written [address]:port", value)
		}
		split := strings.LastIndexByte(value, ':')
		host, portText = value[:split], value[split+1:]
		if host == "" {
			return Endpoint{}, syntax(source, line, "Endpoint",
				"%s: missing host", value)
		}
		if address, ok := literalAddress(host); ok {
			isLit = true
			if address.Is4() {
				family = 4
			} else {
				family = 6
			}
		} else if err := validateHostname(host, value, line, source); err != nil {
			return Endpoint{}, err
		}
	}

	if portText == "" {
		return Endpoint{}, syntax(source, line, "Endpoint",
			"%s: port required", value)
	}
	if !uintRe.MatchString(portText) {
		return Endpoint{}, syntax(source, line, "Endpoint",
			"%s: invalid port (expected 1 … 65535)", value)
	}
	port, err := strconv.Atoi(portText)
	if err != nil || port < 1 || port > 65535 {
		return Endpoint{}, syntax(source, line, "Endpoint",
			"%s: port out of range 1 … 65535", value)
	}
	return Endpoint{Host: host, Port: port, Literal: isLit, Family: family}, nil
}

// literalAddress reports a bare literal address. A scoped IPv6 address
// ("fe80::1%em0") is a literal, exactly as the oracle's ipaddress treats it.
func literalAddress(host string) (netip.Addr, bool) {
	address, err := netip.ParseAddr(host)
	if err != nil {
		return netip.Addr{}, false
	}
	return address, true
}

// validateHostname is _validate_hostname: 253 bytes at most, and every label
// non-empty and of the letters/digits/hyphen shape.
func validateHostname(host, value string, line int, source string) error {
	if len(host) > 253 {
		return syntax(source, line, "Endpoint", "%s: host name too long", value)
	}
	for _, label := range strings.Split(host, ".") {
		if label == "" || !hostnameLabelRe.MatchString(label) {
			return syntax(source, line, "Endpoint", "%s: invalid host name", value)
		}
	}
	return nil
}
