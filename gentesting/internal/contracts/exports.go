// SPDX-FileCopyrightText: Copyright 2015-2025 go-swagger maintainers
// SPDX-License-Identifier: Apache-2.0

package contracts

import (
	"fmt"
	"reflect"
	"regexp"
	"slices"
	"sort"
	"testing"

	"github.com/go-openapi/codegen/gentesting/internal/symbols"
	"github.com/go-openapi/codegen/gentesting/internal/typeutil"
)

// Exports checks the exported symbols of a generated package: which types, constants, variables and functions
// it declares, their types and their values.
//
// Every assertion reports a failure with t.Errorf naming the symbol, and returns false;
// it returns true when the check holds.
//
// Write a type as [symbols.Entry.TypeString] writes it, with full package paths, or with the types of the package under
// test written bare: "Status", "[]*Model", "func() *Model", "github.com/go-openapi/strfmt.Date".
// Each method that takes a type as a string has a twin that takes a [reflect.Type].
//
// An untyped constant has its default type: string, int, float64, rune or complex128.
type Exports struct {
	pkg *symbols.Package
}

// NewExports returns the checks of the exported symbols of pkg.
func NewExports(pkg *symbols.Package) *Exports {
	return &Exports{pkg: pkg}
}

// HasType checks that the package declares the type name.
func (x *Exports) HasType(t testing.TB, name string) bool {
	t.Helper()

	_, ok := x.symbol(t, name, symbols.SymbolType)

	return ok
}

// HasConst checks that the package declares the constant name, of type typ.
func (x *Exports) HasConst(t testing.TB, name, typ string) bool {
	t.Helper()

	return x.hasNamed(t, name, symbols.SymbolConst, typ)
}

// HasConstType checks that the package declares the constant name, of type typ.
func (x *Exports) HasConstType(t testing.TB, name string, typ reflect.Type) bool {
	t.Helper()

	return x.hasTyped(t, name, symbols.SymbolConst, typ)
}

// HasVar checks that the package declares the variable name, of type typ.
func (x *Exports) HasVar(t testing.TB, name, typ string) bool {
	t.Helper()

	return x.hasNamed(t, name, symbols.SymbolVar, typ)
}

// HasVarType checks that the package declares the variable name, of type typ.
func (x *Exports) HasVarType(t testing.TB, name string, typ reflect.Type) bool {
	t.Helper()

	return x.hasTyped(t, name, symbols.SymbolVar, typ)
}

// HasFunc checks that the package declares the function name, with this signature, such as "func() *Model".
func (x *Exports) HasFunc(t testing.TB, name, signature string) bool {
	t.Helper()

	return x.hasNamed(t, name, symbols.SymbolFunc, signature)
}

// HasFuncType checks that the package declares the function name, of the func type signature.
func (x *Exports) HasFuncType(t testing.TB, name string, signature reflect.Type) bool {
	t.Helper()

	return x.hasTyped(t, name, symbols.SymbolFunc, signature)
}

// ConstEquals checks that the constant name holds want.
//
// want is converted to the type of the constant, then compared. A number converts only without loss:
// 4 fits an int and a uint, -4 does not fit a uint. A number never converts to a string, and a string
// is never parsed. Values compare with an Equal(T) bool method when the type has one.
//
// A want that does not fit the type fails with "cannot use", apart from a value that differs.
func (x *Exports) ConstEquals(t testing.TB, name string, want any) bool {
	t.Helper()

	return x.equals(t, name, symbols.SymbolConst, want)
}

// VarEquals checks that the variable name holds want, converted as for [Exports.ConstEquals].
//
// Slices, maps and other types that are not comparable compare with [reflect.DeepEqual].
func (x *Exports) VarEquals(t testing.TB, name string, want any) bool {
	t.Helper()

	return x.equals(t, name, symbols.SymbolVar, want)
}

// ConstEnum checks the values of an enum declared as constants.
//
// The enum is the set of exported constants whose name matches the regular expression pattern and whose type is typ.
// pattern is used as written, with no implicit anchors: `^PetStatus[A-Z]` and `PetStatus` match different sets.
//
// values maps each constant name to its value, converted as for [Exports.ConstEquals]. It lists the whole enum:
// a constant of the enum missing from values fails, and so does a key that does not match pattern.
//
// typ must be comparable and not an interface type. For other enums, use [symbols.Package.Const] and [symbols.As].
func (x *Exports) ConstEnum(t testing.TB, pattern, typ string, values map[string]any) bool {
	t.Helper()

	return x.enum(t, pattern, typ, symbols.SymbolConst, values)
}

// VarEnum checks the values of an enum declared as variables, under the rules of [Exports.ConstEnum].
func (x *Exports) VarEnum(t testing.TB, pattern, typ string, values map[string]any) bool {
	t.Helper()

	return x.enum(t, pattern, typ, symbols.SymbolVar, values)
}

func (x *Exports) local() string { return x.pkg.Path }

