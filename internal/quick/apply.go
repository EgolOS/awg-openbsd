// SPDX-License-Identifier: ISC

package quick

import (
	"context"
	"errors"
	"fmt"
	"io"
	"os"
	"slices"
	"strconv"
	"strings"
	"time"

	"github.com/EgolOS/awg-openbsd/internal/awgsys"
)

// DefaultTimeout bounds one command the tool itself runs. The oracle blocks in
// communicate() with no bound at all; a port that can hang forever on a wedged
// ifconfig is not better, so every argv step gets a deadline. Config hooks are
// the exception and keep the oracle's unbounded behaviour: they are operator
// code, and a hook that legitimately waits on a network it has not yet brought
// up must not be killed (docs/KNOWN-ISSUES.md).
const DefaultTimeout = 30 * time.Second

// run is one facade Exec with the timeout and error translation the oracle's
// System.run does.
//
// The oracle returns (127, "", "<argv[0]>: <strerror>") when the process could
// not be started at all; awgsys.Exec reports the same condition as an error
// with an empty stderr, so the text is rebuilt here, in the oracle's shape. A
// timeout becomes the same 127 with a reason — the oracle has no such path.
func run(sys Sys, argv []string, stdin []byte, env []string, timeout time.Duration) (int, string, string) {
	code, stdout, stderr, _ := runWithErr(sys, argv, stdin, env, timeout)
	return code, stdout, stderr
}

// runWithErr is run() with the underlying exec error kept, so a caller that
// needs to tell a timed-out probe from an interface that is simply absent
// (the host probes of spec §9) does not have to parse stderr.
func runWithErr(sys Sys, argv []string, stdin []byte, env []string, timeout time.Duration) (int, string, string, error) {
	ctx := context.Background()
	cancel := func() {}
	if timeout > 0 {
		ctx, cancel = context.WithTimeout(ctx, timeout)
	}
	defer cancel()

	stdout, stderr, code, err := sys.Exec(ctx, awgsys.ExecOpts{
		Argv:    argv,
		Stdin:   stdin,
		Env:     env,
		Timeout: timeout,
	})
	if err != nil {
		if errors.Is(err, awgsys.ErrTimeout) || errors.Is(err, context.DeadlineExceeded) {
			return 127, stdout,
				fmt.Sprintf("%s: timed out after %s", argv[0], timeout),
				awgsys.ErrTimeout
		}
		if strings.TrimSpace(stderr) == "" {
			stderr = fmt.Sprintf("%s: %s", argv[0], strerror(err))
		}
		return 127, stdout, stderr, err
	}
	return code, stdout, stderr, nil
}

// stepFailure is _StepFailed: one plan step could not be carried out, so the
// run must roll back and exit EXIT_APPLY.
type stepFailure struct{ message string }

func (f *stepFailure) Error() string { return f.message }

func fail(format string, args ...any) error {
	return &stepFailure{message: fmt.Sprintf(format, args...)}
}

// Runner executes a Plan against the facade and owns every effect the apply
// half has: the ordered exec of each step, the DNS file work, the underlay MTU
// read, the hook tolerance rule of §8, and the rollback of §4.
//
// It is the only place in this package that writes: Out takes the two lines
// the oracle puts on stdout (`down` summary), Err takes the `[#]` trace, the
// warnings and the refusals.
type Runner struct {
	Sys Sys
	Out io.Writer
	Err io.Writer
	// Timeout bounds one tool command; zero means DefaultTimeout.
	Timeout time.Duration
	// Resolver is §5's name resolver; nil means net.DefaultResolver. Down
	// resolves hostname endpoints again, best effort, to name the host route
	// it has to delete.
	Resolver Resolver
}

func (r *Runner) logf(format string, args ...any) {
	if r.Err == nil {
		return
	}
	fmt.Fprintf(r.Err, format+"\n", args...)
}

func (r *Runner) outf(format string, args ...any) {
	if r.Out == nil {
		return
	}
	fmt.Fprintf(r.Out, format+"\n", args...)
}

func (r *Runner) commandTimeout() time.Duration {
	if r.Timeout > 0 {
		return r.Timeout
	}
	return DefaultTimeout
}

// exec is one command of the plan. A hook argv keeps the oracle's unbounded
// wait; everything else gets the runner's deadline.
func (r *Runner) exec(argv []string, stdin []byte, env []string) (int, string, string) {
	timeout := r.commandTimeout()
	if len(argv) > 0 && argv[0] == ShellPath {
		timeout = 0
	}
	return run(r.Sys, argv, stdin, env, timeout)
}

