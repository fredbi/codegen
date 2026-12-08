> [!NOTE]
> Last revision: 2026-12-08 (rev 5: merged in go-openapi/codegen#80)
> Archived: 2026-12-08 — merged in go-openapi/codegen#80; go-swagger integration tracked in codegen-roadmap.md.

# Collect the imports of a generation run

## Summary

The formatter records every import of every generated file in an `ImportsReport`, and `genapp` hands each report to the
callback set by `WithImportsReporter`. Nothing gathers those reports across a run. go-swagger hard-codes the list of
packages it prints at the end of a generation.

This plan adds what a generator needs to print that list from the generated code itself:

1. `formatting` exports a way to tell standard library imports apart.
2. `genapp` exports `ImportSet`. Its `Reporter()` method plugs into `WithImportsReporter` and gathers, across all files,
   the non-std import paths the code keeps and the import paths left in doubt.
3. `WithImportsReporter` becomes variadic, so a set can sit beside other callbacks.

Rev 3 drops the original goal, seeding `require` lines in go.mod. See Appendix B.

## Context

`ImportsReport.Imports()` returns one `ImportRecord` per import, with a `Status`. The kept imports are every status except
`ImportPruned` and `ImportCgo`. Nothing in the report marks an import as standard library: `Certain` is also true for
aliases and resolved names. The stdlib table lives in `formatting/internal/std` (generated, `GeneratedFor = "go1.27"`).

The set holds **import paths, not modules**. `github.com/go-openapi/strfmt/conv` and `github.com/go-openapi/strfmt` are
two entries in one module. Nothing in an import path gives the module split without the go command (Appendix B).

## Trajectory

1. ✅ `formatting`: classify standard library imports
   > Export the table lookup, so callers and `genapp` stop guessing.
   * ✅ `IsStandardLibrary(importPath string) bool`, from `internal/std`
   * ✅ `(*ImportsReport).External() []ImportRecord`: kept imports minus stdlib and `C`
2. ✅ `genapp`: collect import paths across files
   * ✅ `ImportSet` with `Reporter()`, `Paths()` and `InDoubt()`
   * ✅ `WithImportsReporter(reporters ...func(string, *formatting.ImportsReport))`
3. ✅ 🏁 Tests, including `-race` with concurrent `RenderFile`
4. ✅ 📚 Doc comments; `ExampleImportSet` prints the list at the end of a run

## Actions

1. ✅ **`formatting.IsStandardLibrary`**
   - Looks up `internal/std`. A path missing from the table returns false.
   - The table lags newer Go releases: a stdlib package added after go1.27 counts as external until the table is
     regenerated. Document it.
   - No dot-in-first-element fallback: `myapp/models` has no dot and is not stdlib.

2. ✅ **`ImportsReport.External`**
   - Status in {Used, InDoubt, Collision, Dot, Blank} and not stdlib. Blank imports count: the code still needs the package.

3. ✅ **`genapp.ImportSet`** (name and shape settled 2026-12-08)
   - `Reporter() func(string, *formatting.ImportsReport)` adds `report.External()` paths, and `report.PathsInDoubt()`.
   - `Paths() []string`: the non-std import paths, sorted, deduplicated.
   - `InDoubt() []string`: the paths the formatter kept without knowing their name, sorted. These are the "unmatched"
     imports: worth a warning, or a pass through `formatting/resolve`.
   - Holds a mutex: `RenderFile` may run concurrently (`concurrent_test.go`). Zero value ready to use.
   - ❌ Files written unformatted get no report, so their imports are missed. Under `WithSkipFormat` the set stays empty.
     Document it.

4. ✅ **`WithImportsReporter` takes a variadic list** (settled 2026-12-08)
   - Called in order for every formatted file. Repeated options append. Source-compatible with the one-callback form.
   - Skip nil entries, so a caller can pass an optional reporter without a branch.

5. 🏁 **Tests**: `IsStandardLibrary` on `net/http` / `myapp/models` / `golang.org/x/tools/go/ast/astutil`; `External` over
   every status; `ImportSet` across several files with overlapping imports; concurrent `RenderFile` under `-race`;
   several reporters called in order; nil reporter skipped.

6. 📚 **Example**: `ExampleImportSet` renders two templates and prints `Paths()` and `InDoubt()`.

## Achievements

1. ✅ `formatting.IsStandardLibrary`, `formatting.StandardLibraryRelease` (exported alias of `std.GeneratedFor`),
   `ImportsReport.External` ⭐⭐
2. ✅ `genapp.ImportsReporter` (named func type), variadic `WithImportsReporter`, `ImportSet` with `Reporter`, `Paths`,
   `InDoubt` ⭐⭐
3. ✅ 🏁 `TestIsStandardLibrary`, `External` over every status, `TestImportSet` (incl. 16 concurrent `RenderFile` under
   `-race`), `TestImportsReporters` (order, repeated options, nil skipped)
4. ✅ 📚 `ExampleImportSet`; concurrency note in `genapp/doc.go`

## Appendix A — decisions

1. ✅ Name: `ImportSet` collects imports. (2026-12-08)
2. ✅ A type with methods, not a bare map. (2026-12-08)
3. ✅ `WithImportsReporter` takes a variadic list of callbacks. (2026-12-08)
4. ✅ **"Unmatched" = in doubt** (confirmed 2026-12-08). With no module table, the only unmatched imports left are the ones the formatter could
   not name. `InDoubt()` lists them. Confirm this is the list Fred means.
5. ✅ **Import paths, not modules** (confirmed 2026-12-08). If go-swagger's hard-coded list names modules, printing import paths gives a longer
   list. A caller can collapse it by known prefixes itself; `genapp` cannot without the go command.

## Appendix B — ⛔ seeding go.mod (dropped 2026-12-08)

⛔ Fetching versions without the go command costs more than it saves. Kept here for the measurements (go1.27).

A go.mod requiring `github.com/go-openapi/strfmt v0.0.0-00010101000000-000000000000`, one file importing strfmt:

| command                                      | result                                                         |
|----------------------------------------------|----------------------------------------------------------------|
| `go mod tidy`                                | fails: `invalid version: unknown revision 000000000000`        |
| `go get -u ./...`                            | fails, same error                                              |
| `go get github.com/go-openapi/strfmt@latest` | fails, same error                                              |
| `go mod tidy -e`                             | drops the requirement and reports the error; a 2nd tidy needed |
| no require line at all, `go mod tidy`        | works: finds and adds `v0.27.5`                                |

The go command loads the go.mod of every required version before it changes anything. A version that does not exist
breaks every command; a missing requirement costs nothing.

The one go-free source of real versions was `debug.ReadBuildInfo()` (works in test binaries: 7 deps with versions in the
`genapp` test binary), matched against import paths by longest module-path prefix. Dropped with the rest.
