// SPDX-FileCopyrightText: Copyright 2015-2025 go-swagger maintainers
// SPDX-License-Identifier: Apache-2.0

// Package errs holds the sentinel errors of gentesting and its backends.
package errs

// Error is a string that implements error, so a sentinel below can be a constant.
type Error string

func (e Error) Error() string { return string(e) }

const (
	// ErrGenTesting matches every error of the driver and its backends.
	ErrGenTesting Error = "gentesting"

	// ErrNotSupported is returned by a backend when the platform or the test binary cannot load Go plugins.
	ErrNotSupported Error = "go plugins are not supported"
)

// MaxOutput caps the output of a command kept in an error, in bytes.
const MaxOutput = 4096

// Truncate caps output at [MaxOutput] bytes, followed by "...". It does not modify output.
func Truncate(output []byte) []byte {
	if len(output) <= MaxOutput {
		return output
	}

	return append(output[:MaxOutput:MaxOutput], "..."...)
}
