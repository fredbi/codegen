// SPDX-FileCopyrightText: Copyright 2015-2025 go-swagger maintainers
// SPDX-License-Identifier: Apache-2.0

package gentesting

import (
	"context"
	"crypto/rand"
	"encoding/json"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"plugin"
	"runtime"
	"runtime/debug"
	"strings"

	"github.com/go-openapi/codegen/gentesting/internal/modules"
	"github.com/go-openapi/codegen/gentesting/internal/options"
	"github.com/go-openapi/codegen/gentesting/internal/symbols"
)

const (
	// maxOutput caps the go build output kept in an error, in bytes.
	maxOutput = 4096

	// pluginDirPrefix starts the name of the plugin's main package directory.
	// The directory exists only in the build overlay, never on disk.
	pluginDirPrefix = "gentesting_plugin_"

	// filePerm is the mode of the files Build writes in its temporary directory.
	filePerm = 0o600
)

// Build compiles the packages below dir into one Go plugin, loads it, and returns a [Driver] over their exported symbols.
//
// dir must lie inside a Go module, and the packages must build with the module's go.mod as it stands.
// [WithPatterns] selects the packages (default "./...").
//
// Build type-checks the packages first and returns their type errors, joined.
// It then builds the plugin with the flags the test binary was built with (-race, -tags, -gcflags and a few others),
// because a plugin built otherwise does not load. A failed build returns an error holding the go build output,
// capped at 4096 bytes.
//
// Build writes nothing into dir: the plugin's main package lives in a temporary directory,
// and the build sees it inside the module through go build -overlay.
// The temporary directory is removed before Build returns.
//
// A plugin that does not load because one of its packages has another version than in the test binary
// gets an error naming the module and both versions. Use [PinHostVersions] to prevent it.
//
// A loaded plugin stays loaded until the process exits. See the package documentation for what that implies.
//
// Build returns [ErrNotSupported] on platforms without Go plugins, and when the test binary was built without cgo.
// Every error matches [ErrGenTesting].
func Build(ctx context.Context, dir string, opts ...Option) (*Driver, error) {
	if err := pluginSupported(); err != nil {
		return nil, err
	}

	o := options.Apply(opts)
	abs, err := filepath.Abs(dir)
	if err != nil {
		return nil, fmt.Errorf("%w: %w", ErrGenTesting, err)
	}

	pkgs, err := loadPackages(ctx, abs, o)
	if err != nil {
		return nil, err
	}

	src, err := bootstrap(pkgs)
	if err != nil {
		return nil, err
	}

	work, err := os.MkdirTemp("", "gentesting-*")
	if err != nil {
		return nil, fmt.Errorf("%w: %w", ErrGenTesting, err)
	}
	defer func() { _ = os.RemoveAll(work) }()

	object, err := buildPlugin(ctx, abs, work, src, o)
	if err != nil {
		return nil, err
	}

	// On unix systems the loaded library stays mapped after the file is removed.
	table, err := openPlugin(object)
	if err != nil {
		if info, ok := debug.ReadBuildInfo(); ok {
			err = modules.VersionHint(err, info.Deps, modules.ReadTargetModFile(abs))
		}

		return nil, err
	}

	for _, pkg := range pkgs {
		values := table[pkg.Path]
		pkg.SetValues(values)
		for s := range pkg.Symbols() {
			if _, ok := values[s.Name]; reexportable(s.Object) && !ok {
				return nil, fmt.Errorf("%w: the plugin does not export %s", ErrGenTesting, s)
			}
		}
	}

	return symbols.NewDriver(pkgs), nil
}

// buildPlugin writes the bootstrap source into work and builds the plugin from dir. It returns the path of the plugin.
func buildPlugin(ctx context.Context, dir, work string, src []byte, o options.Options) (string, error) {
	mainFile := filepath.Join(work, "main.go")
	if err := os.WriteFile(mainFile, src, filePerm); err != nil {
		return "", fmt.Errorf("%w: %w", ErrGenTesting, err)
	}

	// The random name makes the plugin path unique: two plugins with the same path do not both load.
	pkgDir := pluginDirPrefix + strings.ToLower(rand.Text()[:12])
	overlay, err := json.Marshal(map[string]map[string]string{
		"Replace": {filepath.Join(dir, pkgDir, "main.go"): mainFile},
	})
	if err != nil {
		return "", fmt.Errorf("%w: %w", ErrGenTesting, err)
	}

	overlayFile := filepath.Join(work, "overlay.json")
	if err := os.WriteFile(overlayFile, overlay, filePerm); err != nil {
		return "", fmt.Errorf("%w: %w", ErrGenTesting, err)
	}

	object := filepath.Join(work, "plugin.so")
	hostFlags := hostBuildFlags()
	args := make([]string, 0, 6+len(hostFlags)+len(o.BuildFlags))
	args = append(args, "build", "-buildmode=plugin", "-overlay="+overlayFile, "-o", object)
	args = append(args, hostFlags...)
	args = append(args, o.BuildFlags...)
	args = append(args, "./"+pkgDir)

	cmd := exec.CommandContext(ctx, "go", args...)
	cmd.Dir = dir
	cmd.Env = o.Environ()

	if output, err := cmd.CombinedOutput(); err != nil {
		return "", fmt.Errorf("%w: go %s in %s: %w\n%s", ErrGenTesting, strings.Join(args, " "), dir, err, truncate(output))
	}

	return object, nil
}

// openPlugin opens the plugin at path and returns its Symbols table.
func openPlugin(path string) (map[string]map[string]any, error) {
	p, err := plugin.Open(path)
	if err != nil {
		return nil, fmt.Errorf("%w: %w", ErrGenTesting, err)
	}

	sym, err := p.Lookup("Symbols")
	if err != nil {
		return nil, fmt.Errorf("%w: %w", ErrGenTesting, err)
	}

	table, ok := sym.(*map[string]map[string]any)
	if !ok {
		return nil, fmt.Errorf("%w: the plugin's Symbols is a %T", ErrGenTesting, sym)
	}

	return *table, nil
}

// hostBuildFlags returns the build flags of the running binary that a plugin must share to load into it.
func hostBuildFlags() []string {
	info, ok := debug.ReadBuildInfo()
	if !ok {
		return nil
	}

	var flags []string
	for _, setting := range info.Settings {
		switch setting.Key {
		case "-race", "-msan", "-asan", "-trimpath":
			if setting.Value == "true" {
				flags = append(flags, setting.Key)
			}
		case "-tags", "-gcflags", "-asmflags":
			flags = append(flags, setting.Key+"="+setting.Value)
		}
	}

	return flags
}

// pluginSupported returns [ErrNotSupported] when the running binary cannot open a Go plugin.
func pluginSupported() error {
	switch runtime.GOOS {
	case "linux", "darwin", "freebsd":
	default:
		return fmt.Errorf("%w: %w on %s", ErrGenTesting, ErrNotSupported, runtime.GOOS)
	}

	if info, ok := debug.ReadBuildInfo(); ok {
		for _, setting := range info.Settings {
			if setting.Key == "CGO_ENABLED" && setting.Value != "1" {
				return fmt.Errorf("%w: %w by a binary built with CGO_ENABLED=%s", ErrGenTesting, ErrNotSupported, setting.Value)
			}
		}
	}

	return nil
}

// truncate caps the output of a go command at maxOutput bytes.
func truncate(output []byte) []byte {
	if len(output) <= maxOutput {
		return output
	}

	return append(output[:maxOutput:maxOutput], "..."...)
}
