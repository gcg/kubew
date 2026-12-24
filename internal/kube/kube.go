// Package kube reads the cluster through kubectl. It is the only package that runs processes.
package kube

import (
	"context"
	"errors"
	"fmt"
	"os/exec"
	"strings"
	"time"

	"github.com/gcg/kubew/internal/deploy"
)

// Runner runs kubectl and returns its stdout.
type Runner func(ctx context.Context, args ...string) ([]byte, error)

// Exec is the real Runner. Its error carries the last line kubectl wrote to stderr:
// earlier lines are usually warnings and client log noise.
func Exec(ctx context.Context, args ...string) ([]byte, error) {
	cmd := exec.CommandContext(ctx, "kubectl", args...)
	// Credential plugins inherit the pipes and can outlive a killed kubectl.
	cmd.WaitDelay = 2 * time.Second
	out, err := cmd.Output()
	if ctx.Err() != nil {
		return nil, errors.New("kubectl: timed out")
	}
	if err == nil || errors.Is(err, exec.ErrWaitDelay) {
		return out, nil
	}
	var exit *exec.ExitError
	if errors.As(err, &exit) {
		if msg := strings.TrimSpace(string(exit.Stderr)); msg != "" {
			return nil, fmt.Errorf("kubectl: %s", msg[strings.LastIndex(msg, "\n")+1:])
		}
	}
	return nil, fmt.Errorf("kubectl: %w", err)
}

type Snapshot struct {
	Context     string
	Deployments []deploy.Deployment
}

// Fetch lists deployments on the current context. The context is pinned for the
// list call, so a switch in between cannot mix two clusters.
func Fetch(ctx context.Context, run Runner) (Snapshot, error) {
	out, err := run(ctx, "config", "current-context")
	if err != nil {
		return Snapshot{}, err
	}
	current := strings.TrimSpace(string(out))
	out, err = run(ctx, "--context", current, "get", "deployments,replicasets", "-A", "-o", "json", "--request-timeout=10s")
	if err != nil {
		return Snapshot{}, err
	}
	deployments, err := deploy.Parse(out)
	if err != nil {
		return Snapshot{}, err
	}
	return Snapshot{Context: current, Deployments: deployments}, nil
}

// ShortContext turns gke_<project>_<region>_<cluster> into <cluster>.
func ShortContext(name string) string {
	if parts := strings.SplitN(name, "_", 4); len(parts) == 4 && parts[0] == "gke" {
		return parts[3]
	}
	return name
}
