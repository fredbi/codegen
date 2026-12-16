// SPDX-FileCopyrightText: Copyright 2015-2025 go-swagger maintainers
// SPDX-License-Identifier: Apache-2.0

package typeutil

import (
	"fmt"
	"math"
	"reflect"
)

// ConvertWant converts want to the type typ, the type of the symbol under test.
//
// It follows the Go conversion rules, with three restrictions: a number converts only without loss
// (-4 fails a uint, 300 a uint8, 1.5 an int), a number never converts to a string, and nothing is parsed
// ("2026-01-01" does not convert to a date type). nil converts to the zero value of a type that can be nil.
//
// The error describes why want does not fit typ, as "cannot use int -4 as uint".
func ConvertWant(want any, typ reflect.Type, local string) (reflect.Value, error) {
	if want == nil {
		if canBeNil(typ) {
			return reflect.Zero(typ), nil
		}

		return reflect.Value{}, fmt.Errorf("cannot use nil as %s", TypeStringIn(typ, local))
	}

	v := reflect.ValueOf(want)
	if v.Type() == typ {
		return v, nil
	}

	cannot := func() error {
		return fmt.Errorf("cannot use %s %s as %s", TypeStringIn(v.Type(), local), FormatValue(v), TypeStringIn(typ, local))
	}

	switch {
	case typ.Kind() == reflect.Interface:
		if v.Type().Implements(typ) {
			out := reflect.New(typ).Elem()
			out.Set(v)

			return out, nil
		}

		return reflect.Value{}, cannot()
	case isNumber(v.Kind()) && isNumber(typ.Kind()):
		if !fitsNumber(v, typ) {
			return reflect.Value{}, cannot()
		}

		return v.Convert(typ), nil
	case isNumber(v.Kind()) && typ.Kind() == reflect.String:
		return reflect.Value{}, cannot()
	case v.CanConvert(typ):
		return v.Convert(typ), nil
	default:
		return reflect.Value{}, cannot()
	}
}

// AssignWant converts want to a value to assign to a variable of type typ.
//
// It follows [ConvertWant], and also makes a *T from a value that converts to T: an optional field is a pointer,
// and AssignWant(true, *bool) returns a pointer to true. nil gives the zero value of a type that can be nil.
func AssignWant(want any, typ reflect.Type, local string) (reflect.Value, error) {
	if want == nil || typ.Kind() != reflect.Pointer || reflect.TypeOf(want).AssignableTo(typ) {
		return ConvertWant(want, typ, local)
	}

	elem, err := AssignWant(want, typ.Elem(), local)
	if err != nil {
		return reflect.Value{}, err
	}

	ptr := reflect.New(typ.Elem())
	ptr.Elem().Set(elem)

	return ptr, nil
}

// fitsNumber reports whether the number v converts to the numeric type typ without loss.
func fitsNumber(v reflect.Value, typ reflect.Type) bool {
	switch {
	case isComplex(v.Kind()) || isComplex(typ.Kind()):
		// complex converts only to complex, and Convert keeps the value up to the precision of typ
		return isComplex(v.Kind()) && isComplex(typ.Kind()) && !reflect.Zero(typ).OverflowComplex(v.Complex())
	case isInt(typ.Kind()):
		return fitsInt(v, typ)
	case isUint(typ.Kind()):
		return fitsUint(v, typ)
	default: // float
		switch {
		case isFloat(v.Kind()):
			return !reflect.Zero(typ).OverflowFloat(v.Float())
		default:
			// an integer converts to a float without loss when it comes back unchanged
			return v.Convert(typ).Convert(v.Type()).Equal(v)
		}
	}
}

func fitsInt(v reflect.Value, typ reflect.Type) bool {
	zero := reflect.Zero(typ)

	switch {
	case isInt(v.Kind()):
		return !zero.OverflowInt(v.Int())
	case isUint(v.Kind()):
		return v.Uint() <= math.MaxInt64 && !zero.OverflowInt(int64(v.Uint())) //nolint:gosec // bounded above
	default: // float
		f := v.Float()
		if f != math.Trunc(f) || f < math.MinInt64 || f >= math.MaxInt64 {
			return false
		}

		return !zero.OverflowInt(int64(f))
	}
}

func fitsUint(v reflect.Value, typ reflect.Type) bool {
	zero := reflect.Zero(typ)

	switch {
	case isInt(v.Kind()):
		i := v.Int()
		if i < 0 {
			return false
		}

		return !zero.OverflowUint(uint64(i))
	case isUint(v.Kind()):
		return !zero.OverflowUint(v.Uint())
	default: // float
		f := v.Float()
		if f != math.Trunc(f) || f < 0 || f >= math.MaxUint64 {
			return false
		}

		return !zero.OverflowUint(uint64(f))
	}
}

// EqualValues reports whether got equals want, both of type typ.
//
// It calls the method Equal(T) bool of typ when there is one, as for time.Time, then compares with ==
// when typ is comparable, and falls back to [reflect.DeepEqual].
func EqualValues(got, want reflect.Value) bool {
	typ := got.Type()
	if typ.Kind() == reflect.Interface {
		return reflect.DeepEqual(got.Interface(), want.Interface())
	}

	if m, ok := typ.MethodByName("Equal"); ok {
		ft := m.Type // receiver first
		if ft.NumIn() == 2 && ft.In(1) == typ && ft.NumOut() == 1 && ft.Out(0).Kind() == reflect.Bool {
			return m.Func.Call([]reflect.Value{got, want})[0].Bool()
		}
	}

	if typ.Comparable() {
		return got.Equal(want)
	}

	return reflect.DeepEqual(got.Interface(), want.Interface())
}

// FormatValue writes a value for a failure message: strings quoted, everything else with %v.
func FormatValue(v reflect.Value) string {
	if !v.IsValid() {
		return "<nil>"
	}

	if v.Kind() == reflect.String {
		return fmt.Sprintf("%q", v.String())
	}

	if v.CanInterface() {
		return fmt.Sprintf("%v", v.Interface())
	}

	return v.String()
}

func canBeNil(t reflect.Type) bool {
	switch t.Kind() {
	case reflect.Pointer, reflect.Slice, reflect.Map, reflect.Interface, reflect.Func, reflect.Chan:
		return true
	default:
		return false
	}
}

func isNumber(k reflect.Kind) bool { return isInt(k) || isUint(k) || isFloat(k) || isComplex(k) }

func isInt(k reflect.Kind) bool { return k >= reflect.Int && k <= reflect.Int64 }

func isUint(k reflect.Kind) bool { return k >= reflect.Uint && k <= reflect.Uintptr }

func isFloat(k reflect.Kind) bool { return k == reflect.Float32 || k == reflect.Float64 }

func isComplex(k reflect.Kind) bool { return k == reflect.Complex64 || k == reflect.Complex128 }
