// SPDX-FileCopyrightText: Copyright 2015-2025 go-swagger maintainers
// SPDX-License-Identifier: Apache-2.0

package gentesting

import (
	"testing"

	"github.com/go-openapi/codegen/gentesting/internal/target"
)

// Target is a directory for the code one test generates, as a Go module with its own go.mod.
//
// A test creates it with [NewTarget], generates code into its directory under its module path, and calls Prepare.
// It then calls t.Parallel, so the checks of all tests run after every test has generated its code:
// ShouldVet, ShouldLint and ShouldGoDoc on the source, Build to load the packages.
// See [target.Target] for its methods.
type Target = target.Target

// NewTarget returns a new, empty target for the test t.
//
// The directory lives under t.ArtifactDir: go test removes it when the test ends,
// and keeps it under the output directory when run with -artifacts.
// The module path derives from the test name, and is unique within the test binary:
// a Go plugin does not load a package whose import path is already loaded with other content.
func NewTarget(t testing.TB) *Target { return target.NewTarget(t) }
