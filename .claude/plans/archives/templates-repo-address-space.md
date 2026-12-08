> [!NOTE]
> Last revision: 2026-08-18 (r5 - composition built; go-swagger paused for a funcmap refactor)
> Archived: 2026-12-08 — keys, resolution, Rebase/Merge/Coalesce built and released.

# One address space: paths, keys, and composable repositories

Plan for the next round on `go-openapi/codegen/templates-repo`, under [templates-repo-v2.md](../templates-repo-v2.md).
Nothing here is built yet.

## Summary

Give every template two identities instead of one. A **path** is its address, taken from where it was declared and
never mangled. A **key** is what [Repository.Get] takes, mangled from the path. Sources are declared by path, the
repository answers with keys, and `Key`/`Keys` maps one to the other.

That single change settles four things at once: the flat-define shadowing we parked, the `FromTemplate` naming
hazard, the two-manglers class of bug, and - because rebasing an address space is then a well defined operation -
composing repositories out of smaller ones.

## Context

Three separate findings turn out to be the same finding.

1. **Defines share one flat namespace, named by their author.** 96 defines over 30 files in go-swagger, no collision,
   but 78 of them read as local names (`slicevalidator`, `subTypeBody`). A template set bringing its own
   `slicevalidator` replaces the shipped one for everybody, silently.
2. **`FromTemplate` mangles what looks like a name.** Overriding a capitalised define is a silent no-op:
   `FromTemplate("JustBaseTypeBody", ...)` registers `justBaseTypeBody` and leaves the original standing. That is the
   v1 audit finding, reappearing through the one source that takes a name.
3. **Splitting the template set needs re-addressing.** The target is separate repositories for models, servers,
   clients and doc generators, assembled per generator. That is only expressible if an address space can be moved.

## The model

### Paths

A path is where a template is declared, slash separated, extension trimmed, **never mangled**.

```
asset  templates/schema/body.gotmpl          ->  schema/body
       {{ define "schemaBody" }} within it   ->  schema/body/schemaBody
       {{ define "my/Macro" }}  within it    ->  schema/body/my/Macro     (the slash is literal)
```

A define's name is appended verbatim, so a path does not decompose back into asset and define. That is fine: a path
addresses, it does not parse.

### Keys

A key is `TemplateName(path)`: recased segments, joined. It is what `Get` takes, and what a rendered
`{{ template }}` resolves to once the build has rewritten it.

```
schema/body              ->  schemaBody
schema/body/schemaBody   ->  schemaBodySchemaBody
```

Asset level keys are unchanged from today, which is what keeps go-swagger's own `Get` calls working. Only defines
gain a qualified key, and no go code names one.

### Resolution, and why the build has to rewrite

`text/template` resolves `{{ template "x" }}` against one flat namespace, keyed on the raw name an author wrote. So
paths and keys only work if the build **resolves every invocation to a path and rewrites the node to its key**.

The rule, for a call in a template at path P: mangle the call to a key, then walk outward from P - its own children,
its directory, each enclosing directory, the root. At every level, two things match:

1. **by relative key**, against the templates addressed under that level
2. **by bare name**, against the defines of the assets sitting directly in that level - the sibling shortcut

The first match wins, so the nearest scope shadows the ones outside it. That is what lets a set be reassembled
somewhere else and still resolve to its own macros, while a caller may still reach past them by naming the key.

Two siblings declaring one bare name is an error: nothing about the call says which was meant.

A define is therefore private to its own directory. Reaching one from anywhere else means naming its key, which is
what makes a set of macros a library rather than an ambient namespace.

## Trajectory

1. ✅ The address space
   1. ✅ an asset carries its path; a declared template carries a path and a key
   2. ✅ `Key(source string) (string, bool)` and `Keys() iter.Seq2[string, string]`, so a caller may check what its
      input became. `Get` keeps taking keys; a `Lookup(path)` may come later
   3. ✅ `FromTemplate` takes a path and stops mangling anything the caller did not ask for
   4. ⛔ `NameOf` and `TemplateName` give way to `Key`, one question with one answer
