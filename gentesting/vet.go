// SPDX-FileCopyrightText: Copyright 2015-2025 go-swagger maintainers
// SPDX-License-Identifier: Apache-2.0

package gentesting

import (
	"errors"
	"os/exec"
	"testing"
)

// ShouldVet runs go vet on the packages of the target, and fails t when vet reports a problem or does not run.
//
// go vet type-checks the code before it analyzes it, so ShouldVet also proves that the target compiles,
// on every platform and with no plugin. The failure lists the findings, sorted, with paths relative to [Target.Dir].
//
// [WithPatterns] selects the packages (default "./..."), [WithVetFlags] passes flags such as -printf=false,
// and [WithEnv] and [WithWorkspace] apply to the go command. ShouldVet returns true when vet passes.
func (tg *Target) ShouldVet(t testing.TB, opts ...Option) bool {
	t.Helper()

	o := applyOptions(opts)
	args := append(append([]string{"vet"}, o.vetFlags...), o.patterns...)

	cmd := exec.CommandContext(t.Context(), "go", args...)
	cmd.Dir = tg.dir
	cmd.Env = o.environ()

	output, err := cmd.CombinedOutput()
	if err == nil {
		return true
	}

	var exit *exec.ExitError
	if !errors.As(err, &exit) {
		t.Errorf("gentesting: go vet in %s did not run: %v", tg.dir, err)

		return false
	}

	t.Errorf("gentesting: go vet failed in %s:%s", tg.dir, formatFindings(parseFindings(string(output))))

	return false
}
