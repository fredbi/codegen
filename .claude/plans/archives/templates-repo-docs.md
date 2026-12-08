> [!NOTE]
> Last revision: 2026-08-16 (r2 - ported, with your decisions on the API shape)
> Archived: 2026-12-08 — Dump and Documentation ported; data contract rendered by reports; the TEMPLATES.md question moved to templates-repo-document.md.

# Template documentation: what the prototype does, and what to port

Context document for [templates-repo-v2.md](../templates-repo-v2.md).

Subject: `Repository.Dump`, `parseCommentsFor`, `findRootComment` and `markdownTemplate` in
`/home/fred/src/github.com/fredbi/core/codegen/templates-repo`.

Everything marked ❌ below was reproduced by running the prototype, not by reading it.

## The idea is right

Templates are a public interface of a code generator, and nothing documents them today. Reading the structure out of
the parse trees is the only way to keep that documentation honest, since it cannot drift from the templates it
describes. The prototype already gets three things right:

* ✅ comments are read with a second parse in `parse.ParseComments | parse.SkipFuncCheck` mode, so the execution trees
  stay comment-free and the doc pass needs no func map
* ✅ dependencies come from the parse tree, so the "requires" list cannot go stale
* ✅ the output is markdown, which is what a repository of templates wants to ship next to its code

What follows is about the extraction, not the intent.

## ❌ Defects

1. 🔥 **Every file-level docstring is duplicated.** `parse.Parse` puts the root tree into the tree set as well, under
   the file's own name, so `parseCommentsFor` records it once directly and once more while ranging over the set.
   Three comments in, six out:

   ```
   docstrings["documented"] = 6 entries:
       [0] " documented renders a model. "
       [1] " second top-level comment "
       [2] " macroDoc: the doc a Go author would write above the symbol "
       [3] " documented renders a model. "        <- from here on, the same three again
       [4] " second top-level comment "
       [5] " macroDoc: the doc a Go author would write above the symbol "
   ```

2. 🔥 **The dump is not reproducible.** `Dump` sorts by source asset alone, with `sort.Slice`, over a slice built by
   ranging a map. Templates sharing an asset are therefore in no order at all:

   ```
   20 distinct dumps out of 20 runs of the same repository
   ```

   Generated documentation that differs on every run cannot be committed, diffed, or checked in CI.

3. ⚠️ **A docstring is every top-level comment, not a doc comment.** `findRootComment` walks the whole root list and
   concatenates every comment it finds. An incidental note halfway down a file lands in the documentation of that file,
   with nothing to separate it from the description. The name says "root comment", singular; the behaviour is "all of
   them". Comments nested inside a branch are correctly left alone.

4. ⚠️ **A comment above a define documents the wrong thing.** Writing the doc above the symbol is the Go reflex, and
   here it attaches to the file rather than to the define. Only a comment written *inside* the define reaches it:

   ```
   docstrings["macro"] = 1 entries:
       [0] " the doc written INSIDE the define "
   ```

   while `macroDoc: ...`, written on the line above `{{define "macro"}}`, ended up in the file's own docstring, at
   index [2] of the block above.

5. ⚠️ **`Dump` panics on a dump template supplied by the caller.** `WithDumpTemplate` takes arbitrary text, and a
   parse failure panics rather than returning the error `Dump` already has a channel for:

   ```
   Dump panicked on a caller-supplied dump template: template: dumpRepository:1: missing value for if
   ```

6. 📝 **Comment text is not trimmed.** `stripCommentMarks` replaces `/*` and `*/` anywhere in the text and stops there,
   so every docstring keeps its surrounding spaces and newlines, and any occurrence of those two marks inside the prose
   is eaten as well.

7. 🎨 **Markdown details.** The `Requires` heading and the `---` separator sit inside `{{ if .Dependencies }}`, so a
   template with no dependency gets no separator; headings jump from `##` to `####`; there is no index, which for the
   144 templates of a real set is the difference between a document and a wall; and nothing distinguishes a template
   declared by a file from one declared by an inner define.

8. 📝 **No reverse dependencies.** For a macro, "who calls me" is the more useful half. It is a cheap inversion of the
   graph already computed.

9. 📝 **The model is not exposed.** `dumpRepository` and `dumpTemplate` are unexported, so the only way to reshape the
   output is to write a text template. A caller wanting JSON, a Hugo page or a linter over the structure has to render
   markdown and parse it back.

## ✅ What was ported

All nine defects are gone. Your calls on the shape, as built:

* `Dump(w io.Writer, opts ...DumpOption)` - the layout belongs to the call, not to the repository, and the dump
  template is compiled when it runs. `WithDumpTemplate` and `WithDumpFuncMap` are [DumpOption] s.
* `Documentation() (Documentation, error)` - the model, built on demand from metadata captured at build time. Nothing
  of it is prepared while the repository is built beyond the docstrings themselves, which cannot be recovered later.
* `WithParseComments` stays and is now load-bearing: `Documentation` and `Dump` report an error on a repository built
  without it, rather than produce a document with no prose.
* `WithDumpTemplate` is gone from the repository options.
* A clone recomputes everything, docstrings included, since it re-parses from the retained assets.

On the corpus: 52 assets, 144 templates, 10 carrying a docstring, a 31 KB document, identical over six runs. The
`Used by` lists are the part that pays off immediately - `docstring` reports its nine callers, `schemaType` its five.

## Design as built

### Attaching a comment to what it documents

