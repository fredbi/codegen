// SPDX-FileCopyrightText: Copyright 2015-2025 go-swagger maintainers
// SPDX-License-Identifier: Apache-2.0

package gentesting

// Error is a string that implements error, so a sentinel below can be a constant.
type Error string

func (e Error) Error() string { return string(e) }

const (
	// ErrGenTesting matches every error [Build] returns.
	ErrGenTesting Error = "gentesting"

	// ErrNotSupported is returned by [Build] when the platform or the test binary cannot load Go plugins.
	ErrNotSupported Error = "go plugins are not supported"
)
