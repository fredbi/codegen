> [!NOTE]
> Last revision: 2026-12-09 (r4: gentesting plan written and parked)

# codegen: the launchpad to v2

## Summary

`codegen` holds the blocks a template-driven generator is scaffolded from. They are Go-targeted today and the shape is
not: a target is an implementation choice, and another language, a document or another spec could take the same path.

They exist to power go-openapi v2 — not one CLI but several specialized modules, each with a small one, with go-swagger
staying as the catch-all that re-unites them.

**No v2 ships until its parts have.** Each block goes into go-swagger v1 first, replacing machinery that already exists
there, and is judged by one question: *does the go-swagger codebase look in better shape after handing that job over?*
A block that cannot improve it there has not earned its place.

This document is the hub: every plan in this folder hangs off one stream below.

## Context

go-swagger is the right stage for the rehearsal. It already holds most of the use cases a generator meets, in incomplete
or buggy form and at considerable complexity, so a block that simplifies it there has been tested against reality. It is
also released and used, which turns the rehearsal into deployment.

Where things stand on 2026-12-08:

* codegen is released up to **v0.0.10** (2026-12-07). #80 (`ImportSet`, standalone `InitModule` / `TidyModule`) is merged
  and unreleased. **No codegen release until go-swagger integrates #80 through a local `replace`.**
