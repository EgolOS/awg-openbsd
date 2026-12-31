// Package main is the awg-quick command.
//
// The dispatch is the Python main(argv) of sbin/awg-quick byte for byte: one
// `usage:` block on stdout for -h/--help, on stderr for no arguments and after
// an unknown subcommand, the arity refusals alone (the Python side prints no
// usage there), and the same exit classes. Everything effectful lives in
// internal/quick; this file only decides which subcommand runs.
//
// The one documented addition is --version (docs/GO-PORT.md §5 allows the
// version banner to gain a " (go)" suffix; the flag is the port's own and is
// absent from the usage block, so `-h` stays identical to the oracle's).
package main

import (
	"fmt"
	"io"
	"os"

	"github.com/EgolOS/awg-openbsd/internal/awgsys"
	"github.com/EgolOS/awg-openbsd/internal/quick"
)

const (
	versionBanner = "awg-quick -- independent AmneziaWG tunnel configurator. (go)"
	usageText     = `usage: awg-quick up    <config>
       awg-quick down  <config>
       awg-quick show  [<config>]
       awg-quick -h | --help

<config> is a bare name (resolved under /etc/amnezia/amneziawg) or a path.

Only load configs you trust. awg-quick config hooks run as root.
`
)

// The exit classes, from the one table the package owns (spec §11).
const (
	exitOK       = quick.ExitOK
	exitUsage    = quick.ExitUsage
	exitConfig   = quick.ExitConfig
	exitSyntax   = quick.ExitSyntax
	exitResolve  = quick.ExitResolve
	exitPrecond  = quick.ExitPrecondition
	exitApply    = quick.ExitApply
	exitRollback = quick.ExitRollback
	exitHook     = quick.ExitHook
)

func main() {
	os.Exit(run(os.Args[1:], awgsys.System{}, os.Stdout, os.Stderr))
}

// run is main(argv, system): the oracle's dispatch with the system facade and
// the two streams injected, so the whole CLI can be driven by a test.
func run(argv []string, sys quick.Sys, out, errOut io.Writer) int {
	// --version: strictly additive, not in usage.
	if len(argv) == 1 && argv[0] == "--version" {
		fmt.Fprintln(out, versionBanner)
		return exitOK
	}

	// Hidden route-monitor child mode (§13 item 8): `up` starts this binary
	// with MonitorCommand, detached; it is not part of the operator grammar.
	if len(argv) >= 1 && argv[0] == quick.MonitorCommand {
		return quick.RunRouteMonitor(argv[1:], sys, errOut)
	}

	// -h / --help in position 0 -> usage on stdout, exit 0.
	if len(argv) >= 1 && (argv[0] == "-h" || argv[0] == "--help") {
		fmt.Fprint(out, usageText)
		return exitOK
	}

	// No subcommand -> usage on stderr, exit 1.
	if len(argv) == 0 {
		fmt.Fprint(errOut, usageText)
		return exitUsage
	}

	command := argv[0]
	if command != "up" && command != "down" && command != "show" {
		fmt.Fprintf(errOut, "awg-quick: unknown subcommand: %s\n", command)
		fmt.Fprint(errOut, usageText)
		return exitUsage
	}

	rest := argv[1:]
	if command == "show" {
		if len(rest) > 1 {
			fmt.Fprint(errOut, "awg-quick: show takes at most one config\n")
			return exitUsage
		}
	} else if len(rest) != 1 {
		fmt.Fprintf(errOut, "awg-quick: %s takes exactly one config\n", command)
		return exitUsage
	}

	switch command {
	case "up":
		return quick.Up(rest[0], sys, out, errOut)
	case "down":
		return quick.Down(rest[0], sys, out, errOut)
	default:
		var argument *string
		if len(rest) == 1 {
			argument = &rest[0]
		}
		return quick.Show(argument, sys, out, errOut)
	}
}
