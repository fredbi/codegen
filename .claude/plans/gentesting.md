> [!NOTE]
> Last revision: 2026-12-09 (r2, parked: reflection-first driver, deferred builds, black box only — nothing implemented). Stream 3 of [codegen-roadmap.md](codegen-roadmap.md).

# gentesting: test what generated code does

## Summary

go-swagger checks its generated code with regular expressions over the source text: 1,490 `assertInCode` and friends
in 15,901 lines of test files. Those checks break on whitespace and pass on code that is wrong in ways the pattern does
not cover.

`gentesting` replaces most of them with a driver that takes a generated package and:

1. compiles it,
2. runs `go vet` on it, and the linters when they are installed,
3. loads it and runs black-box tests against its exported API: this type exists and is a struct, this constructor
   returns that, this value marshals and unmarshals back to itself, this validation rejects that input.

The driver tests through **reflection**: advanced tests need real Go values, so the plugin backend comes first and
stays the main one. A plugin is a unix shared library. A **JSON interface** covers a subset of functional tests, and a
second backend implements only that subset, so those tests also run on Windows: a wasm build, or a generated test
harness.

At go-swagger's scale, one build per test does not fit. Tests **defer** their assertions: every test generates its
code first, one pass builds everything, then the deferred assertions run against that build.

The driver tests the exported API only. Unexported code stays checked by regexps over the source.

## Context

### The prototype: `fredbi/core/codegen/gentesting`

About 950 lines of Go, go 1.24.2, `stretchr/testify`. Its own tests pass on go1.27.4; building two plugins takes 2.6s.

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

* `generator/internal/gentest` (254 lines) has `GoModInit`, `GoModTidy`, `GoBuild` (16 calls) and `BuildPlugin`
  (1 call, for the template plugin test). Building generated code is already done; testing what it does is not.
* Most assertions render one model or one operation **in memory** and grep the formatted source. Heaviest files:
  `parameter_test.go` (4,457 lines), `model_test.go` (3,078), `operation_test.go` (1,607).
* Generated code imports `go-openapi/strfmt`, `runtime`, `validate`, `errors`, `swag`. A build needs those resolved,
  which an in-memory render never had to care about.

### Constraints of the plugin route

* A plugin loads only into a program built by the same toolchain, with the same flags, and with the same version of
  every package both sides import.
* A plugin cannot be unloaded. Each `Build` in a test binary adds one for the life of the process.
* Not on Windows. go-swagger's `BuildPlugin` skips there.

## Re-activating this stream

Parked on 2026-12-09, at r2, with nothing built. To pick it up:

1. Re-read the Summary and Appendices A to C. Settled: reflection first, plugin as the main backend; a JSON interface
   for a cross-platform subset; black box only; deferred batches through `t.Parallel()`.
2. Still open: the second backend (wasm or a generated harness), and lint (config and runner). Neither blocks the start.
3. Check the inputs have not moved: the prototype at `fredbi/core/codegen/gentesting` (last commit 655fa59,
   2026-07-26), go-swagger's `generator/internal/gentest`, and the counts in Context (1,490 regexp assertions, taken
   2026-12-08 on go-swagger master c774dd141).
4. Re-run the probe in [gentesting-deferral-probe.md](gentesting-deferral-probe.md) on the current toolchain.
5. Start with Actions 1 and 2: the port, then the deferred batch.

## Trajectory

1. 📝 **Port the prototype** into `go-openapi/codegen/gentesting`
   > Replace the placeholder package. Keep what works, fix the defects above.
   1. 📝 parser and symbol index, unchanged in behaviour
   2. 📝 bootstrap rendered and formatted with `formatting.Format`, written through `genapp`
   3. 📝 builds in `t.TempDir()`, with `-race` matched to the test binary, a context, output captured into the error
   4. 📝 several packages in one build: one plugin re-exporting each package under its own prefix
   5. 📝 `go-openapi/testify/v2` in place of `stretchr/testify`
