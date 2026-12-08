package cli

import (
	"encoding/json"
	"strings"
	"testing"
)

func TestDatabaseCreatePostgres(t *testing.T) {
	t.Setenv(databasePasswordEnv, "")
	var seen map[string]any
	out, err := runPullSecret(t, map[string]func([]byte) string{
		"db.postgres.create": func(body []byte) string {
			_ = json.Unmarshal(body, &seen)
			return `{"ok":true,"result":{"id":"9"}}`
		},
	}, "s3cret\n", "db", "postgres", "create", "main", "--location", "bkk-1", "--user", "app",
		"--version", "18", "--cpu", "0.5", "--memory", "512", "--storage", "1024", "--password-stdin")
	if err != nil {
		t.Fatalf("execute: %v", err)
	}
	want := map[string]any{
		"project": "p-slug", "location": "bkk-1", "name": "main", "user": "app", "version": "18",
		"password": "s3cret", "cpu": 0.5, "memory": float64(512), "storageSize": float64(1024),
	}
	for k, v := range want {
		if seen[k] != v {
			t.Fatalf("body[%s] = %v, want %v (body %v)", k, seen[k], v, seen)
		}
	}
	if _, ok := seen["database"]; ok {
		t.Fatalf("database sent when not set: %v", seen)
	}
	if !strings.Contains(out, "postgres database created: main (id=9") || strings.Contains(out, "s3cret") {
		t.Fatalf("got %q", out)
	}
}

func TestDatabaseCreateRedis(t *testing.T) {
	t.Setenv(databasePasswordEnv, "pw")
	var seen map[string]any
	_, err := runPullSecret(t, map[string]func([]byte) string{
		"db.redis.create": func(body []byte) string {
			_ = json.Unmarshal(body, &seen)
			return `{"ok":true,"result":{"id":"9"}}`
		},
	}, "", "db", "redis", "create", "cache", "--location", "bkk-1", "--cpu", "0.25", "--memory", "256", "--storage", "512")
	if err != nil {
		t.Fatalf("execute: %v", err)
	}
	if seen["password"] != "pw" {
		t.Fatalf("body: %v", seen)
	}
	for _, k := range []string{"user", "version", "database"} {
		if _, ok := seen[k]; ok {
			t.Fatalf("redis body has %q: %v", k, seen)
		}
	}
}

func TestDatabaseCreateErrors(t *testing.T) {
	t.Setenv(databasePasswordEnv, "")
	t.Setenv("NTZH_LOCATION", "")
	cases := []struct {
		name string
		args []string
		want string
	}{
		{"no location", []string{"redis", "create", "c", "--password", "x"}, "--location is required"},
		{"no size", []string{"redis", "create", "c", "--location", "l", "--password", "x"}, "--cpu, --memory and --storage are required"},
		{"no user", []string{"postgres", "create", "c", "--location", "l", "--cpu", "1", "--memory", "256", "--storage", "1", "--password", "x"}, "--user is required"},
		{"no password", []string{"redis", "create", "c", "--location", "l", "--cpu", "1", "--memory", "256", "--storage", "1"}, "a password is required"},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			_, err := runPullSecret(t, map[string]func([]byte) string{}, "", append([]string{"database"}, tc.args...)...)
			if err == nil || !strings.Contains(err.Error(), tc.want) {
				t.Fatalf("error = %v, want %q", err, tc.want)
			}
		})
	}
}

func TestDatabaseListGetDelete(t *testing.T) {
	routes := map[string]func([]byte) string{
		"db.redis.list": func([]byte) string {
			return `{"ok":true,"result":{"items":[{"name":"cache","type":"redis","location":"bkk-1","actionStatus":2,"host":"h","port":"6379"}],"paginate":{"next":false}}}`
		},
		"db.postgres.get": func([]byte) string {
			return `{"ok":true,"result":{"name":"main","type":"postgres","readiness":"pending","user":"app","password":"s3cret","cpu":0.5,"memory":512,"storageSize":1024}}`
		},
		"db.postgres.delete": func(body []byte) string {
			if !strings.Contains(string(body), `"name":"main"`) {
				return `{"ok":false,"error":{"code":"BAD"}}`
			}
			return `{"ok":true,"result":{}}`
		},
	}
	out, err := runPullSecret(t, routes, "", "db", "redis", "list")
	if err != nil || !strings.Contains(out, "cache") || !strings.Contains(out, "h:6379") || !strings.Contains(out, "ready") {
		t.Fatalf("list: %v %q", err, out)
	}
	out, err = runPullSecret(t, routes, "", "db", "postgres", "get", "main", "--output", "json")
	if err != nil || !strings.Contains(out, `"user": "app"`) || strings.Contains(out, "s3cret") {
		t.Fatalf("get: %v %q", err, out)
	}
	out, err = runPullSecret(t, routes, "", "db", "postgres", "get", "main")
	if err != nil || !strings.Contains(out, "pending") || strings.Contains(out, "s3cret") {
		t.Fatalf("get toon: %v %q", err, out)
	}
	out, err = runPullSecret(t, routes, "", "db", "postgres", "get", "main", "--show-password", "--output", "json")
	if err != nil || !strings.Contains(out, `"password": "s3cret"`) {
		t.Fatalf("get --show-password json: %v %q", err, out)
	}
	out, err = runPullSecret(t, routes, "", "db", "postgres", "get", "main", "--show-password")
	if err != nil || !strings.Contains(out, "s3cret") {
		t.Fatalf("get --show-password toon: %v %q", err, out)
	}
}

func TestDatabaseDeleteConfirm(t *testing.T) {
	var deleted int
	routes := map[string]func([]byte) string{
		"db.postgres.delete": func(body []byte) string {
			deleted++
			if !strings.Contains(string(body), `"name":"main"`) {
				return `{"ok":false,"error":{"code":"BAD"}}`
			}
			return `{"ok":true,"result":{}}`
		},
	}
	cases := []struct {
		name    string
		stdin   string
		args    []string
		wantErr bool
	}{
		{"yes flag", "", []string{"--yes"}, false},
		{"short flag", "", []string{"-y"}, false},
		{"answer y", "y\n", nil, false},
		{"answer no", "n\n", nil, true},
		{"no stdin", "", nil, true},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			deleted = 0
			out, err := runPullSecret(t, routes, tc.stdin, append([]string{"db", "postgres", "delete", "main"}, tc.args...)...)
			if tc.wantErr {
				if err == nil || !strings.Contains(err.Error(), "not confirmed") || deleted != 0 {
					t.Fatalf("err = %v, deleted = %d", err, deleted)
				}
				return
			}
			if err != nil || deleted != 1 || !strings.Contains(out, "deletion requested: main") {
				t.Fatalf("delete: %v %q deleted=%d", err, out, deleted)
			}
		})
	}
}
