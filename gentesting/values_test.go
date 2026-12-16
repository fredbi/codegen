// SPDX-FileCopyrightText: Copyright 2015-2025 go-swagger maintainers
// SPDX-License-Identifier: Apache-2.0

package gentesting_test

import (
	"encoding"
	"go/types"
	"testing"

	"github.com/go-openapi/codegen/gentesting"
	"github.com/go-openapi/testify/v2/assert"
	"github.com/go-openapi/testify/v2/require"
)

func generatedPackage(t *testing.T) *gentesting.Package {
	t.Helper()

	d := build(t, gentesting.WithPatterns("./generated/..."))
	pkg, ok := d.Package(generated)
	require.True(t, ok)

	return pkg
}

func lookup(t *testing.T, pkg *gentesting.Package, name string) gentesting.Entry {
	t.Helper()

	e, ok := pkg.Lookup(name)
	require.Truef(t, ok, "no symbol %s", name)

	return e
}

func TestTypeStringMatchesGoTypes(t *testing.T) {
	d := build(t, gentesting.WithPatterns("./generated/..."))

	for _, pkg := range d.Packages() {
		for s := range pkg.Symbols(gentesting.SymbolFunc, gentesting.SymbolVar, gentesting.SymbolType) {
			e, _ := pkg.Lookup(s.Name)
			if !e.IsValid() {
				continue
			}

			t.Run(s.String(), func(t *testing.T) {
				assert.Equal(t, goTypeString(s.Object.Type()), e.TypeString())

				named, ok := s.Object.Type().(*types.Named)
				if !ok {
					return
				}

				if st, ok := named.Underlying().(*types.Struct); ok {
					for i := range st.NumFields() {
						f := st.Field(i)
						if !f.Exported() {
							continue
						}
						fe, ok := e.Field(f.Name())
						require.True(t, ok)
						assert.Equalf(t, goTypeString(f.Type()), fe.TypeString(), "field %s", f.Name())
					}
				}

				for i := range named.NumMethods() {
					m := named.Method(i)
					if !m.Exported() {
						continue
					}
					me, ok := e.Method(m.Name())
					require.Truef(t, ok, "method %s", m.Name())
					assert.Equalf(t, goTypeString(m.Signature()), me.TypeString(), "method %s", m.Name())
				}
			})
		}
	}
}

// goTypeString writes t as go/types does, without parameter names and receiver, in the form of TypeString.
func goTypeString(t types.Type) string {
	if sig, ok := t.(*types.Signature); ok {
		t = types.NewSignatureType(nil, nil, nil, unnamed(sig.Params()), unnamed(sig.Results()), sig.Variadic())
	}

	return gentesting.NormalizeTypeName(types.TypeString(t, nil))
}

func unnamed(tuple *types.Tuple) *types.Tuple {
	vars := make([]*types.Var, tuple.Len())
	for i := range tuple.Len() {
		vars[i] = types.NewParam(0, nil, "", tuple.At(i).Type())
	}

	return types.NewTuple(vars...)
}

func TestShape(t *testing.T) {
	pkg := generatedPackage(t)
	model := lookup(t, pkg, "Model")

	assert.Equal(t, []string{"A", "B", "C", "D"}, model.Fields())
	assert.Equal(t, []string{"IsDefined", "MarshalBinary", "ModelKind", "Rename", "UnmarshalBinary", "Validate"}, model.Methods())
	assert.Equal(t, generated+".Model", model.TypeString())

	c, _ := model.Field("C")
	assert.True(t, c.IsOfType("*string"))

	tagged := lookup(t, pkg, "Tagged")
	fn, _ := tagged.Field("Fn")
	assert.True(t, fn.IsOfType("func(string, ...int) (bool, error)"))
	anyField, _ := tagged.Field("Any")
	assert.True(t, anyField.IsOfType("interface{}"))
	assert.True(t, anyField.IsOfType("any"))
	arr, _ := tagged.Field("Arr")
	assert.True(t, arr.IsOfType("[2]*"+folder+".SubModel"))

	parse := lookup(t, pkg, "ParseModel")
	assert.True(t, parse.IsOfType("func([]byte) (*"+generated+".Model, error)"))
	assert.False(t, parse.IsOfType("func([]byte) error"))

	iface := lookup(t, pkg, "BaseType")
	assert.Equal(t, []string{"ModelKind"}, iface.Methods())

	var none gentesting.Entry
	assert.Empty(t, none.TypeString())
	assert.False(t, none.IsOfType(""))
	assert.Nil(t, none.Fields())
	assert.Nil(t, none.Methods())
}

