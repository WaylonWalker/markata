package plugins

import (
	"strings"
	"testing"
)

func TestKubernetesLab_JobLesson(t *testing.T) {
	body := `<pre><code class="language-k8s-job">name: finish
outcome: success
completions: 1
parallelism: 1
backoffLimit: 2
</code></pre>`
	rendered, live, err := renderLabFences(body)
	if err != nil || !live {
		t.Fatalf("render Job: live=%v err=%v", live, err)
	}
	for _, text := range []string{"markata-k8s-job", "Markata Job model", "observed Pod exits",
		"restartPolicy Never", "data-job-pods", "data-job-history", "JavaScript is required",
		"k8s-scene__stage", "data-job-count", "data-job-timeline", "data-job-markers", "k8s-scene__yaml"} {
		if !strings.Contains(rendered, text) {
			t.Errorf("missing %q", text)
		}
	}
	for _, fields := range []string{"image: bad", "completions: 5", "parallelism: 2",
		"backoffLimit: 6", "outcome: bad", "completions: 4\nbackoffLimit: 3", "name: duplicate\nname: duplicate"} {
		_, _, err := renderLabFences(`<pre><code class="language-k8s-job">name: batch
` + fields + `</code></pre>`)
		if err == nil {
			t.Errorf("accepted unsupported fields %q", fields)
		}
	}
	_, _, err = renderLabFences(strings.ReplaceAll(body, "finish", "trailing-"))
	if err == nil {
		t.Error("accepted a Job name the runtime rejects")
	}
	_, _, err = renderLabFences(body + body)
	if err == nil {
		t.Error("accepted duplicate Job identity")
	}
	_, _, err = renderLabFences(body + strings.ReplaceAll(body, "finish", "retry") +
		strings.ReplaceAll(body, "finish", "third"))
	if err == nil {
		t.Error("accepted a third teaching lab")
	}
}
