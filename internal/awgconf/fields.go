// SPDX-License-Identifier: ISC

package awgconf

// The field tables of spec §3.1 and §3.4. They are exported because the
// renderer, the plan builder and awg-config-gen all read them; nothing may
// modify them at run time.

// AWGLegacyFields is the legacy obfuscation set: the fields the generator can
// put in a legacy profile too (docs/AWG-CONFIG-GEN.md "Profiles" table, and
// spec §3.4 — H1-H4 are accepted under Version = legacy on purpose).
var AWGLegacyFields = []string{
	"Jc", "Jmin", "Jmax", "S1", "S2", "H1", "H2", "H3", "H4",
}

// AWG31Only is spec §3.4's 3.1-only set. Any member makes the file 3.1 when
// Version is absent, and is a refusal under Version = legacy.
var AWG31Only = []string{
	"S3", "S4", "I1", "I2", "I3", "I4", "I5", "HeaderProtectionKey",
	"ContentPaddingAddition", "RandomTrailers", "DisableCookies",
	"RekeyAfterTime", "RekeyTimeout", "RejectAfterTime", "KeepaliveTimeout",
	"MaxHandshakeAttempts",
}

// AWGFields is the accepted AmneziaWG field set in [Interface], legacy set
// first. The order is load-bearing: it is the order the validators run in, so
// a file with two bad fields always reports the same one.
var AWGFields = concatFields(AWGLegacyFields, AWG31Only)

// RangeMax is the kernel-documented range per numeric field
// (docs/AWG-CONFIG-GEN.md: strtonum 0..65535 for awgjc/awgs*, parseawgrange
// 4294967295 for H, 65535 for CPA and the timers). The generator's app-level
// minimum of 12 for S1-S4 is a client-app rule, not a kernel rule; the tool
// defers the value to the driver as spec §3.4 requires and only rejects what
// is not a number.
var RangeMax = map[string]uint64{
	"Jc":                     64,
	"Jmin":                   1500,
	"Jmax":                   1500,
	"S1":                     150,
	"S2":                     150,
	"S3":                     64,
	"S4":                     1280,
	"H1":                     4294967295,
	"H2":                     4294967295,
	"H3":                     4294967295,
	"H4":                     4294967295,
	"ContentPaddingAddition": 65535,
	"RekeyAfterTime":         65535,
	"RekeyTimeout":           65535,
	"RejectAfterTime":        65535,
	"KeepaliveTimeout":       65535,
	"MaxHandshakeAttempts":   65535,
}

// UintFields are the AWG fields that are plain decimal numbers in the
// generator's vocabulary. They are a subset of RangeMax: the validator accepts
// a lo-hi range for every RangeMax field, so this table is documentation for
// the renderer, not a validation rule (kept for parity with the Python
// constants).
var UintFields = []string{"Jc", "Jmin", "Jmax", "S1", "S2", "S3", "S4"}

// BoolFields accept on/off (and the numeric and word spellings validators
// tolerate).
var BoolFields = []string{"RandomTrailers", "DisableCookies"}

// ISpecFields are the packet-shape fields: free-form strings that must not
// carry a control character.
var ISpecFields = []string{"I1", "I2", "I3", "I4", "I5"}

// KeyFields are the base64-of-32-bytes fields.
var KeyFields = []string{"PrivateKey", "PublicKey", "PresharedKey", "HeaderProtectionKey"}

// IfconfigKeyword is the keyword spelling on the patched ifconfig
// (sbin/ifconfig/ifconfig_awg.patch, keyword table). Only values present in
// the config are passed (spec §6 step 6).
var IfconfigKeyword = map[string]string{
	"Jc":                     "awgjc",
	"Jmin":                   "awgjmin",
	"Jmax":                   "awgjmax",
	"S1":                     "awgs1",
	"S2":                     "awgs2",
	"S3":                     "awgs3",
	"S4":                     "awgs4",
	"H1":                     "awgh1",
	"H2":                     "awgh2",
	"H3":                     "awgh3",
	"H4":                     "awgh4",
	"I1":                     "awgi1",
	"I2":                     "awgi2",
	"I3":                     "awgi3",
	"I4":                     "awgi4",
	"I5":                     "awgi5",
	"HeaderProtectionKey":    "awghpk",
	"ContentPaddingAddition": "awgcpa",
	"RekeyAfterTime":         "awgrekeyaftertime",
	"RekeyTimeout":           "awgrekeytimeout",
	"RejectAfterTime":        "awgrejectaftertime",
	"KeepaliveTimeout":       "awgkeepalivetimeout",
	"MaxHandshakeAttempts":   "awgmaxhandshakeattempts",
	"RandomTrailers":         "awgrandomtrailers",
	"DisableCookies":         "awgdisablecookies",
}

