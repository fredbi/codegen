// SPDX-FileCopyrightText: Copyright 2015-2025 go-swagger maintainers
// SPDX-License-Identifier: Apache-2.0

package symbols

import (
	"go/types"
	"strconv"
)

// SymbolKind is the kind of an exported symbol.
type SymbolKind uint8

// Kinds of symbols. The kinds from [SymbolField] on, and some [SymbolType] entries, come from [Entry] methods,
// not from the package scope.
const (
	SymbolNone SymbolKind = iota
	SymbolConst
	SymbolVar
	SymbolType
	SymbolFunc
	SymbolField  // a struct field, from [Entry.Field]
	SymbolMethod // a method bound to a value, from [Entry.Method]
	SymbolValue  // a result, from [Entry.Call]
)

func (k SymbolKind) String() string {
	switch k {
	case SymbolConst:
		return "const"
	case SymbolVar:
		return "var"
	case SymbolType:
		return "type"
	case SymbolFunc:
		return "func"
	case SymbolField:
		return "field"
	case SymbolMethod:
		return "method"
	case SymbolValue:
		return "value"
	case SymbolNone:
		return "none"
	default:
		return "SymbolKind(" + strconv.Itoa(int(k)) + ")"
	}
}

// Symbol identifies an exported symbol by kind, import path and name.
type Symbol struct {
	Kind    SymbolKind
	PkgPath string
	Name    string

	// Object is the symbol as type-checked from source. It is nil for a field or a type reached through an [Entry].
	Object types.Object
}

func (s Symbol) String() string {
	if s.PkgPath == "" {
		return s.Name
	}

	return s.PkgPath + "." + s.Name
}

// SymbolOf returns the symbol for a package-level object, or false when the object is not exported
// or not of a kind the driver handles.
func SymbolOf(obj types.Object) (Symbol, bool) {
	if !obj.Exported() {
		return Symbol{}, false
	}

	s := Symbol{
		PkgPath: obj.Pkg().Path(),
		Name:    obj.Name(),
		Object:  obj,
	}

	switch obj.(type) {
	case *types.Const:
		s.Kind = SymbolConst
	case *types.Var:
		s.Kind = SymbolVar
	case *types.TypeName:
		s.Kind = SymbolType
	case *types.Func:
		s.Kind = SymbolFunc
	default:
		return Symbol{}, false
	}

	return s, true
}
