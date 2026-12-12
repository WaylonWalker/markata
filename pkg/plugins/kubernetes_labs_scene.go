package plugins

import (
	"errors"
	"fmt"
	"html"
	"strconv"
	"strings"

	"gopkg.in/yaml.v3"
)

const (
	labSceneLifecycle = "lifecycle"
	labSceneTraffic   = "traffic"
	labSceneProbe     = "probe"
	labSceneCompare   = "compare"
	labSceneNodeLanes = 3
)

// Each scene shows an exact excerpt of the adapter's readiness-pair fixture.
// TestKubernetesLab_SceneYAMLMatchesFixture compares these to the generated fixture JSON.
const (
	labSceneDeploymentYAML = `apiVersion: apps/v1
kind: Deployment
metadata:
  name: web
spec:
  replicas: 2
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
	labSceneCompareYAML = `spec:
  replicas: 2
  template:
    spec:
      containers:
        - name: web
          readinessProbe:
            httpGet:
              path: /readyz
              port: 8080`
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
		highlight: func(line string, index int) bool { return strings.Contains(line, "replicas:") || index >= 17 },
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
		question:  "What happens to traffic when one probe fails?",
		yamlLabel: "Deployment web · container web",
		yaml:      labSceneProbeYAML,
		highlight: func(line string, _ int) bool { return strings.Contains(line, "/readyz") },
	},
	labSceneCompare: {
		question:  "Same traffic, two clusters: what changes?",
		yamlLabel: "Deployment web · identical in both clusters",
		yaml:      labSceneCompareYAML,
		highlight: func(line string, _ int) bool {
			return strings.Contains(line, "replicas:") || strings.Contains(line, "readinessProbe")
		},
	},
}

func parseLabScene(decoder *yaml.Decoder) (labFence, error) {
	var scene struct{ Cluster, Baseline, Moment, Title string }
	if err := decoder.Decode(&scene); err != nil {
		return labFence{}, err
	}
	f := labFence{kind: labSceneKind, cluster: scene.Cluster, baseline: scene.Baseline, moment: scene.Moment, title: scene.Title}
	spec, ok := labSceneSpecs[f.moment]
	if !ok {
		return labFence{}, errors.New("scene moment must be lifecycle, traffic, probe, or compare")
	}
	if f.moment == labSceneCompare {
		if !labClusterName.MatchString(f.baseline) {
			return labFence{}, errors.New("compare scene requires a baseline cluster name")
		}
		if f.baseline == f.cluster {
			return labFence{}, errors.New("compare scene baseline and cluster must be independent")
		}
	} else if f.baseline != "" {
		return labFence{}, errors.New("only the compare scene accepts a baseline")
	}
	if f.title == "" {
		f.title = spec.question
	}
	return f, nil
}

// Scene clusters use the two-Pod readiness fixture and belong to scenes only.
func validateSceneClusters(defs map[string]string, fences []labFence) error {
	scenes := make(map[string]bool)
	for i := range fences {
		f := &fences[i]
		if f.kind != labSceneKind {
			continue
		}
		for _, name := range []string{f.cluster, f.baseline} {
			if name == "" {
				continue
			}
			if defs[name] != labReadinessPairFixture {
				return fmt.Errorf("k8s-scene fence %d: referenced cluster %q must use the readiness-pair fixture", i+1, name)
			}
			scenes[name] = true
		}
	}
	for i := range fences {
		f := &fences[i]
		switch {
		case f.kind == labReadinessKind && (scenes[f.baseline] || scenes[f.probe]):
			return fmt.Errorf("k8s-readiness fence %d: a k8s-scene cluster cannot also be a readiness lane", i+1)
		case f.kind != labSceneKind && f.kind != labClusterKind && f.kind != labReadinessKind && defs[f.cluster] == labReadinessPairFixture:
			return fmt.Errorf("k8s-%s fence %d: readiness-pair clusters are available only to k8s-scene", f.kind, i+1)
		}
	}
	return nil
}

func (f labFence) sceneComponent(attrs string) string {
	spec := labSceneSpecs[f.moment]
	var body, controls, fallback string
	switch f.moment {
	case labSceneLifecycle:
		body = labSceneLifecycleStage() + labSceneReadout(false)
		controls = `<span data-control="Start the cluster" data-operation="start" aria-disabled="true">Start the cluster</span>`
		fallback = `<li>Two Pod objects observed, no phase reported yet</li><li>The scheduler assigns each Pod to a node; phase Pending</li><li>Phase Running, Ready condition False</li><li>The kubelet's readiness probe returns HTTP 200</li><li>Ready condition True</li><li>EndpointSlice lists 2 ready endpoints</li>`
	case labSceneCompare:
		body = `<div class="k8s-scene__compare">` +
			labSceneLane("baseline", f.baseline, "Both probes passing", "Unchanged reference", false) +
			labSceneLane("probe", f.cluster, "One probe failing", "Change one Pod's probe here", true) + `</div>`
		controls = `<span data-control="Start both clusters" data-operation="start" aria-disabled="true">Start both clusters</span><span data-control="Send the same traffic to both" data-operation="traffic" aria-disabled="true">Send the same traffic to both</span><span data-control="Fail one probe (right)" data-operation="fail-readiness" aria-disabled="true">Fail one probe (right)</span><span data-control="Restore the probe (right)" data-operation="restore-readiness" aria-disabled="true" hidden>Restore the probe (right)</span>`
		fallback = `<li>Both clusters receive requests on the same schedule</li><li>Left: both Pods stay Ready and answer requests in turn</li><li>Right: one Pod's readiness probe returns HTTP 503</li><li>Right: that Pod leaves the EndpointSlice and stops answering</li><li>Right: the other Pod answers every request; none are refused</li>`
	default:
		failing := f.moment == labSceneProbe
		body = labSceneRouteStage(failing) + labSceneReadout(true) + labSceneTape()
		controls = `<span data-control="Start the cluster" data-operation="start" aria-disabled="true">Start the cluster</span><span data-control="Send traffic" data-operation="traffic" aria-disabled="true">Send traffic</span>`
		if failing {
			fallback = `<li>Both Pods are Ready; requests alternate between them</li><li>One Pod's readiness input changes to HTTP 503</li><li>Requests can still reach that Pod until its next probe</li><li>The kubelet's probe returns HTTP 503; Ready condition False</li><li>EndpointSlice lists 1 ready endpoint</li><li>The other Pod answers every request; the failing Pod stays Running with 0 restarts</li><li>After restore, the same Pod returns to the EndpointSlice</li>`
		} else {
			fallback = `<li>Before the Pods are Ready, requests are refused (ECONNREFUSED)</li><li>After both are Ready, requests return HTTP 200</li><li>Each response names the Pod that answered; the two Pods take turns</li>`
		}
	}
	controls += `<span data-control="Start over" data-operation="restart" aria-disabled="true" hidden>Start over</span>`
	clusterLabel := html.EscapeString(f.cluster)
	extra := ""
	if f.moment == labSceneCompare {
		clusterLabel = html.EscapeString(f.baseline) + "</code> and <code>" + clusterLabel
		extra = fmt.Sprintf(` data-baseline=%q`, f.baseline)
	}
	return fmt.Sprintf(`<markata-k8s-scene %s data-moment=%q%s>
<figure class="k8s-scene" data-moment=%q data-state="static">
  <div class="k8s-scene__main">
    <figcaption class="k8s-scene__head">
      <h3 class="k8s-scene__question">%s</h3>
      <p class="k8s-scene__sim">Simulated in your browser · cluster <code>%s</code></p>
    </figcaption>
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
</markata-k8s-scene>`, attrs, f.moment, extra, f.moment, html.EscapeString(f.title), clusterLabel,
		body, controls, fallback, html.EscapeString(spec.yamlLabel), labSceneYAMLLines(spec))
}

