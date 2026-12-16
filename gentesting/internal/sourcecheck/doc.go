// SPDX-FileCopyrightText: Copyright 2015-2025 go-swagger maintainers
// SPDX-License-Identifier: Apache-2.0

// Package sourcecheck checks the source of generated code, with no build: [Vet] runs go vet, [Lint] runs
// golangci-lint with a configuration for generated code, and [GoDoc] checks doc comments against [DocRule] values.
//
// Each check takes a [Run] and fails the test with the findings, sorted, with paths relative to [Run.Dir].
package sourcecheck
