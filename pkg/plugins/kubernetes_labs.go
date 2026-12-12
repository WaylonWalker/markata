package plugins

import (
	"embed"
	"errors"
	"fmt"
	"html"
	"io"
	"path/filepath"
	"reflect"
	"regexp"
	"strings"

	"github.com/WaylonWalker/markata/pkg/lifecycle"

	"gopkg.in/yaml.v3"
)

const (
	kubernetesLabHook = "experimental_kubernetes_labs"
	labClusterKind    = "cluster"
	labActionKind     = "action"
	labTopologyKind   = "topology"
	labPodLabel       = "web"
)

var (
	labBlockPattern = regexp.MustCompile(`(?s)<pre><code class="language-k8s-(cluster|view|topology|action)">(.*?)</code></pre>`)
	labClusterName  = regexp.MustCompile(`^[a-z][a-z0-9-]{0,31}$`)

	//go:embed kubernetes_lab_assets
	labAssets embed.FS

	//go:embed kubernetes_lab_fixtures.json
	labFixtureJSON []byte
)

type kubernetesLabsPlugin struct {
	hasComponents bool
}

func (*kubernetesLabsPlugin) Name() string { return kubernetesLabHook }

func (*kubernetesLabsPlugin) Priority(stage lifecycle.Stage) int {
	if stage == lifecycle.StageRender {
		return lifecycle.PriorityLate - 1 // Between render_markdown and templates.
	}
	return lifecycle.PriorityDefault
}

func (*kubernetesLabsPlugin) CriticalStageErrors(stage lifecycle.Stage) bool {
	return stage == lifecycle.StageRender || stage == lifecycle.StageWrite
}

func (p *kubernetesLabsPlugin) Render(m *lifecycle.Manager) error {
	p.hasComponents = false
	for _, post := range m.Posts() {
		if post.Skip || !strings.Contains(post.ArticleHTML, "language-k8s-") {
			continue
		}
		body, live, err := renderLabFences(post.ArticleHTML)
		if err != nil {
			return fmt.Errorf("post %s: %w", post.Path, err)
		}
		post.ArticleHTML = body
		post.Set("has_kubernetes_lab", live)
		p.hasComponents = p.hasComponents || live
	}
	return nil
}

func (p *kubernetesLabsPlugin) Write(m *lifecycle.Manager) error {
	if !p.hasComponents {
		return nil
	}
	output := m.Config().OutputDir
	root, err := openOutputRoot(output)
	if err != nil {
		return err
	}
	defer root.Close()
	entries, err := labAssets.ReadDir("kubernetes_lab_assets")
	if err != nil {
		return err
	}
	for _, entry := range entries {
		data, err := labAssets.ReadFile("kubernetes_lab_assets/" + entry.Name())
		if err != nil {
			return err
		}
		path := filepath.Join(output, "assets", "kubernetes-lab", entry.Name())
		if err := writeOutputFileAtomic(root, output, path, data); err != nil {
			return fmt.Errorf("write lab asset %s: %w", path, err)
		}
	}
	return nil
}

type labFence struct {
	kind, cluster, fixture, title, operation string
}

func parseLabFence(kind, body string) (labFence, error) {
	f := labFence{kind: kind}
	if len(body) > 8192 {
		return f, errors.New("lab fence exceeds 8 KiB")
	}
	decoder := yaml.NewDecoder(strings.NewReader(body))
	decoder.KnownFields(true)
	switch kind {
	case labClusterKind:
		var def struct{ Name, Fixture string }
		if err := decoder.Decode(&def); err != nil {
			return f, err
		}
		f.cluster, f.fixture = def.Name, def.Fixture
		if f.fixture == "" {
			fixture, err := matchInlineFixture(decoder)
			if err != nil {
				return f, err
			}
			f.fixture = fixture
		}
		if f.fixture != "selector-match" && f.fixture != "selector-mismatch" {
			return f, errors.New("expected selector-match or selector-mismatch fixture")
		}
	case "view", labTopologyKind:
		var view struct{ Cluster, Title string }
		if err := decoder.Decode(&view); err != nil {
			return f, err
		}
		f.cluster, f.title = view.Cluster, view.Title
		if f.title == "" {
			if kind == labTopologyKind {
				f.title = "Cluster topology"
			} else {
				f.title = "Service endpoints"
			}
		}
	case labActionKind:
		var action struct{ Cluster, Operation string }
		if err := decoder.Decode(&action); err != nil {
			return f, err
		}
		f.cluster, f.operation = action.Cluster, action.Operation
		if f.operation != "request" && f.operation != "repair-selector" {
			return f, errors.New("expected request or repair-selector operation")
		}
	}
	if !labClusterName.MatchString(f.cluster) {
		return f, errors.New("invalid cluster name")
	}
	var trailing yaml.Node
	if err := decoder.Decode(&trailing); !errors.Is(err, io.EOF) {
		return f, errors.New("unexpected trailing YAML document")
	}
	return f, nil
}

// Match only the adapter's compiled fixtures. Never pass manifest data to JavaScript.
func matchInlineFixture(decoder *yaml.Decoder) (string, error) {
	var resources [2]any
	for i := range resources {
		if err := decoder.Decode(&resources[i]); err != nil {
			return "", errors.New("expected the fixed Deployment and Service documents")
		}
	}
	var fixtures map[string][2]any
	if err := yaml.Unmarshal(labFixtureJSON, &fixtures); err != nil {
		return "", err
	}
	for name, fixture := range fixtures {
		if reflect.DeepEqual(resources, fixture) {
			return name, nil
		}
	}
	return "", errors.New("inline manifests differ from the fixed selector fixtures")
}

