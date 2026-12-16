// SPDX-FileCopyrightText: Copyright 2015-2025 go-swagger maintainers
// SPDX-License-Identifier: Apache-2.0

// Package gentesting tests generated Go code from the outside, through its exported API.
//
// [Build] loads the packages below a directory, compiles them into one Go plugin, opens it,
// and returns a [Driver]. The driver finds every exported constant, variable, type and function by import path
// and name, and returns it as an [Entry]: a [reflect.Type] and a [reflect.Value] from the generated code.
//
// An [Entry] describes its type ([Entry.Fields], [Entry.Methods], [Entry.IsOfType]) and works on its value
// ([Entry.Call], [Entry.Method], [Entry.Set], [Entry.DecodeJSON], [Entry.EncodeJSON]).
//
// A value from the plugin is a value of the real generated type. For a test the methods do not cover,
// [As] returns it as a type the test binary knows, usually an interface, and the test calls it in plain Go.
// [Entry.Value], [Entry.Type], [Symbol.Object] and [Package.Types] give the raw [reflect] and [go/types] views.
//
// A [Model] checks the contract of a generated model type: [Model.Accepts], [Model.Rejects], [Model.RoundTrips]
// and [Model.Marshals] decode a JSON document into a new value, call the [Validator], and encode it back.
// The validator and the [ErrorMatcher] values plug in what the generated code validates with,
// such as a Validate(strfmt.Registry) method and its error codes.
//
// A [Target] holds the code one test generates, as a module of its own.
// [Target.Prepare] pins and tidies it, [Target.ShouldVet] runs go vet on it, [Target.ShouldLint] runs golangci-lint,
// [Target.ShouldGoDoc] checks its doc comments, and [Target.Build] loads it.
// Generate and prepare before t.Parallel, check and build after it: go test runs every test up to t.Parallel
// before it resumes any, so the builds of all tests run at once.
//
// A plugin loads only when the packages it shares with the test binary have the same versions on both sides.
// [Target.Prepare] takes care of it. Without a [Target], call [PinHostVersions] before go mod tidy.
//
// The package also provides helpers to run go commands from tests: [GoModInit], [GoModTidy], [GoBuild].
//
// # Layout
//
// The implementation lives in internal packages, and this package re-exports it: [Driver], [Package], [Entry],
// [Model], [Type], [Exports] and [Target] are type aliases. go doc and pkg.go.dev list their methods on the pages
// of gentesting/internal/symbols, gentesting/internal/contracts and gentesting/internal/target.
//
// # Usage
//
//	d, err := gentesting.Build(t.Context(), "./gen", gentesting.WithPatterns("./models/..."))
//	require.NoError(t, err)
//
//	models, ok := d.Package("example.com/gen/models")
//	require.True(t, ok)
//
//	pet, ok := models.Type("Pet")
//	require.True(t, ok)
//	name, ok := pet.Field("Name")
//	require.True(t, ok)
//	require.True(t, name.IsOfType("string"))
//
//	require.NoError(t, pet.DecodeJSON([]byte(`{"name":"rex"}`)))
//	v, ok := gentesting.As[interface{ Validate(strfmt.Registry) error }](pet)
//	require.True(t, ok)
//	require.NoError(t, v.Validate(strfmt.Default))
//
// # Known limitations
//
// Go plugins work on linux, darwin and freebsd, with cgo enabled. [Build] returns [ErrNotSupported] elsewhere.
//
// A plugin stays loaded until the process exits. A second plugin that holds a package already loaded under the same
// import path, but with different content, does not load: give every generated package its own import path
// within one test binary.
package gentesting
