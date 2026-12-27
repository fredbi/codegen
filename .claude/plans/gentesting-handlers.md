> [!NOTE]
> Last revision: 2026-12-26 (r6: both branches rebased, commit ids updated; r5: checks on testify, gentest.Server and Reply; r4: actions 2 and 3 done, URL builders converted; r3: open questions 1 to 6 settled on the proposals; r2: RoundTrips over client and server; r1: proposal). Companion to [gentesting.md](gentesting.md), steps 7.2 to 7.4;
> builds on the layout of [gentesting-layout.md](gentesting-layout.md).

# gentesting: contracts for generated servers and clients

## Summary

Extend the contracts from models to the HTTP side of generated code:

* a **server operation** binds a request into its params, rejects a bad one, and writes what its responder holds;
* a **client operation** writes its params into the request the spec describes, and reads each response into its
  typed result or error;
* a **URL builder** builds the path and query of an operation;
* a generated client talks to the generated server of the same spec.

Every check goes through an HTTP exchange: a request and a response, as plain data. The same data serves the JSON
interface later (Appendix D of gentesting.md), so these contracts can run on a second backend.

As with models, `gentesting` holds the generic part (exchanges, stubs, recording server), and go-swagger's `gentest`
holds the go-openapi part (how to build the API, the client, the params).

## Context

### What the regexps check today

576 assertions in 6 go-swagger test files: `parameter_test.go` 255, `urlbuilder_test.go` 183, `server_test.go` 49,
`operation_test.go` 40, `client_test.go` 27, `response_test.go` 22. Most check the binding and formatting code:
`stringutils.SplitByFormat(qvSiBool, "ssv")`, `validate.MinItems("siInt", "query", siIntSize, 5)`,
`_path = strings.ReplaceAll(_path, "{siInt}", siInt)`. A request with `?siInt=1 2 3` bound into `[]int64{1, 2, 3}`
checks the same thing by behaviour.

### What go-swagger generates (spec with `getPet` and `addPet`, tag `pets`, 2026-12-16)

Server, packages `restapi`, `restapi/operations`, `restapi/operations/pets`:

* `restapi.SwaggerJSON` holds the spec; `operations.NewPetsAPI(*loads.Document) *PetsAPI`;
* `PetsAPI` has one field per operation, `PetsGetPetHandler pets.GetPetHandler` (an interface with
  `Handle(GetPetParams) middleware.Responder`), and `pets.GetPetHandlerFunc` adapts a func to it;
* `api.Serve(nil)` returns the `http.Handler`;
* params: `GetPetParams{HTTPRequest, ID int64, Verbose *bool, XRequestID *string}`;
* responders: `NewGetPetOK().WithPayload(*models.Pet)`, `NewGetPetNotFound()`, `NewGetPetDefault(code)`;
  constants `GetPetOKCode`;
* URL builders: `GetPetURL{ID, Verbose}` with `Build() (*url.URL, error)` and `String()`.

Client, packages `client`, `client/pets`:

* `pets.New(runtime.ContextualTransport, strfmt.Registry) ClientService`;
  `GetPet(*GetPetParams, ...ClientOption) (*GetPetOK, error)`;
* params: `NewGetPetParams()`, setters `WithID`, `WithVerbose`, `WithXRequestID`;
* results: `*GetPetOK{Payload *models.Pet}`; errors `*GetPetNotFound`, `*GetPetDefault`, or a `runtime.APIError`.

## Design

### Exchanges (generic, `internal/contracts`)

```go
type Request struct {
	Method string
	Path   string            // with the base path: "/api/pets/5"
	Query  url.Values        // compared per key, order of keys ignored, order of values kept
	Header map[string]string // the request must carry these; others are ignored
	Body   string            // compared as JSON when the content type is JSON, as bytes otherwise
}

type Response struct {
	Status int
	Header map[string]string
	Body   string
}
```

Plain data, no Go value from the plugin: the JSON interface serializes them as they are.

### Values from maps (generic, `internal/symbols` and `typeutil`)

Params, URL builders and responders are structs the test fills by field name. Add:

* `typeutil.AssignWant(want any, typ reflect.Type)`: `ConvertWant`, plus `*T` from a `T` (optional params are
  pointers): `With("Verbose", true)` sets a `*bool`;
* `Entry.SetField(name string, v any) error`, through `AssignWant`.

### Server operation

Generic part:

* `contracts.Stub(funcType reflect.Type, reply func(args []symbols.Entry) []reflect.Value) reflect.Value` builds a
  func of that type with `reflect.MakeFunc`, records its arguments per call;
* `contracts.Server{Handler http.Handler}` with:

```go
ex := srv.Serve(t, req)                        // one exchange: the response, and the args of the stub it reached
srv.Serves(t, req, want Response)              // the response matches want
srv.Binds(t, req, "GetPet", map[string]any{"ID": 5, "Verbose": true}) // the stub got params with these fields
srv.Refuses(t, req, 422, matchers...)          // binding or validation failed: status, and the error body
```

