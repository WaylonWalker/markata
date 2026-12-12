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
	kubernetesLabHook          = "experimental_kubernetes_labs"
	labClusterKind             = "cluster"
	labViewKind                = "view"
	labTopologyKind            = "topology"
	labActionKind              = "action"
	labTrafficKind             = "traffic"
	labReadinessKind           = "readiness"
	labWorkspaceKind           = "workspace"
	labYAMLKind                = "yaml"
	labKubectlKind             = "kubectl"
	labSceneKind               = "scene"
	labJobKind                 = "job"
	labCronJobKind             = "cronjob"
	labVolumeKind              = "volume"
	labReadinessFixture        = "readiness-probe"
	labReadinessPairFixture    = "readiness-pair"
	labSelectorMatchFixture    = "selector-match"
	labSelectorMismatchFixture = "selector-mismatch"
	labRepairSelectorOperation = "repair-selector"
	labPodLabel                = "web"
	labWorkspacePartAll        = "all"
)

var (
	labBlockPattern = regexp.MustCompile(`(?s)<pre><code class="language-k8s-(cluster|view|topology|action|traffic|readiness|workspace|yaml|kubectl|scene|job|cronjob|volume)">(.*?)</code></pre>`)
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
	var renderErrors []error
	for _, post := range m.Posts() {
		if post.Skip || !strings.Contains(post.ArticleHTML, "language-k8s-") {
			continue
		}
		body, live, err := renderLabFencesWithSources(post.ArticleHTML, filepath.Dir(filepath.Join(m.Config().ContentDir, post.Path)), labSourceCacheRoot(m.Config().ContentDir))
		if err != nil {
			// Prevent rejected source input from reaching other publication stages.
			post.ArticleHTML = ""
			post.Content = ""
			post.Set("has_kubernetes_lab", false)
			renderErrors = append(renderErrors, fmt.Errorf("post %s: %w", post.Path, err))
			continue
		}
		post.ArticleHTML = body
		post.Set("has_kubernetes_lab", live)
		p.hasComponents = p.hasComponents || live
	}
	return errors.Join(renderErrors...)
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
	kind, cluster, fixture, title, operation, part string
	baseline, probe, moment                        string
	job                                            *labJobSpec
	cronJob                                        *labCronJobSpec
	volume                                         *labVolumeSpec
}

func parseLabFence(kind, body, articleDir, cacheDir string) (labFence, error) {
	f := labFence{kind: kind}
	if len(body) > 8192 {
		return f, errors.New("lab fence exceeds 8 KiB")
	}
	decoder := yaml.NewDecoder(strings.NewReader(body))
	decoder.KnownFields(true)
	var err error
	switch kind {
	case labClusterKind:
		f, err = parseLabCluster(decoder, articleDir, cacheDir)
	case labViewKind, labTopologyKind:
		f, err = parseLabView(kind, decoder)
	case labActionKind:
		f, err = parseLabAction(decoder)
	case labTrafficKind:
		var traffic struct{ Cluster, Title string }
		err = decoder.Decode(&traffic)
		f = labFence{kind: kind, cluster: traffic.Cluster, title: traffic.Title}
		if f.title == "" {
			f.title = "Request traffic transcript"
		}
	case labReadinessKind:
		f, err = parseLabReadiness(decoder)
	case labSceneKind:
		f, err = parseLabScene(decoder)
	case labJobKind:
		f, err = parseLabJob(decoder)
	case labCronJobKind:
		f, err = parseLabCronJob(decoder)
	case labVolumeKind:
		f, err = parseLabVolume(decoder)
	case labWorkspaceKind:
		f, err = parseLabWorkspace(decoder)
	case labYAMLKind, labKubectlKind:
		f, err = parseLabWorkspacePart(kind, decoder)
	default:
		err = errors.New("unsupported Kubernetes lab fence")
	}
	f.kind = kind
	if err != nil {
		return f, err
	}
	if f.kind != labReadinessKind && !labClusterName.MatchString(f.cluster) {
		return f, errors.New("invalid cluster name")
	}
	var trailing yaml.Node
	if err := decoder.Decode(&trailing); !errors.Is(err, io.EOF) {
		return f, errors.New("unexpected trailing YAML document")
	}
	return f, nil
}

func parseLabWorkspace(decoder *yaml.Decoder) (labFence, error) {
	var workspace struct {
		Cluster string
		Fixture string
		Title   string
		Part    string
	}
	err := decoder.Decode(&workspace)
	f := labFence{kind: labWorkspaceKind, cluster: workspace.Cluster, fixture: workspace.Fixture, title: workspace.Title, part: workspace.Part}
	if err == nil && f.fixture != labSelectorMatchFixture {
		err = errors.New("workspace supports only the selector-match fixture")
	}
	if err == nil && f.part != "" && f.part != labWorkspacePartAll && f.part != "map" {
		err = errors.New("workspace part must be all or map")
	}
	if f.title == "" {
		f.title = "One cluster, observed together"
	}
	return f, err
}

