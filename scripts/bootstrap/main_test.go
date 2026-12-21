package main_test

import (
	"bytes"
	"context"
	"encoding/json/v2"
	"errors"
	"io/fs"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"github.com/alecthomas/assert/v2"
	bootstrap "github.com/smlx/go-cli-github/scripts/bootstrap"
	"go.yaml.in/yaml/v4"
)

// copyRepoFixture copies the template repository files into a temp dir with a
// customized go.mod module path and standard 0o644 file permissions.
func copyRepoFixture(t *testing.T, modPath string) string {
	t.Helper()
	repoRoot := filepath.Join("..", "..")
	dst := t.TempDir()
	files := []string{
		".goreleaser.yaml",
		"Dockerfile",
		"README.md",
		"SECURITY.md",
		"protect-default-branch.json",
		filepath.Join("cmd", "go-cli-github", "main.go"),
		filepath.Join("internal", "cli", "cli.go"),
		filepath.Join("internal", "cli", "cli_test.go"),
		filepath.Join(".github", "dependabot.yaml"),
		filepath.Join(".github", "dependency-review-config.yaml"),
		filepath.Join(".github", "workflows", "build.yaml"),
		filepath.Join(".github", "workflows", "dependency-review.yaml"),
		filepath.Join(".github", "workflows", "lint.yaml"),
		filepath.Join(".github", "workflows", "ossf-analysis.yaml"),
		filepath.Join(".github", "workflows", "release.yaml"),
		filepath.Join("scripts", "bootstrap", "main.go"),
	}
	for _, rel := range files {
		data, err := os.ReadFile(filepath.Join(repoRoot, rel))
		assert.NoError(t, err)
		target := filepath.Join(dst, rel)
		assert.NoError(t, os.MkdirAll(filepath.Dir(target), 0o750))
		assert.NoError(t, os.WriteFile(target, data, 0o644))
		assert.NoError(t, os.Chmod(target, 0o644))
	}
	goMod := "module " + modPath + "\n\ngo 1.27\n"
	assert.NoError(
		t,
		os.WriteFile(filepath.Join(dst, "go.mod"), []byte(goMod), 0o644),
	)
	return dst
}

func unexpectedRunner(t *testing.T) func(context.Context, string, ...string) ([]byte, error) {
	t.Helper()
	return func(_ context.Context, _ string, _ ...string) ([]byte, error) {
		t.Fatal("unexpected external command")
		return nil, nil
	}
}

func TestReadModulePath(t *testing.T) {
	t.Parallel()
	testCases := map[string]struct {
		content string
		expect  string
		wantErr bool
	}{
		"standard": {
			content: "module github.com/acme/tool\n\ngo 1.27\n",
			expect:  "github.com/acme/tool",
		},
		"tab and inline comment": {
			content: "// header\nmodule\tgithub.com/acme/tool // comment\n",
			expect:  "github.com/acme/tool",
		},
		"quoted": {
			content: "module \"github.com/acme/tool\"\n",
			expect:  "github.com/acme/tool",
		},
		"backtick quoted": {
			content: "module `github.com/acme/tool`\n",
			expect:  "github.com/acme/tool",
		},
		"invalid quote": {
			content: "module \"github.com/acme/tool\n",
			wantErr: true,
		},
		"missing directive": {
			content: "go 1.27\n",
			wantErr: true,
		},
	}
	for name, tc := range testCases {
		t.Run(name, func(tt *testing.T) {
			tt.Parallel()
			p := filepath.Join(tt.TempDir(), "go.mod")
			assert.NoError(tt, os.WriteFile(p, []byte(tc.content), 0o600))
			got, err := bootstrap.ReadModulePath(p)
			if tc.wantErr {
				assert.Error(tt, err)
				return
			}
			assert.NoError(tt, err)
			assert.Equal(tt, tc.expect, got)
		})
	}
}

