// SPDX-FileCopyrightText: Copyright 2015-2025 go-swagger maintainers
// SPDX-License-Identifier: Apache-2.0

package symbols

import (
	"encoding/json"
	"fmt"
	"reflect"
	"runtime/debug"

	"github.com/go-openapi/codegen/gentesting/internal/errs"
	"github.com/go-openapi/codegen/gentesting/internal/typeutil"
)

// New returns an entry holding a new zero value of the entry's type, or an empty entry when it has no type.
//
// The value is addressable: [Entry.Set], [Entry.DecodeJSON] and pointer-receiver methods work on it.
func (e Entry) New() Entry {
	if e.rtype == nil {
		return Entry{}
	}

	n := e
	n.rvalue = reflect.New(e.rtype).Elem()

	return n
}

// TypeString returns the type of the entry as go/types writes it, with full package paths,
// such as "*github.com/go-openapi/strfmt.DateTime". It returns "" when the entry has no type.
//
// byte is written uint8, rune int32, and an empty interface any.
func (e Entry) TypeString() string {
	if e.rtype == nil {
		return ""
	}

	return typeutil.TypeString(e.rtype)
}

// IsOfType reports whether the type of the entry is the type named by name.
//
// Write name as go/types writes a type, with full package paths:
// "string", "[]int64", "*github.com/go-openapi/strfmt.DateTime", "func(context.Context) error".
// byte, rune, interface{} and any are accepted.
func (e Entry) IsOfType(name string) bool {
	return e.rtype != nil && typeutil.TypeString(e.rtype) == typeutil.NormalizeTypeName(name)
}

// Fields returns the names of the exported fields of a struct entry, promoted fields included, in declaration order.
func (e Entry) Fields() []string {
	if !e.IsStruct() {
		return nil
	}

	var names []string
	for _, f := range reflect.VisibleFields(e.rtype) {
		if f.IsExported() {
			names = append(names, f.Name)
		}
	}

	return names
}

// Methods returns the names of the exported methods of the entry's type, sorted.
// They include the methods with a pointer receiver.
func (e Entry) Methods() []string {
	if e.rtype == nil {
		return nil
	}

	t := e.rtype
	if t.Kind() != reflect.Interface && t.Kind() != reflect.Pointer {
		t = reflect.PointerTo(t)
	}

	names := make([]string, 0, t.NumMethod())
	for i := range t.NumMethod() {
		names = append(names, t.Method(i).Name)
	}

	return names
}

// Method returns the method with this name, bound to the value of the entry, as an entry to [Entry.Call].
//
// A method with a pointer receiver works on the entry's value when it is addressable, as for a type, a variable
// or a field. Otherwise it works on a copy.
// It returns false when the entry has no value, holds a nil interface, or has no such method.
func (e Entry) Method(name string) (Entry, bool) {
	recv := e.rvalue
	if !recv.IsValid() || (recv.Kind() == reflect.Interface && recv.IsNil()) {
		return Entry{}, false
	}

	switch {
	case recv.Kind() == reflect.Pointer || recv.Kind() == reflect.Interface:
	case recv.CanAddr():
		recv = recv.Addr()
	default:
		cp := reflect.New(recv.Type())
		cp.Elem().Set(recv)
		recv = cp
	}

	m := recv.MethodByName(name)
	if !m.IsValid() {
		return Entry{}, false
	}

	return Entry{
		symbol: Symbol{Kind: SymbolMethod, PkgPath: e.rtype.PkgPath(), Name: name},
		rtype:  m.Type(),
		rvalue: m,
	}, true
}

// Call calls a function or method entry and returns its results as entries.
//
// Each argument is assigned to its parameter as is, with no conversion. An argument may also be
// a [reflect.Value] or an [Entry], whose value is passed, or nil, which passes the zero value of the parameter.
//
// Call returns an error matching [errs.ErrGenTesting] when the entry is not a function, when the arguments do not match
// the parameters, or when the function panics. The error for a panic holds the panic value and the stack.
func (e Entry) Call(args ...any) (results []Entry, err error) {
	if !e.IsFunction() || !e.rvalue.IsValid() || e.rvalue.IsNil() {
		return nil, fmt.Errorf("%w: %s is not a function value", errs.ErrGenTesting, e.symbol)
	}

	in, err := callArgs(e.rtype, args)
	if err != nil {
		return nil, fmt.Errorf("%w: calling %s: %w", errs.ErrGenTesting, e.symbol, err)
	}

	defer func() {
		if r := recover(); r != nil {
			results = nil
			err = fmt.Errorf("%w: %s panicked: %v\n%s", errs.ErrGenTesting, e.symbol, r, debug.Stack())
		}
	}()

	out := e.rvalue.Call(in)
	results = make([]Entry, len(out))
	for i, v := range out {
		results[i] = valueEntry(v)
	}

	return results, nil
}