func parseLabWorkspacePart(kind string, decoder *yaml.Decoder) (labFence, error) {
	var part struct {
		Cluster string
		Fixture string
		Title   string
	}
	err := decoder.Decode(&part)
	f := labFence{kind: kind, cluster: part.Cluster, fixture: part.Fixture, title: part.Title}
	if err == nil && f.fixture != labSelectorMatchFixture {
		err = fmt.Errorf("%s fence supports only the selector-match fixture", kind)
	}
	if f.title == "" {
		f.title = "Change the fixture YAML"
		if kind == labKubectlKind {
			f.title = "Simulated kubectl"
		}
	}
	return f, err
}

func parseLabCluster(decoder *yaml.Decoder, articleDir, cacheDir string) (labFence, error) {
	var def struct {
		Name    string         `yaml:"name"`
		Fixture string         `yaml:"fixture"`
		Source  *labSourceSpec `yaml:"source"`
	}
	if err := decoder.Decode(&def); err != nil {
		return labFence{}, errors.New("invalid cluster definition YAML")
	}
	f := labFence{kind: labClusterKind, cluster: def.Name, fixture: def.Fixture}
	if !labClusterName.MatchString(f.cluster) {
		return labFence{}, errors.New("invalid cluster name")
	}
	if def.Source != nil {
		if f.fixture != "" {
			return labFence{}, errors.New("choose fixture or source")
		}
		if articleDir == "" || cacheDir == "" {
			return labFence{}, errors.New("manifest sources require a post build context")
		}
		fixture, err := resolveLabSource(*def.Source, articleDir, cacheDir)
		if err != nil {
			return labFence{}, err
		}
		f.fixture = fixture
	} else if f.fixture == "" {
		fixture, err := matchInlineFixture(decoder)
		if err != nil {
			return labFence{}, err
		}
		f.fixture = fixture
	}
	switch f.fixture {
	case labSelectorMatchFixture, labSelectorMismatchFixture, labReadinessFixture, labReadinessPairFixture:
		return f, nil
	default:
		return labFence{}, errors.New("expected selector-match, selector-mismatch, readiness-probe, or readiness-pair fixture")
	}
}

func parseLabView(kind string, decoder *yaml.Decoder) (labFence, error) {
	var view struct{ Cluster, Title string }
	if err := decoder.Decode(&view); err != nil {
		return labFence{}, err
	}
	f := labFence{kind: kind, cluster: view.Cluster, title: view.Title}
	if f.title == "" {
		if kind == labTopologyKind {
			f.title = "Cluster topology"
		} else {
			f.title = "Service endpoints"
		}
	}
	return f, nil
}

func parseLabAction(decoder *yaml.Decoder) (labFence, error) {
	var action struct{ Cluster, Operation string }
	if err := decoder.Decode(&action); err != nil {
		return labFence{}, err
	}
	f := labFence{kind: labActionKind, cluster: action.Cluster, operation: action.Operation}
	if f.operation != "request" && f.operation != labRepairSelectorOperation {
		return labFence{}, errors.New("expected request or repair-selector operation")
	}
	return f, nil
}

func parseLabReadiness(decoder *yaml.Decoder) (labFence, error) {
	var comparison struct {
		Baseline string
		Probe    string
		Title    string
	}
	if err := decoder.Decode(&comparison); err != nil {
		return labFence{}, err
	}
	f := labFence{kind: labReadinessKind, baseline: comparison.Baseline, probe: comparison.Probe, title: comparison.Title}
	if f.title == "" {
		f.title = "Readiness probe comparison"
	}
	if !labClusterName.MatchString(f.baseline) || !labClusterName.MatchString(f.probe) {
		return labFence{}, errors.New("invalid readiness cluster name")
	}
	if f.baseline == f.probe {
		return labFence{}, errors.New("baseline and probe clusters must be independent")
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
		// Readiness fixtures are recorded for scene YAML evidence, not inline admission.
		if name == labReadinessFixture || name == labReadinessPairFixture {
			continue
		}
		if reflect.DeepEqual(resources, fixture) {
			return name, nil
		}
	}
	return "", errors.New("inline manifests differ from the fixed selector fixtures")
}

func renderLabFences(body string) (rendered string, live bool, err error) {
	return renderLabFencesWithSources(body, "", "")
}

func renderLabFencesWithSources(body, articleDir, cacheDir string) (rendered string, live bool, err error) {
	matches := labBlockPattern.FindAllStringSubmatchIndex(body, -1)
	if len(matches) == 0 {
		return body, false, nil
	}
	defs, fences, err := parseLabFences(body, matches, articleDir, cacheDir)
	if err != nil {
		return "", false, err
	}
	if err := validateReadinessFixtures(defs, fences); err != nil {
		return "", false, err
	}
	if err := validateLabReferences(defs, fences); err != nil {
		return "", false, err
	}
	if err := validateLabOperations(defs, fences); err != nil {
		return "", false, err
	}
	if err := validateReadinessRoles(fences); err != nil {
		return "", false, err
	}
	if err := validateSceneClusters(defs, fences); err != nil {
		return "", false, err
	}
	rendered, err = renderLabComponents(body, matches, defs, fences)
	if err != nil {
		return "", false, err
	}
	live = false
	for i := range fences {
		live = live || fences[i].kind != labClusterKind
	}
	return rendered, live, nil
}