func TestCall(t *testing.T) {
	pkg := generatedPackage(t)

	t.Run("variadic", func(t *testing.T) {
		sum := lookup(t, pkg, "Sum")
		out, err := sum.Call(int64(1), int64(2), int64(3))
		require.NoError(t, err)
		require.Len(t, out, 1)
		assert.Equal(t, int64(6), out[0].Value().Int())
		assert.Equal(t, gentesting.SymbolValue, out[0].Symbol().Kind)

		out, err = sum.Call(int64(1))
		require.NoError(t, err)
		assert.Equal(t, int64(1), out[0].Value().Int())

		_, err = sum.Call()
		require.ErrorIs(t, err, gentesting.ErrGenTesting)
		assert.ErrorContains(t, err, "at least 1 arguments, got 0")

		_, err = sum.Call(1)
		assert.ErrorContains(t, err, "argument 0: int is not assignable to int64")
	})

	t.Run("results and nil arguments", func(t *testing.T) {
		parse := lookup(t, pkg, "ParseModel")
		out, err := parse.Call([]byte(`{"b":"x"}`))
		require.NoError(t, err)
		require.Len(t, out, 2)
		assert.True(t, out[0].IsPointer())
		assert.True(t, out[1].Value().IsNil(), "no error")

		model, ok := out[0].ElementType()
		require.True(t, ok)
		assert.Equal(t, generated+".Model", model.TypeString())

		out, err = parse.Call(nil)
		require.NoError(t, err)
		callErr, ok := gentesting.As[error](out[1])
		require.True(t, ok)
		require.Error(t, callErr)

		_, err = parse.Call()
		assert.ErrorContains(t, err, "takes 1 arguments, got 0")
	})

	t.Run("panic becomes an error", func(t *testing.T) {
		must := lookup(t, pkg, "MustPositive")
		_, err := must.Call(-1)
		require.ErrorIs(t, err, gentesting.ErrGenTesting)
		assert.ErrorContains(t, err, "panicked: negative value")
		assert.ErrorContains(t, err, "goroutine", "the stack")
	})

	t.Run("not a function", func(t *testing.T) {
		_, err := lookup(t, pkg, "Model").Call()
		assert.ErrorContains(t, err, "is not a function value")
	})

	t.Run("arguments as entries and reflect values", func(t *testing.T) {
		sum := lookup(t, pkg, "Sum")
		first, err := sum.Call(int64(2))
		require.NoError(t, err)
		out, err := sum.Call(first[0], first[0].Value())
		require.NoError(t, err)
		assert.Equal(t, int64(4), out[0].Value().Int())
	})
}

func TestMethod(t *testing.T) {
	pkg := generatedPackage(t)
	model := lookup(t, pkg, "Model")

	rename, ok := model.Method("Rename")
	require.True(t, ok)
	assert.Equal(t, gentesting.SymbolMethod, rename.Symbol().Kind)
	assert.True(t, rename.IsOfType("func(string) string"))

	out, err := rename.Call("new")
	require.NoError(t, err)
	assert.Empty(t, out[0].Value().String())
	b, _ := model.Field("B")
	assert.Equal(t, "new", b.Value().String(), "a pointer receiver works on the entry's value")

	t.Run("on a pointer result", func(t *testing.T) {
		out, err := lookup(t, pkg, "NewModel").Call()
		require.NoError(t, err)
		rename, ok := out[0].Method("Rename")
		require.True(t, ok)
		prev, err := rename.Call("again")
		require.NoError(t, err)
		assert.Equal(t, "b", prev[0].Value().String())
	})

	t.Run("on a copy", func(t *testing.T) {
		two := lookup(t, pkg, "EnumTwo")
		_, ok := two.Method("String")
		assert.False(t, ok)

		out, err := lookup(t, pkg, "ParseModel").Call([]byte(`{"b":"x"}`))
		require.NoError(t, err)
		value, ok := out[0].ElementType()
		require.True(t, ok)
		_, ok = value.Method("IsDefined")
		assert.True(t, ok)
	})

	_, ok = model.Method("Missing")
	assert.False(t, ok)

	var none gentesting.Entry
	_, ok = none.Method("X")
	assert.False(t, ok)

	iface := lookup(t, pkg, "BaseType")
	_, ok = iface.Method("ModelKind")
	assert.False(t, ok, "nil interface")
}

