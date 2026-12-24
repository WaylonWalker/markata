package plugins

import (
	"strings"
	"testing"
)

func TestKubernetesLab_VolumeLesson(t *testing.T) {
	fence := func(name, moment string) string {
		return `<pre><code class="language-k8s-volume">name: ` + name + "\nmoment: " + moment + `</code></pre>`
	}
	body := fence("binding", "binding") + fence("persistence", "persistence") + fence("fencing", "fencing")
	rendered, live, err := renderLabFences(body)
	if err != nil || !live {
		t.Fatalf("volume lesson: live=%v err=%v", live, err)
	}
	if strings.Count(rendered, "<markata-k8s-volume ") != 3 || strings.Contains(rendered, "data-markata-k8s-scope") {
		t.Fatal("three volume questions must share the containing flat scope")
	}
	for _, text := range []string{"Markata teaching", "ReadWriteOnce", "Retain", "data-volume-cards",
		"data-volume-history", "Teaching registry", "JavaScript is required", "SHA-256", "k8s-scene__yaml"} {
		if !strings.Contains(rendered, text) {
			t.Errorf("missing %q", text)
		}
	}
	for _, bad := range []string{"moment: other", "capacity: 1234", "image: arbitrary", "name: -bad", "name: a\nname: a"} {
		_, _, err := renderLabFences(`<pre><code class="language-k8s-volume">name: sample
` + bad + `</code></pre>`)
		if err == nil {
			t.Errorf("accepted unsupported input %q", bad)
		}
	}
	for _, bad := range []string{body + fence("fourth", "binding"), fence("same", "binding") + fence("same", "persistence")} {
		if _, _, err := renderLabFences(bad); err == nil {
			t.Error("accepted excessive or duplicate volume identities")
		}
	}
}