func TestModuleBaseName(t *testing.T) {
	t.Parallel()
	testCases := map[string]struct {
		modPath string
		expect  string
	}{
		"standard":        {"github.com/acme/my-tool", "my-tool"},
		"v2 suffix":       {"github.com/acme/my-tool/v2", "my-tool"},
		"v10 suffix":      {"github.com/acme/my-tool/v10", "my-tool"},
		"non-version v":   {"github.com/acme/vfoo", "vfoo"},
		"bare single seg": {"my-tool", "my-tool"},
	}
	for name, tc := range testCases {
		t.Run(name, func(tt *testing.T) {
			tt.Parallel()
			assert.Equal(tt, tc.expect, bootstrap.ModuleBaseName(tc.modPath))
		})
	}
}

func TestDefaultEnvPrefix(t *testing.T) {
	t.Parallel()
	testCases := map[string]struct {
		binary string
		expect string
	}{
		"hyphenated":           {"my-tool", "MY_TOOL"},
		"repeated separators":  {"my--tool__cli", "MY_TOOL_CLI"},
		"leading and trailing": {"--my-tool--", "MY_TOOL"},
		"digits preserved":     {"tool2-v3", "TOOL2_V3"},
	}
	for name, tc := range testCases {
		t.Run(name, func(tt *testing.T) {
			tt.Parallel()
			assert.Equal(tt, tc.expect, bootstrap.DefaultEnvPrefix(tc.binary))
		})
	}
}

func TestInferOwnerRepo(t *testing.T) {
	t.Parallel()
	testCases := map[string]struct {
		modPath string
		expect  string
	}{
		"github":     {"github.com/acme/my-tool", "acme/my-tool"},
		"github v2":  {"github.com/acme/my-tool/v2", "acme/my-tool"},
		"non-github": {"example.com/acme/my-tool", ""},
		"incomplete": {"github.com/acme", ""},
		"empty repo": {"github.com/acme/", ""},
	}
	for name, tc := range testCases {
		t.Run(name, func(tt *testing.T) {
			tt.Parallel()
			assert.Equal(tt, tc.expect, bootstrap.InferOwnerRepo(tc.modPath))
		})
	}
}

func TestBootstrapDefaults(t *testing.T) {
	t.Parallel()
	dir := copyRepoFixture(t, "github.com/acme/my-tool/v2")
	var stderr bytes.Buffer
	err := bootstrap.RunCLI(
		t.Context(),
		[]string{"-root", dir, "-email", "sec@acme.example"},
		&stderr,
		unexpectedRunner(t),
	)
	assert.NoError(t, err)

	// Binary directory renamed (stripping /v2) and old directory gone.
	_, err = os.Stat(filepath.Join(dir, "cmd", "my-tool", "main.go"))
	assert.NoError(t, err)
	_, err = os.Stat(filepath.Join(dir, "cmd", "go-cli-github"))
	assert.True(t, os.IsNotExist(err))

	// envPrefix updated in cli.go and cli_test.go, preserving 0o644 mode.
	cliPath := filepath.Join(dir, "internal", "cli", "cli.go")
	cliSrc, err := os.ReadFile(cliPath)
	assert.NoError(t, err)
	assert.Contains(t, string(cliSrc), `const envPrefix = "MY_TOOL"`)
	cliInfo, err := os.Stat(cliPath)
	assert.NoError(t, err)
	assert.Equal(t, os.FileMode(0o644), cliInfo.Mode().Perm())

	cliTestSrc, err := os.ReadFile(filepath.Join(dir, "internal", "cli", "cli_test.go"))
	assert.NoError(t, err)
	assert.Contains(t, string(cliTestSrc), "MY_TOOL_VERSION")
	assert.NotContains(t, string(cliTestSrc), "APP_VERSION")

	// SECURITY.md updated.
	secSrc, err := os.ReadFile(filepath.Join(dir, "SECURITY.md"))
	assert.NoError(t, err)
	assert.Contains(t, string(secSrc), "sec@acme.example")
	assert.NotContains(t, string(secSrc), "scott@smlx.dev")

	// README.md replaced with project stub including public badges and mode preserved.
	readmePath := filepath.Join(dir, "README.md")
	readme, err := os.ReadFile(readmePath)
	assert.NoError(t, err)
	assert.Contains(t, string(readme), "# my-tool")
	assert.Contains(t, string(readme), "github.com/acme/my-tool")
	assert.Contains(t, string(readme), "pkg.go.dev/badge/github.com/acme/my-tool.svg")
	assert.Contains(t, string(readme), "securityscorecards.dev")
	readmeInfo, err := os.Stat(readmePath)
	assert.NoError(t, err)
	assert.Equal(t, os.FileMode(0o644), readmeInfo.Mode().Perm())

	// scripts/ self-deleted.
	_, err = os.Stat(filepath.Join(dir, "scripts"))
	assert.True(t, os.IsNotExist(err))
}