func parseLabFences(body string, matches [][]int, articleDir, cacheDir string) (map[string]string, []labFence, error) {
	defs := make(map[string]string)
	fences := make([]labFence, 0, len(matches))
	cronScenes := 0
	volumeScenes := 0
	sharedClusters := 0
	for i, match := range matches {
		kind := body[match[2]:match[3]]
		f, err := parseLabFence(kind, html.UnescapeString(body[match[4]:match[5]]), articleDir, cacheDir)
		if err != nil {
			return nil, nil, fmt.Errorf("k8s-%s fence %d: %w", kind, i+1, err)
		}
		if kind == labClusterKind || kind == labJobKind || kind == labCronJobKind || kind == labVolumeKind {
			if _, exists := defs[f.cluster]; exists {
				return nil, nil, fmt.Errorf("fence %d: duplicate cluster %q", i+1, f.cluster)
			}
			if kind == labCronJobKind {
				cronScenes++
				if cronScenes > 3 {
					return nil, nil, errors.New("maximum three isolated CronJob scenes per page")
				}
			} else if kind == labVolumeKind {
				volumeScenes++
				if volumeScenes > 3 {
					return nil, nil, errors.New("maximum three volume scenes per page")
				}
			} else {
				sharedClusters++
			}
			if sharedClusters > 2 {
				return nil, nil, fmt.Errorf("fence %d: maximum two clusters per page", i+1)
			}
			defs[f.cluster] = f.fixture
		}
		fences = append(fences, f)
	}
	return defs, fences, nil
}

func validateReadinessFixtures(defs map[string]string, fences []labFence) error {
	for i, f := range fences {
		if f.kind != labReadinessKind {
			continue
		}
		if defs[f.baseline] != labReadinessFixture || defs[f.probe] != labReadinessFixture {
			return fmt.Errorf("k8s-readiness fence %d: baseline and probe must reference readiness-probe clusters", i+1)
		}
	}
	return nil
}

func validateLabReferences(defs map[string]string, fences []labFence) error {
	referenced := make(map[string]bool)
	startable := make(map[string]bool)
	readinessManaged := make(map[string]bool)
	readinessInteractiveRefs := make(map[string]bool)
	for i := range fences {
		f := &fences[i]
		switch f.kind {
		case labJobKind, labCronJobKind, labVolumeKind:
			referenced[f.cluster] = true
			startable[f.cluster] = true
		case labSceneKind:
			for _, name := range []string{f.cluster, f.baseline} {
				if name == "" {
					continue
				}
				if _, ok := defs[name]; !ok {
					return fmt.Errorf("k8s-scene fence %d: unknown cluster %q", i+1, name)
				}
				referenced[name] = true
				startable[name] = true
				readinessManaged[name] = true
			}
		case labViewKind, labTopologyKind, labActionKind, labTrafficKind, labWorkspaceKind, labYAMLKind, labKubectlKind:
			if _, ok := defs[f.cluster]; !ok {
				return fmt.Errorf("k8s-%s fence %d: unknown cluster %q", f.kind, i+1, f.cluster)
			}
			referenced[f.cluster] = true
			if f.kind == labViewKind || f.kind == labActionKind || f.kind == labTrafficKind {
				readinessInteractiveRefs[f.cluster] = true
			}
			if f.kind == labViewKind || f.kind == labTopologyKind || f.kind == labWorkspaceKind {
				startable[f.cluster] = true
			}
		case labReadinessKind:
			for _, name := range []string{f.baseline, f.probe} {
				referenced[name] = true
				startable[name] = true
				readinessManaged[name] = true
			}
		}
	}
	if err := validateReadinessReferences(defs, readinessManaged, readinessInteractiveRefs); err != nil {
		return err
	}
	if err := validateClusterReferences(referenced, fences); err != nil {
		return err
	}
	return validateStartableReferences(startable, fences)
}

func validateReadinessReferences(defs map[string]string, readinessManaged, readinessInteractiveRefs map[string]bool) error {
	for name, fixture := range defs {
		if fixture == labReadinessFixture && readinessInteractiveRefs[name] && !readinessManaged[name] {
			return fmt.Errorf("readiness-probe cluster %q requires a k8s-readiness fence; k8s-view is a read-only mirror", name)
		}
	}
	return nil
}

func validateClusterReferences(referenced map[string]bool, fences []labFence) error {
	for i := range fences {
		f := &fences[i]
		if f.kind == labClusterKind && !referenced[f.cluster] {
			return fmt.Errorf("cluster definition fence %d: cluster %q is not referenced by a k8s-view, k8s-topology, k8s-action, k8s-workspace, k8s-yaml, k8s-kubectl, k8s-traffic, k8s-readiness, or k8s-scene fence", i+1, f.cluster)
		}
	}
	return nil
}

