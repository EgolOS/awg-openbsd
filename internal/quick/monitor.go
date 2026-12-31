// SPDX-License-Identifier: ISC

package quick

import (
	"fmt"
	"io"
	"strings"
	"time"
)

// MonitorCommand is the hidden subcommand the detached route monitor runs as
// (its own executable, no arguments before it in the usage block). It is not
// advertised: `up` starts it through the facade, never an operator.
const MonitorCommand = "__route-monitor"

// PsPath is the absolute ps(1) path stop_monitor runs.
const PsPath = "/bin/ps"

// RouteMonitor re-installs the endpoint-direct host route when the table moves.
//
// One instance per interface, driven one `route -n monitor` line at a time so
// the decision is testable without a routing socket: Alive is the interface
// check, HandleLine is the reaction (§13 item 8).
type RouteMonitor struct {
	Iface     string
	Endpoints []string
	Sys       Sys
	Err       io.Writer
	Timeout   time.Duration
	Reapplied int
}

func (m *RouteMonitor) logf(format string, args ...any) {
	if m.Err == nil {
		return
	}
	fmt.Fprintf(m.Err, format+"\n", args...)
}

func (m *RouteMonitor) timeout() time.Duration {
	if m.Timeout > 0 {
		return m.Timeout
	}
	return DefaultTimeout
}

// Alive is alive(): the interface still exists.
func (m *RouteMonitor) Alive() bool {
	code, _, _, _ := runWithErr(m.Sys, []string{IfconfigPath, m.Iface},
		nil, nil, m.timeout())
	return code == 0
}

// Affects is affects(): a change to the default route, or to an endpoint's own
// route.
func (m *RouteMonitor) Affects(line string) bool {
	if !strings.Contains(line, "RTM_") {
		return false
	}
	if strings.Contains(line, "default") {
		return true
	}
	for _, endpoint := range m.Endpoints {
		if strings.Contains(line, endpoint) {
			return true
		}
	}
	return false
}

// HandleLine is handle_line(): react to an affecting line by re-applying each
// endpoint's host route.
func (m *RouteMonitor) HandleLine(line string) bool {
	if !m.Affects(line) {
		return false
	}
	for _, endpoint := range m.Endpoints {
		m.Reapply(endpoint)
	}
	return true
}

// Reapply is reapply(): re-read the gateway and re-install the §6 step 10
// host route.
func (m *RouteMonitor) Reapply(endpoint string) {
	code, stdout, _, _ := runWithErr(m.Sys,
		[]string{RoutePath, "-n", "get", endpoint}, nil, nil, m.timeout())
	gateway, found := ParseGateway(stdout)
	if code != 0 || !found {
		m.logf("awg-quick: warning: route monitor: no route to %s; its host "+
			"route is left as it was", endpoint)
		return
	}
	// The previous host route may still be there; a failing delete is not
	// an event. The add is what decides whether the route was restored.
	run(m.Sys, []string{RoutePath, "delete", "-host", endpoint, gateway},
		nil, nil, m.timeout())
	code, stdout, stderr := run(m.Sys,
		[]string{RoutePath, "add", "-host", endpoint, gateway},
		nil, nil, m.timeout())
	if code != 0 {
		m.logf("awg-quick: warning: route monitor: cannot restore the host "+
			"route for %s: %s", endpoint, detailText(stderr, stdout, code))
		return
	}
	m.Reapplied++
}

// RunRouteMonitor is the hidden child entry point (`awg-quick __route-monitor
// <iface> <endpoint>...`): read `route -n monitor` until the interface is gone
// or the stream ends, then remove the pid file.
func RunRouteMonitor(args []string, sys Sys, errOut io.Writer) int {
	if len(args) == 0 {
		return ExitUsage
	}
	iface := args[0]
	endpoints := append([]string(nil), args[1:]...)
	pidfile := fmt.Sprintf(MonitorPIDTemplate, iface)
	// The oracle's child unlinks its pid file in a finally block, whether the
	// loop ended normally or route -n monitor could not be started.
	defer sys.Remove(pidfile)

	monitor := &RouteMonitor{
		Iface:     iface,
		Endpoints: endpoints,
		Sys:       sys,
		Err:       errOut,
	}
	stream, err := sys.OpenStream([]string{RoutePath, "-n", "monitor"})
	if err != nil {
		return ExitOK
	}
	defer stream.Close()

	// route -n monitor prints one record over several lines: a "got message"
	// line, the RTM_* header, attributes, and the sockaddrs line that carries
	// the destination ("default" or the endpoint). Match the whole record,
	// and act once per record, not per line.
	record := ""
	handled := false
	for {
		line, ok := stream.Next()
		if !ok {
			break
		}
		if !monitor.Alive() {
			break
		}
		if strings.HasPrefix(line, "got message of size") {
			record = ""
			handled = false
			continue
		}
		record += line
		if !handled && monitor.Affects(record) {
			monitor.HandleLine(record)
			handled = true
		}
	}
	return ExitOK
}
