// SPDX-FileCopyrightText: Copyright 2015-2025 go-swagger maintainers
// SPDX-License-Identifier: Apache-2.0

package gentesting_test

import (
	"errors"
	"strings"
	"testing"

	"github.com/go-openapi/codegen/gentesting"
	"github.com/go-openapi/testify/v2/assert"
)

const docs = `package docs

// Documented is documented.
func Documented() {}

func Undocumented() {}

func unexported() {}

// A Model has a doc starting with an article.
type Model struct {
	// ID is documented.
	ID int
	Name string // the name of the model.
	Bare string
	X, Y int
	hidden int
}

// Do is documented.
func (m *Model) Do() {}

func (m Model) Undo() {}

type lower struct{}

func (lower) Exported() {}

// Gen is generic.
type Gen[T any] struct{}

func (g *Gen[T]) Run() {}

// Grouped constants share this doc.
const (
	One = 1
	Two = 2
)

const Lonely = 0

var (
	// Single is documented.
	Single = 1
	Trailing = 2 // Trailing has a trailing comment.
)

// This doc does not start with the name.
type Misnamed int

type (
	// Inner is documented.
	Inner int
	Outer int
)

// Pair has two type parameters.
type Pair[K comparable, V any] struct{}

func (p Pair[K, V]) Get() {}
`

func docsTarget(t *testing.T) *gentesting.Target {
	t.Helper()

	tg := gentesting.NewTarget(t)
	writeFile(t, tg.Dir(), "go.mod", "module "+tg.ModulePath()+"\n\ngo 1.26.0\n")
	writeFile(t, tg.Dir(), "docs/docs.go", docs)
	writeFile(t, tg.Dir(), "docs/docs_test.go", "package docs\n\nfunc TestNothing() {}\n")
	writeFile(t, tg.Dir(), "clean/clean.go", "// Package clean is clean.\npackage clean\n\n// OK is documented.\nconst OK = true\n")

	return tg
}

func TestShouldGoDoc(t *testing.T) {
	tg := docsTarget(t)

	t.Parallel()

	t.Run("exported symbols", func(t *testing.T) {
		rec := &recorder{T: t}
		assert.False(t, tg.ShouldGoDoc(rec))
		assert.Equal(t, "gentesting: doc check failed in "+tg.Dir()+":"+
			"\ndocs/docs.go:6:6: func Undocumented: no doc comment"+
			"\ndocs/docs.go:23:16: method Model.Undo: no doc comment"+
			"\ndocs/docs.go:32:18: method Gen.Run: no doc comment"+
			"\ndocs/docs.go:40:7: const Lonely: no doc comment"+
			"\ndocs/docs.go:54:2: type Outer: no doc comment"+
			"\ndocs/docs.go:60:21: method Pair.Get: no doc comment",
			rec.text(), "unexported declarations, methods of unexported types and test files are skipped")
	})

	t.Run("fields", func(t *testing.T) {
		rec := &recorder{T: t}
		assert.False(t, tg.ShouldGoDoc(rec, gentesting.WithGoDocScope(gentesting.ExportedFields)))
		assert.Equal(t, "gentesting: doc check failed in "+tg.Dir()+":"+
			"\ndocs/docs.go:15:2: field Model.Bare: no doc comment"+
			"\ndocs/docs.go:16:2: field Model.X: no doc comment"+
			"\ndocs/docs.go:16:5: field Model.Y: no doc comment",
			rec.text())
	})

	t.Run("starts with name", func(t *testing.T) {
		rec := &recorder{T: t}
		assert.False(t, tg.ShouldGoDoc(rec,
			gentesting.WithGoDocScope(gentesting.ExportedSymbols|gentesting.ExportedFields),
			gentesting.WithGoDocRule(gentesting.StartsWithName)))

		msg := rec.text()
		assert.Contains(t, msg, "\ndocs/docs.go:49:6: type Misnamed: doc comment does not start with Misnamed")
		assert.Contains(t, msg, "\ndocs/docs.go:14:2: field Model.Name: doc comment does not start with Name\n",
			"a trailing comment follows the rule too")
		for _, exempt := range []string{"Model:", "type Model", "const One", "const Two", "var Trailing:"} {
			assert.NotContains(t, msg, exempt, "an article, a shared group doc and a matching trailing comment pass")
		}
		assert.NotContains(t, msg, "field Model.ID: doc")
	})

	t.Run("custom rule", func(t *testing.T) {
		noArticle := func(s gentesting.DocSubject) error {
			if strings.HasPrefix(s.Doc, "A ") {
				return errors.New("starts with an article")
			}

			return nil
		}
		long := func(s gentesting.DocSubject) error {
			if s.Name == "Model" {
				return errors.New("second rule")
			}

			return nil
		}

		rec := &recorder{T: t}
		assert.False(t, tg.ShouldGoDoc(rec, gentesting.WithPatterns("./docs"), gentesting.WithGoDocRule(noArticle, long)))
		assert.Contains(t, rec.text(), "\ndocs/docs.go:11:6: type Model: starts with an article; second rule\n")
	})

	t.Run("passes", func(t *testing.T) {
		assert.True(t, tg.ShouldGoDoc(t, gentesting.WithPatterns("./clean"), gentesting.WithGoDocRule(gentesting.StartsWithName)))
	})
}

func TestShouldGoDocErrors(t *testing.T) {
	tg := gentesting.NewTarget(t)
	writeFile(t, tg.Dir(), "go.mod", "module "+tg.ModulePath()+"\n\ngo 1.26.0\n")
	writeFile(t, tg.Dir(), "bad/bad.go", "package bad\n\n// F is broken.\nfunc F( {}\n")

	t.Run("syntax error", func(t *testing.T) {
		rec := &recorder{T: t}
		assert.False(t, tg.ShouldGoDoc(rec))
		assert.Contains(t, rec.text(), "\nbad/bad.go:4:")
	})

	t.Run("no package", func(t *testing.T) {
		rec := &recorder{T: t}
		assert.False(t, tg.ShouldGoDoc(rec, gentesting.WithPatterns("./nowhere")))
		assert.Contains(t, rec.text(), "nowhere")
	})
}
