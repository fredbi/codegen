> [!NOTE]
> Companion to [gentesting.md](gentesting.md), step 2 and step 7.1. Run 2026-12-09, go1.27.4, go-swagger master
> a2f2dbf3c, codegen branch `feat/gentesting-port`.

# Rehearsal: a go-swagger fixture through gentesting

Generates nine definitions (`RequiredProps`, `NamedString`, `StringValidations`, `NamedNumber`,
`NumberValidations`, `NamedArray`, `ArrayValidations`, `NamedMap`, `MapValidations`) from go-swagger's `testdata/codegen/todolist.schemavalidation.yml`
(the fixture behind `TestSchemaValidation_Strings`) with `--init-module`, pins, tidies offline, builds, loads, and
checks the shape (`Field`, `IsOfType`, `Tag`, `Methods`) and the model contract: `DecodeJSON`, `As` to a `Validate(strfmt.Registry)`
interface, compare validation codes.

To re-run: put the three files in an empty directory, fix the two local paths in the `replace` block and the `spec`
constant, then `GOWORK=off GOFLAGS=-mod=mod GOPROXY=off go mod tidy && GOWORK=off go test -count=1 -v .`.

Expected: PASS. 1.2s warm, 2.8s under `-race` once the race build is cached (10.6s the first time).

## go.mod

```
module example.com/rehearsal

go 1.26.0

require (
	github.com/go-swagger/go-swagger v0.0.0
	github.com/go-openapi/codegen v0.0.11
)

replace (
	github.com/go-swagger/go-swagger => /home/fred/src/github.com/go-swagger/go-swagger
	github.com/go-openapi/codegen => /home/fred/src/github.com/go-openapi/codegen/.worktrees/feat/gentesting-port
	github.com/go-openapi/codegen/mangling => /home/fred/src/github.com/go-openapi/codegen/.worktrees/feat/gentesting-port/mangling
)
```

## oa.go — the go-openapi layer, as go-swagger would hold it

```go
// Package rehearsal holds the go-openapi layer of the model contract, as go-swagger would.
package rehearsal

import (
	"errors"
	"fmt"
	"strings"

	oaerrors "github.com/go-openapi/errors"
	"github.com/go-openapi/strfmt"

	"github.com/go-openapi/codegen/gentesting"
)

// Validator calls the generated Validate(strfmt.Registry) of a model.
func Validator(reg strfmt.Registry) gentesting.Validator {
	return func(e gentesting.Entry) error {
		v, ok := gentesting.As[interface{ Validate(strfmt.Registry) error }](e)
		if !ok {
			return fmt.Errorf("%s has no Validate(strfmt.Registry) method", e.Symbol())
		}

		return v.Validate(reg)
	}
}

// Validations returns every *errors.Validation in the error tree of err.
func Validations(err error) []*oaerrors.Validation {
	var out []*oaerrors.Validation
	var walk func(error)
	walk = func(e error) {
		if e == nil {
			return
		}
		if v, ok := e.(*oaerrors.Validation); ok {
			out = append(out, v)
		}
		switch u := e.(type) {
		case interface{ Unwrap() []error }:
			for _, inner := range u.Unwrap() {
				walk(inner)
			}
		case interface{ Unwrap() error }:
			walk(u.Unwrap())
		}
	}
	walk(err)

	return out
}

// CodeMatcher matches a rejection holding a validation error with a code, and optionally a path.
type CodeMatcher struct {
	code int32
	path *string
}

// Code matches a rejection holding a validation error with this code.
func Code(code int32) CodeMatcher { return CodeMatcher{code: code} }

// At requires the validation error to be on this path, such as "tags.1". The root of a named type is "".
func (m CodeMatcher) At(path string) CodeMatcher {
	m.path = &path

	return m
}

func (m CodeMatcher) Match(err error) error {
	found := Validations(err)
	for _, v := range found {
		if v.Code() == m.code && (m.path == nil || v.Name == *m.path) {
			return nil
		}
	}

	got := make([]string, 0, len(found))
	for _, v := range found {
		got = append(got, fmt.Sprintf("%d at %q", v.Code(), v.Name))
	}
	if len(got) == 0 {
		return errors.New("no validation error")
	}

	return fmt.Errorf("got %s", strings.Join(got, ", "))
}

func (m CodeMatcher) String() string {
	if m.path == nil {
		return fmt.Sprintf("validation code %d", m.code)
	}

	return fmt.Sprintf("validation code %d at %q", m.code, *m.path)
}
```

## rehearsal_test.go

