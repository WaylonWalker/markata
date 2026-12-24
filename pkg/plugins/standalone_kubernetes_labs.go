package plugins

import (
	"errors"
	"fmt"
	"html"
	"io"
	"regexp"
	"strings"

	"gopkg.in/yaml.v3"
)

const (
	standaloneLabAssetPrefix = "assets/kubernetes-lab/"
	labModeOff               = "off"
	labModeStatic            = "static"
	labModeInteractive       = "interactive"
	labCodeLimit             = "limit-exceeded"
	labCodeUnsupportedKind   = "unsupported-kind"
	labCodeInvalidAction     = "invalid-action"
	labCodeInvalidManifest   = "invalid-manifest"
	labArticleCSS            = "article.css"
	labArticleModule         = "article.mjs"
	labEngineModule          = "engine.mjs"
	labLicenses              = "LICENSES.txt"
	labEngineExport          = "openLab"
	labAssetResource         = "resource"
	labAssetHead             = "head"
	labAssetStyle            = "style"
)

var (
	standaloneLabBlockPattern = regexp.MustCompile(`(?s)<pre><code class="language-k8s-([^"]*)">(.*?)</code></pre>`)
	labModuleExportsPattern   = regexp.MustCompile(`export\s*\{([^}]*)\}\s*;?\s*$`)
	labClosingTagPattern      = regexp.MustCompile(`(?i)</(script|style)`)
)

type standaloneLabFence struct {
	labFence
	code string
}

func (r *StandaloneResult) renderStandaloneLabs(body, mode string) string {
	matches := standaloneLabBlockPattern.FindAllStringSubmatchIndex(body, -1)
	if len(matches) == 0 {
		return body
	}
	fences := make([]standaloneLabFence, len(matches))
	defs := make(map[string]string)
	definitions := make(map[string]bool)
	for i, match := range matches {
		kind := body[match[2]:match[3]]
		fences[i] = parseStandaloneLabFence(kind, html.UnescapeString(body[match[4]:match[5]]))
		f := &fences[i]
		if f.kind != labClusterKind || !labClusterName.MatchString(f.cluster) {
			continue
		}
		switch {
		case !definitions[f.cluster] && len(definitions) >= 2:
			f.code = labCodeLimit
		case definitions[f.cluster]:
			if f.code == "" {
				f.code = labCodeInvalidManifest
			}
		default:
			definitions[f.cluster] = true
			if f.code == "" {
				defs[f.cluster] = f.fixture
			}
		}
	}
	validateStandaloneLabGroup(defs, fences)
	failed := false
	for i := range fences {
		f := &fences[i]
		failed = failed || f.code != ""
	}
	r.Features["kubernetes_labs"], r.Features["kubernetes_labs_error"] = !failed, failed
	var out strings.Builder
	out.WriteString("<div data-markata-k8s-scope>\n")
	last := 0
	for i := range fences {
		f := &fences[i]
		out.WriteString(body[last:matches[i][0]])
		last = matches[i][1]
		if failed {
			code := f.code
			if code == "" {
				code = "lab-group-rejected"
			}
			fmt.Fprintf(&out, `<section class="k8s-diagnostic" role="note" data-k8s-diagnostic="%s" data-k8s-fence="%d"><p>%s</p></section>`,
				code, i+1, html.EscapeString(standaloneLabDiagnostic(code)))
			continue
		}
		if f.kind == labClusterKind {
			continue
		}
		if mode == labModeInteractive {
			component := f.component(defs[f.cluster])
			if f.kind == labReadinessKind {
				component = f.readinessComponent()
			}
			component = strings.ReplaceAll(component, "Interactive controls require JavaScript.", "Interactive lab unavailable in this view.")
			component = strings.ReplaceAll(component, "JavaScript is required to start this fixed simulation.", "Interactive lab unavailable in this view.")
			component = strings.ReplaceAll(component, "JavaScript is required.", "Interactive lab unavailable in this view.")
			if r.ids.prefix != "" {
				// The workspace markup has one fixed diagnostic id; number it so
				// two workspaces in one prefixed render stay unique.
				component = strings.ReplaceAll(component, `id="k8s-workspace-diagnostic"`,
					`id="`+r.ids.id(fmt.Sprintf("k8s-workspace-diagnostic-%d", i+1))+`"`)
			}
			out.WriteString(component)
		} else if mode == labModeStatic {
			out.WriteString(f.staticComponent(defs))
		}
	}
	out.WriteString(body[last:])
	out.WriteString("</div>\n")
	return out.String()
}