func validateStartableReferences(startable map[string]bool, fences []labFence) error {
	for i := range fences {
		f := &fences[i]
		if f.kind == labActionKind && !startable[f.cluster] {
			return fmt.Errorf("k8s-action fence %d: cluster %q has no start-capable k8s-view, k8s-topology, k8s-workspace, k8s-readiness, or k8s-scene fence", i+1, f.cluster)
		}
		if f.kind == labTrafficKind && !startable[f.cluster] {
			return fmt.Errorf("k8s-traffic fence %d: cluster %q has no start-capable k8s-view, k8s-topology, k8s-workspace, k8s-readiness, or k8s-scene fence", i+1, f.cluster)
		}
	}
	return nil
}

func validateLabOperations(defs map[string]string, fences []labFence) error {
	for i := range fences {
		f := &fences[i]
		if defs[f.cluster] == "job-v1" && f.kind != labJobKind {
			return errors.New("job teaching labs require a self-contained k8s-job fence")
		}
		if defs[f.cluster] == "cronjob-v1" && f.kind != labCronJobKind {
			return errors.New("CronJob teaching labs require a self-contained k8s-cronjob fence")
		}
		if defs[f.cluster] == "volume-v1" && f.kind != labVolumeKind {
			return errors.New("volume teaching labs require a self-contained k8s-volume fence")
		}
		if f.kind == labTopologyKind && defs[f.cluster] != labSelectorMatchFixture && defs[f.cluster] != labSelectorMismatchFixture {
			return fmt.Errorf("k8s-topology fence %d: fixture %q is unsupported; expected selector-match or selector-mismatch", i+1, defs[f.cluster])
		}
		if (f.kind == labWorkspaceKind || f.kind == labYAMLKind || f.kind == labKubectlKind) && defs[f.cluster] != labSelectorMatchFixture {
			return fmt.Errorf("k8s-%s fence %d: referenced cluster %q must use the selector-match fixture", f.kind, i+1, f.cluster)
		}
		if f.kind == labActionKind && f.operation == labRepairSelectorOperation && defs[f.cluster] != labSelectorMismatchFixture {
			return fmt.Errorf("k8s-action fence %d: repair-selector requires the selector-mismatch fixture", i+1)
		}
	}
	return nil
}

func validateReadinessRoles(fences []labFence) error {
	readinessRoles := make(map[string]string)
	for i := range fences {
		f := &fences[i]
		if f.kind != labReadinessKind {
			continue
		}
		for _, assignment := range []struct{ cluster, role string }{
			{f.baseline, "baseline"},
			{f.probe, "probe"},
		} {
			if previous, exists := readinessRoles[assignment.cluster]; exists && previous != assignment.role {
				return fmt.Errorf("k8s-readiness fence %d: cluster %q is assigned to both %s and %s readiness lanes", i+1, assignment.cluster, previous, assignment.role)
			}
			readinessRoles[assignment.cluster] = assignment.role
		}
	}
	return nil
}

func renderLabComponents(body string, matches [][]int, defs map[string]string, fences []labFence) (string, error) {
	var out strings.Builder
	last := 0
	for i, f := range fences {
		out.WriteString(body[last:matches[i][0]])
		last = matches[i][1]
		if f.kind == labClusterKind {
			continue
		}
		fixture, ok := defs[f.cluster]
		if f.kind == labReadinessKind {
			out.WriteString(f.readinessComponent())
			continue
		}
		if !ok {
			return "", fmt.Errorf("k8s-%s fence %d: unknown cluster %q", f.kind, i+1, f.cluster)
		}
		out.WriteString(f.component(fixture))
	}
	out.WriteString(body[last:])
	return out.String(), nil
}

