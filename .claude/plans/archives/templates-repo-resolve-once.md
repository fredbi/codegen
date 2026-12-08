> [!NOTE]
> Last revision: 2026-08-17 (r3 - one pass)
> Archived: 2026-12-08 — landed in go-swagger master with #3545; --allow-template-override is a deprecated no-op.

# Resolve once: go-swagger stops deciding where a template comes from at render time

Plan for the go-swagger side, under [templates-repo-v2.md](../templates-repo-v2.md). Nothing here changes
`go-openapi/codegen`; it is all in the `feat/new-templates-repo` worktree.

## Summary

Today a render decides, per template, whether it comes from the repository or from a file on disk, and a section path
is compiled on the spot when the repository has none. Both are leftovers from a repository that could not hold
everything.

Everything a run renders is resolved when the repository is built. At render time there is one operation left: look
the name up, and fail if it is not there. That removes the disk probing, the on-the-fly compilation, and the last
reason `templateRoots` had to give up scoping.

## Trajectory

1. ✅ Path templates: one file per template, no `define`
   > `{{ define "serverAutoconfigureapiTarget" }}` repeats in the body a name the file path already carries.
   1. ✅ `paths/server/autoconfigureapi/{target,file_name}.gotmpl`, holding the body alone
   2. ✅ the `paths` tree mounted as its own source, rooted so the prefix is dropped, and skipped in the main one
   3. ✅ 44 one-line files rather than 22 two-define ones, each individually overridable by a template directory
2. ✅ `asset:` removed
   1. ✅ gone from `DefaultSectionOpts` and `MarkdownSectionOpts`
   2. ✅ the `TrimPrefix` gone from `pathTemplates` and `render`. A source is a template name, full stop
   3. ✅ the stray `.gotmpl` a configuration may carry is still trimmed, and the name still mangled
   4. ✅ 📚 `docs/reference/templates/template_layout.md` rewritten: it currently tells users to write the prefix
3. ✅ The section plan decides what renders, on its own
   > `shouldRenderApp` mangles a section entry's `Name` and matches it against "main" and "embedded_spec" to apply
   > `IncludeMain` and `ExcludeSpec`. Every other such flag is applied where the plan is built.
   1. ✅ the two flags applied in `resolveSections`, after a configuration has had its say, so a custom layout keeps
      honouring them
   2. ✅ `shouldRenderApp` deleted. `Name` goes back to being a label, read by logs and errors
   3. ✅ a scope that matches the run: `serverMain` and `swaggerJsonEmbed` no longer enter it when the flags say they
      never render
4. ✅ The renderer looks up, and nothing else
   1. ✅ `pathTemplate` takes a name and returns the template, or the error. No inline text, no func map, no
      compilation. The inline fallback is already dead: `configuredPaths` declares those paths as sources
   2. ✅ `render` drops the disk fallback, so a source is a repository template or a failure
   3. ✅ the `executable` interface goes with them, `Template` being the only thing rendered
5. ✅ Scoping always applies
   1. ✅ `templateRoots` returns roots, not a maybe: every source is a repository name now
   2. ✅ `declaresPath` keeps its one job, since a path is shipped or configured
6. ✅ 📚 Documentation: `--template-dir` is the only way to bring a template in, and it is an overlay
7. ✅ One pass, no clone
   > The repository was built twice: once from the embedded assets while the machinery was derived, then again
   > from that one plus whatever a run declares. The first was thrown away by every run that declared anything.
   1. ✅ `repo.TemplateName` names an asset without a repository to ask, which is what let the order change
   2. ✅ `buildTemplates` reads every source at once, after `resolveSections`, scoped to the plan
   3. ✅ `buildMachinery` keeps the language options and the func map, and stops panicking over assets it no
      longer reads
   4. ✅ the test backdoor builds the shipped templates alone, sharing one source list with production

## Actions

### Settled

1. ⛔ **Inner defines are not qualified by their asset.** Names are flat across the repository by design, and the set
   depends on it: `schemaBody` is declared in one file and called from `schema.gotmpl`, `schematype.gotmpl` and
   `schemapolymorphic.gotmpl`. The redundant name goes away by dropping `define`, not by changing the naming rule.
2. ✅ **`asset:` removed outright**, docs updated. It describes where an internal template comes from, which the
   repository resolves long before a render.
