# kubew design

## Intent

A terminal pane that stays open and answers: what version is each service I care about running, on how many pods, and is it deploying right now?

**Goals:** a short list of chosen deployments, image tag and pod count for each, rollouts visible as soon as they start, and a look that matches `ghp` and `promptbook`.

**Non-goals:** changing anything in the cluster, several clusters at once, other workload types (cron jobs, stateful sets), logs, notifications.

**Failure looks like:** a broken or half-deployed service showing green.

## Approaches

| Approach | Trade-off |
|---|---|
| Poll `kubectl get` (**chosen**) | Reuses the user's kubeconfig and login, little code. Up to 3 seconds behind. Needs `kubectl`. |
| `kubectl --watch` | Instant, but long-running processes to restart and merge. |
| `client-go` | Native watch, but a large dependency tree and more code. |

## Data

- One command every 3 seconds: `kubectl get deployments,replicasets -A -o json`, on the current context. Never two at once, with a timeout.
- Version is the image tag only (`v1.4.11`), or a short digest if there is no tag. With several containers, use the one named like the deployment, else the first.
- During a rollout the new version comes from the deployment's pod template and the outgoing one from older ReplicaSets that still have pods (highest `deployment.kubernetes.io/revision` first).

## States

Evaluated in this order:

| State | When | Look |
|---|---|---|
| Failed | `ProgressDeadlineExceeded` | red `✖` |
| Deploying | a new version has no ReplicaSet yet, old pods remain, or a rollout has not finished updating and starting pods (scaling alone is not a deploy) | name and old version yellow, new version blue, spinner |
| Unhealthy | no pods available, or fewer than desired for over 60 seconds | red `✖` |
| Idle | zero pods desired | muted `○` |
| Stable | everything else | green `●` |

The 60-second grace period keeps autoscaling from flashing red. A restart with the same tag still counts as deploying.

## Screen

Same visual language as `ghp`: rounded frame with the title and freshness in the top border, the cluster name in the half-block banner, a section header with a count, and a key bar underneath.

```text
╭─ kubew ─────────────────────────────────────────── synced 2s ago ─╮
│                    ▄ half-block cluster name ▄                    │
│                                                                   │
│  SERVICES (3) · 1 deploying ───────────────────────────────────── │
│  ● api       v1.4.11                                     10/10  │
│  ● sdk       v1.4.11                                      2/2   │
│  ⠹ widget    v1.4.11 → v1.4.12    ━━━───────  3 new · 7 old   │
╰───────────────────────────────────────────────────────────────────╯
  j/k move  s services  r refresh  q quit
```

- The rollout bar shows updated, available pods out of desired: blue for new, yellow for the rest.
- Colors are the terminal's ANSI colors, so dark and light themes both work, as in `ghp`.
- The context `gke_<project>_<region>_<cluster>` is shortened to `<cluster>`.
- Narrow panes drop the bar first, then the banner. A list longer than the pane scrolls.

## Choosing services

`s` lists every deployment in the cluster; space toggles, enter saves. The choice is written atomically to `~/.config/kubew/config.yaml` as `namespace/name`. Without a config file, `api`, `sdk` and `widget` in `default` are tracked. A tracked deployment missing from the cluster shows as muted "not found".

## Errors

If `kubectl` fails or is missing, keep the last data, show the error in the key bar and let the "synced" age grow. Stale rows are dimmed so they are not read as current.

## Constraints

Go 1.27, Charm libraries at their latest stable versions from `charm.land`, and the rules in `AGENTS.md`. Parsing and state rules are table-tested against JSON fixtures; tests never call a real cluster.

## Left to the builder

Package layout, exact spacing, spinner frames, and copying `ghp`'s frame and banner code.