func (f labFence) component(fixture string) string {
	if f.kind == labVolumeKind {
		return f.volumeComponent()
	}
	if f.kind == labCronJobKind {
		return f.cronJobComponent()
	}
	if f.kind == labJobKind {
		return f.jobComponent()
	}
	attrs := fmt.Sprintf(`data-cluster=%q data-fixture=%q`, f.cluster, fixture)
	if f.kind == labSceneKind {
		return f.sceneComponent(attrs)
	}
	if f.kind == labTrafficKind {
		return fmt.Sprintf(`<markata-k8s-traffic %s>
<section class="k8s-traffic" aria-label="Simulated request transcript">
  <header class="k8s-traffic__header"><small>Request trace / %s</small><h3>%s</h3></header>
  <p class="k8s-traffic__intro">Each row records one settled request. A Pod is named only when the response identity matches an observed Pod by UID and name.</p>
  <div class="k8s-traffic__controls" data-traffic-controls>
    <span data-control data-traffic="one" aria-disabled="true">Send one request</span>
    <span data-control data-traffic="six" aria-disabled="true">Send six sequential requests</span>
    <span data-control data-traffic="reset" aria-disabled="true">Reset cluster</span>
  </div>
  <p class="k8s-traffic__reason" data-traffic-reason role="status" aria-live="polite">Interactive controls require JavaScript. The examples below are recorded, not live.</p>
  <output class="k8s-traffic__status" data-traffic-status role="status" aria-live="polite">No live requests sent.</output>
  <ol class="k8s-traffic__history" data-traffic-history aria-label="Live request history" hidden></ol>
  <div class="k8s-traffic__fallback" data-traffic-fallback>
    <p>Recorded examples · not live</p>
    <ol>
      <li><span>Request 1</span><span>HTTP 200</span><span>Answering Pod unknown</span></li>
      <li><span>Request 2</span><span>Connection refused (ECONNREFUSED)</span><span>Answering Pod unknown</span></li>
    </ol>
  </div>
</section>
</markata-k8s-traffic>`, attrs, html.EscapeString(f.cluster), html.EscapeString(f.title))
	}
	if f.kind == "action" {
		label := "Send simulated request"
		fallback := "The simulated request uses the web Service’s NodePort."
		if f.operation == labRepairSelectorOperation {
			label = "Repair Service selector"
			fallback = "The repair sets the Service selector to app: web."
		}
		return fmt.Sprintf(`<markata-k8s-action %s data-operation=%q><span data-control=%q aria-disabled="true">%s</span> <span data-reason>Interactive controls require JavaScript.</span> <output></output></markata-k8s-action>`, attrs, f.operation, label, fallback)
	}
	if f.kind == labYAMLKind || f.kind == labKubectlKind {
		part := "editor"
		if f.kind == labKubectlKind {
			part = "terminal"
		}
		f.kind = labWorkspaceKind
		return f.workspaceComponent(attrs, part)
	}
	if f.kind == labWorkspaceKind {
		part := f.part
		if part == "" {
			part = labWorkspacePartAll
		}
		return f.workspaceComponent(attrs, part)
	}
	return f.otherComponent(fixture, attrs)
}

func (f labFence) workspaceComponent(attrs, part string) string {
	fullAttrs := attrs + ` data-part="` + labWorkspacePartAll + `"`
	full := fmt.Sprintf(`<markata-k8s-workspace %s>
<section class="k8s-workspace" aria-label="Kubernetes workspace">
  <header class="k8s-workspace__header">
    <div><p class="k8s-workspace__eyebrow">Observed cluster / %s</p><h3>%s</h3></div>
    <div class="k8s-workspace__lifecycle"><span data-control data-op="start">Start cluster</span><span data-control data-op="reset">Reset</span></div>
  </header>
  <ol class="k8s-workspace__steps" aria-label="Workflow"><li>Edit</li><li>Apply</li><li>Observe</li><li>kubectl</li><li>Request</li></ol>
  <p class="k8s-workspace__static-note">JavaScript is required to start this fixed simulation. The editor accepts Deployment replicas 1–5 and Service selector app web/missing.</p>
  <section class="k8s-workspace__map" aria-label="Observed Kubernetes resources">
    <div class="k8s-workspace__workload" data-workload>
      <article class="k8s-workspace__resource" data-deployment>
        <p class="k8s-workspace__kind">Deployment</p><h4>web</h4>
        <p data-deployment-state>Not observed</p>
      </article>
      <span class="k8s-workspace__link" aria-hidden="true">→</span>
      <article class="k8s-workspace__resource" data-replicaset>
        <p class="k8s-workspace__kind">ReplicaSet</p><h4 data-replicaset-name>Not observed</h4>
        <p data-replicaset-state>Not observed</p>
      </article>
      <span class="k8s-workspace__link" aria-hidden="true">→</span>
      <section class="k8s-workspace__pod-group" aria-label="Observed Pods">
        <p class="k8s-workspace__kind">Pods <span data-pod-count>0 observed</span></p>
        <div data-observed-pods><p class="k8s-workspace__empty">No Pod snapshots yet.</p></div>
      </section>
    </div>
    <div class="k8s-workspace__routing">
      <article class="k8s-workspace__resource k8s-workspace__service" data-service>
        <p class="k8s-workspace__kind">Service</p><h4>web</h4>
        <p>Observed selector <code data-service-selector>Not observed</code></p>
        <span data-control data-op="request">Send simulated request</span>
        <output data-request-result aria-live="polite">No request sent</output>
      </article>
      <span class="k8s-workspace__link" aria-hidden="true">→</span>
      <article class="k8s-workspace__resource k8s-workspace__endpoints" data-endpoints>
        <p class="k8s-workspace__kind">EndpointSlice</p><h4 data-endpoint-count>Not observed</h4>
        <div data-endpoint-targets><p class="k8s-workspace__empty">No EndpointSlice snapshots yet.</p></div>
      </article>
    </div>
  </section>
  <p class="k8s-workspace__observed-label" data-observed-summary>Actual snapshots appear here after the cluster starts.</p>
  <p class="k8s-workspace__map-status" data-map-diagnostic role="status" aria-live="polite" tabindex="-1">JavaScript is required. This static article does not start a cluster.</p>
  <details class="k8s-workspace__editor" open>
    <summary>Change the fixture YAML</summary>
    <label><span>Edited manifest · fixed fields</span><textarea data-editor rows="14" spellcheck="false" disabled>apiVersion: apps/v1
kind: Deployment
metadata:
  name: web
spec:
  replicas: 2
---
apiVersion: v1
kind: Service
metadata:
  name: web
spec:
  selector:
    app: web</textarea>
    </label>
    <p class="k8s-workspace__config-state" data-config-state>Draft and last applied values match: 2 replicas, selector app web.</p>
    <div class="k8s-workspace__editor-actions"><span data-control data-op="apply">Apply YAML</span><span id="k8s-workspace-diagnostic" data-diagnostic role="status" aria-live="polite" tabindex="-1">JavaScript is required. This static article does not start a cluster.</span></div>
  </details>
  <details class="k8s-workspace__tools"><summary>Simulated kubectl</summary><label>Command<input type="text" data-command-input value="kubectl get pods" disabled></label><span data-command-run>Run command</span></details>
  <p class="k8s-workspace__terminal-label" data-command-label hidden>Observed command output</p><pre class="k8s-workspace__terminal" data-command-output hidden tabindex="0" aria-label="Simulated kubectl output from observed cluster resources" aria-live="polite">No simulated command has run.</pre>
  <p class="k8s-workspace__terminal-hint" data-terminal-hint hidden>Scroll horizontally to read the full output.</p>
  <p class="k8s-workspace__terminal-status" data-diagnostic role="status" aria-live="polite">JavaScript is required. This static article does not run simulated commands.</p>
  <details class="k8s-workspace__original"><summary>Original YAML / fixed fixture</summary><pre data-original>apiVersion: apps/v1
kind: Deployment
metadata:
  name: web
spec:
  replicas: 2
---
apiVersion: v1
kind: Service
metadata:
  name: web
spec:
  selector:
    app: web</pre></details>
  <details class="k8s-workspace__tools k8s-workspace__inspector"><summary>Observed resource inspector</summary><pre data-resource-inspector>No observed resources.</pre></details>
</section></markata-k8s-workspace>`, fullAttrs, html.EscapeString(f.cluster), html.EscapeString(f.title))
	if part == labWorkspacePartAll {
		return full
	}
	return workspacePartComponent(full, attrs, part)
}

