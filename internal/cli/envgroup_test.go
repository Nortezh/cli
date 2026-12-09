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

const linkedEnvGroup = `{"ok":true,"result":{"id":"9","name":"shared","data":{"A":"1"},"linkedDeployments":[{"id":"1","name":"web","location":"bkk-1"},{"id":"2","name":"api","location":"sgp-1"}]}}`

// fakeDeployments serves deployment.get from details keyed by name and
// records every deployment.deploy body in *deploys.
func fakeDeployments(routes map[string]func([]byte) string, details map[string]string, deploys *[]map[string]any) map[string]func([]byte) string {
	routes["deployment.get"] = func(body []byte) string {
		var p struct{ Name string }
		_ = json.Unmarshal(body, &p)
		d, ok := details[p.Name]
		if !ok {
			return `{"ok":false,"error":{"code":"NOT_FOUND","message":"deployment not found"}}`
		}
		return `{"ok":true,"result":` + d + `}`
	}
	routes["deployment.deploy"] = func(body []byte) string {
		var seen map[string]any
		_ = json.Unmarshal(body, &seen)
		*deploys = append(*deploys, seen)
		return `{"ok":true,"result":null}`
	}
	return routes
}

// checkRedeploy fails unless body redeploys the current image with only the
// mount secret paths copied, and every other deploy field null.
func checkRedeploy(t *testing.T, body map[string]any, location, name, image string, secretPaths any) {
	t.Helper()
	want := map[string]any{"project": "p-slug", "location": location, "name": name, "image": image, "mountDataSecretPaths": secretPaths}
	for k, v := range body {
		w, ok := want[k]
		if !ok && v != nil {
			t.Fatalf("deploy %s: field %q = %#v, want null", name, k, v)
		}
		if ok && !reflect.DeepEqual(v, w) {
			t.Fatalf("deploy %s: field %q = %#v, want %#v", name, k, v, w)
		}
	}
}

func TestEnvGroupUpdateRedeploysLinked(t *testing.T) {
	var deploys []map[string]any
	out, err := runPullSecret(t, fakeDeployments(map[string]func([]byte) string{
		"envgroup.get":    func([]byte) string { return linkedEnvGroup },
		"envgroup.update": func([]byte) string { return `{"ok":true,"result":null}` },
	}, map[string]string{
		"web": `{"name":"web","image":"web:1","env":{"X":"1"},"envGroups":["shared"],"secretEnvs":[{"envName":"P","secretId":"99"}],"mountDataSecretPaths":{"/etc/key":{}}}`,
		"api": `{"name":"api","image":"api:7"}`,
	}, &deploys), "", "envgroup", "update", "shared", "--set-env", "A=2")
	if err != nil {
		t.Fatalf("execute: %v", err)
	}
	if len(deploys) != 2 {
		t.Fatalf("deploys = %d, want 2", len(deploys))
	}
	checkRedeploy(t, deploys[0], "bkk-1", "web", "web:1", map[string]any{"/etc/key": map[string]any{}})
	checkRedeploy(t, deploys[1], "sgp-1", "api", "api:7", nil)
	for _, s := range []string{"web: redeploying web:1", "api: redeploying api:7"} {
		if !strings.Contains(out, s) {
			t.Fatalf("missing %q in %q", s, out)
		}
	}
}

func TestEnvGroupUpdateNoRedeploy(t *testing.T) {
	var deploys []map[string]any
	out, err := runPullSecret(t, fakeDeployments(map[string]func([]byte) string{
		"envgroup.get":    func([]byte) string { return linkedEnvGroup },
		"envgroup.update": func([]byte) string { return `{"ok":true,"result":null}` },
	}, map[string]string{"web": `{"name":"web","image":"web:1"}`, "api": `{"name":"api","image":"api:7"}`}, &deploys),
		"", "envgroup", "update", "shared", "--set-env", "A=2", "--no-redeploy")
	if err != nil {
		t.Fatalf("execute: %v", err)
	}
	if len(deploys) != 0 {
		t.Fatalf("deploys = %d, want 0", len(deploys))
	}
	if !strings.Contains(out, "Redeploy the linked deployments") || strings.Contains(out, "redeploying") {
		t.Fatalf("got %q", out)
	}
}

func TestEnvGroupUpdateRedeployErrorContinues(t *testing.T) {
	var deploys []map[string]any
	out, err := runPullSecret(t, fakeDeployments(map[string]func([]byte) string{
		"envgroup.get":    func([]byte) string { return linkedEnvGroup },
		"envgroup.update": func([]byte) string { return `{"ok":true,"result":null}` },
	}, map[string]string{"api": `{"name":"api","image":"api:7"}`}, &deploys),
		"", "envgroup", "update", "shared", "--set-env", "A=2")
	if err == nil || !strings.Contains(err.Error(), "deployment not found") {
		t.Fatalf("error = %v", err)
	}
	if len(deploys) != 1 {
		t.Fatalf("deploys = %d, want 1", len(deploys))
	}
	checkRedeploy(t, deploys[0], "sgp-1", "api", "api:7", nil)
	if !strings.Contains(out, "api: redeploying api:7") {
		t.Fatalf("got %q", out)
	}
}
