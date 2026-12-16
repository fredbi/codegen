// SPDX-FileCopyrightText: Copyright 2015-2025 go-swagger maintainers
// SPDX-License-Identifier: Apache-2.0

package errs

import (
	"strings"
	"testing"

	"github.com/go-openapi/testify/v2/assert"
)

func TestTruncate(t *testing.T) {
	short := []byte("short")
	assert.Equal(t, short, Truncate(short))

	long := []byte(strings.Repeat("x", MaxOutput+10))
	got := Truncate(long)
	assert.Len(t, got, MaxOutput+3)
	assert.Equal(t, strings.Repeat("x", MaxOutput+10), string(long), "the input is left as it was")
}
