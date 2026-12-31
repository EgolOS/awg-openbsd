// SPDX-License-Identifier: ISC

package quick

import (
	"fmt"
	"strings"

	"github.com/EgolOS/awg-openbsd/internal/awgconf"
)

// The ownership marker (spec §6 step 3, §13 item 14). The shipped string is
// matched by awg-setup and by `show`; it must not change.
const (
	OwnerMarkerPrefix = "awg-quick:"
	// LegacyOwnerMarkerPrefix is what the retired tool wrote and matched
	// (v0.4.0/rc2 and every version before). "Our model" of an interface we
	// own is both markers, so an operator who upgrades with a live tunnel can
	// still take it down and see it (B2).
	LegacyOwnerMarkerPrefix = "wg-quick:"
)

var ownerMarkerPrefixes = []string{OwnerMarkerPrefix, LegacyOwnerMarkerPrefix}

// ResolveConfigPath is resolve_config_path(): a bare name (no "/") lives under
// the fixed config directory with the .conf suffix, anything else is used as
// given (spec §2).
//
// The suffix is appended unconditionally, which is the oracle's behaviour:
// "awg0.conf" as a bare *name* resolves to ".../awg0.conf.conf". That is kept
// rather than corrected — docs/GO-PORT.md makes the Python file the parity
// oracle, and silently repairing an argument an operator mistyped is a
// divergence, not an improvement.
func ResolveConfigPath(argument string) string {
	if strings.Contains(argument, "/") {
		return argument
	}
	return awgconf.ConfDir + "/" + argument + awgconf.ConfSuffix
}

// Inspected is one live interface together with the ownership marker its
// description carried: the two facts §9 reads for every awgN on the host.
type Inspected struct {
	Iface  string
	Marker string
	// HasMarker is the Python None/"" distinction: an interface with no
	// description line carries no marker at all.
	HasMarker bool
}

// Names returns the interface names in collection order (ifconfig -a order).
func Names(inspected []Inspected) []string {
	names := make([]string, 0, len(inspected))
	for _, item := range inspected {
		names = append(names, item.Iface)
	}
	return names
}

// Foreign is an interface that carries another config's marker.
type Foreign struct {
	Iface  string
	Marker string
}

// Classify is owned_interfaces(): which of the live interfaces this config
// owns, and which carry someone else's marker.
//
// Owned covers a legacy "wg-quick:" marker as well as the current one: a
// tunnel created by the retired tool must still be visible to `down` and
// `show` after an upgrade (B2). An interface with no marker at all is in
// neither list — it is never adopted and never refused (spec §9).
func Classify(inspected []Inspected, name string) (owned []string, foreign []Foreign) {
	for _, item := range inspected {
		if !item.HasMarker {
			continue
		}
		owner, ok := MarkerConfigName(item.Marker)
		if !ok {
			continue
		}
		if owner == name {
			owned = append(owned, item.Iface)
			continue
		}
		foreign = append(foreign, Foreign{Iface: item.Iface, Marker: item.Marker})
	}
	return owned, foreign
}

// InterfaceMarker is interface_marker(): the value of the interface
// "description:" line, or false when there is none.
//
// The text is `ifconfig awgN` output, so lines are read the way Python's
// str.splitlines reads them for the separators ifconfig emits (\n and \r\n);
// the section-separator characters splitlines also honours cannot appear in
// that output.
func InterfaceMarker(text string) (string, bool) {
	for _, line := range splitLines(text) {
		if value, ok := cutDescription(line); ok {
			return value, true
		}
	}
	return "", false
}

// cutDescription is `^\s*description:\s*(.*?)\s*$` for one line: the value with
// its surrounding whitespace removed.
func cutDescription(line string) (string, bool) {
	trimmed := strings.TrimLeft(line, " \t")
	const key = "description:"
	if !strings.HasPrefix(trimmed, key) {
		return "", false
	}
	return strings.TrimSpace(trimmed[len(key):]), true
}

// MarkerConfigName is marker_config_name(): the config name a marker of *ours*
// carries. The second result reports whether the marker carries one of our two
// prefixes at all, which is how "no marker" (Python None) stays distinct from a
// marker whose name is empty.
func MarkerConfigName(marker string) (string, bool) {
	for _, prefix := range ownerMarkerPrefixes {
		if strings.HasPrefix(marker, prefix) {
			return strings.TrimSpace(marker[len(prefix):]), true
		}
	}
	return "", false
}

// IsLegacyMarker reports a marker only the retired tool wrote — flagged, not
// foreign (B2).
func IsLegacyMarker(marker string) bool {
	return strings.HasPrefix(marker, LegacyOwnerMarkerPrefix)
}

// MarkerNames is marker_names(): true when marker — current or legacy — names
// this config.
func MarkerNames(marker, name string) bool {
	owner, ok := MarkerConfigName(marker)
	return ok && owner == name
}

// ChooseInterfaceName is choose_interface_name(): the lowest free awgN (§13
// item 1). An existing interface is never adopted, so allocation only ever
// skips the names that are taken — it does not consult the config's own name,
// which is why a config called awg0.conf still comes up on awg0 when no
// awg0 exists, and on awg1 when a hostname.if file has already created one
// (docs/AWG-QUICK-SPEC.md §9).
func ChooseInterfaceName(existing []string, start int) string {
	taken := make(map[string]bool, len(existing))
	for _, name := range existing {
		taken[name] = true
	}
	index := start
	for taken[fmt.Sprintf("awg%d", index)] {
		index++
	}
	return fmt.Sprintf("awg%d", index)
}

// splitLines splits text into lines the way the oracle's str.splitlines does
// for the separators ifconfig emits.
func splitLines(text string) []string {
	text = strings.ReplaceAll(text, "\r\n", "\n")
	text = strings.ReplaceAll(text, "\r", "\n")
	lines := strings.Split(text, "\n")
	if count := len(lines); count > 0 && lines[count-1] == "" {
		lines = lines[:count-1]
	}
	return lines
}
