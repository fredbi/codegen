// SPDX-FileCopyrightText: Copyright 2015-2025 go-swagger maintainers
// SPDX-License-Identifier: Apache-2.0

package gentesting

import (
	"context"

	"github.com/go-openapi/codegen/gentesting/internal/errs"
	"github.com/go-openapi/codegen/gentesting/internal/modules"
	"github.com/go-openapi/codegen/gentesting/internal/plugin"
	"github.com/go-openapi/codegen/gentesting/internal/symbols"
)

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
	Error = errs.Error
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
	ErrGenTesting = errs.ErrGenTesting

	// ErrNotSupported is returned by [Build] when the platform or the test binary cannot load Go plugins.
	ErrNotSupported = errs.ErrNotSupported
)

// As returns the value of the entry as a T, usually an interface type the test binary knows. See [symbols.As].
func As[T any](e Entry) (T, bool) { return symbols.As[T](e) }

// PinHostVersions requires, in the go.mod in dir, every module the test binary links, at the version it links.
// See [modules.PinHostVersions].
//
// It returns an error matching [ErrGenTesting] when dir has no go.mod, or when the binary carries no build information.
func PinHostVersions(dir string) error { return modules.PinHostVersions(dir) }

// Build compiles the packages below dir into one Go plugin, loads it, and returns a [Driver] over their exported symbols.
//
// dir must lie inside a Go module, and the packages must build with the module's go.mod as it stands.
// [WithPatterns] selects the packages (default "./...").
//
// Build type-checks the packages first and returns their type errors, joined.
// It then builds the plugin with the flags the test binary was built with (-race, -tags, -gcflags and a few others),
// because a plugin built otherwise does not load. A failed build returns an error holding the go build output,
// capped at 4096 bytes.
//
// Build writes nothing into dir: the plugin's main package lives in a temporary directory,
// and the build sees it inside the module through go build -overlay.
// The temporary directory is removed before Build returns.
//
// A plugin that does not load because one of its packages has another version than in the test binary
// gets an error naming the module and both versions. Use [PinHostVersions] to prevent it.
//
// A loaded plugin stays loaded until the process exits. See the package documentation for what that implies.
//
// Build returns [ErrNotSupported] on platforms without Go plugins, and when the test binary was built without cgo.
// Every error matches [ErrGenTesting].
func Build(ctx context.Context, dir string, opts ...Option) (*Driver, error) {
	return plugin.Build(ctx, dir, opts...)
}
