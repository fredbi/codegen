// SPDX-FileCopyrightText: Copyright 2015-2025 go-swagger maintainers
// SPDX-License-Identifier: Apache-2.0

package target

import (
	"errors"
	"os"
	"os/exec"
	"path/filepath"
	"strconv"
	"strings"
	"sync"
	"testing"

	"github.com/go-openapi/codegen/gentesting/internal/errs"
	"github.com/go-openapi/codegen/gentesting/internal/modules"
	"github.com/go-openapi/codegen/gentesting/internal/options"
	"github.com/go-openapi/codegen/gentesting/internal/plugin"
	"github.com/go-openapi/codegen/gentesting/internal/sourcecheck"
	"github.com/go-openapi/codegen/gentesting/internal/symbols"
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
// It writes a go.mod with [Target.ModulePath] when the generator did not, calls [modules.PinHostVersions],
// then runs go mod tidy. Call it before t.Parallel. Options [options.WithEnv] and [options.WithWorkspace] apply to the go commands.
func (tg *Target) Prepare(t testing.TB, opts ...options.Option) {
	t.Helper()

	o := options.Apply(opts)

	if _, err := os.Stat(filepath.Join(tg.dir, "go.mod")); errors.Is(err, os.ErrNotExist) {
		tg.goCommand(t, o, "mod", "init", tg.modulePath)
	}

	if err := modules.PinHostVersions(tg.dir); err != nil {
		t.Fatalf("gentesting: %v", err)
	}

	tg.goCommand(t, o, "mod", "tidy")
}

// Build builds the packages of the target in a Go plugin and returns the driver over them.
//
// It skips the test where Go plugins are not supported, and fails it when the build fails.
// Call it after t.Parallel, so the builds of all tests run at once.
func (tg *Target) Build(t testing.TB, opts ...options.Option) *symbols.Driver {
	t.Helper()

	d, err := plugin.Build(t.Context(), tg.dir, opts...)
	if errors.Is(err, errs.ErrNotSupported) {
		t.Skip(err)
	}

	if err != nil {
		t.Fatalf("gentesting: %v", err)
	}

	return d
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

// ShouldVet runs go vet on the packages of the target, and fails t when vet reports a problem or does not run.
//
// go vet type-checks the code before it analyzes it, so ShouldVet also proves that the target compiles,
// on every platform and with no plugin. The failure lists the findings, sorted, with paths relative to [Target.Dir].
//
// [options.WithPatterns] selects the packages (default "./..."), [options.WithVetFlags] passes flags such as -printf=false,
// and [options.WithEnv] and [options.WithWorkspace] apply to the go command. ShouldVet returns true when vet passes.
func (tg *Target) ShouldVet(t testing.TB, opts ...options.Option) bool {
	t.Helper()

	o := options.Apply(opts)

	return sourcecheck.Vet(t, o.Run(tg.dir), o.VetFlags)
}

// ShouldLint runs golangci-lint on the target, and fails t when it reports an issue or does not run.
//
// It uses a configuration with the standard linters, or the file set by [options.WithLintConfig].
// Either way it writes a copy that forces settings for generated code:
//
//   - linters.exclusions.generated is "disable": golangci-lint skips files marked "Code generated ... DO NOT EDIT."
//     by default, and would check nothing;
//   - an exclusion rule drops gomoddirectives issues on go.mod, where [Target.Prepare] writes replace directives;
//   - run.relative-path-mode is "wd" unless set, so paths in the configuration are relative to [Target.Dir].
//
// It runs with --allow-parallel-runners, since every test lints its own target at the same time.
//
// When golangci-lint is not found, ShouldLint logs it and returns false without failing t,
// unless [options.WithLintRequired] is set or the CI environment variable is set.
// [options.WithPatterns] selects the packages, and [options.WithEnv] and [options.WithWorkspace] apply to the command.
// ShouldLint returns true when golangci-lint ran and reported nothing.
func (tg *Target) ShouldLint(t testing.TB, opts ...options.Option) bool {
	t.Helper()

	o := options.Apply(opts)

	return sourcecheck.Lint(t, o.Run(tg.dir), sourcecheck.LintOptions{
		Config: o.LintConfig, Binary: o.LintBinary, Required: o.LintRequired,
	})
}

// ShouldGoDoc checks the doc comments of the target's packages, and fails t when one is missing or breaks a rule.
//
// It parses the source and needs no build. [options.WithGoDocScope] selects the declarations ([sourcecheck.ExportedSymbols] by default),
// [options.WithGoDocRule] adds rules, and [options.WithPatterns] selects the packages. Test files are not checked.
// The failure lists the findings, sorted, with paths relative to [Target.Dir]. ShouldGoDoc returns true when
// every declaration in scope has a doc comment that passes the rules.
func (tg *Target) ShouldGoDoc(t testing.TB, opts ...options.Option) bool {
	t.Helper()

	o := options.Apply(opts)

	return sourcecheck.GoDoc(t, o.Run(tg.dir), o.DocScope, o.DocRules)
}

// goCommand runs a go command in the target directory and fails t when it fails.
func (tg *Target) goCommand(t testing.TB, o options.Options, args ...string) {
	t.Helper()

	cmd := exec.CommandContext(t.Context(), "go", args...)
	cmd.Dir = tg.dir
	cmd.Env = o.Environ()

	if output, err := cmd.CombinedOutput(); err != nil {
		t.Fatalf("gentesting: go %s: %v\n%s", strings.Join(args, " "), err, errs.Truncate(output))
	}
}
