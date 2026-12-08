package cli

import (
	"encoding/json"
	"reflect"
	"strings"
	"testing"
)

func TestEnvGroupCreate(t *testing.T) {
	cases := []struct {
		name     string
		args     []string
		wantData map[string]any
		wantOut  string
	}{
		{"with env", []string{"--set-env", "A=1", "--set-env", "B=2"}, map[string]any{"A": "1", "B": "2"}, "env group created: shared (id=9, variables=2)"},
		{"no env", nil, map[string]any{}, "env group created: shared (id=9, variables=0)"},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			var seen map[string]any
			out, err := runPullSecret(t, map[string]func([]byte) string{
				"envgroup.create": func(body []byte) string {
					_ = json.Unmarshal(body, &seen)
					return `{"ok":true,"result":{"id":"9"}}`
				},
			}, "", append([]string{"envgroup", "create", "shared"}, tc.args...)...)
			if err != nil {
				t.Fatalf("execute: %v", err)
			}
			if seen["project"] != "p-slug" || seen["name"] != "shared" || !reflect.DeepEqual(seen["data"], tc.wantData) {
				t.Fatalf("body: %#v", seen)
			}
			if !strings.Contains(out, tc.wantOut) {
				t.Fatalf("got %q", out)
			}
		})
	}
}

func TestEnvGroupUpdateMerges(t *testing.T) {
	var seen map[string]any
	out, err := runPullSecret(t, map[string]func([]byte) string{
		"envgroup.get": func([]byte) string {
			return `{"ok":true,"result":{"id":"9","name":"shared","data":{"A":"1","B":"2"}}}`
		},
		"envgroup.update": func(body []byte) string {
			_ = json.Unmarshal(body, &seen)
			return `{"ok":true,"result":null}`
		},
	}, "", "envgroup", "update", "shared", "--set-env", "A=9", "--set-env", "C=3", "--remove-env", "B")
	if err != nil {
		t.Fatalf("execute: %v", err)
	}
	want := map[string]any{"A": "9", "C": "3"}
	if seen["project"] != "p-slug" || seen["name"] != "shared" || !reflect.DeepEqual(seen["data"], want) {
		t.Fatalf("body: %#v", seen)
	}
	if !strings.Contains(out, "env group updated: shared (variables=2)") {
		t.Fatalf("got %q", out)
	}
}

func TestEnvGroupUpdateNothing(t *testing.T) {
	called := false
	_, err := runPullSecret(t, map[string]func([]byte) string{
		"envgroup.update": func([]byte) string {
			called = true
			return `{"ok":true,"result":null}`
		},
	}, "", "envgroup", "update", "shared")
	if err == nil || !strings.Contains(err.Error(), "nothing to update") {
		t.Fatalf("error = %v", err)
	}
	if called {
		t.Fatal("envgroup.update was called")
	}
}

func TestEnvGroupGet(t *testing.T) {
	const detail = `{"ok":true,"result":{"id":"9","project":"p-slug","name":"shared","data":{"A":"val-a"},"linkedDeployments":[{"id":"1","name":"web","location":"bkk-1"}]}}`
	cases := []struct {
		format string
		key    string
	}{
		{"toon", "env.a"},
		{"table", "ENV:A"},
		{"json", `"A"`},
	}
	for _, tc := range cases {
		t.Run(tc.format, func(t *testing.T) {
			out, err := runPullSecret(t, map[string]func([]byte) string{
				"envgroup.get": func([]byte) string { return detail },
			}, "", "envgroup", "get", "shared", "--output", tc.format)
			if err != nil {
				t.Fatalf("execute: %v", err)
			}
			for _, s := range []string{"val-a", "web", tc.key} {
				if !strings.Contains(out, s) {
					t.Fatalf("missing %q in %q", s, out)
				}
			}
		})
	}
}

func TestEnvGroupList(t *testing.T) {
	cases := []struct {
		name  string
		items string
		want  []string
	}{
		{"items", `[{"id":"9","name":"shared","variableCount":2}]`, []string{"envGroups[", "shared", "count:"}},
		{"empty", `[]`, []string{"envGroups: 0 found"}},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			out, err := runPullSecret(t, map[string]func([]byte) string{
				"envgroup.list": func([]byte) string {
					return `{"ok":true,"result":{"items":` + tc.items + `,"paginate":{"next":false}}}`
				},
			}, "", "envgroup", "list")
			if err != nil {
				t.Fatalf("execute: %v", err)
			}
			for _, s := range tc.want {
				if !strings.Contains(out, s) {
					t.Fatalf("missing %q in %q", s, out)
				}
			}
		})
	}
}

func TestEnvGroupDelete(t *testing.T) {
	var seen map[string]any
	out, err := runPullSecret(t, map[string]func([]byte) string{
		"envgroup.delete": func(body []byte) string {
			_ = json.Unmarshal(body, &seen)
			return `{"ok":true,"result":null}`
		},
	}, "", "envgroup", "delete", "shared")
	if err != nil {
		t.Fatalf("execute: %v", err)
	}
	if !reflect.DeepEqual(seen, map[string]any{"project": "p-slug", "name": "shared"}) {
		t.Fatalf("body: %#v", seen)
	}
	if !strings.Contains(out, "env group deleted: shared") {
		t.Fatalf("got %q", out)
	}
}
