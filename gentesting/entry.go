// SPDX-FileCopyrightText: Copyright 2015-2025 go-swagger maintainers
// SPDX-License-Identifier: Apache-2.0

package gentesting

import "reflect"

// Entry is an exported symbol of a loaded package, with its type and value from the plugin.
//
// An entry for a generic type or function, or for an untyped constant that overflows its default type,
// has no type and no value: [Entry.IsValid] returns false, and [Symbol.Object] still describes it.
type Entry struct {
	symbol Symbol
	rtype  reflect.Type
	rvalue reflect.Value
	tag    reflect.StructTag
}

// Symbol returns the symbol of the entry.
func (e Entry) Symbol() Symbol { return e.symbol }

// IsValid reports whether the entry has a type and a value from the plugin.
func (e Entry) IsValid() bool { return e.rtype != nil }

// Type returns the type of the entry, or nil when [Entry.IsValid] is false.
func (e Entry) Type() reflect.Type { return e.rtype }

// Value returns the value of the entry.
//
// It is a new zero value for a type or a field, the live variable for a variable,
// and the value itself for a constant or a function.
func (e Entry) Value() reflect.Value { return e.rvalue }

// Interface returns the value of the entry as an interface, or nil when it has none.
func (e Entry) Interface() any {
	if !e.rvalue.IsValid() || !e.rvalue.CanInterface() {
		return nil
	}

	return e.rvalue.Interface()
}

// IsStruct reports whether the type of the entry is a struct.
func (e Entry) IsStruct() bool { return e.isKind(reflect.Struct) }

// IsSlice reports whether the type of the entry is a slice.
func (e Entry) IsSlice() bool { return e.isKind(reflect.Slice) }

// IsMap reports whether the type of the entry is a map.
func (e Entry) IsMap() bool { return e.isKind(reflect.Map) }

// IsArray reports whether the type of the entry is an array.
func (e Entry) IsArray() bool { return e.isKind(reflect.Array) }

// IsInterface reports whether the type of the entry is an interface.
func (e Entry) IsInterface() bool { return e.isKind(reflect.Interface) }

// IsFunction reports whether the type of the entry is a function.
func (e Entry) IsFunction() bool { return e.isKind(reflect.Func) }

// IsPointer reports whether the type of the entry is a pointer.
func (e Entry) IsPointer() bool { return e.isKind(reflect.Pointer) }

// HasField reports whether the type of the entry is a struct with this exported field, promoted fields included.
func (e Entry) HasField(name string) bool {
	_, ok := e.structField(name)

	return ok
}

// Field returns the exported field with this name.
//
// The field entry's value is the field of the entry's value: writing to one changes the other.
// Behind a nil embedded pointer there is no such field, and the field entry holds a new zero value.
func (e Entry) Field(name string) (Entry, bool) {
	sf, ok := e.structField(name)
	if !ok {
		return Entry{}, false
	}

	field := Entry{
		symbol: Symbol{Kind: SymbolField, PkgPath: e.rtype.PkgPath(), Name: name},
		rtype:  sf.Type,
		tag:    sf.Tag,
	}

	if v, err := e.rvalue.FieldByIndexErr(sf.Index); err == nil {
		field.rvalue = v
	} else {
		// A nil embedded pointer is on the way: there is no value to read.
		field.rvalue = reflect.New(sf.Type).Elem()
	}

	return field, true
}

// Tag returns the struct tag of a field entry, empty for other entries.
func (e Entry) Tag() reflect.StructTag { return e.tag }

// HasMethod reports whether the type of the entry has this exported method, with a value or a pointer receiver.
func (e Entry) HasMethod(name string) bool {
	if e.rtype == nil {
		return false
	}

	if e.rtype.Kind() == reflect.Interface {
		_, ok := e.rtype.MethodByName(name)

		return ok
	}

	_, ok := reflect.PointerTo(e.rtype).MethodByName(name)

	return ok
}

// ElementType returns the element type of an array, channel, map, pointer or slice entry.
func (e Entry) ElementType() (Entry, bool) {
	if e.rtype == nil {
		return Entry{}, false
	}

	switch e.rtype.Kind() { //nolint:exhaustive // only these kinds have an element type
	case reflect.Array, reflect.Chan, reflect.Map, reflect.Pointer, reflect.Slice:
		return typeEntry(e.rtype.Elem()), true
	default:
		return Entry{}, false
	}
}

// KeyType returns the key type of a map entry.
func (e Entry) KeyType() (Entry, bool) {
	if !e.IsMap() {
		return Entry{}, false
	}

	return typeEntry(e.rtype.Key()), true
}

func (e Entry) isKind(k reflect.Kind) bool { return e.rtype != nil && e.rtype.Kind() == k }

func (e Entry) structField(name string) (reflect.StructField, bool) {
	if !e.IsStruct() {
		return reflect.StructField{}, false
	}

	sf, ok := e.rtype.FieldByName(name)
	if !ok || !sf.IsExported() {
		return reflect.StructField{}, false
	}

	return sf, true
}

// typeEntry returns an entry holding a zero value of t.
func typeEntry(t reflect.Type) Entry {
	name := t.Name()
	if name == "" {
		name = t.String()
	}

	return Entry{
		symbol: Symbol{Kind: SymbolType, PkgPath: t.PkgPath(), Name: name},
		rtype:  t,
		rvalue: reflect.New(t).Elem(),
	}
}
