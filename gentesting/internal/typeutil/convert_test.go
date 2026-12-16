// SPDX-FileCopyrightText: Copyright 2015-2025 go-swagger maintainers
// SPDX-License-Identifier: Apache-2.0

package typeutil

import (
	"fmt"
	"io"
	"math"
	"reflect"
	"strings"
	"testing"
	"time"

	"github.com/go-openapi/testify/v2/assert"
	"github.com/go-openapi/testify/v2/require"
)

type (
	testDate   time.Time
	testStatus string
	testCode   uint8
)

func TestConvertWant(t *testing.T) {
	day := time.Date(2026, 1, 1, 0, 0, 0, 0, time.UTC)

	for _, tc := range []struct {
		want any
		typ  reflect.Type
		ok   bool
	}{
		{4, reflect.TypeFor[int](), true},
		{4, reflect.TypeFor[uint](), true},
		{-4, reflect.TypeFor[uint](), false},
		{255, reflect.TypeFor[testCode](), true},
		{300, reflect.TypeFor[testCode](), false},
		{uint64(math.MaxUint64), reflect.TypeFor[int64](), false},
		{uint64(math.MaxInt64), reflect.TypeFor[int64](), true},
		{3.0, reflect.TypeFor[int](), true},
		{1.5, reflect.TypeFor[int](), false},
		{-1.0, reflect.TypeFor[uint](), false},
		{1e300, reflect.TypeFor[float32](), false},
		{1.5, reflect.TypeFor[float32](), true},
		{3, reflect.TypeFor[float64](), true},
		{int64(1<<53 + 1), reflect.TypeFor[float64](), false},
		{1 + 2i, reflect.TypeFor[complex64](), true},
		{1, reflect.TypeFor[complex64](), false},
		{65, reflect.TypeFor[string](), false},
		{65, reflect.TypeFor[testStatus](), false},
		{"sold", reflect.TypeFor[testStatus](), true},
		{day, reflect.TypeFor[testDate](), true},
		{"2026-01-01", reflect.TypeFor[testDate](), false},
		{strings.NewReader(""), reflect.TypeFor[io.Reader](), true},
		{4, reflect.TypeFor[io.Reader](), false},
		{nil, reflect.TypeFor[[]string](), true},
		{nil, reflect.TypeFor[int](), false},
	} {
		t.Run(fmt.Sprintf("%T(%v) to %s", tc.want, tc.want, tc.typ), func(t *testing.T) {
			got, err := ConvertWant(tc.want, tc.typ, "")
			if !tc.ok {
				require.Error(t, err)
				assert.Contains(t, err.Error(), "cannot use")

				return
			}

			require.NoError(t, err)
			assert.Equal(t, tc.typ, got.Type())
		})
	}

	t.Run("the error names the type and the value", func(t *testing.T) {
		_, err := ConvertWant(-4, reflect.TypeFor[uint](), "")
		require.EqualError(t, err, "cannot use int -4 as uint")
	})
}

type withEqual struct{ at time.Time }

func (w withEqual) Equal(o withEqual) bool { return w.at.Equal(o.at) }

func TestEqualValues(t *testing.T) {
	utc := time.Date(2026, 1, 1, 12, 0, 0, 0, time.UTC)
	paris := utc.In(time.FixedZone("CET", 3600))

	assert.True(t, EqualValues(reflect.ValueOf(withEqual{utc}), reflect.ValueOf(withEqual{paris})), "Equal method")
	assert.True(t, EqualValues(reflect.ValueOf(testStatus("a")), reflect.ValueOf(testStatus("a"))))
	assert.False(t, EqualValues(reflect.ValueOf(testStatus("a")), reflect.ValueOf(testStatus("b"))))
	assert.True(t, EqualValues(reflect.ValueOf([]string{"a"}), reflect.ValueOf([]string{"a"})), "DeepEqual")
	assert.False(t, EqualValues(reflect.ValueOf(map[string]int{"a": 1}), reflect.ValueOf(map[string]int{"a": 2})))
}

func TestTypeStringIn(t *testing.T) {
	const local = "github.com/go-openapi/codegen/gentesting/internal/typeutil"
	typ := reflect.TypeFor[func(*testStatus, time.Time) map[string]testDate]()

	assert.Equal(t, "func(*testStatus, time.Time) map[string]testDate", TypeStringIn(typ, local))
	assert.True(t, MatchesType("func(*testStatus, time.Time) map[string]testDate", typ, local))
	assert.True(t, MatchesType(TypeString(typ), typ, local), "full paths match too")
	assert.False(t, MatchesType("func(*testStatus, time.Time) map[string]testDate", typ, ""), "no local package")
}

func TestAssignWant(t *testing.T) {
	v, err := AssignWant(true, reflect.TypeFor[*bool](), "")
	require.NoError(t, err)
	require.False(t, v.IsNil())
	assert.True(t, v.Elem().Bool())

	v, err = AssignWant(5, reflect.TypeFor[**int64](), "")
	require.NoError(t, err)
	assert.Equal(t, int64(5), v.Elem().Elem().Int(), "pointer to pointer")

	s := "x"
	v, err = AssignWant(&s, reflect.TypeFor[*string](), "")
	require.NoError(t, err)
	assert.Same(t, &s, v.Interface(), "a value of the pointer type is kept")

	v, err = AssignWant(nil, reflect.TypeFor[*string](), "")
	require.NoError(t, err)
	assert.True(t, v.IsNil())

	_, err = AssignWant(-1, reflect.TypeFor[*uint](), "")
	require.EqualError(t, err, "cannot use int -1 as uint")
}