Positions make this work, which I checked before proposing it. A `{{define}}` leaves no node in the file's tree, but
its own tree carries the source offset of its body, and top-level comments carry theirs:

```
top-level nodes of the file tree:
  pos=2    COMMENT "/* documented renders a model. */"
  pos=40   COMMENT "/* it has a second paragraph. */"
  pos=78   COMMENT "/* macro expands the body of a schema. */"
  pos=155  COMMENT "/* other does something else. */"

trees in the set:
  "macro"  root pos=140
  "other"  root pos=208
```

So the rule can be the one every Go author already knows:

* a run of comments separated from a `{{define}}` by nothing but whitespace **documents that define** - the comment at
  78 belongs to `macro`, the one at 155 to `other`
* the leading run at the top of the file, once the defines have claimed theirs, **documents the file** - 2 and 40
* every other comment is a comment, and is ignored
* the text is stripped of its markers and trimmed

That fixes defects 3, 4 and 6 together, and it makes the natural placement the correct one.

### The shape, as built

```go
func (r *Repository) Documentation() (Documentation, error)

type Documentation struct {
	Assets []AssetDoc         // ordered by asset path
}

type AssetDoc struct {
	Path      string          // the mounted asset path
	Templates []TemplateDoc   // the asset's own template first, then its defines, by name
}

type TemplateDoc struct {
	Name         string
	Doc          []string
	Dependencies []string     // direct, sorted
	UsedBy       []string     // sorted
	Inner        bool         // declared by a define statement
	Empty        bool         // holds nothing but white space and comments
}

func (r *Repository) Dump(w io.Writer, opts ...DumpOption) error

type DumpOption func(*dumpOptions) error
func WithDumpTemplate(text string) DumpOption
func WithDumpFuncMap(funcs template.FuncMap) DumpOption
```

Grouping by asset rather than by template is what makes the document readable: it mirrors the tree the author edits,
and it gives the index a natural two levels. Ordering by asset path then by name is what makes it reproducible.

The default markdown layout carries an index with an anchor per asset and per template, the docstrings, and both
directions of the graph. It uses one function, to derive the anchors, which a caller's own layout may use too.

## 🔍 Still open

1. ✅ **Settled**: an asset made of define statements alone declares a template under its own name whose body is empty.
   Those 17 entries of the go-swagger set stay in the document, marked, so it keeps matching what `Get` accepts:
   *"This asset declares define statements only, so the template named after it renders nothing."*
2. ⏳ 🔍 **How much of the template source belongs in the document?** Not the source - but the *data contract* is
   recoverable from the tree, and that is what a customizer actually needs. Prototyped and measured on the corpus,
   see the appendix below. Not built.
3. **Where does the document go?** A `Dump` a caller wires up, or a generate step in this repository that keeps a
   TEMPLATES.md next to the templates and lets CI check it is current. The second is what makes reproducibility pay.

## Appendix - a diagnostic not built

A file-named template with an empty body is a name nobody should ever `Get`: 17 of the 144 templates of the go-swagger
set are that. Refusing to register them, or reporting them, would shrink the namespace to what is meant to be used.
Both v1 and v2 registered them, so this would be a behaviour change rather than a fix, and it is not done.

## Appendix - the data contract is recoverable

The language declares nothing about the data a template runs on, but the tree records every access, and the dot
context can be tracked through range and with. A prototype extracting three things - the data paths a template reads,
the funcmap entries it calls, and the data it hands to each sub-template - gives this on real templates:

```
docstring
  fields: .Ctx  .Lead
  funcs : humanize  lineComment  or

validation/primitive
  fields: .Enum .HasDiscriminator .IsArray .IsCustomFormatter .IsEnumCI .IsInterface .IsNullable .Location
          .MaxLength .Maximum .MinLength .Minimum .MultipleOf .Pattern .ToString .ValueExpression
  funcs : and  escapeBackticks  not  path  printGoLiteral  printf
  calls : validationMaximum with .   validationMinimum with .   validationMultipleOf with .

withoutBaseTypeBody
  fields: ... .AllOf[].Properties[].Required  .Properties[].IsEmptyOmitted  ... (32 paths, nesting resolved)
  calls : structfield with .AllOf[].Properties[]     schemaType with .AdditionalProperties
          privstructfield with .Properties[]         tuplefield with .AllOf[].Properties[]
```

The call shapes are the half that answers the hard question. A define's own field list is relative to whatever it is
handed, which is nowhere written down - but its callers say what they hand it, so `structfield` is documented as
receiving a property, not a schema.

Measured over the whole go-swagger set:

```
field paths extracted : 2027
  rooted at the dot   : 2022 (99.8%)
  context unknown     :    5 (0.2%)   - the dot comes out of a function call
accesses through a local variable, unresolved : 60
fields per template   : median 7, p90 34, max 126
templates called with more than one data shape: 49 of 102
```

Three honest limits, all of which shape how it would have to be presented:

* it is a **lower bound on what is read**, not a statement of what is required: a field read inside a branch may well
  be optional, and the tree cannot say which;
* **49 of 102 templates are called with more than one shape** - `mapvalidator` with `.`, `.AdditionalProperties` and
  `.AllOf[]` - so this is "observed call shapes", never a declared type;
* around 3% of accesses are not resolved: 60 through a local variable, 5 through a function-derived dot.

For the templates with 126 fields the list is a wall, so it would want grouping by prefix or folding. For the median
template, at 7 fields, it is the whole contract on one line.
