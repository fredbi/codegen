// SPDX-FileCopyrightText: Copyright 2015-2025 go-swagger maintainers
// SPDX-License-Identifier: Apache-2.0

// Package symbols holds the loaded packages of generated code and their exported symbols, whatever backend loaded them.
//
// A backend builds each [Package] with [NewPackage], sets the values of its symbols with [Package.SetValues],
// and returns a [Driver] from [NewDriver]. An [Entry] gives the type and value of one symbol, or of a value
// reached from it.
package symbols
