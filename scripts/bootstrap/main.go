// Package main implements a self-deleting bootstrap tool that customizes a
// newly created repository from the go-cli-github template.
package main

import (
	"bytes"
	"context"
	"encoding/json/jsontext"
	"encoding/json/v2"
	"errors"
	"flag"
	"fmt"
	"io"
	"os"
	"os/exec"
	"path"
	"path/filepath"
	"slices"
	"strconv"
	"strings"

	"go.yaml.in/yaml/v4"
)

const (
	// templateBinaryName is the default binary directory name in the template.
	templateBinaryName = "go-cli-github"
	// templateEmail is the placeholder security contact email in SECURITY.md.
	templateEmail = "scott@smlx.dev"
	// templateEnvPrefix is the default environment variable prefix in the template.
	templateEnvPrefix = "APP"
	// rulesetName is the name of the imported GitHub branch protection ruleset.
	rulesetName = "protect-default-branch"
	// rulesetFilename is the filename of the GitHub ruleset JSON file.
	rulesetFilename = "protect-default-branch.json"
	// yamlIndentSpaces is the indentation width used when encoding YAML files.
	yamlIndentSpaces = 2
	// defaultFilePerm is the permission mode used when creating new files.
	defaultFilePerm = 0o644
	// dirBootstrap is the directory removed when self-deleting after bootstrap.
	dirBootstrap = "scripts"
)

// options holds configuration flags for the bootstrap process.
type options struct {
	root            string
	binary          string
	email           string
	envPrefix       string
	ownerRepo       string
	noDocker        bool
	private         bool
	configureGitHub bool
	keepSelf        bool
}

// runner executes external commands such as gh and returns their stdout.
type runner func(ctx context.Context, name string, args ...string) ([]byte, error)

func main() {
	if err := runCLI(context.Background(), os.Args[1:], os.Stderr, execRun); err != nil {
		// Stderr write errors cannot be handled further before exiting.
		_, _ = fmt.Fprintln(os.Stderr, err)
		os.Exit(1)
	}
}

// execRun executes an external command, attaching stderr and returning stdout.
func execRun(ctx context.Context, name string, args ...string) ([]byte, error) {
	cmd := exec.CommandContext(ctx, name, args...)
	cmd.Stderr = os.Stderr
	return cmd.Output()
}

// runCLI parses flags and executes the bootstrap workflow.
func runCLI(
	ctx context.Context,
	args []string,
	stderr io.Writer,
	execCmd runner,
) error {
	var opts options
	fs := flag.NewFlagSet("bootstrap", flag.ContinueOnError)
	fs.SetOutput(stderr)
	fs.StringVar(&opts.root, "root", ".", "repository root directory")
	fs.StringVar(
		&opts.email,
		"email",
		"",
		"security contact email for SECURITY.md",
	)
	fs.StringVar(
		&opts.envPrefix,
		"env-prefix",
		"",
		"environment variable prefix (defaults to uppercased module basename)",
	)
	fs.StringVar(
		&opts.ownerRepo,
		"repo",
		"",
		"GitHub owner/repo (defaults to path inferred from go.mod)",
	)
	fs.BoolVar(
		&opts.noDocker,
		"no-docker",
		false,
		"remove Dockerfile and container image build/release configuration",
	)
	fs.BoolVar(
		&opts.private,
		"private",
		false,
		"remove workflows and badges that require a public repository",
	)
	fs.BoolVar(
		&opts.configureGitHub,
		"configure-github",
		false,
		"configure GitHub repository settings and import branch ruleset via gh",
	)
	fs.BoolVar(
		&opts.keepSelf,
		"keep-self",
		false,
		"do not delete the scripts/ directory after bootstrapping",
	)
	if err := fs.Parse(args); err != nil {
		if errors.Is(err, flag.ErrHelp) {
			return nil
		}
		return err
	}
	if fs.NArg() > 0 {
		return fmt.Errorf("unexpected positional arguments: %v", fs.Args())
	}
	return bootstrap(ctx, opts, execCmd)
}

