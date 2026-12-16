// SPDX-FileCopyrightText: Copyright 2015-2025 go-swagger maintainers
// SPDX-License-Identifier: Apache-2.0

package gentesting

import "github.com/go-openapi/codegen/gentesting/internal/contracts"

type (
	// Model checks the contract of a generated model type: it decodes JSON, validates, and encodes JSON.
	// It embeds [Type]. See [contracts.Model] for its methods.
	Model = contracts.Model

	// ModelOption configures a [Model].
	ModelOption = contracts.ModelOption

	// Validator validates a decoded value. It returns nil when the value is valid.
	//
	// The model contract calls it after decoding. Reach the value with [As], for instance to call a generated
	// Validate method.
	Validator = contracts.Validator

	// ErrorMatcher checks the error of a rejected document.
	//
	// Match returns nil when err matches, otherwise an error describing the mismatch.
	// String describes what the matcher expects, for failure messages.
	ErrorMatcher = contracts.ErrorMatcher

	// Stage is the step of the model contract that rejected a document.
	Stage = contracts.Stage

	// RejectError is the error [Model.Rejects] passes to its matchers: the stage that failed and its error.
	RejectError = contracts.RejectError

	// Type checks the exported methods of a generated type, and the fields and tags of a struct.
	// See [contracts.Type] for its methods.
	Type = contracts.Type

	// MethodOption configures [Type.HasMethod] and [Type.Implements].
	MethodOption = contracts.MethodOption

	// Exports checks the exported symbols of a generated package: which types, constants, variables and functions
	// it declares, their types and their values. See [contracts.Exports] for its methods.
	Exports = contracts.Exports
)

// Stages of the model contract.
const (
	StageDecode   = contracts.StageDecode
	StageValidate = contracts.StageValidate
)

// NewModel returns the contract of the type entry.
//
// Every assertion fails when entry is not a type with a value, such as a function or an empty [Entry].
func NewModel(entry Entry, opts ...ModelOption) *Model { return contracts.NewModel(entry, opts...) }

// WithValidator sets the validator the contract calls after decoding. Without it, the contract only decodes.
func WithValidator(v Validator) ModelOption { return contracts.WithValidator(v) }

// AtDecode matches an error from decoding.
func AtDecode() ErrorMatcher { return contracts.AtDecode() }

// AtValidate matches an error from the validator.
func AtValidate() ErrorMatcher { return contracts.AtValidate() }

// ErrorContains matches an error whose message contains substr.
func ErrorContains(substr string) ErrorMatcher { return contracts.ErrorContains(substr) }

// ErrorIs matches an error that wraps target, as [errors.Is] does.
func ErrorIs(target error) ErrorMatcher { return contracts.ErrorIs(target) }

// NewType returns the checks of the type entry, such as one from [Package.Type].
//
// Every assertion fails when entry is not a type with a value.
func NewType(entry Entry) *Type { return contracts.NewType(entry) }

// ByValue requires the method on the type itself, not only on a pointer to it.
//
// Without it, a method with a value or a pointer receiver passes.
// Use it when the value type must carry the method, such as a String method on an enum type.
func ByValue() MethodOption { return contracts.ByValue() }

// NewExports returns the checks of the exported symbols of pkg.
func NewExports(pkg *Package) *Exports { return contracts.NewExports(pkg) }
