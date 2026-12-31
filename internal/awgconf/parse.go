// SPDX-License-Identifier: ISC

package awgconf

import (
	"fmt"
	"strings"
)

// Config is one parsed configuration file: the [Interface] section plus every
// [Peer] section in file order.
//
// Interface is embedded because that is how the Python object model works
// (parse_config returns the interface, which owns its peers), and because
// every caller reads cfg.Addresses and cfg.PrivateKey rather than
// cfg.Interface.Addresses.
type Config struct {
	Interface
	Peers []*Peer
}

// Interface is the [Interface] object model produced by Parse.
//
// Fields coerced from strings (MTU, ListenPort, Table, Version) hold their
// parsed value only after Validate; their presence is always read from Lines,
// because a coherent value can be zero (ListenPort = 0 is legal).
type Interface struct {
	Source string // the path the config was read from, as reported in refusals
	Name   string // ConfigName(Source): basename without .conf

	PrivateKey   string
	Addresses    []string
	AddressLines []int // line number of each Addresses entry
	DNS          []string
	DNSLines     []int // line number of each DNS entry

	MTU        int   // meaningful when Lines has "MTU"
	ListenPort int   // meaningful when Lines has "ListenPort"
	Table      Table // TableAuto when absent
	TableLine  int

	// Version is the raw selector before Validate and the resolved protocol
	// ("legacy" or "3.1") after it (spec §3.3).
	Version string

	AWG      map[string]string // AWG field name -> raw value
	AWGLines map[string]int    // AWG field name -> line number

	Hooks     map[string][]string // hook key -> values in file order
	HookLines map[string][]int    // hook key -> line numbers in file order

	// Lines is the per-key first-line map the Python side keeps: it is what
	// "duplicate key (first at line N)" reads, and what tells an absent
	// scalar from a zero one.
	Lines map[string]int

	rawMTU, rawListenPort, rawTable string
}

// Peer is one [Peer] section.
type Peer struct {
	Line int

	PublicKey    string
	PresharedKey string

	AllowedIPs     []string
	AllowedIPLines []int

	Endpoint     string
	EndpointLine int

	Keepalive int // meaningful when Lines has "PersistentKeepalive"

	// Lines is the per-key first-line map, as on Interface.
	Lines map[string]int

	// Endpoint parse results, filled by Validate (spec §5 drives resolution
	// from these; resolution itself is not this package's job).
	EndpointHost      string
	EndpointPort      int
	EndpointIsLiteral bool
	EndpointFamily    int // 4, 6, or 0 for a host name
	EndpointIP        string

	rawKeepalive string
}

// Table is cfg.table of the Python side: a keyword or a routing table id.
type Table struct {
	Kind TableKind
	ID   int // meaningful when Kind == TableID
}

// TableKind is which of the three Table forms is in force.
type TableKind int

// Table forms of spec §3.1.
const (
	TableAuto TableKind = iota // the default
	TableOff
	TableID
)

// String renders the keyword or the id, matching what the Python side stores.
func (t Table) String() string {
	switch t.Kind {
	case TableOff:
		return "off"
	case TableID:
		return fmt.Sprintf("%d", t.ID)
	default:
		return "auto"
	}
}

// RawMTU returns the MTU value as written in the file.
func (i *Interface) RawMTU() string { return i.rawMTU }

// RawListenPort returns the ListenPort value as written in the file.
func (i *Interface) RawListenPort() string { return i.rawListenPort }

// RawTable returns the Table value as written in the file.
func (i *Interface) RawTable() string { return i.rawTable }

// RawKeepalive returns the PersistentKeepalive value as written in the file.
func (p *Peer) RawKeepalive() string { return p.rawKeepalive }

// Has reports whether a scalar key was present in the file. It is how an
// absent value is told apart from a zero one.
func (i *Interface) Has(key string) bool {
	_, ok := i.Lines[key]
	return ok
}

// Has reports whether a scalar key was present in the peer section.
func (p *Peer) Has(key string) bool {
	_, ok := p.Lines[key]
	return ok
}

// ConfigName is config_name(): the base name of source without ".conf".
//
// It reproduces posixpath.basename, not path.Base: a trailing slash yields the
// empty string, because a directory is refused before a name is ever used.
func ConfigName(source string) string {
	base := strings.TrimRight(source, "/")
	if index := strings.LastIndexByte(base, '/'); index >= 0 {
		base = base[index+1:]
	}
	return strings.TrimSuffix(base, ConfSuffix)
}

