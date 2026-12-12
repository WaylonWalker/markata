# Native MathML feasibility spike

Refs #2323. This is an isolated experimental module, not a Markata feature or a root dependency. The pinned gomathgo revision (2026-12-02, Apache-2.0) has a closed formula subset, explicit error results and native MathML output. Its Go module declares Go 1.26. See https://pkg.go.dev/github.com/polestorm/gomathgo@v0.0.0-20261202113617-650a163ea8d8/formula.

Run from this directory with Go 1.26+:

    go mod tidy
    go test -v -bench=. -benchmem
    go build -trimpath -ldflags="-s -w" -o /tmp/mathml-spike .
    GOOS=js GOARCH=wasm go build -trimpath -ldflags="-s -w" -o /tmp/mathml-spike.wasm .

The CI probe records module checksums, native and WASM executable sizes and benchmark output. Sizes are standalone executable sizes, not Markata binary deltas. The first run obtains the dependency checksum from the public Go checksum database; a reviewed go.sum must be committed before integrating this dependency into the root module.

The tests deliberately require basic equations, matrices, deterministic inline and block output, MathML namespace, and rejection of unsupported commands, macros, oversized/deep input and unsafe links. Failed conversion is escaped literal source; no shell or remote rendering. These are preliminary checks, not a security audit or browser accessibility proof.

Next: compare with TreeBlood; inspect the pinned source and license obligations, test actual browser rendering, then implement opt-in math fence support through the shared Goldmark pipeline with sanitization, renderer parity and normal Markdown unaffected. Inline delimiters, equation labels and references are separate follow-ups.
