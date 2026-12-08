> [!NOTE]
> Last revision: 2026-08-16 (r3 — overlay composition adopted and validated; only the package name is still open)
> Archived: 2026-12-08 — API built and released from v0.0.2; package name settled as repo.

# templates-repo v2: proposed API

Design document for [templates-repo-v2.md](../templates-repo-v2.md). Findings referenced as "v1 §n" / "v2 §n" point to
[templates-repo-audit.md](templates-repo-audit.md). The OverlayFS question has its own note:
[templates-repo-fileutils.md](templates-repo-fileutils.md).

Reference prototype to port from: `/home/fred/src/github.com/fredbi/core/codegen/templates-repo`.

## The one-line summary

> A `Repository` is a **sealed, immutable build product of an ordered list of template sources**. `New` builds one.
> `Clone` builds another one from the first one's sources plus whatever you add. Nothing else mutates anything.

That single decision — *retain the sources, not the compiled state* — dissolves most of the audit at once:

* there is no deep clone of a `*template.Template`, so no re-association into a fresh `common` namespace (v2 §3, §5, §9)
* an override cannot be a silent no-op, because a clone re-resolves the whole graph from scratch — the tiny dependency
  everything depends on is picked up by everything (v1 §1, v2 §1)
* there is no post-seal write path, so no mutex, so `Get` is a map read
* coverage instrumentation and func maps are applied while re-parsing, so `Clone(r, WithCoverProfile(true))` and
  `Clone(r, WithFuncMap(extra))` both just work

## 1. Types and construction

```go
package repo // github.com/go-openapi/codegen/templates-repo — package name still open, see §7

// New builds a repository from the sources and settings given as options.
func New(opts ...Option) (*Repository, error)

// Clone builds a new repository from source's sources and settings, with opts appended.
// source is not modified and may be used concurrently while Clone runs.
func Clone(source *Repository, opts ...Option) (*Repository, error)
```

No `Builder` type, no fluent chain. `Clone` is a package-level function, not a method, so the symmetry with `New` is
visible at the call site and there is exactly one place where a repository comes into existence.

`New` and `Clone` **return an error**; nothing panics. Option constructors that can fail (`FromDir` on an unreadable
folder, `FromFS(nil)`) report at apply time instead of at call time (v2 §8). That makes `Option` a
`func(*options) error`.

The read-only surface, all of it:

```go
func (r *Repository) Get(name string) (Template, error)
func (r *Repository) MustGet(name string) Template
func (r *Repository) Has(name string) bool
func (r *Repository) Names() iter.Seq[string]   // sorted, deterministic
func (r *Repository) Dump(w io.Writer) error    // the documentation dump
```

`Load`, `LoadOverlay`, `LoadDir`, `LoadContrib`, `LoadDefaults`, `AddFile`, `Funcs`, `ShallowClone` and `LoadPlugin`
all disappear. Migration table in §6.

⛔ **Protected templates are dropped for good** — `SetProtectedTemplates`, `SetAllowOverride` and the whole
"this template may not be overridden" concept. It was bypassable in v1, never earned its complexity, and is meaningless
here anyway: precedence is decided by the order the caller declares its layers and sources, which is the caller's own
choice. v2 had already removed it; this confirms it as a decision rather than an omission.

### `Template` is our own type

```go
// Template is a compiled, fully resolved template. It is immutable and safe for concurrent execution.
type Template struct { tpl *template.Template }  // value type, zero-cost

func (t Template) Name() string
func (t Template) Execute(w io.Writer, data any) error
```

A wrapper struct rather than a narrow interface over the stdlib type: an interface can be type-asserted straight back to
`*template.Template`, which hands the caller `AddParseTree` and `Funcs` — v1 §2 through the front door. The struct makes
the guarantee structural. **No `ExecuteTemplate`**, per your call: resolving a name is `Get`'s job, and offering a second
name-resolution path that bypasses the repository is a footgun. **No `Unwrap`** either — an escape hatch that exists gets
used, and there is no use case for it that `Get` does not already cover.

