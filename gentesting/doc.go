// SPDX-FileCopyrightText: Copyright 2015-2025 go-swagger maintainers
// SPDX-License-Identifier: Apache-2.0

// Package gentesting tests generated Go code from the outside, through its exported API.
//
// [Build] loads the packages below a directory, compiles them into one Go plugin, opens it,
// and returns a [Driver]. The driver finds every exported constant, variable, type and function by import path
// and name, and returns it as an [Entry]: a [reflect.Type] and a [reflect.Value] from the generated code.
//
// A value from the plugin is a value of the real generated type, so a test can assert it to an interface the test
// binary knows, such as [encoding/json.Marshaler], and call it directly.
//
// A plugin loads only when the packages it shares with the test binary have the same versions on both sides.
// When the generated code has its own go.mod, call [PinHostVersions] before go mod tidy.
//
// The package also provides helpers to run go commands from tests: [GoModInit], [GoModTidy], [GoBuild].
//
// # Usage
//
//	d, err := gentesting.Build(t.Context(), "./gen", gentesting.WithPatterns("./models/..."))
//	require.NoError(t, err)
//
//	models, ok := d.Package("example.com/gen/models")
//	require.True(t, ok)
//
//	model, ok := models.Type("Pet")
//	require.True(t, ok)
//	require.True(t, model.HasField("Name"))
//
// # Known limitations
//
// Go plugins work on linux, darwin and freebsd, with cgo enabled. [Build] returns [ErrNotSupported] elsewhere.
//
// A plugin stays loaded until the process exits. A second plugin that holds a package already loaded under the same
// import path, but with different content, does not load: give every generated package its own import path
// within one test binary.
package gentesting
