package cli

import (
	"bytes"
	"context"
	"encoding/json"
	"io"
	"net/http"
	"net/http/httptest"
	"reflect"
	"strings"
	"testing"
	"time"

	"github.com/nortezh/cli/internal/auth"
)

func setupAuthed(t *testing.T) string {
	t.Helper()
	dir := t.TempDir()
	t.Setenv("NTZH_CONFIG_DIR", dir)
	if err := auth.Save(&auth.BearerCreds{Token: "tkn"}); err != nil {
		t.Fatalf("seed: %v", err)
	}
	return dir
}

// newFakeBackend serves arpc-style routes under /user/<route>.
func newFakeBackend(t *testing.T, routes map[string]func(body []byte) string) *httptest.Server {
	t.Helper()
	mux := http.NewServeMux()
	for path, handler := range routes {
		h := handler
		mux.HandleFunc("/user/"+path, func(w http.ResponseWriter, r *http.Request) {
			b, _ := io.ReadAll(r.Body)
			_, _ = w.Write([]byte(h(b)))
		})
	}
	srv := httptest.NewServer(mux)
	t.Cleanup(srv.Close)
	return srv
}

func getWebDeployment([]byte) string { return `{"ok":true,"result":{"name":"web"}}` }

func TestProjectList_Table(t *testing.T) {
	_ = setupAuthed(t)
	srv := newFakeBackend(t, map[string]func([]byte) string{
		"project.list": func([]byte) string {
			return `{"ok":true,"result":{"items":[{"id":"p1","name":"alpha"},{"id":"p2","name":"beta"}]}}`
		},
	})

	cmd := NewRootCmd("test", "none", "unknown")
	cmd.SetArgs([]string{"project", "list", "--server", srv.URL})
	var out bytes.Buffer
	cmd.SetOut(&out)
	if err := cmd.ExecuteContext(context.Background()); err != nil {
		t.Fatalf("execute: %v", err)
	}
	if !strings.Contains(out.String(), "alpha") || !strings.Contains(out.String(), "beta") {
		t.Fatalf("table missing rows: %s", out.String())
	}
}

func TestDeploymentList_RequiresProject(t *testing.T) {
	_ = setupAuthed(t)
	t.Setenv("NTZH_PROJECT", "")
	srv := newFakeBackend(t, nil)
	cmd := NewRootCmd("test", "none", "unknown")
	cmd.SetArgs([]string{"deployment", "list", "--server", srv.URL})
	err := cmd.Execute()
	if err == nil || !strings.Contains(err.Error(), "project") {
		t.Fatalf("expected project required error, got %v", err)
	}
}

func TestDeploymentList_Happy(t *testing.T) {
	_ = setupAuthed(t)
	srv := newFakeBackend(t, map[string]func([]byte) string{
		"project.list": func([]byte) string {
			return `{"ok":true,"result":{"items":[{"id":"proj-1","no":"alpha-slug","name":"alpha"}]}}`
		},
		"deployment.list": func(body []byte) string {
			var p struct {
				Project string `json:"project"`
			}
			_ = json.Unmarshal(body, &p)
			if p.Project != "alpha-slug" {
				return `{"ok":false,"error":{"code":"BAD","message":"expected alpha-slug"}}`
			}
			return `{"ok":true,"result":{"items":[{"name":"web","type":"WebService","actionStatus":"running"}]}}`
		},
	})

	cmd := NewRootCmd("test", "none", "unknown")
	cmd.SetArgs([]string{"deployment", "list", "--server", srv.URL, "--project", "alpha"})
	var out bytes.Buffer
	cmd.SetOut(&out)
	if err := cmd.Execute(); err != nil {
		t.Fatalf("execute: %v", err)
	}
	if !strings.Contains(out.String(), "web") || !strings.Contains(out.String(), "running") {
		t.Fatalf("got %q", out.String())
	}
}

