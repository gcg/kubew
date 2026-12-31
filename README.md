# kubew

A terminal pane that shows which version each of your Kubernetes deployments is running, on how many pods, how long ago that version went out, and whether it is deploying right now.

![kubew watching a rollout](docs/screenshots/tui-dark.png)

## Requirements

`kubectl`, logged in to your cluster. kubew uses the current context and only reads from it.

## Install

With Homebrew (macOS and Linux):

```sh
brew install gcg/tap/kubew
```

Or download a binary from [GitHub Releases](https://github.com/gcg/kubew/releases), or use Go:

```sh
go install github.com/gcg/kubew/cmd/kubew@latest
```

Or from a checkout: `make install`.

## Use

Run `kubew`. On the first launch it asks which services to track. It refreshes every 3 seconds.

| Key | Action |
|---|---|
| `j` / `k` | move |
| `s` | choose which services to track (`space` toggles, `enter` saves, `esc` cancels) |
| `r` | refresh now |
| `q` | quit |

## Colors

| Look | Meaning |
|---|---|
| green `●` | stable |
| yellow spinner | deploying: the service and the outgoing version |
| blue | the incoming version |
| red `✖` | rollout failed, no pods available, or pods missing for over a minute |
| grey `○` | scaled to zero, or not found in the cluster |

If `kubectl` fails, the last data stays on screen, dimmed, with the error at the bottom. Data more than 18 seconds old is dimmed too.

The last column, at the right edge of the pane, is the age of the current version's ReplicaSet. A restart starts it over; a rollback to an earlier ReplicaSet shows when that one was first created.

A faint line separates the services, in a shade close to your terminal's background. Terminals that don't report their background color show no lines.

Versions longer than 20 characters are cut in the middle, keeping the start and the last 8: `preview_fix…e2c837a9`.

In panes 110 columns or wider, a rollout also shows a progress bar.

When the rows don't fit the pane, all of them get more compact together: the bar goes first, then ages shorten (`14m`), then versions are cut further (down to 12 characters), then ages are hidden. Only if that is still too wide does a rollout put its pods on a second line.

## Configuration

`~/.config/kubew/config.yaml`, written by the `s` screen:

```yaml
services:
  - default/web
  - default/auth
```
