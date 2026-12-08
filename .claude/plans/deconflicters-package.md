> [!NOTE]
> Last revision: 2026-12-08 (status review: still for review, nothing implemented). Stream 6 of
> [codegen-roadmap.md](codegen-roadmap.md).

# A deconflicters package for codegen

## Summary

A generator that keeps its identifiers close to the spec has to answer one question over and over: the name I want is
taken, what do I call this instead. go-swagger answers it nine different ways in five files, and the answers do not talk
to each other.

Propose a `deconflicters` package in go-openapi/codegen: a scope that knows which names are taken, a small set of
strategies tried in order, and a result that says which strategy fired and what the name wanted to be. It generalises
what `mangling` already does against a fixed set of reserved words to a scope that fills up as generation proceeds.

## Context

The survey of what go-swagger does today, with file and line for each mechanism, what works and what does not:
[deconflicters-survey.md](deconflicters-survey.md).

The short version: nine mechanisms, one of which (`ensureDedupedImports`) refuses rather than renames, one of which
(`x-go-name`) lets the author decide, two of which do not actually deconflict, and a numeric fallback that produces
`operTimeout111` on the third collision.

Since the survey (go-swagger 939470958, 2026-08-23): go-swagger moved its package-name helpers into
`generator/internal/pkgnames` (`deconflict.go`, `imports.go`, `principal.go`) in 418e80c69, 2026-12-06. That gathers
the package-level mechanisms of the survey in one place; the survey's file and line references for them are stale.
Re-read that package before drafting the API.

## Settled ground

Three things the survey settles before any design starts.

**Stability beats elegance.** The failure that hurts is not an ugly name, it is a name that moves. If the answer depends
on arrival order, or on the whole set of names seen so far, then adding one property to a spec renames unrelated fields
and the generated diff is enormous. go-swagger already knows this - `operation.go:835` rewrites an assigned name to keep
parameters consistent across locations - and any new strategy that loses the property is a regression however pretty its
output.

**The author has the last word.** `x-go-name` overrides everything and degrades to mangling when invalid. Whatever the
package offers, an explicit name in the spec wins.

**Some conflicts deserve an error.** `ensureDedupedImports` refuses rather than inventing an alias, and it is right to:
one package under two aliases is a bug in the generator, not a naming problem. The package needs a way to say "this one
is not deconflictable" rather than always producing a name.

## Trajectory

1. 🔍 Domain modelling, before any code
   1. 🔍 What a scope is: one Go file, a struct's fields, a function's parameters, a package's exported names
   2. 🔍 Whether a scope is a value that forks (a struct inside a file inside a package) or a flat set
   3. 🔍 What a request carries: the wanted name, the original spec term, and the context it sits in

2. 📝 The strategy ladder
   1. 📝 Qualify with the context the spec already gives - the `Container + Name` of `makeRefName`, generalised
   2. 📝 Recover a word the mangler dropped from the original term
   3. 📝 Qualifier ladder, generated rather than hand-written: the three preference lists in go-swagger are all
      "bare, then qualified by request / http / swagger / operation, then abbreviated"
   4. 📝 Role or type hint: `CreatedAt` -> `CreatedAtTime`
   5. ♥️ Synonyms, from a curated table (see Appendix A)
   6. 📝 Numeric suffix, counting properly: `name2`, `name3`, not `name1`, `name11`

3. 📝 The API
   1. 📝 `Scope` holding the taken names, case-insensitively, and forking for a nested scope
   2. 📝 `Deconflicter` composing strategies in order, with the ladder above as the default
   3. 📝 A result carrying the name, the strategy that produced it, and the term it started from
   4. 📝 A way to refuse, for the `ensureDedupedImports` shape

4. 📝 Composition with `mangling`
   1. 📝 Reserved words stay in the mangler; the deconflicter asks it whether a candidate is legal
   2. 📝 Decide whether `deconflicters` imports `mangling` or takes a small interface

5. 🏁 Proving it
   1. 🏁 Replay go-swagger's cases: the three preference lists, the package blocklist, the anonymous-model qualifier
   2. 🏁 A property test for stability: adding a name to a spec must not move the names already assigned
   3. ⚡ Nothing here is hot; no benchmark planned

## Actions

1. 🔥 Decide the scope model (Trajectory 1) before anything else - the API falls out of it.
2. ⚠️ Settle whether the package produces provenance (Appendix B). It changes the result type, so it is cheaper to
   decide now than to add later.
3. 📝 Draft the API against three real cases taken from the survey, on paper, before writing a package.
4. ♥️ Treat synonyms as one strategy among six, not as the headline. See Appendix A.

## Achievements

_(empty)_

---

## Appendix A - synonyms, and what they cost

Worth having, and worth ranking below the strategies that use information the spec already carries.

A synonym severs the link back to the spec. A reader greps a spec for `label` and finds nothing, because the spec said
`name` and the generator chose `Label`. `Name2` is uglier and greppable. So a synonym should fire after every strategy
that keeps the original word - qualification, recovery of a dropped word, a type hint - and before the numeric suffix
only if the result carries provenance.

On the table itself: a hand-curated list of programming-domain pairs, a couple of hundred entries, beats anything
WordNet-scale. It is reviewable, deterministic, adds no dependency, and it will not offer `Order` -> `Command`. English
only, which is a real limit, since a spec is not always in English.

## Appendix B - provenance

Every strategy above answers "what shall I call it". None of them answers "why is it called that", and the survey shows
what that costs: a generated `operTimeout1` says nothing about wanting to be `timeout`.

If the result carries the original term and the strategy that fired, a generator can put it in a doc comment, emit an
`x-go-name` suggesting the author settle it, or warn when a spec produces many renames. That is worth more than any
individual strategy, and it has to be in the result type from the start.

## Appendix C - what this does not solve

Deconfliction picks a name once a conflict exists. It does not decide which of two claimants keeps the wanted name, and
that decision is where stability lives. A rule is needed - spec order, lexicographic, or "the one that mangled to the
name without help" - and it belongs in the scope, not in a strategy.