* go-swagger **master** runs on codegen v0.0.10: `templates-repo` (#3545), `formatting` + gofumpt (#3546), `mangling`
  (#3550), `funcmaps` (#3551). This first lot ships with go-swagger **v0.37.0**, not tagged yet (last tag v0.36.8);
  the doc site already carries a "Migrate to v0.37.0" page (#3561).
* `genapp` is the one block go-swagger does not use yet, and the last lot: it ships with go-swagger **v0.38.0**, likely
  end of December 2026. `generator/renderer.go` carries a NOTE saying the render loop will be delegated to it.

## Plans

| Plan | Stream | Status |
|---|---|---|
| [templates-repo-v2.md](templates-repo-v2.md) | 1 | ⏳ released and adopted; 2 tests left |
| [templates-repo-document.md](templates-repo-document.md) | 1 | ⏳ shipped; corpus fixture, doc-site layout, 1 analysis gap left |
| [gentesting.md](gentesting.md) | 3 | 🔍 r2, parked 2026-12-09: backend and black-box scope settled; lint open; nothing built |
| [gentesting-deferral-probe.md](gentesting-deferral-probe.md) | 3 | companion: the `t.Parallel()` deferral probe |
| [deconflicters-package.md](deconflicters-package.md) | 6 | 🔍 for review, nothing built |
| [deconflicters-survey.md](deconflicters-survey.md) | 6 | context for the above; package-level references stale since 418e80c69 |
| [archives/genapp-import-set.md](archives/genapp-import-set.md) | 1, 2 | ✅ merged in #80 |
| [archives/rooted-genapp.md](archives/rooted-genapp.md) | 1 | ✅ shipped in 0b48dbc |
| [archives/go-formatter.md](archives/go-formatter.md) | 1, 2 | ✅ shipped in 54b3796, adopted by go-swagger #3546 |
| [archives/go-formatter-findings.md](archives/go-formatter-findings.md) | 1 | ✅ companion of the above |
| [archives/templates-repo-roots-before-funcs.md](archives/templates-repo-roots-before-funcs.md) | 1 | ✅ shipped in 6bebcd0, v0.0.3 |
| [archives/templates-repo-address-space.md](archives/templates-repo-address-space.md) | 1 | ✅ keys, resolution, composition |
| [archives/templates-repo-resolve-once.md](archives/templates-repo-resolve-once.md) | 2 | ✅ go-swagger side, landed with #3545 |
| [archives/templates-repo-cover.md](archives/templates-repo-cover.md) | 1 | ✅ `internal/cover` |
| [archives/templates-repo-docs.md](archives/templates-repo-docs.md) | 1 | ✅ `Dump`, `Documentation` |
| [archives/templates-repo-v2-api.md](archives/templates-repo-v2-api.md) | 1 | ✅ design, built |
| [archives/templates-repo-fileutils.md](archives/templates-repo-fileutils.md) | 1 | ✅ released in swag/fileutils v0.29.x |
| [archives/templates-repo-audit.md](archives/templates-repo-audit.md) | 1 | ✅ context; v1 deleted |

## Trajectory

1. ✅ **Rendering** — one way to turn a template into a formatted file on disk, with no toolchain in the loop
   > Built and released: `templates-repo`, `funcmaps`, `mangling`, `formatting`, `genapp`.
   > Leftovers live in [templates-repo-v2.md](templates-repo-v2.md) and [templates-repo-document.md](templates-repo-document.md).

2. ⏳ **Integration** — replace go-swagger's machinery package by package, and decide where to stop
   1. ✅ `templates-repo` — go-swagger #3545
   2. ✅ `formatting`, with gofumpt — #3546; `--with-custom-formatter` kept as a deprecated flag
   3. ✅ `mangling` — #3550
   4. ✅ `funcmaps` — #3551, go-swagger's own funcmaps reduced to a dispatcher over codegen
   5. ⏳ `genapp` — the render loop, go.mod init and tidy, and the imported-packages list
      * ⏳ go-swagger integrates #80 through a local `replace`: `genapp.InitModule`, `genapp.TidyModule`, and
        `ImportSet` or `ImportsReport.External` in place of the hard-coded list of packages it prints
      * 📝 go-swagger passes `WithGoVersion` explicitly: the default follows the toolchain that built the binary
      * 📝 then cut a codegen release
   6. ⏳ go-swagger v0.37.0 ships steps 1 to 4 (not tagged on 2026-12-08)
   7. 📝 go-swagger v0.38.0 ships step 5, `genapp` — likely end of December 2026
   8. ⏳ 🔍 write down what the handover cannot use: that list is the specification for streams 3 to 6

3. ⏳ 🏁 **Testing generated code** (`gentesting`) — test what generated code *does*, not how it is spelled
   > Objective: drastically reduce the regexp checks on generated source. A driver compiles the generated package, runs
   > `go vet` and the linters on it, then black-box tests its behaviour: it exports these types, this constructor
   > returns that, this marshaling round-trips.
   >
   > Proving ground: go-swagger's generator tests. 34,870 lines, 15,614 of them in files carrying 1,446 `assertInCode`
   > and friends. They break on whitespace and pass on code that is wrong in ways the pattern does not cover.
   >
   > Prototype: `fredbi/core/codegen/gentesting` (1,288 lines). Its `Builder` parses the package, writes a `main.go`
   > that re-exports every exported symbol, builds it with `-buildmode=plugin`, and indexes the symbols by kind for a
   > driver. Open there: multiple packages (its TODO), the vet and lint steps, the assertion library. The plugin route
   > rules out Windows. go-swagger carries a similar POC in `generator/internal/gentest`.
   >
   > In codegen: `gentesting` is a placeholder (`doc.go`, `testutils.go`, 0% coverage, untouched since 2025-10).
   >
   > Plan: [gentesting.md](gentesting.md). Reflection through the plugin first; a JSON interface for a cross-platform
   > subset; tests deferred so one build serves a whole batch.

4. 📝 **Extensibility** — let a user plug in more than funcmaps (formats, producers and consumers), portably
   > Not started. Native plugins exist in go-swagger, limited to funcmaps.

5. 📝 **Settings** — something like go-swagger's `GenOpts`, but easy to work with from inside a template ⚠️ *not
   provable in go-swagger*
   > Objective: a template checks an option in a readable, explicit way. Settings are sectioned; enums read like enums
   > from Go and from a template, single-valued where a choice is exclusive and union-valued where several may be
   > ticked.
   >
   > Prototype: `fredbi/core/genmodels/generators/common-settings` (640 lines): typed `uint8` enums with `String`,
   > `FromString`, `DocString`, and `Is` (exclusive choice) or `Has` (union). It does not satisfy. go-swagger's knobs
   > are what we are moving away from, so it is judged on new generators, and its design has to stand on its own
   > reasoning.

6. 🔍 **Deconfliction** — a formal, systematic way to keep generated names apart, for codegen v2
   > go-swagger applies basic deconfliction, case by case, and will keep doing so in v1.
   > [deconflicters-package.md](deconflicters-package.md) proposes the package: a scope of taken names, strategies tried
   > in order, a result that records which strategy fired. Nothing built. go-swagger gathered its package-name helpers
   > into `generator/internal/pkgnames` (418e80c69, 2026-12-06), which is input for the design.
   >
   > `mangling` makes a name safe; nothing makes it unique in a namespace. Whether choosing the packages themselves
   > (layout) belongs here too stays open.

7. ⏳ 😇 **The repository itself**
   1. ✅ README with Dependencies and Roadmap sections (de358bc)
   2. ✅ module tagging settled: one tag per module and release (`v0.0.10`, `mangling/v0.0.10`, ...)
   3. ⏳ a README per package: `mangling`, `templates-repo`, `templates-repo/reports` have one; `formatting`,
      `funcmaps`, `genapp` do not
   4. 📝 the README roadmap reads "`genapp`: stable API. No immediate plans"; #80 made that line stale

## Actions

In priority order.

1. ⚠️ **go-swagger integrates `genapp`** through a local `replace` (stream 2.5), starting with the standalone
   `InitModule` / `TidyModule` and the imported-packages list. API tweaks to #80 are still free until the release
2. 📝 **Cut the codegen release** once that works, so go-swagger v0.38.0 (likely end of December) can require it.
   v0.37.0 needs nothing new from codegen: it runs on v0.0.10
3. 📝 🏁 **The corpus fixture**, shared by two plans: a determinism test and a golden naming/dependency test in
   [templates-repo-v2.md](templates-repo-v2.md), and the analyser numbers in
   [templates-repo-document.md](templates-repo-document.md)
4. 📝 📚 READMEs for `formatting`, `funcmaps`, `genapp`, and the stale `genapp` line in the README roadmap
5. 🔍 Settle the deconflicters scope model ([deconflicters-package.md](deconflicters-package.md), action 1), after
   re-reading go-swagger's `pkgnames`
6. 🔍 Decide when stream 3 starts. It is the largest piece of work, and go-swagger spends most of its test upkeep on
   the generator tests. [gentesting.md](gentesting.md) r2: the port and the deferred batch come first
7. 🔍 Stream 5 needs a design round on paper before any code; the `common-settings` prototype is the counter-example

### Backlog, carried from archived plans

* ♥️ 😇 `FromDir` reads through `os.DirFS`, which does not resist symlink escapes. `os.OpenRoot(dir).FS()` is the
  hardened swap (from [rooted-genapp.md](archives/rooted-genapp.md), Appendix A). Still `os.DirFS` in
  `templates-repo/sources.go:218`
* ♥️ 🧪 Debug instrumentation, the third leg of coverage (from [templates-repo-cover.md](archives/templates-repo-cover.md))
* 🔍 go-swagger: rename `TemplateOpts.Target` / `FileName` to `TargetTemplate` / `FileNameTemplate` (from
  [templates-repo-resolve-once.md](archives/templates-repo-resolve-once.md))
* 🔍 Read the import-block churn in the go-swagger fixtures, since our grouping differs from goimports twice over. Not
  checked during this review whether #3546 already did it

## Achievements

### Stream 1 — Rendering

* ✅ `formatting`, toolchain-free (`54b3796`) ⭐⭐⭐ — [go-formatter.md](archives/go-formatter.md)
* ✅ `genapp` ported onto it (`e0dc25d`), confined by `WithRoot` (`0b48dbc`) ⭐⭐ —
  [rooted-genapp.md](archives/rooted-genapp.md)
* ✅ `templates-repo` v2: sealed repository, composition, scoping, coverage, documentation ⭐⭐⭐ —
  [templates-repo-v2.md](templates-repo-v2.md) and the archived templates-repo plans
* ✅ `ImportSet`, `IsStandardLibrary`, standalone `InitModule` / `TidyModule` (#80, 2026-12-08) ⭐⭐ —
  [genapp-import-set.md](archives/genapp-import-set.md)
* ✅ Released v0.0.2 (2026-09-03) through v0.0.10 (2026-12-07)

### Stream 2 — Integration

* ✅ go-swagger master on codegen: templates (#3545), formatting (#3546), mangling (#3550), funcmaps (#3551) ⭐⭐⭐
* ✅ funcmaps and mangling extended for go-swagger's needs (#72, #73, #75, `GoMangler.JSONName`)

## Appendix: what could go wrong

* ⚠️ **The rehearsal can be failed.** A block that does not improve go-swagger was designed for an imagined caller.
  Finding that out is the point, and the answer may be to change the block.

* ⚠️ **Deployment cuts both ways.** What goes into a released tool has to be good enough to keep. go-swagger master
  carries four blocks that no go-swagger release has shipped yet. v0.37.0 puts them in front of users, and v0.38.0
  adds `genapp` a few weeks later.

* 🔍 **Stream 5 has no proving ground**, so it needs a design round on paper and reviewers who will argue with it.

* ❌ **Stream 3 is the largest piece of work by some distance.** An assertion library is a lot of surface, and a harness
  that defers tests across a single build is a scheduler.

* ⛔ **The data model stays out.** `GenSchema`, `GenOperation` and the analysis around them are spec-shaped and belong to
  the generators. This repository holds blocks; it does not know what an OpenAPI document is.
