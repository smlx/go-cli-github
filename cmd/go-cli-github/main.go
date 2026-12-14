// Package main implements the command-line interface of a server.
package main

import (
	"context"
	"fmt"
	"os"

	"github.com/smlx/go-cli-github/internal/cli"
)

func main() {
	verJSON, err := formatVersionJSON()
	if err != nil {
		// Stderr write errors cannot be handled further before exiting.
		_, _ = fmt.Fprintln(os.Stderr, err)
		os.Exit(1)
	}
	err = cli.Run(
		context.Background(),
		os.Args[1:],
		os.Getenv,
		os.Stdout,
		os.Stderr,
		os.Exit,
		verJSON,
	)
	if err != nil {
		// Stderr write errors cannot be handled further before exiting.
		_, _ = fmt.Fprintln(os.Stderr, err)
		os.Exit(1)
	}
}
