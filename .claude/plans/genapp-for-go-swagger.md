> [!NOTE]
> Last revision: 2026-12-26 — v0.0.13 follow-ups done on `feat/package-import-group` (`f0b7f82`, `111e4f4`); release next.
> 2026-12-25 — all commits done, plus `Unformatted` in `Render`, the `doc.go` rewrite and the README
> roadmap line; squashed into `84d2873` on `feat/genapp-for-go-swagger` (backup branch
> `backup/genapp-for-go-swagger-unsquashed`), pushed to the fork as a backup. No release yet: go-swagger migrates
> first, in its own worktree, against this branch; merge and tag v0.0.12 once that works. D3 settled: `ErrKept`.
> 2026-12-24 — Fred's decisions: one branch, merged in one go; D1 `Unformatted()`, D2 `RenderBytes`, D4 `0o644` / `0o755`.
> First draft 2026-12-24, from go-swagger's gap list
> ([genapp-renderer.md](../../../../go-swagger/go-swagger/.claude/plans/genapp-renderer.md), rev. 2026-12-15) read against
> `genapp` on master (`6c8dbdc`).

# genapp for go-swagger

## Summary

go-swagger v0.39.0 replaces its `renderer` (`generator/renderer.go`) with `genapp.GoGenApp`. The go-swagger study found
five gaps in `genapp` (G1–G5), a doc error (G6) and one nice-to-have (G7). This plan orders the codegen work: six commits on one branch, merged in one go,
then tag v0.0.12 and bump go-swagger. Rule from `release-v0390.md`: fix `genapp`, do not work around it in go-swagger.

The heart of the work is one API change: `RenderFile` takes per-call options, and a new `RenderBytes` returns the bytes
`RenderFile` would write. G1, G2 and G7 hang on it. G3–G6 are independent and small.

## Context

What `renderer.writeTo` does per file, and where `genapp` stands:

| go-swagger step | genapp today | gap |
|---|---|---|
| `SkipExists`: keep `configure_<name>.go` once written | nothing | G7 (go-swagger can keep its `Stat`) |
| render | `execute` | — |
| `MkdirAll(dir, 0o755)` | `root.MkdirAll(dir, 0o750)` | G3 |
| format unless `TemplateOpts.SkipFormat` | `WithSkipFormatFunc(func(target string) bool)`, app-wide | G2 |
| `VerifyFile(path, bytes)` or `os.WriteFile(…, 0o644)` | always writes, `Chmod(0o640)` | G1, G3 |
| `BaseImport` before any file exists | `EnclosingModule`, `PackagePath` as methods; `New` needs templates | G4 |
| `resolveGoModFile` skips a `go.mod` it cannot stat (WASI `EBADF`) | `readModulePath` fails on any error but `ErrNotExist` | G5 |

Facts checked on 2026-12-24:

* go-swagger already formats through `codegen/formatting` (`generator/internal/language/golang.go`): `WithImportGroups`,
  `WithForceImportsPruning`, `WithPackagesUnderSeveralNames`, `WithGoFumpt`. Item 9 of the study (formatter parity) needs no
  `genapp` change: pass the same list to `WithFormatOptions`.
* `os.Root` builds on `wasip1`: `os/root_openat.go` and `root_unix.go` carry `unix || windows || wasip1` (Go 1.27.5). Whether
  it behaves under a preopen is still to see on a runtime (G5).
* codegen's floor is go 1.26, so `os.Root.Link` (Go 1.25) is available for G7.
* Inside codegen, only `genapp`'s own tests call `RenderFile`. go-swagger calls `genapp.InitModule` only. Adding a variadic
  parameter to `RenderFile` breaks no caller.
* The go command's `findModuleRoot` takes a directory as a module root when `Stat(go.mod)` succeeds on a non-directory, and
  walks on otherwise. A `go.mod` it found but cannot read, or one with no `module` line, is an error. G5 copies that rule.

## Trajectory

1. ✅ Small, independent changes
   1. ✅ Commit 1: G6 doc fix and G4 package functions `EnclosingModule(dir)`, `PackagePath(dir)`, `ModuleRequired(dir)`
   2. ✅ Commit 2: G5, skip a `go.mod` that cannot be stat'ed, as the go command does; wasip1 probe passes
   3. ✅ Commit 2b: GOPATH matching follows the go command's `search.InDir` (item 10)
   4. ✅ Commit 3: G3, modes `0o644` / `0o755` minus the umask, `WithFileMode`, `WithDirMode`
2. ✅ Per-file rendering
   > One idea per commit: options first, then the bytes, then write-once.

   1. ✅ commit 4: G2, `RenderFile(target, name, data, opts ...FileOption)` with a per-call format choice
   2. ✅ commit 5: G1, `RenderBytes(target, name, data, opts...) ([]byte, error)`, same target rules as `RenderFile`
   3. ✅ commit 6: G7, a write-once `FileOption` checked inside the root
