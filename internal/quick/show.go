// SPDX-License-Identifier: ISC

package quick

import (
	"fmt"
	"strconv"
	"strings"

	"github.com/EgolOS/awg-openbsd/internal/awgconf"
)

// NoInterfaces is the contract line of spec §10 when nothing is up. It is
// matched verbatim by tests and by operators; it must not be reworded.
const NoInterfaces = "no active awg interfaces"

// Field is one (token, value) pair of an interface-level `awg…` line.
type Field struct {
	Token string
	Value string
}

// PeerView is the `awgpeer` block of one peer, as ifconfig printed it.
type PeerView struct {
	Key         string
	Description string
	HasPSK      bool
	Keepalive   string
	Endpoint    string
	AllowedIPs  []string
	Received    string
	Sent        string
	HasTransfer bool
	Handshake   string
}

// InterfaceView is one `ifconfig awgN` block parsed into the fields of §10.
type InterfaceView struct {
	Name      string
	MTU       int
	HasMTU    bool
	Addresses []string
	Marker    string
	HasMarker bool
	Fields    []Field
	Peers     []*PeerView
}

// ParseIfconfig is parse_ifconfig(): one `ifconfig awgN` block into the shape
// `show` prints.
//
// The parsing is deliberately literal rather than lenient — the separator
// between the inet tokens must be one space, an `awg…` pair list stops at the
// first token that is not one — because the formatter below has to reproduce
// the oracle's output for the same text, quirks included.
func ParseIfconfig(text, name string) *InterfaceView {
	view := &InterfaceView{Name: name}
	var peer *PeerView
	for _, line := range splitLines(text) {
		if strings.TrimSpace(line) == "" {
			continue
		}
		indent := len(line) - len(strings.TrimLeft(line, " \t"))
		stripped := strings.TrimSpace(line)
		if indent == 0 {
			header := line
			if index := strings.IndexByte(line, ':'); index >= 0 {
				header = line[:index]
			}
			if view.Name == "" {
				view.Name = header
			}
			if !view.HasMTU {
				if mtu, ok := findMTU(line); ok {
					view.MTU, view.HasMTU = mtu, true
				}
			}
			continue
		}
		if indent >= 2 {
			if peer != nil {
				parsePeerLine(peer, stripped)
			}
			continue
		}
		switch {
		case strings.HasPrefix(stripped, "description:"):
			view.Marker = strings.TrimSpace(stripped[len("description:"):])
			view.HasMarker = true
		case strings.HasPrefix(stripped, "inet6 "):
			if address, ok := matchInet6(stripped); ok {
				view.Addresses = append(view.Addresses, address)
			}
		case strings.HasPrefix(stripped, "inet "):
			if address, ok := matchInet(stripped); ok {
				view.Addresses = append(view.Addresses, address)
			}
		case strings.HasPrefix(stripped, "awgpeer "):
			peer = &PeerView{Key: peerKeyOf(stripped)}
			view.Peers = append(view.Peers, peer)
		case strings.HasPrefix(stripped, "awg"):
			view.Fields = append(view.Fields, awgPairs(stripped)...)
		}
	}
	return view
}

// matchInet6 is `^inet6 (\S+) prefixlen (\d+)`: the address is skipped when it
// is a link-local one, because §10 never prints it.
func matchInet6(line string) (string, bool) {
	rest := strings.TrimPrefix(line, "inet6 ")
	head, prefix, ok := strings.Cut(rest, " prefixlen ")
	if !ok || head == "" || strings.ContainsAny(head, " \t") {
		return "", false
	}
	digits := leadingDigits(prefix)
	if digits == "" {
		return "", false
	}
	if strings.HasPrefix(strings.ToLower(head), "fe80") {
		return "", false
	}
	return head + "/" + digits, true
}

// matchInet is `^inet (\S+) netmask (\S+)`: the mask is rendered as a prefix
// length, which is the only form §10 shows.
func matchInet(line string) (string, bool) {
	rest := strings.TrimPrefix(line, "inet ")
	head, mask, ok := strings.Cut(rest, " netmask ")
	if !ok || head == "" || strings.ContainsAny(head, " \t") {
		return "", false
	}
	mask, _, _ = strings.Cut(mask, " ")
	if mask == "" {
		return "", false
	}
	return fmt.Sprintf("%s/%d", head, prefixBits(mask)), true
}