// symbol returns the symbol name of this kind, or fails t when it is missing, of another kind, or has no value.
func (x *Exports) symbol(t testing.TB, name string, kind symbols.SymbolKind) (symbols.Entry, bool) {
	t.Helper()

	e, ok := x.pkg.Lookup(name)
	switch {
	case !ok:
		t.Errorf("gentesting: %s has no %s %s", x.pkg.Path, kind, name)

		return symbols.Entry{}, false
	case e.Symbol().Kind != kind:
		t.Errorf("gentesting: %s is a %s, want a %s", e.Symbol(), e.Symbol().Kind, kind)

		return symbols.Entry{}, false
	case kind != symbols.SymbolType && !e.IsValid():
		t.Errorf("gentesting: %s %s cannot be loaded from the plugin", kind, e.Symbol())

		return symbols.Entry{}, false
	}

	return e, true
}

func (x *Exports) hasNamed(t testing.TB, name string, kind symbols.SymbolKind, typ string) bool {
	t.Helper()

	e, ok := x.symbol(t, name, kind)
	if !ok {
		return false
	}

	if !typeutil.MatchesType(typ, e.Type(), x.local()) {
		t.Errorf("gentesting: %s %s has type %s, want %s", kind, e.Symbol(), typeutil.TypeStringIn(e.Type(), x.local()), typ)

		return false
	}

	return true
}

func (x *Exports) hasTyped(t testing.TB, name string, kind symbols.SymbolKind, typ reflect.Type) bool {
	t.Helper()

	e, ok := x.symbol(t, name, kind)
	if !ok {
		return false
	}

	if e.Type() != typ {
		t.Errorf("gentesting: %s %s has type %s, want %s", kind, e.Symbol(), typeutil.TypeString(e.Type()), typeOrNil(typ))

		return false
	}

	return true
}

func (x *Exports) equals(t testing.TB, name string, kind symbols.SymbolKind, want any) bool {
	t.Helper()

	e, ok := x.symbol(t, name, kind)
	if !ok {
		return false
	}

	return x.holds(t, e, want)
}

// holds checks that the entry holds want, converted to its type.
func (x *Exports) holds(t testing.TB, e symbols.Entry, want any) bool {
	t.Helper()

	w, err := typeutil.ConvertWant(want, e.Type(), x.local())
	if err != nil {
		t.Errorf("gentesting: %s %s: %v", e.Symbol().Kind, e.Symbol(), err)

		return false
	}

	if !typeutil.EqualValues(e.Value(), w) {
		t.Errorf("gentesting: %s = %s, want %s", e.Symbol(), typeutil.FormatValue(e.Value()), typeutil.FormatValue(w))

		return false
	}

	return true
}

func (x *Exports) enum(t testing.TB, pattern, typ string, kind symbols.SymbolKind, values map[string]any) bool {
	t.Helper()

	re, err := regexp.Compile(pattern)
	if err != nil {
		t.Errorf("gentesting: enum %s: %v", pattern, err)

		return false
	}

	name := fmt.Sprintf("%s %s", pattern, typ) // names the enum in failures

	// the exported symbols of this kind, name and type, sorted by name
	var declared []symbols.Entry
	for s := range x.pkg.Symbols(kind) {
		if !re.MatchString(s.Name) {
			continue
		}

		e, _ := x.pkg.Lookup(s.Name)
		if e.IsValid() && typeutil.MatchesType(typ, e.Type(), x.local()) {
			declared = append(declared, e)
		}
	}

	if len(declared) == 0 && len(values) == 0 {
		t.Errorf("gentesting: enum %s: %s has no matching %s", name, x.pkg.Path, kind)

		return false
	}

	ok := true
	for _, e := range declared {
		if e.Type().Kind() == reflect.Interface || !e.Type().Comparable() {
			t.Errorf("gentesting: enum %s: %s is an interface or not comparable; check it with Package.Const or Package.Var",
				name, typeutil.TypeStringIn(e.Type(), x.local()))

			return false
		}

		if _, listed := values[e.Symbol().Name]; !listed {
			t.Errorf("gentesting: enum %s: unexpected %s %s = %s", name, kind, e.Symbol().Name, typeutil.FormatValue(e.Value()))
			ok = false
		}
	}

	keys := make([]string, 0, len(values))
	for key := range values {
		keys = append(keys, key)
	}
	sort.Strings(keys)

	for _, key := range keys {
		if !re.MatchString(key) {
			t.Errorf("gentesting: enum %s: %s does not match the pattern", name, key)
			ok = false

			continue
		}

		i := slices.IndexFunc(declared, func(e symbols.Entry) bool { return e.Symbol().Name == key })
		if i < 0 {
			ok = x.missing(t, name, kind, key) && ok

			continue
		}

		ok = x.holds(t, declared[i], values[key]) && ok
	}

	return ok
}

// missing fails t for the enum value name, absent from the declared values: it may not exist, be of another kind,
// or have another type.
func (x *Exports) missing(t testing.TB, enum string, kind symbols.SymbolKind, name string) bool {
	t.Helper()

	e, ok := x.pkg.Lookup(name)
	switch {
	case !ok:
		t.Errorf("gentesting: enum %s: %s has no %s %s", enum, x.pkg.Path, kind, name)
	case e.Symbol().Kind != kind:
		t.Errorf("gentesting: enum %s: %s is a %s, want a %s", enum, e.Symbol(), e.Symbol().Kind, kind)
	case !e.IsValid():
		t.Errorf("gentesting: enum %s: %s %s cannot be loaded from the plugin", enum, kind, e.Symbol())
	default:
		t.Errorf("gentesting: enum %s: %s %s has type %s", enum, kind, e.Symbol(), typeutil.TypeStringIn(e.Type(), x.local()))
	}

	return false
}
