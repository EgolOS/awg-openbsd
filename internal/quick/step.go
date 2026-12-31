// SPDX-License-Identifier: ISC

// Package quick is the planning layer of awg-quick: the part of the tool that
// decides *what* to do, with no way to do it.
//
// It ports the pure half of sbin/awg-quick — config path resolution, the
// ownership markers, interface allocation, MTU derivation, the route set of
// spec §6 steps 9 and 10, the ordered apply plan with its undo descriptors,
// and the `show` formatter — and it keeps that file as the parity oracle:
// docs/GO-PORT.md §5 makes identical exit codes, argv, stdin and stdout the
// acceptance test, so every string below is copied verbatim.
//
// The boundary is deliberate and is the card's own rule: nothing here imports
// internal/awgsys, nothing here calls os/exec, opens a file, resolves a name or
// runs a hook. Everything a decision needs from the host arrives in HostState;
// the plan leaves with Step values the executor (S1b) runs. That keeps the
// originals' property that preparation "MUST NOT touch the system"
// (docs/AWG-QUICK-SPEC.md §4) true by construction rather than by review.
//
// Two shapes differ from the Python object model because Go has types Python
// does not:
//
//   - Step.Undo is a *Undo descriptor instead of a dict, so the rollback of
//     §4 cannot be built at run time from a typo;
//   - a Route says HasTable instead of carrying a nil, because the routing
//     table is 0 when there is none and a table id is never 0.
//
// Step.Payload stays a map keyed by the exported Payload* constants: the
// executor dispatches on the *presence* of a key ("endpoint" selects the §6
// step 8 read, "phase" the hook tolerance rule of §8), and a struct would make
// presence indistinguishable from a zero value.
package quick

import (
	"fmt"

	"github.com/EgolOS/awg-openbsd/internal/awgconf"
)

// Exit status classes (spec §11), copied from sbin/awg-quick. They are the
// awgconf constants rather than a second table: one number, one name, and no
// way for the grammar and the planner to drift apart. Never invent a new one.
const (
	ExitOK           = awgconf.ExitOK
	ExitUsage        = awgconf.ExitUsage
	ExitConfig       = awgconf.ExitConfig
	ExitSyntax       = awgconf.ExitSyntax
	ExitResolve      = awgconf.ExitResolve
	ExitPrecondition = awgconf.ExitPrecondition
	ExitApply        = awgconf.ExitApply
	ExitRollback     = awgconf.ExitRollback
	// ExitHook is kept for the table of spec §11: the owner decided that a
	// failing PostUp/PostDown warns and continues instead of claiming this
	// class (§8).
	ExitHook = awgconf.ExitHook
)

// Error is the single refusal type of this port: the exit class of spec §11
// plus the operator message, which never carries the "awg-quick: " prefix —
// the CLI adds it. It is an alias for awgconf.Error, not a second type, so a
// caller reads the exit class of *any* refusal with one errors.As.
type Error = awgconf.Error

// ExitCodeOf reports the exit class of err; a nil error is ExitOK.
func ExitCodeOf(err error) int { return awgconf.ExitCodeOf(err) }

// refuse builds a refusal with an explicit exit class (the Python Refusal
// constructor).
func refuse(code int, format string, args ...any) *Error {
	return &Error{ExitCode: code, Message: fmt.Sprintf(format, args...)}
}

// Absolute program paths: the tool runs as root and does not trust $PATH.
const (
	IfconfigPath = "/sbin/ifconfig"
	RoutePath    = "/sbin/route"
	ShellPath    = "/bin/sh"
)

// ResolvConf is the resolver file §7 backs up and restores.
const ResolvConf = "/etc/resolv.conf"

// DNSBackupTemplate is one fixed backup path per interface (spec §13 item 2).
const DNSBackupTemplate = "/etc/resolv.conf.awg-quick-backup.%s"

// GatewayPlaceholder is the token the §6 step 8 argv slot carries at plan
// time. Execution replaces it with the gateway the `route -n get` step read;
// an unresolved token reaching the executor fails loudly instead of routing
// wrongly. It is exported because the executor owns that substitution.
const GatewayPlaceholder = "<gateway>"

// The §6 step 5 derivation of the tunnel MTU.
const (
	// UnderlayMTUFallback is the assumed underlay when it cannot be read.
	UnderlayMTUFallback = 1500
	// UnderlayOverhead is the outer-header cost the tunnel pays.
	UnderlayOverhead = 80
	// MTUFloor is the smallest MTU that can carry the protocol's own overhead.
	MTUFloor = 1280
)