func TestBootstrapNoDockerPrivateAndGitHub(t *testing.T) {
	t.Parallel()
	dir := copyRepoFixture(t, "github.com/acme/secret-svc")
	var calls [][]string
	var stderr bytes.Buffer
	err := bootstrap.RunCLI(
		t.Context(),
		[]string{
			"-root", dir,
			"-no-docker",
			"-private",
			"-configure-github",
			"-keep-self",
		},
		&stderr,
		func(_ context.Context, name string, args ...string) ([]byte, error) {
			call := append([]string{name}, args...)
			calls = append(calls, call)
			// Verify ruleset JSON is valid and stripped before gh imports it.
			if idx := slices.Index(args, "--input"); idx >= 0 && idx+1 < len(args) {
				data, rerr := os.ReadFile(args[idx+1])
				assert.NoError(t, rerr)
				var raw map[string]any
				assert.NoError(t, json.Unmarshal(data, &raw))
				assert.NotContains(t, string(data), "lint-docker")
				assert.NotContains(t, string(data), "dependency-review")
				assert.NotContains(t, string(data), "code_scanning")
			}
			return nil, nil
		},
	)
	assert.NoError(t, err)

	// Deleted files.
	for _, rel := range []string{
		"Dockerfile",
		"protect-default-branch.json",
		filepath.Join(".github", "workflows", "ossf-analysis.yaml"),
		filepath.Join(".github", "workflows", "dependency-review.yaml"),
		filepath.Join(".github", "dependency-review-config.yaml"),
	} {
		_, statErr := os.Stat(filepath.Join(dir, rel))
		assert.True(t, os.IsNotExist(statErr), "expected %s to be deleted", rel)
	}

	// -keep-self preserved scripts/.
	_, err = os.Stat(filepath.Join(dir, "scripts"))
	assert.NoError(t, err)

	// gh called 3 times: PATCH repo settings, GET rulesets, POST ruleset.
	assert.Equal(t, 3, len(calls))
	assert.Equal(t, "gh", calls[0][0])
	assert.True(t, slices.Contains(calls[0], "--silent"))
	assert.True(t, slices.Contains(calls[0], "repos/acme/secret-svc"))
	assert.True(t, slices.Contains(calls[1], "repos/acme/secret-svc/rulesets"))
	assert.True(t, slices.Contains(calls[2], "--silent"))
	assert.True(t, slices.Contains(calls[2], "repos/acme/secret-svc/rulesets"))

	// Verify YAML files remain valid, preserve permissions, and strip docker.
	grPath := filepath.Join(dir, ".goreleaser.yaml")
	var gr map[string]any
	grBytes, err := os.ReadFile(grPath)
	assert.NoError(t, err)
	assert.NoError(t, yaml.Unmarshal(grBytes, &gr))
	_, hasDocker := gr["dockers_v2"]
	assert.False(t, hasDocker)
	grInfo, err := os.Stat(grPath)
	assert.NoError(t, err)
	assert.Equal(t, os.FileMode(0o644), grInfo.Mode().Perm())

	depBytes, err := os.ReadFile(filepath.Join(dir, ".github", "dependabot.yaml"))
	assert.NoError(t, err)
	assert.NotContains(t, string(depBytes), "docker")

	lintBytes, err := os.ReadFile(filepath.Join(dir, ".github", "workflows", "lint.yaml"))
	assert.NoError(t, err)
	assert.NotContains(t, string(lintBytes), "lint-docker")

	buildBytes, err := os.ReadFile(filepath.Join(dir, ".github", "workflows", "build.yaml"))
	assert.NoError(t, err)
	assert.NotContains(t, string(buildBytes), "build-image")
	assert.NotContains(t, string(buildBytes), "upload-artifact")
	assert.NotContains(t, string(buildBytes), "tar up binaries")

	relBytes, err := os.ReadFile(filepath.Join(dir, ".github", "workflows", "release.yaml"))
	assert.NoError(t, err)
	assert.NotContains(t, string(relBytes), "packages:")
	assert.NotContains(t, string(relBytes), "push docker images")
	assert.NotContains(t, string(relBytes), "setup-buildx-action")
	assert.NotContains(t, string(relBytes), "login-action")
	assert.NotContains(t, string(relBytes), "digests.txt")
	assert.NotContains(t, string(relBytes), "attest images")
	assert.Contains(t, string(relBytes), "checksums.txt")

	// README omits public-only badges.
	readme, err := os.ReadFile(filepath.Join(dir, "README.md"))
	assert.NoError(t, err)
	assert.NotContains(t, string(readme), "securityscorecards.dev")
	assert.NotContains(t, string(readme), "pkg.go.dev")

	// Ensure all remaining YAML files parse cleanly.
	err = filepath.WalkDir(dir, func(p string, d fs.DirEntry, werr error) error {
		if werr != nil || d.IsDir() || !strings.HasSuffix(p, ".yaml") {
			return werr
		}
		b, rerr := os.ReadFile(p)
		assert.NoError(t, rerr)
		var node yaml.Node
		assert.NoError(t, yaml.Unmarshal(b, &node))
		return nil
	})
	assert.NoError(t, err)
}

