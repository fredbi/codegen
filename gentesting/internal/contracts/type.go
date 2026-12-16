// SPDX-FileCopyrightText: Copyright 2015-2025 go-swagger maintainers
// SPDX-License-Identifier: Apache-2.0

package contracts

import (
	"reflect"
	"slices"
	"strings"
	"testing"

	"github.com/go-openapi/codegen/gentesting/internal/symbols"
	"github.com/go-openapi/codegen/gentesting/internal/typeutil"
)

// MethodOption configures [Type.HasMethod] and [Type.Implements].
type MethodOption func(*methodOptions)

type methodOptions struct {
	byValue bool
}

// ByValue requires the method on the type itself, not only on a pointer to it.
//
// Without it, a method with a value or a pointer receiver passes.
// Use it when the value type must carry the method, such as a String method on an enum type.
func ByValue() MethodOption {
	return func(o *methodOptions) {
		o.byValue = true
	}
}

// Type checks the exported methods of a generated type, and the fields and tags of a struct. [Model] embeds it.
//
// Every assertion reports a failure with t.Errorf naming the type, and returns false;
// it returns true when the check holds.
type Type struct {
	entry symbols.Entry
}

// NewType returns the checks of the type entry, such as one from [symbols.Package.Type].
//
// Every assertion fails when entry is not a type with a value.
func NewType(entry symbols.Entry) *Type {
	return &Type{entry: entry}
}

// HasMethod checks that the type has the method name, with this signature.
//
// Write the signature without the receiver, as [symbols.Entry.TypeString] writes a type: "func() *Model",
// "func(context.Context) error". Types of the package under test may be written with their bare name.
func (c *Type) HasMethod(t testing.TB, name, signature string, opts ...MethodOption) bool {
	t.Helper()

	got, ok := c.method(t, name, opts)
	if !ok {
		return false
	}

	if !typeutil.MatchesType(signature, got, c.entry.Symbol().PkgPath) {
		t.Errorf("gentesting: method %s.%s has type %s, want %s",
			c.entry.Symbol(), name, typeutil.TypeStringIn(got, c.entry.Symbol().PkgPath), signature)

		return false
	}

	return true
}

// HasMethodType checks that the type has the method name, with the func type signature, receiver excluded.
func (c *Type) HasMethodType(t testing.TB, name string, signature reflect.Type, opts ...MethodOption) bool {
	t.Helper()

	got, ok := c.method(t, name, opts)
	if !ok {
		return false
	}

	if got != signature {
		t.Errorf("gentesting: method %s.%s has type %s, want %s",
			c.entry.Symbol(), name, typeutil.TypeString(got), typeutil.TypeString(signature))

		return false
	}

	return true
}

// Implements checks that the type implements the interface type iface, such as
// reflect.TypeFor[encoding.BinaryMarshaler]().
func (c *Type) Implements(t testing.TB, iface reflect.Type, opts ...MethodOption) bool {
	t.Helper()

	if !c.isType(t) {
		return false
	}

	if iface == nil || iface.Kind() != reflect.Interface {
		t.Errorf("gentesting: %s is not an interface type", typeOrNil(iface))

		return false
	}

	o := methodOptionsOf(opts)
	typ := c.entry.Type()
	if typ.Implements(iface) {
		return true
	}

	if !o.byValue && typ.Kind() != reflect.Interface && reflect.PointerTo(typ).Implements(iface) {
		return true
	}

	if o.byValue && reflect.PointerTo(typ).Implements(iface) {
		t.Errorf("gentesting: %s does not implement %s: only *%s does",
			c.entry.Symbol(), typeutil.TypeString(iface), c.entry.Symbol().Name)

		return false
	}

	t.Errorf("gentesting: %s does not implement %s", c.entry.Symbol(), typeutil.TypeString(iface))

	return false
}

// HasField checks that the type is a struct with the exported field name, promoted fields included,
// of type typ written as for [Type.HasMethod].
func (c *Type) HasField(t testing.TB, name, typ string) bool {
	t.Helper()

	f, ok := c.field(t, name)
	if !ok {
		return false
	}

	if !typeutil.MatchesType(typ, f.Type(), c.entry.Symbol().PkgPath) {
		t.Errorf("gentesting: field %s.%s has type %s, want %s",
			c.entry.Symbol(), name, typeutil.TypeStringIn(f.Type(), c.entry.Symbol().PkgPath), typ)

		return false
	}

	return true
}

