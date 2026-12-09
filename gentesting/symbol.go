// SPDX-FileCopyrightText: Copyright 2015-2025 go-swagger maintainers
// SPDX-License-Identifier: Apache-2.0

package gentesting

import (
	"go/constant"
	"go/types"
	"math"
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

// symbolOf returns the symbol for a package-level object, or false when the object is not exported
// or not of a kind the driver handles.
func symbolOf(obj types.Object) (Symbol, bool) {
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

// reexportable reports whether the plugin can re-export obj as a value.
//
// A generic type or function has no value until instantiated. An untyped constant takes its default type
// once stored in an interface, which fails to compile when the value overflows that type, such as 1 << 70.
func reexportable(obj types.Object) bool {
	switch o := obj.(type) {
	case *types.TypeName:
		switch t := o.Type().(type) {
		case *types.Alias:
			return t.TypeParams().Len() == 0
		case *types.Named:
			return t.TypeParams().Len() == 0
		}
	case *types.Func:
		sig, ok := o.Type().(*types.Signature)

		return ok && sig.TypeParams().Len() == 0
	case *types.Const:
		basic, ok := o.Type().(*types.Basic)
		if !ok || basic.Info()&types.IsUntyped == 0 {
			return true
		}

		def, ok := types.Default(basic).(*types.Basic)

		return ok && fitsDefault(o.Val(), def.Kind())
	}

	return true
}

// fitsDefault reports whether the untyped constant value v fits in its default type.
func fitsDefault(v constant.Value, kind types.BasicKind) bool {
	switch kind { //nolint:exhaustive // only the default types of untyped numeric constants can overflow
	case types.Int:
		i, exact := constant.Int64Val(constant.ToInt(v))
		if !exact {
			return false
		}

		return strconv.IntSize == 64 || (i >= math.MinInt32 && i <= math.MaxInt32)
	case types.Int32: // rune
		i, exact := constant.Int64Val(constant.ToInt(v))

		return exact && i >= math.MinInt32 && i <= math.MaxInt32
	case types.Float64:
		f, _ := constant.Float64Val(constant.ToFloat(v))

		return !math.IsInf(f, 0)
	case types.Complex128:
		c := constant.ToComplex(v)
		re, _ := constant.Float64Val(constant.Real(c))
		im, _ := constant.Float64Val(constant.Imag(c))

		return !math.IsInf(re, 0) && !math.IsInf(im, 0)
	default:
		return true
	}
}
