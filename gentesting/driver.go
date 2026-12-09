// SPDX-FileCopyrightText: Copyright 2015-2025 go-swagger maintainers
// SPDX-License-Identifier: Apache-2.0

package gentesting

import (
	"go/types"
	"iter"
	"reflect"
	"slices"
)

// Driver gives access to the exported symbols of the packages loaded by [Build].
//
// A Driver is safe for concurrent use. Entries for variables share the live variable of the plugin.
type Driver struct {
	packages []*Package
	byPath   map[string]*Package
}

func newDriver(pkgs []*Package) *Driver {
	d := &Driver{
		packages: pkgs,
		byPath:   make(map[string]*Package, len(pkgs)),
	}
	for _, pkg := range pkgs {
		d.byPath[pkg.Path] = pkg
	}

	return d
}

// Packages returns the loaded packages, sorted by import path.
func (d *Driver) Packages() []*Package {
	return d.packages
}

// Package returns the loaded package with this import path.
func (d *Driver) Package(importPath string) (*Package, bool) {
	pkg, ok := d.byPath[importPath]

	return pkg, ok
}

// Package is a package loaded by [Build], with its exported symbols.
type Package struct {
	Path string // import path
	Name string // package name
	Dir  string // directory of the source files

	// Types is the package as type-checked from source.
	Types *types.Package

	symbols []Symbol
	byName  map[string]int
	values  map[string]any
}

// Symbols iterates over the exported symbols of the package, sorted by name.
//
// With kinds, it yields only symbols of those kinds.
func (p *Package) Symbols(kinds ...SymbolKind) iter.Seq[Symbol] {
	return func(yield func(Symbol) bool) {
		for _, s := range p.symbols {
			if len(kinds) > 0 && !slices.Contains(kinds, s.Kind) {
				continue
			}

			if !yield(s) {
				return
			}
		}
	}
}

// Lookup returns the exported symbol with this name, of any kind.
func (p *Package) Lookup(name string) (Entry, bool) {
	return p.lookup(name, SymbolNone)
}

// Const returns the exported constant with this name.
func (p *Package) Const(name string) (Entry, bool) { return p.lookup(name, SymbolConst) }

// Var returns the exported variable with this name. The entry reads and writes the live variable.
func (p *Package) Var(name string) (Entry, bool) { return p.lookup(name, SymbolVar) }

// Type returns the exported type with this name. The entry holds a new zero value of the type.
func (p *Package) Type(name string) (Entry, bool) { return p.lookup(name, SymbolType) }

// Func returns the exported function with this name.
func (p *Package) Func(name string) (Entry, bool) { return p.lookup(name, SymbolFunc) }

func (p *Package) lookup(name string, kind SymbolKind) (Entry, bool) {
	i, ok := p.byName[name]
	if !ok {
		return Entry{}, false
	}

	s := p.symbols[i]
	if kind != SymbolNone && s.Kind != kind {
		return Entry{}, false
	}

	e := Entry{symbol: s}
	v, ok := p.values[name]
	if !ok {
		return e, true // not reexportable: no value
	}

	switch s.Kind {
	case SymbolType:
		t, _ := v.(reflect.Type)
		e.rtype = t
		e.rvalue = reflect.New(t).Elem()
	case SymbolVar:
		e.rvalue = reflect.ValueOf(v).Elem()
		e.rtype = e.rvalue.Type()
	case SymbolConst, SymbolFunc, SymbolNone, SymbolField, SymbolMethod, SymbolValue:
		e.rvalue = reflect.ValueOf(v)
		e.rtype = e.rvalue.Type()
	}

	return e, true
}
