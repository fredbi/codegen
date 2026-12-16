// SPDX-FileCopyrightText: Copyright 2015-2025 go-swagger maintainers
// SPDX-License-Identifier: Apache-2.0

package gentesting_test

import (
	"context"
	"encoding"
	"errors"
	"go/constant"
	"go/types"
	"reflect"
	"slices"
	"testing"

	"github.com/go-openapi/codegen/gentesting"
	"github.com/go-openapi/testify/v2/assert"
	"github.com/go-openapi/testify/v2/require"
)

const (
	fixtures  = "testdata/fixtures"
	generated = "example.com/fixtures/generated"
	folder    = "example.com/fixtures/generated/folder"
)

func build(t *testing.T, opts ...gentesting.Option) *gentesting.Driver {
	t.Helper()

	d, err := gentesting.Build(t.Context(), fixtures, opts...)
	if errors.Is(err, gentesting.ErrNotSupported) {
		t.Skip(err)
	}
	require.NoError(t, err)

	return d
}

func TestBuild(t *testing.T) {
	d := build(t, gentesting.WithPatterns("./generated/..."))

	t.Run("loads every package but main", func(t *testing.T) {
		paths := make([]string, 0, 2)
		for _, pkg := range d.Packages() {
			paths = append(paths, pkg.Path)
		}
		assert.Equal(t, []string{generated, folder}, paths)
	})

	pkg, ok := d.Package(generated)
	require.True(t, ok)
	sub, ok := d.Package(folder)
	require.True(t, ok)

	t.Run("indexes symbols by kind, sorted by name", func(t *testing.T) {
		assert.Equal(t, "generated", pkg.Name)
		assert.Equal(t,
			[]string{"ArrayOfModels", "BaseType", "Box", "ComposedModel", "Day", "Enum", "Index", "IntegerCollection", "Model", "ModelKind", "Status", "Tagged"},
			names(pkg, gentesting.SymbolType))
		assert.Equal(t, []string{"Map", "MustPositive", "NewModel", "ParseModel", "Sum"}, names(pkg, gentesting.SymbolFunc))
		assert.Equal(t, []string{"AConstant", "EnumOne", "EnumTwo", "Huge", "PetStatusAvailable", "PetStatusCodeOk", "PetStatusSold", "StatusAvailable", "StatusSold"}, names(pkg, gentesting.SymbolConst))
		assert.Equal(t, []string{"Anything", "DayOne", "DayTwo", "EnumComplex", "EnumValues"}, names(pkg, gentesting.SymbolVar))
	})

	t.Run("looks up by kind", func(t *testing.T) {
		_, ok := pkg.Type("NewModel")
		assert.False(t, ok)
		_, ok = pkg.Func("NewModel")
		assert.True(t, ok)
		_, ok = pkg.Lookup("concreteBaseType")
		assert.False(t, ok)
		_, ok = pkg.Lookup("NoSuchThing")
		assert.False(t, ok)
	})

	t.Run("type entry", func(t *testing.T) {
		model, ok := pkg.Type("Model")
		require.True(t, ok)
		require.True(t, model.IsValid())

		assert.True(t, model.IsStruct())
		assert.Equal(t, "Model", model.Type().Name())
		assert.Equal(t, generated, model.Type().PkgPath())

		t.Run("fields", func(t *testing.T) {
			assert.True(t, model.HasField("A"))
			assert.False(t, model.HasField("isDefined"), "unexported")
			assert.False(t, model.HasField("Missing"))

			a, ok := model.Field("A")
			require.True(t, ok)
			assert.Equal(t, gentesting.SymbolField, a.Symbol().Kind)
			assert.Equal(t, "a,omitempty", a.Tag().Get("json"))
			assert.True(t, a.IsSlice())

			elem, ok := a.ElementType()
			require.True(t, ok)
			assert.Equal(t, reflect.Int64, elem.Type().Kind())

			dField, ok := model.Field("D")
			require.True(t, ok)
			assert.Equal(t, folder, dField.Type().PkgPath())
			assert.True(t, dField.HasField("XY"))
		})

		t.Run("methods with value and pointer receivers", func(t *testing.T) {
			assert.True(t, model.HasMethod("IsDefined"))
			assert.True(t, model.HasMethod("Validate"))
			assert.True(t, model.HasMethod("ModelKind"), "promoted from an unexported embedded struct")
			assert.False(t, model.HasMethod("Missing"))
		})

		t.Run("values are of the generated type", func(t *testing.T) {
			ptr := reflect.New(model.Type()).Interface()
			u, ok := ptr.(encoding.BinaryUnmarshaler)
			require.True(t, ok)
			require.NoError(t, u.UnmarshalBinary([]byte(`{"b":"x","a":[1,2]}`)))

			m, ok := ptr.(encoding.BinaryMarshaler)
			require.True(t, ok)
			data, err := m.MarshalBinary()
			require.NoError(t, err)
			assert.JSONEq(t, `{"a":[1,2],"b":"x","d":{"X":0,"Y":{"Z":""},"XY":""}}`, string(data))

			v, ok := ptr.(interface{ Validate(context.Context) error })
			require.True(t, ok)
			require.NoError(t, v.Validate(t.Context()))
			require.NoError(t, u.UnmarshalBinary([]byte(`{}`)))
			require.Error(t, v.Validate(t.Context()))
		})

		t.Run("a new zero value on every lookup, and fields share it", func(t *testing.T) {
			own, _ := pkg.Type("Model")
			again, _ := pkg.Type("Model")
			b, _ := own.Field("B")
			own.Value().FieldByName("B").SetString("changed")
			assert.Equal(t, "changed", b.Value().String())
			assert.Empty(t, again.Value().FieldByName("B").String())
		})
	})

	t.Run("other kinds of types", func(t *testing.T) {
		arr, _ := pkg.Type("ArrayOfModels")
		assert.True(t, arr.IsArray())

		index, _ := pkg.Type("Index")
		assert.True(t, index.IsMap())
		key, ok := index.KeyType()
		require.True(t, ok)
		assert.Equal(t, reflect.String, key.Type().Kind())
		elem, ok := index.ElementType()
		require.True(t, ok)
		assert.True(t, elem.IsPointer())

		iface, _ := pkg.Type("BaseType")
		assert.True(t, iface.IsInterface())
		assert.True(t, iface.HasMethod("ModelKind"))

		composed, _ := pkg.Type("ComposedModel")
		assert.True(t, composed.HasField("XY"), "promoted through an embedded pointer")
		xy, ok := composed.Field("XY")
		require.True(t, ok)
		assert.Empty(t, xy.Value().String(), "zero value behind a nil embedded pointer")

		_, ok = arr.KeyType()
		assert.False(t, ok)
	})

	t.Run("function entry", func(t *testing.T) {
		fn, ok := pkg.Func("NewModel")
		require.True(t, ok)
		assert.True(t, fn.IsFunction())

		out := fn.Value().Call(nil)
		require.Len(t, out, 1)
		model, _ := pkg.Type("Model")
		assert.Equal(t, reflect.PointerTo(model.Type()), out[0].Type())
		assert.Equal(t, "b", out[0].Elem().FieldByName("B").String())
	})

	t.Run("variable entry reads the live variable", func(t *testing.T) {
		values, ok := sub.Var("SubEnumValues")
		require.True(t, ok)
		assert.Equal(t, 2, values.Value().Len(), "set by init in the plugin")
		assert.True(t, values.Value().CanSet())
	})

	t.Run("constant entries", func(t *testing.T) {
		two, ok := pkg.Const("EnumTwo")
		require.True(t, ok)
		assert.Equal(t, "Enum", two.Type().Name())
		assert.Equal(t, uint64(2), two.Value().Uint())

		str, ok := pkg.Const("AConstant")
		require.True(t, ok)
		assert.Equal(t, "Constant", str.Interface())
	})

	t.Run("symbols without a value", func(t *testing.T) {
		huge, ok := pkg.Const("Huge")
		require.True(t, ok)
		assert.False(t, huge.IsValid())
		assert.Nil(t, huge.Interface())
		c, ok := huge.Symbol().Object.(*types.Const)
		require.True(t, ok)
		assert.Equal(t, "1180591620717411303424", c.Val().ExactString())
		assert.Equal(t, constant.Int, c.Val().Kind())

		box, ok := pkg.Type("Box")
		require.True(t, ok)
		assert.False(t, box.IsValid())
		assert.False(t, box.IsStruct())
		assert.False(t, box.HasMethod("Any"))

		mapFn, ok := pkg.Func("Map")
		require.True(t, ok)
		assert.False(t, mapFn.IsValid())
	})
}

