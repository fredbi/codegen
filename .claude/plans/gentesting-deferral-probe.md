> [!NOTE]
> Companion to [gentesting.md](gentesting.md), Appendix C. Run 2026-12-09 on go1.27.4 with `-race`.

# Probe: deferring assertions through the test runner

Checks that code at the end of a parent test's body runs after every parallel subtest reached `t.Parallel()`, and before
any of them continues. To re-run: put the file below in an empty directory with a `go.mod` (`module example.com/deferprobe`)
and run `GOWORK=off go test -race -count=1 -v .`.

Expected: `TestZZReport` logs `generate 0..3`, then `build once`, then the four `assert` lines in any order, and
`TestDeferred/case2` fails on its own.

```go
package deferprobe

import (
	"fmt"
	"sync"
	"testing"
)

var (
	mu  sync.Mutex
	log []string
)

func record(s string) { mu.Lock(); log = append(log, s); mu.Unlock() }

func TestDeferred(t *testing.T) {
	built := false
	for i := range 4 {
		t.Run(fmt.Sprint("case", i), func(t *testing.T) {
			record(fmt.Sprint("generate ", i))
			t.Parallel()
			if !built {
				t.Fatal("asserting before the build")
			}
			record(fmt.Sprint("assert ", i))
			if i == 2 {
				t.Error("a deferred failure lands on its own subtest")
			}
		})
	}
	record("build once")
	built = true
}

func TestZZReport(t *testing.T) {
	for _, l := range log {
		t.Log(l)
	}
}
```
