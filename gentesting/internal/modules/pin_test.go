// SPDX-FileCopyrightText: Copyright 2015-2025 go-swagger maintainers
// SPDX-License-Identifier: Apache-2.0

package modules

import (
	"errors"
	"os"
	"path/filepath"
	"runtime/debug"
	"testing"

	"github.com/go-openapi/codegen/gentesting/internal/errs"
	"github.com/go-openapi/testify/v2/assert"
	"github.com/go-openapi/testify/v2/require"
	"golang.org/x/mod/modfile"
)

func TestPinVersions(t *testing.T) {
	hostRoot := filepath.FromSlash("/host/module")
	f, err := modfile.Parse("go.mod", []byte("module example.com/target\n\ngo 1.26\n\nrequire example.com/dep v0.9.0\n"), nil)
	require.NoError(t, err)

	deps := []*debug.Module{
		{Path: "example.com/dep", Version: "v1.2.3"},
		{Path: "example.com/byversion", Version: "v1.0.0", Replace: &debug.Module{Path: "example.com/fork", Version: "v1.0.1"}},
		{Path: "example.com/bydir", Version: "v0.0.0", Replace: &debug.Module{Path: "../bydir", Version: "(devel)"}},
		{Path: "example.com/byabsdir", Version: "v0.0.0", Replace: &debug.Module{Path: hostRoot + "/abs", Version: "(devel)"}},
		{Path: "example.com/target", Version: "v1.0.0"},
		{Path: "example.com/devel", Version: "(devel)"},
	}
	require.NoError(t, pinVersions(f, deps, func() (string, error) { return hostRoot, nil }))

	required := map[string]string{}
	for _, r := range f.Require {
		required[r.Mod.Path] = r.Mod.Version
	}
	assert.Equal(t, map[string]string{
		"example.com/dep":       "v1.2.3",
		"example.com/byversion": "v1.0.0",
		"example.com/bydir":     "v0.0.0",
		"example.com/byabsdir":  "v0.0.0",
	}, required)

	replaced := map[string]string{}
	for _, r := range f.Replace {
		replaced[r.Old.Path] = r.New.Path + "@" + r.New.Version
	}
	assert.Equal(t, map[string]string{
		"example.com/byversion": "example.com/fork@v1.0.1",
		"example.com/bydir":     filepath.Join(filepath.FromSlash("/host"), "bydir") + "@",
		"example.com/byabsdir":  hostRoot + "/abs@",
	}, replaced)

	// The rewritten go.mod parses: a directory replacement carries no version.
	f.Cleanup()
	out, err := f.Format()
	require.NoError(t, err)
	_, err = modfile.Parse("go.mod", out, nil)
	require.NoError(t, err)

	t.Run("relative replace without a host root", func(t *testing.T) {
		f, err := modfile.Parse("go.mod", []byte("module example.com/target\n"), nil)
		require.NoError(t, err)
		err = pinVersions(f, deps[2:3], func() (string, error) { return "", errs.ErrGenTesting })
		require.ErrorIs(t, err, errs.ErrGenTesting)
	})
}

func TestVersionHint(t *testing.T) {
	deps := []*debug.Module{
		{Path: "github.com/go-openapi/strfmt", Version: "v0.27.4"},
		{Path: "github.com/go-openapi/swag", Version: "v0.29.3"},
		{Path: "github.com/go-openapi/swag/conv", Version: "v0.29.3", Replace: &debug.Module{Path: "/src/swag/conv", Version: "(devel)"}},
	}
	target, err := modfile.Parse("go.mod", []byte("module example.com/target\n\nrequire github.com/go-openapi/strfmt v0.27.5\n"), nil)
	require.NoError(t, err)

	t.Run("module version", func(t *testing.T) {
		err := errors.New(`plugin.Open("p"): plugin was built with a different version of package github.com/go-openapi/strfmt/internal/countries`)
		hint := VersionHint(err, deps, target)
		require.ErrorIs(t, hint, err)
		assert.ErrorContains(t, hint, "the test binary links github.com/go-openapi/strfmt v0.27.4, the generated code requires v0.27.5")
		assert.ErrorContains(t, hint, "PinHostVersions")
	})

	t.Run("longest module path, replaced in the host", func(t *testing.T) {
		err := errors.New("plugin was built with a different version of package github.com/go-openapi/swag/conv")
		hint := VersionHint(err, deps, nil)
		assert.ErrorContains(t, hint, "links github.com/go-openapi/swag/conv v0.29.3 => /src/swag/conv, the generated code requires another version")
	})

	t.Run("standard library", func(t *testing.T) {
		err := errors.New("plugin was built with a different version of package internal/race")
		assert.ErrorContains(t, VersionHint(err, deps, target), "different Go toolchains or with different flags")
	})

	t.Run("unrelated errors are unchanged", func(t *testing.T) {
		err := errors.New("plugin.Open: realpath failed")
		assert.Equal(t, err, VersionHint(err, deps, target))

		err = errors.New("plugin was built with a different version of package example.com/unknown")
		assert.Equal(t, err, VersionHint(err, deps, target))
	})
}

func TestHostModuleRoot(t *testing.T) {
	root, err := hostModuleRoot()
	require.NoError(t, err)
	assert.FileExists(t, filepath.Join(root, "go.mod"))
	assert.FileExists(t, filepath.Join(root, "internal", "modules", "pin.go"), "the module of the working directory")
}

func TestReadTargetModFile(t *testing.T) {
	dir := t.TempDir()
	sub := filepath.Join(dir, "models", "sub")
	require.NoError(t, os.MkdirAll(sub, 0o750))
	require.NoError(t, os.WriteFile(filepath.Join(dir, "go.mod"), []byte("module example.com/target\n"), 0o600))

	f := ReadTargetModFile(sub)
	require.NotNil(t, f)
	assert.Equal(t, "example.com/target", f.Module.Mod.Path)

	require.NoError(t, os.WriteFile(filepath.Join(dir, "go.mod"), []byte("not a go.mod\n"), 0o600))
	assert.Nil(t, ReadTargetModFile(dir))
}
