// SPDX-FileCopyrightText: Copyright 2015-2025 go-swagger maintainers
// SPDX-License-Identifier: Apache-2.0

package symbols

import (
	"go/types"
	"iter"
	"reflect"
	"slices"
)

// Driver gives access to the exported symbols of the packages a backend loaded.
//
// A Driver is safe for concurrent use. Entries for variables share the live variable of the plugin.
type Driver struct {
	packages []*Package
	byPath   map[string]*Package
}

// NewDriver returns a driver over pkgs, sorted by import path. A backend calls it once the packages hold their values.
func NewDriver(pkgs []*Package) *Driver {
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

// Package is a loaded package, with its exported symbols.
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

// NewPackage returns the package tp, found in the directory dir, with its exported symbols indexed.
//
// The symbols have no value until the backend calls [Package.SetValues].
func NewPackage(tp *types.Package, dir string) *Package {
	p := &Package{
		Path:   tp.Path(),
		Name:   tp.Name(),
		Dir:    dir,
		Types:  tp,
		byName: make(map[string]int),
	}

	scope := tp.Scope()
	for _, name := range scope.Names() { // sorted
		s, ok := SymbolOf(scope.Lookup(name))
		if !ok {
			continue
		}

		p.byName[name] = len(p.symbols)
		p.symbols = append(p.symbols, s)
	}

	return p
}

// SetValues sets the values of the exported symbols, by name, as the backend loaded them:
// a [reflect.Type] for a type, a pointer to a variable, the value of a constant or a function.
func (p *Package) SetValues(values map[string]any) {
	p.values = values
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
	default:
		e.rvalue = reflect.ValueOf(v)
		e.rtype = e.rvalue.Type()
	}

	return e, true
}
