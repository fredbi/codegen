// SPDX-FileCopyrightText: Copyright 2015-2025 go-swagger maintainers
// SPDX-License-Identifier: Apache-2.0

package plugin

import (
	"context"
	"errors"
	"fmt"
	"slices"
	"strings"

	"github.com/go-openapi/codegen/gentesting/internal/errs"
	"github.com/go-openapi/codegen/gentesting/internal/options"
	"github.com/go-openapi/codegen/gentesting/internal/symbols"
	"golang.org/x/tools/go/packages"
)

const loadMode = packages.NeedName | packages.NeedFiles | packages.NeedTypes | packages.NeedModule

// loadPackages type-checks the packages matched by the patterns of o, relative to dir,
// and indexes their exported symbols. Packages named main are skipped.
//
// It returns the type errors of every package, joined, when any package fails to type-check.
func loadPackages(ctx context.Context, dir string, o options.Options) ([]*symbols.Package, error) {
	cfg := &packages.Config{
		Context: ctx,
		Mode:    loadMode,
		Dir:     dir,
		Env:     o.Environ(),
	}

	loaded, err := packages.Load(cfg, o.Patterns...)
	if err != nil {
		return nil, fmt.Errorf("%w: loading %s in %s: %w", errs.ErrGenTesting, strings.Join(o.Patterns, " "), dir, err)
	}

	var loadErrs []error
	pkgs := make([]*symbols.Package, 0, len(loaded))
	for _, pkg := range loaded {
		for _, e := range pkg.Errors {
			loadErrs = append(loadErrs, e)
		}

		if pkg.Name == "main" || pkg.Types == nil {
			continue
		}

		pkgs = append(pkgs, newPackage(pkg))
	}

	if len(loadErrs) > 0 {
		return nil, fmt.Errorf("%w: loading %s in %s: %w", errs.ErrGenTesting, strings.Join(o.Patterns, " "), dir, errors.Join(loadErrs...))
	}

	if len(pkgs) == 0 {
		return nil, fmt.Errorf("%w: no package to load for %s in %s", errs.ErrGenTesting, strings.Join(o.Patterns, " "), dir)
	}

	slices.SortFunc(pkgs, func(a, b *symbols.Package) int { return strings.Compare(a.Path, b.Path) })

	return pkgs, nil
}

func newPackage(pkg *packages.Package) *symbols.Package {
	return symbols.NewPackage(pkg.Types, pkg.Dir)
}
