// SPDX-FileCopyrightText: Copyright 2015-2025 go-swagger maintainers
// SPDX-License-Identifier: Apache-2.0

package gentesting

import (
	"reflect"
	"regexp"
	"strconv"
	"strings"
)

// typeString writes t as go/types writes a type, with full package paths: "*example.com/m.Model",
// "map[string][]int64", "func(string, ...int) (bool, error)".
//
// reflect does not keep aliases, so byte is written uint8, rune int32, and an empty interface any.
func typeString(t reflect.Type) string {
	return typeStringIn(t, "")
}

// typeStringIn writes t as [typeString] does, except that types of the package with import path local
// are written with their bare name: "*Model", "map[string]Index".
func typeStringIn(t reflect.Type, local string) string {
	var b strings.Builder
	writeType(&b, t, local)

	return b.String()
}

// matchesType reports whether want names the type t. want is written as [typeString] writes it, or as
// [typeStringIn] writes it for the package local: types of that package bare, every other type with its full path.
func matchesType(want string, t reflect.Type, local string) bool {
	want = normalizeTypeName(want)

	return want == typeString(t) || (local != "" && want == typeStringIn(t, local))
}

func writeType(b *strings.Builder, t reflect.Type, local string) {
	if t.Name() != "" {
		if t.PkgPath() != "" && t.PkgPath() != local {
			b.WriteString(t.PkgPath())
			b.WriteByte('.')
		}
		b.WriteString(t.Name())

		return
	}

	switch t.Kind() {
	case reflect.Pointer:
		b.WriteByte('*')
		writeType(b, t.Elem(), local)
	case reflect.Slice:
		b.WriteString("[]")
		writeType(b, t.Elem(), local)
	case reflect.Array:
		b.WriteString("[" + strconv.Itoa(t.Len()) + "]")
		writeType(b, t.Elem(), local)
	case reflect.Map:
		b.WriteString("map[")
		writeType(b, t.Key(), local)
		b.WriteByte(']')
		writeType(b, t.Elem(), local)
	case reflect.Chan:
		switch t.ChanDir() {
		case reflect.RecvDir:
			b.WriteString("<-chan ")
		case reflect.SendDir:
			b.WriteString("chan<- ")
		default: // reflect.BothDir
			b.WriteString("chan ")
		}
		writeType(b, t.Elem(), local)
	case reflect.Func:
		b.WriteString("func")
		writeSignature(b, t, local)
	case reflect.Interface:
		writeInterface(b, t, local)
	case reflect.Struct:
		writeStruct(b, t, local)
	default:
		b.WriteString(t.String())
	}
}

// writeSignature writes the parameters and results of the func type t.
func writeSignature(b *strings.Builder, t reflect.Type, local string) {
	b.WriteByte('(')
	for i := range t.NumIn() {
		if i > 0 {
			b.WriteString(", ")
		}

		if t.IsVariadic() && i == t.NumIn()-1 {
			b.WriteString("...")
			writeType(b, t.In(i).Elem(), local)

			continue
		}
		writeType(b, t.In(i), local)
	}
	b.WriteByte(')')

	switch t.NumOut() {
	case 0:
	case 1:
		b.WriteByte(' ')
		writeType(b, t.Out(0), local)
	default:
		b.WriteString(" (")
		for i := range t.NumOut() {
			if i > 0 {
				b.WriteString(", ")
			}
			writeType(b, t.Out(i), local)
		}
		b.WriteByte(')')
	}
}

func writeInterface(b *strings.Builder, t reflect.Type, local string) {
	if t.NumMethod() == 0 {
		b.WriteString("any")

		return
	}

	b.WriteString("interface{")
	for i := range t.NumMethod() {
		if i > 0 {
			b.WriteString("; ")
		}
		m := t.Method(i)
		b.WriteString(m.Name)
		writeSignature(b, m.Type, local)
	}
	b.WriteByte('}')
}

func writeStruct(b *strings.Builder, t reflect.Type, local string) {
	b.WriteString("struct{")
	for i := range t.NumField() {
		if i > 0 {
			b.WriteString("; ")
		}

		f := t.Field(i)
		if !f.Anonymous {
			b.WriteString(f.Name)
			b.WriteByte(' ')
		}
		writeType(b, f.Type, local)

		if f.Tag != "" {
			b.WriteByte(' ')
			b.WriteString(strconv.Quote(string(f.Tag)))
		}
	}
	b.WriteByte('}')
}

var (
	aliasByte    = regexp.MustCompile(`\bbyte\b`)
	aliasRune    = regexp.MustCompile(`\brune\b`)
	emptyIface   = regexp.MustCompile(`interface ?\{\}`)
	spaceInBrace = regexp.MustCompile(`\{ +| +\}`)
)

// normalizeTypeName rewrites a type name written by hand, or by go/types, to the form of typeString.
func normalizeTypeName(name string) string {
	name = aliasByte.ReplaceAllString(name, "uint8")
	name = aliasRune.ReplaceAllString(name, "int32")
	name = emptyIface.ReplaceAllString(name, "any")

	return spaceInBrace.ReplaceAllStringFunc(name, strings.TrimSpace)
}
