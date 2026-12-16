// SPDX-FileCopyrightText: Copyright 2015-2025 go-swagger maintainers
// SPDX-License-Identifier: Apache-2.0

// Package contracts checks what generated code does through its exported API, on the values of a loaded package.
//
// [Model] checks a model type: the JSON documents it accepts and rejects, and its round trip.
// [Type] checks the methods of a type, and the fields and tags of a struct. [Exports] checks the exported symbols
// of a package, their types and their values, enums included.
//
// The contracts depend on [symbols.Package] and [symbols.Entry] only, whatever backend loaded them.
package contracts