func workspacePartComponent(full, attrs, part string) string {
	var body, label string
	switch part {
	case "map":
		label = "Observed Kubernetes resources"
		body = extractHTMLElement(full, `<header class="k8s-workspace__header">`, "header") +
			extractHTMLElement(full, `<section class="k8s-workspace__map"`, "section") +
			extractHTMLElement(full, `<p class="k8s-workspace__observed-label"`, "p") +
			extractHTMLElement(full, `<p class="k8s-workspace__map-status"`, "p") +
			extractHTMLElement(full, `<details class="k8s-workspace__tools k8s-workspace__inspector">`, "details")
	case "editor":
		label = "Admitted YAML editor"
		body = extractHTMLElement(full, `<details class="k8s-workspace__editor"`, "details") +
			extractHTMLElement(full, `<details class="k8s-workspace__original">`, "details")
	case "terminal":
		label = "Simulated kubectl terminal"
		start := strings.Index(full, `<details class="k8s-workspace__tools"><summary>Simulated kubectl</summary>`)
		end := strings.Index(full, `  <details class="k8s-workspace__original">`)
		if start >= 0 && end > start {
			body = full[start:end]
		}
	default:
		return ""
	}
	return fmt.Sprintf(`<markata-k8s-workspace %s data-part=%q><section class="k8s-workspace" aria-label=%q>%s</section></markata-k8s-workspace>`, attrs, part, label, body)
}

func extractHTMLElement(markup, startMarker, tag string) string {
	start := strings.Index(markup, startMarker)
	if start < 0 {
		return ""
	}
	openEnd := strings.Index(markup[start:], ">")
	if openEnd < 0 {
		return ""
	}
	position := start + openEnd + 1
	depth := 1
	openToken, closeToken := "<"+tag, "</"+tag+">"
	for position < len(markup) {
		nextOpen := strings.Index(markup[position:], openToken)
		nextClose := strings.Index(markup[position:], closeToken)
		if nextClose < 0 {
			return ""
		}
		if nextOpen >= 0 && nextOpen < nextClose {
			depth++
			position += nextOpen + len(openToken)
			continue
		}
		depth--
		position += nextClose + len(closeToken)
		if depth == 0 {
			return markup[start:position]
		}
	}
	return ""
}

