// SPDX-FileCopyrightText: Copyright 2015-2025 go-swagger maintainers
// SPDX-License-Identifier: Apache-2.0

package gentesting

import (
	"encoding/json"
	"errors"
	"fmt"
	"reflect"
	"strconv"
	"strings"
	"testing"
)

// Validator validates a decoded value. It returns nil when the value is valid.
//
// The model contract calls it after decoding. Reach the value with [As], for instance to call a generated
// Validate method.
type Validator func(value Entry) error

// ErrorMatcher checks the error of a rejected document.
//
// Match returns nil when err matches, otherwise an error describing the mismatch.
// String describes what the matcher expects, for failure messages.
type ErrorMatcher interface {
	Match(err error) error
	String() string
}

// Stage is the step of the model contract that rejected a document.
type Stage uint8

// Stages of the model contract.
const (
	StageDecode Stage = iota + 1
	StageValidate
)

func (s Stage) String() string {
	switch s {
	case StageDecode:
		return "decode"
	case StageValidate:
		return "validate"
	default:
		return "stage(" + strconv.FormatUint(uint64(s), 10) + ")"
	}
}

// RejectError is the error [Model.Rejects] passes to its matchers: the stage that failed and its error.
type RejectError struct {
	Stage Stage
	Err   error
}

func (e *RejectError) Error() string { return e.Stage.String() + ": " + e.Err.Error() }

func (e *RejectError) Unwrap() error { return e.Err }

// ModelOption configures a [Model].
type ModelOption func(*Model)

// WithValidator sets the validator the contract calls after decoding. Without it, the contract only decodes.
func WithValidator(v Validator) ModelOption {
	return func(m *Model) {
		m.validate = v
	}
}

// Model checks the contract of a generated model type: it decodes JSON, validates, and encodes JSON.
//
// Every assertion takes the test it reports to, so one Model serves several subtests.
// It starts from a new zero value of the type, reports a failure with t.Errorf naming the type and the document,
// and returns false; it returns true when the contract holds.
type Model struct {
	entry    Entry
	validate Validator
}

// NewModel returns the contract of the type entry.
//
// Every assertion fails when entry is not a type with a value, such as a function or an empty [Entry].
func NewModel(entry Entry, opts ...ModelOption) *Model {
	m := &Model{entry: entry}
	for _, apply := range opts {
		apply(m)
	}

	return m
}

// Accepts checks that doc decodes, and that the validator accepts the result.
func (m *Model) Accepts(t testing.TB, doc string) bool {
	t.Helper()

	if !m.isType(t) {
		return false
	}

	if _, err := m.check(doc); err != nil {
		t.Errorf("%s should accept %s: %v", m.entry.symbol, doc, err)

		return false
	}

	return true
}

// Rejects checks that decoding or validating doc fails, and that every matcher matches the error.
//
// Matchers receive a [*RejectError]: use [AtDecode] or [AtValidate] to require a stage.
func (m *Model) Rejects(t testing.TB, doc string, matchers ...ErrorMatcher) bool {
	t.Helper()

	if !m.isType(t) {
		return false
	}

	_, err := m.check(doc)
	if err == nil {
		t.Errorf("%s should reject %s: it decoded and validated", m.entry.symbol, doc)

		return false
	}

	var mismatches []string
	for _, matcher := range matchers {
		if mismatch := matcher.Match(err); mismatch != nil {
			mismatches = append(mismatches, matcher.String()+": "+mismatch.Error())
		}
	}

	if len(mismatches) > 0 {
		t.Errorf("%s should reject %s as expected, got %v\n%s",
			m.entry.symbol, doc, err, strings.Join(mismatches, "\n"))

		return false
	}

	return true
}

// RoundTrips checks that doc decodes, validates, and encodes back to the same JSON.
//
// JSON documents compare as values: key order and spacing do not matter.
func (m *Model) RoundTrips(t testing.TB, doc string) bool {
	t.Helper()

	return m.marshals(t, doc, doc, "round trip")
}

