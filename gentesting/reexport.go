// SPDX-FileCopyrightText: Copyright 2015-2025 go-swagger maintainers
// SPDX-License-Identifier: Apache-2.0

package gentesting

import (
	"go/constant"
	"go/types"
	"math"
	"strconv"
)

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
	switch kind {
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
