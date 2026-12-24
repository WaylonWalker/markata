package plugins

import (
	"errors"
	"fmt"
	"html"
	"strings"

	"gopkg.in/yaml.v3"
)

const (
	labJobSuccess = "success"
	labJobFailure = "failure"
)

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
		(job.Outcome != labJobSuccess && job.Outcome != labJobFailure) {
		return labFence{}, errors.New("job teaching fields exceed the supported subset")
	}
	if job.Title == "" {
		job.Title = "When is the Job complete?"
		if job.Outcome == labJobFailure {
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
<div class="k8s-scene__main">
<figcaption class="k8s-scene__head"><h3 class="k8s-scene__question">%s</h3>
<p class="k8s-scene__sim">Markata Job model · observed Pod exits.</p>
<output class="k8s-scene__status" data-job-status>Not started.</output></figcaption>
<div class="k8s-scene__stage k8s-job__stage">
<div class="k8s-job__score"><div><span class="k8s-scene__count" data-job-count>—</span> <span data-job-count-label>observed exits</span></div><span class="k8s-job__condition" data-job-condition>Not started</span></div>
<div class="k8s-job__pods" data-job-pods aria-label="Observed native engine Pod attempts">Start to observe the first attempt.</div>
</div>
<div class="k8s-scene__tape k8s-job__timeline" data-job-timeline role="group" aria-label="Observed attempt timeline" hidden>
<div class="k8s-job__markers" data-job-markers aria-label="Observed exits"></div>
<div class="k8s-scene__tape-track" data-job-rows></div>
<p class="k8s-job__axis"><span>0 s</span><span data-job-time>Observation clock steps</span></p>
</div>
<div class="k8s-scene__controls"><span data-control="Start Job" data-operation="start">Start Job</span><span data-control="Advance 250 ms" data-operation="advance">Advance 250 ms</span><span data-control="Reset" data-operation="reset">Reset</span></div>
<p class="k8s-scene__reason" data-reason>JavaScript is required. Recorded sequence: Pending → Running → Succeeded, or Failed with bounded retries.</p>
<details class="k8s-scene__evidence"><summary>Observed evidence (latest 16 changes)</summary><ol class="k8s-scene__ledger" data-job-history></ol></details>
</div>
<details class="k8s-scene__yaml" open><summary>YAML <span class="k8s-scene__yaml-label">Teaching registry</span></summary><pre tabindex="0"><code>%s</code></pre></details>
</figure></markata-k8s-job>`, j.Name, j.Outcome, j.Completions, j.Parallelism, j.BackoffLimit,
		html.EscapeString(f.title), html.EscapeString(f.jobYAML()))
}