## 2. Sources: the load-time UX

Two concerns, deliberately kept apart:

* **precedence** — which layer's version of a file wins. Composed by the caller with `fsutils.OverlayFS`, on **paths**,
  before the repository ever sees them.
* **placement** — where a tree lands in the template namespace. The repository's business, via a **mount point**.

```go
// FromFS mounts every supported asset of fsys at mountPoint in the templates tree.
// Compose fsys with fsutils.NewOverlayFS to express overrides; use fs.Sub to re-root a layer.
func FromFS(fsys fs.FS, mountPoint string) Option

// FromDir mounts a local directory at mountPoint in the templates tree.
// path is an os path; mountPoint is a location inside the templates tree.
func FromDir(path, mountPoint string) Option

// FromTemplate registers a single template from memory. name may be a path,
// and is mangled like any other asset path.
func FromTemplate(name string, content []byte) Option
```

Sources apply in order and **later wins**, the same rule as overlay layers. The only thing to keep straight is the key:
overlay layers collide on *path* (before naming), sources collide on *template name* (after mangling and mounting).

**Within one source, a name declared twice is an error, not an override.** Overriding is something a caller asks for by
declaring a further source; two files of one directory landing on the same name is a mistake nobody chose, and the flat
namespace would silently drop one of them. That covers a define declared by two files, two paths mangling to the same
name (`some-name.gotmpl` and `some_name.gotmpl`), and a define colliding with another asset's file-derived name.

### The overlay composition — ✅ validated on the real tree

```go
//go:embed all:templates
var assets embed.FS

New(FromFS(fsutils.NewOverlayFS(
    fsutils.MustSub(assets, "templates"),                     // both layers must share a path space
    fsutils.MustSub(assets, "templates/contrib/stratoscale"),
), ""))
```

Run against `go-swagger/generator/templates` with `go-openapi/swag/fileutils`: **52 templates, exactly the 4
stratoscale files overridden, 0 lost**. This is `LoadContrib` and `LoadOverlay` with neither prefix arithmetic (v2 §2)
nor a boundary bug (v1 §6). See [templates-repo-fileutils.md](templates-repo-fileutils.md).

A layer may also **replace** a directory instead of merging into it, with `fsutils.NewOpaqueFS(pack, "client")` — a
contrib pack that owns `client/` outright rather than patching a few files in it. Neither v1 nor v2 could express that.

⚠️ Three things that bite in exactly this snippet:

1. **`//go:embed templates/**` + `/*.gotmpl` does not mean what it looks like.** Go's embed patterns are `path.Match`
   per element; `**` is just `*` twice, still matching a single segment. `templates/**/*.gotmpl` compiles fine and
   silently embeds only two-level paths — it would drop `model.gotmpl`, `header.gotmpl`, `schema.gotmpl` at the top and
   `contrib/stratoscale/client/client.gotmpl` three levels down. Use `//go:embed all:templates`.
2. **The base has to be re-rooted too.** Overlaying the raw `assets` with `fs.Sub(assets, "templates/contrib/...")`
   puts the layers in two different path spaces: nothing collides, nothing overrides, and both trees end up in the
   namespace under different names.
3. **`contrib/` still needs skipping** (`WithSkipDirectories("contrib")`, the default), or every contrib pack is *also*
   registered under its own name — `contribStratoscaleClientClient` alongside the override.

Also, in the original sketch, `var fs embed.FS` shadows package `fs` — cosmetic, but this example will end up in the
package doc. `fs.Sub` returning `(fs.FS, error)` is what ✅ `fsutils.MustSub` now handles: it panics, which is right when
the directory is a constant of the program, and `fs.Sub` itself stays the form to use when the directory comes from
outside.

### Config-driven templates: `MapFS`

The go-swagger `SectionOpts` case — templates that live in the config file rather than on disk — is a layer like any
other. ✅ `fsutils.MapFS` now exists for it:

