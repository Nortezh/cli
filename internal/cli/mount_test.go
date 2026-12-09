package cli

import (
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"reflect"
	"strings"
	"testing"
)

// The backend deletes stored secret mount files whose path is missing from
// mountDataSecretPaths, so a plain image deploy must send them back.
func TestDeploymentDeploy_KeepsMountDataSecretPaths(t *testing.T) {
	t.Setenv("NTZH_LOCATION", "bkk-1")
	var seen map[string]any
	gotGet := 0
	routes := map[string]func([]byte) string{
		"deployment.get": func([]byte) string {
			gotGet++
			return `{"ok":true,"result":{"name":"web","mountData":{"/etc/secret.env":"***"},"mountDataSecretPaths":{"/etc/secret.env":{}}}}`
		},
		"deployment.deploy": func(body []byte) string {
			_ = json.Unmarshal(body, &seen)
			return `{"ok":true,"result":null}`
		},
	}
	if _, err := runPullSecret(t, routes, "", "deployment", "deploy", "web", "--image", "img:2"); err != nil {
		t.Fatalf("execute: %v", err)
	}
	if gotGet != 1 {
		t.Fatalf("deployment.get calls = %d, want 1", gotGet)
	}
	want := map[string]any{"/etc/secret.env": map[string]any{}}
	if !reflect.DeepEqual(seen["mountDataSecretPaths"], want) {
		t.Fatalf("mountDataSecretPaths = %#v, want %#v", seen["mountDataSecretPaths"], want)
	}
	v, ok := seen["mountDataChanges"]
	if !ok || v != nil {
		t.Fatalf("mountDataChanges = %#v (present=%v), want null", v, ok)
	}
}

func TestDeploymentDeploy_RemoveSecretMountDropsSecretPath(t *testing.T) {
	t.Setenv("NTZH_LOCATION", "bkk-1")
	var seen map[string]any
	routes := map[string]func([]byte) string{
		"deployment.get": func([]byte) string {
			return `{"ok":true,"result":{"name":"web","mountDataSecretPaths":{"/etc/a.env":{},"/etc/b.env":{}}}}`
		},
		"deployment.deploy": func(body []byte) string {
			_ = json.Unmarshal(body, &seen)
			return `{"ok":true,"result":null}`
		},
	}
	if _, err := runPullSecret(t, routes, "", "deployment", "deploy", "web", "--image", "img:2",
		"--remove-mount", "/etc/a.env"); err != nil {
		t.Fatalf("execute: %v", err)
	}
	want := map[string]any{"/etc/b.env": map[string]any{}}
	if !reflect.DeepEqual(seen["mountDataSecretPaths"], want) {
		t.Fatalf("mountDataSecretPaths = %#v, want %#v", seen["mountDataSecretPaths"], want)
	}
}

func TestDeploymentDeploy_MountChanges(t *testing.T) {
	t.Setenv("NTZH_LOCATION", "bkk-1")
	file := writeMountFile(t, "app.yaml", "server:\n  port: 8080\n")
	var seen map[string]any
	routes := map[string]func([]byte) string{
		"deployment.get": getWebDeployment,
		"deployment.deploy": func(body []byte) string {
			_ = json.Unmarshal(body, &seen)
			return `{"ok":true,"result":null}`
		},
	}
	_, err := runPullSecret(t, routes, "", "deployment", "deploy", "web", "--image", "img:2",
		"--remove-mount", "/etc/old.yaml",
		"--mount-file", "/etc/app.yaml="+file)
	if err != nil {
		t.Fatalf("execute: %v", err)
	}
	want := []any{
		map[string]any{"type": "set", "key": "/etc/app.yaml", "value": "server:\n  port: 8080\n"},
		map[string]any{"type": "remove", "key": "/etc/old.yaml", "value": ""},
	}
	if !reflect.DeepEqual(seen["mountDataChanges"], want) {
		t.Fatalf("mountDataChanges = %#v, want %#v", seen["mountDataChanges"], want)
	}
}

