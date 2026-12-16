> [!NOTE]
> Last revision: 2026-12-16 (r15: enums selected by regexp, struct tags; r14: step 6 done, Pet converted; r13: first review round. Step 6 becomes the `Exports` and `Type` contracts; `CodeMatcher` renamed; unexported regexps give way to behaviour tests). Stream 3 of [codegen-roadmap.md](codegen-roadmap.md).

# gentesting: test what generated code does

## Summary

go-swagger checks its generated code with regular expressions over the source text: 1,490 `assertInCode` and friends
in 15,901 lines of test files. Those checks break on whitespace and pass on code that is wrong in ways the pattern does
not cover.

`gentesting` replaces most of them with black-box tests of **contracts**. A contract lists what a kind of generated
artifact must do through its exported API:

* a **model** decodes JSON, encodes JSON, and validates: `Validate` accepts this value and rejects that one with this
  error code;
* a **client operation** sends the request the spec describes and decodes each response into its typed result;
* a **server operation** binds the request into its params, rejects a bad one, and writes the responder's output.

The contracts and their matchers form the assertion library, the final deliverable. Three parts carry it:

1. **The runner** drives a batch: generate, run the source checks, build once, run the contract tests. The source
   checks read source and need no build: `go vet`, `golangci-lint` with a test-only config, and a doc check (every
   exported symbol documented, plus extra doc rules). They do not depend on the driver.
2. **The driver** loads the build and hands out values of generated types, functions and methods.
3. **The contracts** assert on those values (Appendix D).

The driver tests through **reflection**: advanced tests need real Go values, so the plugin backend comes first and
stays the main one. A plugin is a unix shared library. A **JSON interface** covers a subset of functional tests, and a
second backend implements only that subset, so those tests also run on Windows: a wasm build, or a generated test
harness.

At go-swagger's scale, one build per test does not fit. Tests **defer** their assertions: every test generates its
code first, one pass builds everything, then the deferred assertions run against that build.

The driver tests the exported API only. Unexported code stays checked by regexps over the source.

## Context

### The prototype: `fredbi/core/codegen/gentesting`

968 lines of Go, 1,288 with tests (last commit 4c3a80a, 2026-06-21), go 1.24.2, `stretchr/testify`. Its own tests pass on go1.27.4; building two plugins takes 2.6s.

What works:

* `parser.go` loads the package with `golang.org/x/tools/go/packages` and lists the top-level exported constants,
  variables, types and functions.
* `bootstrap.go` writes a `main` package that imports the target and re-exports every symbol as a variable: a constant
  as a variable holding its value, a type as a variable of that type, a function as a variable of its func type.
* `builder.go` runs `go build -buildmode=plugin`, opens the plugin and checks every symbol resolves.
* `driver.go` looks symbols up by kind and wraps each in an `Entry` (`reflect.Value` + `reflect.Type`): `IsStruct`,
  `IsSlice`, `IsMap`, `HasField`, `Field`, `HasMethod`.

What the README describes and the code does not do:

* `MakeWithType`, `CallFunction`, `CallMethod`: no function or method is ever called. Behaviour testing does not exist.
* `IsOfType`, `ElementType`, `KeyType` return stubs. The `Asserter` has `MustExportType` and nothing else.

Defects to fix in the port:

* The plugin builds into `<pkg>-testplugin` beside the source: two tests on one package collide (its own TODO).
* One package per build (its TODO: "multiple packages"). go-swagger generates `models`, `client`, `restapi` together.
* A plugin built without `-race` does not load in a test binary built with it. go-swagger's `gentest.BuildPlugin`
  handles that; the prototype does not.
* `go build` output goes to `os.Stdout`; no context, no timeout. `New` panics on an empty path.
* Formats the bootstrap with `golang.org/x/tools/imports`; codegen has `formatting` for that now.

### go-swagger today

