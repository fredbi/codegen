> [!NOTE]
> Last revision: 2026-08-22

# codegen: the launchpad to v2

## Summary

`codegen` holds the blocks a template-driven generator is scaffolded from. They are Go-targeted
today and the shape is not: a target is an implementation choice, and another language, a document
or another spec could take the same path.

They exist to power go-openapi v2 — not one CLI but several specialized modules, each with a small
one, with go-swagger staying as the catch-all that re-unites them.

**No v2 ships until its parts have.** Each block goes into go-swagger v1 first, replacing machinery
that already exists there, and is judged by one question: *does the go-swagger codebase look in
better shape after handing that job over?* A block that cannot improve it there has not earned its
place. What survives is proved by real use and already deployed to real users, so v2 becomes an
assembly of parts that work rather than a rewrite hoping to.

That is the launchpad: novel ideas are slipped into a released tool, and the ones that stick become
v2.

## Context

go-swagger is not a placeholder for the rehearsal, it is the right stage for it. It already holds
most of the use cases a generator meets, in incomplete or buggy form and at considerable
complexity — so a block that simplifies it there has been tested against reality rather than
against a fixture. It is also released and used, which turns the rehearsal into deployment.

The limit is real: handing work over stops being an improvement where it breaks more than it
simplifies. Where that point sits is a decision to write down, not to discover by reaching it.

One stream cannot be proved this way, and is marked as such.

## Trajectory

1. ✅ **Rendering** — a generator writes files, and the writing was everybody's own business
   > Objective: one way to turn a template into a formatted file on disk, with no toolchain in the
   > loop and no dependence on the machine that runs it.
   >
   > Built: `templates-repo`, `funcmaps`, `mangling`, `formatting`, `genapp`.
   > Proving ground: go-swagger's `generator/internal/language` and its render loop.
   > State: the blocks are done and the WIP branch is under way.

2. ⏳ **Integration** — how far the handover goes, and how it lands
   > Objective: replace go-swagger's internal machinery package by package, and decide where to
   > stop before the branch decides for us.
   >
   > Proving ground: itself. This stream is the criterion applied.
   > State: on a WIP branch, with bridge funcmaps and a bridge mangler for the templates that
   > expect the old names.

3. 🏁 **Testing generated code** — assert behaviour, not spelling
   > Objective: test what generated code *does* — it exports these types, this constructor returns
   > that, this marshaling round-trips — rather than whether its source matches a regular
   > expression.
   >
   > Proving ground: go-swagger's generator tests. 34,870 lines, of which 15,614 sit in files
   > carrying 1,446 `assertInCode` and friends. `schemavalidation_test.go` runs one such call per
   > 3.5 lines; `urlbuilder_test.go` one per 2. Those tests break on whitespace and pass on code
   > that is wrong in ways the pattern does not cover.
   >
   > State: a POC builds the generated package as a Go plugin and reaches its symbols through
   > reflection. The assertion library and the harness are not written, and the plugin route rules
   > out Windows.

4. 📝 **Extensibility** — what a user may plug in, portably
   > Objective: let a user supply more than funcmaps — a formats registry, the producers and
   > consumers registry — without binding the plugin to one toolchain or ruling out a platform.
   >
   > Proving ground: go-swagger already has plugins, limited to funcmaps and to native Go. Widening
   > that is the proof.
   >
   > State: not started. Native plugins are what exists; an out-of-process protocol is the
   > alternative, and the registries are consulted often enough that the cost is not obviously
   > affordable.

5. 📝 **Configuration** — a hundred knobs that stay findable ⚠️ *not provable in go-swagger*
   > Objective: sectioned settings, with enums that read like enums from Go and from a template,
   > single-valued where a choice is exclusive and union-valued where several may be ticked.
   >
   > Why it stands apart: go-swagger's knobs are what we are moving away from, so handing them over
   > improves nothing there. The gain is for the generators written after it, and for their
   > templates. It is judged on new code, which means its design has to stand on its own reasoning.
   >
   > State: a prototype exists and does not satisfy.

6. 🔍 **Layout and naming** — the block we may be missing
   > Objective: decide whether choosing packages and deconflicting names within them belongs in
   > codegen, or stays each generator's own.
   >
   > `mangling` makes a name safe; nothing makes it unique in a namespace. Every generator writing
   > more than one package has to decide which packages exist and keep their names apart.
   >
   > Proving ground: both go-swagger and the model generators have the problem, so both have an
   > opinion. State: an open question, deliberately.

7. 😇 **The repository itself**
   > Objective: presentable and releasable — a README that says something under Dependencies and
   > Roadmap, a README per package, and module tagging settled before a first release makes it
   > hard to change.

## Actions

Streams 1 and 2 are the plate. The rest waits on what the handover finds.

1. ⏳ Carry the integration far enough to answer the criterion, and write down where it stops
2. 📝 Retire `--with-custom-formatter`, whose fast path measured three times slower than its
   replacement at every file size
3. 🔍 Read the import-block churn in the fixtures deliberately, since the grouping policy differs
   from goimports twice over
4. 🔍 Note what the handover cannot use, since that is the specification for streams 3 to 6

## Achievements

Stream 1, recorded in [go-formatter.md](go-formatter.md): the formatter rewritten toolchain-free
(`54b3796`), genapp ported onto it (`e0dc25d`), prose (`7aa49b3`).

## Appendix: what could go wrong

* ⚠️ **The rehearsal can be failed.** A block that does not improve go-swagger is a block that was
  designed for an imagined caller. Finding that out is the point, and the answer may be to change
  the block rather than to argue with the verdict.

* ⚠️ **Deployment cuts both ways.** Slipping a block into a released tool proves it against real
  use, and also puts it in front of users before it is settled. What goes in has to be good enough
  to keep, since taking it back out costs more than never adding it.

* 🔍 **Stream 5 has no proving ground**, so it needs a design round on paper and reviewers who will
  argue with it. Nothing gates it, which is a reason to start it when there is appetite rather than
  when the queue reaches it.

* ❌ **Stream 3 is the largest piece of work by some distance.** An assertion library is a lot of
  surface, and a harness that defers tests across a single build is a scheduler.

* ⛔ **The data model stays out.** `GenSchema`, `GenOperation` and the analysis around them are
  spec-shaped and belong to the generators. This repository holds blocks; it does not know what an
  OpenAPI document is.
