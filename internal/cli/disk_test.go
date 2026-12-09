package cli

import (
	"encoding/json"
	"reflect"
	"strings"
	"testing"

	"github.com/nortezh/cli/internal/api"
)

func TestDiskCreate(t *testing.T) {
	var seen map[string]any
	out, err := runPullSecret(t, map[string]func([]byte) string{
		"disk.create": func(body []byte) string {
			_ = json.Unmarshal(body, &seen)
			return `{"ok":true,"result":{"id":"9"}}`
		},
	}, "", "disk", "create", "data", "--location", "bkk-1", "--size", "1024")
	if err != nil {
		t.Fatalf("execute: %v", err)
	}
	want := map[string]any{"project": "p-slug", "location": "bkk-1", "name": "data", "size": float64(1024)}
	if !reflect.DeepEqual(seen, want) {
		t.Fatalf("body = %v, want %v", seen, want)
	}
	if !strings.Contains(out, "disk created: data (id=9") {
		t.Fatalf("got %q", out)
	}
}

func TestDiskCreateBillingFeatureError(t *testing.T) {
	_, err := runPullSecret(t, map[string]func([]byte) string{
		"disk.create": func([]byte) string {
			return `{"ok":false,"error":{"code":"ACCESS_DENIED","message":"access denied"}}`
		},
	}, "", "disk", "create", "data", "--location", "bkk-1", "--size", "1024")
	if err == nil || !strings.Contains(err.Error(), "disk feature is not enabled on the project's billing account") {
		t.Fatalf("error = %v", err)
	}
}

func TestDiskUpdateUsesDiskLocation(t *testing.T) {
	var seen map[string]any
	out, err := runPullSecret(t, map[string]func([]byte) string{
		"disk.get": func([]byte) string {
			return `{"ok":true,"result":{"name":"data","location":"bkk-2","size":1024}}`
		},
		"disk.update": func(body []byte) string {
			_ = json.Unmarshal(body, &seen)
			return `{"ok":true,"result":{"id":"9"}}`
		},
	}, "", "disk", "update", "data", "--size", "2048")
	if err != nil {
		t.Fatalf("execute: %v", err)
	}
	want := map[string]any{"project": "p-slug", "location": "bkk-2", "name": "data", "size": float64(2048)}
	if !reflect.DeepEqual(seen, want) {
		t.Fatalf("body = %v, want %v", seen, want)
	}
	if !strings.Contains(out, "1024MB -> 2048MB") {
		t.Fatalf("got %q", out)
	}
}

func TestDiskDeleteNeedsConfirmation(t *testing.T) {
	called := false
	routes := map[string]func([]byte) string{
		"disk.delete": func([]byte) string {
			called = true
			return `{"ok":true,"result":null}`
		},
	}
	if _, err := runPullSecret(t, routes, "n\n", "disk", "delete", "data"); err == nil || called {
		t.Fatalf("err = %v, called = %v", err, called)
	}
	if _, err := runPullSecret(t, routes, "", "disk", "delete", "data", "--yes"); err != nil || !called {
		t.Fatalf("err = %v, called = %v", err, called)
	}
}

func TestDiskListAndGet(t *testing.T) {
	routes := map[string]func([]byte) string{
		"disk.list": func([]byte) string {
			return `{"ok":true,"result":{"items":[{"name":"data","location":"bkk-1","size":1024,"usedSize":12,"actionStatus":2}],"paginate":{"next":false}}}`
		},
		"disk.get": func([]byte) string {
			return `{"ok":true,"result":{"name":"data","location":"bkk-1","size":1024,"actionStatus":1,"bindingDeployments":[{"name":"api","mountPath":"/data","subPath":"x"}]}}`
		},
	}
	out, err := runPullSecret(t, routes, "", "disk", "list")
	if err != nil {
		t.Fatalf("list: %v", err)
	}
	if !strings.Contains(out, "disks[1]") || !strings.Contains(out, "data,bkk-1,1024MB,12MB,success") {
		t.Fatalf("list output %q", out)
	}
	out, err = runPullSecret(t, routes, "", "disk", "get", "data")
	if err != nil {
		t.Fatalf("get: %v", err)
	}
	if !strings.Contains(out, "status: pending") || !strings.Contains(out, "api (data:/data:x)") {
		t.Fatalf("get output %q", out)
	}
}

func TestParseDisk(t *testing.T) {
	cases := []struct {
		in   string
		want *api.DiskMount
	}{
		{"", &api.DiskMount{}},
		{"data:/var/lib/app", &api.DiskMount{Name: "data", MountPath: "/var/lib/app"}},
		{"data:/var/lib/app:pg/main", &api.DiskMount{Name: "data", MountPath: "/var/lib/app", SubPath: "pg/main"}},
		{"data", nil},
		{"data:rel/path", nil},
		{":/abs", nil},
	}
	for _, tc := range cases {
		got, err := parseDisk(tc.in)
		if tc.want == nil {
			if err == nil {
				t.Fatalf("parseDisk(%q) = %v, want error", tc.in, got)
			}
			continue
		}
		if err != nil || !reflect.DeepEqual(got, tc.want) {
			t.Fatalf("parseDisk(%q) = %v, %v; want %v", tc.in, got, err, tc.want)
		}
	}
}

func TestDeploymentDeployDisk(t *testing.T) {
	t.Setenv("NTZH_LOCATION", "bkk-1")
	cases := []struct {
		name string
		args []string
		want any
	}{
		{"omitted keeps", nil, nil},
		{"mount", []string{"--disk", "data:/data:sub"}, map[string]any{"name": "data", "mountPath": "/data", "subPath": "sub"}},
		{"empty unmounts", []string{"--disk", ""}, map[string]any{"name": "", "mountPath": "", "subPath": ""}},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			var seen map[string]any
			routes := map[string]func([]byte) string{
				"deployment.get": getWebDeployment,
				"deployment.deploy": func(body []byte) string {
					_ = json.Unmarshal(body, &seen)
					return `{"ok":true,"result":null}`
				},
			}
			if _, err := runPullSecret(t, routes, "", append([]string{"deployment", "deploy", "web", "--image", "img:2"}, tc.args...)...); err != nil {
				t.Fatalf("execute: %v", err)
			}
			got, ok := seen["disk"]
			if !ok || !reflect.DeepEqual(got, tc.want) {
				t.Fatalf("disk = %#v (present=%v), want %#v", got, ok, tc.want)
			}
		})
	}
}

func TestDeploymentCreateDisk(t *testing.T) {
	var seen map[string]any
	routes := map[string]func([]byte) string{
		"deployment.create": func(body []byte) string {
			_ = json.Unmarshal(body, &seen)
			return `{"ok":true,"result":{"id":"1"}}`
		},
	}
	if _, err := runPullSecret(t, routes, "", "deployment", "create", "web", "--location", "bkk-1", "--image", "img:1",
		"--disk", "data:/data"); err != nil {
		t.Fatalf("execute: %v", err)
	}
	want := map[string]any{"name": "data", "mountPath": "/data", "subPath": ""}
	if !reflect.DeepEqual(seen["disk"], want) {
		t.Fatalf("disk = %#v, want %#v", seen["disk"], want)
	}
}