func TestDeploymentCreate_MountFile(t *testing.T) {
	file := writeMountFile(t, "motd", "hello")
	var seen map[string]any
	gotGet := 0
	routes := map[string]func([]byte) string{
		"deployment.get": func([]byte) string {
			gotGet++
			return `{"ok":true,"result":{"name":"web"}}`
		},
		"deployment.create": func(body []byte) string {
			_ = json.Unmarshal(body, &seen)
			return `{"ok":true,"result":{"id":"1"}}`
		},
	}
	_, err := runPullSecret(t, routes, "", "deployment", "create", "web",
		"--location", "bkk-1", "--image", "img:1", "--mount-file", "/etc/motd="+file)
	if err != nil {
		t.Fatalf("execute: %v", err)
	}
	want := []any{map[string]any{"type": "set", "key": "/etc/motd", "value": "hello"}}
	if !reflect.DeepEqual(seen["mountDataChanges"], want) {
		t.Fatalf("mountDataChanges = %#v, want %#v", seen["mountDataChanges"], want)
	}
	if gotGet != 0 {
		t.Fatalf("deployment.get calls = %d, want 0", gotGet)
	}
}

func TestDeploymentDeploy_MountErrors(t *testing.T) {
	small := writeMountFile(t, "small", "x")
	big := writeMountFile(t, "big", strings.Repeat("a", 10*1024))
	cases := []struct {
		name string
		args []string
		want string
	}{
		{"relative path", []string{"--mount-file", "etc/app.yaml=" + small}, "must be absolute"},
		{"missing equals", []string{"--mount-file", "/etc/app.yaml"}, "expected /abs/path=./local-file"},
		{"missing file part", []string{"--mount-file", "/etc/app.yaml="}, "expected /abs/path=./local-file"},
		{"duplicate path", []string{"--mount-file", "/etc/a=" + small, "--mount-file", "/etc/a=" + small}, "duplicate path"},
		{"file too large", []string{"--mount-file", "/etc/big=" + big}, "must be less than 10 KiB"},
		{"local file missing", []string{"--mount-file", "/etc/a=" + filepath.Join(t.TempDir(), "nope")}, "--mount-file"},
		{"set and remove same path", []string{"--mount-file", "/etc/a=" + small, "--remove-mount", "/etc/a"}, "cannot be both set"},
		{"relative remove", []string{"--remove-mount", "etc/a"}, "must be absolute"},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			t.Setenv("NTZH_LOCATION", "bkk-1")
			deploys := 0
			routes := map[string]func([]byte) string{
				"deployment.get": getWebDeployment,
				"deployment.deploy": func([]byte) string {
					deploys++
					return `{"ok":true,"result":null}`
				},
			}
			args := append([]string{"deployment", "deploy", "web", "--image", "img:2"}, tc.args...)
			_, err := runPullSecret(t, routes, "", args...)
			if err == nil || !strings.Contains(err.Error(), tc.want) {
				t.Fatalf("err = %v, want it to contain %q", err, tc.want)
			}
			if deploys != 0 {
				t.Fatalf("deployment.deploy calls = %d, want 0", deploys)
			}
		})
	}
}

func TestParseMountFiles_TotalLimit(t *testing.T) {
	fileSize := maxMountFileSize - 1
	underLimit := (maxMountTotalSize - 1) / fileSize
	content := strings.Repeat("a", fileSize)
	var pairs []string
	for i := range underLimit + 1 {
		name := fmt.Sprintf("f%d", i)
		pairs = append(pairs, "/etc/"+name+"="+writeMountFile(t, name, content))
	}
	if _, err := parseMountFiles(pairs[:underLimit]); err != nil {
		t.Fatalf("%d files: unexpected error %v", underLimit, err)
	}
	_, err := parseMountFiles(pairs)
	if err == nil || !strings.Contains(err.Error(), "less than 500 KiB") {
		t.Fatalf("%d files: err = %v, want total limit error", underLimit+1, err)
	}
}

func writeMountFile(t *testing.T, name, content string) string {
	t.Helper()
	p := filepath.Join(t.TempDir(), name)
	if err := os.WriteFile(p, []byte(content), 0o600); err != nil {
		t.Fatalf("write %s: %v", p, err)
	}
	return p
}
