// Package folder is a nested package of generated code.
package folder

// SubEnum is a string enum.
type SubEnum string

// Values of SubEnum.
const (
	SubConstantX SubEnum = "x"
	SubConstantY SubEnum = "y"
)

// SubEnumValues lists the values of SubEnum. It is set in init, so a driver sees it only on the live variable.
var SubEnumValues []SubEnum

func init() {
	SubEnumValues = []SubEnum{
		SubConstantX,
		SubConstantY,
	}
}

// SubModel is a struct from another package.
type SubModel struct {
	X  int
	Y  Content
	XY SubEnum
}

// NewSubModel returns a zero SubModel.
func NewSubModel() *SubModel { return &SubModel{} }

// Content has an unexported field.
type Content struct {
	internal int
	Z        string
}

// NewContent returns a zero Content.
func NewContent() *Content { return &Content{internal: 1} }