func TestDeploymentGet_JSON(t *testing.T) {
	_ = setupAuthed(t)
	t.Setenv("NTZH_LOCATION", "bkk-1")
	srv := newFakeBackend(t, map[string]func([]byte) string{
		"project.list": func([]byte) string {
			return `{"ok":true,"result":{"items":[{"id":"p","name":"alpha"}]}}`
		},
		"deployment.get": func(body []byte) string {
			var p struct {
				Project, Location, Name string
			}
			_ = json.Unmarshal(body, &p)
			if p.Location != "bkk-1" || p.Name != "web" {
				return `{"ok":false,"error":{"code":"X","message":"bad body"}}`
			}
			return `{"ok":true,"result":{"name":"web","revision":7,"minReplica":1,"maxReplica":3}}`
		},
	})

	cmd := NewRootCmd("test", "none", "unknown")
	cmd.SetArgs([]string{"deployment", "get", "web",
		"--server", srv.URL, "--project", "alpha", "--output", "json"})
	var out bytes.Buffer
	cmd.SetOut(&out)
	if err := cmd.Execute(); err != nil {
		t.Fatalf("execute: %v", err)
	}
	var d map[string]any
	if err := json.Unmarshal(out.Bytes(), &d); err != nil {
		t.Fatalf("not json: %s", out.String())
	}
	if d["name"] != "web" {
		t.Fatalf("got %v", d)
	}
}

func TestDeploymentDeploy(t *testing.T) {
	_ = setupAuthed(t)
	t.Setenv("NTZH_LOCATION", "bkk-1")
	srv := newFakeBackend(t, map[string]func([]byte) string{
		"project.list": func([]byte) string {
			return `{"ok":true,"result":{"items":[{"id":"p","no":"p-slug","name":"alpha"}]}}`
		},
		"deployment.get": getWebDeployment,
		"deployment.deploy": func(body []byte) string {
			var p struct {
				Project, Location, Name, Image string
			}
			_ = json.Unmarshal(body, &p)
			if p.Project != "p-slug" || p.Location != "bkk-1" || p.Name != "web" || p.Image != "img:2" {
				return `{"ok":false,"error":{"code":"X","message":"bad body"}}`
			}
			return `{"ok":true,"result":null}`
		},
	})

	cmd := NewRootCmd("test", "none", "unknown")
	cmd.SetArgs([]string{"deployment", "deploy", "web",
		"--server", srv.URL, "--project", "alpha", "--image", "img:2"})
	var out bytes.Buffer
	cmd.SetOut(&out)
	if err := cmd.Execute(); err != nil {
		t.Fatalf("execute: %v", err)
	}
	if !strings.Contains(out.String(), "deploying img:2") {
		t.Fatalf("got %q", out.String())
	}
}

func TestDeploymentDeploy_EnvGroups(t *testing.T) {
	cases := []struct {
		name string
		args []string
		want any // expected JSON value of envGroups in the request body
	}{
		{"replace", []string{"--env-group", "shared", "--env-group", "prod"}, []any{"shared", "prod"}},
		{"clear", []string{"--clear-env-groups"}, []any{}},
		{"omit", nil, nil},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			_ = setupAuthed(t)
			t.Setenv("NTZH_LOCATION", "bkk-1")
			var seen map[string]any
			srv := newFakeBackend(t, map[string]func([]byte) string{
				"project.list": func([]byte) string {
					return `{"ok":true,"result":{"items":[{"id":"p","no":"p-slug","name":"alpha"}]}}`
				},
				"deployment.get": getWebDeployment,
				"deployment.deploy": func(body []byte) string {
					_ = json.Unmarshal(body, &seen)
					return `{"ok":true,"result":null}`
				},
			})

			cmd := NewRootCmd("test", "none", "unknown")
			args := append([]string{"deployment", "deploy", "web",
				"--server", srv.URL, "--project", "alpha", "--image", "img:2"}, tc.args...)
			cmd.SetArgs(args)
			cmd.SetOut(&bytes.Buffer{})
			if err := cmd.Execute(); err != nil {
				t.Fatalf("execute: %v", err)
			}
			got := seen["envGroups"]
			if !reflect.DeepEqual(got, tc.want) {
				t.Fatalf("envGroups = %#v, want %#v", got, tc.want)
			}
		})
	}
}

