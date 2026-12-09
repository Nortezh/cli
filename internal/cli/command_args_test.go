package cli

import (
	"encoding/json"
	"reflect"
	"testing"
)

func TestDeploymentCommandArgsFlags(t *testing.T) {
	cases := []struct {
		name     string
		method   string
		args     []string
		wantCmd  any
		wantArgs any
	}{
		{"create set", "deployment.create",
			[]string{"deployment", "create", "web", "--location", "bkk-1", "--image", "img:1", "--command", "/app/backoffice", "--args", "serve", "--args=--port=8080"},
			[]any{"/app/backoffice"}, []any{"serve", "--port=8080"}},
		{"create omit", "deployment.create",
			[]string{"deployment", "create", "web", "--location", "bkk-1", "--image", "img:1"},
			nil, nil},
		{"deploy set", "deployment.deploy",
			[]string{"deployment", "deploy", "web", "--image", "img:2", "--command", "/bin/sh", "--command", "-c", "--args", "echo hi"},
			[]any{"/bin/sh", "-c"}, []any{"echo hi"}},
		{"deploy clear", "deployment.deploy",
			[]string{"deployment", "deploy", "web", "--image", "img:2", "--clear-command", "--clear-args"},
			[]any{}, []any{}},
		{"deploy omit", "deployment.deploy",
			[]string{"deployment", "deploy", "web", "--image", "img:2"},
			nil, nil},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			t.Setenv("NTZH_LOCATION", "bkk-1")
			var seen map[string]any
			_, err := runPullSecret(t, map[string]func([]byte) string{
				"deployment.get": getWebDeployment,
				tc.method: func(body []byte) string {
					_ = json.Unmarshal(body, &seen)
					return `{"ok":true,"result":{"id":"1"}}`
				},
			}, "", tc.args...)
			if err != nil {
				t.Fatalf("execute: %v", err)
			}
			if !reflect.DeepEqual(seen["command"], tc.wantCmd) {
				t.Fatalf("command = %#v, want %#v", seen["command"], tc.wantCmd)
			}
			if !reflect.DeepEqual(seen["args"], tc.wantArgs) {
				t.Fatalf("args = %#v, want %#v", seen["args"], tc.wantArgs)
			}
		})
	}
}

func TestDeploymentDeployClearCommandConflict(t *testing.T) {
	t.Setenv("NTZH_LOCATION", "bkk-1")
	_, err := runPullSecret(t, map[string]func([]byte) string{}, "",
		"deployment", "deploy", "web", "--image", "img:2", "--command", "x", "--clear-command")
	if err == nil {
		t.Fatal("expected error")
	}
}