* `generator/internal/gentest` (254 lines) has `GoModInit` (on `genapp.InitModule` since #3585), `GoModTidy`, `GoBuild` (16 calls) and `BuildPlugin`
  (1 call, for the template plugin test). Building generated code is already done; testing what it does is not.
* Most assertions render one model or one operation **in memory** and grep the formatted source. Heaviest files:
  `parameter_test.go` (4,457 lines), `model_test.go` (3,078), `operation_test.go` (1,607).
* Generated code imports `go-openapi/strfmt`, `runtime`, `validate`, `errors`, `swag`. A build needs those resolved,
  which an in-memory render never had to care about.

### go-swagger's playground (`hack/codegen-playground`, #3578)

Added 2026-12-08, its own module. Two pieces bear on this plan:

* `cmd/swaggerplay` builds go-swagger for `GOOS=wasip1 GOARCH=wasm`. `TestWASI` runs the 40 MB module under wazero,
  about 30s, skipped with `-short`. go-swagger already carries wazero as a test dependency, in a separate module.
* `internal/play/typecheck.go` type-checks the generated packages with `go/types`, from source, against export data
  for every other import (`gcexportdata`, read from an embedded zip). No `go build`, no toolchain at run time, and it
  runs in the browser.

The second one gives a cross-platform static check: compile errors without a build. It does not run the code.

### Constraints of the plugin route

* A plugin loads only into a program built by the same toolchain, with the same flags, and with the same version of
  every package both sides import.
* A plugin cannot be unloaded. Each `Build` in a test binary adds one for the life of the process.
* Not on Windows. go-swagger's `BuildPlugin` skips there.

## Where we stopped (2026-12-09, evening)

Proof of concept done end to end. Nothing is on upstream: both branches are backups on Fred's forks, no PRs, no CI.

* codegen `feat/gentesting-port` (worktree `.worktrees/feat/gentesting-port`), 9 commits on master 91ce92d, pushed to
  `upstream` (fredbi/codegen): `Build` 2f133fd, `PinHostVersions` 9e23c36, driver and `As` 88ccca8, `Model` 0886cce,
  own module 41b44dd, `Target` and `ShouldVet` 712e88c, per-call `t` for `Model` e199a0a, `ShouldGoDoc` 29411cd,
  `ShouldLint` ca80e20.
* go-swagger `feat/gentesting-contract` (worktree `.worktrees/feat/gentesting-contract` in go-swagger), one commit
  29c3ab1eb on master a2f2dbf3c, pushed to `upstream` (fredbi/go-swagger): `gentest/contract.go` (the go-openapi
  layer) and `TestSchemaValidationContract`, which replaces 9 regexp tests and runs vet, doc, lint, build and the
  model contracts. `go.mod` replaces both codegen modules with the local worktree: it builds on Fred's machine only.
* Source checks: detailed plan and open questions in [gentesting-source-checks.md](gentesting-source-checks.md) (r7).

Open, in the order to take them:

1. ⏳ Fred reviews the proof of concept before any more go-swagger tests are converted (step 8). First round
   2026-12-16 on the results (the shape of the library comes in a second round): the split between `gentesting` and
   go-swagger's `gentest` holds; the model contract reads well. Two changes: rename `CodeMatcher` (step 7.1), and
   add the `Exports` and `Type` contracts (step 6).
   Both branches rebased on 2026-12-16 (codegen master ea615f5, go-swagger master a6cf22199), tests pass. Since then
   (force-pushed to the fredbi forks 2026-12-16): codegen `feat/gentesting-port` gains 52a73eb (default cases for the new `exhaustive` settings)
   a83bf64 and 6d11ce3 (step 6); go-swagger `feat/gentesting-contract` amends its commit to 605307647 (the rename)
   and adds 53f03b3bc (Pet).
   Second round 2026-12-16: the API shape holds; split the flat package into `internal/...` packages, see
   [gentesting-layout.md](gentesting-layout.md) (r3: done the same day, 7 commits, aliases and wrappers).
2. 📝 go-swagger: a curated lint config for generated code (source-checks plan, Actions 1).
3. 🔍 Lint cost: +1.3s per target even warm; the cache does not seem to hit (source-checks plan, Actions 2).
4. 🔍 Measure a batch at go-swagger's size (Actions 4 below).
5. 🔍 Appendix B items 5, 7 and 8; source-checks Appendix A item 5 (golangci-lint version drift).
6. ⚠️ Release: codegen v0.0.11 still holds a `gentesting` package; tag the root and `gentesting/v0.0.x` together
   (source-checks plan, Settled item 6).
7. 🔍 Defects found on the way, to report or fix in go-swagger: `NumberValidations` accepts `{"age":0}` despite
   `exclusiveMinimum: 0` (optional non-pointer property); undocumented `ServeHTTP` on every operation handler;
   `APIHandlerSwaggerUI` deprecated in go-openapi/runtime (staticcheck SA1019); `Pet` encodes an absent optional
   `tags` array as `"tags":null` (no `omitempty`), found 2026-12-16; `Task` (todolist.allparams.yml) encodes a zero
   read-only `createdAt` (`strfmt.DateTime` value) as `"0001-01-01T00:00:00.000Z"`, found 2026-12-16 by
   `TestServerContract`.

## Re-activating this stream

Resumed and taken to a proof of concept on 2026-12-09: start from "Where we stopped" above. The steps below are
the original checklist, kept for the input checks (items 3 and 4):

1. Re-read the Summary and Appendices A to D. Settled: reflection first, plugin as the main backend; a JSON interface
   for a cross-platform subset; black box only; deferred batches through `t.Parallel()`; contracts (model, client,
   server) as the deliverable; source checks (vet, lint, doc) in the runner, outside the driver.
2. Still open: the second backend (wasm or a generated harness), and Appendix B items 3 and 5 to 8. None blocks the start.
3. Check the inputs have not moved: the prototype at `fredbi/core/codegen/gentesting` (last commit 4c3a80a,
   2026-06-21), go-swagger's `generator/internal/gentest`, and the counts in Context (1,490 regexp assertions).
   Last checked 2026-12-09 on go-swagger master a2f2dbf3c: same count; `GoModInit` moved to `genapp.InitModule`.
4. Re-run the probe in [gentesting-deferral-probe.md](gentesting-deferral-probe.md) on the current toolchain.
   Last run 2026-12-09, go1.27.4: same result.
5. Start with Actions 1 and 2: the port, then the deferred batch.

## Trajectory

> [!NOTE]
> r4 adds the source checks to the runner (step 3), the contracts (steps 6 and 7), and moves the asserter under them.

1. ✅ **Port the prototype** into `go-openapi/codegen/gentesting` (branch `feat/gentesting-port`)
   > `Build(ctx, dir, opts...) (*Driver, error)`; `Driver.Package(importPath)`; `Package.Type/Func/Var/Const/Lookup`;
   > `Entry` with the prototype's shape methods plus `Field` (with tag), `ElementType`, `KeyType`, `IsValid`.
   1. ✅ parser and symbol index: `golang.org/x/tools/go/packages`, keyed by import path; `main` packages skipped
   2. ✅ bootstrap rendered with `text/template` and formatted with `formatting.Format`. Written with `os.WriteFile`
      into a temp directory: `genapp` brings nothing for one file
   3. ✅ the bootstrap sits in the module through `go build -overlay`, so nothing is written next to the source; temp
      directory removed after `plugin.Open`; flags copied from `debug.ReadBuildInfo` (`-race`, `-msan`, `-asan`,
      `-tags`, `-gcflags`, `-asmflags`, `-trimpath`); context; output capped at 4096 bytes in the error
   4. ✅ several packages in one build: one `Symbols` table, `map[importPath]map[name]any` (types as `reflect.Type`,
      variables by address), instead of one plugin symbol per name with a prefix
   5. ✅ `go-openapi/testify/v2`
   6. ✅ symbols with no value: generic types and functions, untyped constants that overflow their default type.
      Indexed, `IsValid` false, `Symbol.Object` still holds the `go/types` object
   7. ➖ asserter not ported: step 6. `IsOfType` not ported: step 5
2. ⏳ **The build environment**
   > Each target has its own go.mod and go.sum (`go mod tidy` at the end of the generation). Targets agree with each
   > other within a run; the risk is the test binary. Reproduced 2026-12-09: host requiring strfmt v0.27.4, target
   > tidied to v0.27.5 from the proxy, `plugin.Open` fails "different version of package
   > github.com/go-openapi/strfmt/internal/countries". go-swagger's generator test binary links errors, runtime,
   > strfmt, swag and validate: all of them shared with generated code.
   1. ✅ `PinHostVersions(dir)`: requires every module the test binary links, at its version (replacements copied,
      relative directories resolved against the host module). Call it before `go mod tidy`: tidy keeps the pins and
      drops what the target does not import. Tested offline: pin, tidy with `GOPROXY=off`, build, load
   2. ✅ version hint: when `plugin.Open` fails on a package version, the error names the module, the test binary's
      version and the target's; a standard library package points at toolchain or flags
   3. ✅ `GOWORK=off`, no workspaces (decided 2026-12-09)
   4. ➖ seeding go.mod from `debug.ReadBuildInfo` outside tests: not needed, `PinHostVersions` covers it
   5. ✅ **go-swagger rehearsal** ([gentesting-swagger-rehearsal.md](gentesting-swagger-rehearsal.md)), 2026-12-09:
      `GenerateModels` with `WithInitModule`, `PinHostVersions`, `go mod tidy` with `GOPROXY=off`, `Build`, then
      the model contract by hand on `NamedString` and `StringValidations`. Passes: 3.6s cold, 1.1s warm, 10.6s under
      `-race`. What it showed:
      * 🐞 build information records a directory replacement with version `(devel)`, not `""`: `PinHostVersions` wrote
        `replace X => /dir (devel)`, which does not parse. Fixed; the unit test now uses the real shape
      * the pinned `replace` lines stay after tidy (tidy never drops a `replace`), here go-swagger and codegen. Harmless
        noise. 🔍 Prune the replacements of modules the tidied go.mod does not require?
      * the contract caught a wrong expectation of mine: JSON Schema patterns are not anchored, so `"-bad"` matches
        `[A-Za-z0-9][\w- ]+`. A regexp over the source never meets that question
      * the test needed a walker for validation codes through `CompositeError`, and "decode into a new value, then
        Validate": both belong in the go-openapi layer of the model contract (step 7.1, Appendix B item 6). By hand it
        is 40 lines for what `TestSchemaValidation_Strings` checks with 5 regexps; with the contract, about 8
3. ✅ **Source checks**, as methods of `Target` (details in `gentesting-source-checks.md`, r7)
   1. ✅ `ShouldVet`: `go vet` subprocess; also proves the code compiles, with no plugin (712e88c)
   2. ✅ `ShouldLint`: golangci-lint with a forced-safe copy of the config (ca80e20). ⏳ go-swagger's config to write
   3. ✅ `ShouldGoDoc`: in-process over parsed packages; scopes and pluggable rules, `StartsWithName` (29411cd)
   4. 🧪 a `go/types` check against export data, as go-swagger's playground does: compile errors without a build,
      on Windows too
4. ✅ **Deferred execution** (Appendix C) — decided 2026-12-09, no new code needed
   > The workflow: each test generates into its own target (`t.TempDir()` or `t.ArtifactDir()`), with its own
   > `go.mod` and `go.sum` (`go mod tidy` at the end of the generation), calls `t.Parallel()`, then
   > `gentesting.Build(t.Context(), target)` and asserts. go test runs every top-level test up to `t.Parallel()`
   > before resuming any, so all generation happens first; the builds then run concurrently, bounded by `-parallel`.
   > The target directory lives until the test ends, so neither artifacts nor copies are needed.
   1. ✅ **No workspaces** (Fred, 2026-12-09): the plugin builds with `GOWORK=off`, from the target module, its
      `main` package joined to the module through `-overlay`. That is `Build` as committed in 2f133fd
   2. ✅ **One plugin per module.** Measured: 100 targets of 20 types each, 16 cores, 7.6s (8.2s under `-race`), all
      100 plugins loaded in one process. One plugin for all 100 took 2.4s, but needs every target in one module
   3. ✅ verified across top-level tests: one wave with `-shuffle=on` and `-run`; one wave per round with `-count=2`
   4. ➖ the single-plugin `Batch` (subtests of one parent, case directories in one module): set aside on branch
      `wip/gentesting-batch` (8bdf9f9)
   5. 📝 `t.ArtifactDir()` (Go 1.26) as the target keeps the generated code with `go test -artifacts`; document it
   6. 📝 module paths unique per test binary: a plugin holding a package path already loaded with other content fails.
      Identical content (`-count=2`, deterministic generator) loads again
5. ✅ **The reflection driver** (plugin backend)
   1. ✅ shape: `Fields` (promoted included), `Methods` (pointer receivers included), `TypeString`, `IsOfType`.
      Type names as `go/types` writes them, full package paths (Appendix B item 2, settled): checked against
      `go/types` for every fixture function, variable, field and method. `byte`, `rune`, `interface{}` normalized
   2. ✅ values: `Call` (variadic; arguments as Go values, `reflect.Value` or `Entry`; nil for zero; a panic becomes an
      error with its stack), `Method` (bound; pointer receivers on addressable values), `Set`; results are entries
   3. ✅ JSON: `DecodeJSON` in place, `EncodeJSON` through the address, so the generated `UnmarshalJSON` and
      `MarshalJSON` run whatever their receiver. `Validate(strfmt.Registry)` stays in the go-openapi layer
   4. ✅ **hatches** for tests the library does not cover: `As[T](entry)` returns the value as any type the test binary
      knows, value first then address (pointer-receiver methods; shares the value); raw views stay exported:
      `Entry.Value`, `Entry.Type`, `Symbol.Object`, `Package.Types`
   5. ✅ rehearsal rerun on go-swagger output: `DecodeJSON` + `As[validatable]` replace the hand-written reflection
6. ✅ **Exports and Type contracts** (decided and done 2026-12-16, a83bf64 and 6d11ce3 on `feat/gentesting-port`, replaces the prototype's `MustExportType`,
   `MustBeStruct`, `MustHaveField`). The regexps also check that generated code exports some symbols with some type
   and value. In go-swagger these are mostly enums: `PetStatusAvailable PetStatus = "available"`
   (`templates/schemavalidator.gotmpl`, 4 `const (` blocks). Same style as `Model`: methods take `t`, report
   with `t.Errorf`, return bool.
   1. ✅ `NewExports(pkg)`, over a `*Package`:
      ```go
      api := gentesting.NewExports(pkg)
      api.HasType(t, "Pet")
      api.HasConst(t, "PetStatusAvailable", "PetStatus")    // exists, with this type
      api.ConstEquals(t, "PetStatusAvailable", "available") // want converted to the constant's type (6.5)
      api.HasVar(t, "DefaultSchemes", "[]string")
      api.VarEquals(t, "DefaultSchemes", []string{"http"}) // same conversion; DeepEqual for slices and maps
      api.HasFunc(t, "NewPet", "func() *Pet")
      ```
   2. ✅ `Type`, a contract over a type entry; `Model` embeds it, so client params and handlers get it too:
      ```go
      m.HasMethod(t, "DeepCopy", "func() *Pet")                     // signature without the receiver
      m.Implements(t, reflect.TypeFor[encoding.BinaryMarshaler]()) // T or *T
      m.Implements(t, reflect.TypeFor[fmt.Stringer](), gentesting.ByValue()) // T only
      ```
      By default a method on `T` or on `*T` passes. `ByValue()` requires it on `T`; use it only where that matters.
   3. ✅ type arguments: strings in the form of `Entry.TypeString` (full package paths, Appendix B item 2), with one
      shorthand: a bare identifier that is not predeclared names a type of the package under test (`"PetStatus"`,
      `"func() *Pet"`). Any other package needs its full path, so `strfmt.Date` and `models.Date` never collide.
      Done without parsing: `go/parser.ParseExpr` rejects full import paths. `matchesType` renders the actual type
      twice, `typeString` and `typeStringIn(t, local)` (the package under test bare), and compares the wanted string
      with both. A string that mixes a bare local type with a full local path matches neither.
      Each string method has a `reflect.Type` twin for cases a string cannot write well (`HasConstType`,
      `HasVarType`, `HasFuncType`, `HasMethodType`). The test gets package types from `Entry.Type()`.
   4. ✅ enum helpers (decided 2026-12-16): the kind is explicit, one method each.
      ```go
      api.ConstEnum(t, `^PetStatus[A-Z][a-z]+$`, "string", map[string]any{"PetStatusAvailable": "available", "PetStatusSold": "sold"})
      api.VarEnum(t, `^Day`, "Day", map[string]any{"DayOne": time.Date(2026, 1, 1, 0, 0, 0, 0, time.UTC)}) // strfmt.Date
      ```
      The enum is the set of exported constants (`ConstEnum`) or variables (`VarEnum`) whose name matches the regexp
      and whose type matches (decided 2026-12-16: names are built by appending prefixes and suffixes, so a prefix rule
      always collides, as `PetStatus` and `PetStatusCode`). The regexp is used as written, no implicit anchors.
      The map lists **all** the members: a member missing from the map fails, and so does a key outside the regexp.
      The helpers stay simple: an enum on an interface type (`any`), or on a type that is not comparable, is out of
      scope. Use the lower-level API for those: `Package.Const`/`Package.Var`, then `As[T]` or `Entry.Value`.
   5. ✅ value conversion (`convert.go`), shared by `ConstEquals`, `VarEquals` and the enum helpers: `want` is `any`, converted to
      the symbol's type, then compared.
      * Go conversion rules, through `reflect.Type.ConvertibleTo`: a `time.Time` converts to a `strfmt.Date`
        (`type Date time.Time`); a `string` does not (no parsing).
      * Numbers convert only without loss: `4` fits an `int` and a `uint`; `-4` fails a `uint`, `300` a `uint8`,
        `1.5` an `int`. Checked with `OverflowInt`/`OverflowUint`/`OverflowFloat`, the sign, and a round trip for
        float to int.
      * No number to `string`: Go converts `65` to `"A"`, and the helper rejects it.
      * Compare with an `Equal(T) bool` method when the type has one, otherwise `reflect.Value.Equal`.
      Two different failures: "cannot use int -4 as uint" when `want` does not fit the type, and
      "PetStatusSold = "sold", want "solde"" when only the value differs. Missing and extra names get their own
      messages too.
   6. ⏳ go-swagger: `TestSchemaValidation_Pet` converted (53f03b3bc): `HasMethod`, `Implements`, `ConstEnum` on the
      status enum, `Rejects` with `EnumFailCode`.
   7. ✅ property enums have no named type (`PetStatusAvailable string = "available"`); the regexp of 6.4 selects
      them. Fred may give them a named type later, with the current form kept as an option.
   8. ✅ struct fields and tags on `Type` (6d11ce3): `HasField`, `HasFieldType`, `HasTag(t, field, key, want)` for the
      whole value, `HasTagOption(t, field, key, option)` for one option after the name. Promoted fields count.
      JSON behaviour stays with the model contract; these check tag options go-swagger sets on purpose.
7. ⏳ **Contracts** (Appendix D)
   1. ✅ model (0886cce; per-call `t` e199a0a): `NewModel(entry, WithValidator(v))`; `Accepts(t, doc)`,
      `Rejects(t, doc, matchers...)`, `RoundTrips`, `Marshals`. New zero value per assertion; reports with `t.Errorf` naming type and document; returns bool.
      Hooks: `Validator func(Entry) error` (reaches the value through `As`), `ErrorMatcher` (`Match`, `String`).
      `Rejects` passes a `*RejectError{Stage, Err}`; generic matchers `AtDecode`, `AtValidate`, `ErrorContains`,
      `ErrorIs`. JSON compared as values. Also `Entry.New`.
      go-openapi layer first in the rehearsal module, now in go-swagger's `gentest/contract.go`: `Validator(strfmt.Registry)`, `Code(c).At(path)`
      walking `Unwrap() []error`. 📝 Rename (review 2026-12-16): `CodeMatcher` reads as "matches the generated
      code"; it becomes `ValidationErrorMatcher`, built by `gentest.ValidationError(code).At(path)`. Rehearsal: 9 definitions behind 9 tests of go-swagger's `schemavalidation_test.go`
      (62 regexp assertions, 235 lines) become 36 contract assertions in 112 lines, setup included. All pass, 1.2s.
      Found on the way:
      * 🔍 `NumberValidations` accepts `{"age":0}` despite `exclusiveMinimum: 0`: `Age int32` with `omitempty`, and
        `validateAge` returns early on `typeutils.IsZero`. go-swagger's design for optional non-pointer properties.
        The regexp test (`validate.MinimumInt("age",`) cannot see it; the contract records it as an accepted case
   Design for 7.2 to 7.4 and URL builders: [gentesting-handlers.md](gentesting-handlers.md) (r1, 2026-12-16).
   2. 📝 client operation: params set through the `WithX` setters, request checked on an `httptest.Server`, each
      response decoded into its typed result or error
   3. 📝 server operation: API handler with stubs from `reflect.MakeFunc`, requests sent through it, response and
      received params checked
   4. 🧪 generated client against generated server, one spec for both sides
8. 🏁 **Prove it on go-swagger**: convert `schemavalidation_test.go` (300 assertions) and a slice of `model_test.go`.
   Count what the regexps checked that the contracts check, and what the contracts catch that the regexps did not.
   Measure one batch of `models` + `client` + `restapi`
9. 🧪 **The JSON interface**, cross-platform (Appendix D): models as JSON in, errors and JSON out; handlers as HTTP
   exchanges serialized to JSON. Implemented by the plugin backend first, then by a second backend: wasm or a
   generated harness, undecided
10. 📚 package doc and README

## Actions

1. ✅ Port step 1, with the reflection driver kept: plugin is the main backend
2. ✅ Deferral (step 4): no code, `t.Parallel()` then `Build`, one plugin per module
3. ✅ The build environment (step 2): `PinHostVersions` and the version hint committed (e84062e); go-swagger
   rehearsal passes; the `(devel)` fix folded into 9e23c36
4. 🔍 Measure a batch at go-swagger's size before writing many tests against it
5. ✅ Model contract (step 7.1) on the plugin backend; 9 of the 29 tests of `schemavalidation_test.go` converted in
   go-swagger (`TestSchemaValidationContract`, -262 lines, commit 29c3ab1eb on the fork). Proof of concept only:
   the other 20 tests wait until Fred accepts the concept (step 8)
6. ✅ Source checks (step 3): `ShouldVet`, `ShouldGoDoc`, `ShouldLint` on `Target`
7. 🔍 The open questions in Appendix B, items 5, 7 and 8

## Achievements

* ✅ The port (step 1), 2026-12-09: two fixture packages build and load in about 0.5s, 6s under `-race`.
  Lint clean; tests skip with `ErrNotSupported` where plugins do not work
* ✅ Deferral settled (step 4), 2026-12-09: one plugin per module, 100 targets in 7.6s on 16 cores
* ✅ Model contract and go-swagger proof (step 7.1), 2026-12-09 ⭐⭐: 62 regexp assertions in 235 lines become 36
  contract assertions; the contract caught a behaviour the regexps could not see (`{"age":0}` accepted)
* ✅ Source checks (step 3), 2026-12-09 ⭐⭐: three checks found three real defects in go-swagger output on the first
  probe (undocumented `ServeHTTP`, deprecated `APIHandlerSwaggerUI`, and lint silently skipping generated files)

## Appendix A — backends, and what they force on the API

| | plugin (first) | wasm (later) | generated `_test.go` |
|---|---|---|---|
| Platforms | linux, darwin, freebsd | all, Windows included | all |
| Where assertions run | the test binary, through `reflect` | inside the wasm module | inside the package's own test binary |
| Crossing the boundary | none: same process, same types | serialized: wasm exports take and return numbers and memory | none |
| Host must match | toolchain, flags, every shared dependency | nothing | nothing |
| Cost | one `go build -buildmode=plugin` per batch | one `GOOS=wasip1 GOARCH=wasm` build, plus a wasm runtime such as wazero | one `go test` per batch |

Settled 2026-12-09:

* ✅ **Reflection first.** Advanced tests need real Go values: build one, call a method on it, compare fields. Only the
  plugin backend gives that, so the driver keeps `reflect` and the plugin stays the main backend.
* ✅ **A JSON interface for a subset.** Functional tests that need only JSON in, JSON out and error strings go through a
  narrower interface. The plugin backend implements it on top of reflection; a second backend implements only it, and
  those tests then run on Windows.
* A wasm runtime is a new dependency (wazero is pure Go). It belongs in a separate module, as `formatting/enable/gofumpt`
  does for gofumpt, so codegen's root module stays free of it. go-swagger's playground already runs a wasip1 build
  under wazero in `TestWASI`, in its own module.

🔍 **Second backend: wasm or a generated harness**, undecided. The harness writes the assertions as Go source into an
external `_test` package and runs `go test`: it runs on Windows, needs no matching host, and calls methods without
reflection. The price is assertions written as text, and results read back from `go test -json`. Either one only has
to implement the JSON interface.

## Appendix B — questions

1. ✅ **Black box only** (settled 2026-12-09, refined 2026-12-16). The driver sees the exported API. go-swagger's
   regexp checks on unexported helpers (`validateNoTls` in `model_test.go`, `var stringThingEnum []any`,
   `validateStringThingEnum(...)`) do not move to the driver: behaviour tests replace them (`Rejects` on a value
   outside the enum). Checks on exported symbols move to the `Exports` and `Type` contracts (step 6).
2. ✅ **Type names as `go/types` writes them** (settled 2026-12-09, step 5): full package paths,
   `IsOfType("*github.com/go-openapi/strfmt.DateTime")`, not `reflect.Type.String()`. The contracts of step 6 add
   a shorthand (a bare identifier names a type of the package under test) and `reflect.Type` twins for complex cases
   (2026-12-16).
3. ✅ **Lint** (settled 2026-12-09): `Target.ShouldLint`; gentesting embeds a default config, go-swagger ships its
   own; a missing binary logs and returns false, and fails under `CI` or `WithLintRequired()`. Version drift stays
   open in `gentesting-source-checks.md` (Appendix A item 5).
4. ✅ **Module layout** (settled 2026-12-09): `gentesting` is its own module, for a freer hand on dependencies
   (see `gentesting-source-checks.md`, Settled item 6). The second backend goes in its own.
5. 🔍 **Order of contracts**: models first as the proof on go-swagger, handlers after? (proposed)
6. ✅ **Where the go-openapi layer lives** (settled 2026-12-09): it starts in go-swagger
   (`generator/internal/gentest/contract.go`). Now that `gentesting` is its own module it could move there later.
7. 🔍 **Case files**: cases per definition in a data file beside the spec (valid values; invalid values with their
   code), so a go-swagger test reduces to "generate, run the cases". Worth it, or is Go code enough?
8. 🔍 **Schema oracle**: derive boundary values from the schema and check the generated `Validate` agrees with
   `validate.AgainstSchema`. go-swagger departs from the spec on purpose (`x-nullable`, `readOnly`, some formats),
   and each departure needs a declared exception. In scope, or parked until 7 has converted real tests?

## Appendix C — deferring through the test runner

> [!NOTE]
> r7: the mechanism holds one level up, across top-level tests (probe 2026-12-09). The design uses that level:
> one plugin per test, built after `t.Parallel()`. The batch below, inside one parent test, is set aside.

Fakers (JSON generated from a JSON schema, with known valid and invalid properties) are the v2 answer to the oracle
question of Appendix B, item 8. Separate concern.

A parallel subtest pauses at `t.Parallel()` and resumes only after its parent's function returns. Code at the end of
the parent's body therefore runs after every subtest reached `t.Parallel()`, and before any of them continues.

Probe ([gentesting-deferral-probe.md](gentesting-deferral-probe.md)), 2026-12-09, go1.27.4, `-race`: four subtests each record "generate", call `t.Parallel()`, then record "assert";
the parent records "build once" after its loop. The log reads `generate 0..3`, `build once`, then the four asserts in
parallel. A failure in one deferred subtest is reported on that subtest.

So the batch needs no scheduler of its own:

```
TestModels
  t.Run(case)  generate → batch.Register(pkg) → t.Parallel()   ← pauses here
  ...
  batch.Build()                                                 ← parent body, after the loop
  (cases resume) d := batch.Driver(t) → assertions
```

Limits:

* ⚠️ **Unique import paths.** A plugin holding a package already loaded under the same import path with different
  content fails: "plugin was built with a different version of package ...". Verified 2026-12-09. Identical content
  loads again. So every generated package in one test binary needs its own import path: a batch gives each case its
  own directory below one module, and two batches must not reuse a path.
* A batch spans one top-level test. Top-level tests do not share a point where all have generated, so a package with
  several top-level tests builds several times. One top-level test per spec fixture is the natural unit.
* `-run` selecting a few subtests builds only what they registered, which is the right thing.
* A subtest that skips or fails before registering leaves nothing to build. A batch with nothing registered skips its
  build.

## Appendix D — contracts

Black-box testing checks a contract: what the exported API of a generated artifact must do. Implementation details,
unexported code included, stay checked by regexps over the source.

### Calls go through interfaces

A plugin shares types with the test binary. Once the driver makes a value of a generated type (`reflect.New` on the type
found by name), the contract type-asserts it to interfaces the test binary already knows: `json.Marshaler`,
`json.Unmarshaler`, `interface{ Validate(strfmt.Registry) error }`, `interface{ ContextValidate(context.Context,
strfmt.Registry) error }`. Reflection finds the type and makes the value; it is not needed for the calls.

Handlers need more reflection: every operation has its own params, result and error types. The contract sets params
through the generated `WithX` setters by name, and builds server stubs with `reflect.MakeFunc`.

### Model contract, sketched

```go
m := batch.Driver(t).Model("NamedString")

m.Accepts(`"abcde"`)                                    // decodes, Validate returns nil
m.Rejects(`"ab"`, oa.Code(errors.TooShortFailCode))     // Validate fails with this code
m.Rejects(`12`, oa.AtDecode())                          // UnmarshalJSON fails
m.RoundTrips(`{"id":1,"tags":["a"]}`)                   // decode, encode, JSONEq
m.Marshals(`{"id":1}`, `{"id":1,"kind":"Cat"}`)         // output differs on purpose
```

Constraint values above are illustrative. Matchers match on error code and path from `go-openapi/errors`, never on
the message.

Today's `TestSchemaValidation_Strings` renders `NamedString` and greps for `validate.MinLength`,
`validate.MaxLength`, `validate.Pattern`. The contract checks that a short string is rejected.

### Handler contracts

* **Client operation**: `NewGetTodosParams()`, fields set through `WithX`, the operation called against an
  `httptest.Server`. Checked: the request the server receives (method, path, query, headers, body), and that each
  response decodes into the right typed result or error (`*GetTodosNotFound`).
* **Server operation**: binding through `BindRequest` alone needs a `middleware.MatchedRoute`. Simpler: build the whole
  API handler, fill each `XxxHandler` with a `reflect.MakeFunc` stub, send `http.Request`s through it, and check the
  response and the params the stub received. Covers `parameter_test.go` and `urlbuilder_test.go` (428 assertions).

### Contracts over the JSON interface

* **Model**: the type name and a JSON input go in; the decode error, the validation errors (code, path) and the
  re-encoded JSON come out. Most model regexps (868 of 1,490, in `model_test.go`, `schemavalidation_test.go`,
  `enum_test.go`, `discriminators_test.go`) fall in this subset.
* **Handlers**: the HTTP exchange is the data — method, URL, headers and body, serialized as JSON.
  * Server: the backend serves the generated handler with `httptest` and returns the recorded response.
  * Client: the backend gives the generated client a transport that forwards each request to the host and returns
    the host's canned response.

No Go value crosses the boundary in either case, so handler contracts can also run on the second backend.

### Where cases come from

1. Written in Go, as sketched above.
2. A data file beside the spec (Appendix B, item 7).
3. Derived from the schema, with `validate.AgainstSchema` as the oracle (Appendix B, item 8).

### What stays on regexps or source checks

* unexported helpers, only where no behaviour test can reach them (Appendix B item 1);
* layout: which file a type lands in;
* doc comments and `swagger:model` annotations: reflection cannot see them. The doc check (Trajectory step 3.3) covers
  the "documented" rule; specific annotations stay regexps, or a `go/ast` check.