```go
func NewMapFS(files map[string]MapFile) (*MapFS, error)
func FromRawMap(raw map[string][]byte) map[string]MapFile
```

```go
sections := opts.SectionTargets()   // go-swagger side: config -> map[string][]byte

configured, err := fsutils.NewMapFS(fsutils.FromRawMap(sections))
if err != nil {
    return err   // a bad name in the config is reported, not silently dropped
}

New(FromFS(fsutils.NewOverlayFS(base, contrib, configured), ""))
```

Every override goes through one mechanism. Note the go-swagger-side half of this — moving the `file-paths` defaults out
of Go code and into an embedded `file-paths/` folder — is a change over there, not here, but it is what makes the config
layer a plain overlay rather than a special case.

`FromTemplate(name, data)` survives as sugar for the one-off case, and is the only mechanism that overrides by *name*
rather than by path.

## 3. What "immutable" means here, precisely

The repository keeps, after `New`/`Clone` returns:

* `sources` — the ordered list of `(mounted path, raw bytes)` **snapshotted at build time**, plus the settings
* `templates` — `map[string]Template`, fully resolved
* `files`, `docstrings` — build-time by-products

It does **not** keep an `fs.FS`. Sources are read once, at build, and the bytes are retained. Consequences:

* `Clone` never touches the file system, so it is deterministic and cannot pick up a mid-flight edit of a local
  directory between `New` and `Clone`
* the half-initialized-clone class of bug (v2 §3) cannot be written, because there is no FS field to forget to copy
* memory cost is the size of the template corpus — go-swagger's is a few hundred KB. Non-issue.

Every field is unexported and written only inside `New`/`Clone`. **No mutex.** The advertised contract becomes a real
one: *a `Repository` is immutable; `Get` and template execution are safe for concurrent use; `Clone` reads the source
repository and never writes to it, so cloning concurrently with `Get` is safe.*

## 4. Dependency resolution

Eager, once, at the end of the build, over the **final** name set — after all sources have been merged, so an override is
resolved into every dependent (v1 §1, v2 §1).

Iteration goes over **sorted** names, not map order, so resolution is deterministic and a repository built twice from the
same sources is identical (v1 §11, v2 §7). Within one repository, grafted `*parse.Tree` values are shared between a
template and its dependents — safe, because nothing mutates a tree after the build, and trees are never shared *across*
repositories since each build parses its own.

Unresolvable dependency = error from `New`/`Clone`, naming both the dependent and the missing dependency.

## 5. Naming, func maps, logging

**Naming** is a documented contract of the repository, with no option to override it:

1. the mounted path is normalized to `/` — no `\` ever enters the namespace (v1 §8, the Windows split-namespace bug)
2. the extension is trimmed
3. the path is split on `/`, and each segment is mangled independently with
   `github.com/go-openapi/codegen/mangling`: `Camelize` for the first, `Pascalize` for the rest, joined

This closes the port gap in the audit appendix without porting `ToJSONName`, and permanently kills v1 §7
(`validationSlashPrimitive`), which came from feeding a whole path to `Camelize`.

✅ **Verified against the real corpus**: for the 56 template paths in go-swagger's `generator/templates`, per-segment
mangling produces names *identical* to legacy `swag.ToJSONName` — `validation/primitive` → `validationPrimitive`,
`swagger_json_embed` → `swaggerJsonEmbed`, `contrib/stratoscale/client/client` →
`contribStratoscaleClientClient`, `validation/multipleOf` → `validationMultipleOf`. Across 61 cases including synthetic
edges, exactly one diverges: an ALL-CAPS first segment (`UPPER/Case` → legacy `uPPERCase`, ours `upperCase`). No real
template path hits it, and ours is the better answer.

**Func maps.** `WithFuncMap(funcs)` copies the caller's map (v2 §4 — no live map retained, no shared global default).
Applying it more than once merges, later wins. Since a clone re-parses, `Clone(r, WithFuncMap(extra))` is the sanctioned
way to add functions and it *actually takes effect* — unlike v1's `Funcs()`, which silently only affected templates added
afterwards (v1 §4).

**Logging.** `WithLogger(*slog.Logger)`, defaulting to discard. The library stops writing to the global `log` (v1 §12).

**Docstrings** are pure build-time by-products, read by `Dump`. Nothing to decide.

## 6. Migration map for go-swagger

| v1 | v2 |
|---|---|
| `NewRepository(funcs)` + `LoadDefaults()` | `New(FromFS(assets, ""), WithFuncMap(funcs))` |
| `LoadDir(path)` | `New(FromDir(path, ""))` |
| `LoadContrib(name)` | `FromFS(contribFS, "")` as a later source |
| `AddFile(name, data)` | `FromTemplate(name, data)` as a later source, or `Clone(r, FromTemplate(...))` |
| `ShallowClone()` | `Clone(r)` |
| `SetAllowOverride` / `SetProtectedTemplates` | ⛔ gone — source order decides, no protection concept |
| `Funcs()` | ⛔ gone — `Clone(r, WithFuncMap(extra))` instead, and it works |
| `LoadPlugin(path)` | ⛔ gone — plugins are a func-map delivery concern, not a repository concern |
| `DumpTemplates()` | `Dump(w)` |
| `tpl.ExecuteTemplate(w, name, data)` | `r.Get(name)` then `tpl.Execute(w, data)` |

The shape of the change for a caller: a sequence of `Load*` calls on a mutable repository becomes one `New(...)` with a
list of sources, and any post-hoc mutation becomes a `Clone`.

## 7. 🔍 Still open

**Package name.** Directory `templates-repo`, package `repo` — the mismatch forces a named import at every call site
(v1 §14). Since this is a breaking change with no consumer yet, the moment is now. Recommendation: rename the directory
to `templates` and the package to `templates`, giving `github.com/go-openapi/codegen/templates`, which matches how every
other directory in this repo is named (`formatting`, `funcmaps`, `mangling`, all package == directory). Call sites read
`templates.New(...)`, `templates.Clone(r, ...)`, `*templates.Repository`. Say the word if you'd rather keep the
directory name and just live with `repo`.

## 8. 🧪 Deferred: coverage instrumentation

Split out, on your call, to be designed once the standard repository is working. What is settled:

* counters live in a **separate object**, guarded by a lock, mimicking `go test -cover`'s atomic mode
* they are **explicitly excluded from the immutability claim** — the repository is immutable, the counters are not
* instrumentation is applied at parse time, so it is a build-time setting and `Clone(r, WithCoverProfile(true))` yields
  an instrumented twin of an uninstrumented repository
* `FlushProfile(w io.Writer)` replaces `FlushCoverProfile(path)` so the caller owns the file
* the prototype's `log.Printf` per instrumented node *and per execution* has to go — that is a fire hose, not a debug aid

## Appendix — what this design does *not* solve

* **Build cost is now paid per clone, in full.** Accepted, on the basis that mutation happens ~once per program
  lifetime. Worth stating in the package doc so nobody writes `Clone` in a loop.
* **`FromDir` snapshots.** Templates edited on disk after `New` are invisible until a fresh `New`. Right default for a
  code generator, but a behaviour change from v1's implicit re-read, and template authors iterating on a local directory
  will notice.
* **Overlays cannot remove.** A layer shadows a lower one, it never deletes from it — there is no whiteout convention
  in `OverlayFS` ([templates-repo-fileutils.md](templates-repo-fileutils.md) §4). Not needed for templates; worth knowing before someone
  tries to build "the default set minus these three" out of layers.
* **`MapFS` validates names, so a bad key in a config is an error at build.** That is deliberate, but it means a
  malformed `SectionOpts` entry now fails the generator instead of being ignored — a behaviour change for go-swagger.
