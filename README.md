# Go CLI GitHub

[![Release](https://github.com/smlx/go-cli-github/actions/workflows/release.yaml/badge.svg)](https://github.com/smlx/go-cli-github/actions/workflows/release.yaml)
[![Go Reference](https://pkg.go.dev/badge/github.com/smlx/go-cli-github.svg)](https://pkg.go.dev/github.com/smlx/go-cli-github)
[![OpenSSF Scorecard](https://api.securityscorecards.dev/projects/github.com/smlx/go-cli-github/badge)](https://securityscorecards.dev/viewer/?uri=github.com/smlx/go-cli-github)
[![OpenSSF Best Practices](https://www.bestpractices.dev/projects/8168/badge)](https://www.bestpractices.dev/projects/8168)

This repository is a template for a Go CLI tool or service.
It is quite opinionated about security and release engineering, but hopefully in a good way.

It comes pre-configured for integration with GitHub-specific features such as [Dependabot security tooling](https://docs.github.com/en/code-security/dependabot), [CodeQL](https://codeql.github.com/), and [branch protection](https://docs.github.com/en/repositories/configuring-branches-and-merges-in-your-repository/managing-protected-branches/about-protected-branches).
It also automatically builds and tests your code using [GitHub Actions](https://docs.github.com/en/actions).

## Features

* Use [GoReleaser](https://goreleaser.com/) to automatically build and create GitHub Releases and container images on merge to `main`.

    * This uses the [Conventional Commits Versioner](https://github.com/smlx/ccv) to automatically version each release.

* Lint your commit messages, Go code, GitHub Actions, and Dockerfiles.
* Test Pull Requests using `go test`.
* Build container images from Pull Requests and push them to the GitHub container registry for manual testing and review.
* Static code analysis using [CodeQL](https://codeql.github.com/).
* Security analysis using [OpenSSF](https://securityscorecards.dev).
* Signed binary and container release artifacts using [artifact attestations](https://docs.github.com/en/actions/security-guides/using-artifact-attestations-to-establish-provenance-for-builds).
* SBOM generation for both release artifacts and container images, with image SBOMs pushed to the container registry.

## Prerequisites

* Go 1.27 or newer (see `go.mod`).
* [gonew](https://go.dev/blog/gonew) (`go install golang.org/x/tools/cmd/gonew@latest`).
* [GitHub CLI (`gh`)](https://cli.github.com/) authenticated to your GitHub account.

## How to use

### 1. Create the repository and scaffold the project

1. Create a new empty GitHub repository (replacing `YOUR_OWNER/newproject` with your GitHub user/org and repository name).

1. Run `gonew`, replacing `YOUR_OWNER/newproject` with your new module path:

    ```bash
    gonew github.com/smlx/go-cli-github@main github.com/YOUR_OWNER/newproject
    cd newproject
    ```

1. Initialize the local git repository:

    ```bash
    git init .
    git branch -M main
    git remote add origin git@github.com:YOUR_OWNER/newproject.git
    ```

### 2. Customize the template

#### Option A: Run the bootstrap tool (recommended)

Run the included self-deleting Go bootstrap tool to rename the binary directory (derived from your `go.mod` module path), update `envPrefix`, update `SECURITY.md`, strip optional Docker or public-only configuration, generate a clean `README.md`, and optionally configure GitHub repository settings and branch protection:

```bash
go -C scripts/bootstrap run . \
  -root ../.. \
  -email security@example.com \
  -configure-github
```

Add `-no-docker` if you do not need container images, or `-private` if the repository is private or internal.
The tool automatically deletes `scripts/` (and `protect-default-branch.json` when `-configure-github` is used) once finished.
Run it even if you plan to use a custom binary name or multiple binaries, then update `cmd/` and `.goreleaser.yaml` afterward (see [Adding additional binaries](#adding-additional-binaries)).

#### Option B: Customize manually

If you prefer to customize the repository by hand, delete `scripts/` (`rm -rf scripts`) and update the following:

* Rename `cmd/go-cli-github` to `cmd/$YOUR_COMMAND`.
  `.goreleaser.yaml` uses `{{ .ProjectName }}` for both `builds` and `dockers_v2`, and `.github/workflows/build.yaml` discovers binaries dynamically, so no binary-name edits are required there when your binary matches the repository name. If it differs, update `binary`, `main`, `images`, and `build_args` in both `builds` and `dockers_v2` in `.goreleaser.yaml`.
* Update `internal/cli/cli.go`:
    * Set `envPrefix` to your project's environment variable prefix.
    * For subcommand CLIs with a default command, keep `cmd,default='withargs'` (avoid `default=1`, which rejects root-level flags without naming the subcommand); for single-command CLIs without subcommands, embed the command struct directly in `CLI`.
* Replace or remove the example `internal/cli/serve.go` subcommand and `internal/server/` package as needed. (`make fuzz` auto-discovers packages containing `func Fuzz`.)
* If you don't need Docker images:
    1. Edit `.goreleaser.yaml` and delete `dockers_v2`.
    1. Edit `.github/dependabot.yaml` and delete the `docker` package-ecosystem entry.
    1. Edit `.github/workflows/lint.yaml` and delete the `lint-docker` job.
    1. Edit `.github/workflows/build.yaml` and delete the `build-image` job as well as the `outputs`, `Discover built binaries`, `tar up binaries`, and `actions/upload-artifact` steps in `build-snapshot`.
    1. Edit `.github/workflows/release.yaml` and remove `packages: write`, `docker/setup-buildx-action` (only needed for container image SBOMs, not archive SBOMs), the GHCR login step, and the image attestation step (`./dist/digests.txt`).
    1. Remove the `lint-docker` entry from `protect-default-branch.json`.
    1. Delete `Dockerfile`.
* If your repository is not public (i.e. internal or private):
    1. Delete `.github/workflows/ossf-analysis.yaml`.
    1. Delete `.github/workflows/dependency-review.yaml` and `.github/dependency-review-config.yaml` (requires GitHub Advanced Security on private repositories).
    1. Remove `dependency-review` and the `code_scanning` rule from `protect-default-branch.json` unless GitHub Advanced Security is enabled.
    1. Remove the OpenSSF Scorecard and Go Reference badges from `README.md`.
    1. Note that CodeQL, Secret Protection, and artifact attestations (`actions/attest` in `.github/workflows/release.yaml`) depend on your GitHub plan for private repositories.
* Update the contact email in `SECURITY.md`.
* Review `LICENSE` and update it if your project uses a different license.
* Update the links at the top of `README.md` (remove the OpenSSF Best Practices badge, which references template project ID `8168`) and replace the template instructions with your project's documentation.

### 3. Configure GitHub settings and import branch protection

Skip this step if you already passed `-configure-github` to the bootstrap tool.
Configuring the repository and importing `protect-default-branch.json` *before* pushing lets you delete the ruleset file cleanly in the initial commit without needing an extra PR.

Using `gh`:

```bash
gh api -X PATCH repos/YOUR_OWNER/newproject \
  -F has_wiki=false \
  -F has_projects=false \
  -F allow_merge_commit=true \
  -F allow_squash_merge=false \
  -F allow_rebase_merge=false \
  -F allow_auto_merge=true \
  -F delete_branch_on_merge=true

gh api -X POST repos/YOUR_OWNER/newproject/rulesets --input protect-default-branch.json
rm protect-default-branch.json
```

Then in the GitHub UI, finish the settings that are not covered by the API calls above:

1. **Settings > General > Releases:** enable **Release immutability**.
1. **Settings > Advanced Security:** ensure these are enabled (as supported by your plan/visibility):
    * Private vulnerability reporting
    * Dependabot: alerts, malware alerts, security updates, grouped security updates, and Dependabot on Actions runners
    * Code Scanning: CodeQL analysis > Set up > Default
    * Secret Protection: Push protection

*(If you prefer the UI for rulesets, upload `protect-default-branch.json` under **Settings > Rules > Rulesets**, then run `rm protect-default-branch.json`.)*

### 4. Verify, push, and run a test PR

1. Verify no template placeholders remain and that tests, linters, and snapshot builds pass locally:

    ```bash
    rg 'go-cli-github|smlx|scott@' || true
    make test lint build
    ```

1. Commit and push `main`:

    ```bash
    git add .
    git commit -m 'chore: create repository from template'
    git push -u origin main
    ```

1. Open a test PR, ensure all checks go green, then merge the PR. If workflows aren't green, commit and push to the branch until they are.

    ```bash
    git checkout -b setup main
    git commit -m 'chore: test PR workflows' --allow-empty
    git push -u origin setup
    gh pr create --fill
    ```

That's it.

## Optional configurations

### Adding additional binaries

To build and release multiple binaries from the same repository:

1. Add a new `main` package under `cmd/<binary-name>/main.go`.
1. Add a second build entry in `.goreleaser.yaml` under `builds` (using a YAML anchor to share common fields) and a matching entry under `dockers_v2`:

    ```yaml
    builds:
    - &buildDefinition
      id: default
      binary: "{{ .ProjectName }}"
      main: "./cmd/{{ .ProjectName }}"
      # ...
    - <<: *buildDefinition
      id: second-binary
      binary: second-binary
      main: ./cmd/second-binary

    dockers_v2:
    - id: default
      ids:
      - default
      images:
      - "ghcr.io/{{ .Env.GITHUB_REPOSITORY }}/{{ .ProjectName }}"
      tags:
      - "v{{ .Version }}"
      - latest
      build_args:
        BINARY: "{{ .ProjectName }}"
    - id: second-binary
      ids:
      - second-binary
      images:
      - "ghcr.io/{{ .Env.GITHUB_REPOSITORY }}/second-binary"
      tags:
      - "v{{ .Version }}"
      - latest
      build_args:
        BINARY: second-binary
    ```

`.github/workflows/build.yaml` discovers binaries dynamically from GoReleaser's `dist/artifacts.json`, so no workflow changes are needed.

### GitHub Code Coverage

If you are [in a GitHub Team or Enterprise organization with code quality enabled](https://github.com/orgs/community/discussions/194833#discussioncomment-17174472), save the following workflow to `.github/workflows/coverage.yaml`:

<details>
<summary>.github/workflows/coverage.yaml</summary>

```yaml
name: coverage
on:
  push:
    branches:
    - main
  pull_request:
    branches:
    - main
permissions: {}
jobs:
  coverage:
    permissions:
      contents: read
      code-quality: write
      pull-requests: read
    runs-on: ubuntu-latest
    steps:
    - uses: actions/checkout@3d3c42e5aac5ba805825da76410c181273ba90b1 # v7.0.1
    - uses: actions/setup-go@d8cbb8045d7f43706b9177cceb36c1f91a6644d5 # v7.1.0
      with:
        go-version: stable
    - name: Calculate coverage
      run: |
        go test -count=1 -v -covermode=atomic -coverprofile=cover.out -coverpkg=./... ./...
    - name: Convert Go coverage profile to cobertura format
      run: |
        go install github.com/boumenot/gocover-cobertura@v1.5.0
        gocover-cobertura < cover.out > cover.xml
    - name: Upload coverage to GitHub API
      uses: actions/upload-code-coverage@2b21a77928be8d5168c2b9581a67f2adbebacc52 # v1.4.4
      with:
        file: cover.xml
        language: Go
        label: code-coverage/go-test
        fail-on-error: false
```

</details>

## How to contribute

Issues are welcome.

PRs are also welcome, but keep in mind that this is a very opinionated template, so not all changes will be accepted.
PRs also need to ensure that test coverage remains high, and best practices are followed.
