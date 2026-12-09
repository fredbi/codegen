// SPDX-FileCopyrightText: Copyright 2015-2025 go-swagger maintainers
// SPDX-License-Identifier: Apache-2.0

package gentesting_test

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/go-openapi/codegen/gentesting"
	"github.com/go-openapi/testify/v2/assert"
	"github.com/go-openapi/testify/v2/require"
)

// offline keeps go mod tidy from reaching the network: every module the tests need is in the module cache.
var offline = gentesting.WithEnv("GOPROXY=off", "GOSUMDB=off", "GOFLAGS=")

const greeter = `package greet

import "fmt"

// Hello returns a greeting.
func Hello(name string) string { return fmt.Sprintf("hello %s", name) }
`

func TestTarget(t *testing.T) {
	tg := gentesting.NewTarget(t)
	assert.Equal(t, "gentesting.test/testtarget", tg.ModulePath())
	assert.True(t, strings.HasPrefix(tg.Dir(), t.ArtifactDir()), "the target lives under t.ArtifactDir")

	writeFile(t, tg.Dir(), "greet/greet.go", greeter)
	tg.Prepare(t, offline)

	mod, err := os.ReadFile(filepath.Join(tg.Dir(), "go.mod"))
	require.NoError(t, err)
	assert.Contains(t, string(mod), "module gentesting.test/testtarget\n", "Prepare writes a go.mod when there is none")

	t.Parallel()

	assert.True(t, tg.ShouldVet(t))

	d := tg.Build(t)
	pkg, ok := d.Package(tg.ModulePath() + "/greet")
	require.True(t, ok)
	hello, ok := pkg.Func("Hello")
	require.True(t, ok)
	out, err := hello.Call("you")
	require.NoError(t, err)
	assert.Equal(t, "hello you", out[0].Value().String())
}

func TestTargetKeepsGoMod(t *testing.T) {
	tg := gentesting.NewTarget(t)
	writeFile(t, tg.Dir(), "go.mod", "module example.com/generated\n\ngo 1.26.0\n")
	writeFile(t, tg.Dir(), "greet/greet.go", greeter)
	tg.Prepare(t, offline)

	mod, err := os.ReadFile(filepath.Join(tg.Dir(), "go.mod"))
	require.NoError(t, err)
	assert.Contains(t, string(mod), "module example.com/generated\n")
}

func TestTargetModulePaths(t *testing.T) {
	first := gentesting.NewTarget(t)
	second := gentesting.NewTarget(t)
	assert.Equal(t, "gentesting.test/testtargetmodulepaths", first.ModulePath())
	assert.Equal(t, "gentesting.test/testtargetmodulepaths-2", second.ModulePath())
	assert.NotEqual(t, first.Dir(), second.Dir())

	t.Run("Sub Test/with#odd..chars", func(t *testing.T) {
		assert.Equal(t, "gentesting.test/testtargetmodulepaths/sub_test/with-odd..chars", gentesting.NewTarget(t).ModulePath())
	})
}

func TestShouldVet(t *testing.T) {
	tg := gentesting.NewTarget(t)
	writeFile(t, tg.Dir(), "greet/greet.go", greeter)
	writeFile(t, tg.Dir(), "printf/printf.go", "package printf\n\nimport \"fmt\"\n\n// F prints.\nfunc F() { fmt.Printf(\"%d\\n\", \"s\") }\n")
	writeFile(t, tg.Dir(), "broken/broken.go", "package broken\n\n// G fails to compile.\nfunc G() int { return undefinedThing }\n")
	tg.Prepare(t, offline)

	t.Parallel()

	t.Run("findings and type errors", func(t *testing.T) {
		rec := &recorder{T: t}
		assert.False(t, tg.ShouldVet(rec))

		msg := rec.text()
		assert.Contains(t, msg, "go vet failed in "+tg.Dir())
		assert.Contains(t, msg, "\nbroken/broken.go:4:23: undefined: undefinedThing\nprintf/printf.go:6:24: fmt.Printf format %d",
			"findings are sorted, relative to the target, with the vet: prefix of type errors dropped")
		assert.NotContains(t, msg, "# gentesting.test", "package headers are dropped")
	})

	t.Run("patterns", func(t *testing.T) {
		assert.True(t, tg.ShouldVet(t, gentesting.WithPatterns("./greet")))
	})

	t.Run("vet flags", func(t *testing.T) {
		assert.True(t, tg.ShouldVet(t, gentesting.WithPatterns("./printf"), gentesting.WithVetFlags("-printf=false")))
	})
}

func TestPrepareFails(t *testing.T) {
	tg := gentesting.NewTarget(t)
	writeFile(t, tg.Dir(), "need/need.go", "package need\n\nimport _ \"example.com/nowhere/to/be/found\"\n")

	rec := &recorder{T: t}
	tg.Prepare(rec, offline)
	assert.Contains(t, rec.text(), "gentesting: go mod tidy:")
	assert.Contains(t, rec.text(), "example.com/nowhere/to/be/found")
}
