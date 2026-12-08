> [!NOTE]
> Last revision: 2026-12-08 (r5 - status review: released since v0.0.2, adopted by go-swagger master; two tests left)

# templates-repo v2: immutable repository with a cloning builder

## Summary

Replace `go-openapi/codegen/templates-repo` wholesale with the experimental implementation currently living at
`github.com/fredbi/core/codegen/templates-repo`, and use the move as the opportunity to fix the problem both versions
share: **template state is mutated in place, so overrides and clones do not behave as advertised**.

Target API shape: an **immutable** `Repository`, built once from an ordered list of template sources, with
`Clone(source, opts...)` as the only way to derive a different one. Breaking change accepted — go-swagger adapts, and no
other consumer exists yet.

## Context

The current v1 code is a surface adaptation of go-swagger's `generator/template_repo.go`: it compiles, it lints, it has
89.9% coverage, and it is still wrong in the ways that matter. The v2 rewrite fixes the naming and the FS abstraction and
adds real features (overlays, docstrings, coverage instrumentation), but it trades v1's "override contaminates everyone"
for "override is silently ignored", and its `Clone` panics.

* Full findings, with reproductions: [templates-repo-audit.md](archives/templates-repo-audit.md)
* Proposed API, with the rationale behind each decision: [templates-repo-v2-api.md](archives/templates-repo-v2-api.md)
* What the FS layer still needs: [templates-repo-fileutils.md](archives/templates-repo-fileutils.md)
* The documentation feature, analysed: [templates-repo-docs.md](archives/templates-repo-docs.md)
* Template analysis, planned: [templates-repo-document.md](templates-repo-document.md)
* Template coverage, planned: [templates-repo-cover.md](archives/templates-repo-cover.md)

Reference implementation to port from: `/home/fred/src/github.com/fredbi/core/codegen/templates-repo`.

The short version of what the API has to solve:

* dependency resolution must not write into the cache that other holders share (v1 §1-2, v2 §1, §5)
* cloning must actually isolate — including the compiled templates, not just the maps (v1 §2, v2 §3, §5)
* no shared mutable defaults or live func maps escaping the type (v1 §4-5, v2 §4)
* concurrency must be a property of the type, not a comment in the doc (v1 §3, v2 §6)
* overriding must work, by *some* mechanism — none of the three we have does (v1 §6, v2 §1, §2, §12)

## Trajectory

1. ✅ Audit both implementations, record bugs and caveats
2. ✅ **Design the v2 API** — all questions settled bar the package name
   1. ✅ Immutability model: sealed build product, sources retained, no FS field, no mutex
   2. ✅ Derivation: `Clone(source, opts...)` rebuilds from retained sources — no builder, no deep copy
   3. ✅ Dependency resolution: eager, once, at the end of the build, over sorted names
   4. ✅ Override story: `fsutils.OverlayFS` for precedence, source list + mount points for placement
   5. ✅ Naming: per-segment mangling with the `mangling` package next door, no override hook
   6. ✅ `Get` returns our own `Template` value type — `Name` / `Execute`, nothing else
   7. ⛔ Package name stays `repo`, directory stays `templates-repo`
3. ✅ Port the implementation into `go-openapi/codegen/templates-repo` against the agreed API
   1. ✅ Sources (`FromFS` / `FromDir` / `FromTemplate`), mount points, options, error-returning constructors
   2. ✅ Naming contract + `Template` wrapper
   3. ✅ Build pipeline: parse into one shared namespace, check dependencies, seal
   4. ✅ `Clone`
   5. ✅ `Dump`, `Documentation` and the docstrings that feed them
   6. ✅ `WithRoots`, scoping a repository to the templates one generation target executes