3. ✅ Release (v0.0.12, 2026-12-25)
   1. ✅ README and `doc.go` pass over the new API [📚]
   2. 📝 Tag codegen v0.0.12, after go-swagger's migration works on the branch; one bump commit in `release-v039`
4. ✅ Base import (study item 8): `HasSuffix` is a go-swagger bug; GOPATH matching follows `search.InDir` (commit 2b)
5. ⏳ v0.0.13: hand go-swagger's remaining module chores to `genapp`
   1. ✅ `WithPackageImportGroup(bool)` (branch `feat/package-import-group`): go-swagger builds the app first, then
      calls `app.InitModule`
   2. ✅ `EditModule` and `WithReplace` (`111e4f4`); go-swagger's gentest uses them on `feat/genapp-modules`
   3. 📝 Release v0.0.13, then bump go-swagger (its branch builds with a gitignored `go.work` until then)

## Actions

### 1. Small, independent changes

1. ✅ **G6 + G4** (commit 1, `a1012c8`)
   * `doc.go`, section "Modules": the "reads the environment never" sentence is wrong, `goPath()` reads `GOPATH` and the home
     directory. Rewrite: only `PackagePath` reads them, and only when no `go.mod` covers the path
   * Package functions `EnclosingModule(dir)`, `PackagePath(dir)`, `ModuleRequired(dir)`. The methods call them with
     `g.outputPath`, as `InitModule` and `TidyModule` already do
   * go-swagger `generator/module.go` and `BaseImport` call them before any `GoGenApp` exists
2. ✅ **G5 unreadable go.mod** (commit 2, `66fc9ef`)
   * `EnclosingModule` walks on when `Stat(go.mod)` fails, whatever the error, or when `go.mod` is a directory. Once `Stat`
     succeeds, a read failure or a missing `module` line stays an error (go command behaviour; study item 8, third bullet:
     keep `genapp`'s error, go-swagger's silent skip goes)
   * Test: `EBADF` cannot be produced on Linux on demand. Put the `Stat` behind an unexported package variable and inject the
     error in an internal test. Add a `go.mod` directory case, which needs no seam
   * ✅ wasip1 probe (2026-12-24): a program under wazero with `-mount host:/work` calls `EnclosingModule("/work/out")`.
     Before: `open /go.mod: Bad file number`. After: `ErrNoModule`. `InitModule`, `PackagePath`, `os.OpenRoot` and
     `root.Create` work inside the preopen
   * ❌ `GOOS=wasip1 go test ./genapp` under wasmtime and wazero: 4 tests fail in setup, not in `genapp`. The runtimes refuse
     absolute symlinks (`Operation not permitted`), and the socket case gets no error. Skip them on wasip1 if we ever add a
     wasip1 CI job; not planned
3. ✅ **G3 file modes** (commit 3, `1b877b9`)
   * Default `0o644` / `0o755`. Drop both `Chmod(filePerm)` calls (`writeFile`, `dumpUnformatted`): `createTemp` opens with
     `O_CREATE` and the mode, which goes through the umask
   * `WithFileMode(fs.FileMode)`, `WithDirMode(fs.FileMode)` on the app. `InitModule` (package function) uses the defaults;
     `GoGenApp.InitModule` uses the app's modes
   * Release note: files written by v0.0.11 were `0o640`; v0.0.12 writes `0o644` minus the umask (`go mod init` uses `0o666`)
   * Test the umask: `syscall.Umask` in a unix-only test, not parallel

### 2. Per-file rendering

4. ✅ **G2 per-call format choice** (commit 4, `13ae186`)
   * New type `FileOption`; `RenderFile` gains `opts ...FileOption`
   * First option: skip formatting for this file. Precedence: `WithSkipFormat(true)` (debug switch) skips everything; else
     the per-call choice; else `WithSkipFormatFunc`; else the `.go` rule
   * `WithSkipFormatFunc` keeps its signature. go-swagger sets the per-call option from `TemplateOpts.SkipFormat`, which also
     carries the user's `skip_format` key
   * D1 below: the option's name
5. ✅ **G1 verify mode** (commit 5, `bd901d8`)
   * `RenderBytes(target, name, data, opts ...FileOption) ([]byte, error)`: `checkedTarget`, render, format by the same rules
     as `RenderFile`, return a copy (the pooled buffer goes back). Nothing touches the disk
   * Same target checks as `RenderFile`, so `swagger verify` fails where `swagger generate` fails (B1 of the study)
   * A format failure returns the error and no bytes; there is nowhere to dump. go-swagger's verify path already returns an
     error there
   * Imports reporters run, as for `RenderFile`: verify gets the same `cmd.imports`
   * Refactor `RenderFile` onto the same steps where it costs nothing. It may keep formatting straight into the temporary file
   * D2 below: `RenderBytes` or a `WithSink` app option