// Marshals checks that doc decodes, validates, and encodes to want.
//
// Use it when the encoded document differs from the input on purpose: defaults, a discriminator, omitted fields.
func (m *Model) Marshals(t testing.TB, doc, want string) bool {
	t.Helper()

	return m.marshals(t, doc, want, "marshal")
}

func (m *Model) marshals(t testing.TB, doc, want, what string) bool {
	t.Helper()

	if !m.isType(t) {
		return false
	}

	value, err := m.check(doc)
	if err != nil {
		t.Errorf("%s %s of %s: %v", m.entry.symbol, what, doc, err)

		return false
	}

	got, err := value.EncodeJSON()
	if err != nil {
		t.Errorf("%s %s of %s: %v", m.entry.symbol, what, doc, err)

		return false
	}

	equal, err := jsonEqual(want, got)
	if err != nil {
		t.Errorf("%s %s of %s: %v", m.entry.symbol, what, doc, err)

		return false
	}

	if !equal {
		t.Errorf("%s %s of %s:\nwant %s\ngot  %s", m.entry.symbol, what, doc, want, got)

		return false
	}

	return true
}

// isType fails t when the entry of the model is not a type with a value.
func (m *Model) isType(t testing.TB) bool {
	t.Helper()

	if m.entry.symbol.Kind != SymbolType || !m.entry.IsValid() {
		t.Errorf("gentesting: %s is not a type with a value", m.entry.symbol)

		return false
	}

	return true
}

// check decodes doc into a new value, then validates it.
func (m *Model) check(doc string) (Entry, error) {
	value := m.entry.New()
	if err := json.Unmarshal([]byte(doc), value.rvalue.Addr().Interface()); err != nil {
		return value, &RejectError{Stage: StageDecode, Err: err}
	}

	if m.validate != nil {
		if err := m.validate(value); err != nil {
			return value, &RejectError{Stage: StageValidate, Err: err}
		}
	}

	return value, nil
}

// jsonEqual reports whether two JSON documents hold the same value.
func jsonEqual(want string, got []byte) (bool, error) {
	var w, g any
	if err := unmarshalNumbers([]byte(want), &w); err != nil {
		return false, fmt.Errorf("expected document: %w", err)
	}

	if err := unmarshalNumbers(got, &g); err != nil {
		return false, fmt.Errorf("encoded document: %w", err)
	}

	return reflect.DeepEqual(w, g), nil
}

func unmarshalNumbers(data []byte, v any) error {
	dec := json.NewDecoder(strings.NewReader(string(data)))
	dec.UseNumber()

	return dec.Decode(v)
}

// AtDecode matches an error from decoding.
func AtDecode() ErrorMatcher { return stageMatcher(StageDecode) }

// AtValidate matches an error from the validator.
func AtValidate() ErrorMatcher { return stageMatcher(StageValidate) }

type stageMatcher Stage

func (s stageMatcher) Match(err error) error {
	var r *RejectError
	if !errors.As(err, &r) {
		return errors.New("no stage recorded")
	}

	if r.Stage != Stage(s) {
		return fmt.Errorf("rejected at %s", r.Stage)
	}

	return nil
}

func (s stageMatcher) String() string { return "at " + Stage(s).String() }

// ErrorContains matches an error whose message contains substr.
func ErrorContains(substr string) ErrorMatcher { return containsMatcher(substr) }

type containsMatcher string

func (c containsMatcher) Match(err error) error {
	if !strings.Contains(err.Error(), string(c)) {
		return errors.New("message does not contain it")
	}

	return nil
}

func (c containsMatcher) String() string { return fmt.Sprintf("error containing %q", string(c)) }

// ErrorIs matches an error that wraps target, as [errors.Is] does.
func ErrorIs(target error) ErrorMatcher { return isMatcher{target: target} }

type isMatcher struct{ target error }

func (i isMatcher) Match(err error) error {
	if !errors.Is(err, i.target) {
		return errors.New("not in the error chain")
	}

	return nil
}

func (i isMatcher) String() string { return fmt.Sprintf("error is %q", i.target) }