func parseStandaloneLabFence(kind, body string) standaloneLabFence {
	f := standaloneLabFence{labFence: labFence{kind: kind}}
	if len(body) > 8192 {
		f.code = labCodeLimit
		return f
	}
	switch kind {
	case labClusterKind, labViewKind, labTopologyKind, labActionKind, labReadinessKind, labWorkspaceKind, labYAMLKind, labKubectlKind:
	default:
		f.code = "unsupported-fence"
		return f
	}
	decoder := yaml.NewDecoder(strings.NewReader(body))
	var document yaml.Node
	if err := decoder.Decode(&document); err != nil || len(document.Content) != 1 || document.Content[0].Kind != yaml.MappingNode {
		f.code = labCodeInvalidManifest
		return f
	}
	mapping := document.Content[0]
	f.cluster = labMappingString(mapping, "cluster")
	f.fixture = labMappingString(mapping, "fixture")
	f.operation = labMappingString(mapping, "operation")
	f.baseline, f.probe = labMappingString(mapping, "baseline"), labMappingString(mapping, "probe")
	if kind == labClusterKind {
		f.cluster = labMappingString(mapping, "name")
		if labMappingValue(mapping, "source") != nil {
			f.code = "source-not-supported"
			return f
		}
	}
	f.code = standaloneLabFieldCode(f.labFence)
	validDocuments := validLabSourceYAML(&document)
	if kind == labClusterKind && f.fixture == "" {
		f.code, validDocuments = standaloneLabResourceCode(decoder, validDocuments)
	}
	parsed, err := parseLabFence(kind, body, "", "")
	if err == nil && validDocuments {
		f.labFence = parsed
	} else if f.code == "" {
		f.code = labCodeInvalidManifest
	}
	return f
}

func standaloneLabFieldCode(f labFence) string {
	if f.fixture != "" && f.fixture != labSelectorMatchFixture && f.fixture != labSelectorMismatchFixture && f.fixture != labReadinessFixture {
		return labCodeUnsupportedKind
	}
	if f.kind == labActionKind && f.operation != "request" && f.operation != labRepairSelectorOperation {
		return labCodeInvalidAction
	}
	return ""
}

func standaloneLabResourceCode(decoder *yaml.Decoder, valid bool) (string, bool) {
	code := ""
	for {
		var resource yaml.Node
		err := decoder.Decode(&resource)
		if errors.Is(err, io.EOF) {
			return code, valid
		}
		if err != nil {
			return code, false
		}
		valid = valid && validLabSourceYAML(&resource)
		if len(resource.Content) == 1 {
			kind := labMappingString(resource.Content[0], "kind")
			if kind != "" && kind != "Deployment" && kind != "Service" {
				code = labCodeUnsupportedKind
			}
		}
	}
}

func labMappingValue(node *yaml.Node, key string) *yaml.Node {
	if node.Kind != yaml.MappingNode {
		return nil
	}
	for i := 0; i+1 < len(node.Content); i += 2 {
		if node.Content[i].Value == key {
			return node.Content[i+1]
		}
	}
	return nil
}

func labMappingString(node *yaml.Node, key string) string {
	value := labMappingValue(node, key)
	if value == nil || value.Kind != yaml.ScalarNode || value.Tag != "!!str" {
		return ""
	}
	return value.Value
}

type standaloneLabReferences struct {
	referenced, startable, managed map[string]bool
	roles                          map[string]string
}

func validateStandaloneLabGroup(defs map[string]string, fences []standaloneLabFence) {
	refs := standaloneLabReferences{map[string]bool{}, map[string]bool{}, map[string]bool{}, map[string]string{}}
	for i := range fences {
		f := &fences[i]
		if f.code != "" {
			continue
		}
		if f.kind == labReadinessKind {
			for _, name := range []string{f.baseline, f.probe} {
				refs.referenced[name], refs.startable[name], refs.managed[name] = true, true, true
			}
		} else if f.kind != labClusterKind {
			refs.referenced[f.cluster] = true
			if f.kind == labViewKind || f.kind == labTopologyKind || f.kind == labWorkspaceKind {
				refs.startable[f.cluster] = true
			}
		}
	}
	for i := range fences {
		validateStandaloneLabReference(&fences[i], defs, refs)
	}
}