6. ✅ **G7 write-once** (commit 6, `7e83720`): `KeepExisting()`, `ErrKept`
   * A `FileOption` that leaves an existing target alone. Check with `root.Lstat` before rendering, as go-swagger does, so a
     kept file costs no render
   * Close the race between check and write: commit with `root.Link(temporary, rel)`, which fails on an existing name, then
     remove the temporary. The rename path stays for normal files
   * The caller must learn the file was kept (go-swagger counts written files). D3 below

### 3. Release

7. ✅ `doc.go` names the new API, with "Where the code lands" rewritten around the three cases; README roadmap line on
   `genapp` updated [📚]
8. ✅ Merge and tag v0.0.12 once the go-swagger migration works against `feat/genapp-for-go-swagger` (Fred,
   2026-12-25). Fixes found by the migration land on this branch first. Bump go-swagger `release-v039` in one commit

### 4. Base import (study item 8)

9. ✅ **`HasSuffix` quirk**: a go-swagger bug (Fred, 2026-12-24). `genapp` always joins. A fixture that depends on it gets fixed
10. ✅ **Symlinks under GOPATH** (commit 2b, `2c74e85`). The go command walks up to `go.mod` by name (`findModuleRoot`,
    `modload/init.go`), and matches a directory against GOPATH/src with `search.InDir`, which tries the paths as written, then
    with the target resolved, then GOPATH resolved, then both. `gopathPackage` tries two of the four. Make it try all four,
    as `search.InDir` does; skip a resolution that fails (a target that does not exist yet). Module mode needs nothing: the
    module directory comes from the target's own walk, so both paths share one spelling
11. ✅ **No `module` line**: an error (Fred, 2026-12-24). Either no `go.mod` or a valid one; `genapp` already does this

### 5. v0.0.13 follow-ups (Fred, 2026-12-26)

12. ✅ **`WithPackageImportGroup(enabled bool)`**. Fred's decisions: this name, the package path (not the module path),
    fail the format when `PackagePath` fails. `fileFormatOptions` resolves `PackagePath` for each formatted file, before
    the template runs: no state in the app, a `go.mod` written after `New` applies to the next file, and a failure
    leaves nothing on disk (no `.unformatted`). Cost measured: 26 µs per call, ~17 ms for go-swagger's 653 testdata
    files. The group goes after those of `WithFormatOptions`, where go-swagger puts its import path today
13. ✅ **Module edits for `gentest`** (`111e4f4`). Fred: the build-info reading stays in gentest. `EditModule(dir, ...)`
    and `app.EditModule` edit an existing go.mod in pure Go with the `InitModule` options; `WithReplace(old, new,
    newVersion)`, a directory when newVersion is empty. Fixed on the way: `markIndirect` marked only the first indirect
    requirement (worth its own `fix` commit before merging). Checked end to end: `InitModule`, `EditModule` with a
    local replace, `TidyModule`, `go run`. Was: `GoModTidy` runs `go mod edit -require` for the go-openapi deps of the test
    binary (`debug.ReadBuildInfo`), then `TidyModule`. `GoModReplace` has had no caller since `c32e2d574` (it pointed
    the generated module at the local go-swagger checkout). Fred wants the replace hack as a `genapp` option, to pare
    down `gentest`. The replace is live in two tests: external types (go-swagger itself to the checkout) and external
    models (`go mod edit -replace` through `GoExecInDir`)

### Decisions for Fred

* ✅ **D1** `Unformatted()` (Fred). Was: proposal `Unformatted()`. Alternative: `FileFormat(bool)`, which can also force
  formatting of a non-`.go` target. go-swagger needs only the skip
* ✅ **D2** `RenderBytes` (Fred: simpler). Was: proposal `RenderBytes`. It gives a primitive that tests (and gentesting) can use, and keeps the
  app free of a write policy. `WithSink(func(target string, content []byte) error)` keeps go-swagger on one call path but adds
  a mode to every write path, `InitModule` included, or leaves it out and surprises
* ✅ **D3** `ErrKept` sentinel (Fred, 2026-12-25). Options: a sentinel error (`ErrKept`, `errors.Is`), or a pointer the option fills
  (`KeepExisting(&kept)`). I lean to the sentinel: it works through `RenderBytes` too, and go-swagger already checks errors
* ✅ **D4** yes (Fred). Was: confirm `0o644` / `0o755` as defaults. I guess `0o640` was chosen to please gosec (G302/G306 flag modes above
  `0o600`); the repo config does not tune gosec. If it flags `0o644`, one `//nolint:gosec` with the reason (generated source
  is meant to be read by others)

## Achievements

_None yet._

## Appendix: risks

* commit 4 and commit 5 both touch `writeFile`. Land them in order, not in parallel
* G5 changes an error into a skip. A `go.mod` with bad permissions (`Stat` works, read fails) still errors, so the change
  only reaches paths the process cannot even stat
* G3 changes modes for every `genapp` user, not only go-swagger. The only other user today is go-swagger's `InitModule`
