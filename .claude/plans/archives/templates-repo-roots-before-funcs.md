> [!NOTE]
> Last revision: 2026-09-13 (implemented)
> Archived: 2026-12-08 — shipped in 6bebcd0, released v0.0.3.

# templates-repo: apply roots before the func map is required

## Summary

`WithRoots` prunes after every asset has been compiled, and `text/template` checks function names at parse time. So a
repository scoped to a few roots still has to bind the funcs of every template it reads, including the ones it is about
to throw away. That blocks the case this is for: one `New` call, several root sets known up front, and a func map that
covers only those sets.

The fix parses twice when — and only when — roots are given. The first pass runs with `parse.SkipFuncCheck` and exists
solely to build the call graph and settle the retained set. The second pass reparses the assets that survived, through
`text/template` with the real func map, so the check and its error message stay the stdlib's. A build with no root skips
the first pass entirely and behaves exactly as today.

## Context

Measurements and the rejected alternatives are in [the appendix](#appendix-what-was-measured).

The call graph comes from the parse trees, so the roots cannot be applied before parsing. What can move is the point
where the func map is required. `parse.Tree.Mode` has `SkipFuncCheck`, already used in this repo at
`internal/cover/instrument.go:163` for the counter prototype, and it suppresses exactly one error.

Doing our own check on the retained trees instead was considered and dropped: it replaces the stdlib's message with
ours, and it needs us to recognize the builtins. Reparsing is the smaller commitment.

## Trajectory

1. ✅ Two-pass build, gated on the roots
   * ✅ Permissive first pass with `parse.SkipFuncCheck`
   * ✅ Second pass over the retained assets, with the real func map
   * ✅ No root given, one pass, no behaviour change
2. ✅ Fix `WithMissingKey`, which did nothing
3. ✅ Remove the `spew.Dump` left in `New`
4. ✅ 🏁 Tests
5. ✅ 📚 Documentation

## Actions

### 1. Two-pass build

1. ✅ **`parseAssets` takes a `permissive bool`** (`repository.go:424`)

   Replace `template.New(owner).Funcs(settings.funcs).Parse(...)` at line 435 with `parse.New` when permissive:

   ```go
   tree := parse.New(owner)
   tree.Mode = parse.SkipFuncCheck
   _, err := tree.Parse(string(item.data), "", "", trees, map[string]any(settings.funcs))
   ```

   Keep passing the real func map even though the check is skipped. `startParse` reads it a second time, at
   `parse.go:246`, to decide whether `break` and `continue` lex as keywords, and that read is not gated by the mode.
   Pass the real map and the lexing is identical to today.

   Pass it to `Parse`, not to `New`. `startParse` overwrites `t.funcs` with its own argument before it computes
   `breakOK` and `continueOK`, so a map given only to `New` is gone by then.

   The mode reaches the defines on its own: `parse()` copies it into the child tree it builds per `{{define}}`
   (`parse.go:333`), and `parseBlock` does the same (`parse.go:667`).

   Everything downstream stays as it is. `newAddressSpace`, `rewrite` and `retainedNames` work on trees that are
   structurally identical to the ones the second pass produces.

2. ✅ **`build` decides on `len(settings.roots)`** (`repository.go:276`)

   ```go
   scoped := len(settings.roots) > 0
   parsed, err := parseAssets(assets, settings, scoped)
   ```

   An unrooted build parses once, with the real func map, and reports function errors from `parseAssets` as it does now.
   Nothing in that path changes.

3. ✅ **Second pass, after `reportUnresolved`** (`repository.go:347`)

   Only when `scoped`. For each asset holding at least one retained template — `parsedAsset.declared` already carries
   the keys — reparse and keep only the error:

   ```go
   if _, err := template.New(settings.trimmedPath(item.path)).Funcs(settings.funcs).Parse(string(item.data)); err != nil {
       return nil, fmt.Errorf("asset %q is kept by the roots and calls a function no func map binds: %w: %w",
           item.path, err, ErrTemplateRepo)
   }
   ```

   Throw the trees away. They are identical to the first pass's, which are already rewritten and about to be
   registered, so swapping them in would buy nothing and risk divergence.

   ⚠️ This makes the func check asset-wide: keep one template from a file and you owe the funcs the whole file calls.
   Several assets in the go-swagger corpus hold many defines — `schemavalidator.gotmpl` holds 15,
   `cli/registerflag.gotmpl` holds 9 — but each of those files belongs to one part of the generator, so the roots should
   keep or drop them whole. Revisit if it bites; see the appendix for the way out.

4. ✅ **Instrumentation was already where it should be.** `register` (`repository.go:494`) runs after pruning, over the
   retained trees, and returns at line 507 before `Instrument` when an asset contributed nothing. No change.

### 2. Fix `WithMissingKey`

5. ✅ **`WithMissingKey` had no effect at all.** `repository.go:442` calls `tpl.Option(...)` on the per-asset
   template, and only `found.Tree` survives. The option lives on the template's common structure, not on the tree, so
   the namespace at line 304 never sees it. Verified: a tree carried to another namespace loses it.

   * ✅ Drop lines 441-442 from `parseAssets`
   * ✅ Apply the option to `namespace` in `build`, next to `.Funcs(settings.funcs)`
   * ✅ Add `templateOption` to `derive()` (`options.go:91`), which drops it too, so a `Clone` loses the setting

### 3. Cleanup

6. ✅ **Remove `spew.Dump(settings)`** at `repository.go:88` and its import.

### 4. Tests 🏁

7. ✅ A repository scoped to roots, built with a func map covering only the retained templates, where the pruned ones
   call functions nobody binds. Builds clean, executes.
8. ✅ The same without roots. Reports the function error, as today.
9. ✅ A retained template calling an unbound function. Reports the error, with the asset path in it.
10. ✅ A syntax error in a pruned asset. Still reported, since the first pass only skips the function check.
11. ✅ An undefined variable and a duplicate `define` in a pruned asset. Both still reported.
12. ✅ `{{break}}` and `{{continue}}` inside a `range`, in a scoped build. They stay `BreakNode` and `ContinueNode`.
13. ✅ `WithMissingKey(MissingKeyBehaviorError)` reports a missing key at execution, and survives a `Clone`.

### 5. Documentation 📚

14. ✅ `WithRoots`: the paragraph saying everything is read and parsed needs the new sentence. Syntax is still checked
    everywhere; the func map is only owed by the assets the roots keep.
15. ✅ `WithFuncMap`: say that a scoped repository only needs the funcs its retained templates call.
16. ✅ `build`: replace the `TODO` with what the two passes do.

## Achievements

### Two-pass build ⭐⭐

`build` splits on `scoped := len(settings.roots) > 0`. `parseAsset` is new and holds both ways of
parsing one asset; `checkFunctions` and `parsedAsset.contributes` are new; everything between them
is untouched. 119 lines changed in `repository.go`, nothing at all in `resolve.go`,
`dependencies.go` or `sources.go`.

The negative check: pinning `scoped := false` fails
`TestScopedFuncMap/should_build_with_a_func_map_covering_the_roots_alone` and the clone case, and
nothing else. So the new tests bite on the change and not on the scaffolding around it.

### `WithMissingKey` ⭐⭐

It had no effect and no test. `build` now sets the option on the namespace that runs, and `derive`
carries it, so a `Clone` keeps it. Four subtests in `TestWithMissingKey`, one per behaviour plus
the clone.

### Tests 🏁 ⭐⭐

`funcmap_test.go`, 14 subtests. The three parse errors that must survive the permissive pass are
table-driven; `{{break}}` and `{{continue}}` are checked inside a `range`, which is what a stub
func map would have silently broken.

Package coverage 94.9%. `go test -race` green, `golangci-lint run` reports 0 issues, the whole
workspace builds and tests.

### Documentation 📚 ⭐

`WithRoots`, `WithFuncMap` and `doc.go` say that a scope only binds the functions its own templates
call, and each says the check runs on whole assets. `README.md` gains "A scope only binds the
functions it calls" with a worked example, and the audit section is corrected: it claimed a missing
function always fails the build.

## Appendix: what was measured

Probes run against Go's `text/template` on 2026-09-13.

**Where the parser reads the func map.** Two places, and only one of them is gated:

| site | gated by `SkipFuncCheck` | effect |
|---|---|---|
| `parse.go:800` | yes | `function %q not defined` |
| `parse.go:246` | **no** | whether `break` and `continue` lex as keywords |

Everything else still reports under the permissive pass:

```
syntax error:        template: b:1: unexpected EOF
undefined variable:  template: d:1: undefined variable "$z"
duplicate define:    template: e:1: template: multiple definition of template "x"
```

**Rejected: stub the unknown functions.** The first idea was to parse with the real map plus a stub for every
identifier-shaped word in the asset, which would have needed no new mode. It is wrong. A template that generates Go
contains the words `break` and `continue`, so the scan stubs them, `hasFunction("break")` turns true, and the lexer
stops emitting the keyword:

```
parsed with a "break" stub:  *parse.ActionNode
with SkipFuncCheck:          *parse.BreakNode
```

The template parses clean and fails only when it runs.

**Rejected: check the retained trees ourselves.** Walk the retained trees for `IdentifierNode` and check each name.
It gives per-template granularity and a better message — the template, the function and the position from
`tree.ErrorContext`. It also needs us to recognize the builtins, and the package-level `parse.Parse` does not know
them, so the probe has to go through `text/template`:

```
parse.Parse    knows "index": function "index" not defined
template.Parse knows "index": <nil>
```

Keep this in the drawer. If asset-wide granularity turns out to be too coarse, run the walk on the error path only:
when the second pass rejects an asset, check whether a template that asset actually contributes uses the missing name,
and stay silent if none does.

**What a scoped build no longer reports.** A bare identifier in a pruned template that is neither a builtin nor bound.
A typo there waits until a root reaches it.
