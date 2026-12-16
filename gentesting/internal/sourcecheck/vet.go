// SPDX-FileCopyrightText: Copyright 2015-2025 go-swagger maintainers
// SPDX-License-Identifier: Apache-2.0

package sourcecheck

import (
	"errors"
	"os/exec"
	"testing"
)

// Vet runs go vet with flags on the packages of r, and fails t when vet reports a problem or does not run.
func Vet(t testing.TB, r Run, flags []string) bool {
	t.Helper()

	args := append(append([]string{"vet"}, flags...), r.Patterns...)

	cmd := exec.CommandContext(t.Context(), "go", args...)
	cmd.Dir = r.Dir
	cmd.Env = r.Env

	output, err := cmd.CombinedOutput()
	if err == nil {
		return true
	}

	var exit *exec.ExitError
	if !errors.As(err, &exit) {
		t.Errorf("gentesting: go vet in %s did not run: %v", r.Dir, err)

		return false
	}

	t.Errorf("gentesting: go vet failed in %s:%s", r.Dir, formatFindings(parseFindings(string(output))))

	return false
}