// bootstrap applies all configured template customizations to opts.root.
func bootstrap(ctx context.Context, opts options, execCmd runner) error {
	if opts.root == "" {
		opts.root = "."
	}
	modPath, err := readModulePath(filepath.Join(opts.root, "go.mod"))
	if err != nil {
		return fmt.Errorf("couldn't read go.mod: %w", err)
	}
	opts.binary = moduleBaseName(modPath)
	if err := validateBinaryName(opts.binary); err != nil {
		return err
	}
	if opts.envPrefix == "" {
		opts.envPrefix = defaultEnvPrefix(opts.binary)
	}
	if err := validateEnvPrefix(opts.envPrefix); err != nil {
		return err
	}
	if opts.ownerRepo == "" {
		opts.ownerRepo = inferOwnerRepo(modPath)
	}
	if opts.configureGitHub && opts.ownerRepo == "" {
		return errors.New("couldn't determine owner/repo; pass -repo owner/name")
	}
	if err := renameCmdDir(opts.root, opts.binary); err != nil {
		return err
	}
	if err := updateEnvPrefix(opts.root, opts.envPrefix); err != nil {
		return err
	}
	if opts.email != "" {
		if err := updateSecurityEmail(opts.root, opts.email); err != nil {
			return err
		}
	}
	if opts.noDocker {
		if err := removeDocker(opts.root); err != nil {
			return err
		}
	}
	if opts.private {
		if err := configurePrivate(opts.root); err != nil {
			return err
		}
	}
	if opts.noDocker || opts.private {
		if err := updateRuleset(opts.root, opts.noDocker, opts.private); err != nil {
			return err
		}
	}
	if err := updateREADME(opts); err != nil {
		return err
	}
	if opts.configureGitHub {
		if err := configureGitHubRepo(ctx, opts, execCmd); err != nil {
			return err
		}
		if err := removeFileIfExists(
			filepath.Join(opts.root, rulesetFilename),
		); err != nil {
			return err
		}
	}
	if !opts.keepSelf {
		if err := os.RemoveAll(
			filepath.Join(opts.root, dirBootstrap),
		); err != nil {
			return fmt.Errorf("couldn't remove scripts directory: %w", err)
		}
	}
	return nil
}

// readModulePath extracts the module path from a go.mod file.
func readModulePath(goModPath string) (string, error) {
	data, err := os.ReadFile(goModPath)
	if err != nil {
		return "", err
	}
	for line := range strings.SplitSeq(string(data), "\n") {
		if idx := strings.Index(line, "//"); idx >= 0 {
			line = line[:idx]
		}
		fields := strings.Fields(line)
		if len(fields) < 2 || fields[0] != "module" {
			continue
		}
		mod := fields[1]
		if strings.HasPrefix(mod, "\"") || strings.HasPrefix(mod, "`") {
			unquoted, err := strconv.Unquote(mod)
			if err != nil {
				return "", fmt.Errorf("invalid quoted module path %s: %w", mod, err)
			}
			return unquoted, nil
		}
		return mod, nil
	}
	return "", errors.New("module directive not found in go.mod")
}

// moduleBaseName derives the binary name from a Go module path, stripping any
// trailing /vN major-version path element.
func moduleBaseName(modPath string) string {
	cleaned := path.Clean(modPath)
	base := path.Base(cleaned)
	if isMajorVersionSuffix(base) {
		parent := path.Dir(cleaned)
		if parent != "." && parent != "/" {
			return path.Base(parent)
		}
	}
	return base
}

// isMajorVersionSuffix reports whether s is a Go module major version suffix
// such as "v2" or "v10".
func isMajorVersionSuffix(s string) bool {
	if len(s) < 2 || s[0] != 'v' {
		return false
	}
	for i := 1; i < len(s); i++ {
		if s[i] < '0' || s[i] > '9' {
			return false
		}
	}
	return true
}