// prefixBits is _prefix_bits(): a hex netmask's population count, or the
// decimal prefix length, or 0 when it is neither.
func prefixBits(mask string) int {
	if strings.HasPrefix(strings.ToLower(mask), "0x") {
		value, err := strconv.ParseUint(mask[2:], 16, 64)
		if err != nil {
			return 0
		}
		count := 0
		for value != 0 {
			count += int(value & 1)
			value >>= 1
		}
		return count
	}
	value, err := strconv.Atoi(mask)
	if err != nil {
		return 0
	}
	return value
}

// awgPairs is _awg_pairs(): `awgjc 4 awgjmin 10` -> two (token, value) pairs,
// a lone token meaning "on".
func awgPairs(stripped string) []Field {
	tokens := strings.Fields(stripped)
	if len(tokens) == 0 {
		return nil
	}
	if len(tokens) == 1 {
		return []Field{{Token: tokens[0], Value: "on"}}
	}
	pairs := make([]Field, 0, len(tokens)/2)
	for index := 0; index+1 < len(tokens) && strings.HasPrefix(tokens[index], "awg"); index += 2 {
		pairs = append(pairs, Field{Token: tokens[index], Value: tokens[index+1]})
	}
	return pairs
}

// peerKeyOf is `stripped.split(None, 1)[1].strip()` for an "awgpeer …" line.
func peerKeyOf(stripped string) string {
	return strings.TrimSpace(strings.TrimLeft(stripped[len("awgpeer"):], " \t"))
}

// parsePeerLine is _parse_peer_line(): the fields §10 prints for a peer.
func parsePeerLine(peer *PeerView, stripped string) {
	switch {
	case strings.HasPrefix(stripped, "awgdescr:"):
		peer.Description = strings.TrimSpace(stripped[len("awgdescr:"):])
	case strings.HasPrefix(stripped, "awgpsk"):
		// The kernel prints "(present)" and never the key; §10 shows (hidden).
		peer.HasPSK = true
	case strings.HasPrefix(stripped, "awgpka"):
		if tokens := strings.Fields(stripped); len(tokens) >= 2 {
			peer.Keepalive = tokens[1]
		}
	case strings.HasPrefix(stripped, "awgendpoint"):
		tokens := strings.Fields(stripped)
		switch {
		case len(tokens) >= 3:
			peer.Endpoint = tokens[1] + ":" + tokens[2]
		case len(tokens) > 1:
			peer.Endpoint = strings.Join(tokens[1:], " ")
		}
	case strings.HasPrefix(stripped, "tx:"):
		digits := digitRuns(stripped)
		if len(digits) >= 2 {
			peer.Received, peer.Sent, peer.HasTransfer = digits[0], digits[1], true
		}
	case strings.HasPrefix(stripped, "last handshake:"):
		peer.Handshake = strings.TrimSpace(stripped[len("last handshake:"):])
	case strings.HasPrefix(stripped, "awgaip"):
		if tokens := strings.Fields(stripped); len(tokens) >= 2 {
			peer.AllowedIPs = append(peer.AllowedIPs, tokens[1])
		}
	}
}

// FormatView is format_view(): the §10 block, one line per field.
func FormatView(view *InterfaceView) []string {
	lines := []string{"interface: " + view.Name}
	if view.HasMTU {
		lines = append(lines, fmt.Sprintf("  mtu: %d", view.MTU))
	}
	for _, address := range view.Addresses {
		lines = append(lines, "  address: "+address)
	}
	fields := make(map[string]string, len(view.Fields))
	order := make([]string, 0, len(view.Fields))
	for _, field := range view.Fields {
		if _, seen := fields[field.Token]; !seen {
			order = append(order, field.Token)
		}
		fields[field.Token] = field.Value
	}
	for _, pair := range [][2]string{
		{"awgport", "listening port"},
		{"awgpubkey", "public key"},
		{"awgversion", "version"},
	} {
		if value, ok := fields[pair[0]]; ok {
			lines = append(lines, fmt.Sprintf("  %s: %s", pair[1], value))
			delete(fields, pair[0])
		}
	}
	for _, group := range [][][2]string{
		{{"awgjc", "jc"}, {"awgjmin", "jmin"}, {"awgjmax", "jmax"}},
		{{"awgs1", "s1"}, {"awgs2", "s2"}, {"awgs3", "s3"}, {"awgs4", "s4"}},
		{{"awgh1", "h1"}, {"awgh2", "h2"}, {"awgh3", "h3"}, {"awgh4", "h4"}},
	} {
		if line, ok := groupLine(fields, group); ok {
			lines = append(lines, line)
		}
	}
	for _, token := range order {
		if value, ok := fields[token]; ok {
			label := token
			if strings.HasPrefix(token, "awg") {
				label = token[len("awg"):]
			}
			lines = append(lines, fmt.Sprintf("  %s: %s", label, value))
			delete(fields, token)
		}
	}
	for _, peer := range view.Peers {
		lines = append(lines, "peer: "+peer.Key)
		if peer.Description != "" {
			lines = append(lines, "  description: "+peer.Description)
		}
		if peer.HasPSK {
			lines = append(lines, "  preshared key: (hidden)")
		}
		if peer.Endpoint != "" {
			lines = append(lines, "  endpoint: "+peer.Endpoint)
		}
		if peer.Keepalive != "" {
			lines = append(lines, "  persistent keepalive: "+peer.Keepalive+" seconds")
		}
		if len(peer.AllowedIPs) > 0 {
			lines = append(lines, "  allowed ips: "+strings.Join(peer.AllowedIPs, ", "))
		}
		if peer.Handshake != "" {
			lines = append(lines, "  latest handshake: "+peer.Handshake)
		}
		if peer.HasTransfer {
			lines = append(lines, fmt.Sprintf("  transfer: %s received, %s sent",
				peer.Received, peer.Sent))
		}
	}
	return lines
}

