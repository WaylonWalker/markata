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
	labSceneNodeLoss  = "node-loss"
	labSceneNodeLanes = 3
)

// Each scene shows an excerpt of the adapter's readiness-pair fixture, with the
// full manifest one disclosure away. TestKubernetesLab_SceneYAMLMatchesFixture
// compares the manifests to the generated fixture JSON and each excerpt to them.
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
            initialDelaySeconds: 3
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
	labSceneLifecycleYAML = `spec:
  replicas: 2
  template:
    spec:
      containers:
        - name: web
          readinessProbe:
            httpGet:
              path: /readyz
              port: 8080
            initialDelaySeconds: 3
            periodSeconds: 1`
	labSceneTrafficYAML = `spec:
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
  initialDelaySeconds: 3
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
	question, yamlLabel, excerpt, full string
	highlight                          func(line string) bool
}

func labSceneHighlight(words ...string) func(string) bool {
	return func(line string) bool {
		for _, word := range words {
			if strings.Contains(line, word) {
				return true
			}
		}
		return false
	}
}

var labSceneSpecs = map[string]labSceneSpec{
	labSceneNodeLoss: {
		question: "Where do new Pods land when a node is lost?", yamlLabel: "Deployment web · native replacement",
		excerpt: labSceneCompareYAML, full: labSceneDeploymentYAML,
		highlight: labSceneHighlight("replicas:", "readinessProbe:"),
	},
	labSceneLifecycle: {
		question: "What happens between Running and Ready?", yamlLabel: "Deployment web",
		excerpt: labSceneLifecycleYAML, full: labSceneDeploymentYAML,
		highlight: labSceneHighlight("replicas:", "readinessProbe:", "initialDelaySeconds", "periodSeconds"),
	},
	labSceneTraffic: {
		question: "Which Pod answers each request?", yamlLabel: "Service web",
		excerpt: labSceneTrafficYAML, full: labSceneServiceYAML,
		highlight: labSceneHighlight("selector:", "app: web", "nodePort"),
	},
	labSceneProbe: {
		question: "What happens to traffic when one probe fails?", yamlLabel: "Deployment web · container web",
		excerpt: labSceneProbeYAML, full: labSceneDeploymentYAML,
		highlight: labSceneHighlight("/readyz", "periodSeconds", "failureThreshold"),
	},
	labSceneCompare: {
		question: "Same traffic, two clusters: what changes?", yamlLabel: "Deployment web · identical in both clusters",
		excerpt: labSceneCompareYAML, full: labSceneDeploymentYAML,
		highlight: labSceneHighlight("replicas:", "readinessProbe:"),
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
		return labFence{}, errors.New("scene moment must be lifecycle, traffic, probe, compare, or node-loss")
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
	var body, controls, fallback, subtitle string
	switch f.moment {
	case labSceneNodeLoss:
		subtitle = `<p class="k8s-scene__sim">Simulated node loss. Markata stops the server, removes its Node, then explicitly evicts workload Pods. This is a teaching action, not native node-controller eviction.</p>`
		body = labSceneRouteStage(false) + labSceneTape()
		controls = labSceneControl("Start the cluster", "start", false) + labSceneControl("Send traffic", "traffic", false) +
			labSceneControl("Take node-2 down", "lose-node-2", false) + labSceneControl("Take node-3 down", "lose-node-3", false) +
			labSceneControl("Restore lost node", "restore-node", true)
		fallback = `<li>Two Ready Pods occupy observed node lanes</li><li>The reader stops a non-control-plane simulated server</li><li>Markata removes the Node API object to exclude scheduling</li><li>Markata teaching eviction explicitly deletes affected workload Pods</li><li>The native ReplicaSet creates new Pod UIDs and the scheduler places them on remaining Nodes</li><li>Ready replacements enter the EndpointSlice; subsequent requests name the answering Pod</li><li>Restore boots the node again without moving existing Pods back</li>`
	case labSceneLifecycle:
		subtitle = `<p class="k8s-scene__sim">Simulated in your browser. Every step on this page comes from the engine.</p>`
		body = labSceneLifecycleStage()
		controls = labSceneControl("Start the cluster", "start", false)
		fallback = `<li>Two Pod objects observed, no phase reported yet</li><li>The scheduler assigns each Pod to a node; phase Pending</li><li>Phase Running, Ready condition False for about 3 seconds</li><li>The kubelet's first readiness probe returns HTTP 200</li><li>Ready condition True</li><li>EndpointSlice lists 2 ready endpoints</li>`
	case labSceneCompare:
		subtitle = fmt.Sprintf(`<p class="k8s-scene__sim">Two independent simulated clusters: <code>%s</code> and <code>%s</code>.</p>`, html.EscapeString(f.baseline), html.EscapeString(f.cluster))
		body = `<div class="k8s-scene__compare">` +
			labSceneLane("baseline", f.baseline, "Both probes passing", false) +
			labSceneLane("probe", f.cluster, "One probe failing", true) + `</div>` + labSceneTape()
		controls = labSceneControl("Start both clusters", "start", false) + labSceneControl("Send the same traffic to both", "traffic", false) +
			labSceneControl("Fail Pod B's probe (right)", "fail-readiness", false) + labSceneControl("Restore Pod B's probe (right)", "restore-readiness", true)
		fallback = `<li>Both clusters receive requests on the same schedule</li><li>Left: Pod A and Pod B stay Ready and answer in turn</li><li>Right: Pod B's readiness probe returns HTTP 503</li><li>Right: Pod B leaves the EndpointSlice and stops answering</li><li>Right: Pod A answers every request; none are refused</li>`
	default:
		failing := f.moment == labSceneProbe
		body = labSceneRouteStage(failing) + labSceneTape()
		controls = labSceneControl("Start the cluster", "start", false) + labSceneControl("Send traffic", "traffic", false)
		if failing {
			fallback = `<li>Pod A and Pod B are Ready; requests alternate between them</li><li>Pod B's readiness input changes to HTTP 503</li><li>Requests can still reach Pod B until its next probe</li><li>The kubelet's probe returns HTTP 503; Pod B's Ready condition is False</li><li>EndpointSlice lists 1 ready endpoint</li><li>Pod A answers every request; Pod B stays Running with 0 restarts</li><li>After restore, the same Pod B returns to the EndpointSlice</li>`
		} else {
			fallback = `<li>Before the Pods are Ready, requests are refused (ECONNREFUSED)</li><li>After both are Ready, requests return HTTP 200</li><li>Each response names the Pod that answered; Pod A and Pod B take turns</li>`
		}
	}
	controls += labSceneControl("Start over", "restart", true)
	extra := ""
	if f.moment == labSceneCompare {
		extra = fmt.Sprintf(` data-baseline=%q`, f.baseline)
	}
	return fmt.Sprintf(`<markata-k8s-scene %s data-moment=%q%s>
<figure class="k8s-scene" data-moment=%q data-state="static">
  <div class="k8s-scene__main">
    <figcaption class="k8s-scene__head">
      <h3 class="k8s-scene__question">%s</h3>
      %s
      <p class="k8s-scene__status" data-status role="status" aria-live="polite">JavaScript is required to run this simulation. The diagram and the sequence below are recorded from the same fixed workload.</p>
    </figcaption>
    %s
    <div class="k8s-scene__controls" data-controls>%s</div>
    <details class="k8s-scene__evidence" data-evidence open><summary>Observed evidence</summary>
      <ol class="k8s-scene__ledger" data-ledger>%s</ol>
      <p class="k8s-scene__ledger-note" data-ledger-note>Recorded sequence, not a live cluster.</p>
    </details>
  </div>
  <details class="k8s-scene__yaml" data-yaml open>
    <summary><span class="k8s-scene__yaml-title">YAML</span> <span class="k8s-scene__yaml-label">%s</span></summary>
    <pre tabindex="0"><code>%s</code></pre>
    <details class="k8s-scene__manifest"><summary>Full manifest</summary><pre tabindex="0"><code>%s</code></pre></details>
  </details>
</figure>
</markata-k8s-scene>`, attrs, f.moment, extra, f.moment, html.EscapeString(f.title), subtitle,
		body, controls, fallback, html.EscapeString(spec.yamlLabel), labSceneYAMLLines(spec.excerpt, spec.highlight), html.EscapeString(spec.full))
}

