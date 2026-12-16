// SPDX-FileCopyrightText: Copyright 2015-2025 go-swagger maintainers
// SPDX-License-Identifier: Apache-2.0

package gentesting

import (
	"testing"

	"github.com/go-openapi/testify/v2/assert"
)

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
