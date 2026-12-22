// SPDX-License-Identifier: ISC

package configgen

import (
	"net/netip"
	"path/filepath"
	"regexp"
	"strings"
)

var (
	tunnelNameRe = regexp.MustCompile(`^[A-Za-z0-9._-]+$`)
	interfaceRe  = regexp.MustCompile(`^[A-Za-z][A-Za-z0-9_]{0,14}$`)
)

// reservedNames are the stems the generator uses for its own files next to a
// peer client file (<name>.server.conf, <name>.manifest.json,
// <name>.server-commands.sh, <name>.pf.conf). A peer with one of these names
// would collide with a generated file, so it is refused before any write.
var reservedNames = map[string]bool{
	"server":          true,
	"manifest":        true,
	"server-commands": true,
	"pf":              true,
}

func checkName(kind, value string) error {
	if value == "" {
		return refuse("%s name must not be empty", kind)
	}
	if !tunnelNameRe.MatchString(value) {
		return refuse("%s name %q must contain only letters, digits, '.', '_' or '-'", kind, value)
	}
	if value == "." || value == ".." {
		return refuse("%s name %q is not a usable file stem", kind, value)
	}
	if reservedNames[value] {
		return refuse("%s name %q is reserved: it collides with a generated file name", kind, value)
	}
	return nil
}

func validateTunnelName(value string) error { return checkName("tunnel", value) }

func validatePeerName(value string) error { return checkName("peer", value) }

func validateInterfaceName(value string) error {
	if value == "" {
		return refuse("interface name must not be empty")
	}
	if len(value) > 15 || !interfaceRe.MatchString(value) {
		return refuse("interface name %q is not a valid OpenBSD interface name (letters, digits and '_', starting with a letter, at most 15 characters)", value)
	}
	return nil
}

// safeOutputPath verifies that a generated file name stays directly inside
// outdir. The name validators already forbid separators; this is the
// defence-in-depth check the manifest and every emitted path pass through.
func safeOutputPath(outdir, name string) (string, error) {
	if name == "" || filepath.IsAbs(name) || strings.ContainsAny(name, `/\`) || name == "." || name == ".." {
		return "", refuse("refusing to write %q: not a plain file name", name)
	}
	full := filepath.Join(outdir, name)
	rel, err := filepath.Rel(outdir, full)
	if err != nil || rel == ".." || strings.HasPrefix(rel, ".."+string(filepath.Separator)) || filepath.IsAbs(rel) {
		return "", refuse("refusing to write %q: path escapes the output directory %s", name, outdir)
	}
	return full, nil
}

func validateAllowedIPs(values []string) error {
	for _, value := range values {
		if _, err := netip.ParsePrefix(value); err != nil {
			return refuse("bad --allowed-ips %s: not an address/prefix", pyRepr(value))
		}
	}
	return nil
}

func rejectControlCharacters(name, value string) error {
	if strings.ContainsAny(value, "\x00\n\r") {
		return refuse("%s value contains a control character (newline, carriage return or NUL)", name)
	}
	return nil
}

// validateAWGFieldValue rejects the field values that would break the config
// line grammar when rendered (a newline writes a second key, a NUL truncates
// the file). Other field-class rules stay in p.validate().
func validateAWGFieldValue(name, value string) error {
	if err := rejectControlCharacters(name, value); err != nil {
		return err
	}
	switch name {
	case "I1", "I2", "I3", "I4", "I5":
		if strings.TrimSpace(value) == "" {
			return refuse("%s: empty packet template", name)
		}
	}
	return nil
}
