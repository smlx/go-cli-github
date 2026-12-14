package cli

import (
	"context"
	"fmt"
	"time"

	"github.com/alecthomas/kong"
	"github.com/smlx/go-cli-github/internal/server"
)

// ServeCmd represents the `serve` command.
type ServeCmd struct{}

// Run executes the serve command.
func (*ServeCmd) Run(ctx context.Context, kctx *kong.Context) error {
	_, err := fmt.Fprintln(kctx.Stdout, server.New(time.Now).Serve())
	if err != nil {
		return fmt.Errorf("couldn't write output: %v", err)
	}
	return nil
}
