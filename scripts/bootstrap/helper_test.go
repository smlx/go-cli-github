package main

import (
	"context"
	"io"
)

// RunCLI exposes runCLI for external test packages.
func RunCLI(
	ctx context.Context,
	args []string,
	stderr io.Writer,
	execCmd func(context.Context, string, ...string) ([]byte, error),
) error {
	return runCLI(ctx, args, stderr, execCmd)
}

// ReadModulePath exposes readModulePath for external test packages.
var ReadModulePath = readModulePath

// ModuleBaseName exposes moduleBaseName for external test packages.
var ModuleBaseName = moduleBaseName

// DefaultEnvPrefix exposes defaultEnvPrefix for external test packages.
var DefaultEnvPrefix = defaultEnvPrefix

// InferOwnerRepo exposes inferOwnerRepo for external test packages.
var InferOwnerRepo = inferOwnerRepo
