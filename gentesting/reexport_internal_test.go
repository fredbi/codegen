// SPDX-FileCopyrightText: Copyright 2015-2025 go-swagger maintainers
// SPDX-License-Identifier: Apache-2.0

package gentesting

import (
	"go/constant"
	"go/token"
	"go/types"
	"os"
	"testing"

	"github.com/go-openapi/testify/v2/assert"
)

func TestFitsDefault(t *testing.T) {
	for _, tc := range []struct {
		literal string
		tok     token.Token
		kind    types.BasicKind
		fits    bool
	}{
		{"42", token.INT, types.Int, true},
		{"1180591620717411303424", token.INT, types.Int, false},
		{"'x'", token.CHAR, types.Int32, true},
		{"1180591620717411303424", token.INT, types.Int32, false},
		{"1.5", token.FLOAT, types.Float64, true},
		{"1e400", token.FLOAT, types.Float64, false},
		{"2i", token.IMAG, types.Complex128, true},
		{"1e400i", token.IMAG, types.Complex128, false},
		{`"s"`, token.STRING, types.String, true},
	} {
		v := constant.MakeFromLiteral(tc.literal, tc.tok, 0)
		assert.Equalf(t, tc.fits, fitsDefault(v, tc.kind), "%s as %v", tc.literal, tc.kind)
	}
}

func TestEnviron(t *testing.T) {
	// Compare only what options add: the process environment may hold secrets, never print it.
	base := len(os.Environ())

	added := applyOptions(nil).environ()[base:]
	assert.Equal(t, []string{"GOWORK=off"}, added)

	added = applyOptions([]Option{WithWorkspace(), WithEnv("GOFLAGS=-mod=mod")}).environ()[base:]
	assert.Equal(t, []string{"GOFLAGS=-mod=mod"}, added)

	assert.Equal(t, []string{"./..."}, applyOptions([]Option{WithPatterns()}).patterns)
}
