package plugins

import (
	"errors"
	"fmt"
	"html"
	"strings"

	"gopkg.in/yaml.v3"
)

const labJobSuccess = "success"

type labJobSpec struct {
	Name         string `yaml:"name"`
	Title        string `yaml:"title"`
	Outcome      string `yaml:"outcome"`
	Completions  int    `yaml:"completions"`
	Parallelism  int    `yaml:"parallelism"`
	BackoffLimit int    `yaml:"backoffLimit"`
}

func parseLabJob(decoder *yaml.Decoder) (labFence, error) {
	job := &labJobSpec{Outcome: labJobSuccess, Completions: 1, Parallelism: 1, BackoffLimit: 2}
	if err := decoder.Decode(job); err != nil {
		return labFence{}, errors.New("invalid Job teaching fields")
	}
	if !labClusterName.MatchString(job.Name) || strings.HasSuffix(job.Name, "-") || job.Completions < 1 || job.Completions > 4 ||
		job.Parallelism < 1 || job.Parallelism > 2 || job.Parallelism > job.Completions ||
		job.BackoffLimit < 0 || job.BackoffLimit > 5 || job.Completions+job.BackoffLimit > 6 ||
		(job.Outcome != labJobSuccess && job.Outcome != "failure") {
		return labFence{}, errors.New("job teaching fields exceed the supported subset")
	}
	if job.Title == "" {
		job.Title = "When is the Job complete?"
		if job.Outcome == "failure" {
			job.Title = "When does the Job stop retrying?"
		}
	}
	return labFence{kind: labJobKind, cluster: job.Name, fixture: "job-v1", title: job.Title, job: job}, nil
}

func (f labFence) jobYAML() string {
	j := f.job
	return fmt.Sprintf(`apiVersion: teaching.markata.dev/v1alpha1
kind: Job
name: %s
completions: %d
parallelism: %d
backoffLimit: %d
outcome: %s
# Generated Pods: restartPolicy Never
# Trusted image: markata/finite-%s:1.0`, j.Name, j.Completions, j.Parallelism, j.BackoffLimit, j.Outcome, j.Outcome)
}

func (f labFence) jobComponent() string {
	j := f.job
	return fmt.Sprintf(`<markata-k8s-job data-cluster=%q data-fixture="job-v1" data-outcome=%q data-completions="%d" data-parallelism="%d" data-backoff-limit="%d">
<figure class="k8s-scene k8s-job">
<figcaption class="k8s-scene__head"><small>Finite work / Markata teaching model</small><h3 class="k8s-scene__question">%s</h3>
<p class="k8s-scene__sim">Markata models Job conditions; Pod exits are observed from the engine, not a native Kubernetes Job.</p></figcaption>
<div class="k8s-job__layout"><div>
<div class="k8s-scene__controls"><span data-control="Start Job" data-operation="start">Start Job</span><span data-control="Advance 250 ms" data-operation="advance">Advance 250 ms</span><span data-control="Reset" data-operation="reset">Reset</span></div>
<p data-reason>JavaScript is required. Static example: Pending → Running → Succeeded, or Failed with bounded retries.</p>
<output data-job-status>Markata model status: not started.</output>
<div class="k8s-job__pods" data-job-pods aria-label="Observed native engine Pods">No live Pods observed.</div>
<details><summary>Observed evidence (latest 16 changes)</summary><ol data-job-history></ol></details>
</div><pre class="k8s-job__yaml"><code>%s</code></pre></div>
</figure></markata-k8s-job>`, j.Name, j.Outcome, j.Completions, j.Parallelism, j.BackoffLimit,
		html.EscapeString(f.title), html.EscapeString(f.jobYAML()))
}
