> [!NOTE]
> Last revision: 2026-08-16
> Archived: 2026-12-08 — v1 deleted by the v2 port; the v2 defects were designed away (see templates-repo-v2.md).

# templates-repo: audit of the current implementation (and v2 carry-overs)

Context document for [templates-repo-v2.md](../templates-repo-v2.md).

## Scope

Two code bases audited on 2026-08-08:

* **v1** — `go-openapi/codegen/templates-repo` (package `repo`), the surface adaptation of go-swagger's
  `generator/template_repo.go`. This is the code we intend to drop.
* **v2** — `github.com/fredbi/core/codegen/templates-repo`, the experimental rewrite we intend to promote.

Every ❌ item below was reproduced by execution unless tagged `[code-read]`. Probes were throwaway and have been removed
from both trees.

Baseline signals for v1, all green — which is precisely why the mutation bugs survived:

| Check | Result |
|---|---|
| `go test -race ./templates-repo/...` | pass |
| Coverage | 89.9% (only `LoadPlugin` uncovered) |
| `go vet` / `golangci-lint run` | clean |

---

## v1 — mutation handling

> This is the heart of the matter. Three of the four criticals are one root cause: `Get` treats the cache as scratch
> space, and `ShallowClone` copies maps but shares the templates *inside* them.

1. ❌ 🔥 **`Get()` permanently bakes dependencies into the cached template.** `addDependencies` (repository.go:276) calls
   `AddParseTree` on `t.templates[name]` itself. Once a parent is resolved, `templ.Lookup(dep) != nil` short-circuits
   forever, so any later redefinition of the dependency is silently ignored:

   ```
   first  Get: root=[DEFAULT]
   AddFile("leaf", "OVERRIDDEN")  ->  Get("leaf") = OVERRIDDEN
   second Get: root=[DEFAULT]      <- want root=[OVERRIDDEN]
   ```

