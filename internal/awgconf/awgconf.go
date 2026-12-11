// SPDX-License-Identifier: ISC

// Package awgconf is the AmneziaWG configuration grammar: the parser, the
// validators and the field tables every ported tool shares.
//
// It ports the grammar half of sbin/awg-quick — parse_config, the key
// parsers, validate and the endpoint parser (docs/AWG-QUICK-SPEC.md §3,
// §3.5, §4) — and it keeps that file as the parity oracle: docs/GO-PORT.md §5
// makes identical exit codes, stdout and stderr the acceptance test, so every
// message below is copied verbatim, ellipsis characters and all. A reworded
// message is a divergence, not an improvement.
//
// Two shapes differ from the Python object model on purpose, both because Go
// has types Python does not:
//
//   - an absent scalar is reported by the Lines map (the per-key line
//     numbers the Python side keeps) instead of by None, so "MTU = 0" and
//     "no MTU" stay distinct where a zero value would have hidden it;
//   - Table is a small struct because Python's cfg.table holds either a
//     keyword or an int.
//
// The parse → validate pipeline is the only supported one: Parse records raw
// strings, Validate coerces them (MTU and ListenPort become numbers, Table
// becomes a Table, Version becomes "legacy" or "3.1") exactly as the oracle
// does. Validate keeps the raw strings, so running it twice is harmless.
package awgconf

import (
	"errors"
	"fmt"
)

// Exit status classes (spec §11), copied from sbin/awg-quick. Never invent a
// number: docs/GO-PORT.md §5 makes these part of the CLI contract.
const (
	ExitOK           = 0
	ExitUsage        = 1
	ExitConfig       = 2 // missing file, not regular, wrong owner or mode
	ExitSyntax       = 3 // grammar or validation refusal
	ExitResolve      = 4 // endpoint unresolvable
	ExitPrecondition = 5
	ExitApply        = 6
	ExitRollback     = 7
	// ExitHook is kept for the table of spec §11: the owner decided that a
	// failing PostUp/PostDown warns and continues instead of claiming this
	// class.
	ExitHook = 8
)

// Protocol selectors of spec §3.3.
const (
	VersionLegacy = "legacy"
	Version31     = "3.1"
)

// ConfDir is the config directory the installer and the guide fix (spec §2).
const ConfDir = "/etc/amnezia/amneziawg"

// ConfSuffix is the config file suffix.
const ConfSuffix = ".conf"

// Error is a refusal: the exit class of spec §11 plus the operator message.
//
// Message never carries the "awg-quick: " prefix; the CLI adds it, so a
// message reads "awg-quick: <file>:<line>: <key>: <reason>" (§3.5).
type Error struct {
	ExitCode int
	Message  string
}

func (e *Error) Error() string { return e.Message }

// ExitCodeOf reports the exit class of err without the caller re-deriving it.
// A nil error is ExitOK. Any error that is not an *Error is a syntax refusal,
// because every error this package produces is one.
func ExitCodeOf(err error) int {
	if err == nil {
		return ExitOK
	}
	var refusal *Error
	if errors.As(err, &refusal) {
		return refusal.ExitCode
	}
	return ExitSyntax
}

// refuse builds a refusal with an explicit exit class (the Python Refusal
// constructor).
func refuse(code int, format string, args ...any) *Error {
	return &Error{ExitCode: code, Message: fmt.Sprintf(format, args...)}
}

// syntax builds the §3.5 line form: <source>:<line>: <key>: <reason>.
func syntax(source string, line int, key, format string, args ...any) *Error {
	return refuse(ExitSyntax, "%s:%d: %s: %s",
		source, line, key, fmt.Sprintf(format, args...))
}
