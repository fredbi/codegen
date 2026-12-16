// SPDX-FileCopyrightText: Copyright 2015-2025 go-swagger maintainers
// SPDX-License-Identifier: Apache-2.0

// Package options holds the options of the plugin backend and of the source checks, shared by both.
package options

import (
	"os"

	"github.com/go-openapi/codegen/gentesting/internal/sourcecheck"
)

// Option sets one field of [Options].
type Option func(*Options)

// Options configures a build and the go commands of a target.
type Options struct {
	Patterns     []string
	Env          []string
	BuildFlags   []string
	VetFlags     []string
	DocScope     sourcecheck.GoDocScope
	DocRules     []sourcecheck.DocRule
	LintConfig   string
	LintBinary   string
	LintRequired bool
	Workspace    bool
}

// Apply returns the options set by opts, over the defaults: the patterns are "./...".
func Apply(opts []Option) Options {
	o := Options{
		Patterns: []string{"./..."},
	}

	for _, apply := range opts {
		apply(&o)
	}

	return o
}

// Environ returns the environment of the go commands: the process environment,
// GOWORK=off unless Workspace is set, then Env.
func (o Options) Environ() []string {
	env := os.Environ()
	if !o.Workspace {
		env = append(env, "GOWORK=off")
	}

	return append(env, o.Env...)
}

// Run returns what the source checks need to run in dir.
func (o Options) Run(dir string) sourcecheck.Run {
	return sourcecheck.Run{Dir: dir, Patterns: o.Patterns, Env: o.Environ()}
}

// WithPatterns sets Patterns, unless patterns is empty.
func WithPatterns(patterns ...string) Option {
	return func(o *Options) {
		if len(patterns) > 0 {
			o.Patterns = patterns
		}
	}
}

// WithEnv adds to Env.
func WithEnv(env ...string) Option {
	return func(o *Options) { o.Env = append(o.Env, env...) }
}

// WithBuildFlags adds to BuildFlags.
func WithBuildFlags(flags ...string) Option {
	return func(o *Options) { o.BuildFlags = append(o.BuildFlags, flags...) }
}

// WithVetFlags adds to VetFlags.
func WithVetFlags(flags ...string) Option {
	return func(o *Options) { o.VetFlags = append(o.VetFlags, flags...) }
}

// WithWorkspace sets Workspace.
func WithWorkspace() Option {
	return func(o *Options) { o.Workspace = true }
}

// WithGoDocScope sets DocScope.
func WithGoDocScope(scope sourcecheck.GoDocScope) Option {
	return func(o *Options) { o.DocScope = scope }
}

// WithGoDocRule adds to DocRules.
func WithGoDocRule(rules ...sourcecheck.DocRule) Option {
	return func(o *Options) { o.DocRules = append(o.DocRules, rules...) }
}

// WithLintConfig sets LintConfig.
func WithLintConfig(path string) Option {
	return func(o *Options) { o.LintConfig = path }
}

// WithLintBinary sets LintBinary.
func WithLintBinary(path string) Option {
	return func(o *Options) { o.LintBinary = path }
}

// WithLintRequired sets LintRequired.
func WithLintRequired() Option {
	return func(o *Options) { o.LintRequired = true }
}
