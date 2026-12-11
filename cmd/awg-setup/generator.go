// SPDX-License-Identifier: ISC

package main

// The generator the wizard drives: the config generator binary, run with a
// fixed argv list and no shell.  The oracle points at ../tools/awg-config-gen
// relative to itself; the Go build installs awg-config-gen beside awg-setup, so
// the lookup is the same idea with the paths this product actually ships.

import (
	"errors"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"time"

	"github.com/EgolOS/awg-openbsd/internal/setup"
)

// generatorTimeout bounds one generator run, as the oracle's 120 seconds do.
const generatorTimeout = 120 * time.Second

type cliGenerator struct {
	path string
}

// newProbes is the host-facts seam: the command uses the real system, a test
// supplies a fake host with the same adapter interface.
var newProbes = func() setup.ProbeAdapter { return setup.NewSystemProbes() }

// newGenerator resolves the generator: an explicit AWG_CONFIG_GEN, then the
// directory holding this binary, then one level up in bin/, then PATH.
func newGenerator() *cliGenerator {
	if explicit := os.Getenv("AWG_CONFIG_GEN"); explicit != "" {
		return &cliGenerator{path: explicit}
	}
	candidates := make([]string, 0, 3)
	if self, err := os.Executable(); err == nil {
		directory := filepath.Dir(self)
		candidates = append(candidates,
			filepath.Join(directory, setup.GeneratorTool),
			filepath.Join(directory, "..", "bin", setup.GeneratorTool))
	}
	for _, candidate := range candidates {
		if info, err := os.Stat(candidate); err == nil && info.Mode().IsRegular() {
			return &cliGenerator{path: filepath.Clean(candidate)}
		}
	}
	if found, err := exec.LookPath(setup.GeneratorTool); err == nil {
		return &cliGenerator{path: found}
	}
	return &cliGenerator{path: setup.GeneratorTool}
}

func (g *cliGenerator) Path() string { return g.path }

func (g *cliGenerator) Run(argv []string) (setup.GeneratorResult, error) {
	if info, err := os.Stat(g.path); err != nil || !info.Mode().IsRegular() {
		return setup.GeneratorResult{}, &setup.ProvisionError{Message: fmt.Sprintf(
			"the config generator is missing at %s; nothing was created — no config "+
				"file and no state.", g.path)}
	}
	command := exec.Command(g.path, argv...)
	command.Env = append([]string{
		"PATH=/usr/bin:/bin:/usr/sbin:/sbin:/usr/local/bin:/usr/local/sbin",
		"LC_ALL=C",
	}, "HOME=/root")
	var stdout, stderr strings.Builder
	command.Stdout = &stdout
	command.Stderr = &stderr
	command.Stdin = nil

	done := make(chan error, 1)
	if err := command.Start(); err != nil {
		return setup.GeneratorResult{}, &setup.ProvisionError{Message: fmt.Sprintf(
			"cannot run the config generator (%T); nothing was created — no config "+
				"file and no state.", err)}
	}
	go func() { done <- command.Wait() }()

	select {
	case err := <-done:
		result := setup.GeneratorResult{Stdout: stdout.String(), Stderr: stderr.String()}
		if err == nil {
			return result, nil
		}
		var exitErr *exec.ExitError
		if errors.As(err, &exitErr) {
			result.Code = exitErr.ExitCode()
			return result, nil
		}
		return setup.GeneratorResult{}, &setup.ProvisionError{Message: fmt.Sprintf(
			"cannot run the config generator (%T); nothing was created — no config "+
				"file and no state.", err)}
	case <-time.After(generatorTimeout):
		_ = command.Process.Kill()
		<-done
		return setup.GeneratorResult{}, &setup.ProvisionError{Message: "cannot run the " +
			"config generator (TimeoutExpired); nothing was created — no config file " +
			"and no state."}
	}
}

// sayStdout is the wizard's only output stream: the oracle writes everything,
// refusals included, to stdout.
func sayStdout(message string) {
	fmt.Fprintln(os.Stdout, message)
}
