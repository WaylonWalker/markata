# Draw.io (diagrams.net) static rendering and authoring

**Status:** experimental native renderer and standalone integration pass CI; not enabled in default builds. Do not advertise support until conformance tests pass.
**Tracked by:** [#2211](https://github.com/WaylonWalker/markata/issues/2211).
**Related:** [Excalidraw](EXCALIDRAW.md), [static visualizations](STATIC_VISUALIZATIONS.md), [editor workspace](EDITOR_WORKSPACE.md), [renderer contract](RENDERER_CONTRACT.md).

## Source and round trip

- A `drawio` Markdown fence stores native, self-contained diagrams.net XML. Accept uncompressed mxGraphModel and mxfile containers, including compressed diagram pages (bounded decoding). Preserve original editable source and unrelated Markdown.
- Define deterministic multi-page output (first page by default, explicit selection if supported); never silently drop pages in the editor. Reject malformed and unsupported features with actionable errors, not blank or misleading diagrams.
- No remote editor/account or SVG sidecar required to build an agent-authored valid fence. Optional editor exports are accelerators, never mandatory inputs.
- A simple conformance fixture is:

```xml
<mxGraphModel><root>
  <mxCell id="0"/><mxCell id="1" parent="0"/>
  <mxCell id="2" value="Start" style="rounded=1;whiteSpace=wrap;html=0;" vertex="1" parent="1">
    <mxGeometry x="20" y="20" width="100" height="40" as="geometry"/>
  </mxCell>
  <mxCell id="3" value="Finish" style="rounded=1;whiteSpace=wrap;html=0;" vertex="1" parent="1">
    <mxGeometry x="220" y="20" width="100" height="40" as="geometry"/>
  </mxCell>
  <mxCell id="4" edge="1" parent="1" source="2" target="3">
    <mxGeometry relative="1" as="geometry"/>
  </mxCell>
</root></mxGraphModel>
```

## Runtime contract

- Default native build and standalone server rendering MUST run from a single released Markata binary, without Node, Chromium, Docker, subprocesses, remote services, or network at runtime; build-time asset generation is permitted.
- First spike: verify a pinned, appropriately licensed browserless JS renderer bundled with esbuild and embedded via go:embed, running in an interruptible Goja VM. Compare candidate libraries (including @markdown-viewer/drawio2svg and @dskripchenko/drawio) with official exports; their compatibility and fidelity are not assumed. Consider native Go or embedded WASM if necessary. Record actual supported feature coverage and runtime costs before committing to an engine.
- Reuse pkg/visualizations Renderer, cache, SVG validator and asset publishing. Include renderer/bundle/font identity, source, theme and page options in keys. Cache successes only; coalesce identical requests; do not promise cross-build render-key persistence unless implemented. Publish content-addressed SVG with intrinsic dimensions, useful alt text, correct base path, no visitor-side renderer. Standalone output must use an inert self-contained representation, with capability discovery and explicit failures across CLI, service and Python interfaces. Expose configuration and disabled-fence behavior consistently with Excalidraw.
- No silent fallback to a network service, browser, client JS or partial SVG. Treat XML, CSS, labels, stencils, hyperlinks, images, compressed data and SVG as untrusted. Bound input, decompression, graph complexity, execution time/concurrency and output size; enforce the existing SVG trust boundary and additional network/active-content checks. No external entities, unsafe HTML, remote fonts or resource loading. Document limitations rather than relaxing validation.
- Preserve offline-static policy and builder incremental/no-op invalidation; test determinism across processes and supported release platforms. Track cold/warm time, memory, binary size and output fidelity. No major version bump.

## Authoring parity

- Shared Go/FastAPI workbench: discoverable diagram toolbar action and command palette entries **Insert Draw.io diagram** and **Edit Draw.io diagram**. Insert always creates a new scene; edit only applies to the fence at the cursor or the clicked fence. Search aliases include drawio, draw.io and diagrams.net.
- Bundle and lazy-load a locally served, pinned editor and required assets; no CDN, remote export, collaboration or account. Keep editor assets and Python packaging in sync. Verify licensing and asset size; authoring UI and server renderer are separate concerns.
- Use a native diagram editing experience, not a raw XML-only dialog. Follow Markata theme, keyboard/focus, mobile and read-only behavior. Default collapse complete fences with Show/Hide XML and Edit diagram controls; malformed/incomplete content stays recoverable.
- Apply replaces only the existing fence body or inserts a new fence in a single undoable operation through normal CodeMirror change, save, diagnostic and preview paths. Cancel/Escape leaves document unchanged. Reject stale document edits and document-limit violations without overwriting source. Preserve fence delimiters, surrounding text and all pages.
- Preview and publish must use the same rendering contract. Maintain WASM parity where feasible; otherwise expose explicit unsupported capabilities and document the gap. Do not regress Mermaid or Excalidraw.

## Experimental workbench integration

For development only, run `python scripts/package-drawio-editor.py` before building with `-tags drawio_experimental`. The script verifies a pinned official draw.war and stages static assets for Go embedding. The toolbar and palette are enabled only when both renderer capability and local asset manifest exist. The iframe has an opaque origin; CSP restricts script, style, font, image and fetch requests to the exact loopback origin and local static editor directory, not workspace APIs or external hosts. Static editor assets alone permit opaque-origin CORS for translation/stencil loading; hosted mode is intentionally unavailable. Save messages must come from the current iframe and document revision; cancel leaves the XML untouched. A dedicated browser workflow exercises the official editor, source-only save, preview/CLI equality, cancel/read-only and blocked external requests. A passing run is required; browser startup under restrictive CSP, editor-generated XML fidelity, site-build equality, Python/WASM packaging and release notices remain gates. Do not relax isolation simply to make startup work.

## Initial fidelity and editor safety gates

The initial supported subset MUST be explicitly documented and include common general/flowchart shapes, nested groups, orthogonal connectors, waypoints, rotations and safe text labels. Unsupported stencils and resources MUST produce actionable diagnostics; placeholders are not successful static renders. Convert supported label formatting to inert SVG text/tspan or paths, not foreignObject. Define page selection before advertising multi-page rendering; preserve all pages on authoring round trips.

The local editor iframe MUST have an explicit message protocol and verify the sender window, expected origin (or deliberately opaque sandbox origin), message shape and current editing session. Do not expose privileged host APIs or credentials to the frame; use a restrictive resource/network policy and test that local-only editing does not fetch remote content. Recheck document revision before applying.

## Implementation checklist

- [ ] Renderer comparison with official SVG reference fixtures (shapes, connectors, labels/escaping, groups, styles, images/stencils policy, compressed and multi-page files); reproducible benchmarks and license review.
- [ ] Native renderer integration, config, plugin registration, static asset/caching, renderer capabilities, offline policy, CLI/service/Python parity, error handling and adversarial tests.
- [ ] Workbench integration and locally bundled assets, command palette, collapsed fences, insertion/editing, cancellation/undo, keyboard/accessibility, read-only, mobile, preview and publish.
- [ ] Review root and nested AGENTS.md, distributed skills and templates, particularly pkg/agentskill/bundle/markata-go-site/SKILL.md and topics/visual-authoring.md; update all affected agent-facing discovery and authoring instructions once syntax is actually supported. Include working minimal XML examples, renderer limits and when to choose Mermaid, Excalidraw or Draw.io. Update skill manifests/tests and installed/exported copies through existing generation paths.
- [ ] User guide and cross-links in spec index, static visualization, command palette, Go/FastAPI editor, configuration, plugin reference and relevant CLI/renderer docs. Do not describe proposed capabilities as shipping.
- [ ] Test real built executable in a network-disabled environment with no Node/Chromium on PATH, including source authored entirely outside the editor. Test deterministic SVG, malformed/hostile XML, cancellation, bounds, cache, site/standalone parity and browser editor round trip. Run just pr-check and just pr-check --browser; keep draft until verified.
