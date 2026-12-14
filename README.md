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
* Static code analysis using [CodeQL](https://codeql.github.com/) and [Go Report Card](https://goreportcard.com/).
* Coverage analysis using the [GitHub coverage API](https://docs.github.com/en/code-security/how-tos/maintain-quality-code/set-up-code-coverage).
* Security analysis using [OpenSSF](https://securityscorecards.dev).
* Signed binary and container release artifacts using [artifact attestations](https://docs.github.com/en/actions/security-guides/using-artifact-attestations-to-establish-provenance-for-builds).
* SBOM generation for both release artifacts and container images, with image SBOMs pushed to the container registry.

## How to use

First set up the GitHub repo

1. Create a new empty GitHub repository.

Then push some code to main:

1. Install [gonew](https://go.dev/blog/gonew) and run this command, replacing the last argument with the name of your new module:

    ```bash
    gonew github.com/smlx/go-cli-github@main github.com/smlx/newproject
    ```

1. Create the git repo and push to `main` (which will become the default branch):

    ```bash
    cd newproject
    git init .
    git branch -M main
    git remote add origin git@github.com:smlx/newproject.git
    git add .
    git commit -am 'chore: create repository from template'
    ```

Then customize the code for your repository:

1. Update the code for your project:

    * rename `cmd/go-cli-github` to `cmd/$YOUR_COMMAND`
        * if you only have one binary: `rm -rf cmd/another-binary`
    * update `.github/workflows/build.yaml`, replacing `go-cli-github` with `$YOUR_COMMAND`
        * if you only have one binary: delete references to `another-binary`
    * update `.goreleaser.yaml` to build `cmd/$YOUR_COMMAND`
        * if you only have one binary: delete the YAML anchor and references to `another-binary`
    * update `internal/cli/cli.go`:
        * set `envPrefix` to your project's environment variable prefix
        * for subcommand CLIs with a default command, keep `cmd,default='withargs'` (avoid `default=1`, which rejects root-level flags without naming the subcommand); for single-command CLIs without subcommands, embed the command struct directly in `CLI`
    * if you remove or rename `internal/server`, update `FUZZ_PKG` in `Makefile`
    * if you don't need docker images:
        1. edit `.goreleaser.yaml` and delete `dockers_v2`
        1. edit `.github/workflows/build.yaml` and delete the `build-image` job as well as the `tar up binaries` and `actions/upload-artifact` steps in `build-snapshot`
        1. edit `.github/workflows/release.yaml` and remove `packages: write`, `docker/setup-buildx-action` (only needed for container image SBOMs, not archive SBOMs), the ghcr login step, and the image attestation step
        1. delete `Dockerfile`
    * update the links at the top of `README.md`
    * update the contact email in `SECURITY.md`
    * if you aren't [in an enterprise that has code quality enabled](https://github.com/orgs/community/discussions/194833#discussioncomment-17174472), delete the coverage workflow (`.github/workflows/coverage.yaml`)
    * if your repository is not public (i.e. internal or private)
        1. delete the OSSF workflow (`.github/workflows/ossf-analysis.yaml`)
        1. remove the OSSF and Go Reference badges from the top of the `README.md`

1. Commit and push:

    ```bash
    git add .
    git commit -am 'chore: update template for new project'
    git push -u origin main
    ```

1. Open a test PR, ensure all checks go green, then merge the PR. If workflows aren't green, commit and push to the branch until they are.

    ```bash
    git checkout -b setup main
    git commit -m 'chore: test PR workflows' --allow-empty
    git push -u origin setup
    gh pr create --fill
    ```

Configure the repository:

1. Go to repository Settings > General:

    1. Releases

        * Enable release immutability

    1. Features

        * Disable wiki and projects (unless you plan to use them!)

    1. Pull Requests

        * Allow merge commits only for Pull Requests
        * Allow auto-merge
        * Automatically delete head branches

1. Go to repository Settings > Advanced Security, and ensure these are enabled:

    * Private vulnerability reporting

    * Dependabot

        * Dependabot alerts
        * Dependabot malware alerts
        * Dependabot security updates
        * Grouped security updates
        * Dependabot on Actions runners

    * Code Scanning

        * CodeQL analysis > Set up > Default

    * Secret Protection

        * Push protection

1. Go to repository Settings > Rules > Rulesets, and import the `protect-default-branch.json` ruleset.

That's it.

## How to contribute

Issues are welcome.

PRs are also welcome, but keep in mind that this is a very opinionated template, so not all changes will be accepted.
PRs also need to ensure that test coverage remains high, and best practices are followed.
