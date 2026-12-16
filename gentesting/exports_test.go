// SPDX-FileCopyrightText: Copyright 2015-2025 go-swagger maintainers
// SPDX-License-Identifier: Apache-2.0

package gentesting_test

import (
	"reflect"
	"testing"
	"time"

	"github.com/go-openapi/codegen/gentesting"
	"github.com/go-openapi/testify/v2/assert"
)

func TestExports(t *testing.T) {
	pkg := generatedPackage(t)
	api := gentesting.NewExports(pkg)
	dayOne := time.Date(2026, 1, 1, 0, 0, 0, 0, time.UTC)

	t.Run("holds", func(t *testing.T) {
		assert.True(t, api.HasType(t, "Status"))
		assert.True(t, api.HasConst(t, "StatusSold", "Status"))
		assert.True(t, api.HasConst(t, "StatusSold", generated+".Status"), "full path")
		assert.True(t, api.HasConst(t, "AConstant", "string"), "untyped constant, default type")
		assert.True(t, api.HasConstType(t, "AConstant", reflect.TypeFor[string]()))
		assert.True(t, api.HasVar(t, "EnumComplex", "[]string"))
		assert.True(t, api.HasVar(t, "EnumValues", "[]Enum"))
		assert.True(t, api.HasVarType(t, "EnumComplex", reflect.TypeFor[[]string]()))
		assert.True(t, api.HasFunc(t, "NewModel", "func() *Model"))
		assert.True(t, api.HasFunc(t, "ParseModel", "func([]byte) (*Model, error)"))
		assert.True(t, api.HasFuncType(t, "Sum", reflect.TypeFor[func(int64, ...int64) int64]()))

		assert.True(t, api.ConstEquals(t, "StatusSold", "sold"))
		assert.True(t, api.ConstEquals(t, "EnumTwo", 2))
		assert.True(t, api.ConstEquals(t, "EnumTwo", uint64(2)))
		assert.True(t, api.VarEquals(t, "EnumComplex", []string{"a", "b", "c"}))
		assert.True(t, api.VarEquals(t, "DayOne", dayOne), "a time.Time converts to Day")

		assert.True(t, api.ConstEnum(t, `^Status`, "Status", map[string]any{"StatusAvailable": "available", "StatusSold": "sold"}))
		assert.True(t, api.ConstEnum(t, `^Enum`, "Enum", map[string]any{"EnumOne": 1, "EnumTwo": 2}))
		assert.True(t, api.VarEnum(t, `^Day`, "Day", map[string]any{"DayOne": dayOne, "DayTwo": dayOne.AddDate(0, 0, 1)}))
		assert.True(t, api.ConstEnum(t, `^PetStatus[A-Z][a-z]+$`, "string", map[string]any{
			"PetStatusAvailable": "available", "PetStatusSold": "sold",
		}), "the pattern leaves out PetStatusCodeOk and AConstant")
		assert.True(t, api.ConstEnum(t, `^PetStatusCode`, "string", map[string]any{"PetStatusCodeOk": "ok"}))
	})

	for _, tc := range []struct {
		name  string
		check func(testing.TB) bool
		want  []string
	}{
		{"missing type", func(t testing.TB) bool { return api.HasType(t, "Nope") }, []string{generated + " has no type Nope"}},
		{"const is a var", func(t testing.TB) bool { return api.HasConst(t, "DayOne", "Day") },
			[]string{generated + ".DayOne is a var, want a const"}},
		{"const of another type", func(t testing.TB) bool { return api.HasConst(t, "StatusSold", "string") },
			[]string{"const " + generated + ".StatusSold has type Status, want string"}},
		{"type of another package", func(t testing.TB) bool { return api.HasConst(t, "StatusSold", "other.Status") },
			[]string{"has type Status, want other.Status"}},
		{"var of another reflect type", func(t testing.TB) bool { return api.HasVarType(t, "DayOne", reflect.TypeFor[time.Time]()) },
			[]string{"var " + generated + ".DayOne has type " + generated + ".Day, want time.Time"}},
		{"func signature", func(t testing.TB) bool { return api.HasFunc(t, "NewModel", "func() Model") },
			[]string{"func " + generated + ".NewModel has type func() *Model, want func() Model"}},
		{"constant out of the plugin", func(t testing.TB) bool { return api.HasConst(t, "Huge", "int") },
			[]string{"const " + generated + ".Huge cannot be loaded from the plugin"}},
		{"value differs", func(t testing.TB) bool { return api.ConstEquals(t, "StatusSold", "solde") },
			[]string{generated + `.StatusSold = "sold", want "solde"`}},
		{"value does not fit", func(t testing.TB) bool { return api.ConstEquals(t, "EnumTwo", -2) },
			[]string{"const " + generated + ".EnumTwo: cannot use int -2 as Enum"}},
		{"no parsing", func(t testing.TB) bool { return api.VarEquals(t, "DayOne", "2026-01-01") },
			[]string{`cannot use string "2026-01-01" as Day`}},
		{"enum value missing", func(t testing.TB) bool {
			return api.ConstEnum(t, `^Status`, "Status", map[string]any{"StatusSold": "sold"})
		}, []string{`enum ^Status Status: unexpected const StatusAvailable = "available"`}},
		{"a loose pattern catches more", func(t testing.TB) bool {
			return api.ConstEnum(t, `^PetStatus`, "string", map[string]any{"PetStatusAvailable": "available", "PetStatusSold": "sold"})
		}, []string{`enum ^PetStatus string: unexpected const PetStatusCodeOk = "ok"`}},
		{"key outside the pattern", func(t testing.TB) bool {
			return api.ConstEnum(t, `^PetStatus[A-Z][a-z]+$`, "string", map[string]any{
				"PetStatusAvailable": "available", "PetStatusSold": "sold", "AConstant": "Constant",
			})
		}, []string{"AConstant does not match the pattern"}},
		{"bad pattern", func(t testing.TB) bool { return api.ConstEnum(t, `^(Status`, "Status", nil) },
			[]string{"enum ^(Status: error parsing regexp"}},
		{"enum value extra", func(t testing.TB) bool {
			return api.ConstEnum(t, `.`, "Status", map[string]any{
				"StatusAvailable": "available", "StatusSold": "sold", "StatusGone": "gone", "DayOne": "x", "EnumOne": 1,
			})
		}, []string{
			"enum . Status: " + generated + " has no const StatusGone",
			"enum . Status: " + generated + ".DayOne is a var, want a const",
			"enum . Status: const " + generated + ".EnumOne has type Enum",
		}},
		{"enum values differ or do not fit", func(t testing.TB) bool {
			return api.ConstEnum(t, `^Enum`, "Enum", map[string]any{"EnumOne": 300, "EnumTwo": 3})
		}, []string{"cannot use int 300 as Enum", generated + ".EnumTwo = 2, want 3"}},
		{"enum of another kind", func(t testing.TB) bool {
			return api.VarEnum(t, `^Status`, "Status", map[string]any{"StatusSold": "sold"})
		}, []string{"enum ^Status Status: " + generated + ".StatusSold is a const, want a var"}},
		{"enum with no value", func(t testing.TB) bool { return api.ConstEnum(t, `^Day`, "Day", nil) },
			[]string{"enum ^Day Day: " + generated + " has no matching const"}},
		{"enum on an interface", func(t testing.TB) bool {
			return api.VarEnum(t, `^Any`, "any", map[string]any{"Anything": "anything"})
		}, []string{"enum ^Any any: any is an interface or not comparable"}},
	} {
		t.Run(tc.name, func(t *testing.T) {
			rec := &recorder{T: t}
			assert.False(t, tc.check(rec))
			for _, want := range tc.want {
				assert.Contains(t, rec.text(), want)
			}
		})
	}
}
