> [!NOTE]
> Last revision: 2026-08-16
> Archived: 2026-12-08 — OverlayFS, OpaqueFS, MapFS and MustSub released in go-openapi/swag/fileutils (v0.29.x).

# What templates-repo needs from `go-openapi/swag/fileutils`

Context document for [templates-repo-v2.md](../templates-repo-v2.md). Supersedes the earlier `overlayfs-fix.md`, which
audited the wrong code base.

Target: `/home/fred/src/github.com/go-openapi/swag/fileutils` — where FS changes land from now on.
`fredbi/core/swag/fs` is the early prototype and is out of the picture; the fix I had written there has been reverted,
since keeping a divergent half-fix in a superseded package helps nobody.

## Correction first

The `ReadDir` defect I reported, and the fix I proposed, apply to the **prototype** (`fredbi/core/swag/fs`). The
`fileutils` version does not have that bug and never did: it already merges directories, and goes considerably further.
So the answer to *"is the fix still need be"* is **no — it is already there, and better than what I wrote**.

| what templates-repo needs | prototype `fredbi/core/swag/fs` | `go-openapi/swag/fileutils` |
|---|---|---|
| merged `ReadDir` across layers | ❌ first layer wins, rest vanish | ✅ merged, deduped, sorted |
| `Open` on a directory | ❌ single layer's handle | ✅ `mergedDir`, reads the same as `ReadDir` |
| not-found detection | ❌ `*os.PathError` type assertion | ✅ `errors.Is`, whole chain, `ENOTDIR` kept |
| error values | ❌ bare `os.ErrNotExist` | ✅ `*fs.PathError` with op and path |
| a layer that *replaces* a directory | ❌ nothing | ✅ `OpaqueFS` / `OpaqueDirFS` |
| tests | ❌ none | ✅ ~1000 lines incl. `fstest.TestFS` conformance |

`OpaqueFS` is the part I had not anticipated, and it is worth more to us than the merge fix: it gives a layer the
ability to say *"I own this directory, do not merge the layers below into it"* — which is the "replace this whole
directory" semantics that neither v1 nor v2 of the repository could express at all. Declared as
`NewOpaqueFS(layer, "dir"...)`, or `NewOpaqueFS(layer, OpaqueDirsAll)` to own every directory but the root.

## ✅ Done

**`NewOverlayFS` now takes varargs** — `NewOverlayFS(base fs.FS, overlays ...fs.FS)`, as you asked. It was
`overlays []fs.FS`, which is what made the call sites in your sketch read badly. All call sites in the module updated
(`overlay_test.go`, `opaque_test.go`, `example_test.go`); `go test -race` passes, `go vet` clean, `golangci-lint` 0
issues. The loop also picked up `slices.Backward` while it was open.

## ✅ Validated against the real thing

`base = go-swagger/generator/templates`, `contrib = fs.Sub(base, "contrib/stratoscale")`, plus an in-memory layer
standing in for the config-driven templates, all stacked in one `OverlayFS` and walked with `contrib/` skipped:

```
OVERRIDDEN  client/client.gotmpl
OVERRIDDEN  client/facade.gotmpl
CONFIG      model.gotmpl
OVERRIDDEN  server/configureapi.gotmpl
OVERRIDDEN  server/server.gotmpl
=== 52 templates, 4 overridden by contrib, 1 from config
```

And the opaque variant, showing the difference from a merging layer:

```
merging overlay:  ReadDir("client") = [client.gotmpl facade.gotmpl]   <- base contributes facade
opaque  overlay:  ReadDir("client") = [client.gotmpl]                 <- the pack owns client/
                  ReadDir(".")      = [client server]                 <- the root still merges
```

Both of your initialization sketches work as written against this package, modulo the three gotchas noted in
[templates-repo-v2-api.md](templates-repo-v2-api.md) §2 (the `**` embed pattern, re-rooting the base, skipping
`contrib/`).

## ✅ `MapFS`, written from scratch

`mapfs.go` + `mapfs_test.go`. No `testing/fstest` in the production path, per your call. 100% covered, package now at
98.1%, `-race` green, `golangci-lint` 0 issues.

