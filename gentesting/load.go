// SPDX-FileCopyrightText: Copyright 2015-2025 go-swagger maintainers
// SPDX-License-Identifier: Apache-2.0

package gentesting

import (
	"context"
	"errors"
	"fmt"
	"slices"
	"strings"

	"golang.org/x/tools/go/packages"
)

const loadMode = packages.NeedName | packages.NeedFiles | packages.NeedTypes | packages.NeedModule

// loadPackages type-checks the packages matched by the patterns of o, relative to dir,
// and indexes their exported symbols. Packages named main are skipped.
//
// It returns the type errors of every package, joined, when any package fails to type-check.
func loadPackages(ctx context.Context, dir string, o options) ([]*Package, error) {
	cfg := &packages.Config{
		Context: ctx,
		Mode:    loadMode,
		Dir:     dir,
		Env:     o.environ(),
	}

	loaded, err := packages.Load(cfg, o.patterns...)
	if err != nil {
		return nil, fmt.Errorf("%w: loading %s in %s: %w", ErrGenTesting, strings.Join(o.patterns, " "), dir, err)
	}

	var errs []error
	pkgs := make([]*Package, 0, len(loaded))
	for _, pkg := range loaded {
		for _, e := range pkg.Errors {
			errs = append(errs, e)
		}

		if pkg.Name == "main" || pkg.Types == nil {
			continue
		}

		pkgs = append(pkgs, newPackage(pkg))
	}

	if len(errs) > 0 {
		return nil, fmt.Errorf("%w: loading %s in %s: %w", ErrGenTesting, strings.Join(o.patterns, " "), dir, errors.Join(errs...))
	}

	if len(pkgs) == 0 {
		return nil, fmt.Errorf("%w: no package to load for %s in %s", ErrGenTesting, strings.Join(o.patterns, " "), dir)
	}

	slices.SortFunc(pkgs, func(a, b *Package) int { return strings.Compare(a.Path, b.Path) })

	return pkgs, nil
}

func newPackage(pkg *packages.Package) *Package {
	p := &Package{
		Path:   pkg.PkgPath,
		Name:   pkg.Name,
		Dir:    pkg.Dir,
		Types:  pkg.Types,
		byName: make(map[string]int),
	}

	scope := pkg.Types.Scope()
	for _, name := range scope.Names() { // sorted
		s, ok := symbolOf(scope.Lookup(name))
		if !ok {
			continue
		}

		p.byName[name] = len(p.symbols)
		p.symbols = append(p.symbols, s)
	}

	return p
}