// Static lanes show the recorded shape; scripts relabel them from observed node names.
func labSceneNodes(pods []string) string {
	var out strings.Builder
	out.WriteString(`<div class="k8s-scene__nodes" data-nodes>`)
	for i := 0; i < labSceneNodeLanes; i++ {
		pod := ""
		if i < len(pods) {
			pod = pods[i]
		}
		fmt.Fprintf(&out, `<section class="k8s-scene__node" data-node-slot><p class="k8s-scene__node-head"><span class="k8s-scene__node-name">node</span> <span class="k8s-scene__kubelet" data-kubelet>kubelet</span></p><div class="k8s-scene__lane-pods" data-lane-pods>%s</div></section>`, pod)
	}
	out.WriteString(`</div>`)
	return out.String()
}

func labSceneStaticPod(ready bool) string {
	lamp := "Ready"
	if !ready {
		lamp = "Not Ready"
	}
	return `<article class="k8s-pod" data-static data-phase="Running" data-ready="` + strconv.FormatBool(ready) + `"><p class="k8s-pod__head"><span class="k8s-pod__kind">Pod</span> <span class="k8s-pod__name">web</span></p><p class="k8s-pod__state"><span class="k8s-pod__phase">Running</span> <span class="k8s-pod__lamp">` + lamp + `</span></p></article>`
}