func TestSecretCreate(t *testing.T) {
	_ = setupAuthed(t)
	var seen map[string]any
	srv := newFakeBackend(t, map[string]func([]byte) string{
		"project.list": func([]byte) string {
			return `{"ok":true,"result":{"items":[{"id":"p","no":"p-slug","name":"alpha"}]}}`
		},
		"secret.create": func(body []byte) string {
			_ = json.Unmarshal(body, &seen)
			return `{"ok":true,"result":{"id":"99","name":"db-password"}}`
		},
	})

	cmd := NewRootCmd("test", "none", "unknown")
	cmd.SetArgs([]string{"secret", "create", "db-password",
		"--server", srv.URL, "--project", "alpha", "--value", "s3cret"})
	var out bytes.Buffer
	cmd.SetOut(&out)
	if err := cmd.Execute(); err != nil {
		t.Fatalf("execute: %v", err)
	}
	if seen["project"] != "p-slug" || seen["name"] != "db-password" || seen["value"] != "s3cret" {
		t.Fatalf("body: %v", seen)
	}
	if !strings.Contains(out.String(), "secret created: db-password (id=99)") || strings.Contains(out.String(), "s3cret") {
		t.Fatalf("got %q", out.String())
	}
}

func TestSecretCreateRequiresValue(t *testing.T) {
	cmd := NewRootCmd("test", "none", "unknown")
	cmd.SetArgs([]string{"secret", "create", "db-password", "--project", "alpha"})
	cmd.SetOut(&bytes.Buffer{})
	cmd.SetErr(&bytes.Buffer{})
	err := cmd.Execute()
	if err == nil || !strings.Contains(err.Error(), "--value is required") {
		t.Fatalf("error = %v", err)
	}
}

func TestDeploymentDeploy_SecretEnvs(t *testing.T) {
	const secrets = `{"ok":true,"result":{"items":[{"id":"99","name":"db-password"}],"paginate":{"next":false}}}`
	cases := []struct {
		name string
		args []string
		want any
	}{
		{"replace", []string{"--secret-env", "DB_PASSWORD=DB-Password"}, []any{map[string]any{"envName": "DB_PASSWORD", "secretId": "99"}}},
		{"clear", []string{"--clear-secret-envs"}, []any{}},
		{"omit", nil, nil},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			_ = setupAuthed(t)
			t.Setenv("NTZH_LOCATION", "bkk-1")
			var seen map[string]any
			srv := newFakeBackend(t, map[string]func([]byte) string{
				"project.list": func([]byte) string {
					return `{"ok":true,"result":{"items":[{"id":"p","no":"p-slug","name":"alpha"}]}}`
				},
				"secret.list":    func([]byte) string { return secrets },
				"deployment.get": getWebDeployment,
				"deployment.deploy": func(body []byte) string {
					_ = json.Unmarshal(body, &seen)
					return `{"ok":true,"result":null}`
				},
			})

			cmd := NewRootCmd("test", "none", "unknown")
			args := append([]string{"deployment", "deploy", "web",
				"--server", srv.URL, "--project", "alpha", "--image", "img:2"}, tc.args...)
			cmd.SetArgs(args)
			cmd.SetOut(&bytes.Buffer{})
			if err := cmd.Execute(); err != nil {
				t.Fatalf("execute: %v", err)
			}
			if !reflect.DeepEqual(seen["secretEnvs"], tc.want) {
				t.Fatalf("secretEnvs = %#v, want %#v", seen["secretEnvs"], tc.want)
			}
		})
	}
}

func TestDeploymentDeploy_SecretEnvErrors(t *testing.T) {
	cases := []struct {
		name string
		args []string
		want string
	}{
		{"missing", []string{"--secret-env", "TOKEN=missing"}, `secret "missing" not found`},
		{"both", []string{"--secret-env", "TOKEN=db-password", "--clear-secret-envs"}, "--clear-secret-envs cannot be combined with --secret-env"},
		{"conflict", []string{"--secret-env", "TOKEN=db-password", "--set-env", "TOKEN=plain"}, `env "TOKEN" cannot be both a plain value and a secret`},
		{"bad pair", []string{"--secret-env", "TOKEN"}, "--secret-env: expected KEY=SECRET"},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			_ = setupAuthed(t)
			t.Setenv("NTZH_LOCATION", "bkk-1")
			deployed := false
			srv := newFakeBackend(t, map[string]func([]byte) string{
				"project.list": func([]byte) string {
					return `{"ok":true,"result":{"items":[{"id":"p","no":"p-slug","name":"alpha"}]}}`
				},
				"secret.list": func([]byte) string {
					return `{"ok":true,"result":{"items":[{"id":"99","name":"db-password"}],"paginate":{"next":false}}}`
				},
				"deployment.get": getWebDeployment,
				"deployment.deploy": func([]byte) string {
					deployed = true
					return `{"ok":true,"result":null}`
				},
			})

			cmd := NewRootCmd("test", "none", "unknown")
			args := append([]string{"deployment", "deploy", "web",
				"--server", srv.URL, "--project", "alpha", "--image", "img:2"}, tc.args...)
			cmd.SetArgs(args)
			cmd.SetOut(&bytes.Buffer{})
			cmd.SetErr(&bytes.Buffer{})
			err := cmd.Execute()
			if err == nil || !strings.Contains(err.Error(), tc.want) {
				t.Fatalf("error = %v, want %q", err, tc.want)
			}
			if deployed {
				t.Fatal("deploy ran")
			}
		})
	}
}

