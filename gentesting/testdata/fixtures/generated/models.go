// Package generated mimics generated models.
package generated

import (
	"context"
	"encoding/json"
	"errors"
	"strconv"

	"example.com/fixtures/generated/folder"
)

// AConstant is an untyped string constant.
const AConstant = "Constant"

// Huge overflows int, the default type of an untyped integer constant.
const Huge = 1 << 70

// Enum is an integer enum.
type Enum uint8

// Values of Enum.
const (
	EnumOne Enum = iota + 1
	EnumTwo
)

// Enum values.
var (
	EnumComplex = []string{"a", "b", "c"}
	EnumValues  = []Enum{EnumOne, EnumTwo}
)

// Model is a struct with tags, an embedded unexported struct and a field from another package.
type Model struct {
	concreteBaseType

	isDefined bool
	A         IntegerCollection `json:"a,omitempty"`
	B         string            `json:"b,omitempty"`
	C         *string           `json:"c,omitempty"`
	D         folder.SubModel   `json:"d"`
}

// NewModel builds a Model with default values.
func NewModel() *Model {
	return &Model{
		A: IntegerCollection([]int64{1}),
		B: "b",
	}
}

// IsDefined reports whether the model was unmarshaled.
func (m Model) IsDefined() bool { return m.isDefined }

// Validate rejects a model without B.
func (m *Model) Validate(context.Context) error {
	if m.B == "" {
		return errors.New("b is required")
	}

	return nil
}

// UnmarshalBinary decodes JSON.
func (m *Model) UnmarshalBinary(data []byte) error {
	type plain Model
	var v plain
	if err := json.Unmarshal(data, &v); err != nil {
		return err
	}
	v.isDefined = true
	*m = Model(v)

	return nil
}

// MarshalBinary encodes JSON.
func (m Model) MarshalBinary() ([]byte, error) { return json.Marshal(m) }

// IntegerCollection is a slice type.
type IntegerCollection []int64

func (m IntegerCollection) String() string { return strconv.Itoa(len(m)) }

// ArrayOfModels is an array type.
type ArrayOfModels [3]Model

// Index is a map type.
type Index map[string]*Model

// ComposedModel embeds two structs.
type ComposedModel struct {
	Model
	*folder.SubModel
}

// ModelKind discriminates models.
type ModelKind string

// BaseType is an interface.
type BaseType interface {
	ModelKind() ModelKind
}

type concreteBaseType struct {
	discriminator ModelKind
}

// ModelKind returns the discriminator.
func (c concreteBaseType) ModelKind() ModelKind { return c.discriminator }

// Box is generic: the plugin cannot re-export it.
type Box[T any] struct{ Value T }

// Map is generic: the plugin cannot re-export it.
func Map[T any](v T) Box[T] { return Box[T]{Value: v} }

// Rename sets B and returns its previous value.
func (m *Model) Rename(b string) string {
	old := m.B
	m.B = b

	return old
}

// Sum adds values to base.
func Sum(base int64, values ...int64) int64 {
	for _, v := range values {
		base += v
	}

	return base
}

// MustPositive panics on a negative value.
func MustPositive(v int) int {
	if v < 0 {
		panic("negative value")
	}

	return v
}

// ParseModel decodes a Model from JSON.
func ParseModel(data []byte) (*Model, error) {
	var m Model
	if err := json.Unmarshal(data, &m); err != nil {
		return nil, err
	}

	return &m, nil
}

// Tagged has a struct type literal field.
type Tagged struct {
	Inline struct {
		X int `json:"x"`
	} `json:"inline"`
	Ch    <-chan string
	Fn    func(string, ...int) (bool, error)
	Any   any
	Iface interface{ Close() error }
	Arr   [2]*folder.SubModel
}
