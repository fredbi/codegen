// SPDX-FileCopyrightText: Copyright 2015-2025 go-swagger maintainers
// SPDX-License-Identifier: Apache-2.0

package gentesting

import (
	"fmt"
	"strings"
	"testing"

	"github.com/go-openapi/testify/v2/assert"
)

func TestParseFindings(t *testing.T) {
	found, other := parseFindings("# example.com/m/b\nvet: b\\b.go:3:23: undefined: x\r\n./a/a.go:5:24: bad printf\n\nsome other line\n")
	assert.Equal(t, []finding{
		{file: "b/b.go", line: 3, col: 23, message: "undefined: x"},
		{file: "a/a.go", line: 5, col: 24, message: "bad printf"},
	}, found)
	assert.Equal(t, []string{"some other line"}, other)

	assert.Equal(t, "\na/a.go:5:24: bad printf\nb/b.go:3:23: undefined: x\nsome other line", formatFindings(found, other))
}

func TestFormatFindingsCap(t *testing.T) {
	found := make([]finding, 0, maxFindings+5)
	other := make([]string, 0, maxFindings+5)
	for i := range maxFindings + 5 {
		found = append(found, finding{file: "f.go", line: maxFindings + 5 - i, col: 1, message: "m"})
		other = append(other, fmt.Sprintf("line %d", i))
	}

	out := formatFindings(found, other)
	assert.True(t, strings.HasPrefix(out, "\nf.go:1:1: m\nf.go:2:1: m\n"))
	assert.Contains(t, out, "\n... and 5 more\n")
	assert.Contains(t, out, "\n... and 5 more lines")
	assert.NotContains(t, out, "f.go:21:1")
}

func TestSanitizeModulePath(t *testing.T) {
	for name, want := range map[string]string{
		"TestX":              "testx",
		"TestX/Sub_Test#01":  "testx/sub_test-01",
		"TestX//.hidden./x":  "testx/hidden/x",
		"TestÉté":            "test-t-",
		"/":                  "target",
		"TestX/with space~!": "testx/with-space--",
	} {
		assert.Equal(t, want, sanitizeModulePath(name), name)
	}
}

func TestTruncate(t *testing.T) {
	short := []byte("short")
	assert.Equal(t, short, truncate(short))

	long := []byte(strings.Repeat("x", maxOutput+10))
	got := truncate(long)
	assert.Len(t, got, maxOutput+3)
	assert.Equal(t, strings.Repeat("x", maxOutput+10), string(long), "the input is left as it was")
}
