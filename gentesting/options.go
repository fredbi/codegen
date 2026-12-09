// SPDX-FileCopyrightText: Copyright 2015-2025 go-swagger maintainers
// SPDX-License-Identifier: Apache-2.0

package gentesting

import "os"

// Option configures [Build] and the go commands of a [Target].
type Option func(*options)

type options struct {
	patterns     []string
	env          []string
	buildFlags   []string
	vetFlags     []string
	docScope     GoDocScope
	docRules     []DocRule
	lintConfig   string
	lintBinary   string
	lintRequired bool
	workspace    bool
}

func applyOptions(opts []Option) options {
	o := options{
		patterns: []string{"./..."},
	}
	for _, apply := range opts {
		apply(&o)
	}

	return o
}

// environ returns the environment of the go commands: the process environment,
// GOWORK=off unless [WithWorkspace] is set, then the variables from [WithEnv].
func (o options) environ() []string {
	env := os.Environ()
	if !o.workspace {
		env = append(env, "GOWORK=off")
	}

	return append(env, o.env...)
}

// WithPatterns sets the package patterns to load, relative to the directory passed to [Build].
//
// The default is "./...". Packages named main are skipped.
func WithPatterns(patterns ...string) Option {
	return func(o *options) {
		if len(patterns) > 0 {
			o.patterns = patterns
		}
	}
}

// WithEnv adds environment variables, as "KEY=value", to the go commands [Build] runs.
//
// They come last, so they override the process environment.
func WithEnv(env ...string) Option {
	return func(o *options) {
		o.env = append(o.env, env...)
	}
}

// WithBuildFlags adds flags to the go build command that compiles the plugin.
//
// [Build] already passes the flags a plugin must share with the test binary,
// such as -race, read from the binary's build information.
func WithBuildFlags(flags ...string) Option {
	return func(o *options) {
		o.buildFlags = append(o.buildFlags, flags...)
	}
}

// WithVetFlags adds flags to the go vet command [Target.ShouldVet] runs, such as -printf=false.
func WithVetFlags(flags ...string) Option {
	return func(o *options) {
		o.vetFlags = append(o.vetFlags, flags...)
	}
}

// WithWorkspace lets the go commands use a go.work file.
//
// By default they run with GOWORK=off, so a workspace above the generated code does not change what is built.
func WithWorkspace() Option {
	return func(o *options) {
		o.workspace = true
	}
}