// Execute is execute_plan(): run the plan in order, tracing each step to
// stderr as `[#] <text>`, and on the first failure undo what this run created.
//
// Exit classes (§4 step 3): 5 when the run created nothing, 6 when it was
// rolled back, 7 when an undo step failed too and something is left behind.
func (r *Runner) Execute(plan Plan) int {
	// §7: a backup a failed run left behind is refused *before* the first
	// mutation, so a stale file costs no rollback and no interface.
	for _, step := range plan {
		if step.Operation != OperationDNSBackup {
			continue
		}
		backup, _ := step.PayloadString(PayloadBackup)
		if !exists(r.Sys, backup) {
			continue
		}
		source, _ := step.PayloadString(PayloadSource)
		r.logf("awg-quick: %s: a backup from a run that did not restore it "+
			"is still here; restore it first (cp %s %s) and remove the backup",
			backup, backup, source)
		return ExitPrecondition
	}

	created := make(Plan, 0, len(plan))
	gateways := make(map[string]string, len(plan))
	for _, step := range plan {
		r.logf("[#] %s", step.Description)
		if err := r.runStep(step, gateways); err != nil {
			var refusal *Error
			if errors.As(err, &refusal) {
				r.logf("awg-quick: %s", refusal.Message)
			} else {
				r.logf("awg-quick: %s", err.Error())
			}
			return r.rollback(created, gateways)
		}
		if step.Undo != nil {
			created = append(created, step)
		}
	}
	return ExitOK
}

// runStep is _run_step(): carry out one step; raise on failure, warn on a
// tolerated one.
func (r *Runner) runStep(step *Step, gateways map[string]string) error {
	switch step.Operation {
	case OperationDNSBackup:
		return r.dnsBackup(step)
	case OperationDNSApply:
		return r.dnsApply(step)
	case OperationMTU:
		return r.mtuApply(step)
	case OperationRouteMonitor:
		return r.startMonitor(step)
	}
	if step.Argv == nil {
		return fail("unknown plan step: %s", step.Description)
	}

	argv, err := substituteGateway(step, gateways)
	if err != nil {
		return err
	}
	code, stdout, stderr := r.exec(argv, step.Stdin, step.Env)

	if endpoint, ok := step.PayloadString(PayloadEndpoint); ok {
		// §6 step 8: read, never guess.
		if code != 0 {
			return refuse(ExitPrecondition,
				"%s: route lookup failed: %s; refusing to guess the gateway",
				endpoint, detailText(stderr, stdout, code))
		}
		gateway, found := ParseGateway(stdout)
		if !found {
			return refuse(ExitPrecondition,
				"%s: the route lookup printed no gateway; refusing to guess one",
				endpoint)
		}
		gateways[endpoint] = gateway
		return nil
	}

	if code != 0 {
		detail := detailText(stderr, stdout, code)
		if toleratesFailure(step) {
			r.logf("awg-quick: warning: %s failed (%s); the tunnel is up and "+
				"the hook is operator code, so the run continues",
				step.Description, detail)
			return nil
		}
		return fail("%s: %s", step.Description, detail)
	}
	return nil
}

// toleratesFailure is _tolerates_failure(): §8 as decided in NOTES-rewrite §7 —
// PostUp and PostDown warn and continue; PreUp and PreDown abort.
func toleratesFailure(step *Step) bool {
	phase, ok := step.PayloadString(PayloadPhase)
	if !ok {
		return false
	}
	return phase == "PostUp" || phase == "PostDown"
}

// substituteGateway is _substitute_gateway(): replace the §6 step 8
// placeholder with the gateway that was read.
func substituteGateway(step *Step, gateways map[string]string) ([]string, error) {
	if !slices.Contains(step.Argv, GatewayPlaceholder) {
		return step.Argv, nil
	}
	key, _ := step.PayloadString(PayloadGatewayFor)
	gateway, ok := gateways[key]
	if !ok {
		return nil, refuse(ExitPrecondition,
			"%s: no gateway was read for this endpoint; refusing to guess a route",
			key)
	}
	argv := make([]string, len(step.Argv))
	for index, token := range step.Argv {
		if token == GatewayPlaceholder {
			argv[index] = gateway
			continue
		}
		argv[index] = token
	}
	return argv, nil
}