func (f labFence) otherComponent(fixture, attrs string) string {
	selector := labPodLabel
	routeExpectation := "Fixture expectation: app: web matches the web workload. Pod labels and per-Pod EndpointSlice targets are not exposed."
	if fixture == labSelectorMismatchFixture {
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
	if fixture == labReadinessFixture {
		return fmt.Sprintf(`<markata-k8s-view %s data-readonly><figure class="k8s-readiness-view"><figcaption><small>Simulated cluster · %s</small><strong>%s</strong></figcaption><dl><div><dt>Pod</dt><dd data-pod>Not observed</dd></div><div><dt>Pod phase</dt><dd data-phase>Not observed</dd></div><div><dt>Pod UID (this cluster)</dt><dd data-uid>Not observed</dd></div><div><dt>Container restartCount</dt><dd data-restarts>Not observed</dd></div><div><dt>Configured probe response</dt><dd data-probe>Not observed</dd></div><div><dt>Pod Ready condition</dt><dd data-ready>Not observed</dd></div><div><dt>EndpointSlice ready endpoints</dt><dd data-count>Not observed</dd></div><div><dt>Latest request</dt><dd data-result data-state="unsent">Not sent</dd></div><div><dt>Last successful request</dt><dd data-last-success>Not sent</dd></div></dl><output>Read-only mirror. Start or change this cluster in the readiness comparison above.</output></figure></markata-k8s-view>`, attrs, f.cluster, html.EscapeString(f.title))
	}
	return fmt.Sprintf(`<markata-k8s-view %s><figure><figcaption><small>Simulated cluster · %s</small><strong>%s</strong></figcaption><dl><div><dt>Service selector</dt><dd data-selector>app: %s</dd></div><div><dt>Ready endpoints</dt><dd data-count>—</dd></div><div><dt>Latest request</dt><dd data-result data-state="unsent">Unsent</dd></div><div><dt>Last successful request</dt><dd data-last-success>Unsent</dd></div></dl><span data-control="Start cluster"></span> <output>Initial configuration</output></figure></markata-k8s-view>`, attrs, f.cluster, html.EscapeString(f.title), selector)
}

func (f labFence) readinessComponent() string {
	return fmt.Sprintf(`<markata-k8s-readiness data-baseline=%q data-probe=%q>
<figure class="k8s-readiness">
  <figcaption>
    <small class="k8s-readiness__eyebrow">Two independent simulated clusters</small>
    <h3>%s</h3>
    <p class="k8s-readiness__instructions">Start each lane separately. Send the same request once in each. Change readiness only in the Probe lane.</p>
    <p class="k8s-readiness__comparison" data-state="idle"><strong>Comparison</strong><span data-comparison-status tabindex="-1">Start each cluster to compare readiness.</span></p>
  </figcaption>
  <div class="k8s-readiness__shared" role="group" aria-label="Both clusters">
    <div><strong>Both clusters</strong><p>Reset closes both cluster instances and returns the experiment to its starting state.</p></div>
    <div class="k8s-readiness__reset" data-reset-tools data-available="false" aria-hidden="true" inert><span data-control="Reset experiment" data-operation="reset" aria-disabled="true">Reset experiment</span><small data-reset-reason hidden></small></div>
  </div>
  <div class="k8s-readiness__lanes">
    <section class="k8s-readiness__lane" data-lane="baseline" data-cluster=%q aria-label="Healthy reference cluster">
      <header class="k8s-readiness__lane-head"><div><small>Reference · unchanged</small><h4>Healthy reference</h4></div><span class="k8s-readiness__lane-status" data-lane-status>Not started</span></header>
      <p class="k8s-readiness__description">The fixed readiness endpoint stays at HTTP 200.</p>
      <dl class="k8s-readiness__input" aria-label="Configured readiness input"><div><dt>Readiness response</dt><dd><span data-probe>HTTP 200</span><small>Fixed in the reference lane</small></dd></div></dl>
      <div class="k8s-readiness__observations"><dl class="k8s-readiness__summary" aria-label="Observed cluster state"><div><dt>Pod Ready <small>Pod</small></dt><dd data-summary-ready>Not observed</dd></div><div><dt>Ready endpoints <small>EndpointSlice</small></dt><dd data-summary-count>Not observed</dd></div><div><dt>Latest request</dt><dd><span data-summary-result data-state="unsent" aria-label="Not sent">Not sent</span><small data-result data-state="unsent" hidden>(ECONNREFUSED)</small></dd></div><div><dt>Restarts <small>Pod</small></dt><dd data-summary-restarts>Not observed</dd></div></dl>
      <small class="k8s-readiness__summary-uid" data-summary-continuity hidden></small></div>
      <div class="k8s-readiness__control"><span data-control="Start cluster" data-operation="start" aria-disabled="true">Start cluster</span><small data-action-reason="start" hidden></small></div>
      <div class="k8s-readiness__probe-slot"><span class="k8s-readiness__probe-placeholder">Readiness stays HTTP 200 in this lane.</span></div>
      <div class="k8s-readiness__control"><span data-control="Send request" data-operation="request" aria-disabled="true">Send request</span><small data-action-reason="request" hidden></small></div>
      <output class="k8s-readiness__status" role="status" aria-live="polite" tabindex="-1">Cluster has not been started.</output>
      <details class="k8s-readiness__details"><summary>Pod details</summary>
      <dl><div><dt>Pod</dt><dd data-pod>Not observed</dd></div><div><dt>Pod phase</dt><dd data-phase>Not observed</dd></div><div><dt>Pod UID (this cluster)</dt><dd><span data-uid>Not observed</span><small data-uid-continuity hidden></small></dd></div><div><dt>Container restartCount</dt><dd data-restarts>Not observed</dd></div><div><dt>Pod Ready condition</dt><dd data-ready>Not observed</dd></div><div><dt>EndpointSlice ready endpoints</dt><dd data-count>Not observed</dd></div></dl>
      </details>
    </section>
    <section class="k8s-readiness__lane" data-lane="probe" data-cluster=%q aria-label="Probe lane cluster">
      <header class="k8s-readiness__lane-head"><div><small>Probe · change one input</small><h4>Probe lane</h4></div><span class="k8s-readiness__lane-status" data-lane-status>Not started</span></header>
      <p class="k8s-readiness__description">The same workload starts healthy. Change only its readiness response.</p>
      <dl class="k8s-readiness__input" aria-label="Configured readiness input"><div><dt>Readiness response</dt><dd><span data-probe>HTTP 200</span><small>Changed by Fail or Restore in this lane</small></dd></div></dl>
      <div class="k8s-readiness__observations"><dl class="k8s-readiness__summary" aria-label="Observed cluster state"><div><dt>Pod Ready <small>Pod</small></dt><dd data-summary-ready>Not observed</dd></div><div><dt>Ready endpoints <small>EndpointSlice</small></dt><dd data-summary-count>Not observed</dd></div><div><dt>Latest request</dt><dd><span data-summary-result data-state="unsent" aria-label="Not sent">Not sent</span><small data-result data-state="unsent" hidden>(ECONNREFUSED)</small></dd></div><div><dt>Restarts <small>Pod</small></dt><dd data-summary-restarts>Not observed</dd></div></dl>
      <small class="k8s-readiness__summary-uid" data-summary-continuity hidden></small></div>
      <div class="k8s-readiness__control"><span data-control="Start cluster" data-operation="start" aria-disabled="true">Start cluster</span><small data-action-reason="start" hidden></small></div>
      <div class="k8s-readiness__probe-slot"><div class="k8s-readiness__probe-actions"><div class="k8s-readiness__control" data-control-group="probe"><span data-control="Fail readiness probe" data-operation="fail-readiness" aria-disabled="true">Fail readiness probe</span><small data-action-reason="fail-readiness" hidden></small></div><div class="k8s-readiness__control" data-control-group="probe" hidden><span data-control="Restore readiness probe" data-operation="restore-readiness" aria-disabled="true">Restore readiness probe</span><small data-action-reason="restore-readiness" hidden></small></div></div></div>
      <div class="k8s-readiness__control"><span data-control="Send request" data-operation="request" aria-disabled="true">Send request</span><small data-action-reason="request" hidden></small></div>
      <output class="k8s-readiness__status" role="status" aria-live="polite" tabindex="-1">Cluster has not been started.</output>
      <details class="k8s-readiness__details"><summary>Pod details</summary>
      <dl><div><dt>Pod</dt><dd data-pod>Not observed</dd></div><div><dt>Pod phase</dt><dd data-phase>Not observed</dd></div><div><dt>Pod UID (this cluster)</dt><dd><span data-uid>Not observed</span><small data-uid-continuity hidden></small></dd></div><div><dt>Container restartCount</dt><dd data-restarts>Not observed</dd></div><div><dt>Pod Ready condition</dt><dd data-ready>Not observed</dd></div><div><dt>EndpointSlice ready endpoints</dt><dd data-count>Not observed</dd></div></dl>
      </details>
    </section>
  </div>
  <div data-fallback>
    <p>Interactive controls require JavaScript. This recorded fixed-fixture sequence is evidence, not a live cluster.</p>
    <table><thead><tr><th>Probe</th><th>Pod phase</th><th>Pod Ready</th><th>EndpointSlice ready count</th><th>Simulated request</th><th>restartCount</th><th>UID</th></tr></thead><tbody><tr><td>HTTP 200</td><td>Running</td><td>True</td><td>1</td><td>HTTP 200</td><td>0</td><td>Stable within each cluster</td></tr><tr><td>HTTP 503</td><td>Running</td><td>False</td><td>0</td><td>Connection refused (ECONNREFUSED)</td><td>0</td><td>Same Pod within the probe cluster</td></tr><tr><td>HTTP 200</td><td>Running</td><td>True</td><td>1</td><td>HTTP 200</td><td>0</td><td>Same Pod within the probe cluster</td></tr></tbody></table>
  </div>
</figure>
</markata-k8s-readiness>`, f.baseline, f.probe, html.EscapeString(f.title), f.baseline, f.probe)
}
