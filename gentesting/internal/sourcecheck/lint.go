// SPDX-FileCopyrightText: Copyright 2015-2025 go-swagger maintainers
// SPDX-License-Identifier: Apache-2.0

package sourcecheck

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

// defaultLintConfig is the configuration [Lint] uses without LintOptions.Config.
//
//go:embed golangci.yml
var defaultLintConfig []byte

// LintOptions configures [Lint].
type LintOptions struct {
	Config   string // a golangci-lint configuration file; empty for the embedded default
	Binary   string // the golangci-lint binary; empty for golangci-lint on PATH
	Required bool   // fail when the binary is missing, not only under CI
}

// Lint runs golangci-lint on the packages of r, and fails t when it reports an issue or does not run.
// When golangci-lint is not found, it logs it and returns false, and fails t only when lo.Required
// or the CI environment variable is set.
func Lint(t testing.TB, r Run, lo LintOptions) bool {
	t.Helper()

	binary, err := exec.LookPath(cmp.Or(lo.Binary, lintBinary))
	if err != nil {
		if lo.Required || os.Getenv("CI") != "" {
			t.Errorf("gentesting: lint: %v", err)
		} else {
			t.Logf("gentesting: lint not run: %v", err)
		}

		return false
	}

	config, err := lintConfig(lo.Config, t.TempDir())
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
	}, r.Patterns...)

	cmd := exec.CommandContext(t.Context(), binary, args...)
	cmd.Dir = r.Dir
	cmd.Env = r.Env

	var stderr strings.Builder
	cmd.Stderr = &stderr

	stdout, runErr := cmd.Output()

	var report lintReport
	if err := json.Unmarshal(stdout, &report); err != nil {
		if runErr != nil {
			err = runErr
		}

		t.Errorf("gentesting: golangci-lint %s did not run in %s: %v\n%s",
			lintVersion(binary), r.Dir, err, truncate([]byte(stderr.String())))

		return false
	}

	if len(report.Issues) == 0 && runErr == nil {
		return true
	}

	found := make([]finding, 0, len(report.Issues))
	for _, issue := range report.Issues {
		found = append(found, r.finding(issue.position(r.Dir), issue.Text+" ("+issue.FromLinter+")"))
	}

	t.Errorf("gentesting: golangci-lint %s failed in %s with %s:%s",
		lintVersion(binary), r.Dir, cmp.Or(lo.Config, "the default configuration"), formatFindings(found, nil))

	return false
}

// lintReport is the part of the JSON output of golangci-lint that Lint reads.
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
// It reads path, or the default configuration when path is empty, and forces the settings for generated code:
// generated files linted, no gomoddirectives issues on go.mod, and paths relative to the working directory.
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

const (
	maxOutput = 4096  // caps the golangci-lint output kept in an error, in bytes
	filePerm  = 0o600 // of the configuration copy
)

// truncate caps output at maxOutput bytes for an error message.
func truncate(output []byte) []byte {
	if len(output) <= maxOutput {
		return output
	}

	return append(output[:maxOutput:maxOutput], "..."...)
}
