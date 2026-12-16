// SPDX-FileCopyrightText: Copyright 2015-2025 go-swagger maintainers
// SPDX-License-Identifier: Apache-2.0

package gentesting

import (
	"reflect"
	"testing"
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

// Type checks the exported methods of a generated type. [Model] embeds it.
//
// Every assertion reports a failure with t.Errorf naming the type, and returns false;
// it returns true when the check holds.
type Type struct {
	entry Entry
}

// NewType returns the checks of the type entry, such as one from [Package.Type].
//
// Every assertion fails when entry is not a type with a value.
func NewType(entry Entry) *Type {
	return &Type{entry: entry}
}

// HasMethod checks that the type has the method name, with this signature.
//
// Write the signature without the receiver, as [Entry.TypeString] writes a type: "func() *Model",
// "func(context.Context) error". Types of the package under test may be written with their bare name.
func (c *Type) HasMethod(t testing.TB, name, signature string, opts ...MethodOption) bool {
	t.Helper()

	got, ok := c.method(t, name, opts)
	if !ok {
		return false
	}

	if !matchesType(signature, got, c.entry.symbol.PkgPath) {
		t.Errorf("gentesting: method %s.%s has type %s, want %s",
			c.entry.symbol, name, typeStringIn(got, c.entry.symbol.PkgPath), signature)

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
			c.entry.symbol, name, typeString(got), typeString(signature))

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
	typ := c.entry.rtype
	if typ.Implements(iface) {
		return true
	}

	if !o.byValue && typ.Kind() != reflect.Interface && reflect.PointerTo(typ).Implements(iface) {
		return true
	}

	if o.byValue && reflect.PointerTo(typ).Implements(iface) {
		t.Errorf("gentesting: %s does not implement %s: only *%s does",
			c.entry.symbol, typeString(iface), c.entry.symbol.Name)

		return false
	}

	t.Errorf("gentesting: %s does not implement %s", c.entry.symbol, typeString(iface))

	return false
}

// method returns the type of the method name without its receiver, or fails t.
func (c *Type) method(t testing.TB, name string, opts []MethodOption) (reflect.Type, bool) {
	t.Helper()

	if !c.isType(t) {
		return nil, false
	}

	o := methodOptionsOf(opts)
	typ := c.entry.rtype

	if m, ok := typ.MethodByName(name); ok {
		return methodSignature(m, typ), true
	}

	if typ.Kind() != reflect.Interface {
		if m, ok := reflect.PointerTo(typ).MethodByName(name); ok {
			if o.byValue {
				t.Errorf("gentesting: method %s.%s has a pointer receiver, want it on the value", c.entry.symbol, name)

				return nil, false
			}

			return methodSignature(m, typ), true
		}
	}

	t.Errorf("gentesting: %s has no method %s", c.entry.symbol, name)

	return nil, false
}

// isType fails t when the entry is not a type with a value.
func (c *Type) isType(t testing.TB) bool {
	t.Helper()

	if c.entry.symbol.Kind != SymbolType || !c.entry.IsValid() {
		t.Errorf("gentesting: %s is not a type with a value", c.entry.symbol)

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

	return typeString(t)
}
