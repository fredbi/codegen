// SPDX-FileCopyrightText: Copyright 2015-2025 go-swagger maintainers
// SPDX-License-Identifier: Apache-2.0

package gentesting

import (
	"errors"
	"fmt"
	"go/ast"
	"go/token"
	"path/filepath"
	"strings"
	"testing"

	"golang.org/x/tools/go/packages"
)

// GoDocScope selects the declarations [Target.ShouldGoDoc] checks. Combine scopes with |.
type GoDocScope uint8

// Scopes of [Target.ShouldGoDoc].
const (
	// ExportedSymbols covers exported types, functions, constants, variables, and the methods of exported types.
	ExportedSymbols GoDocScope = 1 << iota
	// ExportedFields covers the exported fields of exported struct types. A trailing comment counts as a doc.
	ExportedFields
)

// DocSubject is a declaration [Target.ShouldGoDoc] checks, with its doc comment.
type DocSubject struct {
	Kind     SymbolKind // SymbolType, SymbolFunc, SymbolMethod, SymbolConst, SymbolVar or SymbolField
	PkgPath  string
	Name     string
	Receiver string // the type of a method or field, empty otherwise
	Doc      string // the text of the doc comment, as [ast.CommentGroup.Text] returns it

	// Shared is true when Doc documents a group of declarations, such as a block of constants.
	Shared bool
	Node   ast.Node
}

func (s DocSubject) String() string {
	kind := strings.ToLower(strings.TrimPrefix(s.Kind.String(), "Symbol"))
	if s.Receiver != "" {
		return kind + " " + s.Receiver + "." + s.Name
	}

	return kind + " " + s.Name
}

// DocRule checks the doc comment of a documented declaration, and returns an error describing what is wrong.
type DocRule func(DocSubject) error

// StartsWithName requires a doc comment to start with the name it documents, as godoc convention asks:
// "Name ..." or "A Name ...", with "An" and "The" also allowed. A doc shared by a group of declarations is exempt.
func StartsWithName(s DocSubject) error {
	if s.Shared {
		return nil
	}

	words := strings.Fields(s.Doc)
	if len(words) > 0 && words[0] == s.Name {
		return nil
	}

	if len(words) > 1 && words[1] == s.Name && (words[0] == "A" || words[0] == "An" || words[0] == "The") {
		return nil
	}

	return fmt.Errorf("doc comment does not start with %s", s.Name)
}

// WithGoDocScope sets the declarations [Target.ShouldGoDoc] checks. The default is [ExportedSymbols].
func WithGoDocScope(scope GoDocScope) Option {
	return func(o *options) {
		o.docScope = scope
	}
}

// WithGoDocRule adds rules [Target.ShouldGoDoc] applies to every documented declaration, such as [StartsWithName].
func WithGoDocRule(rules ...DocRule) Option {
	return func(o *options) {
		o.docRules = append(o.docRules, rules...)
	}
}

const docLoadMode = packages.NeedName | packages.NeedFiles | packages.NeedSyntax

// ShouldGoDoc checks the doc comments of the target's packages, and fails t when one is missing or breaks a rule.
//
// It parses the source and needs no build. [WithGoDocScope] selects the declarations ([ExportedSymbols] by default),
// [WithGoDocRule] adds rules, and [WithPatterns] selects the packages. Test files are not checked.
// The failure lists the findings, sorted, with paths relative to [Target.Dir]. ShouldGoDoc returns true when
// every declaration in scope has a doc comment that passes the rules.
func (tg *Target) ShouldGoDoc(t testing.TB, opts ...Option) bool {
	t.Helper()

	o := applyOptions(opts)
	loaded, err := packages.Load(&packages.Config{
		Context: t.Context(),
		Mode:    docLoadMode,
		Dir:     tg.dir,
		Env:     o.environ(),
	}, o.patterns...)
	if err != nil {
		t.Errorf("gentesting: doc check in %s: %v", tg.dir, err)

		return false
	}

	var (
		found []finding
		other []string
	)

	for _, pkg := range loaded {
		for _, e := range pkg.Errors {
			if f, ok := tg.errorFinding(e); ok {
				found = append(found, f)
			} else {
				other = append(other, e.Error())
			}
		}

		for _, file := range pkg.Syntax {
			fset := pkg.Fset
			collectDocSubjects(pkg.PkgPath, file, o.docScope, func(s DocSubject, doc *ast.CommentGroup) {
				var problem error
				if doc == nil {
					problem = errors.New("no doc comment")
				} else {
					problem = applyDocRules(s, o.docRules)
				}

				if problem != nil {
					found = append(found, tg.finding(fset.Position(s.Node.Pos()), s.String()+": "+problem.Error()))
				}
			})
		}
	}

	if len(found) == 0 && len(other) == 0 {
		return true
	}

	t.Errorf("gentesting: doc check failed in %s:%s", tg.dir, formatFindings(found, other))

	return false
}