func validateStandaloneLabReference(f *standaloneLabFence, defs map[string]string, refs standaloneLabReferences) {
	if f.code != "" && f.code != labCodeInvalidManifest {
		return
	}
	if f.kind == labClusterKind {
		if f.code == "" && !refs.referenced[f.cluster] {
			f.code = labCodeInvalidManifest
		}
		return
	}
	fixture := defs[f.cluster]
	if f.kind == labActionKind && f.operation == labRepairSelectorOperation && fixture != "" && fixture != labSelectorMismatchFixture {
		f.code = labCodeInvalidAction
		return
	}
	names := []string{f.cluster}
	if f.kind == labReadinessKind {
		names = []string{f.baseline, f.probe}
	}
	for _, name := range names {
		if labClusterName.MatchString(name) && defs[name] == "" {
			f.code = "unresolved-reference"
		}
	}
	if f.code != "" {
		return
	}
	f.code = standaloneLabRoleCode(f.labFence, defs, refs)
}

func standaloneLabRoleCode(f labFence, defs map[string]string, refs standaloneLabReferences) string {
	fixture := defs[f.cluster]
	switch f.kind {
	case labTopologyKind:
		if fixture == labReadinessFixture {
			return labCodeInvalidManifest
		}
	case labWorkspaceKind, labYAMLKind, labKubectlKind:
		if fixture != labSelectorMatchFixture {
			return labCodeInvalidManifest
		}
	case labViewKind, labActionKind:
		if fixture == labReadinessFixture && !refs.managed[f.cluster] {
			return labCodeInvalidManifest
		}
		if f.kind == labActionKind && !refs.startable[f.cluster] {
			return labCodeInvalidManifest
		}
	case labReadinessKind:
		if defs[f.baseline] != labReadinessFixture || defs[f.probe] != labReadinessFixture {
			return labCodeInvalidManifest
		}
		for _, assignment := range []struct{ name, role string }{{f.baseline, "baseline"}, {f.probe, "probe"}} {
			if prior := refs.roles[assignment.name]; prior != "" && prior != assignment.role {
				return labCodeInvalidManifest
			}
			refs.roles[assignment.name] = assignment.role
		}
	}
	return ""
}

func standaloneLabDiagnostic(code string) string {
	switch code {
	case labCodeLimit:
		return "Lab fence exceeds a scope limit. Use at most 8 KiB per fence and two cluster definitions."
	case "unsupported-fence":
		return "Unsupported lab fence. Use a documented Kubernetes lab fence."
	case "source-not-supported":
		return "Standalone lab sources are not supported. Use a fixed fixture or admitted inline fixture documents."
	case labCodeUnsupportedKind:
		return "Unsupported lab resource or fixture. Use a documented fixed fixture."
	case labCodeInvalidAction:
		return "Invalid lab action. Use an operation supported by the referenced fixture."
	case "unresolved-reference":
		return "Lab cluster reference is unresolved. Add a valid cluster definition in this scope."
	case labCodeInvalidManifest:
		return "Invalid lab manifest or reference role. Check the documented fence schema and fixture compatibility."
	default:
		return "Another lab fence invalidated this scope. Correct the other fence before rendering this lab."
	}
}

