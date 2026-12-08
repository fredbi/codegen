> [!NOTE]
> Last revision: 2026-12-08 (r5 - status review: root reads and weighing shipped; fixture, layout and one gap left)

# The `document` package: analysing templates rather than compiling them

Plan for the analysis work, split out of [templates-repo-docs.md](archives/templates-repo-docs.md), which covers the
documentation that is already built.

## Summary

Move every form of template *analysis* out of the repository and into `templates-repo/internal/document`, and run it
just in time, when a caller asks for it. The repository keeps its one job: read sources, compile, seal. It retains the
sources anyway, so the analyser can re-parse them whenever it is asked, in whatever mode it needs.

The output is a documentation of the templates that no reader can get by opening one file: what data each template
reads, what functions it calls, and what data it hands to the templates it calls.

## Why it goes in its own package

* it is **not on any hot path**. The likely caller is a utility run in CI when building the doc site, not a generator
  producing code
* it is **the only part that needs its own parse mode**. Comments are dropped from execution trees, so the analyser
  parses with `ParseComments | SkipFuncCheck` regardless of how the repository compiled
* it is **where the complexity is going to accumulate**: transitive contracts, root access, presentation. None of that
  belongs next to the build pipeline
* `internal` keeps it out of the public surface, so its types stay free to change while `Documentation` stays stable.
  The repository maps analyser results onto the exported model

## Just in time, from the retained sources

Nothing is captured while the repository is built. `Documentation` re-reads the assets it holds, parses them again with
comments, analyses them, and builds the model. Recompiling is cheap, and it is paid only by a caller who asks.

⛔ **`WithParseComments` is dropped.** It existed because comments had to be read while the templates were compiled or
be lost. With the analysis deferred, the assets are always there, so the option gated nothing but a call that would
otherwise work.

## Trajectory

1. ✅ The package, and the direct contract
   1. ✅ `internal/document` with the AST walk: fields read, root reads, functions called, sub-templates called with
      the data passed to them, and a count of what could not be placed
   2. ✅ the docstring extraction moved there, unchanged in behaviour
   3. ✅ `Documentation` and `Dump` rebuilt on it, just in time. Nothing of it is paid by a build
   4. 📝 the corpus as a fixture, so the numbers below become assertions rather than measurements
2. ✅ The transitive contract
   > A template's fields are relative to its own dot, so composing them across a call means **rebasing**: when A calls
   > B with `.Foo`, every field B reads becomes `.Foo` + that field, for that call site.
   1. ✅ every template is folded once against its own data, then rebased wherever it is called, so the work is done
      once per template rather than once per call site
   2. ✅ a template already being folded is not followed again, and the result says the fold stopped at a loop.
      61 of the 144 go-swagger templates are in one
   3. ✅ no special case for a macro: it is folded against its own data like everything else, which is exactly what
      its caller rebases
3. ✅ Root access — `RootReads` in `reports.Documentation`, rendered as "Reaches back to the root of its own data"
   > `{{ $.Foo }}` reads the data the template was *executed* on. In a called template that is the argument it was
   > handed, not the outermost data, so root access rebases like everything else. Worth reporting on its own, because
   > a macro reaching past its argument is a coupling its signature does not show.
4. ⏳ 🎨 Presentation
   1. ✅ group or fold a large field set - the median template reads 7 fields, the largest reads 126. `weigh` in
      `reports/dump.go` reduces the paths to the fields they hang from, heaviest first
   2. 📝 a layout for the doc site, with whatever front matter it wants
5. ♥️ Desirable, not now
   * **warn in the document when a func map shadows a builtin.** Calling it is reported as a dependency already, but
     the shadowing itself is most likely a bug in the func map, and the document is where it would be noticed
   * **warn in the document on a dynamic call.** A line is emitted today; what is missing is stating plainly that this
     is where static analysis stops, rather than leaving the reader to infer it
   * templates that read a field no other template reads, which usually means a typo
   * templates no top-level template reaches, transitively - dead templates
   * a check that the committed document is current, run in CI. Carried over from the archived
     [templates-repo-docs.md](archives/templates-repo-docs.md) ("Where does the document go?"): a generate step that
     keeps a TEMPLATES.md next to the templates, which is what makes reproducibility pay

## Actions

### Left (2026-12-08)

1. 📝 🏁 The corpus as a fixture (step 1.4), shared with the corpus test planned in
   [templates-repo-v2.md](templates-repo-v2.md). The r4 measurements (1950 reads, 65 root reads, 312 calls, 66 unplaced,
   89 KB) become assertions
2. 📝 🎨 A layout for the doc site (step 4.2)
3. 📝 Join the branches of an assignment (known gap 3), so `{{ $x = .Foo }}` inside an `if` reaches past the block

## Appendix - known gaps

Verified by running the analyser, not by reading it. Ordered by how much they cost a reader.

### Gaps in the analysis

1. ⚠️ **A fold stops at a loop.** 61 of the 144 go-swagger templates call one another in a cycle, and what lies past
   the loop is left out of their closure. Following it further would rebase paths onto themselves without end, so
   there is nothing better to do than say so, which the document does.
2. ⚠️ **A value cannot be followed through a function.** `{{ with pick .X }}`, `{{ range .A | sorted }}`,
   `{{ $x := printf ... }}` and `(index .Items 0).Name` all yield a dot the analysis cannot name, and the accesses
   hanging from it are counted. 11 of them in the go-swagger set, all in one template.
3. 📝 **An assignment does not escape its block.** In `{{ $x := "" }}{{ if . }}{{ $x = .Foo }}{{ end }}{{ $x.Bar }}`,
   `.Foo.Bar` is missed: past the block the analysis reports what the variable was declared with. Getting it right
   means joining the value of every branch, which is not done.
4. ⚠️ **Dynamic invocation is invisible by nature.** `call` is caught and marks the template dynamic, so a reader
   knows the contract is incomplete. A func map that invoked templates by a computed name, helm style, would not be
   caught at all. The corpus has neither.
5. 🎨 **The index of a range stands for no path.** `{{ range $i, $p := .Items }}` binds `$p`, while `$i.Anything` is
   counted as unplaced. Correct, and worth knowing.

### Limits on what the result means, not gaps

* it **closes over every branch**, so it holds what a template *may* read. It is what the data has to be able to
  answer, not a list of what it must hold
* ✅ **a field and a method read alike**, and that is fine as it stands. `.Schema.Validate` is reported as a path,
  which is right either way, since the data has to provide it
* ✅ **a callee called with several shapes gets the union of them**, which is the only promise this can hold: a better
  designed set of templates gets a better documentation out of it
* **builtins are left out** of the functions reported, unless the func map shadows one, in which case calling it is a
  dependency on the map like any other

### Not an analysis problem

* 🎨 the widest `Reads` line of the go-swagger document is 3830 characters, on one line. Grouping by first segment is
  step 4 of the trajectory

### Where it stands on the go-swagger set

```
 1961 paths read directly, 65 of them through $
27157 paths read once the calls are folded in
   11 accesses unplaced, in 1 template of 144
   61 templates whose fold stops at a loop
    0 templates dynamic
   49 distinct func map functions called
```

The fold is what makes the wall unavoidable: `model` reads 7 paths of its own and 5451 once its 54 templates are
folded in. The document reports the count and the fields those paths hang from, some thirty of them, rather than the
list. That keeps it at 126 KB rather than 1.5 MB, and the full list stays in the model for a caller that wants it.
