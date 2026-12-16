// SPDX-FileCopyrightText: Copyright 2015-2025 go-swagger maintainers
// SPDX-License-Identifier: Apache-2.0

package gentesting_test

import (
	"context"
	"encoding"
	"fmt"
	"io"
	"reflect"
	"testing"

	"github.com/go-openapi/codegen/gentesting"
	"github.com/go-openapi/testify/v2/assert"
)

func TestTypeContract(t *testing.T) {
	pkg := generatedPackage(t)
	model := gentesting.NewModel(lookup(t, pkg, "Model"))
	status := gentesting.NewType(lookup(t, pkg, "Status"))
	base := gentesting.NewType(lookup(t, pkg, "BaseType"))
	notType := gentesting.NewType(lookup(t, pkg, "Sum"))

	t.Run("holds", func(t *testing.T) {
		assert.True(t, model.HasMethod(t, "Validate", "func(context.Context) error"), "pointer receiver")
		assert.True(t, model.HasMethod(t, "MarshalBinary", "func() ([]byte, error)", gentesting.ByValue()))
		assert.True(t, model.HasMethod(t, "Rename", "func(string) string"))
		assert.True(t, model.HasMethodType(t, "Validate", reflect.TypeFor[func(context.Context) error]()))
		assert.True(t, model.Implements(t, reflect.TypeFor[encoding.BinaryMarshaler]()))
		assert.True(t, model.Implements(t, reflect.TypeFor[encoding.BinaryUnmarshaler]()), "on *Model")
		assert.True(t, model.Implements(t, reflect.TypeFor[encoding.BinaryMarshaler](), gentesting.ByValue()))
		assert.True(t, status.Implements(t, reflect.TypeFor[fmt.Stringer](), gentesting.ByValue()))
		assert.True(t, base.HasMethod(t, "ModelKind", "func() ModelKind"), "interface type")
	})

	for _, tc := range []struct {
		name  string
		check func(testing.TB) bool
		want  string
	}{
		{"no method", func(t testing.TB) bool { return model.HasMethod(t, "DeepCopy", "func() *Model") },
			generated + ".Model has no method DeepCopy"},
		{"signature", func(t testing.TB) bool { return model.HasMethod(t, "Rename", "func(string)") },
			"method " + generated + ".Model.Rename has type func(string) string, want func(string)"},
		{"reflect signature", func(t testing.TB) bool {
			return model.HasMethodType(t, "Rename", reflect.TypeFor[func(string)]())
		}, "method " + generated + ".Model.Rename has type func(string) string, want func(string)"},
		{"pointer receiver by value", func(t testing.TB) bool {
			return model.HasMethod(t, "Validate", "func(context.Context) error", gentesting.ByValue())
		}, "method " + generated + ".Model.Validate has a pointer receiver, want it on the value"},
		{"implements on the pointer only", func(t testing.TB) bool {
			return model.Implements(t, reflect.TypeFor[encoding.BinaryUnmarshaler](), gentesting.ByValue())
		}, generated + ".Model does not implement encoding.BinaryUnmarshaler: only *Model does"},
		{"does not implement", func(t testing.TB) bool { return model.Implements(t, reflect.TypeFor[io.Reader]()) },
			generated + ".Model does not implement io.Reader"},
		{"not an interface", func(t testing.TB) bool { return model.Implements(t, reflect.TypeFor[string]()) },
			"string is not an interface type"},
		{"not a type", func(t testing.TB) bool { return notType.HasMethod(t, "String", "func() string") },
			generated + ".Sum is not a type with a value"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			rec := &recorder{T: t}
			assert.False(t, tc.check(rec))
			assert.Contains(t, rec.text(), tc.want)
		})
	}
}
