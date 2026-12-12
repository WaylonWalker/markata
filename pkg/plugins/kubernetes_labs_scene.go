package plugins

import (
	"errors"
	"fmt"
	"html"
	"strings"

	"gopkg.in/yaml.v3"
)

const (
	labSceneLifecycle = "lifecycle"
	labSceneTraffic   = "traffic"
	labSceneProbe     = "probe"
)

// Each scene shows an exact excerpt of the adapter's readiness-probe fixture.
// TestKubernetesLab_SceneYAMLMatchesFixture compares these to the generated fixture JSON.
const (
	labSceneDeploymentYAML = `apiVersion: apps/v1
kind: Deployment
metadata:
  name: web
spec:
  replicas: 1
  selector:
    matchLabels:
      app: web
  template:
    metadata:
      labels:
        app: web
    spec:
      containers:
        - name: web
          image: markata/http:1.0
          readinessProbe:
            httpGet:
              path: /readyz
              port: 8080
            periodSeconds: 1
            failureThreshold: 1`
	labSceneServiceYAML = `apiVersion: v1
kind: Service
metadata:
  name: web
spec:
  type: NodePort
  selector:
    app: web
  ports:
    - port: 80
      targetPort: 8080
      nodePort: 31003`
	labSceneProbeYAML = `readinessProbe:
  httpGet:
    path: /readyz
    port: 8080
  periodSeconds: 1
  failureThreshold: 1`
)

type labSceneSpec struct {
	question, yamlLabel, yaml string
	highlight                 func(line string, index int) bool
}

var labSceneSpecs = map[string]labSceneSpec{
	labSceneLifecycle: {
		question:  "What happens between Running and Ready?",
		yamlLabel: "Deployment web",
		yaml:      labSceneDeploymentYAML,
		highlight: func(_ string, index int) bool { return index >= 17 },
	},
	labSceneTraffic: {
		question:  "Which Pod answers each request?",
		yamlLabel: "Service web",
		yaml:      labSceneServiceYAML,
		highlight: func(line string, _ int) bool {
			return strings.Contains(line, "selector") || strings.Contains(line, "app: web") || strings.Contains(line, "nodePort")
		},
	},
	labSceneProbe: {
		question:  "What happens to traffic when readiness fails?",
		yamlLabel: "Deployment web · container web",
		yaml:      labSceneProbeYAML,
		highlight: func(line string, _ int) bool { return strings.Contains(line, "/readyz") },
	},
}

func parseLabScene(decoder *yaml.Decoder) (labFence, error) {
	var scene struct{ Cluster, Moment, Title string }
	if err := decoder.Decode(&scene); err != nil {
		return labFence{}, err
	}
	f := labFence{kind: labSceneKind, cluster: scene.Cluster, moment: scene.Moment, title: scene.Title}
	spec, ok := labSceneSpecs[f.moment]
	if !ok {
		return labFence{}, errors.New("scene moment must be lifecycle, traffic, or probe")
	}
	if f.title == "" {
		f.title = spec.question
	}
	return f, nil
}

// A scene cluster is one continuous story. It cannot also be a readiness comparison lane.
func validateSceneClusters(fences []labFence) error {
	scenes := make(map[string]bool)
	for i := range fences {
		if fences[i].kind == labSceneKind {
			scenes[fences[i].cluster] = true
		}
	}
	for i := range fences {
		f := &fences[i]
		if f.kind == labReadinessKind && (scenes[f.baseline] || scenes[f.probe]) {
			return fmt.Errorf("k8s-readiness fence %d: a k8s-scene cluster cannot also be a readiness lane", i+1)
		}
	}
	return nil
}

