> [!NOTE]
> Last revision: 2026-12-16 (r3: split done, 7 commits on `feat/gentesting-port`, pushed; r2: re-export by aliases and wrappers, decided; r1: proposal after Fred's second review round). Companion to [gentesting.md](gentesting.md).

# gentesting: split the flat package

## Summary

Fred's second review round (2026-12-16): the API shape is fine, but `gentesting` is one flat package of 22 files
(3,870 lines without tests) where the driver, the plugin build, the source checks and the contracts all see each other's unexported
code. Move the implementation into `gentesting/internal/...` packages with explicit dependencies; `gentesting`
re-exports the API.

The main dependency to make visible: `Package` and `Entry` serve every contract (`Model` now, a handler contract
later) and do not depend on how the packages were built (plugin today, wasm or a harness later).

## Context

### What the flat package holds today (`feat/gentesting-port` 6d11ce3)

| Area | Files | Depends on |
|---|---|---|
| type strings, value conversion | `typestring.go`, `convert.go` | `reflect` |
| symbols | `symbol.go` (`Symbol`, `SymbolKind`, `reexportable`) | `go/types` |
| loaded values | `entry.go`, `values.go` (`Entry`, `As`), `driver.go` (`Driver`, `Package`) | symbols, type strings |
| plugin backend | `load.go`, `bootstrap.go`, `build.go`, `options.go` (`Build`, `With*`) | loaded values, `x/tools/go/packages` |
| module setup | `pin.go` (`PinHostVersions`), `testutils.go` (`GoModInit`...) | `x/mod/modfile` |
| source checks | `vet.go`, `lint.go`, `godoc.go`, `findings.go`, `golangci.yml` | `go/ast`; no driver |
| contracts | `type.go`, `model.go`, `exports.go` | loaded values, conversion |
| runner | `target.go` (`Target`) | plugin backend, module setup, source checks |

Exported surface: 66 methods (`Entry` 28, `Exports` 11, `Type` 7, `Target` 7, `Package` 6, `Model` 4, `Driver` 2,
`Symbol` 1) and 34 functions.

### Re-exporting has a cost in the docs

Checked on go1.27.4: for `type Model = m.Model` with `m` internal, `go doc -all` prints only the alias line, and
`go doc a Model.Accepts` fails ("no method or field"). pkg.go.dev behaves the same way: the methods are documented
on the internal package's page only. Generic functions (`As[T]`) cannot be aliased: they need a wrapper.

## Proposed layout

```
gentesting/                  the API: aliases, wrappers, doc.go, examples
  internal/
    typeutil/                typeString, typeStringIn, matchesType, convertWant, equalValues   (reflect only)
    symbols/                 Symbol, SymbolKind, Entry, As, Package, Driver   (backend-neutral)
    plugin/                  Build, options, go/packages loading, bootstrap, plugin build/open, reexportable
    modules/                 PinHostVersions, version hint, module path sanitizing, GoMod* helpers
    sourcecheck/             vet, lint (embeds golangci.yml), godoc rules, findings
    contracts/               Type, Model, Exports, ErrorMatcher, Validator, later Handler
    target/                  Target: ties plugin, modules and sourcecheck together
```

Dependencies, bottom up:

```
typeutil   symbols ──► typeutil
           contracts ──► symbols, typeutil        (no plugin)
           plugin ──► symbols                     (no contracts)
modules    sourcecheck                            (independent)
           target ──► plugin, modules, sourcecheck
gentesting ──► all of the above
```

Points to settle:

1. `Driver` moves to `symbols`: it indexes loaded packages, whatever loaded them. `plugin.Build` returns one.
   `Package` needs an exported constructor for the backend (`symbols.NewPackage(path, name, dir, types, syms, values)`),
   because the plugin backend now lives in another package.
2. `reexportable` goes to `plugin`: it says what the plugin bootstrap can re-export, not what a symbol is.
3. `sourcecheck` takes a directory and a `testing.TB`; `Target.ShouldVet` and friends become one-line forwards.
4. The `golangci.yml` embed moves with `lint`.

## Open questions

1. ✅ **How to re-export** (decided 2026-12-16): (a), type aliases, and thin wrappers for functions and generics.
   Forwarding methods are not worth their cost. Keeping public types in `gentesting` with internal functions (c)
   risks import cycles: internal code would need the public types it serves.
2. ✅ Package names: `symbols` and `typeutil` (default taken 2026-12-16, no objection raised).
3. 🔍 `testutils.go` (`GoModInit`, `GoModTidy`, `GoBuild`, `DiscardOutput`...): go-swagger's `gentest` keeps its
   own copy and does not call these. For the move: they stay public (wrappers over `modules`). Drop them later?

## Actions

1. ✅ Fred settles the open questions (items 1 and 2; item 3 deferred)
2. ✅ Move one layer per commit, tests green at each (2026-12-16):
   `typeutil` 24244f8, `symbols` 3ee8be9, `sourcecheck` + `options` bd5ca96, `modules` + `errs` 6150b38,
   `plugin` 4065e9d, `contracts` 32a098d, `target` 69f9c33
3. ✅ go-swagger `feat/gentesting-contract` builds and passes unchanged
4. ✅ pushed to the fork 2026-12-16 (6d11ce3..69f9c33)

## What changed from the proposal

* Two more packages:
  * `internal/options`: `Option` serves both the build and the source checks, so it needs a home neither owns.
    It imports `sourcecheck` for `GoDocScope` and `DocRule`; `sourcecheck` takes plain parameters (`Run`,
    `LintOptions`) and does not import `options` back.
  * `internal/errs`: `Error`, `ErrGenTesting`, `ErrNotSupported`, and `Truncate` (it replaced three copies).
    `modules` and `plugin` return these errors without importing `symbols`.
* `sourcecheck` imports `symbols` for `SymbolKind` in `DocSubject`.
* `plugin` imports `modules` for `VersionHint`.
* The public files of `gentesting`: `driver.go` (aliases of `symbols`, `Build`, `PinHostVersions`), `contracts.go`,
  `options.go` (documented `With*` wrappers, godoc rule types), `target.go`, `doc.go` (a Layout section points to the
  internal pages for the methods), and `testutils.go`, unchanged.
* Coverage: 90.5% over all packages with `-coverpkg=./...` (90.3% before). Per package it looks low because the
  black-box tests stay in `gentesting`.

## Dependencies as built

```
gentesting ─► contracts, errs, modules, options, plugin, sourcecheck, symbols, target
target     ─► errs, modules, options, plugin, sourcecheck, symbols
plugin     ─► errs, modules, options, symbols (and codegen/formatting)
contracts  ─► symbols, typeutil
options    ─► sourcecheck
sourcecheck─► errs, symbols
symbols    ─► errs, typeutil
modules    ─► errs
```
