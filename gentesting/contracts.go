// SPDX-FileCopyrightText: Copyright 2015-2025 go-swagger maintainers
// SPDX-License-Identifier: Apache-2.0

package gentesting

import (
	"net/http"
	"reflect"
	"testing"

	"github.com/go-openapi/codegen/gentesting/internal/contracts"
	"github.com/go-openapi/testify/v2/assert"
)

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

type (
	// Request is an HTTP request as plain data: what a test sends to a server, or expects a client to send.
	// An empty field is not checked. See [contracts.Request] for the matching rules.
	Request = contracts.Request

	// Response is an HTTP response as plain data: what a test expects from a server, or replies to a client.
	// Status 0 and an empty Body are not checked.
	Response = contracts.Response

	// Recorded is an HTTP request or response as it went on the wire.
	Recorded = contracts.Recorded

	// Recorder is an HTTP server that records the requests it receives and replies with a canned [Response].
	// See [contracts.Recorder] for its methods.
	Recorder = contracts.Recorder

	// Stub is a function of a generated func type that records its calls, such as the handler of a server
	// operation. See [contracts.Stub] for its methods.
	Stub = contracts.Stub

	// Server checks the contract of a generated server: the response to a request, the params an operation
	// handler gets, and the requests it refuses. See [contracts.Server] for its methods.
	Server = contracts.Server

	// Call is one call of a [Stub]: its name and its arguments.
	Call = contracts.Call

	// Exchange is a request served by a [Server]: the response, and the stub calls the request made.
	Exchange = contracts.Exchange

	// RefusedError is the error [Server.Refuses] passes to its matchers: the status and body of the response.
	RefusedError = contracts.RefusedError
)

// NewRecorder starts a [Recorder] that replies with an empty 200 response. The test closes it when it ends.
func NewRecorder(t testing.TB) *Recorder { return contracts.NewRecorder(t) }

// NewStub returns a [Stub] named name of the func type funcType. reply returns the results of each call,
// one per result of funcType, from the arguments.
func NewStub(name string, funcType reflect.Type, reply func(args []Entry) []reflect.Value) *Stub {
	return contracts.NewStub(name, funcType, reply)
}

// NewServer returns the contract of the handler h, whose operations call stubs.
func NewServer(h http.Handler, stubs ...*Stub) *Server { return contracts.NewServer(h, stubs...) }

// AssertFields checks the fields of the struct entry, or of the struct it points to, and fails t once for each
// field that differs from want. Each value is converted to the type of its field as for [Exports.ConstEquals],
// and compared with the value a pointer field points to; nil wants a nil pointer.
func AssertFields(t assert.T, entry Entry, want map[string]any) bool {
	return contracts.AssertFields(t, entry, want)
}
