// SPDX-FileCopyrightText: Copyright 2015-2025 go-swagger maintainers
// SPDX-License-Identifier: Apache-2.0

package gentesting_test

import (
	"errors"
	"os"
	"os/exec"
	"path/filepath"
	"runtime/debug"
	"testing"

	"github.com/go-openapi/codegen/gentesting"
	"github.com/go-openapi/testify/v2/assert"
	"github.com/go-openapi/testify/v2/require"
)

const semverSource = "package models\n\nimport \"golang.org/x/mod/semver\"\n\nfunc Valid(v string) bool { return semver.IsValid(v) }\n"

// hostVersion returns the version of module the test binary links.
func hostVersion(t *testing.T, module string) string {
	t.Helper()

	info, ok := debug.ReadBuildInfo()
	require.True(t, ok)
	for _, dep := range info.Deps {
		if dep.Path == module {
			return dep.Version
		}
	}
	t.Fatalf("the test binary does not link %s", module)

	return ""
}

func TestPinHostVersions(t *testing.T) {
	// The generated code imports golang.org/x/mod, which the test binary links.
	// Pinned, then tidied offline from the module cache, it loads.
	target := t.TempDir()
	writeFile(t, target, "go.mod", "module example.com/pinned\n\ngo 1.26\n")
	writeFile(t, target, "models/models.go", semverSource)

	require.NoError(t, gentesting.PinHostVersions(target))

	tidy := exec.CommandContext(t.Context(), "go", "mod", "tidy")
	tidy.Dir = target
	tidy.Env = append(os.Environ(), "GOWORK=off", "GOPROXY=off", "GOSUMDB=off", "GOFLAGS=")
	out, err := tidy.CombinedOutput()
	require.NoErrorf(t, err, "go mod tidy: %s", out)

	gomod, err := os.ReadFile(filepath.Join(target, "go.mod"))
	require.NoError(t, err)
	assert.Contains(t, string(gomod), "golang.org/x/mod "+hostVersion(t, "golang.org/x/mod"))
	assert.NotContains(t, string(gomod), "testify", "tidy drops what the generated code does not import")

	d, err := gentesting.Build(t.Context(), target)
	if errors.Is(err, gentesting.ErrNotSupported) {
		t.Skip(err)
	}
	require.NoError(t, err)

	models, ok := d.Package("example.com/pinned/models")
	require.True(t, ok)
	valid, ok := models.Func("Valid")
	require.True(t, ok)
	fn, ok := valid.Interface().(func(string) bool)
	require.True(t, ok)
	assert.True(t, fn("v1.2.3"))
}

func TestPinHostVersionsErrors(t *testing.T) {
	require.ErrorIs(t, gentesting.PinHostVersions(t.TempDir()), gentesting.ErrGenTesting, "no go.mod")

	target := t.TempDir()
	writeFile(t, target, "go.mod", "not a go.mod\n")
	require.ErrorIs(t, gentesting.PinHostVersions(target), gentesting.ErrGenTesting)
}

func TestBuildVersionHint(t *testing.T) {
	// The generated code takes golang.org/x/mod from a local copy with other content:
	// the plugin builds, and does not load.
	target := t.TempDir()
	writeFile(t, target, "go.mod", "module example.com/mismatch\n\ngo 1.26\n\n"+
		"require golang.org/x/mod v0.0.1\n\nreplace golang.org/x/mod => ./fakemod\n")
	writeFile(t, target, "fakemod/go.mod", "module golang.org/x/mod\n\ngo 1.26\n")
	writeFile(t, target, "fakemod/semver/semver.go", "package semver\n\nfunc IsValid(string) bool { return true }\n")
	writeFile(t, target, "models/models.go", semverSource)

	_, err := gentesting.Build(t.Context(), target, gentesting.WithPatterns("./models"))
	if errors.Is(err, gentesting.ErrNotSupported) {
		t.Skip(err)
	}
	require.ErrorIs(t, err, gentesting.ErrGenTesting)
	assert.ErrorContains(t, err, "different version of package golang.org/x/mod/semver")
	assert.ErrorContains(t, err,
		"the test binary links golang.org/x/mod "+hostVersion(t, "golang.org/x/mod")+", the generated code requires v0.0.1 => ./fakemod")
}

func writeFile(t *testing.T, dir, name, content string) {
	t.Helper()

	file := filepath.Join(dir, filepath.FromSlash(name))
	require.NoError(t, os.MkdirAll(filepath.Dir(file), 0o750))
	require.NoError(t, os.WriteFile(file, []byte(content), 0o600))
}