func TestDeploymentGet_SecretEnv(t *testing.T) {
	_ = setupAuthed(t)
	t.Setenv("NTZH_LOCATION", "bkk-1")
	srv := newFakeBackend(t, map[string]func([]byte) string{
		"project.list": func([]byte) string {
			return `{"ok":true,"result":{"items":[{"id":"p","no":"p-slug","name":"alpha"}]}}`
		},
		"deployment.get": func([]byte) string {
			return `{"ok":true,"result":{"name":"web","secretEnvs":[{"envName":"DB_PASSWORD","secretId":"99","secretName":"db-password","state":"up_to_date"}]}}`
		},
	})

	cmd := NewRootCmd("test", "none", "unknown")
	cmd.SetArgs([]string{"deployment", "get", "web", "--server", srv.URL, "--project", "alpha"})
	var out bytes.Buffer
	cmd.SetOut(&out)
	if err := cmd.Execute(); err != nil {
		t.Fatalf("execute: %v", err)
	}
	if !strings.Contains(out.String(), "secret_env.db_password: db-password (up_to_date)") {
		t.Fatalf("got %q", out.String())
	}
}

func TestDeploymentRollback(t *testing.T) {
	_ = setupAuthed(t)
	t.Setenv("NTZH_LOCATION", "bkk-1")
	srv := newFakeBackend(t, map[string]func([]byte) string{
		"project.list": func([]byte) string {
			return `{"ok":true,"result":{"items":[{"id":"p","name":"alpha"}]}}`
		},
		"deployment.rollback": func(body []byte) string {
			var p struct {
				Location string
				Revision int
			}
			_ = json.Unmarshal(body, &p)
			if p.Location != "bkk-1" || p.Revision != 3 {
				return `{"ok":false,"error":{"code":"X","message":"bad body"}}`
			}
			return `{"ok":true,"result":{}}`
		},
	})

	cmd := NewRootCmd("test", "none", "unknown")
	cmd.SetArgs([]string{"deployment", "rollback", "web",
		"--server", srv.URL, "--project", "alpha", "--to", "3"})
	var out bytes.Buffer
	cmd.SetOut(&out)
	if err := cmd.Execute(); err != nil {
		t.Fatalf("execute: %v", err)
	}
	if !strings.Contains(out.String(), "rolled back") {
		t.Fatalf("got %q", out.String())
	}
}

func TestDeploymentRevisions(t *testing.T) {
	_ = setupAuthed(t)
	t.Setenv("NTZH_LOCATION", "bkk-1")
	srv := newFakeBackend(t, map[string]func([]byte) string{
		"project.list": func([]byte) string {
			return `{"ok":true,"result":{"items":[{"id":"p","name":"alpha"}]}}`
		},
		"deployment.logRevision": func([]byte) string {
			return `{"ok":true,"result":{"items":[
				{"revision":2,"image":"img:2","status":3,"deployedByEmail":"a@b","deployedAt":"2026-05-18T01:00:00Z"},
				{"revision":1,"image":"img:1","status":3,"deployedByEmail":"a@b","deployedAt":"2026-05-18T00:00:00Z"}
			]}}`
		},
	})

	cmd := NewRootCmd("test", "none", "unknown")
	cmd.SetArgs([]string{"deployment", "revisions", "web",
		"--server", srv.URL, "--project", "alpha"})
	var out bytes.Buffer
	cmd.SetOut(&out)
	if err := cmd.Execute(); err != nil {
		t.Fatalf("execute: %v", err)
	}
	if !strings.Contains(out.String(), "img:2") || !strings.Contains(out.String(), "img:1") {
		t.Fatalf("got %q", out.String())
	}
}

