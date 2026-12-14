// Package cli implements the command-line interface.
package cli

import (
	"context"
	"errors"
	"fmt"
	"io"
	"os"
	"os/signal"
	"syscall"

	"github.com/alecthomas/kong"
)

// envPrefix is the default prefix for environment variables mapped to flags.
const envPrefix = "APP"

// CLI represents the command-line interface.
//
// For subcommand CLIs with a default command, `default='withargs'` allows
// root-level flags to be parsed without naming the default subcommand. For
// single-command CLIs without subcommands, embed the command struct directly
// in CLI instead of declaring a `cmd` field.
type CLI struct {
	Version kong.VersionFlag `kong:"env='-',help='Print version information'"`
	Serve   ServeCmd         `kong:"cmd,default='withargs',help='(default) Example serve command'"`
}

// Run parses command-line arguments and executes the selected command.
func Run(
	ctx context.Context,
	args []string,
	getenv func(string) string,
	stdout,
	stderr io.Writer,
	exit func(int),
	verJSON string,
) error {
	var cli CLI
	parser, err := kong.New(
		&cli,
		kong.UsageOnError(),
		kong.Writers(stdout, stderr),
		kong.DefaultEnvars(envPrefix),
		kong.Resolvers(envResolver(getenv)),
		kong.Vars{
			"version": verJSON,
		},
		kong.Exit(exit),
	)
	if err != nil {
		return fmt.Errorf("couldn't initialize CLI parser: %v", err)
	}
	kctx, err := parser.Parse(args)
	if err != nil {
		var parseErr *kong.ParseError
		if errors.As(err, &parseErr) {
			// PrintUsage error is ignored because the parse error takes precedence.
			_ = parseErr.Context.PrintUsage(false)
		}
		return fmt.Errorf("couldn't parse arguments: %v", err)
	}
	ctx, stop := signal.NotifyContext(ctx, os.Interrupt, syscall.SIGTERM)
	defer stop()
	kctx.BindTo(ctx, (*context.Context)(nil))
	return kctx.Run()
}

// envResolver returns a kong.ResolverFunc that resolves flag environment
// variables using the given getenv function.
func envResolver(getenv func(string) string) kong.ResolverFunc {
	return func(
		_ *kong.Context,
		_ *kong.Path,
		flag *kong.Flag,
	) (any, error) {
		for _, env := range flag.Envs {
			if value := getenv(env); value != "" {
				return value, nil
			}
		}
		return nil, nil
	}
}
