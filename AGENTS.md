# AGENTS.md — kubew Engineering Guide

## Overview

**kubew** (Go module `github.com/gcg/kubew`, Go 1.27) is a terminal UI built with Charm for seeing existing Kubernetes deployments: which deployments there are, which versions they are running, and how many pods each runs in.

## Repository Layout

```text
cmd/kubew/               # Binary entrypoint
internal/
  deploy/                # kubectl JSON -> version, pod counts and rollout state
  kube/                  # Injectable kubectl runner; the only package that runs processes
  config/                # Tracked services, written atomically
  tui/                   # Bubble Tea screen, rows, frame, banner, service picker
docs/                    # TUI screenshots
```

## Go & Charm Conventions

- **Dependencies:** Always start with the most recent stable version when adding or picking up a dependency (Go modules, GitHub Actions, CLI tools, etc.) unless the user explicitly specifies otherwise. Use `make outdated` and `make update` to check and refresh Go dependencies.
- **Testability first:** Keep CLI entrypoints and cluster access injectable (e.g., `run(args []string, stdout, stderr io.Writer) int` and an interface for the cluster client) and write table-driven tests using `t.TempDir()`. Never talk to a real cluster or hit the network in unit tests.
- **Cluster invariants:**
  - Read-only: never create, patch, scale, restart, or delete anything in a cluster.
  - Use the user's existing kubeconfig and credentials; never store or manage them.
- **TUI invariants:**
  - Responsive layout must work cleanly in narrow tmux panes (`width < 110` cols) and expand cleanly at `width >= 110` cols.
  - Adapt TUI colors to the terminal's dark or light background.
  - Every time the UI is updated, the agent responsible for the change must also update `README.md` and regenerate the affected screenshots in `docs/screenshots/`.
  - No OS desktop notifications or background daemons.

## Verification Commands

Every PR must build cleanly and pass all tests and static checks:

```sh
go test -race ./...
go vet ./...
go build -o bin/kubew ./cmd/kubew
```

Or via `Makefile`: `make test`, `make vet`, `make build`.

## PR Policy

- **Assignee:** Every PR opened by an agent on the user's behalf must be assigned to the user (`--assignee @me`).
- One logical change per PR (one feature slice, one refactor, one bug fix). Never mix refactoring with behavior changes.
- Target under **300 changed lines**; hard limit **500** (lockfiles, generated code, snapshots, and migrations don't count; tests count and may push past the target).
- If a task exceeds the limit, split it into a sequence of PRs, each building and passing tests on its own. Propose the split plan before starting.
- Pure mechanical changes (renames, formatting, dependency bumps) can be larger in their own PR and must say so in the title.
- Exceptions require explicit user approval before writing code, the `large-pr-approved` label, no unapproved behavior changes, and a review guide in the PR description.

## Plans

- Ignore default plan folders (such as `docs/superpowers/plans/`). Use the `promptbook` skill to store implementation plans in `.promptbook/plans/` and mirror them to GitHub issues.