func applyDocRules(s DocSubject, rules []DocRule) error {
	var errs []error
	for _, rule := range rules {
		if err := rule(s); err != nil {
			errs = append(errs, err)
		}
	}

	if len(errs) == 0 {
		return nil
	}

	msgs := make([]string, 0, len(errs))
	for _, err := range errs {
		msgs = append(msgs, err.Error())
	}

	return errors.New(strings.Join(msgs, "; "))
}

// finding returns a finding at pos, with the file relative to the target directory.
func (tg *Target) finding(pos token.Position, message string) finding {
	file := pos.Filename
	if rel, err := filepath.Rel(tg.dir, file); err == nil {
		file = rel
	}

	return finding{file: filepath.ToSlash(file), line: pos.Line, col: pos.Column, message: message}
}

// errorFinding returns a package error with a position, such as a syntax error, as a finding.
func (tg *Target) errorFinding(e packages.Error) (finding, bool) {
	found, _ := parseFindings(e.Pos + ": " + e.Msg)
	if e.Pos == "" || len(found) != 1 {
		return finding{}, false
	}

	f := found[0]

	return tg.finding(token.Position{Filename: filepath.FromSlash(f.file), Line: f.line, Column: f.col}, f.message), true
}

// collectDocSubjects calls visit for every declaration of file in scope, with its doc comment, nil when it has none.
func collectDocSubjects(pkgPath string, file *ast.File, scope GoDocScope, visit func(DocSubject, *ast.CommentGroup)) {
	if scope == 0 {
		scope = ExportedSymbols
	}

	symbols := scope&ExportedSymbols != 0
	for _, decl := range file.Decls {
		switch d := decl.(type) {
		case *ast.FuncDecl:
			if symbols {
				visitFunc(pkgPath, d, visit)
			}
		case *ast.GenDecl:
			visitGenDecl(pkgPath, d, scope, visit)
		}
	}
}

func visitFunc(pkgPath string, d *ast.FuncDecl, visit func(DocSubject, *ast.CommentGroup)) {
	if !d.Name.IsExported() {
		return
	}

	s := DocSubject{Kind: SymbolFunc, PkgPath: pkgPath, Name: d.Name.Name, Node: d.Name}
	if d.Recv != nil && len(d.Recv.List) > 0 {
		recv := receiverName(d.Recv.List[0].Type)
		if !ast.IsExported(recv) {
			return
		}

		s.Kind = SymbolMethod
		s.Receiver = recv
	}

	visit(withDoc(s, d.Doc, false), d.Doc)
}

// receiverName returns the type name of a receiver: T for T, *T, T[K] and *T[K].
func receiverName(expr ast.Expr) string {
	for {
		switch e := expr.(type) {
		case *ast.StarExpr:
			expr = e.X
		case *ast.IndexExpr:
			expr = e.X
		case *ast.IndexListExpr:
			expr = e.X
		case *ast.ParenExpr:
			expr = e.X
		case *ast.Ident:
			return e.Name
		default:
			return ""
		}
	}
}

func visitGenDecl(pkgPath string, d *ast.GenDecl, scope GoDocScope, visit func(DocSubject, *ast.CommentGroup)) {
	symbols := scope&ExportedSymbols != 0
	for _, spec := range d.Specs {
		switch s := spec.(type) {
		case *ast.TypeSpec:
			if !s.Name.IsExported() {
				continue
			}

			if symbols {
				doc, shared := s.Doc, false
				if doc == nil && d.Doc != nil {
					doc, shared = d.Doc, len(d.Specs) > 1
				}

				subject := DocSubject{Kind: SymbolType, PkgPath: pkgPath, Name: s.Name.Name, Node: s.Name}
				visit(withDoc(subject, doc, shared), doc)
			}

			if st, ok := s.Type.(*ast.StructType); ok && scope&ExportedFields != 0 {
				visitFields(pkgPath, s.Name.Name, st, visit)
			}
		case *ast.ValueSpec:
			if !symbols {
				continue
			}

			kind := SymbolVar
			if d.Tok == token.CONST {
				kind = SymbolConst
			}

			doc, shared := s.Doc, len(s.Names) > 1
			if doc == nil {
				doc = s.Comment
			}

			if doc == nil && d.Doc != nil {
				doc, shared = d.Doc, true
			}

			for _, name := range s.Names {
				if name.IsExported() {
					subject := DocSubject{Kind: kind, PkgPath: pkgPath, Name: name.Name, Node: name}
					visit(withDoc(subject, doc, shared), doc)
				}
			}
		}
	}
}

func visitFields(pkgPath, typeName string, st *ast.StructType, visit func(DocSubject, *ast.CommentGroup)) {
	for _, field := range st.Fields.List {
		doc := field.Doc
		if doc == nil {
			doc = field.Comment
		}

		for _, name := range field.Names {
			if name.IsExported() {
				subject := DocSubject{Kind: SymbolField, PkgPath: pkgPath, Name: name.Name, Receiver: typeName, Node: name}
				visit(withDoc(subject, doc, len(field.Names) > 1), doc)
			}
		}
	}
}

func withDoc(s DocSubject, doc *ast.CommentGroup, shared bool) DocSubject {
	if doc != nil {
		s.Doc = doc.Text()
	}

	s.Shared = shared

	return s
}