// validateBinaryName checks that name is a safe single path segment.
func validateBinaryName(name string) error {
	if name == "" || name == "." || name == ".." ||
		strings.ContainsAny(name, "/\\") ||
		filepath.Base(name) != name {
		return fmt.Errorf("invalid binary name %q derived from go.mod", name)
	}
	return nil
}

// validateEnvPrefix checks that prefix is a non-empty valid environment
// variable prefix.
func validateEnvPrefix(prefix string) error {
	if prefix == "" {
		return errors.New("env-prefix must not be empty")
	}
	for _, r := range prefix {
		valid := (r >= 'A' && r <= 'Z') ||
			(r >= 'a' && r <= 'z') ||
			(r >= '0' && r <= '9') ||
			r == '_'
		if !valid {
			return fmt.Errorf("invalid env-prefix %q: must match [A-Za-z0-9_]+", prefix)
		}
	}
	return nil
}

// defaultEnvPrefix derives a normalized uppercase alphanumeric env prefix from
// a binary name.
func defaultEnvPrefix(binary string) string {
	var b strings.Builder
	lastUnderscore := true
	for _, r := range strings.ToUpper(binary) {
		if (r >= 'A' && r <= 'Z') || (r >= '0' && r <= '9') {
			b.WriteRune(r)
			lastUnderscore = false
		} else if !lastUnderscore {
			b.WriteByte('_')
			lastUnderscore = true
		}
	}
	return strings.TrimRight(b.String(), "_")
}

// inferOwnerRepo derives "owner/repo" from a GitHub module path.
func inferOwnerRepo(modPath string) string {
	rest, ok := strings.CutPrefix(modPath, "github.com/")
	if !ok {
		return ""
	}
	parts := strings.Split(rest, "/")
	if len(parts) < 2 || parts[0] == "" || parts[1] == "" {
		return ""
	}
	return parts[0] + "/" + parts[1]
}

// renameCmdDir renames cmd/go-cli-github to cmd/<binary> when needed.
func renameCmdDir(root, binary string) error {
	if binary == templateBinaryName {
		return nil
	}
	src := filepath.Join(root, "cmd", templateBinaryName)
	dst := filepath.Join(root, "cmd", binary)
	if _, err := os.Stat(src); err != nil {
		if errors.Is(err, os.ErrNotExist) {
			return nil
		}
		return fmt.Errorf("couldn't stat %s: %w", src, err)
	}
	if err := os.Rename(src, dst); err != nil {
		return fmt.Errorf("couldn't rename %s to %s: %w", src, dst, err)
	}
	return nil
}

// updateEnvPrefix replaces the default envPrefix constant in internal/cli/cli.go
// and updates the matching prefix expectation in internal/cli/cli_test.go.
func updateEnvPrefix(root, prefix string) error {
	cliPath := filepath.Join(root, "internal", "cli", "cli.go")
	if err := replaceInFile(
		cliPath,
		fmt.Sprintf("const envPrefix = %q", templateEnvPrefix),
		fmt.Sprintf("const envPrefix = %q", prefix),
	); err != nil {
		return err
	}
	testPath := filepath.Join(root, "internal", "cli", "cli_test.go")
	if _, err := os.Stat(testPath); errors.Is(err, os.ErrNotExist) {
		return nil
	}
	return replaceInFile(
		testPath,
		templateEnvPrefix+"_VERSION",
		prefix+"_VERSION",
	)
}

// updateSecurityEmail replaces the template contact email in SECURITY.md.
func updateSecurityEmail(root, email string) error {
	return replaceInFile(
		filepath.Join(root, "SECURITY.md"),
		templateEmail,
		email,
	)
}

