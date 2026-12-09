// SPDX-FileCopyrightText: Copyright 2015-2025 go-swagger maintainers
// SPDX-License-Identifier: Apache-2.0

package gentesting

import (
	"io"
	"reflect"
	"testing"
	"unsafe"

	"github.com/go-openapi/testify/v2/assert"
)

func TestTypeString(t *testing.T) {
	type embedded struct{ X int }
	for _, tc := range []struct {
		value any
		want  string
	}{
		{map[string][]int64{}, "map[string][]int64"},
		{make(chan int), "chan int"},
		{make(chan<- int), "chan<- int"},
		{make(<-chan int), "<-chan int"},
		{unsafe.Pointer(nil), "unsafe.Pointer"},
		{[3]*int{}, "[3]*int"},
		{func(...string) {}, "func(...string)"},
		{func() (int, error) { return 0, nil }, "func() (int, error)"},
		{struct {
			embedded
			io.Reader

			Y string `json:"y"`
		}{}, `struct{github.com/go-openapi/codegen/gentesting.embedded; io.Reader; Y string "json:\"y\""}`},
		{(*interface {
			io.Reader
			io.Closer
		})(nil), "*interface{Close() error; Read([]uint8) (int, error)}"},
		{(*any)(nil), "*any"},
	} {
		assert.Equal(t, tc.want, typeString(reflect.TypeOf(tc.value)))
	}
}

func TestNormalizeTypeName(t *testing.T) {
	assert.Equal(t, "func([]uint8, int32) any", normalizeTypeName("func([]byte, rune) interface{}"))
	assert.Equal(t, "map[string]any", normalizeTypeName("map[string]interface {}"))
	assert.Equal(t, "interface{Close() error}", normalizeTypeName("interface{ Close() error }"))
	assert.Equal(t, "example.com/bytes.T", normalizeTypeName("example.com/bytes.T"), "word boundaries")
}
