// SPDX-FileCopyrightText: Copyright 2015-2025 go-swagger maintainers
// SPDX-License-Identifier: Apache-2.0

package gentesting

import (
	"cmp"
	_ "embed"
	"encoding/json"
	"fmt"
	"go/token"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"sync"
	"testing"

	yaml "go.yaml.in/yaml/v3"
)

const lintBinary = "golangci-lint"

// defaultLintConfig is the configuration [Target.ShouldLint] uses without [WithLintConfig].
//
//go:embed golangci.yml
var defaultLintConfig []byte

// WithLintConfig sets the golangci-lint configuration [Target.ShouldLint] uses, a YAML or JSON file.
//
// ShouldLint does not use the file as it is: see [Target.ShouldLint] for the settings it forces.
func WithLintConfig(path string) Option {
	return func(o *options) {
		o.lintConfig = path
	}
}

// WithLintBinary sets the golangci-lint binary [Target.ShouldLint] runs. The default is golangci-lint on PATH.
func WithLintBinary(path string) Option {
	return func(o *options) {
		o.lintBinary = path
	}
}

// WithLintRequired makes [Target.ShouldLint] fail when it cannot find golangci-lint.
// Without it, a missing binary fails only when the CI environment variable is set.
func WithLintRequired() Option {
	return func(o *options) {
		o.lintRequired = true
	}
}

// ShouldLint runs golangci-lint on the target, and fails t when it reports an issue or does not run.
//
// It uses a configuration with the standard linters, or the file set by [WithLintConfig].
// Either way it writes a copy that forces settings for generated code:
//
//   - linters.exclusions.generated is "disable": golangci-lint skips files marked "Code generated ... DO NOT EDIT."
//     by default, and would check nothing;
//   - an exclusion rule drops gomoddirectives issues on go.mod, where [Target.Prepare] writes replace directives;
//   - run.relative-path-mode is "wd" unless set, so paths in the configuration are relative to [Target.Dir].
//
// It runs with --allow-parallel-runners, since every test lints its own target at the same time.
//
// When golangci-lint is not found, ShouldLint logs it and returns false without failing t,
// unless [WithLintRequired] is set or the CI environment variable is set.
// [WithPatterns] selects the packages, and [WithEnv] and [WithWorkspace] apply to the command.
// ShouldLint returns true when golangci-lint ran and reported nothing.
func (tg *Target) ShouldLint(t testing.TB, opts ...Option) bool {
	t.Helper()

	o := applyOptions(opts)

	binary, err := exec.LookPath(cmp.Or(o.lintBinary, lintBinary))
	if err != nil {
		if o.lintRequired || os.Getenv("CI") != "" {
			t.Errorf("gentesting: lint: %v", err)
		} else {
			t.Logf("gentesting: lint not run: %v", err)
		}

		return false
	}

	config, err := lintConfig(o.lintConfig, t.TempDir())
	if err != nil {
		t.Errorf("gentesting: lint: %v", err)

		return false
	}

	args := append([]string{
		"run", "--config", config,
		"--allow-parallel-runners",
		"--max-issues-per-linter", "0", "--max-same-issues", "0",
		"--show-stats=false",
		"--output.json.path", "stdout",
	}, o.patterns...)

	cmd := exec.CommandContext(t.Context(), binary, args...)
	cmd.Dir = tg.dir
	cmd.Env = o.environ()

	var stderr strings.Builder
	cmd.Stderr = &stderr

	stdout, runErr := cmd.Output()

	var report lintReport
	if err := json.Unmarshal(stdout, &report); err != nil {
		if runErr != nil {
			err = runErr
		}

		t.Errorf("gentesting: golangci-lint %s did not run in %s: %v\n%s",
			lintVersion(binary), tg.dir, err, truncate([]byte(stderr.String())))

		return false
	}

	if len(report.Issues) == 0 && runErr == nil {
		return true
	}

	found := make([]finding, 0, len(report.Issues))
	for _, issue := range report.Issues {
		found = append(found, tg.finding(issue.position(tg.dir), issue.Text+" ("+issue.FromLinter+")"))
	}

	t.Errorf("gentesting: golangci-lint %s failed in %s with %s:%s",
		lintVersion(binary), tg.dir, cmp.Or(o.lintConfig, "the default configuration"), formatFindings(found, nil))

	return false
}

// lintReport is the part of the JSON output of golangci-lint that ShouldLint reads.
type lintReport struct {
	Issues []lintIssue
}

type lintIssue struct {
	FromLinter string
	Text       string
	Pos        struct {
		Filename string
		Line     int
		Column   int
	}
}

func (i lintIssue) position(dir string) token.Position {
	file := i.Pos.Filename
	if !filepath.IsAbs(file) {
		file = filepath.Join(dir, file)
	}

	return token.Position{Filename: file, Line: i.Pos.Line, Column: i.Pos.Column}
}

// lintConfig writes the configuration golangci-lint runs with to dir, and returns its path.
//
// It reads path, or the default configuration when path is empty, and forces the settings [Target.ShouldLint] lists.
func lintConfig(path, dir string) (string, error) {
	data := defaultLintConfig
	if path != "" {
		if ext := strings.ToLower(filepath.Ext(path)); ext == ".toml" {
			return "", fmt.Errorf("%s: TOML configurations are not supported, use YAML or JSON", path)
		}

		var err error
		if data, err = os.ReadFile(path); err != nil {
			return "", err
		}
	}

	var config map[string]any
	if err := yaml.Unmarshal(data, &config); err != nil {
		return "", fmt.Errorf("%s: %w", cmp.Or(path, "default configuration"), err)
	}

	if config == nil {
		config = map[string]any{}
	}

	linters, err := section(config, "linters")
	if err != nil {
		return "", fmt.Errorf("%s: %w", path, err)
	}

	exclusions, err := section(linters, "exclusions")
	if err != nil {
		return "", fmt.Errorf("%s: linters.%w", path, err)
	}

	exclusions["generated"] = "disable"

	rules, _ := exclusions["rules"].([]any)
	exclusions["rules"] = append(rules, map[string]any{"path": `(^|/)go\.mod$`, "linters": []any{"gomoddirectives"}})

	run, err := section(config, "run")
	if err != nil {
		return "", fmt.Errorf("%s: %w", path, err)
	}

	if _, ok := run["relative-path-mode"]; !ok {
		run["relative-path-mode"] = "wd"
	}

	out, err := yaml.Marshal(config)
	if err != nil {
		return "", err
	}

	written := filepath.Join(dir, ".golangci.yml")
	if err := os.WriteFile(written, out, filePerm); err != nil {
		return "", err
	}

	return written, nil
}

// section returns the map under key in config, and adds an empty one when there is none.
func section(config map[string]any, key string) (map[string]any, error) {
	value, ok := config[key]
	if !ok || value == nil {
		m := map[string]any{}
		config[key] = m

		return m, nil
	}

	m, ok := value.(map[string]any)
	if !ok {
		return nil, fmt.Errorf("%s is not a mapping", key)
	}

	return m, nil
}

var lintVersions sync.Map // binary path -> version string

// lintVersion returns the version golangci-lint prints, for failure messages, or "(unknown version)".
func lintVersion(binary string) string {
	if v, ok := lintVersions.Load(binary); ok {
		return v.(string) //nolint:forcetypeassert // the map holds only strings
	}

	version := "(unknown version)"
	if out, err := exec.Command(binary, "version", "--short").Output(); err == nil { //nolint:noctx // a version query
		version = "v" + strings.TrimSpace(string(out))
	}

	lintVersions.Store(binary, version)

	return version
}
