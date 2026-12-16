// SPDX-FileCopyrightText: Copyright 2015-2025 go-swagger maintainers
// SPDX-License-Identifier: Apache-2.0

package options

import (
	"os"
	"testing"

	"github.com/go-openapi/testify/v2/assert"
)

func TestEnviron(t *testing.T) {
	// Compare only what options add: the process environment may hold secrets, never print it.
	base := len(os.Environ())

	added := Apply(nil).Environ()[base:]
	assert.Equal(t, []string{"GOWORK=off"}, added)

	added = Apply([]Option{WithWorkspace(), WithEnv("GOFLAGS=-mod=mod")}).Environ()[base:]
	assert.Equal(t, []string{"GOFLAGS=-mod=mod"}, added)

	assert.Equal(t, []string{"./..."}, Apply([]Option{WithPatterns()}).Patterns)
}