func newInterface(source string) Interface {
	cfg := Interface{
		Source:    source,
		Name:      ConfigName(source),
		AWG:       map[string]string{},
		AWGLines:  map[string]int{},
		Hooks:     map[string][]string{},
		HookLines: map[string][]int{},
		Lines:     map[string]int{},
	}
	for _, key := range HookKeys {
		cfg.Hooks[key] = nil
		cfg.HookLines[key] = nil
	}
	return cfg
}

func newPeer(line int) *Peer {
	return &Peer{Line: line, Lines: map[string]int{}}
}

// Parse parses the whole file into a Config (spec §3).
//
// Every §3 grammar rule is enforced here: unknown keys, duplicates, empty
// values, section order and emptiness, NUL bytes and a truncated last line.
// Field *ranges* are enforced by Validate so that one place owns them; the
// syntax and section rules that need line numbers live here. The caller gets
// a Config that still needs Validate.
func Parse(text, source string) (*Config, error) {
	if err := refuseNUL(text, source); err != nil {
		return nil, err
	}
	cfg := &Config{Interface: newInterface(source)}

	hasFinalNewline := strings.HasSuffix(text, "\n")
	rawLines := strings.Split(text, "\n")
	if hasFinalNewline {
		rawLines = rawLines[:len(rawLines)-1]
	}

	section := "" // "", "interface" or "peer"
	var peer *Peer
	sectionLine := 0
	sectionKeys := 0
	sawInterface := false

	sectionName := func() string {
		if section == "interface" {
			return "[Interface]"
		}
		return "[Peer]"
	}

	// closeSection refuses a section that carried a header and nothing else.
	closeSection := func(lineno int) error {
		if section != "" && sectionKeys == 0 {
			return syntax(source, sectionLine, sectionName(), "empty section")
		}
		return nil
	}

	for offset, raw := range rawLines {
		index := offset + 1
		stripped := strings.TrimSpace(raw)
		if stripped == "" || strings.HasPrefix(stripped, "#") {
			continue
		}
		if strings.HasPrefix(stripped, "[") {
			if !strings.HasSuffix(stripped, "]") {
				return nil, syntax(source, index, stripped,
					"unrecognised section header")
			}
			switch header := stripped[1 : len(stripped)-1]; header {
			case "Interface":
				if sawInterface {
					return nil, syntax(source, index, "[Interface]",
						"second [Interface] section")
				}
				if len(cfg.Peers) > 0 {
					return nil, syntax(source, index, "[Interface]",
						"second [Interface] section after [Peer]")
				}
				if err := closeSection(index); err != nil {
					return nil, err
				}
				sawInterface = true
				section = "interface"
				sectionLine = index
				sectionKeys = 0
			case "Peer":
				if !sawInterface {
					return nil, syntax(source, index, "[Peer]",
						"[Peer] before [Interface]")
				}
				if err := closeSection(index); err != nil {
					return nil, err
				}
				peer = newPeer(index)
				cfg.Peers = append(cfg.Peers, peer)
				section = "peer"
				sectionLine = index
				sectionKeys = 0
			default:
				return nil, syntax(source, index, stripped,
					"unknown section (expected [Interface] or [Peer])")
			}
			continue
		}

		if !strings.Contains(stripped, "=") {
			return nil, syntax(source, index, stripped, "expected 'Key = value'")
		}
		keyPart, valuePart, _ := strings.Cut(stripped, "=")
		key := strings.TrimSpace(keyPart)
		value := strings.TrimSpace(valuePart)
		if key == "" {
			return nil, syntax(source, index, "<empty>", "empty key")
		}
		if section == "" {
			return nil, syntax(source, index, key,
				"key before the first section header")
		}

		isLast := index == len(rawLines) && !hasFinalNewline
		if isLast && looksTruncated(value, key) {
			return nil, syntax(source, index, key, "truncated line %d", index)
		}
		if value == "" {
			return nil, syntax(source, index, key, "empty value")
		}

		sectionKeys++
		var err error
		if section == "interface" {
			err = parseInterfaceKey(cfg, key, value, index, source)
		} else {
			err = parsePeerKey(peer, key, value, index, source)
		}
		if err != nil {
			return nil, err
		}
	}

	if err := closeSection(len(rawLines)); err != nil {
		return nil, err
	}
	return cfg, nil
}

