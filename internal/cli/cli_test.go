package cli_test

import (
	"bytes"
	"context"
	"fmt"
	"testing"

	"github.com/alecthomas/assert/v2"
	"github.com/alecthomas/kong"
	"github.com/smlx/go-cli-github/internal/cli"
)

const testVersionJSON = `{"Version":"v1.2.3"}`

func mapGetenv(env map[string]string) func(string) string {
	return func(key string) string {
		return env[key]
	}
}

// runCLI invokes cli.Run with an exit callback that panics with a sentinel
// value and recovers it cleanly. Kong invokes its Exit callback (os.Exit by
// default) during parsing for --help and --version, and expects that callback
// not to return.
func runCLI(
	ctx context.Context,
	args []string,
	env map[string]string,
	stdout,
	stderr *bytes.Buffer,
) (exitCode int, exited bool, retErr error) {
	type sentinelExit int
	defer func() {
		recovered := recover()
		if recovered == nil {
			return
		}
		code, ok := recovered.(sentinelExit)
		if !ok {
			panic(recovered)
		}
		exitCode = int(code)
		exited = true
	}()
	err := cli.Run(
		ctx,
		args,
		mapGetenv(env),
		stdout,
		stderr,
		func(code int) {
			panic(sentinelExit(code))
		},
		testVersionJSON,
	)
	return 0, false, err
}

func TestRun(t *testing.T) {
	t.Parallel()

	testCases := map[string]struct {
		args           []string
		env            map[string]string
		expectStdout   string
		expectContains []string
		expectAbsent   []string
		expectExited   bool
		expectError    bool
	}{
		"default command": {
			expectStdout: "example serve command\n",
		},
		"explicit serve subcommand": {
			args:         []string{"serve"},
			expectStdout: "example serve command\n",
		},
		"version flag": {
			args:         []string{"--version"},
			expectStdout: testVersionJSON + "\n",
			expectExited: true,
		},
		"help flag": {
			args:           []string{"--help"},
			expectContains: []string{"Usage:", "--version", "serve"},
			expectAbsent:   []string{"APP_VERSION"},
			expectExited:   true,
		},
		"version ignored from env": {
			env:          map[string]string{"APP_VERSION": "true"},
			expectStdout: "example serve command\n",
		},
		"unknown flag": {
			args:           []string{"--unknown"},
			expectContains: []string{"Usage:"},
			expectError:    true,
		},
		"unknown command": {
			args:           []string{"unknown"},
			expectContains: []string{"Usage:"},
			expectError:    true,
		},
	}

	for name, tc := range testCases {
		t.Run(name, func(tt *testing.T) {
			tt.Parallel()
			var stdout, stderr bytes.Buffer
			exitCode, exited, err := runCLI(
				tt.Context(),
				tc.args,
				tc.env,
				&stdout,
				&stderr,
			)
			assert.Equal(tt, tc.expectExited, exited, name)
			assert.Equal(tt, 0, exitCode, name)
			if tc.expectError {
				assert.Error(tt, err, name)
			} else {
				assert.NoError(tt, err, name)
			}
			if tc.expectStdout != "" {
				assert.Equal(tt, tc.expectStdout, stdout.String(), name)
			}
			for _, sub := range tc.expectContains {
				assert.Contains(tt, stdout.String(), sub, name)
			}
			for _, sub := range tc.expectAbsent {
				assert.NotContains(tt, stdout.String(), sub, name)
			}
		})
	}
}

type sampleCmd struct {
	Greeting string `kong:"default='hello'"`
	Excluded string `kong:"env='-',default='none'"`
}

func (cmd *sampleCmd) Run(_ context.Context, kctx *kong.Context) error {
	_, err := fmt.Fprintf(kctx.Stdout, "%s:%s\n", cmd.Greeting, cmd.Excluded)
	return err
}

func TestEnvResolver(t *testing.T) {
	t.Parallel()

	testCases := map[string]struct {
		args         []string
		env          map[string]string
		expectStdout string
	}{
		"resolves prefixed env var": {
			env:          map[string]string{"APP_GREETING": "hi"},
			expectStdout: "hi:none\n",
		},
		"flag overrides env var": {
			args:         []string{"--greeting=hey"},
			env:          map[string]string{"APP_GREETING": "hi"},
			expectStdout: "hey:none\n",
		},
		"respects env exclusion tag": {
			env:          map[string]string{"APP_EXCLUDED": "ignored"},
			expectStdout: "hello:none\n",
		},
	}

	for name, tc := range testCases {
		t.Run(name, func(tt *testing.T) {
			tt.Parallel()
			var cmd sampleCmd
			var stdout, stderr bytes.Buffer
			parser, err := kong.New(
				&cmd,
				kong.Writers(&stdout, &stderr),
				kong.DefaultEnvars("APP"),
				kong.Resolvers(cli.EnvResolver(mapGetenv(tc.env))),
				kong.BindFor(tt.Context()),
			)
			assert.NoError(tt, err, name)
			kctx, err := parser.Parse(tc.args)
			assert.NoError(tt, err, name)
			assert.NoError(tt, kctx.Run(), name)
			assert.Equal(tt, tc.expectStdout, stdout.String(), name)
		})
	}
}