// Set assigns v to the value of the entry, under the rules of [Entry.Call] for an argument.
//
// It returns an error matching [errs.ErrGenTesting] when the value cannot be set: a constant, a function,
// or a type entry whose value was not obtained by lookup.
func (e Entry) Set(v any) error {
	if !e.rvalue.IsValid() || !e.rvalue.CanSet() {
		return fmt.Errorf("%w: %s cannot be set", errs.ErrGenTesting, e.symbol)
	}

	value, err := argValue(v, e.rtype)
	if err != nil {
		return fmt.Errorf("%w: setting %s: %w", errs.ErrGenTesting, e.symbol, err)
	}
	e.rvalue.Set(value)

	return nil
}

// Elem returns the value a pointer entry points to, as an addressable entry: writing to one changes the other.
// It returns the entry itself when it is not a pointer, and false when the pointer is nil or the entry has no value.
func (e Entry) Elem() (Entry, bool) {
	if !e.rvalue.IsValid() {
		return Entry{}, false
	}

	if e.rvalue.Kind() != reflect.Pointer {
		return e, true
	}

	if e.rvalue.IsNil() {
		return Entry{}, false
	}

	elem := e.rvalue.Elem()

	return Entry{symbol: e.symbol, rtype: elem.Type(), rvalue: elem}, true
}

// SetField assigns v to the exported field name of a struct entry, or of the struct a pointer entry points to.
//
// v is converted to the type of the field as for [typeutil.AssignWant]: 5 sets an int64 field, true sets a *bool.
// It returns an error matching [errs.ErrGenTesting] when there is no such field, when the struct cannot be set,
// when a nil embedded pointer is on the way, or when v does not fit the field.
func (e Entry) SetField(name string, v any) error {
	field, err := e.settableField(name)
	if err != nil {
		return err
	}

	value, err := typeutil.AssignWant(v, field.Type(), e.symbol.PkgPath)
	if err != nil {
		return fmt.Errorf("%w: setting %s.%s: %w", errs.ErrGenTesting, e.symbol, name, err)
	}
	field.Set(value)

	return nil
}

// SetFieldJSON decodes the JSON document doc into the exported field name of a struct entry, or of the struct
// a pointer entry points to. A nil pointer field gets a new value. The generated UnmarshalJSON method runs.
func (e Entry) SetFieldJSON(name, doc string) error {
	field, err := e.settableField(name)
	if err != nil {
		return err
	}

	if err := json.Unmarshal([]byte(doc), field.Addr().Interface()); err != nil {
		return fmt.Errorf("%w: decoding %s.%s: %w", errs.ErrGenTesting, e.symbol, name, err)
	}

	return nil
}

func (e Entry) settableField(name string) (reflect.Value, error) {
	target, ok := e.Elem()
	if !ok {
		return reflect.Value{}, fmt.Errorf("%w: %s has no value", errs.ErrGenTesting, e.symbol)
	}

	sf, ok := target.structField(name)
	if !ok {
		return reflect.Value{}, fmt.Errorf("%w: %s has no field %s", errs.ErrGenTesting, e.symbol, name)
	}

	field, err := target.rvalue.FieldByIndexErr(sf.Index)
	if err != nil || !field.CanSet() {
		return reflect.Value{}, fmt.Errorf("%w: %s.%s cannot be set", errs.ErrGenTesting, e.symbol, name)
	}

	return field, nil
}