func TestSetAndJSON(t *testing.T) {
	pkg := generatedPackage(t)
	model := lookup(t, pkg, "Model")

	b, _ := model.Field("B")
	require.NoError(t, b.Set("set"))
	require.ErrorContains(t, b.Set(1), "int is not assignable to string")
	require.NoError(t, b.Set(nil))
	assert.Empty(t, b.Value().String())

	two := lookup(t, pkg, "EnumTwo")
	require.ErrorContains(t, two.Set(nil), "cannot be set")

	require.NoError(t, model.DecodeJSON([]byte(`{"a":[1,2],"b":"x"}`)))
	data, err := model.EncodeJSON()
	require.NoError(t, err)
	assert.JSONEq(t, `{"a":[1,2],"b":"x","d":{"X":0,"Y":{"Z":""},"XY":""}}`, string(data))

	require.ErrorIs(t, model.DecodeJSON([]byte(`{"a":"not an array"}`)), gentesting.ErrGenTesting)
	require.ErrorContains(t, two.DecodeJSON([]byte(`2`)), "cannot be decoded into")

	data, err = two.EncodeJSON()
	require.NoError(t, err)
	assert.Equal(t, "2", string(data))

	var none gentesting.Entry
	_, err = none.EncodeJSON()
	require.ErrorContains(t, err, "no value to encode")

	fn := lookup(t, pkg, "Sum")
	_, err = fn.EncodeJSON()
	require.ErrorContains(t, err, "encoding")
}

func TestAs(t *testing.T) {
	pkg := generatedPackage(t)
	model := lookup(t, pkg, "Model")

	m, ok := gentesting.As[encoding.BinaryMarshaler](model)
	require.True(t, ok, "value receiver")
	_, err := m.MarshalBinary()
	require.NoError(t, err)

	u, ok := gentesting.As[encoding.BinaryUnmarshaler](model)
	require.True(t, ok, "pointer receiver, through the address")
	require.NoError(t, u.UnmarshalBinary([]byte(`{"b":"shared"}`)))
	b, _ := model.Field("B")
	assert.Equal(t, "shared", b.Value().String(), "the result shares the entry's value")

	s, ok := gentesting.As[string](b)
	require.True(t, ok)
	assert.Equal(t, "shared", s)

	_, ok = gentesting.As[int](b)
	assert.False(t, ok)

	_, ok = gentesting.As[any](gentesting.Entry{})
	assert.False(t, ok)
}

func TestSetField(t *testing.T) {
	pkg := generatedPackage(t)

	results, err := lookup(t, pkg, "NewModel").Call()
	require.NoError(t, err)
	ptr := results[0] // *Model

	model, ok := ptr.Elem()
	require.True(t, ok)

	t.Run("converts the value to the field", func(t *testing.T) {
		require.NoError(t, ptr.SetField("B", "bee"), "set through the pointer, read through Elem")
		require.NoError(t, ptr.SetField("C", "sea"), "a *string field from a string")
		require.NoError(t, ptr.SetField("A", []int64{1, 2}), "a named slice type from its underlying type")

		b, _ := model.Field("B")
		assert.Equal(t, "bee", b.Interface())
		c, _ := model.Field("C")
		assert.Equal(t, "sea", *(c.Interface().(*string)))
	})

	t.Run("decodes JSON into a field", func(t *testing.T) {
		require.NoError(t, model.SetFieldJSON("D", `{"X":3,"Y":{"Z":"z"}}`))
		d, _ := model.Field("D")
		got, err := d.EncodeJSON()
		require.NoError(t, err)
		assert.JSONEq(t, `{"X":3,"Y":{"Z":"z"},"XY":""}`, string(got))
	})

	t.Run("errors", func(t *testing.T) {
		require.ErrorIs(t, model.SetField("Nope", 1), gentesting.ErrGenTesting)
		require.ErrorContains(t, model.SetField("Nope", 1), "has no field Nope")
		require.ErrorContains(t, model.SetField("isDefined", true), "has no field isDefined")
		require.ErrorContains(t, model.SetField("B", 1), "cannot use int 1 as string")
		require.ErrorContains(t, model.SetFieldJSON("D", `[`), "decoding")

		var nilPtr gentesting.Entry
		_, ok := nilPtr.Elem()
		assert.False(t, ok)
		require.ErrorContains(t, nilPtr.SetField("B", "x"), "has no value")

		constant := lookup(t, pkg, "AConstant")
		same, ok := constant.Elem()
		require.True(t, ok, "a value that is not a pointer is its own Elem")
		assert.Equal(t, constant.Interface(), same.Interface())
	})
}
