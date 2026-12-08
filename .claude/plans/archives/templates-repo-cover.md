> [!NOTE]
> Last revision: 2026-08-16 (r3 - built)
> Archived: 2026-12-08 — internal/cover built; prototype defects 8-11 fixed (Profile.Flush(w), CR-aware line table).

# Template coverage: the `cover` package

Plan for the coverage work. Sibling of [templates-repo-document.md](../templates-repo-document.md), under
[templates-repo-v2.md](../templates-repo-v2.md).

## Summary

Bring the instrumentation of the prototype into `go-openapi/codegen`, as `templates-repo/internal/cover`, rebuilt
around a **line-level model**: one counter per source line, every instrumented line registered whether it runs or not,
and a profile that `go tool cover -html` renders with its colours.

The technique of the prototype is kept as it stands. What is rewritten is what it emits.

## Context

Templates are becoming a development target like any other: documented, covered, and later traced. Coverage is the leg
that says which template code the test suite never reaches, which for a generator is the difference between "the tests
pass" and "the tests exercise the generator".

The prototype is at `/home/fred/src/github.com/fredbi/core/codegen/templates-repo`, in `cover.go` and
`instrumenter.go`. Run against a template holding trim markers, a define, a range and an if/else, it does the hard
part right and gets the profile wrong. The appendix holds what was found, with the evidence.

## Trajectory

1. ✅ The package
   1. ✅ `internal/cover` with the instrumenter, carried over: inject a callback node before each node of the tree
   2. ✅ a counter per (asset, line), held in `atomic.Int64`, so a template executed by several goroutines under
      `-race` costs no lock
   3. ✅ every instrumented line registered when the template is instrumented, at zero
   4. ✅ a callback per asset, under a name picked at random, as the prototype does: nothing downstream depends on
      the name, and a random one cannot collide with a func map the caller supplies
   5. ✅ a node position snapped forward past the white space it opens with, so what a line renders is counted on
      that line
2. ✅ The profile
   1. ✅ `mode: count`
   2. ✅ one block per line, spanning the whole line: `<path>:<line>.1,<line>.<length+1> 1 <count>`
   3. ✅ every registered line emitted, so what never ran shows as zero
   4. ✅ the path prefix the caller supplies with the option, so `go tool cover` resolves the file
   5. ✅ `Flush(w io.Writer)`, the caller owning the file, and callable more than once
3. ✅ Wiring into the repository
   > Unlike the documentation, this one cannot be deferred: the templates that execute have to be the instrumented
   > ones, so it is decided when the repository is built.
   1. ✅ `New(..., WithCoverage(prefix))`, and `Clone(r, WithCoverage(prefix))` for an instrumented twin of a plain
      repository. The prefix is not a setting of its own: `go tool cover` cannot read a profile without it, so asking
      for coverage is asking for both
   2. ✅ `Repository.Coverage()`, nil unless asked for
   3. ✅ counters explicitly outside the immutability claim: the templates are frozen, the counts are not
4. ✅ 🏁 Testing
   1. ✅ the property that matters: instrumented output equals plain output, over trim markers, defines, branches,
      nested ranges, and a template calling another
   2. ✅ a line that never runs is in the profile, at zero
   3. ✅ concurrent execution under `-race`
   4. ⛔ a round trip through `go tool cover -html` in the suite: it needs a module of its own on disk for go list
      to resolve. Run by hand instead, and the output recorded below
5. ✅ 📚 Documentation: what the profile means, how to render it, and what line granularity cannot tell
6. ♥️ Later, the third leg: debug instrumentation, the same injection carrying a trace rather than a counter

## Actions

### ✅ Settled

1. **The callback name stays random**, one per asset. Nothing downstream reads it, and a name drawn at random cannot
   collide with the func map a caller supplies.
2. **The path prefix rides on the coverage option**, since a profile is unreadable by `go tool cover` without it:
   `WithCoverage("github.com/go-swagger/go-swagger/generator/templates")`.
3. ✅ **Declarations grey out on their own**, which is the thing to get right rather than to work around. See below.

### ✅ Round trip, run by hand

A repository built over a template holding a define, a branch never taken and a range, rendered once, flushed, then
put through `go tool cover -html`:

```html
{{- define "row" -}}
<span class="cov10" title="2">row: {{ .Name }}</span>
{{- end -}}
<span class="cov1" title="1">{{ if .Show }}</span>
<span class="cov1" title="1">shown</span>
<span class="cov1" title="1">{{- range .Items }}</span>
<span class="cov10" title="2">{{ template "row" . }}</span>
{{- end }}
{{- else }}
<span class="cov0" title="0">hidden</span>
{{- end }}
```