// removeDocker deletes the Dockerfile and strips container configuration from
// GoReleaser, Dependabot, and GitHub Actions workflows.
func removeDocker(root string) error {
	if err := removeFileIfExists(filepath.Join(root, "Dockerfile")); err != nil {
		return err
	}
	edits := []struct {
		rel  string
		edit func(*yaml.Node)
	}{
		{
			rel: ".goreleaser.yaml",
			edit: func(doc *yaml.Node) {
				deleteMapKey(doc, "dockers_v2")
			},
		},
		{
			rel: filepath.Join(".github", "dependabot.yaml"),
			edit: func(doc *yaml.Node) {
				filterSeq(findMapValue(doc, "updates"), func(n *yaml.Node) bool {
					return scalarVal(findMapValue(n, "package-ecosystem")) != "docker"
				})
			},
		},
		{
			rel: filepath.Join(".github", "workflows", "lint.yaml"),
			edit: func(doc *yaml.Node) {
				deleteMapKey(findMapValue(doc, "jobs"), "lint-docker")
			},
		},
		{
			rel: filepath.Join(".github", "workflows", "build.yaml"),
			edit: func(doc *yaml.Node) {
				jobs := findMapValue(doc, "jobs")
				deleteMapKey(jobs, "build-image")
				snap := findMapValue(jobs, "build-snapshot")
				deleteMapKey(snap, "outputs")
				filterSeq(findMapValue(snap, "steps"), func(n *yaml.Node) bool {
					id := scalarVal(findMapValue(n, "id"))
					name := scalarVal(findMapValue(n, "name"))
					uses := scalarVal(findMapValue(n, "uses"))
					if id == "discover" || name == "tar up binaries" {
						return false
					}
					return !strings.HasPrefix(uses, "actions/upload-artifact@")
				})
			},
		},
		{
			rel: filepath.Join(".github", "workflows", "release.yaml"),
			edit: func(doc *yaml.Node) {
				rb := findMapValue(findMapValue(doc, "jobs"), "release-build")
				deleteMapKey(findMapValue(rb, "permissions"), "packages")
				filterSeq(findMapValue(rb, "steps"), func(n *yaml.Node) bool {
					uses := scalarVal(findMapValue(n, "uses"))
					if strings.HasPrefix(uses, "docker/setup-buildx-action@") ||
						strings.HasPrefix(uses, "docker/login-action@") {
						return false
					}
					withNode := findMapValue(n, "with")
					return scalarVal(findMapValue(withNode, "subject-checksums")) !=
						"./dist/digests.txt"
				})
			},
		},
	}
	for _, e := range edits {
		if err := editYAMLFile(filepath.Join(root, e.rel), e.edit); err != nil {
			return err
		}
	}
	return nil
}

// configurePrivate removes public-only workflows and configuration files.
func configurePrivate(root string) error {
	files := []string{
		filepath.Join(root, ".github", "workflows", "ossf-analysis.yaml"),
		filepath.Join(root, ".github", "workflows", "dependency-review.yaml"),
		filepath.Join(root, ".github", "dependency-review-config.yaml"),
	}
	for _, f := range files {
		if err := removeFileIfExists(f); err != nil {
			return err
		}
	}
	return nil
}

// updateRuleset strips disabled status checks and rule types from
// protect-default-branch.json in a single pass.
func updateRuleset(root string, noDocker, private bool) error {
	p := filepath.Join(root, rulesetFilename)
	if _, err := os.Stat(p); errors.Is(err, os.ErrNotExist) {
		return nil
	}
	return transformFile(p, func(data []byte) ([]byte, error) {
		var raw map[string]any
		if err := json.Unmarshal(data, &raw); err != nil {
			return nil, fmt.Errorf("couldn't decode JSON: %w", err)
		}
		if rules, ok := raw["rules"].([]any); ok {
			if private {
				rules = slices.DeleteFunc(rules, func(item any) bool {
					m, ok := item.(map[string]any)
					return ok && m["type"] == "code_scanning"
				})
			}
			var dropChecks []string
			if noDocker {
				dropChecks = append(dropChecks, "lint-docker")
			}
			if private {
				dropChecks = append(dropChecks, "dependency-review")
			}
			if len(dropChecks) > 0 {
				removeStatusChecks(rules, dropChecks)
			}
			raw["rules"] = rules
		}
		encoded, err := json.Marshal(
			raw,
			json.Deterministic(true),
			jsontext.WithIndent("  "),
		)
		if err != nil {
			return nil, fmt.Errorf("couldn't encode JSON: %w", err)
		}
		return append(encoded, '\n'), nil
	})
}

