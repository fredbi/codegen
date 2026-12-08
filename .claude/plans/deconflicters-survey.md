> [!NOTE]
> Companion to [deconflicters-package.md](deconflicters-package.md). Read from go-swagger at 939470958, 2026-08-23.

# What go-swagger does about name conflicts today

Nine mechanisms, spread over five files, none of them talking to each other. This is the material the new package should
generalise, and the list of things it must not lose.

## The mechanisms

| # | mechanism | where | what it does |
|---|---|---|---|
| 1 | preference list, then numeric | `operation_helpers.go:163` `rename` | walks a list of hand-written alternatives, then appends "1" |
| 2 | fixed blocklist, then renamer | `operation_helpers.go:226` `deconflictPkg` | ~25 hardcoded package names, each routed to a renamer |
| 3 | suffix, then numeric loop | `operation_helpers.go:242` `renameOperationPackage` | lowercases, appends "ops", then "1" until free |
| 4 | constant rename | `operation_helpers.go:253` `renamePrincipalPackage` and neighbours | returns a fixed name, ignoring the input |
| 5 | marker suffix | `types.go:304` `toAlias` | appends "ext" to an external type's package alias |
| 6 | qualify with the container | `model.go:1618` `makeRefName` | `Container + ToGoName(Name)` for an anonymous model |
| 7 | author override | `types.go:40` `x-go-name`, `sanitize.go`, `name.go` | the spec names the identifier; an invalid one falls back to mangling |
| 8 | one name per spec name | `operation.go:835` | parameters sharing a name across `in` locations take the same Go name |
| 9 | import consistency check | `shared.go:668` `ensureDedupedImports` | rejects one package under two aliases, or one alias over two packages |

Reserved words are handled before any of this, in the mangler: `repairReserved`, `repairPackageShort`,
`repairFileSuffix` in `go-openapi/codegen/mangling`.

## The three preference lists

```go
timeoutVarNamePreferences   = timeout, requestTimeout, httpRequestTimeout, swaggerTimeout, operationTimeout, opTimeout, operTimeout
contextVarNamePreferences   = context, requestContext, httpRequestContext, swaggerContext, operationContext, opContext, operContext
multipartFormNamePreferences = MultipartForm, RequestMultipartForm, HTTPMultipartForm, SwaggerMultipartForm, OperationMultipartForm, OpMultipartForm
```

They read the same way each time: the bare word, then the word qualified by what it belongs to (request, http request,
swagger, operation), then abbreviations of the same qualifiers. That shape is worth keeping - it is a qualifier ladder
written out by hand, and a generator could build it.

## What already works, and must survive

- **Stability is a stated goal.** `operation.go:835` carries the comment "In order to avoid unstable generation, adopt
  same naming convention for all parameters with same name across locations", and rewrites an already-assigned name to
  keep it. Whoever wrote that had been bitten.
- **Comparison is case-insensitive.** `rename` lowercases both sides, so `Name` does not slip past `name`. Go would
  accept both, but a JSON round-trip and a reader would not.
- **The author has the last word.** `x-go-name` overrides everything, and an invalid value degrades to normal mangling
  rather than failing the build.
- **Some conflicts are errors, not renames.** `ensureDedupedImports` refuses rather than inventing an alias.

## What does not work, measured

- **The numeric fallback grows by repetition, not by counting.** Once every preference is taken, `rename` appends "1" to
  the previous answer each round: `operTimeout1`, `operTimeout11`, `operTimeout111`, `operTimeout1111`. Run at
  939470958 to confirm.
- **Two renamers do not deconflict at all.** `renamePrincipalPackage` returns "auth" whatever it is given, and
  `renameServerPackage` returns `"swagger" + pkg + "srv"`, neither checking whether the result is free. The comment says
  so: "favors readability over perfect deconfliction". A caller with a package already named `auth` gets a collision.
- **The blocklist is a literal switch.** Twenty-five names in three groups - generated variables, go-openapi imports,
  stdlib - kept by hand in `deconflictPkg`. Adding an import to a template means remembering to add it here.
- **Every site carries its own scope.** `map[string]any` here, `[]string` there, each built where it is used. Nothing
  can ask "what names are taken in this file".
- **Nothing records that a rename happened.** A generated `operTimeout1` does not say what it wanted to be called or
  why it could not, so a reader greps the spec and finds nothing.