```go
type MapFile struct {
	Data    []byte       // the only field a caller normally sets
	Mode    fs.FileMode  // zero means DefaultFileMode
	ModTime time.Time
	Sys     any
}

func NewMapFS(files map[string]MapFile) (*MapFS, error)
func FromRawMap(raw map[string][]byte) map[string]MapFile
```

The presets you asked for come in two layers, so a caller that does not care about metadata never names a field:
`FromRawMap` turns bare bytes into files, and `NewMapFS` fills a zero `Mode` with `DefaultFileMode` (`0o444` — the file
system is read-only). `ModTime` is deliberately *not* preset to "now": the same input has to build the same file system
twice. Directories are implied by the file names and carry no metadata at all (`DefaultDirMode`, `0o555|ModeDir`).

Why it is not a duplication of `fstest.MapFS`, beyond the import:

* **the directory index is built once, at construction.** `fstest.MapFS` rescans the whole map on every `ReadDir`,
  which is O(files) per directory and O(files × dirs) for a walk. Ours is a map lookup.
* **names are validated, not silently mangled.** A name climbing above the root, two names cleaning to the same one, or
  a name held both as a file and as a parent directory are all errors from `NewMapFS`. That matters because the
  config-driven case is user input.
* **separators are never translated.** `filepath.ToSlash` is a no-op on Unix and rewrites on Windows, so putting it in
  here would resolve the same input differently per platform — v1 §8 all over again. `fs.FS` names are slash-separated
  by definition; a caller holding os paths converts before calling. Documented on the type.
* **reads are isolated.** `ReadFile` returns a copy and `ReadDir` returns a cloned slice, so a caller cannot mutate
  what the file system serves. Same reflex as the repository's immutability.

Conformance-tested with `fstest.TestFS` (in the test file, where `testing/fstest` belongs), plus the real use case:
a sparse `MapFS` stacked on a base, merging into the base's directories. `ExampleNewMapFS` documents that composition.

## ✅ `MustSub`

```go
func MustSub(fsys fs.FS, dir string) fs.FS
```

The split you described, written into the doc comment: `MustSub` for a directory that is a constant of the program —
a folder of an `embed.FS` assembled at initialization — where a failure means the program is wrong, not its input;
plain `fs.Sub` whenever the directory comes from a flag, a config file or a request. It exists to be composed inline:

```go
assets := NewOverlayFS(
	MustSub(embedded, "templates"),
	MustSub(embedded, "templates/contrib/mine"),
)
```

Tested including the panic path, and listed in the package doc. Every file in the FS set is now at 100% statement
coverage; the package's remaining 1.9% is pre-existing (`file.go`'s `Read`/`Close`, `path.go`'s deprecated helpers).

## ⛔ Not landing yet

**The files stay untracked**, on your call: `fs.go`, `opaque.go`, `overlay.go`, `mapfs.go` and their tests, plus the
uncommitted edits to `doc.go`, `file.go` and `path.go`. There is wiring to do or undo before these utilities are
finalized, so `go-openapi/codegen` cannot depend on a released version of them yet — worth remembering when the port
reaches the point of needing a real import path.

## ♥️ Deferred, not needed now

3. **`Glob`** — on `OverlayFS` and `MapFS` alike, `fs.Glob` already resolves through `ReadDir`. Implementing `fs.GlobFS`
   would only be for symmetry with `GlobOsFS`. Agreed to leave it.
4. ⚡ **`OverlayFS.ReadFile` and `Stat` traverse twice** — `findInLayers` picks a layer, then the operation is redone on
   it. A single pass would have to repeat the opaque-subtree logic, so it is a real (small) refactor rather than an
   obvious win. Templates are read once at build, so it does not matter to us.

## Consequence for the repository API

The [v2 API](templates-repo-v2-api.md) §2 gains one capability it did not have: a source can be composed of layers that
either **merge** (`NewOverlayFS`) or **replace** (`NewOpaqueFS`). That covers the contrib case both ways — a pack that
patches a handful of files, and a pack that owns `client/` outright — with no new concept in the repository itself.
Everything stays: precedence is the caller's, on paths, before naming; placement is the repository's, via mount points.