func TestBuildTwice(t *testing.T) {
	// The second plugin holds the same packages with the same content: it loads.
	first := build(t, gentesting.WithPatterns("./generated/folder"))
	second := build(t, gentesting.WithPatterns("./generated/folder"))

	a, _ := first.Packages()[0].Type("SubModel")
	b, _ := second.Packages()[0].Type("SubModel")
	assert.Equal(t, a.Type(), b.Type())
}

func TestBuildErrors(t *testing.T) {
	t.Run("type errors", func(t *testing.T) {
		_, err := gentesting.Build(t.Context(), fixtures, gentesting.WithPatterns("./broken"))
		if errors.Is(err, gentesting.ErrNotSupported) {
			t.Skip(err)
		}
		require.ErrorIs(t, err, gentesting.ErrGenTesting)
		assert.ErrorContains(t, err, "broken.go")
	})

	t.Run("no package", func(t *testing.T) {
		_, err := gentesting.Build(t.Context(), fixtures, gentesting.WithPatterns("./generated/cmd"))
		if errors.Is(err, gentesting.ErrNotSupported) {
			t.Skip(err)
		}
		require.ErrorIs(t, err, gentesting.ErrGenTesting)
		assert.ErrorContains(t, err, "no package")
	})

	t.Run("build output in the error", func(t *testing.T) {
		_, err := gentesting.Build(t.Context(), fixtures,
			gentesting.WithPatterns("./generated/folder"),
			gentesting.WithBuildFlags("-no-such-flag"),
		)
		if errors.Is(err, gentesting.ErrNotSupported) {
			t.Skip(err)
		}
		require.ErrorIs(t, err, gentesting.ErrGenTesting)
		assert.ErrorContains(t, err, "-no-such-flag")
		assert.ErrorContains(t, err, "flag provided but not defined")
	})

	t.Run("cancelled context", func(t *testing.T) {
		ctx, cancel := context.WithCancel(t.Context())
		cancel()
		_, err := gentesting.Build(ctx, fixtures, gentesting.WithPatterns("./generated/folder"))
		if errors.Is(err, gentesting.ErrNotSupported) {
			t.Skip(err)
		}
		require.ErrorIs(t, err, gentesting.ErrGenTesting)
	})
}

func names(pkg *gentesting.Package, kind gentesting.SymbolKind) []string {
	var out []string
	for s := range pkg.Symbols(kind) {
		out = append(out, s.Name)
	}

	return slices.Clip(out)
}