The branch never taken is red, what ran is green with its count, and the define, the end and the else grey out.

### 📝 Left

* the third leg, debug instrumentation, whenever it earns its turn

## Appendix - what the prototype does, with the evidence

Every point below was reproduced by running it, not by reading it.

### ✅ What it gets right, which is the hard part

**Instrumentation does not change what a template renders.** Over trim markers, a define, a range and an if/else:

```
plain        = "\nshown\nrow: a\nrow: b\n"
instrumented = "\nshown\nrow: a\nrow: b\n"
```

That holds because trimming happens while parsing, so a node inserted afterwards is invisible to it. Everything else
rests on this, and it is right.

The injection itself, the line table binary-searched by token offset, and the mutex on the counters are all sound.

### ❌ What it gets wrong

1. 🔥 **Only what ran is in the profile.** The `{{else}}` branch of the probe never executed and is simply absent, so
   any tool reading the profile reports full coverage. A coverage profile has to hold what did not run.
2. 🔥 **Zero width blocks make malformed html.** `page.gotmpl:1.0,1.0` yields a closing tag with nothing opening it:

   ```html
   {{- define "row" -}</span>}
   </span>row: {{ .Name }}
   ```

3. 🔥 **...and the columns are recoverable after all.** Not the columns of the token, which the parser does not expose,
   but those of the **line**, which the line table already knows. Emitting `line.1,line.<length+1>` renders correctly,
   counts and all:

   ```html
   <span class="cov6" title="2">row: {{ .Name }}</span>
   <span class="cov0" title="0">hidden</span>
   <span class="cov10" title="3">{{- range .Items }}</span>
   ```

   This is what turns "a profile the tool tolerates" into "a profile the tool renders".

4. 🔥 **The header says `mode: set` while the records hold counts** of 2 and 3.
5. ⚠️ **`go tool cover -func` can never work.** It reads the file as go source:
   `page.gotmpl:1:1: expected 'package', found '{'`. Only `-html` is worth aiming at.
6. ⚠️ **A log line per node, at parse and again at every execution.** Beyond the noise, it takes the lock of the global
   logger on every node of every render, which under `-race` changes what is being measured.
7. ⛔ A random callback name per asset puts one entry per file in the func map and makes the instrumented templates
   differ between runs. Kept as it is: nothing downstream reads the name, and drawing it at random is what keeps it
   from colliding with the func map a caller supplies.
8. 📝 `FlushCoverProfile` frees its records, so it works once, and opens the file itself rather than taking a writer.
9. 📝 Dead branch: `case *parse.BranchNode` never matches, the concrete types being `IfNode`, `RangeNode` and
   `WithNode`.
10. 📝 The line table adds one byte per line break, so a source with CRLF endings drifts by a byte a line.
11. 📝 `isNil` reaches for reflection and panics on a kind that cannot be nil. Safe today, since every node is a
    pointer.
12. 🎨 A block starting at line 1, column 1 renders wrong in `go tool cover -html` even with a correct range. A quirk
    of the tool, to work around rather than fix.

### Declarations, and why they need no special case

`go tool cover` renders a line holding no block as plain text, neither green nor red, which is how a go declaration
greys out. The same falls out here for free, because `{{define}}`, `{{end}}` and `{{else}}` leave **no node at all** in
the parse tree: nothing instruments them, so nothing is emitted for their lines, so they render neutral.

What that depends on is not attributing some other node's counter to those lines, and there the positions need care. A
text node holds the line break that precedes it, so it is placed on the line of whatever came before:

```
line 4 = "{{ if .Show }}"        IfNode    pos=56  -> line 4
line 5 = "shown"                 TextNode  pos=64  -> line 4   <- the node opens with the line break
line 6 = "{{- end }}"            TextNode  pos=81  -> line 6   <- the text after "end", which is a line break
```

Left alone, "shown" is never counted on its own line, line 4 is counted twice, and the `{{- end }}` line picks up a
counter it has no business having. Snapping a position forward past the white space the node opens with puts each on
the line it renders, and a node holding nothing but white space is not instrumented at all, since it renders nothing.

Worth noting the define statement itself is not the problem: the body of `{{- define "row" -}}` on line 1 already
starts at line 2, trim marker and all.

### What line granularity cannot tell

Two branches on one line are one counter: `{{if .A}}x{{else}}y{{end}}` reports the line covered when either ran. Go
itself needs columns to tell them apart, which is exactly what the template parser does not give. Worth stating in the
documentation rather than working around.