// removeStatusChecks removes named status checks from required_status_checks
// rules.
func removeStatusChecks(rules []any, drop []string) {
	for _, item := range rules {
		rule, ok := item.(map[string]any)
		if !ok || rule["type"] != "required_status_checks" {
			continue
		}
		params, ok := rule["parameters"].(map[string]any)
		if !ok {
			continue
		}
		checks, ok := params["required_status_checks"].([]any)
		if !ok {
			continue
		}
		params["required_status_checks"] = slices.DeleteFunc(
			checks,
			func(c any) bool {
				cm, ok := c.(map[string]any)
				if !ok {
					return false
				}
				ctxName, ok := cm["context"].(string)
				return ok && slices.Contains(drop, ctxName)
			},
		)
	}
}

// updateREADME replaces README.md with a clean project README stub.
func updateREADME(opts options) error {
	var b strings.Builder
	fmt.Fprintf(&b, "# %s\n\n", opts.binary)
	if opts.ownerRepo != "" {
		badges := []string{
			"[![Release](https://github.com/%[1]s/actions/workflows/release.yaml/badge.svg)]" +
				"(https://github.com/%[1]s/actions/workflows/release.yaml)\n",
		}
		if !opts.private {
			badges = append(
				badges,
				"[![Go Reference](https://pkg.go.dev/badge/github.com/%[1]s.svg)]"+
					"(https://pkg.go.dev/github.com/%[1]s)\n",
				"[![OpenSSF Scorecard](https://api.securityscorecards.dev/projects/github.com/%[1]s/badge)]"+
					"(https://securityscorecards.dev/viewer/?uri=github.com/%[1]s)\n",
			)
		}
		for _, badge := range badges {
			fmt.Fprintf(&b, badge, opts.ownerRepo)
		}
		b.WriteByte('\n')
	}
	b.WriteString("TODO: describe your project.\n")
	p := filepath.Join(opts.root, "README.md")
	mode := os.FileMode(defaultFilePerm)
	if info, err := os.Stat(p); err == nil {
		mode = info.Mode().Perm()
	}
	if err := os.WriteFile(p, []byte(b.String()), mode); err != nil {
		return fmt.Errorf("couldn't write README.md: %w", err)
	}
	return nil
}

// configureGitHubRepo applies repository settings and imports the branch
// protection ruleset via the gh CLI.
func configureGitHubRepo(
	ctx context.Context,
	opts options,
	execCmd runner,
) error {
	repoArgs := []string{
		"api", "--silent", "-X", "PATCH", "repos/" + opts.ownerRepo,
		"-F", "has_wiki=false",
		"-F", "has_projects=false",
		"-F", "allow_merge_commit=true",
		"-F", "allow_squash_merge=false",
		"-F", "allow_rebase_merge=false",
		"-F", "allow_auto_merge=true",
		"-F", "delete_branch_on_merge=true",
	}
	if _, err := execCmd(ctx, "gh", repoArgs...); err != nil {
		return fmt.Errorf("couldn't update repository settings: %w", err)
	}
	exists, err := rulesetExists(ctx, opts.ownerRepo, rulesetName, execCmd)
	if err != nil {
		return fmt.Errorf("couldn't check existing branch rulesets: %w", err)
	}
	if exists {
		return nil
	}
	rulesetPath := filepath.Join(opts.root, rulesetFilename)
	rulesetArgs := []string{
		"api", "--silent", "-X", "POST", "repos/" + opts.ownerRepo + "/rulesets",
		"--input", rulesetPath,
	}
	if _, err := execCmd(ctx, "gh", rulesetArgs...); err != nil {
		return fmt.Errorf("couldn't import branch ruleset: %w", err)
	}
	return nil
}

