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
	m := gentesting.NewModel(t, entry, gentesting.WithValidator(validateCtx))

	const full = `{"a":[1,2],"b":"x","d":{"X":0,"Y":{"Z":""},"XY":""}}`

	t.Run("holds", func(t *testing.T) {
		assert.True(t, m.Accepts(`{"b":"x"}`))
		assert.True(t, m.Rejects(`{}`, gentesting.AtValidate(), gentesting.ErrorContains("b is required")))
		assert.True(t, m.Rejects(`{"a":"not an array"}`, gentesting.AtDecode()))
		assert.True(t, m.RoundTrips(full))
		assert.True(t, m.Marshals(`{"b":"x"}`, `{"b":"x","d":{"X":0,"Y":{"Z":""},"XY":""}}`))
	})

	t.Run("every assertion starts from a new value", func(t *testing.T) {
		assert.True(t, m.Accepts(`{"b":"x"}`))
		assert.True(t, m.Rejects(`{}`), "b from the previous document is gone")
	})

	t.Run("without a validator, it only decodes", func(t *testing.T) {
		decodeOnly := gentesting.NewModel(t, entry)
		assert.True(t, decodeOnly.Accepts(`{}`))
		assert.True(t, decodeOnly.Rejects(`[]`, gentesting.AtDecode()))
	})

	t.Run("custom validator and ErrorIs", func(t *testing.T) {
		sentinel := errors.New("sentinel")
		custom := gentesting.NewModel(t, entry, gentesting.WithValidator(func(gentesting.Entry) error {
			return fmt.Errorf("wrapped: %w", sentinel)
		}))
		assert.True(t, custom.Rejects(`{}`, gentesting.ErrorIs(sentinel), gentesting.AtValidate()))
	})

	t.Run("failures are reported", func(t *testing.T) {
		for _, tc := range []struct {
			name  string
			check func(*gentesting.Model) bool
			want  []string
		}{
			{"accepts, validation fails", func(m *gentesting.Model) bool { return m.Accepts(`{}`) },
				[]string{generated + ".Model should accept {}", "validate: b is required"}},
			{"accepts, decoding fails", func(m *gentesting.Model) bool { return m.Accepts(`{"a":"x"}`) },
				[]string{"decode: json: cannot unmarshal"}},
			{"rejects, but it holds", func(m *gentesting.Model) bool { return m.Rejects(`{"b":"x"}`) },
				[]string{`should reject {"b":"x"}: it decoded and validated`}},
			{"rejects at the wrong stage", func(m *gentesting.Model) bool {
				return m.Rejects(`{"a":"x"}`, gentesting.AtValidate(), gentesting.ErrorContains("nope"))
			}, []string{"at validate: rejected at decode", `error containing "nope": message does not contain it`}},
			{"round trip differs", func(m *gentesting.Model) bool { return m.RoundTrips(`{"b":"x"}`) },
				[]string{`round trip of {"b":"x"}:`, `want {"b":"x"}`, `got  {"b":"x","d":`}},
			{"round trip of an invalid document", func(m *gentesting.Model) bool { return m.RoundTrips(`{}`) },
				[]string{"round trip of {}: validate: b is required"}},
			{"unreadable expected document", func(m *gentesting.Model) bool { return m.Marshals(`{"b":"x"}`, `{`) },
				[]string{"expected document"}},
			{"ErrorIs mismatch", func(m *gentesting.Model) bool { return m.Rejects(`{}`, gentesting.ErrorIs(context.Canceled)) },
				[]string{`error is "context canceled": not in the error chain`}},
		} {
			t.Run(tc.name, func(t *testing.T) {
				rec := &recorder{T: t}
				m := gentesting.NewModel(rec, entry, gentesting.WithValidator(validateCtx))
				assert.False(t, tc.check(m))
				for _, want := range tc.want {
					assert.Contains(t, rec.text(), want)
				}
			})
		}
	})

	t.Run("not a type", func(t *testing.T) {
		rec := &recorder{T: t}
		assert.Nil(t, gentesting.NewModel(rec, lookup(t, pkg, "Sum")))
		assert.Contains(t, rec.text(), generated+".Sum is not a type with a value")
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