// dnsBackup is _dns_backup(): copy the resolver file to its per-interface
// backup. The copy is created with O_EXCL, so the backup can never replace an
// existing one even if another process creates it between the §7 preflight
// and this step.
func (r *Runner) dnsBackup(step *Step) error {
	source, _ := step.PayloadString(PayloadSource)
	backup, _ := step.PayloadString(PayloadBackup)
	data, err := r.Sys.ReadFile(source)
	if err != nil {
		return fail("cannot copy %s to %s: %s", source, backup, strerror(err))
	}
	if err := r.Sys.CreateExclusive(backup, data, 0o644); err != nil {
		if errors.Is(err, os.ErrExist) {
			return fail("%s exists; refusing to overwrite it", backup)
		}
		return fail("cannot copy %s to %s: %s", source, backup, strerror(err))
	}
	return nil
}

// dnsApply is _dns_apply(): hand the resolvers to resolvd(8) through `route
// nameserver`. A failure is a step failure, not a warning: a tunnel whose
// resolver was never told about it leaks DNS.
func (r *Runner) dnsApply(step *Step) error {
	iface, _ := step.PayloadString(PayloadIface)
	r.warnResolverState()
	argv := append([]string{RoutePath, "nameserver", iface},
		step.PayloadStrings(PayloadNameservers)...)
	code, stdout, stderr := r.exec(argv, nil, nil)
	if code != 0 {
		return fail("route nameserver %s: %s", iface,
			detailText(stderr, stdout, code))
	}
	return nil
}

// warnResolverState is _warn_resolver_state(): each warning states the
// consequence, not just the condition.
func (r *Runner) warnResolverState() {
	if r.processRunning("unwind") {
		r.logf("awg-quick: warning: unwind(8) is running: it owns the resolver " +
			"socket, so queries bypass the tunnel and DNS will leak")
	}
	if !r.processRunning("resolvd") {
		r.logf("awg-quick: warning: resolvd(8) is not running: DNS will not be " +
			"configured from /etc/resolv.conf and the tunnel's resolver " +
			"will not be used")
	}
}

// processRunning is _process_running(): pgrep -x <name>.
func (r *Runner) processRunning(name string) bool {
	code, _, _ := run(r.Sys, []string{PgrepPath, "-x", name}, nil, nil,
		r.commandTimeout())
	return code == 0
}

// mtuApply is _mtu_apply(): §6 step 5 without an MTU — derive underlay − 80,
// then set it.
func (r *Runner) mtuApply(step *Step) error {
	iface, _ := step.PayloadString(PayloadIface)
	endpoint, _ := step.PayloadString(PayloadEndpoint)
	underlay, ok := UnderlayMTU(r.Sys, endpoint, r.commandTimeout())
	var mtu int
	if !ok {
		// The retired tool's fallback path: assume a 1500-byte underlay, which
		// is the 1420 the flat default already was — but say so, because on a
		// 1280-byte link this is the wrong number.
		mtu = FallbackMTU()
		label := endpoint
		if label == "" {
			label = "no endpoint"
		}
		r.logf("awg-quick: warning: cannot read the underlay MTU for %s (%s); "+
			"assuming %d and using %d",
			iface, label, UnderlayMTUFallback, mtu)
	} else {
		mtu = TunnelMTU(underlay)
		r.logf("awg-quick: %s: underlay mtu %d, tunnel mtu %d",
			iface, underlay, mtu)
	}
	code, stdout, stderr := r.exec(
		[]string{IfconfigPath, iface, "mtu", strconv.Itoa(mtu)}, nil, nil)
	if code != 0 {
		return fail("mtu %d on %s: %s", mtu, iface,
			detailText(stderr, stdout, code))
	}
	return nil
}

