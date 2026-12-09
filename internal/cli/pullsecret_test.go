package cli

import (
	"bytes"
	"encoding/json"
	"strings"
	"testing"
)

const pullSecretProjects = `{"ok":true,"result":{"items":[{"id":"p","no":"p-slug","name":"alpha"}]}}`

func runPullSecret(t *testing.T, routes map[string]func([]byte) string, stdin string, args ...string) (string, error) {
	t.Helper()
	_ = setupAuthed(t)
	routes["project.list"] = func([]byte) string { return pullSecretProjects }
	srv := newFakeBackend(t, routes)
	cmd := NewRootCmd("test", "none", "unknown")
	cmd.SetArgs(append(args, "--server", srv.URL, "--project", "alpha"))
	cmd.SetIn(strings.NewReader(stdin))
	var out bytes.Buffer
	cmd.SetOut(&out)
	cmd.SetErr(&bytes.Buffer{})
	err := cmd.Execute()
	return out.String(), err
}

func TestPullSecretCreate(t *testing.T) {
	cases := []struct {
		name  string
		env   string
		stdin string
		args  []string
	}{
		{"stdin", "", "tok\n", []string{"--password-stdin"}},
		{"flag", "", "", []string{"--password", "tok"}},
		{"env", "tok", "", nil},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			t.Setenv(registryPasswordEnv, tc.env)
			var seen map[string]any
			out, err := runPullSecret(t, map[string]func([]byte) string{
				"pullsecret.create": func(body []byte) string {
					_ = json.Unmarshal(body, &seen)
					return `{"ok":true,"result":{"id":"77"}}`
				},
			}, tc.stdin, append([]string{"pull-secret", "create", "ghcr",
				"--location", "bkk-1", "--registry", "ghcr.io", "--username", "bot"}, tc.args...)...)
			if err != nil {
				t.Fatalf("execute: %v", err)
			}
			if seen["project"] != "p-slug" || seen["location"] != "bkk-1" || seen["serverUrl"] != "ghcr.io" ||
				seen["username"] != "bot" || seen["password"] != "tok" {
				t.Fatalf("body: %v", seen)
			}
			if !strings.Contains(out, "pull secret created: ghcr (id=77") || strings.Contains(out, "tok") {
				t.Fatalf("got %q", out)
			}
		})
	}
}

func TestPullSecretCreateErrors(t *testing.T) {
	t.Setenv(registryPasswordEnv, "")
	t.Setenv("NTZH_LOCATION", "")
	base := []string{"pull-secret", "create", "ghcr", "--registry", "ghcr.io", "--username", "bot"}
	cases := []struct {
		name string
		args []string
		want string
	}{
		{"no location", []string{"--password", "tok"}, "--location is required"},
		{"no password", []string{"--location", "bkk-1"}, "a password is required"},
		{"both", []string{"--location", "bkk-1", "--password", "tok", "--password-stdin"}, "cannot be combined"},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			_, err := runPullSecret(t, map[string]func([]byte) string{}, "", append(base, tc.args...)...)
			if err == nil || !strings.Contains(err.Error(), tc.want) {
				t.Fatalf("error = %v, want %q", err, tc.want)
			}
		})
	}
}

func TestPullSecretGetHidesPassword(t *testing.T) {
	for _, format := range []string{"toon", "table", "json"} {
		t.Run(format, func(t *testing.T) {
			out, err := runPullSecret(t, map[string]func([]byte) string{
				"pullsecret.get": func([]byte) string {
					return `{"ok":true,"result":{"id":"77","name":"ghcr","status":2,"location":"bkk-1","serverUrl":"ghcr.io","username":"bot","password":"hunter2"}}`
				},
			}, "", "pull-secret", "get", "ghcr", "--output", format)
			if err != nil {
				t.Fatalf("execute: %v", err)
			}
			if strings.Contains(out, "hunter2") || !strings.Contains(out, "ghcr.io") {
				t.Fatalf("got %q", out)
			}
		})
	}
}

func TestPullSecretDeleteResolvesLocation(t *testing.T) {
	t.Setenv("NTZH_LOCATION", "")
	var seen map[string]any
	out, err := runPullSecret(t, map[string]func([]byte) string{
		"pullsecret.list": func([]byte) string {
			return `{"ok":true,"result":{"items":[{"id":"1","name":"other","location":"sg-1"},{"id":"77","name":"ghcr","location":"bkk-1"}]}}`
		},
		"pullsecret.delete": func(body []byte) string {
			_ = json.Unmarshal(body, &seen)
			return `{"ok":true,"result":null}`
		},
	}, "", "pull-secret", "delete", "ghcr")
	if err != nil {
		t.Fatalf("execute: %v", err)
	}
	if seen["project"] != "p-slug" || seen["location"] != "bkk-1" || seen["name"] != "ghcr" {
		t.Fatalf("body: %v", seen)
	}
	if !strings.Contains(out, "pull secret deleted: ghcr (location=bkk-1)") {
		t.Fatalf("got %q", out)
	}
}

func TestDeploymentPullSecretFlag(t *testing.T) {
	cases := []struct {
		name   string
		method string
		args   []string
		want   any
	}{
		{"deploy set", "deployment.deploy", []string{"deployment", "deploy", "web", "--image", "img:2", "--pull-secret", "ghcr"}, "ghcr"},
		{"deploy clear", "deployment.deploy", []string{"deployment", "deploy", "web", "--image", "img:2", "--pull-secret", ""}, ""},
		{"deploy omit", "deployment.deploy", []string{"deployment", "deploy", "web", "--image", "img:2"}, nil},
		{"create set", "deployment.create", []string{"deployment", "create", "web", "--location", "bkk-1", "--image", "img:1", "--pull-secret", "ghcr"}, "ghcr"},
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
			if seen["pullSecret"] != tc.want {
				t.Fatalf("pullSecret = %#v, want %#v", seen["pullSecret"], tc.want)
			}
		})
	}
}