2. 📝 **The build environment**
   > The hard part. Generated code must resolve its imports at the versions the test binary was built with, or the
   > plugin does not load.
   1. 📝 a `go.mod` for the generated code requiring what the host module requires, at the host's versions. Read from
      `debug.ReadBuildInfo`, which carries them in a test binary (checked for the #80 work)
   2. 📝 offline by default: `GOFLAGS=-mod=mod`, `GOPROXY=off`, the module cache already holding everything
   3. 📝 reuse `genapp.InitModule` and `genapp.TidyModule`
3. 🔍 **Static checks**: `go vet` always. Linting is open on both counts, the config and the runner (Appendix B)
4. 📝 **Deferred execution** (Appendix C)
   > Generate everything, build once, then assert. Go's test runner already orders it that way.
   1. 📝 a `Batch` per top-level test: subtests register their generated packages, then call `t.Parallel()`
   2. 📝 `Batch.Build()` at the end of the parent's body: one module, one plugin re-exporting every registered package
   3. 📝 `Batch.Driver(t)` in a subtest, after the build. Called before it, it fails the subtest with a clear message
   4. 📝 a build failure fails every registered subtest, each naming its own package in the compiler output
5. 📝 **The reflection driver** (plugin backend)
   1. 📝 shape: kind, struct fields and their tags, element and key types, methods and their signatures. Types matched
      on their package path from `go/types`, not on `reflect.Type.String()`
   2. 📝 values: construct a value of an exported type, call a function or a method, read the result as a Go value
   3. 📝 helpers for generated models: JSON round trip, `Validate(strfmt.Default)` accepts / rejects
6. 📝 **The asserter** on the reflection driver: `MustExportType`, `MustBeStruct`, `MustHaveField`, `ShouldBeOfType`,
   one subtest per step, as the prototype README sketches
7. 🏁 **Prove it on go-swagger**: convert a slice of `model_test.go`, count what the regexps checked that the driver
   checks, and what the driver catches that the regexps did not. Measure one batch of `models` + `client` + `restapi`
8. 🧪 **The JSON interface**, cross-platform: a subset of functional tests (JSON in, JSON out, errors as strings),
   implemented by the plugin backend first, then by a second backend. wasm or a generated harness: undecided
9. 📚 package doc and README

## Actions

1. 📝 Port step 1, with the reflection driver kept: plugin is the main backend
2. 📝 The deferred batch (step 4) right after, since every test written afterwards depends on its shape
3. 📝 The build environment (step 2), on a fixture generated by go-swagger, kept in `testdata/` with its own `go.mod`
4. 🔍 Measure a batch at go-swagger's size before writing many tests against it
5. 🔍 Lint: decide the config and the runner (Appendix B) — not blocking steps 1 to 6

## Achievements

_(empty)_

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
  does for gofumpt, so codegen's root module stays free of it.

🔍 **Second backend: wasm or a generated harness**, undecided. The harness writes the assertions as Go source into an
external `_test` package and runs `go test`: it runs on Windows, needs no matching host, and calls methods without
reflection. The price is assertions written as text, and results read back from `go test -json`. Either one only has
to implement the JSON interface.

## Appendix B — questions

1. ✅ **Black box only** (settled 2026-12-09). The driver sees the exported API. go-swagger's checks on unexported helpers
   (`validateNoTls` in `model_test.go`) stay as regexps over the source.
2. 📝 **Proposed: type names come from `go/types`.** `IsOfType("strfmt.DateTime")` matches on the package path the parser
   recorded, not on `reflect.Type.String()`.
3. 🔍 **Lint: which config, and which runner.** Both open.
   * Config: go-swagger's own `.golangci.yml`, or one shipped with `gentesting` for generated code.
   * Runner: the `golangci-lint` binary when it is on `PATH` (version drift between machines, not a Go dependency);
     a fixed set of `go/analysis` passes run in-process through `x/tools` (stable, but a small subset of the linters);
     or `go vet` alone, with linting left to CI.
4. 📝 **Proposed module layout.** `gentesting` in the root module needs only `x/tools` (already required). The second backend goes in its
   own.

## Appendix C — deferring through the test runner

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

* A batch spans one top-level test. Top-level tests do not share a point where all have generated, so a package with
  several top-level tests builds several times. One top-level test per spec fixture is the natural unit.
* `-run` selecting a few subtests builds only what they registered, which is the right thing.
* A subtest that skips or fails before registering leaves nothing to build. A batch with nothing registered skips its
  build.