// startMonitor is _start_monitor(): launch the detached route monitor through
// the facade and record its pid in the per-interface pid file. Any failure to
// start it warns and lets `up` continue, as the oracle does.
func (r *Runner) startMonitor(step *Step) error {
	iface, _ := step.PayloadString(PayloadIface)
	endpoints := step.PayloadStrings(PayloadEndpoints)
	// The monitor is this same binary in a hidden child mode. Any failure to
	// start it takes the oracle's tolerated path: warn and let `up` finish.
	executable, err := os.Executable()
	if err == nil {
		argv := append([]string{executable, MonitorCommand, iface}, endpoints...)
		var pid int
		pid, err = r.Sys.StartDetached(argv)
		if err == nil {
			pidfile := fmt.Sprintf(MonitorPIDTemplate, iface)
			// The oracle's child writes its own pid and ignores an OSError
			// writing it; the pidfile is the handle `down` later uses, not a
			// reason to fail the run.
			_ = r.Sys.WriteFile(pidfile, []byte(strconv.Itoa(pid)+"\n"), 0o644)
			return nil
		}
	}
	r.logf("awg-quick: warning: cannot start the route monitor for %s: %s; "+
		"a changed default route will break the tunnel until it is brought up again",
		iface, strerror(err))
	return nil
}

// rollback is _rollback(): undo everything this run created, in reverse order.
// Something was created and undone, so §4 step 3 makes it an apply failure
// that was rolled back (ExitApply), even when the step that failed was a
// precondition refusal.
func (r *Runner) rollback(created Plan, gateways map[string]string) int {
	if len(created) == 0 {
		r.logf("awg-quick: nothing had been created; nothing to roll back")
		return ExitPrecondition
	}
	leftovers := make([]string, 0, len(created))
	for index := len(created) - 1; index >= 0; index-- {
		step := created[index]
		r.logf("[#] undo: %s", step.Description)
		if err := r.undoStep(step, gateways); err != nil {
			leftovers = append(leftovers, step.Description)
			r.logf("awg-quick: rollback: %s could not be undone: %s",
				step.Description, err)
		}
	}
	if len(leftovers) > 0 {
		r.logf("awg-quick: rollback incomplete; left behind: %s",
			strings.Join(leftovers, "; "))
		return ExitRollback
	}
	r.logf("awg-quick: rolled back %d change(s)", len(created))
	return ExitApply
}

// undoStep is _undo_step(): carry out one undo descriptor.
func (r *Runner) undoStep(step *Step, gateways map[string]string) error {
	undo := step.Undo
	switch undo.Action {
	case UndoExec:
		argv := undo.Argv
		if slices.Contains(argv, GatewayPlaceholder) {
			key, _ := step.PayloadString(PayloadGatewayFor)
			gateway, ok := gateways[key]
			if !ok {
				return fail("the gateway is unknown")
			}
			replaced := make([]string, len(argv))
			for index, token := range argv {
				if token == GatewayPlaceholder {
					replaced[index] = gateway
					continue
				}
				replaced[index] = token
			}
			argv = replaced
		}
		code, stdout, stderr := r.exec(argv, nil, nil)
		if code != 0 {
			return fail("%s", detailText(stderr, stdout, code))
		}
		return nil
	case UndoRemove:
		return r.Sys.Remove(undo.Path)
	case UndoRestore:
		data, err := r.Sys.ReadFile(undo.Source)
		if err != nil {
			return err
		}
		return r.Sys.WriteFile(undo.Target, data, 0o644)
	case UndoStopMonitor:
		iface, _ := step.PayloadString(PayloadIface)
		return r.stopMonitor(iface)
	}
	return fail("unknown undo action: %s", undo.Action)
}

// stopMonitor is stop_monitor(): read the pid file, confirm through ps(1) that
// the pid still names this tool, SIGTERM it, then remove the pid file. A stale
// pid file whose pid now names something else is removed without a signal.
// The pid file of a live monitor is never deleted without stopping it first.
func (r *Runner) stopMonitor(iface string) error {
	if iface == "" {
		return nil
	}
	pidfile := fmt.Sprintf(MonitorPIDTemplate, iface)
	data, err := r.Sys.ReadFile(pidfile)
	if err != nil {
		return nil
	}
	pid, err := strconv.Atoi(strings.TrimSpace(string(data)))
	if err != nil {
		return nil
	}
	code, stdout, _ := r.exec(
		[]string{PsPath, "-p", strconv.Itoa(pid), "-o", "command="}, nil, nil)
	// A stale pidfile whose pid now names something else is never killed:
	// the command line must be this tool, not merely a live pid.
	if code != 0 || !strings.Contains(stdout, "awg-quick") {
		r.Sys.Remove(pidfile)
		return nil
	}
	_ = r.Sys.Terminate(pid)
	r.Sys.Remove(pidfile)
	return nil
}

// WriteFileMode is the mode the resolver restore writes with: the oracle's
// write_text default, which only matters when the file is created.
const WriteFileMode os.FileMode = 0o644
