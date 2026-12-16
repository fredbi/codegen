// SPDX-FileCopyrightText: Copyright 2015-2025 go-swagger maintainers
// SPDX-License-Identifier: Apache-2.0

// Package plugin loads generated packages through a Go plugin, the main backend of gentesting.
//
// [Build] type-checks the packages, writes a bootstrap main package that re-exports every exported symbol,
// builds it with -buildmode=plugin and the flags of the test binary, opens it, and fills a [symbols.Driver].
package plugin