func labSceneLifecycleStage() string {
	return `<div class="k8s-scene__stage k8s-scene__stage--lifecycle" data-stage>
      <div class="k8s-scene__dock" data-dock><p class="k8s-scene__node-head"><span class="k8s-scene__node-name">Unscheduled</span></p><div class="k8s-scene__lane-pods" data-lane-pods></div></div>
      ` + labSceneNodes([]string{labSceneStaticPod(true), labSceneStaticPod(true)}) + `
    </div>`
}

func labSceneRouteStage(failing bool) string {
	return `<div class="k8s-scene__stage k8s-scene__stage--route" data-stage>
      <div class="k8s-scene__actor k8s-scene__client" data-actor="client"><span class="k8s-scene__kind">Client</span><span class="k8s-scene__detail">GET :31003</span></div>
      <div class="k8s-scene__actor k8s-scene__service" data-actor="service"><span class="k8s-scene__kind">Service</span><span class="k8s-scene__name">web</span><span class="k8s-scene__detail" data-endpoint-label>Endpoints not observed</span></div>
      ` + labSceneNodes([]string{labSceneStaticPod(true), labSceneStaticPod(!failing)}) + `
    </div>`
}

func labSceneReadout(requests bool) string {
	if !requests {
		return `<dl class="k8s-scene__readout"><div><dt>Ready Pods</dt><dd data-readout="ready">Not observed</dd></div><div><dt>Ready endpoints</dt><dd data-readout="endpoints">Not observed</dd></div></dl>`
	}
	return `<dl class="k8s-scene__readout"><div><dt>Ready endpoints</dt><dd data-readout="endpoints">Not observed</dd></div><div><dt>Last request</dt><dd data-readout="request">Not sent</dd></div></dl>`
}

func labSceneTape() string {
	return `<div class="k8s-scene__tape" data-tape>
      <div class="k8s-scene__tape-track" data-tape-track><p class="k8s-scene__tape-empty">Requests appear here over time, one row per answering Pod.</p></div>
      <p class="k8s-scene__legend"><span data-key="ok">Answered</span><span data-key="refused">Refused</span><span data-key="observed">Observed change</span><span data-key="input">Probe input</span></p>
    </div>`
}

func labSceneLane(role, cluster, title, note string, failing bool) string {
	return fmt.Sprintf(`<section class="k8s-scene__lane" data-lane=%q data-cluster=%q aria-label=%q>
      <header class="k8s-scene__lane-head"><h4>%s</h4><small>%s · <code>%s</code></small></header>
      %s
      %s
      %s
      <p class="k8s-scene__tally" data-tally>No traffic yet.</p>
    </section>`, role, cluster, html.EscapeString(title), html.EscapeString(title), html.EscapeString(note), html.EscapeString(cluster),
		labSceneRouteStage(failing), labSceneReadout(true), labSceneTape())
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
