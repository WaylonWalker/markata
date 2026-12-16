# Generative UI benchmark fixtures

Part of #2321. These small, original fixtures test the static-first rich
Markdown renderer against common tasks used in generative UI applications.
They contain fictional measurements and examples, not captured customer data.

Build Markata from the checkout and run from the repository root:

```sh
go build -o /tmp/markata ./cmd/markata
python python/benchmark_generative_ui.py --binary /tmp/markata \
  --samples 15 --warmups 2 --output /tmp/markata-generative-ui.json
python -m unittest discover -s python -p test_benchmark_generative_ui.py
```

The runner uses safe `render --json --inline-assets` with exact fixture bytes,
no site, no unsafe flag and no external service. It validates expected
features and output markers on every run, fails on unexpected output size or
asset-ID changes, records SHA-256 fixture and binary digests, renderer
version, environment, raw samples and min/median/p95/max.

Each sample measures a **new CLI process** including process startup, stdin,
rendering, JSON serialization and stdout. It is not browser first paint,
streaming latency, user interaction latency or full site build time. Inline
asset byte counts are uncompressed UTF-8 payload bytes per kind, not actual
browser requests or gzip transfer size. Linked assets contribute zero inline
bytes, not zero download bytes.

The manifest includes candidate external benchmarks, all explicitly **not
measured**, and known unimplemented tasks. Do not infer comparative scores
from this report. To add a cross-product result, record exact product/version,
date, prompt, model, output source/tokenizer, render environment, validation
method and measured timing boundary. Use matching fixture task semantics;
don't compare a hosted response generation time with Markata CLI render time.
Additional browser/device/theme/keyboard/no-JS tests and model generation
evaluation are required by #2321 and are intentionally not claimed here.

The searchable inventory fixture covers native `md-table` markup and the plain-table fallback in cold-process output. Browser interaction timing and correctness are separate measurements and are not claimed by this fixture.