func labSceneControl(label, operation string, hidden bool) string {
	attr := ""
	if hidden {
		attr = " hidden"
	}
	return fmt.Sprintf(`<span data-control=%q data-operation=%q aria-disabled="true"%s>%s</span>`, label, operation, attr, label)
}

// Static lanes show the recorded shape; scripts relabel them from observed
// node names and collapse lanes that hold no Pod.
func labSceneNodes(pods []string) string {
	var out strings.Builder
	out.WriteString(`<div class="k8s-scene__nodes" data-nodes>`)
	for i := 0; i < labSceneNodeLanes; i++ {
		pod, empty := "", ` data-empty`
		if i < len(pods) {
			pod, empty = pods[i], ""
		}
		fmt.Fprintf(&out, `<section class="k8s-scene__node" data-node-slot%s><p class="k8s-scene__node-head"><span class="k8s-scene__node-name">node</span> <span class="k8s-scene__kubelet" data-kubelet>kubelet</span></p><div class="k8s-scene__lane-pods" data-lane-pods>%s</div></section>`, empty, pod)
	}
	out.WriteString(`</div>`)
	return out.String()
}

func labSceneStaticPod(label string, ready bool) string {
	lamp := "Ready"
	if !ready {
		lamp = "Not Ready"
	}
	return `<article class="k8s-pod" data-static data-pod-label="` + label + `" data-phase="Running" data-ready="` + strconv.FormatBool(ready) + `"><p class="k8s-pod__head"><span class="k8s-pod__badge" aria-hidden="true">` + label + `</span> <span class="k8s-pod__name">Pod ` + label + `</span> <span class="k8s-pod__lamp">` + lamp + `</span></p></article>`
}