func renderLabFences(body string) (rendered string, live bool, err error) {
	matches := labBlockPattern.FindAllStringSubmatchIndex(body, -1)
	if len(matches) == 0 {
		return body, false, nil
	}
	defs := make(map[string]string)
	fences := make([]labFence, 0, len(matches))
	for i, match := range matches {
		kind := body[match[2]:match[3]]
		f, err := parseLabFence(kind, html.UnescapeString(body[match[4]:match[5]]))
		if err != nil {
			return "", false, fmt.Errorf("k8s-%s fence %d: %w", kind, i+1, err)
		}
		if kind == labClusterKind {
			if _, exists := defs[f.cluster]; exists {
				return "", false, fmt.Errorf("fence %d: duplicate cluster %q", i+1, f.cluster)
			}
			if len(defs) == 2 {
				return "", false, fmt.Errorf("fence %d: maximum two clusters per page", i+1)
			}
			defs[f.cluster] = f.fixture
		}
		fences = append(fences, f)
	}
	startControls := make(map[string]bool)
	referenced := make(map[string]bool)
	for i, f := range fences {
		if f.kind == labClusterKind {
			continue
		}
		if _, ok := defs[f.cluster]; !ok {
			return "", false, fmt.Errorf("k8s-%s fence %d: unknown cluster %q", f.kind, i+1, f.cluster)
		}
		referenced[f.cluster] = true
		if f.kind == "view" || f.kind == labTopologyKind {
			startControls[f.cluster] = true
		}
	}
	for i, f := range fences {
		if f.kind == labActionKind && !startControls[f.cluster] {
			return "", false, fmt.Errorf("k8s-action fence %d: cluster %q needs a k8s-view or k8s-topology fence to start it", i+1, f.cluster)
		}
	}
	for i, f := range fences {
		if f.kind == labClusterKind && !referenced[f.cluster] {
			return "", false, fmt.Errorf("k8s-cluster fence %d: cluster %q is not referenced by a view or action", i+1, f.cluster)
		}
	}

	var out strings.Builder
	last := 0
	for i, f := range fences {
		out.WriteString(body[last:matches[i][0]])
		last = matches[i][1]
		if f.kind == labClusterKind {
			continue
		}
		fixture := defs[f.cluster]
		out.WriteString(f.component(fixture))
	}
	out.WriteString(body[last:])
	return out.String(), len(fences) > len(defs), nil
}

func (f labFence) component(fixture string) string {
	attrs := fmt.Sprintf(`data-cluster=%q data-fixture=%q`, f.cluster, fixture)
	if f.kind == labActionKind {
		label := "Send simulated request"
		fallback := "The simulated request uses the web Service’s NodePort."
		if f.operation == "repair-selector" {
			label = "Repair Service selector"
			fallback = "The repair sets the Service selector to app: web."
		}
		return fmt.Sprintf(`<markata-k8s-action %s data-operation=%q><span data-control=%q aria-disabled="true">%s</span> <span data-reason>Interactive controls require JavaScript.</span> <output></output></markata-k8s-action>`, attrs, f.operation, label, fallback)
	}
	selector := labPodLabel
	routeExpectation := "Fixture expectation: app: web matches the web workload. Pod labels and per-Pod EndpointSlice targets are not exposed."
	if fixture == "selector-mismatch" {
		selector = "missing"
		routeExpectation = "Fixture expectation: app: missing matches no web Pods. Pod labels and per-Pod EndpointSlice targets are not exposed."
	}
	if f.kind == labTopologyKind {
		return fmt.Sprintf(`<markata-k8s-topology %s>
<figure class="k8s-topology">
  <figcaption>
    <small>Simulated cluster · %s</small>
    <h3>%s</h3>
    <p>Pod snapshots show the default namespace’s web workload. Requests stay inside the fixed simulation.</p>
  </figcaption>
  <div class="k8s-topology__controls">
    <span class="k8s-topology__phase" data-phase data-state="idle">Idle</span>
    <span data-control="Start cluster" data-operation="start" aria-disabled="true">Start cluster</span>
    <span data-control="Send simulated request" data-operation="request" aria-disabled="true">Send simulated request</span>
    <span data-reason>Interactive controls require JavaScript.</span>
  </div>
  <output data-topology-status role="status" aria-live="polite">Initial configuration · no cluster has been started.</output>
  <section class="k8s-topology__service">
    <h4>Service web</h4>
    <dl>
      <div><dt>Fixture port mapping</dt><dd>NodePort · 80 → 8080 · 31003</dd></div>
      <div><dt>Selector</dt><dd data-selector>app: %s</dd></div>
      <div><dt>Ready endpoints</dt><dd data-count>Not observed</dd></div>
    </dl>
  </section>
  <p class="k8s-topology__last-success">Last successful request: <span data-last-success>Unsent</span></p>
  <p class="k8s-topology__route" data-route>%s</p>
  <div class="k8s-topology__nodes" data-nodes><p>Pod placement appears after the cluster starts.</p></div>
</figure>
</markata-k8s-topology>`, attrs, f.cluster, html.EscapeString(f.title), selector, html.EscapeString(routeExpectation))
	}
	return fmt.Sprintf(`<markata-k8s-view %s><figure><figcaption><small>Simulated cluster · %s</small><strong>%s</strong></figcaption><dl><div><dt>Service selector</dt><dd data-selector>app: %s</dd></div><div><dt>Ready endpoints</dt><dd data-count>—</dd></div><div><dt>Latest request</dt><dd data-result data-state="unsent">Unsent</dd></div><div><dt>Last successful request</dt><dd data-last-success>Unsent</dd></div></dl><span data-control="Start cluster"></span> <output>Initial configuration</output></figure></markata-k8s-view>`, attrs, f.cluster, html.EscapeString(f.title), selector)
}
