# Browserless Draw.io renderer feasibility experiment

This nested Go module is the independent baseline. A separate experimental Markata adapter is now gated behind the drawio_experimental build tag; regular builds are unchanged. The upstream bundle, MIT license and Goja dependency are now vendored/pinned in the root module. CI independently regenerates the npm artifact and compares it byte-for-byte; the adapter builds with -mod=readonly and no npm prerequisite. Release enablement remains blocked on fidelity, security and editor integration. It tests the first P1 review item in #2212 without changing default builds or advertised features.

The MIT-licensed @dskripchenko/drawio 0.1.0 CommonJS bundle has no DOM or runtime dependencies according to its upstream documentation. The expected bundle SHA-256 is independently documented by umeko-drawio (which uses QuickJS, not Goja). See https://github.com/dskripchenko/drawio and https://pypi.org/project/umeko-drawio/.

Run on Linux with Go 1.27 and npm available at build time:

    cd tools/drawio-renderer-spike
    bash prepare.sh
    go test -v
    go test -run '^$' -bench BenchmarkRender -benchtime=3x
    CGO_ENABLED=0 go build -trimpath -o drawio-spike .
    env -i PATH=/nonexistent ./drawio-spike flow.drawio > flow.svg

The binary embeds the verified JavaScript bytes; the fixture is the only input. CI should additionally run it in an isolated network namespace, compare output from separate processes, and report binary size. No browser, subprocess or network bindings are supplied to Goja. The first CI run passed plain XML and deterministic rendering, but compressed input failed because Goja has no TextDecoder. The experiment now selects the page and decodes base64/raw DEFLATE/URI text in bounded Go code before passing plain mxGraphModel XML to the VM. The tests exercise a plain mxGraphModel, compressed page, multi-page selection, deterministic output and pre-cancellation. A failure is useful evidence; do not switch to browser fallback.

**Not production-ready:** Goja compatibility, upstream fixture fidelity, HTML label and stencil handling, decompression and memory limits, active SVG validation, licensing notices, go.sum and asset vendoring, editor packaging and platform compatibility all need verification before integration. The spike's timeout and byte caps are not a complete trust boundary. Upstream warns that vendor stencils become placeholders; warnings must become explicit errors in the production adapter. Goja has no hard heap limit; assess isolated execution or another embedded engine (including QuickJS/WASM) before accepting untrusted input. Do not expose this program as a service.

The first passing experiment (run 46913603271) measured 8.60 ms/op, 5,103,362 B/op, 81,043 allocs/op on the small fixture; the executable was 15,827,516 bytes and cold isolated renders were about 11 ms. This is not a fidelity or production safety certification.
