// SPDX-FileCopyrightText: Copyright 2015-2025 go-swagger maintainers
// SPDX-License-Identifier: Apache-2.0

package gentesting

import "github.com/go-openapi/codegen/gentesting/internal/symbols"

type (
	// Driver gives access to the exported symbols of the packages loaded by [Build].
	// See [symbols.Driver].
	Driver = symbols.Driver

	// Package is a package loaded by [Build], with its exported symbols. See [symbols.Package].
	Package = symbols.Package

	// Entry is a symbol of a loaded package, or a value reached from one: its [reflect.Type] and its
	// [reflect.Value]. See [symbols.Entry].
	Entry = symbols.Entry

	// Symbol identifies an exported symbol by kind, import path and name. See [symbols.Symbol].
	Symbol = symbols.Symbol

	// SymbolKind is the kind of an exported symbol.
	SymbolKind = symbols.SymbolKind

	// Error is a string that implements error, so a sentinel can be a constant.
	Error = symbols.Error
)

// Kinds of symbols. The kinds from [SymbolField] on, and some [SymbolType] entries, come from [Entry] methods,
// not from the package scope.
const (
	SymbolNone   = symbols.SymbolNone
	SymbolConst  = symbols.SymbolConst
	SymbolVar    = symbols.SymbolVar
	SymbolType   = symbols.SymbolType
	SymbolFunc   = symbols.SymbolFunc
	SymbolField  = symbols.SymbolField  // a struct field, from [Entry.Field]
	SymbolMethod = symbols.SymbolMethod // a method bound to a value, from [Entry.Method]
	SymbolValue  = symbols.SymbolValue  // a result, from [Entry.Call]
)

const (
	// ErrGenTesting matches every error [Build] returns.
	ErrGenTesting = symbols.ErrGenTesting

	// ErrNotSupported is returned by [Build] when the platform or the test binary cannot load Go plugins.
	ErrNotSupported = symbols.ErrNotSupported
)

// As returns the value of the entry as a T, usually an interface type the test binary knows. See [symbols.As].
func As[T any](e Entry) (T, bool) { return symbols.As[T](e) }