func (f labFence) staticComponent(defs map[string]string) string {
	title := f.title
	if title == "" {
		title = "Simulated Kubernetes " + f.kind
	}
	var body string
	if f.kind == labReadinessKind || defs[f.cluster] == labReadinessFixture {
		body = `<p>Fixed fixture: readiness-probe. The baseline and probe are independent clusters. These are fixture relationships, not live observations.</p>
<table><caption>Recorded readiness evidence, not live</caption><thead><tr><th>Probe response</th><th>Pod phase</th><th>Ready</th><th>Ready endpoints</th><th>Request</th><th>Restarts</th></tr></thead><tbody><tr><td>HTTP 200</td><td>Running</td><td>True</td><td>1</td><td>HTTP 200</td><td>0</td></tr><tr><td>HTTP 503</td><td>Running</td><td>False</td><td>0</td><td>Connection refused</td><td>0</td></tr><tr><td>HTTP 200 restored</td><td>Running</td><td>True</td><td>1</td><td>HTTP 200</td><td>0</td></tr></tbody></table><p>Recorded Pod identity remains unchanged within the probe cluster.</p>`
	} else {
		fixture, selector, count, request := defs[f.cluster], labPodLabel, "2", "HTTP 200"
		if fixture == labSelectorMismatchFixture {
			selector, count, request = "missing", "0", "Connection refused"
		}
		body = fmt.Sprintf(`<p>Fixed fixture: %s. Fixture configuration, not live observations.</p><dl><dt>Deployment</dt><dd>web workload</dd><dt>Service selector</dt><dd>app: %s</dd><dt>Route</dt><dd>Service web:80 to workload port 8080; NodePort 31003</dd></dl><table><caption>Recorded selector evidence, not live</caption><thead><tr><th>Ready endpoints</th><th>Simulated request</th></tr></thead><tbody><tr><td>%s</td><td>%s</td></tr></tbody></table>`,
			html.EscapeString(fixture), selector, count, request)
	}
	if f.kind == labActionKind {
		body += "<p>Operation: " + html.EscapeString(f.operation) + ". This recorded description does not apply the operation.</p>"
	}
	if f.kind == labWorkspaceKind || f.kind == labYAMLKind {
		original := extractHTMLElement(f.workspaceComponent("", labWorkspacePartAll), `<details class="k8s-workspace__original">`, "details")
		body += strings.ReplaceAll(original, "<pre data-original>", "<pre>")
	}
	return `<figure class="k8s-static"><figcaption>` + html.EscapeString(title) +
		`</figcaption><p>Interactive lab unavailable in this view.</p>` + body + `</figure>`
}

func (r *StandaloneResult) addLabAssets(options StandaloneOptions) error {
	inline := options.InlineAssets && !options.OmitAssetContent
	names := []string{labArticleCSS, labArticleModule, labEngineModule, labLicenses}
	if inline {
		names = []string{labArticleCSS, labEngineModule, labArticleModule}
	}
	for _, name := range names {
		a := RenderAsset{ID: standaloneLabAssetPrefix + name, Kind: labAssetResource, Placement: "body_end"}
		if name == labArticleCSS {
			a.Kind, a.Placement = labAssetStyle, labAssetHead
		} else if name == labArticleModule || inline && name == labEngineModule {
			a.Kind, a.Module = standaloneScriptKind, true
		}
		if !options.OmitAssetContent {
			content, err := labAssets.ReadFile("kubernetes_lab_assets/" + name)
			if err != nil {
				return fmt.Errorf("read lab asset %s: %w", name, err)
			}
			a.Content = string(content)
		}
		if inline {
			if name == labEngineModule {
				content, err := inlineLabEngine(a.Content)
				if err != nil {
					return err
				}
				a.Content = content
			}
			a.Content = labClosingTagPattern.ReplaceAllString(a.Content, `<\/$1`)
		} else {
			base := options.AssetBase
			if base == "" {
				base = "/markata-assets"
			}
			a.URL = strings.TrimRight(base, "/") + "/" + a.ID
		}
		r.Assets = append(r.Assets, a)
	}
	return nil
}

func inlineLabEngine(content string) (string, error) {
	exports := labModuleExportsPattern.FindStringSubmatch(content)
	if len(exports) != 2 {
		return "", errors.New("lab engine has no terminal module exports")
	}
	local := ""
	for _, export := range strings.Split(exports[1], ",") {
		fields := strings.Fields(export)
		if len(fields) == 3 && fields[1] == "as" && fields[2] == labEngineExport {
			local = fields[0]
		} else if len(fields) == 1 && fields[0] == labEngineExport {
			local = labEngineExport
		}
	}
	if local == "" {
		return "", errors.New("lab engine does not export openLab")
	}
	notices, err := labAssets.ReadFile("kubernetes_lab_assets/" + labLicenses)
	if err != nil {
		return "", fmt.Errorf("read lab engine notices: %w", err)
	}
	prefix := "// " + strings.ReplaceAll(string(notices), "\n", "\n// ") + "\n"
	return prefix + content + "\nglobalThis.markataKubernetesEngine = { version: 1, openLab: " + local + " };\n", nil
}
