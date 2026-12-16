// SPDX-FileCopyrightText: Copyright 2015-2025 go-swagger maintainers
// SPDX-License-Identifier: Apache-2.0

// Package typeutil writes and matches type names, and converts expected values to the type of a generated symbol.
//
// [TypeString] writes a [reflect.Type] as go/types does, with full package paths. [MatchesType] also accepts
// the types of the package under test written with their bare name. [ConvertWant] converts a value without loss,
// and [EqualValues] compares two values of one type.
package typeutil
