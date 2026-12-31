package builderadmin

import (
	"fmt"
	"strings"
	"time"

	"github.com/WaylonWalker/markata/pkg/buildstats"
)

const benchmarkReportTemplate = `{{ define "benchmark-report" }}{{ if .Benchmark }}
<style>#report-benchmark table{border-collapse:collapse;width:100%}#report-benchmark th,#report-benchmark td{border-bottom:1px solid var(--line);padding:.45rem;text-align:left;vertical-align:top}#report-benchmark code{overflow-wrap:anywhere}</style>
<section id="report-benchmark"><h2>Build profile</h2>
<p>{{ printf "%.2f" .Benchmark.Duration }} s · {{ .Benchmark.PostsProcessed }} posts · {{ .Benchmark.FeedsGenerated }} feeds</p>
<h3>Resources</h3><dl>
<div><dt>Process CPU</dt><dd>{{ duration .Benchmark.Benchmark.Resources.ProcessCPU }}</dd></div>
<div><dt>CPU busy wall estimate</dt><dd>{{ duration .Benchmark.Benchmark.Resources.CPU }}</dd></div>
<div><dt>Network wait estimate</dt><dd>{{ duration .Benchmark.Benchmark.Resources.NetworkWait }}</dd></div>
<div><dt>Disk read wait estimate</dt><dd>{{ duration .Benchmark.Benchmark.Resources.DiskReadWait }}</dd></div>
<div><dt>Disk write wait estimate</dt><dd>{{ duration .Benchmark.Benchmark.Resources.DiskWriteWait }}</dd></div>
<div><dt>Storage read</dt><dd>{{ .Benchmark.Benchmark.Resources.DiskReadBytes }} bytes</dd></div>
<div><dt>Storage written</dt><dd>{{ .Benchmark.Benchmark.Resources.DiskWriteBytes }} bytes</dd></div>
</dl>
<p>Process CPU can exceed wall time when multiple cores are active. The other resource durations are sampled estimates; request tracking covers instrumented Go HTTP clients. Hook timings below are wall time, not per-plugin CPU.</p>
{{ if .Benchmark.Benchmark.Stages }}<h3>Stages</h3><div style="overflow-x:auto"><table><thead><tr><th>Stage</th><th>Wall time</th><th>Process CPU</th><th>Network estimate</th><th>Disk read</th><th>Disk write</th><th>Read bytes</th><th>Written bytes</th></tr></thead><tbody>
{{ range .Benchmark.Benchmark.Stages }}<tr><th scope="row">{{ .Stage }}</th><td>{{ duration .Duration }}</td><td>{{ duration .Resources.ProcessCPU }}</td><td>{{ duration .Resources.NetworkWait }}</td><td>{{ duration .Resources.DiskReadWait }}</td><td>{{ duration .Resources.DiskWriteWait }}</td><td>{{ .Resources.DiskReadBytes }}</td><td>{{ .Resources.DiskWriteBytes }}</td></tr>{{ end }}
</tbody></table></div>{{ end }}
{{ if .Benchmark.Benchmark.Hotspots }}<h3>Slow plugin hooks</h3><div style="overflow-x:auto"><table><thead><tr><th>Stage</th><th>Plugin</th><th>Hook wall time</th></tr></thead><tbody>
{{ range firstHotspots .Benchmark.Benchmark.Hotspots 15 }}<tr><td>{{ .Stage }}</td><td>{{ .Plugin }}</td><td>{{ duration .Duration }}</td></tr>{{ end }}
</tbody></table></div>{{ end }}
{{ if .Benchmark.Benchmark.Requests }}<h3>Slow HTTP requests</h3><div style="overflow-x:auto"><table><thead><tr><th>Plugin</th><th>Duration</th><th>Status</th><th>URL</th></tr></thead><tbody>
{{ range firstRequests .Benchmark.Benchmark.Requests 10 }}<tr><td>{{ .Plugin }}</td><td>{{ duration .Duration }}</td><td>{{ .Status }}</td><td><code>{{ .URL }}</code></td></tr>{{ end }}
</tbody></table></div>{{ end }}
</section>{{ end }}{{ end }}`

func buildDetailTemplateSource() string {
	return strings.Replace(buildDetailHTML, "{{ if .PerfSummary }}", `{{ template "benchmark-report" . }}{{ if .PerfSummary }}`, 1) + benchmarkReportTemplate
}

func firstHotspots(items []buildstats.Hotspot, limit int) []buildstats.Hotspot {
	if len(items) > limit {
		return items[:limit]
	}
	return items
}

func firstRequests(items []buildstats.RequestTiming, limit int) []buildstats.RequestTiming {
	if len(items) > limit {
		return items[:limit]
	}
	return items
}

func formatBenchmarkDuration(duration time.Duration) string {
	if duration < 0 {
		duration = 0
	}
	if duration < time.Second {
		return fmt.Sprintf("%.0f ms", float64(duration)/float64(time.Millisecond))
	}
	return fmt.Sprintf("%.2f s", duration.Seconds())
}
