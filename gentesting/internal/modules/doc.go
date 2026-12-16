// SPDX-FileCopyrightText: Copyright 2015-2025 go-swagger maintainers
// SPDX-License-Identifier: Apache-2.0

// Package modules aligns the go.mod of generated code with the module versions the test binary links.
//
// [PinHostVersions] writes the pins before go mod tidy. [VersionHint] explains a plugin that fails to load
// because a package has another version than in the test binary.
package modules
