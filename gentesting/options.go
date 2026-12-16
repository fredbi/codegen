// SPDX-FileCopyrightText: Copyright 2015-2025 go-swagger maintainers
// SPDX-License-Identifier: Apache-2.0

package gentesting

import (
	"github.com/go-openapi/codegen/gentesting/internal/options"
	"github.com/go-openapi/codegen/gentesting/internal/sourcecheck"
)

// Option configures [Build] and the go commands of a [Target].
type Option = options.Option

// WithPatterns sets the package patterns to load, relative to the directory passed to [Build].
//
// The default is "./...". Packages named main are skipped.
func WithPatterns(patterns ...string) Option { return options.WithPatterns(patterns...) }

// WithEnv adds environment variables, as "KEY=value", to the go commands [Build] runs.
//
// They come last, so they override the process environment.
func WithEnv(env ...string) Option { return options.WithEnv(env...) }

// WithBuildFlags adds flags to the go build command that compiles the plugin.
//
// [Build] already passes the flags a plugin must share with the test binary,
// such as -race, read from the binary's build information.
func WithBuildFlags(flags ...string) Option { return options.WithBuildFlags(flags...) }

// WithVetFlags adds flags to the go vet command [Target.ShouldVet] runs, such as -printf=false.
func WithVetFlags(flags ...string) Option { return options.WithVetFlags(flags...) }

// WithWorkspace lets the go commands use a go.work file.
//
// By default they run with GOWORK=off, so a workspace above the generated code does not change what is built.
func WithWorkspace() Option { return options.WithWorkspace() }

// WithGoDocScope sets the declarations [Target.ShouldGoDoc] checks. The default is [ExportedSymbols].
func WithGoDocScope(scope GoDocScope) Option { return options.WithGoDocScope(scope) }

// WithGoDocRule adds rules [Target.ShouldGoDoc] applies to every documented declaration, such as [StartsWithName].
func WithGoDocRule(rules ...DocRule) Option { return options.WithGoDocRule(rules...) }

// WithLintConfig sets the golangci-lint configuration [Target.ShouldLint] uses, a YAML or JSON file.
//
// ShouldLint does not use the file as it is: see [Target.ShouldLint] for the settings it forces.
func WithLintConfig(path string) Option { return options.WithLintConfig(path) }

// WithLintBinary sets the golangci-lint binary [Target.ShouldLint] runs. The default is golangci-lint on PATH.
func WithLintBinary(path string) Option { return options.WithLintBinary(path) }

// WithLintRequired makes [Target.ShouldLint] fail when it cannot find golangci-lint.
// Without it, a missing binary fails only when the CI environment variable is set.
func WithLintRequired() Option { return options.WithLintRequired() }

type (
	// GoDocScope selects the declarations [Target.ShouldGoDoc] checks. Combine scopes with |.
	GoDocScope = sourcecheck.GoDocScope

	// DocSubject is a declaration [Target.ShouldGoDoc] checks, with its doc comment. See [sourcecheck.DocSubject].
	DocSubject = sourcecheck.DocSubject

	// DocRule checks the doc comment of a documented declaration, and returns an error describing what is wrong.
	DocRule = sourcecheck.DocRule
)

// Scopes of [Target.ShouldGoDoc].
const (
	// ExportedSymbols covers exported types, functions, constants, variables, and the methods of exported types.
	ExportedSymbols = sourcecheck.ExportedSymbols

	// ExportedFields covers the exported fields of exported struct types. A trailing comment counts as a doc.
	ExportedFields = sourcecheck.ExportedFields
)

// StartsWithName requires a doc comment to start with the name it documents, as godoc convention asks:
// "Name ..." or "A Name ...", with "An" and "The" also allowed. A doc shared by a group of declarations is exempt.
func StartsWithName(s DocSubject) error { return sourcecheck.StartsWithName(s) }