// Payload keys. They are the Python dict's keys, spelled once: the executor
// dispatches on presence, so a key is part of the contract.
const (
	PayloadIface       = "iface"
	PayloadEndpoint    = "endpoint"
	PayloadEndpoints   = "endpoints"
	PayloadSource      = "source"
	PayloadBackup      = "backup"
	PayloadNameservers = "nameservers"
	PayloadPhase       = "phase"
	PayloadHook        = "hook"
	PayloadGatewayFor  = "gateway_for"
)

// Undo actions: the four things the rollback of §4 can reverse.
const (
	UndoExec        = "exec"         // run this argv
	UndoRemove      = "remove"       // delete this file
	UndoRestore     = "restore"      // copy source back over target
	UndoStopMonitor = "stop-monitor" // end the §13 item 8 route monitor
)

// Step kinds. Kind reports "exec" for a step that runs an argv; every other
// step carries one of the operation names below (spec §4, §6 step 5, §7,
// §13 item 8).
const (
	OperationExec         = "exec"
	OperationMTU          = "mtu"
	OperationDNSBackup    = "dns-backup"
	OperationDNSApply     = "dns-apply"
	OperationRouteMonitor = "route-monitor"
)

// Undo is what the rollback of spec §4 needs to reverse one step. It is a
// descriptor, not a call, so the executor stays the only thing that touches
// the system.
type Undo struct {
	Action string
	Argv   []string // UndoExec
	Path   string   // UndoRemove
	Source string   // UndoRestore
	Target string   // UndoRestore
}

// Step is one ordered item of the apply plan.
//
// Argv is an already-split argument list for the executor's exec; it is never
// passed through a shell. Stdin is fed on the process's standard input — that
// is where every secret travels: the private key, the header-protection key
// and each peer's preshared key (spec §6 steps 6 and 7, docs/GO-PORT.md §6
// item 1). A step whose work is not one exec (the DNS file operations of §7,
// the MTU derivation of §6 step 5, the route monitor) carries Operation and
// Payload instead of Argv.
type Step struct {
	Description string
	Argv        []string
	Stdin       []byte
	Env         []string // "NAME=value" additions, as os/exec takes them
	Operation   string
	Payload     map[string]any
	Undo        *Undo
}

// Kind is the Python Step.kind property: "exec" when the step runs an argv,
// otherwise the operation name.
func (s *Step) Kind() string {
	if s.Argv != nil {
		return OperationExec
	}
	return s.Operation
}

// PayloadString reads one string-valued payload key. The second result is
// false when the key is absent or not a string, which is how the executor
// tells "this step reads a gateway for no endpoint" from "this step reads no
// gateway".
func (s *Step) PayloadString(key string) (string, bool) {
	value, ok := s.Payload[key]
	if !ok {
		return "", false
	}
	text, ok := value.(string)
	return text, ok
}

// PayloadStrings reads one list-valued payload key.
func (s *Step) PayloadStrings(key string) []string {
	value, ok := s.Payload[key]
	if !ok {
		return nil
	}
	items, ok := value.([]string)
	return items
}

// HasPayloadKey reports the presence the executor dispatches on.
func (s *Step) HasPayloadKey(key string) bool {
	_, ok := s.Payload[key]
	return ok
}

// EnvValue reads one name out of Env, for a test or a hook.
func (s *Step) EnvValue(name string) (string, bool) {
	for _, entry := range s.Env {
		if key, value, ok := cutEnv(entry); ok && key == name {
			return value, true
		}
	}
	return "", false
}

func cutEnv(entry string) (string, string, bool) {
	for index := 0; index < len(entry); index++ {
		if entry[index] == '=' {
			return entry[:index], entry[index+1:], true
		}
	}
	return entry, "", false
}

// Plan is the ordered apply plan of spec §6 plus §7 and §8.
type Plan []*Step

// UndoOrder is the rollback sequence of spec §4: everything this run *creates*
// — the interface, each route, the resolver change, the route monitor — in the
// reverse of the order it was created. Steps without an Undo descriptor
// (addresses, MTU, protocol parameters, peers, hooks, the `up` itself) are
// skipped: destroying the interface this run created reverts them, and the
// oracle never undoes them separately.
func (p Plan) UndoOrder() Plan {
	ordered := make(Plan, 0, len(p))
	for index := len(p) - 1; index >= 0; index-- {
		if p[index].Undo != nil {
			ordered = append(ordered, p[index])
		}
	}
	return ordered
}

// Descriptions is the `[#]` trace the plan would print, in order: the upgrade
// path this card cannot exercise (execution is S1b) becomes assertable here.
func (p Plan) Descriptions() []string {
	lines := make([]string, 0, len(p))
	for _, step := range p {
		lines = append(lines, step.Description)
	}
	return lines
}