// groupLine is _group_line(): one "  a: 1  b: 2" line for the tokens of one
// group that are present, popping them so the tail loop does not repeat them.
func groupLine(fields map[string]string, group [][2]string) (string, bool) {
	parts := make([]string, 0, len(group))
	for _, pair := range group {
		if value, ok := fields[pair[0]]; ok {
			parts = append(parts, fmt.Sprintf("%s: %s", pair[1], value))
			delete(fields, pair[0])
		}
	}
	if len(parts) == 0 {
		return "", false
	}
	return "  " + strings.Join(parts, "  "), true
}

// ShowConfigName is the `show [<config>]` selection rule: the argument is
// resolved like every other config argument (§2) and its name selects the
// interface whose ownership marker names it. The existence/stat refusal the
// oracle applies first is a file effect and belongs to the caller.
func ShowConfigName(argument string) string {
	return awgconf.ConfigName(ResolveConfigPath(argument))
}

// ShowText is cmd_show's output for the kernel state the caller collected: the
// §10 block of every view whose marker names wanted, or every view when wanted
// is nil.
//
// The bytes are the contract (docs/GO-PORT.md §5): blocks are concatenated
// with no blank line between them, and an empty selection prints the §10
// sentence rather than nothing.
func ShowText(views []*InterfaceView, wanted *string) string {
	var out strings.Builder
	shown := 0
	for _, view := range views {
		if wanted != nil && !MarkerNames(view.Marker, *wanted) {
			continue
		}
		shown++
		out.WriteString(strings.Join(FormatView(view), "\n"))
		out.WriteByte('\n')
	}
	if shown == 0 {
		return NoInterfaces + "\n"
	}
	return out.String()
}

// findMTU is `\bmtu\s+(\d+)` anywhere in a header line: the first one wins.
func findMTU(line string) (int, bool) {
	for index := 0; index+len("mtu") <= len(line); index++ {
		if line[index:index+len("mtu")] != "mtu" {
			continue
		}
		if index > 0 && isWordByte(line[index-1]) {
			continue
		}
		rest := strings.TrimLeft(line[index+len("mtu"):], " \t\r\n\v\f")
		if len(rest) == len(line[index+len("mtu"):]) {
			continue // \s+ requires at least one separator
		}
		digits := leadingDigits(rest)
		if digits == "" {
			continue
		}
		value, err := strconv.Atoi(digits)
		if err != nil {
			return 0, false
		}
		return value, true
	}
	return 0, false
}

func isWordByte(char byte) bool {
	return char == '_' ||
		(char >= '0' && char <= '9') ||
		(char >= 'a' && char <= 'z') ||
		(char >= 'A' && char <= 'Z')
}

func leadingDigits(text string) string {
	end := 0
	for end < len(text) && text[end] >= '0' && text[end] <= '9' {
		end++
	}
	return text[:end]
}

// digitRuns is re.findall(r"\d+", text).
func digitRuns(text string) []string {
	runs := make([]string, 0, 2)
	for index := 0; index < len(text); {
		digits := leadingDigits(text[index:])
		if digits == "" {
			index++
			continue
		}
		runs = append(runs, digits)
		index += len(digits)
	}
	return runs
}