4. ⏳ 🏁 Test suite targeting the failure modes the audit found, not just line coverage
   * 📝 deterministic build: same sources twice → identical namespace (v1 §11, v2 §7). No test pins it today
   * 📝 the go-swagger corpus as a golden set for naming and the dependency graph. Still guarded by probes, not CI
   * ✅ override after build reaches every dependent (v1 §1, v2 §1) — `TestOverride`
   * ✅ clone isolation of an *existing* name, both directions (v1 §2) — `TestCloneIsolation`
   * ✅ concurrent `Get` + `Clone` under `-race` (v1 §3, v2 §6) — `TestConcurrency`, `TestCoverageConcurrent`
   * ✅ naming: nested paths, `\` normalization, mount points — `TestSeparators`, `TestTemplateName`, `TestNameOf`
5. ✅ 📚 Documentation: package doc, naming contract, concurrency contract — `templates-repo/README.md` (497 lines)
   * ⛔ migration note for go-swagger: superseded by go-swagger's own "Migrate to v0.37.0" page (#3561)
6. ✅ Released: v0.0.2 (2026-09-03) through v0.0.10 (2026-12-07)
7. ⏳ 🔍 Template analysis in an internal package, run just in time —
   [templates-repo-document.md](templates-repo-document.md)
8. ✅ 🧪 Coverage instrumentation, rebuilt around a line model — [templates-repo-cover.md](archives/templates-repo-cover.md)
9. ✅ `go-openapi/swag/fileutils`, the FS side — see [templates-repo-fileutils.md](archives/templates-repo-fileutils.md)
   1. ✅ `NewOverlayFS` takes varargs
   2. ✅ `MapFS` + `FromRawMap`, written from scratch, 100% covered
   3. ✅ `MustSub`, for a directory that is a constant of the program
   4. ⛔ `Glob` — `fs.Glob` already resolves through `ReadDir`; not needed
   5. ✅ landed and released in `swag/fileutils` v0.29.x
10. ✅ go-swagger side: the path templates live as one file each under an embedded `paths/` tree, mounted as their own
   source — [templates-repo-resolve-once.md](archives/templates-repo-resolve-once.md) step 1
11. ✅ go-swagger side: the roots of a run derived from the `Source` of its sections, handed to `WithRoots` in
   `loadTemplates`. A real client run holds 74 of the 210 templates shipped, a server run 101
12. ✅ go-swagger adoption: master uses the repository since #3545 (not yet in a go-swagger release; last tag v0.36.8)

## Actions

### Left (2026-12-08)

1. 📝 🏁 A determinism test: build the same sources twice, in different `FromFS` orders where the order is not meant
   to matter, and compare `Names`, keys and `Dump` output byte for byte
2. 📝 🏁 A fixture-based corpus test, so the go-swagger naming and dependency graph is guarded in CI. The corpus lives
   in go-swagger, so the fixture is a snapshot copied here, with its own `go.mod` if it needs one
   (see the "testdata as its own module" rule)
3. 🏁 Coverage stands at 93.8% (`templates-repo`), 89.7% (`internal/cover`), 97.8% (`internal/document`), 98.2%
   (`reports`). r4 named the error paths of `readFS` and `Clone` as the gaps; not rechecked since

### Settled: package name

⛔ Keeping directory `templates-repo` and package `repo`. `codegen/templates` would name a package that holds no
templates, and it would collide with go-swagger's own `generator/templates`. The "forces a named import" complaint in
v1 §14 was overstated: Go does not require one when the last path element differs.

## Achievements

1. ✅ Audit of v1 and v2 (2026-08-08) ⭐⭐
   * 19 findings on v1, 12 on v2, criticals reproduced by execution rather than asserted
   * confirmed the two code bases fail the override use case in opposite but equally fatal ways
2. ✅ API design (2026-08-16) ⭐⭐
   * [templates-repo-v2-api.md](archives/templates-repo-v2-api.md) — sealed repository, ordered sources, `Clone` rebuilds
   * one load-bearing consequence: retaining *sources* instead of compiled state removes the deep-clone problem
     entirely, rather than solving it
   * ✅ naming decision validated against the real corpus: per-segment mangling reproduces legacy `swag.ToJSONName`
     on all 56 go-swagger template paths; 1 divergence in 61 cases, on an ALL-CAPS segment no real path uses
3. ✅ FS layer revisited (2026-08-16) ⭐
   * ❌ my first two rounds audited `fredbi/core/swag/fs`, the prototype. `go-openapi/swag/fileutils` already merges
     directories, and adds `mergedDir` on `Open` plus `OpaqueFS`. The prototype fix has been reverted
   * ✅ `NewOverlayFS` switched to varargs, all call sites updated, `-race` green, `golangci-lint` 0 issues
   * ✅ your composition validated on `go-swagger/generator/templates`: 52 templates, exactly the 4 stratoscale files
     overridden, plus a config layer landing 1 more. Opaque variant validated too
   * 🔄 reversed the r1 conclusion — `fs.Sub` re-roots a layer so an override *can* live at a different path, which
     was the whole basis for "don't build the Repository on it"
   * ✅ `MapFS` written from scratch (no `testing/fstest` in the production path): index built once instead of
     rescanned per `ReadDir`, names validated rather than mangled, separators never translated, reads isolated
   * ✅ `MustSub` for constant directories, `fs.Sub` kept for outside input
   * every file in the FS set at 100% statement coverage, package at 98.1%, `-race` green, lint clean
4. ✅ Port, core done (2026-08-16) ⭐⭐⭐
   * v1 deleted, 8 new files: sources, options, naming, template, repository, dependencies, errors, package doc
   * 94.4% coverage, `-race` green, `golangci-lint` 0 issues
   * ✅ **the dependency-resolution machinery is gone.** Parsing every asset into one shared namespace makes an
     override reach its dependents by construction, so there is nothing to graft and nothing to flatten. That is
     v1 §1, v1 §2, v2 §1, v2 §5 and v2 §7 removed at once, rather than fixed
   * ✅ a silent no-op override is now a build error, not a surprise at render time
   * ✅ collision diagnostic: within one source, a name declared twice is an error. Across sources it stays an
     override. Verified against the corpus, which trips none of it - 144 templates, 148 with contrib included
   * ✅ validated on the real corpus: 144 templates from go-swagger's 52 files, every dependency resolving, the
     stratoscale overlay replacing exactly its 4 files and losing none
5. ✅ Scoping by roots (2026-08-17) ⭐⭐
   * `WithRoots(names...)` keeps the named templates and whatever they reach, and prunes the rest out of the
     repository: `Names`, `Get`, the documentation and the coverage all follow
   * the build is now parse → select → register, so a pruned template is never instrumented and never registered.
     Deciding the scope on the call graph needs every asset parsed first, which is what forced the split
   * ✅ the reachable set agrees exactly with `document.Closure`, computed by the analyser from its own contracts,
     on all four go-swagger targets over 210 templates. Two implementations, no divergence
   * ✅ a side effect worth having: an empty-override check that used to run against an instrumented tree, and so
     could never fire under `WithCoverage`, now runs against the parsed one
   * ✅ assets are retained whole, so pruning scopes the repository without closing the door on a wider clone
   * ✅ `Roots()` added once go-swagger needed it: adding a template to a scoped repository means naming it a root,
     while doing the same to an unscoped one prunes everything else away, so a caller deriving one it did not build
     has to be able to tell the two apart
6. ✅ go-swagger scoped by its sections (2026-08-17) ⭐⭐
   * `templateRoots()` reads the section plan, which is already target-specific: one root per entry, plus the two
     templates placing where it writes. 210 → 74 for a client, → 101 for a server
   * scoping is dropped rather than guessed at when an entry names something the repository cannot vouch for - a
     source the renderer reads from disk, or a path a custom directory is expected to bring. The fallback is exactly
     the old behaviour, and it costs one clone rather than the two a check against the built repository would need
   * ✅ measured before choosing: a clone of the shipped set is 21 ms, the reachability walk on top of it 1 ms. A
     check against the derived repository would have meant a second clone, so 21 ms of pure waste on every run
   * ✅ two latent test bugs surfaced: four `TestGenServerIssue890_*` asked for a client run while rendering server
     output, and two of them only passed because the repository held what their own layout excluded
   * ⚠️ a section naming an asset no source declares now fails when the repository is built rather than at the render
     that reaches it. Earlier and complete, but it is a behaviour change for a bad configuration

---

## Appendix — ✅ settled design questions

Your answers, kept for the record. What each one turned into is in
[templates-repo-v2-api.md](archives/templates-repo-v2-api.md).

### Round 1

1. **What does "immutable" cover?**

   > **FRED** The point of the Repository being to rebuild all templates with their dependencies, there is no real
   > alternative to rebuilding the complete tree on an override (suppose you precisely override this tiny dependency
   > that all other templates depend on).
   >
   > Mutation is mostly "copy from, with this and that template" - the envisioned use case is that this may occur
   > perhaps once in a program lifetime, so it is okay to rebuild everything.
   >
   > The API I have in mind would be something like Clone(*Repository, ...Option) *Repository and that would
   > be a deep clone (proposal).
   >
   > **FRED (r2)** yes we keep the sources for cloning and we recompile the complete tree.

   → API doc §1, §3. The repository retains its **sources**, not its compiled state. "Deep clone" is just "build
   again": nothing to copy deeply, and the `fs.FS` field — origin of the half-initialized clone — leaves the type.

2. **Where does dependency resolution live?**

   > My point with v2 was primarily to get read of the "lazy Get" design which prevents any easy concurrent usage
   > (like generating code in parallel). So all dependencies are resolved and compiled eagerly.
   > Mutations are only a "sugar", for instance to add new stuff after some defaults have been loaded at init() time.
   > So we can safely assume that mutation is an ancillary usage, with a one-time mutation only at most.
   >
   > TL;DR:
   > - fast, concurrent Get
   > - eagerly compiled

   → API doc §4. Eager, plus: resolution runs *once, after every source is merged*, over sorted names. v2 resolves
   eagerly but per-load, which is what makes a later override a no-op.

3. **Is the builder additive or does it start from a repository?**

   > **FRED** let's make it a simple function, not a method, like Clone(sourceRepo, options...).
   >
   > The fluent style just adds too much complexity. Overrides are specified as options to the clone.

   → API doc §1. No `Builder` type at all. `New` and `Clone` take the same options.

4. **Do overlays survive as a concept?**

   > **FRED** I'd like to reuse the OverlayFS that we've built (swag/fsutils).
   > Overlays are the way to reproduce the "ContribTemplates" feature of v1, but in a more general way.
   > Callers should have a nice UX to do the following things when building a Repository:
   > - load from embed.FS
   > - load from local FS (possibly re-rooted)
   > - overload any template or sub-dir with a FS (that would be the OverlayFS)
   > - overload any template with []byte (use case go-swagger loading config-driven mini-templates)
   >
   > **FRED (r2)** OverlayFS is a WIP - it has been specifically added to primarily support the Repository use-case.
   > Let's inspect the "swag/fs" fix you're talking about specifically.
   >
   > * FromFS() : ok - root is the "mount point", right?
   > * FromDir() : ok - we should also be able to specify a mount point there (path = path on local os.FS,
   >   root = mount location inside the templates tree)
   > * FromTemplate(name, data): ok - name can be a path ; data is the raw bytes of the template
   >
   > **FRED (r3)** [the contrib override and config-driven examples, composing `fsutils.NewOverlayFS` layers and
   > feeding the result to a single `FromFS(..., "")`]

   → API doc §2. ✅ built on OverlayFS after all, once fixed: precedence is the caller's, expressed as overlay layers on
   *paths*; placement is the repository's, expressed as mount points. `FromTemplate` stays as the one name-level
   override. Validated on the real go-swagger tree — see [templates-repo-fileutils.md](archives/templates-repo-fileutils.md).

5. **What is the concurrency contract we advertise?**

   > **FRED**
   > - concurrent Get
   > - no inner mutex
   >
   > The Repository can be used concurrent while cloning. We can get rid of the Builder object.

   → API doc §3. All three, verbatim.

6. **Coverage instrumentation and docstrings**

   > **FRED** All these additions should be computed at build time and specified as options.
   > One useful case: cloning + adding instrumentation.
   >
   > **FRED (r2)** coverage counters should be a separate object, guarded by a lock (we want to mimic the "atomic"
   > mode of go test cover). Coverage counters are excluded from the immutability claim. We'll come to the
   > instrumentation in a second step, once we have a good sense of how the standard Repository works.

   → API doc §8, deferred to trajectory step 7. Docstrings stay plain build-time by-products.

### Round 2

7. **What does `Get` return?**

   > **FRED** yes good point. At this point 2 ways to do it:
   > * either we expose the narrow template as an interface and return the stdlib Template as an interface
   >   (so the guarantee may always be overturned with a type assertion, but a normal user wouldn't do that)
   > * or we wrap the stdlib template is our own version of Template with Name/Execute (I think ExecuteTemplate is a
   >   footgun: the Repository is precisely making sure that name is resolved with Get)

   → API doc §1: the wrapper. An interface can be asserted back to `*template.Template`, which re-opens `AddParseTree`
   and `Funcs` — the guarantee has to be structural. `Name` / `Execute` only; no `ExecuteTemplate`, no `Unwrap`.

8. **`LoadPlugin`**

   > **FRED** yes this is a drop. What we want is an option to overload a funcmap. Having this funcmap made available
   > from a plugin is a different concern, not addressed here.

   → API doc §5, §6. `WithFuncMap` copies and merges, and `Clone(r, WithFuncMap(extra))` actually takes effect since a
   clone re-parses — unlike v1's `Funcs()` (v1 §4).

9. **Mangling**

   > **FRED** mangling is directly using the mangling package next to that one and there is no override (WithNameFunc
   > is dropped, ToJSONName is replaced by a mangling of the different path parts, path is normalized to "/" - no "\"
   > survives in our namespace of template -)

   → API doc §5. Normalize to `/`, trim extension, split, `Camelize` the first segment and `Pascalize` the rest.
   ✅ validated against go-swagger's 56 real template paths: identical to legacy `swag.ToJSONName` on every one.

10. **Protected templates**

    > **FRED** we drop the "protected template" feature from go-swagger templates (never been useful, unneeded
    > complexity).

    → API doc §1. `SetProtectedTemplates`, `SetAllowOverride` and the concept itself are gone. Precedence is decided by
    the order the caller declares layers and sources — the caller's own choice, so there is nothing to protect against.

11. **`NewOverlayFS` should take varargs**

    → it already does: `NewOverlayFS(base fs.FS, overlays ...fs.FS)`. Left as is — keeping `base` a separate parameter
    is what guarantees at least one layer at compile time, which a bare `layers ...fs.FS` would lose.

### Round 3 — scoping by roots

12. **What happens to a root no source declares?**

    > **FRED** YES (an error)

    → `WithRoots` reports it from `New` / `Clone`, listing every offending name at once. A filter naming a template
    that does not exist would otherwise build a repository that quietly generates nothing.

13. **Is a pruned asset still parsed?**

    > **FRED** YES (everything is still parsed, so a broken template anywhere still fails the build)

    → forced anyway: a template only names itself once parsed, so the call graph the selection reads does not exist
    before then. What pruning relaxes is the *dependency* check, which now runs over the retained set only — a
    template set that is incomplete for the other targets builds.

14. **Do roots accumulate, and do the pruned assets survive?**

    > **FRED** YES (roots accumulate, across Clone too, and assets are retained whole)

    → repeated calls merge rather than replace, so a second `WithRoots` cannot silently drop the first, and a clone
    may add roots to those it inherits. The assets stay whole in the repository, so pruning scopes what is built
    without closing the door on a wider clone.