```go
package rehearsal

import (
	"os"
	"os/exec"
	"strings"
	"testing"

	oaerrors "github.com/go-openapi/errors"
	"github.com/go-openapi/strfmt"
	"github.com/go-openapi/testify/v2/require"
	"github.com/go-swagger/go-swagger/generator"

	"github.com/go-openapi/codegen/gentesting"
)

const spec = "/home/fred/src/github.com/go-swagger/go-swagger/testdata/codegen/todolist.schemavalidation.yml"

// TestSchemaValidation converts a slice of go-swagger's generator/schemavalidation_test.go:
// one generation, one build, then the model contract per definition.
func TestSchemaValidation(t *testing.T) {
	target := t.TempDir()
	module := "rehearsal.test/schemavalidation"

	opts := generator.NewGenOpts(
		generator.ForModel(),
		generator.WithSpec(spec),
		generator.WithTarget(target),
		generator.WithInitModule(module),
	)
	require.NoError(t, generator.GenerateModels([]string{
		"RequiredProps", "NamedString", "StringValidations", "NamedNumber", "NumberValidations",
		"NamedArray", "ArrayValidations", "NamedMap", "MapValidations",
	}, opts))
	require.NoError(t, gentesting.PinHostVersions(target))

	tidy := exec.CommandContext(t.Context(), "go", "mod", "tidy")
	tidy.Dir = target
	tidy.Env = append(os.Environ(), "GOWORK=off", "GOPROXY=off", "GOFLAGS=")
	out, err := tidy.CombinedOutput()
	require.NoErrorf(t, err, "go mod tidy: %s", out)

	t.Parallel()

	d, err := gentesting.Build(t.Context(), target)
	require.NoError(t, err)
	models, ok := d.Package(module + "/models")
	require.True(t, ok)

	model := func(t *testing.T, name string) *gentesting.Model {
		t.Helper()
		entry, ok := models.Type(name)
		require.Truef(t, ok, "no model %s", name)

		return gentesting.NewModel(t, entry, gentesting.WithValidator(Validator(strfmt.Default)))
	}

	t.Run("RequiredProps", func(t *testing.T) {
		m := model(t, "RequiredProps")
		const valid = `{"id":1,"name":"n","createdAt":"2026-12-09T10:00:00Z","age":3,"score":1.5,"tags":[]}`
		m.Accepts(valid)
		for _, prop := range []string{"id", "name", "createdAt", "age", "score", "tags"} {
			m.Rejects(`{}`, Code(oaerrors.RequiredFailCode).At(prop))
		}
		m.Marshals(valid, `{"id":1,"name":"n","createdAt":"2026-12-09T10:00:00.000Z","age":3,"score":1.5,"tags":[]}`)
		m.Rejects(`{"id":"one"}`, gentesting.AtDecode())
	})

	t.Run("NamedString", func(t *testing.T) {
		m := model(t, "NamedString")
		m.Accepts(`"ab"`)
		m.Accepts(`"-bad"`) // JSON Schema patterns are not anchored
		m.Rejects(`"a"`, Code(oaerrors.TooShortFailCode).At(""))
		m.Rejects(`"`+strings.Repeat("a", 51)+`"`, Code(oaerrors.TooLongFailCode))
		m.Rejects(`"!!!"`, Code(oaerrors.PatternFailCode))
		m.RoundTrips(`"ab"`)
	})

	t.Run("StringValidations", func(t *testing.T) {
		m := model(t, "StringValidations")
		m.Accepts(`{}`)
		m.Accepts(`{"name":"ab"}`)
		m.Rejects(`{"name":"a"}`, Code(oaerrors.TooShortFailCode).At("name"))
		m.Rejects(`{"name":"!!!"}`, Code(oaerrors.PatternFailCode).At("name"))
		m.RoundTrips(`{"name":"ab"}`)
	})

	t.Run("NamedNumber", func(t *testing.T) {
		m := model(t, "NamedNumber") // int32, exclusive minimum 0, maximum 500, multipleOf 1.5
		m.Accepts(`3`)
		m.Rejects(`0`, Code(oaerrors.MinFailCode))
		m.Rejects(`2`, Code(oaerrors.MultipleOfFailCode))
		m.Rejects(`600`, Code(oaerrors.MaxFailCode))
		m.Rejects(`1.5`, gentesting.AtDecode())
	})

	t.Run("NumberValidations", func(t *testing.T) {
		m := model(t, "NumberValidations")
		m.Accepts(`{"age":3}`)
		m.Accepts(`{"age":0}`) // Age is int32, not *int32: a zero optional value counts as absent, and skips validation
		m.Rejects(`{"age":-3}`, Code(oaerrors.MinFailCode).At("age"))
		m.Rejects(`{"age":2}`, Code(oaerrors.MultipleOfFailCode).At("age"))
	})

	t.Run("NamedArray", func(t *testing.T) {
		m := model(t, "NamedArray") // 3 to 10 items of 3 to 10 chars
		m.Accepts(`["abc","def","ghi"]`)
		m.Rejects(`["abc","def"]`, Code(oaerrors.MinItemsFailCode).At(""))
		m.Rejects(`["abc","de","ghi"]`, Code(oaerrors.TooShortFailCode).At("1"))
		m.Rejects(`["a1","b2","c3","d4","e5","f6","g7","h8","i9","j10","k11"]`, Code(oaerrors.MaxItemsFailCode))
	})

	t.Run("ArrayValidations", func(t *testing.T) {
		m := model(t, "ArrayValidations")
		m.Accepts(`{"tags":["abc","def","ghi"]}`)
		m.Rejects(`{"tags":["abc","def"]}`, Code(oaerrors.MinItemsFailCode).At("tags"))
		m.Rejects(`{"tags":["abc","de","ghi"]}`, Code(oaerrors.TooShortFailCode).At("tags.1"))
	})

	t.Run("NamedMap", func(t *testing.T) {
		m := model(t, "NamedMap") // 5 to 10 properties, values 3 to 6
		m.Accepts(`{"a":3,"b":4,"c":5,"d":6,"e":3}`)
		m.Rejects(`{"a":3,"b":4,"c":5,"d":6}`, Code(oaerrors.TooFewPropertiesCode))
		m.Rejects(`{"a":3,"b":4,"c":5,"d":6,"e":7}`, Code(oaerrors.MaxFailCode).At("e"))
	})

	t.Run("MapValidations", func(t *testing.T) {
		m := model(t, "MapValidations")
		m.Accepts(`{"meta":{"a":3}}`)
		m.Rejects(`{"meta":{"a":2}}`, Code(oaerrors.MinFailCode).At("meta.a"))
	})
}
```