3. ✅ **No silent scanning of local folders.** A source names a template; `--template-dir` is the explicit, and only,
   way to bring one in. Later it becomes multiple, with opaque layers.

### 📝 Left

* `--allow-template-override` is dead: protected templates are gone, but the flag is still declared and copied
  into `GenOpts`, where nothing reads it. Remove it, or keep it as a documented no-op
* the two local `replace` directives, which need `codegen` released, which needs `swag/fileutils` landed

### 🔍 Open

* `TemplateOpts` field names. `Name` is a label, `Source` a template reference, `Target` and `FileName` hold template
  text. A rename of the last two to `TargetTemplate` and `FileNameTemplate` is the one that says what the data is;
  the mapstructure keys are unaffected either way. Left out of this pass, since step 3 is what actually makes `Name`
  legible again.

## Appendix - what the `Name` indirection is

`DefaultSectionOpts` puts `main` and `embedded_spec` in a server's Application section unconditionally. At render
time, `shouldRenderApp` mangles the entry's `Name` through `ToFileName(ToGoName(...))` and matches the result against
those two strings, to apply `IncludeMain` and `ExcludeSpec`.

So `Name` carries two jobs: a label for logs and errors, and a key the renderer matches to decide whether the entry
renders at all. That is the level of indirection, and it costs three things:

* a user layout naming its main entry anything else silently loses `--skip-main`, and one that innocently names an
  entry "main" gains it
* the mangling round trip exists only so that "Main" and "MAIN" still match
* the plan claims to render two templates that the flags say it never will, so a scope derived from the plan is wider
  than the run

Every comparable flag - `IncludeParameters`, `IncludeHandler`, `IncludeURLBuilder`, `IncludeResponses` - is applied
where the plan is built. These two are the exception, and the fix is to treat them like the rest.

## Achievements

1. ✅ Resolve once (2026-08-17) ⭐⭐
   * a render is a lookup: no disk probing, no compilation on the spot, no inline fallback
   * 44 path templates, one file each, no `define`; the tree mounted so a file's own path names it
   * `asset:` gone from the shipped sections, from the resolution and from the documentation
   * the two flag-driven entries settled where the plan is built, so the plan is the whole of what a
     run renders and the scope matches it exactly
   * ✅ `templateRoots` returns roots rather than a maybe: the give-up branch is gone, since every
     source is a repository name now
   * ⚠️ breaking for a configuration written with `asset:`, which the documentation now covers
2. ✅ One-pass build (2026-08-17) ⭐⭐
   * `Prepare` reads validate, machinery, plan, normalize, target, build. `Clone` leaves the path a run takes
   * the binding constraint was self-inflicted: `NameOf` being a method meant a repository had to exist to name
     the templates that decide what to build
   * ✅ ❌ first attempt had the test backdoor build every source, which moved an unreadable contrib set from
     `Prepare` to the helper. It now builds the shipped templates alone, from a list shared with production
   * ✅ server, client and cli output byte-identical to master, checked by generating with both binaries
3. ✅ Two manglers reconciled (2026-08-17) ⭐⭐
   * a section source was resolved with swag's mangler and looked up against names made by codegen's. They agree
     on every shipped name, and part on an all-caps segment; `--with-extra-initialisms` fed one and not the other
   * the repository names its own templates now, and swag's mangler keeps naming go identifiers and files
   * guarded: every default section resolves, and no asset's name moves under extra initialisms

## Appendix - the define tension, measured

Counted over the shipped set, contrib and paths left out: **96 defines in 30 files, no name declared twice**. But
78 of the 96 read as local names - `subTypeBody`, `slicevalidator`, `mapcontextvalidator`, `withoutAdditionalBody` -
and only 18 carry the name of the file they live in.

So the corpus does not follow a qualified convention; it follows local names that happen not to clash. They share one
flat namespace, which means a template directory declaring `{{ define "slicevalidator" }}` replaces the shipped one
for every template in the set, silently, because an override across sources is what layering is for.

Two ways out, neither taken yet:

* **report the overrides.** The build knows which names a later source replaced. Handing that list back lets
  go-swagger log it, so an accidental shadowing is visible. Cheap, and no change to the model
* **per-asset namespaces, local first.** What the prototype did: a define resolves within its own asset first, and
  carries a qualified name for anyone else. No accidental capture, at the cost of one namespace per asset and of a
  define reachable under two names depending on where the caller sits
