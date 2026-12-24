// Package deploy turns kubectl JSON into the state of each deployment.
package deploy

import (
	"cmp"
	"encoding/json"
	"fmt"
	"slices"
	"strconv"
	"strings"
	"time"
)

type State int

const (
	Stable State = iota
	Deploying
	Unhealthy
	Failed
	Idle
)

// missingGrace keeps autoscaling from flashing red.
const missingGrace = 60 * time.Second

type Deployment struct {
	Namespace, Name     string
	Version, OldVersion string // OldVersion is "" unless old pods remain
	Desired, Available  int
	NewPods, OldPods    int       // NewPods counts available pods of the current version
	Deployed            time.Time // when the current version's ReplicaSet was created
	rollingOut, failed  bool
}

// State reports the deployment's state; missingFor is how long pods have been missing.
func (d Deployment) State(missingFor time.Duration) State {
	switch {
	case d.failed:
		return Failed
	case d.rollingOut:
		return Deploying
	case d.Desired == 0:
		return Idle
	case d.Available == 0 || (d.Available < d.Desired && missingFor > missingGrace):
		return Unhealthy
	}
	return Stable
}

// Version is the image tag, or a short digest when there is no tag.
func Version(image string) string {
	ref, digest, pinned := strings.Cut(image, "@")
	last := ref[strings.LastIndex(ref, "/")+1:] // a registry port is not a tag
	if _, tag, ok := strings.Cut(last, ":"); ok {
		return tag
	}
	if pinned {
		return digest[:min(len(digest), len("sha256:")+12)]
	}
	return "latest"
}

type object struct {
	Kind     string
	Metadata struct {
		Name, Namespace   string
		CreationTimestamp time.Time
		Annotations       map[string]string
		OwnerReferences   []struct{ Kind, Name string }
	}
	Spec struct {
		Replicas int
		Template struct {
			Spec struct {
				Containers []struct{ Name, Image string }
			}
		}
	}
	Status struct {
		Replicas, UpdatedReplicas, AvailableReplicas int
		Conditions                                   []struct{ Type, Reason string }
	}
}

// image picks the container named name, else the first one.
func (o object) image(name string) string {
	containers := o.Spec.Template.Spec.Containers
	for _, c := range containers {
		if c.Name == name {
			return c.Image
		}
	}
	if len(containers) == 0 {
		return ""
	}
	return containers[0].Image
}

func (o object) revision() int {
	n, _ := strconv.Atoi(o.Metadata.Annotations["deployment.kubernetes.io/revision"])
	return n
}

// Parse reads `kubectl get deployments,replicasets -o json`.
func Parse(kubectlList []byte) ([]Deployment, error) {
	var in struct{ Items []object }
	if err := json.Unmarshal(kubectlList, &in); err != nil {
		return nil, fmt.Errorf("reading kubectl output: %w", err)
	}
	sets := map[string][]object{} // by namespace/owner
	for _, o := range in.Items {
		if o.Kind != "ReplicaSet" {
			continue
		}
		for _, owner := range o.Metadata.OwnerReferences {
			if owner.Kind == "Deployment" {
				key := o.Metadata.Namespace + "/" + owner.Name
				sets[key] = append(sets[key], o)
			}
		}
	}
	var out []Deployment
	for _, o := range in.Items {
		if o.Kind == "Deployment" {
			out = append(out, build(o, sets[o.Metadata.Namespace+"/"+o.Metadata.Name]))
		}
	}
	slices.SortFunc(out, func(a, b Deployment) int {
		return cmp.Or(cmp.Compare(a.Namespace, b.Namespace), cmp.Compare(a.Name, b.Name))
	})
	return out, nil
}

func build(o object, sets []object) Deployment {
	name := o.Metadata.Name
	image := o.image(name)
	d := Deployment{
		Namespace: o.Metadata.Namespace,
		Name:      name,
		Version:   Version(image),
		Desired:   o.Spec.Replicas,
		Available: o.Status.AvailableReplicas,
	}

	// Newest first, so the first match is the current set and the first old one names OldVersion.
	slices.SortFunc(sets, func(a, b object) int { return b.revision() - a.revision() })
	current := false
	for _, s := range sets {
		if !current && s.image(name) == image {
			current = true
			d.Deployed = s.Metadata.CreationTimestamp
			d.NewPods = min(s.Status.AvailableReplicas, d.Desired)
			continue
		}
		if s.Status.Replicas > 0 {
			if d.OldPods == 0 {
				d.OldVersion = Version(s.image(name))
			}
			d.OldPods += s.Status.Replicas
		}
	}

	reason := ""
	for _, c := range o.Status.Conditions {
		if c.Type == "Progressing" {
			reason = c.Reason
		}
	}
	d.failed = reason == "ProgressDeadlineExceeded"
	// Scaling leaves the reason at NewReplicaSetAvailable, so it is not a deploy.
	unfinished := reason != "NewReplicaSetAvailable" &&
		(o.Status.UpdatedReplicas < d.Desired || d.Available < d.Desired)
	d.rollingOut = !current || d.OldPods > 0 || unfinished
	return d
}
