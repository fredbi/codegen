> [!NOTE]
> Last revision: 2026-08-24 (implemented, on branch `rooted-gen`)
> Archived: 2026-12-08 — shipped in 0b48dbc (#35); the FromDir hardening note moved to codegen-roadmap.md.

# Rooted generation: confine what genapp writes

## Summary

`genapp` writes wherever the caller points it, and a caller may point it with a path it did not choose itself — a
target name that came out of a spec, a template, or a CLI flag. Nothing today stops a write from landing outside the
output path.

The plan adds an opt-in root confinement built on `os.Root`, rejects a target that is absolute or that climbs out of
the output path, and stops the one write that still follows a symlink. This is prophylactic work: no exploit is known
against a real generator, and the point is to leave nothing for a scanner to flag.

Scope settled with Fred on 2026-08-24: **genapp writes only**. Reads stay unconfined, and `templates-repo` is out of
scope (see Appendix A).

## Context

Everything below was measured on this machine (toolchain go1.27, module directive `go 1.25.0`), not inferred from the
documentation. The probe programs are gone; the findings are what matters.

`os.Root` gives us what we need at go 1.25.0 with no version bump: `MkdirAll`, `Rename`, `Chmod`, `WriteFile`,
`Lstat`, `Remove` and `OpenFile` all landed in 1.25, `OpenRoot` itself in 1.24.

### What os.Root does and does not do

| probe                                          | result                                                     |
|------------------------------------------------|------------------------------------------------------------|
| `Root.OpenFile` through an escaping symlink     | rejected, `path escapes from parent`                        |
| `Root.MkdirAll` through an escaping symlink dir | rejected                                                    |
| `Root.Stat("/etc/passwd")`                      | rejected — absolute paths are **refused**, not rebased      |
| `Root.Stat("../secret/t.txt")`                  | rejected                                                    |
| `Root.WriteFile` on an **in-root** symlink      | **followed** — the link target is written through           |
| `Root.Lstat` / `Root.Remove` on any symlink     | act on the link itself, even one that escapes               |
| `Root.Rename` over an in-root symlink           | replaces the link; the link target is untouched             |
| `Root.Rename` over a hardlinked file            | breaks the link; the other name keeps the old content       |
| `File.Name()` on a `Root.OpenFile` handle       | returns the **absolute** path, not the name that was passed |

Two of those decide the design. A root blocks escapes but still follows a symlink that stays inside it, so the root
alone does not satisfy "do not follow the link" — an explicit `Lstat` guard is needed as well. And rename-over-temp
already gives us exactly the behaviour Fred asked for: the link is replaced rather than followed, and a hardlink is
broken rather than written through. `RenderFile` is built that way today and should keep that shape.

### Where genapp stands

| # | site                                 | today                                             | verdict                       |
|---|--------------------------------------|---------------------------------------------------|-------------------------------|
| 1 | `RenderFile` → `os.MkdirAll`         | follows a symlinked intermediate directory        | ❌ escape, reproduced          |
| 2 | `RenderFile` → `target` unchecked    | `Join(outputPath, "../../x")` lands outside       | ❌ escape                      |
| 3 | `writeFile` → `CreateTemp` + `Rename`| replaces the link, breaks the hardlink, atomic    | ✅ already right, keep it      |
| 4 | `InitModule` → `os.WriteFile`        | follows a symlink at `go.mod`, writes through     | ❌ clobber, reproduced         |
| 5 | `checkModuleAbsent` → `os.Stat`      | follows; a dangling symlink reads as absent       | ❌ wrong, then #4 writes on it |
| 6 | `dumpUnformatted` → `os.Rename`      | fine today; `File.Name()` is absolute under a root| ⚠️ carry the relative name     |
| 7 | `TidyModule` → `exec go mod tidy`    | the subprocess writes `go.mod` and `go.sum`       | ⛔ unconfinable, document it   |

`os.Root` has no `CreateTemp`. The temp file has to be opened as `Root.OpenFile(name, O_RDWR|O_CREATE|O_EXCL, perm)`
against a random suffix, retrying on collision — a dozen lines, and the same dot-prefixed name pattern as today.

## Trajectory

1. ✅ Guard the target, with no option to turn it off
   > A relative, non-climbing target is what `RenderFile` has always meant. Enforcing it is a fix, not a feature.

   1. ✅ Reject an absolute target, one that climbs out with `..`, and a Windows volume or UNC prefix
   2. ✅ Report it as `ErrGenApp`, naming the target and why it was refused

2. ✅ Add the root option [😇]
   1. ✅ `WithRoot(dir)` — named for `swag/loading.WithRoot` and the package's own `WithX`, settled at review
   2. ✅ Root opened per call, so `GoGenApp` keeps holding no state and gains no `Close`
   3. ✅ Output path resolved against the root, one outside it refused

3. ✅ Route every write through the root
   1. ✅ `MkdirAll`, temp create, chmod, rename
   2. ✅ Relative name carried alongside the `*os.File`, since `File.Name()` is absolute

4. ✅ Do not follow a symlink on overwrite [😇]
   1. ✅ `Lstat` before the rename; the link is removed, never followed
   2. ✅ Anything that is not a regular file refused, named by type in the message

5. ✅ Put `InitModule` on the same atomic path
   1. ✅ `os.WriteFile` replaced by temp-and-rename, so a go.mod now appears whole or not at all
   2. ✅ `checkModuleAbsent` onto `Lstat`

6. ✅ Tests
   1. ✅ 18 subtests in `genapp/rooted_test.go`, each escape asserting the outside file is unchanged
   2. ✅ Verified against the pre-change code: 9 subtests fail there, so they test the fix rather than the fixture
   3. ✅ Windows-clean — symlink cases skip on a runner without the privilege

7. ⏳ Documentation [📚]
   1. ✅ `doc.go` section `# Writing outside the output path`
   2. ⛔ `SECURITY.md` — it is a vulnerability-reporting policy, not API documentation. Off-topic there

## Actions

Nothing outstanding in the code. What is left is review and landing:

1. ⚠️ **Review the diff** — 5 files changed, 2 added, 1 test file added
2. 📝 **Watch the Windows CI run** — the symlink cases skip locally on Linux and have never run on the Windows runner
   added in `cfa022d`. Everything else runs everywhere
3. 📝 **Commit** — not written yet; the branch `rooted-gen` holds the work uncommitted

## Achievements

### 1-4. Confinement ⭐⭐

* ✅ `genapp/paths.go` (76 lines) — `checkedTarget` and `within`, the two path decisions, testable on their own
* ✅ `genapp/root.go` (151 lines) — `destination`, `openRoot`, `createTemp`, `scratchLink`, `commit`
* ✅ Three holes closed, each reproduced before and after:
  - `os.MkdirAll` walked through a symlinked directory and wrote outside the output path
  - `RenderFile` accepted an absolute target and one climbing out with `..`
  - `InitModule` followed a symlink at `go.mod` and wrote through it
* ✅ The temp-and-rename write in `writeFile` was **already** right for a symlink and a hard link at the target.
  Measured, kept unchanged, and now covered by tests that pass on the old code too

### 5. InitModule ⭐⭐

* ✅ Atomic, which it never was — `os.WriteFile` could leave a half-written go.mod
* ✅ `Lstat` instead of `Stat`, so a dangling symlink counts as present rather than absent

### 6. Tests ⭐⭐⭐

* ✅ 88.4% statement coverage on the package, above the 80% the contribution rules ask for
* ✅ The suite was run against the pre-change implementation: 9 subtests fail there, so they test the fix and not the
  fixture
* ✅ `go test -race ./...` green across the workspace, `golangci-lint run` reports 0 issues

### 7. Documentation ⭐⭐

* ✅ `doc.go` states what is confined, and says plainly what is not: `TidyModule` shells out to the go command, reads
  are unconfined, and `os.Root` does not stop a bind mount, `/proc` or a device file

## Appendix A: out of scope, but noted

`templates-repo.FromDir` reads through `os.DirFS(dir)`. The Go documentation says plainly that `os.DirFS` is not
resistant to symlink escapes, and `os.OpenRoot(dir).FS()` is the hardened swap. Fred scoped this study to genapp
writes, so it stays here as a note. A scanner will likely flag it, and the fix is small enough to fold into a later
pass.

## Appendix B: open points and limits

1. **Naming.** `Rooted(root)` as Fred put it, or `WithRoot(dir)` matching `swag/loading` and every other option in the
   package. Recommendation: `WithRoot`.

2. **Absolute targets: reject or rebase?** `swag/loading.WithRoot` rebases an absolute path onto the root, because
   `go-openapi/spec` normalises `$ref`s to absolute paths and would otherwise break. genapp has no such caller — a
   render target is relative by construction — so rejecting is the honest answer and the one Fred asked for. Worth a
   sentence in the godoc, since the two packages then differ on the same-sounding option.

3. **Hardlink detection is not portable.** `fs.FileInfo` does not carry a link count; reading `Nlink` means
   `syscall.Stat_t` and a build tag per platform. The plan does not detect hardlinks. It does not need to: rename
   replaces a name rather than writing through an inode, so the other name keeps its content — measured, see the table
   above. Document the behaviour instead of chasing the detection.

4. **`TidyModule` cannot be confined.** `go mod tidy` is a subprocess; it writes `go.mod` and `go.sum` in
   `cmd.Dir`, and no `os.Root` reaches into another process. The honest move is to say so in the godoc rather than
   imply the root covers everything genapp does.

5. **`os.Root` is not a sandbox.** Its own documentation says it does not stop traversal of bind mounts, `/proc`
   special files, or device files. The godoc should repeat that rather than let a reader assume more than it gives.

6. **Reads stay unconfined, by decision.** `EnclosingModule`, `PackagePath` and `ModuleRequired` walk *up* from the
   output path looking for a `go.mod`, to the root of the file system. That climb is how they answer at all, and the
   common layout — generating into a subdirectory of an existing module — puts the `go.mod` above any root a caller
   would set. Confining them would break the main case to harden a read that returns a module path. Document that
   `WithRoot` covers writes.
