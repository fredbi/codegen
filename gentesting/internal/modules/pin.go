// SPDX-FileCopyrightText: Copyright 2015-2025 go-swagger maintainers
// SPDX-License-Identifier: Apache-2.0

package modules

import (
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"runtime/debug"
	"slices"
	"strings"

	"github.com/go-openapi/codegen/gentesting/internal/errs"
	"golang.org/x/mod/modfile"
)

// filePerm is the mode of the go.mod PinHostVersions rewrites.
const filePerm = 0o600

// PinHostVersions requires, in the go.mod in dir, every module the test binary links, at the version it links.
//
// A plugin loads only when every package it shares with the test binary has the same version on both sides.
// go mod tidy run on generated code selects the latest release of a module the go.mod does not require,
// while the test binary keeps the version its own go.mod requires. Call PinHostVersions after the go.mod is written
// and before go mod tidy: tidy keeps the pinned versions and drops the modules the generated code does not import.
//
// A module the test binary takes from a replace directive gets the same replacement.
// A replacement by a relative directory is resolved against the module of the current working directory,
// which is the test binary's module under go test.
// The test binary's main module is not pinned.
//
// PinHostVersions overwrites a version the go.mod already requires for a pinned module.
// It returns an error matching [errs.ErrGenTesting] when dir has no go.mod, or when the binary carries no build information.
func PinHostVersions(dir string) error {
	info, ok := debug.ReadBuildInfo()
	if !ok {
		return fmt.Errorf("%w: the test binary carries no build information", errs.ErrGenTesting)
	}

	gomod := filepath.Join(dir, "go.mod")
	data, err := os.ReadFile(gomod)
	if err != nil {
		return fmt.Errorf("%w: %w", errs.ErrGenTesting, err)
	}

	f, err := modfile.Parse(gomod, data, nil)
	if err != nil {
		return fmt.Errorf("%w: %w", errs.ErrGenTesting, err)
	}

	if err := pinVersions(f, info.Deps, hostModuleRoot); err != nil {
		return err
	}

	f.Cleanup()
	out, err := f.Format()
	if err != nil {
		return fmt.Errorf("%w: %w", errs.ErrGenTesting, err)
	}

	if err := os.WriteFile(gomod, out, filePerm); err != nil { //nolint:gosec // dir is the caller's generated module, rewritten on purpose
		return fmt.Errorf("%w: %w", errs.ErrGenTesting, err)
	}

	return nil
}

// pinVersions adds a requirement, and a replacement where the host has one, for every module in deps.
//
// root returns the host module root, to resolve a replacement by a relative directory. It is called only then.
func pinVersions(f *modfile.File, deps []*debug.Module, root func() (string, error)) error {
	self := ""
	if f.Module != nil {
		self = f.Module.Mod.Path
	}

	for _, dep := range deps {
		if dep.Path == self || dep.Version == "" || dep.Version == "(devel)" {
			continue
		}

		if err := f.AddRequire(dep.Path, dep.Version); err != nil {
			return fmt.Errorf("%w: %w", errs.ErrGenTesting, err)
		}

		if dep.Replace == nil {
			continue
		}

		// Build information records a replacement by a directory with the version "(devel)".
		newPath, newVersion := dep.Replace.Path, dep.Replace.Version
		if newVersion == "(devel)" {
			newVersion = ""
		}

		if newVersion == "" && !filepath.IsAbs(newPath) {
			hostRoot, err := root()
			if err != nil {
				return err
			}
			newPath = filepath.Join(hostRoot, filepath.FromSlash(newPath))
		}

		if err := f.AddReplace(dep.Path, "", newPath, newVersion); err != nil {
			return fmt.Errorf("%w: %w", errs.ErrGenTesting, err)
		}
	}

	return nil
}

// hostModuleRoot returns the directory of the go.mod above the current working directory.
func hostModuleRoot() (string, error) {
	dir, err := os.Getwd()
	if err != nil {
		return "", fmt.Errorf("%w: %w", errs.ErrGenTesting, err)
	}

	for {
		if _, err := os.Stat(filepath.Join(dir, "go.mod")); err == nil {
			return dir, nil
		}

		parent := filepath.Dir(dir)
		if parent == dir {
			return "", fmt.Errorf("%w: no go.mod above the working directory, to resolve a relative replace", errs.ErrGenTesting)
		}
		dir = parent
	}
}

// VersionHint explains a plugin that fails to load because a package has another version than in the test binary.
//
// It names the module of the package, its version in the test binary, and its version in the go.mod of the target
// when the go.mod requires it. It returns err unchanged when err is not about a package version.
func VersionHint(err error, deps []*debug.Module, target *modfile.File) error {
	const marker = "different version of package "

	msg := err.Error()
	i := strings.Index(msg, marker)
	if i < 0 {
		return err
	}

	pkg := strings.Fields(msg[i+len(marker):])[0]
	first, _, _ := strings.Cut(pkg, "/")
	if !strings.Contains(first, ".") {
		return fmt.Errorf("%w\nthe standard library package %s differs: "+
			"the plugin and the test binary were built by different Go toolchains or with different flags", err, pkg)
	}

	var host *debug.Module
	for _, dep := range deps {
		if (pkg == dep.Path || strings.HasPrefix(pkg, dep.Path+"/")) && (host == nil || len(dep.Path) > len(host.Path)) {
			host = dep
		}
	}

	if host == nil {
		return err
	}

	hostVersion := host.Version
	if host.Replace != nil {
		hostVersion += " => " + strings.TrimSpace(host.Replace.Path+" "+strings.TrimPrefix(host.Replace.Version, "(devel)"))
	}

	targetVersion := "another version"
	if target != nil {
		for _, r := range target.Require {
			if r.Mod.Path == host.Path {
				targetVersion = r.Mod.Version
			}
		}

		if i := slices.IndexFunc(target.Replace, func(r *modfile.Replace) bool { return r.Old.Path == host.Path }); i >= 0 {
			replacement := target.Replace[i].New
			targetVersion = targetVersion + " => " + strings.TrimSpace(replacement.Path+" "+replacement.Version)
		}
	}

	return fmt.Errorf("%w\nthe test binary links %s %s, the generated code requires %s: "+
		"call PinHostVersions before go mod tidy", err, host.Path, hostVersion, targetVersion)
}

// ReadTargetModFile parses the go.mod of the module that holds dir, or returns nil.
func ReadTargetModFile(dir string) *modfile.File {
	for {
		gomod := filepath.Join(dir, "go.mod")
		if data, err := os.ReadFile(gomod); err == nil {
			f, err := modfile.Parse(gomod, data, nil)
			if err != nil {
				return nil
			}

			return f
		} else if !errors.Is(err, os.ErrNotExist) {
			return nil
		}

		parent := filepath.Dir(dir)
		if parent == dir {
			return nil
		}
		dir = parent
	}
}