const logsResult = `{"ok":true,"result":{"items":[
	{"timestamp":"2026-11-29T01:02:03.456Z","replica":"x7k2","level":"ERROR","message":"upstream timeout"}
],"start":"2026-11-29T00:00:00Z","end":"2026-11-29T02:00:00Z","hasMore":true,"nextCursor":"next-abc"}}`

// runDeploymentLogs runs 'deployment logs web' with the given extra args
// against a fake backend and returns stdout plus the deployment.logs body
// (nil when the command never reached deployment.logs).
func runDeploymentLogs(t *testing.T, extra ...string) (string, map[string]any, error) {
	t.Helper()
	_ = setupAuthed(t)
	t.Setenv("NTZH_LOCATION", "bkk-1")
	var seen map[string]any
	srv := newFakeBackend(t, map[string]func([]byte) string{
		"project.list": func([]byte) string {
			return `{"ok":true,"result":{"items":[{"id":"p","no":"p-slug","name":"alpha"}]}}`
		},
		"deployment.logs": func(body []byte) string {
			_ = json.Unmarshal(body, &seen)
			return logsResult
		},
		"deployment.logRevision": func([]byte) string {
			return `{"ok":false,"error":{"code":"X","message":"logs must not hit logRevision"}}`
		},
	})

	cmd := NewRootCmd("test", "none", "unknown")
	cmd.SetArgs(append([]string{"deployment", "logs", "web",
		"--server", srv.URL, "--project", "alpha"}, extra...))
	var out bytes.Buffer
	cmd.SetOut(&out)
	cmd.SetErr(&bytes.Buffer{})
	err := cmd.Execute()
	return out.String(), seen, err
}

func TestDeploymentLogs(t *testing.T) {
	out, seen, err := runDeploymentLogs(t, "--level", "error,warn", "-q", "timeout")
	if err != nil {
		t.Fatalf("execute: %v", err)
	}
	if seen == nil {
		t.Fatal("deployment.logs was not called")
	}
	if seen["project"] != "p-slug" || seen["location"] != "bkk-1" || seen["name"] != "web" || seen["query"] != "timeout" {
		t.Fatalf("body: %v", seen)
	}
	if !reflect.DeepEqual(seen["levels"], []any{"error", "warn"}) {
		t.Fatalf("levels: %#v", seen["levels"])
	}
	for _, k := range []string{"start", "end", "limit", "cursor"} {
		if _, ok := seen[k]; ok {
			t.Fatalf("%s should be omitted, got %v", k, seen)
		}
	}
	if !strings.Contains(out, "logs[1]{time,replica,level,message}:") || !strings.Contains(out, "upstream timeout") {
		t.Fatalf("missing log row: %s", out)
	}
	if !strings.Contains(out, "--cursor=next-abc") {
		t.Fatalf("missing cursor hint: %s", out)
	}
}

func TestDeploymentLogs_NoMoreNoHint(t *testing.T) {
	_ = setupAuthed(t)
	t.Setenv("NTZH_LOCATION", "bkk-1")
	srv := newFakeBackend(t, map[string]func([]byte) string{
		"project.list": func([]byte) string {
			return `{"ok":true,"result":{"items":[{"id":"p","no":"p-slug","name":"alpha"}]}}`
		},
		"deployment.logs": func([]byte) string {
			return `{"ok":true,"result":{"items":[{"timestamp":"2026-11-29T01:02:03Z","replica":"x","level":"INFO","message":"ok"}],"hasMore":false}}`
		},
	})

	cmd := NewRootCmd("test", "none", "unknown")
	cmd.SetArgs([]string{"deployment", "logs", "web", "--server", srv.URL, "--project", "alpha"})
	var out bytes.Buffer
	cmd.SetOut(&out)
	if err := cmd.Execute(); err != nil {
		t.Fatalf("execute: %v", err)
	}
	if strings.Contains(out.String(), "--cursor") || strings.Contains(out.String(), "help[") {
		t.Fatalf("unexpected hint: %s", out.String())
	}
}