Each `Serve` returns its own exchange, so subtests can share one server under `t.Parallel`.

go-swagger part (`gentest.Server(t, d, restapiPath)`):

1. reads `SwaggerJSON` from `restapi`, loads it with `loads.Analyzed`;
2. calls `New<Name>API` from `restapi/operations`;
3. sets every `*Handler` field with a stub built on its `*HandlerFunc` type; the stub returns the responder the test
   set for that operation, or a 501;
4. returns `contracts.Server{Handler: api.Serve(nil)}`.

The test chooses responders built from the generated types, so `WriteResponse` is under test too:

```go
srv := gentest.Server(t, d, mod+"/restapi")
srv.Replies("GetPet", gentest.Responder(t, ops, "GetPetOK", `{"id":5,"name":"rex"}`)) // NewGetPetOK, WithPayload
srv.Serves(t, gentesting.Request{Method: "GET", Path: "/api/pets/5"},
	gentesting.Response{Status: 200, Body: `{"id":5,"name":"rex"}`})
srv.Binds(t, gentesting.Request{Method: "GET", Path: "/api/pets/5", Query: url.Values{"verbose": {"true"}}},
	"GetPet", map[string]any{"ID": 5, "Verbose": true})
srv.Refuses(t, gentesting.Request{Method: "GET", Path: "/api/pets/x"}, 400, gentest.ValidationError(...).At("id"))
```

### Client operation

Generic part: `contracts.Recorder`, an `httptest.Server` that records each request and replies a canned `Response`.

go-swagger part (`gentest.Client(t, d, clientPath, tag)`): `New(httptransport.New(recorder host, basePath, {"http"}),
strfmt.Default)` for the tag package; operations by Go name.

```go
c := gentest.Client(t, d, mod+"/client/pets")
call := c.Call("GetPet").With("ID", 5).With("Verbose", true).With("XRequestID", "abc") // NewGetPetParams, WithX
call.Sends(t, gentesting.Request{Method: "GET", Path: "/api/pets/5",
	Query: url.Values{"verbose": {"true"}}, Header: map[string]string{"X-Request-Id": "abc"}})
call.Returns(t, gentesting.Response{Status: 200, Body: `{"id":5,"name":"rex"}`}, "GetPetOK", `{"id":5,"name":"rex"}`)
call.Fails(t, gentesting.Response{Status: 404}, "GetPetNotFound")
call.Fails(t, gentesting.Response{Status: 500, Body: `{"message":"x"}`}, "GetPetDefault")
```

`Returns` checks the type name of the result and its payload as JSON; `Fails` the type name of the error.

### URL builder

go-swagger part only, on the generic `SetField`:

```go
gentest.URL(t, ops, "GetPetURL").With("ID", 5).With("Verbose", true).Builds(t, "/api/pets/5?verbose=true")
gentest.URL(t, ops, "GetPetURL").Fails(t, "id is required on GetPetURL") // a required param left out
```

### Round trip: client against server (requested by Fred, 2026-12-16)

Like `Model.RoundTrips`, one assertion runs the whole stack: the generated client writes the request, the
generated server routes, binds and validates it, the stub returns a generated responder, the responder writes the
response, and the client reads it into its typed result.

```go
rt := gentest.RoundTrip(t, d, mod) // server from mod/restapi behind httptest.NewServer, client from mod/client

rt.Call("GetPet").With("ID", 5).With("Verbose", true).With("XRequestID", "abc").
	Reply("GetPetOK", `{"id":5,"name":"rex"}`).
	RoundTrips(t)

rt.Call("AddPet").WithJSON("Body", `{"name":"rex"}`).Reply("AddPetCreated", `{"id":1,"name":"rex"}`).RoundTrips(t)
rt.Call("GetPet").With("ID", 5).Reply("GetPetNotFound", "").RoundTrips(t)                  // the client fails with *GetPetNotFound
rt.Call("GetPet").With("ID", 5).ReplyCode("GetPetDefault", 503, `{"message":"down"}`).RoundTrips(t)
rt.Call("AddPet").WithJSON("Body", `{}`).Refused(t, 422, gentest.ValidationError(...).At("body.name")) // server-side validation
```

`RoundTrips` checks:

1. **params**: every field the client set reaches the server stub with the same value. Client and server params are
   different Go types with the same field names, so the check goes field by field through `AssignWant` and
   `EqualValues`; a struct body compares as JSON. Fields the client left unset are not checked: the server may fill
   spec defaults (open question 6);
2. **result**: the client gets a result (or an error, for a non-2xx reply) whose type has the reply's name, and whose
   payload equals the reply's as JSON. Server responder and client result live in different packages with the same
   Go names, so names and JSON are compared, never types;
3. **status**: for a default response, the code the server wrote reaches the client (`Code()`).

`Refused` checks that the server rejects what the client sent, before the stub runs.