func TestBootstrapIdempotency(t *testing.T) {
	t.Parallel()
	dir := copyRepoFixture(t, "github.com/acme/idempotent-tool")
	args := []string{
		"-root", dir,
		"-email", "sec@acme.example",
		"-no-docker",
		"-private",
		"-keep-self",
	}
	var stderr bytes.Buffer
	assert.NoError(t, bootstrap.RunCLI(t.Context(), args, &stderr, unexpectedRunner(t)))

	beforeREADME, err := os.ReadFile(filepath.Join(dir, "README.md"))
	assert.NoError(t, err)
	beforeRuleset, err := os.ReadFile(filepath.Join(dir, "protect-default-branch.json"))
	assert.NoError(t, err)

	assert.NoError(t, bootstrap.RunCLI(t.Context(), args, &stderr, unexpectedRunner(t)))

	afterREADME, err := os.ReadFile(filepath.Join(dir, "README.md"))
	assert.NoError(t, err)
	afterRuleset, err := os.ReadFile(filepath.Join(dir, "protect-default-branch.json"))
	assert.NoError(t, err)
	assert.Equal(t, string(beforeREADME), string(afterREADME))
	assert.Equal(t, string(beforeRuleset), string(afterRuleset))
}

func TestBootstrapSkipsExistingRuleset(t *testing.T) {
	t.Parallel()
	dir := copyRepoFixture(t, "github.com/acme/existing-rs")
	var calls [][]string
	var stderr bytes.Buffer
	err := bootstrap.RunCLI(
		t.Context(),
		[]string{"-root", dir, "-configure-github", "-keep-self"},
		&stderr,
		func(_ context.Context, name string, args ...string) ([]byte, error) {
			calls = append(calls, append([]string{name}, args...))
			if slices.Contains(args, "--jq") {
				return []byte("protect-default-branch\n"), nil
			}
			return nil, nil
		},
	)
	assert.NoError(t, err)
	// Only PATCH repo and GET rulesets; POST skipped because ruleset exists.
	assert.Equal(t, 2, len(calls))
}