// DecodeJSON decodes data into the value of the entry, with [encoding/json.Unmarshal].
//
// The generated UnmarshalJSON method runs, if the type has one.
// The entry must hold an addressable value: a type, a variable or a field.
func (e Entry) DecodeJSON(data []byte) error {
	if !e.rvalue.IsValid() || !e.rvalue.CanAddr() {
		return fmt.Errorf("%w: %s cannot be decoded into", errs.ErrGenTesting, e.symbol)
	}

	if err := json.Unmarshal(data, e.rvalue.Addr().Interface()); err != nil {
		return fmt.Errorf("%w: decoding %s: %w", errs.ErrGenTesting, e.symbol, err)
	}

	return nil
}

// EncodeJSON encodes the value of the entry with [encoding/json.Marshal].
//
// The generated MarshalJSON method runs, if the type has one, whether its receiver is a value or a pointer
// when the entry's value is addressable.
func (e Entry) EncodeJSON() ([]byte, error) {
	if !e.rvalue.IsValid() || !e.rvalue.CanInterface() {
		return nil, fmt.Errorf("%w: %s has no value to encode", errs.ErrGenTesting, e.symbol)
	}

	v := e.rvalue.Interface()
	if e.rvalue.CanAddr() {
		v = e.rvalue.Addr().Interface()
	}

	data, err := json.Marshal(v)
	if err != nil {
		return nil, fmt.Errorf("%w: encoding %s: %w", errs.ErrGenTesting, e.symbol, err)
	}

	return data, nil
}

// As returns the value of the entry as a T, a type the test binary knows, usually an interface.
//
// Use it to write custom tests in plain Go, beyond the [Entry] methods:
//
//	v, ok := gentesting.As[interface{ Validate(strfmt.Registry) error }](model)
//
// As tries the value first, then its address. With the address, which carries the pointer-receiver methods,
// the result shares the entry's value: a change through it shows in the entry.
func As[T any](e Entry) (T, bool) {
	var zero T
	if !e.rvalue.IsValid() || !e.rvalue.CanInterface() {
		return zero, false
	}

	if v, ok := e.rvalue.Interface().(T); ok {
		return v, true
	}

	if e.rvalue.CanAddr() {
		if v, ok := e.rvalue.Addr().Interface().(T); ok {
			return v, true
		}
	}

	return zero, false
}

// callArgs converts args to the parameters of the func type t.
func callArgs(t reflect.Type, args []any) ([]reflect.Value, error) {
	n := t.NumIn()
	switch {
	case t.IsVariadic() && len(args) < n-1:
		return nil, fmt.Errorf("takes at least %d arguments, got %d", n-1, len(args))
	case !t.IsVariadic() && len(args) != n:
		return nil, fmt.Errorf("takes %d arguments, got %d", n, len(args))
	}

	in := make([]reflect.Value, len(args))
	for i, arg := range args {
		param := t.In(min(i, n-1))
		if t.IsVariadic() && i >= n-1 {
			param = param.Elem()
		}

		v, err := argValue(arg, param)
		if err != nil {
			return nil, fmt.Errorf("argument %d: %w", i, err)
		}
		in[i] = v
	}

	return in, nil
}

// argValue returns arg as a value assignable to param.
func argValue(arg any, param reflect.Type) (reflect.Value, error) {
	var v reflect.Value
	switch a := arg.(type) {
	case nil:
		return reflect.Zero(param), nil
	case reflect.Value:
		v = a
	case Entry:
		v = a.rvalue
	default:
		v = reflect.ValueOf(arg)
	}

	if !v.IsValid() {
		return reflect.Zero(param), nil
	}

	if !v.Type().AssignableTo(param) {
		return reflect.Value{}, fmt.Errorf("%s is not assignable to %s", typeutil.TypeString(v.Type()), typeutil.TypeString(param))
	}

	return v, nil
}

// ValueEntry returns an entry holding v, such as an argument a stub received.
func ValueEntry(v reflect.Value) Entry { return valueEntry(v) }

// valueEntry returns an entry for a value, such as a result of [Entry.Call].
func valueEntry(v reflect.Value) Entry {
	t := v.Type()
	name := t.Name()
	if name == "" {
		name = typeutil.TypeString(t)
	}

	return Entry{
		symbol: Symbol{Kind: SymbolValue, PkgPath: t.PkgPath(), Name: name},
		rtype:  t,
		rvalue: v,
	}
}