func labSceneLifecycleStage() string {
	return `<div class="k8s-scene__stage k8s-scene__stage--lifecycle" data-stage>
      <p class="k8s-scene__stat"><span class="k8s-scene__count" data-endpoint-count>2</span> <span data-endpoint-label>ready endpoints</span></p>
      <div class="k8s-scene__dock" data-dock><p class="k8s-scene__node-head"><span class="k8s-scene__node-name">Unscheduled</span></p><div class="k8s-scene__lane-pods" data-lane-pods></div></div>
      ` + labSceneNodes([]string{labSceneStaticPod("A", true), labSceneStaticPod("B", true)}) + `
    </div>`
}

func labSceneRouteStage(failing bool) string {
	count := "2"
	if failing {
		count = "1"
	}
	return `<div class="k8s-scene__stage k8s-scene__stage--route" data-stage>
      <div class="k8s-scene__actor k8s-scene__client" data-actor="client"><span class="k8s-scene__kind">Client</span><span class="k8s-scene__detail">GET :31003</span></div>
      <div class="k8s-scene__actor k8s-scene__service" data-actor="service"><span class="k8s-scene__kind">Service web</span><span class="k8s-scene__count" data-endpoint-count>` + count + `</span><span class="k8s-scene__detail" data-endpoint-label>ready endpoints</span></div>
      ` + labSceneNodes([]string{labSceneStaticPod("A", true), labSceneStaticPod("B", !failing)}) + `
    </div>`
}

func labSceneTape() string {
	return `<div class="k8s-scene__tape" data-tape>
      <div class="k8s-scene__tape-track" data-tape-track><p class="k8s-scene__tape-empty">Requests appear here over time, one row per answering Pod.</p></div>
      <p class="k8s-scene__tally" data-tally></p>
    </div>`
}

func labSceneLane(role, cluster, title string, failing bool) string {
	return fmt.Sprintf(`<section class="k8s-scene__lane" data-lane=%q data-cluster=%q aria-label=%q>
      <h4 class="k8s-scene__lane-head">%s</h4>
      %s
    </section>`, role, cluster, html.EscapeString(title), html.EscapeString(title), labSceneRouteStage(failing))
}

func labSceneYAMLLines(source string, highlight func(string) bool) string {
	lines := strings.Split(source, "\n")
	var out strings.Builder
	for i, line := range lines {
		if i > 0 {
			out.WriteByte('\n')
		}
		attr := ""
		if highlight(line) {
			attr = " data-hl"
		}
		fmt.Fprintf(&out, `<span class="k8s-scene__line"%s>%s</span>`, attr, html.EscapeString(line))
	}
	return out.String()
}