// HasFieldType checks that the type is a struct with the exported field name, of type typ.
func (c *Type) HasFieldType(t testing.TB, name string, typ reflect.Type) bool {
	t.Helper()

	f, ok := c.field(t, name)
	if !ok {
		return false
	}

	if f.Type() != typ {
		t.Errorf("gentesting: field %s.%s has type %s, want %s", c.entry.Symbol(), name, typeutil.TypeString(f.Type()), typeOrNil(typ))

		return false
	}

	return true
}

// HasTag checks that the struct tag of the field name holds want under key, as a whole:
// HasTag(t, "Tags", "json", "tags,omitempty").
func (c *Type) HasTag(t testing.TB, field, key, want string) bool {
	t.Helper()

	got, ok := c.tag(t, field, key)
	if !ok {
		return false
	}

	if got != want {
		t.Errorf("gentesting: field %s.%s has tag %s:%q, want %s:%q", c.entry.Symbol(), field, key, got, key, want)

		return false
	}

	return true
}

// HasTagOption checks that the struct tag of the field name holds option under key, after the name:
// HasTagOption(t, "Tags", "json", "omitempty") passes on `json:"tags,omitempty"`.
func (c *Type) HasTagOption(t testing.TB, field, key, option string) bool {
	t.Helper()

	got, ok := c.tag(t, field, key)
	if !ok {
		return false
	}

	_, opts, _ := strings.Cut(got, ",")
	if !slices.Contains(strings.Split(opts, ","), option) {
		t.Errorf("gentesting: field %s.%s has tag %s:%q, want option %s", c.entry.Symbol(), field, key, got, option)

		return false
	}

	return true
}

// field returns the exported field name of the struct type, or fails t.
func (c *Type) field(t testing.TB, name string) (symbols.Entry, bool) {
	t.Helper()

	if !c.isType(t) {
		return symbols.Entry{}, false
	}

	if !c.entry.IsStruct() {
		t.Errorf("gentesting: %s is not a struct", c.entry.Symbol())

		return symbols.Entry{}, false
	}

	f, ok := c.entry.Field(name)
	if !ok {
		t.Errorf("gentesting: %s has no field %s", c.entry.Symbol(), name)

		return symbols.Entry{}, false
	}

	return f, true
}

// tag returns the value of key in the struct tag of the field name, or fails t when the field or the key is missing.
func (c *Type) tag(t testing.TB, field, key string) (string, bool) {
	t.Helper()

	f, ok := c.field(t, field)
	if !ok {
		return "", false
	}

	got, ok := f.Tag().Lookup(key)
	if !ok {
		t.Errorf("gentesting: field %s.%s has no %s tag", c.entry.Symbol(), field, key)

		return "", false
	}

	return got, true
}

// method returns the type of the method name without its receiver, or fails t.
func (c *Type) method(t testing.TB, name string, opts []MethodOption) (reflect.Type, bool) {
	t.Helper()

	if !c.isType(t) {
		return nil, false
	}

	o := methodOptionsOf(opts)
	typ := c.entry.Type()

	if m, ok := typ.MethodByName(name); ok {
		return methodSignature(m, typ), true
	}

	if typ.Kind() != reflect.Interface {
		if m, ok := reflect.PointerTo(typ).MethodByName(name); ok {
			if o.byValue {
				t.Errorf("gentesting: method %s.%s has a pointer receiver, want it on the value", c.entry.Symbol(), name)

				return nil, false
			}

			return methodSignature(m, typ), true
		}
	}

	t.Errorf("gentesting: %s has no method %s", c.entry.Symbol(), name)

	return nil, false
}

// isType fails t when the entry is not a type with a value.
func (c *Type) isType(t testing.TB) bool {
	t.Helper()

	if c.entry.Symbol().Kind != symbols.SymbolType || !c.entry.IsValid() {
		t.Errorf("gentesting: %s is not a type with a value", c.entry.Symbol())

		return false
	}

	return true
}

// methodSignature returns the func type of m without its receiver. The method of an interface type has none.
func methodSignature(m reflect.Method, typ reflect.Type) reflect.Type {
	ft := m.Type
	if typ.Kind() == reflect.Interface {
		return ft
	}

	in := make([]reflect.Type, 0, ft.NumIn()-1)
	for i := 1; i < ft.NumIn(); i++ {
		in = append(in, ft.In(i))
	}

	out := make([]reflect.Type, 0, ft.NumOut())
	for i := range ft.NumOut() {
		out = append(out, ft.Out(i))
	}

	return reflect.FuncOf(in, out, ft.IsVariadic())
}

func methodOptionsOf(opts []MethodOption) methodOptions {
	var o methodOptions
	for _, apply := range opts {
		apply(&o)
	}

	return o
}

func typeOrNil(t reflect.Type) string {
	if t == nil {
		return "<nil>"
	}

	return typeutil.TypeString(t)
}
