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

func TestSymbolStrings(t *testing.T) {
	kinds := []string{}
	for k := SymbolNone; k <= SymbolValue+1; k++ {
		kinds = append(kinds, k.String())
	}
	assert.Equal(t, []string{"none", "const", "var", "type", "func", "field", "method", "value", "SymbolKind(8)"}, kinds)

	assert.Equal(t, "example.com/m.Model", Symbol{PkgPath: "example.com/m", Name: "Model"}.String())
	assert.Equal(t, "[]int", Symbol{Name: "[]int"}.String())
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

func TestSymbolsStopEarly(t *testing.T) {
	p := &Package{symbols: []Symbol{{Name: "A"}, {Name: "B"}}}
	var seen []string
	for s := range p.Symbols() {
		seen = append(seen, s.Name)
		break
	}
	assert.Equal(t, []string{"A"}, seen)
}

func TestEntryWithoutType(t *testing.T) {
	var e Entry
	assert.False(t, e.HasMethod("X"))
	_, ok := e.ElementType()
	assert.False(t, ok)
	_, ok = e.Field("X")
	assert.False(t, ok)
	assert.Nil(t, e.Interface())
}
