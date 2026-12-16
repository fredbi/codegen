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
	composed := gentesting.NewType(lookup(t, pkg, "ComposedModel"))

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

		assert.True(t, model.HasField(t, "A", "IntegerCollection"))
		assert.True(t, model.HasField(t, "D", "example.com/fixtures/generated/folder.SubModel"))
		assert.True(t, model.HasFieldType(t, "C", reflect.TypeFor[*string]()))
		assert.True(t, composed.HasField(t, "B", "string"), "promoted field")
		assert.True(t, model.HasTag(t, "A", "json", "a,omitempty"))
		assert.True(t, model.HasTagOption(t, "A", "json", "omitempty"))
		assert.True(t, composed.HasTag(t, "B", "json", "b,omitempty"), "tag of a promoted field")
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
		{"not a struct", func(t testing.TB) bool { return status.HasField(t, "X", "int") }, generated + ".Status is not a struct"},
		{"no field", func(t testing.TB) bool { return model.HasField(t, "Z", "int") }, generated + ".Model has no field Z"},
		{"unexported field", func(t testing.TB) bool { return model.HasField(t, "isDefined", "bool") },
			generated + ".Model has no field isDefined"},
		{"field type", func(t testing.TB) bool { return model.HasField(t, "C", "string") },
			"field " + generated + ".Model.C has type *string, want string"},
		{"field reflect type", func(t testing.TB) bool { return model.HasFieldType(t, "C", reflect.TypeFor[string]()) },
			"field " + generated + ".Model.C has type *string, want string"},
		{"no tag key", func(t testing.TB) bool { return model.HasTag(t, "A", "xml", "a") },
			"field " + generated + ".Model.A has no xml tag"},
		{"tag value", func(t testing.TB) bool { return model.HasTag(t, "D", "json", "d,omitempty") },
			"field " + generated + `.Model.D has tag json:"d", want json:"d,omitempty"`},
		{"tag option", func(t testing.TB) bool { return model.HasTagOption(t, "D", "json", "omitempty") },
			"field " + generated + `.Model.D has tag json:"d", want option omitempty`},
		{"the name is not an option", func(t testing.TB) bool { return model.HasTagOption(t, "A", "json", "a") },
			`want option a`},
	} {
		t.Run(tc.name, func(t *testing.T) {
			rec := &recorder{T: t}
			assert.False(t, tc.check(rec))
			assert.Contains(t, rec.text(), tc.want)
		})
	}
}