// EmitOrder is the deterministic emission order for the protocol step. It is
// the order the plan hands these fields to ifconfig and the order the renderer
// writes them, so a diff between two runs is meaningful. The golden test
// pins it against testdata/awg-emit-order.golden.
var EmitOrder = []string{
	"Jc", "Jmin", "Jmax", "S1", "S2", "S3", "S4",
	"H1", "H2", "H3", "H4", "I1", "I2", "I3", "I4", "I5",
	"HeaderProtectionKey", "ContentPaddingAddition",
	"RekeyAfterTime", "RekeyTimeout", "RejectAfterTime", "KeepaliveTimeout",
	"MaxHandshakeAttempts", "RandomTrailers", "DisableCookies",
}

// InterfaceScalarKeys are the [Interface] keys that may appear at most once
// (spec §3.5 refuses a duplicate scalar; §3.1 lets hooks and list keys
// repeat).
var InterfaceScalarKeys = concatFields(
	[]string{"PrivateKey", "MTU", "ListenPort", "Table", "Version"}, AWGFields)

// InterfaceListKeys are merged in file order when they repeat.
var InterfaceListKeys = []string{"Address", "DNS"}

// HookKeys may repeat and run in file order (spec §3.1).
var HookKeys = []string{"PreUp", "PostUp", "PreDown", "PostDown"}

// PeerScalarKeys are the [Peer] keys that may appear at most once.
var PeerScalarKeys = []string{"PublicKey", "PresharedKey", "Endpoint", "PersistentKeepalive"}

// PeerListKeys are the [Peer] list keys.
var PeerListKeys = []string{"AllowedIPs"}

// IsAWGField reports whether name is an AmneziaWG parameter of §3.4.
func IsAWGField(name string) bool { return contains(AWGFields, name) }

// IsAWG31Only reports whether name is one of §3.4's 3.1-only fields.
func IsAWG31Only(name string) bool { return contains(AWG31Only, name) }

// IsHookKey reports whether name is one of the four hook keys.
func IsHookKey(name string) bool { return contains(HookKeys, name) }

// IsKeyField reports whether name is a base64 key field.
func IsKeyField(name string) bool { return contains(KeyFields, name) }

// IsInterfaceScalarKey reports whether name is a singleton [Interface] key.
func IsInterfaceScalarKey(name string) bool { return contains(InterfaceScalarKeys, name) }

// IsInterfaceListKey reports whether name is a repeatable [Interface] list key.
func IsInterfaceListKey(name string) bool { return contains(InterfaceListKeys, name) }

// IsPeerScalarKey reports whether name is a singleton [Peer] key.
func IsPeerScalarKey(name string) bool { return contains(PeerScalarKeys, name) }

// IsPeerListKey reports whether name is a repeatable [Peer] list key.
func IsPeerListKey(name string) bool { return contains(PeerListKeys, name) }

// IsRangeField reports whether name carries a kernel range (accepted as "n" or
// "lo-hi").
func IsRangeField(name string) bool {
	_, ok := RangeMax[name]
	return ok
}

func concatFields(groups ...[]string) []string {
	size := 0
	for _, group := range groups {
		size += len(group)
	}
	out := make([]string, 0, size)
	for _, group := range groups {
		out = append(out, group...)
	}
	return out
}

func contains(haystack []string, needle string) bool {
	for _, item := range haystack {
		if item == needle {
			return true
		}
	}
	return false
}