2. ✅ Resolution and rewriting
   1. ✅ resolve every `{{ template }}` by walking the scope chain, by relative key and by sibling bare name
   2. ✅ rewrite the node to the resolved key. A build owns its trees; only [Rebase] and [Merge] copy
   3. ✅ refuse two siblings declaring one bare name, and an invocation that resolves to nothing
   4. ✅ rewrite the cross-directory calls the corpus makes by bare name
3. ✅ Composition
   > Only the addressing changes, so none of these re-reads or re-parses anything.
   1. ✅ `Rebase(source *Repository, base string) *Repository` - every path under base, keys recomputed, invocations
      rewritten
   2. ✅ `Merge(source *Repository, merged ...*Repository) *Repository` - last wins, conflicts reported by `Audit`
   3. ✅ `Coalesce(source *Repository, merged ...*Repository) *Repository` - first wins, later conflicts dropped and
      reported
   4. ✅ func maps combine with the semantics of the operation, key conflicts only, as
      `generator/internal/funcmaps/golang` does it
4. ✅ 🏁 Testing
   1. ✅ the corpus renders identically once every invocation is rewritten
   2. ✅ a set bringing `slicevalidator` no longer captures the shipped one
   ✅ `Rebase` then `Merge` reproduces a single repository built from the same sources
5. ✅ 📚 Documentation: paths against keys, the resolution order, and what composition costs

## Actions

### ✅ Settled

1. **`Merge` is last wins**, no error, `Audit` telling the user what was replaced. That is what stacking sources
   already does, so `Audit` is already its reporter.
2. **`Coalesce` is first wins**, the conflicting later ones dropped.
3. **`Roots`/`WithExtraRoots` are a must have** for the split, since a CLI built on assembled repositories scopes
   itself to what it renders.
4. **`Clone` stays** as the escape hatch. It is a full rebuild by design; the composition operators are not.

5. **Func maps follow the operation.** `Merge` overwrites, `Coalesce` keeps the first, exactly as
   `generator/internal/funcmaps/golang` already does it, and only key conflicts are looked at. Coalescing also drops
   an entry shadowing a builtin, which settles a hazard the documentation work raised separately.
6. **`Get` takes keys.** A `Lookup(path string) (Template, error)` may come later as the other way in.

7. **A bare name reaches siblings, and no further.** Two siblings declaring one is an error. A define is private to
   its directory, which is what makes a rebased set self contained: a caller reassembling several of them cherry
   picks by key and cannot reach a macro by accident.
8. **Nearest wins.** A `server/fred` shadows a root `fred` for callers under `server/`, deliberately.

### 🔍 Open

1. Nothing outstanding on the model. What is left is building it.

## Appendix - what composition costs

Measured over the go-swagger corpus, 96 assets and 191 templates:

```
parse every asset and register       21.8 ms
copy every tree and register          3.4 ms
```

So re-addressing is about six times cheaper than recompiling, which is the case for making `Rebase` and `Merge`
operations of their own rather than sugar over `Clone`.

It is not free, and it is not zero copy. A tree holds the invocation names, so rebasing rewrites them, and rewriting
a tree the source repository still holds would break the immutability claim. `parse.Tree.Copy` is what keeps the two
apart, and it is where the 3.4 ms goes.

## Appendix - what this does to go-swagger

Almost nothing, which is the point.

* asset level keys do not move, so every `Get` in the generator keeps working
* `{{ template }}` calls are rewritten by the build, so no template changes
* only defines gain a qualified key, and no go code names one
* `Audit` starts reporting the defines a contrib set replaces, which is new information rather than a new failure

## Appendix - the bare name fallback, in detail

### What it is

`schemabody.gotmpl` declares `{{ define "schemaBody" }}`. Under the path model that define is addressed
`schemabody/schemaBody`, key `schemabodySchemaBody`. But `schema.gotmpl` calls it as `{{ template "schemaBody" . }}`,
which is neither a path nor a key. Resolution has three steps, and the third is the fallback:

```
{{ template "schemaBody" }} in schema.gotmpl
  1. local     is there a schema/schemaBody ?          no
  2. asset     is there a template with key schemaBody ?   no
  3. fallback  is there any define named schemaBody ?  yes, schemabody/schemaBody  -> rewrite to schemabodySchemaBody
```

