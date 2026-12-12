package plugins

import (
	"errors"
	"fmt"
	"html"
	"strings"

	"gopkg.in/yaml.v3"
)

type labVolumeSpec struct {
	Name   string `yaml:"name"`
	Title  string `yaml:"title"`
	Moment string `yaml:"moment"`
}

const labVolumeBinding = "binding"

func parseLabVolume(decoder *yaml.Decoder) (labFence, error) {
	v := &labVolumeSpec{Moment: labVolumeBinding}
	if err := decoder.Decode(v); err != nil {
		return labFence{}, errors.New("invalid volume teaching fields")
	}
	if !labClusterName.MatchString(v.Name) || strings.HasSuffix(v.Name, "-") ||
		(v.Moment != labVolumeBinding && v.Moment != "persistence" && v.Moment != "fencing") {
		return labFence{}, errors.New("volume teaching fields exceed the supported subset")
	}
	if v.Title == "" {
		v.Title = map[string]string{
			labVolumeBinding: "Why is the claim still Pending?",
			"persistence":    "Do the bytes survive a new Pod UID?",
			"fencing":        "Can a second Pod attach to ReadWriteOnce?",
		}[v.Moment]
	}
	return labFence{kind: labVolumeKind, cluster: v.Name, fixture: "volume-v1", title: v.Title, volume: v}, nil
}

func (f labFence) volumeComponent() string {
	v := f.volume
	registryYAML := `apiVersion: teaching.markata.dev/v1alpha1
kind: StorageClass
name: local
capacity: 128 # UTF-8 byte-store limit, not a disk size
accessMode: ReadWriteOnce
reclaimPolicy: Retain
---
apiVersion: teaching.markata.dev/v1alpha1
kind: PersistentVolumeClaim
name: data
className: local
capacity: 64
accessMode: ReadWriteOnce
# Trusted image: markata/volume-task:1.0
# Application-level persistence, not a native volume mount`
	return fmt.Sprintf(`<markata-k8s-volume data-cluster=%q data-fixture="volume-v1" data-moment=%q>
<figure class="k8s-scene k8s-job k8s-volume">
<div class="k8s-scene__main">
<figcaption class="k8s-scene__head"><h3 class="k8s-scene__question">%s</h3>
<p class="k8s-scene__sim">Markata teaching volume · actual Pod image runs · no native mounts.</p>
<output class="k8s-scene__status">Not started.</output></figcaption>
<div class="k8s-scene__stage k8s-volume__stage">
<div class="k8s-volume__cards" data-volume-cards aria-label="Teaching claim, retained volume and native Pod">Start to observe the teaching binder.</div>
<div class="k8s-volume__evidence" data-volume-evidence aria-label="Actual Pod run sequence and SHA-256 evidence" hidden></div>
</div>
<div class="k8s-scene__controls"><span data-control="Start" data-operation="start">Start</span><span data-control="Provision class" data-operation="provision">Provision class</span><span data-control="Write with Pod A" data-operation="write">Write with Pod A</span><span data-control="Advance 1 second" data-operation="advance">Advance 1 second</span><span data-control="Replace with Pod B" data-operation="replace">Replace with Pod B</span><span data-control="Try second writer" data-operation="second-writer">Try second writer</span><span data-control="Reset" data-operation="reset">Reset</span></div>
<p class="k8s-scene__reason" data-reason>JavaScript is required. Predicted sequence: Pending → Bound; Pod A writes, is deleted, and Pod B reads the same bytes with a new UID; ReadWriteOnce refuses a second attachment. No live evidence is shown.</p>
<details class="k8s-scene__evidence"><summary>Observed evidence (latest 16 changes)</summary><ol class="k8s-scene__ledger" data-volume-history></ol></details>
</div>
<details class="k8s-scene__yaml" open><summary>YAML <span class="k8s-scene__yaml-label">Teaching registry</span></summary><pre tabindex="0"><code>%s</code></pre></details>
</figure></markata-k8s-volume>`, v.Name, v.Moment, html.EscapeString(v.Title), html.EscapeString(registryYAML))
}