`WithJSON` decodes a document into a struct field: the explicit form, since `With` never parses a string.

The generic part is small (`Server`, `Stub`); the round trip lives in go-swagger's `gentest`, which builds both sides.

## Open questions

Items 1 to 6 settled 2026-12-16: Fred took every proposal.


1. ✅ Operations by Go name (`"GetPet"`, what reflection sees) or by operationId (`"getPet"`, needs the spec)?
   Proposed: Go name.
2. ✅ Query comparison: parsed `url.Values` (proposed), or the raw query string, which also pins the order and the
   encoding? A raw form as an option when a test cares.
3. ✅ Request headers: the wanted ones must be present, others ignored (proposed), or an exact set?
4. ✅ Where `Stub`, `Server` and `Recorder` live: `internal/contracts` (proposed), or a new `internal/exchange`
   package that `contracts` imports?
5. ✅ The first go-swagger tests to convert: `urlbuilder_test.go` (183, needs only `SetField` and `URL`), then
   `parameter_test.go` server side (255)?
6. ✅ Round trip, unset params: ignore them (proposed), or check they hold the server's defaults
   (`NewGetPetParams()` on the server side applies spec defaults)?
7. 🔍 Later: a round trip over every response the spec declares, with payloads derived from the schema
   (Appendix B item 8 of gentesting.md).

## Actions

1. ✅ Fred settles the open questions
2. ✅ `typeutil.AssignWant`, `Entry.SetField`, `SetFieldJSON`, `Elem` (codegen 9aab1b1)
3. ✅ `Request`, `Response`, matching rules, `Recorder`, `Stub`, `Server` (codegen d756129). Deviations:
   - `Server.Session(fn)` returns the stub calls made while `fn` runs; the round trip needs it to attribute calls
     to a client call that does not go through `Serve`.
   - `FieldDiffs(entry, want)` is exported: `Binds` uses it, and the client side will compare params and results
     with it.
   - `Refuses` passes a `*RefusedError{Status, Body}` to the error matchers.
   - coverage of the module 91.1% (`-coverpkg=./...`).
4. 🚧 go-swagger `gentest`
   - ✅ `URL(t, pkg, "GetPetURL").With(...).WithBasePath(...).Builds(t, url)` / `.Fails(t, substr)` (go-swagger
     ab126e712)
   - ✅ testify/v2 in the checks (Fred, 2026-12-16): `Request.Assert`, `Response.Assert`, `AssertFields` replace
     `Match` and `FieldDiffs`; failures carry "METHOD /path?query: " and point at the test line (codegen 2bbc6ff)
   - ✅ `NewServer(t, drv, modulePath)`, `Replies(t, "GetPet", Reply("GetPetOK").WithPayload(json))`,
     `Reply("GetPetDefault", 500)`, `.With(field, v)` for headers; no reply answers 501 (go-swagger a7aa8174c,
     `TestServerContract` on todolist.allparams.yml). Default package names only (restapi, restapi/operations).
   - 📝 `Client`, then `RoundTrip`
5. 🚧 conversions
   - ✅ `urlbuilder_test.go`: `TestURLBuilderContract` replaces 4 tests, 179 source assertions, 292 lines, with 94
     lines of test and 166 of `gentest/urlbuilder.go`. `TestURLBuilder_Issue2167` (x-go-name) stays: it checks
     field names, a job for `Type.HasField` later.
   - 📝 server side of `parameter_test.go`, then a round-trip suite

## Where we stopped (2026-12-16, evening)

- Rebased 2026-12-26: codegen on master `4601395` (v0.0.13), plus `587f6a6` tidying gentesting's go.mod; go-swagger
  on master `b73dde614`. go-swagger fixes folded in: `DiscardOutput` calls dropped (master removed the log output),
  `analyzedSpec` reads `SwaggerJSON` as `[]byte` (master embeds swagger.json). Not pushed yet.
  `ab126e712` (URL builders) still fails to build on its own: it calls `Request.Match`, gone since `2bbc6ff`.
- Done: actions 2 and 3, `gentest.URL`, `gentest.Server` and `Reply`, checks on testify/v2. Not pushed:
  codegen 9aab1b1..2bbc6ff, go-swagger ab126e712..a7aa8174c.
- Next: `gentest.Client` against a `Recorder` (Call/With/Sends/Returns/Fails), then `RoundTrip`.
- Fred's concerns to weigh before scaling the conversions:
  - Performance: each contract test generates, prepares and builds a plugin. `TestURLBuilderContract` (2 specs)
    takes ~4 s, `TestServerContract` ~2 s. Measure the per-spec cost and share one build between the tests of a
    spec before converting `parameter_test.go` (~30 specs).
  - Black-box limits: some checks need the source (x-go-name field names, doc comments, unexported helpers).
    List them as conversions proceed, and keep the source checks (`ShouldGoDoc`, `Type.HasField`) or a few
    regexps for them.