### What it resolves, measured

Run over the shipped set and the file paths, 370 invocations:

```
 197  53.2%  by relative key, somewhere up the scope chain
 157  42.4%  by bare name, from a sibling
  16   4.3%  resolve to nothing
   0         sibling bare name conflicts
```

The 16 are calls from a template at the root into a define declared in a subdirectory - `schema.gotmpl` reaching
`serializers/aliasedserializer.gotmpl` for `aliasedSerializer`, or `validation/structfield.gotmpl` for
`propertyValidationDocString`. Seven names, sixteen call sites, and exactly the reach across a directory that the
scheme means to refuse. They are rewritten to name the key.

That is the whole migration: **16 invocations**, against the 173 a scheme without the sibling shortcut would have
needed. Nothing else in the corpus changes, and no bare name is ambiguous today.

## Achievements

1. ✅ The address space (2026-08-18) ⭐⭐⭐
   * a template has an address, never mangled, and a key derived from it. A reference is resolved outward from where
     it was written and the key is written into the parse tree, so nothing resolves again at run time
   * ✅ **the corpus found a hole worth the whole exercise**: renaming a define to its own file's name made the asset
     and the define both answer to one reference, and precedence picked the asset silently - it recursed until the
     suite timed out. A reference two things answer is now refused rather than picked between
   * ✅ go-swagger renamed to suit: files shed what their directory says, defines shed what their file says. Longest
     name 73 -> 53 characters before the second pass
   * ✅ generated output byte-identical for a server, a client, a cli and the markdown, over the whole example set
2. ✅ Reorganising the residuals (2026-08-18, Fred) ⭐⭐
   * the defines-only files unwrapped, which removes the doubled keys and the empty asset each one left behind
   * white space adjusted where a define became a file, which is the one thing the move does not preserve on its own
   * `ensureMachinery` reports through `require` rather than panicking

## Appendix - what reachability turned up

Asked whether `aliasedSerializer` was used - it was, through its key - the same walk reported what is not:

* `schemabodyWithBaseTypeBody`, real content that nothing calls
* `serverParameterBindprimitiveparam`, which renders a newline and is reached only by tests exercising overrides
* 17 empty asset templates, one per defines-only file, which the second pass removes

That walk is [Repository.Documentation]'s `UsedBy` and `Empty` put together, which is the dead-template detection the
documentation plan parked. Worth making a check rather than a probe.

## Achievements, continued

3. ✅ Composition (2026-08-18) ⭐⭐⭐
   * `Rebase`, `Merge` (last wins) and `Coalesce` (first wins) over repositories that stand on their own, func maps
     combining the same way through `codegen/funcmaps`
   * ✅ **the use case moved the API**: a package shipping templates cannot hand out a repository, because a set that
     calls into another one never builds on its own. It hands out sources - `Sources` bundling however many it holds,
     `Rebased` saying where they land - and the assembler reads them all into one build
   * ✅ two packages knowing nothing of each other assemble, each still reaching its own macros where both declare
     one of the same name, and moving a set is one word at the assembler
   * ✅ `WithExtraTokenSeparator('/')` picked up, so an address is recased in one pass rather than segment by segment.
     Checked equivalent on thirteen shapes before switching
   * 📚 the one thing that crosses the line is written down: a set reaching into another names where that one landed,
     so an expected mount point is part of what a package documents

## Appendix - what a package publishes

```go
// what the package hands out, knowing nothing of where it lands
func Sources(opts ...repo.SourceOption) repo.Option {
	return repo.Sources(
		repo.FromFS(templates, "", opts...),
		repo.FromFS(filepaths, "paths", opts...),
	)
}

// what the assembler writes
templates, err := repo.New(
	genmodels.Sources(repo.Rebased("models")),
	genclient.Sources(repo.Rebased("client")),
	// its own: file paths, overrides, a func map
)
```

The residual coupling, left as a convention rather than machinery: `genclient` writing
`{{ template "modelsGoModel" }}` only resolves if the assembler mounts `genmodels` at `models`. The alternatives
were an alias bound by the assembler, or a package declaring the mount it needs. Neither earns its complexity while
one documented line does the same.