2. ❌ 🔥 **`ShallowClone` isolates nothing.** The maps are copied, but the `*template.Template` values are pointers into
   the same `common` structure. Two clones carrying *different* overrides of the same partial:

   ```
   c1: root=[FROM-C1]   <- want FROM-C1
   c2: root=[FROM-C1]   <- want FROM-C2
   r : root=[FROM-C1]   <- want DEFAULT   (parent poisoned too)
   ```

   This defeats the documented purpose ("clones the maps of files and templates, so as to be able to use the cloned repo
   concurrently"). Per-language / per-user template overrides — the reason the component exists — cannot work.

3. ❌ 🔥 **The mutex is decorative.** `mux` is taken only by `ShallowClone`, and even there too late:
   * `addFile` writes `t.files` / `t.templates` unlocked (repository.go:224-225) — race detector fires on concurrent `AddFile`.
   * `ShallowClone` reads `funcs` / `protectedTemplates` / `allowOverride` in the struct literal (:66-72) *before* `Lock()`
     at :74 — races with `SetAllowOverride` (:168).
   * `Get` / `addDependencies` mutate shared templates with no lock at all.

4. ❌ ⚠️ **`Funcs()` hands out the live map**, shared with every clone. `text/template` binds funcs at parse time, so
   mutating it only affects templates added *later*. Undocumented footgun. `[code-read]`

5. ❌ ⚠️ **`SetProtectedTemplates` stores the caller's map by reference** — external mutation reaches into the repo. `[code-read]`

## v1 — other correctness bugs

6. ❌ 🔥 **`LoadContrib` prefix match is not directory-aware, and can panic.** repository.go:131-132 tests
   `HasPrefix(aname, basePath)` with no trailing `/`:
   * `LoadContrib("my", …)` matches `templates/contrib/mycontrib/model.gotmpl` and registers it as `ontribSlashModel` —
     succeeds silently with a corrupt name.
   * `aname[len(basePath)+1:]` panics (`slice bounds out of range [29:28]`) when an asset name equals `basePath`.

7. ❌ ⚠️ **The mangling swap changed every nested template name.** `go-openapi/codegen/mangling`'s `Camelize` verbalizes
   `/` as the word "slash" (ascii_fold.go:270; the operator pass is always on, so no `Option` disables it):

   ```
   validation/primitive.gotmpl  ->  validationSlashPrimitive
   server/parameter.gotmpl      ->  serverSlashParameter
   a/b/c.gotmpl                 ->  aSlashBSlashC
   ```

   The doc comment (repository.go:156-159) still promises `validationPrimitive` and still cites `swag.ToJSONName`, which
   is no longer called. Every go-swagger template referencing a nested partial by name is broken.

8. ❌ ⚠️ **Same tree, different namespace on Windows.** `LoadDir` derives names from `filepath.Rel`, so the separator is
   `\` on Windows and you get `validationBackslashPrimitive` instead of `validationSlashPrimitive`. CI runs Windows.

9. ❌ 📝 **`LoadDir` silently swallows `filepath.Rel` and `os.ReadFile` errors** (repository.go:98-99). An unreadable
   template is skipped with no diagnostic and generation proceeds with wrong output. `[code-read]`

10. ❌ 📝 `LoadDir` checks the walk `err` *after* processing the path instead of first (repository.go:96-113). `[code-read]`

11. ❌ 📝 `LoadDefaults` ranges over a map — conflicting definitions resolve in nondeterministic order. `[code-read]`

12. ❌ 📝 The library writes to the global `log` (`LoadContrib`, `DumpTemplates`, `LoadPlugin`). No injectable logger. `[code-read]`

## v1 — hygiene

13. ❌ 🎨 No package doc for `repo` (`genapp`, `gentesting`, `mangling` have one; `formatting` and `funcmaps` also lack one).
14. ❌ 🎨 Package `repo` vs directory `templates-repo` — forces named imports at every call site.
15. ❌ 🎨 `for _, template := range …` shadows the `text/template` package (repository.go:215, 223).
16. ❌ 🎨 `flattenDependencies` sets `dependencies[d] = true` twice (:240 and :247).
17. ❌ 🎨 `findDependencies` returns unsorted names, so `DumpTemplates` output is nondeterministic.
18. ❌ 🎨 Dead `const ( // Test template environment. )` block at repository_test.go:402-404.
19. ❌ 📝 Windows `LoadPlugin` is a silent no-op — a user passing a plugin gets no warning that it was ignored.

## v1 — 🏁 test gaps that let the criticals through

* `TestShallowClone` only checks that adding a *new* name to the clone does not leak to the parent. It never overrides an
  *existing* one — exactly where isolation fails.
* No test re-adds a template after `Get` (bug 1).
* No concurrency test at all, despite the mutex and the concurrency claim in the doc comment.
* No `LoadContrib` prefix-boundary test.
* No nested-directory or Windows-separator naming test.
* `addDependencies`' `AddParseTree` error path is the only uncovered branch.

---

## v2 — what is already fixed

* ✅ **Naming is correct**: `validation/primitive.gotmpl` -> `validationPrimitive`, `server/parameter.gotmpl` ->
  `serverParameter`. `fredbi/core/mangling` exposes `NameMangler.ToJSONName`, which splits on separators properly.
* ✅ **`Get` is read-only** and takes `RLock` — resolution moved to load time (`resolveDependencies`). v1 bug 1's
  *mechanism* is gone.
* ✅ Real `fs.FS` abstraction, options pattern, sentinel error type, docstring extraction, coverage instrumentation.
* ✅ Protected-templates / allow-override removed — good call, it was confusing and bypassable.

## v2 — ❌ carry-overs and new defects (these drive the API design)

1. ❌ 🔥 **Eager resolution freezes the dependency graph, so overrides are a silent no-op.** This is v1 bug 1 turned
   inside out. After `Load`, `root` already has `leaf` grafted in; replacing `templates["leaf"]` changes nothing:

   ```
   before override: root=[DEFAULT]
   AddFile("leaf.gotmpl", "OVERRIDDEN")  ->  no error
   after  override: root=[DEFAULT]  <- want root=[OVERRIDDEN]
   ```

   The `LoadOverlay` doc comment (repository.go:173-174) already *documents* this as expected behaviour: "Templates that
   are not overridden and have been already resolved won't resolve to the new dependency." Overriding is the headline
   feature, so this needs to be designed out, not documented.

2. ❌ 🔥 **`LoadOverlay` is broken** — it fails on the very example in its own doc comment:

   ```
   LoadOverlay("templates/contrib/override", "templates/contrib/override")
   err = Rel: can't make /headers.gotmpl relative to templates/contrib/override
   ```

   `filepath.Rel(overlayPath, strings.TrimPrefix(path, prefix))` (repository.go:183) strips the prefix and then asks for a
   path relative to it — the two operations cancel out incorrectly. There is already a `// TODO: won't work with embed on
   windows` on that line; the Unix case is broken too.

3. ❌ 🔥 **`Clone()` produces a half-initialized `Repository`.** It copies `files`, `templates` and `options`, but leaves
   `fs`, `docstrings` and `coverageHandlers` nil:

   ```
   clone.fs == nil         : true   ->  clone.Load(...)    panics: nil pointer dereference
   clone.docstrings == nil : true   ->  clone.AddFile(...) panics: assignment to entry in nil map
   ```

   Related: `Clone(opts...)` may change `baseFS` / `overlays`, but never rebuilds the overlay FS the way `New` does, so
   those options would be silently ignored even once `fs` is copied. `[code-read]`

4. ❌ 🔥 **`defaultOptions` is a package-level var holding a shared `template.FuncMap`.** `optionsWithDefaults` copies the
   struct, so the map header — and the `extensions` / `skipDirectories` slices — are shared by *every* repository:

   ```
   func injected into r1 visible in r2                : true
   ...and in the package-level defaultOptions         : true
   ```

   Cross-repository contamination through a global. Exactly the mutation class we are trying to eliminate.

5. ❌ ⚠️ **`Clone` still shares `*template.Template` pointers** (`maps.Clone` copies the map, not the values). It is
   masked today only because eager resolution means nothing mutates after load — i.e. defect 1 is hiding defect 5. Fixing
   one without the other resurrects v1 bug 2. `[code-read]`

6. ❌ ⚠️ **`Get` returns a template under `RLock`, but the caller executes it after the lock is released.** A concurrent
   `AddFile` / `Load` mutates parse trees via `AddParseTree` while execution is in flight. The doc's "Once loaded, a
   Repository is safe for concurrent use" is a conditional the type does not enforce. `[code-read]`

7. ❌ 📝 `resolveDependencies` writes to `r.templates` while ranging over it (dependencies.go:127-131 / :143). Legal for
   existing keys, but fragile, and the random map order makes resolution order unspecified. `[code-read]`

8. ❌ 📝 Options constructors panic at *call* time rather than returning an error at apply time (`WithFS(nil)`,
   `WithLocalPath` on an unreadable folder). `[code-read]`

9. ❌ 🎨 `Clone` takes a write `Lock` while only reading, and allocates two maps (repository.go:118-119) that are
   immediately discarded by `maps.Clone`. `[code-read]`

10. ❌ 📚 Stale doc comments: `AddFile` still refers to protected templates (feature removed) and to `swag.ToJSONName`
    (now `r.mangler.ToJSONName`). `[code-read]`

11. ❌ 🎨 `loadWithAssetName` uses `strings.CutSuffix(...)` purely as a `HasSuffix` test, discarding the result, for both
    extensions and skipped directories. `[code-read]`

12. ❌ 🔥 **`WithOverlays` deletes templates instead of overriding them, whenever the overlay is sparse.**
    `fsutils.OverlayFS.ReadDir` (swag/fs/overlay.go:69) resolves the directory in the *first* layer that has it and
    returns only that layer's entries — it never merges across layers. Reads are correct, walks are not, and the
    repository only walks:

    ```
    base    = templates/{a,b}.gotmpl, templates/sub/c.gotmpl
    overlay = templates/a.gotmpl

    ReadFile("templates/a.gotmpl")   = "A-OVERRIDE"   ok
    ReadFile("templates/b.gotmpl")   = "B-base"       ok
    fs.WalkDir(overlayFS, "templates") = [templates, templates/a.gotmpl]   <- b.gotmpl and sub/ vanished
    ```

    An overlay therefore has to mirror the entire tree to be non-destructive, which defeats its purpose.

    ⚠️ **Scope**: this is a defect of the *prototype* `fredbi/core/swag/fs`, which the v2 templates-repo prototype
    imports. `go-openapi/swag/fileutils` — where the port takes its FS from — merges directories correctly and never
    had this bug. See [templates-repo-fileutils.md](templates-repo-fileutils.md).

---

## Appendix — 🔍 port gap for go-openapi

`go-openapi/codegen/mangling` has **no `ToJSONName`**. Its method set is `Transform`, `Titleize`, `Humanize`, `Snakize`,
`Kebabize`, `Camelize`, `Pascalize`, `AllCaps`. v2 depends on `fredbi/core/mangling.NameMangler.ToJSONName`, so bringing
v2 over to go-openapi requires either porting that method or defining the template-name mangling explicitly in the
repository (separator normalization + camelize), which would also settle v1 bugs 7 and 8 for good.

The two mangling packages are different designs, not versions of each other — this is a real porting decision, not a
mechanical import rewrite.
