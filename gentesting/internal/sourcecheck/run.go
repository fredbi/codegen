// SPDX-FileCopyrightText: Copyright 2015-2025 go-swagger maintainers
// SPDX-License-Identifier: Apache-2.0

package sourcecheck

// Run is what every check needs: the module directory, the package patterns, and the environment of the commands.
type Run struct {
	Dir      string
	Patterns []string
	Env      []string
}
