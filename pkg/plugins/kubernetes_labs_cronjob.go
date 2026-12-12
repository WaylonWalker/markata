package plugins

import (
	"errors"
	"fmt"
	"html"
	"regexp"
	"strconv"
	"strings"

	"gopkg.in/yaml.v3"
)

var labCronSchedule = regexp.MustCompile(`^(\*|\*/[1-9][0-9]?|(?:0|[1-9][0-9]?)(?:,(?:0|[1-9][0-9]?))*) \* \* \* \*$`)

type labCronJobSpec struct {
	Name                       string `yaml:"name"`
	Title                      string `yaml:"title"`
	Schedule                   string `yaml:"schedule"`
	Suspend                    bool   `yaml:"suspend"`
	StartingDeadlineSeconds    int    `yaml:"startingDeadlineSeconds"`
	MaxMissedRuns              int    `yaml:"maxMissedRuns"`
	MaxRuns                    int    `yaml:"maxRuns"`
	SuccessfulJobsHistoryLimit int    `yaml:"successfulJobsHistoryLimit"`
	FailedJobsHistoryLimit     int    `yaml:"failedJobsHistoryLimit"`
	Outcome                    string `yaml:"outcome"`
}

func validLabCronSchedule(schedule string) bool {
	if !labCronSchedule.MatchString(schedule) {
		return false
	}
	minute := strings.Split(schedule, " ")[0]
	if minute == "*" {
		return true
	}
	if strings.HasPrefix(minute, "*/") {
		step, err := strconv.Atoi(minute[2:])
		return err == nil && step <= 59
	}
	previous := -1
	for _, part := range strings.Split(minute, ",") {
		value, err := strconv.Atoi(part)
		if err != nil || value > 59 || value <= previous {
			return false
		}
		previous = value
	}
	return true
}

func parseLabCronJob(decoder *yaml.Decoder) (labFence, error) {
	c := &labCronJobSpec{Schedule: "* * * * *", StartingDeadlineSeconds: 120,
		MaxMissedRuns: 1, MaxRuns: 2, SuccessfulJobsHistoryLimit: 1, FailedJobsHistoryLimit: 1, Outcome: labJobSuccess}
	if err := decoder.Decode(c); err != nil {
		return labFence{}, errors.New("invalid CronJob teaching fields")
	}
	if !labClusterName.MatchString(c.Name) || strings.HasSuffix(c.Name, "-") ||
		!validLabCronSchedule(c.Schedule) || c.StartingDeadlineSeconds < 0 || c.StartingDeadlineSeconds > 120 ||
		c.MaxMissedRuns < 1 || c.MaxMissedRuns > 2 || c.MaxRuns < 1 || c.MaxRuns > 5 ||
		c.SuccessfulJobsHistoryLimit < 0 || c.SuccessfulJobsHistoryLimit > 5 ||
		c.FailedJobsHistoryLimit < 0 || c.FailedJobsHistoryLimit > 5 ||
		(c.Outcome != labJobSuccess && c.Outcome != labJobFailure) {
		return labFence{}, errors.New("CronJob teaching fields exceed the supported subset")
	}
	if c.Title == "" {
		c.Title = "When does the schedule create a Job?"
	}
	return labFence{kind: labCronJobKind, cluster: c.Name, fixture: "cronjob-v1", title: c.Title, cronJob: c}, nil
}

func (f labFence) cronJobComponent() string {
	c := f.cronJob
	registryYAML := fmt.Sprintf(`apiVersion: teaching.markata.dev/v1alpha1
kind: CronJob
name: %s
schedule: %q
suspend: %t
concurrencyPolicy: Forbid
startingDeadlineSeconds: %d
maxMissedRuns: %d
maxRuns: %d
successfulJobsHistoryLimit: %d
failedJobsHistoryLimit: %d
job:
  completions: 1
  parallelism: 1
  backoffLimit: 0
  outcome: %s`, c.Name, c.Schedule, c.Suspend, c.StartingDeadlineSeconds, c.MaxMissedRuns,
		c.MaxRuns, c.SuccessfulJobsHistoryLimit, c.FailedJobsHistoryLimit, c.Outcome)
	return fmt.Sprintf(`<section data-markata-k8s-scope>
<markata-k8s-cronjob data-cluster=%q data-fixture="cronjob-v1" data-schedule=%q data-suspend="%t" data-deadline="%d" data-missed="%d" data-runs="%d" data-success-history="%d" data-failure-history="%d" data-outcome=%q>
<figure class="k8s-scene k8s-job k8s-cronjob">
<div class="k8s-scene__main">
<figcaption class="k8s-scene__head"><h3 class="k8s-scene__question">%s</h3>
<p class="k8s-scene__sim">Markata CronJob model · UTC engine clock · job-v1 Pods.</p>
<output class="k8s-scene__status">Not started.</output></figcaption>
<div class="k8s-scene__stage k8s-job__stage">
<div class="k8s-cronjob__clock"><div><span>Engine clock · UTC</span><strong data-cron-clock>Start to see the clock</strong></div><div><span>Next minute boundary</span><strong data-cron-next>Not started</strong></div></div>
<div class="k8s-cronjob__schedule" data-cron-schedule aria-label="Markata schedule decisions" hidden></div>
<div class="k8s-cronjob__score" data-cron-count>Start to observe registry Jobs.</div>
<div class="k8s-job__pods" data-cron-jobs aria-label="Retained Markata Jobs and observed native Pods">No live Jobs before Start.</div>
</div>
<div class="k8s-scene__controls"><span data-control="Start CronJob" data-operation="start">Start CronJob</span><span data-control="Advance to next minute" data-operation="advance-minute">Advance to next minute</span><span data-control="Advance 1 second" data-operation="advance-second">Advance 1 second</span><span data-control="Suspend" data-operation="suspend">Suspend</span><span data-control="Reset" data-operation="reset">Reset</span></div>
<p class="k8s-scene__reason" data-reason>JavaScript is required. Predicted sequence: a UTC boundary creates a Markata Job; an active Job forbids the next run; terminal history is trimmed to its limit. No live evidence is shown.</p>
<details class="k8s-scene__evidence"><summary>Observed evidence (latest 16 changes)</summary><ol class="k8s-scene__ledger" data-cron-history></ol></details>
</div>
<details class="k8s-scene__yaml" open><summary>YAML <span class="k8s-scene__yaml-label">Teaching registry</span></summary><pre tabindex="0"><code>%s</code></pre></details>
</figure></markata-k8s-cronjob></section>`, c.Name, html.EscapeString(c.Schedule), c.Suspend,
		c.StartingDeadlineSeconds, c.MaxMissedRuns, c.MaxRuns, c.SuccessfulJobsHistoryLimit,
		c.FailedJobsHistoryLimit, c.Outcome, html.EscapeString(c.Title), html.EscapeString(registryYAML))
}
