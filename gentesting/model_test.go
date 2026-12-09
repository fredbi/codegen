// SPDX-FileCopyrightText: Copyright 2015-2025 go-swagger maintainers
// SPDX-License-Identifier: Apache-2.0

package gentesting_test

import (
	"context"
	"errors"
	"fmt"
	"strings"
	"sync"
	"testing"

	"github.com/go-openapi/codegen/gentesting"
	"github.com/go-openapi/testify/v2/assert"
	"github.com/go-openapi/testify/v2/require"
)

// recorder records Errorf and Fatalf instead of failing, so a test can check the messages of failures it provokes.
type recorder struct {
	*testing.T

	mu   sync.Mutex
	msgs []string
}

func (r *recorder) Errorf(format string, args ...any) { r.recordf(format, args...) }
func (r *recorder) Fatalf(format string, args ...any) { r.recordf(format, args...) }

func (r *recorder) recordf(format string, args ...any) {
	r.mu.Lock()
	defer r.mu.Unlock()

	r.msgs = append(r.msgs, fmt.Sprintf(format, args...))
}

func (r *recorder) text() string {
	r.mu.Lock()
	defer r.mu.Unlock()

	return strings.Join(r.msgs, "\n")
}

// validateCtx calls the fixture's Validate(context.Context).
func validateCtx(e gentesting.Entry) error {
	v, ok := gentesting.As[interface{ Validate(context.Context) error }](e)
	if !ok {
		return errors.New("no Validate method")
	}

	return v.Validate(context.Background())
}

func TestModelContract(t *testing.T) {
	pkg := generatedPackage(t)
	entry := lookup(t, pkg, "Model")
	m := gentesting.NewModel(entry, gentesting.WithValidator(validateCtx))

	const full = `{"a":[1,2],"b":"x","d":{"X":0,"Y":{"Z":""},"XY":""}}`

	t.Run("holds", func(t *testing.T) {
		assert.True(t, m.Accepts(t, `{"b":"x"}`))
		assert.True(t, m.Rejects(t, `{}`, gentesting.AtValidate(), gentesting.ErrorContains("b is required")))
		assert.True(t, m.Rejects(t, `{"a":"not an array"}`, gentesting.AtDecode()))
		assert.True(t, m.RoundTrips(t, full))
		assert.True(t, m.Marshals(t, `{"b":"x"}`, `{"b":"x","d":{"X":0,"Y":{"Z":""},"XY":""}}`))
	})

	t.Run("every assertion starts from a new value", func(t *testing.T) {
		assert.True(t, m.Accepts(t, `{"b":"x"}`))
		assert.True(t, m.Rejects(t, `{}`), "b from the previous document is gone")
	})

	t.Run("without a validator, it only decodes", func(t *testing.T) {
		decodeOnly := gentesting.NewModel(entry)
		assert.True(t, decodeOnly.Accepts(t, `{}`))
		assert.True(t, decodeOnly.Rejects(t, `[]`, gentesting.AtDecode()))
	})

	t.Run("custom validator and ErrorIs", func(t *testing.T) {
		sentinel := errors.New("sentinel")
		custom := gentesting.NewModel(entry, gentesting.WithValidator(func(gentesting.Entry) error {
			return fmt.Errorf("wrapped: %w", sentinel)
		}))
		assert.True(t, custom.Rejects(t, `{}`, gentesting.ErrorIs(sentinel), gentesting.AtValidate()))
	})

	t.Run("failures are reported", func(t *testing.T) {
		for _, tc := range []struct {
			name  string
			check func(testing.TB, *gentesting.Model) bool
			want  []string
		}{
			{"accepts, validation fails", func(t testing.TB, m *gentesting.Model) bool { return m.Accepts(t, `{}`) },
				[]string{generated + ".Model should accept {}", "validate: b is required"}},
			{"accepts, decoding fails", func(t testing.TB, m *gentesting.Model) bool { return m.Accepts(t, `{"a":"x"}`) },
				[]string{"decode: json: cannot unmarshal"}},
			{"rejects, but it holds", func(t testing.TB, m *gentesting.Model) bool { return m.Rejects(t, `{"b":"x"}`) },
				[]string{`should reject {"b":"x"}: it decoded and validated`}},
			{"rejects at the wrong stage", func(t testing.TB, m *gentesting.Model) bool {
				return m.Rejects(t, `{"a":"x"}`, gentesting.AtValidate(), gentesting.ErrorContains("nope"))
			}, []string{"at validate: rejected at decode", `error containing "nope": message does not contain it`}},
			{"round trip differs", func(t testing.TB, m *gentesting.Model) bool { return m.RoundTrips(t, `{"b":"x"}`) },
				[]string{`round trip of {"b":"x"}:`, `want {"b":"x"}`, `got  {"b":"x","d":`}},
			{"round trip of an invalid document", func(t testing.TB, m *gentesting.Model) bool { return m.RoundTrips(t, `{}`) },
				[]string{"round trip of {}: validate: b is required"}},
			{"unreadable expected document", func(t testing.TB, m *gentesting.Model) bool { return m.Marshals(t, `{"b":"x"}`, `{`) },
				[]string{"expected document"}},
			{"ErrorIs mismatch", func(t testing.TB, m *gentesting.Model) bool {
				return m.Rejects(t, `{}`, gentesting.ErrorIs(context.Canceled))
			},
				[]string{`error is "context canceled": not in the error chain`}},
		} {
			t.Run(tc.name, func(t *testing.T) {
				rec := &recorder{T: t}
				assert.False(t, tc.check(rec, m), "one Model serves every subtest")
				for _, want := range tc.want {
					assert.Contains(t, rec.text(), want)
				}
			})
		}
	})

	t.Run("not a type", func(t *testing.T) {
		rec := &recorder{T: t}
		notType := gentesting.NewModel(lookup(t, pkg, "Sum"))
		assert.False(t, notType.Accepts(rec, `{}`))
		assert.False(t, notType.Rejects(rec, `{}`), "a function is not a rejecting model")
		assert.False(t, notType.RoundTrips(rec, `{}`))
		assert.Contains(t, rec.text(), generated+".Sum is not a type with a value")

		var empty gentesting.Entry
		assert.False(t, gentesting.NewModel(empty).Marshals(rec, `{}`, `{}`))
	})
}

func TestRejectError(t *testing.T) {
	inner := errors.New("inner")
	err := &gentesting.RejectError{Stage: gentesting.StageValidate, Err: inner}
	assert.Equal(t, "validate: inner", err.Error())
	require.ErrorIs(t, err, inner)
	assert.Equal(t, "stage(9)", gentesting.Stage(9).String())

	assert.ErrorContains(t, gentesting.AtDecode().Match(inner), "no stage recorded")
}

func TestEntryNew(t *testing.T) {
	pkg := generatedPackage(t)
	model := lookup(t, pkg, "Model")

	b, _ := model.Field("B")
	require.NoError(t, b.Set("changed"))

	fresh := model.New()
	fb, _ := fresh.Field("B")
	assert.Empty(t, fb.Value().String())
	assert.Equal(t, model.Symbol(), fresh.Symbol())

	var none gentesting.Entry
	assert.False(t, none.New().IsValid())
}