// refuseNUL refuses a NUL byte, naming the file and the offset (spec §4.1).
func refuseNUL(text, source string) error {
	index := strings.IndexByte(text, 0)
	if index >= 0 {
		return refuse(ExitSyntax, "%s: NUL byte at offset %d", source, index)
	}
	return nil
}

// looksTruncated is spec §4.1: a last line stopping after "=" or inside an
// open quote.
func looksTruncated(value, key string) bool {
	if value == "" {
		return true
	}
	if IsHookKey(key) {
		if (value[0] == '\'' || value[0] == '"') && !strings.HasSuffix(value, value[:1]) {
			return true
		}
		if strings.Count(value, "'")%2 != 0 || strings.Count(value, `"`)%2 != 0 {
			return true
		}
	}
	return false
}

// remember refuses a duplicate scalar key, naming the key and both line
// numbers (_remember).
func remember(store map[string]int, key string, line int, source string) error {
	if first, ok := store[key]; ok {
		return syntax(source, line, key,
			"duplicate key (first at line %d)", first)
	}
	store[key] = line
	return nil
}

func parseInterfaceKey(cfg *Config, key, value string, line int, source string) error {
	if IsInterfaceScalarKey(key) {
		if err := remember(cfg.Lines, key, line, source); err != nil {
			return err
		}
		switch key {
		case "PrivateKey":
			cfg.PrivateKey = value
		case "MTU":
			cfg.rawMTU = value
		case "ListenPort":
			cfg.rawListenPort = value
		case "Table":
			cfg.rawTable = value
			cfg.TableLine = line
		case "Version":
			cfg.Version = value
		default:
			cfg.AWG[key] = value
			cfg.AWGLines[key] = line
		}
		return nil
	}
	if IsInterfaceListKey(key) {
		// §3.5 refuses duplicate *scalar* keys only; a repeated list key is
		// merged in file order (the generator can repeat the DNS line).
		items, err := splitList(value, key, line, source)
		if err != nil {
			return err
		}
		if key == "Address" {
			for _, item := range items {
				cfg.Addresses = append(cfg.Addresses, item)
				cfg.AddressLines = append(cfg.AddressLines, line)
			}
		} else {
			for _, item := range items {
				cfg.DNS = append(cfg.DNS, item)
				cfg.DNSLines = append(cfg.DNSLines, line)
			}
		}
		return nil
	}
	if IsHookKey(key) {
		// §3.1: hooks MAY repeat and run in file order.
		cfg.Hooks[key] = append(cfg.Hooks[key], value)
		cfg.HookLines[key] = append(cfg.HookLines[key], line)
		return nil
	}
	return syntax(source, line, key, "unknown key in [Interface]")
}

func parsePeerKey(peer *Peer, key, value string, line int, source string) error {
	if IsPeerScalarKey(key) {
		if err := remember(peer.Lines, key, line, source); err != nil {
			return err
		}
		switch key {
		case "PublicKey":
			peer.PublicKey = value
		case "PresharedKey":
			peer.PresharedKey = value
		case "Endpoint":
			peer.Endpoint = value
			peer.EndpointLine = line
		default: // PersistentKeepalive
			peer.rawKeepalive = value
		}
		return nil
	}
	if IsPeerListKey(key) {
		items, err := splitList(value, key, line, source)
		if err != nil {
			return err
		}
		for _, item := range items {
			peer.AllowedIPs = append(peer.AllowedIPs, item)
			peer.AllowedIPLines = append(peer.AllowedIPLines, line)
		}
		return nil
	}
	return syntax(source, line, key, "unknown key in [Peer]")
}

// splitList is a comma-separated list with optional whitespace around the
// separators. There is deliberately no shell-style splitting: commas only
// (spec §2 security rules, AWG-025).
func splitList(value, key string, line int, source string) ([]string, error) {
	parts := strings.Split(value, ",")
	items := make([]string, 0, len(parts))
	for _, part := range parts {
		item := strings.TrimSpace(part)
		if item == "" {
			return nil, syntax(source, line, key, "empty list entry")
		}
		items = append(items, item)
	}
	return items, nil
}
