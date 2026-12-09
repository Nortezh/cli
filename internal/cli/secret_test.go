package cli

import (
	"encoding/json"
	"reflect"
	"strings"
	"testing"
	"time"
)

const (
	revSecretList = `{"ok":true,"result":{"items":[{"id":"99","name":"DB-Password","valueRevision":3}],"paginate":{"next":false}}}`
	twoDeployList = `{"ok":true,"result":{"items":[{"name":"web","location":"bkk-1"},{"name":"api","location":"bkk-1"}]}}`
	syncedTarget  = `{"ok":true,"result":{"items":[{"secretId":"99","location":"bkk-1","desiredRevision":4,"confirmedRevision":4,"status":"synced"}]}}`
	staleTarget   = `{"ok":true,"result":{"items":[{"secretId":"99","location":"bkk-1","desiredRevision":4,"confirmedRevision":3,"status":"synced"}]}}`
)

// secretUpdateDeployments: web binds secret 99, api binds another secret.
var secretUpdateDeployments = map[string]string{
	"web": `{"name":"web","image":"web:1","secretEnvs":[{"envName":"DB_PASSWORD","secretId":"99"}]}`,
	"api": `{"name":"api","image":"api:7","secretEnvs":[{"envName":"TOKEN","secretId":"77"}]}`,
}

func TestSecretUpdateRedeploysBound(t *testing.T) {
	fastSecretSync(t, 5*time.Second)
	var updated, listed map[string]any
	var deploys []map[string]any
	targetLists := 0
	out, err := runPullSecret(t, fakeDeployments(map[string]func([]byte) string{
		"secret.list": func([]byte) string { return revSecretList },
		"secret.update": func(body []byte) string {
			_ = json.Unmarshal(body, &updated)
			return `{"ok":true,"result":{"id":"99","name":"db-password","valueRevision":4}}`
		},
		"deployment.list": func(body []byte) string {
			_ = json.Unmarshal(body, &listed)
			return twoDeployList
		},
		"secret.target.list": func([]byte) string {
			targetLists++
			if targetLists == 1 {
				return staleTarget
			}
			return syncedTarget
		},
	}, secretUpdateDeployments, &deploys), "", "secret", "update", "db-password", "--value", "s3cret")
	if err != nil {
		t.Fatalf("execute: %v", err)
	}
	wantUpdate := map[string]any{"project": "p-slug", "id": "99", "value": "s3cret", "expectedRevision": float64(3)}
	if !reflect.DeepEqual(updated, wantUpdate) {
		t.Fatalf("secret.update body: %#v", updated)
	}
	wantList := map[string]any{"project": "p-slug", "paginate": map[string]any{"page": float64(1), "perPage": float64(40)}}
	if !reflect.DeepEqual(listed, wantList) {
		t.Fatalf("deployment.list body: %#v", listed)
	}
	if targetLists != 2 {
		t.Fatalf("secret.target.list calls = %d, want 2", targetLists)
	}
	if len(deploys) != 1 {
		t.Fatalf("deploys = %d, want 1", len(deploys))
	}
	checkRedeploy(t, deploys[0], "bkk-1", "web", "web:1", nil)
	if !strings.Contains(out, "secret updated: db-password (revision=4)") || !strings.Contains(out, "web: redeploying web:1") {
		t.Fatalf("got %q", out)
	}
	if strings.Contains(out, "s3cret") || strings.Contains(out, "api:") {
		t.Fatalf("got %q", out)
	}
}

func TestSecretUpdate(t *testing.T) {
	cases := []struct {
		name        string
		args        []string
		wantErr     string
		wantOut     string
		wantUpdate  bool
		wantList    bool
		wantDeploys int
	}{
		{"missing value", []string{"db-password"}, "--value is required", "", false, false, 0},
		{"unknown secret", []string{"x", "--value", "v"}, `secret "x" not found`, "", false, false, 0},
		{"no redeploy", []string{"db-password", "--value", "v", "--no-redeploy"}, "", "Redeploy the deployments", true, false, 0},
		{"target not ready", []string{"db-password", "--value", "v"}, "is not ready at bkk-1", "secret updated", true, true, 0},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			fastSecretSync(t, 20*time.Millisecond)
			var updateCalled, listCalled bool
			var deploys []map[string]any
			out, err := runPullSecret(t, fakeDeployments(map[string]func([]byte) string{
				"secret.list": func([]byte) string { return revSecretList },
				"secret.update": func([]byte) string {
					updateCalled = true
					return `{"ok":true,"result":{"id":"99","name":"db-password","valueRevision":4}}`
				},
				"deployment.list": func([]byte) string {
					listCalled = true
					return twoDeployList
				},
				"secret.target.list": func([]byte) string { return staleTarget },
			}, secretUpdateDeployments, &deploys), "", append([]string{"secret", "update"}, tc.args...)...)
			if tc.wantErr == "" && err != nil {
				t.Fatalf("execute: %v", err)
			}
			if tc.wantErr != "" && (err == nil || !strings.Contains(err.Error(), tc.wantErr)) {
				t.Fatalf("error = %v, want %q", err, tc.wantErr)
			}
			if !strings.Contains(out, tc.wantOut) {
				t.Fatalf("missing %q in %q", tc.wantOut, out)
			}
			if updateCalled != tc.wantUpdate || listCalled != tc.wantList || len(deploys) != tc.wantDeploys {
				t.Fatalf("secret.update=%v deployment.list=%v deploys=%d", updateCalled, listCalled, len(deploys))
			}
		})
	}
}
