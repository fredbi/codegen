// SPDX-FileCopyrightText: Copyright 2015-2025 go-swagger maintainers
// SPDX-License-Identifier: Apache-2.0

package gentesting

import (
	"errors"
	"os"
	"os/exec"
	"path/filepath"
	"strconv"
	"strings"
	"sync"
	"testing"
)

// modulePathPrefix starts the module path of every [Target]. The dot keeps the go command from reading the first
// element as a standard library path.
const modulePathPrefix = "gentesting.test/"

// Target is a directory for the code one test generates, as a Go module with its own go.mod.
//
// A test creates it with [NewTarget], generates code into [Target.Dir] under [Target.ModulePath],
// and calls [Target.Prepare]. It then calls t.Parallel, so the checks of all tests run after every test has
// generated its code: [Target.ShouldVet] on the source, [Target.Build] to load the packages.
type Target struct {
	dir        string
	modulePath string
}

// NewTarget returns a new, empty target for the test t.
//
// The directory lives under t.ArtifactDir: go test removes it when the test ends,
// and keeps it under the output directory when run with -artifacts.
// The module path derives from the test name, and is unique within the test binary:
// a Go plugin does not load a package whose import path is already loaded with other content.
func NewTarget(t testing.TB) *Target {
	t.Helper()

	dir, err := os.MkdirTemp(t.ArtifactDir(), "target") //nolint:usetesting // under ArtifactDir, so -artifacts keeps it
	if err != nil {
		t.Fatalf("gentesting: %v", err)
	}

	return &Target{dir: dir, modulePath: uniqueModulePath(t.Name())}
}

// Dir returns the target directory, where the test generates its code.
func (tg *Target) Dir() string { return tg.dir }

// ModulePath returns the module path the generated code must use.
func (tg *Target) ModulePath() string { return tg.modulePath }

// Prepare readies the generated module to build with the module versions the test binary links.
//
// It writes a go.mod with [Target.ModulePath] when the generator did not, calls [PinHostVersions],
// then runs go mod tidy. Call it before t.Parallel. Options [WithEnv] and [WithWorkspace] apply to the go commands.
func (tg *Target) Prepare(t testing.TB, opts ...Option) {
	t.Helper()

	o := applyOptions(opts)

	if _, err := os.Stat(filepath.Join(tg.dir, "go.mod")); errors.Is(err, os.ErrNotExist) {
		tg.goCommand(t, o, "mod", "init", tg.modulePath)
	}

	if err := PinHostVersions(tg.dir); err != nil {
		t.Fatalf("gentesting: %v", err)
	}

	tg.goCommand(t, o, "mod", "tidy")
}

// Build builds the packages of the target in a Go plugin and returns the driver over them.
//
// It skips the test where Go plugins are not supported, and fails it when the build fails.
// Call it after t.Parallel, so the builds of all tests run at once.
func (tg *Target) Build(t testing.TB, opts ...Option) *Driver {
	t.Helper()

	d, err := Build(t.Context(), tg.dir, opts...)
	if errors.Is(err, ErrNotSupported) {
		t.Skip(err)
	}

	if err != nil {
		t.Fatalf("gentesting: %v", err)
	}

	return d
}

// goCommand runs a go command in the target directory and fails t when it fails.
func (tg *Target) goCommand(t testing.TB, o options, args ...string) {
	t.Helper()

	cmd := exec.CommandContext(t.Context(), "go", args...)
	cmd.Dir = tg.dir
	cmd.Env = o.environ()

	if output, err := cmd.CombinedOutput(); err != nil {
		t.Fatalf("gentesting: go %s: %v\n%s", strings.Join(args, " "), err, truncate(output))
	}
}

var (
	modulePathsMu sync.Mutex
	modulePaths   = map[string]int{} // module path -> number of targets that used it
)

// uniqueModulePath returns a module path made from a test name.
// A second target in the same test gets a "-2" suffix, a third "-3", and so on.
func uniqueModulePath(testName string) string {
	base := modulePathPrefix + sanitizeModulePath(testName)

	modulePathsMu.Lock()
	modulePaths[base]++
	count := modulePaths[base]
	modulePathsMu.Unlock()

	if count == 1 {
		return base
	}

	return base + "-" + strconv.Itoa(count)
}

// sanitizeModulePath turns a test name into the elements of a module path.
// It keeps lower-case letters, digits, '-', '.' and '_', maps anything else to '-',
// and drops empty elements and dots at the edges of an element.
func sanitizeModulePath(name string) string {
	mapped := strings.Map(func(r rune) rune {
		switch {
		case r >= 'a' && r <= 'z', r >= '0' && r <= '9', r == '-', r == '.', r == '_', r == '/':
			return r
		case r >= 'A' && r <= 'Z':
			return r - 'A' + 'a'
		default:
			return '-'
		}
	}, name)

	elems := strings.Split(mapped, "/")
	kept := elems[:0]
	for _, elem := range elems {
		if elem = strings.Trim(elem, "."); elem != "" {
			kept = append(kept, elem)
		}
	}

	if len(kept) == 0 {
		return "target"
	}

	return strings.Join(kept, "/")
}
