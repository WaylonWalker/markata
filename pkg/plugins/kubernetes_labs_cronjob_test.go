package plugins

import (
	"strings"
	"testing"
)

func TestKubernetesLab_CronJobLesson(t *testing.T) {
	body := `<pre><code class="language-k8s-cronjob">name: schedule
schedule: "*/2 * * * *"
successfulJobsHistoryLimit: 0
</code></pre>`
	rendered, live, err := renderLabFences(body)
	if err != nil || !live {
		t.Fatalf("render CronJob: live=%v err=%v", live, err)
	}
	for _, text := range []string{"markata-k8s-cronjob", "Markata CronJob model", "data-cron-clock",
		"data-cron-next", "data-cron-jobs", "data-cron-history", "JavaScript is required",
		"k8s-scene__stage", "concurrencyPolicy: Forbid", "Teaching registry"} {
		if !strings.Contains(rendered, text) {
			t.Errorf("missing %q", text)
		}
		if strings.Contains(rendered, "data-markata-k8s-scope") {
			t.Fatal("a CronJob component must not emit a nested scope root")
		}
	}
	for _, fields := range []string{"image: bad", "concurrencyPolicy: Replace", "maxRuns: 6",
		"maxMissedRuns: 3", "successfulJobsHistoryLimit: -1", "startingDeadlineSeconds: 121",
		"schedule: '@daily'", "schedule: '01 * * * *'", "schedule: '2,1 * * * *'",
		"suspend: nope", "name: duplicate\nname: duplicate"} {
		_, _, err := renderLabFences(`<pre><code class="language-k8s-cronjob">name: batch
` + fields + `</code></pre>`)
		if err == nil {
			t.Errorf("accepted unsupported fields %q", fields)
		}
	}
	_, _, err = renderLabFences(body + body)
	if err == nil {
		t.Error("accepted duplicate CronJob identity")
	}
	three := body + strings.ReplaceAll(body, "name: schedule", "name: overlap") +
		strings.ReplaceAll(body, "name: schedule", "name: history")
	rendered, _, err = renderLabFences(three)
	if err != nil || strings.Count(rendered, "<markata-k8s-cronjob ") != 3 ||
		strings.Contains(rendered, "data-markata-k8s-scope") {
		t.Fatalf("three questions share the containing scope without nested roots: %v", err)
	}
	_, _, err = renderLabFences(three + strings.ReplaceAll(body, "name: schedule", "name: fourth"))
	if err == nil {
		t.Error("accepted more than three CronJob scenes")
	}
}
