// SPDX-FileCopyrightText: Copyright 2015-2025 go-swagger maintainers
// SPDX-License-Identifier: Apache-2.0

package symbols

import (
	"testing"

	"github.com/go-openapi/testify/v2/assert"
)

func TestSymbolStrings(t *testing.T) {
	kinds := []string{}
	for k := SymbolNone; k <= SymbolValue+1; k++ {
		kinds = append(kinds, k.String())
	}
	assert.Equal(t, []string{"none", "const", "var", "type", "func", "field", "method", "value", "SymbolKind(8)"}, kinds)

	assert.Equal(t, "example.com/m.Model", Symbol{PkgPath: "example.com/m", Name: "Model"}.String())
	assert.Equal(t, "[]int", Symbol{Name: "[]int"}.String())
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