func TestBootstrapNonGitHubModuleOmitsBadges(t *testing.T) {
	t.Parallel()
	dir := copyRepoFixture(t, "example.com/acme/local-tool")
	var stderr bytes.Buffer
	err := bootstrap.RunCLI(
		t.Context(),
		[]string{"-root", dir, "-keep-self"},
		&stderr,
		unexpectedRunner(t),
	)
	assert.NoError(t, err)
	readme, err := os.ReadFile(filepath.Join(dir, "README.md"))
	assert.NoError(t, err)
	assert.Equal(t, "# local-tool\n\nTODO: describe your project.\n", string(readme))
}

func TestBootstrapErrorsAndHelp(t *testing.T) {
	t.Parallel()

	t.Run("help exits cleanly", func(tt *testing.T) {
		tt.Parallel()
		var stderr bytes.Buffer
		err := bootstrap.RunCLI(tt.Context(), []string{"-help"}, &stderr, unexpectedRunner(tt))
		assert.NoError(tt, err)
		assert.Contains(tt, stderr.String(), "Usage of bootstrap:")
	})

	t.Run("unexpected positional arguments", func(tt *testing.T) {
		tt.Parallel()
		var stderr bytes.Buffer
		err := bootstrap.RunCLI(tt.Context(), []string{"extra"}, &stderr, unexpectedRunner(tt))
		assert.Error(tt, err)
		assert.Contains(tt, err.Error(), "unexpected positional arguments")
	})

	t.Run("invalid env prefix", func(tt *testing.T) {
		tt.Parallel()
		dir := copyRepoFixture(tt, "github.com/acme/tool")
		var stderr bytes.Buffer
		err := bootstrap.RunCLI(
			tt.Context(),
			[]string{"-root", dir, "-env-prefix", "BAD-PREFIX"},
			&stderr,
			unexpectedRunner(tt),
		)
		assert.Error(tt, err)
		assert.Contains(tt, err.Error(), "invalid env-prefix")
	})

	t.Run("configure-github without repo fails before mutating files", func(tt *testing.T) {
		tt.Parallel()
		dir := copyRepoFixture(tt, "example.com/acme/tool")
		var stderr bytes.Buffer
		err := bootstrap.RunCLI(
			tt.Context(),
			[]string{"-root", dir, "-configure-github"},
			&stderr,
			unexpectedRunner(tt),
		)
		assert.Error(tt, err)
		assert.Contains(tt, err.Error(), "-repo")
		// Original cmd directory and scripts/ must remain untouched.
		_, statErr := os.Stat(filepath.Join(dir, "cmd", "go-cli-github"))
		assert.NoError(tt, statErr)
		_, statErr = os.Stat(filepath.Join(dir, "scripts"))
		assert.NoError(tt, statErr)
	})

	t.Run("failing gh command preserves scripts", func(tt *testing.T) {
		tt.Parallel()
		dir := copyRepoFixture(tt, "github.com/acme/tool")
		var stderr bytes.Buffer
		err := bootstrap.RunCLI(
			tt.Context(),
			[]string{"-root", dir, "-configure-github"},
			&stderr,
			func(_ context.Context, _ string, _ ...string) ([]byte, error) {
				return nil, errors.New("gh not authenticated")
			},
		)
		assert.Error(tt, err)
		_, statErr := os.Stat(filepath.Join(dir, "scripts"))
		assert.NoError(tt, statErr)
	})
}