func TestDeploymentLogs_JSON(t *testing.T) {
	out, _, err := runDeploymentLogs(t, "--output", "json")
	if err != nil {
		t.Fatalf("execute: %v", err)
	}
	var got map[string]any
	if err := json.Unmarshal([]byte(out), &got); err != nil {
		t.Fatalf("not json: %s", out)
	}
	if got["nextCursor"] != "next-abc" || got["hasMore"] != true {
		t.Fatalf("paging: %v", got)
	}
	items, _ := got["items"].([]any)
	if len(items) != 1 {
		t.Fatalf("items: %v", got)
	}
	it, _ := items[0].(map[string]any)
	if it["message"] != "upstream timeout" || it["replica"] != "x7k2" || it["level"] != "ERROR" {
		t.Fatalf("item: %v", it)
	}
	if _, ok := got["start"]; !ok {
		t.Fatalf("missing start: %v", got)
	}
}

func TestDeploymentLogs_Since(t *testing.T) {
	before := time.Now().Add(-30 * time.Minute)
	_, seen, err := runDeploymentLogs(t, "--since", "30m")
	after := time.Now().Add(-30 * time.Minute)
	if err != nil {
		t.Fatalf("execute: %v", err)
	}
	s, _ := seen["start"].(string)
	start, err := time.Parse(time.RFC3339Nano, s)
	if err != nil {
		t.Fatalf("start %q: %v", s, err)
	}
	if start.Before(before.Add(-2*time.Second)) || start.After(after.Add(2*time.Second)) {
		t.Fatalf("start %v not within [%v, %v]", start, before, after)
	}
	if _, ok := seen["end"]; ok {
		t.Fatalf("end should be omitted, got %v", seen)
	}
}

func TestDeploymentLogs_StartEnd(t *testing.T) {
	_, seen, err := runDeploymentLogs(t,
		"--start", "2026-11-29T00:00:00Z", "--end", "2026-11-29T06:00:00Z", "--limit", "50", "--cursor", "c1")
	if err != nil {
		t.Fatalf("execute: %v", err)
	}
	if seen["start"] != "2026-11-29T00:00:00Z" || seen["end"] != "2026-11-29T06:00:00Z" {
		t.Fatalf("window: %v", seen)
	}
	if seen["limit"] != float64(50) || seen["cursor"] != "c1" {
		t.Fatalf("paging: %v", seen)
	}
}

func TestDeploymentLogs_FlagErrors(t *testing.T) {
	cases := []struct {
		name string
		args []string
		want string
	}{
		{"since_with_start", []string{"--since", "30m", "--start", "2026-11-29T00:00:00Z"}, "--since"},
		{"bad_start", []string{"--start", "yesterday"}, "--start"},
		{"bad_end", []string{"--end", "2026-11-29"}, "--end"},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			_, seen, err := runDeploymentLogs(t, tc.args...)
			if err == nil || !strings.Contains(err.Error(), tc.want) {
				t.Fatalf("expected error mentioning %q, got %v", tc.want, err)
			}
			if seen != nil {
				t.Fatalf("deployment.logs should not be called, got %v", seen)
			}
		})
	}
}

func TestDeploymentDeploy_Logs(t *testing.T) {
	cases := []struct {
		name string
		args []string
		want any // expected JSON value of logs in the request body
	}{
		{"enable", []string{"--logs"}, map[string]any{"enabled": true}},
		{"retention", []string{"--log-retention", "30d"}, map[string]any{"enabled": true, "retention": "30d"}},
		{"disable", []string{"--logs=false"}, map[string]any{"enabled": false}},
		{"omit", nil, nil},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			_ = setupAuthed(t)
			t.Setenv("NTZH_LOCATION", "bkk-1")
			var seen map[string]any
			srv := newFakeBackend(t, map[string]func([]byte) string{
				"project.list": func([]byte) string {
					return `{"ok":true,"result":{"items":[{"id":"p","no":"p-slug","name":"alpha"}]}}`
				},
				"deployment.get": getWebDeployment,
				"deployment.deploy": func(body []byte) string {
					_ = json.Unmarshal(body, &seen)
					return `{"ok":true,"result":null}`
				},
			})

			cmd := NewRootCmd("test", "none", "unknown")
			args := append([]string{"deployment", "deploy", "web",
				"--server", srv.URL, "--project", "alpha", "--image", "img:2"}, tc.args...)
			cmd.SetArgs(args)
			cmd.SetOut(&bytes.Buffer{})
			if err := cmd.Execute(); err != nil {
				t.Fatalf("execute: %v", err)
			}
			got, ok := seen["logs"]
			if !ok || !reflect.DeepEqual(got, tc.want) {
				t.Fatalf("logs = %#v (present=%v), want %#v", got, ok, tc.want)
			}
		})
	}
}