func (f labFence) sceneComponent(attrs string) string {
	spec := labSceneSpecs[f.moment]
	var stage, readout, tape, controls, fallback string
	switch f.moment {
	case labSceneLifecycle:
		stage = `<div class="k8s-scene__stage k8s-scene__stage--lifecycle" data-stage>
      <div class="k8s-scene__dock" data-dock>` + labScenePod(true) + `</div>
      <div class="k8s-scene__nodes" data-nodes aria-label="Simulated nodes"><div class="k8s-scene__node" data-node-slot><span>node</span></div><div class="k8s-scene__node" data-node-slot><span>node</span></div><div class="k8s-scene__node" data-node-slot><span>node</span></div></div>
    </div>`
		readout = labSceneReadout(false)
		controls = `<span data-control="Start the cluster" data-operation="start" aria-disabled="true">Start the cluster</span><span data-control="Start over" data-operation="restart" aria-disabled="true" hidden>Start over</span>`
		fallback = `<li>Pod object observed, no phase reported yet</li><li>Phase Pending, assigned to a node</li><li>Phase Running, Ready condition False</li><li>Ready condition True</li><li>EndpointSlice lists 1 ready endpoint</li>`
	default:
		stage = `<div class="k8s-scene__stage k8s-scene__stage--route" data-stage>
      <div class="k8s-scene__actor k8s-scene__client" data-actor="client"><span class="k8s-scene__kind">Client</span><span class="k8s-scene__detail">GET :31003</span></div>
      <div class="k8s-scene__actor k8s-scene__service" data-actor="service"><span class="k8s-scene__kind">Service</span><span class="k8s-scene__name">web</span><span class="k8s-scene__detail" data-endpoint-label>Ready endpoints: not observed</span></div>
      <div class="k8s-scene__actor k8s-scene__target" data-actor="pod">` + labScenePod(false) + `</div>
    </div>`
		readout = labSceneReadout(true)
		tape = `<div class="k8s-scene__tape" data-tape>
      <div class="k8s-scene__tape-track" data-tape-track><p class="k8s-scene__tape-empty">Requests appear here over time.</p></div>
      <p class="k8s-scene__legend"><span data-key="ok">Answered</span><span data-key="refused">Refused</span><span data-key="observed">Observed change</span>` + labSceneProbeLegend(f.moment) + `</p>
    </div>`
		controls = `<span data-control="Start the cluster" data-operation="start" aria-disabled="true">Start the cluster</span><span data-control="Send traffic" data-operation="traffic" aria-disabled="true">Send traffic</span>`
		if f.moment == labSceneProbe {
			controls += `<span data-control="Fail readiness probe" data-operation="fail-readiness" aria-disabled="true">Fail readiness probe</span><span data-control="Restore readiness probe" data-operation="restore-readiness" aria-disabled="true" hidden>Restore readiness probe</span>`
			fallback = `<li>Readiness input changes to HTTP 503</li><li>Requests already in flight can still be answered</li><li>Ready condition False; Pod stays Running with 0 restarts</li><li>EndpointSlice lists 0 ready endpoints</li><li>Requests are refused (ECONNREFUSED)</li><li>Readiness input returns to HTTP 200</li><li>Ready condition True; EndpointSlice lists the same Pod again</li><li>Requests return HTTP 200 from the same Pod UID</li>`
		} else {
			fallback = `<li>Before the Pod is Ready, requests are refused (ECONNREFUSED)</li><li>After it is Ready, requests return HTTP 200</li><li>The response names the Pod that answered</li>`
		}
		controls += `<span data-control="Start over" data-operation="restart" aria-disabled="true" hidden>Start over</span>`
	}
	return fmt.Sprintf(`<markata-k8s-scene %s data-moment=%q>
<figure class="k8s-scene" data-moment=%q data-state="static">
  <div class="k8s-scene__main">
    <figcaption class="k8s-scene__head">
      <h3 class="k8s-scene__question">%s</h3>
      <p class="k8s-scene__sim">Simulated in your browser · cluster <code>%s</code></p>
    </figcaption>
    %s
    %s
    %s
    <div class="k8s-scene__controls" data-controls>%s</div>
    <p class="k8s-scene__status" data-status role="status" aria-live="polite">JavaScript is required to run this simulation. The recorded sequence below comes from the same fixed fixture.</p>
    <details class="k8s-scene__evidence" data-evidence open><summary>Observed evidence</summary>
      <ol class="k8s-scene__ledger" data-ledger>%s</ol>
      <p class="k8s-scene__ledger-note" data-ledger-note>Recorded sequence, not a live cluster.</p>
    </details>
  </div>
  <aside class="k8s-scene__yaml" aria-label="Fixture YAML">
    <p class="k8s-scene__yaml-label">%s <span>fixed fixture</span></p>
    <pre tabindex="0"><code>%s</code></pre>
  </aside>
</figure>
</markata-k8s-scene>`, attrs, f.moment, f.moment, html.EscapeString(f.title), html.EscapeString(f.cluster),
		stage, readout, tape, controls, fallback, html.EscapeString(spec.yamlLabel), labSceneYAMLLines(spec))
}

func labScenePod(lifecycle bool) string {
	size := "k8s-pod--compact"
	if lifecycle {
		size = "k8s-pod--large"
	}
	return `<div class="k8s-pod ` + size + `" data-pod data-phase="none" data-ready="false">
        <p class="k8s-pod__head"><span class="k8s-pod__kind">Pod</span> <span class="k8s-pod__name" data-pod-name>web</span></p>
        <ol class="k8s-pod__rail" aria-label="Pod phase and Ready condition"><li data-step="Pending">Pending</li><li data-step="Running">Running</li><li data-step="Ready" class="k8s-pod__lamp">Ready</li></ol>
        <p class="k8s-pod__meta" data-pod-meta>Not observed</p>
      </div>`
}

func labSceneReadout(requests bool) string {
	last := ""
	if requests {
		last = `<div><dt>Last request</dt><dd data-readout="request">Not sent</dd></div>`
	}
	return `<dl class="k8s-scene__readout"><div><dt>Phase</dt><dd data-readout="phase">Not observed</dd></div><div><dt>Ready</dt><dd data-readout="ready">Not observed</dd></div><div><dt>Endpoints</dt><dd data-readout="endpoints">Not observed</dd></div>` + last + `</dl>`
}

func labSceneProbeLegend(moment string) string {
	if moment != labSceneProbe {
		return ""
	}
	return `<span data-key="input">Probe input</span>`
}

func labSceneYAMLLines(spec labSceneSpec) string {
	lines := strings.Split(spec.yaml, "\n")
	var out strings.Builder
	for i, line := range lines {
		if i > 0 {
			out.WriteByte('\n')
		}
		attr := ""
		if spec.highlight(line, i) {
			attr = " data-hl"
		}
		fmt.Fprintf(&out, `<span class="k8s-scene__line"%s>%s</span>`, attr, html.EscapeString(line))
	}
	return out.String()
}