// rulesetExists reports whether a GitHub repository ruleset with the given
// name already exists.
func rulesetExists(
	ctx context.Context,
	ownerRepo,
	name string,
	execCmd runner,
) (bool, error) {
	out, err := execCmd(
		ctx,
		"gh",
		"api",
		"repos/"+ownerRepo+"/rulesets",
		"--jq",
		".[].name",
	)
	if err != nil {
		return false, err
	}
	for line := range strings.SplitSeq(string(out), "\n") {
		if strings.TrimSpace(line) == name {
			return true, nil
		}
	}
	return false, nil
}

// transformFile reads path, transforms its contents with fn, and writes the
// result back while preserving the file's permission mode.
func transformFile(path string, fn func([]byte) ([]byte, error)) error {
	info, err := os.Stat(path)
	if err != nil {
		return fmt.Errorf("couldn't stat %s: %w", path, err)
	}
	data, err := os.ReadFile(path)
	if err != nil {
		return fmt.Errorf("couldn't read %s: %w", path, err)
	}
	out, err := fn(data)
	if err != nil {
		return fmt.Errorf("couldn't transform %s: %w", path, err)
	}
	if err := os.WriteFile(path, out, info.Mode().Perm()); err != nil {
		return fmt.Errorf("couldn't write %s: %w", path, err)
	}
	return nil
}

// editYAMLFile decodes a YAML file into a node tree, applies fn, and writes it
// back preserving comments and 2-space compact sequence indentation.
func editYAMLFile(path string, fn func(*yaml.Node)) error {
	return transformFile(path, func(data []byte) ([]byte, error) {
		var doc yaml.Node
		if err := yaml.Unmarshal(data, &doc); err != nil {
			return nil, fmt.Errorf("couldn't decode YAML: %w", err)
		}
		if len(doc.Content) == 0 {
			return data, nil
		}
		fn(doc.Content[0])
		var buf bytes.Buffer
		enc := yaml.NewEncoder(&buf)
		enc.SetIndent(yamlIndentSpaces)
		enc.CompactSeqIndent()
		if err := enc.Encode(&doc); err != nil {
			return nil, fmt.Errorf("couldn't encode YAML: %w", err)
		}
		if err := enc.Close(); err != nil {
			return nil, fmt.Errorf("couldn't close YAML encoder: %w", err)
		}
		return buf.Bytes(), nil
	})
}

// findMapValue returns the value node for key in a YAML mapping node.
func findMapValue(m *yaml.Node, key string) *yaml.Node {
	if m == nil || m.Kind != yaml.MappingNode {
		return nil
	}
	for i := 0; i+1 < len(m.Content); i += 2 {
		if m.Content[i].Value == key {
			return m.Content[i+1]
		}
	}
	return nil
}

// deleteMapKey removes key and its value from a YAML mapping node.
func deleteMapKey(m *yaml.Node, key string) {
	if m == nil || m.Kind != yaml.MappingNode {
		return
	}
	for i := 0; i+1 < len(m.Content); i += 2 {
		if m.Content[i].Value == key {
			m.Content = append(m.Content[:i], m.Content[i+2:]...)
			return
		}
	}
}

// filterSeq removes items from a YAML sequence node for which keep returns
// false.
func filterSeq(seq *yaml.Node, keep func(*yaml.Node) bool) {
	if seq == nil || seq.Kind != yaml.SequenceNode {
		return
	}
	seq.Content = slices.DeleteFunc(seq.Content, func(n *yaml.Node) bool {
		return !keep(n)
	})
}

// scalarVal returns a scalar node's value or empty string if n is nil.
func scalarVal(n *yaml.Node) string {
	if n == nil {
		return ""
	}
	return n.Value
}

// replaceInFile replaces all occurrences of old with replacement in path.
func replaceInFile(path, old, replacement string) error {
	return transformFile(path, func(data []byte) ([]byte, error) {
		return []byte(strings.ReplaceAll(string(data), old, replacement)), nil
	})
}

// removeFileIfExists deletes path and ignores os.ErrNotExist.
func removeFileIfExists(path string) error {
	if err := os.Remove(path); err != nil && !errors.Is(err, os.ErrNotExist) {
		return fmt.Errorf("couldn't remove %s: %w", path, err)
	}
	return nil
}
