package cli

import (
	"encoding/json"
	"reflect"
	"strings"
	"testing"
)

func TestDeploymentResourceFlags(t *testing.T) {
	current := `{"ok":true,"result":{"name":"web","image":"img:1","resource":{"requests":{"cpu":"1","memory":"128Mi"},"limits":{"cpu":"1","memory":""}}}}`
	merged512 := map[string]any{
		"requests": map[string]any{"cpu": "1", "memory": "512Mi"},
		"limits":   map[string]any{"cpu": "1", "memory": ""},
	}
	clearedMem := map[string]any{
		"requests": map[string]any{"cpu": "1", "memory": ""},
		"limits":   map[string]any{"cpu": "1", "memory": ""},
	}
	created := map[string]any{
		"requests": map[string]any{"cpu": "1", "memory": "512Mi"},
		"limits":   map[string]any{"cpu": "", "memory": ""},
	}

	cases := []struct {
		name   string
		method string
		args   []string
		get    string
		want   any
	}{
		{"create set", "deployment.create",
			[]string{"deployment", "create", "web", "--location", "bkk-1", "--image", "img:1", "--memory-request", "512Mi", "--cpu-request", "1"},
			"", created},
		{"create omit", "deployment.create",
			[]string{"deployment", "create", "web", "--location", "bkk-1", "--image", "img:1"},
			"", nil},
		{"deploy merge memory", "deployment.deploy",
			[]string{"deployment", "deploy", "web", "--image", "img:2", "--memory-request", "512Mi"},
			current, merged512},
		{"deploy clear memory", "deployment.deploy",
			[]string{"deployment", "deploy", "web", "--image", "img:2", "--memory-request", ""},
			current, clearedMem},
		{"deploy omit", "deployment.deploy",
			[]string{"deployment", "deploy", "web", "--image", "img:2"},
			current, nil},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			t.Setenv("NTZH_LOCATION", "bkk-1")
			var seen map[string]any
			gotGet := 0
			routes := map[string]func([]byte) string{
				tc.method: func(body []byte) string {
					_ = json.Unmarshal(body, &seen)
					return `{"ok":true,"result":{"id":"1"}}`
				},
			}
			if tc.get != "" {
				routes["deployment.get"] = func([]byte) string {
					gotGet++
					return tc.get
				}
			}
			_, err := runPullSecret(t, routes, "", tc.args...)
			if err != nil {
				t.Fatalf("execute: %v", err)
			}
			if !reflect.DeepEqual(seen["resource"], tc.want) {
				t.Fatalf("resource = %#v, want %#v", seen["resource"], tc.want)
			}
			if tc.get != "" && gotGet != 1 {
				t.Fatalf("deployment.get calls = %d, want 1", gotGet)
			}
			if tc.get == "" && gotGet != 0 {
				t.Fatalf("deployment.get calls = %d, want 0", gotGet)
			}
		})
	}
}

func TestDeploymentGetResources(t *testing.T) {
	t.Setenv("NTZH_LOCATION", "bkk-1")
	out, err := runPullSecret(t, map[string]func([]byte) string{
		"deployment.get": func([]byte) string {
			return `{"ok":true,"result":{"name":"web","resource":{"requests":{"cpu":"1","memory":"512Mi"},"limits":{"cpu":"1","memory":"1Gi"}}}}`
		},
	}, "", "deployment", "get", "web")
	if err != nil {
		t.Fatalf("execute: %v", err)
	}
	for _, want := range []string{"cpu: 1", "cpu_limit: 1", "memory: 512Mi", "memory_limit: 1Gi"} {
		if !strings.Contains(out, want) {
			t.Fatalf("missing %q in: %s", want, out)
		}
	}
}
